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

// TaskService owns the task lifecycle, including the state machine, task
// dependencies and submission results.
type TaskService struct {
	db *database.DB
}

func NewTaskService(db *database.DB) *TaskService { return &TaskService{db: db} }

var taskTypes = map[string]bool{
	"REQUIREMENT": true, "DESIGN": true, "DEVELOPMENT": true, "CODE_REVIEW": true,
	"WHITEBOX_TEST": true, "BLACKBOX_TEST": true, "BUG_FIX": true, "DOCUMENTATION": true,
	"RELEASE": true, "OTHER": true,
}

var taskPriorities = map[string]bool{
	"low": true, "normal": true, "high": true, "critical": true,
}

// taskTransitions is the only allowed status graph. Any transition not listed
// is rejected so callers cannot jump states arbitrarily.
var taskTransitions = map[model.TaskStatus][]model.TaskStatus{
	model.TaskDraft:      {model.TaskAssigned, model.TaskBlocked, model.TaskCancelled},
	model.TaskPending:    {model.TaskAssigned, model.TaskBlocked, model.TaskCancelled},
	model.TaskAssigned:   {model.TaskInProgress, model.TaskCancelled, model.TaskBlocked},
	model.TaskInProgress: {model.TaskSubmitted, model.TaskFailed, model.TaskBlocked, model.TaskCancelled},
	model.TaskSubmitted:  {model.TaskReviewing, model.TaskCompleted, model.TaskFailed, model.TaskBlocked},
	model.TaskReviewing:  {model.TaskCompleted, model.TaskFailed, model.TaskBlocked},
	model.TaskTesting:    {model.TaskCompleted, model.TaskFailed, model.TaskBlocked},
	model.TaskBlocked:    {model.TaskInProgress, model.TaskPending, model.TaskCancelled},
	model.TaskFailed:     {model.TaskInProgress, model.TaskPending, model.TaskCancelled},
	model.TaskCompleted:  {model.TaskCompleted, model.TaskCancelled},
	model.TaskCancelled:  {model.TaskPending},
}

func canTransition(from, to model.TaskStatus) bool {
	for _, s := range taskTransitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

type CreateTaskInput struct {
	ProjectID    string
	Title        string
	Description  string
	TaskType     string
	Priority     string
	ParentTaskID *string
	Deadline     *time.Time
	CreatedBy    *string
}

type UpdateTaskInput struct {
	Title        string
	Description  string
	ParentTaskID *string
	TaskType     string
	Priority     string
	Deadline     *time.Time
}

// SubmitResultInput is the payload submitted when a task is finished. Submitting
// a result does not complete the task; review and test flows must approve it.
type SubmitResultInput struct {
	Summary      string
	ChangedFiles []string
	GitCommit    string
	TestResults  []string
	Artifacts    []string
	Notes        string
}

// Create creates a pending task.
func (s *TaskService) Create(ctx context.Context, in CreateTaskInput) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.Task{}, err
		}
		if strings.TrimSpace(in.Title) == "" {
			return model.Task{}, &TxError{"task title must not be empty"}
		}
		if !taskTypes[strings.ToUpper(in.TaskType)] {
			return model.Task{}, &TxError{"unknown task type"}
		}
		priority := strings.ToLower(in.Priority)
		if priority == "" {
			priority = "normal"
		}
		if !taskPriorities[priority] {
			return model.Task{}, &TxError{"unknown task priority"}
		}
		task := model.Task{
			ID:           id.New(),
			ProjectID:    in.ProjectID,
			Title:        in.Title,
			Description:  in.Description,
			TaskType:     strings.ToUpper(in.TaskType),
			Priority:     priority,
			Status:       model.TaskPending,
			ParentTaskID: in.ParentTaskID,
			CreatedBy:    in.CreatedBy,
			Deadline:     in.Deadline,
		}
		if err := newTaskRepo(tx).Create(ctx, &task); err != nil {
			return model.Task{}, err
		}
		return task, emitEvent(ctx, tx, &in.ProjectID, "TASK_CREATED", "TASK", task.ID, jsonMarshal(&task))
	})
}

