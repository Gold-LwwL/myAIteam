package service

import (
	"context"
	"strings"
	"testing"

	"project-center/internal/database"
)

func newQAServices(t *testing.T) (*database.DB, *ProjectService, *AgentService, *TaskService, *BugService, *TestService, *ReviewService, *ArtifactService) {
	t.Helper()
	db := newTestDB(t)
	return db, NewProjectService(db), NewAgentService(db), NewTaskService(db),
		NewBugService(db), NewTestService(db), NewReviewService(db), NewArtifactService(db, t.TempDir())
}

func TestReviewApprovalFlow(t *testing.T) {
	ctx := context.Background()
	_, proj, agents, tasks, _, _, reviews, _ := newQAServices(t)

	project, err := proj.Create(ctx, CreateProjectInput{Name: "Review"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	devID := registerAgent(t, agents, "DEV-1", "DEV")
	reviewerID := registerAgent(t, agents, "REV-1", "CODE_REVIEW")
	task, err := tasks.Create(ctx, CreateTaskInput{ProjectID: project.ID, Title: "t", TaskType: "DEVELOPMENT"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	// Reviews are only valid for submitted tasks; drive it through the
	// normal assigned -> in_progress -> submitted lifecycle first.
	if _, err := tasks.Assign(ctx, task.ID, devID); err != nil {
		t.Fatalf("assign task: %v", err)
	}
	if _, err := tasks.Start(ctx, task.ID); err != nil {
		t.Fatalf("start task: %v", err)
	}
	if _, err := tasks.Submit(ctx, task.ID, SubmitResultInput{Summary: "done"}); err != nil {
		t.Fatalf("submit task: %v", err)
	}

	// A development agent may not act as the final approver.
	if _, err := reviews.Submit(ctx, SubmitReviewInput{
		ProjectID: project.ID, TaskID: &task.ID, ReviewerAgentID: &devID,
		CommitHash: "abc123", Approved: true,
	}); err == nil {
		t.Fatal("expected dev self-approval to be rejected")
	}

	// A review must reference a concrete git commit.
	if _, err := reviews.Submit(ctx, SubmitReviewInput{
		ProjectID: project.ID, TaskID: &task.ID, ReviewerAgentID: &reviewerID, Approved: true,
	}); err == nil || !strings.Contains(err.Error(), "commit") {
		t.Fatalf("expected missing-commit rejection, got %v", err)
	}

	review, err := reviews.Submit(ctx, SubmitReviewInput{
		ProjectID: project.ID, TaskID: &task.ID, ReviewerAgentID: &reviewerID,
		CommitHash: "abc123", Summary: "looks good", Findings: []string{"minor nit"}, Approved: true,
	})
	if err != nil {
		t.Fatalf("submit review: %v", err)
	}
	if review.Status != "approved" || review.Findings != "minor nit" {
		t.Fatalf("review = %+v", review)
	}

	// Approval moves the task into testing (it does not silently complete it).
	updated, err := tasks.Get(ctx, task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if updated.Status != "testing" {
		t.Fatalf("task status after approval = %q, want testing", updated.Status)
	}
}

func TestFailedReportCreatesBug(t *testing.T) {
	ctx := context.Background()
	_, proj, _, tasks, bugs, tests, _, _ := newQAServices(t)

	project, err := proj.Create(ctx, CreateProjectInput{Name: "QA"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	task, err := tasks.Create(ctx, CreateTaskInput{ProjectID: project.ID, Title: "feature", TaskType: "DEVELOPMENT"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	report, err := tests.SubmitTestReport(ctx, SubmitTestReportInput{
		ProjectID: project.ID, TaskID: &task.ID, TestType: "BLACKBOX",
		Status: "failed", Summary: "crashes on login", Environment: "linux",
		CreateBugOnFailure: true, BugTitle: "login crash",
	})
	if err != nil {
		t.Fatalf("submit failed report: %v", err)
	}
	if report.Status != "failed" {
		t.Fatalf("report status = %q", report.Status)
	}

	list, err := bugs.List(ctx, &project.ID, "")
	if err != nil {
		t.Fatalf("list bugs: %v", err)
	}
	found := false
	for _, b := range list {
		if b.Title == "login crash" && b.TaskID != nil && *b.TaskID == task.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("failure did not create a linked bug: %+v", list)
	}
}

func TestArtifactSaveSanitizesFilename(t *testing.T) {
	ctx := context.Background()
	_, proj, _, _, _, _, _, artifacts := newQAServices(t)

	project, err := proj.Create(ctx, CreateProjectInput{Name: "Art"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	artifact, err := artifacts.Save(ctx, SaveArtifactInput{
		ProjectID: &project.ID, ArtifactType: "SCREENSHOT",
		Filename: "../../evil.png", Data: []byte("png"),
	})
	if err != nil {
		t.Fatalf("save artifact: %v", err)
	}
	if artifact.Filename != "evil.png" {
		t.Fatalf("filename = %q, want sanitized evil.png", artifact.Filename)
	}
	if artifact.ArtifactType != "SCREENSHOT" || artifact.SizeBytes != 3 {
		t.Fatalf("artifact = %+v", artifact)
	}
	if strings.Contains(artifact.StoredPath, "..") {
		t.Fatalf("stored path escapes root: %q", artifact.StoredPath)
	}
}
