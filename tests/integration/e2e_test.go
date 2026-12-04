package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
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

// newFullStack builds one database and one service layer, then exposes it both
// through the HTTP router and through an MCP client session.
func newFullStack(t *testing.T) (http.Handler, string, *sdkmcp.ClientSession) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "e2e.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate database: %v", err)
	}

	logger := logging.New("error", "json")
	tokenService := auth.NewTokenService(db)
	require := tokenService.Require(nil)

	services := &handlers.Services{
		Projects:     service.NewProjectService(db),
		Requirements: service.NewRequirementService(db),
		Agents:       service.NewAgentService(db),
		Tasks:        service.NewTaskService(db),
		Bugs:         service.NewBugService(db),
		Messages:     service.NewMessageService(db),
		Tests:        service.NewTestService(db),
		Reviews:      service.NewReviewService(db),
		Artifacts:    service.NewArtifactService(db, t.TempDir()),
		Events:       service.NewEventService(db),
		Executions:   service.NewExecutionService(db),
		Scheduler:    service.NewSchedulerService(db),
		System:       service.NewSystemService(db),
		Tokens:       tokenService,
	}
	httpHandler := handlers.NewHandler(services)

	mcpServices := &mcp.Services{
		Projects:     services.Projects,
		Requirements: services.Requirements,
		Agents:       services.Agents,
		Tasks:        services.Tasks,
		Bugs:         services.Bugs,
		Messages:     services.Messages,
		Tests:        services.Tests,
		Reviews:      services.Reviews,
		Events:       services.Events,
		Executions:   services.Executions,
		Scheduler:    services.Scheduler,
	}
	mcpServer := mcp.New(mcpServices, logger.Logger)

	router := api.NewRouter(logger, api.Deps{Version: "test", StartedAt: time.Now()}, require, httpHandler, mcpServer.StreamableHTTPHandler(), nil)

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "e2e-client", Version: "0.1.0"}, nil)
	t1, t2 := sdkmcp.NewInMemoryTransports()
	token, err := tokenService.Issue("e2e", defaultPermissions(), nil, nil)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	if _, err := mcpServer.SDK().Connect(auth.WithToken(ctx, token), t1, nil); err != nil {
		t.Fatalf("connect mcp server: %v", err)
	}
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("connect mcp client: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return router, token, cs
}

// doRaw performs an HTTP request and returns the raw JSON body.
func doRaw(t *testing.T, router http.Handler, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, encErr := json.Marshal(body)
		if encErr != nil {
			t.Fatalf("marshal body: %v", encErr)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func mcpCallMap(t *testing.T, ctx context.Context, cs *sdkmcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("mcp call %s: %v", name, err)
	}
	var out map[string]any
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content of %s: %v", name, err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		t.Fatalf("tool %s returned empty structured content", name)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %s output: %v", name, err)
	}
	return out
}

// TestMCPHTTPDataConsistency verifies the MCP surface reads the same data as the
// HTTP API because both delegate to the same service layer.
func TestMCPHTTPDataConsistency(t *testing.T) {
	ctx := context.Background()
	router, token, cs := newFullStack(t)

	created := mcpCallMap(t, ctx, cs, "create_project", map[string]any{"name": "Consistency"})
	projectID, _ := created["id"].(string)
	if projectID == "" {
		t.Fatal("create_project returned empty id")
	}

	code, raw := doRaw(t, router, http.MethodGet, "/api/v1/projects/"+projectID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("HTTP get project status = %d, body = %s", code, string(raw))
	}
	var httpProject map[string]any
	if err := json.Unmarshal(raw, &httpProject); err != nil {
		t.Fatalf("decode http project: %v", err)
	}
	if httpProject["id"] != projectID || httpProject["name"] != "Consistency" {
		t.Fatalf("HTTP/MCP mismatch: http=%v", httpProject)
	}

	// Create a task through HTTP, read it back through MCP.
	code, raw = doRaw(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"project_id": projectID, "title": "shared", "task_type": "DEVELOPMENT",
	})
	if code != http.StatusCreated {
		t.Fatalf("HTTP create task status = %d, body = %s", code, string(raw))
	}
	var httpTask map[string]any
	_ = json.Unmarshal(raw, &httpTask)
	taskID, _ := httpTask["id"].(string)

	viaMCP := mcpCallMap(t, ctx, cs, "get_task", map[string]any{"id": taskID})
	if viaMCP["status"] != httpTask["status"] || viaMCP["title"] != httpTask["title"] {
		t.Fatalf("MCP/HTTP task mismatch: mcp=%v http=%v", viaMCP, httpTask)
	}
}

