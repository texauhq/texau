package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const (
	tenancyDomain   = "victimcorp.com"
	tenancyEmail    = "c@victimcorp.com"
	tenancyOrgID    = "org-victim"
	tenancyWSID     = "ws-victim"
	tenancyInviteID = "11111111-1111-4111-8111-111111111111"
	tenancyInvitee  = "b@victimcorp.com"
)

type tenancyRepo struct {
	localAuthRepo
	orgs        map[string]*models.Organization
	slugLookups []string
	createdOrgs []*models.Organization
	invites     []models.WorkspaceInvite
	byHash      map[string]*models.WorkspaceInvite
	accepted    []string
	members     int
}

func (r *tenancyRepo) GetOrganizationBySlug(ctx context.Context, slug string) (*models.Organization, error) {
	r.slugLookups = append(r.slugLookups, slug)
	if r.orgs == nil {
		return nil, nil
	}
	return r.orgs[slug], nil
}

func (r *tenancyRepo) CreateOrganization(ctx context.Context, org *models.Organization) error {
	if org.ID == "" {
		org.ID = "org-new"
	}
	r.createdOrgs = append(r.createdOrgs, org)
	return nil
}

func (r *tenancyRepo) GetWorkspacesByOrganization(ctx context.Context, orgID string) ([]interface{}, error) {
	return []interface{}{models.Workspace{ID: tenancyWSID, OrgID: orgID, Name: "Victim"}}, nil
}

func (r *tenancyRepo) GetSubscriptionsByWorkspaceIDs(ctx context.Context, ids []string) (map[string]*models.Subscription, error) {
	planID := "plan-victim"
	return map[string]*models.Subscription{tenancyWSID: {WorkspaceId: tenancyWSID, PlanId: &planID}}, nil
}

func (r *tenancyRepo) GetWorkspaceIDsWithFreeSeat(ctx context.Context, ids []string) ([]string, error) {
	return ids, nil
}

func (r *tenancyRepo) GetPlanWorkspaceEntitlementsByPlanIDs(ctx context.Context, ids []string) (map[string]*models.PlanWorkspaceEntitlement, error) {
	return map[string]*models.PlanWorkspaceEntitlement{"plan-victim": {PlanID: "plan-victim"}}, nil
}

func (r *tenancyRepo) GetPendingInvitesByEmail(ctx context.Context, email string) ([]models.WorkspaceInvite, error) {
	var out []models.WorkspaceInvite
	for _, inv := range r.invites {
		if inv.Email == email {
			out = append(out, inv)
		}
	}
	return out, nil
}

func (r *tenancyRepo) GetWorkspaceInviteByID(ctx context.Context, inviteID string) (*models.WorkspaceInvite, error) {
	for i := range r.invites {
		if r.invites[i].ID == inviteID {
			return &r.invites[i], nil
		}
	}
	return nil, backendErrors.NewNotFoundError("Invite not found")
}

