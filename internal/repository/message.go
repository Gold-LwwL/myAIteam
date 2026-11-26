package repository

import (
	"context"
	"errors"
	"time"

	"project-center/internal/model"
)

// MessageRepo stores the messages table.
type MessageRepo struct {
	db DBTX
}

func NewMessageRepo(db DBTX) *MessageRepo { return &MessageRepo{db: db} }

const messageColumns = `id, project_id, sender_agent_id, receiver_agent_id, task_id, message_type, content, created_at, read_at`

func scanMessage(row interface{ Scan(...any) error }, m *model.Message) error {
	var taskID, readAt *string
	var createdAt string
	if err := row.Scan(
		&m.ID, &m.ProjectID, &m.SenderAgentID, &m.ReceiverAgentID, &taskID,
		&m.MessageType, &m.Content, &createdAt, &readAt,
	); err != nil {
		return err
	}
	m.TaskID = taskID
	if readAt != nil {
		var ts time.Time
		if err := parseTime(*readAt, &ts); err != nil {
			return err
		}
		m.ReadAt = &ts
	}
	if err := parseTime(createdAt, &m.CreatedAt); err != nil {
		return err
	}
	return nil
}

// Create inserts a message.
func (r *MessageRepo) Create(ctx context.Context, m *model.Message) error {
	now := nowUTC()
	m.CreatedAt = now
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO messages (id, project_id, sender_agent_id, receiver_agent_id, task_id, message_type, content, created_at, read_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ProjectID, m.SenderAgentID, m.ReceiverAgentID, ptr(m.TaskID), m.MessageType, m.Content,
		formatTime(m.CreatedAt), fmtPtr(m.ReadAt))
	return err
}

// Get returns a message by id, or ErrNotFound.
func (r *MessageRepo) Get(ctx context.Context, id string) (*model.Message, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+messageColumns+" FROM messages WHERE id = ?", id)
	var m model.Message
	if err := scanMessage(row, &m); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

// ListByProject returns messages for a project ordered by time.
func (r *MessageRepo) ListByProject(ctx context.Context, projectID string) ([]model.Message, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+messageColumns+" FROM messages WHERE project_id = ? ORDER BY created_at ASC", projectID)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// List returns messages optionally filtered by project, receiver and task.
func (r *MessageRepo) List(ctx context.Context, projectID, receiverAgentID, taskID *string) ([]model.Message, error) {
	query := "SELECT " + messageColumns + " FROM messages WHERE 1 = 1"
	args := []any{}
	if projectID != nil {
		query += " AND project_id = ?"
		args = append(args, *projectID)
	}
	if receiverAgentID != nil {
		query += " AND receiver_agent_id = ?"
		args = append(args, *receiverAgentID)
	}
	if taskID != nil {
		query += " AND task_id = ?"
		args = append(args, *taskID)
	}
	query += " ORDER BY created_at ASC, id ASC"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// ListByReceiver returns messages for a receiver agent ordered by time.
func (r *MessageRepo) ListByReceiver(ctx context.Context, receiverAgentID string) ([]model.Message, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+messageColumns+" FROM messages WHERE receiver_agent_id = ? ORDER BY created_at ASC", receiverAgentID)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// ListUnread returns messages that have not been read yet.
func (r *MessageRepo) ListUnread(ctx context.Context, receiverAgentID string) ([]model.Message, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+messageColumns+" FROM messages WHERE receiver_agent_id = ? AND read_at IS NULL ORDER BY created_at ASC", receiverAgentID)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// MarkRead marks a message as read.
func (r *MessageRepo) MarkRead(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE messages SET read_at = ? WHERE id = ?", formatTime(nowUTC()), id)
	return err
}

func scanMessages(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close() error
}) ([]model.Message, error) {
	var out []model.Message
	for rows.Next() {
		var m model.Message
		if err := scanMessage(rows, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