// TestFullWorkflowOverHTTPAndMCP runs the PM -> DEV -> QA style flow, mixing
// both transports and asserting state transitions and events.
func TestFullWorkflowOverHTTPAndMCP(t *testing.T) {
	ctx := context.Background()
	router, token, cs := newFullStack(t)

	// PM creates the project and agents over HTTP.
	code, raw := doRaw(t, router, http.MethodPost, "/api/v1/projects", token, map[string]any{"name": "Workflow"})
	if code != http.StatusCreated {
		t.Fatalf("create project: %d %s", code, raw)
	}
	var project map[string]any
	_ = json.Unmarshal(raw, &project)
	projectID, _ := project["id"].(string)

	code, raw = doRaw(t, router, http.MethodPost, "/api/v1/agents", token, map[string]any{"name": "DEV-1", "role": "DEV"})
	var dev map[string]any
	_ = json.Unmarshal(raw, &dev)
	devID, _ := dev["id"].(string)
	code, raw = doRaw(t, router, http.MethodPost, "/api/v1/agents", token, map[string]any{"name": "QA-1", "role": "QA"})

	// PM creates a development task over HTTP.
	code, raw = doRaw(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"project_id": projectID, "title": "implement feature", "task_type": "DEVELOPMENT",
	})
	if code != http.StatusCreated {
		t.Fatalf("create task: %d %s", code, raw)
	}
	var task map[string]any
	_ = json.Unmarshal(raw, &task)
	taskID, _ := task["id"].(string)

	// DEV claims, starts, reports progress and submits via MCP.
	if got := mcpCallMap(t, ctx, cs, "claim_task", map[string]any{"task_id": taskID, "agent_id": devID}); got["status"] != "assigned" {
		t.Fatalf("after claim status = %v", got["status"])
	}
	if got := mcpCallMap(t, ctx, cs, "start_task", map[string]any{"id": taskID}); got["status"] != "in_progress" {
		t.Fatalf("after start status = %v", got["status"])
	}
	if got := mcpCallMap(t, ctx, cs, "report_progress", map[string]any{"task_id": taskID, "percent": 60}); got["status"] != "in_progress" {
		t.Fatalf("after progress status = %v", got["status"])
	}
	if got := mcpCallMap(t, ctx, cs, "submit_result", map[string]any{"task_id": taskID, "summary": "done"}); got["status"] != "submitted" {
		t.Fatalf("after submit status = %v", got["status"])
	}

	// The submitted result must not auto-complete the task.
	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/tasks/"+taskID, token, nil)
	var current map[string]any
	_ = json.Unmarshal(raw, &current)
	if current["status"] != "submitted" {
		t.Fatalf("HTTP task status = %v, want submitted", current["status"])
	}

	// Approval via HTTP completes the task.
	code, _ = doRaw(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/approve", token, nil)
	if code != http.StatusOK {
		t.Fatalf("approve task status = %d", code)
	}

	// QA creates a Bug via MCP and it is visible via HTTP.
	bug := mcpCallMap(t, ctx, cs, "create_bug", map[string]any{"project_id": projectID, "title": "regression", "severity": "major"})
	bugID, _ := bug["id"].(string)
	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/bugs?project_id="+projectID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("list bugs status = %d", code)
	}
	var bugs []map[string]any
	_ = json.Unmarshal(raw, &bugs)
	found := false
	for _, b := range bugs {
		if b["id"] == bugID {
			found = true
		}
	}
	if !found {
		t.Fatalf("MCP-created bug %s not visible via HTTP: %s", bugID, string(raw))
	}

	// Events for the project must include the key transitions.
	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/events?project_id="+projectID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("list events status = %d", code)
	}
	var events []map[string]any
	_ = json.Unmarshal(raw, &events)
	types := map[string]bool{}
	for _, e := range events {
		if v, ok := e["event_type"].(string); ok {
			types[v] = true
		}
	}
	for _, want := range []string{"PROJECT_CREATED", "TASK_CREATED", "TASK_CLAIMED", "TASK_STARTED", "TASK_PROGRESS", "TASK_SUBMITTED", "TASK_COMPLETED", "BUG_CREATED"} {
		if !types[want] {
			t.Fatalf("missing event %s; got %v", want, types)
		}
	}
}

