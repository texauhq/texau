package workflow

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type countingStubEngine struct {
	engineType string
	calls      atomic.Int32
	fn         func(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error)
}

func (e *countingStubEngine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	e.calls.Add(1)
	if e.fn != nil {
		return e.fn(ctx, req)
	}
	return utils.NewCompletedResult("computed-value", nil), nil
}

func (e *countingStubEngine) Validate(_ *entities.Node) error { return nil }
func (e *countingStubEngine) GetType() string                 { return e.engineType }

var (
	memoTestClientsOnce sync.Once
	memoTestTracing     tracing.Client
	memoTestMetrics     *clients.MetricsClient
)

func newMemoizationTestExecutor(t *testing.T, mockData *MockDataManager, derivedEng, procEng *countingStubEngine) *WorkflowExecutor {
	t.Helper()
	mockData.mock.On("GetActionRegistryFromDB", mock.Anything, mock.Anything).Return((*entities.ActionRegistry)(nil), nil).Maybe()
	exec := createTestExecutor(mockData)
	memoTestClientsOnce.Do(func() {
		var err error
		memoTestTracing, err = clients.NewTracingClient(exec.config, exec.logger)
		require.NoError(t, err)
		memoTestMetrics, err = clients.NewMetricsClient(exec.config, exec.logger)
		require.NoError(t, err)
	})
	exec.tracingClient = memoTestTracing
	exec.metricsClient = memoTestMetrics
	exec.engineFactory = &EngineFactory{
		derivedEngine:   derivedEng,
		processorEngine: procEng,
		logger:          exec.logger,
	}
	return exec
}

func TestMemoization_PureDerivedSkipsWhenInputHashMatches(t *testing.T) {
	mockData := new(MockDataManager)
	var savedCells []entities.CellData
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			savedCells = append(savedCells, args.Get(1).(entities.CellData))
		}).
		Return(1, nil)

	derivedEng := &countingStubEngine{
		engineType: "derived",
		fn: func(_ context.Context, _ *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
			return utils.NewCompletedResult("ALICE@EXAMPLE.COM", nil), nil
		},
	}
	exec := newMemoizationTestExecutor(t, mockData, derivedEng, &countingStubEngine{engineType: "processor"})

	rowID := uuid.New().String()
	colA := uuid.New().String()
	colB := uuid.New().String()
	derivedCfg := `{"formula":"UPPER({{` + colA + `}})"}`

	cols := map[string]*entities.TableColumn{
		colA: {ID: colA, ColumnName: "email", ColumnType: "static"},
		colB: {ID: colB, ColumnName: "upper_email", ColumnType: "derived", DerivedConfig: &derivedCfg},
	}
	jobCache := &entities.JobCache{
		Columns:        cols,
		ColumnSequence: []string{colA, colB},
		ColumnMapping:  map[string]string{"email": colA, "upper_email": colB},
	}

	valA := "alice@example.com"
	rowCells1 := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA, Value: valA},
	}
	msg1 := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: uuid.New().String()}}
	require.NoError(t, exec.executeRow(context.Background(), msg1, jobCache, rowID, 0, rowCells1))
	require.Equal(t, int32(1), derivedEng.calls.Load())

	var completedCell *entities.CellData
	for i := range savedCells {
		if savedCells[i].ColumnID == colB && savedCells[i].ProcessingStatus == entities.CellStatusCompleted {
			c := savedCells[i]
			completedCell = &c
		}
	}
	require.NotNil(t, completedCell, "expected completed derived cell to be saved")
	require.NotNil(t, completedCell.InputHash, "expected InputHash to be recorded on completed derived cell")
	require.NotEmpty(t, *completedCell.InputHash)

	// Second run with identical upstream input -> must skip pure derived execution.
	completedVal := "ALICE@EXAMPLE.COM"
	rowCells2 := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA, Value: valA},
		colB: {
			ID:               completedCell.ID,
			RowID:            rowID,
			ColumnID:         colB,
			ProcessingStatus: entities.CellStatusCompleted,
			ValueText:        &completedVal,
			Value:            completedVal,
			InputHash:        completedCell.InputHash,
		},
	}
	msg2 := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: uuid.New().String()}}
	require.NoError(t, exec.executeRow(context.Background(), msg2, jobCache, rowID, 0, rowCells2))
	assert.Equal(t, int32(1), derivedEng.calls.Load(), "pure derived column must skip when inputHash matches")

	// Third run with changed upstream input -> must recompute.
	valA2 := "bob@example.com"
	rowCells3 := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA2, Value: valA2},
		colB: {
			ID:               completedCell.ID,
			RowID:            rowID,
			ColumnID:         colB,
			ProcessingStatus: entities.CellStatusCompleted,
			ValueText:        &completedVal,
			Value:            completedVal,
			InputHash:        completedCell.InputHash,
		},
	}
	msg3 := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: uuid.New().String()}}
	require.NoError(t, exec.executeRow(context.Background(), msg3, jobCache, rowID, 0, rowCells3))
	assert.Equal(t, int32(2), derivedEng.calls.Load(), "pure derived column must recompute when upstream input changes")
}

