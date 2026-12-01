package model

import "time"

// TestPlan is a test plan for a project or task.
type TestPlan struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	TaskID        *string   `json:"task_id"`
	TesterAgentID *string   `json:"tester_agent_id"`
	TestType      string    `json:"test_type"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Execution is the record of an external agent process run.
type Execution struct {
	ID               string     `json:"id"`
	ProjectID        string     `json:"project_id"`
	TaskID           *string    `json:"task_id"`
	AgentID          string     `json:"agent_id"`
	ExecutorType     string     `json:"executor_type"`
	Origin           string     `json:"origin"`
	Command          string     `json:"command"`
	WorkingDirectory string     `json:"working_directory"`
	Env              []string   `json:"env"`
	Status           string     `json:"status"`
	StartedAt        *time.Time `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at"`
	AgentRole        string     `json:"agent_role"`
	ExitCode         *int       `json:"exit_code"`
	StdoutPath       string     `json:"stdout_path"`
	StderrPath       string     `json:"stderr_path"`
	ErrorMessage     string     `json:"error_message"`
	CreatedAt        time.Time  `json:"created_at"`
}

var executionStatuses = map[string]bool{
	"pending": true, "starting": true, "running": true,
	"completed": true, "failed": true, "cancelled": true, "timeout": true,
}
