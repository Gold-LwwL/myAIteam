package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// RequirementService manages project requirements.
type RequirementService struct {
	db *database.DB
}

func NewRequirementService(db *database.DB) *RequirementService { return &RequirementService{db: db} }

var requirementStatuses = map[string]bool{
	"draft": true, "open": true, "in_progress": true, "done": true, "cancelled": true,
}

type CreateRequirementInput struct {
	ProjectID   string
	Title       string
	Description string
	Priority    string
	Status      string
}

type UpdateRequirementInput struct {
	Title       string
	Description string
	Status      string
	Priority    string
}

// Create creates a requirement for a project.
func (s *RequirementService) Create(ctx context.Context, in CreateRequirementInput) (*model.Requirement, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Requirement, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.Requirement{}, err
		}
		if strings.TrimSpace(in.Title) == "" {
			return model.Requirement{}, &TxError{"requirement title must not be empty"}
		}
		priority := strings.ToLower(in.Priority)
		if priority == "" {
			priority = "normal"
		}
		if !taskPriorities[priority] {
			return model.Requirement{}, &TxError{"unknown requirement priority"}
		}
		status := strings.ToLower(in.Status)
		if status == "" {
			status = "draft"
		}
		if !requirementStatuses[status] {
			return model.Requirement{}, &TxError{"unknown requirement status"}
		}
		req := model.Requirement{
			ID:          id.New(),
			ProjectID:   in.ProjectID,
			Title:       in.Title,
			Description: in.Description,
			Status:      status,
			Priority:    priority,
		}
		if err := newRequirementRepo(tx).Create(ctx, &req); err != nil {
			return model.Requirement{}, err
		}
		return req, emitEvent(ctx, tx, &in.ProjectID, "REQUIREMENT_CREATED", "REQUIREMENT", req.ID,
			jsonMarshal(req))
	})
}

func (s *RequirementService) Get(ctx context.Context, id string) (*model.Requirement, error) {
	return newRequirementRepo(s.db).Get(ctx, id)
}

func (s *RequirementService) ListByProject(ctx context.Context, projectID string) ([]model.Requirement, error) {
	return newRequirementRepo(s.db).ListByProject(ctx, projectID)
}

// Update applies non-empty fields.
func (s *RequirementService) Update(ctx context.Context, id string, in UpdateRequirementInput) (*model.Requirement, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	updated := *existing
	if in.Title != "" {
		updated.Title = in.Title
	}
	if in.Description != "" {
		updated.Description = in.Description
	}
	if in.Status != "" {
		if !requirementStatuses[strings.ToLower(in.Status)] {
			return nil, &TxError{"unknown requirement status"}
		}
		updated.Status = strings.ToLower(in.Status)
	}
	if in.Priority != "" {
		if !taskPriorities[strings.ToLower(in.Priority)] {
			return nil, &TxError{"unknown requirement priority"}
		}
		updated.Priority = strings.ToLower(in.Priority)
	}
	if err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newRequirementRepo(tx).Update(ctx, &updated)
	}); err != nil {
		return nil, err
	}
	return &updated, nil
}

// Delete removes a requirement.
func (s *RequirementService) Delete(ctx context.Context, id string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newRequirementRepo(tx).Delete(ctx, id)
	})
}