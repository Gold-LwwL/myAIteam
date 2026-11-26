package service

import (
	"context"
	"os"
	"strings"
	"time"

	"project-center/internal/database"
	"project-center/internal/executor"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// ExecutionService manages external agent process execution records and, when
// an executor manager is attached, launches the actual processes.
type ExecutionService struct {
	db             *database.DB
	manager        *executor.Manager
	defaultTimeout time.Duration
}

func NewExecutionService(db *database.DB) *ExecutionService {
	return &ExecutionService{db: db, defaultTimeout: time.Hour}
}

// SetManager attaches an executor manager used to launch processes.
func (s *ExecutionService) SetManager(m *executor.Manager) { s.manager = m }

// SetDefaultTimeout sets the timeout applied when a request omits one.
func (s *ExecutionService) SetDefaultTimeout(d time.Duration) {
	if d > 0 {
		s.defaultTimeout = d
	}
}

var executorTypes = map[string]bool{
	"COMMAND": true, "CLAUDE_CODE": true, "CODEX": true, "HERMES": true,
}

type CreateExecutionInput struct {
	ProjectID        string
	TaskID           *string
	AgentID          string
	ExecutorType     string
	Command          string
	Args             []string
	Prompt           string
	WorkingDirectory string
	Env              []string
	Timeout          time.Duration
}

// CreateExecution records a new execution and (when a manager is attached)
// starts it in the background.
func (s *ExecutionService) CreateExecution(ctx context.Context, in CreateExecutionInput) (*model.Execution, error) {
	exec, err := runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Execution, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.Execution{}, err
		}
		if !executorTypes[strings.ToUpper(in.ExecutorType)] {
			return model.Execution{}, &TxError{"unknown executor type"}
		}
		if strings.TrimSpace(in.Command) == "" && strings.TrimSpace(in.Prompt) == "" {
			return model.Execution{}, &TxError{"command or prompt must not be empty"}
		}
		auditCommand := in.Command
		if len(in.Args) > 0 {
			auditCommand = strings.TrimSpace(auditCommand + " " + strings.Join(in.Args, " "))
		}
		exec := model.Execution{
			ID:               id.New(),
			ProjectID:        in.ProjectID,
			TaskID:           in.TaskID,
			AgentID:          in.AgentID,
			ExecutorType:     strings.ToUpper(in.ExecutorType),
			Command:          auditCommand,
			WorkingDirectory: in.WorkingDirectory,
			Env:              in.Env,
			Status:           "pending",
		}
		if err := newExecutionRepo(tx).Create(ctx, &exec); err != nil {
			return model.Execution{}, err
		}
		return exec, emitEvent(ctx, tx, &in.ProjectID, "EXECUTION_CREATED", "EXECUTION", exec.ID,
			jsonMarshal(exec))
	})
	if err != nil {
		return nil, err
	}

	if s.manager != nil {
		timeout := in.Timeout
		if timeout <= 0 {
			timeout = s.defaultTimeout
		}
		req := executor.ExecutionRequest{
			ExecutionID:      exec.ID,
			ProjectID:        exec.ProjectID,
			TaskID:           exec.TaskID,
			AgentID:          exec.AgentID,
			ExecutorType:     exec.ExecutorType,
			Command:          in.Command,
			Args:             in.Args,
			Prompt:           in.Prompt,
			WorkingDirectory: in.WorkingDirectory,
			Env:              in.Env,
			Timeout:          timeout,
		}
		if err := s.manager.Submit(req); err != nil {
			return exec, err
		}
	}
	return exec, nil
}

// ListExecutions returns execution records, optionally filtered by project.
func (s *ExecutionService) ListExecutions(ctx context.Context, projectID *string) ([]model.Execution, error) {
	return newExecutionRepo(s.db).List(ctx, projectID)
}

// GetExecution returns an execution by id.
func (s *ExecutionService) GetExecution(ctx context.Context, id string) (*model.Execution, error) {
	return newExecutionRepo(s.db).Get(ctx, id)
}

// CancelExecution cancels a pending/starting/running execution. When the
// process is managed by the executor manager, cancellation kills its process
// group; otherwise the database status is set directly.
func (s *ExecutionService) CancelExecution(ctx context.Context, id string) (*model.Execution, error) {
	exec, err := newExecutionRepo(s.db).Get(ctx, id)
	if err != nil {
		return nil, err
	}
	switch exec.Status {
	case "pending", "starting", "running":
	default:
		return nil, &TxError{"cannot cancel execution in status " + exec.Status}
	}

	if s.manager != nil {
		if cancelErr := s.manager.Cancel(ctx, id); cancelErr == nil {
			now := time.Now().UTC()
			_ = newExecutionRepo(s.db).UpdateStatus(ctx, id, "cancelled", nil, &now, nil)
			return s.GetExecution(ctx, id)
		}
	}
	if err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newExecutionRepo(tx).SetCancel(ctx, id)
	}); err != nil {
		return nil, err
	}
	return s.GetExecution(ctx, id)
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