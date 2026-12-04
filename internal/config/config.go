// Package config loads and validates the Project Center TOML configuration.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/BurntSushi/toml"
)

// Config is the top level configuration object.
type Config struct {
	Server     ServerConfig     `toml:"server"`
	Database   DatabaseConfig   `toml:"database"`
	Storage    StorageConfig    `toml:"storage"`
	Auth       AuthConfig       `toml:"auth"`
	MCP        MCPConfig        `toml:"mcp"`
	Executor   ExecutorConfig   `toml:"executor"`
	Dispatcher DispatcherConfig `toml:"dispatcher"`
	Agent      AgentConfig      `toml:"agent"`
	Logging    LoggingConfig    `toml:"logging"`
}

// ServerConfig controls the HTTP server timeouts and address.
type ServerConfig struct {
	Host         string        `toml:"host"`
	Port         int           `toml:"port"`
	ReadTimeout  time.Duration `toml:"read_timeout"`
	WriteTimeout time.Duration `toml:"write_timeout"`
	IdleTimeout  time.Duration `toml:"idle_timeout"`
}

// DatabaseConfig controls the SQLite database.
type DatabaseConfig struct {
	Driver      string        `toml:"driver"`
	Path        string        `toml:"path"`
	Wal         bool          `toml:"wal"`
	BusyTimeout time.Duration `toml:"busy_timeout"`
}

// StorageConfig controls where project files, logs and artifacts live.
type StorageConfig struct {
	Root     string `toml:"root"`
	Projects string `toml:"projects"`
	Logs     string `toml:"logs"`
}

// AuthConfig toggles API token authentication.
type AuthConfig struct {
	Enabled bool `toml:"enabled"`
}

// MCPConfig controls the MCP server transports.
type MCPConfig struct {
	Enabled        bool `toml:"enabled"`
	StreamableHTTP bool `toml:"streamable_http"`
	Stdio          bool `toml:"stdio"`
}

// ExecutorConfig controls external agent process execution.
type ExecutorConfig struct {
	Enabled        bool          `toml:"enabled"`
	DefaultTimeout time.Duration `toml:"default_timeout"`
	MaxConcurrent  int           `toml:"max_concurrent"`
}

// DispatcherConfig controls the in-process Task->Executor dispatcher. The
// dispatcher consumes persisted TASK_EXECUTION_REQUESTED events, creates
// Execution records and launches the configured executor adapter.
type DispatcherConfig struct {
	Enabled        bool          `toml:"enabled"`
	PollInterval   time.Duration `toml:"poll_interval"`
	MaxAttempts    int           `toml:"max_attempts"`
	DefaultTimeout time.Duration `toml:"default_timeout"`
}

// AgentConfig controls manually connected agent presence.
type AgentConfig struct {
	HeartbeatTimeout time.Duration `toml:"heartbeat_timeout"`
}

// LoggingConfig controls the slog level and format.
type LoggingConfig struct {
	Level  string `toml:"level"`
	Format string `toml:"format"`
}

// Default returns the built-in defaults, which match configs/config.example.toml.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Host:         "0.0.0.0",
			Port:         8090,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
			IdleTimeout:  120 * time.Second,
		},
		Database: DatabaseConfig{
			Driver:      "sqlite",
			Path:        "./data/project.db",
			Wal:         true,
			BusyTimeout: 5 * time.Second,
		},
		Storage: StorageConfig{
			Root:     "./storage",
			Projects: "./projects",
			Logs:     "./logs",
		},
		Auth:     AuthConfig{Enabled: true},
		MCP:      MCPConfig{Enabled: true, StreamableHTTP: true, Stdio: true},
		Executor: ExecutorConfig{Enabled: true, DefaultTimeout: 3600 * time.Second, MaxConcurrent: 2},
		Dispatcher: DispatcherConfig{
			Enabled:        true,
			PollInterval:   5 * time.Second,
			MaxAttempts:    3,
			DefaultTimeout: 3600 * time.Second,
		},
		Agent:    AgentConfig{HeartbeatTimeout: 90 * time.Second},
		Logging: LoggingConfig{Level: "info", Format: "text"},
	}
}

