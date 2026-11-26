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
	TaskID        *string
	TesterAgentID *string
	TestType      string
	Summary       string
	Environment   string
}

// SubmitTestReport records a new test report (status pending).
func (s *TestService) SubmitTestReport(ctx context.Context, in SubmitTestReportInput) (*model.TestReport, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.TestReport, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.TestReport{}, err
		}
		if !testTypes[strings.ToUpper(in.TestType)] {
			return model.TestReport{}, &TxError{"unknown test type"}
		}
		report := model.TestReport{
			ID:           id.New(),
			ProjectID:    in.ProjectID,
			TaskID:       in.TaskID,
			TesterAgentID: in.TesterAgentID,
			TestType:     strings.ToUpper(in.TestType),
			Status:       "pending",
			Summary:      in.Summary,
			Environment:  in.Environment,
		}
		if err := newTestReportRepo(tx).Create(ctx, &report); err != nil {
			return model.TestReport{}, err
		}
		return report, emitEvent(ctx, tx, &in.ProjectID, "TEST_REPORT_SUBMITTED", "TEST_REPORT", report.ID,
			jsonMarshal(map[string]string{"test_type": report.TestType}))
	})
}
