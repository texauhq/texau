package services

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/testutil/fakepg"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// Regression tests for column config keys the workflow service decodes case-insensitively
// (encoding/json) while the backend read them by exact key. Each test sends a variant
// spelling and expects the backend to treat it as the canonical field.

const cfgKeysEncKey = "0123456789abcdef0123456789abcdef"

type cfgKeysRepo struct {
	crossTableMockRepo
	column      *models.TableColumn
	columns     []models.TableColumn
	entitlement *models.WorkspaceEntitlement
	updates     []map[string]interface{}
	accounts    map[string]string // account id -> workspace id
	aiModels    map[string]*models.AIModel
}

func (r *cfgKeysRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	if r.column != nil && r.column.ID == columnID {
		c := *r.column
		return &c, nil
	}
	return &models.TableColumn{ID: columnID, TableInstanceID: tableID, ColumnType: "processor"}, nil
}

func (r *cfgKeysRepo) GetAllTableColumns(context.Context, string, string, *data.ColumnFilters) ([]models.TableColumn, error) {
	return r.columns, nil
}

func (r *cfgKeysRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	if r.entitlement == nil {
		return nil, errors.New("no entitlement")
	}
	return r.entitlement, nil
}

func (r *cfgKeysRepo) UpdateTableColumn(_ context.Context, _ string, updates map[string]interface{}) error {
	r.updates = append(r.updates, updates)
	return nil
}

func (r *cfgKeysRepo) GetWorkspaceApiKeyByIDAndWorkspace(_ context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	if ws, ok := r.accounts[id]; ok && ws == workspaceID {
		return &models.WorkspaceApiKey{ID: id}, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *cfgKeysRepo) GetAIModelByID(_ context.Context, id string) (*models.AIModel, error) {
	if m, ok := r.aiModels[id]; ok {
		return m, nil
	}
	return nil, errors.New("model not found")
}

func newCfgKeysService(t *testing.T, httpAPI bool) (*service, *cfgKeysRepo) {
	t.Helper()
	repo := &cfgKeysRepo{
		entitlement: &models.WorkspaceEntitlement{WorkspaceID: "ws-1", HTTPAPIEnabled: httpAPI},
		accounts:    map[string]string{"acct-own": "ws-1", "acct-foreign": "ws-2"},
	}
	repo.getTableByIDFn = func(_ context.Context, id, wsID string) (*models.TableInstance, error) {
		if id == "tbl-a" && (wsID == "" || wsID == "ws-1") {
			return &models.TableInstance{ID: "tbl-a", WorkspaceID: "ws-1"}, nil
		}
		if id == "tbl-b" && (wsID == "" || wsID == "ws-2") {
			return &models.TableInstance{ID: "tbl-b", WorkspaceID: "ws-2"}, nil
		}
		return nil, errors.New("table not found")
	}
	repo.getColumnByIDFn = func(_ context.Context, id string) (*models.TableColumn, error) {
		if id == "col-b" {
			return &models.TableColumn{ID: "col-b", TableInstanceID: "tbl-b"}, nil
		}
		return nil, errors.New("column not found")
	}
	s := &service{
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:   repo,
		config: &entities.Config{EncryptionKey: cfgKeysEncKey},
	}
	return s, repo
}

func cfgKeysCtx() context.Context {
	return context.WithValue(context.Background(), contextkeys.UserID, "user-1")
}

func httpEndpointBody(url string) map[string]interface{} {
	return map[string]interface{}{"url": url, "method": "GET"}
}

// Bypass: plan's HTTP-feature gate on column update (services/table_column.go, UpdateTableColumn 3.55).
func TestCfgKeys_UpdateVariantHTTPEndpointRequiresHTTPEntitlement(t *testing.T) {
	s, _ := newCfgKeysService(t, false)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"Http_Endpoint": httpEndpointBody("https://example.com")},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP column feature")
}

