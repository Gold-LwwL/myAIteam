package model

import "time"

// Task represents a unit of work in a project.
type Task struct {
	ID                 string     `json:"id"`
	ProjectID          string     `json:"project_id"`
	ParentTaskID       *string    `json:"parent_task_id"`
	Title              string     `json:"title"`
	Description        string     `json:"description"`
	AcceptanceCriteria string     `json:"acceptance_criteria"`
	TaskType           string     `json:"task_type"`
	Priority           string     `json:"priority"`
	Status             TaskStatus `json:"status"`
	Progress           int        `json:"progress"`
	AssignedAgentID    *string    `json:"assigned_agent_id"`
	AssignedRole       string     `json:"assigned_role"`
	AssignedAt         *time.Time `json:"assigned_at"`
	CreatedBy          *string    `json:"created_by"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	StartedAt          *time.Time `json:"started_at"`
	CompletedAt        *time.Time `json:"completed_at"`
	Deadline           *time.Time `json:"deadline"`
}

// TaskStatus is the state machine state of a task. Transitions are enforced
// by TaskService; any other jump is rejected.
type TaskStatus string

const (
	TaskDraft      TaskStatus = "draft"
	TaskPending    TaskStatus = "pending"
	TaskAssigned   TaskStatus = "assigned"
	TaskInProgress TaskStatus = "in_progress"
	TaskBlocked    TaskStatus = "blocked"
	TaskSubmitted  TaskStatus = "submitted"
	TaskReviewing  TaskStatus = "reviewing"
	TaskTesting    TaskStatus = "testing"
	TaskCompleted  TaskStatus = "completed"
	TaskCancelled  TaskStatus = "cancelled"
	TaskFailed     TaskStatus = "failed"
)
