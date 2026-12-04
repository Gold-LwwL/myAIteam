package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"project-center/internal/auth"
	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// TaskService owns the task lifecycle, including the state machine, task
// dependencies and submission results.
type TaskService struct {
	db       *database.DB
	notifier func() // wakes the in-process dispatcher after a task execution request
}

func NewTaskService(db *database.DB) *TaskService { return &TaskService{db: db} }

// SetNotifier registers the function that wakes the dispatcher when a task
// execution request has been persisted. HTTP and MCP both call this through
// the same TaskService, so both transports share one execution path.
func (s *TaskService) SetNotifier(f func()) { s.notifier = f }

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
	model.TaskSubmitted:  {model.TaskReviewing, model.TaskTesting, model.TaskInProgress, model.TaskCompleted, model.TaskFailed, model.TaskBlocked},
	model.TaskReviewing:  {model.TaskTesting, model.TaskInProgress, model.TaskCompleted, model.TaskFailed, model.TaskBlocked},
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

// requireTaskOwnership enforces that an agent principal may only mutate tasks
// assigned to itself. Admin (and unauthenticated internal/system) callers are
// trusted.
func requireTaskOwnership(ctx context.Context, task *model.Task) error {
	p := auth.PrincipalFromContext(ctx)
	if p == nil || p.IsAdmin() {
		return nil
	}
	if !p.IsAgent() {
		return &TxError{"operation requires an agent or administrator identity"}
	}
	if task.AssignedAgentID == nil || *task.AssignedAgentID != p.AgentID {
		return &TxError{"agent does not own this task"}
	}
	return nil
}

// requireManagePermission enforces PM/admin for management operations when a
// caller identity is present.
func requireManagePermission(ctx context.Context, operation string) error {
	p := auth.PrincipalFromContext(ctx)
	if p == nil || p.IsAdmin() || p.IsPM() {
		return nil
	}
	return &TxError{operation + " requires PM or administrator permission"}
}

// roleAllowsTaskTypeTx checks the configured role profile for a task type.
// Unconfigured roles keep the legacy permissive behavior.
func roleAllowsTaskTypeTx(ctx context.Context, tx repository.DBTX, roleKey, taskType string) (bool, error) {
	role, err := newRoleRepo(tx).GetByKey(ctx, strings.ToUpper(roleKey))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return true, nil
		}
		return false, err
	}
	if !role.Enabled {
		return false, nil
	}
	if len(role.AllowedTaskTypes) == 0 {
		return true, nil
	}
	for _, allowed := range role.AllowedTaskTypes {
		if strings.EqualFold(allowed, taskType) {
			return true, nil
		}
	}
	return false, nil
}

type CreateTaskInput struct {
	ProjectID          string
	Title              string
	Description        string
	AcceptanceCriteria string
	TaskType           string
	Priority           string
	ParentTaskID       *string
	Deadline           *time.Time
	CreatedBy          *string
}

