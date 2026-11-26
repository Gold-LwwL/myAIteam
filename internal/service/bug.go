package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// BugService manages bug reports and their lifecycle.
type BugService struct {
	db *database.DB
}

func NewBugService(db *database.DB) *BugService { return &BugService{db: db} }

var bugSeverities = map[string]bool{"blocker": true, "critical": true, "major": true, "minor": true, "trivial": true}

var bugTransitions = map[model.BugStatus][]model.BugStatus{
	model.BugOpen:       {model.BugAssigned, model.BugClosed},
	model.BugAssigned:   {model.BugInProgress, model.BugFixed, model.BugReopened},
	model.BugInProgress: {model.BugFixed, model.BugReopened},
	model.BugFixed:      {model.BugRetesting, model.BugVerified, model.BugReopened},
	model.BugRetesting:  {model.BugVerified, model.BugReopened, model.BugClosed},
	model.BugVerified:   {model.BugClosed, model.BugReopened},
	model.BugReopened:   {model.BugAssigned, model.BugInProgress},
	model.BugClosed:     {model.BugReopened},
}

func canBugTransition(from, to model.BugStatus) bool {
	for _, s := range bugTransitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

type CreateBugInput struct {
	ProjectID         string
	TaskID            *string
	Title             string
	Description       string
	Severity          string
	Priority          string
	ReporterAgentID   *string
	AssignedAgentID   *string
	ReproductionSteps string
	ExpectedResult    string
	ActualResult      string
	Environment       string
}

// Create creates a bug report.
func (s *BugService) Create(ctx context.Context, in CreateBugInput) (*model.Bug, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Bug, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.Bug{}, err
		}
		if strings.TrimSpace(in.Title) == "" {
			return model.Bug{}, &TxError{"bug title must not be empty"}
		}
		severity := strings.ToLower(in.Severity)
		if !bugSeverities[severity] {
			return model.Bug{}, &TxError{"unknown bug severity"}
		}
		priority := strings.ToLower(in.Priority)
		if priority == "" {
			priority = "normal"
		}
		if !taskPriorities[priority] {
			return model.Bug{}, &TxError{"unknown bug priority"}
		}
		status := model.BugOpen
		if in.AssignedAgentID != nil && *in.AssignedAgentID != "" {
			if _, err := newAgentRepo(tx).Get(ctx, *in.AssignedAgentID); err != nil {
				return model.Bug{}, err
			}
			status = model.BugAssigned
		}
		bug := model.Bug{
			ID:                id.New(),
			ProjectID:         in.ProjectID,
			TaskID:            in.TaskID,
			Title:             in.Title,
			Description:       in.Description,
			Severity:          severity,
			Priority:          priority,
			Status:            string(status),
			ReporterAgentID:   in.ReporterAgentID,
			AssignedAgentID:   in.AssignedAgentID,
			ReproductionSteps: in.ReproductionSteps,
			ExpectedResult:    in.ExpectedResult,
			ActualResult:      in.ActualResult,
			Environment:       in.Environment,
		}
		if err := newBugRepo(tx).Create(ctx, &bug); err != nil {
			return model.Bug{}, err
		}
		return bug, emitEvent(ctx, tx, &in.ProjectID, "BUG_CREATED", "BUG", bug.ID, jsonMarshal(&bug))
	})
}

func (s *BugService) Get(ctx context.Context, id string) (*model.Bug, error) {
	return newBugRepo(s.db).Get(ctx, id)
}

// List returns bugs filtered by project and status.
func (s *BugService) List(ctx context.Context, projectID *string, status string) ([]model.Bug, error) {
	return newBugRepo(s.db).List(ctx, projectID, status)
}

// UpdateBugInput carries optional bug fields to update.
type UpdateBugInput struct {
	Title             *string
	Description       *string
	Severity          *string
	Priority          *string
	TaskID            *string
	ReproductionSteps *string
	ExpectedResult    *string
	ActualResult      *string
	Environment       *string
}

