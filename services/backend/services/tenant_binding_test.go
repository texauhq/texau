package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// ---- A2: CSV import file binding ----

func TestValidateImportFileID(t *testing.T) {
	const ws = "11111111-1111-4111-8111-111111111111"
	const other = "22222222-2222-4222-8222-222222222222"
	cases := []struct {
		name    string
		fileID  string
		wantErr bool
	}{
		{"own upload", ws + "/24/01/02/ab12_leads.csv", false},
		{"file name containing two dots", ws + "/24/01/02/ab12_a..b.csv", false},
		{"another workspace's upload", other + "/24/01/02/ab12_leads.csv", true},
		{"prefix without separator", ws + "x/24/01/02/ab12_leads.csv", true},
		{"traversal into another workspace", ws + "/../" + other + "/24/01/02/ab12_leads.csv", true},
		{"traversal with backslash", ws + "/..\\" + other + "/leads.csv", true},
		{"empty", "", true},
		{"bare workspace id", ws, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateImportFileID(ws, c.fileID)
			if c.wantErr {
				var domainErr *backenderr.DomainError
				require.ErrorAs(t, err, &domainErr)
				assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
				return
			}
			assert.NoError(t, err)
		})
	}
	assert.Error(t, validateImportFileID("", "/leads.csv"), "an empty workspace never matches")
}

func TestEnqueueImportJob_RejectsFileFromAnotherWorkspace(t *testing.T) {
	s := &service{
		config: &entities.Config{},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:   &nopRepo{},
	}

	_, err := s.EnqueueImportJob(context.Background(), &requests.CreateImportRequest{
		FileID:         "22222222-2222-4222-8222-222222222222/24/01/02/ab12_leads.csv",
		WorkspaceID:    "11111111-1111-4111-8111-111111111111",
		ColumnMappings: []requests.ColumnMapping{{CSVColumn: "a"}},
	}, "user-1")

	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
}

// ---- A4: organization access ----

const (
	orgInScope  = "org-in"
	orgOutScope = "org-out"
)

// orgRepo gives user-1 one workspace in orgInScope with a configurable role.
type orgRepo struct {
	nopRepo
	role    models.WorkspaceRole
	updated bool
}

func (r *orgRepo) GetAllWorkspacesByUserId(ctx context.Context, userID string) ([]models.Workspace, error) {
	return []models.Workspace{{ID: "ws-in", OrgID: orgInScope}}, nil
}

func (r *orgRepo) GetWorkspaceMemberRolesByWorkspaceIDs(ctx context.Context, userID string, workspaceIDs []string) (map[string]models.WorkspaceRole, error) {
	roles := map[string]models.WorkspaceRole{}
	for _, id := range workspaceIDs {
		if id == "ws-in" {
			roles[id] = r.role
		}
	}
	return roles, nil
}

func (r *orgRepo) GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error) {
	return &models.Organization{ID: id, Name: "Acme"}, nil
}

func (r *orgRepo) UpdateOrganization(ctx context.Context, id string, updates map[string]interface{}) (*models.Organization, error) {
	r.updated = true
	return &models.Organization{ID: id}, nil
}

func newOrgService(repo *orgRepo) *service {
	return &service{
		config: &entities.Config{},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:   repo,
	}
}

func TestGetOrganizationByID_RequiresMembershipInOrganization(t *testing.T) {
	s := newOrgService(&orgRepo{role: models.WorkspaceRoleViewer})

	org, err := s.GetOrganizationByID(context.Background(), "user-1", orgInScope)
	require.NoError(t, err)
	assert.Equal(t, orgInScope, org.ID)

	org, err = s.GetOrganizationByID(context.Background(), "user-1", orgOutScope)
	require.Error(t, err)
	assert.Nil(t, org)
	assert.Contains(t, err.Error(), "not found", "a non-member gets the same answer as for a missing organization")
}

func TestUpdateOrganization_NeedsOwnerOrAdmin(t *testing.T) {
	req := &requests.UpdateOrganizationRequest{Name: "New name"}

	for _, role := range []models.WorkspaceRole{models.WorkspaceRoleViewer, models.WorkspaceRoleEditor} {
		repo := &orgRepo{role: role}
		_, err := newOrgService(repo).UpdateOrganization(context.Background(), "user-1", orgInScope, req)
		var domainErr *backenderr.DomainError
		require.ErrorAs(t, err, &domainErr, "role %s", role)
		assert.Equal(t, http.StatusForbidden, domainErr.StatusCode)
		assert.False(t, repo.updated, "role %s must not change the organization", role)
	}

	for _, role := range []models.WorkspaceRole{models.WorkspaceRoleAdmin, models.WorkspaceRoleOwner} {
		repo := &orgRepo{role: role}
		_, err := newOrgService(repo).UpdateOrganization(context.Background(), "user-1", orgInScope, req)
		require.NoError(t, err, "role %s", role)
		assert.True(t, repo.updated)
	}

	repo := &orgRepo{role: models.WorkspaceRoleOwner}
	_, err := newOrgService(repo).UpdateOrganization(context.Background(), "user-1", orgOutScope, req)
	require.Error(t, err)
	assert.False(t, repo.updated, "an owner elsewhere has no rights over this organization")
}

// ---- A5: prompt lookups are workspace scoped ----

// promptRepo has one prompt visible to richAPIGateWS only.
type promptRepo struct {
	nopRepo
}

func (r *promptRepo) GetPromptByID(ctx context.Context, workspaceID, texauWorkspaceID, promptID string) (*models.Prompt, error) {
	if workspaceID == richAPIGateWS && promptID == "prompt-1" {
		return &models.Prompt{ID: promptID, UserPrompt: "hi"}, nil
	}
	return nil, errors.New("prompt not found")
}

func TestPromptLookups_AreScopedToWorkspace(t *testing.T) {
	repo := &promptRepo{}
	s := &service{
		config: &entities.Config{TexauWorkspaceID: richAPIGateSystemWS},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:   repo,
	}
	promptID := "prompt-1"

	_, _, err := s.prepareAIColumnFromPrompt(context.Background(), "other-workspace", promptID, nil, nil, nil)
	require.Error(t, err, "a prompt of another workspace must not resolve")

	err = s.validateAIColumnCreate(context.Background(), richAPIGateTableID, "other-workspace", &requests.CreateColumnRequest{PromptID: &promptID})
	require.Error(t, err)

	err = s.validateAIColumnCreate(context.Background(), richAPIGateTableID, richAPIGateWS, &requests.CreateColumnRequest{
		PromptID:        &promptID,
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{}},
	})
	require.NoError(t, err, "the workspace's own prompt still resolves")
}

func TestTestAI_PromptIDResolvesOnlyInCallersWorkspace(t *testing.T) {
	s := &service{
		config: &entities.Config{TexauWorkspaceID: richAPIGateSystemWS},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:   &promptRepo{},
	}

	resp, err := s.TestAI(context.Background(), "other-workspace", "", &requests.TestAIRequest{PromptID: "prompt-1"})

	require.Error(t, err, "another workspace's prompt must not be executed")
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to get prompt")
}
