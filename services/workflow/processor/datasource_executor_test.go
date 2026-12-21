package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/prerequisites"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// MockDataManager is a mock implementation of data.Manager
type MockDataManager struct {
	mock mock.Mock
	// outOfScopeTargets lists "table:column" cross-table targets that CheckCrossTableTarget
	// refuses; every other target is in scope.
	outOfScopeTargets map[string]bool
	// fakeBlank, when non-nil, makes ReserveExpansionRowsWithCells behave like the real
	// repository: it hands out blankRows first (table order) and then new row IDs, and
	// records each call in reserveCalls (one entry per call, one []CellData per row).
	fakeBlank    bool
	blankRows    []string
	newRowSeq    int
	reserveCalls [][][]entities.CellData
	// expansionKeys fakes TableRow."expansionKey" (row ID -> key) for the list re-run
	// methods; expansionChildren is what GetExpansionChildRowIDs returns.
	keysMu            sync.Mutex
	expansionKeys     map[string]string
	expansionChildren []string
	childLookups      int     // GetExpansionChildRowIDs calls
	rowKeysErrs       []error // GetRowExpansionKeys returns these, one per call, before succeeding
}

func (m *MockDataManager) GetRowExpansionKeys(_ context.Context, rowIDs []string) (map[string]string, error) {
	m.keysMu.Lock()
	defer m.keysMu.Unlock()
	if len(m.rowKeysErrs) > 0 {
		err := m.rowKeysErrs[0]
		m.rowKeysErrs = m.rowKeysErrs[1:]
		return nil, err
	}
	out := map[string]string{}
	for _, id := range rowIDs {
		if k := m.expansionKeys[id]; k != "" {
			out[id] = k
		}
	}
	return out, nil
}

func (m *MockDataManager) MatchExpansionKeys(_ context.Context, _ string, keys []string) (map[string]string, error) {
	m.keysMu.Lock()
	defer m.keysMu.Unlock()
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	out := map[string]string{}
	for id, k := range m.expansionKeys {
		if want[k] {
			out[k] = id
		}
	}
	return out, nil
}

func (m *MockDataManager) SetRowExpansionKey(_ context.Context, rowID, key string) error {
	m.keysMu.Lock()
	defer m.keysMu.Unlock()
	if m.expansionKeys == nil {
		m.expansionKeys = map[string]string{}
	}
	if m.expansionKeys[rowID] == "" {
		m.expansionKeys[rowID] = key
	}
	return nil
}

func (m *MockDataManager) GetExpansionChildRowIDs(_ context.Context, _, _, _, _ string) ([]string, error) {
	m.keysMu.Lock()
	defer m.keysMu.Unlock()
	m.childLookups++
	return m.expansionChildren, nil
}

// useFakeBlankRows turns on the fake reservation with the given pre-existing blank rows.
func (m *MockDataManager) useFakeBlankRows(blank []string) {
	m.fakeBlank = true
	m.blankRows = append([]string(nil), blank...)
}

func (m *MockDataManager) CheckCrossTableTarget(_ context.Context, _, targetTableID, columnID string) error {
	if m.outOfScopeTargets[targetTableID+":"+columnID] {
		return data.ErrCrossTableRefOutOfScope
	}
	return nil
}

func (m *MockDataManager) SaveCellResult(ctx context.Context, cell entities.CellData) error {
	args := m.mock.Called(ctx, cell)
	return args.Error(0)
}

func (m *MockDataManager) SaveCellResultVersioned(ctx context.Context, cell entities.CellData) (int, error) {
	args := m.mock.Called(ctx, cell)
	return args.Int(0), args.Error(1)
}

func (m *MockDataManager) BulkUpsertCells(ctx context.Context, cells []entities.CellData) error {
	args := m.mock.Called(ctx, cells)
	return args.Error(0)
}

func (m *MockDataManager) SkipQueuedCells(ctx context.Context, jobID string, rowIDs []string, message string) error {
	return nil
}

func (m *MockDataManager) GetCell(ctx context.Context, rowID string, columnID string) (*entities.CellData, error) {
	args := m.mock.Called(ctx, rowID, columnID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.CellData), args.Error(1)
}

func (m *MockDataManager) GetCellsByRow(ctx context.Context, rowID string, fields []string) (map[string]*entities.CellData, error) {
	args := m.mock.Called(ctx, rowID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]*entities.CellData), args.Error(1)
}

func (m *MockDataManager) GetLastNCellsByColumn(ctx context.Context, columnID string, n int, fields []string) ([]*entities.CellData, error) {
	args := m.mock.Called(ctx, columnID, n, fields)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entities.CellData), args.Error(1)
}

func (m *MockDataManager) GetCellsByRowsAndColumns(ctx context.Context, rowIDs []string, columnIDs []string, fields []string) ([]*entities.CellData, error) {
	args := m.mock.Called(ctx, rowIDs, columnIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entities.CellData), args.Error(1)
}

func (m *MockDataManager) GetTableColumns(ctx context.Context, tableInstanceID string) ([]*entities.TableColumn, error) {
	args := m.mock.Called(ctx, tableInstanceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entities.TableColumn), args.Error(1)
}

func (m *MockDataManager) GetTableInstance(ctx context.Context, tableInstanceID string, fields []string) (*entities.TableInstanceData, error) {
	args := m.mock.Called(ctx, tableInstanceID)
	workspaceID := args.String(1)
	return &entities.TableInstanceData{WorkspaceID: workspaceID}, args.Error(2)
}

func (m *MockDataManager) UpdateDatasourceOffset(ctx context.Context, columnID, expected, next string) (bool, error) {
	if m.fakeBlank {
		return true, nil
	}
	args := m.mock.Called(ctx, columnID, expected, next)
	return args.Bool(0), args.Error(1)
}

func (m *MockDataManager) MarkColumnActionUsageIncremented(ctx context.Context, columnID string, actionID string) error {
	return nil
}

func (m *MockDataManager) BulkCreateTableRows(ctx context.Context, rows []entities.TableRow) error {
	args := m.mock.Called(ctx, rows)
	return args.Error(0)
}

func (m *MockDataManager) BulkCreateTableRowsWithCells(ctx context.Context, rows []entities.TableRow, cells []entities.CellData) error {
	args := m.mock.Called(ctx, rows, cells)
	return args.Error(0)
}

func (m *MockDataManager) GetTableRowCount(ctx context.Context, tableInstanceID string) (int, error) {
	args := m.mock.Called(ctx, tableInstanceID)
	return args.Int(0), args.Error(1)
}

