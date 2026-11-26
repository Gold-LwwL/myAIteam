package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// Backup writes a consistent snapshot of the database to dest using SQLite's
// VACUUM INTO. The destination must not already exist.
func Backup(ctx context.Context, db *DB, dest string) error {
	destAbs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(destAbs); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create backup directory: %w", err)
		}
	}
	if _, err := os.Stat(destAbs); err == nil {
		return fmt.Errorf("backup destination %q already exists", destAbs)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat backup destination: %w", err)
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", destAbs); err != nil {
		return fmt.Errorf("vacuum into %q: %w", destAbs, err)
	}
	return nil
}