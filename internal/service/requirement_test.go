package service

import (
	"context"
	"testing"
)

func TestRequirementCRUD(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	projects := NewProjectService(db)
	requirements := NewRequirementService(db)

	project, err := projects.Create(ctx, CreateProjectInput{Name: "ReqProj"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	req, err := requirements.Create(ctx, CreateRequirementInput{
		ProjectID: project.ID, Title: "user login", Description: "must support login",
		Priority: "high",
	})
	if err != nil {
		t.Fatalf("create requirement: %v", err)
	}
	if req.Status != "draft" || req.Priority != "high" {
		t.Fatalf("requirement = %+v", req)
	}

	list, err := requirements.ListByProject(ctx, project.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list requirements = %v err=%v", list, err)
	}

	updated, err := requirements.Update(ctx, req.ID, UpdateRequirementInput{Status: "open", Priority: "critical"})
	if err != nil {
		t.Fatalf("update requirement: %v", err)
	}
	if updated.Status != "open" || updated.Priority != "critical" {
		t.Fatalf("updated requirement = %+v", updated)
	}

	if _, err := requirements.Update(ctx, req.ID, UpdateRequirementInput{Priority: "nonsense"}); err == nil {
		t.Fatal("expected invalid priority to be rejected")
	}
	if _, err := requirements.Create(ctx, CreateRequirementInput{ProjectID: project.ID, Title: "x", Status: "bogus"}); err == nil {
		t.Fatal("expected invalid status to be rejected")
	}

	if err := requirements.Delete(ctx, req.ID); err != nil {
		t.Fatalf("delete requirement: %v", err)
	}
	if _, err := requirements.Get(ctx, req.ID); err == nil {
		t.Fatal("expected requirement to be gone after delete")
	}
}