func doMultipart(t *testing.T, router http.Handler, path, token string, fields map[string]string, filename string, data []byte) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = writer.WriteField(k, v)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, path, &buf)
	if err != nil {
		t.Fatalf("new multipart request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// TestReviewAttachmentsAndAcceptance covers review submission, attachment
// upload and the acceptance gate that completes a task.
func TestReviewAttachmentsAndAcceptance(t *testing.T) {
	router, token, _ := newFullStack(t)

	_, raw := doRaw(t, router, http.MethodPost, "/api/v1/projects", token, map[string]any{"name": "QAProj"})
	var project map[string]any
	_ = json.Unmarshal(raw, &project)
	projectID := project["id"].(string)

	_, raw = doRaw(t, router, http.MethodPost, "/api/v1/agents", token, map[string]any{"name": "REV-1", "role": "CODE_REVIEW"})
	var reviewer map[string]any
	_ = json.Unmarshal(raw, &reviewer)
	reviewerID := reviewer["id"].(string)

	_, raw = doRaw(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"project_id": projectID, "title": "feature", "task_type": "DEVELOPMENT",
	})
	var task map[string]any
	_ = json.Unmarshal(raw, &task)
	taskID := task["id"].(string)

	// A review is only valid for a submitted task; register a DEV and drive
	// the task through claim -> start -> submit first.
	_, raw = doRaw(t, router, http.MethodPost, "/api/v1/agents", token, map[string]any{"name": "DEV-1", "role": "DEV"})
	var dev map[string]any
	_ = json.Unmarshal(raw, &dev)
	devID := dev["id"].(string)
	if c, body := doRaw(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/claim", token, map[string]any{"agent_id": devID}); c != http.StatusOK {
		t.Fatalf("claim task status = %d, body = %s", c, body)
	}
	if c, body := doRaw(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/start", token, nil); c != http.StatusOK {
		t.Fatalf("start task status = %d, body = %s", c, body)
	}
	if c, body := doRaw(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/submit", token, map[string]any{"summary": "done"}); c != http.StatusOK {
		t.Fatalf("submit task status = %d, body = %s", c, body)
	}

	// Review requires a linked commit and a non-DEV approver.
	code, raw := doRaw(t, router, http.MethodPost, "/api/v1/reviews", token, map[string]any{
		"project_id": projectID, "task_id": taskID, "reviewer_agent_id": reviewerID,
		"commit_hash": "deadbeef", "summary": "ok", "findings": []string{"nit"}, "approved": true,
	})
	if code != http.StatusCreated {
		t.Fatalf("submit review status = %d, body = %s", code, raw)
	}
	var review map[string]any
	_ = json.Unmarshal(raw, &review)
	if review["status"] != "approved" {
		t.Fatalf("review status = %v", review["status"])
	}

	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/tasks/"+taskID+"/reviews", token, nil)
	if code != http.StatusOK {
		t.Fatalf("list task reviews status = %d", code)
	}
	var reviews []map[string]any
	_ = json.Unmarshal(raw, &reviews)
	if len(reviews) == 0 {
		t.Fatalf("no reviews returned: %s", raw)
	}

	// Submit a passing acceptance report: the task should complete.
	code, raw = doRaw(t, router, http.MethodPost, "/api/v1/tests/reports", token, map[string]any{
		"project_id": projectID, "task_id": taskID, "test_type": "ACCEPTANCE",
		"status": "passed", "summary": "accepted",
	})
	if code != http.StatusCreated {
		t.Fatalf("submit acceptance status = %d, body = %s", code, raw)
	}
	var report map[string]any
	_ = json.Unmarshal(raw, &report)
	reportID := report["id"].(string)

	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/tasks/"+taskID, token, nil)
	var current map[string]any
	_ = json.Unmarshal(raw, &current)
	if current["status"] != "completed" {
		t.Fatalf("task status after acceptance = %v, want completed", current["status"])
	}

	// Upload and list an attachment on the test report.
	code, raw = doMultipart(t, router, "/api/v1/tests/reports/"+reportID+"/attachments", token,
		map[string]string{"type": "SCREENSHOT"}, "shot.png", []byte("PNGDATA"))
	if code != http.StatusCreated {
		t.Fatalf("upload attachment status = %d, body = %s", code, raw)
	}
	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/tests/reports/"+reportID+"/attachments", token, nil)
	if code != http.StatusOK {
		t.Fatalf("list attachments status = %d", code)
	}
	var artifacts []map[string]any
	_ = json.Unmarshal(raw, &artifacts)
	if len(artifacts) != 1 || artifacts[0]["filename"] != "shot.png" {
		t.Fatalf("attachments = %s", raw)
	}

	// The attachment contents are downloadable.
	artifactID, _ := artifacts[0]["id"].(string)
	code, data := doRaw(t, router, http.MethodGet, "/api/v1/artifacts/"+artifactID, token, nil)
	if code != http.StatusOK || string(data) != "PNGDATA" {
		t.Fatalf("download artifact status = %d body = %q", code, string(data))
	}
}

func TestRequirementsCRUDOverHTTP(t *testing.T) {
	router, token, _ := newFullStack(t)

	_, raw := doRaw(t, router, http.MethodPost, "/api/v1/projects", token, map[string]any{"name": "ReqHTTP"})
	var project map[string]any
	_ = json.Unmarshal(raw, &project)
	projectID := project["id"].(string)

	code, raw := doRaw(t, router, http.MethodPost, "/api/v1/requirements", token, map[string]any{
		"project_id": projectID, "title": "login", "description": "must log in", "priority": "high",
	})
	if code != http.StatusCreated {
		t.Fatalf("create requirement status = %d body = %s", code, raw)
	}
	var requirement map[string]any
	_ = json.Unmarshal(raw, &requirement)
	requirementID := requirement["id"].(string)

	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/requirements?project_id="+projectID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("list requirements status = %d", code)
	}
	var list []map[string]any
	_ = json.Unmarshal(raw, &list)
	if len(list) != 1 {
		t.Fatalf("requirements = %s", raw)
	}

	code, raw = doRaw(t, router, http.MethodPut, "/api/v1/requirements/"+requirementID, token, map[string]any{"status": "open"})
	if code != http.StatusOK {
		t.Fatalf("update requirement status = %d body = %s", code, raw)
	}
	var updated map[string]any
	_ = json.Unmarshal(raw, &updated)
	if updated["status"] != "open" {
		t.Fatalf("updated status = %v", updated["status"])
	}

	code, _ = doRaw(t, router, http.MethodDelete, "/api/v1/requirements/"+requirementID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("delete requirement status = %d", code)
	}
	code, _ = doRaw(t, router, http.MethodGet, "/api/v1/requirements/"+requirementID, token, nil)
	if code != http.StatusNotFound {
		t.Fatalf("get deleted requirement status = %d, want 404", code)
	}
}

