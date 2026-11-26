package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// AgentService manages agent registration, heartbeat and status.
type AgentService struct {
	db *database.DB
}

func NewAgentService(db *database.DB) *AgentService { return &AgentService{db: db} }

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

// Heartbeat records agent activity and refreshes last_seen_at.
func (s *AgentService) Heartbeat(ctx context.Context, id string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newAgentRepo(tx).Heartbeat(ctx, id)
	})
}

func (s *AgentService) ListByProject(ctx context.Context, projectID string) ([]repository.ProjectAgent, error) {
	return newProjectAgentRepo(s.db).ListByProject(ctx, projectID)
}
