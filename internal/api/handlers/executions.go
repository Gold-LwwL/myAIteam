package handlers

import (
	"encoding/json"
	"net/http"
)

type createExecutionRequest struct {
	ProjectID        string   `json:"project_id"`
	TaskID           string   `json:"task_id"`
	AgentID          string   `json:"agent_id"`
	ExecutorType     string   `json:"executor_type"`
	Command          string   `json:"command"`
	Args             []string `json:"args"`
	Prompt           string   `json:"prompt"`
	WorkingDirectory string   `json:"working_directory"`
	Env              []string `json:"env"`
}

// CreateExecution records a new external agent process execution.
func (h *Handler) CreateExecution(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "EXECUTION_CREATE") {
		permDenied(w, "EXECUTION_CREATE")
		return
	}
	var req createExecutionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	exec, err := h.Services.Executions.CreateExecution(r.Context(), createExecutionInputFromRequest(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, exec)
}

// ListExecutions returns execution records, optionally filtered by project.
func (h *Handler) ListExecutions(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "EXECUTION_READ") {
		permDenied(w, "EXECUTION_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	var projectPtr *string
	if projectID != "" {
		projectPtr = &projectID
	}
	execs, err := h.Services.Executions.ListExecutions(r.Context(), projectPtr)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, execs)
}

// GetExecution returns an execution by id.
func (h *Handler) GetExecution(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "EXECUTION_READ") {
		permDenied(w, "EXECUTION_READ")
		return
	}
	exec, err := h.Services.Executions.GetExecution(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, exec)
}

// CancelExecution cancels a pending/starting/running execution.
func (h *Handler) CancelExecution(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "EXECUTION_CANCEL") {
		permDenied(w, "EXECUTION_CANCEL")
		return
	}
	exec, err := h.Services.Executions.CancelExecution(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, exec)
}

// GetExecutionLogs returns the captured stdout/stderr file contents.
func (h *Handler) GetExecutionLogs(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "EXECUTION_READ") {
		permDenied(w, "EXECUTION_READ")
		return
	}
	lines, err := h.Services.Executions.GetExecutionLogs(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]any{"lines": lines})
}
