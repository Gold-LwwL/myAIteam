// Package handlers contains the HTTP request handlers for Project Center.
package handlers

import (
	"net/http"
	"time"

	"project-center/internal/api/dto"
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
}

// ServeHTTP returns service running status as JSON.
func (h SystemHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	uptime := time.Since(h.StartedAt).Round(time.Second)
	dto.WriteJSON(w, http.StatusOK, map[string]any{
		"status":       "ok",
		"service":      "project-center",
		"version":      h.Version,
		"started_at":   h.StartedAt.UTC().Format(time.RFC3339Nano),
		"uptime":       uptime.String(),
		"server_addr":  r.Header.Get("X-Forwarded-Addr"),
	})
}
