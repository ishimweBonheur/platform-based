package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"platform-based/internal/middleware"
)

type Checks struct {
	Database func(context.Context) error
	Redis    func(context.Context) error
	Kafka    func(context.Context) error
}

func NewRouter(checks Checks, allowedOrigins []string, logger *slog.Logger) http.Handler {
	router := chi.NewRouter()
	router.Use(chimiddleware.RequestID)
	router.Use(middleware.CORS(allowedOrigins))
	router.Use(middleware.Recoverer(logger))
	router.Use(chimiddleware.Timeout(10 * time.Second))
	router.Use(middleware.RateLimit())
	router.Use(middleware.AccessLog(logger))

	health := newHealthHandler(checks)
	router.Get("/swagger/", swaggerUI)
	router.Get("/openapi.yaml", openAPISpec)
	router.Get("/health", health.all)
	router.Get("/health/db", health.database)
	router.Get("/health/redis", health.redis)
	router.Get("/health/kafka", health.kafka)
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	})
	return router
}
