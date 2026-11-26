// Command project-center is the Project Center server: it loads the TOML
// configuration, initializes and migrates SQLite, and serves the HTTP API
// and (in later phases) the MCP server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"project-center/internal/api"
	"project-center/internal/auth"
	"project-center/internal/config"
	"project-center/internal/database"
	"project-center/internal/api/handlers"
	"project-center/internal/logging"
	"project-center/internal/service"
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
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}
	logger := logging.New(cfg.Logging.Level, cfg.Logging.Format)
	logger.Info("config loaded",
		"config", *configPath,
		"server_addr", cfg.Server.Host + ":" + strconv.Itoa(cfg.Server.Port),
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

	tokenService := auth.NewTokenService(db)
	require := tokenService.Require(defaultPermissions)

	services := &handlers.Services{
		Projects:   service.NewProjectService(db),
		Agents:     service.NewAgentService(db),
		Tasks:      service.NewTaskService(db),
		Bugs:       service.NewBugService(db),
		Messages:   service.NewMessageService(db),
		Tests:      service.NewTestService(db),
		Events:     service.NewEventService(db),
		Executions: service.NewExecutionService(db),
		Scheduler:  service.NewSchedulerService(db),
		Tokens:     tokenService,
	}
	httpHandler := handlers.NewHandler(services)

	startedAt := time.Now()
	handler := api.NewRouter(logger, api.Deps{Version: version, StartedAt: startedAt}, require, httpHandler)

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
	}
}
