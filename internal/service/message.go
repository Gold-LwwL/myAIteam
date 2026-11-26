package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// MessageService provides persistent agent-to-agent messaging.
type MessageService struct {
	db *database.DB
}

func NewMessageService(db *database.DB) *MessageService { return &MessageService{db: db} }

// messageTypes are the persistent message categories.
var messageTypes = map[string]bool{
	"TASK_ASSIGNMENT": true, "TASK_NOTIFICATION": true, "PROGRESS": true,
	"QUESTION": true, "ANSWER": true, "REVIEW_FEEDBACK": true,
	"BUG_NOTIFICATION": true, "SYSTEM_NOTIFICATION": true, "OTHER": true,
}

type SendMessageInput struct {
	ProjectID       string
	SenderAgentID   string
	ReceiverAgentID string
	TaskID          *string
	MessageType     string
	Content         string
}

// Send persists a message between two agents.
func (s *MessageService) Send(ctx context.Context, in SendMessageInput) (*model.Message, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Message, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.Message{}, err
		}
		if _, err := newAgentRepo(tx).Get(ctx, in.SenderAgentID); err != nil {
			return model.Message{}, err
		}
		if _, err := newAgentRepo(tx).Get(ctx, in.ReceiverAgentID); err != nil {
			return model.Message{}, err
		}
		msgType := strings.ToUpper(in.MessageType)
		if !messageTypes[msgType] {
			return model.Message{}, &TxError{"unknown message type"}
		}
		if strings.TrimSpace(in.Content) == "" {
			return model.Message{}, &TxError{"message content must not be empty"}
		}
		msg := model.Message{
			ID:              id.New(),
			ProjectID:       in.ProjectID,
			SenderAgentID:   in.SenderAgentID,
			ReceiverAgentID: in.ReceiverAgentID,
			TaskID:          in.TaskID,
			MessageType:     msgType,
			Content:         in.Content,
		}
		if err := newMessageRepo(tx).Create(ctx, &msg); err != nil {
			return model.Message{}, err
		}
		return msg, emitEvent(ctx, tx, &in.ProjectID, "MESSAGE_SENT", "MESSAGE", msg.ID,
			jsonMarshal(map[string]string{"receiver_agent_id": in.ReceiverAgentID, "message_type": msgType}))
	})
}

// List returns messages filtered by any combination of project, receiver and
// task.
func (s *MessageService) List(ctx context.Context, projectID, receiverAgentID, taskID *string) ([]model.Message, error) {
	return newMessageRepo(s.db).List(ctx, projectID, receiverAgentID, taskID)
}

// Unread returns unread messages for a receiver agent.
func (s *MessageService) Unread(ctx context.Context, receiverAgentID string) ([]model.Message, error) {
	return newMessageRepo(s.db).ListUnread(ctx, receiverAgentID)
}

// MarkRead marks a message as read.
func (s *MessageService) MarkRead(ctx context.Context, id string) (*model.Message, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Message, error) {
		repo := newMessageRepo(tx)
		msg, err := repo.Get(ctx, id)
		if err != nil {
			return model.Message{}, err
		}
		if err := repo.MarkRead(ctx, id); err != nil {
			return model.Message{}, err
		}
		return *msg, nil
	})
}