func (m *MockDataManager) GetTableRowIDs(ctx context.Context, tableInstanceID string, limit int) ([]string, error) {
	args := m.mock.Called(ctx, tableInstanceID, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockDataManager) ReserveExpansionRowsWithCells(ctx context.Context, tableInstanceID string, rows []entities.ExpansionRow, createdByUserID string) ([]string, int, error) {
	rowCells := make([][]entities.CellData, len(rows))
	for i := range rows {
		rowCells[i] = rows[i].Cells
	}
	if m.fakeBlank {
		m.reserveCalls = append(m.reserveCalls, rowCells)
		ids := make([]string, 0, len(rowCells))
		reused := len(rowCells)
		if reused > len(m.blankRows) {
			reused = len(m.blankRows)
		}
		ids = append(ids, m.blankRows[:reused]...)
		m.blankRows = m.blankRows[reused:]
		for len(ids) < len(rowCells) {
			m.newRowSeq++
			ids = append(ids, fmt.Sprintf("new-row-%d", m.newRowSeq))
		}
		return ids, reused, nil
	}
	args := m.mock.Called(ctx, tableInstanceID, rowCells, createdByUserID)
	if args.Get(0) == nil {
		return nil, args.Int(1), args.Error(2)
	}
	return args.Get(0).([]string), args.Int(1), args.Error(2)
}

func (m *MockDataManager) UpdateJobQueue(ctx context.Context, job entities.JobQueue) error {
	args := m.mock.Called(ctx, job)
	return args.Error(0)
}

func (m *MockDataManager) GetJobQueueStatus(ctx context.Context, jobID string) (string, error) {
	args := m.mock.Called(ctx, jobID)
	return args.String(0), args.Error(1)
}

func (m *MockDataManager) GetTotalCreditsUsedByJobID(ctx context.Context, jobID string) (int, error) {
	args := m.mock.Called(ctx, jobID)
	return args.Int(0), args.Error(1)
}

func (m *MockDataManager) StartJob(ctx context.Context, jobID string, startedAt time.Time) (bool, error) {
	args := m.mock.Called(ctx, jobID, startedAt)
	return args.Bool(0), args.Error(1)
}

func (m *MockDataManager) TouchJobs(ctx context.Context, jobIDs []string) error {
	return m.mock.Called(ctx, jobIDs).Error(0)
}

func (m *MockDataManager) ListStaleJobs(ctx context.Context, cutoff entities.StaleJobCutoff, afterID string, limit int) ([]entities.JobQueue, error) {
	args := m.mock.Called(ctx, cutoff, afterID, limit)
	jobs, _ := args.Get(0).([]entities.JobQueue)
	return jobs, args.Error(1)
}

func (m *MockDataManager) FailLostJob(ctx context.Context, jobID, tableInstanceID, errMsg string, cutoff entities.StaleJobCutoff) (bool, error) {
	args := m.mock.Called(ctx, jobID, tableInstanceID, errMsg, cutoff)
	return args.Bool(0), args.Error(1)
}

func (m *MockDataManager) RedriveLostJob(ctx context.Context, jobID, tableInstanceID string, cutoff entities.StaleJobCutoff, maxAttempts int) (bool, error) {
	args := m.mock.Called(ctx, jobID, tableInstanceID, cutoff, maxAttempts)
	return args.Bool(0), args.Error(1)
}

func (m *MockDataManager) UpdateTableInstanceStatus(ctx context.Context, tableInstanceID string, status string) error {
	args := m.mock.Called(ctx, tableInstanceID, status)
	return args.Error(0)
}

func (m *MockDataManager) GetActionRegistryFromDB(ctx context.Context, actionID string) (*entities.ActionRegistry, error) {
	args := m.mock.Called(ctx, actionID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.ActionRegistry), args.Error(1)
}

func (m *MockDataManager) GetActionPackageFromDB(ctx context.Context, packageID string) (*entities.ActionPackage, error) {
	args := m.mock.Called(ctx, packageID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.ActionPackage), args.Error(1)
}

func (m *MockDataManager) GetWaterfallTemplateFromDB(ctx context.Context, waterfallID string) (*entities.WaterfallTemplate, error) {
	args := m.mock.Called(ctx, waterfallID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.WaterfallTemplate), args.Error(1)
}

func (m *MockDataManager) GetOrganizationApiKeyFromDB(ctx context.Context, organizationID, workspaceID, packageID string) (*entities.OrganizationApiKey, error) {
	args := m.mock.Called(ctx, organizationID, workspaceID, packageID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.OrganizationApiKey), args.Error(1)
}

func (m *MockDataManager) GetOrganizationApiKeyByID(ctx context.Context, id string) (*entities.OrganizationApiKey, error) {
	args := m.mock.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.OrganizationApiKey), args.Error(1)
}

func (m *MockDataManager) GetAllActionRegistries(ctx context.Context) (map[string]*entities.ActionRegistry, error) {
	args := m.mock.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]*entities.ActionRegistry), args.Error(1)
}

func (m *MockDataManager) GetAllActionPackages(ctx context.Context) (map[string]*entities.ActionPackage, error) {
	args := m.mock.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]*entities.ActionPackage), args.Error(1)
}

func (m *MockDataManager) GetAllWaterfallTemplates(ctx context.Context) (map[string]*entities.WaterfallTemplate, error) {
	args := m.mock.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]*entities.WaterfallTemplate), args.Error(1)
}

func (m *MockDataManager) GetAllOrganizationApiKeys(ctx context.Context) (map[string]*entities.OrganizationApiKey, error) {
	args := m.mock.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]*entities.OrganizationApiKey), args.Error(1)
}

func (m *MockDataManager) GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error) {
	args := m.mock.Called(ctx, workspaceID)
	return args.String(0), args.Error(1)
}

func (m *MockDataManager) GetActiveRichAPIWorkspaceKey(ctx context.Context, workspaceID string) (*entities.OrganizationApiKey, error) {
	args := m.mock.Called(ctx, workspaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.OrganizationApiKey), args.Error(1)
}

func (m *MockDataManager) GetVerifiedWorkspaceAPIKeyByPackageKey(ctx context.Context, workspaceID, packageKey string) (*entities.OrganizationApiKey, error) {
	args := m.mock.Called(ctx, workspaceID, packageKey)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.OrganizationApiKey), args.Error(1)
}

func (m *MockDataManager) GetAIModelFromDB(ctx context.Context, modelID string) (*entities.AIModel, error) {
	args := m.mock.Called(ctx, modelID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.AIModel), args.Error(1)
}

func (m *MockDataManager) GetAllAIModels(ctx context.Context) (map[string]*entities.AIModel, error) {
	args := m.mock.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]*entities.AIModel), args.Error(1)
}

func (m *MockDataManager) GetPrompt(ctx context.Context, promptID string) (*entities.Prompt, error) {
	args := m.mock.Called(ctx, promptID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.Prompt), args.Error(1)
}

func (m *MockDataManager) GetCellByTableAndColumn(ctx context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error) {
	args := m.mock.Called(ctx, sourceTableID, tableInstanceID, columnID, rowIndex)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.CellData), args.Error(1)
}

func (m *MockDataManager) LookupCellByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error) {
	args := m.mock.Called(ctx, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.CellData), args.Error(1)
}

func (m *MockDataManager) LookupCountByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error) {
	args := m.mock.Called(ctx, sourceTableID, targetTableID, matchColumnID, searchValue)
	return args.Int(0), args.Error(1)
}

func (m *MockDataManager) UpsertRowByKey(ctx context.Context, sourceTableID, targetTableID, dedupKeyColumnID, dedupKeyValue, createdByUserID string, cellValues map[string]any) (string, bool, error) {
	args := m.mock.Called(ctx, sourceTableID, targetTableID, dedupKeyColumnID, dedupKeyValue, createdByUserID, cellValues)
	return args.String(0), args.Bool(1), args.Error(2)
}

func (m *MockDataManager) CreateJobQueue(ctx context.Context, job *entities.JobQueue) error {
	args := m.mock.Called(ctx, job)
	return args.Error(0)
}

func (m *MockDataManager) GetRowIDByIndex(ctx context.Context, tableInstanceID string, rowIndex int) (string, error) {
	args := m.mock.Called(ctx, tableInstanceID, rowIndex)
	return args.String(0), args.Error(1)
}

func (m *MockDataManager) GetOrCreateRowIDByIndex(ctx context.Context, tableInstanceID string, rowIndex int, createdByUserID string) (string, error) {
	args := m.mock.Called(ctx, tableInstanceID, rowIndex, createdByUserID)
	return args.String(0), args.Error(1)
}

func (m *MockDataManager) GetRowIndexByID(ctx context.Context, tableInstanceID string, rowID string) (int, error) {
	args := m.mock.Called(ctx, tableInstanceID, rowID)
	return args.Int(0), args.Error(1)
}

func (m *MockDataManager) GetEnrichmentCache(ctx context.Context, provider string, actionType string, inputHash string) (*entities.EnrichmentCache, error) {
	args := m.mock.Called(ctx, provider, actionType, inputHash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entities.EnrichmentCache), args.Error(1)
}

func (m *MockDataManager) SetEnrichmentCache(ctx context.Context, entry *entities.EnrichmentCache) error {
	args := m.mock.Called(ctx, entry)
	return args.Error(0)
}

// Helper function to create test executor
func createTestExecutor(dataManager data.Manager) *WorkflowExecutor {
	config := &entities.Config{
		MaxRowExpansionLimit: 1000,
	}
	logger := clients.NewLogger(config)

	return &WorkflowExecutor{
		dataManager:        dataManager,
		logger:             logger,
		config:             config,
		lruCacheManager:    lru.NewCacheManager(logger, config),
		conditionEvaluator: &prerequisites.Evaluator{},
	}
}

