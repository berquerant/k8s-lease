package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
	"uuid"

	"github.com/berquerant/k8s-lease/kconfig"
	"github.com/berquerant/k8s-lease/lease"
	"github.com/berquerant/k8s-lease/logging"
	"github.com/berquerant/k8s-lease/process"
	versionpkg "github.com/berquerant/k8s-lease/version"
	"github.com/spf13/pflag"
	"k8s.io/apimachinery/pkg/labels"
	clientset "k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"
)

const exitCodeFailure = 1

func logError(ctx context.Context, err error) {
	logger := logging.FromContext(ctx)
	logger.Error(err, "failed!")
}

const usage = `klock -- manage locks from shell scripts within Kubernetes

# Usage

  klock [flags] -- command [arguments]

klock manages the Kubernetes lease locks from shell scripts or from the command line.

klock runs the provided command (or a command with arguments) with mutual exclusion guaranteed by a lease.
klock acquires a lock via a holder identity from a lease, which is created if it does not already exist.

The following labels are always applied to leases created by klock:

%s

# Examples

Suppose you have a command, some_cmd, that you want to run regularly but not concurrently.
You can execute multiple instances of some_cmd exclusively using klock.

  klock -l some_cmd_lease -i "$(uuidgen)" -- some_cmd

or

  klock -l some_cmd_lease -g -- some_cmd

A unique uuid is associated with the execution of some_cmd as the holder identity.
Note: Each concurrent instance must use a unique holder identity (-g or a unique -i);
sharing the default identity ("klock") across concurrent instances disables mutual exclusion.

# Permissions

The execution of klock requires permissions similar to the following role:

apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: klock-role
rules:
  - apiGroups: ["coordination.k8s.io"]
    resources: ["leases"]
    verbs: ["create"]
  - apiGroups: ["coordination.k8s.io"]
    resources: ["leases"]
    resourceNames: ["some_cmd_lease"]
    verbs: ["get", "update", "patch"]

If you use --cleanup-lease, add "delete" to the resourceNames-scoped verbs.
Omit resourceNames if the same Role must manage dynamic lease names.

# Exit status

%d if failure.
The exit status of the given command, if klock executed it
(or 128 + signal number if the command was terminated by a signal).

# Flags

`

type cliConfig struct {
	kubeconfigPath   *string
	namespace        *string
	name             *string
	id               *string
	generateID       *bool
	cleanupLease     *bool
	unlock           *bool
	wait             *time.Duration
	timeout          *time.Duration
	conflictExitCode *uint8
	killAfter        *time.Duration
	leaseDuration    *time.Duration
	renewDeadline    *time.Duration
	retryPeriod      *time.Duration
	version          *bool
	cancelSignal     *os.Signal
	additionalLabels *labels.Set
}

func newFlagSet(out io.Writer) (*pflag.FlagSet, *cliConfig) {
	fs := pflag.NewFlagSet("main", pflag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(out, usage, lease.LabelsIntoString(lease.CommonLabels()), exitCodeFailure)
		fs.PrintDefaults()
	}
	{
		klogFlags := flag.NewFlagSet("klog", flag.ContinueOnError)
		klog.InitFlags(klogFlags)
		fs.AddGoFlagSet(klogFlags)
	}
	cfg := &cliConfig{
		kubeconfigPath: fs.String("kubeconfig", "", ""),
		namespace:      fs.StringP("namespace", "n", "default", "The namespace of a lease."),
		name:           fs.StringP("lease", "l", "klock", "The name of a lease."),
		id:             fs.StringP("identity", "i", "klock", "The id of a lease holder."),
		generateID:     fs.BoolP("generate-identity", "g", false, "If true, generate a holder identity by uuid."),
		cleanupLease:   fs.Bool("cleanup-lease", false, "If true, delete the created lease after processing."),
		unlock:         fs.BoolP("unlock", "u", false, "Same as --cleanup-lease."),
		wait: fs.DurationP("wait", "w", 0,
			`Fail if the lock cannot be acquired within the duration.
0 means wait infinitely.`),
		timeout: fs.Duration("timeout", 0, "Same as --wait."),
		conflictExitCode: fs.Uint8P("conflict-exit-code", "E", exitCodeFailure,
			`The exit status used when the -w option is in use, and the timeout is reached.`),
		killAfter: fs.DurationP("kill-after", "k", 0,
			"Also send a KILL signal if command is still running this long after the initial signal was sent."),
		leaseDuration: fs.Duration("lease-duration", lease.DefaultLeaseDuration, "The total time a leader node holds the lock before it expires."),
		renewDeadline: fs.Duration("renew-deadline", lease.DefaultRenewDeadline, "The time limit for the leader to successfully renew its lock before stepping down."),
		retryPeriod:   fs.Duration("retry-period", lease.DefaultRetryPeriod, "The time interval between each attempt to acquire or renew the lock."),
		version:       fs.BoolP("version", "V", false, "Display version and exit."),
	}
	var cancelSignal os.Signal = syscall.SIGTERM
	cfg.cancelSignal = &cancelSignal
	var additionalLabels labels.Set
	cfg.additionalLabels = &additionalLabels

	fs.Func("labels", "The additional labels of a lease", func(v string) error {
		x, err := lease.ParseLabelsFromString(v)
		if err != nil {
			return err
		}
		*cfg.additionalLabels = labels.Merge(*cfg.additionalLabels, x)
		return nil
	})
	fs.FuncP("signal", "s", `Specify the signal to be sent on cancel; SIGNAL may be a name like 'HUP' or a number;
default is TERM; see 'kill -l' for a list of signals`, func(v string) error {
		if x, ok := process.NewSignal(v); ok {
			*cfg.cancelSignal = x
			return nil
		}
		return errors.New("UnknownSignal")
	})
	return fs, cfg
}

