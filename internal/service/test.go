package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// TestService manages test plans and test reports.
type TestService struct {
	db *database.DB
}

func NewTestService(db *database.DB) *TestService { return &TestService{db: db} }

var testTypes = map[string]bool{
	"UNIT": true, "INTEGRATION": true, "WHITEBOX": true,
	"BLACKBOX": true, "REGRESSION": true, "ACCEPTANCE": true,
}

type CreateTestPlanInput struct {
	ProjectID    string
	TaskID       *string
	TesterAgentID *string
	TestType     string
	Title        string
	Description  string
}

// CreatePlan creates a test plan for a project.
func (s *TestService) CreatePlan(ctx context.Context, in CreateTestPlanInput) (*model.TestPlan, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.TestPlan, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.TestPlan{}, err
		}
		if !testTypes[strings.ToUpper(in.TestType)] {
			return model.TestPlan{}, &TxError{"unknown test type"}
		}
		plan := model.TestPlan{
			ID:           id.New(),
			ProjectID:    in.ProjectID,
			TaskID:       in.TaskID,
			TesterAgentID: in.TesterAgentID,
			TestType:     strings.ToUpper(in.TestType),
			Title:        in.Title,
			Description:  in.Description,
			Status:       "pending",
		}
		if err := newTestPlanRepo(tx).Create(ctx, &plan); err != nil {
			return model.TestPlan{}, err
		}
		return plan, emitEvent(ctx, tx, &in.ProjectID, "TEST_PLAN_CREATED", "TEST_PLAN", plan.ID,
			jsonMarshal(map[string]string{"test_type": plan.TestType}))
	})
}

// ListPlans returns the test plans of a project.
func (s *TestService) ListPlans(ctx context.Context, projectID string) ([]model.TestPlan, error) {
	return newTestPlanRepo(s.db).ListByProject(ctx, projectID)
}

// ListReports returns the test reports of a project.
func (s *TestService) ListReports(ctx context.Context, projectID string) ([]model.TestReport, error) {
	return newTestReportRepo(s.db).ListByProject(ctx, projectID)
}

// GetReport returns a test report by id.
func (s *TestService) GetReport(ctx context.Context, id string) (*model.TestReport, error) {
	return newTestReportRepo(s.db).Get(ctx, id)
}

type SubmitTestReportInput struct {
	ProjectID     string
	TaskID            *string
	TesterAgentID     *string
	TestType          string
	Status            string
	Summary           string
	Environment       string
	CreateBugOnFailure bool
	BugTitle          string
	BugDescription    string
}

var testReportStatuses = map[string]bool{
	"pending": true, "running": true, "passed": true, "failed": true, "blocked": true,
}

// SubmitTestReport records a test report. When the status is failed and
// CreateBugOnFailure is set, a Bug linked to the task is created in the same
// transaction.
func (s *TestService) SubmitTestReport(ctx context.Context, in SubmitTestReportInput) (*model.TestReport, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.TestReport, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.TestReport{}, err
		}
		if !testTypes[strings.ToUpper(in.TestType)] {
			return model.TestReport{}, &TxError{"unknown test type"}
		}
		status := strings.ToLower(in.Status)
		if status == "" {
			status = "pending"
		}
		if !testReportStatuses[status] {
			return model.TestReport{}, &TxError{"unknown test report status"}
		}
		if in.TaskID != nil && *in.TaskID != "" {
			if _, err := newTaskRepo(tx).Get(ctx, *in.TaskID); err != nil {
				return model.TestReport{}, err
			}
		}

		report := model.TestReport{
			ID:            id.New(),
			ProjectID:     in.ProjectID,
			TaskID:        in.TaskID,
			TesterAgentID: in.TesterAgentID,
			TestType:      strings.ToUpper(in.TestType),
			Status:        status,
			Summary:       in.Summary,
			Environment:   in.Environment,
		}
		if err := newTestReportRepo(tx).Create(ctx, &report); err != nil {
			return model.TestReport{}, err
		}

		eventType := "TEST_REPORT_SUBMITTED"
		switch status {
		case "passed":
			eventType = "TEST_PASSED"
		case "failed":
			eventType = "TEST_FAILED"
		}

		if status == "failed" && in.CreateBugOnFailure {
			title := in.BugTitle
			if title == "" {
				title = "测试失败：" + report.TestType
			}
			description := in.BugDescription
			if description == "" {
				description = in.Summary
			}
			bug := model.Bug{
				ID:          id.New(),
				ProjectID:   in.ProjectID,
				TaskID:      in.TaskID,
				Title:       title,
				Description: description,
				Severity:    "major",
				Priority:    "normal",
				Status:      string(model.BugOpen),
				Environment: in.Environment,
			}
			if err := newBugRepo(tx).Create(ctx, &bug); err != nil {
				return model.TestReport{}, err
			}
			if err := emitEvent(ctx, tx, &in.ProjectID, "BUG_CREATED", "BUG", bug.ID, jsonMarshal(bug)); err != nil {
				return model.TestReport{}, err
			}
		}

		// A passing acceptance test completes the associated task: acceptance
		// is what turns "tested" into "accepted".
		if status == "passed" && report.TestType == "ACCEPTANCE" && report.TaskID != nil && *report.TaskID != "" {
			if err := newTaskRepo(tx).SetCompleted(ctx, *report.TaskID); err != nil {
				return model.TestReport{}, err
			}
			if err := emitEvent(ctx, tx, &in.ProjectID, "TASK_COMPLETED", "TASK", *report.TaskID,
				jsonMarshal(map[string]string{"via": "ACCEPTANCE"})); err != nil {
				return model.TestReport{}, err
			}
		}

		return report, emitEvent(ctx, tx, &in.ProjectID, eventType, "TEST_REPORT", report.ID,
			jsonMarshal(map[string]string{"test_type": report.TestType, "status": report.Status}))
	})
}

// UpdateReportStatus changes a test report status (e.g. running -> passed/failed).
func (s *TestService) UpdateReportStatus(ctx context.Context, id, status string) (*model.TestReport, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.TestReport, error) {
		report, err := newTestReportRepo(tx).Get(ctx, id)
		if err != nil {
			return model.TestReport{}, err
		}
		status = strings.ToLower(status)
		if !testReportStatuses[status] {
			return model.TestReport{}, &TxError{"unknown test report status"}
		}
		if err := newTestReportRepo(tx).SetStatus(ctx, id, status); err != nil {
			return model.TestReport{}, err
		}
		report.Status = status
		eventType := "TEST_REPORT_UPDATED"
		switch status {
		case "passed":
			eventType = "TEST_PASSED"
		case "failed":
			eventType = "TEST_FAILED"
		}
		return *report, emitEvent(ctx, tx, &report.ProjectID, eventType, "TEST_REPORT", id,
			jsonMarshal(map[string]string{"status": status}))
	})
}