// Helper function to create test column
func createTestDatasourceColumn() *entities.TableColumn {
	config := entities.ColumnConfig{
		ActionID: "test-action",
		OutputMapping: map[string]string{
			"email":  "$.results[*].email",
			"name":   "$.results[*].name",
			"status": "$.results[*].status",
		},
	}
	configBytes, _ := json.Marshal(config)
	configStr := string(configBytes)

	return &entities.TableColumn{
		ID:               uuid.New().String(),
		ColumnType:       "datasource",
		DatasourceConfig: &configStr,
	}
}

// Helper function to create test workflow message
func createTestWorkflowMessage(isColumnLevel bool) *entities.WorkflowMessage {
	jobID := uuid.New().String()
	tableInstanceID := uuid.New().String()
	var columnID *string

	if isColumnLevel {
		cid := uuid.New().String()
		columnID = &cid
	}

	return &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{
			JobId:           jobID,
			TableInstanceID: tableInstanceID,
			OrganizationID:  uuid.New().String(),
			UserID:          uuid.New().String(),
			ColumnID:        columnID,
			RowIDs:          []string{uuid.New().String()},
		},
	}
}

// Test preExtractChildColumns with no OutputMapping
func TestPreExtractChildColumns_NoOutputMapping(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	column := createTestDatasourceColumn()
	configBytes, _ := json.Marshal(entities.ColumnConfig{})
	configStr := string(configBytes)
	column.DatasourceConfig = &configStr

	ctx := context.Background()

	extractions, maxLen, err := executor.preExtractChildColumns(ctx, column, map[string]interface{}{})

	assert.NoError(t, err)
	assert.Empty(t, extractions)
	assert.Equal(t, 0, maxLen)
}

// Test helper functions
func TestCreateTestDatasourceColumn(t *testing.T) {
	column := createTestDatasourceColumn()

	assert.NotEmpty(t, column.ID)
	assert.Equal(t, "datasource", column.ColumnType)
	assert.NotNil(t, column.DatasourceConfig)

	var config entities.ColumnConfig
	err := json.Unmarshal([]byte(*column.DatasourceConfig), &config)
	assert.NoError(t, err)
	assert.NotEmpty(t, config.ActionID)
	assert.NotEmpty(t, config.OutputMapping)
}

func TestCreateTestWorkflowMessage(t *testing.T) {
	tests := []struct {
		name          string
		isColumnLevel bool
		expectColumn  bool
	}{
		{
			name:          "column level execution",
			isColumnLevel: true,
			expectColumn:  true,
		},
		{
			name:          "row level execution",
			isColumnLevel: false,
			expectColumn:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := createTestWorkflowMessage(tt.isColumnLevel)

			assert.NotEmpty(t, msg.EventPayload.JobId)
			assert.NotEmpty(t, msg.EventPayload.TableInstanceID)
			assert.NotEmpty(t, msg.EventPayload.OrganizationID)
			assert.NotEmpty(t, msg.EventPayload.UserID)
			assert.NotEmpty(t, msg.EventPayload.RowIDs)

			if tt.expectColumn {
				assert.NotNil(t, msg.EventPayload.ColumnID)
				assert.True(t, msg.EventPayload.IsColumnLevelExecution())
			} else {
				assert.Nil(t, msg.EventPayload.ColumnID)
				assert.False(t, msg.EventPayload.IsColumnLevelExecution())
			}
		})
	}
}

// --- Pagination loop test infrastructure ---

// paginationMockEngine implements ColumnEngine for controlling pagination loop behavior.
// Each call to Execute returns the next pre-configured response.
type paginationMockEngine struct {
	calls     int
	requests  []*utils.ExecutionRequest
	responses []*utils.ExecutionResult
	errors    []error
}

func (m *paginationMockEngine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	idx := m.calls
	m.calls++
	m.requests = append(m.requests, req)
	if idx >= len(m.responses) {
		return nil, fmt.Errorf("paginationMockEngine: unexpected call %d (only %d responses configured)", idx, len(m.responses))
	}
	return m.responses[idx], m.errors[idx]
}

func (m *paginationMockEngine) Validate(node *entities.Node) error { return nil }
func (m *paginationMockEngine) GetType() string                    { return "datasource" }

// buildMockAPIResponse creates a mock API response with `count` items.
// Each item has an "email" field, suitable for JSONPath extraction via $.results[*].email
func buildMockAPIResponse(count int) map[string]interface{} {
	results := make([]interface{}, count)
	for i := 0; i < count; i++ {
		results[i] = map[string]interface{}{
			"email": fmt.Sprintf("user%d@example.com", i),
		}
	}
	return map[string]interface{}{"results": results}
}

// createTestActionRegistry creates an ActionRegistry with pagination config, output schema,
// and an optional pricing config JSON string (pass "" for no pricing).
func createTestActionRegistry(actionID string, paginationJSON string, outputSchema string, pricingConfig string) *entities.ActionRegistry {
	actionConfig := fmt.Sprintf(`{"pagination":%s}`, paginationJSON)
	return &entities.ActionRegistry{
		ID:                    actionID,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputSchema,
		PricingConfig:         pricingConfig,
	}
}

// MockRedisClient is a testify-mock implementation of clients.RedisClient for unit tests.
type MockRedisClient struct {
	mock mock.Mock
}

func (m *MockRedisClient) Get(ctx context.Context, key string, dest *string) error {
	args := m.mock.Called(ctx, key, dest)
	return args.Error(0)
}

func (m *MockRedisClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	args := m.mock.Called(ctx, key, value, expiration)
	return args.Error(0)
}

func (m *MockRedisClient) XAdd(ctx context.Context, stream string, values map[string]interface{}) (string, error) {
	args := m.mock.Called(ctx, stream, values)
	return args.String(0), args.Error(1)
}

func (m *MockRedisClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
	callArgs := m.mock.Called(append([]interface{}{ctx, script, keys}, args...)...)
	return callArgs.Get(0), callArgs.Error(1)
}

func (m *MockRedisClient) Subscribe(ctx context.Context, channels ...string) *redis.PubSub {
	return nil
}

func (m *MockRedisClient) Publish(ctx context.Context, channel string, message string) error {
	return nil
}

func (m *MockRedisClient) Del(ctx context.Context, key string) error {
	return nil
}

func (m *MockRedisClient) RawClient() *redis.Client { return nil }

// createPaginationTestColumn creates a datasource column with output mapping for email extraction.
func createPaginationTestColumn(actionID string) *entities.TableColumn {
	config := entities.ColumnConfig{
		ActionID: actionID,
		OutputMapping: map[string]string{
			"email": "child-col-email",
		},
	}
	configBytes, _ := json.Marshal(config)
	configStr := string(configBytes)

	return &entities.TableColumn{
		ID:               uuid.New().String(),
		ColumnType:       "datasource",
		ActionID:         &actionID,
		DatasourceConfig: &configStr,
	}
}

// createPaginationTestExecutor creates a WorkflowExecutor with a mock engine injected.
func createPaginationTestExecutor(dataManager data.Manager, mockEng *paginationMockEngine) *WorkflowExecutor {
	config := &entities.Config{
		MaxRowExpansionLimit:      1000,
		DefaultPaginationMaxRows:  100,
		DefaultPaginationPageSize: 10,
	}
	logger := clients.NewLogger(config)

	executor := &WorkflowExecutor{
		dataManager:        dataManager,
		logger:             logger,
		config:             config,
		lruCacheManager:    lru.NewCacheManager(logger, config),
		conditionEvaluator: &prerequisites.Evaluator{},
		engineFactory: &EngineFactory{
			datasourceEngine: mockEng,
		},
	}
	return executor
}

// setupPaginationMocks configures the common mock expectations for pagination loop tests.
// Returns the mock engine with pre-configured responses.
func setupPaginationMocks(
	t *testing.T,
	mockData *MockDataManager,
	actionID string,
	emptyRowIDs []string,
	paginationJSON string,
) {
	t.Helper()
	outputSchema := `[{"name":"email","outputPath":"$.results[*].email"}]`
	registry := createTestActionRegistry(actionID, paginationJSON, outputSchema, "")

	// Row allocation goes through ReserveExpansionRowsWithCells (fake: blank rows first, then new).
	mockData.useFakeBlankRows(emptyRowIDs)
	// GetActionRegistryFromDB — called twice: once in executeDatasourceColumnOnce (config parsing), once in preExtractChildColumns
	mockData.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)
	// GetTableInstance
	mockData.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "workspace-1", nil)
	// BulkUpsertCells — for update mode (filling existing rows)
	mockData.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Maybe()
	// BulkCreateTableRowsWithCells — for append mode (creating new rows)
	mockData.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	// BulkCreateTableRows — fallback for append mode without cells
	mockData.mock.On("BulkCreateTableRows", mock.Anything, mock.Anything).Return(nil).Maybe()
}

