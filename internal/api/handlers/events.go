package handlers

import (
	"net/http"
)

// ListEvents returns events filtered by project and event type.
func (h *Handler) ListEvents(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	eventType := r.URL.Query().Get("event_type")
	var projectPtr *string
	if projectID != "" {
		projectPtr = &projectID
	}
	events, err := h.Services.Events.List(r.Context(), projectPtr, eventType)
	if err != nil {
		writeError(w, err)
		return
	}
	limit, offset := pageParams(r)
	respondOK(w, paginate(events, limit, offset))
}

// PendingEvents returns events not yet acknowledged.
func (h *Handler) PendingEvents(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	events, err := h.Services.Events.Pending(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, events)
}

// AckEvent marks an event processed.
func (h *Handler) AckEvent(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	if err := h.Services.Events.Ack(r.Context(), idParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]string{"status": "acknowledged"})
}
