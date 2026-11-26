package service

import (
	"context"

	"project-center/internal/database"
)

// SystemService aggregates database health and entity counts for monitoring.
type SystemService struct {
	db *database.DB
}

func NewSystemService(db *database.DB) *SystemService { return &SystemService{db: db} }

// SystemStatus is the monitoring payload for /api/v1/system/status.
type SystemStatus struct {
	Database string         `json:"database"`
	Counts   map[string]int `json:"counts"`
}

// Status reports database health (ping) and table counts.
func (s *SystemService) Status(ctx context.Context) SystemStatus {
	repo := newSystemRepo(s.db)
	status := SystemStatus{Database: "ok", Counts: map[string]int{}}
	if err := repo.Ping(ctx); err != nil {
		status.Database = "unavailable"
		return status
	}
	for _, table := range []string{"projects", "agents", "tasks", "bugs", "events", "executions", "requirements", "test_reports"} {
		if n, err := repo.Count(ctx, table); err == nil {
			status.Counts[table] = n
		}
	}
	return status
}