func (s *TaskService) Get(ctx context.Context, id string) (*model.Task, error) {
	return newTaskRepo(s.db).Get(ctx, id)
}

// ListAll returns all tasks.
func (s *TaskService) ListAll(ctx context.Context) ([]model.Task, error) {
	return newTaskRepo(s.db).ListAll(ctx)
}

func (s *TaskService) ListByProject(ctx context.Context, projectID string) ([]model.Task, error) {
	return newTaskRepo(s.db).ListByProject(ctx, projectID)
}

func (s *TaskService) ListByAgent(ctx context.Context, agentID string) ([]model.Task, error) {
	return newTaskRepo(s.db).ListByAgent(ctx, agentID)
}

// Update applies non-status fields.
func (s *TaskService) Update(ctx context.Context, id string, in UpdateTaskInput) (*model.Task, error) {
	task, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	updated := *task
	if in.Title != "" {
		updated.Title = in.Title
	}
	if in.Description != "" {
		updated.Description = in.Description
	}
	if in.ParentTaskID != nil {
		updated.ParentTaskID = in.ParentTaskID
	}
	if in.TaskType != "" {
		if !taskTypes[strings.ToUpper(in.TaskType)] {
			return nil, &TxError{"unknown task type"}
		}
		updated.TaskType = strings.ToUpper(in.TaskType)
	}
	if in.Priority != "" {
		if !taskPriorities[strings.ToLower(in.Priority)] {
			return nil, &TxError{"unknown task priority"}
		}
		updated.Priority = strings.ToLower(in.Priority)
	}
	if in.Deadline != nil {
		updated.Deadline = in.Deadline
	}
	if err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newTaskRepo(tx).Update(ctx, &updated)
	}); err != nil {
		return nil, err
	}
	return &updated, nil
}

// Assign assigns an agent to a pending task.
func (s *TaskService) Assign(ctx context.Context, id, agentID string) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if _, err := newAgentRepo(tx).Get(ctx, agentID); err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskPending {
			return model.Task{}, &TxError{"task can only be assigned from pending"}
		}
		if err := newTaskRepo(tx).SetAssignedAgent(ctx, id, agentID, model.TaskAssigned); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskAssigned
		task.AssignedAgentID = &agentID
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_ASSIGNED", "TASK", id,
			jsonMarshal(map[string]string{"agent_id": agentID}))
	})
}

// Claim lets an agent take a pending task. Only one agent can claim a task.
func (s *TaskService) Claim(ctx context.Context, id, agentID string) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if _, err := newAgentRepo(tx).Get(ctx, agentID); err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskPending {
			return model.Task{}, &TxError{"task cannot be claimed in status " + string(task.Status)}
		}
		satisfied, err := s.dependenciesSatisfiedTx(ctx, tx, task.ID)
		if err != nil {
			return model.Task{}, err
		}
		if !satisfied {
			return model.Task{}, &TxError{"task has unmet dependencies"}
		}
		claimed, err := newTaskRepo(tx).Claim(ctx, id, agentID)
		if err != nil {
			return model.Task{}, err
		}
		if !claimed {
			return model.Task{}, &TxError{"task was already claimed by another agent"}
		}
		task.Status = model.TaskAssigned
		task.AssignedAgentID = &agentID
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_CLAIMED", "TASK", id,
			jsonMarshal(map[string]string{"agent_id": agentID}))
	})
}

// Release releases an assigned task back to pending.
func (s *TaskService) Release(ctx context.Context, id string) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskAssigned {
			return model.Task{}, &TxError{"only an assigned task can be released"}
		}
		if err := newTaskRepo(tx).ClearAssignment(ctx, id); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskPending
		task.AssignedAgentID = nil
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_RELEASED", "TASK", id, "")
	})
}