// Bypass: URL validation of HTTP endpoint columns on update.
func TestCfgKeys_UpdateVariantHTTPEndpointURLValidated(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"HTTP_ENDPOINT": map[string]interface{}{"URL": "ftp://internal", "METHOD": "GET"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "http_endpoint.url must start with http")
}

// Bypass: plan's HTTP-feature gate on column create (validateColumnCreate).
func TestCfgKeys_CreateVariantHTTPEndpointRequiresHTTPEntitlement(t *testing.T) {
	s, _ := newCfgKeysService(t, false)
	err := s.validateColumnCreateForTest(cfgKeysCtx(), &requests.CreateColumnRequest{
		DisplayName: "x",
		ColumnType:  "processor",
		ProcessorConfig: map[string]interface{}{
			"Http_Endpoint": httpEndpointBody("https://example.com"),
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP column feature")
}

// Bypass: header secrets stored unencrypted when the endpoint key is a variant.
func TestCfgKeys_UpdateVariantHTTPEndpointHeadersEncrypted(t *testing.T) {
	s, repo := newCfgKeysService(t, true)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"Http_Endpoint": map[string]interface{}{
			"url": "https://example.com", "method": "GET",
			"headers": map[string]interface{}{"Authorization": "Bearer secret-token"},
		}},
	})
	require.NoError(t, err)
	stored := lastStoredConfig(t, repo, "processorConfig")
	assert.NotContains(t, stored, "Http_Endpoint")
	ep, ok := stored["http_endpoint"].(map[string]interface{})
	require.True(t, ok, "stored config must use the canonical key: %v", stored)
	h, _ := ep["headers"].(map[string]interface{})["Authorization"].(string)
	assert.True(t, strings.HasPrefix(h, "enc:"), "header stored in clear: %q", h)
}

// Stored rows written before the fix: a plaintext header under a variant key is encrypted
// on the next save even when the request does not touch the endpoint.
func TestCfgKeys_StoredVariantHeadersEncryptedOnNextSave(t *testing.T) {
	s, repo := newCfgKeysService(t, true)
	repo.column = &models.TableColumn{
		ID: "col-a", TableInstanceID: "tbl-a", ColumnType: "processor",
		ProcessorConfig: []byte(`{"Http_Endpoint":{"url":"https://example.com","method":"GET","headers":{"X-Key":"plain-secret"}}}`),
	}
	loadViaGORM(t, repo.column)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"note": "x"},
	})
	require.NoError(t, err)
	stored := lastStoredConfig(t, repo, "processorConfig")
	ep, ok := stored["http_endpoint"].(map[string]interface{})
	require.True(t, ok, "stored config must use the canonical key: %v", stored)
	h, _ := ep["headers"].(map[string]interface{})["X-Key"].(string)
	assert.True(t, strings.HasPrefix(h, "enc:"), "header still in clear: %q", h)
}

// Bypass: cross-table workspace check on input_mapping (validateCrossTableRefsInConfigs).
func TestCfgKeys_UpdateVariantInputMappingCrossWorkspaceRejected(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"Input_Mapping": map[string]interface{}{
			"email": map[string]interface{}{"tableInstanceId": "tbl-b", "columnId": "col-b"},
		}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "input_mapping")
}

// Two spellings of one field in one object are rejected with a clear message.
func TestCfgKeys_UpdateCollidingKeysRejected(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": httpEndpointBody("https://example.com"),
			"Http_Endpoint": httpEndpointBody("https://other.example.com"),
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "processorConfig")
	assert.Contains(t, err.Error(), "http_endpoint")
}

// mergeConfig: an update cannot add a variant-spelled twin of a stored key.
func TestCfgKeys_MergeConfigCanonical(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	merged, err := s.mergeConfig(
		[]byte(`{"http_endpoint":{"url":"https://a","method":"GET"},"run_settings":{"auto_trigger":false}}`),
		map[string]interface{}{"Run_Settings": map[string]interface{}{"Auto_Trigger": true}},
	)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"auto_trigger": true}, merged["run_settings"])
	assert.NotContains(t, merged, "Run_Settings")
	assert.Len(t, merged, 2)

	// stored variant + canonical request: one canonical key, request value wins
	merged, err = s.mergeConfig(
		[]byte(`{"Http_Endpoint":{"url":"https://old"}}`),
		map[string]interface{}{"http_endpoint": map[string]interface{}{"url": "https://new"}},
	)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"http_endpoint": map[string]interface{}{"url": "https://new"}}, merged)

	_, err = s.mergeConfig(nil, map[string]interface{}{"action_id": "a", "Action_Id": "b"})
	assert.Error(t, err)
}

