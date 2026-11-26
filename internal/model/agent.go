package model

import "time"

// Agent is a working unit with a defined role and runtime. Agents are not
// model versions; one agent can participate in many projects.
type Agent struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Role         string   `json:"role"`
	Description  string   `json:"description"`
	RuntimeType  string   `json:"runtime_type"`
	Endpoint     string   `json:"endpoint"`
	Capabilities []string `json:"capabilities"`
	Status       AgentStatus `json:"status"`
	LastSeenAt   *time.Time `json:"last_seen_at"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// AgentStatus is the online/lifetime status of an agent.
type AgentStatus string

const (
	AgentOffline   AgentStatus = "offline"
	AgentOnline    AgentStatus = "online"
	AgentBusy      AgentStatus = "busy"
	AgentDisabled  AgentStatus = "disabled"
	AgentError     AgentStatus = "error"
)
