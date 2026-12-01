package executor

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"project-center/internal/database"
	"project-center/internal/repository"
)

// Manager owns the registered executors, enforces a concurrency limit and
// tracks cancellation for running executions. Status changes are persisted to
// the executions table.
type Manager struct {
	db            *database.DB
	repo          *repository.ExecutionRepo
	baseDir       string
	maxConcurrent int
	logger        *slog.Logger

	mu        sync.Mutex
	executors map[string]Executor
	cancels   map[string]context.CancelFunc
	sem       chan struct{}
	wg        sync.WaitGroup
	onStart   func(ExecutionRequest)
	onFinish  func(ExecutionRequest, *ExecutionResult)
}

// NewManager creates an executor manager. Output files are stored under baseDir.
func NewManager(db *database.DB, baseDir string, maxConcurrent int, logger *slog.Logger) *Manager {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil && logger != nil {
		logger.Warn("create execution storage directory failed", "path", baseDir, "error", err)
	}
	return &Manager{
		db:            db,
		repo:          repository.NewExecutionRepo(db),
		baseDir:       baseDir,
		maxConcurrent: maxConcurrent,
		logger:        logger,
		executors:     make(map[string]Executor),
		cancels:       make(map[string]context.CancelFunc),
		sem:           make(chan struct{}, maxConcurrent),
	}
}

// Register adds an executor under its (upper-cased) name.
func (m *Manager) Register(ex Executor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.executors[strings.ToUpper(ex.Name())] = ex
}

// SetOnStart registers the callback invoked after an execution is marked
// running and before the process starts. The dispatcher uses it to persist
// EXECUTION_STARTED after the execution record exists.
func (m *Manager) SetOnStart(f func(ExecutionRequest)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onStart = f
}

// SetOnFinish registers the callback invoked after the execution's terminal
// state is persisted. The dispatcher uses it to update the owning task and
// write EXECUTION_* / TASK_* events in one transaction.
func (m *Manager) SetOnFinish(f func(ExecutionRequest, *ExecutionResult)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onFinish = f
}

// Lookup finds an executor by type name.
func (m *Manager) Lookup(name string) (Executor, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex, ok := m.executors[strings.ToUpper(name)]
	return ex, ok
}

// Submit starts an execution asynchronously. The caller should have created the
// executions row already; this method updates its status as it progresses.
func (m *Manager) Submit(req ExecutionRequest) error {
	ex, ok := m.Lookup(req.ExecutorType)
	if !ok {
		return fmt.Errorf("unknown executor type %q", req.ExecutorType)
	}
	if req.Timeout <= 0 {
		req.Timeout = time.Hour
	}
	if req.StdoutPath == "" {
		req.StdoutPath = filepath.Join(m.baseDir, req.ExecutionID, "stdout.log")
	}
	if req.StderrPath == "" {
		req.StderrPath = filepath.Join(m.baseDir, req.ExecutionID, "stderr.log")
	}

	m.sem <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), req.Timeout)

	m.mu.Lock()
	m.cancels[req.ExecutionID] = cancel
	m.wg.Add(1)
	m.mu.Unlock()

	go func() {
		defer m.wg.Done()
		defer func() {
			<-m.sem
			cancel()
			m.mu.Lock()
			delete(m.cancels, req.ExecutionID)
			m.mu.Unlock()
		}()

		started := time.Now().UTC()
		_ = m.repo.UpdateStatus(context.Background(), req.ExecutionID, "running", &started, nil, nil)
		if m.onStart != nil {
			m.onStart(req)
		}

		res, err := ex.Execute(ctx, req)
		finished := time.Now().UTC()
		if res == nil {
			res = &ExecutionResult{ExecutionID: req.ExecutionID, Status: "failed", ExitCode: -1}
		}
		if err != nil && res.ErrorMessage == "" {
			res.ErrorMessage = err.Error()
			if res.Status == "completed" {
				res.Status = "failed"
			}
		}
		if m.logger != nil {
			m.logger.Info("execution_finished",
				"execution_id", req.ExecutionID,
				"status", res.Status,
				"exit_code", res.ExitCode,
				"error", res.ErrorMessage,
			)
		}
		_ = m.repo.Finalize(context.Background(), req.ExecutionID, res.Status, &started, &finished,
			res.ExitCode, res.StdoutPath, res.StderrPath, res.ErrorMessage)
		if m.onFinish != nil {
			m.onFinish(req, res)
		}
	}()
	return nil
}

// Cancel requests cancellation of a running execution. Cancelling makes the
// process watcher kill the whole process group.
func (m *Manager) Cancel(_ context.Context, executionID string) error {
	m.mu.Lock()
	cancel := m.cancels[executionID]
	m.mu.Unlock()
	if cancel == nil {
		return fmt.Errorf("execution %s is not running", executionID)
	}
	cancel()
	return nil
}

// Running returns the ids currently executing.
func (m *Manager) Running() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.cancels))
	for id := range m.cancels {
		out = append(out, id)
	}
	return out
}

// Wait blocks until all in-flight executions finish.
func (m *Manager) Wait() { m.wg.Wait() }