func TestMemoization_PaidProcessorRunsWhenExplicitlyRequested(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(1, nil)

	procEng := &countingStubEngine{
		engineType: "processor",
		fn: func(_ context.Context, _ *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
			return utils.NewCompletedResult("fresh-enrichment", nil), nil
		},
	}
	exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, procEng)

	rowID := uuid.New().String()
	colA := uuid.New().String()
	colP := uuid.New().String()
	procCfg := `{"action_id":"enrich_person","input_mapping":{"email":"{{` + colA + `}}"}}`

	cols := map[string]*entities.TableColumn{
		colA: {ID: colA, ColumnName: "email", ColumnType: "static"},
		colP: {ID: colP, ColumnName: "enriched", ColumnType: "processor", ProcessorConfig: &procCfg},
	}
	jobCache := &entities.JobCache{
		Columns:        cols,
		ColumnSequence: []string{colA, colP},
		ColumnMapping:  map[string]string{"email": colA, "enriched": colP},
	}

	valA := "alice@example.com"
	oldVal := "old-enrichment"
	rowCells := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA, Value: valA},
	}
	// First run to capture InputHash
	msg1 := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: uuid.New().String(), ColumnID: &colP}}
	require.NoError(t, exec.executeRow(context.Background(), msg1, jobCache, rowID, 0, rowCells))
	require.Equal(t, int32(1), procEng.calls.Load())

	hash := exec.computeColumnInputHash(rowID, cols[colP], rowCells, jobCache)
	// Second run: explicit column run with matching InputHash and IsManualOverride=false MUST still execute!
	rowCells2 := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA, Value: valA},
		colP: {ID: uuid.New().String(), RowID: rowID, ColumnID: colP, ProcessingStatus: entities.CellStatusCompleted, ValueText: &oldVal, Value: oldVal, InputHash: &hash},
	}
	msg2 := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: uuid.New().String(), ColumnID: &colP}}
	require.NoError(t, exec.executeRow(context.Background(), msg2, jobCache, rowID, 0, rowCells2))
	assert.Equal(t, int32(2), procEng.calls.Load(), "paid processor column must still run when explicitly requested")
}

