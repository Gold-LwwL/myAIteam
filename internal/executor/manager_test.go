package executor

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

func newTestManager(t *testing.T) (*Manager, *database.DB, string) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "exec.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate database: %v", err)
	}

	project := model.Project{ID: id.New(), Name: "exec-project", Status: model.ProjectActive}
	if err := repository.NewProjectRepo(db).Create(ctx, &project); err != nil {
		t.Fatalf("create project: %v", err)
	}

	manager := NewManager(db, filepath.Join(t.TempDir(), "storage"), 2, slog.Default())
	manager.Register(NewCommandExecutor())
	manager.Register(NewClaudeExecutor())
	manager.Register(NewCodexExecutor())
	manager.Register(NewHermesExecutor())
	return manager, db, project.ID
}

func createExecutionRecord(t *testing.T, db *database.DB, projectID, executorType, command string) string {
	t.Helper()
	ctx := context.Background()
	execID := id.New()
	err := repository.NewExecutionRepo(db).Create(ctx, &model.Execution{
		ID: execID, ProjectID: projectID, AgentID: "agent-1",
		ExecutorType: executorType, Command: command, Status: "pending",
	})
	if err != nil {
		t.Fatalf("create execution record: %v", err)
	}
	return execID
}

func getExecution(t *testing.T, db *database.DB, id string) (*model.Execution, error) {
	t.Helper()
	return repository.NewExecutionRepo(db).Get(context.Background(), id)
}

func readOutput(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read output %s: %v", path, err)
	}
	return string(raw)
}

func TestProcessExecutorSuccess(t *testing.T) {
	ctx := context.Background()
	ex := NewCommandExecutor()
	req := ExecutionRequest{
		ExecutionID: "e-success", ExecutorType: "COMMAND",
		Command: "/bin/sh", Args: []string{"-c", "echo hello"},
		StdoutPath: filepath.Join(t.TempDir(), "out.log"),
		StderrPath: filepath.Join(t.TempDir(), "err.log"),
		Timeout:    10 * time.Second,
	}
	res, err := ex.Execute(ctx, req)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.Status != "completed" || res.ExitCode != 0 {
		t.Fatalf("status=%s exit=%d want completed/0", res.Status, res.ExitCode)
	}
	if !strings.Contains(readOutput(t, res.StdoutPath), "hello") {
		t.Fatalf("stdout missing hello: %q", readOutput(t, res.StdoutPath))
	}
}

func TestProcessExecutorCapturesStdoutStderrAndExitCode(t *testing.T) {
	ctx := context.Background()
	ex := NewCommandExecutor()
	req := ExecutionRequest{
		ExecutionID: "e-code", ExecutorType: "COMMAND",
		Command: "/bin/sh", Args: []string{"-c", "echo out; echo err >&2; exit 3"},
		StdoutPath: filepath.Join(t.TempDir(), "out.log"),
		StderrPath: filepath.Join(t.TempDir(), "err.log"),
		Timeout:    10 * time.Second,
	}
	res, err := ex.Execute(ctx, req)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.Status != "failed" || res.ExitCode != 3 {
		t.Fatalf("status=%s exit=%d want failed/3", res.Status, res.ExitCode)
	}
	if strings.TrimSpace(readOutput(t, res.StdoutPath)) != "out" {
		t.Fatalf("stdout = %q", readOutput(t, res.StdoutPath))
	}
	if strings.TrimSpace(readOutput(t, res.StderrPath)) != "err" {
		t.Fatalf("stderr = %q", readOutput(t, res.StderrPath))
	}
}

func TestProcessExecutorTimeout(t *testing.T) {
	ctx := context.Background()
	ex := NewCommandExecutor()
	start := time.Now()
	req := ExecutionRequest{
		ExecutionID: "e-timeout", ExecutorType: "COMMAND",
		Command: "/bin/sh", Args: []string{"-c", "sleep 5"},
		StdoutPath: filepath.Join(t.TempDir(), "out.log"),
		StderrPath: filepath.Join(t.TempDir(), "err.log"),
		Timeout:    150 * time.Millisecond,
	}
	timedCtx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()
	res, err := ex.Execute(timedCtx, req)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.Status != "timeout" {
		t.Fatalf("status = %s, want timeout", res.Status)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
}

func TestManagerCancelStopsRunningProcess(t *testing.T) {
	ctx := context.Background()
	manager, db, projectID := newTestManager(t)

	execID := createExecutionRecord(t, db, projectID, "COMMAND", "/bin/sh -c 'sleep 30'")
	if err := manager.Submit(ExecutionRequest{
		ExecutionID: execID, ProjectID: projectID, ExecutorType: "COMMAND",
		Command: "/bin/sh", Args: []string{"-c", "sleep 30"}, Timeout: 30 * time.Second,
	}); err != nil {
		t.Fatalf("submit: %v", err)
	}

	// Wait until the execution is running before cancelling.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		exec, err := getExecution(t, db, execID)
		if err == nil && exec.Status == "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	cancelStart := time.Now()
	if err := manager.Cancel(ctx, execID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	manager.Wait()
	if elapsed := time.Since(cancelStart); elapsed > 3*time.Second {
		t.Fatalf("cancel took too long: %v", elapsed)
	}

	exec, err := getExecution(t, db, execID)
	if err != nil {
		t.Fatalf("get execution: %v", err)
	}
	if exec.Status != "cancelled" {
		t.Fatalf("status = %s, want cancelled", exec.Status)
	}
}

func TestManagerPersistsCompletion(t *testing.T) {
	manager, db, projectID := newTestManager(t)

	execID := createExecutionRecord(t, db, projectID, "COMMAND", "/bin/sh -c 'echo done'")
	if err := manager.Submit(ExecutionRequest{
		ExecutionID: execID, ProjectID: projectID, ExecutorType: "COMMAND",
		Command: "/bin/sh", Args: []string{"-c", "echo done"}, Timeout: 10 * time.Second,
	}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	manager.Wait()

	exec, err := getExecution(t, db, execID)
	if err != nil {
		t.Fatalf("get execution: %v", err)
	}
	if exec.Status != "completed" || exec.ExitCode == nil || *exec.ExitCode != 0 {
		t.Fatalf("status=%s exit=%v want completed/0", exec.Status, exec.ExitCode)
	}
	if !strings.Contains(readOutput(t, exec.StdoutPath), "done") {
		t.Fatalf("persisted stdout missing done: %q", readOutput(t, exec.StdoutPath))
	}
}