package logging_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/berquerant/k8s-lease/logging"
	"github.com/stretchr/testify/assert"
	"k8s.io/klog/v2"
	"k8s.io/klog/v2/textlogger"
)

func TestFromContext(t *testing.T) {
	t.Run("returns attached logger", func(t *testing.T) {
		var buf bytes.Buffer
		logger := textlogger.NewLogger(textlogger.NewConfig(textlogger.Output(&buf)))
		ctx := klog.NewContext(context.Background(), logger)

		logging.FromContext(ctx).Info("hello logging")
		assert.Contains(t, buf.String(), "hello logging")
	})

	t.Run("returns valid fallback logger on bare context", func(t *testing.T) {
		got := logging.FromContext(context.Background())
		assert.NotNil(t, got.GetSink())
	})
}
