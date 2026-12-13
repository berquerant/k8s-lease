package version_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/berquerant/k8s-lease/version"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingWriter struct {
	failOn int
	calls  int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == w.failOn {
		return 0, errors.New("write failed")
	}
	return len(p), nil
}

func TestWrite(t *testing.T) {
	origVersion, origRevision := version.Version, version.Revision
	t.Cleanup(func() {
		version.Version = origVersion
		version.Revision = origRevision
	})
	version.Version = "v1.2.3"
	version.Revision = "abc1234"

	var buf bytes.Buffer
	require.NoError(t, version.Write(&buf))
	assert.Equal(t, "Version: v1.2.3\nRevision: abc1234\n", buf.String())

	assert.Error(t, version.Write(&failingWriter{failOn: 1}))
	assert.Error(t, version.Write(&failingWriter{failOn: 2}))
}