// Start moves an assigned task to in_progress.
func (s *TaskService) Start(ctx context.Context, id string) (*model.Task, error) {
	return s.transition(ctx, id, model.TaskInProgress, "TASK_STARTED", nil)
}

// Progress reports progress for an in_progress task (does not change status).
func (s *TaskService) Progress(ctx context.Context, id string, percent int) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskInProgress {
			return model.Task{}, &TxError{"progress can only be reported for an in_progress task"}
		}
		if err := newTaskRepo(tx).Update(ctx, &model.Task{ID: id}); err != nil {
			return model.Task{}, err
		}
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_PROGRESS", "TASK", id,
			jsonMarshal(map[string]int{"percent": percent}))
	})
}

// Submit records the submission result of an in_progress task.
func (s *TaskService) Submit(ctx context.Context, id string, result SubmitResultInput) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskInProgress {
			return model.Task{}, &TxError{"only an in_progress task can be submitted"}
		}
		if err := newTaskRepo(tx).SetStatus(ctx, id, model.TaskSubmitted); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskSubmitted
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_SUBMITTED", "TASK", id,
			jsonMarshal(map[string]any{"result": result}))
	})
}

// Reject sends a submitted task back to in_progress for rework.
func (s *TaskService) Reject(ctx context.Context, id string) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskSubmitted && task.Status != model.TaskReviewing {
			return model.Task{}, &TxError{"only a submitted or reviewing task can be rejected"}
		}
		if err := newTaskRepo(tx).SetStatus(ctx, id, model.TaskInProgress); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskInProgress
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_REJECTED", "TASK", id, "")
	})
}

// Complete marks a task completed. Only submitted/reviewing/testing tasks can
// be completed; a developer cannot skip review and acceptance.
func (s *TaskService) Complete(ctx context.Context, id string) (*model.Task, error) {
	return s.transition(ctx, id, model.TaskCompleted, "TASK_COMPLETED", nil)
}

// Cancel cancels a task in an allowed state.
func (s *TaskService) Cancel(ctx context.Context, id string) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if !canTransition(task.Status, model.TaskCancelled) {
			return model.Task{}, &TxError{"task cannot be cancelled from " + string(task.Status)}
		}
		if err := newTaskRepo(tx).SetStatus(ctx, id, model.TaskCancelled); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskCancelled
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_CANCELLED", "TASK", id, "")
	})
}

// Block sets a task to blocked and records the reason.
func (s *TaskService) Block(ctx context.Context, id, reason string) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if !canTransition(task.Status, model.TaskBlocked) {
			return model.Task{}, &TxError{"task cannot be blocked from " + string(task.Status)}
		}
		if err := newTaskRepo(tx).SetStatus(ctx, id, model.TaskBlocked); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskBlocked
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_BLOCKED", "TASK", id,
			jsonMarshal(map[string]string{"reason": reason}))
	})
}

// transition validates a status transition and applies it with an event.
func (s *TaskService) transition(ctx context.Context, id string, to model.TaskStatus, eventType string, payload any) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if !canTransition(task.Status, to) {
			return model.Task{}, &TxError{"cannot transition task from " + string(task.Status) + " to " + string(to)}
		}
		if to == model.TaskCompleted {
			if err := newTaskRepo(tx).SetCompleted(ctx, id); err != nil {
				return model.Task{}, err
			}
		} else if err := newTaskRepo(tx).SetStatus(ctx, id, to); err != nil {
			return model.Task{}, err
		}
		task.Status = to
		p := ""
		if payload != nil {
			p = jsonMarshal(payload)
		}
		return *task, emitEvent(ctx, tx, &task.ProjectID, eventType, "TASK", id, p)
	})
}

