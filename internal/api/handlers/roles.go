package handlers

import (
	"encoding/json"
	"net/http"

	"project-center/internal/service"
)

type createRoleRequest struct {
	RoleKey            string   `json:"role_key"`
	DisplayName        string   `json:"display_name"`
	Description        string   `json:"description"`
	Responsibilities   string   `json:"responsibilities"`
	Capabilities       string   `json:"capabilities"`
	AllowedTaskTypes   []string `json:"allowed_task_types"`
	AllowedOperations  []string `json:"allowed_operations"`
	SystemInstructions string   `json:"system_instructions"`
	Enabled            *bool    `json:"enabled"`
}

type updateRoleRequest struct {
	DisplayName        *string   `json:"display_name"`
	Description        *string   `json:"description"`
	Responsibilities   *string   `json:"responsibilities"`
	Capabilities       *string   `json:"capabilities"`
	AllowedTaskTypes   *[]string `json:"allowed_task_types"`
	AllowedOperations  *[]string `json:"allowed_operations"`
	SystemInstructions *string   `json:"system_instructions"`
	Enabled            *bool     `json:"enabled"`
}

func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req createRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	role, err := h.Services.Roles.Create(r.Context(), service.CreateRoleInput{
		RoleKey: req.RoleKey, DisplayName: req.DisplayName, Description: req.Description,
		Responsibilities: req.Responsibilities, Capabilities: req.Capabilities,
		AllowedTaskTypes: req.AllowedTaskTypes, AllowedOperations: req.AllowedOperations,
		SystemInstructions: req.SystemInstructions, Enabled: enabled,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, role)
}

func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	roles, err := h.Services.Roles.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, roles)
}

func (h *Handler) GetRole(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	role, err := h.Services.Roles.Get(r.Context(), idParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, role)
}

func (h *Handler) GetRoleByKey(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_READ") {
		permDenied(w, "PROJECT_READ")
		return
	}
	role, err := h.Services.Roles.GetByKey(r.Context(), r.PathValue("key"))
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, role)
}

func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req updateRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	role, err := h.Services.Roles.Update(r.Context(), idParam(r, "id"), service.UpdateRoleInput{
		DisplayName: req.DisplayName, Description: req.Description,
		Responsibilities: req.Responsibilities, Capabilities: req.Capabilities,
		AllowedTaskTypes: req.AllowedTaskTypes, AllowedOperations: req.AllowedOperations,
		SystemInstructions: req.SystemInstructions, Enabled: req.Enabled,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, role)
}