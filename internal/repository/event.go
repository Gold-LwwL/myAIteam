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

const eventColumns = `id, project_id, event_type, aggregate_type, aggregate_id, payload, created_at, processed_at, task_id, execution_id, agent_id, actor_type, actor_id, dispatch_status, dispatch_attempts, dispatch_started_at`

func scanEvent(row interface{ Scan(...any) error }, e *model.Event) error {
	var projectID, aggregateID, processedAt *string
	var taskID, executionID, agentID, actorID, dispatchStartedAt *string
	var createdAt string
	var dispatchAttempts *int
	if err := row.Scan(
		&e.ID, &projectID, &e.EventType, &e.AggregateType, &aggregateID, &e.Payload,
		&createdAt, &processedAt, &taskID, &executionID, &agentID, &e.ActorType, &actorID,
		&e.DispatchStatus, &dispatchAttempts, &dispatchStartedAt,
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
	e.TaskID = taskID
	e.ExecutionID = executionID
	e.AgentID = agentID
	e.ActorID = actorID
	if dispatchAttempts != nil {
		e.DispatchAttempts = *dispatchAttempts
	}
	if dispatchStartedAt != nil {
		var ts time.Time
		if err := parseTime(*dispatchStartedAt, &ts); err != nil {
			return err
		}
		e.DispatchStartedAt = &ts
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
	dispatchStatus := e.DispatchStatus
	if dispatchStatus == "" {
		dispatchStatus = "pending"
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO events (id, project_id, event_type, aggregate_type, aggregate_id, payload, created_at, processed_at, task_id, execution_id, agent_id, actor_type, actor_id, dispatch_status, dispatch_attempts, dispatch_started_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, ptr(e.ProjectID), e.EventType, e.AggregateType, e.AggregateID, e.Payload,
		formatTime(e.CreatedAt), fmtPtr(e.ProcessedAt), ptr(e.TaskID), ptr(e.ExecutionID),
		ptr(e.AgentID), e.ActorType, ptr(e.ActorID), dispatchStatus, e.DispatchAttempts,
		fmtPtr(e.DispatchStartedAt))
	e.DispatchStatus = dispatchStatus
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

// Get returns an event by id, or sql.ErrNoRows when it does not exist.
func (r *EventRepo) Get(ctx context.Context, id string) (*model.Event, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+eventColumns+" FROM events WHERE id = ?", id)
	var e model.Event
	if err := scanEvent(row, &e); err != nil {
		return nil, err
	}
	return &e, nil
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

// claimPendingEvent atomically marks an event as processing, so only one
// consumer can claim a pending event at a time (used as the concurrent
// dedup guard for the in-process dispatcher).
func (r *EventRepo) ClaimDispatch(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		"UPDATE events SET dispatch_status = 'processing', dispatch_attempts = dispatch_attempts + 1, dispatch_started_at = ? WHERE id = ? AND dispatch_status = 'pending'",
		formatTime(nowUTC()), id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *EventRepo) MarkDispatchComplete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE events SET dispatch_status = 'completed', processed_at = ? WHERE id = ?",
		formatTime(nowUTC()), id)
	return err
}

func (r *EventRepo) MarkDispatchFailed(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE events SET dispatch_status = 'failed', processed_at = ? WHERE id = ?",
		formatTime(nowUTC()), id)
	return err
}

func (r *EventRepo) RequeueDispatch(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE events SET dispatch_status = 'pending', dispatch_started_at = NULL WHERE id = ?",
		id)
	return err
}

// ResetDispatchStale returns events stuck in processing to pending. It is
// called on dispatcher start so a crash during processing is recoverable.
func (r *EventRepo) ResetDispatchStale(ctx context.Context, eventType string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE events SET dispatch_status = 'pending', dispatch_started_at = NULL WHERE event_type = ? AND dispatch_status = 'processing'",
		eventType)
	return err
}

// ListDispatchable returns pending dispatch events of a given event type, the
// input for the in-process dispatcher consumer.
func (r *EventRepo) ListDispatchable(ctx context.Context, eventType string) ([]model.Event, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+eventColumns+" FROM events WHERE event_type = ? AND dispatch_status = 'pending' ORDER BY created_at ASC, id ASC", eventType)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}