func TestTokenManagementOverHTTP(t *testing.T) {
	router, adminToken, _ := newFullStack(t)

	// Issue a second token through the API (raw token returned only once).
	code, raw := doRaw(t, router, http.MethodPost, "/api/v1/tokens", adminToken, map[string]any{
		"name": "agent-token", "permissions": []string{"PROJECT_READ", "TASK_READ"},
	})
	if code != http.StatusCreated {
		t.Fatalf("create token status = %d body = %s", code, raw)
	}
	var created map[string]any
	_ = json.Unmarshal(raw, &created)
	rawToken, _ := created["token"].(string)
	if rawToken == "" {
		t.Fatalf("create token response missing raw token: %s", raw)
	}

	// The new token works.
	code, _ = doRaw(t, router, http.MethodGet, "/api/v1/projects", rawToken, nil)
	if code != http.StatusOK {
		t.Fatalf("new token status = %d, want 200", code)
	}

	// Locate and disable it.
	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/tokens", adminToken, nil)
	var tokens []map[string]any
	_ = json.Unmarshal(raw, &tokens)
	tokenID := ""
	for _, tok := range tokens {
		if tok["name"] == "agent-token" {
			tokenID, _ = tok["id"].(string)
		}
	}
	if tokenID == "" {
		t.Fatalf("created token not listed: %s", raw)
	}
	code, _ = doRaw(t, router, http.MethodPut, "/api/v1/tokens/"+tokenID+"/status", adminToken, map[string]any{"enabled": false})
	if code != http.StatusOK {
		t.Fatalf("disable token status = %d", code)
	}

	// Disabled token is rejected.
	code, _ = doRaw(t, router, http.MethodGet, "/api/v1/projects", rawToken, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("disabled token status = %d, want 401", code)
	}
}

