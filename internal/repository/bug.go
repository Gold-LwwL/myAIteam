package repository

import (
	"context"
	"errors"
	"time"

	"project-center/internal/model"
)

// BugRepo stores the bugs table.
type BugRepo struct {
	db DBTX
}

func NewBugRepo(db DBTX) *BugRepo { return &BugRepo{db: db} }

const bugColumns = `id, project_id, task_id, title, description, severity, priority, status, reporter_agent_id, assigned_agent_id, reproduction_steps, expected_result, actual_result, environment, created_at, updated_at, resolved_at`

func scanBug(row interface{ Scan(...any) error }, b *model.Bug) error {
	var taskID, reporter, assigned, resolvedAt *string
	var createdAt, updatedAt string
	if err := row.Scan(
		&b.ID, &b.ProjectID, &taskID, &b.Title, &b.Description, &b.Severity, &b.Priority, &b.Status,
		&reporter, &assigned, &b.ReproductionSteps, &b.ExpectedResult, &b.ActualResult, &b.Environment,
		&createdAt, &updatedAt, &resolvedAt,
	); err != nil {
		return err
	}
	b.TaskID = taskID
	b.ReporterAgentID = reporter
	b.AssignedAgentID = assigned
	if resolvedAt != nil {
		var ts time.Time
		if err := parseTime(*resolvedAt, &ts); err != nil {
			return err
		}
		b.ResolvedAt = &ts
	}
	if err := parseTime(createdAt, &b.CreatedAt); err != nil {
		return err
	}
	return parseTime(updatedAt, &b.UpdatedAt)
}

// Create inserts a bug. The caller must generate the bug id.
func (r *BugRepo) Create(ctx context.Context, b *model.Bug) error {
	now := nowUTC()
	b.CreatedAt = now
	b.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO bugs (id, project_id, task_id, title, description, severity, priority, status, reporter_agent_id, assigned_agent_id, reproduction_steps, expected_result, actual_result, environment, created_at, updated_at, resolved_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.ProjectID, ptr(b.TaskID), b.Title, b.Description, b.Severity, b.Priority, b.Status,
		ptr(b.ReporterAgentID), ptr(b.AssignedAgentID), b.ReproductionSteps, b.ExpectedResult, b.ActualResult, b.Environment,
		formatTime(b.CreatedAt), formatTime(b.UpdatedAt), fmtPtr(b.ResolvedAt))
	return err
}

// Get returns a bug by id, or ErrNotFound.
func (r *BugRepo) Get(ctx context.Context, id string) (*model.Bug, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+bugColumns+" FROM bugs WHERE id = ?", id)
	var b model.Bug
	if err := scanBug(row, &b); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &b, nil
}

// ListByProject returns all bugs for a project ordered by creation time.
func (r *BugRepo) ListByProject(ctx context.Context, projectID string) ([]model.Bug, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+bugColumns+" FROM bugs WHERE project_id = ? ORDER BY created_at ASC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Bug
	for rows.Next() {
		var b model.Bug
		if err := scanBug(rows, &b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Update applies non-zero scalar fields and refreshes updated_at.
func (r *BugRepo) Update(ctx context.Context, b *model.Bug) error {
	sets := []string{"updated_at = ?"}
	args := []any{formatTime(nowUTC())}
	if b.Description != "" {
		sets = append(sets, "description = ?"); args = append(args, b.Description)
	}
	if b.Severity != "" {
		sets = append(sets, "severity = ?"); args = append(args, b.Severity)
	}
	if b.Priority != "" {
		sets = append(sets, "priority = ?"); args = append(args, b.Priority)
	}
	if b.Status != "" {
		sets = append(sets, "status = ?"); args = append(args, b.Status)
	}
	if b.ReproductionSteps != "" {
		sets = append(sets, "reproduction_steps = ?"); args = append(args, b.ReproductionSteps)
	}
	if b.ExpectedResult != "" {
		sets = append(sets, "expected_result = ?"); args = append(args, b.ExpectedResult)
	}
	if b.ActualResult != "" {
		sets = append(sets, "actual_result = ?"); args = append(args, b.ActualResult)
	}
	if b.Environment != "" {
		sets = append(sets, "environment = ?"); args = append(args, b.Environment)
	}
	if b.TaskID != nil {
		sets = append(sets, "task_id = ?"); args = append(args, *b.TaskID)
	}
	if len(sets) > 1 {
		args = append(args, b.ID)
		_, err := r.db.ExecContext(ctx, "UPDATE bugs SET "+joinComma(sets)+" WHERE id = ?", args...)
		return err
	}
	return nil
}

// Assign assigns a bug to an agent.
func (r *BugRepo) Assign(ctx context.Context, id string, agentID string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE bugs SET assigned_agent_id = ?, status = 'assigned', updated_at = ? WHERE id = ?",
		agentID, formatTime(nowUTC()), id)
	return err
}

// List returns bugs optionally filtered by project and status.
func (r *BugRepo) List(ctx context.Context, projectID *string, status string) ([]model.Bug, error) {
	query := "SELECT " + bugColumns + " FROM bugs WHERE 1 = 1"
	args := []any{}
	if projectID != nil {
		query += " AND project_id = ?"
		args = append(args, *projectID)
	}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY created_at ASC, id ASC"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Bug
	for rows.Next() {
		var b model.Bug
		if err := scanBug(rows, &b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SetStatus changes a bug status and refreshes updated_at.
func (r *BugRepo) SetStatus(ctx context.Context, id string, status model.BugStatus) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE bugs SET status = ?, updated_at = ? WHERE id = ?",
		string(status), formatTime(nowUTC()), id)
	return err
}

// SetResolved marks a bug as resolved at the given time.
func (r *BugRepo) SetResolved(ctx context.Context, id string, status model.BugStatus) error {
	now := nowUTC()
	_, err := r.db.ExecContext(ctx,
		"UPDATE bugs SET status = ?, resolved_at = ?, updated_at = ? WHERE id = ?",
		string(status), formatTime(now), formatTime(now), id)
	return err
}
