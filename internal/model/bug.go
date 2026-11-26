package model

import "time"

// Dependency links task A to task B: B depends on A, so B must wait until A
// completes.
type Dependency struct {
	TaskID          string    `json:"task_id"`
	DependsOnTaskID string    `json:"depends_on_task_id"`
	CreatedAt       time.Time `json:"created_at"`
}

// Bug is a defect reported by a development or test agent.
type Bug struct {
	ID                string     `json:"id"`
	ProjectID         string     `json:"project_id"`
	TaskID            *string    `json:"task_id"`
	Title             string     `json:"title"`
	Description       string     `json:"description"`
	Severity          string     `json:"severity"`
	Priority          string     `json:"priority"`
	Status            string     `json:"status"`
	ReporterAgentID   *string    `json:"reporter_agent_id"`
	AssignedAgentID   *string    `json:"assigned_agent_id"`
	ReproductionSteps string     `json:"reproduction_steps"`
	ExpectedResult    string     `json:"expected_result"`
	ActualResult      string     `json:"actual_result"`
	Environment       string     `json:"environment"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	ResolvedAt        *time.Time `json:"resolved_at"`
}

// BugStatus is the state of a bug.
type BugStatus string

const (
	BugOpen        BugStatus = "open"
	BugAssigned    BugStatus = "assigned"
	BugInProgress  BugStatus = "in_progress"
	BugFixed       BugStatus = "fixed"
	BugRetesting   BugStatus = "retesting"
	BugVerified    BugStatus = "verified"
	BugReopened    BugStatus = "reopened"
	BugClosed      BugStatus = "closed"
)
