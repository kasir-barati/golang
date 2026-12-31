package main

import (
	"bytes"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"

	"github.com/kasir-barati/golang/internal/logging"
)

type hookRecorder struct{ hooks []fx.Hook }

func (r *hookRecorder) Append(hook fx.Hook) {
	r.hooks = append(r.hooks, hook)
}

func serve(
	t *testing.T,
	h http.Handler,
	method, path string,
	header http.Header,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(
		t.Context(),
		method,
		path,
		http.NoBody,
	)
	maps.Copy(req.Header, header)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestHTTPRouter(t *testing.T) {
	router := NewHTTPRouter(slog.New(slog.DiscardHandler), nil)
	preflight := func(t *testing.T, origin string) http.Header {
		t.Helper()

		return serve(t, router, http.MethodOptions, "/livez", http.Header{
			"Origin":                        {origin},
			"Access-Control-Request-Method": {http.MethodPost},
		}).Header()
	}
	routes := map[string]struct {
		path   string
		status int
		body   string
	}{
		"should answer /livez":  {"/livez", http.StatusOK, "ok"},
		"should answer /readyz": {"/readyz/", http.StatusOK, "ok"},
		"should return 404 for an unknown path": {
			"/unknown", http.StatusNotFound, "404 page not found\n",
		},
	}
	for name, tt := range routes {
		t.Run(name, func(t *testing.T) {
			rec := serve(t, router, http.MethodGet, tt.path, nil)

			assert.Equal(t, tt.status, rec.Code)
			assert.Equal(t, tt.body, rec.Body.String())
		})
	}

	t.Run("should serve Swagger UI at /docs", func(t *testing.T) {
		rec := serve(t, router, http.MethodGet, "/docs", nil)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "swagger-ui")
	})

	t.Run("should log the request ID", func(t *testing.T) {
		var out bytes.Buffer
		logged := NewHTTPRouter(
			slog.New(slog.NewTextHandler(&out, nil)),
			nil,
		)

		serve(t, logged, http.MethodGet, "/livez", http.Header{
			"X-Request-Id": {"abc123"},
		})

		assert.Contains(t, out.String(), logging.KeyRequestID+"=abc123")
	})

	t.Run("should allow a listed origin", func(t *testing.T) {
		const origin = "http://localhost:3000"

		header := preflight(t, origin)

		assert.Equal(t, origin, header.Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "true", header.Get("Access-Control-Allow-Credentials"))
	})

	t.Run("should reject an unlisted origin", func(t *testing.T) {
		header := preflight(t, "http://evil.example")

		assert.Empty(t, header.Get("Access-Control-Allow-Origin"))
	})
}

func TestTraced(t *testing.T) {
	t.Run("should create spans for everything but probes", func(t *testing.T) {
		spans := tracetest.NewSpanRecorder()
		otel.SetTracerProvider(
			sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		)
		t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
		h := traced(http.NotFoundHandler())

		serve(t, h, http.MethodGet, "/livez", nil)
		serve(t, h, http.MethodGet, "/readyz", nil)
		require.Empty(t, spans.Ended())

		serve(t, h, http.MethodGet, "/docs", nil)
		assert.Len(t, spans.Ended(), 1)
	})
}

func TestHTTPServer(t *testing.T) {
	t.Run(
		"should listen on 8080 and shut down with the app",
		func(t *testing.T) {
			lc := &hookRecorder{}

			server := NewHTTPServer(lc, nil, slog.New(slog.DiscardHandler))

			assert.Equal(t, ":8080", server.Addr)
			assert.Equal(t, idleTimeout, server.IdleTimeout)
			assert.Equal(t, readHeaderTimeout, server.ReadHeaderTimeout)
			require.Len(t, lc.hooks, 1)
			// OnStart is not run: it would bind the real port.
			assert.NoError(t, lc.hooks[0].OnStop(t.Context()))
		},
	)
}