// run_settings belongs to the config the engine reads for the column type.
func TestCfgKeys_RunSettingsInOtherConfigRejected(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run_settings")

	err = s.validateColumnCreateForTest(cfgKeysCtx(), &requests.CreateColumnRequest{
		DisplayName: "x", ColumnType: "derived",
		DerivedConfig:   map[string]interface{}{"formula": "1"},
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run_settings")
}

// A config-level account_id must be a connection of the workspace (the engine uses it when
// the column has no accountId of its own).
func TestCfgKeys_ConfigAccountIDMustBelongToWorkspace(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"Account_ID": "acct-foreign"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "connection was not found")

	_, err = s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"account_id": "acct-own"},
	})
	assert.NoError(t, err)
}

// A config-level action_id runs that action when the column has no actionId of its own,
// skipping the action checks keyed on the column's actionId.
func TestCfgKeys_ConfigActionIDWithoutColumnActionRejected(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		OutConfig: map[string]interface{}{"ACTION_ID": "act-premium"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "action_id")
}

// Read path: a stored variant auto_trigger is seen by run planning (checkCellFilterRun).
func TestCfgKeys_StoredVariantAutoTriggerSeenByRunPlanning(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	tbl := &models.TableInstance{Columns: []models.TableColumn{
		{ID: "c1", ColumnType: "processor", ColumnOrder: 1, ProcessorConfig: []byte(`{"run_settings":{"Auto_Trigger":true}}`)},
		{ID: "c2", ColumnType: "processor", ColumnOrder: 2, ProcessorConfig: []byte(`{"run_settings":{"auto_trigger":true,"depends_on":["c1"]}}`)},
	}}
	for i := range tbl.Columns {
		loadViaGORM(t, &tbl.Columns[i])
	}
	err := s.checkCellFilterRun(&requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"c1"}, OnlyEmpty: true,
	}, tbl)
	assert.Error(t, err, "auto-trigger column must not take a cell filter")
}

// run_settings is read from the config of the column's type, as the workflow service does.
func TestCfgKeys_RunSettingsReadFromTypeConfig(t *testing.T) {
	col := models.TableColumn{
		ID: "d1", ColumnType: "derived",
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": false}},
		DerivedConfig:   map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{"x"}}},
	}
	assert.Equal(t, true, extractRunSettingsFromColumn(col)["auto_trigger"])

	s, _ := newCfgKeysService(t, true)
	assert.Equal(t, []string{"x"}, s.getColumnDependencies(&col))

	// the processor config of a derived column is not where the engine looks
	col2 := models.TableColumn{ID: "d2", ColumnType: "derived",
		ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}}
	assert.False(t, columnAutoTrigger(&col2))
}

// Estimation: a stored AI column with variant prompt_config keys is priced by its model,
// not by the table fallback.
func TestCfgKeys_StoredVariantPromptConfigPriced(t *testing.T) {
	s, repo := newCfgKeysService(t, true)
	s.redisClient = &memRedisClient{data: map[string]string{}}
	repo.aiModels = map[string]*models.AIModel{"m-exp": {ID: "m-exp", CreditCostEstimate: 5000}}
	col := models.TableColumn{ID: "ai", ColumnType: "processor",
		ProcessorConfig: []byte(`{"Prompt_Config":{"Model_ID":"m-exp","Use_Web_Search":true},"prompt_id":"p"}`)}
	loadViaGORM(t, &col)
	credits, err := s.getAIOrHttpColumnCredits(context.Background(), "", &col)
	require.NoError(t, err)
	assert.Equal(t, 5000+milicreditsPerCredit, credits)
}

