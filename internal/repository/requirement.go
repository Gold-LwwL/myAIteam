package repository

import (
	"context"
	"errors"

	"project-center/internal/model"
)

// RequirementRepo stores requirements.
type RequirementRepo struct{ db DBTX }

func NewRequirementRepo(db DBTX) *RequirementRepo { return &RequirementRepo{db: db} }

const requirementColumns = `id, project_id, title, description, status, priority, created_at, updated_at`

// Create inserts a requirement.
func (r *RequirementRepo) Create(ctx context.Context, req *model.Requirement) error {
	now := nowUTC()
	req.CreatedAt = now
	req.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO requirements (id, project_id, title, description, status, priority, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		req.ID, req.ProjectID, req.Title, req.Description, req.Status, req.Priority,
		formatTime(req.CreatedAt), formatTime(req.UpdatedAt))
	return err
}

// Get returns a requirement by id or ErrNotFound.
func (r *RequirementRepo) Get(ctx context.Context, id string) (*model.Requirement, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+requirementColumns+" FROM requirements WHERE id = ?", id)
	req, err := scanRequirement(row)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return req, nil
}

// ListByProject returns requirements of a project ordered by creation time.
func (r *RequirementRepo) ListByProject(ctx context.Context, projectID string) ([]model.Requirement, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+requirementColumns+" FROM requirements WHERE project_id = ? ORDER BY created_at ASC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Requirement
	for rows.Next() {
		req, err := scanRequirement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *req)
	}
	return out, rows.Err()
}

// Update applies non-empty scalar fields and refreshes updated_at.
func (r *RequirementRepo) Update(ctx context.Context, req *model.Requirement) error {
	sets := []string{"updated_at = ?"}
	args := []any{formatTime(nowUTC())}
	if req.Title != "" {
		sets = append(sets, "title = ?"); args = append(args, req.Title)
	}
	if req.Description != "" {
		sets = append(sets, "description = ?"); args = append(args, req.Description)
	}
	if req.Status != "" {
		sets = append(sets, "status = ?"); args = append(args, req.Status)
	}
	if req.Priority != "" {
		sets = append(sets, "priority = ?"); args = append(args, req.Priority)
	}
	if len(sets) == 1 {
		return nil
	}
	args = append(args, req.ID)
	_, err := r.db.ExecContext(ctx, "UPDATE requirements SET "+joinComma(sets)+" WHERE id = ?", args...)
	return err
}

// Delete removes a requirement.
func (r *RequirementRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM requirements WHERE id = ?", id)
	return err
}

func scanRequirement(row interface{ Scan(...any) error }) (*model.Requirement, error) {
	var req model.Requirement
	var createdAt, updatedAt string
	if err := row.Scan(&req.ID, &req.ProjectID, &req.Title, &req.Description, &req.Status,
		&req.Priority, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	if err := parseTime(createdAt, &req.CreatedAt); err != nil {
		return nil, err
	}
	if err := parseTime(updatedAt, &req.UpdatedAt); err != nil {
		return nil, err
	}
	return &req, nil
}