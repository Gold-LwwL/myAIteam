// Package dispatcher_test verifies the Task -> Event -> Dispatcher ->
// Executor -> Task closed loop with a real SQLite database, the real service
// layer and a Mock Agent CLI launched through the COMMAND adapter.
package dispatcher_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"project-center/internal/api"
	"project-center/internal/api/handlers"
	"project-center/internal/auth"
	"project-center/internal/database"
	"project-center/internal/executor"
	"project-center/internal/id"
	"project-center/internal/logging"
	"project-center/internal/mcp"
	"project-center/internal/model"
	"project-center/internal/repository"
	"project-center/internal/service"
)

var mockCLIPath string

func TestMain(m *testing.M) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	dir, err := os.MkdirTemp("", "projectcenter-mockcli")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create mockcli dir:", err)
		os.Exit(1)
	}
	mockCLIPath = filepath.Join(dir, "mockcli")
	build := exec.Command("go", "build", "-o", mockCLIPath, "./tests/mockcli")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build mockcli: %v\n%s\n", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func permissions() []string {
	return []string{
		"PROJECT_READ", "PROJECT_WRITE",
		"TASK_READ", "TASK_CREATE", "TASK_UPDATE", "TASK_ASSIGN", "TASK_APPROVE",
		"BUG_READ", "BUG_CREATE", "BUG_UPDATE",
		"TEST_READ", "TEST_SUBMIT",
		"EXECUTION_READ", "EXECUTION_CREATE", "EXECUTION_CANCEL",
	}
}

type stack struct {
	t          *testing.T
	db         *database.DB
	manager    *executor.Manager
	dispatcher *service.Dispatcher
	tasks      *service.TaskService
	executions *service.ExecutionService
	events     *service.EventService
	services   *handlers.Services
	router     http.Handler
	token      string
	projectID  string
	devAgentID string
	mcpClient  *sdkmcp.ClientSession
}

func newStack(t *testing.T, executionTimeout time.Duration) *stack {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "dispatcher.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate database: %v", err)
	}

	logger := logging.New("error", "json")
	tokenService := auth.NewTokenService(db)
	require := tokenService.Require(nil)

	manager := executor.NewManager(db, filepath.Join(t.TempDir(), "exec-logs"), 4, logger.Logger)
	manager.Register(executor.NewCommandExecutor())
	manager.Register(executor.NewClaudeExecutor())
	manager.Register(executor.NewCodexExecutor())
	manager.Register(executor.NewHermesExecutor())

	tasks := service.NewTaskService(db)
	events := service.NewEventService(db)
	executions := service.NewExecutionService(db)
	executions.SetManager(manager)
	executions.SetDefaultTimeout(executionTimeout)

	services := &handlers.Services{
		Projects:     service.NewProjectService(db),
		Requirements: service.NewRequirementService(db),
		Agents:       service.NewAgentService(db),
		Tasks:        tasks,
		Bugs:         service.NewBugService(db),
		Messages:     service.NewMessageService(db),
		Tests:        service.NewTestService(db),
		Reviews:      service.NewReviewService(db),
		Artifacts:    service.NewArtifactService(db, t.TempDir()),
		Events:       events,
		Executions:   executions,
		Scheduler:    service.NewSchedulerService(db),
		System:       service.NewSystemService(db),
		Tokens:       tokenService,
	}
	router := api.NewRouter(logger, api.Deps{Version: "test", StartedAt: time.Now()}, require,
		handlers.NewHandler(services), nil, nil)

	dispatcher := service.NewDispatcher(db, tasks, executions, events, manager,
		20*time.Millisecond, 3, executionTimeout, logger.Logger)
	tasks.SetNotifier(dispatcher.Notify)
	if err := dispatcher.Start(ctx); err != nil {
		t.Fatalf("start dispatcher: %v", err)
	}

	mcpServer := mcp.New(&mcp.Services{
		Projects: services.Projects, Requirements: services.Requirements, Agents: services.Agents,
		Tasks: services.Tasks, Bugs: services.Bugs, Messages: services.Messages, Tests: services.Tests,
		Reviews: services.Reviews, Events: services.Events, Executions: services.Executions,
		Scheduler: services.Scheduler,
	}, logger.Logger)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "dispatcher-test", Version: "0.1.0"}, nil)
	t1, t2 := sdkmcp.NewInMemoryTransports()
	adminToken, err := tokenService.Issue("admin", permissions(), nil, nil)
	if err != nil {
		t.Fatalf("issue admin token: %v", err)
	}
	if _, err := mcpServer.SDK().Connect(auth.WithToken(ctx, adminToken), t1, nil); err != nil {
		t.Fatalf("connect server: %v", err)
	}
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}

	token, err := tokenService.Issue("dispatcher", permissions(), nil, nil)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	st := &stack{
		t: t, db: db, manager: manager, dispatcher: dispatcher, tasks: tasks,
		executions: executions, events: events, services: services, router: router,
		token: token, mcpClient: cs,
	}
	t.Cleanup(func() {
		dispatcher.Stop()
		_ = cs.Close()
		manager.Wait()
		_ = db.Close()
	})

	code, raw := st.do(http.MethodPost, "/api/v1/projects", map[string]any{"name": "Dispatch-" + t.Name()})
	if code != http.StatusCreated {
		t.Fatalf("create project: %d %s", code, raw)
	}
	st.projectID = decodeID(t, raw)

	code, raw = st.do(http.MethodPost, "/api/v1/agents", map[string]any{
		"name": "DEV-MOCK", "role": "DEV", "runtime_type": "COMMAND", "endpoint": mockCLIPath,
	})
	if code != http.StatusCreated {
		t.Fatalf("register agent: %d %s", code, raw)
	}
	st.devAgentID = decodeID(t, raw)
	return st
}