func lastStoredConfig(t *testing.T, repo *cfgKeysRepo, field string) map[string]interface{} {
	t.Helper()
	for i := len(repo.updates) - 1; i >= 0; i-- {
		if v, ok := repo.updates[i][field]; ok {
			b, err := json.Marshal(v)
			require.NoError(t, err)
			var m map[string]interface{}
			require.NoError(t, json.Unmarshal(b, &m))
			return m
		}
	}
	t.Fatalf("no %s update stored", field)
	return nil
}

// validateColumnCreateForTest runs create validation for a request on tbl-a in ws-1.
func (s *service) validateColumnCreateForTest(ctx context.Context, req *requests.CreateColumnRequest) error {
	name := "x"
	return s.validateColumnCreate(ctx, "tbl-a", "ws-1", &name, req, nil)
}

// loadViaGORM replaces col's configs with what a real GORM load of the same stored row gives
// (the GORM postgres dialector over a fake driver, so AfterFind runs and the values have
// GORM's shape), and returns the loaded processorConfig. Stored configs in col are JSON bytes.
func loadViaGORM(t *testing.T, col *models.TableColumn) interface{} {
	t.Helper()
	val := func(v interface{}) driver.Value {
		if b, ok := v.([]byte); ok {
			return b
		}
		return nil
	}
	db := fakepg.Open(t, func(string) fakepg.Rows {
		return fakepg.Rows{
			Columns: []string{"id", "columnType", "processorConfig", "derivedConfig", "datasourceConfig", "outConfig"},
			Data: [][]driver.Value{{col.ID, col.ColumnType,
				val(col.ProcessorConfig), val(col.DerivedConfig), val(col.DatasourceConfig), val(col.OutConfig)}},
		}
	})
	var loaded models.TableColumn
	require.NoError(t, db.First(&loaded).Error)
	col.ProcessorConfig, col.DerivedConfig = loaded.ProcessorConfig, loaded.DerivedConfig
	col.DatasourceConfig, col.OutConfig = loaded.DatasourceConfig, loaded.OutConfig
	return col.ProcessorConfig
}

type runColumnsGateRepo struct {
	richAPIGateRepo
}

func (r *runColumnsGateRepo) GetTableByIDWithColumns(context.Context, string, string) (*models.TableInstance, error) {
	return r.table, nil
}

func (r *runColumnsGateRepo) GetRowsByIDs(_ context.Context, _, _ string, ids []string) ([]models.TableRow, error) {
	rows := make([]models.TableRow, len(ids))
	for i, id := range ids {
		rows[i] = models.TableRow{ID: id}
	}
	return rows, nil
}

func (r *runColumnsGateRepo) FilterRowIDsWithCells(_ context.Context, ids []string) ([]string, error) {
	return ids, nil
}

func (r *runColumnsGateRepo) GetPackageByID(context.Context, string) (*models.ActionPackage, error) {
	return &models.ActionPackage{ID: richAPIGatePackageID, IsTexauProvided: true}, nil
}

// A row or table run executes every column (the payload carries no column ids for those
// targets), so the RichAPI gate must not be limited to the request's columnIds.
func TestRunTable_RowTargetRichAPIGateChecksEveryColumn(t *testing.T) {
	for _, target := range []requests.JobTargetType{requests.JobTargetTypeRow, requests.JobTargetTypeTable} {
		t.Run(string(target), func(t *testing.T) {
			tbl := richAPIGateTable(richAPIGateActionID)
			tbl.Columns = append(tbl.Columns, models.TableColumn{ID: "col-static", ColumnType: "static"})
			repo := &runColumnsGateRepo{richAPIGateRepo{action: richAPIGateAction(richAPIPackageKey), verifiedErr: gorm.ErrRecordNotFound, table: tbl}}
			s := newRichAPIGateService(edition.Defaults(edition.OSS), &repo.richAPIGateRepo, map[string]string{})
			s.repo = repo
			_, err := s.RunTable(context.Background(), richAPIGateTableID, "user-1", richAPIGateWS, &requests.RunTableRequest{
				TargetType: target,
				RowIDs:     []string{"row-1"},
				ColumnIDs:  []string{"col-static"},
			})
			var domainErr *backenderr.DomainError
			require.ErrorAs(t, err, &domainErr)
			assert.Equal(t, backenderr.CodeRichAPINotConnected, domainErr.Code)
		})
	}
}

