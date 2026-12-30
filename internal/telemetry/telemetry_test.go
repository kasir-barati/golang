package telemetry_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.uber.org/goleak"

	"github.com/kasir-barati/golang/internal/config"
	"github.com/kasir-barati/golang/internal/telemetry"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// startCollector fakes an OTLP/HTTP collector and returns the paths it received.
func startCollector(t *testing.T) func() []string {
	t.Helper()

	var (
		mu    sync.Mutex
		paths []string
	)
	server := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			paths = append(paths, r.URL.Path)
		},
	))
	t.Cleanup(server.Close)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on")

	return func() []string {
		mu.Lock()
		defer mu.Unlock()

		return slices.Clone(paths)
	}
}

func TestNew(t *testing.T) {
	t.Run("should do nothing when disabled", func(t *testing.T) {
		tel, err := telemetry.New(t.Context(), config.Otel{
			LogShipping: config.LogShippingOTLP,
		})

		require.NoError(t, err)
		assert.Nil(t, tel.LogHandler())
		assert.NoError(t, tel.Shutdown(t.Context()))
	})

	t.Run("should ship only traces with stdout logs", func(t *testing.T) {
		received := startCollector(t)

		tel, err := telemetry.New(t.Context(), config.Otel{
			Enabled:     true,
			LogShipping: config.LogShippingStdout,
		})

		require.NoError(t, err)
		assert.Nil(t, tel.LogHandler())
		_, span := otel.Tracer("test").Start(t.Context(), "span")
		span.End()
		require.NoError(t, tel.Shutdown(t.Context()))
		assert.Equal(t, []string{"/v1/traces"}, received())
	})

	t.Run("should ship logs with otlp", func(t *testing.T) {
		received := startCollector(t)

		tel, err := telemetry.New(t.Context(), config.Otel{
			Enabled:     true,
			LogShipping: config.LogShippingOTLP,
		})

		require.NoError(t, err)
		require.NotNil(t, tel.LogHandler())
		slog.New(tel.LogHandler()).InfoContext(t.Context(), "hello")
		require.NoError(t, tel.Shutdown(t.Context()))
		assert.Equal(t, []string{"/v1/logs"}, received())
	})
}
