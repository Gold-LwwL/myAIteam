// Package web implements the local admin console (TASK-1 phase D). It is
// served by the same Go process on /admin and reuses the existing service
// layer; it does not implement its own business logic.
package web

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html/template"
	"net/http"
	"sync"
	"time"

	"project-center/internal/api/handlers"
	"project-center/internal/auth"
	"project-center/internal/logging"
)

// Deps carries the services the admin console reads and manages.
type Deps struct {
	Services         *handlers.Services
	Logger           *logging.Logger
	HeartbeatTimeout time.Duration
}

type session struct {
	principal *auth.Principal
	csrf     string
	expires  time.Time
}

type sessionStore struct {
	mu       sync.Mutex
	sessions map[string]session
	ttl      time.Duration
}

func newSessionStore(ttl time.Duration) *sessionStore {
	return &sessionStore{sessions: make(map[string]session), ttl: ttl}
}

func (s *sessionStore) create(p *auth.Principal) (string, string) {
	id := randomID(32)
	csrf := randomID(32)
	s.mu.Lock()
	s.sessions[id] = session{principal: p, csrf: csrf, expires: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return id, csrf
}

func (s *sessionStore) get(id string) (session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok || time.Now().After(sess.expires) {
		delete(s.sessions, id)
		return session{}, false
	}
	return sess, true
}

func (s *sessionStore) destroy(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

func randomID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// Server is the admin console. It parses the embedded templates once.
type Server struct {
	deps    Deps
	sessions *sessionStore
	tmpl    *template.Template
}

// New builds the admin console server with the embedded templates.
func New(deps Deps, logger *logging.Logger) (*Server, error) {
	tmpl := template.Must(template.New("").ParseFS(templatesFS, templatesGlobs...))
	return &Server{deps: deps, sessions: newSessionStore(12 * time.Hour), tmpl: tmpl}, nil
}

// LoginPage renders the login form.
func (s *Server) LoginPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "login.html", http.StatusOK, map[string]any{"Title": "Sign in"})
}

// Login validates an admin token and starts a server-side session.
func (s *Server) Login(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("token")
	if token == "" {
		s.render(w, "login.html", http.StatusBadRequest, map[string]any{"Error": "token is required"})
		return
	}
	tk, err := s.deps.Services.Tokens.Validate(token)
	if err != nil || tk == nil {
		s.render(w, "login.html", http.StatusUnauthorized, map[string]any{"Error": "invalid token"})
		return
	}
	p := auth.PrincipalFromToken(tk)
	if !p.IsAdmin() {
		s.render(w, "login.html", http.StatusForbidden, map[string]any{"Error": "agent tokens cannot access the admin console"})
		return
	}
	id, csrf := s.sessions.create(p)
	http.SetCookie(w, &http.Cookie{
		Name: "pc_admin_session", Value: id, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 43200,
	})
	http.Redirect(w, r, "/admin/dashboard", http.StatusFound)
	_ = csrf
}

// Logout destroys the admin session.
func (s *Server) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("pc_admin_session"); err == nil {
		s.sessions.destroy(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "pc_admin_session", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/admin/login", http.StatusFound)
}

// RequireAdmin enforces an authenticated admin session.
func (s *Server) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("pc_admin_session")
		if err != nil {
			http.Redirect(w, r, "/admin/login", http.StatusFound)
			return
		}
		if _, ok := s.sessions.get(c.Value); !ok {
			http.Redirect(w, r, "/admin/login", http.StatusFound)
			return
		}
		next(w, r)
	}
}