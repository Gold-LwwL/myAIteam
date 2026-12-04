// Package auth implements API token authentication and permission checks for
// the HTTP API. Tokens are random strings; only their SHA-256 hash is stored.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"project-center/internal/database"
	"project-center/internal/api/dto"
	"project-center/internal/id"
	"project-center/internal/repository"
)

// errInvalidToken is returned when a token is malformed, unknown or disabled.
var errInvalidToken = errors.New("auth: invalid or disabled token")

// Token is the authenticated principal attached to the request context.
type Token struct {
	ID          string
	Name        string
	Role        string
	Permissions []string
	AgentID     *string
	ProjectID   *string
	Enabled     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type tokenKey struct{}

// HashToken returns the SHA-256 hex hash of a token string.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// randomToken returns a 256-bit random hex token.
func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// TokenService issues and validates API tokens.
type TokenService struct {
	db  *database.DB
	repo *repository.APITokenRepo
}

func NewTokenService(db *database.DB) *TokenService {
	return &TokenService{db: db, repo: repository.NewAPITokenRepo(db)}
}

// Issue creates a new token and returns the raw token to be used in requests.
// Only the hash is persisted. An agent-bound token is validated against the
// agents table so a token can never point at a non-existent agent.
func (s *TokenService) Issue(name string, permissions []string, agentID, projectID *string) (string, error) {
	if agentID != nil && *agentID != "" {
		if _, err := repository.NewAgentRepo(s.db, repository.NewProjectAgentRepo(s.db)).
			Get(context.Background(), *agentID); err != nil {
			return "", err
		}
	}
	token := randomToken()
	record := &repository.APIToken{
		ID:          id.New(),
		Name:        name,
		TokenHash:   HashToken(token),
		TokenPrefix: token[:16],
		Permissions: permissions,
		AgentID:     agentID,
		ProjectID:   projectID,
		Enabled:     true,
	}
	if err := s.repo.Create(context.Background(), record); err != nil {
		return "", err
	}
	return token, nil
}

// TokenInfo is the non-sensitive view of a stored token.
type TokenInfo struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	TokenPrefix string    `json:"token_prefix"`
	Permissions []string  `json:"permissions"`
	AgentID     *string   `json:"agent_id"`
	ProjectID   *string   `json:"project_id"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// List returns non-sensitive information about every stored token.
func (s *TokenService) List(ctx context.Context) ([]TokenInfo, error) {
	records, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TokenInfo, 0, len(records))
	for _, r := range records {
		out = append(out, TokenInfo{
			ID:          r.ID,
			Name:        r.Name,
			TokenPrefix: r.TokenPrefix,
			Permissions: r.Permissions,
			AgentID:     r.AgentID,
			ProjectID:   r.ProjectID,
			Enabled:     r.Enabled,
			CreatedAt:   r.CreatedAt,
			UpdatedAt:   r.UpdatedAt,
		})
	}
	return out, nil
}

// SetEnabled enables or disables a token.
func (s *TokenService) SetEnabled(ctx context.Context, id string, enabled bool) error {
	return s.repo.SetEnabled(ctx, id, enabled)
}

// Validate returns the token record for a raw token, rejecting disabled tokens.
// When the token is bound to an agent, the agent's current role is resolved so
// services can enforce role permissions without trusting client input.
func (s *TokenService) Validate(raw string) (*Token, error) {
	record, err := s.repo.GetByHash(context.Background(), HashToken(raw))
	if err != nil {
		return nil, errInvalidToken
	}
	if !record.Enabled {
		return nil, errInvalidToken
	}
	role := ""
	if record.AgentID != nil && *record.AgentID != "" {
		agent, agentErr := repository.NewAgentRepo(s.db, repository.NewProjectAgentRepo(s.db)).
			Get(context.Background(), *record.AgentID)
		if agentErr != nil {
			return nil, errInvalidToken
		}
		role = agent.Role
	}
	return &Token{
		ID:          record.ID,
		Name:        record.Name,
		Role:        role,
		Permissions: record.Permissions,
		AgentID:     record.AgentID,
		ProjectID:   record.ProjectID,
		Enabled:     record.Enabled,
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}, nil
}

// Require returns a middleware that authenticates the bearer token and checks
// that the token grants all required permissions. On failure it writes the
// unified error response and returns.
func (s *TokenService) Require(permissions []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := bearerToken(r.Header.Get("Authorization"))
			if raw == "" {
				dto.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
				return
			}
			tk, err := s.Validate(raw)
			if err != nil {
				dto.WriteError(w, http.StatusUnauthorized, "INVALID_TOKEN", "invalid or disabled token")
				return
			}
			if !allowed(permissions, tk.Permissions) {
				dto.WriteError(w, http.StatusForbidden, "FORBIDDEN", "permission not granted")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithToken(r.Context(), tk)))
		})
	}
}

func bearerToken(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

// allowed reports whether the token's permissions grant every required one.
func allowed(required []string, granted []string) bool {
	if len(required) == 0 {
		return true
	}
	for _, r := range required {
		found := false
		for _, g := range granted {
			if g == r {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// TokenFromRequest returns the authenticated token stored in the request context.
func TokenFromRequest(r *http.Request) (*Token, bool) {
	tk, ok := r.Context().Value(tokenKey{}).(*Token)
	return tk, ok
}
