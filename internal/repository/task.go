package repository

import (
	"context"
	"errors"
	"time"

	"project-center/internal/id"
	"project-center/internal/model"
)

// TaskRepo stores the tasks and task_dependencies tables.
type TaskRepo struct {
	db DBTX
}

func NewTaskRepo(db DBTX) *TaskRepo { return &TaskRepo{db: db} }

const taskColumns = `id, project_id, parent_task_id, title, description, task_type, priority, status, assigned_agent_id, created_by, created_at, updated_at, started_at, completed_at, deadline`

func fmtPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTime(*t)
}

func scanTask(row interface{ Scan(...any) error }, t *model.Task) error {
	var parent, assigned, createdBy, started, completed, deadline *string
	var createdAt, updatedAt string
	if err := row.Scan(
		&t.ID, &t.ProjectID, &parent, &t.Title, &t.Description, &t.TaskType,
		&t.Priority, &t.Status, &assigned, &createdBy, &createdAt, &updatedAt,
		&started, &completed, &deadline,
	); err != nil {
		return err
	}
	t.ParentTaskID = parent
	t.AssignedAgentID = assigned
	t.CreatedBy = createdBy
	if started != nil {
		var ts time.Time
		if err := parseTime(*started, &ts); err != nil {
			return err
		}
		t.StartedAt = &ts
	}
	if completed != nil {
		var ts time.Time
		if err := parseTime(*completed, &ts); err != nil {
			return err
		}
		t.CompletedAt = &ts
	}
	if deadline != nil {
		var ts time.Time
		if err := parseTime(*deadline, &ts); err != nil {
			return err
		}
		t.Deadline = &ts
	}
	if err := parseTime(createdAt, &t.CreatedAt); err != nil {
		return err
	}
	return parseTime(updatedAt, &t.UpdatedAt)
}

// Create inserts a task. The caller must generate the task id.
func (r *TaskRepo) Create(ctx context.Context, t *model.Task) error {
	now := nowUTC()
	t.CreatedAt = now
	t.UpdatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO tasks (id, project_id, parent_task_id, title, description, task_type, priority, status, assigned_agent_id, created_by, created_at, updated_at, started_at, completed_at, deadline)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.ProjectID, ptr(t.ParentTaskID), t.Title, t.Description, t.TaskType, t.Priority, string(t.Status),
		ptr(t.AssignedAgentID), ptr(t.CreatedBy), formatTime(t.CreatedAt), formatTime(t.UpdatedAt),
		fmtPtr(t.StartedAt), fmtPtr(t.CompletedAt), fmtPtr(t.Deadline))
	return err
}

// Get returns a task by id, or ErrNotFound.
func (r *TaskRepo) Get(ctx context.Context, id string) (*model.Task, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+taskColumns+" FROM tasks WHERE id = ?", id)
	var t model.Task
	if err := scanTask(row, &t); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// ListAll returns all tasks ordered by creation time.
