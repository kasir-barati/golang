package logging_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/goleak"

	"github.com/kasir-barati/golang/internal/logging"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func ids() (trace.TraceID, trace.SpanID) {
	return trace.TraceID{1}, trace.SpanID{2}
}

func spanContext(ctx context.Context) context.Context {
	traceID, spanID := ids()

	return trace.ContextWithSpanContext(
		ctx,
		trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: traceID,
			SpanID:  spanID,
		}),
	)
}

func TestNew(t *testing.T) {
	traceID, spanID := ids()

	t.Run("should add the trace context", func(t *testing.T) {
		var out bytes.Buffer

		logging.New(&out).InfoContext(spanContext(t.Context()), "hello")

		assert.Contains(t, out.String(), "msg=hello")
		assert.Contains(
			t,
			out.String(),
			logging.KeyTraceID+"="+traceID.String(),
		)
		assert.Contains(t, out.String(), logging.KeySpanID+"="+spanID.String())
	})

	t.Run("should omit the trace context without a span", func(t *testing.T) {
		var out bytes.Buffer

		logging.New(&out).InfoContext(t.Context(), "hello")

		assert.Contains(t, out.String(), "msg=hello")
		assert.NotContains(t, out.String(), logging.KeyTraceID)
		assert.NotContains(t, out.String(), logging.KeySpanID)
	})

	t.Run("should ignore nil handlers", func(t *testing.T) {
		var out bytes.Buffer

		logging.New(&out, nil).InfoContext(t.Context(), "hello")

		assert.Contains(t, out.String(), "msg=hello")
	})

	t.Run("should also write to extra handlers", func(t *testing.T) {
		var out, extra bytes.Buffer
		logger := logging.New(&out, nil, slog.NewJSONHandler(&extra, nil))

		logger.InfoContext(t.Context(), "hello")

		assert.Contains(t, out.String(), "msg=hello")
		assert.Contains(t, extra.String(), `"msg":"hello"`)
	})

	derived := map[string]func(*slog.Logger) *slog.Logger{
		"should keep the trace context after With": func(l *slog.Logger) *slog.Logger {
			return l.With(slog.String(logging.KeyPath, "/test"))
		},
		"should keep the trace context after WithGroup": func(l *slog.Logger) *slog.Logger {
			return l.WithGroup("group")
		},
	}
	for name, derive := range derived {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer

			derive(logging.New(&out)).
				InfoContext(spanContext(t.Context()), "hello")

			assert.Contains(t, out.String(), traceID.String())
			assert.Contains(t, out.String(), spanID.String())
		})
	}
}