func TestMemoization_ManualOverrideLocksEditAndSetsStaleOnUpstreamChange(t *testing.T) {
	mockData := new(MockDataManager)
	var savedCells []entities.CellData
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			savedCells = append(savedCells, args.Get(1).(entities.CellData))
		}).
		Return(2, nil)

	procEng := &countingStubEngine{engineType: "processor"}
	exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, procEng)

	rowID := uuid.New().String()
	colA := uuid.New().String()
	colP := uuid.New().String()
	procCfg := `{"action_id":"enrich_person","input_mapping":{"email":"{{` + colA + `}}"},"run_settings":{"auto_trigger":true,"depends_on":["` + colA + `"]}}`

	cols := map[string]*entities.TableColumn{
		colA: {ID: colA, ColumnName: "email", ColumnType: "static"},
		colP: {ID: colP, ColumnName: "enriched", ColumnType: "processor", ProcessorConfig: &procCfg},
	}
	jobCache := &entities.JobCache{
		Columns:        cols,
		ColumnSequence: []string{colA, colP},
		ColumnMapping:  map[string]string{"email": colA, "enriched": colP},
	}

	oldInput := "old@example.com"
	oldCells := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &oldInput, Value: oldInput},
	}
	oldHash := exec.computeColumnInputHash(rowID, cols[colP], oldCells, jobCache)

	newInput := "new@example.com"
	manualVal := "manual-user-edit"
	rowCells := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &newInput, Value: newInput},
		colP: {
			ID:               uuid.New().String(),
			RowID:            rowID,
			ColumnID:         colP,
			ProcessingStatus: entities.CellStatusCompleted,
			ValueText:        &manualVal,
			Value:            manualVal,
			InputHash:        &oldHash,
			IsManualOverride: true,
			IsStale:          false,
		},
	}

	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
		JobId:           uuid.New().String(),
		ColumnID:        &colP,
		AutoTriggerOnly: true,
	}}
	require.NoError(t, exec.executeRow(context.Background(), msg, jobCache, rowID, 0, rowCells))

	assert.Equal(t, int32(0), procEng.calls.Load(), "manually overridden cell must not be overwritten by auto cascade")
	require.Len(t, savedCells, 1, "expected SaveCellResultVersioned to mark isStale=true")
	assert.True(t, savedCells[0].IsManualOverride, "isManualOverride must remain true")
	assert.True(t, savedCells[0].IsStale, "isStale must be set when upstream dependency changes")
	require.NotNil(t, savedCells[0].ValueText)
	assert.Equal(t, manualVal, *savedCells[0].ValueText, "manual edit value must be preserved")
}

func TestMemoization_ForceRerunOverridesManualLock(t *testing.T) {
	mockData := new(MockDataManager)
	var savedCells []entities.CellData
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			savedCells = append(savedCells, args.Get(1).(entities.CellData))
		}).
		Return(2, nil)

	procEng := &countingStubEngine{
		engineType: "processor",
		fn: func(_ context.Context, _ *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
			return utils.NewCompletedResult("forced-fresh-value", nil), nil
		},
	}
	exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, procEng)

	rowID := uuid.New().String()
	colA := uuid.New().String()
	colP := uuid.New().String()
	procCfg := `{"action_id":"enrich_person","input_mapping":{"email":"{{` + colA + `}}"}}`

	cols := map[string]*entities.TableColumn{
		colA: {ID: colA, ColumnName: "email", ColumnType: "static"},
		colP: {ID: colP, ColumnName: "enriched", ColumnType: "processor", ProcessorConfig: &procCfg},
	}
	jobCache := &entities.JobCache{
		Columns:        cols,
		ColumnSequence: []string{colA, colP},
		ColumnMapping:  map[string]string{"email": colA, "enriched": colP},
	}

	valA := "alice@example.com"
	manualVal := "manual-user-edit"
	rowCells := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA, Value: valA},
		colP: {
			ID:               uuid.New().String(),
			RowID:            rowID,
			ColumnID:         colP,
			ProcessingStatus: entities.CellStatusCompleted,
			ValueText:        &manualVal,
			Value:            manualVal,
			IsManualOverride: true,
			IsStale:          true,
		},
	}

	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
		JobId:      uuid.New().String(),
		ColumnID:   &colP,
		ForceRerun: true,
	}}
	require.NoError(t, exec.executeRow(context.Background(), msg, jobCache, rowID, 0, rowCells))

	assert.Equal(t, int32(1), procEng.calls.Load(), "ForceRerun must execute even when isManualOverride is true")
	require.NotEmpty(t, savedCells)
	last := savedCells[len(savedCells)-1]
	assert.False(t, last.IsManualOverride, "ForceRerun must clear isManualOverride")
	assert.False(t, last.IsStale, "ForceRerun must clear isStale")
	require.NotNil(t, last.ValueText)
	assert.Equal(t, "forced-fresh-value", *last.ValueText)
}

