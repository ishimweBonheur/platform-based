package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpointsCheckTheirDependencies(t *testing.T) {
	called := map[string]bool{}
	checks := Checks{
		Database: func(context.Context) error { called["db"] = true; return nil },
		Redis:    func(context.Context) error { called["redis"] = true; return nil },
		Kafka:    func(context.Context) error { called["kafka"] = true; return nil },
	}
	router := NewRouter(checks, []string{"http://localhost:5174"}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, endpoint := range []string{"/health/db", "/health/redis", "/health/kafka"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, endpoint, nil))
		if response.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", endpoint, response.Code, http.StatusOK)
		}
	}
	for _, dependency := range []string{"db", "redis", "kafka"} {
		if !called[dependency] {
			t.Errorf("%s health check was not called", dependency)
		}
	}
}

func TestHealthEndpointReportsUnavailableDependency(t *testing.T) {
	router := NewRouter(Checks{
		Database: func(context.Context) error { return errors.New("database unavailable") },
		Redis:    func(context.Context) error { return nil },
		Kafka:    func(context.Context) error { return nil },
	}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/db", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/db status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
	if response.Body.String() != "{\"checks\":{\"db\":\"unavailable\"},\"status\":\"unavailable\"}\n" {
		t.Fatalf("unexpected health response: %s", response.Body.String())
	}
}
