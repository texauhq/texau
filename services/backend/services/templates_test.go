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
// cloneTemplateMockRepo — embeds nopRepo; overrides methods used by CloneTemplateToWorkflow
// =============================================================

type cloneTemplateMockRepo struct {
	nopRepo

	getWorkspaceByIDFn        func(ctx context.Context, workspaceID string) (*models.Workspace, error)
	validateCloneReqFn        func(ctx context.Context, templateID, tableInstanceID, orgID, workspaceID, userID string) error
	getTemplateByIDFn         func(ctx context.Context, id string) (*models.TableTemplate, error)
	generateCloneSQLFn        func(ctx context.Context, tmpl *models.TableTemplate, tableInstanceID, orgID, workspaceID, userID, texauWorkspaceID string) (string, []string, error)
	executeRawSQLFn           func(ctx context.Context, sql string) error
	createWorkbookFn          func(ctx context.Context, wb *models.Workbook) error
	updateTableFn             func(ctx context.Context, id, workspaceID string, updates map[string]interface{}) error
	getWorkspaceEntitlementFn func(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error)
}

func (m *cloneTemplateMockRepo) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	if m.getWorkspaceByIDFn != nil {
		return m.getWorkspaceByIDFn(ctx, workspaceID)
	}
	return &models.Workspace{OrgID: "org-1"}, nil
}

func (m *cloneTemplateMockRepo) ValidateCloneRequest(ctx context.Context, templateID, tableInstanceID, orgID, workspaceID, userID string) error {
	if m.validateCloneReqFn != nil {
		return m.validateCloneReqFn(ctx, templateID, tableInstanceID, orgID, workspaceID, userID)
	}
	return nil
}

func (m *cloneTemplateMockRepo) GetTemplateByID(ctx context.Context, id string) (*models.TableTemplate, error) {
	if m.getTemplateByIDFn != nil {
		return m.getTemplateByIDFn(ctx, id)
	}
	workspaceID := "ws-1"
	return &models.TableTemplate{ID: id, TemplateName: "Test Template", IsActive: true, WorkspaceID: &workspaceID}, nil
}

func (m *cloneTemplateMockRepo) GenerateCloneSQL(ctx context.Context, tmpl *models.TableTemplate, tableInstanceID, orgID, workspaceID, userID, texauWorkspaceID string) (string, []string, error) {
	if m.generateCloneSQLFn != nil {
		return m.generateCloneSQLFn(ctx, tmpl, tableInstanceID, orgID, workspaceID, userID, texauWorkspaceID)
	}
	return "SELECT 1", nil, nil
}

func (m *cloneTemplateMockRepo) ExecuteRawSQL(ctx context.Context, sql string) error {
	if m.executeRawSQLFn != nil {
		return m.executeRawSQLFn(ctx, sql)
	}
	return nil
}

func (m *cloneTemplateMockRepo) CreateWorkbook(ctx context.Context, wb *models.Workbook) error {
	if m.createWorkbookFn != nil {
		return m.createWorkbookFn(ctx, wb)
	}
	wb.ID = "wb-generated"
	return nil
}

func (m *cloneTemplateMockRepo) UpdateTable(ctx context.Context, id, workspaceID string, updates map[string]interface{}) error {
	if m.updateTableFn != nil {
		return m.updateTableFn(ctx, id, workspaceID, updates)
	}
	return nil
}

// GetWorkspaceEntitlement returns a generous entitlement so CheckTableQuota never blocks
// tests that are exercising unrelated failure paths. nopRepo returns nil which panics
// when the quota code dereferences the pointer.
func (m *cloneTemplateMockRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	if m.getWorkspaceEntitlementFn != nil {
		return m.getWorkspaceEntitlementFn(ctx, workspaceID)
	}
	return &models.WorkspaceEntitlement{TotalLiveTables: 1000}, nil
}

// Satisfy data.RepositoryManager — needed because the interface is large.
var _ data.RepositoryManager = (*cloneTemplateMockRepo)(nil)

func newCloneTemplateTestService(repo *cloneTemplateMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger, repo: repo, config: &entities.Config{}}
}

