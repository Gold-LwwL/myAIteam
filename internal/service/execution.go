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
		agentRole := ""
		if in.AgentID != "" {
			if agent, err := newAgentRepo(tx).Get(ctx, in.AgentID); err == nil {
				agentRole = agent.Role
			}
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
			AgentRole:        agentRole,
			Origin:           "manual",
			ExecutorType:     strings.ToUpper(in.ExecutorType),
			Command:          auditCommand,
			WorkingDirectory: in.WorkingDirectory,
			Env:              in.Env,
			Status:           "pending",
		}
		if err := newExecutionRepo(tx).Create(ctx, &exec); err != nil {
			return model.Execution{}, err
		}
		eventMeta := eventMeta{ExecutionID: &exec.ID, ActorType: "system"}
		if exec.TaskID != nil {
			eventMeta.TaskID = exec.TaskID
		}
		if in.AgentID != "" {
			agentID := in.AgentID
			eventMeta.AgentID = &agentID
		}
		return exec, emitEventMeta(ctx, tx, &in.ProjectID, "EXECUTION_CREATED", "EXECUTION", exec.ID,
			jsonMarshal(exec), eventMeta)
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

// TaskExecutionInput describes an execution created from a task.
type TaskExecutionInput struct {
	ProjectID        string
	TaskID           string
	AgentID          string
	AgentRole        string
	ExecutorType     string
	Command          string
	Args             []string
	Prompt           string
	WorkingDirectory string
	Env              []string
	Timeout          time.Duration
}

// CreateTaskExecution atomically creates an execution bound to a task when no
// execution is already running, then starts it through the configured
// executor manager. It does not update the task status; the dispatcher does
// that in the callback.
func (s *ExecutionService) CreateTaskExecution(ctx context.Context, in TaskExecutionInput) (*model.Execution, bool, error) {
	var exec model.Execution
	err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		active, err := newExecutionRepo(tx).ListByTask(ctx, in.TaskID)
		if err != nil {
			return err
		}
		for _, e := range active {
			if e.Status == "pending" || e.Status == "running" || e.Status == "starting" {
				return &TxError{"task already has a running execution"}
			}
		}
		exec = model.Execution{
			ID:               id.New(),
			ProjectID:        in.ProjectID,
			TaskID:           &in.TaskID,
			AgentID:          in.AgentID,
			AgentRole:        in.AgentRole,
			Origin:           "dispatcher",
			ExecutorType:     strings.ToUpper(in.ExecutorType),
			Command:          in.Command,
			WorkingDirectory: in.WorkingDirectory,
			Env:              in.Env,
			Status:           "pending",
		}
		if err := newExecutionRepo(tx).Create(ctx, &exec); err != nil {
			return err
		}
		eventMeta := eventMeta{
			ExecutionID: &exec.ID, TaskID: &in.TaskID, AgentID: &in.AgentID, ActorType: "system",
		}
		return emitEventMeta(ctx, tx, &in.ProjectID, "EXECUTION_CREATED", "EXECUTION", exec.ID,
			jsonMarshal(exec), eventMeta)
	})
	if err != nil {
		return nil, false, err
	}
	if s.manager == nil {
		return nil, false, &TxError{"executor manager is not configured"}
	}
	timeout := in.Timeout
	if timeout <= 0 {
		timeout = s.defaultTimeout
	}
	req := executor.ExecutionRequest{
		ExecutionID:      exec.ID,
		ProjectID:        exec.ProjectID,
		TaskID:           exec.TaskID,
		AgentID:          exec.AgentID,
		AgentRole:        exec.AgentRole,
		ExecutorType:     exec.ExecutorType,
		Command:          exec.Command,
		Args:             in.Args,
		Prompt:           in.Prompt,
		WorkingDirectory: exec.WorkingDirectory,
		Env:              exec.Env,
		Timeout:          timeout,
	}
	if err := s.manager.Submit(req); err != nil {
		if finalizeErr := newExecutionRepo(s.db).Finalize(ctx, exec.ID, "failed", nil, nil, -1, "", "", err.Error()); finalizeErr != nil {
			return nil, false, finalizeErr
		}
		eventMeta := eventMeta{ExecutionID: &exec.ID, TaskID: exec.TaskID, ActorType: "system"}
		_ = emitEventMeta(context.Background(), s.db, &in.ProjectID, "EXECUTION_FAILED", "EXECUTION", exec.ID,
			jsonMarshal(map[string]string{"error": err.Error()}), eventMeta)
		return nil, false, err
	}
	return &exec, true, nil
}

// CancelActiveByTask cancels every active (pending/running/starting) execution
// of a task and returns how many were cancelled.
func (s *ExecutionService) CancelActiveByTask(ctx context.Context, taskID string) (int, error) {
	execs, err := newExecutionRepo(s.db).ListByTask(ctx, taskID)
	if err != nil {
		return 0, err
	}
	var count int
	for _, e := range execs {
		if e.Status != "pending" && e.Status != "running" && e.Status != "starting" {
			continue
		}
		if _, err := s.CancelExecution(ctx, e.ID); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}
