// Package service implements the business logic layer shared by HTTP API and
// MCP tools. Services own all state transitions and persist business events
// inside the same transaction as the state change.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"project-center/internal/database"
	"project-center/internal/executor"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// taskExecutionRequested is the event type that triggers a Task->Executor run.
const taskExecutionRequested = "TASK_EXECUTION_REQUESTED"

// dispatcherOrigin marks executions created by the dispatcher so result
// callbacks only feed the owning task (manual API executions are untouched).
const dispatcherOrigin = "dispatcher"

// Dispatcher consumes persisted task execution requests and turns them into
// Agent process executions. It keeps Task, Executor and Event modules
// connected in-process: HTTP and MCP both call TaskService, which records the
// request and wakes this dispatcher after commit.
type Dispatcher struct {
	db         *database.DB
	tasks      *TaskService
	executions *ExecutionService
	events     *EventService
	manager    *executor.Manager
	logger     *slog.Logger

	pollInterval   time.Duration
	maxAttempts    int
	defaultTimeout time.Duration

	wake chan struct{}
	stop chan struct{}
	done chan struct{}

	mu      sync.Mutex
	started bool
}

// NewDispatcher builds the in-process task execution dispatcher.
func NewDispatcher(db *database.DB, tasks *TaskService, executions *ExecutionService,
	events *EventService, manager *executor.Manager, pollInterval time.Duration,
	maxAttempts int, defaultTimeout time.Duration, logger *slog.Logger) *Dispatcher {
	if pollInterval <= 0 {
		pollInterval = 5 * time.Second
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	return &Dispatcher{
		db: db, tasks: tasks, executions: executions, events: events, manager: manager,
		logger: logger, pollInterval: pollInterval, maxAttempts: maxAttempts,
		defaultTimeout: defaultTimeout,
		wake:           make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
}

// Start recovers interrupted execution records, resets stale dispatcher
// events and begins consuming events. It is idempotent.
func (d *Dispatcher) Start(ctx context.Context) error {
	d.mu.Lock()
	if d.started {
		d.mu.Unlock()
		return nil
	}
	d.started = true
	d.mu.Unlock()

	if d.manager != nil {
		d.manager.SetOnStart(d.onExecutionStart)
		d.manager.SetOnFinish(d.onExecutionFinish)
	}

	if err := d.recoverInterruptedExecutions(ctx); err != nil {
		return err
	}
	if err := repository.NewEventRepo(d.db).ResetDispatchStale(ctx, taskExecutionRequested); err != nil {
		return err
	}
	go d.loop(ctx)
	select {
	case d.wake <- struct{}{}:
	default:
	}
	return nil
}

// Stop stops the consumer loop. It is safe to call more than once.
func (d *Dispatcher) Stop() {
	d.mu.Lock()
	select {
	case <-d.stop:
	default:
		close(d.stop)
	}
	started := d.started
	d.mu.Unlock()
	if started {
		<-d.done
	}
}

// Notify wakes the dispatcher without blocking. It is registered as the
// TaskService notifier so HTTP and MCP execution requests both wake the same
// consumer after their transaction commits.
func (d *Dispatcher) Notify() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// Wait blocks until the consumer loop has exited.
func (d *Dispatcher) Wait() {
	<-d.done
}

func (d *Dispatcher) loop(ctx context.Context) {
	defer close(d.done)
	ticker := time.NewTicker(d.pollInterval)
	defer ticker.Stop()
	d.processPending(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.stop:
			return
		case <-d.wake:
			d.processPending(ctx)
		case <-ticker.C:
			d.processPending(ctx)
		}
	}
}

func (d *Dispatcher) processPending(ctx context.Context) {
	if d.events == nil {
		return
	}
	events, err := repository.NewEventRepo(d.db).ListDispatchable(ctx, taskExecutionRequested)
	if err != nil {
		if d.logger != nil {
			d.logger.Error("dispatcher list events failed", "error", err)
		}
		return
	}
	for _, ev := range events {
		if err := d.processEvent(ctx, ev); err != nil {
			if d.logger != nil {
				d.logger.Error("dispatcher process event failed", "event_id", ev.ID, "error", err)
			}
		}
	}
}

// processEvent handles one task execution request event. It never writes
// business state directly: creation and result feedback go through
// ExecutionService and TaskService.
func (d *Dispatcher) processEvent(ctx context.Context, ev model.Event) error {
	if ev.TaskID == nil {
		return d.failEvent(ctx, ev, "event has no task_id")
	}
	task, err := d.tasks.Get(ctx, *ev.TaskID)
	if err != nil {
		return d.failEvent(ctx, ev, "task not found: "+err.Error())
	}
	switch task.Status {
	case model.TaskInProgress, model.TaskAssigned:
	default:
		return d.markEventComplete(ctx, ev)
	}
	if task.AssignedAgentID == nil {
		return d.failEvent(ctx, ev, "task has no assigned agent")
	}
	ctxView, err := d.tasks.TaskContext(ctx, *ev.TaskID)
	if err != nil {
		return d.failEvent(ctx, ev, "task context failed: "+err.Error())
	}
	if ctxView.AssignedAgent == nil || ctxView.Project == nil {
		return d.failEvent(ctx, ev, "task context is missing the assigned agent or project")
	}
	execType, command, args, workingDir, prompt, env, err := d.buildExecution(ctxView.AssignedAgent, ctxView.Project, task, ctxView)
	if err != nil {
		return d.failEvent(ctx, ev, err.Error())
	}
	_, _, err = d.executions.CreateTaskExecution(ctx, TaskExecutionInput{
		ProjectID:        ctxView.Project.ID,
		TaskID:           *ev.TaskID,
		AgentID:          ctxView.AssignedAgent.ID,
		AgentRole:        ctxView.AssignedAgent.Role,
		ExecutorType:     execType,
		Command:          command,
		Args:             args,
		Prompt:           prompt,
		WorkingDirectory: workingDir,
		Env:              env,
		Timeout:          d.defaultTimeout,
	})
	if err != nil {
		if strings.Contains(err.Error(), "already has a running execution") {
			// Duplicate notification for the same task: ignore, do not start twice.
			return d.markEventComplete(ctx, ev)
		}
		attempts := ev.DispatchAttempts
		if current, getErr := repository.NewEventRepo(d.db).Get(ctx, ev.ID); getErr == nil {
			attempts = current.DispatchAttempts
		}
		if attempts < d.maxAttempts {
			_ = repository.NewEventRepo(d.db).RequeueDispatch(ctx, ev.ID)
			return nil
		}
		return d.failEvent(ctx, ev, err.Error())
	}
	return d.markEventComplete(ctx, ev)
}

// buildExecution selects the adapter based on the agent runtime type and
// builds the task context passed to the Agent.
func (d *Dispatcher) buildExecution(agent *model.Agent, project *model.Project, task *model.Task, ctxView *TaskContext) (executorType, command string, args []string, workingDir, prompt string, env []string, err error) {
	switch strings.ToUpper(agent.RuntimeType) {
	case "", "COMMAND":
		executorType = "COMMAND"
		command = agent.Endpoint
		if command == "" {
			return "", "", nil, "", "", nil, fmt.Errorf("command adapter requires agent.endpoint to be set")
		}
		args = agent.Capabilities
	default:
		switch strings.ToUpper(agent.RuntimeType) {
		case "CLAUDE_CODE", "CLAUDE":
			executorType = "CLAUDE_CODE"
		case "CODEX":
			executorType = "CODEX"
		case "HERMES":
			executorType = "HERMES"
		default:
			executorType = strings.ToUpper(agent.RuntimeType)
		}
		command = ""
		args = nil
	}
	workingDir = project.WorkingDirectory
	if workingDir == "" {
		workingDir = project.RepositoryPath
	}
	prompt = buildTaskPrompt(ctxView)
	env = make([]string, 0, 6)
	env = append(env,
		"PROJECTCENTER_PROJECT_ID="+project.ID,
		"PROJECTCENTER_TASK_ID="+task.ID,
		"PROJECTCENTER_AGENT_ID="+agent.ID,
		"PROJECTCENTER_AGENT_ROLE="+agent.Role,
		"PROJECTCENTER_TASK_CONTEXT="+jsonMarshal(ctxView),
		"PROJECTCENTER_PROMPT="+prompt,
	)
	return executorType, command, args, workingDir, prompt, env, nil
}

func buildTaskPrompt(tc *TaskContext) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are %s (%s) executing task %s.\n",
		tc.AssignedAgent.Name, tc.AssignedAgent.Role, tc.Task.ID)
	fmt.Fprintf(&b, "Project: %s\n", tc.Project.Name)
	fmt.Fprintf(&b, "Task title: %s\n", tc.Task.Title)
	fmt.Fprintf(&b, "Task description:\n%s\n", tc.Task.Description)
	fmt.Fprintf(&b, "Acceptance criteria:\n%s\n", strings.Join(tc.AcceptanceCriteria, "\n"))
	fmt.Fprintf(&b, "Dependencies:\n%s\n", renderDependencyList(tc.Dependencies))
	fmt.Fprintf(&b, "Execution history:\n%s\n", renderExecutionHistory(tc.ExecutionHistory))
	fmt.Fprintf(&b, "Reviews:\n%s\n", renderReviewList(tc.Reviews))
	fmt.Fprintf(&b, "Bugs:\n%s\n", renderBugList(tc.Bugs))
	return b.String()
}

