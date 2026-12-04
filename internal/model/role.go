package model

import "time"

// RoleProfile is a configurable job role (PM, DEV, CODE_REVIEW, ...). It is a
// configuration entity, distinct from an Agent, which is a concrete runtime
// instance that binds to one role key.
type RoleProfile struct {
	ID                  string    `json:"id"`
	RoleKey             string    `json:"role_key"`
	DisplayName         string    `json:"display_name"`
	Description         string    `json:"description"`
	Responsibilities    string    `json:"responsibilities"`
	Capabilities        string    `json:"capabilities"`
	AllowedTaskTypes    []string  `json:"allowed_task_types"`
	AllowedOperations   []string  `json:"allowed_operations"`
	SystemInstructions  string    `json:"system_instructions"`
	Enabled             bool      `json:"enabled"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}