package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// bootstrapTestRepo is a nopRepo with just enough overrides to drive the
// "orphaned user" bootstrap path exercised by DeclineInvite and GetUserDataWithWorkspaces.
type bootstrapTestRepo struct {
	nopRepo

	invite            *models.WorkspaceInvite
	user              *models.User
	pendingInvites    []models.WorkspaceInvite
	legacyPlan        *models.LegacyUserPlan
	existingWorkspace *models.Workspace // an existing membership in a workspace created by another user

	org             *models.Organization // if set, GetOrganizationBySlug finds it by its slug
	orgWorkspaces   []models.Workspace   // workspaces already in that org (e.g. a colleague's)
	existingMembers map[string]bool      // "workspaceID:userID" pairs GetWorkspaceMember should report as already present

	declineCalled           bool
	createOrgCalled         bool
	createWorkspaceCalled   bool
	createMemberCalled      bool
	createMemberWorkspaceID string
	createdOrgSlug          string
	trialCreated            bool
}

func (r *bootstrapTestRepo) GetWorkspaceInviteByID(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error) {
	return r.invite, nil
}

func (r *bootstrapTestRepo) DeclineWorkspaceInvite(ctx context.Context, inviteID string) error {
	r.declineCalled = true
	return nil
}

func (r *bootstrapTestRepo) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	return r.user, nil
}

func (r *bootstrapTestRepo) GetUserByIDWithWorkspaces(ctx context.Context, id string) (*models.User, error) {
	return r.user, nil
}

func (r *bootstrapTestRepo) GetPendingInvitesByEmail(ctx context.Context, email string) ([]models.WorkspaceInvite, error) {
	return r.pendingInvites, nil
}

func (r *bootstrapTestRepo) GetLegacyUserPlanByEmail(context.Context, string) (*models.LegacyUserPlan, error) {
	return r.legacyPlan, nil
}

func (r *bootstrapTestRepo) GetAllWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	if r.existingWorkspace != nil {
		return []models.Workspace{*r.existingWorkspace}, nil
	}
	var own []models.Workspace
	for _, ws := range r.orgWorkspaces {
		if ws.UserID == userID {
			own = append(own, ws)
		}
	}
	return own, nil
}

func (r *bootstrapTestRepo) GetOrganizationBySlug(ctx context.Context, slug string) (*models.Organization, error) {
	if r.org != nil && r.org.Slug == slug {
		return r.org, nil
	}
	return nil, nil
}

// Every workspace has a plan, as /users/me requires before it offers one.
func (r *bootstrapTestRepo) GetSubscriptionsByWorkspaceIDs(ctx context.Context, ids []string) (map[string]*models.Subscription, error) {
	planID := "plan-1"
	subs := map[string]*models.Subscription{}
	for _, id := range ids {
		subs[id] = &models.Subscription{WorkspaceId: id, PlanId: &planID}
	}
	return subs, nil
}

func (r *bootstrapTestRepo) GetWorkspaceIDsWithFreeSeat(ctx context.Context, ids []string) ([]string, error) {
	return ids, nil
}

func (r *bootstrapTestRepo) GetPlanWorkspaceEntitlementsByPlanIDs(ctx context.Context, planIDs []string) (map[string]*models.PlanWorkspaceEntitlement, error) {
	return map[string]*models.PlanWorkspaceEntitlement{"plan-1": {PlanID: "plan-1"}}, nil
}

func (r *bootstrapTestRepo) GetPlanWorkspaceEntitlement(ctx context.Context, planID string) (*models.PlanWorkspaceEntitlement, error) {
	return &models.PlanWorkspaceEntitlement{PlanID: planID}, nil
}

func (r *bootstrapTestRepo) GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]interface{}, error) {
	result := make([]interface{}, len(r.orgWorkspaces))
	for i, ws := range r.orgWorkspaces {
		result[i] = ws
	}
	return result, nil
}

func (r *bootstrapTestRepo) GetWorkspaceMember(ctx context.Context, workspaceID string, userID string) (*models.WorkspaceMember, error) {
	if r.existingMembers[workspaceID+":"+userID] {
		return &models.WorkspaceMember{WorkspaceID: workspaceID, UserID: userID}, nil
	}
	return nil, nil
}

func (r *bootstrapTestRepo) CreateOrganization(ctx context.Context, org *models.Organization) error {
	r.createOrgCalled = true
	r.createdOrgSlug = org.Slug
	org.ID = "org-created"
	return nil
}

func (r *bootstrapTestRepo) CreateWorkspace(ctx context.Context, workspace *models.Workspace) error {
	r.createWorkspaceCalled = true
	workspace.ID = "ws-created"
	return nil
}

