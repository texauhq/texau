package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// =============================================================
// workbookMockRepo — embeds nopRepo; only overrides workbook methods
// =============================================================

type workbookMockRepo struct {
	nopRepo

	createWorkbookFn                  func(ctx context.Context, workbook *models.Workbook) error
	getWorkbookByIDFn                 func(ctx context.Context, id, wsID string) (*models.Workbook, error)
	getWorkbooksByIDsFn               func(ctx context.Context, ids []string, wsID string) ([]models.Workbook, error)
	bulkDeleteWorkbooksFn             func(ctx context.Context, ids []string, wsID string) error
	getWorkbookWithTables             func(ctx context.Context, id, wsID string) (*models.Workbook, error)
	getWorkspaceWorkbooks             func(ctx context.Context, wsID string, page, limit int, search, sortBy, sortOrder string, favoriteIDs []string) ([]models.Workbook, int64, error)
	updateWorkbookFn                  func(ctx context.Context, id, wsID string, updates map[string]interface{}) (*models.Workbook, error)
	deleteWorkbookFn                  func(ctx context.Context, id, wsID string) error
	reorderWorkbookFn                 func(ctx context.Context, id string, orders []requests.WorkbookTableOrder) error
	getTablesInWorkbook               func(ctx context.Context, id string) ([]models.TableInstance, error)
	createTableFn                     func(ctx context.Context, t *models.TableInstance) error
	getFavoriteItemIDsFn              func(ctx context.Context, userID, workspaceID string, itemType models.FavoriteItemType) ([]string, error)
	getFavoritesByItemIDsFn           func(ctx context.Context, userID, workspaceID string, itemType models.FavoriteItemType, itemIDs []string) (map[string]bool, error)
	getTableRowAndColumnCountsFn      func(ctx context.Context, tableIDs []string) (map[string]map[string]int, error)
	getSchedulerStatusByTableIDsFn    func(ctx context.Context, tableIDs []string) (map[string]bool, error)
	getWebhookStatusByTableIDsFn      func(ctx context.Context, tableIDs []string) (map[string]bool, error)
	getWorkspaceEntitlementFn         func(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error)
	getWorkbookMemberFn               func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error)
	lockWorkbookForUpdateFn           func(ctx context.Context, wbID, wsID string) (*models.Workbook, error)
	countWorkbookMembersFn            func(ctx context.Context, wbID string) (int64, error)
	listWorkbookMembersFn             func(ctx context.Context, wbID, wsID string) ([]models.WorkbookMember, error)
	upsertWorkbookMemberFn            func(ctx context.Context, member *models.WorkbookMember) error
	deleteWorkbookMemberFn            func(ctx context.Context, wbID, wsID, userID string) error
	getWorkspaceMemberFn              func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, error)
	getWorkspaceMemberWithWorkspaceFn func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error)
	getWorkspaceByIDFn                func(ctx context.Context, wsID string) (*models.Workspace, error)
	getAllTableColumnsFn              func(ctx context.Context, tableID, wsID string) ([]models.TableColumn, error)
	createTableColumnFn               func(ctx context.Context, col *models.TableColumn) error

	// webhooksByTable feeds GetWebhooksByTableID; calls records webhook deletes and workbook deletes in order.
	webhooksByTable map[string][]models.WebhookConfig
	calls           []string
}

func (m *workbookMockRepo) GetWebhooksByTableID(ctx context.Context, tableID string) ([]models.WebhookConfig, error) {
	return m.webhooksByTable[tableID], nil
}
func (m *workbookMockRepo) GetWebhookByID(ctx context.Context, wsID, webhookID string) (*models.WebhookConfig, error) {
	for _, list := range m.webhooksByTable {
		for i := range list {
			if list[i].ID == webhookID && list[i].WorkspaceID == wsID {
				return &list[i], nil
			}
		}
	}
	return nil, errors.New("webhook not found")
}
func (m *workbookMockRepo) DeleteWebhookConfig(ctx context.Context, webhookID, wsID string) error {
	for _, list := range m.webhooksByTable {
		for i := range list {
			if list[i].ID == webhookID && list[i].WorkspaceID == wsID {
				m.calls = append(m.calls, "webhook:"+webhookID)
				return nil
			}
		}
	}
	return errors.New("webhook not found")
}

func (m *workbookMockRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	if m.getWorkspaceEntitlementFn != nil {
		return m.getWorkspaceEntitlementFn(ctx, workspaceID)
	}
	return m.nopRepo.GetWorkspaceEntitlement(ctx, workspaceID)
}

func (m *workbookMockRepo) LockWorkbookForUpdate(ctx context.Context, wbID, wsID string) (*models.Workbook, error) {
	if m.lockWorkbookForUpdateFn != nil {
		return m.lockWorkbookForUpdateFn(ctx, wbID, wsID)
	}
	return &models.Workbook{ID: wbID, WorkspaceID: wsID}, nil
}

func (m *workbookMockRepo) GetWorkbookMember(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
	if m.getWorkbookMemberFn != nil {
		return m.getWorkbookMemberFn(ctx, wbID, userID)
	}
	return nil, nil
}
func (m *workbookMockRepo) CountWorkbookMembers(ctx context.Context, wbID string) (int64, error) {
	if m.countWorkbookMembersFn != nil {
		return m.countWorkbookMembersFn(ctx, wbID)
	}
	return 0, nil
}
func (m *workbookMockRepo) ListWorkbookMembers(ctx context.Context, wbID, wsID string) ([]models.WorkbookMember, error) {
	if m.listWorkbookMembersFn != nil {
		return m.listWorkbookMembersFn(ctx, wbID, wsID)
	}
	return nil, nil
}
func (m *workbookMockRepo) UpsertWorkbookMember(ctx context.Context, member *models.WorkbookMember) error {
	if m.upsertWorkbookMemberFn != nil {
		return m.upsertWorkbookMemberFn(ctx, member)
	}
	return nil
}
func (m *workbookMockRepo) DeleteWorkbookMember(ctx context.Context, wbID, wsID, userID string) error {
	if m.deleteWorkbookMemberFn != nil {
		return m.deleteWorkbookMemberFn(ctx, wbID, wsID, userID)
	}
	return nil
}
func (m *workbookMockRepo) GetWorkspaceMember(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
	if m.getWorkspaceMemberFn != nil {
		return m.getWorkspaceMemberFn(ctx, wsID, userID)
	}
	return nil, nil
}
func (m *workbookMockRepo) GetWorkspaceMemberWithWorkspace(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error) {
	if m.getWorkspaceMemberWithWorkspaceFn != nil {
		return m.getWorkspaceMemberWithWorkspaceFn(ctx, wsID, userID)
	}
	return nil, "", nil
}
func (m *workbookMockRepo) GetWorkspaceByID(ctx context.Context, wsID string) (*models.Workspace, error) {
	if m.getWorkspaceByIDFn != nil {
		return m.getWorkspaceByIDFn(ctx, wsID)
	}
	return nil, nil
}
func (m *workbookMockRepo) GetAllTableColumns(ctx context.Context, tableID, wsID string, filters *data.ColumnFilters) ([]models.TableColumn, error) {
	if m.getAllTableColumnsFn != nil {
		return m.getAllTableColumnsFn(ctx, tableID, wsID)
	}
	return m.nopRepo.GetAllTableColumns(ctx, tableID, wsID, filters)
}
func (m *workbookMockRepo) CreateTableColumn(ctx context.Context, col *models.TableColumn) error {
	if m.createTableColumnFn != nil {
		return m.createTableColumnFn(ctx, col)
	}
	return nil
}

