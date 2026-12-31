package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/kasir-barati/golang/internal/chat"
	"github.com/kasir-barati/golang/internal/config"
	"github.com/kasir-barati/golang/internal/logging"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/fx"

	"github.com/kasir-barati/golang/internal/handlers"
)

const (
	idleTimeout       = 60 * time.Second
	readHeaderTimeout = 5 * time.Second
	corsMaxAgeSeconds = 300
)

func NewHTTPRouter(
	cfg *config.Config,
	logger *slog.Logger,
	chats *chat.Service,
	ready handlers.Check,
) chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(
		middleware.StripSlashes,
	) // both /livez and /livez/ are routed to the same handler.
	r.Use(requestLogger(logger))
	r.Use(recoverer(logger))
	r.Use(limitInFlight(cfg.HTTP.MaxInFlight))
	// No middleware.Timeout: a deadline on the request context would override the
	// timeout of the MongoDB client.

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{"http://localhost:3000"},
		AllowedMethods: []string{
			"GET",
			"POST",
			"PUT",
			"DELETE",
			"PATCH",
			"OPTIONS",
		},
		AllowedHeaders: []string{
			"Accept",
			"Authorization",
			"Content-Type",
			"X-CSRF-Token",
		},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           corsMaxAgeSeconds,
	}))

	apiConfig := huma.DefaultConfig("Resilient Chat Service", "1.0.0")
	apiConfig.DocsRenderer = huma.DocsRendererSwaggerUI
	api := humachi.New(r, apiConfig)
	handlers.RouteHealth(api, ready)
	chat.RegisterRoutes(api, chats, logger)

	return r
}

func NewHTTPServer(
	lc fx.Lifecycle,
	r chi.Router,
	logger *slog.Logger,
) *http.Server {
	httpServer := &http.Server{
		Addr:              ":8080",
		Handler:           traced(r),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       0,
		WriteTimeout:      0,
		IdleTimeout:       idleTimeout,
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				if err := httpServer.ListenAndServe(); err != nil &&
					!errors.Is(err, http.ErrServerClosed) {
					logger.ErrorContext(
						ctx,
						"Server error",
						slog.Any(logging.KeyError, err),
					)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.InfoContext(ctx, "Shutting down server")
			return httpServer.Shutdown(ctx)
		},
	})

	return httpServer
}

// traced wraps h so every request gets a span, and continues the caller's trace when it sent a traceparent header.
// It is a no-op until telemetry is enabled, because the global tracer provider is then the SDK's no-op one.
func traced(h http.Handler) http.Handler {
	return otelhttp.NewHandler(
		h,
		"http.server",
		otelhttp.WithFilter(
			func(r *http.Request) bool {
				return r.URL.Path != "/livez" && r.URL.Path != "/readyz"
			},
		),
	)
}
