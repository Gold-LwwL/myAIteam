package model

import "time"

// Message is a persistent message between two agents in a project.
type Message struct {
	ID               string
	ProjectID        string
	SenderAgentID    string
	ReceiverAgentID  string
	TaskID           *string
	MessageType      string
	Content          string
	CreatedAt        time.Time
	ReadAt           *time.Time
}
