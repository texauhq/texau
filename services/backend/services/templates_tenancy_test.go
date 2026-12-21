package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// =============================================================
// templateTenancyMockRepo — serves one template and records whether the
// destructive repository call was reached.
// =============================================================

type templateTenancyMockRepo struct {
	nopRepo

	template      *models.TableTemplate
	previewTable  *models.TableInstance
	deleteCalled  bool
	deleteWSID    string
	cloneExecuted bool
}

func (m *templateTenancyMockRepo) GetPreviewTableByTemplateID(ctx context.Context, templateID string) (*models.TableInstance, error) {
	if m.previewTable != nil {
		return m.previewTable, nil
	}
	return nil, errors.New("not found")
}

func (m *templateTenancyMockRepo) GetTableByIDWithColumns(ctx context.Context, id, workspaceID string) (*models.TableInstance, error) {
	if m.previewTable != nil && m.previewTable.ID == id {
		return m.previewTable, nil
	}
	return nil, errors.New("table not found")
}

func (m *templateTenancyMockRepo) GetTemplateByID(ctx context.Context, id string) (*models.TableTemplate, error) {
	return m.template, nil
}

func (m *templateTenancyMockRepo) DeleteTemplate(ctx context.Context, templateID string, userID string, workspaceID string) error {
	m.deleteCalled = true
	m.deleteWSID = workspaceID
	return nil
}

func (m *templateTenancyMockRepo) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, OrgID: "org-attacker"}, nil
}

func (m *templateTenancyMockRepo) ValidateCloneRequest(ctx context.Context, templateID, tableInstanceID, orgID, workspaceID, userID string) error {
	return nil
}

func (m *templateTenancyMockRepo) GenerateCloneSQL(ctx context.Context, tmpl *models.TableTemplate, tableInstanceID, orgID, workspaceID, userID, texauWorkspaceID string) (string, []string, error) {
	return "SELECT 1", nil, nil
}

func (m *templateTenancyMockRepo) ExecuteRawSQL(ctx context.Context, sql string) error {
	m.cloneExecuted = true
	return nil
}

func (m *templateTenancyMockRepo) CreateWorkbook(ctx context.Context, wb *models.Workbook) error {
	wb.ID = "wb-generated"
	return nil
}

func (m *templateTenancyMockRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	return &models.WorkspaceEntitlement{TotalLiveTables: 1000}, nil
}

var _ data.RepositoryManager = (*templateTenancyMockRepo)(nil)

func newTemplateTenancyService(repo *templateTenancyMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger, repo: repo, config: &entities.Config{}}
}

func victimTemplate() *models.TableTemplate {
	victimWS := "ws-victim"
	return &models.TableTemplate{
		ID:           "tmpl-1",
		TemplateName: "Victim Playbook",
		IsActive:     true,
		IsPublic:     false,
		WorkspaceID:  &victimWS,
	}
}

// TC-TT400: GetTemplateByID must not return a private template that belongs to another
// workspace.
func TestTCTT400_GetTemplateByIDRejectsOtherWorkspace(t *testing.T) {
	repo := &templateTenancyMockRepo{template: victimTemplate()}
	svc := newTemplateTenancyService(repo)

	resp, err := svc.GetTemplateByID(context.Background(), "user-attacker", "ws-attacker", "tmpl-1")

	require.Error(t, err)
	assert.Nil(t, resp)
}

// TC-TT401: public catalogue templates stay readable from any workspace.
func TestTCTT401_GetTemplateByIDAllowsPublicTemplate(t *testing.T) {
	template := victimTemplate()
	template.IsPublic = true

	repo := &templateTenancyMockRepo{template: template}
	svc := newTemplateTenancyService(repo)

	resp, err := svc.GetTemplateByID(context.Background(), "user-attacker", "ws-attacker", "tmpl-1")

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "tmpl-1", resp.ID)
}

// TC-TT402: templates owned by the calling workspace remain readable.
func TestTCTT402_GetTemplateByIDAllowsOwnWorkspace(t *testing.T) {
	repo := &templateTenancyMockRepo{template: victimTemplate()}
	svc := newTemplateTenancyService(repo)

	resp, err := svc.GetTemplateByID(context.Background(), "user-1", "ws-victim", "tmpl-1")

	require.NoError(t, err)
	require.NotNil(t, resp)
}

// TC-TT403: DeleteTemplate must refuse a template owned by another workspace and must not
// reach the repository.
func TestTCTT403_DeleteTemplateRejectsOtherWorkspace(t *testing.T) {
	repo := &templateTenancyMockRepo{template: victimTemplate()}
	svc := newTemplateTenancyService(repo)

	err := svc.DeleteTemplate(context.Background(), "user-attacker", "tmpl-1", "ws-attacker")

	require.Error(t, err)
	assert.False(t, repo.deleteCalled, "repository delete must not be reached for another workspace's template")
}

// TC-TT404: the owning workspace can still delete its own template.
func TestTCTT404_DeleteTemplateAllowsOwnWorkspace(t *testing.T) {
	repo := &templateTenancyMockRepo{template: victimTemplate()}
	svc := newTemplateTenancyService(repo)

	err := svc.DeleteTemplate(context.Background(), "user-1", "tmpl-1", "ws-victim")

	require.NoError(t, err)
	assert.True(t, repo.deleteCalled)
	assert.Equal(t, "ws-victim", repo.deleteWSID)
}

// TC-TT405: CloneTemplateToWorkflow must refuse to instantiate another workspace's private
// template.
func TestTCTT405_CloneTemplateRejectsOtherWorkspaceSource(t *testing.T) {
	repo := &templateTenancyMockRepo{template: victimTemplate()}
	svc := newTemplateTenancyService(repo)

	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-attacker", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-attacker",
	})

	require.Error(t, err)
	assert.Nil(t, resp)
	assert.False(t, repo.cloneExecuted, "clone SQL must not run for another workspace's template")
}

