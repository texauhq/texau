package services

import (
	"context"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type updateMemberRoleTestRepo struct {
	nopRepo

	members []models.WorkspaceMember

	getMembersCalled  bool
	updateCalled      bool
	getWithUserCalled bool

	updateWorkspaceID string
	updateUserID      string
	updateRole        models.WorkspaceRole

	updatedMember *models.WorkspaceMember
}

func (r *updateMemberRoleTestRepo) GetWorkspaceMembers(ctx context.Context, workspaceID string, page, limit int, search string) ([]models.WorkspaceMember, error) {
	r.getMembersCalled = true
	return r.members, nil
}

func (r *updateMemberRoleTestRepo) UpdateWorkspaceMemberRole(ctx context.Context, workspaceID string, userID string, role models.WorkspaceRole) error {
	r.updateCalled = true
	r.updateWorkspaceID = workspaceID
	r.updateUserID = userID
	r.updateRole = role
	if r.updatedMember != nil {
		r.updatedMember.Role = role
	}
	return nil
}

func (r *updateMemberRoleTestRepo) GetWorkspaceMemberWithUser(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error) {
	r.getWithUserCalled = true
	if r.updatedMember != nil {
		return r.updatedMember, nil
	}
	return &models.WorkspaceMember{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Role:        r.updateRole,
	}, nil
}

func TestUpdateMemberRole_RejectsOwnerPromotion(t *testing.T) {
	repo := &updateMemberRoleTestRepo{}
	s := &service{repo: repo}

	member, err := s.UpdateMemberRole(context.Background(), "workspace-1", "member-1", models.WorkspaceRoleOwner, "requester-1")
	if err == nil {
		t.Fatal("expected error when promoting member to OWNER, got nil")
	}
	if member != nil {
		t.Fatal("expected nil member on OWNER promotion rejection")
	}
	if !strings.Contains(err.Error(), "cannot change member role to OWNER") {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.getMembersCalled {
		t.Fatal("GetWorkspaceMembers should not be called when OWNER promotion is rejected")
	}
	if repo.updateCalled {
		t.Fatal("UpdateWorkspaceMemberRole should not be called when OWNER promotion is rejected")
	}
}

func TestUpdateMemberRole_AllowsNonOwnerPromotion(t *testing.T) {
	repo := &updateMemberRoleTestRepo{
		members: []models.WorkspaceMember{
			{
				ID:          "member-1",
				WorkspaceID: "workspace-1",
				UserID:      "target-user-1",
				Role:        models.WorkspaceRoleViewer,
			},
		},
		updatedMember: &models.WorkspaceMember{
			ID:          "member-1",
			WorkspaceID: "workspace-1",
			UserID:      "target-user-1",
			Role:        models.WorkspaceRoleViewer,
		},
	}
	s := &service{repo: repo}

	member, err := s.UpdateMemberRole(context.Background(), "workspace-1", "member-1", models.WorkspaceRoleAdmin, "requester-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if member == nil {
		t.Fatal("expected updated member, got nil")
	}
	if !repo.getMembersCalled {
		t.Fatal("expected GetWorkspaceMembers to be called")
	}
	if !repo.updateCalled {
		t.Fatal("expected UpdateWorkspaceMemberRole to be called")
	}
	if !repo.getWithUserCalled {
		t.Fatal("expected GetWorkspaceMemberWithUser to be called")
	}
	if repo.updateRole != models.WorkspaceRoleAdmin {
		t.Fatalf("expected updated role ADMIN, got %s", repo.updateRole)
	}
	if member.Role != models.WorkspaceRoleAdmin {
		t.Fatalf("expected returned member role ADMIN, got %s", member.Role)
	}
}
