package service

import (
	"context"

	"project-center/internal/database"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// EventService provides read access to persisted events. Events are written
// by the services inside the same transaction as their state change.
type EventService struct {
	db *database.DB
}

func NewEventService(db *database.DB) *EventService { return &EventService{db: db} }

// List returns events filtered by an optional project and event type.
func (s *EventService) List(ctx context.Context, projectID *string, eventType string) ([]model.Event, error) {
	return newEventRepo(s.db).List(ctx, projectID, eventType)
}

// Pending returns events not yet acknowledged.
func (s *EventService) Pending(ctx context.Context) ([]model.Event, error) {
	return newEventRepo(s.db).ListPending(ctx)
}

// Ack marks an event processed. Re-acking the same event is harmless.
func (s *EventService) Ack(ctx context.Context, id string) error {
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newEventRepo(tx).Ack(ctx, id)
	})
}

// Emit persists an event in a transaction, including the dispatcher actor
// and task/execution linkage fields.
func (s *EventService) Emit(ctx context.Context, projectID *string, eventType, aggregateType, aggregateID, payload string, meta eventMeta) error {
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return emitEventMeta(ctx, tx, projectID, eventType, aggregateType, aggregateID, payload, meta)
	})
}
