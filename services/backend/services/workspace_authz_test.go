package services

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// newWorkspaceAuthzService wires a service around the generated repository mock with just the
// collaborators the join/invite paths touch.
func newWorkspaceAuthzService(repo *datamocks.RepositoryManager) *service {
	return &service{
		repo:          repo,
		logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
		postHogClient: &fakePostHogClient{},
		eventProducer: &stubEventProducer{},
	}
}

// stubJoinRepo sets up every repository call the join path can make. Tests override the
// user/workspace/organization records to describe the caller they want to exercise.
func stubJoinRepo(repo *datamocks.RepositoryManager, user *models.User, workspace *models.Workspace, org *models.Organization, ownedWorkspaces []models.Workspace) {
	repo.On("GetUserByID", mock.Anything, mock.Anything).Return(user, nil).Maybe()
	repo.On("GetWorkspacesByUserId", mock.Anything, mock.Anything).Return(ownedWorkspaces, nil).Maybe()
	repo.On("GetAllWorkspacesByUserId", mock.Anything, mock.Anything).Return(ownedWorkspaces, nil).Maybe()
	repo.On("WithTableLock", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(func(ctx context.Context, _ string, _, _ time.Duration, _ data.TableLockSlot, fn func(context.Context) error) error {
			return fn(ctx)
		}).Maybe()
	repo.On("GetOrganizationBySlug", mock.Anything, mock.Anything).Return(org, nil).Maybe()
	repo.On("GetWorkspacesByOrganization", mock.Anything, mock.Anything).Return(func(_ context.Context, orgID string) ([]interface{}, error) {
		if orgID != workspace.OrgID {
			return nil, nil
		}
		return []interface{}{*workspace}, nil
	}).Maybe()
	repo.On("GetRemovedWorkspaceIDs", mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	planID := "plan-1"
	repo.On("GetSubscriptionsByWorkspaceIDs", mock.Anything, mock.Anything).
		Return(map[string]*models.Subscription{workspace.ID: {WorkspaceId: workspace.ID, PlanId: &planID}}, nil).Maybe()
	repo.On("GetPlanWorkspaceEntitlementsByPlanIDs", mock.Anything, mock.Anything).
		Return(map[string]*models.PlanWorkspaceEntitlement{planID: {PlanID: planID}}, nil).Maybe()
	repo.On("WithTransaction", mock.Anything, mock.Anything).Return(func(ctx context.Context, fn func(context.Context) error) error {
		return fn(ctx)
	}).Maybe()
	repo.On("GetWorkspaceEntitlement", mock.Anything, mock.Anything).Return(&models.WorkspaceEntitlement{}, nil).Maybe()
	repo.On("GetWorkspaceMember", mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	repo.On("CreateWorkspaceMember", mock.Anything, mock.Anything).Return(nil).Maybe()
	repo.On("GetWorkspaceIDsWithFreeSeat", mock.Anything, mock.Anything).Return([]string{workspace.ID}, nil).Maybe()
	repo.On("GetWorkspaceByID", mock.Anything, mock.Anything).Return(workspace, nil).Maybe()
	repo.On("GetWorkspaceMembers", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	repo.On("CountWorkspaceMembers", mock.Anything, mock.Anything, mock.Anything).Return(int64(1), nil).Maybe()
}

func TestJoinWorkspace_RejectsCallerFromAnotherOrganization(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	stubJoinRepo(repo,
		&models.User{ID: "user-outsider", Email: "outsider@attacker-corp.com"},
		&models.Workspace{ID: "ws-victim", OrgID: "org-victim"},
		&models.Organization{ID: "org-attacker", Slug: "attacker-corp.com"},
		nil,
	)

	s := newWorkspaceAuthzService(repo)

	err := s.JoinWorkspace(context.Background(), "ws-victim", "user-outsider")

	require.Error(t, err, "a user whose email domain does not belong to the workspace organization must not be able to join")
	repo.AssertNotCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
}

func TestJoinWorkspace_RejectsPersonalEmailCaller(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	stubJoinRepo(repo,
		&models.User{ID: "user-outsider", Email: "outsider@gmail.com"},
		&models.Workspace{ID: "ws-victim", OrgID: "org-victim"},
		&models.Organization{ID: "org-victim", Slug: "gmail.com"},
		nil,
	)

	s := newWorkspaceAuthzService(repo)

	err := s.JoinWorkspace(context.Background(), "ws-victim", "user-outsider")

	require.Error(t, err, "a personal email domain must never grant self-join access")
	repo.AssertNotCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
}

func TestJoinWorkspace_RejectsAcademicDomain(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	user := &models.User{ID: "user-academic", Email: "member@college.ac.uk"}
	stubJoinRepo(repo, user,
		&models.Workspace{ID: "ws-college", OrgID: "org-college"},
		&models.Organization{ID: "org-college", Slug: "college.ac.uk"},
		nil,
	)
	s := newWorkspaceAuthzService(repo)
	ctx := context.Background()

	available, err := s.GetAvailableWorkspaces(ctx, user.ID)
	require.NoError(t, err)
	require.Empty(t, available)
	err = s.JoinWorkspace(ctx, "ws-college", user.ID)
	require.Error(t, err)
	repo.AssertNotCalled(t, "GetOrganizationBySlug", mock.Anything, mock.Anything)
	repo.AssertNotCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
}

func TestJoinWorkspace_RejectsCallerWhoAlreadyHasAWorkspace(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	stubJoinRepo(repo,
		&models.User{ID: "user-colleague", Email: "colleague@victim-corp.com"},
		&models.Workspace{ID: "ws-victim", OrgID: "org-victim"},
		&models.Organization{ID: "org-victim", Slug: "victim-corp.com"},
		[]models.Workspace{{ID: "ws-own", OrgID: "org-victim"}},
	)

	s := newWorkspaceAuthzService(repo)

	err := s.JoinWorkspace(context.Background(), "ws-victim", "user-colleague")

	require.Error(t, err, "self-join is only offered to users with no workspace of their own")
	repo.AssertNotCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
}

func TestJoinWorkspace_AllowsColleagueFromSameOrganization(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	stubJoinRepo(repo,
		&models.User{ID: "user-colleague", Email: "colleague@victim-corp.com"},
		&models.Workspace{ID: "ws-victim", OrgID: "org-victim"},
		&models.Organization{ID: "org-victim", Slug: "victim-corp.com"},
		nil,
	)

	s := newWorkspaceAuthzService(repo)

	err := s.JoinWorkspace(context.Background(), "ws-victim", "user-colleague")

	require.NoError(t, err)
	repo.AssertCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
}

func TestCancelInvite_RejectsInviteBelongingToAnotherWorkspace(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	repo.On("GetWorkspaceInviteByID", mock.Anything, "invite-victim").
		Return(&models.WorkspaceInvite{ID: "invite-victim", WorkspaceID: "ws-victim", Email: "invitee@victim-corp.com"}, nil).Maybe()
	repo.On("GetWorkspaceMember", mock.Anything, mock.Anything, mock.Anything).
		Return(&models.WorkspaceMember{WorkspaceID: "ws-attacker", UserID: "user-attacker", Role: models.WorkspaceRoleOwner}, nil).Maybe()
	repo.On("CancelWorkspaceInvite", mock.Anything, mock.Anything).Return(nil).Maybe()

	s := newWorkspaceAuthzService(repo)

	err := s.CancelInvite(context.Background(), "ws-attacker", "invite-victim", "user-attacker")

	require.Error(t, err, "an owner of an unrelated workspace must not be able to cancel another tenant's invite")
	repo.AssertNotCalled(t, "CancelWorkspaceInvite", mock.Anything, mock.Anything)
}

func TestCancelInvite_RejectsRequesterWhoDoesNotAdministerTheInvitesWorkspace(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	repo.On("GetWorkspaceInviteByID", mock.Anything, "invite-victim").
		Return(&models.WorkspaceInvite{ID: "invite-victim", WorkspaceID: "ws-victim", Email: "invitee@victim-corp.com"}, nil).Maybe()
	repo.On("GetWorkspaceMember", mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	repo.On("CancelWorkspaceInvite", mock.Anything, mock.Anything).Return(nil).Maybe()

	s := newWorkspaceAuthzService(repo)

	err := s.CancelInvite(context.Background(), "ws-victim", "invite-victim", "user-attacker")

	require.Error(t, err, "a non-member must not be able to cancel a workspace invite")
	repo.AssertNotCalled(t, "CancelWorkspaceInvite", mock.Anything, mock.Anything)
}

func TestCancelInvite_AllowsAdminOfTheInvitesWorkspace(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	repo.On("GetWorkspaceInviteByID", mock.Anything, "invite-1").
		Return(&models.WorkspaceInvite{ID: "invite-1", WorkspaceID: "ws-1", Email: "invitee@example.com"}, nil).Maybe()
	repo.On("GetWorkspaceMember", mock.Anything, "ws-1", "user-admin").
		Return(&models.WorkspaceMember{WorkspaceID: "ws-1", UserID: "user-admin", Role: models.WorkspaceRoleAdmin}, nil).Maybe()
	repo.On("CancelWorkspaceInvite", mock.Anything, "invite-1").Return(nil).Maybe()

	s := newWorkspaceAuthzService(repo)

	err := s.CancelInvite(context.Background(), "ws-1", "invite-1", "user-admin")

	require.NoError(t, err)
	repo.AssertCalled(t, "CancelWorkspaceInvite", mock.Anything, "invite-1")
}

func TestJoinWorkspace_RejectsExistingMembership(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	repo.On("GetAllWorkspacesByUserId", mock.Anything, "colleague").Return([]models.Workspace{
		{ID: "existing", OrgID: "other-org", UserID: "other-owner"},
	}, nil).Maybe()
	stubJoinRepo(repo,
		&models.User{ID: "colleague", Email: "colleague@company.example"},
		&models.Workspace{ID: "target", OrgID: "org"},
		&models.Organization{ID: "org", Slug: "company.example"},
		nil,
	)

	s := newWorkspaceAuthzService(repo)
	err := s.JoinWorkspace(context.Background(), "target", "colleague")

	require.Equal(t, http.StatusForbidden, domainStatus(t, err))
	repo.AssertNotCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
}

func TestJoinWorkspace_ReservesSeatsForActivePendingInvites(t *testing.T) {
	for _, tc := range []struct {
		name      string
		pending   int
		wantError bool
	}{
		{name: "last seat reserved", pending: 2, wantError: true},
		{name: "one seat remains", pending: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &datamocks.RepositoryManager{}
			seats := 3
			repo.On("GetWorkspaceEntitlement", mock.Anything, "target").
				Return(&models.WorkspaceEntitlement{TotalMembers: &seats}, nil)
			repo.On("GetWorkspaceMemberCount", mock.Anything, "target").Return(1, nil)
			repo.On("CountActiveWorkspaceInvites", mock.Anything, "target").Return(tc.pending, nil).Maybe()
			stubJoinRepo(repo,
				&models.User{ID: "colleague", Email: "colleague@company.example"},
				&models.Workspace{ID: "target", OrgID: "org"},
				&models.Organization{ID: "org", Slug: "company.example"},
				nil,
			)

			s := newWorkspaceAuthzService(repo)
			err := s.JoinWorkspace(context.Background(), "target", "colleague")

			if tc.wantError {
				require.ErrorContains(t, err, "member limit (3/3)")
				requireCode(t, err, "MEMBER_LIMIT_REACHED", http.StatusForbidden)
				repo.AssertNotCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			repo.AssertCalled(t, "CreateWorkspaceMember", mock.Anything, mock.Anything)
		})
	}
}
