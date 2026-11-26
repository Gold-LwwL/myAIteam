package model

import "time"

// Review is a code review record tied to a concrete Git commit.
type Review struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"project_id"`
	TaskID         *string   `json:"task_id"`
	ReviewerAgentID *string  `json:"reviewer_agent_id"`
	Status         string    `json:"status"`
	CommitHash     string    `json:"commit_hash"`
	Summary        string    `json:"summary"`
	Findings       string    `json:"findings"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}