// --- Pagination loop tests ---

func TestExecuteDatasourceColumnOnce_CursorPagination_SinglePage(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-cursor-1"

	emptyRowIDs := []string{"row-1", "row-2", "row-3"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":5,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	// Single page: 3 results, no next cursor → loop exits after 1 call
	apiResp := buildMockAPIResponse(3)
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: apiResp, Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 3, rowsAffected)
	assert.Equal(t, 1, mockEng.calls, "should make exactly 1 API call")
}

func TestExecuteDatasourceColumnOnce_CursorPagination_MultiPage(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-cursor-2"

	emptyRowIDs := []string{"row-1", "row-2"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":5,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	// 3 pages: page 1 has cursor, page 2 has cursor, page 3 has no cursor
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(5), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "cursor-1"}},
			{Value: buildMockAPIResponse(5), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "cursor-2"}},
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil, nil, nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 13, rowsAffected) // 5 + 5 + 3
	assert.Equal(t, 3, mockEng.calls, "should make exactly 3 API calls")
}

func TestExecuteDatasourceColumnOnce_CursorPagination_StopsAtMaxCount(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-cursor-3"

	emptyRowIDs := []string{}
	// maxCount=12, pageSize=5 → should stop after 3 pages (5+5+2), effectivePageSize clamped to 2 on last page
	paginationJSON := `{"type":"cursor","max_count":12,"page_size":5,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(5), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "c1"}},
			{Value: buildMockAPIResponse(5), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "c2"}},
			{Value: buildMockAPIResponse(2), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "c3"}},
			// This 4th response should never be reached because maxCount is hit
			{Value: buildMockAPIResponse(5), Status: entities.CellStatusCompleted, Metadata: map[string]any{"next_cursor": "c4"}},
		},
		errors: []error{nil, nil, nil, nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 12, rowsAffected)
	assert.Equal(t, 3, mockEng.calls, "should stop at 3 calls due to maxCount")
	// Verify the 3rd request had effectivePageSize clamped to 2
	assert.Equal(t, 2, mockEng.requests[2].PageSize, "last page should have effectivePageSize=2")
}

func TestExecuteDatasourceColumnOnce_OffsetPagination_LastPageDetection(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-offset-1"

	emptyRowIDs := []string{"row-1"}
	paginationJSON := `{"type":"offset","max_count":1000,"page_size":10}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	// 2 full pages + 1 partial page (7 < 10 pageSize) → last page detected
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(10), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
			{Value: buildMockAPIResponse(10), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
			{Value: buildMockAPIResponse(7), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil, nil, nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 27, rowsAffected) // 10 + 10 + 7
	assert.Equal(t, 3, mockEng.calls)
}

func TestExecuteDatasourceColumnOnce_OffsetPagination_OffsetAdvances(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-offset-2"

	emptyRowIDs := []string{}
	paginationJSON := `{"type":"offset","max_count":1000,"page_size":10}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	// 2 full pages, then partial → verify cursor strings passed to engine
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(10), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
			{Value: buildMockAPIResponse(10), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil, nil, nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	_, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 3, mockEng.calls)

	// Verify offset advances: first call cursor="", second="10", third="20"
	assert.Equal(t, "", mockEng.requests[0].CurrentCursor)
	assert.Equal(t, "10", mockEng.requests[1].CurrentCursor)
	assert.Equal(t, "20", mockEng.requests[2].CurrentCursor)
}

func TestExecuteDatasourceColumnOnce_ZeroResults(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-zero-1"

	emptyRowIDs := []string{"row-1"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	// API returns 0 results on first call
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(0), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 0, rowsAffected)
	assert.Equal(t, 1, mockEng.calls, "should make 1 call then break on zero results")
}

func TestExecuteDatasourceColumnOnce_APIError(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-err-1"

	emptyRowIDs := []string{"row-1"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	// Engine returns error on first call
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{nil},
		errors:    []error{fmt.Errorf("API connection timeout")},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "datasource engine execution failed")
	assert.Equal(t, 0, rowsAffected)
	assert.Equal(t, 1, mockEng.calls)
}

func TestExecuteDatasourceColumnOnce_MaxIterationsSafety(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-safety-1"

	emptyRowIDs := []string{}
	// maxCount=30, pageSize=10 → maxIterations = (30/10)+2 = 5
	paginationJSON := `{"type":"cursor","max_count":30,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	// Create more responses than maxIterations to prove the safety limit works.
	// maxCount=30, pageSize=10 → 3 pages fill maxCount, loop should stop at maxCount guard.
	responses := make([]*utils.ExecutionResult, 10)
	errs := make([]error, 10)
	for i := 0; i < 10; i++ {
		responses[i] = &utils.ExecutionResult{
			Value:    buildMockAPIResponse(10),
			Status:   entities.CellStatusCompleted,
			Metadata: map[string]any{"next_cursor": fmt.Sprintf("c%d", i+1)},
		}
		errs[i] = nil
	}

	mockEng := &paginationMockEngine{
		responses: responses,
		errors:    errs,
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 30, rowsAffected, "should stop at maxCount=30")
	assert.LessOrEqual(t, mockEng.calls, 5, "should not exceed maxIterations=(30/10)+2=5")
}

func TestExecuteDatasourceColumnOnce_ConfigDefaults(t *testing.T) {
	t.Run("no action registry uses defaults", func(t *testing.T) {
		mockData := new(MockDataManager)

		mockData.useFakeBlankRows(nil)
		// ActionRegistry not found → defaults used
		mockData.mock.On("GetActionRegistryFromDB", mock.Anything, mock.Anything).Return(nil, errors.New("not found"))
		mockData.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "ws-1", nil)
		mockData.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Maybe()
		mockData.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

		// Single page, 3 results, no cursor → stops
		// Note: without ActionRegistry, preExtractChildColumns can't get OutputParameterSchema,
		// so apiResultCount=0 and the loop breaks immediately. We verify the default pageSize is used.
		mockEng := &paginationMockEngine{
			responses: []*utils.ExecutionResult{
				{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
			},
			errors: []error{nil},
		}

		executor := createPaginationTestExecutor(mockData, mockEng)
		workflowMsg := createTestWorkflowMessage(true)

		actionID := "missing-action"
		column := createPaginationTestColumn(actionID)
		jobCache := &entities.JobCache{}

		ctx := context.Background()
		rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

		assert.NoError(t, err)
		assert.Equal(t, 0, rowsAffected, "no rows affected because output schema is unavailable")
		// Default pageSize=10 from config, verify it was passed to engine
		assert.Equal(t, 10, mockEng.requests[0].PageSize)
	})

	t.Run("action registry overrides defaults", func(t *testing.T) {
		mockData := new(MockDataManager)
		actionID := "action-config-1"

		emptyRowIDs := []string{}
		paginationJSON := `{"type":"offset","max_count":50,"page_size":25}`
		setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

		// Single partial page → offset pagination detects last page
		mockEng := &paginationMockEngine{
			responses: []*utils.ExecutionResult{
				{Value: buildMockAPIResponse(10), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
			},
			errors: []error{nil},
		}

		executor := createPaginationTestExecutor(mockData, mockEng)
		workflowMsg := createTestWorkflowMessage(true)
		column := createPaginationTestColumn(actionID)
		jobCache := &entities.JobCache{}

		ctx := context.Background()
		rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

		assert.NoError(t, err)
		assert.Equal(t, 10, rowsAffected)
		// PageSize should be 25 from config, not 10 from default
		assert.Equal(t, 25, mockEng.requests[0].PageSize)
	})
}

// TestApplyParamTransformsFromSchema_NilValue verifies that a nil value (e.g. a field that is
// absent in the API response, like repostedBy) is converted to the "nill" sentinel string and
// the IF transform can then produce a meaningful non-nil result.
func TestApplyParamTransformsFromSchema_NilValue(t *testing.T) {
	tests := []struct {
		name        string
		paramSchema map[string]interface{}
		value       interface{}
		expected    interface{}
	}{
		{
			name: "nil value with IF transform returns true branch",
			paramSchema: map[string]interface{}{
				"transform": []interface{}{
					map[string]interface{}{"function": "IF('nill','Post','Repost')"},
				},
			},
			value:    nil,
			expected: "Post",
		},
		{
			name: "non-nil value with IF transform returns false branch",
			paramSchema: map[string]interface{}{
				"transform": []interface{}{
					map[string]interface{}{"function": "IF('nill','Post','Repost')"},
				},
			},
			value:    "someUser",
			expected: "Repost",
		},
		{
			name: "nil value with no transforms returns nil unchanged",
			paramSchema: map[string]interface{}{
				"name": "repostedBy",
			},
			value:    nil,
			expected: nil,
		},
		{
			name:        "nil schema returns nil value unchanged",
			paramSchema: nil,
			value:       nil,
			expected:    nil,
		},
		{
			name: "nil value without IF transform still runs other transforms on nill sentinel",
			paramSchema: map[string]interface{}{
				"transform": []interface{}{
					map[string]interface{}{"function": "UPPER()"},
				},
			},
			value:    nil,
			expected: "NILL",
		},
		{
			name: "non-nil string value passes through transform normally",
			paramSchema: map[string]interface{}{
				"transform": []interface{}{
					map[string]interface{}{"function": "UPPER()"},
				},
			},
			value:    "hello",
			expected: "HELLO",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := applyParamTransformsFromSchema(tt.paramSchema, tt.value)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExecuteDatasourceColumnOnce_UpdateMode(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-update-1"

	// 5 empty rows, API returns 3 results → update mode (3 <= 5)
	emptyRowIDs := []string{"row-1", "row-2", "row-3", "row-4", "row-5"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn(actionID)
	jobCache := &entities.JobCache{}

	ctx := context.Background()
	rowsAffected, err := executor.executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)

	assert.NoError(t, err)
	assert.Equal(t, 3, rowsAffected, "should update 3 existing rows")
	assert.Equal(t, 1, mockEng.calls)
}

// createPaginationTestExecutorWithRedis is like createPaginationTestExecutor but also
// injects a mock Redis client so credit-deduction tests can assert on XAdd calls.
func createPaginationTestExecutorWithRedis(dataManager data.Manager, mockEng *paginationMockEngine, redisClient clients.RedisClient) *WorkflowExecutor {
	executor := createPaginationTestExecutor(dataManager, mockEng)
	executor.redisClient = redisClient
	return executor
}

// setupCreditPaginationMocks is like setupPaginationMocks but also sets a PricingConfig
// on the returned registry so the credit deduction path is exercised.
func setupCreditPaginationMocks(
	t *testing.T,
	mockData *MockDataManager,
	actionID string,
	emptyRowIDs []string,
	paginationJSON string,
	pricingConfig string,
) *entities.ActionRegistry {
	t.Helper()
	outputSchema := `[{"name":"email","outputPath":"$.results[*].email"}]`
	registry := createTestActionRegistry(actionID, paginationJSON, outputSchema, pricingConfig)

	mockData.useFakeBlankRows(emptyRowIDs)
	mockData.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)
	mockData.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "workspace-1", nil)
	mockData.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Maybe()
	mockData.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	mockData.mock.On("BulkCreateTableRows", mock.Anything, mock.Anything).Return(nil).Maybe()
	return registry
}

// --- Credit deduction tests ---

// TestExecuteDatasourceColumnOnce_Credits_PerRecord_Charged verifies that per_record=1.0
// with 3 rows written results in XAdd being called with delta=3000 milicredits.
func TestExecuteDatasourceColumnOnce_Credits_PerRecord_Charged(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-credit-per-record-1"
	emptyRowIDs := []string{"row-1", "row-2", "row-3"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	pricingConfig := `{"credits":{"per_record":1.0}}`
	setupCreditPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON, pricingConfig)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	mockRedis := &MockRedisClient{}

	executor := createPaginationTestExecutorWithRedis(mockData, mockEng, mockRedis)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 3, rowsAffected)
	mockRedis.mock.AssertExpectations(t)
}

// TestExecuteDatasourceColumnOnce_Credits_PerRecord_FractionalExact verifies that
// per_record=0.5 with 3 rows charges exactly 1500 milicredits.
func TestExecuteDatasourceColumnOnce_Credits_PerRecord_FractionalExact(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-credit-per-record-2"
	emptyRowIDs := []string{"row-1", "row-2", "row-3"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	pricingConfig := `{"credits":{"per_record":0.5}}`
	setupCreditPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON, pricingConfig)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	mockRedis := &MockRedisClient{}

	executor := createPaginationTestExecutorWithRedis(mockData, mockEng, mockRedis)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 3, rowsAffected)
	mockRedis.mock.AssertExpectations(t)
}

// TestExecuteDatasourceColumnOnce_Credits_Basic_Charged verifies that basic=5 results
// in a flat charge of 5000 milicredits regardless of how many rows were written.
func TestExecuteDatasourceColumnOnce_Credits_Basic_Charged(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-credit-basic-1"
	emptyRowIDs := []string{"row-1", "row-2", "row-3"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	pricingConfig := `{"credits":{"basic":5}}`
	setupCreditPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON, pricingConfig)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	mockRedis := &MockRedisClient{}

	executor := createPaginationTestExecutorWithRedis(mockData, mockEng, mockRedis)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 3, rowsAffected)
	mockRedis.mock.AssertExpectations(t)
}

// An empty per-record import releases the full hold for the catalog limit.
func TestExecuteDatasourceColumnOnce_Credits_PerRecord_ZeroRows_ReleasesReservation(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-credit-zero-rows"
	emptyRowIDs := []string{"row-1"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	pricingConfig := `{"credits":{"per_record":1.0}}`
	setupCreditPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON, pricingConfig)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(0), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	mockRedis := &MockRedisClient{}

	executor := createPaginationTestExecutorWithRedis(mockData, mockEng, mockRedis)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 0, rowsAffected)
	mockRedis.mock.AssertExpectations(t)
}

