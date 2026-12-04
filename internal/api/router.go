// Package api wires the HTTP routes and middleware for Project Center.
package api

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"project-center/internal/api/handlers"
	"project-center/internal/api/middleware"
	"project-center/internal/logging"
	"project-center/internal/web"
)

// Deps carries fixed values handed to the Phase 1/3 handlers.
type Deps struct {
	Version   string
	StartedAt time.Time
}

// NewRouter builds the HTTP handler: public health endpoints plus the
// /api/v1 endpoints. All /api/v1 routes require the bearer token and (for the
// routes marked) the required permission.
func NewRouter(logger *logging.Logger, deps Deps, require func(http.Handler) http.Handler, h *handlers.Handler, mcpHandler http.Handler, webAdmin *web.Server) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recovery(logger))
	r.Use(middleware.RequestLogger(logger))

	health := handlers.HealthHandler{Version: deps.Version, StartedAt: deps.StartedAt}
	r.Get("/health", http.HandlerFunc(health.ServeHTTP))
	r.Get("/healthz", http.HandlerFunc(health.ServeHTTP))

	system := handlers.SystemHandler{Version: deps.Version, StartedAt: deps.StartedAt, System: h.Services.System}

	r.Route("/api/v1", func(ch chi.Router) {
		ch.Use(require)

		ch.Get("/system/info", http.HandlerFunc(system.ServeHTTP))
		ch.Get("/system/status", http.HandlerFunc(system.ServeHTTP))

		ch.Post("/tokens", h.CreateToken)
		ch.Get("/tokens", h.ListTokens)
		ch.Put("/tokens/{id}/status", h.SetTokenStatus)

		ch.Post("/requirements", h.CreateRequirement)
		ch.Get("/requirements", h.ListRequirements)
		ch.Get("/requirements/{id}", h.GetRequirement)
		ch.Put("/requirements/{id}", h.UpdateRequirement)
		ch.Delete("/requirements/{id}", h.DeleteRequirement)

		ch.Post("/projects", h.CreateProject)
		ch.Get("/projects", h.ListProjects)
		ch.Get("/projects/{id}", h.GetProject)
		ch.Put("/projects/{id}", h.UpdateProject)
		ch.Delete("/projects/{id}", h.DeleteProject)
		ch.Post("/projects/{id}/complete", h.CompleteProject)
		ch.Get("/projects/{id}/status", h.GetProjectStatus)
		ch.Get("/projects/{id}/agents", h.GetProjectAgents)
		ch.Get("/projects/{id}/tasks", h.GetProjectTasks)
		ch.Get("/projects/{id}/bugs", h.GetProjectBugs)
		ch.Get("/projects/{id}/events", h.GetProjectEvents)

		ch.Post("/agents", h.CreateAgent)
		ch.Get("/agents", h.ListAgents)
		ch.Get("/agents/{id}", h.GetAgent)
		ch.Put("/agents/{id}", h.UpdateAgent)
		ch.Post("/agents/{id}/heartbeat", h.HeartbeatAgent)
		ch.Post("/agents/{id}/status", h.SetAgentStatus)
		ch.Get("/agents/{id}/tasks", h.GetAgentTasks)
		ch.Get("/agents/{id}/messages", h.GetAgentMessages)

		ch.Get("/roles", h.ListRoles)
		ch.Post("/roles", h.CreateRole)
		ch.Get("/roles/by-key/{key}", h.GetRoleByKey)
		ch.Get("/roles/{id}", h.GetRole)
		ch.Put("/roles/{id}", h.UpdateRole)

		ch.Post("/tasks", h.CreateTask)
		ch.Get("/tasks", h.ListTasks)
		ch.Get("/tasks/{id}", h.GetTask)
		ch.Put("/tasks/{id}", h.UpdateTask)
		ch.Post("/tasks/{id}/assign", h.AssignTask)
		ch.Post("/tasks/{id}/claim", h.ClaimTask)
		ch.Post("/tasks/{id}/release", h.ReleaseTask)
		ch.Post("/tasks/{id}/start", h.StartTask)
		ch.Post("/tasks/{id}/progress", h.ProgressTask)
		ch.Post("/tasks/{id}/submit", h.SubmitTask)
		ch.Post("/tasks/{id}/approve", h.ApproveTask)
		ch.Post("/tasks/{id}/reject", h.RejectTask)
		ch.Post("/tasks/{id}/cancel", h.CancelTask)
		ch.Post("/tasks/{id}/execute", h.ExecuteTask)
		ch.Get("/tasks/{id}/dependencies", h.GetTaskDependencies)
		ch.Post("/tasks/{id}/dependencies", h.AddTaskDependency)
		ch.Get("/tasks/{id}/context", h.GetTaskContext)
		ch.Get("/tasks/{id}/executions", h.ListTaskExecutions)

		ch.Get("/scheduler/ready", h.ListReadyTasks)
		ch.Post("/scheduler/auto-assign", h.AutoAssign)

		ch.Post("/bugs", h.CreateBug)
		ch.Get("/bugs", h.ListBugs)
		ch.Get("/bugs/{id}", h.GetBug)
		ch.Put("/bugs/{id}", h.UpdateBug)
		ch.Post("/bugs/{id}/assign", h.AssignBug)
		ch.Post("/bugs/{id}/fix", h.FixBug)
		ch.Post("/bugs/{id}/verify", h.VerifyBug)
		ch.Post("/bugs/{id}/reopen", h.ReopenBug)

		ch.Post("/messages", h.SendMessage)
		ch.Get("/messages", h.ListMessages)
		ch.Get("/messages/unread", h.UnreadMessages)
		ch.Post("/messages/{id}/read", h.MarkRead)

		ch.Post("/tests/plans", h.CreateTestPlan)
		ch.Get("/tests/plans", h.ListTestPlans)
		ch.Post("/tests/reports", h.SubmitTestReport)
		ch.Get("/tests/reports", h.ListTestReports)
		ch.Get("/tests/reports/{id}", h.GetTestReport)
		ch.Post("/tests/reports/{id}/status", h.UpdateTestReportStatus)
		ch.Post("/tests/reports/{id}/attachments", h.UploadReportAttachment)
		ch.Get("/tests/reports/{id}/attachments", h.ListReportAttachments)

		ch.Post("/reviews", h.SubmitReview)
		ch.Get("/reviews/{id}", h.GetReview)
		ch.Get("/tasks/{id}/reviews", h.ListTaskReviews)

		ch.Post("/bugs/{id}/attachments", h.UploadBugAttachment)
		ch.Get("/bugs/{id}/attachments", h.ListBugAttachments)
		ch.Get("/artifacts/{id}", h.DownloadArtifact)

		ch.Get("/events", h.ListEvents)
		ch.Get("/events/pending", h.PendingEvents)
		ch.Post("/events/{id}/ack", h.AckEvent)

		ch.Post("/executions", h.CreateExecution)
		ch.Get("/executions", h.ListExecutions)
		ch.Get("/executions/{id}", h.GetExecution)
		ch.Post("/executions/{id}/cancel", h.CancelExecution)
		ch.Get("/executions/{id}/logs", h.GetExecutionLogs)

		// MCP Streamable HTTP transport, protected by the same bearer-token
		// authentication and permissions as the REST API.
		if mcpHandler != nil {
			ch.Mount("/mcp", mcpHandler)
		}
	})

	if webAdmin != nil {
		r.Get("/admin/login", webAdmin.LoginPage)
		r.Post("/admin/login", webAdmin.Login)
		r.Get("/admin/logout", webAdmin.Logout)
		r.Post("/admin/logout", webAdmin.Logout)
		r.Get("/admin/static/*", webAdmin.Static)

		r.Get("/admin", webAdmin.RequireAdmin(webAdmin.Dashboard))
		r.Get("/admin/dashboard", webAdmin.RequireAdmin(webAdmin.Dashboard))
		r.Get("/admin/projects", webAdmin.RequireAdmin(webAdmin.Projects))
		r.Post("/admin/projects", webAdmin.RequireAdmin(webAdmin.Projects))
		r.Get("/admin/tasks", webAdmin.RequireAdmin(webAdmin.Tasks))
		r.Post("/admin/tasks", webAdmin.RequireAdmin(webAdmin.Tasks))
		r.Get("/admin/agents", webAdmin.RequireAdmin(webAdmin.Agents))
		r.Post("/admin/agents", webAdmin.RequireAdmin(webAdmin.Agents))
		r.Get("/admin/roles", webAdmin.RequireAdmin(webAdmin.Roles))
		r.Post("/admin/roles", webAdmin.RequireAdmin(webAdmin.Roles))
		r.Post("/admin/roles/update", webAdmin.RequireAdmin(webAdmin.UpdateRoleForm))
		r.Get("/admin/messages", webAdmin.RequireAdmin(webAdmin.Messages))
		r.Post("/admin/messages", webAdmin.RequireAdmin(webAdmin.Messages))
		r.Get("/admin/events", webAdmin.RequireAdmin(webAdmin.Events))
		r.Get("/admin/settings", webAdmin.RequireAdmin(webAdmin.Settings))
		r.Post("/admin/tokens/revoke", webAdmin.RequireAdmin(webAdmin.RevokeToken))
	}

	return r
}
