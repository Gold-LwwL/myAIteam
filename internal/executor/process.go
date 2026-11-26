package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
)

// ProcessExecutor runs an external process with stdout/stderr captured to
// files. The process is started in its own process group so cancellation kills
// the whole tree (no runaway children). Unix-specific (Setpgid).
type ProcessExecutor struct {
	name          string
	defaultBinary string
	argBuilder    func(ExecutionRequest) []string

	mu    sync.Mutex
	procs map[string]*os.Process
}

// NewProcessExecutor builds a process executor. defaultBinary is used when the
// request does not specify a Command; argBuilder derives args (used by the CLI
// adapters).
func NewProcessExecutor(name, defaultBinary string, argBuilder func(ExecutionRequest) []string) *ProcessExecutor {
	return &ProcessExecutor{
		name:          name,
		defaultBinary: defaultBinary,
		argBuilder:    argBuilder,
		procs:         make(map[string]*os.Process),
	}
}

func (p *ProcessExecutor) Name() string { return p.name }

func (p *ProcessExecutor) Execute(ctx context.Context, req ExecutionRequest) (*ExecutionResult, error) {
	binary := req.Command
	if binary == "" {
		binary = p.defaultBinary
	}
	if binary == "" {
		return &ExecutionResult{ExecutionID: req.ExecutionID, Status: "failed", ErrorMessage: "command must not be empty"}, nil
	}
	args := req.Args
	if len(args) == 0 && p.argBuilder != nil {
		args = p.argBuilder(req)
	}

	stdoutPath := req.StdoutPath
	if stdoutPath == "" {
		stdoutPath = filepath.Join(os.TempDir(), req.ExecutionID+"-stdout.log")
	}
	stderrPath := req.StderrPath
	if stderrPath == "" {
		stderrPath = filepath.Join(os.TempDir(), req.ExecutionID+"-stderr.log")
	}
	if err := os.MkdirAll(filepath.Dir(stdoutPath), 0o755); err != nil {
		return &ExecutionResult{ExecutionID: req.ExecutionID, Status: "failed", ErrorMessage: err.Error()}, nil
	}
	if err := os.MkdirAll(filepath.Dir(stderrPath), 0o755); err != nil {
		return &ExecutionResult{ExecutionID: req.ExecutionID, Status: "failed", ErrorMessage: err.Error()}, nil
	}
	stdoutFile, err := os.Create(stdoutPath)
	if err != nil {
		return &ExecutionResult{ExecutionID: req.ExecutionID, Status: "failed", ErrorMessage: err.Error()}, nil
	}
	defer stdoutFile.Close()
	stderrFile, err := os.Create(stderrPath)
	if err != nil {
		return &ExecutionResult{ExecutionID: req.ExecutionID, Status: "failed", ErrorMessage: err.Error()}, nil
	}
	defer stderrFile.Close()

	cmd := exec.Command(binary, args...)
	if req.WorkingDirectory != "" {
		cmd.Dir = req.WorkingDirectory
	}
	if len(req.Env) > 0 {
		cmd.Env = append(os.Environ(), req.Env...)
	}
	cmd.Stdout = stdoutFile
	cmd.Stderr = stderrFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		return &ExecutionResult{
			ExecutionID: req.ExecutionID, Status: "failed", ExitCode: -1,
			StdoutPath: stdoutPath, StderrPath: stderrPath, ErrorMessage: err.Error(),
		}, nil
	}
	pid := cmd.Process.Pid
	p.mu.Lock()
	p.procs[req.ExecutionID] = cmd.Process
	p.mu.Unlock()

	// Kill the whole process group when the context is cancelled or times out.
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		case <-done:
		}
	}()

	waitErr := cmd.Wait()
	close(done)

	p.mu.Lock()
	delete(p.procs, req.ExecutionID)
	p.mu.Unlock()

	exitCode := cmd.ProcessState.ExitCode()
	status := "completed"
	errorMessage := ""
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		status = "timeout"
		errorMessage = "execution timed out"
	case errors.Is(ctx.Err(), context.Canceled):
		status = "cancelled"
		errorMessage = "execution cancelled"
	case waitErr != nil:
		status = "failed"
		errorMessage = waitErr.Error()
	}

	return &ExecutionResult{
		ExecutionID:  req.ExecutionID,
		Status:       status,
		ExitCode:     exitCode,
		StdoutPath:   stdoutPath,
		StderrPath:   stderrPath,
		ErrorMessage: errorMessage,
	}, nil
}

func (p *ProcessExecutor) Cancel(_ context.Context, executionID string) error {
	p.mu.Lock()
	proc := p.procs[executionID]
	p.mu.Unlock()
	if proc == nil {
		return fmt.Errorf("execution %s is not running", executionID)
	}
	return syscall.Kill(-proc.Pid, syscall.SIGKILL)
}