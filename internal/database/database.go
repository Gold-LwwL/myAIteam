// Package database provides SQLite initialization, lightweight migrations and
// health checks for Project Center. All business logic talks to repositories,
// never to this package directly.
package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// DB wraps a *sql.DB with the resolved SQLite path.
type DB struct {
	*sql.DB
	Path string
}

// Open opens (creating if needed) the SQLite database at path with the given
// WAL support and busy timeout, then enables foreign keys and initializes the
// connection pool. The driver is modernc.org/sqlite, a pure-Go SQLite driver.
func Open(path string, wal bool, busyTimeout time.Duration) (*DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	// busy_timeout is expressed in milliseconds by the SQLite driver.
	ms := int(busyTimeout / time.Millisecond)
	dsn := fmt.Sprintf(
		"file:%s?_pragma=busy_timeout(%d)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)",
		path, ms,
	)

	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// SQLite serializes writes; a single connection keeps concurrent writes
	// from hitting SQLITE_BUSY and keeps every transaction short.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	db := &DB{DB: conn, Path: path}
	if wal {
		if _, err := db.ExecContext(context.Background(), "PRAGMA journal_mode=WAL"); err != nil {
			conn.Close()
			return nil, fmt.Errorf("enable WAL: %w", err)
		}
	}
	return db, nil
}

// Close releases the database connection.
func (d *DB) Close() error { return d.DB.Close() }

// HealthCheck verifies the database can serve queries.
func (d *DB) HealthCheck(ctx context.Context) (bool, error) {
	var one int
	err := d.QueryRowContext(ctx, "SELECT 1").Scan(&one)
	return err == nil, err
}

// migrationsHeader records one row per applied migration so re-running
// Migrate is idempotent.
const migrationsHeader = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    filename   TEXT NOT NULL UNIQUE,
    applied_at TEXT NOT NULL
);
`

// Migrate applies every migration file in the migrations directory in
// filename order, skipping files already recorded as applied. Migrations are
// applied inside transactions so a failure rolls back the whole step.
func Migrate(ctx context.Context, db *DB) error {
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	applied, err := loadApplied(db)
	if err != nil {
		return fmt.Errorf("read applied migrations: %w", err)
	}

	var remaining []string
	for _, name := range names {
		if !contains(applied, name) {
			remaining = append(remaining, name)
		}
	}
	if len(remaining) == 0 {
		return nil
	}

	for _, name := range remaining {
		raw, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, string(raw)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, migrationsHeader); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO schema_migrations (filename, applied_at) VALUES (?, ?)`,
			name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}
	return nil
}

// loadApplied returns the filenames recorded in schema_migrations, or nil when
// the table does not exist yet.
func loadApplied(db *DB) ([]string, error) {
	rows, err := db.QueryContext(context.Background(), "SELECT filename FROM schema_migrations")
	if err != nil {
		// The table does not exist on the first migration run.
		return nil, nil
	}
	defer rows.Close()

	var applied []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		applied = append(applied, name)
	}
	return applied, rows.Err()
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