// AddDependency records taskID depends on dependsOnTaskID, rejecting cycles.
func (s *TaskService) AddDependency(ctx context.Context, taskID, dependsOnTaskID string) (*model.Dependency, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Dependency, error) {
		task, err := newTaskRepo(tx).Get(ctx, taskID)
		if err != nil {
			return model.Dependency{}, err
		}
		dep, err := newTaskRepo(tx).Get(ctx, dependsOnTaskID)
		if err != nil {
			return model.Dependency{}, err
		}
		if task.ProjectID != dep.ProjectID {
			return model.Dependency{}, &TxError{"tasks must belong to the same project to depend on each other"}
		}
		deps, err := newTaskRepo(tx).ListDependencies(ctx, taskID)
		if err != nil {
			return model.Dependency{}, err
		}
		if createsCycle(taskID, dependsOnTaskID, deps) {
			return model.Dependency{}, &TxError{"adding this dependency would create a cycle"}
		}
		existing, err := newTaskRepo(tx).HasDependency(ctx, taskID, dependsOnTaskID)
		if err != nil {
			return model.Dependency{}, err
		}
		if existing {
			return model.Dependency{}, &TxError{"dependency already exists"}
		}
		if err := newTaskRepo(tx).AddDependency(ctx, taskID, dependsOnTaskID); err != nil {
			return model.Dependency{}, err
		}
		result := model.Dependency{TaskID: taskID, DependsOnTaskID: dependsOnTaskID, CreatedAt: time.Now().UTC()}
		return result, emitEvent(ctx, tx, &task.ProjectID, "TASK_DEPENDENCY_SET", "TASK", taskID,
			jsonMarshal(map[string]string{"depends_on": dependsOnTaskID}))
	})
}

// ListDependencies returns tasks that taskID waits for.
func (s *TaskService) ListDependencies(ctx context.Context, taskID string) ([]model.Dependency, error) {
	return newTaskRepo(s.db).ListDependencies(ctx, taskID)
}

// ListDependents returns tasks that wait for taskID.
func (s *TaskService) ListDependents(ctx context.Context, taskID string) ([]model.Dependency, error) {
	return newTaskRepo(s.db).ListDependents(ctx, taskID)
}

// dependenciesSatisfied reports whether all dependencies of a task are
// completed.
func (s *TaskService) dependenciesSatisfied(ctx context.Context, taskID string) (bool, error) {
	return s.dependenciesSatisfiedTx(ctx, s.db, taskID)
}

// dependenciesSatisfiedTx is the transaction-aware variant. Callers already
// holding the SQLite write connection must pass their tx, otherwise the single
// connection would deadlock.
func (s *TaskService) dependenciesSatisfiedTx(ctx context.Context, tx repository.DBTX, taskID string) (bool, error) {
	deps, err := newTaskRepo(tx).ListDependencies(ctx, taskID)
	if err != nil {
		return false, err
	}
	for _, d := range deps {
		depTask, err := newTaskRepo(tx).Get(ctx, d.DependsOnTaskID)
		if err != nil {
			return false, err
		}
		if depTask.Status != model.TaskCompleted {
			return false, nil
		}
	}
	return true, nil
}

// createsCycle reports whether making taskID depend on dependsOnTaskID would
// introduce a cycle, using the transitive closure of the dependency graph.
func createsCycle(taskID, dependsOnTaskID string, deps []model.Dependency) bool {
	if taskID == dependsOnTaskID {
		return true
	}
	if reachable(dependsOnTaskID, deps)[taskID] {
		return true
	}
	return reachable(taskID, deps)[dependsOnTaskID]
}

// reachable returns the set of tasks reachable from anchor via dependencies.
func reachable(anchor string, deps []model.Dependency) map[string]bool {
	seen := map[string]bool{anchor: true}
	queue := []string{anchor}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range deps {
			if d.TaskID == cur && !seen[d.DependsOnTaskID] {
				seen[d.DependsOnTaskID] = true
				queue = append(queue, d.DependsOnTaskID)
			}
		}
	}
	return seen
}
