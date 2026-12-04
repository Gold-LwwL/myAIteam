// Package service implements the business logic layer shared by HTTP API and
// MCP tools. Services own all state transitions and persist business events
// inside the same transaction as the state change.
package service

import (
	"context"
	"encoding/json"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// TxError is a business error that is returned to the caller.
type TxError struct {
	msg string
}

func (e *TxError) Error() string { return e.msg }

// runTx runs fn inside a transaction on the database connection, rolling
// back on failure. State changes and the events they emit must share this tx.
func runTx(ctx context.Context, db *database.DB, fn func(ctx context.Context, tx repository.DBTX) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func newProjectRepo(tx repository.DBTX) *repository.ProjectRepo { return repository.NewProjectRepo(tx) }
func newAgentRepo(tx repository.DBTX) *repository.AgentRepo {
	return repository.NewAgentRepo(tx, repository.NewProjectAgentRepo(tx))
}
func newEventRepo(tx repository.DBTX) *repository.EventRepo     { return repository.NewEventRepo(tx) }
func newMessageRepo(tx repository.DBTX) *repository.MessageRepo { return repository.NewMessageRepo(tx) }
func newBugRepo(tx repository.DBTX) *repository.BugRepo         { return repository.NewBugRepo(tx) }
func newTaskRepo(tx repository.DBTX) *repository.TaskRepo       { return repository.NewTaskRepo(tx) }
func newTestPlanRepo(tx repository.DBTX) *repository.TestPlanRepo {
	return repository.NewTestPlanRepo(tx)
}
func newTestReportRepo(tx repository.DBTX) *repository.TestReportRepo {
	return repository.NewTestReportRepo(tx)
}
func newArtifactRepo(tx repository.DBTX) *repository.ArtifactRepo {
	return repository.NewArtifactRepo(tx)
}
func newExecutionRepo(tx repository.DBTX) *repository.ExecutionRepo {
	return repository.NewExecutionRepo(tx)
}
func newReviewRepo(tx repository.DBTX) *repository.ReviewRepo { return repository.NewReviewRepo(tx) }
func newRequirementRepo(tx repository.DBTX) *repository.RequirementRepo {
	return repository.NewRequirementRepo(tx)
}
func newSystemRepo(tx repository.DBTX) *repository.SystemRepo { return repository.NewSystemRepo(tx) }
func newRoleRepo(tx repository.DBTX) *repository.RoleRepo     { return repository.NewRoleRepo(tx) }

// jsonMarshal renders a value into a JSON payload string, or "" on failure.
func jsonMarshal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// aggregatePtr wraps a non-empty aggregate id into a nullable string so the
// event writer can link task events to their aggregate task id.
func aggregatePtr(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// runTxValue runs fn inside a transaction and returns the value it produced
// on success. It is the typed variant of runTx used by services that return
// the mutated entity.
func runTxValue[T any](ctx context.Context, db *database.DB, fn func(ctx context.Context, tx repository.DBTX) (T, error)) (*T, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	value, err := fn(ctx, tx)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &value, nil
}

// eventMeta carries the actor/dispatch fields shared by the task, review and
// execution event writers so events can trace who/what and which dispatcher
// consumed them.
type eventMeta struct {
	TaskID      *string
	ExecutionID *string
	AgentID     *string
	ActorType   string
	ActorID     *string
}

// emitEventMeta persists an event with the full actor/dispatch fields.
func emitEventMeta(ctx context.Context, tx repository.DBTX, projectID *string, eventType, aggregateType, aggregateID, payload string, meta eventMeta) error {
	return newEventRepo(tx).Create(ctx, &model.Event{
		ID:             id.New(),
		ProjectID:      projectID,
		EventType:      eventType,
		AggregateType:  aggregateType,
		AggregateID:    aggregateID,
		Payload:        payload,
		TaskID:         meta.TaskID,
		ExecutionID:    meta.ExecutionID,
		AgentID:        meta.AgentID,
		ActorType:      meta.ActorType,
		ActorID:        meta.ActorID,
		DispatchStatus: "pending",
	})
}

// emitEvent persists a business event inside the caller's transaction,
// defaulting the event to system actor and task-linked to the aggregate id.
func emitEvent(ctx context.Context, tx repository.DBTX, projectID *string, eventType, aggregateType, aggregateID, payload string) error {
	return emitEventMeta(ctx, tx, projectID, eventType, aggregateType, aggregateID, payload, eventMeta{
		TaskID:    aggregatePtr(aggregateID),
		ActorType: "system",
	})
}
