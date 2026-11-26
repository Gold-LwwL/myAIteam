// Package repository implements the data access layer. Repositories are used
// by services only; HTTP handlers and MCP tools must not touch SQL directly.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrNotFound is returned when a repository query matches no row.
var ErrNotFound = errors.New("repository: not found")

// errNotFound matches sql.ErrNoRows when scanning a single-row query.
var errNotFound = sql.ErrNoRows

// DBTX is the subset of the database/sql interfaces used by repositories. It
// is satisfied by both *sql.DB and *sql.Tx, so a repository can run inside a
// transaction or standalone.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func nowUTC() time.Time { return time.Now().UTC() }

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// ptr dereferences a nullable scalar for a SQL argument, mapping nil to NULL.
func ptr[T any](v *T) any {
	if v == nil {
		return nil
	}
	return *v
}

// parseTime parses a stored RFC3339 string into a UTC time.Time.
func parseTime(s string, t *time.Time) error {
	if s == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return err
	}
	*t = parsed.UTC()
	return nil
}

// joinCapabilities renders a []string as a comma-separated list for storage.
func joinCapabilities(caps []string) string {
	parts := make([]string, 0, len(caps))
	for _, c := range caps {
		if c != "" {
			parts = append(parts, c)
		}
	}
	out := ""
	for i, c := range parts {
		if i > 0 {
			out += ", "
		}
		out += c
	}
	return out
}

// splitCapabilities splits a stored comma-separated capability list.
func splitCapabilities(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ", ")
	caps := make([]string, 0, len(parts))
	for _, p := range parts {
		caps = append(caps, p)
	}
	return caps
}
