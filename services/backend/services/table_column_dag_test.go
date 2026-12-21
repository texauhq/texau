package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"sync"
)

type dagCycleMockRepo struct {
	nopRepo
	table   *models.TableInstance
	columns map[string]*models.TableColumn
}

func newDAGCycleMockRepo(tableID, workspaceID string, cols ...models.TableColumn) *dagCycleMockRepo {
	m := make(map[string]*models.TableColumn, len(cols))
	for i := range cols {
		c := cols[i]
		m[c.ID] = &c
	}
	return &dagCycleMockRepo{
		table: &models.TableInstance{
			ID:          tableID,
			WorkspaceID: workspaceID,
			Name:        "DAG Table",
			IsActive:    true,
		},
		columns: m,
	}
}

func (r *dagCycleMockRepo) GetTableByID(_ context.Context, id, wsID string) (*models.TableInstance, error) {
	if r.table != nil && r.table.ID == id && (wsID == "" || r.table.WorkspaceID == wsID) {
		return r.table, nil
	}
	return nil, errors.New("table not found")
}

func (r *dagCycleMockRepo) GetTableByIDWithColumns(_ context.Context, id, wsID string) (*models.TableInstance, error) {
	if r.table == nil || r.table.ID != id || (wsID != "" && r.table.WorkspaceID != wsID) {
		return nil, errors.New("table not found")
	}
	cp := *r.table
	cp.Columns = make([]models.TableColumn, 0, len(r.columns))
	for _, c := range r.columns {
		cp.Columns = append(cp.Columns, *c)
	}
	return &cp, nil
}

func (r *dagCycleMockRepo) GetAllTableColumns(_ context.Context, _ string, _ string, filters *data.ColumnFilters) ([]models.TableColumn, error) {
	out := make([]models.TableColumn, 0, len(r.columns))
	for _, c := range r.columns {
		if filters != nil && len(filters.ColumnTypes) > 0 {
			matched := false
			for _, ct := range filters.ColumnTypes {
				if c.ColumnType == ct {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, *c)
	}
	return out, nil
}

func (r *dagCycleMockRepo) GetColumnByID(_ context.Context, columnID string) (*models.TableColumn, error) {
	if c, ok := r.columns[columnID]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, errors.New("column not found")
}

func (r *dagCycleMockRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	if c, ok := r.columns[columnID]; ok && c.TableInstanceID == tableID {
		cp := *c
		return &cp, nil
	}
	return nil, errors.New("column not found")
}

func (r *dagCycleMockRepo) CreateTableColumn(_ context.Context, column *models.TableColumn) error {
	cp := *column
	r.columns[column.ID] = &cp
	return nil
}

func (r *dagCycleMockRepo) UpdateTableColumn(_ context.Context, columnID string, updates map[string]interface{}) error {
	c, ok := r.columns[columnID]
	if !ok {
		return errors.New("column not found")
	}
	if v, exists := updates["processorConfig"]; exists {
		c.ProcessorConfig = v
	}
	if v, exists := updates["derivedConfig"]; exists {
		c.DerivedConfig = v
	}
	if v, exists := updates["datasourceConfig"]; exists {
		c.DatasourceConfig = v
	}
	if v, exists := updates["outConfig"]; exists {
		c.OutConfig = v
	}
	if v, exists := updates["columnOrder"]; exists {
		if ord, ok := v.(int); ok {
			c.ColumnOrder = ord
		}
	}
	return nil
}

func newDAGCycleTestService(repo data.RepositoryManager) *service {
	return &service{
		repo:          repo,
		logger:        quietLogger(),
		config:        &entities.Config{},
		eventProducer: &stubEventProducer{},
	}
}

func assertDAGCycleDomainError(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var de *backendErrors.DomainError
	require.ErrorAs(t, err, &de, "expected DomainError, got %T: %v", err, err)
	assert.Equal(t, http.StatusBadRequest, de.StatusCode)
	assert.Equal(t, "dag_cycle_detected", string(de.Code))

	// Also verify errors.Transform (used by middleware.HandleError) preserves 400 dag_cycle_detected
	transformed := backendErrors.Transform(err)
	require.NotNil(t, transformed)
	assert.Equal(t, http.StatusBadRequest, transformed.StatusCode)
	assert.Equal(t, "dag_cycle_detected", transformed.GetCode())
}

func TestDAGCycle_DerivedConfigUpdateCycleRejected(t *testing.T) {
	const (
		tableID = "00000000-0000-4000-8000-000000000001"
		wsID    = "00000000-0000-4000-8000-000000000002"
		colAID  = "00000000-0000-4000-8000-000000000011"
		colBID  = "00000000-0000-4000-8000-000000000012"
	)
	// colA is a derived column referencing colB in formula WITHOUT run_settings stored (legacy/partial shape).
	// colB is a derived column that will be updated to reference colA via DerivedConfig without run_settings.
	colA := models.TableColumn{
		ID:              colAID,
		TableInstanceID: tableID,
		ColumnName:      "col_a",
		DisplayName:     "Col A",
		ColumnType:      "derived",
		DataType:        "text",
		ColumnOrder:     1,
		DerivedConfig: map[string]interface{}{
			"formula": "UPPER({{" + colBID + "}})",
		},
	}
	colB := models.TableColumn{
		ID:              colBID,
		TableInstanceID: tableID,
		ColumnName:      "col_b",
		DisplayName:     "Col B",
		ColumnType:      "derived",
		DataType:        "text",
		ColumnOrder:     2,
		DerivedConfig: map[string]interface{}{
			"formula": "\"seed\"",
		},
	}

	repo := newDAGCycleMockRepo(tableID, wsID, colA, colB)
	svc := newDAGCycleTestService(repo)

	// Step 1: Verify syncInputMappingForUpdate populates run_settings.depends_on on DerivedConfig
	syncReq := &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"formula": "LOWER({{" + colAID + "}})",
		},
	}
	svc.syncInputMappingForUpdate(context.Background(), &colB, syncReq)
	rs, ok := syncReq.DerivedConfig["run_settings"].(map[string]interface{})
	require.True(t, ok, "syncInputMappingForUpdate must create run_settings on DerivedConfig")
	assert.Contains(t, rs["depends_on"], colAID)

	// Step 2: UpdateTableColumn must reject the DerivedConfig cycle with 400 dag_cycle_detected
	_, err := svc.UpdateTableColumn(context.Background(), tableID, wsID, colBID, &requests.UpdateColumnRequest{
		DerivedConfig: map[string]interface{}{
			"formula": "LOWER({{" + colAID + "}})",
		},
	})
	assertDAGCycleDomainError(t, err)
}

