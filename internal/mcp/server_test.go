package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"project-center/internal/auth"
	"project-center/internal/database"
	"project-center/internal/service"
)

func newTestStack(t *testing.T) (*sdkmcp.ClientSession, *Services) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "mcp.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate database: %v", err)
	}

	services := &Services{
		Projects:     service.NewProjectService(db),
		Requirements: service.NewRequirementService(db),
		Agents:       service.NewAgentService(db),
		Tasks:        service.NewTaskService(db),
		Bugs:         service.NewBugService(db),
		Messages:     service.NewMessageService(db),
		Tests:        service.NewTestService(db),
		Reviews:      service.NewReviewService(db),
		Events:       service.NewEventService(db),
		Executions:   service.NewExecutionService(db),
		Scheduler:    service.NewSchedulerService(db),
	}
	server := New(services, slog.Default())
	tokenService := auth.NewTokenService(db)
	adminToken, err := tokenService.Issue("mcp-admin", []string{
		"PROJECT_READ", "PROJECT_WRITE", "TASK_READ", "TASK_CREATE", "TASK_UPDATE",
		"TASK_ASSIGN", "TASK_APPROVE", "BUG_READ", "BUG_CREATE", "BUG_UPDATE",
		"TEST_READ", "TEST_SUBMIT", "EXECUTION_READ", "EXECUTION_CREATE",
		"EXECUTION_CANCEL", "MESSAGE_SEND",
	}, nil, nil)
	if err != nil {
		t.Fatalf("issue admin token: %v", err)
	}

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "mcp-test", Version: "0.1.0"}, nil)
	t1, t2 := sdkmcp.NewInMemoryTransports()
	if _, err := server.SDK().Connect(auth.WithToken(ctx, adminToken), t1, nil); err != nil {
		t.Fatalf("connect server: %v", err)
	}
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close(); _ = db.Close() })
	return cs, services
}

// call invokes a tool and decodes its structured output into T.
func call[T any](t *testing.T, ctx context.Context, cs *sdkmcp.ClientSession, name string, args any) T {
	t.Helper()
	res, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	var out T
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content of %s: %v", name, err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		t.Fatalf("tool %s returned empty structured content", name)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %s output: %v (raw=%s)", name, err, string(raw))
	}
	return out
}

type projectView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type agentView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type taskView struct {
	ID              string  `json:"id"`
	Status          string  `json:"status"`
	AssignedAgentID *string `json:"assigned_agent_id"`
}

type bugView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type reviewView struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func TestMCPListTools(t *testing.T) {
	ctx := context.Background()
	cs, _ := newTestStack(t)
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	names := map[string]bool{}
	for _, tool := range res.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"create_task", "claim_task", "report_progress", "submit_result", "create_bug", "create_project", "get_project_events"} {
		if !names[want] {
			t.Fatalf("missing MCP tool %s; got %v", want, names)
		}
	}
}

func TestMCPTaskFlow(t *testing.T) {
	ctx := context.Background()
	cs, _ := newTestStack(t)

	project := call[projectView](t, ctx, cs, "create_project", map[string]any{"name": "MCP Demo"})
	if project.ID == "" {
		t.Fatal("create_project returned empty id")
	}
	dev := call[agentView](t, ctx, cs, "register_agent", map[string]any{"name": "DEV-1", "role": "DEV"})
	task := call[taskView](t, ctx, cs, "create_task", map[string]any{
		"project_id": project.ID, "title": "implement", "task_type": "DEVELOPMENT",
	})
	if task.Status != "pending" {
		t.Fatalf("new task status = %q, want pending", task.Status)
	}

	claimed := call[taskView](t, ctx, cs, "claim_task", map[string]any{"task_id": task.ID, "agent_id": dev.ID})
	if claimed.Status != "assigned" || claimed.AssignedAgentID == nil || *claimed.AssignedAgentID != dev.ID {
		t.Fatalf("claim did not assign: %+v", claimed)
	}

	call[taskView](t, ctx, cs, "start_task", map[string]any{"id": task.ID})
	if got := call[taskView](t, ctx, cs, "report_progress", map[string]any{"task_id": task.ID, "percent": 42}); got.Status != "in_progress" {
		t.Fatalf("after progress status = %q, want in_progress", got.Status)
	}

	submitted := call[taskView](t, ctx, cs, "submit_result", map[string]any{"task_id": task.ID, "summary": "done"})
	if submitted.Status != "submitted" {
		t.Fatalf("after submit status = %q, want submitted", submitted.Status)
	}

	bug := call[bugView](t, ctx, cs, "create_bug", map[string]any{"project_id": project.ID, "title": "boom", "severity": "critical"})
	if bug.ID == "" {
		t.Fatal("create_bug returned empty id")
	}
}