func TestSystemStatusSchedulerAndPagination(t *testing.T) {
	router, token, _ := newFullStack(t)

	// System status exposes database health and entity counts.
	code, raw := doRaw(t, router, http.MethodGet, "/api/v1/system/status", token, nil)
	if code != http.StatusOK {
		t.Fatalf("system status = %d body=%s", code, raw)
	}
	var sys map[string]any
	_ = json.Unmarshal(raw, &sys)
	if sys["database"] != "ok" {
		t.Fatalf("database status = %v", sys["database"])
	}
	counts, _ := sys["counts"].(map[string]any)
	if _, ok := counts["tasks"]; !ok {
		t.Fatalf("system counts missing tasks: %v", sys["counts"])
	}

	_, raw = doRaw(t, router, http.MethodPost, "/api/v1/projects", token, map[string]any{"name": "Sched"})
	var project map[string]any
	_ = json.Unmarshal(raw, &project)
	projectID := project["id"].(string)
	_, raw = doRaw(t, router, http.MethodPost, "/api/v1/agents", token, map[string]any{"name": "DEV-1", "role": "DEV"})
	var devAgent map[string]any
	_ = json.Unmarshal(raw, &devAgent)
	devID, _ := devAgent["id"].(string)
	if devID == "" {
		t.Fatalf("register agent response missing id: %s", raw)
	}

	for i := 0; i < 3; i++ {
		code, _ = doRaw(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
			"project_id": projectID, "title": "task", "task_type": "DEVELOPMENT",
		})
		if code != http.StatusCreated {
			t.Fatalf("create task: %d", code)
		}
	}

	// Scheduler reports ready tasks and auto-assigns one to the agent.
	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/scheduler/ready?project_id="+projectID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("scheduler ready = %d body=%s", code, raw)
	}
	var ready []map[string]any
	_ = json.Unmarshal(raw, &ready)
	if len(ready) != 3 {
		t.Fatalf("ready tasks = %s", raw)
	}
	code, raw = doRaw(t, router, http.MethodPost, "/api/v1/scheduler/auto-assign", token, map[string]any{
		"project_id": projectID, "agent_ids": []string{devID},
	})
	if code != http.StatusOK {
		t.Fatalf("auto assign = %d body=%s", code, raw)
	}
	var assigned []map[string]any
	_ = json.Unmarshal(raw, &assigned)
	if len(assigned) != 1 || assigned[0]["status"] != "assigned" {
		t.Fatalf("auto assigned = %s", raw)
	}

	// Pagination on the task list.
	code, raw = doRaw(t, router, http.MethodGet, "/api/v1/tasks?project_id="+projectID+"&limit=2&offset=0", token, nil)
	if code != http.StatusOK {
		t.Fatalf("paginated tasks = %d", code)
	}
	var page []map[string]any
	_ = json.Unmarshal(raw, &page)
	if len(page) != 2 {
		t.Fatalf("paginated tasks length = %d, want 2 (%s)", len(page), raw)
	}
}
