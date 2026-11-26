package handlers

import (
	"encoding/json"
	"net/http"
)

type createAgentRequest struct {
	Name          string   `json:"name"`
	Role          string   `json:"role"`
	Description   string   `json:"description"`
	RuntimeType   string   `json:"runtime_type"`
	Endpoint      string   `json:"endpoint"`
	Capabilities  []string `json:"capabilities"`
}

type updateAgentRequest struct {
	Name          *string   `json:"name"`
	Role          *string   `json:"role"`
	Description   *string   `json:"description"`
	RuntimeType   *string   `json:"runtime_type"`
	Endpoint      *string   `json:"endpoint"`
	Capabilities  *[]string `json:"capabilities"`
	Status        *string   `json:"status"`
}

// CreateAgent registers an agent.
func (h *Handler) CreateAgent(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req createAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	agent, err := h.Services.Agents.Create(r.Context(), serviceRegisterAgentInputFromRequest(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, agent)
}

// ListAgents returns all agents.
func (h *Handler) ListAgents(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	agents, err := h.Services.Agents.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	limit, offset := pageParams(r)
	respondOK(w, paginate(agents, limit, offset))
}

// GetAgent returns an agent by id.
func (h *Handler) GetAgent(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	agent, err := h.Services.Agents.Get(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, agent)
}

// UpdateAgent updates an agent.
func (h *Handler) UpdateAgent(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req updateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	agent, err := h.Services.Agents.Update(r.Context(), idParam(r, "id"), serviceUpdateAgentInputFromRequest(req))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, agent)
}

// Heartbeat records an agent heartbeat.
func (h *Handler) HeartbeatAgent(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	if err := h.Services.Agents.Heartbeat(r.Context(), idParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]string{"status": "heartbeat_received"})
}

// SetAgentStatus updates an agent's status.
func (h *Handler) SetAgentStatus(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var status string
	if err := json.NewDecoder(r.Body).Decode(&status); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	if err := h.Services.Agents.SetStatus(r.Context(), idParam(r, "id"), statusAgentStatus(status)); err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]string{"status": status})
}

// GetAgentTasks returns the tasks assigned to an agent.
func (h *Handler) GetAgentTasks(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	tasks, err := h.Services.Tasks.ListByAgent(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, tasks)
}

// GetAgentMessages returns the messages for an agent (filtered by receiver).
func (h *Handler) GetAgentMessages(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "TASK_READ") {
		permDenied(w, "TASK_READ")
		return
	}
	receiver := idParam(r, "id")
	messages, err := h.Services.Messages.List(r.Context(), nil, &receiver, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, messages)
}
