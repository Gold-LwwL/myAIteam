package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
[server]
host = "127.0.0.1"
port = 18090
read_timeout = "10s"

[database]
path = "./data/test.db"
wal = true
busy_timeout = "1s"

[logging]
level = "debug"
format = "json"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Server.Host != "127.0.0.1" {
		t.Fatalf("host = %q, want 127.0.0.1", cfg.Server.Host)
	}
	if cfg.Server.Port != 18090 {
		t.Fatalf("port = %d, want 18090", cfg.Server.Port)
	}
	if cfg.Server.ReadTimeout != 10*time.Second {
		t.Fatalf("read_timeout = %v, want 10s", cfg.Server.ReadTimeout)
	}
	if !cfg.Database.Wal {
		t.Fatal("wal should be enabled")
	}
	if cfg.Database.BusyTimeout != time.Second {
		t.Fatalf("busy_timeout = %v, want 1s", cfg.Database.BusyTimeout)
	}
	if cfg.Logging.Level != "debug" {
		t.Fatalf("log level = %q, want debug", cfg.Logging.Level)
	}
	if cfg.Logging.Format != "json" {
		t.Fatalf("log format = %q, want json", cfg.Logging.Format)
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PROJECTCENTER_CONFIG", filepath.Join(t.TempDir(), "missing.toml"))

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("load defaults: %v", err)
	}
	if cfg.Server.Port != 8090 {
		t.Fatalf("port = %d, want 8090", cfg.Server.Port)
	}
	if !cfg.Database.Wal {
		t.Fatal("wal should be enabled by default")
	}
	if cfg.Database.Path != "./data/project.db" {
		t.Fatalf("database path = %q, want ./data/project.db", cfg.Database.Path)
	}
	if cfg.Logging.Level != "info" {
		t.Fatalf("log level = %q, want info", cfg.Logging.Level)
	}
}

func TestEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := "[server]\nport = 9000\n[database]\npath = \"./data/file.db\"\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("PROJECTCENTER_PORT", "18091")
	t.Setenv("PROJECTCENTER_DB_PATH", "./data/env.db")
	t.Setenv("PROJECTCENTER_LOG_LEVEL", "debug")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load with env: %v", err)
	}
	if cfg.Server.Port != 18091 {
		t.Fatalf("port = %d, want 18091 (env override)", cfg.Server.Port)
	}
	if cfg.Database.Path != "./data/env.db" {
		t.Fatalf("database path = %q, want ./data/env.db (env override)", cfg.Database.Path)
	}
	if cfg.Logging.Level != "debug" {
		t.Fatalf("log level = %q, want debug (env override)", cfg.Logging.Level)
	}
	// Unoverridden values still come from the file.
	if cfg.Server.Host != "0.0.0.0" {
		t.Fatalf("host = %q, want 0.0.0.0 from defaults", cfg.Server.Host)
	}
}

func TestValidateRejectsInvalidConfig(t *testing.T) {
	cfg := Default()
	cfg.Server.Port = 70000
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for invalid port")
	}
}
