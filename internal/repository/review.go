package repository

import (
	"context"
	"errors"

	"project-center/internal/model"
)

// ReviewRepo stores code reviews.
type ReviewRepo struct{ db DBTX }

func NewReviewRepo(db DBTX) *ReviewRepo { return &ReviewRepo{db: db} }

const reviewColumns = `id, project_id, task_id, reviewer_agent_id, status, commit_hash, summary, findings, created_at, updated_at`

// Create inserts a review.
func (r *ReviewRepo) Create(ctx context.Context, rev *model.Review) error {
	now := nowUTC()
	rev.CreatedAt = now
	rev.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO reviews (id, project_id, task_id, reviewer_agent_id, status, commit_hash, summary, findings, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.ID, rev.ProjectID, ptr(rev.TaskID), ptr(rev.ReviewerAgentID), rev.Status, rev.CommitHash,
		rev.Summary, rev.Findings, formatTime(rev.CreatedAt), formatTime(rev.UpdatedAt))
	return err
}

// Get returns a review by id or ErrNotFound.
func (r *ReviewRepo) Get(ctx context.Context, id string) (*model.Review, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+reviewColumns+" FROM reviews WHERE id = ?", id)
	rev, err := scanReview(row)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rev, nil
}

// ListByTask returns reviews for a task ordered by creation time.
func (r *ReviewRepo) ListByTask(ctx context.Context, taskID string) ([]model.Review, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+reviewColumns+" FROM reviews WHERE task_id = ? ORDER BY created_at ASC", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Review
	for rows.Next() {
		rev, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rev)
	}
	return out, rows.Err()
}

// ListByProject returns reviews for a project ordered by creation time.
func (r *ReviewRepo) ListByProject(ctx context.Context, projectID string) ([]model.Review, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+reviewColumns+" FROM reviews WHERE project_id = ? ORDER BY created_at ASC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Review
	for rows.Next() {
		rev, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rev)
	}
	return out, rows.Err()
}

func scanReview(row interface{ Scan(...any) error }) (*model.Review, error) {
	var rev model.Review
	var taskID, reviewer *string
	var createdAt, updatedAt string
	if err := row.Scan(&rev.ID, &rev.ProjectID, &taskID, &reviewer, &rev.Status, &rev.CommitHash,
		&rev.Summary, &rev.Findings, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	rev.TaskID = taskID
	rev.ReviewerAgentID = reviewer
	if err := parseTime(createdAt, &rev.CreatedAt); err != nil {
		return nil, err
	}
	if err := parseTime(updatedAt, &rev.UpdatedAt); err != nil {
		return nil, err
	}
	return &rev, nil
}