package handlers

import (
	"encoding/json"
	"net/http"
)

type createRequirementRequest struct {
	ProjectID   string `json:"project_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	Status      string `json:"status"`
}

type updateRequirementRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
}

// CreateRequirement creates a requirement.
func (h *Handler) CreateRequirement(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req createRequirementRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	requirement, err := h.Services.Requirements.Create(r.Context(), serviceCreateRequirementInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, requirement)
}

// ListRequirements returns the requirements of a project.
func (h *Handler) ListRequirements(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		validationError(w, "project_id is required")
		return
	}
	requirements, err := h.Services.Requirements.ListByProject(r.Context(), projectID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, requirements)
}

// GetRequirement returns a requirement by id.
func (h *Handler) GetRequirement(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	requirement, err := h.Services.Requirements.Get(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, requirement)
}

// UpdateRequirement updates a requirement.
func (h *Handler) UpdateRequirement(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req updateRequirementRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	requirement, err := h.Services.Requirements.Update(r.Context(), idParam(r, "id"), serviceUpdateRequirementInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, requirement)
}

// DeleteRequirement deletes a requirement.
func (h *Handler) DeleteRequirement(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	if err := h.Services.Requirements.Delete(r.Context(), idParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]string{"status": "deleted"})
}