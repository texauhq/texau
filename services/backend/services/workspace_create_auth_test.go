package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type createWorkspaceAuthRepo struct {
	nopRepo
	orgs               map[string]*models.Organization
	userWorkspaces     map[string][]models.Workspace
	memberRolesByUser  map[string]map[string]models.WorkspaceRole
	createdWorkspaces  []*models.Workspace
	createdMemberships []*models.WorkspaceMember
}

func (r *createWorkspaceAuthRepo) GetOrganizationByID(_ context.Context, id string) (*models.Organization, error) {
	if org, ok := r.orgs[id]; ok {
		return org, nil
	}
	return nil, backendErrors.NewNotFoundError("Organization")
}

func (r *createWorkspaceAuthRepo) GetAllWorkspacesByUserId(_ context.Context, userID string) ([]models.Workspace, error) {
	return r.userWorkspaces[userID], nil
}

func (r *createWorkspaceAuthRepo) GetWorkspaceMemberRolesByWorkspaceIDs(_ context.Context, userID string, workspaceIDs []string) (map[string]models.WorkspaceRole, error) {
	out := make(map[string]models.WorkspaceRole)
	userRoles := r.memberRolesByUser[userID]
	for _, wsID := range workspaceIDs {
		if role, ok := userRoles[wsID]; ok {
			out[wsID] = role
		}
	}
	return out, nil
}

func (r *createWorkspaceAuthRepo) CreateWorkspace(_ context.Context, ws *models.Workspace) error {
	ws.ID = "ws-created"
	r.createdWorkspaces = append(r.createdWorkspaces, ws)
	return nil
}

func (r *createWorkspaceAuthRepo) CreateWorkspaceMember(_ context.Context, m *models.WorkspaceMember) error {
	r.createdMemberships = append(r.createdMemberships, m)
	return nil
}

func newCreateWorkspaceTestService(repo *createWorkspaceAuthRepo) *service {
	cfg := &entities.Config{
		LogLevel:            "error",
		FrontendURL:         "https://app.texau.com",
		TexauOrganizationID: "00000000-0000-4000-8000-000000000001",
		Features:            edition.Defaults(edition.OSS),
	}
	return &service{
		config:        cfg,
		repo:          repo,
		logger:        clients.NewLogger(cfg),
		postHogClient: &fakePostHogClient{},
	}
}