func (m *workbookMockRepo) CreateWorkbook(ctx context.Context, wb *models.Workbook) error {
	if m.createWorkbookFn != nil {
		return m.createWorkbookFn(ctx, wb)
	}
	return nil
}
func (m *workbookMockRepo) GetWorkbookByID(ctx context.Context, id, wsID string) (*models.Workbook, error) {
	if m.getWorkbookByIDFn != nil {
		return m.getWorkbookByIDFn(ctx, id, wsID)
	}
	return nil, errors.New("not stubbed: GetWorkbookByID")
}
func (m *workbookMockRepo) GetWorkbooksByIDs(ctx context.Context, ids []string, wsID string) ([]models.Workbook, error) {
	if m.getWorkbooksByIDsFn != nil {
		return m.getWorkbooksByIDsFn(ctx, ids, wsID)
	}
	return nil, errors.New("not stubbed: GetWorkbooksByIDs")
}
func (m *workbookMockRepo) BulkDeleteWorkbooks(ctx context.Context, ids []string, wsID string) ([]string, error) {
	m.calls = append(m.calls, "bulkDelete")
	if m.bulkDeleteWorkbooksFn != nil {
		return nil, m.bulkDeleteWorkbooksFn(ctx, ids, wsID)
	}
	return nil, nil
}
func (m *workbookMockRepo) GetWorkbookWithTables(ctx context.Context, id, wsID string) (*models.Workbook, error) {
	if m.getWorkbookWithTables != nil {
		return m.getWorkbookWithTables(ctx, id, wsID)
	}
	return nil, errors.New("not stubbed: GetWorkbookWithTables")
}
func (m *workbookMockRepo) GetWorkspaceWorkbooks(ctx context.Context, wsID string, page, limit int, search, sortBy, sortOrder string, favoriteIDs []string) ([]models.Workbook, int64, error) {
	if m.getWorkspaceWorkbooks != nil {
		return m.getWorkspaceWorkbooks(ctx, wsID, page, limit, search, sortBy, sortOrder, favoriteIDs)
	}
	return nil, 0, errors.New("not stubbed: GetWorkspaceWorkbooks")
}
func (m *workbookMockRepo) GetFavoriteItemIDs(ctx context.Context, userID, workspaceID string, itemType models.FavoriteItemType) ([]string, error) {
	if m.getFavoriteItemIDsFn != nil {
		return m.getFavoriteItemIDsFn(ctx, userID, workspaceID, itemType)
	}
	return nil, nil
}
func (m *workbookMockRepo) GetFavoritesByItemIDs(ctx context.Context, userID, workspaceID string, itemType models.FavoriteItemType, itemIDs []string) (map[string]bool, error) {
	if m.getFavoritesByItemIDsFn != nil {
		return m.getFavoritesByItemIDsFn(ctx, userID, workspaceID, itemType, itemIDs)
	}
	return nil, nil
}
func (m *workbookMockRepo) UpdateWorkbook(ctx context.Context, id, wsID string, updates map[string]interface{}) (*models.Workbook, error) {
	if m.updateWorkbookFn != nil {
		return m.updateWorkbookFn(ctx, id, wsID, updates)
	}
	return nil, errors.New("not stubbed: UpdateWorkbook")
}
func (m *workbookMockRepo) DeleteWorkbook(ctx context.Context, id, wsID string) ([]string, error) {
	m.calls = append(m.calls, "deleteWorkbook")
	if m.deleteWorkbookFn != nil {
		return nil, m.deleteWorkbookFn(ctx, id, wsID)
	}
	return nil, nil
}
func (m *workbookMockRepo) ReorderWorkbookTables(ctx context.Context, id string, orders []requests.WorkbookTableOrder) error {
	if m.reorderWorkbookFn != nil {
		return m.reorderWorkbookFn(ctx, id, orders)
	}
	return nil
}
func (m *workbookMockRepo) GetTablesInWorkbook(ctx context.Context, id string) ([]models.TableInstance, error) {
	if m.getTablesInWorkbook != nil {
		return m.getTablesInWorkbook(ctx, id)
	}
	return nil, nil
}
func (m *workbookMockRepo) CreateTable(ctx context.Context, t *models.TableInstance) error {
	if m.createTableFn != nil {
		return m.createTableFn(ctx, t)
	}
	return errors.New("CreateTable not stubbed")
}
func (m *workbookMockRepo) GetTableRowAndColumnCountsByTableIDs(ctx context.Context, tableIDs []string) (map[string]map[string]int, error) {
	if m.getTableRowAndColumnCountsFn != nil {
		return m.getTableRowAndColumnCountsFn(ctx, tableIDs)
	}
	return nil, nil
}
func (m *workbookMockRepo) GetSchedulerStatusByTableIDs(ctx context.Context, tableIDs []string) (map[string]bool, error) {
	if m.getSchedulerStatusByTableIDsFn != nil {
		return m.getSchedulerStatusByTableIDsFn(ctx, tableIDs)
	}
	return nil, nil
}
func (m *workbookMockRepo) GetWebhookStatusByTableIDs(ctx context.Context, tableIDs []string) (map[string]bool, error) {
	if m.getWebhookStatusByTableIDsFn != nil {
		return m.getWebhookStatusByTableIDsFn(ctx, tableIDs)
	}
	return nil, nil
}

// =============================================================
// Helpers
// =============================================================

func newWorkbookTestService(repo *workbookMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger, repo: repo}
}

func makeWorkbook(id, wsID, name string) *models.Workbook {
	return &models.Workbook{
		ID:          id,
		WorkspaceID: wsID,
		Name:        name,
		IsActive:    true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
}

// =============================================================
// toConfigMap tests
// =============================================================

func TestToConfigMap_NilReturnsNil(t *testing.T) {
	assert.Nil(t, toConfigMap(nil))
}

func TestToConfigMap_MapPassthrough(t *testing.T) {
	m := map[string]interface{}{"key": "value", "num": 42}
	result := toConfigMap(m)
	require.NotNil(t, result)
	assert.Equal(t, "value", result["key"])
	assert.Equal(t, 42, result["num"])
}

func TestToConfigMap_JSONBytes(t *testing.T) {
	b := []byte(`{"input_mapping":{"email":"col-123"}}`)
	result := toConfigMap(b)
	require.NotNil(t, result)
	assert.Contains(t, result, "input_mapping")
}

func TestToConfigMap_InvalidJSONBytesReturnsNil(t *testing.T) {
	assert.Nil(t, toConfigMap([]byte(`not-valid-json`)))
}

func TestToConfigMap_UnknownTypeReturnsNil(t *testing.T) {
	assert.Nil(t, toConfigMap(12345))
	assert.Nil(t, toConfigMap("a string"))
}

// =============================================================
// extractInputEdges tests
// =============================================================

func TestExtractInputEdges_EmptyConfigReturnsNil(t *testing.T) {
	assert.Empty(t, extractInputEdges("t1", "c1", "Col", nil, nil))
}

func TestExtractInputEdges_NoInputMapping(t *testing.T) {
	cfg := map[string]interface{}{"some_key": "value"}
	assert.Empty(t, extractInputEdges("t1", "c1", "Col", cfg, nil))
}

func TestExtractInputEdges_PlainStringSkipped(t *testing.T) {
	// Old format: plain column UUID string — same table, no graph edge
	cfg := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"email": "col-uuid-123",
		},
	}
	assert.Empty(t, extractInputEdges("t1", "c1", "Col", cfg, nil), "plain string refs must not produce edges")
}