func (s *stack) do(method, path string, body any) (int, []byte) {
	s.t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, path, reader)
	if err != nil {
		s.t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func decodeID(t *testing.T, raw []byte) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("missing id in %s", raw)
	}
	return id
}

func (s *stack) createTask(description string) string {
	s.t.Helper()
	code, raw := s.do(http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id": s.projectID, "title": "task", "task_type": "DEVELOPMENT",
		"description": description,
	})
	if code != http.StatusCreated {
		s.t.Fatalf("create task: %d %s", code, raw)
	}
	return decodeID(s.t, raw)
}

func (s *stack) assign(taskID string) {
	s.t.Helper()
	code, raw := s.do(http.MethodPost, "/api/v1/tasks/"+taskID+"/assign", map[string]any{"agent_id": s.devAgentID})
	if code != http.StatusOK {
		s.t.Fatalf("assign task: %d %s", code, raw)
	}
}

func (s *stack) execute(taskID string) {
	s.t.Helper()
	code, raw := s.do(http.MethodPost, "/api/v1/tasks/"+taskID+"/execute", nil)
	if code != http.StatusOK {
		s.t.Fatalf("execute task: %d %s", code, raw)
	}
}

func (s *stack) waitTaskStatus(taskID, want string, timeout time.Duration) *model.Task {
	s.t.Helper()
	deadline := time.Now().Add(timeout)
	var last *model.Task
	for time.Now().Before(deadline) {
		task, err := s.tasks.Get(context.Background(), taskID)
		if err == nil {
			last = task
			if string(task.Status) == want {
				return task
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("task %s did not reach %q; last=%+v", taskID, want, last)
	return nil
}

func (s *stack) waitExecutionStatus(taskID, want string, timeout time.Duration) *model.Execution {
	s.t.Helper()
	deadline := time.Now().Add(timeout)
	var last []model.Execution
	for time.Now().Before(deadline) {
		execs, err := s.tasks.ListTaskExecutions(context.Background(), taskID)
		if err == nil {
			last = execs
			for i := range execs {
				if execs[i].Status == want {
					return &execs[i]
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("no execution reached %q; last=%+v", want, last)
	return nil
}

func (s *stack) executionsOf(taskID string) []model.Execution {
	s.t.Helper()
	execs, err := s.tasks.ListTaskExecutions(context.Background(), taskID)
	if err != nil {
		s.t.Fatalf("list executions: %v", err)
	}
	return execs
}

func (s *stack) eventTypes() map[string]bool {
	s.t.Helper()
	projectID := s.projectID
	events, err := s.events.List(context.Background(), &projectID, "")
	if err != nil {
		s.t.Fatalf("list events: %v", err)
	}
	out := map[string]bool{}
	for _, e := range events {
		out[e.EventType] = true
	}
	return out
}

func (s *stack) logsOf(execID string) string {
	s.t.Helper()
	lines, err := s.executions.GetExecutionLogs(context.Background(), execID)
	if err != nil {
		s.t.Fatalf("get execution logs: %v", err)
	}
	return strings.Join(lines, "\n")
}

func requireEvent(t *testing.T, types map[string]bool, want ...string) {
	t.Helper()
	for _, name := range want {
		if !types[name] {
			t.Fatalf("missing event %s; got %v", name, types)
		}
	}
}

func (s *stack) waitEvent(eventType string, timeout time.Duration) {
	s.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s.eventTypes()[eventType] {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("event %s not recorded; got %v", eventType, s.eventTypes())
}

// Test 1: normal execution.
func TestDispatcherNormalExecution(t *testing.T) {
	st := newStack(t, 10*time.Second)
	taskID := st.createTask("normal development task")
	st.assign(taskID)
	st.execute(taskID)

	task := st.waitTaskStatus(taskID, "submitted", 5*time.Second)
	if task.AssignedAgentID == nil || *task.AssignedAgentID != st.devAgentID {
		t.Fatalf("task assignee = %v, want %s", task.AssignedAgentID, st.devAgentID)
	}

	execs := st.executionsOf(taskID)
	if len(execs) != 1 {
		t.Fatalf("executions = %d, want 1", len(execs))
	}
	exec := execs[0]
	if exec.Status != "completed" || exec.ExitCode == nil || *exec.ExitCode != 0 {
		t.Fatalf("execution status=%s exit=%v, want completed/0", exec.Status, exec.ExitCode)
	}
	if exec.AgentID != st.devAgentID || exec.ProjectID != st.projectID {
		t.Fatalf("execution agent/project = %s/%s", exec.AgentID, exec.ProjectID)
	}
	if exec.Origin != "dispatcher" {
		t.Fatalf("execution origin = %q, want dispatcher", exec.Origin)
	}
	logs := st.logsOf(exec.ID)
	for _, want := range []string{"MOCK_CLI_STARTED", "MOCK_CLI_DONE", "MOCK_TASK_ID=" + taskID} {
		if !strings.Contains(logs, want) {
			t.Fatalf("stdout missing %q:\n%s", want, logs)
		}
	}
	requireEvent(t, st.eventTypes(),
		"TASK_EXECUTION_REQUESTED", "EXECUTION_CREATED", "EXECUTION_STARTED",
		"EXECUTION_COMPLETED", "TASK_SUBMITTED")
}

// Test 2: execution failure then retry.
func TestDispatcherExecutionFailureAndRetry(t *testing.T) {
	st := newStack(t, 10*time.Second)
	taskID := st.createTask("MOCK_FAIL")
	st.assign(taskID)
	st.execute(taskID)

	st.waitTaskStatus(taskID, "failed", 5*time.Second)
	execs := st.executionsOf(taskID)
	if len(execs) != 1 || execs[0].Status != "failed" || execs[0].ErrorMessage == "" {
		t.Fatalf("first execution = %+v, want failed with error", execs)
	}
	requireEvent(t, st.eventTypes(), "EXECUTION_FAILED", "TASK_FAILED")

	// Retry: a failed task is allowed to request execution again.
	code, raw := st.do(http.MethodPut, "/api/v1/tasks/"+taskID, map[string]any{"description": "retry now"})
	if code != http.StatusOK {
		t.Fatalf("update task: %d %s", code, raw)
	}
	st.execute(taskID)
	st.waitTaskStatus(taskID, "submitted", 5*time.Second)

	execs = st.executionsOf(taskID)
	if len(execs) != 2 {
		t.Fatalf("executions = %d, want 2 (history retained)", len(execs))
	}
	if execs[1].Status != "completed" {
		t.Fatalf("second execution status = %s, want completed", execs[1].Status)
	}
	requireEvent(t, st.eventTypes(), "EXECUTION_COMPLETED")
}

// Test 3: execution timeout.
func TestDispatcherExecutionTimeout(t *testing.T) {
	st := newStack(t, 400*time.Millisecond)
	taskID := st.createTask("MOCK_SLEEP_MS=5000")
	st.assign(taskID)
	st.execute(taskID)

	st.waitTaskStatus(taskID, "failed", 5*time.Second)
	exec := st.waitExecutionStatus(taskID, "timeout", 5*time.Second)
	if exec.ErrorMessage == "" {
		t.Fatal("timeout execution should record an error message")
	}
	requireEvent(t, st.eventTypes(), "EXECUTION_TIMEOUT", "TASK_FAILED")
}

// Test 4: cancelling a task stops the running execution.
func TestDispatcherExecutionCancel(t *testing.T) {
	st := newStack(t, 30*time.Second)
	taskID := st.createTask("MOCK_SLEEP_MS=5000")
	st.assign(taskID)
	st.execute(taskID)
	st.waitExecutionStatus(taskID, "running", 5*time.Second)

	code, raw := st.do(http.MethodPost, "/api/v1/tasks/"+taskID+"/cancel", nil)
	if code != http.StatusOK {
		t.Fatalf("cancel task: %d %s", code, raw)
	}
	st.waitTaskStatus(taskID, "cancelled", 5*time.Second)
	st.waitExecutionStatus(taskID, "cancelled", 5*time.Second)
	requireEvent(t, st.eventTypes(), "TASK_CANCELLED")
	st.waitEvent("EXECUTION_CANCELLED", 5*time.Second)
}

// Test 5: duplicate execution request events must not start two runs.
func TestDispatcherDuplicateEvent(t *testing.T) {
	st := newStack(t, 30*time.Second)
	taskID := st.createTask("MOCK_SLEEP_MS=800")
	st.assign(taskID)
	st.execute(taskID)

	// Persist a duplicate of the same execution request event.
	projectID, devID := st.projectID, st.devAgentID
	if err := repository.NewEventRepo(st.db).Create(context.Background(), &model.Event{
		ID: id.New(), ProjectID: &projectID, EventType: "TASK_EXECUTION_REQUESTED",
		AggregateType: "TASK", AggregateID: taskID, TaskID: &taskID, AgentID: &devID,
		ActorType: "system", Payload: "{}", DispatchStatus: "pending",
	}); err != nil {
		t.Fatalf("insert duplicate event: %v", err)
	}
	st.dispatcher.Notify()

	st.waitTaskStatus(taskID, "submitted", 10*time.Second)
	if execs := st.executionsOf(taskID); len(execs) != 1 {
		t.Fatalf("duplicate event started %d executions, want 1", len(execs))
	}
}

// Test 6: concurrent execution requests for one task start only one run.
func TestDispatcherConcurrentRequests(t *testing.T) {
	st := newStack(t, 30*time.Second)
	taskID := st.createTask("MOCK_SLEEP_MS=1000")
	st.assign(taskID)

	const workers = 6
	var wg sync.WaitGroup
	var mu sync.Mutex
	var successes int
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := st.tasks.SubmitForExecution(context.Background(), taskID); err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes == 0 {
		t.Fatal("expected at least one concurrent request to be accepted")
	}

	st.waitTaskStatus(taskID, "submitted", 10*time.Second)
	if execs := st.executionsOf(taskID); len(execs) != 1 {
		t.Fatalf("concurrent requests started %d executions, want 1", len(execs))
	}
}

// Test 7: dispatcher restart recovery.
func TestDispatcherRestartRecovery(t *testing.T) {
	t.Run("pending request is recovered", func(t *testing.T) {
		st := newStack(t, 10*time.Second)
		st.dispatcher.Stop()
		taskID := st.createTask("recovered request")
		st.assign(taskID)
		if _, err := st.tasks.SubmitForExecution(context.Background(), taskID); err != nil {
			t.Fatalf("submit while dispatched stopped: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
		if execs := st.executionsOf(taskID); len(execs) != 0 {
			t.Fatalf("stopped dispatcher still started %d executions", len(execs))
		}

		restarted := service.NewDispatcher(st.db, st.tasks, st.executions, st.events, st.manager,
			20*time.Millisecond, 3, 10*time.Second, nil)
		st.tasks.SetNotifier(restarted.Notify)
		if err := restarted.Start(context.Background()); err != nil {
			t.Fatalf("restart dispatcher: %v", err)
		}
		t.Cleanup(restarted.Stop)

		st.waitTaskStatus(taskID, "submitted", 5*time.Second)
		if execs := st.executionsOf(taskID); len(execs) != 1 {
			t.Fatalf("recovered executions = %d, want 1", len(execs))
		}
	})

	t.Run("interrupted running execution is failed", func(t *testing.T) {
		st := newStack(t, 10*time.Second)
		st.dispatcher.Stop()
		taskID := st.createTask("interrupted run")
		st.assign(taskID)
		if _, err := st.tasks.SubmitForExecution(context.Background(), taskID); err != nil {
			t.Fatalf("submit before simulated crash: %v", err)
		}
		execID := id.New()
		if err := repository.NewExecutionRepo(st.db).Create(context.Background(), &model.Execution{
			ID: execID, ProjectID: st.projectID, TaskID: &taskID, AgentID: st.devAgentID,
			AgentRole: "DEV", ExecutorType: "COMMAND", Origin: "dispatcher", Command: mockCLIPath,
		}); err != nil {
			t.Fatalf("create stale execution: %v", err)
		}
		if err := repository.NewExecutionRepo(st.db).UpdateStatus(context.Background(), execID, "running", nil, nil, nil); err != nil {
			t.Fatalf("mark stale execution running: %v", err)
		}

		restarted := service.NewDispatcher(st.db, st.tasks, st.executions, st.events, st.manager,
			20*time.Millisecond, 3, 10*time.Second, nil)
		st.tasks.SetNotifier(restarted.Notify)
		if err := restarted.Start(context.Background()); err != nil {
			t.Fatalf("restart dispatcher: %v", err)
		}
		t.Cleanup(restarted.Stop)

		st.waitTaskStatus(taskID, "failed", 5*time.Second)
		exec, err := st.executions.GetExecution(context.Background(), execID)
		if err != nil {
			t.Fatalf("get stale execution: %v", err)
		}
		if exec.Status != "failed" || exec.ErrorMessage == "" {
			t.Fatalf("stale execution = %+v, want failed with error", exec)
		}
		requireEvent(t, st.eventTypes(), "EXECUTION_FAILED", "TASK_FAILED")
	})
}

// Test 8: the full task context reaches the Agent.
func TestDispatcherTaskContext(t *testing.T) {
	st := newStack(t, 10*time.Second)
	dependencyTask := st.createTask("dependency task")
	taskID := st.createTask("CONTEXT_CHECK\nMOCK_OUTPUT=CONTEXT_OK")
	code, raw := st.do(http.MethodPost, "/api/v1/tasks/"+taskID+"/dependencies",
		map[string]any{"depends_on_task_id": dependencyTask})
	if code != http.StatusOK {
		t.Fatalf("add dependency: %d %s", code, raw)
	}
	st.assign(taskID)

	// A previous failed execution so the context carries execution history.
	priorID := id.New()
	if err := repository.NewExecutionRepo(st.db).Create(context.Background(), &model.Execution{
		ID: priorID, ProjectID: st.projectID, TaskID: &taskID, AgentID: st.devAgentID,
		AgentRole: "DEV", ExecutorType: "COMMAND", Origin: "manual", Command: mockCLIPath,
	}); err != nil {
		t.Fatalf("create prior execution: %v", err)
	}
	exit := 1
	if err := repository.NewExecutionRepo(st.db).UpdateStatus(context.Background(), priorID, "failed", nil, nil, &exit); err != nil {
		t.Fatalf("mark prior execution failed: %v", err)
	}

	st.execute(taskID)
	st.waitTaskStatus(taskID, "submitted", 5*time.Second)
	execs := st.executionsOf(taskID)
	if len(execs) != 2 {
		t.Fatalf("executions = %d, want 2", len(execs))
	}
	logs := st.logsOf(execs[1].ID)
	for _, want := range []string{
		"MOCK_TASK_ID=" + taskID,
		"MOCK_DESCRIPTION=CONTEXT_CHECK",
		"MOCK_DEPENDENCIES=1",
		"MOCK_HISTORY=1",
		"CONTEXT_OK",
	} {
		if !strings.Contains(logs, want) {
			t.Fatalf("context missing %q:\n%s", want, logs)
		}
	}
}

// Test 9: MCP execution request shares the HTTP/Service execution path.
func TestMCPExecutionRequest(t *testing.T) {
	st := newStack(t, 10*time.Second)
	ctx := context.Background()

	created := mcpCall(t, ctx, st.mcpClient, "create_project", map[string]any{"name": "MCP-Proj"})
	projectID, _ := created["id"].(string)
	agent := mcpCall(t, ctx, st.mcpClient, "register_agent", map[string]any{
		"name": "MCP-DEV", "role": "DEV", "runtime_type": "COMMAND", "endpoint": mockCLIPath,
	})
	agentID, _ := agent["id"].(string)
	task := mcpCall(t, ctx, st.mcpClient, "create_task", map[string]any{
		"project_id": projectID, "title": "mcp task", "task_type": "DEVELOPMENT",
	})
	taskID, _ := task["id"].(string)
	mcpCall(t, ctx, st.mcpClient, "assign_task", map[string]any{"task_id": taskID, "agent_id": agentID})
	mcpCall(t, ctx, st.mcpClient, "request_task_execution", map[string]any{"task_id": taskID})

	st.waitTaskStatus(taskID, "submitted", 5*time.Second)

	code, raw := st.do(http.MethodGet, "/api/v1/tasks/"+taskID, nil)
	if code != http.StatusOK {
		t.Fatalf("HTTP get task: %d %s", code, raw)
	}
	var overHTTP map[string]any
	_ = json.Unmarshal(raw, &overHTTP)
	if overHTTP["status"] != "submitted" {
		t.Fatalf("HTTP task status = %v, want submitted", overHTTP["status"])
	}
	if execs := st.executionsOf(taskID); len(execs) != 1 {
		t.Fatalf("MCP-triggered executions = %d, want 1", len(execs))
	}
}

func mcpCall(t *testing.T, ctx context.Context, cs *sdkmcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("mcp %s: %v", name, err)
	}
	var out map[string]any
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return out
}