func TestMemoization_QueuedFromCompleted_PureDerivedSkipsAndCachesCompleted(t *testing.T) {
	mockData := new(MockDataManager)
	var savedCells []entities.CellData
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			savedCells = append(savedCells, args.Get(1).(entities.CellData))
		}).
		Return(2, nil)

	derivedEng := &countingStubEngine{engineType: "derived"}
	exec := newMemoizationTestExecutor(t, mockData, derivedEng, &countingStubEngine{engineType: "processor"})

	rowID := uuid.New().String()
	colA := uuid.New().String()
	colB := uuid.New().String()
	jobID := uuid.New().String()
	derivedCfg := `{"formula":"UPPER({{` + colA + `}})"}`

	cols := map[string]*entities.TableColumn{
		colA: {ID: colA, ColumnName: "email", ColumnType: "static"},
		colB: {ID: colB, ColumnName: "upper_email", ColumnType: "derived", DerivedConfig: &derivedCfg},
	}
	jobCache := &entities.JobCache{
		Columns:        cols,
		ColumnSequence: []string{colA, colB},
		ColumnMapping:  map[string]string{"email": colA, "upper_email": colB},
	}

	valA := "alice@example.com"
	prevVal := "ALICE@EXAMPLE.COM"
	queuedFrom := entities.CellStatusCompleted
	baseCells := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA, Value: valA},
	}
	matchingHash := exec.computeColumnInputHash(rowID, cols[colB], baseCells, jobCache)

	rowCells := map[string]*entities.CellData{
		colA: baseCells[colA],
		colB: {
			ID:               uuid.New().String(),
			RowID:            rowID,
			ColumnID:         colB,
			JobID:            jobID,
			ProcessingStatus: "queued",
			QueuedFromStatus: &queuedFrom,
			ValueText:        &prevVal,
			Value:            prevVal,
			InputHash:        &matchingHash,
		},
	}

	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: jobID}}
	require.NoError(t, exec.executeRow(context.Background(), msg, jobCache, rowID, 0, rowCells))

	assert.Equal(t, int32(0), derivedEng.calls.Load(), "queued-from-completed pure derived cell must skip when inputHash matches")
	require.Len(t, savedCells, 1)
	assert.Equal(t, entities.CellStatusCompleted, savedCells[0].ProcessingStatus, "queued status must be restored to completed")

	cached, ok := exec.lruCacheManager.GetColumnCache(rowID, colB)
	require.True(t, ok)
	require.NotNil(t, cached.CellData)
	assert.Equal(t, entities.CellStatusCompleted, cached.CellData.ProcessingStatus, "LRU cache must hold completed status")
}

