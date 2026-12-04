package web

import (
	"net/http"
	"sort"
	"strings"

	"project-center/internal/model"
	"project-center/internal/service"
)

// Static serves embedded assets under /admin/static.
func (s *Server) Static(w http.ResponseWriter, r *http.Request) {
	clone := r.Clone(r.Context())
	clone.URL.Path = strings.TrimPrefix(r.URL.Path, "/admin")
	http.FileServerFS(templatesFS).ServeHTTP(w, clone)
}

func (s *Server) sessionID(r *http.Request) string {
	if c, err := r.Cookie("pc_admin_session"); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) csrfOK(r *http.Request) bool {
	sess, ok := s.sessions.get(s.sessionID(r))
	if !ok {
		return false
	}
	return r.FormValue("csrf") == sess.csrf
}

func (s *Server) baseData(r *http.Request) map[string]any {
	csrf := ""
	if sess, ok := s.sessions.get(s.sessionID(r)); ok {
		csrf = sess.csrf
	}
	return map[string]any{"Title": "", "CSRF": csrf}
}

// Dashboard shows real aggregate statistics and recent activity.
func (s *Server) Dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Dashboard"

	projects, _ := s.deps.Services.Projects.List(ctx)
	tasks, _ := s.deps.Services.Tasks.ListAll(ctx)
	agents, _ := s.deps.Services.Agents.List(ctx)
	events, _ := s.deps.Services.Events.List(ctx, nil, "")

	stats := map[string]int{
		"Projects": len(projects), "Tasks": len(tasks),
		"Pending": 0, "InProgress": 0, "Done": 0, "Failed": 0,
		"Online": 0, "Busy": 0, "Offline": 0,
	}
	for _, t := range tasks {
		switch t.Status {
		case model.TaskPending:
			stats["Pending"]++
		case model.TaskInProgress:
			stats["InProgress"]++
		case model.TaskCompleted:
			stats["Done"]++
		case model.TaskFailed:
			stats["Failed"]++
		}
	}
	for _, a := range agents {
		p, err := s.deps.Services.Agents.Presence(ctx, a.ID)
		if err == nil {
			switch p.Presence {
			case "online":
				stats["Online"]++
			case "busy":
				stats["Busy"]++
			case "offline":
				stats["Offline"]++
			}
		}
	}
	data["Stats"] = stats

	sort.Slice(events, func(i, j int) bool { return events[i].CreatedAt.After(events[j].CreatedAt) })
	recent := events
	if len(recent) > 20 {
		recent = recent[:20]
	}
	data["RecentEvents"] = recent

	sorted := append([]model.Task(nil), tasks...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].CreatedAt.After(sorted[j].CreatedAt) })
	if len(sorted) > 10 {
		sorted = sorted[:10]
	}
	data["RecentTasks"] = sorted

	s.render(w, "dashboard.html", http.StatusOK, data)
}

// Projects lists projects and creates new ones.
func (s *Server) Projects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Projects"
	projects, _ := s.deps.Services.Projects.List(ctx)
	data["Projects"] = projects
	if r.Method == http.MethodPost {
		if !s.csrfOK(r) {
			data["Error"] = "invalid CSRF token"
			s.render(w, "projects.html", http.StatusForbidden, data)
			return
		}
		if _, err := s.deps.Services.Projects.Create(ctx, serviceCreateProject(r)); err != nil {
			data["Error"] = err.Error()
		} else {
			data["Notice"] = "Project created."
			projects, _ = s.deps.Services.Projects.List(ctx)
			data["Projects"] = projects
		}
	}
	s.render(w, "projects.html", http.StatusOK, data)
}

// Tasks lists tasks and creates new ones.
func (s *Server) Tasks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Tasks"
	tasks, _ := s.deps.Services.Tasks.ListAll(ctx)
	data["Tasks"] = tasks
	if r.Method == http.MethodPost {
		if !s.csrfOK(r) {
			data["Error"] = "invalid CSRF token"
			s.render(w, "tasks.html", http.StatusForbidden, data)
			return
		}
		if _, err := s.deps.Services.Tasks.Create(ctx, serviceCreateTask(r)); err != nil {
			data["Error"] = err.Error()
		} else {
			data["Notice"] = "Task created."
			tasks, _ = s.deps.Services.Tasks.ListAll(ctx)
			data["Tasks"] = tasks
		}
	}
	s.render(w, "tasks.html", http.StatusOK, data)
}

