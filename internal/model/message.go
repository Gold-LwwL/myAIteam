package model

import "time"

// Message is a persistent message between two agents in a project.
type Message struct {
	ID              string     `json:"id"`
	ProjectID       string     `json:"project_id"`
	SenderAgentID   string     `json:"sender_agent_id"`
	ReceiverAgentID string     `json:"receiver_agent_id"`
	TaskID          *string    `json:"task_id"`
	MessageType     string     `json:"message_type"`
	Content         string     `json:"content"`
	CreatedAt       time.Time  `json:"created_at"`
	ReadAt          *time.Time `json:"read_at"`
}