func TestMemoization_QueuedFromCompleted_ManualOverrideRestoresStatusOnStale(t *testing.T) {
	mockData := new(MockDataManager)
	var savedCells []entities.CellData
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			savedCells = append(savedCells, args.Get(1).(entities.CellData))
		}).
		Return(2, nil)

	procEng := &countingStubEngine{engineType: "processor"}
	exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, procEng)

	rowID := uuid.New().String()
	colA := uuid.New().String()
	colP := uuid.New().String()
	jobID := uuid.New().String()
	procCfg := `{"action_id":"enrich_person","input_mapping":{"email":"{{` + colA + `}}"}}`

	cols := map[string]*entities.TableColumn{
		colA: {ID: colA, ColumnName: "email", ColumnType: "static"},
		colP: {ID: colP, ColumnName: "enriched", ColumnType: "processor", ProcessorConfig: &procCfg},
	}
	jobCache := &entities.JobCache{
		Columns:        cols,
		ColumnSequence: []string{colA, colP},
		ColumnMapping:  map[string]string{"email": colA, "enriched": colP},
	}

	oldInput := "old@example.com"
	oldHash := exec.computeColumnInputHash(rowID, cols[colP], map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &oldInput, Value: oldInput},
	}, jobCache)

	newInput := "new@example.com"
	manualVal := "manual-edit"
	queuedFrom := entities.CellStatusCompleted
	rowCells := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &newInput, Value: newInput},
		colP: {
			ID:               uuid.New().String(),
			RowID:            rowID,
			ColumnID:         colP,
			JobID:            jobID,
			ProcessingStatus: "queued",
			QueuedFromStatus: &queuedFrom,
			ValueText:        &manualVal,
			Value:            manualVal,
			InputHash:        &oldHash,
			IsManualOverride: true,
		},
	}

	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: jobID, ColumnID: &colP}}
	require.NoError(t, exec.executeRow(context.Background(), msg, jobCache, rowID, 0, rowCells))

	assert.Equal(t, int32(0), procEng.calls.Load())
	require.Len(t, savedCells, 1)
	assert.Equal(t, entities.CellStatusCompleted, savedCells[0].ProcessingStatus, "must restore status from queuedFromStatus when marking stale")
	assert.True(t, savedCells[0].IsStale)
	assert.True(t, savedCells[0].IsManualOverride)
}

func TestMemoization_BuildCellUpdatedPayload_IncludesOverrideAndStale(t *testing.T) {
	val := "manual"
	cell := &entities.CellData{
		RowID:            "row-1",
		ColumnID:         "col-1",
		RowVersion:       3,
		ProcessingStatus: entities.CellStatusCompleted,
		ValueText:        &val,
		IsManualOverride: true,
		IsStale:          true,
	}

	payload := buildCellUpdatedPayload("tbl-1", cell)
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	colData := decoded["rows"].(map[string]any)["row-1"].(map[string]any)["col-1"].(map[string]any)
	assert.Equal(t, true, colData["isManualOverride"])
	assert.Equal(t, true, colData["isStale"])
}

func TestEvaluateCondition_WithCellMetaStatusErrorProvider(t *testing.T) {
	mockData := new(MockDataManager)
	exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, &countingStubEngine{engineType: "processor"})

	rowID := uuid.New().String()
	colFailed := uuid.New().String()
	colDone := uuid.New().String()
	errMsg := "rate limit"
	providerID := "apollo"

	exec.getOrCreateRowCache(rowID)
	exec.lruCacheManager.SetColumnCache(rowID, colFailed, &entities.ColumnCacheEntry{
		CellData: &entities.CellData{
			RowID:            rowID,
			ColumnID:         colFailed,
			ProcessingStatus: entities.CellStatusFailed,
			UserErrorMessage: &errMsg,
		},
	})
	exec.lruCacheManager.SetColumnCache(rowID, colDone, &entities.ColumnCacheEntry{
		CellData: &entities.CellData{
			RowID:                         rowID,
			ColumnID:                      colDone,
			ProcessingStatus:              entities.CellStatusCompleted,
			WaterfallSuccessfulProviderID: &providerID,
		},
		Value: "ok",
	})

	assert.True(t, exec.evaluateCondition(context.Background(), `STATUS({{`+colFailed+`}}) == "failed" AND ERROR({{`+colFailed+`}}) == "rate limit"`, rowID))
	assert.True(t, exec.evaluateCondition(context.Background(), `PROVIDER({{`+colDone+`}}) == "apollo"`, rowID))
	assert.False(t, exec.evaluateCondition(context.Background(), `STATUS({{`+colDone+`}}) == "failed"`, rowID))
}