func TestExtractInputEdges_CrossTableRef(t *testing.T) {
	colNames := map[string]string{"ref-col-456": "Email Column"}
	cfg := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"email": map[string]interface{}{
				"tableInstanceId": "other-table-abc",
				"columnId":        "ref-col-456",
			},
		},
	}
	edges := extractInputEdges("src-table", "src-col", "My Col", cfg, colNames)
	require.Len(t, edges, 1)
	e := edges[0]
	assert.Equal(t, "cross_table_input", e.Type)
	assert.Equal(t, "src-table", e.FromTableID)
	assert.Equal(t, "other-table-abc", e.ToTableID)
	assert.Equal(t, "src-col", e.FromColumnID)
	assert.Equal(t, "My Col", e.FromColumnName)
	assert.Equal(t, "ref-col-456", e.ToColumnID)
	assert.Equal(t, "Email Column", e.ToColumnName)
	assert.Equal(t, "email", e.FieldName)
}

func TestExtractInputEdges_MissingTableInstanceIDSkipped(t *testing.T) {
	// Object without tableInstanceId → not a valid cross-table ref
	cfg := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"email": map[string]interface{}{
				"columnId": "ref-col-456",
			},
		},
	}
	assert.Empty(t, extractInputEdges("t1", "c1", "Col", cfg, nil))
}

func TestExtractInputEdges_MultipleFields(t *testing.T) {
	cfg := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"email": map[string]interface{}{
				"tableInstanceId": "table-B",
				"columnId":        "col-B1",
			},
			"name": map[string]interface{}{
				"tableInstanceId": "table-C",
				"columnId":        "col-C1",
			},
			"phone": "plain-col-uuid", // same-table, skipped
		},
	}
	edges := extractInputEdges("table-A", "col-A1", "A", cfg, nil)
	assert.Len(t, edges, 2, "only cross-table refs produce edges")
}

func TestExtractInputEdges_EmptyTableInstanceIDSkipped(t *testing.T) {
	cfg := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"email": map[string]interface{}{
				"tableInstanceId": "",
				"columnId":        "col-456",
			},
		},
	}
	assert.Empty(t, extractInputEdges("t1", "c1", "Col", cfg, nil))
}

// =============================================================
// extractOutputEdges tests
// =============================================================

func TestExtractOutputEdges_EmptyConfigReturnsNil(t *testing.T) {
	assert.Empty(t, extractOutputEdges("t1", "c1", "Col", nil, nil))
}

func TestExtractOutputEdges_BoolValueSkipped(t *testing.T) {
	// Boolean output_mapping means "create same-table child column" — not a graph edge
	cfg := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"result": true,
		},
	}
	assert.Empty(t, extractOutputEdges("t1", "c1", "Col", cfg, nil))
}

func TestExtractOutputEdges_CrossTableRef(t *testing.T) {
	colNames := map[string]string{"dest-col-789": "Dest Column"}
	cfg := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"result": map[string]interface{}{
				"tableInstanceId": "dest-table-xyz",
				"columnId":        "dest-col-789",
			},
		},
	}
	edges := extractOutputEdges("src-table", "src-col", "Src Col", cfg, colNames)
	require.Len(t, edges, 1)
	e := edges[0]
	assert.Equal(t, "cross_table_output", e.Type)
	assert.Equal(t, "src-table", e.FromTableID)
	assert.Equal(t, "dest-table-xyz", e.ToTableID)
	assert.Equal(t, "src-col", e.FromColumnID)
	assert.Equal(t, "dest-col-789", e.ToColumnID)
	assert.Equal(t, "Dest Column", e.ToColumnName)
	assert.Equal(t, "result", e.FieldName)
}

func TestExtractOutputEdges_MissingTableInstanceIDSkipped(t *testing.T) {
	cfg := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"result": map[string]interface{}{
				"columnId": "col-789",
			},
		},
	}
	assert.Empty(t, extractOutputEdges("t1", "c1", "Col", cfg, nil))
}

func TestExtractOutputEdges_JSONBytesConfig(t *testing.T) {
	// Config stored as raw JSON bytes (as returned from DB)
	b := []byte(`{"output_mapping":{"result":{"tableInstanceId":"dest-table","columnId":"dest-col"}}}`)
	edges := extractOutputEdges("src-table", "src-col", "Col", b, nil)
	require.Len(t, edges, 1)
	assert.Equal(t, "cross_table_output", edges[0].Type)
}

// =============================================================
// buildWorkbookResponse tests
// =============================================================

func TestBuildWorkbookResponse_Basic(t *testing.T) {
	s := newWorkbookTestService(&workbookMockRepo{})
	desc := "test desc"
	wb := &models.Workbook{
		ID:          "wb-1",
		WorkspaceID: "ws-1",
		Name:        "My Workbook",
		Description: &desc,
		IsActive:    true,
		Settings:    models.JSONB{"theme": "dark"},
	}
	resp := s.buildWorkbookResponse(wb, 3, nil)
	require.NotNil(t, resp)
	assert.Equal(t, "wb-1", resp.ID)
	assert.Equal(t, "ws-1", resp.WorkspaceID)
	assert.Equal(t, "My Workbook", resp.Name)
	assert.Equal(t, &desc, resp.Description)
	assert.Equal(t, 3, resp.TableCount)
	assert.Empty(t, resp.Tables)
	assert.True(t, resp.IsActive)
}

func TestBuildWorkbookResponse_WithTables(t *testing.T) {
	s := newWorkbookTestService(&workbookMockRepo{})
	wb := makeWorkbook("wb-2", "ws-2", "WB2")
	tables := []responses.TableResponse{{ID: "t1"}, {ID: "t2"}}
	resp := s.buildWorkbookResponse(wb, 2, tables)
	assert.Len(t, resp.Tables, 2)
	assert.Equal(t, "t1", resp.Tables[0].ID)
}