type UpdateTaskInput struct {
	Title              string
	Description        string
	AcceptanceCriteria *string
	ParentTaskID       *string
	TaskType           string
	Priority           string
	Deadline           *time.Time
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
			ID:                 id.New(),
			ProjectID:          in.ProjectID,
			Title:              in.Title,
			Description:        in.Description,
			AcceptanceCriteria: in.AcceptanceCriteria,
			TaskType:           strings.ToUpper(in.TaskType),
			Priority:           priority,
			Status:             model.TaskPending,
			ParentTaskID:       in.ParentTaskID,
			CreatedBy:          in.CreatedBy,
			Deadline:           in.Deadline,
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
	if in.AcceptanceCriteria != nil {
		updated.AcceptanceCriteria = *in.AcceptanceCriteria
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
	if err := requireManagePermission(ctx, "assign_task"); err != nil {
		return nil, err
	}
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		agent, err := newAgentRepo(tx).Get(ctx, agentID)
		if err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskPending {
			return model.Task{}, &TxError{"task can only be assigned from pending"}
		}
		if err := newTaskRepo(tx).SetAssignedAgent(ctx, id, agentID, model.TaskAssigned); err != nil {
			return model.Task{}, err
		}
		assignedAt := time.Now().UTC()
		if err := newTaskRepo(tx).SetAssignedIdentity(ctx, id, agent.Role, assignedAt); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskAssigned
		task.AssignedAgentID = &agentID
		task.AssignedRole = agent.Role
		task.AssignedAt = &assignedAt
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
		agent, err := newAgentRepo(tx).Get(ctx, agentID)
		if err != nil {
			return model.Task{}, err
		}
		if p := auth.PrincipalFromContext(ctx); p != nil && !p.IsAdmin() {
			if !p.IsAgent() {
				return model.Task{}, &TxError{"claim_task requires an agent or administrator identity"}
			}
			if p.AgentID != agentID {
				return model.Task{}, &TxError{"an agent can only claim tasks as itself"}
			}
			allowed, err := roleAllowsTaskTypeTx(ctx, tx, p.Role, task.TaskType)
			if err != nil {
				return model.Task{}, err
			}
			if !allowed {
				return model.Task{}, &TxError{"role " + p.Role + " is not allowed to work on task type " + task.TaskType}
			}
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
		assignedAt := time.Now().UTC()
		if err := newTaskRepo(tx).SetAssignedIdentity(ctx, id, agent.Role, assignedAt); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskAssigned
		task.AssignedAgentID = &agentID
		task.AssignedRole = agent.Role
		task.AssignedAt = &assignedAt
		return *task, emitEventMeta(ctx, tx, &task.ProjectID, "TASK_CLAIMED", "TASK", id,
			jsonMarshal(map[string]string{"agent_id": agentID}),
			eventMeta{TaskID: &id, AgentID: &agentID, ActorType: "agent", ActorID: &agentID})
	})
}

// Release releases an assigned task back to pending.
func (s *TaskService) Release(ctx context.Context, id string) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if err := requireTaskOwnership(ctx, task); err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskAssigned {
			return model.Task{}, &TxError{"only an assigned task can be released"}
		}
		if err := newTaskRepo(tx).ClearAssignment(ctx, id); err != nil {
			return model.Task{}, err
		}
		if err := newTaskRepo(tx).SetAssignedIdentity(ctx, id, "", time.Now().UTC()); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskPending
		task.AssignedAgentID = nil
		task.AssignedRole = ""
		return *task, emitEvent(ctx, tx, &task.ProjectID, "TASK_RELEASED", "TASK", id, "")
	})
}

// Start moves an assigned task to in_progress.
func (s *TaskService) Start(ctx context.Context, id string) (*model.Task, error) {
	task, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := requireTaskOwnership(ctx, task); err != nil {
		return nil, err
	}
	return s.transition(ctx, id, model.TaskInProgress, "TASK_STARTED", nil)
}

// Progress reports progress for an in_progress task (does not change status).
func (s *TaskService) Progress(ctx context.Context, id string, percent int) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if err := requireTaskOwnership(ctx, task); err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskInProgress {
			return model.Task{}, &TxError{"progress can only be reported for an in_progress task"}
		}
		if err := newTaskRepo(tx).SetProgress(ctx, id, percent); err != nil {
			return model.Task{}, err
		}
		task.Progress = percent
		meta := eventMeta{TaskID: &id, ActorType: "system"}
		if task.AssignedAgentID != nil {
			meta.AgentID = task.AssignedAgentID
			meta.ActorType = "agent"
			meta.ActorID = task.AssignedAgentID
		}
		return *task, emitEventMeta(ctx, tx, &task.ProjectID, "TASK_PROGRESS", "TASK", id,
			jsonMarshal(map[string]int{"percent": percent}), meta)
	})
}