// Load reads the TOML configuration from path (or the PROJECTCENTER_CONFIG
// environment variable, or the default configs/config.toml). Missing values
// fall back to the built-in defaults. Environment variables always win.
func Load(path string) (*Config, error) {
	if path == "" {
		path = os.Getenv("PROJECTCENTER_CONFIG")
	}
	if path == "" {
		path = "configs/config.toml"
	}

	cfg := Default()

	if _, err := os.Stat(path); err == nil {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("read config %q: %w", path, readErr)
		}
		var decoded Config
		if _, err := toml.Decode(string(raw), &decoded); err != nil {
			return nil, fmt.Errorf("parse config %q: %w", path, err)
		}
		applyDefaults(cfg, &decoded)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat config %q: %w", path, err)
	}

	if err := applyEnvOverrides(cfg); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// applyDefaults copies decoded values that were actually provided, leaving
// untouched fields at their defaults.
func applyDefaults(cfg, src *Config) {
	if src.Server.Host != "" {
		cfg.Server.Host = src.Server.Host
	}
	if src.Server.Port != 0 {
		cfg.Server.Port = src.Server.Port
	}
	if src.Server.ReadTimeout > 0 {
		cfg.Server.ReadTimeout = src.Server.ReadTimeout
	}
	if src.Server.WriteTimeout > 0 {
		cfg.Server.WriteTimeout = src.Server.WriteTimeout
	}
	if src.Server.IdleTimeout > 0 {
		cfg.Server.IdleTimeout = src.Server.IdleTimeout
	}

	if src.Database.Driver != "" {
		cfg.Database.Driver = src.Database.Driver
	}
	if src.Database.Path != "" {
		cfg.Database.Path = src.Database.Path
	}
	if src.Database.BusyTimeout > 0 {
		cfg.Database.BusyTimeout = src.Database.BusyTimeout
	}
	// A zero bool is indistinguishable from "not set"; treat WAL as default
	// true unless the caller explicitly turns it off via env override.
	cfg.Database.Wal = src.Database.Wal || cfg.Database.Wal

	if src.Storage.Root != "" {
		cfg.Storage.Root = src.Storage.Root
	}
	if src.Storage.Projects != "" {
		cfg.Storage.Projects = src.Storage.Projects
	}
	if src.Storage.Logs != "" {
		cfg.Storage.Logs = src.Storage.Logs
	}

	if src.Auth.Enabled {
		cfg.Auth.Enabled = src.Auth.Enabled
	}

	if src.MCP.Enabled || src.MCP.StreamableHTTP || src.MCP.Stdio {
		cfg.MCP.Enabled = src.MCP.Enabled || cfg.MCP.Enabled
		cfg.MCP.StreamableHTTP = src.MCP.StreamableHTTP || cfg.MCP.StreamableHTTP
		cfg.MCP.Stdio = src.MCP.Stdio || cfg.MCP.Stdio
	}

	if src.Executor.Enabled || src.Executor.MaxConcurrent != 0 || src.Executor.DefaultTimeout > 0 {
		cfg.Executor.Enabled = src.Executor.Enabled || cfg.Executor.Enabled
		if src.Executor.MaxConcurrent > 0 {
			cfg.Executor.MaxConcurrent = src.Executor.MaxConcurrent
		}
		if src.Executor.DefaultTimeout > 0 {
			cfg.Executor.DefaultTimeout = src.Executor.DefaultTimeout
		}
	}

	if src.Dispatcher.Enabled || src.Dispatcher.PollInterval > 0 || src.Dispatcher.MaxAttempts != 0 || src.Dispatcher.DefaultTimeout > 0 {
		cfg.Dispatcher.Enabled = src.Dispatcher.Enabled || cfg.Dispatcher.Enabled
		if src.Dispatcher.PollInterval > 0 {
			cfg.Dispatcher.PollInterval = src.Dispatcher.PollInterval
		}
		if src.Dispatcher.MaxAttempts > 0 {
			cfg.Dispatcher.MaxAttempts = src.Dispatcher.MaxAttempts
		}
		if src.Dispatcher.DefaultTimeout > 0 {
			cfg.Dispatcher.DefaultTimeout = src.Dispatcher.DefaultTimeout
		}
	}

	if src.Agent.HeartbeatTimeout > 0 {
		cfg.Agent.HeartbeatTimeout = src.Agent.HeartbeatTimeout
	}

	if src.Logging.Level != "" {
		cfg.Logging.Level = src.Logging.Level
	}
	if src.Logging.Format != "" {
		cfg.Logging.Format = src.Logging.Format
	}
}

