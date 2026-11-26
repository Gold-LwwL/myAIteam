package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/model"
)

// SchedulerService provides basic task scheduling: listing ready tasks and
// assigning ready tasks to agents by role.
type SchedulerService struct {
	db      *database.DB
	agents  *AgentService
	tasks   *TaskService
}

func NewSchedulerService(db *database.DB) *SchedulerService {
	return &SchedulerService{
		db:    db,
		agents: NewAgentService(db),
		tasks:  NewTaskService(db),
	}
}

// AutoAssignInput describes a manual auto-assignment request.
type AutoAssignInput struct {
	ProjectID string
	Role      string
	AgentIDs  []string
}

// ListReadyTasks returns pending, unassigned tasks whose dependencies are all
// completed. This is the first-version scheduling candidate set.
func (s *SchedulerService) ListReadyTasks(ctx context.Context, projectID string) ([]model.Task, error) {
	tasks, err := s.tasks.ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var ready []model.Task
	for _, t := range tasks {
		if t.Status != model.TaskPending {
			continue
		}
		if t.AssignedAgentID != nil {
			continue
		}
		satisfied, err := s.tasks.dependenciesSatisfied(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		if !satisfied {
			continue
		}
		ready = append(ready, t)
	}
	return ready, nil
}

// AutoAssign assigns ready tasks to the given agents, one task per call.
func (s *SchedulerService) AutoAssign(ctx context.Context, in AutoAssignInput) ([]model.Task, error) {
	if strings.TrimSpace(in.ProjectID) == "" {
		return nil, &TxError{"project_id is required for auto assignment"}
	}
	if len(in.AgentIDs) == 0 {
		return nil, &TxError{"agent ids must not be empty"}
	}
	ready, err := s.ListReadyTasks(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	for _, agentID := range in.AgentIDs {
		if _, err := s.agents.Get(ctx, agentID); err != nil {
			continue
		}
		if len(ready) == 0 {
			return nil, nil
		}
		task := ready[0]
		assignedTask, err := s.tasks.Assign(ctx, task.ID, agentID)
		if err != nil {
			continue
		}
		return []model.Task{*assignedTask}, nil
	}
	return nil, nil
}