func TestCreateWorkspace_RejectsSystemOrganization(t *testing.T) {
	const sysOrgID = "00000000-0000-4000-8000-000000000001"
	repo := &createWorkspaceAuthRepo{
		orgs: map[string]*models.Organization{
			sysOrgID: {ID: sysOrgID, Name: "System", Slug: "__system__", UserID: "user-attacker"},
		},
	}
	svc := newCreateWorkspaceTestService(repo)

	_, err := svc.CreateWorkspace(context.Background(), "user-attacker", "attacker@example.com", &requests.CreateWorkspaceRequest{
		Name:           "Pwn System Org",
		OrganisationID: sysOrgID,
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusNotFound, backendErrors.Transform(err).StatusCode)
	assert.Empty(t, repo.createdWorkspaces)
	assert.Empty(t, repo.createdMemberships)
}

func TestCreateWorkspace_RejectsOutsiderTargetingAnotherOrganization(t *testing.T) {
	repo := &createWorkspaceAuthRepo{
		orgs: map[string]*models.Organization{
			"org-victim": {ID: "org-victim", Name: "Victim Corp", Slug: "victim-corp", UserID: "user-victim"},
		},
		userWorkspaces: map[string][]models.Workspace{
			"user-attacker": {{ID: "ws-attacker", OrgID: "org-attacker"}},
		},
		memberRolesByUser: map[string]map[string]models.WorkspaceRole{
			"user-attacker": {"ws-attacker": models.WorkspaceRoleOwner},
		},
	}
	svc := newCreateWorkspaceTestService(repo)

	_, err := svc.CreateWorkspace(context.Background(), "user-attacker", "attacker@example.com", &requests.CreateWorkspaceRequest{
		Name:           "Takeover Workspace",
		OrganisationID: "org-victim",
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusNotFound, backendErrors.Transform(err).StatusCode)
	assert.Empty(t, repo.createdWorkspaces)
	assert.Empty(t, repo.createdMemberships)
}

func TestCreateWorkspace_RejectsViewerOrEditorInOrganization(t *testing.T) {
	for _, role := range []models.WorkspaceRole{models.WorkspaceRoleViewer, models.WorkspaceRoleEditor} {
		t.Run(string(role), func(t *testing.T) {
			repo := &createWorkspaceAuthRepo{
				orgs: map[string]*models.Organization{
					"org-team": {ID: "org-team", Name: "Team Org", Slug: "team-org", UserID: "user-owner"},
				},
				userWorkspaces: map[string][]models.Workspace{
					"user-lowpriv": {{ID: "ws-team", OrgID: "org-team"}},
				},
				memberRolesByUser: map[string]map[string]models.WorkspaceRole{
					"user-lowpriv": {"ws-team": role},
				},
			}
			svc := newCreateWorkspaceTestService(repo)

			_, err := svc.CreateWorkspace(context.Background(), "user-lowpriv", "member@example.com", &requests.CreateWorkspaceRequest{
				Name:           "Escalated Workspace",
				OrganisationID: "org-team",
			})
			require.Error(t, err)
			assert.Equal(t, http.StatusForbidden, backendErrors.Transform(err).StatusCode)
			assert.Empty(t, repo.createdWorkspaces)
			assert.Empty(t, repo.createdMemberships)
		})
	}
}

func TestCreateWorkspace_AllowsOrgOwnerOrWorkspaceAdmin(t *testing.T) {
	t.Run("direct_org_creator", func(t *testing.T) {
		repo := &createWorkspaceAuthRepo{
			orgs: map[string]*models.Organization{
				"org-own": {ID: "org-own", Name: "My Org", Slug: "my-org", UserID: "user-owner"},
			},
		}
		svc := newCreateWorkspaceTestService(repo)

		res, err := svc.CreateWorkspace(context.Background(), "user-owner", "owner@example.com", &requests.CreateWorkspaceRequest{
			Name:           "Second Workspace",
			OrganisationID: "org-own",
		})
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Len(t, repo.createdWorkspaces, 1)
		assert.Len(t, repo.createdMemberships, 1)
	})

	t.Run("workspace_admin_in_org", func(t *testing.T) {
		repo := &createWorkspaceAuthRepo{
			orgs: map[string]*models.Organization{
				"org-team": {ID: "org-team", Name: "Team Org", Slug: "team-org", UserID: "user-founder"},
			},
			userWorkspaces: map[string][]models.Workspace{
				"user-admin": {{ID: "ws-existing", OrgID: "org-team"}},
			},
			memberRolesByUser: map[string]map[string]models.WorkspaceRole{
				"user-admin": {"ws-existing": models.WorkspaceRoleAdmin},
			},
		}
		svc := newCreateWorkspaceTestService(repo)

		res, err := svc.CreateWorkspace(context.Background(), "user-admin", "admin@example.com", &requests.CreateWorkspaceRequest{
			Name:           "Admin Created Workspace",
			OrganisationID: "org-team",
		})
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Len(t, repo.createdWorkspaces, 1)
		assert.Len(t, repo.createdMemberships, 1)
	})
}

func TestCreateWorkspace_RejectsExternalCheckoutRedirectURLs(t *testing.T) {
	repo := &createWorkspaceAuthRepo{
		orgs: map[string]*models.Organization{
			"org-own": {ID: "org-own", Name: "My Org", Slug: "my-org", UserID: "user-owner"},
		},
	}
	svc := newCreateWorkspaceTestService(repo)

	planKey := "pro"
	evilSuccess := "https://evil.example/steal?ws={WORKSPACE_ID}"
	validCancel := "https://app.texau.com/billing/cancel"

	_, err := svc.CreateWorkspace(context.Background(), "user-owner", "owner@example.com", &requests.CreateWorkspaceRequest{
		Name:           "Paid Workspace",
		OrganisationID: "org-own",
		PlanKey:        &planKey,
		SuccessUrl:     &evilSuccess,
		CancelUrl:      &validCancel,
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, backendErrors.Transform(err).StatusCode)
	assert.Empty(t, repo.createdWorkspaces, "workspace must not be created when checkout redirect URL is invalid")
}
