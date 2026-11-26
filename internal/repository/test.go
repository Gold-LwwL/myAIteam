package repository

import (
	"context"
	"errors"
	"time"

	"project-center/internal/model"
)

// TestPlanRepo stores test_plans.
type TestPlanRepo struct{ db DBTX }

func NewTestPlanRepo(db DBTX) *TestPlanRepo { return &TestPlanRepo{db: db} }

const testPlanColumns = `id, project_id, task_id, tester_agent_id, test_type, title, description, status, created_at, updated_at`

// Create inserts a test plan.
func (r *TestPlanRepo) Create(ctx context.Context, p *model.TestPlan) error {
	now := nowUTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO test_plans (id, project_id, task_id, tester_agent_id, test_type, title, description, status, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.ProjectID, ptr(p.TaskID), ptr(p.TesterAgentID), p.TestType, p.Title, p.Description, p.Status,
		formatTime(p.CreatedAt), formatTime(p.UpdatedAt))
	return err
}

// ListByProject returns the test plans of a project.
func (r *TestPlanRepo) ListByProject(ctx context.Context, projectID string) ([]model.TestPlan, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+testPlanColumns+" FROM test_plans WHERE project_id = ? ORDER BY created_at ASC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.TestPlan
	for rows.Next() {
		var p model.TestPlan
		var taskID, tester *string
		var createdAt, updatedAt string
		if err := rows.Scan(&p.ID, &p.ProjectID, &taskID, &tester, &p.TestType, &p.Title, &p.Description,
			&p.Status, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		p.TaskID = taskID
		p.TesterAgentID = tester
		if err := parseTime(createdAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		if err := parseTime(updatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Get returns a test plan by id or ErrNotFound.
func (r *TestPlanRepo) Get(ctx context.Context, id string) (*model.TestPlan, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+testPlanColumns+" FROM test_plans WHERE id = ?", id)
	var p model.TestPlan
	var taskID, tester *string
	var createdAt, updatedAt string
	if err := row.Scan(&p.ID, &p.ProjectID, &taskID, &tester, &p.TestType, &p.Title, &p.Description,
		&p.Status, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	p.TaskID = taskID
	p.TesterAgentID = tester
	if err := parseTime(createdAt, &p.CreatedAt); err != nil {
		return nil, err
	}
	if err := parseTime(updatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

// TestReportRepo stores test_reports.
type TestReportRepo struct{ db DBTX }

func NewTestReportRepo(db DBTX) *TestReportRepo { return &TestReportRepo{db: db} }

const testReportColumns = `id, project_id, task_id, tester_agent_id, test_type, status, summary, environment, started_at, finished_at, created_at`

// Create inserts a test report.
func (r *TestReportRepo) Create(ctx context.Context, rep *model.TestReport) error {
	rep.CreatedAt = nowUTC()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO test_reports (id, project_id, task_id, tester_agent_id, test_type, status, summary, environment, started_at, finished_at, created_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rep.ID, rep.ProjectID, ptr(rep.TaskID), ptr(rep.TesterAgentID), rep.TestType, rep.Status, rep.Summary,
		rep.Environment, fmtPtr(rep.StartedAt), fmtPtr(rep.FinishedAt), formatTime(rep.CreatedAt))
	return err
}

// SetStatus changes a test report status.
func (r *TestReportRepo) SetStatus(ctx context.Context, id, status string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE test_reports SET status = ? WHERE id = ?", status, id)
	return err
}

// Get returns a test report by id or ErrNotFound.
func (r *TestReportRepo) Get(ctx context.Context, id string) (*model.TestReport, error) {
	row := r.db.QueryRowContext(ctx,
		"SELECT "+testReportColumns+", (SELECT COUNT(*) FROM artifacts WHERE test_report_id = ?) FROM test_reports WHERE id = ?",
		id, id)
	var rep model.TestReport
	var taskID, tester, startedAt, finishedAt *string
	var createdAt string
	var count int
	if err := row.Scan(&rep.ID, &rep.ProjectID, &taskID, &tester, &rep.TestType, &rep.Status, &rep.Summary,
		&rep.Environment, &startedAt, &finishedAt, &createdAt, &count); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	rep.TaskID = taskID
	rep.TesterAgentID = tester
	rep.AttachmentCount = count
	if startedAt != nil {
		var ts time.Time
		if err := parseTime(*startedAt, &ts); err != nil {
			return nil, err
		}
		rep.StartedAt = &ts
	}
	if finishedAt != nil {
		var ts time.Time
		if err := parseTime(*finishedAt, &ts); err != nil {
			return nil, err
		}
		rep.FinishedAt = &ts
	}
	if err := parseTime(createdAt, &rep.CreatedAt); err != nil {
		return nil, err
	}
	return &rep, nil
}

// ListByProject returns test reports for a project.
func (r *TestReportRepo) ListByProject(ctx context.Context, projectID string) ([]model.TestReport, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+testReportColumns+" FROM test_reports WHERE project_id = ? ORDER BY created_at ASC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.TestReport
	for rows.Next() {
		var rep model.TestReport
		var taskID, tester, startedAt, finishedAt *string
		var createdAt string
		if err := rows.Scan(&rep.ID, &rep.ProjectID, &taskID, &tester, &rep.TestType, &rep.Status, &rep.Summary,
			&rep.Environment, &startedAt, &finishedAt, &createdAt); err != nil {
			return nil, err
		}
		rep.TaskID = taskID
		rep.TesterAgentID = tester
		if startedAt != nil {
			var ts time.Time
			if err := parseTime(*startedAt, &ts); err != nil {
				return nil, err
			}
			rep.StartedAt = &ts
		}
		if finishedAt != nil {
			var ts time.Time
			if err := parseTime(*finishedAt, &ts); err != nil {
				return nil, err
			}
			rep.FinishedAt = &ts
		}
		if err := parseTime(createdAt, &rep.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rep)
	}
	return out, rows.Err()
}
