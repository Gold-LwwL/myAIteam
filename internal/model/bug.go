package model

import "time"

// Dependency links task A to task B: B depends on A, so B must wait until A
// completes.
type Dependency struct {
	TaskID            string
	DependsOnTaskID   string
	CreatedAt         time.Time
}

// Bug is a defect reported by a development or test agent.
type Bug struct {
	ID                    string
	ProjectID             string
	TaskID                *string
	Title                 string
	Description           string
	Severity              string
	Priority              string
	Status                string
	ReporterAgentID       *string
	AssignedAgentID       *string
	ReproductionSteps     string
	ExpectedResult        string
	ActualResult          string
	Environment           string
	CreatedAt             time.Time
	UpdatedAt             time.Time
	ResolvedAt            *time.Time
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