func TestHostedDatasourceStopsWhenRegistryUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "lookup fails", err: errors.New("registry unavailable")},
		{name: "action missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const actionID = "lead-search"
			mockData := new(MockDataManager)
			mockData.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(nil, tc.err)
			mockData.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "workspace-1", nil).Maybe()
			mockEng := &paginationMockEngine{}
			executor := createPaginationTestExecutor(mockData, mockEng)
			executor.config.Features.PlatformProvidersEnabled = true

			rows, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

			assert.Zero(t, rows)
			assert.Zero(t, mockEng.calls)
			assert.ErrorContains(t, err, "datasource action pricing")
			if tc.err != nil {
				assert.ErrorIs(t, err, tc.err)
			}
		})
	}
}

func TestHostedLeadSearchReducedLimitReleasesReservation(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "empty result"},
		{name: "provider failure", err: fmt.Errorf("provider unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockData := new(MockDataManager)
			const actionID = "lead-search"
			registry := setupCreditPaginationMocks(t, mockData, actionID, []string{"row-1"},
				`{"type":"page","max_count":1000,"page_size":25}`,
				`{"credits":{"per_record":0.42}}`)
			registry.ActionKey = "texau-lead-search"
			column := createPaginationTestColumn(actionID)
			config := `{"input_mapping":{"limit":25},"output_mapping":{"email":"child-col-email"}}`
			column.DatasourceConfig = &config

			mockEng := &paginationMockEngine{
				responses: []*utils.ExecutionResult{
					{Value: buildMockAPIResponse(0), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
				},
				errors: []error{tc.err},
			}
			mockRedis := &MockRedisClient{}
			executor := createPaginationTestExecutorWithRedis(mockData, mockEng, mockRedis)
			executor.config.Features.PlatformProvidersEnabled = true

			rows, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), column, &entities.JobCache{})

			if tc.err == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, tc.err)
			}
			assert.Zero(t, rows)
			mockRedis.mock.AssertExpectations(t)
		})
	}
}

