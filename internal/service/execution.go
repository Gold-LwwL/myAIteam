package service

import (
	"context"
	"os"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// ExecutionService manages external agent process execution records.
type ExecutionService struct {
	db *database.DB
}

func NewExecutionService(db *database.DB) *ExecutionService { return &ExecutionService{db: db} }

var executorTypes = map[string]bool{
	"COMMAND": true, "CLAUDE_CODE": true, "CODEX": true, "HERMES": true,
}

type CreateExecutionInput struct {
	ProjectID         string
	TaskID            *string
	AgentID           string
	ExecutorType      string
	Command           string
	WorkingDirectory  string
	Env               []string
}

// CreateExecution records a new execution with status pending.
func (s *ExecutionService) CreateExecution(ctx context.Context, in CreateExecutionInput) (*model.Execution, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Execution, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.Execution{}, err
		}
		if !executorTypes[strings.ToUpper(in.ExecutorType)] {
			return model.Execution{}, &TxError{"unknown executor type"}
		}
		if strings.TrimSpace(in.Command) == "" {
			return model.Execution{}, &TxError{"command must not be empty"}
		}
		exec := model.Execution{
			ID:                id.New(),
			ProjectID:         in.ProjectID,
			TaskID:            in.TaskID,
			AgentID:           in.AgentID,
			ExecutorType:      strings.ToUpper(in.ExecutorType),
			Command:           in.Command,
			WorkingDirectory:  in.WorkingDirectory,
			Env:               in.Env,
			Status:            "pending",
		}
		if err := newExecutionRepo(tx).Create(ctx, &exec); err != nil {
			return model.Execution{}, err
		}
		return exec, emitEvent(ctx, tx, &in.ProjectID, "EXECUTION_CREATED", "EXECUTION", exec.ID,
			jsonMarshal(exec))
	})
}

// ListExecutions returns execution records, optionally filtered by project.
func (s *ExecutionService) ListExecutions(ctx context.Context, projectID *string) ([]model.Execution, error) {
	return newExecutionRepo(s.db).List(ctx, projectID)
}

// GetExecution returns an execution by id.
func (s *ExecutionService) GetExecution(ctx context.Context, id string) (*model.Execution, error) {
	return newExecutionRepo(s.db).Get(ctx, id)
}

// CancelExecution cancels a pending/starting/running execution.
func (s *ExecutionService) CancelExecution(ctx context.Context, id string) (*model.Execution, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Execution, error) {
		exec, err := newExecutionRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Execution{}, err
		}
		switch exec.Status {
		case "pending", "starting", "running":
		default:
			return model.Execution{}, &TxError{"cannot cancel execution in status " + exec.Status}
		}
		if err := newExecutionRepo(tx).SetCancel(ctx, id); err != nil {
			return model.Execution{}, err
		}
		return *exec, nil
	})
}

// GetExecutionLogs returns the captured stdout/stderr file contents as lines.
func (s *ExecutionService) GetExecutionLogs(ctx context.Context, id string) ([]string, error) {
	exec, err := newExecutionRepo(s.db).Get(ctx, id)
	if err != nil {
		return nil, err
	}
	lines := []string{}
	for _, path := range []string{exec.StdoutPath, exec.StderrPath} {
		if path == "" {
			continue
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			continue
		}
		for _, line := range strings.Split(string(content), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	return lines, nil
}
