package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/berquerant/k8s-lease/lease"
)

func NewProcess(locker *lease.Locker, name string, arg ...string) *Process {
	return &Process{
		locker: locker,
		Args:   append([]string{name}, arg...),
	}
}

// Process is an external command executed under lock control.
type Process struct {
	locker       *lease.Locker
	Stdin        io.Reader
	Stdout       io.Writer
	Stderr       io.Writer
	Args         []string
	CancelSignal os.Signal
	WaitDelay    time.Duration
}

var ErrInvalidProcess = errors.New("InvalidProcess")

func (p *Process) validate() error {
	if p.locker == nil {
		return fmt.Errorf("%w: locker is nil", ErrInvalidProcess)
	}
	if len(p.Args) == 0 {
		return fmt.Errorf("%w: args is nil", ErrInvalidProcess)
	}
	if p.Args[0] == "" {
		return fmt.Errorf("%w: program is empty", ErrInvalidProcess)
	}
	return nil
}

// Run starts the specified command and waits for it to complete with the lease lock.
func (p *Process) Run(ctx context.Context) error {
	if err := p.validate(); err != nil {
		return err
	}

	var (
		logger = p.locker.Logger(ctx)
		run    = func(ctx context.Context) error {
			//nolint:gosec // G204: Process intentionally executes the caller-supplied command without shell expansion.
			cmd := exec.CommandContext(ctx, p.Args[0], p.Args[1:]...)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cmd.Stdin = p.Stdin
			cmd.Stdout = p.Stdout
			cmd.Stderr = p.Stderr
			cmd.WaitDelay = p.WaitDelay
			cmd.Cancel = func() error {
				s := p.CancelSignal
				if s == nil || s == syscall.Signal(0) {
					s = syscall.SIGKILL
				}
				sigstr := SignalIntoString(s)
				signum, _ := SignalIntoInt(s)
				logger.V(0).Info("process cancel", "signal", sigstr, "signum", signum, "waitDelay", cmd.WaitDelay)
				if sig, ok := s.(syscall.Signal); ok {
					if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
						return err
					}
					return nil
				}
				return cmd.Process.Signal(s)
			}
			logger.V(0).Info("process start", "program", p.Args[0])
			logger.V(2).Info("process args", "command", cmd.Args)
			err := cmd.Run()
			if ctx.Err() != nil && cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			logger.V(0).Info("process end")
			return err
		}
	)

	if err := p.locker.LockAndRun(ctx, run); err != nil {
		logger.Error(err, "process LockAndRun")
		return fmt.Errorf("%w: locker=%s", err, p.locker)
	}
	return nil
}
