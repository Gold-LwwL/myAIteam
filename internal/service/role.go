package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// RoleService manages configurable role profiles. Roles are configuration
// (responsibilities, allowed task types and operations), while agents are
// concrete runtime instances that bind to a role key.
type RoleService struct {
	db *database.DB
}

func NewRoleService(db *database.DB) *RoleService { return &RoleService{db: db} }

type CreateRoleInput struct {
	RoleKey            string
	DisplayName        string
	Description        string
	Responsibilities   string
	Capabilities       string
	AllowedTaskTypes   []string
	AllowedOperations  []string
	SystemInstructions string
	Enabled            bool
}

type UpdateRoleInput struct {
	DisplayName        *string
	Description        *string
	Responsibilities   *string
	Capabilities       *string
	AllowedTaskTypes   *[]string
	AllowedOperations  *[]string
	SystemInstructions *string
	Enabled            *bool
}

// Create validates and persists a role profile.
func (s *RoleService) Create(ctx context.Context, in CreateRoleInput) (*model.RoleProfile, error) {
	key := strings.ToUpper(strings.TrimSpace(in.RoleKey))
	if key == "" {
		return nil, &TxError{"role_key must not be empty"}
	}
	if strings.TrimSpace(in.DisplayName) == "" {
		return nil, &TxError{"display_name must not be empty"}
	}
	for _, taskType := range in.AllowedTaskTypes {
		if !taskTypes[strings.ToUpper(taskType)] {
			return nil, &TxError{"unknown allowed task type " + taskType}
		}
	}
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.RoleProfile, error) {
		repo := newRoleRepo(tx)
		exists, err := repo.RoleExistsByKey(ctx, key)
		if err != nil {
			return model.RoleProfile{}, err
		}
		if exists {
			return model.RoleProfile{}, &TxError{"role_key already exists"}
		}
		role := model.RoleProfile{
			ID: id.New(), RoleKey: key, DisplayName: in.DisplayName, Description: in.Description,
			Responsibilities: in.Responsibilities, Capabilities: in.Capabilities,
			AllowedTaskTypes: upperAll(in.AllowedTaskTypes), AllowedOperations: normalizeList(in.AllowedOperations),
			SystemInstructions: in.SystemInstructions, Enabled: in.Enabled,
		}
		if err := repo.Create(ctx, &role); err != nil {
			return model.RoleProfile{}, err
		}
		return role, emitEvent(ctx, tx, nil, "ROLE_CREATED", "ROLE", role.ID, jsonMarshal(&role))
	})
}

func (s *RoleService) Get(ctx context.Context, id string) (*model.RoleProfile, error) {
	return newRoleRepo(s.db).Get(ctx, id)
}

func (s *RoleService) GetByKey(ctx context.Context, key string) (*model.RoleProfile, error) {
	return newRoleRepo(s.db).GetByKey(ctx, strings.ToUpper(key))
}

func (s *RoleService) List(ctx context.Context) ([]model.RoleProfile, error) {
	return newRoleRepo(s.db).List(ctx)
}

// Update applies the provided editable fields.
func (s *RoleService) Update(ctx context.Context, id string, in UpdateRoleInput) (*model.RoleProfile, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	updated := *existing
	if in.DisplayName != nil {
		updated.DisplayName = *in.DisplayName
	}
	if in.Description != nil {
		updated.Description = *in.Description
	}
	if in.Responsibilities != nil {
		updated.Responsibilities = *in.Responsibilities
	}
	if in.Capabilities != nil {
		updated.Capabilities = *in.Capabilities
	}
	if in.AllowedTaskTypes != nil {
		for _, taskType := range *in.AllowedTaskTypes {
			if !taskTypes[strings.ToUpper(taskType)] {
				return nil, &TxError{"unknown allowed task type " + taskType}
			}
		}
		updated.AllowedTaskTypes = upperAll(*in.AllowedTaskTypes)
	}
	if in.AllowedOperations != nil {
		updated.AllowedOperations = normalizeList(*in.AllowedOperations)
	}
	if in.SystemInstructions != nil {
		updated.SystemInstructions = *in.SystemInstructions
	}
	if in.Enabled != nil {
		updated.Enabled = *in.Enabled
	}
	if strings.TrimSpace(updated.DisplayName) == "" {
		return nil, &TxError{"display_name must not be empty"}
	}
	if err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newRoleRepo(tx).Update(ctx, &updated)
	}); err != nil {
		return nil, err
	}
	return &updated, nil
}

// AllowsTaskType reports whether a role may work on a task type.
func (s *RoleService) AllowsTaskType(ctx context.Context, roleKey, taskType string) (bool, error) {
	role, err := s.GetByKey(ctx, roleKey)
	if err != nil {
		if err == repository.ErrNotFound {
			return true, nil // unconfigured roles keep the legacy permissive behavior
		}
		return false, err
	}
	if !role.Enabled {
		return false, nil
	}
	if len(role.AllowedTaskTypes) == 0 {
		return true, nil
	}
	for _, allowed := range role.AllowedTaskTypes {
		if strings.EqualFold(allowed, taskType) {
			return true, nil
		}
	}
	return false, nil
}

func upperAll(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(strings.ToUpper(v))
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func normalizeList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}