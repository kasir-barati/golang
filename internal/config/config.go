// Package config loads and validates the service configuration from
// environment variables, so a bad deployment fails at startup instead of
// somewhere deep in a request.
//
// Only variables owned by this service are validated here. Standard OTEL_*
// variables (sampler, batching, ...) are read by the OTel SDK itself.
package config

import (
	"errors"
	"time"

	"github.com/kasir-barati/golang/internal/llm"
)

// Values accepted by OTEL_LOG_SHIPPING.
const (
	LogShippingOTLP   = "otlp"
	LogShippingStdout = "stdout"
)

const (
	defaultLogShipping   = LogShippingStdout
	defaultLLMMaxLatency = 5 * time.Second
	defaultLLMTimeout    = 10 * time.Second
	defaultDBTimeout     = 3 * time.Second
	defaultMaxInFlight   = 100
)

// Config is the complete, validated service configuration.
type Config struct {
	Otel    Otel
	MongoDB MongoDB
	LLM     LLM
	HTTP    HTTP
}

// HTTP holds the settings of the HTTP server.
type HTTP struct {
	// MaxInFlight is MAX_IN_FLIGHT, how many /api requests run at once.
	MaxInFlight int
}

// MongoDB holds the database settings.
type MongoDB struct {
	// URI is MONGODB_URI, a connection string. It may hold a password.
	URI string
	// Timeout is DB_TIMEOUT, the longest a database call may take.
	Timeout time.Duration
}

// LLM holds the settings of the faked language model.
type LLM struct {
	// MaxLatency is LLM_MAX_LATENCY, the longest a call takes.
	MaxLatency time.Duration
	// FailureRate is LLM_FAILURE_RATE, the share of calls that fail (0 to 1).
	FailureRate float64
	// Timeout is LLM_TIMEOUT, the longest the service waits for a reply.
	Timeout time.Duration
}

// Otel holds OpenTelemetry settings.
type Otel struct {
	// Enabled turns tracing (and OTLP log shipping) on.
	Enabled bool
	// ExporterEndpoint is OTEL_EXPORTER_OTLP_ENDPOINT, validated here and
	// read by the SDK. Empty means unset (the SDK default applies).
	ExporterEndpoint string
	// LogShipping is otlp or stdout; only meaningful when Enabled.
	LogShipping string
}

// Load reads the configuration through lookup (pass os.LookupEnv).
// It returns every invalid variable at once.
//
// Call it after .env files are loaded (godotenv/autoload does that in
// package init, before main runs), because lookup sees the process
// environment only.
func Load(lookup func(key string) (string, bool)) (*Config, error) {
	l := &loader{lookup: lookup}

	cfg := &Config{
		Otel: Otel{
			Enabled: l.boolean("OTEL_ENABLED", false),
			ExporterEndpoint: l.optionalURL(
				"OTEL_EXPORTER_OTLP_ENDPOINT",
				"http",
				"https",
			),
			LogShipping: l.oneOf(
				"OTEL_LOG_SHIPPING",
				defaultLogShipping,
				LogShippingOTLP,
				LogShippingStdout,
			),
		},
		MongoDB: MongoDB{
			URI: l.required("MONGODB_URI"),
			Timeout: l.duration(
				"DB_TIMEOUT",
				defaultDBTimeout,
				time.Millisecond,
			),
		},
		LLM: LLM{
			MaxLatency: l.duration(
				"LLM_MAX_LATENCY",
				defaultLLMMaxLatency,
				llm.MinLatency,
			),
			FailureRate: l.ratio("LLM_FAILURE_RATE", 0),
			Timeout: l.duration(
				"LLM_TIMEOUT",
				defaultLLMTimeout,
				time.Millisecond,
			),
		},
		HTTP: HTTP{
			MaxInFlight: l.positive("MAX_IN_FLIGHT", defaultMaxInFlight),
		},
	}

	if err := errors.Join(l.errs...); err != nil {
		return nil, err
	}

	return cfg, nil
}
