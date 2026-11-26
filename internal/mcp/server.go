// Package mcp implements the MCP protocol layer. Every tool, resource and
// prompt handler delegates to the shared service layer, so the MCP surface has
// no independent business logic.
package mcp

import (
	"context"
	"log/slog"
	"net/http"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"project-center/internal/service"
)

// Services bundles the business services exposed over MCP.
type Services struct {
	Projects     *service.ProjectService
	Requirements *service.RequirementService
	Agents       *service.AgentService
	Tasks      *service.TaskService
	Bugs       *service.BugService
	Messages   *service.MessageService
	Tests      *service.TestService
	Reviews    *service.ReviewService
	Events     *service.EventService
	Executions *service.ExecutionService
	Scheduler  *service.SchedulerService
}

// Server wraps the MCP SDK server and its dependencies.
type Server struct {
	sdk      *sdkmcp.Server
	services *Services
	logger   *slog.Logger
}

// New builds the MCP server and registers all tools, resources and prompts.
func New(services *Services, logger *slog.Logger) *Server {
	s := &Server{
		services: services,
		logger:   logger,
		sdk: sdkmcp.NewServer(&sdkmcp.Implementation{
			Name:    "project-center",
			Version: "1.0.0",
		}, nil),
	}
	s.registerTools()
	s.registerResources()
	s.registerPrompts()
	return s
}

// SDK returns the underlying MCP server (useful for tests that connect an
// in-memory client).
func (s *Server) SDK() *sdkmcp.Server { return s.sdk }

// RunStdio serves MCP over stdin/stdout until the client disconnects.
func (s *Server) RunStdio(ctx context.Context) error {
	return s.sdk.Run(ctx, &sdkmcp.StdioTransport{})
}

// StreamableHTTPHandler returns an http.Handler that serves MCP over the
// Streamable HTTP transport. It is intended to be mounted on the same HTTP
// server as the REST API (for example at /mcp).
func (s *Server) StreamableHTTPHandler() http.Handler {
	return sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server {
		return s.sdk
	}, nil)
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// logError logs an MCP handler error without leaking internals to the client.
func (s *Server) logError(op string, err error) {
	if s.logger != nil {
		s.logger.Error("mcp_tool_error", "op", op, "error", err)
	}
}
