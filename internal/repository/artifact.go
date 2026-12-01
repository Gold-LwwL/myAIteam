package repository

import (
	"context"
	"errors"

	"project-center/internal/model"
)

// ArtifactRepo stores the artifacts table.
type ArtifactRepo struct{ db DBTX }

func NewArtifactRepo(db DBTX) *ArtifactRepo { return &ArtifactRepo{db: db} }

// Create inserts an artifact record.
func (r *ArtifactRepo) Create(ctx context.Context, a *model.Artifact) error {
	a.CreatedAt = nowUTC()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO artifacts (id, project_id, test_report_id, bug_id, task_id, artifact_type, filename, stored_path, size_bytes, content_type, created_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, ptr(a.ProjectID), ptr(a.TestReportID), ptr(a.BugID), ptr(a.TaskID),
		a.ArtifactType, a.Filename, a.StoredPath, a.SizeBytes, a.ContentType, formatTime(a.CreatedAt))
	return err
}

// Get returns an artifact by id or ErrNotFound.
func (r *ArtifactRepo) Get(ctx context.Context, id string) (*model.Artifact, error) {
	row := r.db.QueryRowContext(ctx,
		"SELECT id, project_id, test_report_id, bug_id, task_id, artifact_type, filename, stored_path, size_bytes, content_type, created_at FROM artifacts WHERE id = ?", id)
	var a model.Artifact
	var projectID, reportID, bugID, taskID *string
	var createdAt string
	if err := row.Scan(&a.ID, &projectID, &reportID, &bugID, &taskID, &a.ArtifactType, &a.Filename,
		&a.StoredPath, &a.SizeBytes, &a.ContentType, &createdAt); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	a.ProjectID = projectID
	a.TestReportID = reportID
	a.BugID = bugID
	a.TaskID = taskID
	if err := parseTime(createdAt, &a.CreatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}

// ListByReport returns artifacts attached to a test report.
func (r *ArtifactRepo) ListByReport(ctx context.Context, testReportID string) ([]model.Artifact, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, project_id, test_report_id, bug_id, task_id, artifact_type, filename, stored_path, size_bytes, content_type, created_at FROM artifacts WHERE test_report_id = ? ORDER BY created_at ASC", testReportID)
	if err != nil {
		return nil, err
	}
	return scanArtifactRows(rows)
}

// ListByBug returns artifacts attached to a bug.
func (r *ArtifactRepo) ListByBug(ctx context.Context, bugID string) ([]model.Artifact, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, project_id, test_report_id, bug_id, task_id, artifact_type, filename, stored_path, size_bytes, content_type, created_at FROM artifacts WHERE bug_id = ? ORDER BY created_at ASC", bugID)
	if err != nil {
		return nil, err
	}
	return scanArtifactRows(rows)
}

// ListByTask returns artifacts attached to a task.
func (r *ArtifactRepo) ListByTask(ctx context.Context, taskID string) ([]model.Artifact, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, project_id, test_report_id, bug_id, task_id, artifact_type, filename, stored_path, size_bytes, content_type, created_at FROM artifacts WHERE task_id = ? ORDER BY created_at ASC", taskID)
	if err != nil {
		return nil, err
	}
	return scanArtifactRows(rows)
}

func scanArtifactRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close() error
}) ([]model.Artifact, error) {
	var out []model.Artifact
	for rows.Next() {
		var a model.Artifact
		var projectID, reportID, bugID, taskID *string
		var createdAt string
		if err := rows.Scan(&a.ID, &projectID, &reportID, &bugID, &taskID, &a.ArtifactType, &a.Filename,
			&a.StoredPath, &a.SizeBytes, &a.ContentType, &createdAt); err != nil {
			return nil, err
		}
		a.ProjectID = projectID
		a.TestReportID = reportID
		a.BugID = bugID
		a.TaskID = taskID
		if err := parseTime(createdAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
