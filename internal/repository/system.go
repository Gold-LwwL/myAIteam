package repository

import (
	"context"
	"fmt"
)

// SystemRepo provides lightweight health/statistics queries.
type SystemRepo struct{ db DBTX }

func NewSystemRepo(db DBTX) *SystemRepo { return &SystemRepo{db: db} }

// countableTables is the whitelist of tables exposed to the status endpoint.
var countableTables = map[string]bool{
	"projects": true, "agents": true, "tasks": true,
	"bugs": true, "events": true, "executions": true,
	"requirements": true, "test_reports": true,
}

// Count returns the row count of a whitelisted table.
func (r *SystemRepo) Count(ctx context.Context, table string) (int, error) {
	if !countableTables[table] {
		return 0, fmt.Errorf("table %q is not countable", table)
	}
	var n int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// Ping verifies the database responds to a trivial query.
func (r *SystemRepo) Ping(ctx context.Context) error {
	var one int
	return r.db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}