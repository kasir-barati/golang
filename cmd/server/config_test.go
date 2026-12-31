package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigProvider(t *testing.T) {
	t.Run("should load a valid environment", func(t *testing.T) {
		t.Setenv("OTEL_ENABLED", "false")
		t.Setenv("MONGODB_URI", "mongodb://localhost:27017")
		t.Setenv("OTEL_LOG_SHIPPING", "stdout")
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")

		cfg, err := ConfigProvider()

		require.NoError(t, err)
		assert.False(t, cfg.Otel.Enabled)
	})

	t.Run("should fail on an invalid environment", func(t *testing.T) {
		t.Setenv("OTEL_ENABLED", "maybe")

		_, err := ConfigProvider()

		assert.ErrorContains(
			t,
			err,
			"OTEL_ENABLED must be either true or false",
		)
	})
}
