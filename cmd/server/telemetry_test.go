package main

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx/fxtest"

	"github.com/kasir-barati/golang/internal/config"
	"github.com/kasir-barati/golang/internal/telemetry"
)

func TestTelemetryProvider(t *testing.T) {
	t.Run("should start and stop with the app", func(t *testing.T) {
		lc := fxtest.NewLifecycle(t)

		tel, err := TelemetryProvider(lc, &config.Config{})

		require.NoError(t, err)
		assert.NotNil(t, tel)
		lc.RequireStart().RequireStop()
	})
}

func TestLoggerProvider(t *testing.T) {
	t.Run("should set the logger as the slog default", func(t *testing.T) {
		previous := slog.Default()
		t.Cleanup(func() { slog.SetDefault(previous) })

		logger := LoggerProvider(&telemetry.Telemetry{})

		assert.Equal(t, logger.Handler(), slog.Default().Handler())
	})
}
