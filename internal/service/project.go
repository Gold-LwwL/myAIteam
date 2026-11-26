package service

import (
	"context"
	"strings"

	"project-center/internal/database"
	"project-center/internal/id"
	"project-center/internal/model"
	"project-center/internal/repository"
)

// ProjectService manages projects, project members and their lifecycle status.
type ProjectService struct {
	db *database.DB
}

func NewProjectService(db *database.DB) *ProjectService { return &ProjectService{db: db} }

type CreateProjectInput struct {
	Name                string
	Description         string
	RepositoryURL       string
	RepositoryPath      string
	WorkingDirectory    string
}

type UpdateProjectInput struct {
	Description         string
	RepositoryURL       string
	RepositoryPath      string
	WorkingDirectory    string
}

// Create creates a project with an active status.
func (s *ProjectService) Create(ctx context.Context, in CreateProjectInput) (*model.Project, error) {
	return runTxValue(ctx, s.db, func(ctx context.Context, tx repository.DBTX) (model.Project, error) {
		if strings.TrimSpace(in.Name) == "" {
			return model.Project{}, &TxError{"project name must not be empty"}
		}
		project := model.Project{
			ID:            id.New(),
			Name:          in.Name,
			Description:   in.Description,
			Status:        model.ProjectActive,
			RepositoryURL: in.RepositoryURL,
			RepositoryPath: in.RepositoryPath,
			WorkingDirectory: in.WorkingDirectory,
		}
		if err := newProjectRepo(tx).Create(ctx, &project); err != nil {
			return model.Project{}, err
		}
		return project, emitEvent(ctx, tx, &project.ID, "PROJECT_CREATED", "PROJECT", project.ID, projectJSON(&project))
	})
}

// Get returns a project by id.
func (s *ProjectService) Get(ctx context.Context, id string) (*model.Project, error) {
	return newProjectRepo(s.db).Get(ctx, id)
}

// List returns all projects.
func (s *ProjectService) List(ctx context.Context) ([]model.Project, error) {
	return newProjectRepo(s.db).List(ctx)
}

// Update applies the provided non-empty fields.
func (s *ProjectService) Update(ctx context.Context, id string, in UpdateProjectInput) (*model.Project, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	updated := *existing
	if in.Description != "" {
		updated.Description = in.Description
	}
	if in.RepositoryURL != "" {
		updated.RepositoryURL = in.RepositoryURL
	}
	if in.RepositoryPath != "" {
		updated.RepositoryPath = in.RepositoryPath
	}
	if in.WorkingDirectory != "" {
		updated.WorkingDirectory = in.WorkingDirectory
	}
	if err := runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newProjectRepo(tx).Update(ctx, &updated)
	}); err != nil {
		return nil, err
	}
	return &updated, nil
}

// Delete removes a project and its events.
func (s *ProjectService) Delete(ctx context.Context, id string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		return newProjectRepo(tx).Delete(ctx, id)
	})
}

// Pause pauses a project.
func (s *ProjectService) Pause(ctx context.Context, id string) error {
	return s.SetStatus(ctx, id, model.ProjectPaused)
}

// Resume resumes a paused project.
func (s *ProjectService) Resume(ctx context.Context, id string) error {
	return s.SetStatus(ctx, id, model.ProjectActive)
}

func (s *ProjectService) SetStatus(ctx context.Context, id string, status model.ProjectStatus) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		if err := newProjectRepo(tx).SetStatus(ctx, id, status); err != nil {
			return err
		}
		eventType := "PROJECT_UPDATED"
		if status == model.ProjectCompleted {
			eventType = "PROJECT_COMPLETED"
		}
		return emitEvent(ctx, tx, &id, eventType, "PROJECT", id,
			jsonMarshal(map[string]string{"status": string(status)}))
	})
}

// AddAgent links an agent to a project.
func (s *ProjectService) AddAgent(ctx context.Context, projectID, agentID string) error {
	if _, err := s.Get(ctx, projectID); err != nil {
		return err
	}
	return runTx(ctx, s.db, func(ctx context.Context, tx repository.DBTX) error {
		if _, err := newAgentRepo(tx).Get(ctx, agentID); err != nil {
			return err
		}
		if err := newProjectAgentRepo(tx).Add(ctx, projectID, agentID); err != nil {
			return &TxError{"agent already linked to project"}
		}
		return nil
	})
}

// ListAgents returns the agents linked to a project.
func (s *ProjectService) ListAgents(ctx context.Context, projectID string) ([]repository.ProjectAgent, error) {
	return newProjectAgentRepo(s.db).ListByProject(ctx, projectID)
}

func newProjectAgentRepo(tx repository.DBTX) *repository.ProjectAgentRepo { return repository.NewProjectAgentRepo(tx) }

func projectJSON(project *model.Project) string { return jsonMarshal(project) }

// ProjectSummary is the aggregated status view for a project.
type ProjectSummary struct {
	Project *model.Project `json:"project"`
	Agents  int            `json:"agents"`
	Tasks   int            `json:"tasks"`
	Bugs    int            `json:"bugs"`
	Events  int            `json:"events"`
}

// Status returns the project plus summary counts.
func (s *ProjectService) Status(ctx context.Context, id string) (*ProjectSummary, error) {
	project, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	agents, err := newProjectAgentRepo(s.db).ListByProject(ctx, id)
	if err != nil {
		return nil, err
	}
	tasks, err := newTaskRepo(s.db).ListByProject(ctx, id)
	if err != nil {
		return nil, err
	}
	bugs, err := newBugRepo(s.db).ListByProject(ctx, id)
	if err != nil {
		return nil, err
	}
	events, err := newEventRepo(s.db).List(ctx, &id, "")
	if err != nil {
		return nil, err
	}
	return &ProjectSummary{Project: project, Agents: len(agents), Tasks: len(tasks), Bugs: len(bugs), Events: len(events)}, nil
}
