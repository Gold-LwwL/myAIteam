package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAndMigrate(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ok, err := db.HealthCheck(ctx)
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if !ok {
		t.Fatal("expected health check to succeed")
	}

	// Migrations must be idempotent: re-running must not error.
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("re-run migrate: %v", err)
	}
	ok, _ = db.HealthCheck(ctx)
	if !ok {
		t.Fatal("expected health check to succeed after re-migrate")
	}
}

func TestMigrationCreatesRequiredTables(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "schema.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
	if err != nil {
		t.Fatalf("query tables: %v", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatalf("scan table name: %v", err)
		}
		names = append(names, name)
	}
	rows.Close()

	required := []string{
		"agents", "artifacts", "bugs", "events", "executions", "messages",
		"project_agents", "projects", "reviews", "schema_migrations", "test_plans",
		"test_reports", "tasks", "task_dependencies", "requirements",
	}
	for _, want := range required {
		found := false
		for _, name := range names {
			if name == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing table %q, got %v", want, names)
		}
	}
}