func TestCfgKeys_WaterfallRunSettingsCanonical(t *testing.T) {
	out, err := canonicalWaterfallRunSettings(map[string]interface{}{"Auto_Trigger": true, "Depends_On": []interface{}{"x"}})
	require.NoError(t, err)
	assert.Equal(t, true, out["auto_trigger"])
	assert.Equal(t, []interface{}{"x"}, out["depends_on"])

	_, err = canonicalWaterfallRunSettings(map[string]interface{}{"auto_trigger": false, "AUTO_TRIGGER": true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "runSettings")
}

// A viewer must not get a header value stored in clear (for example under a variant key
// written before configs were canonicalized), whatever form the stored config has.
func TestCfgKeys_ViewerMaskHidesPlaintextStoredHeaders(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	col := &models.TableColumn{
		ID:              "col-1",
		ColumnType:      "processor",
		ProcessorConfig: []byte(`{"Http_Endpoint":{"url":"https://a.example","headers":{"Authorization":"secret-value","X-Ref":"{{col}}"}}}`),
	}
	loadViaGORM(t, col)
	s.maskColumnHTTPHeaders(col)
	cfg, err := s.parseJSONBToMap(col.ProcessorConfig)
	require.NoError(t, err)
	ep, ok := cfg["http_endpoint"].(map[string]interface{})
	require.True(t, ok, "stored variant is read as http_endpoint")
	headers, ok := ep["headers"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "__ENCRYPTED__", headers["Authorization"])
	assert.Equal(t, "{{col}}", headers["X-Ref"])
}

// A column run on a column that auto-triggers executes every later column in the engine,
// so the account check, credits and the RichAPI gate cover those columns too.
func TestCfgKeys_AutoTriggerColumnRunEffectiveColumns(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	table := &models.TableInstance{Columns: []models.TableColumn{
		{ID: "c1", ColumnType: "processor"},
		{ID: "c2", ColumnType: "processor", ProcessorConfig: []byte(`{"run_settings":{"auto_trigger":true}}`)},
		{ID: "c3", ColumnType: "processor", ProcessorConfig: []byte(`{"run_settings":{"auto_trigger":true,"depends_on":["c2"]}}`)},
	}}
	colReq := &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"c2"}}
	assert.True(t, s.planRun(colReq, table, []string{"c2"}).Downstream)
	assert.Equal(t, []string{"c2", "c3"}, s.planRun(colReq, table, []string{"c2"}).checkedColumns())

	assert.False(t, s.planRun(colReq, table, []string{"c1"}).Downstream)
	assert.Equal(t, []string{"c1"}, s.planRun(colReq, table, []string{"c1"}).checkedColumns())

	rowReq := &requests.RunTableRequest{TargetType: requests.JobTargetTypeRow, ColumnIDs: []string{"c1"}}
	assert.Nil(t, s.planRun(rowReq, table, []string{"c1"}).checkedColumns(), "row runs execute every column")
}