func TestBuildWorkbookResponse_EmptyTablesSliceNotIncluded(t *testing.T) {
	s := newWorkbookTestService(&workbookMockRepo{})
	wb := makeWorkbook("wb-3", "ws-3", "WB3")
	resp := s.buildWorkbookResponse(wb, 0, []responses.TableResponse{})
	assert.Empty(t, resp.Tables)
}

func TestBuildWorkbookResponse_NilDescription(t *testing.T) {
	s := newWorkbookTestService(&workbookMockRepo{})
	wb := makeWorkbook("wb-4", "ws-4", "WB4")
	// Description is nil pointer
	resp := s.buildWorkbookResponse(wb, 0, nil)
	assert.Nil(t, resp.Description)
}

// =============================================================
// GetWorkbook service method tests
// =============================================================

func TestGetWorkbook_Success(t *testing.T) {
	wb := makeWorkbook("wb-id", "ws-id", "Test WB")
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, id, wsID string) (*models.Workbook, error) {
			assert.Equal(t, "wb-id", id)
			assert.Equal(t, "ws-id", wsID)
			return wb, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return []models.TableInstance{{ID: "t1"}, {ID: "t2"}}, nil
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbook(context.Background(), "wb-id", "ws-id", "")
	require.NoError(t, err)
	assert.Equal(t, "wb-id", resp.ID)
	assert.Equal(t, 2, resp.TableCount)
}

func TestGetWorkbook_NotFound(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return nil, errors.New("workbook not found")
		},
	}
	s := newWorkbookTestService(repo)
	_, err := s.GetWorkbook(context.Background(), "missing-id", "ws-id", "")
	assert.Error(t, err)
}

func TestGetWorkbook_TablesFetchFailsGracefully(t *testing.T) {
	// Even if GetTablesInWorkbook fails, we still get a response (tableCount = 0)
	wb := makeWorkbook("wb-id", "ws-id", "WB")
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return nil, errors.New("db error")
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbook(context.Background(), "wb-id", "ws-id", "")
	require.NoError(t, err)
	assert.Equal(t, 0, resp.TableCount)
}

// =============================================================
// GetWorkbookWithTables service method tests
// =============================================================

func TestGetWorkbookWithTables_Success(t *testing.T) {
	wb := makeWorkbook("wb-5", "ws-5", "WB5")
	wb.Tables = []models.TableInstance{{ID: "t1", Name: "Table 1"}, {ID: "t2", Name: "Table 2"}}
	repo := &workbookMockRepo{
		getWorkbookWithTables: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbookWithTables(context.Background(), "wb-5", "ws-5", "")
	require.NoError(t, err)
	assert.Equal(t, "wb-5", resp.ID)
	assert.Len(t, resp.Tables, 2)
}

func TestGetWorkbookWithTables_Error(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbookWithTables: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return nil, errors.New("db error")
		},
	}
	s := newWorkbookTestService(repo)
	_, err := s.GetWorkbookWithTables(context.Background(), "wb-x", "ws-x", "")
	assert.Error(t, err)
}