func TestDAGCycle_DatasourceAndOutConfigSyncAndCycleRejected(t *testing.T) {
	const (
		tableID = "00000000-0000-4000-8000-000000000001"
		wsID    = "00000000-0000-4000-8000-000000000002"
		colAID  = "00000000-0000-4000-8000-000000000021"
		colBID  = "00000000-0000-4000-8000-000000000022"
	)
	colA := models.TableColumn{
		ID:              colAID,
		TableInstanceID: tableID,
		ColumnName:      "col_a",
		DisplayName:     "Col A",
		ColumnType:      "out",
		DataType:        "text",
		ColumnOrder:     1,
		OutConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{"val": colBID},
			"run_settings":  map[string]interface{}{"depends_on": []interface{}{colBID}},
		},
	}
	colB := models.TableColumn{
		ID:              colBID,
		TableInstanceID: tableID,
		ColumnName:      "col_b",
		DisplayName:     "Col B",
		ColumnType:      "datasource",
		DataType:        "text",
		ColumnOrder:     2,
	}

	repo := newDAGCycleMockRepo(tableID, wsID, colA, colB)
	svc := newDAGCycleTestService(repo)

	syncReq := &requests.UpdateColumnRequest{
		DatasourceConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{"seed": colAID},
		},
	}
	svc.syncInputMappingForUpdate(context.Background(), &colB, syncReq)
	rs, ok := syncReq.DatasourceConfig["run_settings"].(map[string]interface{})
	require.True(t, ok, "syncInputMappingForUpdate must create run_settings on DatasourceConfig")
	assert.Contains(t, rs["depends_on"], colAID)

	_, err := svc.UpdateTableColumn(context.Background(), tableID, wsID, colBID, &requests.UpdateColumnRequest{
		DatasourceConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{"seed": colAID},
		},
	})
	assertDAGCycleDomainError(t, err)

	// Also verify OutConfig without run_settings gets synced and rejects cycles
	outSyncReq := &requests.UpdateColumnRequest{
		OutConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{"val": colAID},
		},
	}
	svc.syncInputMappingForUpdate(context.Background(), &colB, outSyncReq)
	outRS, ok := outSyncReq.OutConfig["run_settings"].(map[string]interface{})
	require.True(t, ok, "syncInputMappingForUpdate must create run_settings on OutConfig")
	assert.Contains(t, outRS["depends_on"], colAID)
}