// The workflow runs downstream for an auto-trigger column of any type, also on a cell run
// (filterColumnsByDependencies). A column run on a datasource column has no rows, so the
// downstream columns process nothing: it is checked and priced as the datasource call alone,
// as before.
func TestCfgKeys_DownstreamMatchesEngineForCellAndDatasourceRuns(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	table := &models.TableInstance{CreditCostEstimate: 700, Columns: []models.TableColumn{
		{ID: "ds", ColumnType: "datasource", DatasourceConfig: []byte(`{"run_settings":{"auto_trigger":true}}`)},
		{ID: "ai", ColumnType: "processor", ProcessorConfig: []byte(`{"run_settings":{"auto_trigger":true,"depends_on":["ds"]}}`)},
		{ID: "after", ColumnType: "processor", ProcessorConfig: []byte(`{"run_settings":{"auto_trigger":true,"depends_on":["ai"]}}`)},
	}}

	cellReq := &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell, RowIDs: []string{"r1"}, ColumnIDs: []string{"ai"}}
	assert.True(t, s.planRun(cellReq, table, []string{"ai"}).Downstream)
	assert.Equal(t, []string{"ai", "after"}, s.planRun(cellReq, table, []string{"ai"}).checkedColumns())

	dsReq := &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"ds"}}
	assert.True(t, s.planRun(dsReq, table, []string{"ds"}).Downstream, "same predicate as the engine")
	assert.Equal(t, []string{"ds"}, s.planRun(dsReq, table, []string{"ds"}).checkedColumns())
	dsCell := &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell, RowIDs: []string{"r1"}, ColumnIDs: []string{"ds"}}
	assert.Equal(t, []string{"ds", "ai", "after"}, s.planRun(dsCell, table, []string{"ds"}).checkedColumns(), "a cell run has its row")

	withAuto, err := s.runCredits(context.Background(), table, "ws-1", dsReq, []string{"ds"}, 0, true)
	require.NoError(t, err)
	table.Columns[0].DatasourceConfig = []byte(`{}`)
	without, err := s.runCredits(context.Background(), table, "ws-1", dsReq, []string{"ds"}, 0, true)
	require.NoError(t, err)
	assert.Equal(t, 700, without)
	assert.Equal(t, without, withAuto, "datasource column run priced as before")
}

// Template clone decodes nodes into data.Node with encoding/json (keys in any case, last
// twin wins); the entitlement check must read the same action ids.
func TestCfgKeys_TemplateEntitlementReadsVariantKeys(t *testing.T) {
	nodes := `[{"id":"n1","Column_Config":{"Action_Id":"a-variant"}},` +
		`{"id":"n2","column_config":{"action_id":"a-canonical"}},` +
		`{"id":"n3","column_config":{"action_id":"a-first","ACTION_ID":"a-last"}},` +
		`{"id":"n4","column_config":{"action_id":null}}]`
	assert.Equal(t, []string{"a-variant", "a-canonical", "a-last"}, extractActionIDsFromTemplateNodes(nodes))

	var cloned []data.Node
	require.NoError(t, json.Unmarshal([]byte(nodes), &cloned))
	require.NotNil(t, cloned[0].ColumnConfig)
	assert.Equal(t, "a-variant", *cloned[0].ColumnConfig.ActionID, "what clone uses")
}

// Edit forms send the stored config back ({...column.processorConfig, ...}). A stored
// account_id or action_id that is sent back unchanged is not re-checked, so editing such a
// column keeps working; a changed value is still checked.
func TestCfgKeys_EchoedStoredAccountAndActionAccepted(t *testing.T) {
	s, repo := newCfgKeysService(t, true)
	repo.column = &models.TableColumn{
		ID: "col-a", TableInstanceID: "tbl-a", ColumnType: "processor",
		ProcessorConfig: []byte(`{"account_id":"acct-deleted","action_id":"act-old","prompt_id":"p"}`),
	}
	loadViaGORM(t, repo.column)
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"account_id": "acct-deleted", "action_id": "act-old", "prompt_id": "p2"},
	})
	require.NoError(t, err)

	_, err = s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"account_id": "acct-foreign"},
	})
	require.Error(t, err)
	_, err = s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"action_id": "act-new"},
	})
	require.Error(t, err)
}

// ---- stored configs with two keys for one field: conservative readers ----

const twinHTTPConfig = `{"Http_Endpoint":{"url":"https://a.example","headers":{"Authorization":"secret-a"}},"http_endpoint":{"url":"https://b.example","headers":{"X-Key":"secret-b"}}}`

