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
