package repository

import (
	"context"
	"errors"

	"project-center/internal/model"
)

// ProjectRepo stores the projects table.
type ProjectRepo struct {
	db DBTX
}

func NewProjectRepo(db DBTX) *ProjectRepo { return &ProjectRepo{db: db} }

const projectColumns = `id, name, description, status, repository_url, repository_path, working_directory, created_at, updated_at`

func scanProject(row interface{ Scan(...any) error }, p *model.Project) error {
	var createdAt, updatedAt string
	if err := row.Scan(
		&p.ID, &p.Name, &p.Description, &p.Status,
		&p.RepositoryURL, &p.RepositoryPath, &p.WorkingDirectory,
		&createdAt, &updatedAt,
	); err != nil {
		return err
	}
	if err := parseTime(createdAt, &p.CreatedAt); err != nil {
		return err
	}
	return parseTime(updatedAt, &p.UpdatedAt)
}

// Create inserts a project. The caller must generate the project id.
func (r *ProjectRepo) Create(ctx context.Context, p *model.Project) error {
	now := nowUTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO projects (id, name, description, status, repository_url, repository_path, working_directory, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, string(p.Status), p.RepositoryURL, p.RepositoryPath, p.WorkingDirectory,
		formatTime(p.CreatedAt), formatTime(p.UpdatedAt))
	return err
}

// Get returns a project by id, or ErrNotFound.
func (r *ProjectRepo) Get(ctx context.Context, id string) (*model.Project, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+projectColumns+" FROM projects WHERE id = ?", id)
	var p model.Project
	if err := scanProject(row, &p); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// List returns all projects ordered by creation time.
func (r *ProjectRepo) List(ctx context.Context) ([]model.Project, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+projectColumns+" FROM projects ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Project
	for rows.Next() {
		var p model.Project
		if err := scanProject(rows, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Update applies non-zero scalar fields and refreshes updated_at.
func (r *ProjectRepo) Update(ctx context.Context, p *model.Project) error {
	sets := []string{"updated_at = ?"}
	args := []any{formatTime(nowUTC())}
	if p.Name != "" {
		sets = append(sets, "name = ?")
		args = append(args, p.Name)
	}
	if p.Description != "" {
		sets = append(sets, "description = ?")
		args = append(args, p.Description)
	}
	if p.Status != "" {
		sets = append(sets, "status = ?")
		args = append(args, string(p.Status))
	}
	if p.RepositoryURL != "" {
		sets = append(sets, "repository_url = ?")
		args = append(args, p.RepositoryURL)
	}
	if p.RepositoryPath != "" {
		sets = append(sets, "repository_path = ?")
		args = append(args, p.RepositoryPath)
	}
	if p.WorkingDirectory != "" {
		sets = append(sets, "working_directory = ?")
		args = append(args, p.WorkingDirectory)
	}
	if len(sets) > 1 {
		args = append(args, p.ID)
		_, err := r.db.ExecContext(ctx, "UPDATE projects SET "+joinComma(sets)+" WHERE id = ?", args...)
		return err
	}
	return nil
}

// SetStatus changes the project status (e.g. pause / resume).
func (r *ProjectRepo) SetStatus(ctx context.Context, id string, status model.ProjectStatus) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE projects SET status = ?, updated_at = ? WHERE id = ?`,
		string(status), formatTime(nowUTC()), id)
	return err
}

// Delete removes a project; child rows are cleaned up by the database
// foreign keys (cascade).
func (r *ProjectRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM projects WHERE id = ?", id)
	return err
}

func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}
