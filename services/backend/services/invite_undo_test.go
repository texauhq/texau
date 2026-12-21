package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"gorm.io/gorm"
)

const testInviteID = "44444444-4444-4444-8444-444444444444"

type inviteLookupRepo struct {
	nopRepo
	invite   *models.WorkspaceInvite
	restored []string
}

func (r *inviteLookupRepo) GetWorkspaceInviteByIDIncludingDeleted(ctx context.Context, id string) (*models.WorkspaceInvite, error) {
	if r.invite == nil || r.invite.ID != id {
		return nil, nil
	}
	return r.invite, nil
}

func (r *inviteLookupRepo) GetWorkspaceMemberCount(ctx context.Context, workspaceID string) (int, error) {
	return 3, nil
}

func (r *inviteLookupRepo) RestoreDeclinedWorkspaceInvite(ctx context.Context, id string) error {
	r.restored = append(r.restored, id)
	return nil
}

func newInviteTestService(repo *inviteLookupRepo) *service {
	return &service{
		repo:        repo,
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		redisClient: &memRedisDel{memRedisClient{data: map[string]string{}}},
	}
}

// memRedisDel is memRedisClient with a working Del, so single-use tokens can be tested.
type memRedisDel struct{ memRedisClient }

func (r *memRedisDel) Del(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(r.data, k)
	}
	return nil
}

func isNotFound(err error) bool {
	var de *backendErrors.DomainError
	return errors.As(err, &de) && de.StatusCode == 404
}

func TestLookupInvite_Statuses(t *testing.T) {
	now := time.Now()
	base := func() *models.WorkspaceInvite {
		return &models.WorkspaceInvite{
			ID: testInviteID, WorkspaceID: "ws-1", Role: models.WorkspaceRoleAdmin,
			ExpiresAt: now.Add(time.Hour),
			Workspace: &models.Workspace{Name: "Acme"},
			Inviter:   &models.User{FirstName: "Ann", LastName: "Lee"},
		}
	}
	accepted, declined, expired := base(), base(), base()
	accepted.AcceptedAt = &now
	declined.DeletedAt = gorm.DeletedAt{Time: now, Valid: true}
	expired.ExpiresAt = now.Add(-time.Hour)

	for want, inv := range map[string]*models.WorkspaceInvite{"pending": base(), "accepted": accepted, "declined": declined, "expired": expired} {
		got, err := newInviteTestService(&inviteLookupRepo{invite: inv}).LookupInvite(context.Background(), testInviteID)
		if err != nil {
			t.Fatalf("%s: %v", want, err)
		}
		if got.Status != want || got.Role != "admin" || got.Inviter != "Ann Lee" || got.WorkspaceName != "Acme" || got.MemberCount != 3 || got.Token != testInviteID {
			t.Fatalf("%s: unexpected %+v", want, got)
		}
	}
}

func TestLookupInvite_InviterWithoutNameHidesEmail(t *testing.T) {
	inv := &models.WorkspaceInvite{
		ID: testInviteID, WorkspaceID: "ws-1", ExpiresAt: time.Now().Add(time.Hour),
		Workspace: &models.Workspace{Name: "Acme"},
		Inviter:   &models.User{Email: "ann@acme.test"},
	}
	got, err := newInviteTestService(&inviteLookupRepo{invite: inv}).LookupInvite(context.Background(), testInviteID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Inviter != "A teammate" || got.WorkspaceID != "ws-1" {
		t.Fatalf("unexpected %+v", got)
	}
}

func TestLookupInvite_NotFound(t *testing.T) {
	deletedWS := &models.WorkspaceInvite{ID: testInviteID, Workspace: &models.Workspace{DeletedAt: new(time.Time)}}
	for name, tc := range map[string]struct {
		repo  *inviteLookupRepo
		token string
	}{
		"not a uuid":        {&inviteLookupRepo{}, "missing"},
		"unknown":           {&inviteLookupRepo{}, testInviteID},
		"workspace deleted": {&inviteLookupRepo{invite: deletedWS}, testInviteID},
	} {
		if _, err := newInviteTestService(tc.repo).LookupInvite(context.Background(), tc.token); !isNotFound(err) {
			t.Fatalf("%s: want 404, got %v", name, err)
		}
	}
}

func TestInviteDeclineUndo_TokenRules(t *testing.T) {
	repo := &inviteLookupRepo{}
	s := newInviteTestService(repo)
	ctx := context.Background()

	token, err := s.IssueInviteDeclineUndoToken(ctx, "user-1", testInviteID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UndoInviteDecline(ctx, "user-2", token); !isNotFound(err) {
		t.Fatalf("other user must not use the token: %v", err)
	}
	if _, err := s.consumeUndoToken(ctx, undoKindMarkAllRead, "user-1", token); !isNotFound(err) {
		t.Fatalf("token must not work for another kind of undo: %v", err)
	}
	if err := s.UndoInviteDecline(ctx, "user-1", token); err != nil {
		t.Fatal(err)
	}
	if len(repo.restored) != 1 || repo.restored[0] != testInviteID {
		t.Fatalf("restored: %v", repo.restored)
	}
	if err := s.UndoInviteDecline(ctx, "user-1", token); !isNotFound(err) {
		t.Fatalf("token must be single-use: %v", err)
	}
}