// Submit records the submission result of an in_progress task.
func (s *TaskService) Submit(ctx context.Context, id string, result SubmitResultInput) (*model.Task, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Task{}, err
		}
		if err := requireTaskOwnership(ctx, task); err != nil {
			return model.Task{}, err
		}
		if task.Status != model.TaskInProgress {
			return model.Task{}, &TxError{"only an in_progress task can be submitted"}
		}
		if err := newTaskRepo(tx).SetStatus(ctx, id, model.TaskSubmitted); err != nil {
			return model.Task{}, err
		}
		task.Status = model.TaskSubmitted
		meta := eventMeta{TaskID: &id, ActorType: "system"}
		if task.AssignedAgentID != nil {
			meta.AgentID = task.AssignedAgentID
			meta.ActorType = "agent"
			meta.ActorID = task.AssignedAgentID
		}
		return *task, emitEventMeta(ctx, tx, &task.ProjectID, "TASK_SUBMITTED", "TASK", id,
			jsonMarshal(map[string]any{"result": result}), meta)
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
	if err := requireManagePermission(ctx, "approve_task"); err != nil {
		return nil, err
	}
	return s.transition(ctx, id, model.TaskCompleted, "TASK_COMPLETED", nil)
}

// Cancel cancels a task in an allowed state.
func (s *TaskService) Cancel(ctx context.Context, id string) (*model.Task, error) {
	if err := requireManagePermission(ctx, "cancel_task"); err != nil {
		return nil, err
	}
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

// TaskContext is the full context assembled for an Agent when it executes a
// task, so Claude/Codex/Hermes receive the real project and task data instead
// of only a title.
type TaskContext struct {
	Task               *model.Task        `json:"task"`
	Project            *model.Project     `json:"project"`
	AssignedAgent      *model.Agent       `json:"assigned_agent"`
	Dependencies       []model.Dependency `json:"dependencies"`
	Messages           []model.Message    `json:"messages"`
	Reviews            []model.Review     `json:"reviews"`
	Bugs               []model.Bug        `json:"bugs"`
	Git                GitContext         `json:"git"`
	Artifacts          []model.Artifact   `json:"artifacts"`
	ExecutionHistory   []model.Execution  `json:"execution_history"`
	AcceptanceCriteria []string           `json:"acceptance_criteria"`
}

// GitContext holds the repository/git fields available to the Agent.
type GitContext struct {
	RepositoryURL    string `json:"repository_url"`
	RepositoryPath   string `json:"repository_path"`
	WorkingDirectory string `json:"working_directory"`
}

// TaskContext builds the execution context for a task.
func (s *TaskService) TaskContext(ctx context.Context, taskID string) (*TaskContext, error) {
	task, err := newTaskRepo(s.db).Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	project, err := newProjectRepo(s.db).Get(ctx, task.ProjectID)
	if err != nil {
		return nil, err
	}
	var assignedAgent *model.Agent
	if task.AssignedAgentID != nil {
		if agent, agentErr := newAgentRepo(s.db).Get(ctx, *task.AssignedAgentID); agentErr == nil {
			assignedAgent = agent
		}
	}
	deps, err := newTaskRepo(s.db).ListDependencies(ctx, taskID)
	if err != nil {
		return nil, err
	}
	messages, err := repository.NewMessageRepo(s.db).List(ctx, &task.ProjectID, nil, &taskID)
	if err != nil {
		return nil, err
	}
	reviews, err := repository.NewReviewRepo(s.db).ListByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	bugs, err := repository.NewBugRepo(s.db).List(ctx, &task.ProjectID, "")
	if err != nil {
		return nil, err
	}
	var bugsOut []model.Bug
	for _, b := range bugs {
		if b.TaskID != nil && *b.TaskID == taskID {
			bugsOut = append(bugsOut, b)
		}
	}
	artifacts, err := repository.NewArtifactRepo(s.db).ListByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	executions, err := repository.NewExecutionRepo(s.db).ListByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	crit := []string{task.AcceptanceCriteria}
	return &TaskContext{
		Task:               task,
		Project:            project,
		AssignedAgent:      assignedAgent,
		Dependencies:       deps,
		Messages:           messages,
		Reviews:            reviews,
		Bugs:               bugsOut,
		Git:                GitContext{RepositoryURL: project.RepositoryURL, RepositoryPath: project.RepositoryPath, WorkingDirectory: project.WorkingDirectory},
		Artifacts:          artifacts,
		ExecutionHistory:   executions,
		AcceptanceCriteria: crit,
	}, nil
}

// SubmitForExecution asks the task to start an Agent execution. It only
// records the request and wakes the dispatcher; it does not start any CLI.
func (s *TaskService) SubmitForExecution(ctx context.Context, taskID string) (*model.Task, error) {
	var out model.Task
	err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		task, err := newTaskRepo(tx).Get(ctx, taskID)
		if err != nil {
			return err
		}
		switch task.Status {
		case model.TaskAssigned, model.TaskInProgress, model.TaskFailed:
		default:
			return &TxError{"only an assigned/in_progress/failed task can request execution"}
		}
		if task.AssignedAgentID == nil {
			return &TxError{"task has no assigned agent"}
		}
		active, err := newExecutionRepo(tx).ListByTask(ctx, taskID)
		if err != nil {
			return err
		}
		for _, e := range active {
			if e.Status == "pending" || e.Status == "running" || e.Status == "starting" {
				return &TxError{"task already has a running execution"}
			}
		}
		if task.Status == model.TaskAssigned || task.Status == model.TaskFailed {
			if err := newTaskRepo(tx).SetStatus(ctx, taskID, model.TaskInProgress); err != nil {
				return err
			}
		}
		task.Status = model.TaskInProgress
		if task.AssignedAgentID != nil {
			if agent, err := newAgentRepo(tx).Get(ctx, *task.AssignedAgentID); err == nil {
				task.AssignedRole = agent.Role
			}
		}
		agentID := task.AssignedAgentID
		agentIDValue := ""
		if agentID != nil {
			agentIDValue = *agentID
		}
		err = emitEventMeta(ctx, tx, &task.ProjectID, "TASK_EXECUTION_REQUESTED", "TASK", taskID,
			jsonMarshal(map[string]string{"agent_id": agentIDValue, "task_type": task.TaskType, "task_title": task.Title}),
			eventMeta{TaskID: &taskID, AgentID: agentID, ActorType: "system"})
		if err != nil {
			return err
		}
		out = *task
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Wake the dispatcher only after the request is committed.
	if s.notifier != nil {
		s.notifier()
	}
	return &out, nil
}

// SetAssignedRoleAt persists the role and assignment timestamp for a task.
func (s *TaskService) SetAssignedRoleAt(ctx context.Context, taskID, role string, at time.Time) error {
	return newTaskRepo(s.db).SetAssignedIdentity(ctx, taskID, role, at)
}

// ListTaskExecutions returns the execution history of a task.
func (s *TaskService) ListTaskExecutions(ctx context.Context, taskID string) ([]model.Execution, error) {
	return repository.NewExecutionRepo(s.db).ListByTask(ctx, taskID)
}

// ExecutionOutcome describes the outcome of one Agent process execution that
// was started from a task, passed back to the task service.
type ExecutionOutcome struct {
	ExecutionID  string
	TaskID       string
	AgentID      string
	AgentRole    string
	Status       string // completed | failed | timeout | cancelled
	ExitCode     int
	ErrorMessage string
}

// HandleExecutionResult updates the owning task based on an execution
// outcome and records the matching task/execution events in one transaction.
func (s *TaskService) HandleExecutionResult(ctx context.Context, taskID string, outcome ExecutionOutcome) error {
	_, err := runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Task, error) {
		task, err := newTaskRepo(tx).Get(ctx, taskID)
		if err != nil {
			return model.Task{}, err
		}
		switch outcome.Status {
		case "completed":
			if task.Status == model.TaskInProgress {
				if err := newTaskRepo(tx).SetStatus(ctx, taskID, model.TaskSubmitted); err != nil {
					return model.Task{}, err
				}
			}
		case "failed":
			if task.Status == model.TaskInProgress {
				if err := newTaskRepo(tx).SetStatus(ctx, taskID, model.TaskFailed); err != nil {
					return model.Task{}, err
				}
			}
		case "timeout":
			if task.Status == model.TaskInProgress {
				if err := newTaskRepo(tx).SetStatus(ctx, taskID, model.TaskFailed); err != nil {
					return model.Task{}, err
				}
			}
		case "cancelled":
			if task.Status == model.TaskInProgress {
				if err := newTaskRepo(tx).SetStatus(ctx, taskID, model.TaskAssigned); err != nil {
					return model.Task{}, err
				}
			}
		}

		payload := map[string]any{"execution_id": outcome.ExecutionID, "exit_code": outcome.ExitCode, "error": outcome.ErrorMessage}
		taskMeta := eventMeta{
			TaskID:      &taskID,
			ExecutionID: &outcome.ExecutionID,
			AgentID:     &outcome.AgentID,
			ActorType:   "system",
		}
		if outcome.Status == "completed" {
			taskEventType := "TASK_SUBMITTED"
			taskPayload := jsonMarshal(map[string]any{"result": payload, "status": "submitted"})
			if err := emitEventMeta(ctx, tx, &task.ProjectID, taskEventType, "TASK", taskID, taskPayload, taskMeta); err != nil {
				return model.Task{}, err
			}
		} else if outcome.Status == "failed" || outcome.Status == "timeout" {
			taskEventType := "TASK_FAILED"
			taskPayload := jsonMarshal(map[string]any{"error": outcome.ErrorMessage})
			if err := emitEventMeta(ctx, tx, &task.ProjectID, taskEventType, "TASK", taskID, taskPayload, taskMeta); err != nil {
				return model.Task{}, err
			}
		}

		executionEventType := map[string]string{
			"completed": "EXECUTION_COMPLETED",
			"failed":    "EXECUTION_FAILED",
			"timeout":   "EXECUTION_TIMEOUT",
			"cancelled": "EXECUTION_CANCELLED",
		}[outcome.Status]
		if executionEventType != "" {
			if err := emitEventMeta(ctx, tx, &task.ProjectID, executionEventType, "EXECUTION", outcome.ExecutionID,
				jsonMarshal(payload), taskMeta); err != nil {
				return model.Task{}, err
			}
		}
		return *task, nil
	})
	if err != nil {
		return err
	}
	return nil
}

// SetProgress persists and records a task's progress percentage.
func (s *TaskService) SetProgress(ctx context.Context, taskID string, percent int) (*model.Task, error) {
	return s.Progress(ctx, taskID, percent)
}

// FailExecutionRequest marks an in-progress task failed after its execution
// request could not be launched. It records TASK_FAILED without an execution
// record so the task stays recoverable instead of hanging in in_progress.
func (s *TaskService) FailExecutionRequest(ctx context.Context, taskID, reason string) error {
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		task, err := newTaskRepo(tx).Get(ctx, taskID)
		if err != nil {
			return err
		}
		if task.Status != model.TaskInProgress {
			return nil
		}
		if err := newTaskRepo(tx).SetStatus(ctx, taskID, model.TaskFailed); err != nil {
			return err
		}
		meta := eventMeta{TaskID: &taskID, ActorType: "system"}
		if task.AssignedAgentID != nil {
			meta.AgentID = task.AssignedAgentID
			meta.ActorType = "agent"
			meta.ActorID = task.AssignedAgentID
		}
		return emitEventMeta(ctx, tx, &task.ProjectID, "TASK_FAILED", "TASK", taskID,
			jsonMarshal(map[string]string{"error": reason}), meta)
	})
}
