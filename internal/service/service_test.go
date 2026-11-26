package service

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"project-center/internal/database"
)

func newTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrate database: %v", err)
	}
	return db
}

func newServices(t *testing.T) (*database.DB, *ProjectService, *AgentService, *TaskService, *BugService, *EventService) {
	t.Helper()
	db := newTestDB(t)
	return db, NewProjectService(db), NewAgentService(db), NewTaskService(db), NewBugService(db), NewEventService(db)
}

func registerAgent(t *testing.T, s *AgentService, name, role string) string {
	t.Helper()
	a, err := s.Create(context.Background(), RegisterAgentInput{Name: name, Role: role})
	if err != nil {
		t.Fatalf("register agent %s: %v", name, err)
	}
	return a.ID
}

func TestPhase2CoreFlow(t *testing.T) {
	ctx := context.Background()
	_, proj, agents, tasks, bugs, events := newServices(t)

	project, err := proj.Create(ctx, CreateProjectInput{Name: "Demo", Description: "demo project"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	dev := registerAgent(t, agents, "DEV-1", "DEV")
	qa := registerAgent(t, agents, "QA-1", "QA")
	if err := proj.AddAgent(ctx, project.ID, dev); err != nil {
		t.Fatalf("link agent: %v", err)
	}

	task, err := tasks.Create(ctx, CreateTaskInput{
		ProjectID: project.ID, Title: "build module", TaskType: "DEVELOPMENT", Priority: "normal",
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	task2, err := tasks.Create(ctx, CreateTaskInput{
		ProjectID: project.ID, Title: "build module tests", TaskType: "WHITEBOX_TEST",
	})
	if err != nil {
		t.Fatalf("create task 2: %v", err)
	}

	// task2 depends on task1; it must not be claimable until task1 completes.
	if _, err := tasks.AddDependency(ctx, task2.ID, task.ID); err != nil {
		t.Fatalf("add dependency: %v", err)
	}
	if _, err := tasks.Claim(ctx, task2.ID, qa); err == nil ||
		!strings.Contains(err.Error(), "unmet dependencies") {
		t.Fatalf("expected claim to be blocked by unmet dependencies, got %v", err)
	}

	if _, err := tasks.Assign(ctx, task.ID, dev); err != nil {
		t.Fatalf("assign task: %v", err)
	}
	if _, err := tasks.Start(ctx, task.ID); err != nil {
		t.Fatalf("start task: %v", err)
	}
	if _, err := tasks.Progress(ctx, task.ID, 40); err != nil {
		t.Fatalf("progress task: %v", err)
	}
	if _, err := tasks.Submit(ctx, task.ID, SubmitResultInput{Summary: "completed module", ChangedFiles: []string{"src/mod.go"}}); err != nil {
		t.Fatalf("submit task: %v", err)
	}
	// Submitting a result must not complete the task: the status is submitted,
	// not completed.
	afterSubmit, err := tasks.Get(ctx, task.ID)
	if err != nil {
		t.Fatalf("get submitted task: %v", err)
	}
	if afterSubmit.Status != "submitted" {
		t.Fatalf("task status after submit = %q, want submitted", afterSubmit.Status)
	}
	// Completion goes through the explicit review/test-gated transition.
	if _, err := tasks.Complete(ctx, task.ID); err != nil {
		t.Fatalf("complete submitted task: %v", err)
	}

	// Now task2's dependency is satisfied, so it can be claimed.
	claimed, err := tasks.Claim(ctx, task2.ID, qa)
	if err != nil {
		t.Fatalf("claim task2 after dependency satisfied: %v", err)
	}
	if claimed.Status != "assigned" {
		t.Fatalf("claimed task status = %q, want assigned", claimed.Status)
	}

	if _, err := bugs.Create(ctx, CreateBugInput{
		ProjectID: project.ID, Title: "crash on login", Severity: "critical",
		ReproductionSteps: "enter wrong password",
	}); err != nil {
		t.Fatalf("create bug: %v", err)
	}

	evts, err := events.List(ctx, &project.ID, "")
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	types := map[string]bool{}
	for _, e := range evts {
		types[e.EventType] = true
	}
	for _, want := range []string{"PROJECT_CREATED", "TASK_CREATED", "TASK_ASSIGNED", "TASK_STARTED", "TASK_PROGRESS", "TASK_SUBMITTED", "TASK_CLAIMED", "BUG_CREATED"} {
		if !types[want] {
			t.Fatalf("missing event %s in %v", want, types)
		}
	}

	got, err := proj.Get(ctx, project.ID)
	if err != nil {
		t.Fatalf("get project: %v", err)
	}
	if got.Status != "active" {
		t.Fatalf("project status = %q, want active", got.Status)
	}
}

func TestConcurrentClaimOnlyOneAgentWins(t *testing.T) {
	ctx := context.Background()
	_, proj, agents, tasks, _, _ := newServices(t)

	project, err := proj.Create(ctx, CreateProjectInput{Name: "Concurrent", Description: "x"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	a1 := registerAgent(t, agents, "DEV-1", "DEV")
	a2 := registerAgent(t, agents, "DEV-2", "DEV")

	task, err := tasks.Create(ctx, CreateTaskInput{ProjectID: project.ID, Title: "shared task", TaskType: "DEVELOPMENT"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	const workers = 8
	var success int32
	var errCount int32
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		agentID := a1
		if i%2 == 1 {
			agentID = a2
		}
		wg.Add(1)
		go func(aid string) {
			defer wg.Done()
			_, err := tasks.Claim(ctx, task.ID, aid)
			if err == nil {
				atomic.AddInt32(&success, 1)
			} else {
				atomic.AddInt32(&errCount, 1)
			}
		}(agentID)
	}
	wg.Wait()

	if got := atomic.LoadInt32(&success); got != 1 {
		t.Fatalf("expected exactly 1 concurrent claim to succeed, got %d", got)
	}
	if got := atomic.LoadInt32(&errCount); got != workers-1 {
		t.Fatalf("expected %d non-winning claimers to be rejected, got %d", workers-1, got)
	}

	got, err := tasks.Get(ctx, task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Status != "assigned" {
		t.Fatalf("task status = %q, want assigned", got.Status)
	}
	if got.AssignedAgentID == nil {
		t.Fatal("task should have exactly one assignee after claim")
	}
}

func TestTaskStateMachineRejectsArbitraryJump(t *testing.T) {
	ctx := context.Background()
	_, proj, agents, tasks, _, _ := newServices(t)

	project, err := proj.Create(ctx, CreateProjectInput{Name: "state", Description: "x"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	devID := registerAgent(t, agents, "DEV-1", "DEV")

	task, err := tasks.Create(ctx, CreateTaskInput{ProjectID: project.ID, Title: "t", TaskType: "DEVELOPMENT"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	// pending -> completed is not an allowed transition.
	if _, err := tasks.Complete(ctx, task.ID); err == nil {
		t.Fatal("pending->completed should be rejected by the state machine")
	}
	// Blocked from assigned, then back to in_progress.
	if _, err := tasks.Assign(ctx, task.ID, devID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := tasks.Block(ctx, task.ID, "no permission"); err != nil {
		t.Fatalf("block: %v", err)
	}
	if _, err := tasks.Start(ctx, task.ID); err != nil {
		t.Fatalf("start after block: %v", err)
	}
}