// TC-TT406: cloning a public template into the caller's own workspace still works.
func TestTCTT406_CloneTemplateAllowsPublicSource(t *testing.T) {
	template := victimTemplate()
	template.IsPublic = true

	repo := &templateTenancyMockRepo{template: template}
	svc := newTemplateTenancyService(repo)

	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-attacker", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-attacker",
	})

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, repo.cloneExecuted)
}

// TC-TT406: GetTemplatePreview must not expose a private template from another workspace.
// It must refuse before it reads preview rows or triggers a preview refresh.
func TestTCTT406_GetTemplatePreviewRejectsOtherWorkspace(t *testing.T) {
	repo := &templateTenancyMockRepo{template: victimTemplate()}
	svc := newTemplateTenancyService(repo)

	resp, err := svc.GetTemplatePreview(context.Background(), "user-attacker", "ws-attacker", "tmpl-1")

	require.Error(t, err)
	assert.Nil(t, resp)
}

// M6: another workspace's private template gets the same "not found" as a template that does
// not exist, before clone validation runs: its error would tell whether the template exists
// and what state it is in.
func TestCloneTemplate_VisibilityBeforeValidation(t *testing.T) {
	validated := false
	repo := &cloneTemplateMockRepo{
		getTemplateByIDFn: func(_ context.Context, id string) (*models.TableTemplate, error) {
			other := "ws-victim"
			return &models.TableTemplate{ID: id, IsActive: false, WorkspaceID: &other}, nil
		},
		validateCloneReqFn: func(_ context.Context, _, _, _, _, _ string) error {
			validated = true
			return errors.New("template is inactive")
		},
	}
	svc := newCloneTemplateTestService(repo)
	_, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{WorkspaceID: "ws-attacker"})
	require.Error(t, err)
	assert.False(t, validated, "validation must not run for a template the workspace cannot see")
	assert.NotContains(t, err.Error(), "inactive")

	missing := &cloneTemplateMockRepo{getTemplateByIDFn: func(context.Context, string) (*models.TableTemplate, error) {
		return nil, errors.New("record not found")
	}}
	_, missingErr := newCloneTemplateTestService(missing).CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{WorkspaceID: "ws-attacker"})
	require.Error(t, missingErr)
	assert.Equal(t, missingErr.Error(), err.Error(), "invisible and missing templates look the same")
}

func TestGetTemplatePreview_RedactsHTTPHeadersAndCurlCommand(t *testing.T) {
	wsID := "ws-1"
	previewTable := &models.TableInstance{
		ID:          "tbl-preview-1",
		WorkspaceID: wsID,
		Columns: []models.TableColumn{
			{
				ID:         "col-http-1",
				ColumnName: "http_col",
				ColumnType: "processor",
				ProcessorConfig: map[string]interface{}{
					"http_endpoint": map[string]interface{}{
						"url":          "https://api.example.com/enrich",
						"method":       "POST",
						"curl_command": "curl -H 'Authorization: Bearer template-secret' https://api.example.com/enrich",
						"headers": map[string]interface{}{
							"Authorization": "Bearer template-secret",
							"X-Ref":         "{{col-1}}",
						},
					},
				},
			},
		},
	}
	repo := &templateTenancyMockRepo{
		template: &models.TableTemplate{
			ID:          "tmpl-1",
			IsActive:    true,
			IsPublic:    true,
			WorkspaceID: &wsID,
		},
		previewTable: previewTable,
	}
	svc := newTemplateTenancyService(repo)

	resp, err := svc.GetTemplatePreview(context.Background(), "user-viewer", wsID, "tmpl-1")
	require.NoError(t, err)
	require.Len(t, resp.Columns, 1)

	ep := resp.Columns[0].ProcessorConfig["http_endpoint"].(map[string]interface{})
	assert.NotContains(t, ep, "curl_command")
	assert.NotContains(t, ep, "Curl_Command")
	headers := ep["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", headers["Authorization"])
	assert.Equal(t, "{{col-1}}", headers["X-Ref"])
}

// finderCloneRepo knows the RichAPI email finder as an action a token may run.
type finderCloneRepo struct{ templateTenancyMockRepo }

func (r *finderCloneRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	return &models.ActionRegistry{ID: id, IsActive: true}, nil
}

func (r *finderCloneRepo) GetActionsByIDs(_ context.Context, ids []string) ([]models.ActionRegistry, error) {
	out := []models.ActionRegistry{}
	for _, id := range ids {
		out = append(out, models.ActionRegistry{ID: id, IsActive: true, Categories: models.StringArray{"enrichment"}})
	}
	return out, nil
}

// On hosted the clone turns a standalone email finder into the Work Email Finder waterfall,
// which a token may not create: the token guard has to judge the rewritten columns.
func TestCloneTemplate_TokenGuardSeesWorkEmailWaterfall(t *testing.T) {
	template := victimTemplate()
	template.IsPublic = true
	template.Nodes = `[{"id":"work_email","type":"processor","column_config":{"action_id":"` + richAPIEmailFinderLinkedinActionID + `","input_mapping":{"linkedin_url":"linkedin_url"},"output_mapping":{"email":"work_email"}}}]`
	repo := &finderCloneRepo{templateTenancyMockRepo{template: template}}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	cfg := &entities.Config{}
	cfg.Features.PlatformProvidersEnabled = true
	svc := &service{logger: logger, repo: repo, config: cfg}

	_, err := svc.CloneTemplateToWorkflow(agentCtx(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{WorkspaceID: "ws-attacker"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "waterfall_template")
	assert.False(t, repo.cloneExecuted, "a token must not get a waterfall through a template")
}
