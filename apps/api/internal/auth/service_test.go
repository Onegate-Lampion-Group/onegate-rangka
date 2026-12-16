package auth

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/rangka/api/internal/config"
	"github.com/rangka/api/internal/db"
)

func TestHelpers(t *testing.T) {
	if RoleRank("owner") <= RoleRank("admin") || RoleRank("admin") <= RoleRank("member") || RoleRank("member") <= RoleRank("viewer") {
		t.Fatalf("unexpected role rank ordering")
	}
	if RoleRank("unknown") != 0 {
		t.Fatalf("expected 0 for unknown role")
	}
	if !isValidScale("fibonacci") || !isValidScale("tshirt") || !isValidScale("linear") || isValidScale("invalid") {
		t.Fatalf("unexpected isValidScale result")
	}
	for _, cat := range []string{"todo", "in_progress", "in_review", "done", "canceled"} {
		if !isValidStatusCategory(cat) {
			t.Fatalf("expected valid status category for %q", cat)
		}
	}
	if isValidStatusCategory("other") {
		t.Fatalf("expected invalid status category for other")
	}
	if got := slugify("  QA Testing & Review! "); got != "qa-testing-review" {
		t.Fatalf("expected qa-testing-review, got %q", got)
	}
}

func TestWorkspaceProjectAndStatusManagement(t *testing.T) {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.ConnectPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping auth integration test (postgres unavailable): %v", err)
	}
	defer pool.Close()

	svc := NewService(pool)

	suffix := uuid.NewString()[:8]
	owner, _, err := svc.Register(ctx, fmt.Sprintf("owner-%s@rangka.dev", suffix), "Owner User", "secret1234")
	if err != nil {
		t.Fatalf("Register owner: %v", err)
	}
	adminUser, _, err := svc.Register(ctx, fmt.Sprintf("admin-%s@rangka.dev", suffix), "Admin User", "secret1234")
	if err != nil {
		t.Fatalf("Register admin: %v", err)
	}
	memberUser, _, err := svc.Register(ctx, fmt.Sprintf("member-%s@rangka.dev", suffix), "Member User", "secret1234")
	if err != nil {
		t.Fatalf("Register member: %v", err)
	}

	ws1, err := svc.CreateWorkspace(ctx, owner.ID, "Workspace One", "ws-one-"+suffix)
	if err != nil {
		t.Fatalf("CreateWorkspace 1: %v", err)
	}
	ws2, err := svc.CreateWorkspace(ctx, owner.ID, "Workspace Two", "ws-two-"+suffix)
	if err != nil {
		t.Fatalf("CreateWorkspace 2: %v", err)
	}

	// Add admin & member
	if _, err := svc.AddWorkspaceMember(ctx, ws1.ID, owner.ID, adminUser.Email, "admin"); err != nil {
		t.Fatalf("AddWorkspaceMember admin: %v", err)
	}
	if _, err := svc.AddWorkspaceMember(ctx, ws1.ID, owner.ID, memberUser.Email, "member"); err != nil {
		t.Fatalf("AddWorkspaceMember member: %v", err)
	}

	// Member cannot update workspace
	if _, err := svc.UpdateWorkspace(ctx, ws1.ID, memberUser.ID, "Hacked", "", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for member UpdateWorkspace, got %v", err)
	}

	// Admin cannot update workspace to duplicate slug
	if _, err := svc.UpdateWorkspace(ctx, ws1.ID, adminUser.ID, "", ws2.Slug, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate slug, got %v", err)
	}

	// Admin can update workspace name & slug
	updatedWs, err := svc.UpdateWorkspace(ctx, ws1.ID, adminUser.ID, "Workspace One Updated", "ws-one-upd-"+suffix, nil)
	if err != nil {
		t.Fatalf("UpdateWorkspace by admin: %v", err)
	}
	if updatedWs.Name != "Workspace One Updated" {
		t.Fatalf("unexpected workspace name: %s", updatedWs.Name)
	}

	// Last owner protection: cannot demote or remove last owner
	if _, err := svc.UpdateWorkspaceMember(ctx, ws1.ID, owner.ID, owner.ID, "admin"); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("expected ErrLastOwner on demote, got %v", err)
	}
	if err := svc.RemoveWorkspaceMember(ctx, ws1.ID, owner.ID, owner.ID); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("expected ErrLastOwner on remove, got %v", err)
	}

	// Admin cannot remove owner
	if err := svc.RemoveWorkspaceMember(ctx, ws1.ID, adminUser.ID, owner.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when admin removes owner, got %v", err)
	}

	// Admin can update member role to viewer, and member can leave workspace
	if m, err := svc.UpdateWorkspaceMember(ctx, ws1.ID, adminUser.ID, memberUser.ID, "viewer"); err != nil || m.Role != "viewer" {
		t.Fatalf("expected viewer role update, got %v, err=%v", m, err)
	}
	if err := svc.RemoveWorkspaceMember(ctx, ws1.ID, memberUser.ID, memberUser.ID); err != nil {
		t.Fatalf("member self-leave failed: %v", err)
	}

	// Project CRUD
	proj, err := svc.CreateProject(ctx, ws1.ID, adminUser.ID, "P"+suffix[:4], "Project Alpha", "fibonacci")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := svc.UpdateProject(ctx, proj.ID, adminUser.ID, "Project Beta", "invalid"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid scale, got %v", err)
	}
	updProj, err := svc.UpdateProject(ctx, proj.ID, adminUser.ID, "Project Beta", "tshirt")
	if err != nil || updProj.Name != "Project Beta" || updProj.StoryPointScale != "tshirt" {
		t.Fatalf("UpdateProject failed: %+v, err=%v", updProj, err)
	}

	// Project Statuses: create, update, reorder, delete with task check
	qaStatus, err := svc.CreateProjectStatus(ctx, proj.ID, adminUser.ID, "QA Review", "", "in_review", "#ec4899", nil)
	if err != nil {
		t.Fatalf("CreateProjectStatus: %v", err)
	}
	if qaStatus.Slug != "qa-review" {
		t.Fatalf("expected slug qa-review, got %s", qaStatus.Slug)
	}
	if _, err := svc.CreateProjectStatus(ctx, proj.ID, adminUser.ID, "QA Review", "", "in_review", "#ec4899", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate status slug, got %v", err)
	}

	newName := "QA Ready"
	updStatus, err := svc.UpdateProjectStatus(ctx, proj.ID, qaStatus.ID, adminUser.ID, &newName, nil, nil, nil)
	if err != nil || updStatus.Name != "QA Ready" {
		t.Fatalf("UpdateProjectStatus failed: %+v, err=%v", updStatus, err)
	}

	statuses, err := svc.ListProjectStatuses(ctx, proj.ID, adminUser.ID)
	if err != nil || len(statuses) < 2 {
		t.Fatalf("ListProjectStatuses failed: %v", err)
	}
	// Reverse order
	revIDs := make([]uuid.UUID, len(statuses))
	for i := range statuses {
		revIDs[i] = statuses[len(statuses)-1-i].ID
	}
	reordered, err := svc.ReorderProjectStatuses(ctx, proj.ID, adminUser.ID, revIDs)
	if err != nil {
		t.Fatalf("ReorderProjectStatuses failed: %v", err)
	}
	if reordered[0].ID != revIDs[0] || reordered[0].Position != 0 {
		t.Fatalf("unexpected reorder result: %+v", reordered[0])
	}

	// Insert an active task on qaStatus to verify ErrStatusHasTask
	if _, err := pool.Exec(ctx, `
		INSERT INTO tasks (project_id, code, title, status_id, reporter_id)
		VALUES ($1, $2, 'Blocking Task', $3, $4)
	`, proj.ID, updProj.Key+"-1", qaStatus.ID, adminUser.ID); err != nil {
		t.Fatalf("insert test task: %v", err)
	}
	if err := svc.DeleteProjectStatus(ctx, proj.ID, qaStatus.ID, adminUser.ID); !errors.Is(err, ErrStatusHasTask) {
		t.Fatalf("expected ErrStatusHasTask, got %v", err)
	}

	// Delete project
	if err := svc.DeleteProject(ctx, proj.ID, adminUser.ID); err != nil {
		t.Fatalf("DeleteProject failed: %v", err)
	}

	// Ownership transfer & workspace delete
	if _, err := svc.UpdateWorkspaceMember(ctx, ws1.ID, owner.ID, adminUser.ID, "owner"); err != nil {
		t.Fatalf("transfer ownership failed: %v", err)
	}
	// Old owner (now admin) cannot delete workspace
	if err := svc.DeleteWorkspace(ctx, ws1.ID, owner.ID, updatedWs.Slug); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for old owner DeleteWorkspace, got %v", err)
	}
	// New owner with wrong slug gets ErrConfirmMismatch
	if err := svc.DeleteWorkspace(ctx, ws1.ID, adminUser.ID, "wrong-slug"); !errors.Is(err, ErrConfirmMismatch) {
		t.Fatalf("expected ErrConfirmMismatch, got %v", err)
	}
	// New owner with right slug succeeds
	if err := svc.DeleteWorkspace(ctx, ws1.ID, adminUser.ID, updatedWs.Slug); err != nil {
		t.Fatalf("DeleteWorkspace by new owner failed: %v", err)
	}
}
