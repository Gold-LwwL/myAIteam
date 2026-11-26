// Package model defines the business data structures for Project Center.
package model

import "time"

// Project represents a software development project.
type Project struct {
	ID                  string
	Name                string
	Description         string
	Status              ProjectStatus
	RepositoryURL       string
	RepositoryPath      string
	WorkingDirectory    string
	CreatedAt           time.Time
	UpdatedAt           time.Time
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