// Agents lists agents (with presence) and creates them / issues tokens.
func (s *Server) Agents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Agents"
	agents, _ := s.deps.Services.Agents.List(ctx)
	presentations := make([]map[string]any, 0, len(agents))
	for _, a := range agents {
		p, err := s.deps.Services.Agents.Presence(ctx, a.ID)
		row := map[string]any{"Agent": a}
		if err == nil {
			row["Presence"] = p
		}
		presentations = append(presentations, row)
	}
	data["Agents"] = presentations
	data["AgentOptions"] = agents
	if r.Method == http.MethodPost {
		if !s.csrfOK(r) {
			data["Error"] = "invalid CSRF token"
			s.render(w, "agents.html", http.StatusForbidden, data)
			return
		}
		switch r.FormValue("action") {
		case "token":
			id := r.FormValue("agent_id")
			perms := []string{"TASK_READ", "TASK_UPDATE", "TASK_CREATE", "TASK_ASSIGN", "MESSAGE_SEND"}
			raw, err := s.deps.Services.Tokens.Issue("agent-"+id, perms, ptrString(id), nil)
			if err != nil {
				data["Error"] = err.Error()
			} else {
				data["TokenNotice"] = "Agent token (shown once): " + raw
			}
		default:
			if _, err := s.deps.Services.Agents.Create(ctx, serviceCreateAgent(r)); err != nil {
				data["Error"] = err.Error()
			} else {
				data["Notice"] = "Agent created."
			}
			agents, _ = s.deps.Services.Agents.List(ctx)
			data["AgentOptions"] = agents
			for _, a := range agents {
				p, err := s.deps.Services.Agents.Presence(ctx, a.ID)
				row := map[string]any{"Agent": a}
				if err == nil {
					row["Presence"] = p
				}
				presentations = append(presentations, row)
			}
			data["Agents"] = presentations
		}
	}
	s.render(w, "agents.html", http.StatusOK, data)
}

// Roles lists role profiles and creates new ones.
func (s *Server) Roles(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Roles"
	roles, _ := s.deps.Services.Roles.List(ctx)
	data["Roles"] = roles
	if r.Method == http.MethodPost {
		if !s.csrfOK(r) {
			data["Error"] = "invalid CSRF token"
			s.render(w, "roles.html", http.StatusForbidden, data)
			return
		}
		if _, err := s.deps.Services.Roles.Create(ctx, serviceCreateRole(r)); err != nil {
			data["Error"] = err.Error()
		} else {
			data["Notice"] = "Role created."
			roles, _ = s.deps.Services.Roles.List(ctx)
			data["Roles"] = roles
		}
	}
	s.render(w, "roles.html", http.StatusOK, data)
}

// Messages lists messages and sends new ones.
func (s *Server) Messages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Messages"
	messages, _ := s.deps.Services.Messages.List(ctx, nil, nil, nil)
	data["Messages"] = messages
	if r.Method == http.MethodPost {
		if !s.csrfOK(r) {
			data["Error"] = "invalid CSRF token"
			s.render(w, "messages.html", http.StatusForbidden, data)
			return
		}
		if _, err := s.deps.Services.Messages.Send(ctx, serviceSend(r)); err != nil {
			data["Error"] = err.Error()
		} else {
			data["Notice"] = "Message sent."
			messages, _ = s.deps.Services.Messages.List(ctx, nil, nil, nil)
			data["Messages"] = messages
		}
	}
	s.render(w, "messages.html", http.StatusOK, data)
}

// Events lists the event timeline.
func (s *Server) Events(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Events"
	events, _ := s.deps.Services.Events.List(ctx, nil, "")
	data["Events"] = events
	s.render(w, "events.html", http.StatusOK, data)
}

// UpdateRoleForm edits an existing role profile from the roles page.
func (s *Server) UpdateRoleForm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !s.csrfOK(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id := r.FormValue("role_id")
	if id == "" {
		http.Redirect(w, r, "/admin/roles", http.StatusFound)
		return
	}
	display := r.FormValue("display_name")
	desc := r.FormValue("description")
	resp := r.FormValue("responsibilities")
	caps := r.FormValue("capabilities")
	instructions := r.FormValue("system_instructions")
	types := splitComma(r.FormValue("allowed_task_types"))
	ops := splitComma(r.FormValue("allowed_operations"))
	in := service.UpdateRoleInput{
		DisplayName: &display, Description: &desc, Responsibilities: &resp,
		Capabilities: &caps, SystemInstructions: &instructions,
		AllowedTaskTypes: &types, AllowedOperations: &ops,
	}
	_, _ = s.deps.Services.Roles.Update(r.Context(), id, in)
	http.Redirect(w, r, "/admin/roles", http.StatusFound)
}

// RevokeToken disables an issued token from the settings page.
func (s *Server) RevokeToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !s.csrfOK(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id := r.FormValue("token_id")
	if id != "" {
		_ = s.deps.Services.Tokens.SetEnabled(r.Context(), id, false)
	}
	http.Redirect(w, r, "/admin/settings", http.StatusFound)
}

// Settings shows system info and issued tokens.
func (s *Server) Settings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	data := s.baseData(r)
	data["Title"] = "Settings"
	data["Version"] = "1.0.0"
	status := s.deps.Services.System.Status(ctx)
	data["DatabaseStatus"] = status.Database
	tokens, _ := s.deps.Services.Tokens.List(ctx)
	data["Tokens"] = tokens
	data["TokenCount"] = len(tokens)
	data["HeartbeatTimeout"] = s.deps.HeartbeatTimeout.String()
	data["ServerAddr"] = "http://127.0.0.1:8090"
	s.render(w, "settings.html", http.StatusOK, data)
}