var (
	errConflictingFlags = errors.New("ConflictingFlags")
	errInvalidFlagValue = errors.New("InvalidFlagValue")
)

func (c *cliConfig) resolveWaitTimeout(fs *pflag.FlagSet) (time.Duration, error) {
	waitChanged := fs.Changed("wait")
	timeoutChanged := fs.Changed("timeout")
	if waitChanged && timeoutChanged {
		return 0, fmt.Errorf("%w: --wait and --timeout cannot be used together", errConflictingFlags)
	}
	if timeoutChanged {
		return *c.timeout, nil
	}
	return *c.wait, nil
}

func (c *cliConfig) buildLocker(fs *pflag.FlagSet) (*lease.Locker, error) {
	if *c.killAfter < 0 {
		return nil, fmt.Errorf("%w: --kill-after must be non-negative", errInvalidFlagValue)
	}
	waitTimeout, err := c.resolveWaitTimeout(fs)
	if err != nil {
		return nil, err
	}
	kubeconfig, err := kconfig.Build(*c.kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to build kubeconfig", err)
	}
	client, err := clientset.NewForConfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to create client", err)
	}
	return lease.NewLocker(
		*c.namespace, *c.name, holderIdentity(*c.id, *c.generateID), client.CoordinationV1(),
		lease.WithCleanupLease(*c.cleanupLease || *c.unlock),
		lease.WithLabels(*c.additionalLabels),
		lease.WithLeaseDuration(*c.leaseDuration),
		lease.WithRenewDeadline(*c.renewDeadline),
		lease.WithRetryPeriod(*c.retryPeriod),
		lease.WithLeaderElectTimeout(waitTimeout),
	)
}

func runProcess(ctx context.Context, locker *lease.Locker, cfg *cliConfig, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	proc := process.NewProcess(locker, args[0], args[1:]...)
	proc.Stdin = stdin
	proc.Stdout = stdout
	proc.Stderr = stderr
	proc.WaitDelay = *cfg.killAfter
	proc.CancelSignal = *cfg.cancelSignal
	pCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := proc.Run(pCtx)
	stop()
	return err
}

func exitCodeFromExitError(exitErr *exec.ExitError) int {
	if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return exitErr.ExitCode()
}

func exitCodeFromRunError(err error, conflictExitCode int) int {
	if errors.Is(err, lease.ErrElectTimedOut) {
		return conflictExitCode
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitCodeFromExitError(exitErr)
	}
	return exitCodeFailure
}

func run(ctx context.Context, osArgs []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs, cfg := newFlagSet(stderr)
	err := fs.Parse(osArgs)
	if errors.Is(err, pflag.ErrHelp) {
		return 0
	}
	if err != nil {
		logError(ctx, fmt.Errorf("%w: failed to parse flags", err))
		return exitCodeFailure
	}
	if *cfg.version {
		if err := versionpkg.Write(stdout); err != nil {
			logError(ctx, err)
			return exitCodeFailure
		}
		return 0
	}

	args, err := commandArgs(fs)
	if err != nil {
		logError(ctx, fmt.Errorf("%w: invalid program and arguments to be executed", err))
		return exitCodeFailure
	}

	locker, err := cfg.buildLocker(fs)
	if err != nil {
		logError(ctx, fmt.Errorf("%w: failed to create locker", err))
		return exitCodeFailure
	}

	if err := runProcess(ctx, locker, cfg, args, stdin, stdout, stderr); err != nil {
		logError(ctx, err)
		return exitCodeFromRunError(err, int(*cfg.conflictExitCode))
	}
	return 0
}

func main() {
	ctx := klog.NewContext(context.Background(), klog.NewKlogr().WithName("klock"))
	if code := run(ctx, os.Args, os.Stdin, os.Stdout, os.Stderr); code != 0 {
		klog.FlushAndExit(klog.ExitFlushTimeout, code)
	}
}

var (
	errNoProgram         = errors.New("NoProgram")
	errProgramBeforeDash = errors.New("ProgramBeforeDash")
)

func commandArgs(fs *pflag.FlagSet) ([]string, error) {
	dashAt := fs.ArgsLenAtDash()
	if dashAt < 0 {
		return nil, errNoProgram
	}
	if dashAt != 1 {
		return nil, errProgramBeforeDash
	}
	args := fs.Args()[dashAt:]
	if len(args) == 0 {
		return nil, errNoProgram
	}
	return args, nil
}

func holderIdentity(id string, generate bool) string {
	if generate {
		return uuid.New().String()
	}
	return id
}
