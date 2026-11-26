// Package handlers contains the HTTP request handlers for Project Center.
package handlers

import (
	"net/http"
	"time"

	"project-center/internal/api/dto"
	"project-center/internal/service"
)

// HealthHandler serves the public health endpoint.
type HealthHandler struct {
	Version   string
	StartedAt time.Time
}

// ServeHTTP returns service health as JSON.
func (h HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dto.WriteJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "project-center",
		"version": h.Version,
		"time":    time.Now().UTC().Format(time.RFC3339Nano),
	})
}

// SystemHandler serves the system info/status endpoints.
type SystemHandler struct {
	Version   string
	StartedAt time.Time
	System    *service.SystemService
}

// ServeHTTP returns service running status, database health and counts.
func (h SystemHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	uptime := time.Since(h.StartedAt).Round(time.Second)
	body := map[string]any{
		"status":      "ok",
		"service":     "project-center",
		"version":     h.Version,
		"started_at":  h.StartedAt.UTC().Format(time.RFC3339Nano),
		"uptime":      uptime.String(),
		"server_addr": r.Header.Get("X-Forwarded-Addr"),
	}
	if h.System != nil {
		status := h.System.Status(r.Context())
		body["database"] = status.Database
		body["counts"] = status.Counts
	}
	dto.WriteJSON(w, http.StatusOK, body)
}