func TestMemoization_ManualOverrideIdleCellCachesCompleted(t *testing.T) {
	mockData := new(MockDataManager)
	exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, &countingStubEngine{engineType: "processor"})

	rowID := uuid.New().String()
	colID := uuid.New().String()
	manualVal := "edited-idle"
	exec.getOrCreateRowCache(rowID)

	col := &entities.TableColumn{ID: colID, ColumnType: "derived"}
	jobCache := &entities.JobCache{Columns: map[string]*entities.TableColumn{colID: col}}
	rowCells := map[string]*entities.CellData{
		colID: {
			ID:               uuid.New().String(),
			RowID:            rowID,
			ColumnID:         colID,
			ProcessingStatus: entities.CellStatusIdle,
			ValueText:        &manualVal,
			Value:            manualVal,
			IsManualOverride: true,
		},
	}
	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: uuid.New().String()}}

	skip, _ := exec.shouldSkipForMemoizationOrOverride(context.Background(), msg, jobCache, rowID, col, rowCells)
	require.True(t, skip)
	cached, ok := exec.lruCacheManager.GetColumnCache(rowID, colID)
	require.True(t, ok)
	assert.Equal(t, entities.CellStatusCompleted, cached.CellData.ProcessingStatus)
	assert.True(t, exec.evaluateCondition(context.Background(), `{{`+colID+`}} == "edited-idle"`, rowID))
}

func TestExecuteColumn_WaterfallParentRespectsManualOverride(t *testing.T) {
	mockData := new(MockDataManager)
	rowID := uuid.New().String()
	parentID := uuid.New().String()
	provID := uuid.New().String()
	tableID := uuid.New().String()
	groupID := uuid.New().String()
	manualVal := "manual-waterfall"

	cols := []*entities.TableColumn{
		{ID: parentID, TableInstanceID: tableID, ColumnType: "derived", WaterfallGroupID: &groupID},
		{ID: provID, TableInstanceID: tableID, ColumnType: "processor", ParentColumnID: &parentID, WaterfallGroupID: &groupID},
	}
	mockData.mock.On("GetTableColumns", mock.Anything, tableID).Return(cols, nil).Once()
	mockData.mock.On("GetTableInstance", mock.Anything, tableID).Return(nil, "ws-1", nil).Maybe()
	mockData.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{
		parentID: {
			ID:               uuid.New().String(),
			RowID:            rowID,
			ColumnID:         parentID,
			ProcessingStatus: entities.CellStatusCompleted,
			ValueText:        &manualVal,
			Value:            manualVal,
			IsManualOverride: true,
		},
	}, nil).Once()

	procEng := &countingStubEngine{engineType: "processor"}
	exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, procEng)

	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
		JobId:           uuid.New().String(),
		TableInstanceID: tableID,
		ColumnID:        &parentID,
	}}
	require.NoError(t, exec.ExecuteColumn(context.Background(), msg, parentID, rowID, 0))
	assert.Equal(t, int32(0), procEng.calls.Load(), "locked waterfall parent must skip provider execution in ExecuteColumn")
}

func TestExecuteRow_WaterfallParentManualOverrideSkipsProviders(t *testing.T) {
	for _, tc := range []struct {
		name          string
		providerFirst bool
	}{
		{name: "parent_before_provider", providerFirst: false},
		{name: "provider_before_parent", providerFirst: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockData := new(MockDataManager)
			var savedCells []entities.CellData
			mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).
				Run(func(args mock.Arguments) {
					savedCells = append(savedCells, args.Get(1).(entities.CellData))
				}).
				Return(1, nil).Maybe()

			procEng := &countingStubEngine{engineType: "processor"}
			exec := newMemoizationTestExecutor(t, mockData, &countingStubEngine{engineType: "derived"}, procEng)

			rowID := uuid.New().String()
			parentID := uuid.New().String()
			provID := uuid.New().String()
			tableID := uuid.New().String()
			groupID := uuid.New().String()
			manualVal := "manual-waterfall"

			seq := []string{parentID, provID}
			if tc.providerFirst {
				seq = []string{provID, parentID}
			}

			jobCache := &entities.JobCache{
				Columns: map[string]*entities.TableColumn{
					parentID: {ID: parentID, TableInstanceID: tableID, ColumnType: "derived", WaterfallGroupID: &groupID},
					provID:   {ID: provID, TableInstanceID: tableID, ColumnType: "processor", ParentColumnID: &parentID, WaterfallGroupID: &groupID},
				},
				ColumnSequence: seq,
			}
			rowCells := map[string]*entities.CellData{
				parentID: {
					ID:               uuid.New().String(),
					RowID:            rowID,
					ColumnID:         parentID,
					ProcessingStatus: entities.CellStatusCompleted,
					ValueText:        &manualVal,
					Value:            manualVal,
					IsManualOverride: true,
				},
			}
			msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
				JobId:           uuid.New().String(),
				TableInstanceID: tableID,
			}}

			require.NoError(t, exec.executeRow(context.Background(), msg, jobCache, rowID, 0, rowCells))
			assert.Equal(t, int32(0), procEng.calls.Load(), "locked waterfall parent must skip provider execution in executeRow")
			for _, c := range savedCells {
				assert.NotEqual(t, parentID, c.ColumnID, "locked waterfall parent must not be written to processing or overwritten")
			}
		})
	}
}