func TestCfgKeys_TwinsViewerMaskRedactsBothSpellings(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	col := &models.TableColumn{ID: "c", ColumnType: "processor", ProcessorConfig: []byte(twinHTTPConfig)}
	loadViaGORM(t, col)
	s.maskColumnHTTPHeaders(col)
	b, err := json.Marshal(cfgOf(t, s, col.ProcessorConfig))
	require.NoError(t, err)
	assert.NotContains(t, string(b), "secret-a")
	assert.NotContains(t, string(b), "secret-b")

	col = &models.TableColumn{ID: "c", ColumnType: "processor", ProcessorConfig: []byte(twinHTTPConfig)}
	loadViaGORM(t, col)
	resp := responses.ToTableResponse(&models.TableInstance{Columns: []models.TableColumn{*col}}, "")
	responses.RedactTableHTTPHeaders(resp)
	b, _ = json.Marshal(resp.Columns[0].ProcessorConfig)
	assert.NotContains(t, string(b), "secret-a")
	assert.NotContains(t, string(b), "secret-b")
}

func TestCfgKeys_TwinsPricedAtTheStricterReading(t *testing.T) {
	s, repo := newCfgKeysService(t, true)
	s.redisClient = &memRedisClient{data: map[string]string{}}
	repo.aiModels = map[string]*models.AIModel{
		"m-cheap": {ID: "m-cheap", CreditCostEstimate: 100},
		"m-exp":   {ID: "m-exp", CreditCostEstimate: 5000},
	}
	for _, cfg := range []string{
		`{"Prompt_Config":{"model_id":"m-exp"},"prompt_config":{"model_id":"m-cheap"}}`,
		`{"Prompt_Config":{"model_id":"m-cheap"},"prompt_config":{"model_id":"m-exp"}}`,
		`{"prompt_config":{"model_id":"m-cheap","MODEL_ID":"m-exp"}}`,
	} {
		col := models.TableColumn{ID: "ai", ColumnType: "processor", ProcessorConfig: []byte(cfg)}
		loadViaGORM(t, &col)
		credits, err := s.getAIOrHttpColumnCredits(context.Background(), "", &col)
		require.NoError(t, err, cfg)
		assert.Equal(t, 5000, credits, cfg)
	}
}

func TestCfgKeys_TwinsAutoTriggerOnIfEitherSaysSo(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	for _, cfg := range []string{
		`{"run_settings":{"auto_trigger":false,"Auto_Trigger":true}}`,
		`{"run_settings":{"Auto_Trigger":false,"auto_trigger":true,"depends_on":["x"],"Depends_On":["y"]}}`,
	} {
		col := models.TableColumn{ID: "c", ColumnType: "processor", ProcessorConfig: []byte(cfg)}
		loadViaGORM(t, &col)
		assert.True(t, columnAutoTrigger(&col), cfg)
	}
	col := models.TableColumn{ID: "c", ColumnType: "processor",
		ProcessorConfig: []byte(`{"run_settings":{"depends_on":["x"],"Depends_On":["y"]}}`)}
	loadViaGORM(t, &col)
	assert.ElementsMatch(t, []string{"x", "y"}, s.getColumnDependencies(&col))
}

// An update of a column whose stored config has two keys for one field is refused unless
// that config is sent again in full; then the request replaces it (no merge with the twins).
func TestCfgKeys_TwinsUpdateNeedsFullConfig(t *testing.T) {
	s, repo := newCfgKeysService(t, true)
	repo.column = &models.TableColumn{ID: "col-a", TableInstanceID: "tbl-a", ColumnType: "processor",
		ProcessorConfig: []byte(`{"prompt_id":"p","Prompt_Config":{"model_id":"a"},"prompt_config":{"model_id":"b"}}`)}
	loadViaGORM(t, repo.column)

	name := "renamed"
	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{DisplayName: &name})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "processorConfig")
	assert.Contains(t, err.Error(), "Prompt_Config")
	assert.Contains(t, err.Error(), "in full")
	assert.Empty(t, repo.updates)

	_, err = s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"prompt_id": "p", "note": "x"},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"prompt_id": "p", "note": "x"}, lastStoredConfig(t, repo, "processorConfig"))
}