func (r *bootstrapTestRepo) CreateWorkspaceMember(ctx context.Context, member *models.WorkspaceMember) error {
	r.createMemberCalled = true
	r.createMemberWorkspaceID = member.WorkspaceID
	return nil
}

// Provide the organization used by subscription setup.
func (r *bootstrapTestRepo) GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error) {
	return &models.Organization{ID: id}, nil
}

func (r *bootstrapTestRepo) GetWorkspaceByIDIncludingDeleted(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	workspace := &models.Workspace{ID: workspaceID}
	if r.user != nil {
		workspace.UserID = r.user.ID
	}
	return workspace, nil
}

func (r *bootstrapTestRepo) GetPlanByKey(ctx context.Context, planKey string) (*models.Plan, error) {
	return &models.Plan{ID: "plan-" + planKey, Key: planKey, Title: "Trial"}, nil
}

func (r *bootstrapTestRepo) CreateSubscription(ctx context.Context, subscription *models.Subscription) error {
	r.trialCreated = true
	subscription.ID = "sub-created"
	return nil
}

func (r *bootstrapTestRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	if r.user == nil || r.user.ID != id {
		return nil, errors.New("user not found")
	}
	return r.user, nil
}

// fakePostHogClient is a posthog.Client that just records events without hitting a network.
type fakePostHogClient struct {
	posthog.Client
}

func (f *fakePostHogClient) TrackWithFlags(ctx context.Context, event posthog.TrackEvent) error {
	return nil
}

func (f *fakePostHogClient) Capture(ctx context.Context, event posthog.CaptureEvent) error {
	return nil
}

func newBootstrapTestService(repo *bootstrapTestRepo) *service {
	return &service{
		config:        &entities.Config{Features: edition.Defaults(edition.Hosted)},
		repo:          repo,
		logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
		postHogClient: &fakePostHogClient{},
	}
}

func TestDeclineInvite_BootstrapsDefaultWorkspace_WhenUserHasNoOtherInvitesOrWorkspaces(t *testing.T) {
	repo := &bootstrapTestRepo{
		invite: &models.WorkspaceInvite{
			ID:        "invite-1",
			Email:     "orphan@example.com",
			ExpiresAt: time.Now().Add(24 * time.Hour),
		},
		user: &models.User{ID: "user-1", Email: "orphan@example.com", FirstName: "Orphan"},
		// No remaining pending invites and no workspaces after this decline.
	}
	s := newBootstrapTestService(repo)

	if err := s.DeclineInvite(context.Background(), "invite-1", "orphan@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.declineCalled {
		t.Fatal("expected invite to be declined")
	}
	if !repo.createOrgCalled || !repo.createWorkspaceCalled || !repo.createMemberCalled {
		t.Fatalf("expected default workspace to be bootstrapped, got org=%v workspace=%v member=%v",
			repo.createOrgCalled, repo.createWorkspaceCalled, repo.createMemberCalled)
	}
	if !repo.trialCreated {
		t.Fatal("expected trial subscription to be created for the new default workspace")
	}
}

func TestDeclineInvite_DoesNotBootstrap_WhenOtherInvitesStillPending(t *testing.T) {
	repo := &bootstrapTestRepo{
		invite: &models.WorkspaceInvite{
			ID:        "invite-1",
			Email:     "orphan@example.com",
			ExpiresAt: time.Now().Add(24 * time.Hour),
		},
		user: &models.User{ID: "user-1", Email: "orphan@example.com", FirstName: "Orphan"},
		pendingInvites: []models.WorkspaceInvite{
			{ID: "invite-2", Email: "orphan@example.com"},
		},
	}
	s := newBootstrapTestService(repo)

	if err := s.DeclineInvite(context.Background(), "invite-1", "orphan@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.createOrgCalled {
		t.Fatal("must not bootstrap a default workspace while another invite is still pending")
	}
}

func TestDeclineInvite_DoesNotBootstrap_WhenUserAlreadyHasMembership(t *testing.T) {
	repo := &bootstrapTestRepo{
		invite: &models.WorkspaceInvite{
			ID:        "invite-1",
			Email:     "orphan@example.com",
			ExpiresAt: time.Now().Add(24 * time.Hour),
		},
		user:              &models.User{ID: "user-1", Email: "orphan@example.com", FirstName: "Orphan"},
		existingWorkspace: &models.Workspace{ID: "ws-existing", UserID: "other-owner"},
	}
	s := newBootstrapTestService(repo)

	if err := s.DeclineInvite(context.Background(), "invite-1", "orphan@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.createOrgCalled {
		t.Fatal("must not bootstrap a default workspace when the user already has one")
	}
}

