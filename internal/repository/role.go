package repository

import (
	"context"
	"errors"

	"project-center/internal/model"
)

// RoleRepo stores the roles table.
type RoleRepo struct{ db DBTX }

func NewRoleRepo(db DBTX) *RoleRepo { return &RoleRepo{db: db} }

const roleColumns = `id, role_key, display_name, description, responsibilities, capabilities, allowed_task_types, allowed_operations, system_instructions, enabled, created_at, updated_at`

func scanRole(row interface{ Scan(...any) error }, r *model.RoleProfile) error {
	var taskTypes, operations, createdAt, updatedAt string
	var enabled int
	if err := row.Scan(
		&r.ID, &r.RoleKey, &r.DisplayName, &r.Description, &r.Responsibilities,
		&r.Capabilities, &taskTypes, &operations, &r.SystemInstructions,
		&enabled, &createdAt, &updatedAt,
	); err != nil {
		return err
	}
	r.AllowedTaskTypes = splitCapabilities(taskTypes)
	r.AllowedOperations = splitCapabilities(operations)
	r.Enabled = enabled != 0
	if err := parseTime(createdAt, &r.CreatedAt); err != nil {
		return err
	}
	return parseTime(updatedAt, &r.UpdatedAt)
}

// Create inserts a role profile. The caller must generate the id.
func (r *RoleRepo) Create(ctx context.Context, role *model.RoleProfile) error {
	now := nowUTC()
	role.CreatedAt = now
	role.UpdatedAt = now
	enabled := 0
	if role.Enabled {
		enabled = 1
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO roles (id, role_key, display_name, description, responsibilities, capabilities, allowed_task_types, allowed_operations, system_instructions, enabled, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		role.ID, role.RoleKey, role.DisplayName, role.Description, role.Responsibilities,
		role.Capabilities, joinCapabilities(role.AllowedTaskTypes), joinCapabilities(role.AllowedOperations),
		role.SystemInstructions, enabled, formatTime(role.CreatedAt), formatTime(role.UpdatedAt))
	return err
}

// Get returns a role by id or ErrNotFound.
func (r *RoleRepo) Get(ctx context.Context, id string) (*model.RoleProfile, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+roleColumns+" FROM roles WHERE id = ?", id)
	var role model.RoleProfile
	if err := scanRole(row, &role); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &role, nil
}

// GetByKey returns a role by its stable role key (e.g. "DEV").
func (r *RoleRepo) GetByKey(ctx context.Context, key string) (*model.RoleProfile, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+roleColumns+" FROM roles WHERE role_key = ?", key)
	var role model.RoleProfile
	if err := scanRole(row, &role); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &role, nil
}

// List returns all role profiles ordered by role key.
func (r *RoleRepo) List(ctx context.Context) ([]model.RoleProfile, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+roleColumns+" FROM roles ORDER BY role_key ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.RoleProfile
	for rows.Next() {
		var role model.RoleProfile
		if err := scanRole(rows, &role); err != nil {
			return nil, err
		}
		out = append(out, role)
	}
	return out, rows.Err()
}

// Update writes every editable field of a role profile.
func (r *RoleRepo) Update(ctx context.Context, role *model.RoleProfile) error {
	enabled := 0
	if role.Enabled {
		enabled = 1
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE roles SET display_name = ?, description = ?, responsibilities = ?, capabilities = ?,
             allowed_task_types = ?, allowed_operations = ?, system_instructions = ?, enabled = ?, updated_at = ?
         WHERE id = ?`,
		role.DisplayName, role.Description, role.Responsibilities, role.Capabilities,
		joinCapabilities(role.AllowedTaskTypes), joinCapabilities(role.AllowedOperations),
		role.SystemInstructions, enabled, formatTime(nowUTC()), role.ID)
	return err
}

// RoleExistsByKey reports whether a role key is configured.
func (r *RoleRepo) RoleExistsByKey(ctx context.Context, key string) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM roles WHERE role_key = ?", key).Scan(&one)
	return one > 0, err
}

// RoleCount returns the number of configured roles.
func (r *RoleRepo) RoleCount(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM roles").Scan(&n)
	return n, err
}