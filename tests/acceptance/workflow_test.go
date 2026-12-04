// Package acceptance runs the complete multi-agent collaboration workflow over
// real HTTP requests and a real MCP session, verifying state transitions,
// events, and the final acceptance gate.
package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"project-center/internal/api"
	"project-center/internal/api/handlers"
	"project-center/internal/auth"
	"project-center/internal/database"
	"project-center/internal/logging"
	"project-center/internal/mcp"
	"project-center/internal/service"
)

func permissions() []string {
	return []string{
		"PROJECT_READ", "PROJECT_WRITE",
		"TASK_READ", "TASK_CREATE", "TASK_UPDATE", "TASK_ASSIGN", "TASK_APPROVE",
		"BUG_READ", "BUG_CREATE", "BUG_UPDATE",
		"TEST_READ", "TEST_SUBMIT",
		"EXECUTION_READ", "EXECUTION_CREATE", "EXECUTION_CANCEL",
	}
}

func newStack(t *testing.T) (http.Handler, string, *sdkmcp.ClientSession) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "accept.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	logger := logging.New("error", "json")
	tokenService := auth.NewTokenService(db)
	require := tokenService.Require(nil)

	services := &handlers.Services{
		Projects:   service.NewProjectService(db),
		Agents:     service.NewAgentService(db),
		Tasks:      service.NewTaskService(db),
		Bugs:       service.NewBugService(db),
		Messages:   service.NewMessageService(db),
		Tests:      service.NewTestService(db),
		Reviews:    service.NewReviewService(db),
		Artifacts:  service.NewArtifactService(db, t.TempDir()),
		Events:     service.NewEventService(db),
		Executions: service.NewExecutionService(db),
		Scheduler:  service.NewSchedulerService(db),
		Tokens:     tokenService,
	}
	httpHandler := handlers.NewHandler(services)

	mcpServices := &mcp.Services{
		Projects:   services.Projects,
		Agents:     services.Agents,
		Tasks:      services.Tasks,
		Bugs:       services.Bugs,
		Messages:   services.Messages,
		Tests:      services.Tests,
		Reviews:    services.Reviews,
		Events:     services.Events,
		Executions: services.Executions,
		Scheduler:  services.Scheduler,
	}
	mcpServer := mcp.New(mcpServices, logger.Logger)
	router := api.NewRouter(logger, api.Deps{Version: "accept", StartedAt: time.Now()}, require, httpHandler, mcpServer.StreamableHTTPHandler(), nil)

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "accept-client", Version: "0.1.0"}, nil)
	t1, t2 := sdkmcp.NewInMemoryTransports()
	token, err := tokenService.Issue("accept", permissions(), nil, nil)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	if _, err := mcpServer.SDK().Connect(auth.WithToken(ctx, token), t1, nil); err != nil {
		t.Fatalf("connect server: %v", err)
	}
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	return router, token, cs
}

func do(t *testing.T, router http.Handler, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func call(t *testing.T, ctx context.Context, cs *sdkmcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("mcp %s: %v", name, err)
	}
	var out map[string]any
	raw, _ := json.Marshal(res.StructuredContent)
	if len(raw) == 0 || string(raw) == "null" {
		t.Fatalf("mcp %s returned empty structured content", name)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return out
}

func idOf(t *testing.T, raw []byte) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode response %s: %v", raw, err)
	}
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("missing id in %s", raw)
	}
	return id
}