// Update applies non-nil bug fields.
func (s *BugService) Update(ctx context.Context, id string, in UpdateBugInput) (*model.Bug, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Bug, error) {
		bug, err := newBugRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Bug{}, err
		}
		if in.Title != nil {
			bug.Title = *in.Title
		}
		if in.Description != nil {
			bug.Description = *in.Description
		}
		if in.Severity != nil {
			bug.Severity = strings.ToLower(*in.Severity)
			if !bugSeverities[bug.Severity] {
				return model.Bug{}, &TxError{"unknown bug severity"}
			}
		}
		if in.Priority != nil {
			bug.Priority = strings.ToLower(*in.Priority)
			if !taskPriorities[bug.Priority] {
				return model.Bug{}, &TxError{"unknown bug priority"}
			}
		}
		if in.TaskID != nil {
			bug.TaskID = in.TaskID
		}
		if in.ReproductionSteps != nil {
			bug.ReproductionSteps = *in.ReproductionSteps
		}
		if in.ExpectedResult != nil {
			bug.ExpectedResult = *in.ExpectedResult
		}
		if in.ActualResult != nil {
			bug.ActualResult = *in.ActualResult
		}
		if in.Environment != nil {
			bug.Environment = *in.Environment
		}
		if err := newBugRepo(tx).Update(ctx, bug); err != nil {
			return model.Bug{}, err
		}
		return *bug, nil
	})
}

// Assign assigns a bug to an agent.
func (s *BugService) Assign(ctx context.Context, id, agentID string) (*model.Bug, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Bug, error) {
		bug, err := newBugRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Bug{}, err
		}
		if _, err := newAgentRepo(tx).Get(ctx, agentID); err != nil {
			return model.Bug{}, err
		}
		if bug.Status != string(model.BugOpen) && bug.Status != string(model.BugReopened) {
			return model.Bug{}, &TxError{"bug can only be assigned when open or reopened"}
		}
		if err := newBugRepo(tx).Assign(ctx, id, agentID); err != nil {
			return model.Bug{}, err
		}
		bug.Status = string(model.BugAssigned)
		bug.AssignedAgentID = &agentID
		return *bug, emitEvent(ctx, tx, &bug.ProjectID, "BUG_ASSIGNED", "BUG", id,
			jsonMarshal(map[string]string{"agent_id": agentID}))
	})
}

// Fix marks a bug as fixed.
func (s *BugService) Fix(ctx context.Context, id string) (*model.Bug, error) {
	return s.setStatus(ctx, id, model.BugFixed, "BUG_FIXED")
}

// Verify verifies a fixed bug.
func (s *BugService) Verify(ctx context.Context, id string) (*model.Bug, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Bug, error) {
		bug, err := newBugRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Bug{}, err
		}
		if !canBugTransition(model.BugStatus(bug.Status), model.BugVerified) {
			return model.Bug{}, &TxError{"cannot verify bug from status " + bug.Status}
		}
		if err := newBugRepo(tx).SetResolved(ctx, id, model.BugVerified); err != nil {
			return model.Bug{}, err
		}
		bug.Status = string(model.BugVerified)
		return *bug, emitEvent(ctx, tx, &bug.ProjectID, "BUG_VERIFIED", "BUG", id, "")
	})
}

// Reopen reopens a bug (for example when retest fails).
func (s *BugService) Reopen(ctx context.Context, id string) (*model.Bug, error) {
	return s.setStatus(ctx, id, model.BugReopened, "BUG_REOPENED")
}

// Retest marks a fixed bug as being retested.
func (s *BugService) Retest(ctx context.Context, id string) (*model.Bug, error) {
	return s.setStatus(ctx, id, model.BugRetesting, "BUG_RETESTING")
}

func (s *BugService) setStatus(ctx context.Context, id string, to model.BugStatus, eventType string) (*model.Bug, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Bug, error) {
		bug, err := newBugRepo(tx).Get(ctx, id)
		if err != nil {
			return model.Bug{}, err
		}
		if !canBugTransition(model.BugStatus(bug.Status), to) {
			return model.Bug{}, &TxError{"cannot transition bug from " + bug.Status + " to " + string(to)}
		}
		if err := newBugRepo(tx).SetStatus(ctx, id, to); err != nil {
			return model.Bug{}, err
		}
		bug.Status = string(to)
		return *bug, emitEvent(ctx, tx, &bug.ProjectID, eventType, "BUG", id, "")
	})
}