func TestGetWorkbookWithTables_RowAndColumnCountsPopulated(t *testing.T) {
	wb := makeWorkbook("wb-1", "ws-1", "WB")
	wb.Tables = []models.TableInstance{
		{ID: "t1", Name: "Table 1"},
		{ID: "t2", Name: "Table 2"},
	}
	repo := &workbookMockRepo{
		getWorkbookWithTables: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTableRowAndColumnCountsFn: func(_ context.Context, tableIDs []string) (map[string]map[string]int, error) {
			return map[string]map[string]int{
				"t1": {"rows": 42, "columns": 5},
				"t2": {"rows": 7, "columns": 3},
			}, nil
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbookWithTables(context.Background(), "wb-1", "ws-1", "")
	require.NoError(t, err)
	require.Len(t, resp.Tables, 2)

	byID := map[string]responses.TableResponse{}
	for _, t := range resp.Tables {
		byID[t.ID] = t
	}
	assert.Equal(t, 42, byID["t1"].RowCount)
	assert.Equal(t, 5, byID["t1"].ColumnCount)
	assert.Equal(t, 7, byID["t2"].RowCount)
	assert.Equal(t, 3, byID["t2"].ColumnCount)
}

func TestGetWorkbookWithTables_HasSchedulerAndWebhookPopulated(t *testing.T) {
	wb := makeWorkbook("wb-2", "ws-2", "WB")
	wb.Tables = []models.TableInstance{
		{ID: "t1", Name: "With Scheduler"},
		{ID: "t2", Name: "With Webhook"},
		{ID: "t3", Name: "Plain"},
	}
	repo := &workbookMockRepo{
		getWorkbookWithTables: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getSchedulerStatusByTableIDsFn: func(_ context.Context, _ []string) (map[string]bool, error) {
			return map[string]bool{"t1": true}, nil
		},
		getWebhookStatusByTableIDsFn: func(_ context.Context, _ []string) (map[string]bool, error) {
			return map[string]bool{"t2": true}, nil
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbookWithTables(context.Background(), "wb-2", "ws-2", "")
	require.NoError(t, err)
	require.Len(t, resp.Tables, 3)

	byID := map[string]responses.TableResponse{}
	for _, t := range resp.Tables {
		byID[t.ID] = t
	}
	assert.True(t, byID["t1"].HasScheduler)
	assert.False(t, byID["t1"].HasWebhook)
	assert.False(t, byID["t2"].HasScheduler)
	assert.True(t, byID["t2"].HasWebhook)
	assert.False(t, byID["t3"].HasScheduler)
	assert.False(t, byID["t3"].HasWebhook)
}

func TestGetWorkbookWithTables_TableIsFavoritePopulated(t *testing.T) {
	wb := makeWorkbook("wb-3", "ws-3", "WB")
	wb.Tables = []models.TableInstance{
		{ID: "t1", Name: "Fav Table"},
		{ID: "t2", Name: "Not Fav"},
	}
	repo := &workbookMockRepo{
		getWorkbookWithTables: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getFavoritesByItemIDsFn: func(_ context.Context, _, _ string, _ models.FavoriteItemType, _ []string) (map[string]bool, error) {
			return map[string]bool{"t1": true, "t2": false}, nil
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbookWithTables(context.Background(), "wb-3", "ws-3", "user-1")
	require.NoError(t, err)
	require.Len(t, resp.Tables, 2)

	byID := map[string]responses.TableResponse{}
	for _, t := range resp.Tables {
		byID[t.ID] = t
	}
	assert.True(t, byID["t1"].IsFavorite)
	assert.False(t, byID["t2"].IsFavorite)
}

func TestGetWorkbookWithTables_BatchQueryFailuresAreNonFatal(t *testing.T) {
	// If the batch enrichment queries fail, the response should still be returned
	// with zero/false defaults rather than an error.
	wb := makeWorkbook("wb-4", "ws-4", "WB")
	wb.Tables = []models.TableInstance{{ID: "t1", Name: "T1"}}
	repo := &workbookMockRepo{
		getWorkbookWithTables: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTableRowAndColumnCountsFn: func(_ context.Context, _ []string) (map[string]map[string]int, error) {
			return nil, errors.New("db error")
		},
		getSchedulerStatusByTableIDsFn: func(_ context.Context, _ []string) (map[string]bool, error) {
			return nil, errors.New("db error")
		},
		getWebhookStatusByTableIDsFn: func(_ context.Context, _ []string) (map[string]bool, error) {
			return nil, errors.New("db error")
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbookWithTables(context.Background(), "wb-4", "ws-4", "")
	require.NoError(t, err, "batch query failures must not surface as an error")
	require.Len(t, resp.Tables, 1)
	assert.Equal(t, 0, resp.Tables[0].RowCount)
	assert.Equal(t, 0, resp.Tables[0].ColumnCount)
	assert.False(t, resp.Tables[0].HasScheduler)
	assert.False(t, resp.Tables[0].HasWebhook)
}

func TestGetWorkbookWithTables_NoTablesReturnsEmptyList(t *testing.T) {
	wb := makeWorkbook("wb-5", "ws-5", "Empty WB")
	wb.Tables = []models.TableInstance{}
	repo := &workbookMockRepo{
		getWorkbookWithTables: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
	}
	s := newWorkbookTestService(repo)
	resp, err := s.GetWorkbookWithTables(context.Background(), "wb-5", "ws-5", "")
	require.NoError(t, err)
	assert.Empty(t, resp.Tables)
	assert.Equal(t, 0, resp.TableCount)
}

// =============================================================
// GetWorkspaceWorkbooks service method tests
// =============================================================

func TestGetWorkspaceWorkbooks_Success(t *testing.T) {
	wbs := []models.Workbook{
		*makeWorkbook("wb-a", "ws-1", "WB A"),
		*makeWorkbook("wb-b", "ws-1", "WB B"),
	}
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, wsID string, page, limit int, search, _, _ string, favoriteIDs []string) ([]models.Workbook, int64, error) {
			assert.Equal(t, "ws-1", wsID)
			assert.Nil(t, favoriteIDs)
			return wbs, 2, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "", 1, 10, "", "createdAt", "desc", nil)
	require.NoError(t, err)
	assert.Equal(t, 2, result.Total)
	assert.Len(t, result.Workbooks, 2)
	assert.Equal(t, 1, result.Page)
	assert.Equal(t, 10, result.Limit)
}

func TestGetWorkspaceWorkbooks_Empty(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, _, _ string, _ []string) ([]models.Workbook, int64, error) {
			return nil, 0, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-empty", "", 1, 10, "", "createdAt", "desc", nil)
	require.NoError(t, err)
	assert.Equal(t, 0, result.Total)
	assert.Empty(t, result.Workbooks)
}

func TestGetWorkspaceWorkbooks_Error(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, _, _ string, _ []string) ([]models.Workbook, int64, error) {
			return nil, 0, errors.New("db error")
		},
	}
	s := newWorkbookTestService(repo)
	_, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-err", "", 1, 10, "", "createdAt", "desc", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to list workbooks")
}

// =============================================================
// GetWorkspaceWorkbooks — sorting tests
// =============================================================

func TestGetWorkspaceWorkbooks_SortByNameAsc(t *testing.T) {
	var capturedSortBy, capturedSortOrder string
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, sortBy, sortOrder string, _ []string) ([]models.Workbook, int64, error) {
			capturedSortBy = sortBy
			capturedSortOrder = sortOrder
			return []models.Workbook{*makeWorkbook("wb-1", "ws-1", "Alpha")}, 1, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "", 1, 10, "", "name", "asc", nil)
	require.NoError(t, err)
	assert.Equal(t, "name", capturedSortBy)
	assert.Equal(t, "asc", capturedSortOrder)
	assert.Len(t, result.Workbooks, 1)
}

func TestGetWorkspaceWorkbooks_SortByUpdatedAtDesc(t *testing.T) {
	var capturedSortBy, capturedSortOrder string
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, sortBy, sortOrder string, _ []string) ([]models.Workbook, int64, error) {
			capturedSortBy = sortBy
			capturedSortOrder = sortOrder
			return []models.Workbook{*makeWorkbook("wb-1", "ws-1", "WB")}, 1, nil
		},
	}
	s := newWorkbookTestService(repo)
	_, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "", 1, 10, "", "updatedAt", "desc", nil)
	require.NoError(t, err)
	assert.Equal(t, "updatedAt", capturedSortBy)
	assert.Equal(t, "desc", capturedSortOrder)
}

// =============================================================
// GetWorkspaceWorkbooks — isFavorite filter tests
// =============================================================

func boolPtr(b bool) *bool { return &b }

func TestGetWorkspaceWorkbooks_IsFavoriteTrue_ReturnsFavorites(t *testing.T) {
	favoriteWB := makeWorkbook("wb-fav", "ws-1", "Fav WB")
	repo := &workbookMockRepo{
		getFavoriteItemIDsFn: func(_ context.Context, userID, _ string, _ models.FavoriteItemType) ([]string, error) {
			assert.Equal(t, "user-1", userID)
			return []string{"wb-fav"}, nil
		},
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, _, _ string, favoriteIDs []string) ([]models.Workbook, int64, error) {
			assert.Equal(t, []string{"wb-fav"}, favoriteIDs)
			return []models.Workbook{*favoriteWB}, 1, nil
		},
		getFavoritesByItemIDsFn: func(_ context.Context, _, _ string, _ models.FavoriteItemType, _ []string) (map[string]bool, error) {
			return map[string]bool{"wb-fav": true}, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "user-1", 1, 10, "", "createdAt", "desc", boolPtr(true))
	require.NoError(t, err)
	require.Len(t, result.Workbooks, 1)
	assert.Equal(t, "wb-fav", result.Workbooks[0].ID)
	assert.True(t, result.Workbooks[0].IsFavorite)
}

func TestGetWorkspaceWorkbooks_IsFavoriteTrue_NoFavorites_ReturnsEmpty(t *testing.T) {
	repo := &workbookMockRepo{
		getFavoriteItemIDsFn: func(_ context.Context, _, _ string, _ models.FavoriteItemType) ([]string, error) {
			return []string{}, nil // user has no favorited workbooks
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "user-1", 1, 10, "", "createdAt", "desc", boolPtr(true))
	require.NoError(t, err)
	assert.Equal(t, 0, result.Total)
	assert.Empty(t, result.Workbooks)
	assert.Equal(t, 1, result.Page)
	assert.Equal(t, 10, result.Limit)
}

func TestGetWorkspaceWorkbooks_IsFavoriteTrue_NoUserID_ReturnsError(t *testing.T) {
	repo := &workbookMockRepo{}
	s := newWorkbookTestService(repo)
	_, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "", 1, 10, "", "createdAt", "desc", boolPtr(true))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "userID is required")
}

func TestGetWorkspaceWorkbooks_IsFavoriteTrue_FetchIDsError_ReturnsError(t *testing.T) {
	repo := &workbookMockRepo{
		getFavoriteItemIDsFn: func(_ context.Context, _, _ string, _ models.FavoriteItemType) ([]string, error) {
			return nil, errors.New("redis unavailable")
		},
	}
	s := newWorkbookTestService(repo)
	_, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "user-1", 1, 10, "", "createdAt", "desc", boolPtr(true))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to get favorite workbook IDs")
}