// TestFullCollaborationWorkflow exercises the whole PM -> DEV -> REVIEW -> QA
// -> bug fix -> retest -> acceptance flow through HTTP and MCP.
func TestFullCollaborationWorkflow(t *testing.T) {
	ctx := context.Background()
	router, token, cs := newStack(t)

	// PM creates the project and the team.
	code, raw := do(t, router, http.MethodPost, "/api/v1/projects", token, map[string]any{"name": "Launch"})
	if code != http.StatusCreated {
		t.Fatalf("create project: %d %s", code, raw)
	}
	projectID := idOf(t, raw)

	roles := map[string]string{}
	for _, spec := range []struct{ name, role string }{
		{"PM-1", "PM"}, {"DEV-1", "DEV"}, {"REV-1", "CODE_REVIEW"}, {"QA-1", "QA"},
	} {
		code, raw = do(t, router, http.MethodPost, "/api/v1/agents", token, map[string]any{"name": spec.name, "role": spec.role})
		if code != http.StatusCreated {
			t.Fatalf("register %s: %d %s", spec.name, code, raw)
		}
		roles[spec.role] = idOf(t, raw)
	}

	// PM creates the development task; DEV picks it up through MCP.
	code, raw = do(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"project_id": projectID, "title": "build login", "task_type": "DEVELOPMENT",
	})
	if code != http.StatusCreated {
		t.Fatalf("create task: %d %s", code, raw)
	}
	taskID := idOf(t, raw)

	if got := call(t, ctx, cs, "claim_task", map[string]any{"task_id": taskID, "agent_id": roles["DEV"]}); got["status"] != "assigned" {
		t.Fatalf("claim status = %v", got["status"])
	}
	if got := call(t, ctx, cs, "start_task", map[string]any{"id": taskID}); got["status"] != "in_progress" {
		t.Fatalf("start status = %v", got["status"])
	}
	call(t, ctx, cs, "report_progress", map[string]any{"task_id": taskID, "percent": 80})
	if got := call(t, ctx, cs, "submit_result", map[string]any{"task_id": taskID, "summary": "implemented", "git_commit": "c0ffee"}); got["status"] != "submitted" {
		t.Fatalf("submit status = %v", got["status"])
	}

	// REVIEW approves via HTTP; the task moves to testing.
	code, raw = do(t, router, http.MethodPost, "/api/v1/reviews", token, map[string]any{
		"project_id": projectID, "task_id": taskID, "reviewer_agent_id": roles["CODE_REVIEW"],
		"commit_hash": "c0ffee", "summary": "approved", "approved": true,
	})
	if code != http.StatusCreated {
		t.Fatalf("submit review: %d %s", code, raw)
	}
	code, raw = do(t, router, http.MethodGet, "/api/v1/tasks/"+taskID, token, nil)
	var task map[string]any
	_ = json.Unmarshal(raw, &task)
	if task["status"] != "testing" {
		t.Fatalf("after review task status = %v", task["status"])
	}

	// QA black-box test fails and raises a Bug.
	code, raw = do(t, router, http.MethodPost, "/api/v1/tests/reports", token, map[string]any{
		"project_id": projectID, "task_id": taskID, "test_type": "BLACKBOX",
		"status": "failed", "summary": "login crash", "environment": "linux",
		"create_bug_on_failure": true, "bug_title": "login crash",
	})
	if code != http.StatusCreated {
		t.Fatalf("failing test report: %d %s", code, raw)
	}
	code, raw = do(t, router, http.MethodGet, "/api/v1/bugs?project_id="+projectID, token, nil)
	var bugs []map[string]any
	_ = json.Unmarshal(raw, &bugs)
	if len(bugs) != 1 {
		t.Fatalf("expected one bug, got %s", raw)
	}
	bugID := bugs[0]["id"].(string)

	// PM assigns the bug to DEV; DEV fixes it and QA verifies.
	code, _ = do(t, router, http.MethodPost, "/api/v1/bugs/"+bugID+"/assign", token, map[string]any{"agent_id": roles["DEV"]})
	if code != http.StatusOK {
		t.Fatalf("assign bug: %d", code)
	}
	code, _ = do(t, router, http.MethodPost, "/api/v1/bugs/"+bugID+"/fix", token, nil)
	if code != http.StatusOK {
		t.Fatalf("fix bug: %d", code)
	}
	code, _ = do(t, router, http.MethodPost, "/api/v1/bugs/"+bugID+"/verify", token, nil)
	if code != http.StatusOK {
		t.Fatalf("verify bug: %d", code)
	}

	// QA retests successfully.
	code, _ = do(t, router, http.MethodPost, "/api/v1/tests/reports", token, map[string]any{
		"project_id": projectID, "task_id": taskID, "test_type": "REGRESSION",
		"status": "passed", "summary": "fixed",
	})
	if code != http.StatusCreated {
		t.Fatalf("regression pass: %d", code)
	}

	// Final acceptance completes the task; PM completes the project.
	code, _ = do(t, router, http.MethodPost, "/api/v1/tests/reports", token, map[string]any{
		"project_id": projectID, "task_id": taskID, "test_type": "ACCEPTANCE",
		"status": "passed", "summary": "accepted",
	})
	if code != http.StatusCreated {
		t.Fatalf("acceptance: %d", code)
	}
	code, raw = do(t, router, http.MethodGet, "/api/v1/tasks/"+taskID, token, nil)
	_ = json.Unmarshal(raw, &task)
	if task["status"] != "completed" {
		t.Fatalf("after acceptance task status = %v", task["status"])
	}
	code, _ = do(t, router, http.MethodPost, "/api/v1/projects/"+projectID+"/complete", token, nil)
	if code != http.StatusOK {
		t.Fatalf("complete project: %d", code)
	}
	code, raw = do(t, router, http.MethodGet, "/api/v1/projects/"+projectID, token, nil)
	var project map[string]any
	_ = json.Unmarshal(raw, &project)
	if project["status"] != "completed" {
		t.Fatalf("project status = %v", project["status"])
	}

	// Verify the event trail.
	code, raw = do(t, router, http.MethodGet, "/api/v1/events?project_id="+projectID, token, nil)
	var events []map[string]any
	_ = json.Unmarshal(raw, &events)
	types := map[string]bool{}
	for _, e := range events {
		if v, ok := e["event_type"].(string); ok {
			types[v] = true
		}
	}
	for _, want := range []string{
		"PROJECT_CREATED", "PROJECT_COMPLETED",
		"TASK_CREATED", "TASK_CLAIMED", "TASK_STARTED", "TASK_PROGRESS", "TASK_SUBMITTED",
		"REVIEW_APPROVED", "TEST_FAILED", "BUG_CREATED", "TASK_COMPLETED",
	} {
		if !types[want] {
			t.Fatalf("missing event %s; got %v", want, types)
		}
	}
}