// TestExecuteDatasourceColumnOnce_Credits_NoPricingConfig_NotCharged verifies that
// when no PricingConfig is set on the action registry, no credit message is sent.
func TestExecuteDatasourceColumnOnce_Credits_NoPricingConfig_NotCharged(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-credit-no-pricing"
	emptyRowIDs := []string{"row-1", "row-2"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	// pricingConfig="" → ParsePricingCredits returns zero values → totalCredits=0
	setupCreditPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON, "")

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(2), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
		},
		errors: []error{nil},
	}

	// No XAdd expectation registered — if XAdd is called the mock will fail the test.
	mockRedis := &MockRedisClient{}

	executor := createPaginationTestExecutorWithRedis(mockData, mockEng, mockRedis)
	rowsAffected, err := executor.executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), createPaginationTestColumn(actionID), &entities.JobCache{})

	assert.NoError(t, err)
	assert.Equal(t, 2, rowsAffected)
	mockRedis.mock.AssertNumberOfCalls(t, "XAdd", 0)
}

// --- isArrayParam tests ---

func TestIsArrayParam(t *testing.T) {
	tests := []struct {
		name     string
		schema   map[string]interface{}
		expected bool
	}{
		{
			name:     "type is array",
			schema:   map[string]interface{}{"name": "locations", "type": "array"},
			expected: true,
		},
		{
			name:     "type is text",
			schema:   map[string]interface{}{"name": "email", "type": "text"},
			expected: false,
		},
		{
			name:     "type is missing",
			schema:   map[string]interface{}{"name": "email"},
			expected: false,
		},
		{
			name:     "empty schema",
			schema:   map[string]interface{}{},
			expected: false,
		},
		{
			name:     "nil schema",
			schema:   nil,
			expected: false,
		},
		{
			name:     "type is number",
			schema:   map[string]interface{}{"name": "count", "type": "number"},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := utils.IsArrayParam(tt.schema)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// --- preExtractChildColumns: array-type param tests ---

// buildOutputSchema builds a JSON output parameter schema string.
// params is a slice of {name, outputPath, type} maps.
func buildOutputSchema(params []map[string]string) string {
	items := make([]interface{}, 0, len(params))
	for _, p := range params {
		item := map[string]interface{}{
			"name":       p["name"],
			"outputPath": p["outputPath"],
		}
		if t, ok := p["type"]; ok && t != "" {
			item["type"] = t
		}
		items = append(items, item)
	}
	b, _ := json.Marshal(items)
	return string(b)
}

// TestPreExtractChildColumns_ArrayTypeDoesNotInflateMaxLen ensures that an
// array-typed param (e.g. locations with 2 results) contributes only 1 to
// maxLen — preventing the creation of extra rows.
func TestPreExtractChildColumns_ArrayTypeDoesNotInflateMaxLen(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)
	ctx := context.Background()

	// Action has two output params:
	//   - "email"    (non-array, 1 result per company)
	//   - "locations" (array, 2 results — should NOT make maxLen=2)
	outputSchema := buildOutputSchema([]map[string]string{
		{"name": "email", "outputPath": "$.email", "type": "text"},
		{"name": "locations", "outputPath": "$.addresses[*].country", "type": "array"},
	})
	actionID := "action-array-maxlen"
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		OutputParameterSchema: outputSchema,
	}
	mockData.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)

	colCfg := entities.ColumnConfig{
		ActionID: actionID,
		OutputMapping: map[string]string{
			"email":     "child-col-email",
			"locations": "child-col-locations",
		},
	}
	cfgBytes, _ := json.Marshal(colCfg)
	cfgStr := string(cfgBytes)
	column := &entities.TableColumn{
		ID:               "parent-col",
		ColumnType:       "datasource",
		ActionID:         &actionID,
		DatasourceConfig: &cfgStr,
	}

	// API response: one company with 2 addresses
	apiResponse := map[string]interface{}{
		"email": "ceo@acme.com",
		"addresses": []interface{}{
			map[string]interface{}{"country": "USA"},
			map[string]interface{}{"country": "Canada"},
		},
	}

	extractions, maxLen, err := executor.preExtractChildColumns(ctx, column, apiResponse)

	assert.NoError(t, err)
	// maxLen must be 1 — array param (len=2) should NOT push it to 2
	assert.Equal(t, 1, maxLen, "array-typed params must not inflate maxLen beyond 1")
	assert.Len(t, extractions, 2)

	// Verify the locations extraction has both values stored
	for _, ext := range extractions {
		if ext.paramName == "locations" {
			assert.Len(t, ext.values, 2, "locations extraction should have both country values")
		}
		if ext.paramName == "email" {
			assert.Len(t, ext.values, 1)
		}
	}
}

// TestPreExtractChildColumns_AllArrayParams_MaxLenIsOneNotZero ensures that
// when ALL params are array-typed, maxLen is 1 (not 0), so at least one row
// is processed.
func TestPreExtractChildColumns_AllArrayParams_MaxLenIsOneNotZero(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)
	ctx := context.Background()

	outputSchema := buildOutputSchema([]map[string]string{
		{"name": "locations_country", "outputPath": "$.addresses[*].country", "type": "array"},
		{"name": "locations_city", "outputPath": "$.addresses[*].city", "type": "array"},
	})
	actionID := "action-all-array"
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		OutputParameterSchema: outputSchema,
	}
	mockData.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)

	colCfg := entities.ColumnConfig{
		ActionID: actionID,
		OutputMapping: map[string]string{
			"locations_country": "child-col-country",
			"locations_city":    "child-col-city",
		},
	}
	cfgBytes, _ := json.Marshal(colCfg)
	cfgStr := string(cfgBytes)
	column := &entities.TableColumn{
		ID:               "parent-col",
		ColumnType:       "datasource",
		ActionID:         &actionID,
		DatasourceConfig: &cfgStr,
	}

	apiResponse := map[string]interface{}{
		"addresses": []interface{}{
			map[string]interface{}{"country": "USA", "city": "New York"},
			map[string]interface{}{"country": "Canada", "city": "Toronto"},
		},
	}

	_, maxLen, err := executor.preExtractChildColumns(ctx, column, apiResponse)

	assert.NoError(t, err)
	// Must be 1, not 0 — otherwise the pagination loop breaks immediately and nothing gets written
	assert.Equal(t, 1, maxLen, "all-array params: maxLen must be 1 so the row is processed")
}

// --- buildChildCellsForRow: array-type param tests ---

func TestBuildChildCellsForRow_ArrayParam_StoresAllValues(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)
	ctx := context.Background()

	actionID := "one-company"
	config := `{"output_mapping":{"email":"col-email","locations":"col-locations"}}`
	column := &entities.TableColumn{ID: "parent", ActionID: &actionID, DatasourceConfig: &config}
	mockData.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: `[
			{"name":"email","outputPath":"$.email"},
			{"name":"locations","outputPath":"$.addresses[*].country","type":"array"}
		]`}, nil,
	)
	var response any
	require.NoError(t, json.Unmarshal([]byte(`{"email":"ceo@acme.com","addresses":[{"country":"USA"},{"country":"Canada"}]}`), &response))
	extractions, count, err := executor.preExtractChildColumns(ctx, column, response)
	require.NoError(t, err)
	require.Equal(t, 1, count)

	cells := executor.buildChildCellsForRow(ctx, "row-1", "job-1", 0, extractions, "", "src-table-1")

	// Both params produce a cell
	assert.Len(t, cells, 2)

	for _, cell := range cells {
		if cell.ColumnID == "col-locations" {
			// The locations cell must hold the FULL slice, not just [0]
			require.NotNil(t, cell.ValueJson)
			assert.JSONEq(t, `["USA","Canada"]`, *cell.ValueJson)
		}
		if cell.ColumnID == "col-email" {
			// The email cell holds the scalar value
			assert.NotNil(t, cell.ValueText)
			assert.Equal(t, "ceo@acme.com", *cell.ValueText)
		}
	}
}

