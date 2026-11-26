package model

import "time"

// Event is a persisted business event. Events are the durable cross-agent
// notification channel in the first version.
type Event struct {
	ID            string
	ProjectID     *string
	EventType     string
	AggregateType string
	AggregateID   string
	Payload       string
	CreatedAt     time.Time
	ProcessedAt   *time.Time
}
