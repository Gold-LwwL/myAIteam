package model

import "time"

// Artifact is a stored file attached to a task, test report or bug.
type Artifact struct {
	ID             string `json:"id"`
	ProjectID      *string `json:"project_id"`
	TestReportID   *string `json:"test_report_id"`
	BugID          *string `json:"bug_id"`
	TaskID         *string `json:"task_id"`
	ArtifactType   string `json:"artifact_type"`
	Filename       string `json:"filename"`
	StoredPath     string `json:"stored_path"`
	SizeBytes      int64  `json:"size_bytes"`
	ContentType    string `json:"content_type"`
	CreatedAt      time.Time `json:"created_at"`
}
