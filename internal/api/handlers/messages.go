package handlers

import (
	"encoding/json"
	"net/http"
)

type sendMessageRequest struct {
	ProjectID        string `json:"project_id"`
	SenderAgentID    string `json:"sender_agent_id"`
	ReceiverAgentID  string `json:"receiver_agent_id"`
	TaskID           string `json:"task_id"`
	MessageType      string `json:"message_type"`
	Content          string `json:"content"`
}

// SendMessage sends a persistent message between two agents.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req sendMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	msg, err := h.Services.Messages.Send(r.Context(), serviceSendMessageInput(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, msg)
}

// ListMessages returns messages filtered by project, receiver and task.
func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	messages, err := h.Services.Messages.List(r.Context(),
		queryStringPtr(r, "project_id"),
		queryStringPtr(r, "receiver_agent_id"),
		queryStringPtr(r, "task_id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, messages)
}

// UnreadMessages returns unread messages for an agent.
func (h *Handler) UnreadMessages(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	receiver := r.URL.Query().Get("receiver_agent_id")
	if receiver == "" {
		validationError(w, "receiver_agent_id is required")
		return
	}
	messages, err := h.Services.Messages.Unread(r.Context(), receiver)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, messages)
}

// MarkRead marks a message as read.
func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	msg, err := h.Services.Messages.MarkRead(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, msg)
}
