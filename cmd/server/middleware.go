package main

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/kasir-barati/golang/internal/logging"
)

// Seconds a rejected client is told to wait.
const retryAfterSeconds = "1"

// requestLogger logs one line per request.
// It must run inside otelhttp so the record carries the trace and span IDs.
func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()

			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}

			logger.InfoContext(
				r.Context(),
				"request completed",
				slog.String(
					logging.KeyRequestID,
					middleware.GetReqID(
						r.Context(),
					), // What Chi has, different from trace ID
				),
				slog.String(logging.KeyMethod, r.Method),
				slog.String(logging.KeyPath, r.URL.Path),
				slog.Int(logging.KeyStatus, status),
				slog.Int(logging.KeyBytes, ww.BytesWritten()),
				slog.Duration(logging.KeyDuration, time.Since(start)),
			)
		})
	}
}

// recoverer turns a panic into a 500 and keeps the process running.
func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer recoverPanic(logger, w, r)
			next.ServeHTTP(w, r)
		})
	}
}

// recoverPanic must be deferred itself, or recover returns nil.
func recoverPanic(logger *slog.Logger, w http.ResponseWriter, r *http.Request) {
	value := recover() //nolint:revive // recoverer defers this function
	if value == nil {
		return
	}
	// The way for a handler to abort its response on purpose.
	if err, ok := value.(error); ok && errors.Is(err, http.ErrAbortHandler) {
		panic(value)
	}
	logger.ErrorContext(
		r.Context(),
		"Recovered from a panic",
		slog.Any(logging.KeyError, value),
		slog.String(logging.KeyStack, string(debug.Stack())),
	)
	w.WriteHeader(http.StatusInternalServerError)
}

// limitInFlight answers 503 to /api requests over limit. Health checks are
// never limited, so a busy pod is not restarted.
func limitInFlight(limit int) func(http.Handler) http.Handler {
	slots := make(chan struct{}, limit)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, "/api/") {
				next.ServeHTTP(w, r)

				return
			}

			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				next.ServeHTTP(w, r)
			default:
				w.Header().Set("Retry-After", retryAfterSeconds)
				http.Error(
					w,
					"too many requests in flight",
					http.StatusServiceUnavailable,
				)
			}
		})
	}
}
