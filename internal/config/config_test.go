package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/kasir-barati/golang/internal/config"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]

		return v, ok
	}
}

func TestLoad(t *testing.T) {
	valid := map[string]struct {
		env  map[string]string
		want config.Otel
	}{
		"should use defaults when nothing is set": {
			want: config.Otel{LogShipping: config.LogShippingStdout},
		},
		"should read every variable": {
			env: map[string]string{
				"OTEL_ENABLED":                "true",
				"OTEL_LOG_SHIPPING":           "otlp",
				"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318",
			},
			want: config.Otel{
				Enabled:          true,
				LogShipping:      config.LogShippingOTLP,
				ExporterEndpoint: "http://localhost:4318",
			},
		},
		"should treat a blank endpoint as unset": {
			env: map[string]string{
				"OTEL_ENABLED":                "false",
				"OTEL_EXPORTER_OTLP_ENDPOINT": " ",
			},
			want: config.Otel{LogShipping: config.LogShippingStdout},
		},
	}
	for name, tt := range valid {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.Load(lookupFrom(tt.env))

			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.Otel)
		})
	}

	const (
		notAllowed = "OTEL_LOG_SHIPPING is not an allowed value: otlp, stdout"
		badScheme  = "OTEL_EXPORTER_OTLP_ENDPOINT has a scheme that is not allowed"
		badURL     = "OTEL_EXPORTER_OTLP_ENDPOINT must be a valid URL"
	)
	invalid := map[string]struct {
		key, value, want string
	}{
		"should reject an unknown log shipping": {
			"OTEL_LOG_SHIPPING", "file", notAllowed,
		},
		"should reject an empty log shipping": {
			"OTEL_LOG_SHIPPING", "", notAllowed,
		},
		"should reject 1 as a boolean": {
			"OTEL_ENABLED", "1", "OTEL_ENABLED must be either true or false",
		},
		"should reject an endpoint without a host": {
			"OTEL_EXPORTER_OTLP_ENDPOINT", "localhost", badURL,
		},
		"should reject an unparsable endpoint": {
			"OTEL_EXPORTER_OTLP_ENDPOINT", "http://%zz", badURL,
		},
		"should reject an ftp endpoint": {
			"OTEL_EXPORTER_OTLP_ENDPOINT", "ftp://localhost", badScheme,
		},
	}
	for name, tt := range invalid {
		t.Run(name, func(t *testing.T) {
			_, err := config.Load(
				lookupFrom(map[string]string{tt.key: tt.value}),
			)

			assert.ErrorContains(t, err, tt.want)
		})
	}

	t.Run("should report every invalid variable at once", func(t *testing.T) {
		_, err := config.Load(lookupFrom(map[string]string{
			"OTEL_ENABLED":      "maybe",
			"OTEL_LOG_SHIPPING": "file",
		}))

		assert.ErrorContains(t, err, "OTEL_ENABLED")
		assert.ErrorContains(t, err, "OTEL_LOG_SHIPPING")
	})
}
