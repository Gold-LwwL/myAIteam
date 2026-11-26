package handlers

import (
	"encoding/json"
	"net/http"

	"project-center/internal/service"
)

type autoAssignRequest struct {
	ProjectID string   `json:"project_id"`
	Role      string   `json:"role"`
	AgentIDs  []string `json:"agent_ids"`
}

// ListReadyTasks returns pending, dependency-ready tasks for a project.
func (h *Handler) ListReadyTasks(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		validationError(w, "project_id is required")
		return
	}
	tasks, err := h.Services.Scheduler.ListReadyTasks(r.Context(), projectID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, tasks)
}

// AutoAssign assigns one ready task to a candidate agent.
func (h *Handler) AutoAssign(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_ASSIGN") {
		permDenied(w, "TASK_ASSIGN")
		return
	}
	var req autoAssignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	assigned, err := h.Services.Scheduler.AutoAssign(r.Context(), service.AutoAssignInput{
		ProjectID: req.ProjectID, Role: req.Role, AgentIDs: req.AgentIDs,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, assigned)
}