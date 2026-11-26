package handlers

import (
	"encoding/json"
	"net/http"
)

type createTokenRequest struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	AgentID     string   `json:"agent_id"`
	ProjectID   string   `json:"project_id"`
}

type setTokenStatusRequest struct {
	Enabled bool `json:"enabled"`
}

// CreateToken issues a new API token. The raw token is returned exactly once.
func (h *Handler) CreateToken(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req createTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	if req.Name == "" {
		validationError(w, "name is required")
		return
	}
	if len(req.Permissions) == 0 {
		validationError(w, "permissions must not be empty")
		return
	}
	token, err := h.Services.Tokens.Issue(req.Name, req.Permissions, strPtr(req.AgentID), strPtr(req.ProjectID))
	if err != nil {
		writeError(w, err)
		return
	}
	respondCreated(w, map[string]any{
		"token":       token,
		"name":        req.Name,
		"permissions": req.Permissions,
		"enabled":     true,
	})
}

// ListTokens returns non-sensitive token metadata.
func (h *Handler) ListTokens(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	tokens, err := h.Services.Tokens.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, tokens)
}

// SetTokenStatus enables or disables a token.
func (h *Handler) SetTokenStatus(w http.ResponseWriter, r *http.Request) {
	if !requirePerm(r, "PROJECT_WRITE") {
		permDenied(w, "PROJECT_WRITE")
		return
	}
	var req setTokenStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "invalid JSON body")
		return
	}
	if err := h.Services.Tokens.SetEnabled(r.Context(), idParam(r, "id"), req.Enabled); err != nil {
		writeError(w, err)
		return
	}
	respondOK(w, map[string]any{"enabled": req.Enabled})
}