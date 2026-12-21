package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type joinWorkspaceLockRepo struct {
	nopRepo

	callOrder []string

	withTransactionCalled bool
	onboardingLocked      bool
	createMemberCalled    bool
}

type joinWorkspaceTransactionKey struct{}

func (r *joinWorkspaceLockRepo) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	r.withTransactionCalled = true
	return fn(context.WithValue(ctx, joinWorkspaceTransactionKey{}, true))
}

func (r *joinWorkspaceLockRepo) WithTableLock(ctx context.Context, key string, _, _ time.Duration, _ data.TableLockSlot, fn func(context.Context) error) error {
	if key != "workspace-onboarding:user-1" {
		return errors.New("expected a lock keyed by the joining user")
	}
	r.onboardingLocked = true
	defer func() { r.onboardingLocked = false }()
	return fn(ctx)
}

// The caller qualifies for self-join until a concurrent membership is observed.
func (r *joinWorkspaceLockRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	return &models.User{ID: id, Email: "member@acme-corp.com"}, nil
}

func (r *joinWorkspaceLockRepo) GetAllWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	if !r.onboardingLocked || ctx.Value(joinWorkspaceTransactionKey{}) != true {
		return nil, errors.New("expected membership lookup inside the locked transaction")
	}
	return nil, nil
}

func (r *joinWorkspaceLockRepo) GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]interface{}, error) {
	return []interface{}{models.Workspace{ID: "ws-1", OrgID: orgID, UserID: "colleague"}}, nil
}

func (r *joinWorkspaceLockRepo) GetSubscriptionsByWorkspaceIDs(ctx context.Context, ids []string) (map[string]*models.Subscription, error) {
	planID := "plan-1"
	return map[string]*models.Subscription{"ws-1": {WorkspaceId: "ws-1", PlanId: &planID}}, nil
}

func (r *joinWorkspaceLockRepo) GetPlanWorkspaceEntitlementsByPlanIDs(ctx context.Context, planIDs []string) (map[string]*models.PlanWorkspaceEntitlement, error) {
	return map[string]*models.PlanWorkspaceEntitlement{"plan-1": {PlanID: "plan-1"}}, nil
}

func (r *joinWorkspaceLockRepo) GetOrganizationBySlug(ctx context.Context, slug string) (*models.Organization, error) {
	return &models.Organization{ID: "org-1", Slug: slug}, nil
}

func (r *joinWorkspaceLockRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	r.callOrder = append(r.callOrder, "entitlement_lock")
	return &models.WorkspaceEntitlement{
		WorkspaceID: workspaceID,
	}, nil
}

func (r *joinWorkspaceLockRepo) GetWorkspaceMember(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error) {
	r.callOrder = append(r.callOrder, "membership_check")
	// Simulate a concurrent request that already inserted this member while waiting on lock.
	return &models.WorkspaceMember{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Role:        models.WorkspaceRoleViewer,
	}, nil
}

func (r *joinWorkspaceLockRepo) CreateWorkspaceMember(ctx context.Context, member *models.WorkspaceMember) error {
	r.createMemberCalled = true
	return nil
}

func TestJoinWorkspace_ChecksMembershipAfterEntitlementLock(t *testing.T) {
	repo := &joinWorkspaceLockRepo{}
	s := &service{repo: repo}

	err := s.JoinWorkspace(context.Background(), "ws-1", "user-1")
	if err == nil {
		t.Fatal("expected already member error, got nil")
	}
	if !strings.Contains(err.Error(), "already a member of this workspace") {
		t.Fatalf("unexpected error: %v", err)
	}
	if !repo.withTransactionCalled {
		t.Fatal("expected transaction to be used")
	}
	if repo.createMemberCalled {
		t.Fatal("CreateWorkspaceMember must not be called when user is already a member")
	}
	if len(repo.callOrder) < 2 {
		t.Fatalf("expected entitlement + membership checks, got %v", repo.callOrder)
	}
	if repo.callOrder[0] != "entitlement_lock" || repo.callOrder[1] != "membership_check" {
		t.Fatalf("expected lock-first ordering, got %v", repo.callOrder)
	}
}
