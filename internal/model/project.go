// Package model defines the business data structures for Project Center.
package model

import "time"

// Project represents a software development project.
type Project struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Description         string `json:"description"`
	Status              ProjectStatus `json:"status"`
	RepositoryURL       string `json:"repository_url"`
	RepositoryPath      string `json:"repository_path"`
	WorkingDirectory    string `json:"working_directory"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// ProjectStatus is the lifecycle status of a project.
type ProjectStatus string

const (
	ProjectCreated   ProjectStatus = "created"
	ProjectActive    ProjectStatus = "active"
	ProjectPaused    ProjectStatus = "paused"
	ProjectCompleted ProjectStatus = "completed"
	ProjectArchived  ProjectStatus = "archived"
)
