package service

import (
	"context"
	"strings"
	"time"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// AgentService manages agent registration, heartbeat and status.
type AgentService struct {
	db               *database.DB
	heartbeatTimeout time.Duration
}

func NewAgentService(db *database.DB) *AgentService {
	return &AgentService{db: db, heartbeatTimeout: 90 * time.Second}
}

// SetHeartbeatTimeout configures how long a heartbeat is considered fresh.
func (s *AgentService) SetHeartbeatTimeout(d time.Duration) {
	if d > 0 {
		s.heartbeatTimeout = d
	}
}

type RegisterAgentInput struct {
	Name          string
	Role          string
	Description   string
	RuntimeType   string
	Endpoint      string
	Capabilities  []string
}

type UpdateAgentInput struct {
	Name          string
	Role          string
	Description   string
	RuntimeType   string
	Endpoint      string
	Capabilities  []string
	Status        model.AgentStatus
}

// agentRoles are the known roles from the specification.
var agentRoles = map[string]bool{
	"PM": true, "BA": true, "SA": true, "DEV": true, "CODE_REVIEW": true,
	"WHITEBOX": true, "BLACKBOX": true, "QA": true, "RELEASE": true,
}

var agentStatuses = map[model.AgentStatus]bool{
	model.AgentOffline: true, model.AgentOnline: true, model.AgentBusy: true,
	model.AgentDisabled: true, model.AgentError: true,
}

func (s *AgentService) Create(ctx context.Context, in RegisterAgentInput) (*model.Agent, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, &TxError{"agent name must not be empty"}
	}
	if !agentRoles[strings.ToUpper(in.Role)] {
		return nil, &TxError{"unknown agent role"}
	}
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Agent, error) {
		agent := model.Agent{
			ID:           id.New(),
			Name:         in.Name,
			Role:         strings.ToUpper(in.Role),
			Description:  in.Description,
			RuntimeType:  in.RuntimeType,
			Endpoint:     in.Endpoint,
			Capabilities: in.Capabilities,
			Status:       model.AgentOffline,
		}
		if err := newAgentRepo(tx).Create(ctx, &agent); err != nil {
			return model.Agent{}, err
		}
		return agent, emitEvent(ctx, tx, nil, "AGENT_REGISTERED", "AGENT", agent.ID, jsonMarshal(&agent))
	})
}

func (s *AgentService) Get(ctx context.Context, id string) (*model.Agent, error) {
	return newAgentRepo(s.db).Get(ctx, id)
}

func (s *AgentService) List(ctx context.Context) ([]model.Agent, error) {
	return newAgentRepo(s.db).List(ctx)
}

// Update applies non-zero fields and an explicit status when provided.
func (s *AgentService) Update(ctx context.Context, id string, in UpdateAgentInput) (*model.Agent, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Role != "" && !agentRoles[strings.ToUpper(in.Role)] {
		return nil, &TxError{"unknown agent role"}
	}
	updated := *existing
	if in.Name != "" {
		updated.Name = in.Name
	}
	if in.Role != "" {
		updated.Role = strings.ToUpper(in.Role)
	}
	if in.Description != "" {
		updated.Description = in.Description
	}
	if in.RuntimeType != "" {
		updated.RuntimeType = in.RuntimeType
	}
	if in.Endpoint != "" {
		updated.Endpoint = in.Endpoint
	}
	if in.Capabilities != nil {
		updated.Capabilities = in.Capabilities
	}
	if in.Status != "" {
		if !agentStatuses[in.Status] {
			return nil, &TxError{"unknown agent status"}
		}
		updated.Status = in.Status
	}
	if err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newAgentRepo(tx).Update(ctx, &updated)
	}); err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *AgentService) SetStatus(ctx context.Context, id string, status model.AgentStatus) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if !agentStatuses[status] {
		return &TxError{"unknown agent status"}
	}
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newAgentRepo(tx).SetStatus(ctx, id, status)
	})
}

// Heartbeat records agent activity, refreshes last_seen_at and marks a live
// agent online unless an administrator disabled it.
func (s *AgentService) Heartbeat(ctx context.Context, id string) error {
	agent, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		if agent.Status != model.AgentDisabled {
			if err := newAgentRepo(tx).SetStatus(ctx, id, model.AgentOnline); err != nil {
				return err
			}
		}
		return newAgentRepo(tx).Heartbeat(ctx, id)
	})
}

// Presence returns the effective presence of an agent derived from its
// persistent status, heartbeat freshness and current task, so a stale online
// status cannot outlive a disconnected agent.
type AgentPresence struct {
	Agent       model.Agent `json:"agent"`
	Presence    string     `json:"presence"`
	CurrentTask *model.Task `json:"current_task"`
}

// Presence computes the effective presence for one agent.
func (s *AgentService) Presence(ctx context.Context, id string) (*AgentPresence, error) {
	agent, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	presence := model.AgentOffline
	switch agent.Status {
	case model.AgentDisabled:
		presence = model.AgentDisabled
	case model.AgentError:
		presence = model.AgentError
	case model.AgentOnline, model.AgentBusy:
		if agent.LastSeenAt != nil && time.Since(*agent.LastSeenAt) > s.heartbeatTimeout {
			presence = model.AgentOffline
		} else if s.hasInProgressTask(ctx, id) {
			presence = model.AgentBusy
		} else {
			presence = model.AgentOnline
		}
	}
	out := &AgentPresence{Agent: agent, Presence: string(presence)}
	for _, task := range s.tasksOf(ctx, id) {
		if task.Status == model.TaskInProgress || task.Status == model.TaskAssigned {
			t := task
			out.CurrentTask = &t
			break
		}
	}
	return out, nil
}

func (s *AgentService) hasInProgressTask(ctx context.Context, agentID string) bool {
	for _, task := range s.tasksOf(ctx, agentID) {
		if task.Status == model.TaskInProgress {
			return true
		}
	}
	return false
}

func (s *AgentService) tasksOf(ctx context.Context, agentID string) []model.Task {
	tasks, err := newTaskRepo(s.db).ListByAgent(ctx, agentID)
	if err != nil {
		return nil
	}
	return tasks
}

func (s *AgentService) ListByProject(ctx context.Context, projectID string) ([]repository.ProjectAgent, error) {
	return newProjectAgentRepo(s.db).ListByProject(ctx, projectID)
}