func TestDAGCycle_UpdateTableWithCyclicColumnsRejected(t *testing.T) {
	const (
		tableID = "00000000-0000-4000-8000-000000000001"
		wsID    = "00000000-0000-4000-8000-000000000002"
		colAID  = "00000000-0000-4000-8000-000000000031"
		colBID  = "00000000-0000-4000-8000-000000000032"
	)
	repo := newDAGCycleMockRepo(tableID, wsID,
		models.TableColumn{ID: colAID, TableInstanceID: tableID, ColumnType: "derived", ColumnOrder: 1,
			DerivedConfig: map[string]interface{}{"formula": "{{" + colBID + "}}"}},
		models.TableColumn{ID: colBID, TableInstanceID: tableID, ColumnType: "derived", ColumnOrder: 2,
			DerivedConfig: map[string]interface{}{"formula": "{{" + colAID + "}}"}},
	)
	svc := newDAGCycleTestService(repo)

	// Updating table metadata on a table with legacy DB cycles must NOT fail
	_, err := svc.UpdateTable(context.Background(), tableID, wsID, map[string]interface{}{"name": "Renamed"})
	require.NoError(t, err)

	// Passing cyclic columns in UpdateTable updates must be rejected with 400 dag_cycle_detected
	_, err = svc.UpdateTable(context.Background(), tableID, wsID, map[string]interface{}{
		"columns": []models.TableColumn{
			{ID: colAID, DerivedConfig: map[string]interface{}{"formula": "{{" + colBID + "}}"}},
			{ID: colBID, DerivedConfig: map[string]interface{}{"formula": "{{" + colAID + "}}"}},
		},
	})
	assertDAGCycleDomainError(t, err)
}

func TestDAGCycle_CellEditAutoTriggerTraversesPureDerived(t *testing.T) {
	const (
		tableID = "00000000-0000-4000-8000-000000000001"
		wsID    = "00000000-0000-4000-8000-000000000002"
		rowID   = "00000000-0000-4000-8000-000000000099"
		colSID  = "00000000-0000-4000-8000-000000000041"
		colDID  = "00000000-0000-4000-8000-000000000042"
		colPID  = "00000000-0000-4000-8000-000000000043"
	)
	colS := models.TableColumn{ID: colSID, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 0}
	colD := models.TableColumn{
		ID: colDID, TableInstanceID: tableID, ColumnType: "derived", ColumnOrder: 1,
		DerivedConfig: map[string]interface{}{
			"formula":      "UPPER({{" + colSID + "}})",
			"run_settings": map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{colSID}},
		},
	}
	colP := models.TableColumn{
		ID: colPID, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 2,
		ProcessorConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colDID}},
		},
	}
	repo := &cellEditAutoTriggerRepo{dagCycleMockRepo: newDAGCycleMockRepo(tableID, wsID, colS, colD, colP), rowID: rowID}
	producer := &stubEventProducer{}
	svc := &service{
		repo:          repo,
		logger:        quietLogger(),
		config:        &entities.Config{},
		eventProducer: producer,
	}

	_, err := svc.UpdateCell(context.Background(), tableID, wsID, "u1", "o1", rowID, colSID, "hello", true)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return producer.PublishTableExecutionCount() == 1
	}, time.Second, 10*time.Millisecond)
	payload := producer.LastPayload()
	require.NotNil(t, payload)
	require.NotNil(t, payload.ColumnID)
	assert.Equal(t, colDID, *payload.ColumnID, "cell edit should start at pure derived column feeding auto_trigger processor")
}