func TestGetWorkspaceWorkbooks_IsFavoriteFalse_NoFavoriteFilter(t *testing.T) {
	var capturedFavoriteIDs []string
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, _, _ string, favoriteIDs []string) ([]models.Workbook, int64, error) {
			capturedFavoriteIDs = favoriteIDs
			return []models.Workbook{*makeWorkbook("wb-1", "ws-1", "WB")}, 1, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "user-1", 1, 10, "", "createdAt", "desc", boolPtr(false))
	require.NoError(t, err)
	assert.Nil(t, capturedFavoriteIDs, "isFavorite=false must not pass any favoriteIDs filter")
	assert.Len(t, result.Workbooks, 1)
}

func TestGetWorkspaceWorkbooks_IsFavoriteNil_NoFavoriteFilter(t *testing.T) {
	var capturedFavoriteIDs []string
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, _, _ string, favoriteIDs []string) ([]models.Workbook, int64, error) {
			capturedFavoriteIDs = favoriteIDs
			return []models.Workbook{*makeWorkbook("wb-1", "ws-1", "WB")}, 1, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "user-1", 1, 10, "", "createdAt", "desc", nil)
	require.NoError(t, err)
	assert.Nil(t, capturedFavoriteIDs, "nil isFavorite must not pass any favoriteIDs filter")
	assert.Len(t, result.Workbooks, 1)
}

func TestGetWorkspaceWorkbooks_IsFavoriteSetOnAllResults(t *testing.T) {
	wbs := []models.Workbook{
		*makeWorkbook("wb-a", "ws-1", "Alpha"),
		*makeWorkbook("wb-b", "ws-1", "Beta"),
	}
	repo := &workbookMockRepo{
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, _, _ string, _ []string) ([]models.Workbook, int64, error) {
			return wbs, 2, nil
		},
		getFavoritesByItemIDsFn: func(_ context.Context, _, _ string, _ models.FavoriteItemType, _ []string) (map[string]bool, error) {
			return map[string]bool{"wb-a": true, "wb-b": false}, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "user-1", 1, 10, "", "createdAt", "desc", nil)
	require.NoError(t, err)
	require.Len(t, result.Workbooks, 2)
	byID := map[string]bool{}
	for _, wb := range result.Workbooks {
		byID[wb.ID] = wb.IsFavorite
	}
	assert.True(t, byID["wb-a"])
	assert.False(t, byID["wb-b"])
}

func TestGetWorkspaceWorkbooks_IsFavoriteTrue_MultipleFavorites(t *testing.T) {
	wbs := []models.Workbook{
		*makeWorkbook("wb-1", "ws-1", "First"),
		*makeWorkbook("wb-2", "ws-1", "Second"),
		*makeWorkbook("wb-3", "ws-1", "Third"),
	}
	repo := &workbookMockRepo{
		getFavoriteItemIDsFn: func(_ context.Context, _, _ string, _ models.FavoriteItemType) ([]string, error) {
			return []string{"wb-1", "wb-2", "wb-3"}, nil
		},
		getWorkspaceWorkbooks: func(_ context.Context, _ string, _, _ int, _, _, _ string, favoriteIDs []string) ([]models.Workbook, int64, error) {
			assert.ElementsMatch(t, []string{"wb-1", "wb-2", "wb-3"}, favoriteIDs)
			return wbs, 3, nil
		},
		getFavoritesByItemIDsFn: func(_ context.Context, _, _ string, _ models.FavoriteItemType, _ []string) (map[string]bool, error) {
			return map[string]bool{"wb-1": true, "wb-2": true, "wb-3": true}, nil
		},
	}
	s := newWorkbookTestService(repo)
	result, err := s.GetWorkspaceWorkbooks(context.Background(), "ws-1", "user-1", 1, 20, "", "name", "asc", boolPtr(true))
	require.NoError(t, err)
	assert.Equal(t, 3, result.Total)
	for _, wb := range result.Workbooks {
		assert.True(t, wb.IsFavorite, "all returned workbooks must have IsFavorite=true")
	}
}

// =============================================================
// UpdateWorkbook service method tests
// =============================================================

func TestUpdateWorkbook_Success(t *testing.T) {
	updatedWB := makeWorkbook("wb-upd", "ws-upd", "Updated Name")
	repo := &workbookMockRepo{
		updateWorkbookFn: func(_ context.Context, _, _ string, updates map[string]interface{}) (*models.Workbook, error) {
			assert.Equal(t, "Updated Name", updates["name"])
			return updatedWB, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return nil, nil
		},
	}
	s := newWorkbookTestService(repo)
	name := "Updated Name"
	resp, err := s.UpdateWorkbook(context.Background(), "wb-upd", "ws-upd", &requests.UpdateWorkbookRequest{Name: &name}, "user-1")
	require.NoError(t, err)
	assert.Equal(t, "Updated Name", resp.Name)
}

func TestUpdateWorkbook_AlwaysSetsUpdatedByUserID(t *testing.T) {
	var capturedUpdates map[string]interface{}
	repo := &workbookMockRepo{
		updateWorkbookFn: func(_ context.Context, _, _ string, updates map[string]interface{}) (*models.Workbook, error) {
			capturedUpdates = updates
			return makeWorkbook("wb-1", "ws-1", "WB"), nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return nil, nil
		},
	}
	s := newWorkbookTestService(repo)
	_, err := s.UpdateWorkbook(context.Background(), "wb-1", "ws-1", &requests.UpdateWorkbookRequest{}, "user-xyz")
	require.NoError(t, err)
	assert.Equal(t, "user-xyz", capturedUpdates["updatedByUserId"])
}

func TestUpdateWorkbook_SettingsUpdated(t *testing.T) {
	var capturedUpdates map[string]interface{}
	repo := &workbookMockRepo{
		updateWorkbookFn: func(_ context.Context, _, _ string, updates map[string]interface{}) (*models.Workbook, error) {
			capturedUpdates = updates
			return makeWorkbook("wb-1", "ws-1", "WB"), nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return nil, nil
		},
	}
	s := newWorkbookTestService(repo)
	settings := map[string]interface{}{"theme": "light"}
	active := true
	_, err := s.UpdateWorkbook(context.Background(), "wb-1", "ws-1", &requests.UpdateWorkbookRequest{
		Settings: settings,
		IsActive: &active,
	}, "user-1")
	require.NoError(t, err)
	assert.Equal(t, settings, capturedUpdates["settings"])
	assert.Equal(t, true, capturedUpdates["isActive"])
}

// =============================================================
// BulkDeleteWorkbooks service method tests
// =============================================================

func TestBulkDeleteWorkbooks_NotFound(t *testing.T) {
	repo := &workbookMockRepo{
		// Requested one ID but validation returns none → not found.
		getWorkbooksByIDsFn: func(_ context.Context, _ []string, _ string) ([]models.Workbook, error) {
			return nil, nil
		},
	}
	s := newWorkbookTestService(repo)
	err := s.BulkDeleteWorkbooks(context.Background(), []string{"missing"}, "ws-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing")
}

