// Package manualagent verifies agent identity, token binding and role
// permissions introduced for manually connected agents (TASK-1 phase A/B/C).
package manualagent

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"project-center/internal/auth"
	"project-center/internal/database"
	"project-center/internal/service"
)

func newManualServices(t *testing.T) (*database.DB, *service.ProjectService, *service.AgentService,
	*service.TaskService, *service.RoleService, *auth.TokenService) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "manual.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db, service.NewProjectService(db), service.NewAgentService(db),
		service.NewTaskService(db), service.NewRoleService(db), auth.NewTokenService(db)
}

func TestDefaultRolesSeeded(t *testing.T) {
	_, _, _, _, roles, _ := newManualServices(t)
	list, err := roles.List(context.Background())
	if err != nil {
		t.Fatalf("list roles: %v", err)
	}
	if len(list) < 9 {
		t.Fatalf("default roles = %d, want >= 9", len(list))
	}
	dev, err := roles.GetByKey(context.Background(), "DEV")
	if err != nil || dev == nil || !dev.Enabled {
		t.Fatalf("DEV role missing/disabled: %+v err=%v", dev, err)
	}
	allowed, err := roles.AllowsTaskType(context.Background(), "DEV", "DEVELOPMENT")
	if err != nil || !allowed {
		t.Fatalf("DEV should allow DEVELOPMENT: %v %v", allowed, err)
	}
	allowed, err = roles.AllowsTaskType(context.Background(), "DEV", "REQUIREMENT")
	if err != nil || allowed {
		t.Fatalf("DEV should not allow REQUIREMENT: %v %v", allowed, err)
	}
}

func TestAgentTokenBindingAndRevocation(t *testing.T) {
	ctx := context.Background()
	_, projects, agents, _, _, tokens := newManualServices(t)

	project, err := projects.Create(ctx, service.CreateProjectInput{Name: "Manual"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	agent, err := agents.Create(ctx, service.RegisterAgentInput{Name: "Codex-DEV", Role: "DEV"})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}

	raw, err := tokens.Issue("codex-dev", []string{"TASK_READ", "TASK_UPDATE"}, &agent.ID, &project.ID)
	if err != nil {
		t.Fatalf("issue agent token: %v", err)
	}
	tk, err := tokens.Validate(raw)
	if err != nil {
		t.Fatalf("validate agent token: %v", err)
	}
	p := auth.PrincipalFromToken(tk)
	if !p.IsAgent() || p.AgentID != agent.ID || p.IsAdmin() {
		t.Fatalf("principal = %+v, want bound agent %s", p, agent.ID)
	}

	// A token may not be bound to a non-existent agent.
	missing := "does-not-exist"
	if _, err := tokens.Issue("bad", []string{"TASK_READ"}, &missing, nil); err == nil {
		t.Fatal("expected issuing a token for a missing agent to fail")
	}

	// Revocation invalidates the raw token.
	if err := tokens.SetEnabled(ctx, tk.ID, false); err != nil {
		t.Fatalf("disable token: %v", err)
	}
	if _, err := tokens.Validate(raw); err == nil {
		t.Fatal("expected disabled token to be rejected")
	}
}

func TestAgentOwnershipAndRolePermissions(t *testing.T) {
	ctx := context.Background()
	_, projects, agents, tasks, _, _ := newManualServices(t)

	project, err := projects.Create(ctx, service.CreateProjectInput{Name: "Ownership"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	devA, err := agents.Create(ctx, service.RegisterAgentInput{Name: "DEV-A", Role: "DEV"})
	if err != nil {
		t.Fatalf("create agent A: %v", err)
	}
	devB, err := agents.Create(ctx, service.RegisterAgentInput{Name: "DEV-B", Role: "DEV"})
	if err != nil {
		t.Fatalf("create agent B: %v", err)
	}
	task, err := tasks.Create(ctx, service.CreateTaskInput{
		ProjectID: project.ID, Title: "build", TaskType: "DEVELOPMENT",
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	ctxA := auth.WithToken(ctx, &auth.Token{ID: "t-a", AgentID: &devA.ID, Role: "DEV"})
	ctxB := auth.WithToken(ctx, &auth.Token{ID: "t-b", AgentID: &devB.ID, Role: "DEV"})

	if _, err := tasks.Claim(ctxA, task.ID, devA.ID); err != nil {
		t.Fatalf("agent A claim: %v", err)
	}
	if _, err := tasks.Start(ctxA, task.ID); err != nil {
		t.Fatalf("agent A start: %v", err)
	}
	if _, err := tasks.Start(ctxB, task.ID); err == nil {
		t.Fatal("agent B must not start a task owned by agent A")
	}
	if _, err := tasks.Submit(ctxB, task.ID, service.SubmitResultInput{Summary: "stolen"}); err == nil {
		t.Fatal("agent B must not submit a task owned by agent A")
	}
	if _, err := tasks.Progress(ctxB, task.ID, 50); err == nil {
		t.Fatal("agent B must not report progress on agent A's task")
	}

	other, err := tasks.Create(ctx, service.CreateTaskInput{ProjectID: project.ID, Title: "other", TaskType: "DEVELOPMENT"})
	if err != nil {
		t.Fatalf("create other task: %v", err)
	}
	if _, err := tasks.Assign(ctxA, other.ID, devB.ID); err == nil {
		t.Fatal("a DEV agent must not assign tasks (PM/admin only)")
	}
	if _, err := tasks.Assign(ctx, other.ID, devB.ID); err != nil {
		t.Fatalf("admin assign: %v", err)
	}
}