// Command project-center is the Project Center server: it loads the TOML
// configuration, initializes and migrates SQLite, and serves the HTTP API
// and (in later phases) the MCP server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"

	"project-center/internal/api"
	"project-center/internal/api/handlers"
	"project-center/internal/auth"
	"project-center/internal/config"
	"project-center/internal/database"
	"project-center/internal/executor"
	"project-center/internal/logging"
	"project-center/internal/mcp"
	"project-center/internal/service"
	"project-center/internal/web"
)

// version is the semver of the running server.
const version = "1.0.0"

// defaultPermissions grants every permission the first version API needs.
// Tokens created with these default permissions can call any endpoint.
var defaultPermissions = []string{
	"PROJECT_READ", "PROJECT_WRITE",
	"TASK_READ", "TASK_CREATE", "TASK_UPDATE", "TASK_ASSIGN", "TASK_APPROVE",
	"BUG_READ", "BUG_CREATE", "BUG_UPDATE",
	"TEST_READ", "TEST_SUBMIT",
	"EXECUTION_READ", "EXECUTION_CREATE", "EXECUTION_CANCEL",
}

func main() {
	configPath := flag.String("config", "", "path to the TOML configuration file")
	issueToken := flag.Bool("issue-token", false, "issue a default permission token and exit (testing helper)")
	mcpStdio := flag.Bool("mcp-stdio", false, "run the MCP server over stdin/stdout instead of HTTP")
	backupPath := flag.String("backup", "", "write a consistent SQLite backup to this path and exit")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}
	// In MCP stdio mode stdout carries JSON-RPC, so logs must go to stderr.
	stdioMode := *mcpStdio || (cfg.MCP.Enabled && cfg.MCP.Stdio && !cfg.MCP.StreamableHTTP)
	var logWriter io.Writer = os.Stdout
	if stdioMode {
		logWriter = os.Stderr
	}
	logger := logging.NewWithWriter(cfg.Logging.Level, cfg.Logging.Format, logWriter)
	logger.Info("config loaded",
		"config", *configPath,
		"server_addr", cfg.Server.Host+":"+strconv.Itoa(cfg.Server.Port),
		"database_path", cfg.Database.Path,
	)

	db, err := database.Open(cfg.Database.Path, cfg.Database.Wal, cfg.Database.BusyTimeout)
	if err != nil {
		logger.Error("open database failed", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := database.Migrate(context.Background(), db); err != nil {
		logger.Error("database migration failed", "error", err)
		os.Exit(1)
	}
	logger.Info("database migrated", "path", db.Path)

	if *backupPath != "" {
		if err := database.Backup(context.Background(), db, *backupPath); err != nil {
			logger.Error("database backup failed", "error", err)
			os.Exit(1)
		}
		logger.Info("database backed up", "path", *backupPath)
		return
	}

	// Testing helper: issue a default-permission token and print it. The raw
	// token is not persisted; only the hash is stored.
	if *issueToken {
		token, issueErr := auth.NewTokenService(db).Issue("default", defaultPermissions, nil, nil)
		if issueErr != nil {
			logger.Error("issue token failed", "error", issueErr)
			os.Exit(1)
		}
		fmt.Println(token)
		return
	}

	// The middleware authenticates the bearer token; each handler enforces its
	// own required permission, so narrowly-scoped tokens work as intended.
	tokenService := auth.NewTokenService(db)
	require := tokenService.Require(nil)

	// Executor manager: launches external agent processes with timeout,
	// cancellation and output capture.
	executionStorage := filepath.Join(cfg.Storage.Logs, "executions")
	execManager := executor.NewManager(db, executionStorage, cfg.Executor.MaxConcurrent, logger.Logger)
	execManager.Register(executor.NewCommandExecutor())
	execManager.Register(executor.NewClaudeExecutor())
	execManager.Register(executor.NewCodexExecutor())
	execManager.Register(executor.NewHermesExecutor())
	taskService := service.NewTaskService(db)
	eventService := service.NewEventService(db)
	agentService := service.NewAgentService(db)
	agentService.SetHeartbeatTimeout(cfg.Agent.HeartbeatTimeout)
	executionService := service.NewExecutionService(db)
	executionService.SetManager(execManager)
	executionService.SetDefaultTimeout(cfg.Executor.DefaultTimeout)

	dispatcher := service.NewDispatcher(db, taskService, executionService, eventService,
		execManager, cfg.Dispatcher.PollInterval, cfg.Dispatcher.MaxAttempts,
		cfg.Dispatcher.DefaultTimeout, logger.Logger)
	taskService.SetNotifier(dispatcher.Notify)

	services := &handlers.Services{
		Projects:     service.NewProjectService(db),
		Requirements: service.NewRequirementService(db),
		Agents:       agentService,
		Roles:        service.NewRoleService(db),
		Tasks:        taskService,
		Bugs:         service.NewBugService(db),
		Messages:     service.NewMessageService(db),
		Tests:        service.NewTestService(db),
		Reviews:      service.NewReviewService(db),
		Artifacts:    service.NewArtifactService(db, cfg.Storage.Root),
		Events:       eventService,
		Executions:   executionService,
		Scheduler:    service.NewSchedulerService(db),
		System:       service.NewSystemService(db),
		Tokens:       tokenService,
	}
	httpHandler := handlers.NewHandler(services)

	mcpServices := &mcp.Services{
		Projects:     services.Projects,
		Requirements: services.Requirements,
		Agents:       services.Agents,
		Tasks:        services.Tasks,
		Bugs:         services.Bugs,
		Messages:     services.Messages,
		Tests:        services.Tests,
		Reviews:      services.Reviews,
		Events:       services.Events,
		Executions:   services.Executions,
		Scheduler:    services.Scheduler,
	}
	mcpServer := mcp.New(mcpServices, logger.Logger)

	// In-process task execution dispatcher: consumes TASK_EXECUTION_REQUESTED
	// events, launches the Agent adapter and feeds results back to the task.
	// It runs in both HTTP and stdio modes so MCP can trigger executions too.
	if cfg.Dispatcher.Enabled {
		if err := dispatcher.Start(context.Background()); err != nil {
			logger.Error("dispatcher start failed", "error", err)
			os.Exit(1)
		}
		defer dispatcher.Stop()
	}

	// stdio mode: local Agent connects over stdin/stdout.
	if stdioMode {
		logger.Info("mcp stdio server starting")
		if err := mcpServer.RunStdio(context.Background()); err != nil {
			logger.Error("mcp stdio server failed", "error", err)
			os.Exit(1)
		}
		return
	}

	var mcpHandler http.Handler
	if cfg.MCP.Enabled && cfg.MCP.StreamableHTTP {
		base := mcpServer.StreamableHTTPHandler()
		// Populate the SDK's TokenInfo so Streamable HTTP sessions are bound to
		// the authenticated principal. This prevents another valid token from
		// reusing a stolen Mcp-Session-Id (session identity confusion).
		verify := func(ctx context.Context, raw string, _ *http.Request) (*sdkauth.TokenInfo, error) {
			tk, err := tokenService.Validate(raw)
			if err != nil {
				return nil, sdkauth.ErrInvalidToken
			}
			p := auth.PrincipalFromToken(tk)
			userID := p.AgentID
			if userID == "" {
				userID = "token:" + tk.ID
			}
			return &sdkauth.TokenInfo{
				UserID:     userID,
				Expiration: time.Now().Add(time.Hour),
				Extra:      map[string]any{"agent_id": p.AgentID, "role": p.Role},
			}, nil
		}
		mcpHandler = sdkauth.RequireBearerToken(verify, &sdkauth.RequireBearerTokenOptions{AllowMissingExpiration: true})(base)
	}

	startedAt := time.Now()
	webAdmin, err := web.New(web.Deps{
		Services: services, Logger: logger, HeartbeatTimeout: cfg.Agent.HeartbeatTimeout,
	}, logger)
	if err != nil {
		logger.Error("admin console init failed", "error", err)
		os.Exit(1)
	}
	handler := api.NewRouter(logger, api.Deps{Version: version, StartedAt: startedAt}, require, httpHandler, mcpHandler, webAdmin)

	addr := cfg.Server.Host + ":" + strconv.Itoa(cfg.Server.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Error("listen failed", "addr", addr, "error", err)
		os.Exit(1)
	}

	server := &http.Server{
		Handler:           handler,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
		ReadHeaderTimeout: cfg.Server.ReadTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.Serve(listener)
	}()

	logger.Info("server started",
		"addr", addr,
		"version", version,
		"config", *configPath,
	)

	select {
	case serveErr := <-serverErr:
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error("server serve failed", "error", serveErr)
			stop()
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("server shutdown failed", "error", err)
		} else {
			logger.Info("server stopped")
		}

		// Give in-flight agent processes a short grace period to exit.
		drained := make(chan struct{})
		go func() {
			execManager.Wait()
			close(drained)
		}()
		select {
		case <-drained:
			logger.Info("executions drained")
		case <-time.After(5 * time.Second):
			logger.Warn("timeout waiting for executions to finish")
		}
	}
}