func TestMCPResources(t *testing.T) {
	ctx := context.Background()
	cs, _ := newTestStack(t)
	project := call[projectView](t, ctx, cs, "create_project", map[string]any{"name": "ResourceDemo"})

	res, err := cs.ReadResource(ctx, &sdkmcp.ReadResourceParams{URI: "project://" + project.ID + "/overview"})
	if err != nil {
		t.Fatalf("read project resource: %v", err)
	}
	if len(res.Contents) == 0 {
		t.Fatal("resource returned no contents")
	}
	if !strings.Contains(res.Contents[0].Text, "ResourceDemo") {
		t.Fatalf("project resource missing project name: %q", res.Contents[0].Text)
	}
}

func TestMCPPrompts(t *testing.T) {
	ctx := context.Background()
	cs, _ := newTestStack(t)
	res, err := cs.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("list prompts: %v", err)
	}
	names := map[string]bool{}
	for _, p := range res.Prompts {
		names[p.Name] = true
	}
	for _, want := range []string{"analyze_requirements", "implement_task", "review_code", "blackbox_test"} {
		if !names[want] {
			t.Fatalf("missing prompt %s; got %v", want, names)
		}
	}
	got, err := cs.GetPrompt(ctx, &sdkmcp.GetPromptParams{Name: "implement_task", Arguments: map[string]string{"task_id": "T-1"}})
	if err != nil {
		t.Fatalf("get prompt: %v", err)
	}
	if len(got.Messages) == 0 {
		t.Fatal("prompt returned no messages")
	}
}

func TestMCPReviewTools(t *testing.T) {
	ctx := context.Background()
	cs, _ := newTestStack(t)

	project := call[projectView](t, ctx, cs, "create_project", map[string]any{"name": "ReviewProj"})
	dev := call[agentView](t, ctx, cs, "register_agent", map[string]any{"name": "DEV-1", "role": "DEV"})
	reviewer := call[agentView](t, ctx, cs, "register_agent", map[string]any{"name": "REV-1", "role": "CODE_REVIEW"})
	task := call[taskView](t, ctx, cs, "create_task", map[string]any{
		"project_id": project.ID, "title": "reviewed work", "task_type": "DEVELOPMENT",
	})
	// Reviews require a submitted task, so run the task lifecycle first.
	call[taskView](t, ctx, cs, "claim_task", map[string]any{"task_id": task.ID, "agent_id": dev.ID})
	call[taskView](t, ctx, cs, "start_task", map[string]any{"id": task.ID})
	call[taskView](t, ctx, cs, "submit_result", map[string]any{"task_id": task.ID, "summary": "done"})

	// Development agents may not be the final approver. Tool-level failures are
	// reported through IsError rather than a transport error.
	res, err := cs.CallTool(ctx, &sdkmcp.CallToolParams{Name: "submit_review", Arguments: map[string]any{
		"project_id": project.ID, "task_id": task.ID, "reviewer_agent_id": dev.ID,
		"commit_hash": "abc123", "approved": true,
	}})
	if err != nil {
		t.Fatalf("call submit_review: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected dev self-approval to be rejected by the tool")
	}

	review := call[reviewView](t, ctx, cs, "submit_review", map[string]any{
		"project_id": project.ID, "task_id": task.ID, "reviewer_agent_id": reviewer.ID,
		"commit_hash": "abc123", "summary": "ok", "approved": true,
	})
	if review.Status != "approved" {
		t.Fatalf("review status = %q, want approved", review.Status)
	}
	fetched := call[reviewView](t, ctx, cs, "get_review", map[string]any{"id": review.ID})
	if fetched.ID != review.ID || fetched.Status != "approved" {
		t.Fatalf("get_review = %+v, want %+v", fetched, review)
	}
}

func TestMCPRequirementTools(t *testing.T) {
	ctx := context.Background()
	cs, _ := newTestStack(t)

	project := call[projectView](t, ctx, cs, "create_project", map[string]any{"name": "ReqProj"})
	created := call[requirementView](t, ctx, cs, "create_requirement", map[string]any{
		"project_id": project.ID, "title": "login", "priority": "high",
	})
	if created.ID == "" || created.Status != "draft" {
		t.Fatalf("create_requirement = %+v", created)
	}
	got := call[requirementView](t, ctx, cs, "get_requirement", map[string]any{"id": created.ID})
	if got.ID != created.ID || got.Title != "login" {
		t.Fatalf("get_requirement = %+v", got)
	}
	list := call[requirementsOutView](t, ctx, cs, "list_requirements", map[string]any{"project_id": project.ID})
	if len(list.Requirements) != 1 {
		t.Fatalf("list_requirements = %+v", list)
	}
}

type requirementView struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type requirementsOutView struct {
	Requirements []requirementView `json:"requirements"`
}
