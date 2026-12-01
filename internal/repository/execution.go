package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"project-center/internal/model"
)

// ExecutionRepo stores the executions table.
type ExecutionRepo struct{ db DBTX }

func NewExecutionRepo(db DBTX) *ExecutionRepo { return &ExecutionRepo{db: db} }

const executionColumns = `id, project_id, task_id, agent_id, agent_role, executor_type, origin, command, working_directory, env, status, started_at, finished_at, exit_code, stdout_path, stderr_path, error_message, created_at`

func scanExecution(row interface{ Scan(...any) error }, e *model.Execution) error {
	var taskID, startedAt, finishedAt *string
	var exitCode *int
	var envRaw, createdAt string
	if err := row.Scan(
		&e.ID, &e.ProjectID, &taskID, &e.AgentID, &e.AgentRole, &e.ExecutorType, &e.Origin, &e.Command,
		&e.WorkingDirectory, &envRaw, &e.Status, &startedAt, &finishedAt, &exitCode,
		&e.StdoutPath, &e.StderrPath, &e.ErrorMessage, &createdAt,
	); err != nil {
		return err
	}
	e.TaskID = taskID
	e.ExitCode = exitCode
	if envRaw != "" {
		_ = json.Unmarshal([]byte(envRaw), &e.Env)
	}
	if startedAt != nil {
		var ts time.Time
		if err := parseTime(*startedAt, &ts); err != nil {
			return err
		}
		e.StartedAt = &ts
	}
	if finishedAt != nil {
		var ts time.Time
		if err := parseTime(*finishedAt, &ts); err != nil {
			return err
		}
		e.FinishedAt = &ts
	}
	return parseTime(createdAt, &e.CreatedAt)
}

// Create inserts an execution record with status pending.
func (r *ExecutionRepo) Create(ctx context.Context, e *model.Execution) error {
	e.CreatedAt = nowUTC()
	e.Status = "pending"
	envRaw := "[]"
	if b, err := json.Marshal(e.Env); err == nil {
		envRaw = string(b)
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO executions (id, project_id, task_id, agent_id, agent_role, executor_type, origin, command, working_directory, env, status, started_at, finished_at, exit_code, stdout_path, stderr_path, error_message, created_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.ProjectID, ptr(e.TaskID), e.AgentID, e.AgentRole, e.ExecutorType, e.Origin, e.Command, e.WorkingDirectory, envRaw,
		"pending", nil, nil, nil, e.StdoutPath, e.StderrPath, e.ErrorMessage, formatTime(e.CreatedAt))
	return err
}

// Get returns an execution by id or ErrNotFound.
func (r *ExecutionRepo) Get(ctx context.Context, id string) (*model.Execution, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+executionColumns+" FROM executions WHERE id = ?", id)
	var e model.Execution
	if err := scanExecution(row, &e); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &e, nil
}

// List returns executions, optionally filtered by project.
func (r *ExecutionRepo) List(ctx context.Context, projectID *string) ([]model.Execution, error) {
	query := "SELECT " + executionColumns + " FROM executions WHERE 1 = 1"
	args := []any{}
	if projectID != nil {
		query += " AND project_id = ?"
		args = append(args, *projectID)
	}
	query += " ORDER BY created_at ASC"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Execution
	for rows.Next() {
		var e model.Execution
		if err := scanExecution(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListByTask returns executions of a task ordered by creation time.
func (r *ExecutionRepo) ListByTask(ctx context.Context, taskID string) ([]model.Execution, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+executionColumns+" FROM executions WHERE task_id = ? ORDER BY created_at ASC", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Execution
	for rows.Next() {
		var e model.Execution
		if err := scanExecution(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListActive returns executions in a state that still may be running.
func (r *ExecutionRepo) ListActive(ctx context.Context) ([]model.Execution, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+executionColumns+" FROM executions WHERE status IN ('pending','running','starting') ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Execution
	for rows.Next() {
		var e model.Execution
		if err := scanExecution(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// UpdateStatus changes the status and optional start/finish timestamps.
func (r *ExecutionRepo) UpdateStatus(ctx context.Context, id, status string, startedAt, finishedAt *time.Time, exitCode *int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE executions SET status = ?, started_at = ?, finished_at = ?, exit_code = ? WHERE id = ?`,
		status, fmtPtr(startedAt), fmtPtr(finishedAt), exitCode, id)
	return err
}

// SetCancel marks an execution cancelled and records the finish time.
func (r *ExecutionRepo) SetCancel(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE executions SET status = 'cancelled', finished_at = ? WHERE id = ?`,
		formatTime(nowUTC()), id)
	return err
}

// SetError records the error message on an execution.
func (r *ExecutionRepo) SetError(ctx context.Context, id, message string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE executions SET error_message = ? WHERE id = ?", message, id)
	return err
}

// Finalize records the terminal state of an execution (status, timestamps,
// exit code, output paths and error message).
func (r *ExecutionRepo) Finalize(ctx context.Context, id, status string, startedAt, finishedAt *time.Time, exitCode int, stdoutPath, stderrPath, errorMessage string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE executions SET status = ?, started_at = ?, finished_at = ?, exit_code = ?, stdout_path = ?, stderr_path = ?, error_message = ? WHERE id = ?`,
		status, fmtPtr(startedAt), fmtPtr(finishedAt), exitCode, stdoutPath, stderrPath, errorMessage, id)
	return err
}
