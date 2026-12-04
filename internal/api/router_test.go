package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"project-center/internal/api/handlers"
	"project-center/internal/logging"
)

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	require := func(next http.Handler) http.Handler { return next }
	h := &handlers.Handler{Services: &handlers.Services{}}
	return NewRouter(logging.New("info", "json"), Deps{Version: "test", StartedAt: time.Now()}, require, h, nil, nil)
}

func TestHealthEndpoint(t *testing.T) {
	h := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %v, want ok", body["status"])
	}
	if body["service"] != "project-center" {
		t.Fatalf("service = %v, want project-center", body["service"])
	}
	if body["version"] != "test" {
		t.Fatalf("version = %v, want test", body["version"])
	}
}

func TestSystemInfoEndpoint(t *testing.T) {
	h := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/info", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode system info response: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %v, want ok", body["status"])
	}
}
