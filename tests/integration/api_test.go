// Package integration exercises the full HTTP API through real HTTP requests
// against the server stack (services + token auth + routes).
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"project-center/internal/api"
	"project-center/internal/auth"
	"project-center/internal/database"
	"project-center/internal/api/handlers"
	"project-center/internal/logging"
	"project-center/internal/service"
)

func defaultPermissions() []string {
	return []string{
		"PROJECT_READ", "PROJECT_WRITE",
		"TASK_READ", "TASK_CREATE", "TASK_UPDATE", "TASK_ASSIGN", "TASK_APPROVE",
		"BUG_READ", "BUG_CREATE", "BUG_UPDATE",
		"TEST_READ", "TEST_SUBMIT",
		"EXECUTION_READ", "EXECUTION_CREATE", "EXECUTION_CANCEL",
	}
}

func newTestStack(t *testing.T) (http.Handler, *auth.TokenService) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "itest.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrate database: %v", err)
	}

	logger := logging.New("info", "json")
	tokenService := auth.NewTokenService(db)
	require := tokenService.Require(defaultPermissions())

	services := &handlers.Services{
		Projects:   service.NewProjectService(db),
		Agents:     service.NewAgentService(db),
		Tasks:      service.NewTaskService(db),
		Bugs:       service.NewBugService(db),
		Messages:   service.NewMessageService(db),
		Tests:      service.NewTestService(db),
		Events:     service.NewEventService(db),
		Executions: service.NewExecutionService(db),
		Scheduler:  service.NewSchedulerService(db),
		Tokens:     tokenService,
	}
	httpHandler := handlers.NewHandler(services)
	router := api.NewRouter(logger, api.Deps{Version: "1.0.0", StartedAt: time.Now()}, require, httpHandler, nil)
	return router, tokenService
}

func do(t *testing.T, router http.Handler, method, path, token string, body any) (int, map[string]any) {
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
	decoded := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec.Code, decoded
}

func issueToken(t *testing.T, tokenService *auth.TokenService) string {
	t.Helper()
	token, err := tokenService.Issue("itest", defaultPermissions(), nil, nil)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	return token
}

func TestAPIEndToEnd(t *testing.T) {
	router, tokenService := newTestStack(t)
	ctx := context.Background()
	_ = ctx
	token := issueToken(t, tokenService)

	// Project create.
	code, res := do(t, router, http.MethodPost, "/api/v1/projects", token, map[string]string{
		"name": "Demo", "description": "demo project",
	})
	if code != http.StatusCreated {
		t.Fatalf("create project status = %d, body = %v", code, res)
	}
	projectID, _ := res["id"].(string)
	if projectID == "" {
		t.Fatalf("missing project id in %v", res)
	}

	// Register agents.
	code, devRes := do(t, router, http.MethodPost, "/api/v1/agents", token, map[string]string{
		"name": "DEV-1", "role": "DEV",
	})
	if code != http.StatusCreated {
		t.Fatalf("register agent status = %d, body = %v", code, devRes)
	}
	devID, _ := devRes["id"].(string)

	do(t, router, http.MethodPost, "/api/v1/agents", token, map[string]string{
		"name": "QA-1", "role": "QA",
	})

	// Create task.
	code, taskRes := do(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]string{
		"project_id": projectID, "title": "build module", "task_type": "DEVELOPMENT",
	})
	if code != http.StatusCreated {
		t.Fatalf("create task status = %d, body = %v", code, taskRes)
	}
	taskID, _ := taskRes["id"].(string)

	// Get task.
	code, _ = do(t, router, http.MethodGet, "/api/v1/tasks/"+taskID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("get task status = %d", code)
	}

	// Claim -> start -> progress -> submit.
	code, claimRes := do(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/claim", token, map[string]string{"agent_id": devID})
	if code != http.StatusOK || claimRes["status"] != "assigned" {
		t.Fatalf("claim status = %d, body = %v", code, claimRes)
	}
	code, _ = do(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/start", token, nil)
	if code != http.StatusOK {
		t.Fatalf("start status = %d", code)
	}
	code, _ = do(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/progress", token, map[string]int{"percent": 50})
	if code != http.StatusOK {
		t.Fatalf("progress status = %d", code)
	}
	code, _ = do(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/submit", token, map[string]string{"summary": "done"})
	if code != http.StatusOK {
		t.Fatalf("submit status = %d", code)
	}

	// Bug create.
	code, bugRes := do(t, router, http.MethodPost, "/api/v1/bugs", token, map[string]string{
		"project_id": projectID, "title": "crash", "severity": "critical",
	})
	if code != http.StatusCreated {
		t.Fatalf("create bug status = %d, body = %v", code, bugRes)
	}

	// Execution create + logs.
	code, execRes := do(t, router, http.MethodPost, "/api/v1/executions", token, map[string]string{
		"project_id": projectID, "agent_id": devID, "executor_type": "COMMAND",
		"command": "echo hello", "working_directory": "/tmp",
	})
	if code != http.StatusCreated {
		t.Fatalf("create execution status = %d, body = %v", code, execRes)
	}
	execID, _ := execRes["id"].(string)

	code, _ = do(t, router, http.MethodGet, "/api/v1/executions/"+execID+"/logs", token, nil)
	if code != http.StatusOK {
		t.Fatalf("execution logs status = %d", code)
	}

	// Events are queryable.
	code, _ = do(t, router, http.MethodGet, "/api/v1/events?project_id="+projectID, token, nil)
	if code != http.StatusOK {
		t.Fatalf("list events status = %d", code)
	}

	// QA agent claim second task after first is submitted (blocked by dependency).
	code, _ = do(t, router, http.MethodPost, "/api/v1/tasks/"+taskID+"/approve", token, nil)
	if code != http.StatusOK {
		t.Fatalf("approve task status = %d", code)
	}

	// Unauthenticated access is rejected.
	code, res = do(t, router, http.MethodGet, "/api/v1/projects", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list projects status = %d, body = %v", code, res)
	}
	if res["error"] == nil {
		t.Fatalf("expected error envelope, got %v", res)
	}

	// Invalid token is rejected.
	code, _ = do(t, router, http.MethodGet, "/api/v1/projects", "invalid", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d", code)
	}
}