// TestBuildChildCellsForRow_ArrayParam_EmptyValuesSkipped ensures that an
// array-typed extraction with no values does not produce a cell.
func TestBuildChildCellsForRow_ArrayParam_EmptyValuesSkipped(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)
	ctx := context.Background()

	extractions := []childColumnExtraction{
		{
			paramName:   "locations",
			childColID:  "col-locations",
			values:      []interface{}{}, // empty
			paramSchema: map[string]interface{}{"name": "locations", "type": "array"},
		},
	}

	cells := executor.buildChildCellsForRow(ctx, "row-1", "job-1", 0, extractions, "", "src-table-1")
	assert.Empty(t, cells, "empty array param should produce no cell")
}

// TestBuildChildCellsForRow_NonArrayParam_UsesResultIndex ensures that a
// non-array param still uses resultIndex to pick the correct value.
func TestBuildChildCellsForRow_NonArrayParam_UsesResultIndex(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)
	ctx := context.Background()

	extractions := []childColumnExtraction{
		{
			paramName:   "email",
			childColID:  "col-email",
			values:      []interface{}{"user0@example.com", "user1@example.com"},
			paramSchema: map[string]interface{}{"name": "email", "type": "text"},
		},
	}

	// resultIndex=1 should pick "user1@example.com"
	cells := executor.buildChildCellsForRow(ctx, "row-1", "job-1", 1, extractions, "", "src-table-1")
	assert.Len(t, cells, 1)
	assert.NotNil(t, cells[0].ValueText)
	assert.Equal(t, "user1@example.com", *cells[0].ValueText)
}

func TestExecuteDatasourceAPICall_NotFoundReturnsEmptySlice(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "workspace-1", nil)

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			utils.NewNotFoundResult(fmt.Errorf("API returned 404 Not Found"), map[string]any{"status_code": 404}),
		},
		errors: []error{nil},
	}

	executor := createPaginationTestExecutor(mockData, mockEng)
	workflowMsg := createTestWorkflowMessage(true)
	column := createPaginationTestColumn("019df74c-bcc3-71f0-af88-76b0b0d96ddb")
	pagCfg := &entities.PaginationConfig{Type: "page", PageSize: 25, MaxCount: 1000, ZeroBasedIndex: true}

	resp, nextCursor, _, notFound, err := executor.executeDatasourceAPICall(
		context.Background(),
		workflowMsg,
		column,
		&entities.JobCache{},
		"",
		25,
		pagCfg,
	)

	assert.NoError(t, err)
	assert.Equal(t, "", nextCursor)
	assert.True(t, notFound)
	assert.Equal(t, []interface{}{}, resp)
}

func TestExecuteDatasourceColumnOnce_404NotFoundCompletesGracefully(t *testing.T) {
	t.Run("404 on first page returns 0 rows and no error", func(t *testing.T) {
		mockData := new(MockDataManager)
		actionID := "action-ai-ark-404-first"
		emptyRowIDs := []string{"row-1"}
		paginationJSON := `{"type":"page","max_count":1000,"page_size":25,"zero_based_index":true}`
		setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

		mockEng := &paginationMockEngine{
			responses: []*utils.ExecutionResult{
				utils.NewNotFoundResult(fmt.Errorf("API returned 404 Not Found"), map[string]any{"status_code": 404}),
			},
			errors: []error{nil},
		}

		executor := createPaginationTestExecutor(mockData, mockEng)
		rowsAffected, err := executor.executeDatasourceColumnOnce(
			context.Background(),
			createTestWorkflowMessage(true),
			createPaginationTestColumn(actionID),
			&entities.JobCache{},
		)

		assert.NoError(t, err)
		assert.Equal(t, 0, rowsAffected)
		assert.Equal(t, 1, mockEng.calls)
	})

	t.Run("404 on subsequent page preserves rows from earlier pages", func(t *testing.T) {
		mockData := new(MockDataManager)
		actionID := "action-ai-ark-404-second"
		emptyRowIDs := []string{}
		paginationJSON := `{"type":"page","max_count":1000,"page_size":25,"zero_based_index":true}`
		setupPaginationMocks(t, mockData, actionID, emptyRowIDs, paginationJSON)

		mockEng := &paginationMockEngine{
			responses: []*utils.ExecutionResult{
				{Value: buildMockAPIResponse(25), Status: entities.CellStatusCompleted, Metadata: map[string]any{}},
				utils.NewNotFoundResult(fmt.Errorf("API returned 404 Not Found"), map[string]any{"status_code": 404}),
			},
			errors: []error{nil, nil},
		}

		executor := createPaginationTestExecutor(mockData, mockEng)
		rowsAffected, err := executor.executeDatasourceColumnOnce(
			context.Background(),
			createTestWorkflowMessage(true),
			createPaginationTestColumn(actionID),
			&entities.JobCache{},
		)

		assert.NoError(t, err)
		assert.Equal(t, 25, rowsAffected)
		assert.Equal(t, 2, mockEng.calls)
	})
}

// A page-type list saves a record count, which ends inside the page when the last
// page was short. A rerun reads that page again and must count it once.
func TestExecuteDatasourceColumnOnce_PageResumeCountsPartialPageOnce(t *testing.T) {
	run := func(t *testing.T, pageCounts ...int) *paginationMockEngine {
		mockData := new(MockDataManager)
		const actionID = "action-page-resume"
		setupPaginationMocks(t, mockData, actionID, []string{}, `{"type":"page","max_count":1000,"page_size":25}`)
		column := createPaginationTestColumn(actionID)
		config, _ := json.Marshal(entities.ColumnConfig{
			ActionID:      actionID,
			OutputMapping: map[string]string{"email": "child-col-email"},
			CurrentOffset: "57", // two full pages and 7 records of page 3
		})
		configStr := string(config)
		column.DatasourceConfig = &configStr

		mockEng := &paginationMockEngine{}
		for _, n := range pageCounts {
			mockEng.responses = append(mockEng.responses, &utils.ExecutionResult{Value: buildMockAPIResponse(n), Status: entities.CellStatusCompleted, Metadata: map[string]any{}})
			mockEng.errors = append(mockEng.errors, nil)
		}
		_, err := createPaginationTestExecutor(mockData, mockEng).executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), column, &entities.JobCache{})
		assert.NoError(t, err)
		return mockEng
	}

	t.Run("page filled up since the last run", func(t *testing.T) {
		eng := run(t, 25, 0)
		if assert.Len(t, eng.requests, 2) {
			assert.Equal(t, "75", eng.requests[1].CurrentCursor, "page 3 is counted from its start, so page 4 comes next")
		}
	})

	t.Run("nothing new on the last page", func(t *testing.T) {
		assert.Equal(t, 1, run(t, 7).calls)
	})
}

func TestExecuteDatasourceColumnOnce_RichAPIVerified_ChargesZeroCredits(t *testing.T) {
	mockData := new(MockDataManager)
	actionID := "action-ds-richapi-verified"
	emptyRowIDs := []string{"row-1", "row-2", "row-3"}
	paginationJSON := `{"type":"cursor","max_count":100,"page_size":10,"next_value_path":"$.paging.next.after"}`
	pricingConfig := `{"credits":{"per_record":1.0}}`

	outputSchema := `[{"name":"email","outputPath":"$.results[*].email"}]`
	registry := createTestActionRegistry(actionID, paginationJSON, outputSchema, pricingConfig)
	registry.PackageID = "pkg-richapi"

	mockData.useFakeBlankRows(emptyRowIDs)
	mockData.mock.On("GetEmptyRowIDs", mock.Anything, mock.Anything).Return(emptyRowIDs, nil)
	mockData.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)
	mockData.mock.On("GetActionPackageFromDB", mock.Anything, "pkg-richapi").Return(&entities.ActionPackage{
		ID:         "pkg-richapi",
		PackageKey: "texau-v3-package",
	}, nil)
	mockData.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "ws-richapi", nil)
	mockData.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Maybe()
	mockData.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	mockData.mock.On("BulkCreateTableRows", mock.Anything, mock.Anything).Return(nil).Maybe()

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: buildMockAPIResponse(3), Status: entities.CellStatusCompleted, Metadata: map[string]any{"own_richapi_account": true}},
		},
		errors: []error{nil},
	}

	mockRedis := &MockRedisClient{}

	// XAdd must NOT be called because SendCreditMessage skips when Credits <= 0.

	executor := createPaginationTestExecutorWithRedis(mockData, mockEng, mockRedis)
	rowsAffected, err := executor.executeDatasourceColumnOnce(
		context.Background(),
		createTestWorkflowMessage(true),
		createPaginationTestColumn(actionID),
		&entities.JobCache{WorkspaceID: "ws-richapi"},
	)

	assert.NoError(t, err)
	assert.Equal(t, 3, rowsAffected)
	mockRedis.mock.AssertExpectations(t)
	mockRedis.mock.AssertNotCalled(t, "XAdd", mock.Anything, mock.Anything, mock.Anything)
}

