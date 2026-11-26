package model

import "time"

// Event is a persisted business event. Events are the durable cross-agent
// notification channel in the first version.
type Event struct {
	ID            string     `json:"id"`
	ProjectID     *string    `json:"project_id"`
	EventType     string     `json:"event_type"`
	AggregateType string     `json:"aggregate_type"`
	AggregateID   string     `json:"aggregate_id"`
	Payload       string     `json:"payload"`
	CreatedAt     time.Time  `json:"created_at"`
	ProcessedAt   *time.Time `json:"processed_at"`
}
