package database

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"project-center/internal/model"
	"project-center/internal/repository"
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

func TestDataSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "restart.db")

	db1, err := Open(path, true, 5*time.Second)
	if err != nil {
		t.Fatalf("open db1: %v", err)
	}
	if err := Migrate(ctx, db1); err != nil {
		t.Fatalf("migrate db1: %v", err)
	}
	project := model.Project{ID: "p-restart", Name: "persisted", Status: model.ProjectActive}
	if err := repository.NewProjectRepo(db1).Create(ctx, &project); err != nil {
		t.Fatalf("create project: %v", err)
	}
	if err := db1.Close(); err != nil {
		t.Fatalf("close db1: %v", err)
	}

	db2, err := Open(path, true, 5*time.Second)
	if err != nil {
		t.Fatalf("open db2: %v", err)
	}
	defer db2.Close()
	if err := Migrate(ctx, db2); err != nil {
		t.Fatalf("migrate db2: %v", err)
	}
	got, err := repository.NewProjectRepo(db2).Get(ctx, "p-restart")
	if err != nil {
		t.Fatalf("get project after restart: %v", err)
	}
	if got.Name != "persisted" || got.Status != model.ProjectActive {
		t.Fatalf("project after restart = %+v", got)
	}
}

func TestBackupCreatesSnapshot(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "src.db"), true, 5*time.Second)
	if err != nil {
		t.Fatalf("open source: %v", err)
	}
	defer db.Close()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	project := model.Project{ID: "p-backup", Name: "backup-me", Status: model.ProjectActive}
	if err := repository.NewProjectRepo(db).Create(ctx, &project); err != nil {
		t.Fatalf("create project: %v", err)
	}

	dest := filepath.Join(t.TempDir(), "snapshot.db")
	if err := Backup(ctx, db, dest); err != nil {
		t.Fatalf("backup: %v", err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	// The snapshot is itself a valid database containing the data.
	snap, err := Open(dest, false, 5*time.Second)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer snap.Close()
	got, err := repository.NewProjectRepo(snap).Get(ctx, "p-backup")
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if got.Name != "backup-me" {
		t.Fatalf("backup project = %+v", got)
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
