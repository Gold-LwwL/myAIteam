package model

import "time"

// Task represents a unit of work in a project.
type Task struct {
	ID              string
	ProjectID       string
	ParentTaskID    *string
	Title           string
	Description     string
	TaskType        string
	Priority        string
	Status          TaskStatus
	AssignedAgentID *string
	CreatedBy       *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	StartedAt       *time.Time
	CompletedAt     *time.Time
	Deadline        *time.Time
}

// TaskStatus is the state machine state of a task. Transitions are enforced
// by TaskService; any other jump is rejected.
type TaskStatus string

const (
	TaskDraft        TaskStatus = "draft"
	TaskPending      TaskStatus = "pending"
	TaskAssigned     TaskStatus = "assigned"
	TaskInProgress   TaskStatus = "in_progress"
	TaskBlocked      TaskStatus = "blocked"
	TaskSubmitted    TaskStatus = "submitted"
	TaskReviewing    TaskStatus = "reviewing"
	TaskTesting      TaskStatus = "testing"
	TaskCompleted    TaskStatus = "completed"
	TaskCancelled    TaskStatus = "cancelled"
	TaskFailed       TaskStatus = "failed"
)
