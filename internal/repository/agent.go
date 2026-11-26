package repository

import (
	"context"
	"errors"
	"time"

	"project-center/internal/id"
	"project-center/internal/model"
)

// AgentRepo stores the agents table.
type AgentRepo struct {
	db DBTX
	// agentRepoForProject links agents to projects via project_agents.
	projectAgentRepo *ProjectAgentRepo
}

func NewAgentRepo(db DBTX, projectAgentRepo *ProjectAgentRepo) *AgentRepo {
	return &AgentRepo{db: db, projectAgentRepo: projectAgentRepo}
}

const agentColumns = `id, name, role, description, runtime_type, endpoint, capabilities, status, last_seen_at, created_at, updated_at`

func scanAgent(row interface{ Scan(...any) error }, a *model.Agent) error {
	var capsRaw string
	var lastSeen *string
	var createdAt, updatedAt string
	if err := row.Scan(
		&a.ID, &a.Name, &a.Role, &a.Description, &a.RuntimeType, &a.Endpoint,
		&capsRaw, &a.Status, &lastSeen, &createdAt, &updatedAt,
	); err != nil {
		return err
	}
	a.Capabilities = splitCapabilities(capsRaw)
	if lastSeen != nil {
		var ts time.Time
		if err := parseTime(*lastSeen, &ts); err != nil {
			return err
		}
		a.LastSeenAt = &ts
	}
	if err := parseTime(createdAt, &a.CreatedAt); err != nil {
		return err
	}
	return parseTime(updatedAt, &a.UpdatedAt)
}

// Create registers an agent. The caller must generate the agent id.
func (r *AgentRepo) Create(ctx context.Context, a *model.Agent) error {
	now := nowUTC()
	a.CreatedAt = now
	a.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO agents (id, name, role, description, runtime_type, endpoint, capabilities, status, last_seen_at, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?)`,
		a.ID, a.Name, a.Role, a.Description, a.RuntimeType, a.Endpoint,
		joinCapabilities(a.Capabilities), string(a.Status), formatTime(a.CreatedAt), formatTime(a.UpdatedAt))
	return err
}

// Get returns an agent by id, or ErrNotFound.
func (r *AgentRepo) Get(ctx context.Context, id string) (*model.Agent, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+agentColumns+" FROM agents WHERE id = ?", id)
	var a model.Agent
	if err := scanAgent(row, &a); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

// List returns all agents ordered by creation time.
func (r *AgentRepo) List(ctx context.Context) ([]model.Agent, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+agentColumns+" FROM agents ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Agent
	for rows.Next() {
		var a model.Agent
		if err := scanAgent(rows, &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Update applies non-zero scalar fields and refreshes updated_at.
func (r *AgentRepo) Update(ctx context.Context, a *model.Agent) error {
	sets := []string{"updated_at = ?"}
	args := []any{formatTime(nowUTC())}
	if a.Name != "" {
		sets = append(sets, "name = ?"); args = append(args, a.Name)
	}
	if a.Role != "" {
		sets = append(sets, "role = ?"); args = append(args, a.Role)
	}
	if a.Description != "" {
		sets = append(sets, "description = ?"); args = append(args, a.Description)
	}
	if a.RuntimeType != "" {
		sets = append(sets, "runtime_type = ?"); args = append(args, a.RuntimeType)
	}
	if a.Endpoint != "" {
		sets = append(sets, "endpoint = ?"); args = append(args, a.Endpoint)
	}
	if a.Capabilities != nil {
		sets = append(sets, "capabilities = ?"); args = append(args, joinCapabilities(a.Capabilities))
	}
	if a.Status != "" {
		sets = append(sets, "status = ?"); args = append(args, string(a.Status))
	}
	if len(sets) > 1 {
		args = append(args, a.ID)
		_, err := r.db.ExecContext(ctx, "UPDATE agents SET "+joinComma(sets)+" WHERE id = ?", args...)
		return err
	}
	return nil
}

// SetStatus changes the agent status.
func (r *AgentRepo) SetStatus(ctx context.Context, id string, status model.AgentStatus) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE agents SET status = ?, updated_at = ? WHERE id = ?`,
		string(status), formatTime(nowUTC()), id)
	return err
}

// Heartbeat records agent activity and refreshes last_seen_at.
func (r *AgentRepo) Heartbeat(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE agents SET last_seen_at = ?, updated_at = ? WHERE id = ?",
		formatTime(nowUTC()), formatTime(nowUTC()), id)
	return err
}

// ListByProject returns the agents linked to a project.
func (r *AgentRepo) ListByProject(ctx context.Context, projectID string) ([]ProjectAgent, error) {
	return r.projectAgentRepo.ListByProject(ctx, projectID)
}

// ProjectAgent links an agent to a project.
type ProjectAgent struct {
	ID        string
	ProjectID string
	AgentID   string
	CreatedAt time.Time
}

// ProjectAgentRepo stores the project_agents join table.
type ProjectAgentRepo struct {
	db DBTX
}

func NewProjectAgentRepo(db DBTX) *ProjectAgentRepo { return &ProjectAgentRepo{db: db} }

// Add links an agent to a project. It fails if the link already exists.
func (r *ProjectAgentRepo) Add(ctx context.Context, projectID, agentID string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO project_agents (id, project_id, agent_id, created_at) VALUES (?, ?, ?, ?)`,
		id.New(), projectID, agentID, formatTime(nowUTC()))
	return err
}

// ListByProject returns all project-agent links for a project.
func (r *ProjectAgentRepo) ListByProject(ctx context.Context, projectID string) ([]ProjectAgent, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, project_id, agent_id, created_at FROM project_agents WHERE project_id = ? ORDER BY created_at ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectAgent
	for rows.Next() {
		var pa ProjectAgent
		var createdAt string
		if err := rows.Scan(&pa.ID, &pa.ProjectID, &pa.AgentID, &createdAt); err != nil {
			return nil, err
		}
		if err := parseTime(createdAt, &pa.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, pa)
	}
	return out, rows.Err()
}

// ListByAgent returns the projects each agent participates in.
func (r *ProjectAgentRepo) ListByAgent(ctx context.Context, agentID string) ([]ProjectAgent, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, project_id, agent_id, created_at FROM project_agents WHERE agent_id = ? ORDER BY created_at ASC`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectAgent
	for rows.Next() {
		var pa ProjectAgent
		var createdAt string
		if err := rows.Scan(&pa.ID, &pa.ProjectID, &pa.AgentID, &createdAt); err != nil {
			return nil, err
		}
		if err := parseTime(createdAt, &pa.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, pa)
	}
	return out, rows.Err()
}

// Remove unlinks an agent from a project.
func (r *ProjectAgentRepo) Remove(ctx context.Context, projectID, agentID string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM project_agents WHERE project_id = ? AND agent_id = ?", projectID, agentID)
	return err
}