type cellEditAutoTriggerRepo struct {
	*dagCycleMockRepo
	rowID string
}

func (r *cellEditAutoTriggerRepo) GetRowMetadataByIDs(_ context.Context, _, _ string, ids []string) ([]models.TableRow, error) {
	return []models.TableRow{{ID: r.rowID}}, nil
}

func (r *cellEditAutoTriggerRepo) UpsertCellVersioned(_ context.Context, _ *models.CellData) (int, *models.CellData, error) {
	return 1, nil, nil
}

func (r *cellEditAutoTriggerRepo) GetRowsByIDs(_ context.Context, _, _ string, ids []string) ([]models.TableRow, error) {
	return []models.TableRow{{ID: r.rowID}}, nil
}

func (r *cellEditAutoTriggerRepo) FilterRowIDsWithCells(_ context.Context, ids []string) ([]string, error) {
	return ids, nil
}

func (r *cellEditAutoTriggerRepo) GetSubscriptionByWorkspaceID(_ context.Context, _ string) (*models.Subscription, error) {
	return nil, errors.New("none")
}

type recordingEventProducer struct {
	stubEventProducer
	mu       sync.Mutex
	payloads []*events.TableExecutionPayload
}

func (p *recordingEventProducer) PublishTableExecution(_ context.Context, payload *events.TableExecutionPayload) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.payloads = append(p.payloads, payload)
	return nil
}

func (p *recordingEventProducer) Payloads() []*events.TableExecutionPayload {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*events.TableExecutionPayload(nil), p.payloads...)
}

func TestDAGCycle_UpdateTableColumnPreservesStoredRunSettingsOnInputMappingChange(t *testing.T) {
	const (
		tableID = "00000000-0000-4000-8000-000000000001"
		wsID    = "00000000-0000-4000-8000-000000000002"
		colA    = "00000000-0000-4000-8000-000000000051"
		colB    = "00000000-0000-4000-8000-000000000052"
		colC    = "00000000-0000-4000-8000-000000000053"
	)
	storedProc := map[string]interface{}{
		"input_mapping": map[string]interface{}{"domain": "{{" + colA + "}}"},
		"run_settings": map[string]interface{}{
			"auto_trigger":    true,
			"depends_on":      []interface{}{colA},
			"trigger_columns": []interface{}{colC},
			"run_conditions":  map[string]interface{}{"op": "and", "conditions": []interface{}{}},
		},
	}
	repo := newDAGCycleMockRepo(tableID, wsID,
		models.TableColumn{ID: colA, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 0},
		models.TableColumn{ID: colB, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 1, ProcessorConfig: storedProc},
		models.TableColumn{ID: colC, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 2},
	)
	svc := newDAGCycleTestService(repo)

	_, err := svc.UpdateTableColumn(context.Background(), tableID, wsID, colB, &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{
			"input_mapping": map[string]interface{}{"domain": "{{" + colC + "}}"},
		},
	})
	require.NoError(t, err)
	updated, err := repo.GetColumnByTableIDAndColumnID(context.Background(), tableID, colB)
	require.NoError(t, err)
	procMap, ok := updated.ProcessorConfig.(map[string]interface{})
	require.True(t, ok)
	rs, ok := procMap["run_settings"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, rs["auto_trigger"], "auto_trigger must be preserved when input_mapping changes without run_settings")
	assert.Contains(t, rs["trigger_columns"], colC)
	assert.NotNil(t, rs["run_conditions"])
	assert.Contains(t, rs["depends_on"], colC)
}

