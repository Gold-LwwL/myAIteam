package handlers

import (
	"encoding/json"
	"net/http"
)

type submitReviewRequest struct {
	ProjectID       string   `json:"project_id"`
	TaskID          string   `json:"task_id"`
	ReviewerAgentID string   `json:"reviewer_agent_id"`
	CommitHash      string   `json:"commit_hash"`
	Status          string   `json:"status"`
	Summary         string   `json:"summary"`
	Findings        []string `json:"findings"`
	Approved        bool     `json:"approved"`
}

// SubmitReview records a code review result.
func (h *Handler) SubmitReview(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_APPROVE") {
		permDenied(w, "TASK_APPROVE")
		return
	}
	var req submitReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	review, err := h.Services.Reviews.Submit(r.Context(), serviceSubmitReviewInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, review)
}

// GetReview returns a review by id.
func (h *Handler) GetReview(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	review, err := h.Services.Reviews.Get(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, review)
}

// ListTaskReviews returns the reviews of a task.
func (h *Handler) ListTaskReviews(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	reviews, err := h.Services.Reviews.ListByTask(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, reviews)
}