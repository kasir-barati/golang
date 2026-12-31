package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kasir-barati/golang/internal/logging"
)

func TestRequestLogger(t *testing.T) {
	tests := map[string]struct {
		handler http.HandlerFunc
		status  int
		bytes   int
	}{
		"should log an explicit status": {
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusTeapot)
			},
			status: http.StatusTeapot,
		},
		"should log 200 when only a body is written": {
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, err := w.Write([]byte("hello"))
				assert.NoError(t, err)
			},
			status: http.StatusOK,
			bytes:  5,
		},
		"should log 200 when nothing is written": {
			handler: func(_ http.ResponseWriter, _ *http.Request) {},
			status:  http.StatusOK,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&out, nil))
			req := httptest.NewRequestWithContext(
				t.Context(), http.MethodPost, "/things", http.NoBody,
			)

			requestLogger(logger)(tt.handler).
				ServeHTTP(httptest.NewRecorder(), req)

			var record map[string]any
			require.NoError(t, json.Unmarshal(out.Bytes(), &record))
			assert.Equal(t, http.MethodPost, record[logging.KeyMethod])
			assert.Equal(t, "/things", record[logging.KeyPath])
			assert.EqualValues(t, tt.status, record[logging.KeyStatus])
			assert.EqualValues(t, tt.bytes, record[logging.KeyBytes])
		})
	}
}

func TestRecoverer(t *testing.T) {
	t.Run("should answer 500 and log the panic", func(t *testing.T) {
		var out bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&out, nil))
		h := recoverer(logger)(http.HandlerFunc(
			func(http.ResponseWriter, *http.Request) { panic("kaboom") },
		))

		rec := serve(t, h, http.MethodGet, "/api/v1/chats", nil)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, out.String(), "kaboom")
	})
}

func TestLimitInFlight(t *testing.T) {
	t.Run("should reject /api requests over the limit", func(t *testing.T) {
		entered, release := make(chan struct{}), make(chan struct{})
		h := limitInFlight(1)(http.HandlerFunc(
			func(_ http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/slow" {
					close(entered)
					<-release
				}
			},
		))
		done := make(chan struct{})
		go func() {
			defer close(done)
			serve(t, h, http.MethodGet, "/api/slow", nil)
		}()
		<-entered

		rejected := serve(t, h, http.MethodGet, "/api/other", nil)
		health := serve(t, h, http.MethodGet, "/livez", nil)
		close(release)
		<-done
		after := serve(t, h, http.MethodGet, "/api/other", nil)

		assert.Equal(t, http.StatusServiceUnavailable, rejected.Code)
		assert.Equal(t, "1", rejected.Header().Get("Retry-After"))
		assert.Equal(t, http.StatusOK, health.Code)
		assert.Equal(t, http.StatusOK, after.Code)
	})
}