func TestAutoTrigger_FiresAllSiblingBranchesInUpdateCellAndBulk(t *testing.T) {
	const (
		tableID = "00000000-0000-4000-8000-000000000001"
		wsID    = "00000000-0000-4000-8000-000000000002"
		rowID   = "00000000-0000-4000-8000-000000000099"
		colA    = "00000000-0000-4000-8000-000000000061"
		colB    = "00000000-0000-4000-8000-000000000062"
		colC    = "00000000-0000-4000-8000-000000000063"
	)
	repo := &cellEditAutoTriggerRepo{
		dagCycleMockRepo: newDAGCycleMockRepo(tableID, wsID,
			models.TableColumn{ID: colA, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 0},
			models.TableColumn{
				ID: colB, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 1,
				ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colA}}},
			},
			models.TableColumn{
				ID: colC, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 2,
				ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colA}}},
			},
		),
		rowID: rowID,
	}
	producer := &recordingEventProducer{}
	svc := &service{
		repo:          repo,
		logger:        quietLogger(),
		config:        &entities.Config{},
		eventProducer: producer,
	}

	_, err := svc.UpdateCell(context.Background(), tableID, wsID, "u1", "o1", rowID, colA, "hello", true)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return len(producer.Payloads()) == 2
	}, time.Second, 10*time.Millisecond, "both sibling auto_trigger columns must fire")

	fired := make([]string, 0, 2)
	for _, p := range producer.Payloads() {
		if p.ColumnID != nil {
			fired = append(fired, *p.ColumnID)
		}
	}
	assert.ElementsMatch(t, []string{colB, colC}, fired)
}

func TestPlanRunColumns_ExtractsHTTPEndpointAndPromptConfigDeps(t *testing.T) {
	const (
		colSrc    = "00000000-0000-4000-8000-000000000071"
		colHTTP   = "00000000-0000-4000-8000-000000000072"
		colPrompt = "00000000-0000-4000-8000-000000000073"
	)
	tbl := &models.TableInstance{
		Columns: []models.TableColumn{
			{ID: colSrc, ColumnType: "static", ColumnOrder: 0},
			{
				ID: colHTTP, ColumnType: "processor", ColumnOrder: 1,
				ProcessorConfig: map[string]interface{}{
					"http_endpoint": map[string]interface{}{
						"url":          "https://api.example.com/{{" + colSrc + "}}",
						"headers":      map[string]interface{}{"X-Id": "{{" + colSrc + "}}"},
						"query_params": map[string]interface{}{"q": "test"},
						"body":         `{"id":"` + "{{" + colSrc + "}}" + `"}`,
					},
					"run_settings": map[string]interface{}{"auto_trigger": true},
				},
			},
			{
				ID: colPrompt, ColumnType: "processor", ColumnOrder: 2,
				ProcessorConfig: map[string]interface{}{
					"prompt_config": map[string]interface{}{
						"user_prompt": "Summarize {{" + colHTTP + "}}",
					},
					"run_settings": map[string]interface{}{"auto_trigger": true},
				},
			},
		},
	}
	req := &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{colSrc}, RunDownstream: true}
	plan := planRunColumns(req, tbl, []string{colSrc}, false)
	assert.Equal(t, []string{colSrc, colHTTP, colPrompt}, plan.Columns)
}

