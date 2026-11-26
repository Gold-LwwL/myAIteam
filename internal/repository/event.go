package repository

import (
	"context"
	"time"

	"project-center/internal/model"
)

// EventRepo stores the events table.
type EventRepo struct {
	db DBTX
}

func NewEventRepo(db DBTX) *EventRepo { return &EventRepo{db: db} }

const eventColumns = `id, project_id, event_type, aggregate_type, aggregate_id, payload, created_at, processed_at`

func scanEvent(row interface{ Scan(...any) error }, e *model.Event) error {
	var projectID, aggregateID, processedAt *string
	var createdAt string
	if err := row.Scan(
		&e.ID, &projectID, &e.EventType, &e.AggregateType, &aggregateID, &e.Payload,
		&createdAt, &processedAt,
	); err != nil {
		return err
	}
	e.ProjectID = projectID
	if aggregateID != nil {
		e.AggregateID = *aggregateID
	}
	if processedAt != nil {
		var ts time.Time
		if err := parseTime(*processedAt, &ts); err != nil {
			return err
		}
		e.ProcessedAt = &ts
	}
	if err := parseTime(createdAt, &e.CreatedAt); err != nil {
		return err
	}
	return nil
}

// Create inserts an event. Important state changes must be performed inside
// the same transaction as this call.
func (r *EventRepo) Create(ctx context.Context, e *model.Event) error {
	now := nowUTC()
	e.CreatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO events (id, project_id, event_type, aggregate_type, aggregate_id, payload, created_at, processed_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, ptr(e.ProjectID), e.EventType, e.AggregateType, e.AggregateID, e.Payload,
		formatTime(e.CreatedAt), fmtPtr(e.ProcessedAt))
	return err
}

// List returns events optionally filtered by project and event type.
func (r *EventRepo) List(ctx context.Context, projectID *string, eventType string) ([]model.Event, error) {
	query := "SELECT " + eventColumns + " FROM events WHERE 1 = 1"
	args := []any{}
	if projectID != nil {
		query += " AND project_id = ?"
		args = append(args, *projectID)
	}
	if eventType != "" {
		query += " AND event_type = ?"
		args = append(args, eventType)
	}
	query += " ORDER BY created_at ASC, id ASC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// ListPending returns events that have not been processed yet.
func (r *EventRepo) ListPending(ctx context.Context) ([]model.Event, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+eventColumns+" FROM events WHERE processed_at IS NULL ORDER BY created_at ASC, id ASC")
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// Ack marks an event as processed. Event processing must tolerate retries.
func (r *EventRepo) Ack(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE events SET processed_at = ? WHERE id = ?", formatTime(nowUTC()), id)
	return err
}

func scanEvents(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close() error
}) ([]model.Event, error) {
	var out []model.Event
	for rows.Next() {
		var e model.Event
		if err := scanEvent(rows, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
