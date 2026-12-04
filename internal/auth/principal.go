package auth

import "context"

// Principal is the authenticated caller identity derived from a validated API
// token. Agent tokens are bound to exactly one agent; admin tokens are not
// bound to an agent and may manage the system.
type Principal struct {
	Type        string   `json:"type"` // "agent" | "admin"
	ID          string   `json:"id"`   // token id
	Name        string   `json:"name"` // token name
	AgentID     string   `json:"agent_id"`
	Role        string   `json:"role"`
	ProjectID   string   `json:"project_id"`
	Permissions []string `json:"permissions"`
}

// IsAgent reports whether the principal represents a manually connected agent.
func (p *Principal) IsAgent() bool { return p != nil && p.Type == "agent" && p.AgentID != "" }

// IsAdmin reports whether the principal is an unbound administrator token.
func (p *Principal) IsAdmin() bool { return p != nil && p.Type == "admin" }

// IsPM reports whether an agent principal carries the PM role.
func (p *Principal) IsPM() bool { return p != nil && p.Role == "PM" }

// HasPermission reports whether the principal holds a permission.
func (p *Principal) HasPermission(permission string) bool {
	if p == nil {
		return false
	}
	for _, granted := range p.Permissions {
		if granted == permission || granted == "*" {
			return true
		}
	}
	return false
}

// WithToken returns a context carrying an authenticated token. HTTP middleware
// uses it for real requests; integration tests use it to seed an in-memory MCP
// session with a specific agent identity.
func WithToken(ctx context.Context, tk *Token) context.Context {
	return context.WithValue(ctx, tokenKey{}, tk)
}

// TokenFromContext returns the authenticated token stored in ctx.
func TokenFromContext(ctx context.Context) (*Token, bool) {
	tk, ok := ctx.Value(tokenKey{}).(*Token)
	return tk, ok
}

// PrincipalFromToken derives the caller identity from a token.
func PrincipalFromToken(tk *Token) *Principal {
	if tk == nil {
		return nil
	}
	p := &Principal{
		Type:        "admin",
		ID:          tk.ID,
		Name:        tk.Name,
		Role:        tk.Role,
		Permissions: tk.Permissions,
	}
	if tk.AgentID != nil && *tk.AgentID != "" {
		p.Type = "agent"
		p.AgentID = *tk.AgentID
	}
	if tk.ProjectID != nil {
		p.ProjectID = *tk.ProjectID
	}
	return p
}

// PrincipalFromContext returns the caller identity for a context, or nil when
// the context is not authenticated.
func PrincipalFromContext(ctx context.Context) *Principal {
	tk, ok := TokenFromContext(ctx)
	if !ok {
		return nil
	}
	return PrincipalFromToken(tk)
}