// =============================================================
// CloneTemplateToWorkflow tests
// =============================================================

// TestTCT001 — empty templateID returns an error immediately.
func TestTCT001_EmptyTemplateIDReturnsError(t *testing.T) {
	svc := newCloneTemplateTestService(&cloneTemplateMockRepo{})
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "template ID is required")
}

// TestTCT002 — GetWorkspaceByID failure propagates.
func TestTCT002_GetWorkspaceByIDError(t *testing.T) {
	repo := &cloneTemplateMockRepo{
		getWorkspaceByIDFn: func(_ context.Context, _ string) (*models.Workspace, error) {
			return nil, errors.New("workspace not found")
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to get workspace")
}

// TestTCT003 — ValidateCloneRequest failure propagates.
func TestTCT003_ValidateCloneRequestError(t *testing.T) {
	repo := &cloneTemplateMockRepo{
		validateCloneReqFn: func(_ context.Context, _, _, _, _, _ string) error {
			return errors.New("template is inactive")
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "Validation failed")
}

// TestTCT004 — GenerateCloneSQL failure propagates.
func TestTCT004_GenerateCloneSQLError(t *testing.T) {
	repo := &cloneTemplateMockRepo{
		generateCloneSQLFn: func(_ context.Context, _ *models.TableTemplate, _, _, _, _, _ string) (string, []string, error) {
			return "", nil, errors.New("sql generation failed")
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to generate clone SQL")
}

// TestTCT005 — ExecuteRawSQL failure propagates.
func TestTCT005_ExecuteRawSQLError(t *testing.T) {
	repo := &cloneTemplateMockRepo{
		executeRawSQLFn: func(_ context.Context, _ string) error {
			return errors.New("transaction failed")
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to execute clone SQL")
}

// TestTCT006 — CreateWorkbook failure propagates.
func TestTCT006_CreateWorkbookError(t *testing.T) {
	repo := &cloneTemplateMockRepo{
		createWorkbookFn: func(_ context.Context, _ *models.Workbook) error {
			return errors.New("db error")
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to create workbook")
}

// TestTCT007 — UpdateTable failure propagates.
func TestTCT007_UpdateTableError(t *testing.T) {
	repo := &cloneTemplateMockRepo{
		updateTableFn: func(_ context.Context, _, _ string, _ map[string]interface{}) error {
			return errors.New("update failed")
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to link table to workbook")
}

// TestTCT008 — happy path returns both TableInstanceID and WorkbookID.
func TestTCT008_SuccessReturnsBothIDs(t *testing.T) {
	var capturedWorkbook *models.Workbook
	var capturedUpdateID string
	var capturedUpdates map[string]interface{}

	repo := &cloneTemplateMockRepo{
		createWorkbookFn: func(_ context.Context, wb *models.Workbook) error {
			capturedWorkbook = wb
			wb.ID = "wb-123"
			return nil
		},
		updateTableFn: func(_ context.Context, id, _ string, updates map[string]interface{}) error {
			capturedUpdateID = id
			capturedUpdates = updates
			return nil
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	assert.NotEmpty(t, resp.TableInstanceID, "table_instance_id must be set")
	assert.Equal(t, "wb-123", resp.WorkbookID, "workbook_id must match created workbook")

	// Workbook should inherit the template name when req.Name is nil
	assert.Equal(t, "Test Template", capturedWorkbook.Name)
	assert.Equal(t, "ws-1", capturedWorkbook.WorkspaceID)

	// UpdateTable must target the cloned table and set workbookId
	assert.Equal(t, resp.TableInstanceID, capturedUpdateID)
	assert.Equal(t, "wb-123", capturedUpdates["workbookId"])
}

// TestTCT009 — req.Name overrides template name for workbook.
func TestTCT009_ReqNameOverridesTemplateName(t *testing.T) {
	var capturedWorkbook *models.Workbook

	customName := "My Custom Workbook"
	repo := &cloneTemplateMockRepo{
		createWorkbookFn: func(_ context.Context, wb *models.Workbook) error {
			capturedWorkbook = wb
			wb.ID = "wb-456"
			return nil
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
		Name:        &customName,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	assert.Equal(t, customName, capturedWorkbook.Name)
	assert.Equal(t, "wb-456", resp.WorkbookID)
}

// TestTCT010 — description is passed through to the workbook.
func TestTCT010_DescriptionPassedToWorkbook(t *testing.T) {
	var capturedWorkbook *models.Workbook

	desc := "Enrichment workflow for leads"
	repo := &cloneTemplateMockRepo{
		createWorkbookFn: func(_ context.Context, wb *models.Workbook) error {
			capturedWorkbook = wb
			wb.ID = "wb-789"
			return nil
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: "ws-1",
		Description: &desc,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	require.NotNil(t, capturedWorkbook.Description)
	assert.Equal(t, desc, *capturedWorkbook.Description)
	assert.Equal(t, "wb-789", resp.WorkbookID)
}

// TestTCT011 — template with sampleRows inserts up to 5 rows, enforces capped quota, and returns SampleRows > 0.
func TestTCT011_SampleRowsCappedAtFiveAndReturned(t *testing.T) {
	wsID := "ws-1"
	maxRows := 5
	repo := &cloneTemplateMockRepo{
		getTemplateByIDFn: func(_ context.Context, id string) (*models.TableTemplate, error) {
			return &models.TableTemplate{
				ID:           id,
				TemplateName: "Sampled Template",
				IsActive:     true,
				WorkspaceID:  &wsID,
				SampleRows: `[
					{"name":"Row 1"},{"name":"Row 2"},{"name":"Row 3"},
					{"name":"Row 4"},{"name":"Row 5"},{"name":"Row 6"},{"name":"Row 7"}
				]`,
			}, nil
		},
		generateCloneSQLFn: func(_ context.Context, _ *models.TableTemplate, _, _, _, _, _ string) (string, []string, error) {
			return "SELECT 1", []string{"r1", "r2", "r3", "r4", "r5"}, nil
		},
		getWorkspaceEntitlementFn: func(_ context.Context, _ string) (*models.WorkspaceEntitlement, error) {
			return &models.WorkspaceEntitlement{TotalLiveTables: 1000, MaxWorkspaceRows: &maxRows}, nil
		},
	}
	svc := newCloneTemplateTestService(repo)
	resp, err := svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: wsID,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 5, resp.SampleRows)
	assert.Greater(t, resp.SampleRows, 0)

	// When workspace row cap is 4, cloning a template with 7 sampleRows (capped at 5) must fail CheckRowLimit.
	maxRows = 4
	_, err = svc.CloneTemplateToWorkflow(context.Background(), "user-1", "tmpl-1", &requests.CloneTemplateRequest{
		WorkspaceID: wsID,
	})
	var rowLimitErr *RowLimitError
	require.ErrorAs(t, err, &rowLimitErr)
	assert.Contains(t, rowLimitErr.Message, "adding 5 rows")
}

// =============================================================

func TestValidateTemplateMetadataInput_CreditCostEstimate(t *testing.T) {
	svc := &service{}

	t.Run("accepts max value", func(t *testing.T) {
		value := 10_000_000
		req := &requests.UpdateTemplateMetadataRequest{
			CreditCostEstimate: &value,
		}

		err := svc.validateTemplateMetadataInput(req)
		require.NoError(t, err)
	})

	t.Run("rejects above max value", func(t *testing.T) {
		value := 10_000_001
		req := &requests.UpdateTemplateMetadataRequest{
			CreditCostEstimate: &value,
		}

		err := svc.validateTemplateMetadataInput(req)
		require.EqualError(t, err, "creditCostEstimate cannot exceed 10000000")
	})

	t.Run("rejects negative value", func(t *testing.T) {
		value := -1
		req := &requests.UpdateTemplateMetadataRequest{
			CreditCostEstimate: &value,
		}

		err := svc.validateTemplateMetadataInput(req)
		require.EqualError(t, err, "creditCostEstimate must be non-negative")
	})
}
