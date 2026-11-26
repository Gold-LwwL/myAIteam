package model

import "time"

// TestReport is a test run result. Attachments (screenshots, logs, ...) are
// referenced by the artifacts table and linked to this report.
type TestReport struct {
	ID              string `json:"id"`
	ProjectID       string `json:"project_id"`
	TaskID          *string `json:"task_id"`
	TesterAgentID   *string `json:"tester_agent_id"`
	TestType        string `json:"test_type"`
	Status          string `json:"status"`
	Summary         string `json:"summary"`
	Environment     string `json:"environment"`
	StartedAt       *time.Time `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	CreatedAt       time.Time `json:"created_at"`
	AttachmentCount int `json:"attachment_count"`
}
