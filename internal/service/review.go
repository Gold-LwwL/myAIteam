package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// ReviewService manages code reviews. A review must reference a concrete Git
// commit and a development agent cannot act as the final approver.
type ReviewService struct {
	db *database.DB
}

func NewReviewService(db *database.DB) *ReviewService { return &ReviewService{db: db} }

type SubmitReviewInput struct {
	ProjectID       string
	TaskID          *string
	ReviewerAgentID *string
	CommitHash      string
	Status          string
	Summary         string
	Findings        []string
	Approved        bool
}

// Submit records a review result and advances the related task.
func (s *ReviewService) Submit(ctx context.Context, in SubmitReviewInput) (*model.Review, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Review, error) {
		if _, err := newProjectRepo(tx).Get(ctx, in.ProjectID); err != nil {
			return model.Review{}, err
		}
		if strings.TrimSpace(in.CommitHash) == "" {
			return model.Review{}, &TxError{"review must be linked to a git commit"}
		}

		status := strings.ToLower(in.Status)
		switch status {
		case "":
			if in.Approved {
				status = "approved"
			} else {
				status = "rejected"
			}
		case "pending", "in_progress", "approved", "rejected":
		default:
			return model.Review{}, &TxError{"unknown review status"}
		}

		if in.TaskID == nil || *in.TaskID == "" {
			return model.Review{}, &TxError{"review must reference a task"}
		}
		task, err := newTaskRepo(tx).Get(ctx, *in.TaskID)
		if err != nil {
			return model.Review{}, err
		}
		if task.ProjectID != in.ProjectID {
			return model.Review{}, &TxError{"task does not belong to the project"}
		}
		if task.Status != model.TaskSubmitted {
			return model.Review{}, &TxError{"review can only be submitted for a submitted task"}
		}
		if in.ReviewerAgentID == nil || *in.ReviewerAgentID == "" {
			return model.Review{}, &TxError{"reviewer_agent_id is required"}
		}
		reviewer, err := newAgentRepo(tx).Get(ctx, *in.ReviewerAgentID)
		if err != nil {
			return model.Review{}, err
		}
		if task.AssignedAgentID != nil && *task.AssignedAgentID == reviewer.ID {
			return model.Review{}, &TxError{"an agent cannot review the task it executed"}
		}
		if reviewer.Role == "DEV" && (status == "approved" || in.Approved) {
			return model.Review{}, &TxError{"development agents cannot approve their own work"}
		}

		rev := model.Review{
			ID:              id.New(),
			ProjectID:       in.ProjectID,
			TaskID:          in.TaskID,
			ReviewerAgentID: in.ReviewerAgentID,
			Status:          status,
			CommitHash:      in.CommitHash,
			Summary:         in.Summary,
			Findings:        strings.Join(in.Findings, "\n"),
		}
		if err := newReviewRepo(tx).Create(ctx, &rev); err != nil {
			return model.Review{}, err
		}

		meta := eventMeta{
			TaskID: &task.ID, AgentID: &reviewer.ID, ActorType: "agent", ActorID: &reviewer.ID,
		}
		if err := emitEventMeta(ctx, tx, &in.ProjectID, "REVIEW_CREATED", "REVIEW", rev.ID,
			jsonMarshal(map[string]any{"commit_hash": rev.CommitHash, "status": rev.Status}), meta); err != nil {
			return model.Review{}, err
		}

		eventType := ""
		switch status {
		case "approved":
			if err := newTaskRepo(tx).SetStatus(ctx, task.ID, model.TaskTesting); err != nil {
				return model.Review{}, err
			}
			eventType = "REVIEW_APPROVED"
		case "rejected":
			if err := newTaskRepo(tx).SetStatus(ctx, task.ID, model.TaskInProgress); err != nil {
				return model.Review{}, err
			}
			eventType = "REVIEW_REJECTED"
		}
		if eventType == "" {
			return rev, nil
		}
		return rev, emitEventMeta(ctx, tx, &in.ProjectID, eventType, "REVIEW", rev.ID,
			jsonMarshal(map[string]any{"commit_hash": rev.CommitHash, "status": rev.Status, "findings": rev.Findings}), meta)
	})
}

func (s *ReviewService) Get(ctx context.Context, id string) (*model.Review, error) {
	return newReviewRepo(s.db).Get(ctx, id)
}

func (s *ReviewService) ListByTask(ctx context.Context, taskID string) ([]model.Review, error) {
	return newReviewRepo(s.db).ListByTask(ctx, taskID)
}

func (s *ReviewService) ListByProject(ctx context.Context, projectID string) ([]model.Review, error) {
	return newReviewRepo(s.db).ListByProject(ctx, projectID)
}