func TestQA14InvalidDatasourceResponseKeepsAccountOwnership(t *testing.T) {
	dm := new(MockDataManager)
	dm.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "workspace-1", nil)
	engine := &paginationMockEngine{responses: []*utils.ExecutionResult{{
		Value: "unexpected scalar", Status: entities.CellStatusCompleted,
		Metadata: map[string]any{"own_richapi_account": true},
	}}, errors: []error{nil}}
	we := createPaginationTestExecutor(dm, engine)
	_, _, ownsAccount, _, err := we.executeDatasourceAPICall(context.Background(),
		createTestWorkflowMessage(true), createPaginationTestColumn("qa14"), &entities.JobCache{}, "", 1, nil)
	require.ErrorContains(t, err, "not a map or array")
	require.True(t, ownsAccount)
}

func TestQA03LabelsByRecord(t *testing.T) {
	const schema = `[{"name":"id","outputPath":"$[*].id"},{"name":"labels","outputPath":"$[*].labels","type":"array"}]`
	const actionID = "action-qa03"
	const page1 = `[{"id":"repeat","labels":["old"]},{"id":"empty","labels":[]},{"id":"cold","labels":["cold","churned"]}]`
	const page2 = `[{"id":"vip","labels":["vip"]},{"id":"missing"}]`
	ctx := context.Background()
	dm := new(MockDataManager)
	dm.useFakeBlankRows(nil)
	column := createPaginationTestColumn(actionID)
	resumeConfig := `{"action_id":"action-qa03","output_mapping":{"id":"id","labels":"labels"},"current_offset":"3"}`
	column.DatasourceConfig = &resumeConfig
	registry := createTestActionRegistry(actionID, `{"type":"offset","max_count":20,"page_size":3,"dedup_key":"id"}`, schema, "")
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)
	dm.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "workspace-1", nil)
	repeated := "repeat"
	dm.mock.On("GetLastNCellsByColumn", mock.Anything, "id", 3, mock.Anything).
		Return([]*entities.CellData{{ValueText: &repeated}}, nil).Once()

	var data1, data2 any
	require.NoError(t, json.Unmarshal([]byte(page1), &data1))
	require.NoError(t, json.Unmarshal([]byte(page2), &data2))
	engine := &paginationMockEngine{
		responses: []*utils.ExecutionResult{utils.NewCompletedResult(data1, nil), utils.NewCompletedResult(data2, nil)},
		errors:    []error{nil, nil},
	}
	ex := createPaginationTestExecutor(dm, engine)
	count, err := ex.executeDatasourceColumnOnce(ctx, createTestWorkflowMessage(true), column, &entities.JobCache{})
	require.NoError(t, err)
	require.Equal(t, 4, count)
	require.Len(t, engine.requests, 2)
	assert.Equal(t, "3", engine.requests[0].CurrentCursor)
	assert.Equal(t, "6", engine.requests[1].CurrentCursor)
	require.Len(t, dm.reserveCalls, 2)
	expectedIDs := [][]string{{"empty", "cold"}, {"vip", "missing"}}
	expected := [][]string{{`[]`, `["cold","churned"]`}, {`["vip"]`, `[]`}}
	for page, rows := range dm.reserveCalls {
		require.Len(t, rows, 2)
		for i, cells := range rows {
			var id, labels *string
			for _, cell := range cells {
				switch cell.ColumnID {
				case "id":
					id = cell.ValueText
				case "labels":
					labels = cell.ValueJson
				}
			}
			require.NotNil(t, id)
			assert.Equal(t, expectedIDs[page][i], *id)
			require.NotNil(t, labels)
			assert.JSONEq(t, expected[page][i], *labels)
		}
	}
}

// A page-type list with a Limit below the page size writes part of the page and saves no
// cursor, so the next run reads the same page. It must skip the records already written.
func TestExecuteDatasourceColumnOnce_PageTypeCutPageSkipsWrittenRecords(t *testing.T) {
	const actionID = "action-page-cut"
	dm := new(MockDataManager)
	dm.useFakeBlankRows(nil)
	column := createPaginationTestColumn(actionID)
	cfg := `{"action_id":"action-page-cut","output_mapping":{"id":"id"}}`
	column.DatasourceConfig = &cfg
	registry := createTestActionRegistry(actionID, `{"type":"page","max_count":1,"page_size":3,"dedup_key":"id"}`, `[{"name":"id","outputPath":"$[*].id"}]`, "")
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)
	dm.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "workspace-1", nil)
	written := "a"
	dm.mock.On("GetLastNCellsByColumn", mock.Anything, "id", 3, mock.Anything).
		Return([]*entities.CellData{{ValueText: &written}}, nil).Once()

	var page any
	require.NoError(t, json.Unmarshal([]byte(`[{"id":"a"},{"id":"b"},{"id":"c"}]`), &page))
	engine := &paginationMockEngine{responses: []*utils.ExecutionResult{utils.NewCompletedResult(page, nil)}, errors: []error{nil}}
	count, err := createPaginationTestExecutor(dm, engine).executeDatasourceColumnOnce(context.Background(), createTestWorkflowMessage(true), column, &entities.JobCache{})
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Len(t, dm.reserveCalls, 1)
	require.Len(t, dm.reserveCalls[0], 1)
	var got string
	for _, cell := range dm.reserveCalls[0][0] {
		if cell.ColumnID == "id" && cell.ValueText != nil {
			got = *cell.ValueText
		}
	}
	require.Equal(t, "b", got, "record a is already in the table")
}

func TestQA03LemlistCampaignRecordPaths(t *testing.T) {
	actionID := "lemlist-get-many-campaigns"
	config := `{"output_mapping":{"campaign_id":"id","label":"labels","schedule_id":"schedules","sender_id":"senders"}}`
	column := &entities.TableColumn{ID: "parent", ActionID: &actionID, DatasourceConfig: &config}
	dm := new(MockDataManager)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: `[
			{"name":"campaign_id","outputPath":"$.._id"},
			{"name":"label","outputPath":"$..labels","type":"array"},
			{"name":"schedule_id","outputPath":"$..scheduleIds","type":"array"},
			{"name":"sender_id","outputPath":"$..senders[*].id","type":"array"}
		]`}, nil,
	)
	var response any
	require.NoError(t, json.Unmarshal([]byte(`[
		{"_id":"a","labels":[],"scheduleIds":null,"senders":[]},
		{"_id":"b","labels":["cold","churned"],"scheduleIds":["s1","s2"],"senders":[{"id":"u1"},{"id":"u2"}]},
		{"_id":"c","labels":["vip"],"senders":[{"id":"u3"}]},
		{"_id":"d","labels":null}
	]`), &response))
	ex := createTestExecutor(dm)
	ctx := context.Background()
	extractions, count, err := ex.preExtractChildColumns(ctx, column, response)
	require.NoError(t, err)
	require.Equal(t, 4, count)
	expected := []map[string]string{
		{"labels": `[]`, "schedules": `[]`, "senders": `[]`},
		{"labels": `["cold","churned"]`, "schedules": `["s1","s2"]`, "senders": `["u1","u2"]`},
		{"labels": `["vip"]`, "schedules": `[]`, "senders": `["u3"]`},
		{"labels": `[]`, "schedules": `[]`, "senders": `[]`},
	}
	for i, want := range expected {
		cells := ex.buildChildCellsForRow(ctx, "row", "job", i, extractions, "", "table")
		require.Len(t, cells, 4)
		for _, cell := range cells {
			if cell.ColumnID == "id" {
				require.NotNil(t, cell.ValueText)
				assert.Equal(t, []string{"a", "b", "c", "d"}[i], *cell.ValueText)
				continue
			}
			require.NotNil(t, cell.ValueJson)
			assert.JSONEq(t, want[cell.ColumnID], *cell.ValueJson, "row %d, column %s", i, cell.ColumnID)
		}
	}
}