func TestMemoization_RecomputeFormulas_BypassesDerivedMemoOnly(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(2, nil)

	derivedEng := &countingStubEngine{engineType: "derived"}
	procEng := &countingStubEngine{engineType: "processor"}
	exec := newMemoizationTestExecutor(t, mockData, derivedEng, procEng)

	rowID := uuid.New().String()
	colA := uuid.New().String()
	colB := uuid.New().String()
	colP := uuid.New().String()
	derivedCfg := `{"formula":"UPPER({{` + colA + `}})"}`
	procCfg := `{"action_id":"enrich_person","input_mapping":{"email":"{{` + colA + `}}"}}`

	cols := map[string]*entities.TableColumn{
		colA: {ID: colA, ColumnName: "email", ColumnType: "static"},
		colB: {ID: colB, ColumnName: "upper_email", ColumnType: "derived", DerivedConfig: &derivedCfg},
		colP: {ID: colP, ColumnName: "enriched", ColumnType: "processor", ProcessorConfig: &procCfg},
	}
	jobCache := &entities.JobCache{
		Columns:        cols,
		ColumnSequence: []string{colA, colB, colP},
		ColumnMapping:  map[string]string{"email": colA, "upper_email": colB, "enriched": colP},
	}

	valA := "alice@example.com"
	prevVal := "ALICE@EXAMPLE.COM"
	manualVal := "manual-user-edit"
	baseCells := map[string]*entities.CellData{
		colA: {ID: uuid.New().String(), RowID: rowID, ColumnID: colA, ProcessingStatus: entities.CellStatusCompleted, ValueText: &valA, Value: valA},
	}
	hash := exec.computeColumnInputHash(rowID, cols[colB], baseCells, jobCache)
	rowCells := map[string]*entities.CellData{
		colA: baseCells[colA],
		colB: {ID: uuid.New().String(), RowID: rowID, ColumnID: colB, ProcessingStatus: entities.CellStatusCompleted, ValueText: &prevVal, Value: prevVal, InputHash: &hash},
		colP: {ID: uuid.New().String(), RowID: rowID, ColumnID: colP, ProcessingStatus: entities.CellStatusCompleted, ValueText: &manualVal, Value: manualVal, IsManualOverride: true},
	}

	run := func(col string) {
		msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
			JobId: uuid.New().String(), ColumnID: &col, RecomputeFormulas: true,
		}}
		require.NoError(t, exec.executeRow(context.Background(), msg, jobCache, rowID, 0, rowCells))
	}
	run(colB)
	assert.Equal(t, int32(1), derivedEng.calls.Load(), "RecomputeFormulas must re-run a completed derived cell with an unchanged inputHash")
	run(colP)
	assert.Equal(t, int32(0), procEng.calls.Load(), "RecomputeFormulas must keep a manually overridden cell")
}
