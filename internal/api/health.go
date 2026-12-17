package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type healthHandler struct {
	checks Checks
}

func newHealthHandler(checks Checks) healthHandler {
	return healthHandler{checks: checks}
}

func (h healthHandler) all(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, []string{"db", "redis", "kafka"})
}

func (h healthHandler) database(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, []string{"db"})
}

func (h healthHandler) redis(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, []string{"redis"})
}

func (h healthHandler) kafka(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, []string{"kafka"})
}

func (h healthHandler) respond(w http.ResponseWriter, r *http.Request, names []string) {
	checks := make(map[string]string, len(names))
	statusCode := http.StatusOK
	for _, name := range names {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		err := h.check(name, ctx)
		cancel()
		if err != nil {
			checks[name] = "unavailable"
			statusCode = http.StatusServiceUnavailable
		} else {
			checks[name] = "ok"
		}
	}

	status := "ok"
	if statusCode != http.StatusOK {
		status = "unavailable"
	}
	writeJSON(w, statusCode, map[string]any{
		"status": status,
		"checks": checks,
	})
}

func (h healthHandler) check(name string, ctx context.Context) error {
	switch name {
	case "db":
		return h.checks.Database(ctx)
	case "redis":
		return h.checks.Redis(ctx)
	case "kafka":
		return h.checks.Kafka(ctx)
	default:
		return http.ErrNotSupported
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(body)
}
