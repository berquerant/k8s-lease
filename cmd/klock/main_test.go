package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"

	"github.com/berquerant/k8s-lease/lease"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommandArgs(t *testing.T) {
	for _, tc := range []struct {
		title   string
		osArgs  []string
		want    []string
		wantErr error
	}{
		{
			title:   "no args",
			osArgs:  []string{"klock"},
			wantErr: errNoProgram,
		},
		{
			title:   "dash with no program",
			osArgs:  []string{"klock", "--"},
			wantErr: errNoProgram,
		},
		{
			title:   "no dash",
			osArgs:  []string{"klock", "echo"},
			wantErr: errNoProgram,
		},
		{
			title:   "program before dash",
			osArgs:  []string{"klock", "extra", "--", "echo"},
			wantErr: errProgramBeforeDash,
		},
		{
			title:  "valid flags and command",
			osArgs: []string{"klock", "-l", "my-lease", "-g", "--", "echo", "hello", "--flag"},
			want:   []string{"echo", "hello", "--flag"},
		},
	} {
		t.Run(tc.title, func(t *testing.T) {
			var out bytes.Buffer
			fs, _ := newFlagSet(&out)
			require.NoError(t, fs.Parse(tc.osArgs))
			got, err := commandArgs(fs)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestResolveWaitTimeout(t *testing.T) {
	for _, tc := range []struct {
		title   string
		osArgs  []string
		want    time.Duration
		wantErr error
	}{
		{
			title:  "default zero",
			osArgs: []string{"klock", "--", "true"},
			want:   0,
		},
		{
			title:  "wait only",
			osArgs: []string{"klock", "--wait=5s", "--", "true"},
			want:   5 * time.Second,
		},
		{
			title:  "timeout only",
			osArgs: []string{"klock", "--timeout=3s", "--", "true"},
			want:   3 * time.Second,
		},
		{
			title:  "negative wait preserved for validation",
			osArgs: []string{"klock", "--wait=-1s", "--", "true"},
			want:   -1 * time.Second,
		},
		{
			title:  "negative timeout preserved for validation",
			osArgs: []string{"klock", "--timeout=-2s", "--", "true"},
			want:   -2 * time.Second,
		},
		{
			title:   "both wait and timeout fails",
			osArgs:  []string{"klock", "--wait=1s", "--timeout=2s", "--", "true"},
			wantErr: errConflictingFlags,
		},
	} {
		t.Run(tc.title, func(t *testing.T) {
			var out bytes.Buffer
			fs, cfg := newFlagSet(&out)
			require.NoError(t, fs.Parse(tc.osArgs))
			got, err := cfg.resolveWaitTimeout(fs)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLabelsRepeatedFlagMerges(t *testing.T) {
	var out bytes.Buffer
	fs, cfg := newFlagSet(&out)
	require.NoError(t, fs.Parse([]string{"klock", "--labels", "a=1,b=2", "--labels", "b=override,c=3", "--", "true"}))
	assert.Equal(t, "1", (*cfg.additionalLabels)["a"])
	assert.Equal(t, "override", (*cfg.additionalLabels)["b"])
	assert.Equal(t, "3", (*cfg.additionalLabels)["c"])
}

func TestHolderIdentity(t *testing.T) {
	assert.Equal(t, "fixed-id", holderIdentity("fixed-id", false))
	id1 := holderIdentity("fixed-id", true)
	id2 := holderIdentity("fixed-id", true)
	assert.NotEqual(t, "fixed-id", id1)
	assert.NotEqual(t, id1, id2)
	assert.Len(t, id1, 36)
}

func TestExitCodeFromExitError(t *testing.T) {
	t.Run("normal exit code", func(t *testing.T) {
		err := exec.Command("sh", "-c", "exit 7").Run()
		var exitErr *exec.ExitError
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 7, exitCodeFromExitError(exitErr))
	})

	t.Run("killed by SIGKILL returns 137", func(t *testing.T) {
		err := exec.Command("sh", "-c", "kill -9 $$").Run()
		var exitErr *exec.ExitError
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 137, exitCodeFromExitError(exitErr))
	})
}

func TestExitCodeFromRunError(t *testing.T) {
	assert.Equal(t, 42, exitCodeFromRunError(lease.ErrElectTimedOut, 42))
	assert.Equal(t, exitCodeFailure, exitCodeFromRunError(errors.New("generic"), 42))
}

func TestRunCLI(t *testing.T) {
	t.Run("version flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"klock", "-V"}, bytes.NewReader(nil), &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Contains(t, stdout.String(), "Version:")
		assert.Contains(t, stdout.String(), "Revision:")
	})

	t.Run("help flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"klock", "--help"}, bytes.NewReader(nil), &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Contains(t, stderr.String(), "# Usage")
	})

	t.Run("negative kill-after fails", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"klock", "--kill-after=-1s", "--", "true"}, bytes.NewReader(nil), &stdout, &stderr)
		assert.Equal(t, exitCodeFailure, code)
	})

	t.Run("missing program fails", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"klock"}, bytes.NewReader(nil), &stdout, &stderr)
		assert.Equal(t, exitCodeFailure, code)
	})
}
