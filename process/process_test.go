package process_test

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/berquerant/k8s-lease/lease"
	"github.com/berquerant/k8s-lease/process"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/klog/v2"
	"k8s.io/klog/v2/textlogger"
)

func TestProcessValidate(t *testing.T) {
	locker := &lease.Locker{}
	for _, tc := range []struct {
		title string
		proc  *process.Process
	}{
		{
			title: "locker is nil",
			proc:  process.NewProcess(nil, "echo", "hello"),
		},
		{
			title: "args is empty",
			proc:  &process.Process{},
		},
		{
			title: "program is empty",
			proc:  process.NewProcess(locker, ""),
		},
	} {
		t.Run(tc.title, func(t *testing.T) {
			err := tc.proc.Run(context.Background())
			assert.ErrorIs(t, err, process.ErrInvalidProcess)
		})
	}
}

func TestProcessRunNilCancelSignalDoesNotPanic(t *testing.T) {
	cs := fake.NewClientset()
	locker, err := lease.NewLocker(
		"default", "nil-signal-lease", "holder-1", cs.CoordinationV1(),
		lease.WithLeaseDuration(2*time.Second),
		lease.WithRenewDeadline(1*time.Second),
		lease.WithRetryPeriod(50*time.Millisecond),
	)
	require.NoError(t, err)

	proc := process.NewProcess(locker, "sleep", "10")
	// CancelSignal is intentionally left nil (default).
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	assert.NotPanics(t, func() {
		err = proc.Run(ctx)
	})
	assert.Error(t, err)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestProcessRunDoesNotLogSecretArgsAtV0(t *testing.T) {
	cs := fake.NewClientset()
	locker, err := lease.NewLocker(
		"default", "log-redact-lease", "holder-1", cs.CoordinationV1(),
		lease.WithLeaseDuration(2*time.Second),
		lease.WithRenewDeadline(1*time.Second),
		lease.WithRetryPeriod(50*time.Millisecond),
	)
	require.NoError(t, err)

	var logBuf syncBuffer
	cfg := textlogger.NewConfig(textlogger.Verbosity(0), textlogger.Output(&logBuf))
	ctx := klog.NewContext(context.Background(), textlogger.NewLogger(cfg))

	var stdout bytes.Buffer
	proc := process.NewProcess(locker, "echo", "--token=super-secret-value")
	proc.Stdout = &stdout
	require.NoError(t, proc.Run(ctx))

	assert.Contains(t, logBuf.String(), "echo")
	assert.NotContains(t, logBuf.String(), "super-secret-value")
}