// applyEnvOverrides lets environment variables take precedence over the file.
func applyEnvOverrides(cfg *Config) error {
	if v := os.Getenv("PROJECTCENTER_HOST"); v != "" {
		cfg.Server.Host = v
	}
	if v := os.Getenv("PROJECTCENTER_PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid PROJECTCENTER_PORT %q: %w", v, err)
		}
		cfg.Server.Port = n
	}
	if v := os.Getenv("PROJECTCENTER_DB_PATH"); v != "" {
		cfg.Database.Path = v
	}
	if v := os.Getenv("PROJECTCENTER_LOG_LEVEL"); v != "" {
		cfg.Logging.Level = v
	}
	if v := os.Getenv("PROJECTCENTER_LOG_FORMAT"); v != "" {
		cfg.Logging.Format = v
	}
	return nil
}

// Validate checks the configuration for consistency before the server starts.
func (c *Config) Validate() error {
	if c.Server.Host == "" {
		return fmt.Errorf("server.host must not be empty")
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535, got %d", c.Server.Port)
	}
	if c.Server.ReadTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.IdleTimeout <= 0 {
		return fmt.Errorf("server timeouts must be positive")
	}

	if c.Database.Driver == "" {
		return fmt.Errorf("database.driver must not be empty")
	}
	if c.Database.Path == "" {
		return fmt.Errorf("database.path must not be empty")
	}
	if c.Database.BusyTimeout <= 0 {
		return fmt.Errorf("database.busy_timeout must be positive")
	}

	if c.Storage.Root == "" || c.Storage.Projects == "" || c.Storage.Logs == "" {
		return fmt.Errorf("storage paths must not be empty")
	}

	if c.Executor.MaxConcurrent < 1 {
		return fmt.Errorf("executor.max_concurrent must be at least 1")
	}
	if c.Executor.DefaultTimeout <= 0 {
		return fmt.Errorf("executor.default_timeout must be positive")
	}

	if c.Dispatcher.PollInterval <= 0 {
		return fmt.Errorf("dispatcher.poll_interval must be positive")
	}
	if c.Dispatcher.MaxAttempts < 1 {
		return fmt.Errorf("dispatcher.max_attempts must be at least 1")
	}
	if c.Dispatcher.DefaultTimeout <= 0 {
		return fmt.Errorf("dispatcher.default_timeout must be positive")
	}

	if c.Agent.HeartbeatTimeout <= 0 {
		return fmt.Errorf("agent.heartbeat_timeout must be positive")
	}

	switch c.Logging.Level {
	case "debug", "info", "warn", "error", "":
	default:
		return fmt.Errorf("logging.level %q is not one of debug|info|warn|error", c.Logging.Level)
	}
	switch c.Logging.Format {
	case "json", "text", "":
	default:
		return fmt.Errorf("logging.format %q is not one of json|text", c.Logging.Format)
	}
	return nil
}
