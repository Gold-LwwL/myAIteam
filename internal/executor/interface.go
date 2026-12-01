// Package executor adapts external Agent processes. It enforces timeouts,
// cancellation, process-group cleanup and output capture.
package executor

import (
	"context"
	"time"
)

// ExecutionRequest describes a single external process execution.
type ExecutionRequest struct {
	ExecutionID      string
	ProjectID        string
	TaskID           *string
	AgentID          string
	AgentRole        string
	ExecutorType     string
	Command          string
	Args             []string
	Prompt           string
	WorkingDirectory string
	Env              []string
	Timeout          time.Duration
	StdoutPath       string
	StderrPath       string
}

// ExecutionResult is the outcome of an execution.
type ExecutionResult struct {
	ExecutionID  string
	Status       string
	ExitCode     int
	StdoutPath   string
	StderrPath   string
	ErrorMessage string
}

// Executor is the unified adapter interface for external agent runtimes.
type Executor interface {
	Name() string
	Execute(ctx context.Context, req ExecutionRequest) (*ExecutionResult, error)
	Cancel(ctx context.Context, executionID string) error
}
