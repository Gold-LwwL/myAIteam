package handlers

import (
	"encoding/json"
	"net/http"
)

type createBugRequest struct {
	ProjectID         string  `json:"project_id"`
	TaskID            string  `json:"task_id"`
	Title             string  `json:"title"`
	Description       string  `json:"description"`
	Severity          string  `json:"severity"`
	Priority          string  `json:"priority"`
	ReporterAgentID   *string `json:"reporter_agent_id"`
	AssignedAgentID   *string `json:"assigned_agent_id"`
	ReproductionSteps string  `json:"reproduction_steps"`
	ExpectedResult    string  `json:"expected_result"`
	ActualResult      string  `json:"actual_result"`
	Environment       string  `json:"environment"`
}

type updateBugRequest struct {
	Title             *string `json:"title"`
	Description       *string `json:"description"`
	Severity          *string `json:"severity"`
	Priority          *string `json:"priority"`
	TaskID            *string `json:"task_id"`
	ReproductionSteps *string `json:"reproduction_steps"`
	ExpectedResult    *string `json:"expected_result"`
	ActualResult      *string `json:"actual_result"`
	Environment       *string `json:"environment"`
}

// CreateBug creates a bug report.
func (h *Handler) CreateBug(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_CREATE") {
		permDenied(w, "BUG_CREATE")
		return
	}
	var req createBugRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	bug, err := h.Services.Bugs.Create(r.Context(), createBugInputFromRequest(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, bug)
}

// ListBugs returns bugs, optionally filtered by project and status.
func (h *Handler) ListBugs(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_READ") {
		permDenied(w, "BUG_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	status := r.URL.Query().Get("status")
	var projectPtr *string
	if projectID != "" {
		projectPtr = &projectID
	}
	bugs, err := h.Services.Bugs.List(r.Context(), projectPtr, status)
	if err != nil {
		writeError(w, err)
		return
	}
	limit, offset := pageParams(r)
	respondOK(w, paginate(bugs, limit, offset))
}

// GetBug returns a bug by id.
func (h *Handler) GetBug(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_READ") {
		permDenied(w, "BUG_READ")
		return
	}
	bug, err := h.Services.Bugs.Get(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, bug)
}

// UpdateBug updates a bug.
func (h *Handler) UpdateBug(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_UPDATE") {
		permDenied(w, "BUG_UPDATE")
		return
	}
	var req updateBugRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	bug, err := h.Services.Bugs.Update(r.Context(), idParam(r, "id"), serviceUpdateBugInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, bug)
}

// AssignBug assigns a bug to an agent.
func (h *Handler) AssignBug(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_UPDATE") {
		permDenied(w, "BUG_UPDATE")
		return
	}
	var req assignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	bug, err := h.Services.Bugs.Assign(r.Context(), idParam(r, "id"), req.AgentID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, bug)
}

// FixBug marks a bug fixed.
func (h *Handler) FixBug(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_UPDATE") {
		permDenied(w, "BUG_UPDATE")
		return
	}
	bug, err := h.Services.Bugs.Fix(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, bug)
}

// VerifyBug verifies a fixed bug.
func (h *Handler) VerifyBug(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_UPDATE") {
		permDenied(w, "BUG_UPDATE")
		return
	}
	bug, err := h.Services.Bugs.Verify(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, bug)
}

// ReopenBug reopens a bug.
func (h *Handler) ReopenBug(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "BUG_UPDATE") {
		permDenied(w, "BUG_UPDATE")
		return
	}
	bug, err := h.Services.Bugs.Reopen(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, bug)
}