// TestGetUserDataWithWorkspaces_BootstrapsDefaultWorkspace_WhenOrphaned covers the case where
// an invite silently expires rather than being explicitly declined — nothing else in the
// codebase transitions an expired invite, so /users/me is the only reliable place left to
// catch a user stuck with zero workspaces.
func TestGetUserDataWithWorkspaces_BootstrapsDefaultWorkspace_WhenOrphaned(t *testing.T) {
	repo := &bootstrapTestRepo{
		user: &models.User{ID: "user-1", Email: "orphan@example.com", FirstName: "Orphan"},
		// GetPendingInvitesByEmail returns none: the invite expired, nobody declined it.
	}
	s := newBootstrapTestService(repo)

	if _, err := s.GetUserDataWithWorkspaces(context.Background(), "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.createOrgCalled || !repo.createWorkspaceCalled || !repo.createMemberCalled {
		t.Fatalf("expected default workspace to be bootstrapped, got org=%v workspace=%v member=%v",
			repo.createOrgCalled, repo.createWorkspaceCalled, repo.createMemberCalled)
	}
}

// TestDeclineInvite_EmailMismatch_ReturnsDomainErrorNotGenericFailure guards against declining
// (or accepting) an invite while logged in as a different account than the invite was sent to.
// This used to surface as a bare fmt.Errorf that errors.Transform couldn't classify, so the
// frontend saw a generic 500 instead of a clear "wrong account" message.
func TestDeclineInvite_EmailMismatch_ReturnsDomainErrorNotGenericFailure(t *testing.T) {
	repo := &bootstrapTestRepo{
		invite: &models.WorkspaceInvite{
			ID:        "invite-1",
			Email:     "abc@gmail.com",
			ExpiresAt: time.Now().Add(24 * time.Hour),
		},
	}
	s := newBootstrapTestService(repo)

	err := s.DeclineInvite(context.Background(), "invite-1", "xyz@gmail.com")
	if err == nil {
		t.Fatal("expected an error when the logged-in email doesn't match the invite")
	}

	domainErr, ok := backendErrors.IsDomainError(err)
	if !ok {
		t.Fatalf("expected a DomainError so the frontend gets a proper status/message, got: %v", err)
	}
	if domainErr.Code != backendErrors.CodeEmailMismatch {
		t.Fatalf("expected CodeEmailMismatch, got %s", domainErr.Code)
	}
	if repo.declineCalled {
		t.Fatal("must not decline the invite when the email doesn't match")
	}
}

func TestAcceptInvite_EmailMismatch_ReturnsDomainErrorNotGenericFailure(t *testing.T) {
	repo := &bootstrapTestRepo{
		invite: &models.WorkspaceInvite{
			ID:        "invite-1",
			Email:     "abc@gmail.com",
			ExpiresAt: time.Now().Add(24 * time.Hour),
		},
	}
	s := newBootstrapTestService(repo)

	err := s.AcceptInvite(context.Background(), "invite-1", "user-1", "xyz@gmail.com")
	if err == nil {
		t.Fatal("expected an error when the logged-in email doesn't match the invite")
	}

	domainErr, ok := backendErrors.IsDomainError(err)
	if !ok {
		t.Fatalf("expected a DomainError so the frontend gets a proper status/message, got: %v", err)
	}
	if domainErr.Code != backendErrors.CodeEmailMismatch {
		t.Fatalf("expected CodeEmailMismatch, got %s", domainErr.Code)
	}
}

func TestGetUserDataWithWorkspaces_DoesNotBootstrap_WhenInviteStillPending(t *testing.T) {
	repo := &bootstrapTestRepo{
		user: &models.User{ID: "user-1", Email: "orphan@example.com", FirstName: "Orphan"},
		pendingInvites: []models.WorkspaceInvite{
			{ID: "invite-2", Email: "orphan@example.com"},
		},
	}
	s := newBootstrapTestService(repo)

	if _, err := s.GetUserDataWithWorkspaces(context.Background(), "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.createOrgCalled {
		t.Fatal("must not bootstrap a default workspace while an invite is still pending")
	}
}

