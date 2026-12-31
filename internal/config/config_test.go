package config_test

import (
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/kasir-barati/golang/internal/config"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

const mongoURI = "mongodb://localhost:27017"

// lookupFrom looks env up, on top of the variables every environment needs.
func lookupFrom(env map[string]string) func(string) (string, bool) {
	all := map[string]string{"MONGODB_URI": mongoURI}
	maps.Copy(all, env)

	return func(k string) (string, bool) {
		v, ok := all[k]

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

	t.Run("should read the database and LLM settings", func(t *testing.T) {
		defaults, err := config.Load(lookupFrom(nil))
		require.NoError(t, err)
		set, err := config.Load(lookupFrom(map[string]string{
			"LLM_MAX_LATENCY":  "1.5s",
			"LLM_FAILURE_RATE": "0.25",
			"LLM_TIMEOUT":      "2s",
			"DB_TIMEOUT":       "1s",
			"MAX_IN_FLIGHT":    "7",
		}))
		require.NoError(t, err)

		assert.Equal(t, mongoURI, defaults.MongoDB.URI)
		assert.Equal(
			t,
			config.LLM{
				MaxLatency: 5 * time.Second,
				Timeout:    10 * time.Second,
			},
			defaults.LLM,
		)
		assert.Equal(t, 3*time.Second, defaults.MongoDB.Timeout)
		assert.Equal(t, config.HTTP{MaxInFlight: 100}, defaults.HTTP)
		assert.Equal(
			t,
			config.HTTP{MaxInFlight: 7},
			set.HTTP,
		)
		assert.Equal(t, time.Second, set.MongoDB.Timeout)
		assert.Equal(
			t,
			config.LLM{
				MaxLatency:  1500 * time.Millisecond,
				FailureRate: 0.25,
				Timeout:     2 * time.Second,
			},
			set.LLM,
		)
	})

	const (
		notAllowed = "OTEL_LOG_SHIPPING is not an allowed value: otlp, stdout"
		badScheme  = "OTEL_EXPORTER_OTLP_ENDPOINT has a scheme that is not allowed"
		badURL     = "OTEL_EXPORTER_OTLP_ENDPOINT must be a valid URL"
		badLatency = "LLM_MAX_LATENCY must be a duration of at least 500ms"
		badRate    = "LLM_FAILURE_RATE must be a number from 0 to 1"
	)
	invalid := map[string]struct {
		key, value, want string
	}{
		"should require a MongoDB URI": {
			"MONGODB_URI", " ", "MONGODB_URI is required",
		},
		"should reject a latency under the minimum": {
			"LLM_MAX_LATENCY", "100ms", badLatency,
		},
		"should reject a latency without a unit": {
			"LLM_MAX_LATENCY", "5", badLatency,
		},
		"should reject a failure rate over 1": {
			"LLM_FAILURE_RATE", "1.5", badRate,
		},
		"should reject a failure rate of NaN": {
			"LLM_FAILURE_RATE", "NaN", badRate,
		},
		"should reject a limit of zero": {
			"MAX_IN_FLIGHT", "0", "MAX_IN_FLIGHT must be a whole number",
		},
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