func TestBulkDeleteWorkbooks_Success(t *testing.T) {
	var validatedIDs []string
	var deletedIDs []string
	repo := &workbookMockRepo{
		getWorkbooksByIDsFn: func(_ context.Context, ids []string, _ string) ([]models.Workbook, error) {
			validatedIDs = ids
			wbs := make([]models.Workbook, 0, len(ids))
			for _, id := range ids {
				wbs = append(wbs, *makeWorkbook(id, "ws-del", "To Delete"))
			}
			return wbs, nil
		},
		bulkDeleteWorkbooksFn: func(_ context.Context, ids []string, _ string) error {
			deletedIDs = ids
			return nil
		},
	}
	s := newWorkbookTestService(repo)
	// Include a duplicate ID to verify deduplication before validation/deletion.
	err := s.BulkDeleteWorkbooks(context.Background(), []string{"wb-del-1", "wb-del-2", "wb-del-1"}, "ws-del")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"wb-del-1", "wb-del-2"}, validatedIDs)
	assert.ElementsMatch(t, []string{"wb-del-1", "wb-del-2"}, deletedIDs)
}

func TestBulkDeleteWorkbooks_DeletesTableWebhooks(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbooksByIDsFn: func(_ context.Context, ids []string, _ string) ([]models.Workbook, error) {
			return []models.Workbook{*makeWorkbook("wb-1", "ws-1", "WB")}, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return []models.TableInstance{{ID: "tbl-1"}, {ID: "tbl-2"}}, nil
		},
		webhooksByTable: map[string][]models.WebhookConfig{
			"tbl-1": {{ID: "wh-1", WorkspaceID: "ws-1", TableInstanceID: "tbl-1"}},
			"tbl-2": {{ID: "wh-2", WorkspaceID: "ws-1", TableInstanceID: "tbl-2"}},
		},
	}
	s := newWorkbookTestService(repo)
	require.NoError(t, s.BulkDeleteWorkbooks(context.Background(), []string{"wb-1"}, "ws-1"))
	assert.Equal(t, []string{"bulkDelete", "webhook:wh-1", "webhook:wh-2"}, repo.calls)
}

func TestBulkDeleteWorkbooks_FailedDeleteKeepsWebhooks(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbooksByIDsFn: func(_ context.Context, ids []string, _ string) ([]models.Workbook, error) {
			return []models.Workbook{*makeWorkbook("wb-1", "ws-1", "WB")}, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return []models.TableInstance{{ID: "tbl-1"}}, nil
		},
		bulkDeleteWorkbooksFn: func(_ context.Context, _ []string, _ string) error { return errors.New("db down") },
		webhooksByTable: map[string][]models.WebhookConfig{
			"tbl-1": {{ID: "wh-1", WorkspaceID: "ws-1", TableInstanceID: "tbl-1"}},
		},
	}
	s := newWorkbookTestService(repo)
	require.Error(t, s.BulkDeleteWorkbooks(context.Background(), []string{"wb-1"}, "ws-1"))
	assert.Equal(t, []string{"bulkDelete"}, repo.calls)
}

func TestBulkDeleteWorkbooks_PartialMissing(t *testing.T) {
	repo := &workbookMockRepo{
		// Only one of the two requested workbooks exists in the workspace.
		getWorkbooksByIDsFn: func(_ context.Context, _ []string, _ string) ([]models.Workbook, error) {
			return []models.Workbook{*makeWorkbook("wb-ok", "ws-1", "WB")}, nil
		},
		bulkDeleteWorkbooksFn: func(_ context.Context, _ []string, _ string) error {
			t.Fatal("delete should not run when validation fails")
			return nil
		},
	}
	s := newWorkbookTestService(repo)
	err := s.BulkDeleteWorkbooks(context.Background(), []string{"wb-ok", "wb-missing"}, "ws-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "wb-missing")
}

func TestBulkDeleteWorkbooks_DeleteError(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbooksByIDsFn: func(_ context.Context, ids []string, _ string) ([]models.Workbook, error) {
			return []models.Workbook{*makeWorkbook(ids[0], "ws-err", "WB")}, nil
		},
		bulkDeleteWorkbooksFn: func(_ context.Context, _ []string, _ string) error {
			return errors.New("db failure")
		},
	}
	s := newWorkbookTestService(repo)
	err := s.BulkDeleteWorkbooks(context.Background(), []string{"wb-err"}, "ws-err")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to bulk delete workbooks")
}

// =============================================================
// ReorderWorkbookTables service method tests
// =============================================================

func TestReorderWorkbookTables_Success(t *testing.T) {
	wb := makeWorkbook("wb-r", "ws-r", "WB")
	var capturedOrders []requests.WorkbookTableOrder
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		reorderWorkbookFn: func(_ context.Context, _ string, orders []requests.WorkbookTableOrder) error {
			capturedOrders = orders
			return nil
		},
	}
	s := newWorkbookTestService(repo)
	req := &requests.ReorderWorkbookTablesRequest{
		TableOrders: []requests.WorkbookTableOrder{{TableID: "t1", Order: 0}, {TableID: "t2", Order: 1}},
	}
	err := s.ReorderWorkbookTables(context.Background(), "wb-r", "ws-r", req)
	require.NoError(t, err)
	assert.Len(t, capturedOrders, 2)
}

func TestReorderWorkbookTables_WorkbookNotFound(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return nil, errors.New("not found")
		},
	}
	s := newWorkbookTestService(repo)
	err := s.ReorderWorkbookTables(context.Background(), "missing", "ws-1", &requests.ReorderWorkbookTablesRequest{})
	assert.Error(t, err)
}

// =============================================================
// GetWorkbookGraph service method tests
// =============================================================

func TestGetWorkbookGraph_WorkbookNotFound(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return nil, errors.New("not found")
		},
	}
	s := newWorkbookTestService(repo)
	_, err := s.GetWorkbookGraph(context.Background(), "missing-wb", "ws-1")
	assert.Error(t, err)
}

func TestGetWorkbookGraph_EmptyWorkbook(t *testing.T) {
	wb := makeWorkbook("wb-g", "ws-g", "Graph WB")
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return nil, nil
		},
	}
	s := newWorkbookTestService(repo)
	graph, err := s.GetWorkbookGraph(context.Background(), "wb-g", "ws-g")
	require.NoError(t, err)
	assert.Equal(t, "wb-g", graph.WorkbookID)
	assert.Empty(t, graph.Nodes)
	assert.Empty(t, graph.Edges)
}