// While a colleague's workspace can be joined, nothing is created and the caller never gets the
// colleague's workspace ID without a membership.
func TestEnsureWorkspace_WaitsForColleaguesWorkspace(t *testing.T) {
	repo := &bootstrapTestRepo{
		org:           &models.Organization{ID: "org-1", Slug: "acme-corp.com", UserID: "colleague-user"},
		orgWorkspaces: []models.Workspace{{ID: "ws-colleague", OrgID: "org-1", UserID: "colleague-user"}},
	}
	s := newBootstrapTestService(repo)
	user := &models.User{ID: "user-1", Email: "new-hire@acme-corp.com", FirstName: "New"}

	workspaceID, created, err := s.ensureWorkspace(context.Background(), user, workspaceOptions{})
	if err != nil || workspaceID != "" || created {
		t.Fatalf("want nothing created, got id %q created %v err %v", workspaceID, created, err)
	}
	if repo.createWorkspaceCalled || repo.createMemberCalled {
		t.Fatal("must not create a workspace or a membership")
	}
}

// "Create own" works while a colleague's workspace is on offer, in an organization of its own.
func TestEnsureWorkspace_ForceOwnUsesOwnOrganization(t *testing.T) {
	repo := &bootstrapTestRepo{
		org:            &models.Organization{ID: "org-1", Slug: "acme-corp.com", UserID: "colleague-user"},
		orgWorkspaces:  []models.Workspace{{ID: "ws-colleague", OrgID: "org-1", UserID: "colleague-user"}},
		pendingInvites: []models.WorkspaceInvite{{ID: "invite-1", Email: "new-hire@acme-corp.com"}},
	}
	s := newBootstrapTestService(repo)
	user := &models.User{ID: "user-1", Email: "new-hire@acme-corp.com", FirstName: "New"}

	workspaceID, created, err := s.ensureWorkspace(context.Background(), user, workspaceOptions{ForceOwn: true})
	if err != nil || workspaceID != "ws-created" || !created {
		t.Fatalf("want an own workspace, got id %q created %v err %v", workspaceID, created, err)
	}
	if repo.createdOrgSlug != user.Email {
		t.Fatalf("organization slug = %q, want the user's email", repo.createdOrgSlug)
	}
	if !repo.createMemberCalled || !repo.trialCreated {
		t.Fatal("expected an owner membership and a trial subscription")
	}
}

// An interrupted sign-up can leave the user's workspace without its owner membership.
func TestEnsureWorkspace_BackfillsMissingMembership(t *testing.T) {
	repo := &bootstrapTestRepo{
		org:           &models.Organization{ID: "org-1", Slug: "acme-corp.com", UserID: "user-1"},
		orgWorkspaces: []models.Workspace{{ID: "ws-mine", OrgID: "org-1", UserID: "user-1"}},
	}
	s := newBootstrapTestService(repo)
	user := &models.User{ID: "user-1", Email: "user@acme-corp.com", FirstName: "User"}

	workspaceID, created, err := s.ensureWorkspace(context.Background(), user, workspaceOptions{})
	if err != nil || workspaceID != "ws-mine" || created {
		t.Fatalf("want the caller's own workspace, got id %q created %v err %v", workspaceID, created, err)
	}
	if repo.createWorkspaceCalled {
		t.Fatal("must not create a duplicate workspace when the caller already owns one")
	}
	if !repo.createMemberCalled || repo.createMemberWorkspaceID != "ws-mine" {
		t.Fatal("expected the missing membership to be backfilled for the caller's own workspace")
	}
}

// TestDeclineInvite_DoesNotBootstrap_WhenColleagueAlreadyOwnsDomainOrg covers the business rule
// that a joinable workspace comes first. If Bob declines his only invite and acme-corp.com already
// has Alice's workspace, DeclineInvite must not create one for Bob, because that would block the
// join: he sees Alice's workspace via availableWorkspaces instead.
func TestDeclineInvite_DoesNotBootstrap_WhenColleagueAlreadyOwnsDomainOrg(t *testing.T) {
	repo := &bootstrapTestRepo{
		invite: &models.WorkspaceInvite{
			ID:        "invite-1",
			Email:     "bob@acme-corp.com",
			ExpiresAt: time.Now().Add(24 * time.Hour),
		},
		user: &models.User{ID: "bob-id", Email: "bob@acme-corp.com", FirstName: "Bob"},
		org:  &models.Organization{ID: "org-1", Slug: "acme-corp.com"},
		orgWorkspaces: []models.Workspace{
			{ID: "ws-alice", OrgID: "org-1", UserID: "alice-id"},
		},
	}
	s := newBootstrapTestService(repo)

	if err := s.DeclineInvite(context.Background(), "invite-1", "bob@acme-corp.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.declineCalled {
		t.Fatal("expected the invite to still be declined")
	}
	if repo.createWorkspaceCalled || repo.createMemberCalled {
		t.Fatal("must not grant Bob a second trial workspace when Alice's already exists for this domain")
	}
}