func (r *TaskRepo) ListAll(ctx context.Context) ([]model.Task, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+taskColumns+" FROM tasks ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Task
	for rows.Next() {
		var t model.Task
		if err := scanTask(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListByProject returns all tasks for a project ordered by creation time.
func (r *TaskRepo) ListByProject(ctx context.Context, projectID string) ([]model.Task, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+taskColumns+" FROM tasks WHERE project_id = ? ORDER BY created_at ASC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Task
	for rows.Next() {
		var t model.Task
		if err := scanTask(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListByAgent returns tasks assigned to a given agent.
func (r *TaskRepo) ListByAgent(ctx context.Context, assignedAgentID string) ([]model.Task, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+taskColumns+" FROM tasks WHERE assigned_agent_id = ? ORDER BY created_at ASC", assignedAgentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Task
	for rows.Next() {
		var t model.Task
		if err := scanTask(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Update applies non-zero scalar fields and refreshes updated_at.
func (r *TaskRepo) Update(ctx context.Context, t *model.Task) error {
	sets := []string{"updated_at = ?"}
	args := []any{formatTime(nowUTC())}
	if t.Title != "" {
		sets = append(sets, "title = ?"); args = append(args, t.Title)
	}
	if t.Description != "" {
		sets = append(sets, "description = ?"); args = append(args, t.Description)
	}
	if t.ParentTaskID != nil {
		sets = append(sets, "parent_task_id = ?"); args = append(args, *t.ParentTaskID)
	}
	if t.AssignedAgentID != nil {
		sets = append(sets, "assigned_agent_id = ?"); args = append(args, *t.AssignedAgentID)
	}
	if t.StartedAt != nil {
		sets = append(sets, "started_at = ?"); args = append(args, formatTime(*t.StartedAt))
	}
	if t.CompletedAt != nil {
		sets = append(sets, "completed_at = ?"); args = append(args, formatTime(*t.CompletedAt))
	}
	if t.Deadline != nil {
		sets = append(sets, "deadline = ?"); args = append(args, formatTime(*t.Deadline))
	}
	if len(sets) > 1 {
		args = append(args, t.ID)
		_, err := r.db.ExecContext(ctx, "UPDATE tasks SET "+joinComma(sets)+" WHERE id = ?", args...)
		return err
	}
	return nil
}

// SetStatus changes only the status (used by the state machine).
func (r *TaskRepo) SetStatus(ctx context.Context, id string, status model.TaskStatus) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE tasks SET status = ?, updated_at = ? WHERE id = ?",
		string(status), formatTime(nowUTC()), id)
	return err
}

// SetAssignedAgent assigns an agent to a task in the given state.
func (r *TaskRepo) SetAssignedAgent(ctx context.Context, id string, agentID string, status model.TaskStatus) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET assigned_agent_id = ?, status = ?, updated_at = ? WHERE id = ?`,
		agentID, string(status), formatTime(nowUTC()), id)
	return err
}

// Claim atomically assigns a pending, unassigned task to agentID. It returns
// false when the task was already claimed (or is not claimable), which is how
// concurrent claimers are protected.
func (r *TaskRepo) Claim(ctx context.Context, id, agentID string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET assigned_agent_id = ?, status = ?, updated_at = ? WHERE id = ? AND status = ? AND assigned_agent_id IS NULL`,
		agentID, string(model.TaskAssigned), formatTime(nowUTC()), id, string(model.TaskPending))
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// ClearAssignment releases a task: unassigned, back to pending.
func (r *TaskRepo) ClearAssignment(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET assigned_agent_id = NULL, status = ?, updated_at = ? WHERE id = ?`,
		string(model.TaskPending), formatTime(nowUTC()), id)
	return err
}

// SetStatusAndClearAssignment sets the status and clears the assignee (used
// when a fix task is reopened after a failed retest).
func (r *TaskRepo) SetStatusAndClearAssignment(ctx context.Context, id string, status model.TaskStatus) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET assigned_agent_id = NULL, status = ?, updated_at = ? WHERE id = ?`,
		string(status), formatTime(nowUTC()), id)
	return err
}

// SetStarted marks a task as in_progress with a started timestamp.
func (r *TaskRepo) SetStarted(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET status = ?, started_at = ?, updated_at = ? WHERE id = ?`,
		string(model.TaskInProgress), formatTime(nowUTC()), formatTime(nowUTC()), id)
	return err
}

// SetCompleted marks a task as completed with a completed timestamp.
func (r *TaskRepo) SetCompleted(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE tasks SET status = ?, completed_at = ?, updated_at = ? WHERE id = ?`,
		string(model.TaskCompleted), formatTime(nowUTC()), formatTime(nowUTC()), id)
	return err
}

// AddDependency records taskID depends on dependsOnTaskID.
func (r *TaskRepo) AddDependency(ctx context.Context, taskID, dependsOnTaskID string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO task_dependencies (id, task_id, depends_on_task_id, created_at) VALUES (?, ?, ?, ?)`,
		id.New(), taskID, dependsOnTaskID, formatTime(nowUTC()))
	return err
}

// ListDependencies returns tasks that taskID depends on.
func (r *TaskRepo) ListDependencies(ctx context.Context, taskID string) ([]model.Dependency, error) {
	return r.listLinks(ctx, taskID, true)
}

// ListDependents returns tasks that depend on taskID.
func (r *TaskRepo) ListDependents(ctx context.Context, taskID string) ([]model.Dependency, error) {
	return r.listLinks(ctx, taskID, false)
}

func (r *TaskRepo) listLinks(ctx context.Context, anchor string, anchorIsTask bool) ([]model.Dependency, error) {
	var (
		query string
		args  []any
	)
	if anchorIsTask {
		query = "SELECT task_id, depends_on_task_id, created_at FROM task_dependencies WHERE task_id = ? ORDER BY created_at ASC"
		args = []any{anchor}
	} else {
		query = "SELECT task_id, depends_on_task_id, created_at FROM task_dependencies WHERE depends_on_task_id = ? ORDER BY created_at ASC"
		args = []any{anchor}
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Dependency
	for rows.Next() {
		var d model.Dependency
		var createdAt string
		if err := rows.Scan(&d.TaskID, &d.DependsOnTaskID, &createdAt); err != nil {
			return nil, err
		}
		if err := parseTime(createdAt, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// HasDependency reports whether a dependency already exists.
func (r *TaskRepo) HasDependency(ctx context.Context, taskID, dependsOnTaskID string) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM task_dependencies WHERE task_id = ? AND depends_on_task_id = ?",
		taskID, dependsOnTaskID).Scan(&one)
	return one > 0, err
}