func renderDependencyList(deps []model.Dependency) string {
	if len(deps) == 0 {
		return "(none)"
	}
	lines := make([]string, 0, len(deps))
	for _, d := range deps {
		lines = append(lines, fmt.Sprintf("%s depends on %s", d.TaskID, d.DependsOnTaskID))
	}
	return strings.Join(lines, "\n")
}

func renderExecutionHistory(execs []model.Execution) string {
	if len(execs) == 0 {
		return "(none)"
	}
	lines := make([]string, 0, len(execs))
	for _, e := range execs {
		lines = append(lines, fmt.Sprintf("execution %s: %s (exit %v)", e.ID, e.Status, e.ExitCode))
	}
	return strings.Join(lines, "\n")
}

func renderReviewList(reviews []model.Review) string {
	if len(reviews) == 0 {
		return "(none)"
	}
	lines := make([]string, 0, len(reviews))
	for _, r := range reviews {
		lines = append(lines, fmt.Sprintf("review %s: status=%s findings=%s", r.ID, r.Status, r.Findings))
	}
	return strings.Join(lines, "\n")
}

func renderBugList(bugs []model.Bug) string {
	if len(bugs) == 0 {
		return "(none)"
	}
	lines := make([]string, 0, len(bugs))
	for _, b := range bugs {
		lines = append(lines, fmt.Sprintf("bug %s: %s status=%s", b.ID, b.Title, b.Status))
	}
	return strings.Join(lines, "\n")
}