func (r *tenancyRepo) GetWorkspaceInviteByAcceptanceTokenHash(ctx context.Context, hash string) (*models.WorkspaceInvite, error) {
	if r.byHash == nil {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	inv, ok := r.byHash[hash]
	if !ok || inv == nil {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	return inv, nil
}

func (r *tenancyRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	return &models.WorkspaceEntitlement{}, nil
}

func (r *tenancyRepo) AcceptWorkspaceInvite(ctx context.Context, inviteID string) error {
	r.accepted = append(r.accepted, inviteID)
	return nil
}

func (r *tenancyRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	return &models.User{ID: id, Email: tenancyInvitee, CreatedAt: time.Now()}, nil
}

func (r *tenancyRepo) GetWorkspaceInvites(ctx context.Context, workspaceID string) ([]models.WorkspaceInvite, error) {
	return r.invites, nil
}

func (r *tenancyRepo) CountWorkspaceMembers(ctx context.Context, workspaceID, search string) (int64, error) {
	return int64(r.members), nil
}

func newTenancyService(repo *tenancyRepo, provider string) *service {
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo
	svc.config.Features.AuthProvider = provider
	svc.config.AllowSignup = true
	return svc
}

func victimOrg() *models.Organization {
	return &models.Organization{ID: tenancyOrgID, Slug: tenancyDomain, Name: "Victim"}
}

func TestLocalSignup_DoesNotJoinDomainOrg(t *testing.T) {
	repo := &tenancyRepo{orgs: map[string]*models.Organization{tenancyDomain: victimOrg()}}
	svc := newTenancyService(repo, edition.AuthProviderLocal)

	_, err := svc.LocalSignup(context.Background(), signupReq(tenancyEmail, "correct horse", "Cara"))
	require.NoError(t, err)

	for _, slug := range repo.slugLookups {
		assert.NotEqual(t, tenancyDomain, slug, "local signup looked up the email domain")
	}
	require.NotEmpty(t, repo.createdOrgs)
	assert.Equal(t, tenancyEmail, repo.createdOrgs[0].Slug)
	assert.NotEqual(t, tenancyOrgID, repo.createdOrgs[0].ID)
}

func TestHostedSignup_JoinsDomainOrg(t *testing.T) {
	repo := &tenancyRepo{orgs: map[string]*models.Organization{tenancyDomain: victimOrg()}}
	svc := newTenancyService(repo, edition.AuthProviderClerk)

	result, err := svc.registerUser(context.Background(), &models.User{
		ID: "u-hosted", Email: tenancyEmail, FirstName: "Cara", LastName: "Ng", ClerkUserID: "user_clerk",
	})
	require.NoError(t, err)
	data := result["data"].(map[string]interface{})
	assert.Equal(t, tenancyOrgID, data["orgId"])
	assert.Equal(t, 1, data["joinableWorkspaces"])
	assert.Empty(t, repo.createdOrgs)
	assert.Contains(t, repo.slugLookups, tenancyDomain)
}

func TestLocalInvites_RequireToken(t *testing.T) {
	invite := models.WorkspaceInvite{
		ID: tenancyInviteID, WorkspaceID: tenancyWSID, Email: tenancyInvitee,
		Role: models.WorkspaceRoleEditor, ExpiresAt: time.Now().Add(time.Hour),
	}
	repo := &tenancyRepo{invites: []models.WorkspaceInvite{invite}}
	svc := newTenancyService(repo, edition.AuthProviderLocal)

	listed, err := svc.GetPendingInvites(context.Background(), tenancyInvitee)
	require.NoError(t, err)
	assert.Empty(t, listed, "listing by email must not reveal the invite token")

	err = svc.AcceptInvite(context.Background(), "", "user-b", tenancyInvitee)
	require.Error(t, err, "accept without the token must fail")
	assert.Empty(t, repo.accepted)

	err = svc.AcceptInvite(context.Background(), "not-the-token", "user-b", tenancyInvitee)
	require.Error(t, err)
	assert.Empty(t, repo.accepted)

	err = svc.AcceptInvite(context.Background(), tenancyInviteID, "user-b", tenancyInvitee)
	require.Error(t, err, "the invite id is not the acceptance secret")
	assert.Empty(t, repo.accepted)

	token, err := newInviteAcceptanceToken()
	require.NoError(t, err)
	repo.byHash = map[string]*models.WorkspaceInvite{
		hashInviteAcceptanceToken(token): &repo.invites[0],
	}
	err = svc.AcceptInvite(context.Background(), token, "user-b", tenancyInvitee)
	require.NoError(t, err)
	assert.Equal(t, []string{tenancyInviteID}, repo.accepted)

	listedByWorkspace, err := svc.GetWorkspaceInvites(context.Background(), tenancyWSID)
	require.NoError(t, err)
	require.Len(t, listedByWorkspace, 1)
	assert.Equal(t, tenancyInviteID, listedByWorkspace[0].ID)
	assert.NotContains(t, listedByWorkspace[0].ID, token, "a viewer list must not contain the acceptance secret")

	available, err := svc.GetAvailableWorkspaces(context.Background(), "user-b")
	require.NoError(t, err)
	assert.Empty(t, available)

	err = svc.authorizeWorkspaceJoin(context.Background(), tenancyWSID, "user-b")
	require.Error(t, err)
}

func TestHostedInvites_EmailMatchStillWorks(t *testing.T) {
	invite := models.WorkspaceInvite{
		ID: tenancyInviteID, WorkspaceID: tenancyWSID, Email: tenancyInvitee,
		Role: models.WorkspaceRoleEditor, ExpiresAt: time.Now().Add(time.Hour),
	}
	repo := &tenancyRepo{
		orgs:    map[string]*models.Organization{tenancyDomain: victimOrg()},
		invites: []models.WorkspaceInvite{invite},
	}
	svc := newTenancyService(repo, edition.AuthProviderClerk)

	listed, err := svc.GetPendingInvites(context.Background(), tenancyInvitee)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, tenancyInviteID, listed[0].ID)

	err = svc.AcceptInvite(context.Background(), tenancyInviteID, "user-b", tenancyInvitee)
	require.NoError(t, err)
	assert.Equal(t, []string{tenancyInviteID}, repo.accepted)

	available, err := svc.GetAvailableWorkspaces(context.Background(), "user-b")
	require.NoError(t, err)
	require.Len(t, available, 1)
	assert.Equal(t, tenancyWSID, available[0].ID)
}
