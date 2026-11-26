package handlers

import (
	"encoding/json"
	"net/http"
)

type createTestPlanRequest struct {
	ProjectID     string `json:"project_id"`
	TaskID        string `json:"task_id"`
	TesterAgentID string `json:"tester_agent_id"`
	TestType      string `json:"test_type"`
	Title         string `json:"title"`
	Description   string `json:"description"`
}

type submitTestReportRequest struct {
	ProjectID          string `json:"project_id"`
	TaskID             string `json:"task_id"`
	TesterAgentID      string `json:"tester_agent_id"`
	TestType           string `json:"test_type"`
	Status             string `json:"status"`
	Summary            string `json:"summary"`
	Environment        string `json:"environment"`
	CreateBugOnFailure bool   `json:"create_bug_on_failure"`
	BugTitle           string `json:"bug_title"`
	BugDescription     string `json:"bug_description"`
}

// CreateTestPlan creates a test plan.
func (h *Handler) CreateTestPlan(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_SUBMIT") {
		permDenied(w, "TEST_SUBMIT")
		return
	}
	var req createTestPlanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	plan, err := h.Services.Tests.CreatePlan(r.Context(), serviceCreateTestPlanInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, plan)
}

// ListTestPlans returns the test plans of a project.
func (h *Handler) ListTestPlans(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_READ") {
		permDenied(w, "TEST_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	plans, err := h.Services.Tests.ListPlans(r.Context(), projectID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, plans)
}

// SubmitTestReport submits a new test report.
func (h *Handler) SubmitTestReport(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_SUBMIT") {
		permDenied(w, "TEST_SUBMIT")
		return
	}
	var req submitTestReportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	report, err := h.Services.Tests.SubmitTestReport(r.Context(), submitTestReportInputFromRequest(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, report)
}

// ListTestReports returns the test reports of a project.
func (h *Handler) ListTestReports(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_READ") {
		permDenied(w, "TEST_READ")
		return
	}
	projectID := r.URL.Query().Get("project_id")
	reports, err := h.Services.Tests.ListReports(r.Context(), projectID)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, reports)
}

// GetTestReport returns a test report by id.
func (h *Handler) GetTestReport(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_READ") {
		permDenied(w, "TEST_READ")
		return
	}
	report, err := h.Services.Tests.GetReport(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, report)
}

type updateTestReportStatusRequest struct {
	Status string `json:"status"`
}

// UpdateTestReportStatus updates a test report status (running/passed/failed/...).
func (h *Handler) UpdateTestReportStatus(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TEST_SUBMIT") {
		permDenied(w, "TEST_SUBMIT")
		return
	}
	var req updateTestReportStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	report, err := h.Services.Tests.UpdateReportStatus(r.Context(), idParam(r, "id"), req.Status)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, report)
}
