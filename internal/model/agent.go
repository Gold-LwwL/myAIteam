package model

import "time"

// Agent is a working unit with a defined role and runtime. Agents are not
// model versions; one agent can participate in many projects.
type Agent struct {
	ID           string
	Name         string
	Role         string
	Description  string
	RuntimeType  string
	Endpoint     string
	Capabilities []string
	Status       AgentStatus
	LastSeenAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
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
