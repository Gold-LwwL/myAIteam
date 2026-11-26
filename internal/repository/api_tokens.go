package repository

import (
	"context"
	"errors"
	"time"
)

// APIToken is an API token record. Only the SHA-256 hash of the raw token is
// stored; the raw token is never persisted or logged.
type APIToken struct {
	ID          string
	Name        string
	TokenHash   string
	TokenPrefix string
	Permissions []string
	AgentID     *string
	ProjectID   *string
	Enabled     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// APITokenRepo stores the api_tokens table.
type APITokenRepo struct {
	db DBTX
}

func NewAPITokenRepo(db DBTX) *APITokenRepo { return &APITokenRepo{db: db} }

// Create inserts a token record. The caller supplies the token hash and prefix.
func (r *APITokenRepo) Create(ctx context.Context, t *APIToken) error {
	now := nowUTC()
	t.CreatedAt = now
	t.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO api_tokens (id, name, token_hash, token_prefix, permissions, agent_id, project_id, enabled, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Name, t.TokenHash, t.TokenPrefix, joinCapabilities(t.Permissions),
		ptr(t.AgentID), ptr(t.ProjectID), boolToInt(t.Enabled),
		formatTime(t.CreatedAt), formatTime(t.UpdatedAt))
	return err
}

// GetByHash returns a token record by its SHA-256 hash.
func (r *APITokenRepo) GetByHash(ctx context.Context, hash string) (*APIToken, error) {
	row := r.db.QueryRowContext(ctx,
		"SELECT id, name, token_hash, token_prefix, permissions, agent_id, project_id, enabled, created_at, updated_at FROM api_tokens WHERE token_hash = ?",
		hash)
	var t APIToken
	var agentID, projectID *string
	var permsRaw, createdAt, updatedAt string
	var enabled int
	if err := row.Scan(&t.ID, &t.Name, &t.TokenHash, &t.TokenPrefix, &permsRaw, &agentID, &projectID, &enabled, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	t.AgentID = agentID
	t.ProjectID = projectID
	t.Permissions = splitCapabilities(permsRaw)
	t.Enabled = enabled != 0
	if err := parseTime(createdAt, &t.CreatedAt); err != nil {
		return nil, err
	}
	if err := parseTime(updatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

// List returns all token records.
func (r *APITokenRepo) List(ctx context.Context) ([]APIToken, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, name, token_hash, token_prefix, permissions, agent_id, project_id, enabled, created_at, updated_at FROM api_tokens ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []APIToken
	for rows.Next() {
		var t APIToken
		var agentID, projectID *string
		var permsRaw, createdAt, updatedAt string
		var enabled int
		if err := rows.Scan(&t.ID, &t.Name, &t.TokenHash, &t.TokenPrefix, &permsRaw, &agentID, &projectID, &enabled, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		t.AgentID = agentID
		t.ProjectID = projectID
		t.Permissions = splitCapabilities(permsRaw)
		t.Enabled = enabled != 0
		if err := parseTime(createdAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		if err := parseTime(updatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetEnabled toggles a token's enabled flag.
func (r *APITokenRepo) SetEnabled(ctx context.Context, id string, enabled bool) error {
	_, err := r.db.ExecContext(ctx, "UPDATE api_tokens SET enabled = ?, updated_at = ? WHERE id = ?", boolToInt(enabled), formatTime(nowUTC()), id)
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