// N4: run_settings in a non-type config that is sent back unchanged is accepted; it is left
// alone on load and never read for planning.
func TestCfgKeys_EchoedStoredRunSettingsInOtherConfigAccepted(t *testing.T) {
	s, repo := newCfgKeysService(t, true)
	repo.column = &models.TableColumn{ID: "col-a", TableInstanceID: "tbl-a", ColumnType: "processor",
		ProcessorConfig: []byte(`{"prompt_id":"p"}`),
		DerivedConfig:   []byte(`{"formula":"x","run_settings":{"auto_trigger":true}}`)}
	loadViaGORM(t, repo.column)
	assert.False(t, columnAutoTrigger(repo.column), "not the type config")
	assert.Contains(t, cfgOf(t, s, repo.column.DerivedConfig), "run_settings", "left alone on load")

	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{"formula": "y", "run_settings": map[string]interface{}{"auto_trigger": true}},
	})
	require.NoError(t, err)
	_, err = s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": false}},
	})
	require.Error(t, err)
}

// N5: a config stored as a JSON string is inert in the workflow. It is not shown as an object
// and the next save does not turn it into one.
func TestCfgKeys_JSONStringConfigStaysInert(t *testing.T) {
	inner := `{"http_endpoint":{"url":"https://a.example","headers":{"A":"plain"}}}`
	dbl, _ := json.Marshal(inner)
	s, repo := newCfgKeysService(t, true)
	repo.column = &models.TableColumn{ID: "col-a", TableInstanceID: "tbl-a", ColumnType: "processor", ProcessorConfig: dbl}
	loadViaGORM(t, repo.column)

	masked := *repo.column
	s.maskColumnHTTPHeaders(&masked)
	_, isMap := masked.ProcessorConfig.(map[string]interface{})
	assert.False(t, isMap, "not surfaced as an object")

	_, err := s.UpdateTableColumn(cfgKeysCtx(), "tbl-a", "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"note": "x"},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"note": "x"}, lastStoredConfig(t, repo, "processorConfig"))
}

// N3: a cell run on an auto-trigger column reserves credits for the columns the workflow runs.
func TestCfgKeys_CellRunOnAutoTriggerColumnPricedDownstream(t *testing.T) {
	s, _ := newCfgKeysService(t, true)
	group := "wg"
	table := &models.TableInstance{CreditCostEstimate: 1, Columns: []models.TableColumn{
		{ID: "src", ColumnType: "derived", WaterfallGroupID: strPtr("wg0"),
			WaterfallGroup: &models.WaterfallGroup{ID: "wg0", CreditCostEstimate: 9000}},
		{ID: "ai", ColumnType: "processor", ProcessorConfig: []byte(`{"run_settings":{"auto_trigger":true}}`),
			WaterfallGroupID: &group, WaterfallGroup: &models.WaterfallGroup{ID: group, CreditCostEstimate: 300}},
		{ID: "after", ColumnType: "derived", WaterfallGroupID: strPtr("wg2"),
			DerivedConfig:  []byte(`{"run_settings":{"auto_trigger":true,"depends_on":["ai"]}}`),
			WaterfallGroup: &models.WaterfallGroup{ID: "wg2", CreditCostEstimate: 700}},
	}}
	cellReq := &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell, RowIDs: []string{"r1"}, ColumnIDs: []string{"ai"}}
	want, err := s.calculateCreditsForColumns(context.Background(), table, 1, []string{"ai", "after"})
	require.NoError(t, err)
	require.Equal(t, 1000, want)
	got, err := s.runCredits(context.Background(), table, "ws-1", cellReq, []string{"ai"}, 1, false)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	perRow, err := s.calculateCreditsPerRow(context.Background(), table, cellReq, []string{"ai"})
	require.NoError(t, err)
	assert.Equal(t, want, perRow)
}