// ---- execution lifecycle callbacks ----

func (d *Dispatcher) onExecutionStart(req executor.ExecutionRequest) {
	if d.manager == nil {
		return
	}
	exec, err := repository.NewExecutionRepo(d.db).Get(context.Background(), req.ExecutionID)
	if err != nil || exec.Origin != dispatcherOrigin {
		return
	}
	if d.events == nil {
		return
	}
	projectID := &exec.ProjectID
	agentID := &exec.AgentID
	_ = d.events.Emit(context.Background(), projectID, "EXECUTION_STARTED", "EXECUTION", exec.ID,
		jsonMarshal(map[string]string{"status": "running"}),
		eventMeta{ExecutionID: &exec.ID, AgentID: agentID, ActorType: "system"})
}

func (d *Dispatcher) onExecutionFinish(req executor.ExecutionRequest, res *executor.ExecutionResult) {
	if d.manager == nil {
		return
	}
	exec, err := repository.NewExecutionRepo(d.db).Get(context.Background(), req.ExecutionID)
	if err != nil || exec.Origin != dispatcherOrigin || exec.TaskID == nil {
		return
	}
	if d.tasks == nil {
		return
	}
	outcome := ExecutionOutcome{
		ExecutionID:  exec.ID,
		TaskID:       *exec.TaskID,
		AgentID:      exec.AgentID,
		AgentRole:    exec.AgentRole,
		Status:       res.Status,
		ExitCode:     res.ExitCode,
		ErrorMessage: res.ErrorMessage,
	}
	if err := d.tasks.HandleExecutionResult(context.Background(), *exec.TaskID, outcome); err != nil {
		if d.logger != nil {
			d.logger.Error("handle execution result failed", "execution_id", exec.ID, "status", outcome.Status, "error", err)
		}
	}
}

// ---- recovery ----

func (d *Dispatcher) recoverInterruptedExecutions(ctx context.Context) error {
	execs, err := repository.NewExecutionRepo(d.db).ListActive(ctx)
	if err != nil {
		return err
	}
	for _, e := range execs {
		reason := "interrupted by service restart"
		if e.Origin == dispatcherOrigin {
			if err := repository.NewExecutionRepo(d.db).Finalize(ctx, e.ID, "failed", nil, nil, -1, "", "", reason); err != nil {
				return err
			}
			if e.TaskID != nil {
				if err := d.tasks.HandleExecutionResult(ctx, *e.TaskID, ExecutionOutcome{
					ExecutionID: e.ID, TaskID: *e.TaskID, AgentID: e.AgentID,
					Status: "failed", ErrorMessage: reason,
				}); err != nil {
					return err
				}
			}
		} else {
			if err := repository.NewExecutionRepo(d.db).Finalize(ctx, e.ID, "failed", nil, nil, -1, "", "", reason); err != nil {
				return err
			}
		}
	}
	return repository.NewEventRepo(d.db).ResetDispatchStale(ctx, taskExecutionRequested)
}

// ---- event consumption state ----

func (d *Dispatcher) markEventComplete(ctx context.Context, ev model.Event) error {
	return repository.NewEventRepo(d.db).MarkDispatchComplete(ctx, ev.ID)
}

func (d *Dispatcher) failEvent(ctx context.Context, ev model.Event, reason string) error {
	repo := repository.NewEventRepo(d.db)
	attempts, err := repo.Get(ctx, ev.ID)
	if err == nil && attempts.DispatchAttempts < d.maxAttempts {
		_ = repo.RequeueDispatch(ctx, ev.ID)
		return nil
	}
	// Give up: make sure the owning task does not stay in_progress forever.
	if ev.TaskID != nil && d.tasks != nil {
		_ = d.tasks.FailExecutionRequest(ctx, *ev.TaskID, reason)
	}
	return repo.MarkDispatchFailed(ctx, ev.ID)
}