func TestGetWorkbookGraph_CrossTableInputEdges(t *testing.T) {
	wb := makeWorkbook("wb-g2", "ws-g2", "Graph2")
	tables := []models.TableInstance{
		{ID: "table-A", Name: "Table A", WorkspaceID: "ws-g2"},
		{ID: "table-B", Name: "Table B", WorkspaceID: "ws-g2"},
	}
	// Table A has a column that reads input from Table B column
	colA := models.TableColumn{
		ID:              "col-A1",
		TableInstanceID: "table-A",
		DisplayName:     "Email",
		DatasourceConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"email": map[string]interface{}{
					"tableInstanceId": "table-B",
					"columnId":        "col-B1",
				},
			},
		},
	}
	colB := models.TableColumn{ID: "col-B1", TableInstanceID: "table-B", DisplayName: "Source Email"}

	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return tables, nil
		},
	}
	repo.countTableRowsFn = func(_ context.Context, _ string) (int, error) { return 5, nil }
	repo.nopRepo.getAllTableColumnsFn = func(_ context.Context, tableID, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
		if tableID == "table-A" {
			return []models.TableColumn{colA}, nil
		}
		return []models.TableColumn{colB}, nil
	}

	s := newWorkbookTestService(repo)
	graph, err := s.GetWorkbookGraph(context.Background(), "wb-g2", "ws-g2")
	require.NoError(t, err)
	assert.Len(t, graph.Nodes, 2)

	var inputEdges []responses.GraphEdge
	for _, e := range graph.Edges {
		if e.Type == "cross_table_input" {
			inputEdges = append(inputEdges, e)
		}
	}
	require.Len(t, inputEdges, 1)
	assert.Equal(t, "table-A", inputEdges[0].FromTableID)
	assert.Equal(t, "table-B", inputEdges[0].ToTableID)
	assert.Equal(t, "col-B1", inputEdges[0].ToColumnID)
	assert.Equal(t, "Source Email", inputEdges[0].ToColumnName)
}

func TestGetWorkbookGraph_CrossTableOutputEdges(t *testing.T) {
	wb := makeWorkbook("wb-g3", "ws-g3", "Graph3")
	tables := []models.TableInstance{
		{ID: "table-src", Name: "Source Table", WorkspaceID: "ws-g3"},
		{ID: "table-dst", Name: "Dest Table", WorkspaceID: "ws-g3"},
	}
	srcCol := models.TableColumn{
		ID:              "col-src",
		TableInstanceID: "table-src",
		DisplayName:     "Processor Col",
		ProcessorConfig: map[string]interface{}{
			"output_mapping": map[string]interface{}{
				"result": map[string]interface{}{
					"tableInstanceId": "table-dst",
					"columnId":        "col-dst",
				},
			},
		},
	}
	dstCol := models.TableColumn{ID: "col-dst", TableInstanceID: "table-dst", DisplayName: "Result"}

	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return tables, nil
		},
	}
	repo.nopRepo.getAllTableColumnsFn = func(_ context.Context, tableID, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
		if tableID == "table-src" {
			return []models.TableColumn{srcCol}, nil
		}
		return []models.TableColumn{dstCol}, nil
	}

	s := newWorkbookTestService(repo)
	graph, err := s.GetWorkbookGraph(context.Background(), "wb-g3", "ws-g3")
	require.NoError(t, err)

	var outputEdges []responses.GraphEdge
	for _, e := range graph.Edges {
		if e.Type == "cross_table_output" {
			outputEdges = append(outputEdges, e)
		}
	}
	require.Len(t, outputEdges, 1)
	assert.Equal(t, "table-src", outputEdges[0].FromTableID)
	assert.Equal(t, "table-dst", outputEdges[0].ToTableID)
}

func TestGetWorkbookGraph_SameTableRefProducesNoEdge(t *testing.T) {
	wb := makeWorkbook("wb-g4", "ws-g4", "Graph4")
	tables := []models.TableInstance{{ID: "table-A", Name: "Table A", WorkspaceID: "ws-g4"}}
	// Old-format same-table input_mapping: plain string column UUID
	colA := models.TableColumn{
		ID:              "col-A",
		TableInstanceID: "table-A",
		DisplayName:     "Derived",
		DerivedConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"email": "col-uuid-same-table",
			},
		},
	}
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return tables, nil
		},
	}
	repo.nopRepo.getAllTableColumnsFn = func(_ context.Context, _ string, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
		return []models.TableColumn{colA}, nil
	}

	s := newWorkbookTestService(repo)
	graph, err := s.GetWorkbookGraph(context.Background(), "wb-g4", "ws-g4")
	require.NoError(t, err)
	assert.Empty(t, graph.Edges, "plain string refs must not produce graph edges")
}

func TestGetWorkbookGraph_NodeCountsCorrect(t *testing.T) {
	wb := makeWorkbook("wb-g5", "ws-g5", "Graph5")
	tables := []models.TableInstance{
		{ID: "t1", Name: "T1"},
		{ID: "t2", Name: "T2"},
	}
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(_ context.Context, _, _ string) (*models.Workbook, error) {
			return wb, nil
		},
		getTablesInWorkbook: func(_ context.Context, _ string) ([]models.TableInstance, error) {
			return tables, nil
		},
	}
	repo.countTableRowsFn = func(_ context.Context, tableID string) (int, error) {
		if tableID == "t1" {
			return 10, nil
		}
		return 5, nil
	}
	repo.nopRepo.getAllTableColumnsFn = func(_ context.Context, tableID, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
		if tableID == "t1" {
			return []models.TableColumn{{ID: "c1"}, {ID: "c2"}}, nil
		}
		return []models.TableColumn{{ID: "c3"}}, nil
	}

	s := newWorkbookTestService(repo)
	graph, err := s.GetWorkbookGraph(context.Background(), "wb-g5", "ws-g5")
	require.NoError(t, err)
	require.Len(t, graph.Nodes, 2)

	nodeByID := map[string]responses.GraphNode{}
	for _, n := range graph.Nodes {
		nodeByID[n.ID] = n
	}
	assert.Equal(t, 10, nodeByID["t1"].RowCount)
	assert.Equal(t, 2, nodeByID["t1"].ColumnCount)
	assert.Equal(t, 5, nodeByID["t2"].RowCount)
	assert.Equal(t, 1, nodeByID["t2"].ColumnCount)
}

func TestCreateWorkbook_UniqueViolationIsConflict(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkspaceEntitlementFn: func(context.Context, string) (*models.WorkspaceEntitlement, error) {
			return &models.WorkspaceEntitlement{TotalLiveTables: 100}, nil
		},
		createWorkbookFn: func(context.Context, *models.Workbook) error {
			return fmt.Errorf(`ERROR: duplicate key value violates unique constraint "uq_workbooks_workspace_name" (SQLSTATE 23505)`)
		},
	}
	_, err := newWorkbookTestService(repo).CreateWorkbook(context.Background(), &requests.CreateWorkbookRequest{
		WorkspaceID: "ws-1",
		Name:        "Taken",
	}, "user-1")
	require.Error(t, err)
	var domain *backenderrors.DomainError
	require.ErrorAs(t, err, &domain)
	assert.Equal(t, http.StatusConflict, domain.StatusCode)
	assert.Equal(t, backenderrors.CodeDuplicateWorkbook, domain.Code)
	assert.Contains(t, strings.ToLower(domain.Message), "already exists")
}