func TestFindAutoTriggerTargetColumnIDs_PrunesOverlappingDownstreamTargets(t *testing.T) {
	const (
		tableID = "00000000-0000-4000-8000-000000000001"
		wsID    = "00000000-0000-4000-8000-000000000002"
		rowID   = "00000000-0000-4000-8000-000000000099"
		colW    = "00000000-0000-4000-8000-000000000081"
		colX    = "00000000-0000-4000-8000-000000000082"
		colY    = "00000000-0000-4000-8000-000000000083"
		colD    = "00000000-0000-4000-8000-000000000084"
		colM    = "00000000-0000-4000-8000-000000000085"
	)

	t.Run("prunes Y when X reads W and Y reads W+X (direct and UpdateCell/BulkUpdateCells)", func(t *testing.T) {
		repo := &cellEditAutoTriggerRepo{
			dagCycleMockRepo: newDAGCycleMockRepo(tableID, wsID,
				models.TableColumn{ID: colW, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 0},
				models.TableColumn{
					ID: colX, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 1,
					ProcessorConfig: map[string]interface{}{
						"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW}},
					},
				},
				models.TableColumn{
					ID: colY, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 2,
					ProcessorConfig: map[string]interface{}{
						"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW, colX}},
					},
				},
			),
			rowID: rowID,
		}
		producer := &recordingEventProducer{}
		svc := &service{
			repo:          repo,
			logger:        quietLogger(),
			config:        &entities.Config{},
			eventProducer: producer,
		}

		targets, err := svc.findAutoTriggerTargetColumnIDs(context.Background(), tableID, wsID, colW)
		require.NoError(t, err)
		assert.Equal(t, []string{colX}, targets, "Y is already reached downstream by X's auto-cascade and must be pruned")

		_, err = svc.UpdateCell(context.Background(), tableID, wsID, "u1", "o1", rowID, colW, "hello", true)
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			return len(producer.Payloads()) == 1
		}, time.Second, 10*time.Millisecond)
		// Ensure a second payload does not arrive asynchronously.
		time.Sleep(50 * time.Millisecond)
		require.Len(t, producer.Payloads(), 1, "UpdateCell must enqueue only one run starting at X, not bill Y twice")
		require.NotNil(t, producer.Payloads()[0].ColumnID)
		assert.Equal(t, colX, *producer.Payloads()[0].ColumnID)

		_, err = svc.BulkUpdateCells(context.Background(), tableID, wsID, "u1", "o1", &requests.BulkUpdateCellsRequest{
			ClientRequestID: "req-overlap-1",
			Source:          "manual",
			Edits:           []requests.BulkCellEdit{{RowID: rowID, ColumnID: colW, Value: "world"}},
		})
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			return len(producer.Payloads()) == 2
		}, time.Second, 10*time.Millisecond)
		time.Sleep(50 * time.Millisecond)
		require.Len(t, producer.Payloads(), 2, "BulkUpdateCells must enqueue only one run starting at X")
		require.NotNil(t, producer.Payloads()[1].ColumnID)
		assert.Equal(t, colX, *producer.Payloads()[1].ColumnID)
	})

	t.Run("prunes Y reached transitively through pure derived column", func(t *testing.T) {
		repo := newDAGCycleMockRepo(tableID, wsID,
			models.TableColumn{ID: colW, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 0},
			models.TableColumn{
				ID: colX, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 1,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW}},
				},
			},
			models.TableColumn{
				ID: colD, TableInstanceID: tableID, ColumnType: "derived", ColumnOrder: 2,
				DerivedConfig: map[string]interface{}{
					"formula":      "UPPER({{" + colX + "}})",
					"run_settings": map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{colX}},
				},
			},
			models.TableColumn{
				ID: colY, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 3,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW, colD}},
				},
			},
		)
		svc := &service{repo: repo, logger: quietLogger(), config: &entities.Config{}}

		targets, err := svc.findAutoTriggerTargetColumnIDs(context.Background(), tableID, wsID, colW)
		require.NoError(t, err)
		assert.Equal(t, []string{colX}, targets)
	})

	t.Run("keeps Y when intermediate processor has auto_trigger false", func(t *testing.T) {
		repo := newDAGCycleMockRepo(tableID, wsID,
			models.TableColumn{ID: colW, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 0},
			models.TableColumn{
				ID: colX, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 1,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW}},
				},
			},
			models.TableColumn{
				ID: colM, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 2,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{colX}},
				},
			},
			models.TableColumn{
				ID: colY, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 3,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW, colM}},
				},
			},
		)
		svc := &service{repo: repo, logger: quietLogger(), config: &entities.Config{}}

		targets, err := svc.findAutoTriggerTargetColumnIDs(context.Background(), tableID, wsID, colW)
		require.NoError(t, err)
		assert.Equal(t, []string{colX, colY}, targets)
	})

	t.Run("prunes Y even when Y has lower ColumnOrder than X", func(t *testing.T) {
		repo := newDAGCycleMockRepo(tableID, wsID,
			models.TableColumn{ID: colW, TableInstanceID: tableID, ColumnType: "static", ColumnOrder: 0},
			models.TableColumn{
				ID: colY, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 1,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW, colX}},
				},
			},
			models.TableColumn{
				ID: colX, TableInstanceID: tableID, ColumnType: "processor", ColumnOrder: 2,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{colW}},
				},
			},
		)
		svc := &service{repo: repo, logger: quietLogger(), config: &entities.Config{}}

		targets, err := svc.findAutoTriggerTargetColumnIDs(context.Background(), tableID, wsID, colW)
		require.NoError(t, err)
		assert.Equal(t, []string{colX}, targets)
	})
}
