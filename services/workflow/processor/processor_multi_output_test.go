package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	obsTracing "github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// ─────────────────────────── test helpers ─────────────────────────────────────

func buildProcessorColumn(processorConfigJSON string) *entities.TableColumn {
	actionID := "action-multi-out"
	return &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &processorConfigJSON,
	}
}

func buildWorkflowMsg(tableInstanceID, jobID, userID string) *entities.WorkflowMessage {
	return &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{
			TableInstanceID: tableInstanceID,
			JobId:           jobID,
			UserID:          userID,
		},
	}
}

func buildMultiOutputResult(rawAPIResponse string) *utils.ExecutionResult {
	return &utils.ExecutionResult{
		Value: "result-value",
		Metadata: map[string]interface{}{
			"raw_response": rawAPIResponse,
		},
	}
}

// outputParamSchemaJSON encodes a list of {name, outputPath} pairs as a JSON schema array.
func outputParamSchemaJSON(params []struct{ name, path string }) string {
	out := make([]map[string]interface{}, 0, len(params))
	for _, p := range params {
		out = append(out, map[string]interface{}{"name": p.name, "outputPath": p.path})
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// buildSameTableProcessorConfig returns a ProcessorConfig JSON where each param maps to
// a plain same-table column ID.
func buildSameTableProcessorConfig(mapping map[string]string) string {
	m := make(map[string]interface{}, len(mapping))
	for k, v := range mapping {
		m[k] = v
	}
	b, _ := json.Marshal(map[string]interface{}{"output_mapping": m})
	return string(b)
}

// buildCrossTableProcessorConfig returns a ProcessorConfig JSON where each param maps to
// a cross-table reference {"columnId":"...","tableInstanceId":"..."}.
func buildCrossTableProcessorConfig(mapping map[string]struct{ colID, tableID string }) string {
	m := make(map[string]interface{}, len(mapping))
	for k, v := range mapping {
		m[k] = map[string]interface{}{"columnId": v.colID, "tableInstanceId": v.tableID}
	}
	b, _ := json.Marshal(map[string]interface{}{"output_mapping": m})
	return string(b)
}

// strPtr returns a pointer to a string literal — used in cell value assertions.
func strPtr(s string) *string { return &s }

// 3-item API array used across multiple tests.
const rawAPIResponse3Items = `[{"name":"Alice","username":"alice123"},{"name":"Bob","username":"bob456"},{"name":"Charlie","username":"charlie789"}]`

func newTestMetricsClient() *clients.MetricsClient {
	return &clients.MetricsClient{
		TotalProcessorColumns:     prometheus.NewCounter(prometheus.CounterOpts{Name: "test_processor_columns_total", Help: "test"}),
		CompletedProcessorColumns: prometheus.NewCounter(prometheus.CounterOpts{Name: "test_processor_columns_completed_total", Help: "test"}),
		FailedProcessorColumns:    prometheus.NewCounter(prometheus.CounterOpts{Name: "test_processor_columns_failed_total", Help: "test"}),
		ProcessorColumnDuration:   prometheus.NewHistogram(prometheus.HistogramOpts{Name: "test_processor_column_duration_seconds", Help: "test"}),
		ColumnExecutionTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{Name: "test_column_execution_total", Help: "test"},
			[]string{"column_type", "status"},
		),
		ColumnExecutionDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{Name: "test_column_execution_duration_seconds", Help: "test"},
			[]string{"column_type"},
		),
		ColumnExecutionErrors: prometheus.NewCounterVec(
			prometheus.CounterOpts{Name: "test_column_execution_errors_total", Help: "test"},
			[]string{"column_type", "error_type"},
		),
	}
}

// ─────────────────────── isProcessorMultiOutputAction ─────────────────────────

func TestIsProcessorMultiOutputAction_True(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	actionID := "action-1"
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		&entities.ActionRegistry{ActionLabels: `{"isProcessorMultiOutput":true}`}, nil,
	)
	assert.True(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{ActionID: &actionID}))
	dm.mock.AssertExpectations(t)
}

func TestIsProcessorMultiOutputAction_False_FlagNotPresent(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	actionID := "action-2"
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		&entities.ActionRegistry{ActionLabels: `{"otherLabel":true}`}, nil,
	)
	assert.False(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{ActionID: &actionID}))
}

func TestIsProcessorMultiOutputAction_False_FlagFalse(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	actionID := "action-flag-false"
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		&entities.ActionRegistry{ActionLabels: `{"isProcessorMultiOutput":false}`}, nil,
	)
	assert.False(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{ActionID: &actionID}))
}

func TestIsProcessorMultiOutputAction_False_EmptyLabels(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	actionID := "action-3"
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		&entities.ActionRegistry{ActionLabels: `{}`}, nil,
	)
	assert.False(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{ActionID: &actionID}))
}

func TestIsProcessorMultiOutputAction_False_MalformedLabels(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	actionID := "action-bad-json"
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		&entities.ActionRegistry{ActionLabels: `not-json`}, nil,
	)
	assert.False(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{ActionID: &actionID}))
}

func TestIsProcessorMultiOutputAction_False_DBError(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	actionID := "action-4"
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		(*entities.ActionRegistry)(nil), errors.New("db error"),
	)
	assert.False(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{ActionID: &actionID}))
}

func TestIsProcessorMultiOutputAction_False_NilRegistry(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	actionID := "action-nil"
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(
		(*entities.ActionRegistry)(nil), nil,
	)
	assert.False(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{ActionID: &actionID}))
}

func TestIsProcessorMultiOutputAction_False_NoActionID(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	assert.False(t, ex.isProcessorMultiOutputAction(context.Background(), &entities.TableColumn{}))
}

// ───────────────────────── crossTableOnlyTarget ───────────────────────────────

func TestCrossTableOnlyTarget_Empty(t *testing.T) {
	assert.Equal(t, "", crossTableOnlyTarget(nil))
	assert.Equal(t, "", crossTableOnlyTarget([]childColumnExtraction{}))
}

func TestCrossTableOnlyTarget_AllSameTable(t *testing.T) {
	ext := []childColumnExtraction{{childColID: "c1"}, {childColID: "c2"}}
	assert.Equal(t, "", crossTableOnlyTarget(ext))
}

func TestCrossTableOnlyTarget_AllCrossTableSameTarget(t *testing.T) {
	ext := []childColumnExtraction{
		{childColID: "c1", targetTableID: "tbl-x"},
		{childColID: "c2", targetTableID: "tbl-x"},
	}
	assert.Equal(t, "tbl-x", crossTableOnlyTarget(ext))
}

func TestCrossTableOnlyTarget_SingleCrossTable(t *testing.T) {
	ext := []childColumnExtraction{{childColID: "c1", targetTableID: "tbl-x"}}
	assert.Equal(t, "tbl-x", crossTableOnlyTarget(ext))
}

func TestCrossTableOnlyTarget_Mixed(t *testing.T) {
	ext := []childColumnExtraction{
		{childColID: "c1", targetTableID: "tbl-x"},
		{childColID: "c2", targetTableID: ""},
	}
	assert.Equal(t, "", crossTableOnlyTarget(ext))
}

func TestCrossTableOnlyTarget_DifferentTargetTables(t *testing.T) {
	ext := []childColumnExtraction{
		{childColID: "c1", targetTableID: "tbl-1"},
		{childColID: "c2", targetTableID: "tbl-2"},
	}
	assert.Equal(t, "", crossTableOnlyTarget(ext))
}

// ───────────────────────── deduplicateCells ───────────────────────────────────

func TestDeduplicateCells_Empty(t *testing.T) {
	assert.Empty(t, deduplicateCells(nil))
	assert.Empty(t, deduplicateCells([]entities.CellData{}))
}

func TestDeduplicateCells_NoDuplicates(t *testing.T) {
	cells := []entities.CellData{
		{RowID: "r1", ColumnID: "c1"},
		{RowID: "r1", ColumnID: "c2"},
		{RowID: "r2", ColumnID: "c1"},
	}
	got := deduplicateCells(cells)
	assert.Len(t, got, 3)
}

func TestDeduplicateCells_WithDuplicate_LastValueWins(t *testing.T) {
	cells := []entities.CellData{
		{RowID: "r1", ColumnID: "c1", ValueText: strPtr("first")},
		{RowID: "r1", ColumnID: "c1", ValueText: strPtr("second")},
		{RowID: "r1", ColumnID: "c2"},
	}
	got := deduplicateCells(cells)
	assert.Len(t, got, 2)
	assert.Equal(t, "c1", got[0].ColumnID)
	assert.Equal(t, strPtr("second"), got[0].ValueText)
}

func TestDeduplicateCells_AllDuplicates(t *testing.T) {
	cells := []entities.CellData{
		{RowID: "r1", ColumnID: "c1", ValueText: strPtr("v1")},
		{RowID: "r1", ColumnID: "c1", ValueText: strPtr("v2")},
		{RowID: "r1", ColumnID: "c1", ValueText: strPtr("v3")},
	}
	got := deduplicateCells(cells)
	assert.Len(t, got, 1)
	assert.Equal(t, strPtr("v3"), got[0].ValueText)
}

func TestDeduplicateCells_PreservesOrder(t *testing.T) {
	cells := []entities.CellData{
		{RowID: "r1", ColumnID: "c1", ValueText: strPtr("a")},
		{RowID: "r1", ColumnID: "c2", ValueText: strPtr("b")},
		{RowID: "r1", ColumnID: "c1", ValueText: strPtr("a2")}, // dup of first
		{RowID: "r1", ColumnID: "c3", ValueText: strPtr("c")},
	}
	got := deduplicateCells(cells)
	assert.Len(t, got, 3)
	// Order should be c1(a2), c2(b), c3(c)
	assert.Equal(t, "c1", got[0].ColumnID)
	assert.Equal(t, "c2", got[1].ColumnID)
	assert.Equal(t, "c3", got[2].ColumnID)
}

// ─────── handleProcessorMultiOutput — early-return / error paths ──────────────

func TestMergeProcessorExtractions_PreservesOrderingAcrossPages(t *testing.T) {
	page1 := []childColumnExtraction{
		{paramName: "full_name", childColID: "col-a", targetTableID: "target-1", values: []interface{}{"Alice", "Bob"}},
		{paramName: "username", childColID: "col-b", targetTableID: "target-1", values: []interface{}{"alice", "bob"}},
	}
	page2 := []childColumnExtraction{
		{paramName: "full_name", childColID: "col-a", targetTableID: "target-1", values: []interface{}{"Charlie"}},
		{paramName: "username", childColID: "col-b", targetTableID: "target-1", values: []interface{}{"charlie"}},
	}

	merged, count, err := mergeProcessorExtractions(page1, page2)
	assert.NoError(t, err)
	assert.Equal(t, 3, count)
	assert.Len(t, merged, 2)
	assert.Equal(t, []interface{}{"Alice", "Bob", "Charlie"}, merged[0].values)
	assert.Equal(t, []interface{}{"alice", "bob", "charlie"}, merged[1].values)
}

func TestMergeProcessorExtractions_AppendsAcrossMultiplePages(t *testing.T) {
	accumulated := []childColumnExtraction{
		{paramName: "profile_id", childColID: "col-a", targetTableID: "target-1", values: []interface{}{"1", "2"}},
		{paramName: "name", childColID: "col-b", targetTableID: "target-1", values: []interface{}{"Alice", "Bob"}},
	}
	page2 := []childColumnExtraction{
		{paramName: "profile_id", childColID: "col-a", targetTableID: "target-1", values: []interface{}{"3", "4"}},
		{paramName: "name", childColID: "col-b", targetTableID: "target-1", values: []interface{}{"Carol", "Dave"}},
	}
	page3 := []childColumnExtraction{
		{paramName: "profile_id", childColID: "col-a", targetTableID: "target-1", values: []interface{}{"5"}},
		{paramName: "name", childColID: "col-b", targetTableID: "target-1", values: []interface{}{"Eve"}},
	}

	merged, count, err := mergeProcessorExtractions(accumulated, page2)
	assert.NoError(t, err)
	assert.Equal(t, 4, count)
	assert.Len(t, merged, 2)
	assert.Equal(t, []interface{}{"1", "2", "3", "4"}, merged[0].values)
	assert.Equal(t, []interface{}{"Alice", "Bob", "Carol", "Dave"}, merged[1].values)

	merged, count, err = mergeProcessorExtractions(merged, page3)
	assert.NoError(t, err)
	assert.Equal(t, 5, count)
	assert.Len(t, merged, 2)
	assert.Equal(t, []interface{}{"1", "2", "3", "4", "5"}, merged[0].values)
	assert.Equal(t, []interface{}{"Alice", "Bob", "Carol", "Dave", "Eve"}, merged[1].values)
}

func TestExpandProcessorMultiOutputFromExtractions_UsesReservedRows(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	ex.rabbitMQ = minimalRabbitMQ()

	targetTableID := uuid.New().String()
	childColumnID := uuid.New().String()
	sourceTableID := uuid.New().String()
	sourceRowID := uuid.New().String()
	jobID := uuid.New().String()
	userID := uuid.New().String()

	msg := buildWorkflowMsg(sourceTableID, jobID, userID)
	msg.EventPayload.MaxCellPayloadBytes = 64 // enforce the plan cap even after job-cache eviction
	longText := strings.Repeat("x", 128)
	extractions := []childColumnExtraction{
		{
			paramName:     "full_name",
			childColID:    childColumnID,
			targetTableID: targetTableID,
			values:        []interface{}{longText, "Bob", "Charlie"},
			paramSchema:   map[string]interface{}{"type": "string"},
		},
	}

	var reservedCells [][]entities.CellData
	dm.mock.On("ReserveExpansionRowsWithCells", mock.Anything, targetTableID, mock.MatchedBy(func(rowCells [][]entities.CellData) bool {
		return len(rowCells) == 3 &&
			len(rowCells[0]) == 1 && rowCells[0][0].RowID == "" && rowCells[0][0].ColumnID == childColumnID &&
			len(rowCells[1]) == 1 && rowCells[1][0].RowID == "" && rowCells[1][0].ColumnID == childColumnID &&
			len(rowCells[2]) == 1 && rowCells[2][0].RowID == "" && rowCells[2][0].ColumnID == childColumnID
	}), userID).
		Return([]string{"target-row-1", "target-row-2", "target-row-3"}, 1, nil).Run(func(args mock.Arguments) { reservedCells = args.Get(2).([][]entities.CellData) }).Once()
	dm.mock.On("GetCellsByRow", mock.Anything, mock.AnythingOfType("string"), mock.Anything).
		Return(map[string]*entities.CellData{}, nil).Maybe()

	err := ex.expandProcessorMultiOutputFromExtractions(
		context.Background(),
		msg,
		buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
			"full_name": {childColumnID, targetTableID},
		})),
		sourceRowID,
		extractions,
		3, nil,
	)

	require.NoError(t, err)
	assertExpansionCellCaps(t, reservedCells[0], 64)
	dm.mock.AssertCalled(t, "ReserveExpansionRowsWithCells", mock.Anything, targetTableID, mock.Anything, userID)
	dm.mock.AssertNumberOfCalls(t, "GetCellsByRow", 3)
}

func TestHandleProcessorMultiOutput_NilResult(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg("tbl", "job", "usr"),
		buildProcessorColumn(`{}`),
		"row-1", nil,
	)
	dm.mock.AssertExpectations(t) // no calls expected
}

func TestHandleProcessorMultiOutput_NilMetadata(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg("tbl", "job", "usr"),
		buildProcessorColumn(`{}`),
		"row-1",
		&utils.ExecutionResult{Value: "x", Metadata: nil},
	)
	dm.mock.AssertExpectations(t)
}

func TestHandleProcessorMultiOutput_EmptyRawResponse(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg("tbl", "job", "usr"),
		buildProcessorColumn(`{}`),
		"row-1",
		&utils.ExecutionResult{Metadata: map[string]interface{}{"raw_response": ""}},
	)
	dm.mock.AssertExpectations(t)
}

func TestHandleProcessorMultiOutput_InvalidJSONResponse(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg("tbl", "job", "usr"),
		buildProcessorColumn(`{}`),
		"row-1",
		buildMultiOutputResult(`not-json`),
	)
	dm.mock.AssertExpectations(t)
}

func TestHandleProcessorMultiOutput_NoOutputMapping_ZeroCount(t *testing.T) {
	// preExtractChildColumnsForProcessor returns (nil, 0, nil) when no output_mapping.
	// apiResultCount == 0 → early return before any DB call.
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	col := buildProcessorColumn(`{}`) // no output_mapping
	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg("tbl", "job", "usr"),
		col, "row-1",
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
}

func TestHandleProcessorMultiOutput_SchemaError_ZeroCount(t *testing.T) {
	// preExtractChildColumnsForProcessor errors when OutputParameterSchema is missing.
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	childCol := uuid.New().String()
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": childCol}))
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: ""}, nil,
	).Once()
	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg("tbl", "job", "usr"),
		col, "row-1",
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
}

// ─────── handleProcessorMultiOutput — cross-table-only path ──────────────────

// TestHandleProcessorMultiOutput_CrossTableOnly_ThreeItems_NoExistingRows: target table starts
// empty → all 3 results become new rows via BulkCreateTableRowsWithCells.
func TestHandleProcessorMultiOutput_CrossTableOnly_ThreeItems(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	targetTableID := uuid.New().String()
	jobID, userID, rowID := uuid.New().String(), uuid.New().String(), uuid.New().String()
	colA, colB := uuid.New().String(), uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
		"username":  {colB, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{
		{"full_name", "$[*].name"}, {"username", "$[*].username"},
	})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	// Target table has no empty rows → all 3 results go into new rows.
	dm.useFakeBlankRows(nil)
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{MaxCellPayloadBytes: 4})

	_, _ = ex.handleProcessorMultiOutput(context.Background(), buildWorkflowMsg(tableInstanceID, jobID, userID), col, rowID, buildMultiOutputResult(rawAPIResponse3Items))
	dm.mock.AssertExpectations(t)
	require.Len(t, dm.reserveCalls, 1, "one reservation for the whole result set")
	require.Len(t, dm.reserveCalls[0], 3)
	for _, cells := range dm.reserveCalls[0] {
		assert.Len(t, cells, 2)
		assertExpansionCellCaps(t, cells, 4)
		for _, c := range cells {
			assert.Empty(t, c.RowID, "RowID is assigned under the table lock")
			assert.Contains(t, []string{colA, colB}, c.ColumnID)
		}
	}
}

// TestHandleProcessorMultiOutput_CrossTableOnly_FillExistingRows: target table has 2 pre-existing
// empty rows. 3 API results → fill 2 empty rows (BulkUpsertCells) + create 1 new row.
// This is the core fix for Bug 1 (blank rows at top of output table).
func TestHandleProcessorMultiOutput_CrossTableOnly_FillExistingRows(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	targetTableID := uuid.New().String()
	// Two pre-existing empty rows in the target table.
	existingRow0 := uuid.New().String()
	existingRow1 := uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	// Target table has 2 existing empty rows.
	dm.useFakeBlankRows([]string{existingRow0, existingRow1})

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
	require.Len(t, dm.reserveCalls, 1)
	assert.Len(t, dm.reserveCalls[0], 3, "3 results requested in one call: 2 reuse blank rows, 1 overflow")
	assert.Empty(t, dm.blankRows, "both blank rows were reused")
}

// TestHandleProcessorMultiOutput_CrossTableOnly_AllFitInExistingRows: 3 API results, 5 empty rows
// in target → all 3 filled via BulkUpsertCells, no new rows created.
func TestHandleProcessorMultiOutput_CrossTableOnly_AllFitInExistingRows(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	targetTableID := uuid.New().String()
	existingRows := []string{uuid.New().String(), uuid.New().String(), uuid.New().String(),
		uuid.New().String(), uuid.New().String()}
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.useFakeBlankRows(existingRows)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
	require.Len(t, dm.reserveCalls, 1)
	assert.Len(t, dm.reserveCalls[0], 3, "only as many rows as results are requested")
	assert.Len(t, dm.blankRows, 2, "the two extra blank rows stay untouched")
}

// TestHandleProcessorMultiOutput_CrossTableOnly_DuplicateColumn replicates the user's config
// where full_name and public_identifier both map to the SAME target column.
// After deduplication each target row must have exactly 1 cell, not 2.
func TestHandleProcessorMultiOutput_CrossTableOnly_DuplicateColumn(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	targetTableID := uuid.New().String()
	sameCol := uuid.New().String() // both params → this column

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name":         {sameCol, targetTableID},
		"public_identifier": {sameCol, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{
		{"full_name", "$[*].name"}, {"public_identifier", "$[*].username"},
	})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
	require.Len(t, dm.reserveCalls, 1)
	for _, cells := range dm.reserveCalls[0] {
		assert.Len(t, cells, 1, "duplicate target columns collapse to one cell per row")
	}
}

// TestHandleProcessorMultiOutput_CrossTableOnly_SingleItem: 1 result, empty target table → 1 new row.
func TestHandleProcessorMultiOutput_CrossTableOnly_SingleItem(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	targetTableID := uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(`[{"name":"Alice"}]`),
	)
	dm.mock.AssertExpectations(t)
	require.Len(t, dm.reserveCalls, 1)
	assert.Len(t, dm.reserveCalls[0], 1)
}

// TestHandleProcessorMultiOutput_CrossTableOnly_MaxExpansionLimit: API returns more rows
// than MaxRowExpansionLimit — result should be truncated.
func TestHandleProcessorMultiOutput_CrossTableOnly_MaxExpansionLimit(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	ex.config.MaxRowExpansionLimit = 2 // cap at 2

	targetTableID := uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
	require.Len(t, dm.reserveCalls, 1)
	assert.Len(t, dm.reserveCalls[0], 2, "truncated to MaxRowExpansionLimit")
}

// TestHandleProcessorMultiOutput_CrossTableOnly_DBError: BulkCreateTableRowsWithCells fails.
// The function should log and continue gracefully without panicking.
func TestHandleProcessorMultiOutput_CrossTableOnly_DBError(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	targetTableID := uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()
	dm.mock.On("ReserveExpansionRowsWithCells", mock.Anything, targetTableID, mock.Anything, mock.Anything).
		Return(nil, 0, errors.New("db write failure")).Once()

	// Must not panic
	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
}

// TestHandleProcessorMultiOutput_CrossTableOnly_AllNilValues: if every extracted value
// at a result index is nil after transforms, no cell is emitted for that row.
func TestHandleProcessorMultiOutput_CrossTableOnly_AllNilValues(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	targetTableID := uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{
		// Path that extracts a field not present in the response → all nil
		{"full_name", "$[*].nonexistent_field"},
	})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
	require.Len(t, dm.reserveCalls, 1)
	assert.Len(t, dm.reserveCalls[0], 3)
	for _, cells := range dm.reserveCalls[0] {
		assert.Empty(t, cells)
	}
}

// ─────── handleProcessorMultiOutput — same-table path ────────────────────────

// TestHandleProcessorMultiOutput_SameTable_ThreeItems: 3 API results, same-table mapping.
// Current row (index 0) gets BulkUpsertCells; 2 new source rows created via BulkCreateTableRowsWithCells.
func TestHandleProcessorMultiOutput_SameTable_ThreeItems(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	jobID, userID, rowID := uuid.New().String(), uuid.New().String(), uuid.New().String()
	colA, colB := uuid.New().String(), uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{
		"full_name": colA, "username": colB,
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{
		{"full_name", "$[*].name"}, {"username", "$[*].username"},
	})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	// Index 0: BulkUpsertCells for current row's 2 child cells
	dm.mock.On("BulkUpsertCells", mock.Anything,
		mock.MatchedBy(func(cells []entities.CellData) bool {
			if len(cells) != 2 {
				return false
			}
			for _, c := range cells {
				if c.RowID != rowID {
					return false
				}
			}
			return true
		}),
	).Return(nil).Once()

	// Indices 1..2: 2 source rows + 6 cells (2 parent + 4 child, all same-table)
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything,
		mock.MatchedBy(func(rows []entities.TableRow) bool {
			return len(rows) == 2 && rows[0].TableInstanceID == tableInstanceID
		}),
		mock.MatchedBy(func(cells []entities.CellData) bool {
			return len(cells) == 6
		}),
	).Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(context.Background(), buildWorkflowMsg(tableInstanceID, jobID, userID), col, rowID, buildMultiOutputResult(rawAPIResponse3Items))
	dm.mock.AssertExpectations(t)
}

// TestHandleProcessorMultiOutput_SameTable_SingleItem: only 1 result → BulkUpsertCells
// for current row but NO new source rows (apiResultCount <= 1).
func TestHandleProcessorMultiOutput_SameTable_SingleItem(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	rowID, colA := uuid.New().String(), uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": colA}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	// Only BulkUpsertCells for index 0, no BulkCreateTableRowsWithCells
	dm.mock.On("BulkUpsertCells", mock.Anything,
		mock.MatchedBy(func(cells []entities.CellData) bool {
			return len(cells) == 1 && cells[0].RowID == rowID && cells[0].ColumnID == colA
		}),
	).Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(tableInstanceID, uuid.New().String(), uuid.New().String()),
		col, rowID,
		buildMultiOutputResult(`[{"name":"Alice"}]`),
	)
	dm.mock.AssertExpectations(t)
}

// TestHandleProcessorMultiOutput_SameTable_MaxExpansionLimit: API returns 5 results but
// MaxRowExpansionLimit is 2 → only 2 new source rows created (+ 1 for current row = 3 total).
func TestHandleProcessorMultiOutput_SameTable_MaxExpansionLimit(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	ex.config.MaxRowExpansionLimit = 2

	tableInstanceID := uuid.New().String()
	rowID, colA := uuid.New().String(), uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": colA}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	fiveItemResponse := `[{"name":"A"},{"name":"B"},{"name":"C"},{"name":"D"},{"name":"E"}]`

	// Index 0 child cells
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Once()

	// Only 2 new rows (limit), not 4
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything,
		mock.MatchedBy(func(rows []entities.TableRow) bool { return len(rows) == 2 }),
		mock.Anything,
	).Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(tableInstanceID, uuid.New().String(), uuid.New().String()),
		col, rowID,
		buildMultiOutputResult(fiveItemResponse),
	)
	dm.mock.AssertExpectations(t)
}

// TestHandleProcessorMultiOutput_SameTable_DBError: BulkCreateTableRowsWithCells fails.
func TestHandleProcessorMultiOutput_SameTable_DBError(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	rowID, colA := uuid.New().String(), uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": colA}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Once()
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).
		Return(errors.New("insert failed")).Once()

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(tableInstanceID, uuid.New().String(), uuid.New().String()),
		col, rowID,
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
}

// TestHandleProcessorMultiOutput_SameTable_BulkUpsertCellsError: BulkUpsertCells for index 0
// fails — execution continues (new source rows are still created).
func TestHandleProcessorMultiOutput_SameTable_BulkUpsertCellsError(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	rowID, colA := uuid.New().String(), uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": colA}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	// Index 0 upsert fails — but execution continues to create new rows
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(errors.New("upsert error")).Once()
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything,
		mock.MatchedBy(func(rows []entities.TableRow) bool { return len(rows) == 2 }),
		mock.Anything,
	).Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(tableInstanceID, uuid.New().String(), uuid.New().String()),
		col, rowID,
		buildMultiOutputResult(rawAPIResponse3Items),
	)
	dm.mock.AssertExpectations(t)
}

// ─────── handleProcessorMultiOutput — mixed (same + cross table) path ─────────

// TestHandleProcessorMultiOutput_Mixed: one param → same-table, one param → cross-table.
// crossTableOnlyTarget returns "" (mixed) → same-table path is taken.
// Same-table cells go to BulkCreateTableRowsWithCells; cross-table cells go to BulkUpsertCells.
func TestHandleProcessorMultiOutput_Mixed_TwoItems(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	targetTableID := uuid.New().String()
	jobID, userID, rowID := uuid.New().String(), uuid.New().String(), uuid.New().String()
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{MaxCellPayloadBytes: 4})
	sameColA := uuid.New().String()  // same-table output
	crossColB := uuid.New().String() // cross-table output

	col := &entities.TableColumn{
		ID:         uuid.New().String(),
		ColumnType: "processor",
		ActionID:   func() *string { s := "action-mixed"; return &s }(),
	}
	// Manually construct mixed output_mapping JSON
	configJSON, _ := json.Marshal(map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"full_name": sameColA, // plain string → same-table
			"username": map[string]interface{}{ // object → cross-table
				"columnId":        crossColB,
				"tableInstanceId": targetTableID,
			},
		},
	})
	configStr := string(configJSON)
	col.ProcessorConfig = &configStr

	schema := outputParamSchemaJSON([]struct{ name, path string }{
		{"full_name", "$[*].name"}, {"username", "$[*].username"},
	})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, "action-mixed").Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	// Index 0: buildChildCellsForRow is called with rowID (exists in DB)
	// – full_name: same-table, no DB call needed
	// – username: cross-table → GetRowIndexByID then GetOrCreateRowIDByIndex
	crossRow0 := uuid.New().String()
	dm.mock.On("GetRowIndexByID", mock.Anything, tableInstanceID, rowID).Return(0, nil).Once()
	dm.mock.On("GetOrCreateRowIDByIndex", mock.Anything, targetTableID, 0, userID).Return(crossRow0, nil).Once()

	// Index 0: BulkUpsertCells with 2 cells: {rowID, sameColA} and {crossRow0, crossColB}
	dm.mock.On("BulkUpsertCells", mock.Anything,
		mock.MatchedBy(func(cells []entities.CellData) bool { return len(cells) == 2 }),
	).Run(func(args mock.Arguments) { assertExpansionCellCaps(t, args.Get(1).([]entities.CellData), 4) }).Return(nil).Once()

	// Index 1 (new source row): GetRowIndexByID fails (new row) → fallback to resultIndex=1
	crossRow1 := uuid.New().String()
	dm.mock.On("GetRowIndexByID", mock.Anything, tableInstanceID, mock.AnythingOfType("string")).
		Return(0, errors.New("not found")).Once()
	dm.mock.On("GetOrCreateRowIDByIndex", mock.Anything, targetTableID, 1, userID).Return(crossRow1, nil).Once()

	// BulkCreateTableRowsWithCells: 1 new source row + same-table cells (parent + full_name child)
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything,
		mock.MatchedBy(func(rows []entities.TableRow) bool {
			return len(rows) == 1 && rows[0].TableInstanceID == tableInstanceID
		}),
		mock.MatchedBy(func(cells []entities.CellData) bool {
			// 1 parent cell (col.ID) + 1 same-table child (sameColA) = 2
			return len(cells) == 2
		}),
	).Run(func(args mock.Arguments) { assertExpansionCellCaps(t, args.Get(2).([]entities.CellData), 4) }).Return(nil).Once()

	// BulkUpsertCells for 1 cross-table cell from the new row
	dm.mock.On("BulkUpsertCells", mock.Anything,
		mock.MatchedBy(func(cells []entities.CellData) bool {
			return len(cells) == 1 && cells[0].RowID == crossRow1 && cells[0].ColumnID == crossColB
		}),
	).Run(func(args mock.Arguments) { assertExpansionCellCaps(t, args.Get(1).([]entities.CellData), 4) }).Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(tableInstanceID, jobID, userID),
		col, rowID,
		&utils.ExecutionResult{Value: map[string]any{"result": "sample"}, Metadata: map[string]any{"raw_response": `[{"name":"Alice","username":"alice123"},{"name":"Bob","username":"bob456"}]`}},
	)
	dm.mock.AssertExpectations(t)
}

// ─────────── preExtractChildColumnsForProcessor ───────────────────────────────

func TestPreExtractChildColumnsForProcessor_SameTable(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	colA := uuid.New().String()
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": colA}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()
	exts, count, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col,
		[]interface{}{map[string]interface{}{"name": "Alice"}, map[string]interface{}{"name": "Bob"}},
	)
	assert.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.Len(t, exts, 1)
	assert.Equal(t, colA, exts[0].childColID)
	assert.Empty(t, exts[0].targetTableID)
	assert.Equal(t, []interface{}{"Alice", "Bob"}, exts[0].values)
}

func TestPreExtractChildColumnsForProcessor_CrossTable(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	colA, tblID := uuid.New().String(), uuid.New().String()
	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, tblID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()
	exts, count, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col,
		[]interface{}{map[string]interface{}{"name": "Alice"}, map[string]interface{}{"name": "Bob"}},
	)
	assert.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.Len(t, exts, 1)
	assert.Equal(t, colA, exts[0].childColID)
	assert.Equal(t, tblID, exts[0].targetTableID)
}

func TestPreExtractChildColumnsForProcessor_NoOutputMapping(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	exts, count, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), buildProcessorColumn(`{}`), nil)
	assert.NoError(t, err)
	assert.Zero(t, count)
	assert.Empty(t, exts)
}

func TestPreExtractChildColumnsForProcessor_NoSchema(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": "col-a"}))
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: ""}, nil,
	).Once()
	_, _, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no output parameter schema")
}

func TestPreExtractChildColumnsForProcessor_RegistryDBError(t *testing.T) {
	// GetActionRegistryFromDB fails → actionRegistry is nil → empty outputParamSchema → error
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": "col-a"}))
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		(*entities.ActionRegistry)(nil), errors.New("timeout"),
	).Once()
	_, _, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no output parameter schema")
}

func TestPreExtractChildColumnsForProcessor_SkipsParamWithNoOutputPath(t *testing.T) {
	// Schema param has empty outputPath → skipped → only the other param contributes.
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	colA, colB := uuid.New().String(), uuid.New().String()
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{
		"good_param": colA,
		"bad_param":  colB,
	}))
	schemaItems := []map[string]interface{}{
		{"name": "good_param", "outputPath": "$[*].name"},
		{"name": "bad_param", "outputPath": ""}, // no path → skip
	}
	schemaBytes, _ := json.Marshal(schemaItems)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: string(schemaBytes)}, nil,
	).Once()
	exts, count, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col,
		[]interface{}{map[string]interface{}{"name": "Alice"}},
	)
	assert.NoError(t, err)
	assert.Equal(t, 1, count)
	assert.Len(t, exts, 1)
	assert.Equal(t, colA, exts[0].childColID)
}

func TestPreExtractChildColumnsForProcessor_SkipsParamNotInOutputMapping(t *testing.T) {
	// Schema has "extra_param" but it's not in output_mapping → skipped.
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	colA := uuid.New().String()
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{
		"full_name": colA, // only this one in mapping
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{
		{"full_name", "$[*].name"},
		{"extra_param", "$[*].extra"}, // not in output_mapping → skipped
	})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()
	exts, _, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col,
		[]interface{}{map[string]interface{}{"name": "Alice", "extra": "x"}},
	)
	assert.NoError(t, err)
	assert.Len(t, exts, 1)
	assert.Equal(t, colA, exts[0].childColID)
}

func TestPreExtractChildColumnsForProcessor_ArrayParam_CountAsOne(t *testing.T) {
	// Array-typed params count as 1 towards maxLen regardless of how many items are extracted.
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	colA := uuid.New().String()
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"tags": colA}))
	schemaItems := []map[string]interface{}{
		{"name": "tags", "outputPath": "$[*].tag", "type": "array"},
	}
	schemaBytes, _ := json.Marshal(schemaItems)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: string(schemaBytes)}, nil,
	).Once()

	// Response has 3 tag items; array param → maxLen = 1 (all stored as one cell)
	apiResp := []interface{}{
		map[string]interface{}{"tag": "go"},
		map[string]interface{}{"tag": "python"},
		map[string]interface{}{"tag": "rust"},
	}
	exts, count, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col, apiResp)
	assert.NoError(t, err)
	assert.Equal(t, 1, count) // array param caps at 1
	assert.Len(t, exts, 1)
	assert.Equal(t, colA, exts[0].childColID)
}

func TestPreExtractChildColumnsForProcessor_MaxLenFromLongestParam(t *testing.T) {
	// Two params; one extracts 2 values, another extracts 5. maxLen = 5.
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	colA, colB := uuid.New().String(), uuid.New().String()
	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{
		"param_short": colA,
		"param_long":  colB,
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{
		{"param_short", "$[*].a"},
		{"param_long", "$[*].b"},
	})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	apiResp := make([]interface{}, 5)
	for i := range apiResp {
		m := map[string]interface{}{"b": i}
		if i < 2 {
			m["a"] = i
		}
		apiResp[i] = m
	}

	_, count, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col, apiResp)
	assert.NoError(t, err)
	assert.Equal(t, 5, count) // driven by the longer extraction
}

// ─────────────────── credit deduction ────────────────────────────────────────

// TestHandleProcessorMultiOutput_CreditDeduction_PerRecord verifies that when
// PricingConfig has credits.per_record set, SendCreditMessage is called via
// XAdd with delta = per_record_milicredits × apiResultCount.
//
// Setup: 3-item API response, per_record = 1.0 credit = 1000 milicredits
// Expected: XAdd called once with delta = 3000
func TestHandleProcessorMultiOutput_CreditDeduction_PerRecord(t *testing.T) {
	dm := new(MockDataManager)
	redisClient := new(MockRedisClient)

	// Build executor with redis client injected
	cfg := &entities.Config{MaxRowExpansionLimit: 1000}
	logger := clients.NewLogger(cfg)
	ex := &WorkflowExecutor{
		dataManager:     dm,
		logger:          logger,
		config:          cfg,
		lruCacheManager: lru.NewCacheManager(logger, cfg),
		redisClient:     redisClient,
	}

	targetTableID := uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))

	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	pricingConfig := `{"credits":{"per_record":1.0}}`

	// The registry loaded during preExtractChildColumnsForProcessor is reused for pricing.
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{
			OutputParameterSchema: schema,
			PricingConfig:         pricingConfig,
		}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)

	dm.mock.AssertExpectations(t)
	redisClient.mock.AssertExpectations(t)
}

func TestHandleProcessorMultiOutput_CreditDeduction_PerRecordCappedByMaxCount(t *testing.T) {
	dm := new(MockDataManager)
	redisClient := new(MockRedisClient)

	cfg := &entities.Config{MaxRowExpansionLimit: 1000}
	logger := clients.NewLogger(cfg)
	ex := &WorkflowExecutor{
		dataManager:     dm,
		logger:          logger,
		config:          cfg,
		lruCacheManager: lru.NewCacheManager(logger, cfg),
		redisClient:     redisClient,
	}

	targetTableID := uuid.New().String()
	colA := uuid.New().String()
	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))

	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	actionConfig := `{"pagination":{"max_count":2}}`
	pricingConfig := `{"credits":{"per_record":1.0}}`
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{
			OutputParameterSchema: schema,
			PricingConfig:         pricingConfig,
			ActionConfig:          &actionConfig,
		}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)

	dm.mock.AssertExpectations(t)
	redisClient.mock.AssertExpectations(t)
}

func TestHandleProcessorMultiOutput_CreditDeduction_PerRecordCappedByDoubleEncodedMaxCount(t *testing.T) {
	dm := new(MockDataManager)
	redisClient := new(MockRedisClient)

	cfg := &entities.Config{MaxRowExpansionLimit: 1000}
	logger := clients.NewLogger(cfg)
	ex := &WorkflowExecutor{
		dataManager:     dm,
		logger:          logger,
		config:          cfg,
		lruCacheManager: lru.NewCacheManager(logger, cfg),
		redisClient:     redisClient,
	}

	targetTableID := uuid.New().String()
	colA := uuid.New().String()
	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))

	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	encodedActionConfigBytes, err := json.Marshal(`{"pagination":{"max_count":2}}`)
	assert.NoError(t, err)
	actionConfig := string(encodedActionConfigBytes)
	pricingConfig := `{"credits":{"per_record":1.0}}`
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{
			OutputParameterSchema: schema,
			PricingConfig:         pricingConfig,
			ActionConfig:          &actionConfig,
		}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)

	dm.mock.AssertExpectations(t)
	redisClient.mock.AssertExpectations(t)
}

func TestHandleProcessorMultiOutput_CreditDeduction_PerRecordTakesPrecedenceOverBasic(t *testing.T) {
	dm := new(MockDataManager)
	redisClient := new(MockRedisClient)

	cfg := &entities.Config{MaxRowExpansionLimit: 1000}
	logger := clients.NewLogger(cfg)
	ex := &WorkflowExecutor{
		dataManager:     dm,
		logger:          logger,
		config:          cfg,
		lruCacheManager: lru.NewCacheManager(logger, cfg),
		redisClient:     redisClient,
	}

	targetTableID := uuid.New().String()
	colA := uuid.New().String()
	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))

	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	actionConfig := `{"pagination":{"max_count":2}}`
	pricingConfig := `{"credits":{"basic":1.0,"per_record":1.0}}`
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{
			OutputParameterSchema: schema,
			PricingConfig:         pricingConfig,
			ActionConfig:          &actionConfig,
		}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()),
		col, uuid.New().String(),
		buildMultiOutputResult(rawAPIResponse3Items),
	)

	dm.mock.AssertExpectations(t)
	redisClient.mock.AssertExpectations(t)
}

// ─────── SSE event-type correctness (row_updated vs row_added) ───────────────

func TestExecuteProcessorMultiOutputPaginated_UserMappedLimitShrinksMaxCount(t *testing.T) {
	dm := new(MockDataManager)

	actionID := "action-processor-pagination-limit"
	targetTableID := uuid.New().String()
	limitColumnID := uuid.New().String()
	childColumnID := uuid.New().String()
	rowID := uuid.New().String()

	processorConfigBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"limit": limitColumnID,
		},
		"output_mapping": map[string]interface{}{
			"full_name": map[string]interface{}{
				"columnId":        childColumnID,
				"tableInstanceId": targetTableID,
			},
		},
	})
	assert.NoError(t, err)
	processorConfig := string(processorConfigBytes)
	col := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &processorConfig,
	}

	outputSchema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	actionConfig := `{"pagination":{"type":"cursor","max_count":10,"page_size":5}}`
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputSchema,
	}

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil).Twice()
	dm.mock.On("GetCell", mock.Anything, rowID, limitColumnID).Return(
		&entities.CellData{RowID: rowID, ColumnID: limitColumnID, Value: 2},
		nil,
	).Once()
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(
		map[string]*entities.CellData{
			limitColumnID: {RowID: rowID, ColumnID: limitColumnID, Value: 2},
		},
		nil,
	).Once()
	dm.mock.On("ReserveExpansionRowsWithCells", mock.Anything, targetTableID,
		mock.MatchedBy(func(rowCells [][]entities.CellData) bool { return len(rowCells) == 2 }),
		mock.Anything,
	).Return([]string{uuid.New().String(), uuid.New().String()}, 0, nil).Once()

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{
				Value:  "page-1",
				Status: entities.CellStatusCompleted,
				Metadata: map[string]any{
					"raw_response": rawAPIResponse3Items,
					"next_cursor":  "cursor-2",
				},
			},
		},
		errors: []error{nil},
	}

	ex := createTestExecutor(dm)
	ex.config.DefaultPaginationMaxRows = 100
	ex.config.DefaultPaginationPageSize = 25
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}
	ex.metricsClient = newTestMetricsClient()
	tracingClient, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
	assert.NoError(t, err)
	ex.tracingClient = tracingClient

	workflowMsg := buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String())
	ex.lruCacheManager.SetJobCache(workflowMsg.EventPayload.JobId, &entities.JobCache{
		CreditsPerAction: map[string]int64{},
	})

	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), workflowMsg, col, rowID, 0, nil)
	assert.NoError(t, err)
	if assert.NotNil(t, result) {
		assert.Equal(t, entities.CellStatusCompleted, result.Status)
		assert.Equal(t, 2, result.Metadata["results_count"])
		assert.Equal(t, 1, result.Metadata["pages_fetched"])
	}

	assert.Equal(t, 1, mockEng.calls, "resolved user limit should stop pagination after the first page")
	if assert.Len(t, mockEng.requests, 1) {
		assert.Equal(t, 2, mockEng.requests[0].PageSize, "request page size should be clamped by resolved user limit")
		assert.Equal(t, "", mockEng.requests[0].CurrentCursor)
	}

	dm.mock.AssertExpectations(t)
}

// Page pagination must not shrink the page to the user limit.
func TestExecuteProcessorMultiOutputPaginated_PageTypeKeepsFixedPageSize(t *testing.T) {
	dm := new(MockDataManager)

	actionID := "action-processor-pagination-limit"
	targetTableID := uuid.New().String()
	limitColumnID := uuid.New().String()
	childColumnID := uuid.New().String()
	rowID := uuid.New().String()

	processorConfigBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"limit": limitColumnID,
		},
		"output_mapping": map[string]interface{}{
			"full_name": map[string]interface{}{
				"columnId":        childColumnID,
				"tableInstanceId": targetTableID,
			},
		},
	})
	assert.NoError(t, err)
	processorConfig := string(processorConfigBytes)
	col := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &processorConfig,
	}

	outputSchema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	actionConfig := `{"pagination":{"type":"page","max_count":10,"page_size":5}}`
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputSchema,
	}

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil).Twice()
	dm.mock.On("GetCell", mock.Anything, rowID, limitColumnID).Return(
		&entities.CellData{RowID: rowID, ColumnID: limitColumnID, Value: 2},
		nil,
	).Once()
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(
		map[string]*entities.CellData{
			limitColumnID: {RowID: rowID, ColumnID: limitColumnID, Value: 2},
		},
		nil,
	).Once()
	dm.mock.On("ReserveExpansionRowsWithCells", mock.Anything, targetTableID,
		mock.MatchedBy(func(rowCells [][]entities.CellData) bool { return len(rowCells) == 2 }),
		mock.Anything,
	).Return([]string{uuid.New().String(), uuid.New().String()}, 0, nil).Once()

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{
				Value:  "page-1",
				Status: entities.CellStatusCompleted,
				Metadata: map[string]any{
					"raw_response": rawAPIResponse3Items,
					"next_cursor":  "cursor-2",
				},
			},
		},
		errors: []error{nil},
	}

	ex := createTestExecutor(dm)
	ex.config.DefaultPaginationMaxRows = 100
	ex.config.DefaultPaginationPageSize = 25
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}
	ex.metricsClient = newTestMetricsClient()
	tracingClient, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
	assert.NoError(t, err)
	ex.tracingClient = tracingClient

	workflowMsg := buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String())
	ex.lruCacheManager.SetJobCache(workflowMsg.EventPayload.JobId, &entities.JobCache{
		CreditsPerAction: map[string]int64{},
	})

	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), workflowMsg, col, rowID, 0, nil)
	assert.NoError(t, err)
	if assert.NotNil(t, result) {
		assert.Equal(t, entities.CellStatusCompleted, result.Status)
		assert.Equal(t, 2, result.Metadata["results_count"])
		assert.Equal(t, 1, result.Metadata["pages_fetched"])
	}

	assert.Equal(t, 1, mockEng.calls, "resolved user limit should stop pagination after the first page")
	if assert.Len(t, mockEng.requests, 1) {
		// Page numbers count pages of page_size items, and some APIs accept only
		// fixed sizes (LinkedIn post search: 25 or 50). Ask for a full page, trim after.
		assert.Equal(t, 5, mockEng.requests[0].PageSize, "page pagination must keep page_size")
	}

	dm.mock.AssertExpectations(t)
}

func TestExecuteProcessorMultiOutputPaginated_UserMappedLimitValidatesSchema(t *testing.T) {
	dm := new(MockDataManager)

	actionID := "action-processor-pagination-limit-validation"
	limitColumnID := uuid.New().String()
	rowID := uuid.New().String()

	processorConfigBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"limit": limitColumnID,
		},
	})
	assert.NoError(t, err)
	processorConfig := string(processorConfigBytes)
	col := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &processorConfig,
	}

	actionConfig := `{"pagination":{"type":"page","max_count":2500,"page_size":50}}`
	registry := &entities.ActionRegistry{
		ID:                   actionID,
		ActionLabels:         `{"isProcessorMultiOutput":true}`,
		ActionConfig:         &actionConfig,
		InputParameterSchema: `[{"name":"limit","type":"number","pattern":"^(?!0+$)\\d+(?:00|50)$","optional":false}]`,
	}

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil).Once()
	dm.mock.On("GetCell", mock.Anything, rowID, limitColumnID).Return(
		&entities.CellData{RowID: rowID, ColumnID: limitColumnID, Value: 75},
		nil,
	).Once()

	mockEng := &paginationMockEngine{}
	ex := createTestExecutor(dm)
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}

	workflowMsg := buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String())
	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), workflowMsg, col, rowID, 0, nil)

	assert.NoError(t, err)
	if assert.NotNil(t, result) {
		assert.Equal(t, entities.CellStatusValidationFailed, result.Status)
		assert.ErrorContains(t, result.Error, "validation_failed")
		assert.ErrorContains(t, result.Error, "limit")
	}
	assert.Equal(t, 0, mockEng.calls, "invalid user limit should fail before processor API execution")

	dm.mock.AssertExpectations(t)
}

// TestHandleProcessorMultiOutput_SameTable_SSEEvents verifies that when same-table
// multi-output creates overflow rows the source row gets a row_updated notification
// (publishRowUpdatedEvent) and the new rows get a row_added notification
// (publishRowAddedEvent). GetCellsByRow is the observable proxy for each publish
// call — the same approach used in datasource_sse_test.go.
func TestHandleProcessorMultiOutput_SameTable_SSEEvents(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	ex.rabbitMQ = minimalRabbitMQ()

	tableInstanceID := uuid.New().String()
	jobID, userID, rowID := uuid.New().String(), uuid.New().String(), uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": colA}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Once()
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything,
		mock.MatchedBy(func(rows []entities.TableRow) bool { return len(rows) == 2 }),
		mock.Anything,
	).Return(nil).Once()

	// Catch-all: GetCellsByRow is called by both publishRowUpdatedEvent (source row)
	// and publishRowAddedEvent (new rows). The nil channel causes PublishToExchange
	// to fail silently — the important thing is that GetCellsByRow was reached.
	dm.mock.On("GetCellsByRow", mock.Anything, mock.AnythingOfType("string"), mock.Anything).
		Return(map[string]*entities.CellData{}, nil).Maybe()

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(tableInstanceID, jobID, userID),
		col, rowID,
		buildMultiOutputResult(rawAPIResponse3Items),
	)

	waitForSSEGoroutines(t)

	// publishRowUpdatedEvent must have fired for the source row.
	dm.mock.AssertCalled(t, "GetCellsByRow", mock.Anything, rowID, mock.Anything)
	// 1 source (row_updated) + 2 new rows (row_added) = 3 GetCellsByRow calls total.
	dm.mock.AssertNumberOfCalls(t, "GetCellsByRow", 3)
}

// TestHandleProcessorMultiOutput_CrossTableOnly_SSEEvents verifies that the
// cross-table-only path emits row_added for the new target rows and row_updated
// for the source row.
func TestHandleProcessorMultiOutput_CrossTableOnly_SSEEvents(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	ex.rabbitMQ = minimalRabbitMQ()

	tableInstanceID := uuid.New().String()
	targetTableID := uuid.New().String()
	jobID, userID, rowID := uuid.New().String(), uuid.New().String(), uuid.New().String()
	colA := uuid.New().String()

	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colA, targetTableID},
	}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()

	dm.useFakeBlankRows(nil)

	dm.mock.On("GetCellsByRow", mock.Anything, mock.AnythingOfType("string"), mock.Anything).
		Return(map[string]*entities.CellData{}, nil).Maybe()

	_, _ = ex.handleProcessorMultiOutput(
		context.Background(),
		buildWorkflowMsg(tableInstanceID, jobID, userID),
		col, rowID,
		buildMultiOutputResult(rawAPIResponse3Items),
	)

	waitForSSEGoroutines(t)

	// Source row: row_updated via publishRowUpdatedEvent.
	dm.mock.AssertCalled(t, "GetCellsByRow", mock.Anything, rowID, mock.Anything)
	// 1 source (row_updated) + 3 new target rows (row_added) = 4 GetCellsByRow calls total.
	dm.mock.AssertNumberOfCalls(t, "GetCellsByRow", 4)
}

// Rows added by a fan-out carry the source row's earlier cells, so later columns have their
// inputs on rows 2..N. Columns after the fan-out are not copied.
func TestHandleProcessorMultiOutput_SameTable_NewRowsCopySourceInputs(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	jobID, userID, rowID := uuid.New().String(), uuid.New().String(), uuid.New().String()
	colA := uuid.New().String()
	inputCol, laterCol := uuid.New().String(), uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{"full_name": colA}))
	col.ColumnOrder = 2
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{Columns: map[string]*entities.TableColumn{
		inputCol: {ID: inputCol, ColumnOrder: 1},
		col.ID:   col,
		colA:     {ID: colA, ColumnOrder: 3},
		laterCol: {ID: laterCol, ColumnOrder: 4},
	}})
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: schema}, nil,
	).Once()
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Once()
	domain := "acme.com"
	later := "stale"
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{
		inputCol: {ID: "c1", RowID: rowID, ColumnID: inputCol, ValueText: &domain, ProcessingStatus: entities.CellStatusCompleted},
		laterCol: {ID: "c2", RowID: rowID, ColumnID: laterCol, ValueText: &later, ProcessingStatus: entities.CellStatusCompleted},
	}, nil).Once()

	var created []entities.CellData
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { created = args.Get(2).([]entities.CellData) }).
		Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(context.Background(), buildWorkflowMsg(tableInstanceID, jobID, userID), col, rowID, buildMultiOutputResult(rawAPIResponse3Items))
	dm.mock.AssertExpectations(t)

	copied := 0
	for _, c := range created {
		require.NotEqual(t, laterCol, c.ColumnID)
		require.NotEqual(t, rowID, c.RowID)
		if c.ColumnID == inputCol {
			copied++
			require.Empty(t, c.ID)
			require.Equal(t, domain, *c.ValueText)
		}
	}
	require.Equal(t, 2, copied)
}

func TestExecuteProcessorMultiOutputPaginated_SameTable_MultipleResults_QA03(t *testing.T) {
	dm := new(MockDataManager)

	actionID := "action-paginated-same-table-multi"
	tableInstanceID := uuid.New().String()
	jobID := uuid.New().String()
	userID := uuid.New().String()
	rowID := uuid.New().String()
	inputCol := uuid.New().String()
	limitCol := uuid.New().String()
	childCol := uuid.New().String()
	labelsCol := uuid.New().String()
	laterCol := uuid.New().String()

	processorConfigBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"limit": limitCol,
		},
		"output_mapping": map[string]interface{}{
			"full_name": childCol,
			"labels":    labelsCol,
		},
	})
	require.NoError(t, err)
	processorConfig := string(processorConfigBytes)
	col := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ColumnOrder:     2,
		ActionID:        &actionID,
		ProcessorConfig: &processorConfig,
	}

	outputSchema := `[{"name":"full_name","outputPath":"$[*].name"},{"name":"labels","outputPath":"$[*].labels","type":"array"}]`
	actionConfig := `{"pagination":{"type":"cursor","max_count":20,"page_size":2}}`
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputSchema,
	}

	domain := strings.Repeat("x", 128)
	oversizedJSON := `{"data":"` + domain + `"}`
	later := "stale"
	// GetActionRegistryFromDB: once at start of executeProcessorMultiOutputPaginated + once per page in preExtractChildColumnsForProcessor
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil).Times(3)
	dm.mock.On("GetCell", mock.Anything, rowID, limitCol).Return(
		&entities.CellData{RowID: rowID, ColumnID: limitCol, Value: 3},
		nil,
	).Once()
	// Called during executeColumn (page 1; page 2 uses cache) and fanOutSourceCells
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(
		map[string]*entities.CellData{
			inputCol: {ID: "c-input", RowID: rowID, ColumnID: inputCol, ValueText: &domain, RowResponse: &oversizedJSON, ProcessingStatus: entities.CellStatusCompleted},
			limitCol: {ID: "c-limit", RowID: rowID, ColumnID: limitCol, Value: 3, ProcessingStatus: entities.CellStatusCompleted},
			laterCol: {ID: "c-later", RowID: rowID, ColumnID: laterCol, ValueText: &later, ProcessingStatus: entities.CellStatusCompleted},
		},
		nil,
	).Twice()

	// Row 0 child cell upserted with "Alice"
	dm.mock.On("BulkUpsertCells", mock.Anything,
		mock.MatchedBy(func(cells []entities.CellData) bool {
			return len(cells) == 2 &&
				cells[1].RowID == rowID &&
				cells[1].ColumnID == labelsCol &&
				cells[1].ValueJson != nil &&
				*cells[1].ValueJson == "[]" &&
				cells[0].RowID == rowID &&
				cells[0].ColumnID == childCol &&
				cells[0].ValueText != nil &&
				*cells[0].ValueText == "Alice"
		}),
	).Return(nil).Once()

	var createdRows []entities.TableRow
	var createdCells []entities.CellData
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			createdRows = args.Get(1).([]entities.TableRow)
			createdCells = args.Get(2).([]entities.CellData)
		}).
		Return(nil).Once()

	page1Val := []interface{}{
		map[string]interface{}{"name": "Alice", "labels": []interface{}{}},
		map[string]interface{}{"name": "Bob", "labels": []interface{}{"cold", "churned"}},
	}
	page2Val := []interface{}{map[string]interface{}{"name": "Charlie", "labels": []interface{}{"vip"}}}
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{
				Value:  page1Val,
				Status: entities.CellStatusCompleted,
				Metadata: map[string]any{
					"raw_response": `[{"name":"Alice","labels":[]},{"name":"Bob","labels":["cold","churned"]}]`,
					"next_cursor":  "cursor-2",
				},
			},
			{
				Value:  page2Val,
				Status: entities.CellStatusCompleted,
				Metadata: map[string]any{
					"raw_response": `[{"name":"Charlie","labels":["vip"]}]`,
					"next_cursor":  "",
				},
			},
		},
		errors: []error{nil, nil},
	}

	ex := createTestExecutor(dm)
	ex.config.DefaultPaginationMaxRows = 100
	ex.config.DefaultPaginationPageSize = 25
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}
	ex.metricsClient = newTestMetricsClient()
	tracingClient, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
	require.NoError(t, err)
	ex.tracingClient = tracingClient

	workflowMsg := buildWorkflowMsg(tableInstanceID, jobID, userID)
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			inputCol: {ID: inputCol, ColumnOrder: 1},
			col.ID:   col,
			childCol: {ID: childCol, ColumnOrder: 3},
			laterCol: {ID: laterCol, ColumnOrder: 4},
		},
		CreditsPerAction:    map[string]int64{},
		MaxCellPayloadBytes: 64,
	})

	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), workflowMsg, col, rowID, 0, nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, 2, result.Metadata["pages_fetched"])
	assert.Equal(t, 3, result.Metadata["results_count"])
	assert.Equal(t, 2, mockEng.calls)

	// 2 new rows created (indices 1..2 -> Bob, Charlie)
	require.Len(t, createdRows, 2)
	for _, r := range createdRows {
		assert.Equal(t, tableInstanceID, r.TableInstanceID)
	}

	// Expanded rows keep the completed parent marker and store per-item output cells.
	copiedInputs := 0
	parentCells := 0
	childValues := make([]string, 0, 2)
	labels := make([]string, 0, 2)
	assert.Equal(t, append(page1Val, page2Val...), result.Value)
	assertExpansionCellCaps(t, createdCells, 64)
	for _, c := range createdCells {
		require.NotEqual(t, laterCol, c.ColumnID)
		require.NotEqual(t, rowID, c.RowID)
		switch c.ColumnID {
		case inputCol:
			copiedInputs++
			require.Empty(t, c.ID)
			require.NotNil(t, c.ValueText)
			assert.Equal(t, strings.Repeat("x", 50)+"...[truncated]", *c.ValueText)
			require.NotNil(t, c.RowResponse)
			assert.True(t, json.Valid([]byte(*c.RowResponse)))
		case col.ID:
			parentCells++
			assert.Equal(t, entities.CellStatusCompleted, c.ProcessingStatus)
			assert.Nil(t, c.ValueJson)
			assert.Nil(t, c.RowResponse)
			assert.Nil(t, c.Value)
		case childCol:
			require.NotNil(t, c.ValueText)
			childValues = append(childValues, *c.ValueText)
		case labelsCol:
			require.NotNil(t, c.ValueJson)
			labels = append(labels, *c.ValueJson)
		}
	}
	assert.Equal(t, 2, copiedInputs)
	assert.Equal(t, 2, parentCells)
	assert.Equal(t, []string{"Bob", "Charlie"}, childValues)
	assert.Equal(t, []string{`["cold","churned"]`, `["vip"]`}, labels)

	dm.mock.AssertExpectations(t)
}

func TestExecuteProcessorMultiOutputPaginated_SameTable_SingleResult(t *testing.T) {
	dm := new(MockDataManager)

	actionID := "action-paginated-same-table-single"
	tableInstanceID := uuid.New().String()
	jobID := uuid.New().String()
	userID := uuid.New().String()
	rowID := uuid.New().String()
	childCol := uuid.New().String()

	processorConfig := buildSameTableProcessorConfig(map[string]string{"full_name": childCol})
	col := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &processorConfig,
	}

	outputSchema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	actionConfig := `{"pagination":{"type":"cursor","max_count":100,"page_size":10}}`
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputSchema,
	}

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil).Twice()
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{}, nil).Once()
	dm.mock.On("BulkUpsertCells", mock.Anything,
		mock.MatchedBy(func(cells []entities.CellData) bool {
			return len(cells) == 1 &&
				cells[0].RowID == rowID &&
				cells[0].ColumnID == childCol &&
				cells[0].ValueText != nil &&
				*cells[0].ValueText == "Alice"
		}),
	).Return(nil).Once()
	// BulkCreateTableRowsWithCells must NOT be called for a single result.

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{
				Value:  []interface{}{map[string]interface{}{"name": "Alice"}},
				Status: entities.CellStatusCompleted,
				Metadata: map[string]any{
					"raw_response": `[{"name":"Alice"}]`,
					"next_cursor":  "",
				},
			},
		},
		errors: []error{nil},
	}

	ex := createTestExecutor(dm)
	ex.config.DefaultPaginationMaxRows = 100
	ex.config.DefaultPaginationPageSize = 25
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}
	ex.metricsClient = newTestMetricsClient()
	tracingClient, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
	require.NoError(t, err)
	ex.tracingClient = tracingClient

	workflowMsg := buildWorkflowMsg(tableInstanceID, jobID, userID)
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		CreditsPerAction: map[string]int64{},
	})

	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), workflowMsg, col, rowID, 0, nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, 1, result.Metadata["pages_fetched"])
	assert.Equal(t, 1, result.Metadata["results_count"])
	assert.Equal(t, 1, mockEng.calls)

	dm.mock.AssertExpectations(t)
	dm.mock.AssertNotCalled(t, "BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything)
}

func TestExecuteProcessorMultiOutputPaginated_SameTable_NoUserLimitStopsAfterOnePage(t *testing.T) {
	dm := new(MockDataManager)

	actionID := "action-paginated-same-table-no-limit"
	tableInstanceID := uuid.New().String()
	jobID := uuid.New().String()
	userID := uuid.New().String()
	rowID := uuid.New().String()
	childCol := uuid.New().String()

	processorConfig := buildSameTableProcessorConfig(map[string]string{"full_name": childCol})
	col := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &processorConfig,
	}

	outputSchema := outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})
	actionConfig := `{"pagination":{"type":"cursor","max_count":200,"page_size":10}}`
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputSchema,
	}

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil).Twice()
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{}, nil).Once()
	dm.mock.On("BulkUpsertCells", mock.Anything,
		mock.MatchedBy(func(cells []entities.CellData) bool {
			return len(cells) == 1 && cells[0].RowID == rowID && cells[0].ColumnID == childCol
		}),
	).Return(nil).Once()
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything,
		mock.MatchedBy(func(rows []entities.TableRow) bool { return len(rows) == 2 }),
		mock.Anything,
	).Return(nil).Once()

	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{
				Value:  "page-1",
				Status: entities.CellStatusCompleted,
				Metadata: map[string]any{
					"raw_response": rawAPIResponse3Items,
					"next_cursor":  "cursor-2",
				},
			},
			{
				Value:  "page-2-should-not-run",
				Status: entities.CellStatusCompleted,
				Metadata: map[string]any{
					"raw_response": `[{"name":"Dave"}]`,
					"next_cursor":  "",
				},
			},
		},
		errors: []error{nil, nil},
	}

	ex := createTestExecutor(dm)
	ex.config.DefaultPaginationMaxRows = 1000
	ex.config.DefaultPaginationPageSize = 25
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}
	ex.metricsClient = newTestMetricsClient()
	tracingClient, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
	require.NoError(t, err)
	ex.tracingClient = tracingClient

	workflowMsg := buildWorkflowMsg(tableInstanceID, jobID, userID)
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		CreditsPerAction: map[string]int64{},
	})

	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), workflowMsg, col, rowID, 0, nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, 1, result.Metadata["pages_fetched"])
	assert.Equal(t, 3, result.Metadata["results_count"])
	assert.Equal(t, 1, mockEng.calls, "un-limited same-table paginated run must stop after 1 page")

	dm.mock.AssertExpectations(t)
}

func TestExpandSameTableOrMixedMultiOutput_UpdatesAndClearsLRUCache(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	tableInstanceID := uuid.New().String()
	targetTableID := uuid.New().String()
	jobID := uuid.New().String()
	userID := uuid.New().String()
	rowID := uuid.New().String()
	targetRowID := uuid.New().String()

	colName := uuid.New().String()
	colRole := uuid.New().String()
	colCross := uuid.New().String()

	col := buildProcessorColumn(buildSameTableProcessorConfig(map[string]string{
		"name": colName,
		"role": colRole,
	}))
	workflowMsg := buildWorkflowMsg(tableInstanceID, jobID, userID)

	// Run 1: both same-table children and one cross-table child have values.
	dm.mock.On("GetRowIndexByID", mock.Anything, tableInstanceID, rowID).Return(0, nil).Once()
	dm.mock.On("GetOrCreateRowIDByIndex", mock.Anything, targetTableID, 0, userID).Return(targetRowID, nil).Once()
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.MatchedBy(func(cells []entities.CellData) bool {
		return len(cells) == 3
	})).Return(nil).Once()

	extractionsRun1 := []childColumnExtraction{
		{paramName: "name", childColID: colName, values: []interface{}{"Alice"}},
		{paramName: "role", childColID: colRole, values: []interface{}{"CEO"}},
		{paramName: "cross", childColID: colCross, targetTableID: targetTableID, values: []interface{}{"cross-val"}},
	}

	_, _, err := ex.expandSameTableOrMixedMultiOutput(
		context.Background(), workflowMsg, col, rowID, "parent-val", extractionsRun1, 1, nil, false,
	)
	require.NoError(t, err)

	nameEntry, ok := ex.lruCacheManager.GetColumnCache(rowID, colName)
	require.True(t, ok)
	require.NotNil(t, nameEntry)
	require.NotNil(t, nameEntry.CellData)
	assert.Equal(t, "Alice", nameEntry.Value)
	assert.Equal(t, "Alice", nameEntry.CellData.Value)
	assert.Equal(t, entities.CellStatusCompleted, nameEntry.CellData.ProcessingStatus)

	roleEntry, ok := ex.lruCacheManager.GetColumnCache(rowID, colRole)
	require.True(t, ok)
	require.NotNil(t, roleEntry)
	require.NotNil(t, roleEntry.CellData)
	assert.Equal(t, "CEO", roleEntry.Value)
	assert.Equal(t, "CEO", roleEntry.CellData.Value)

	// Cross-table cell belongs to targetRowID, so it must not be cached under source rowID.
	_, crossOnSource := ex.lruCacheManager.GetColumnCache(rowID, colCross)
	assert.False(t, crossOnSource)

	// Run 2 (re-run): colName updates to "Alice Updated", colRole is nil/skipped -> stale "CEO" must be cleared.
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.MatchedBy(func(cells []entities.CellData) bool {
		return len(cells) == 1 && cells[0].RowID == rowID && cells[0].ColumnID == colName
	})).Return(nil).Once()

	extractionsRun2 := []childColumnExtraction{
		{paramName: "name", childColID: colName, values: []interface{}{"Alice Updated"}},
		{paramName: "role", childColID: colRole, values: []interface{}{nil}},
	}

	_, _, err = ex.expandSameTableOrMixedMultiOutput(
		context.Background(), workflowMsg, col, rowID, "parent-val-2", extractionsRun2, 1, nil, false,
	)
	require.NoError(t, err)

	nameEntry2, ok := ex.lruCacheManager.GetColumnCache(rowID, colName)
	require.True(t, ok)
	require.NotNil(t, nameEntry2)
	assert.Equal(t, "Alice Updated", nameEntry2.Value)
	assert.Equal(t, "Alice Updated", nameEntry2.CellData.Value)

	roleEntry2, ok := ex.lruCacheManager.GetColumnCache(rowID, colRole)
	require.True(t, ok)
	require.NotNil(t, roleEntry2)
	require.NotNil(t, roleEntry2.CellData)
	assert.Nil(t, roleEntry2.Value)
	assert.Nil(t, roleEntry2.CellData.Value)
	assert.Equal(t, entities.CellStatusIdle, roleEntry2.CellData.ProcessingStatus)

	dm.mock.AssertExpectations(t)
}

func assertExpansionCellCaps(t *testing.T, cells []entities.CellData, limit int) {
	t.Helper()
	for _, cell := range cells {
		for _, field := range []*string{cell.ValueText, cell.ValueJson, cell.RowResponse} {
			if field != nil {
				assert.LessOrEqual(t, len(*field), limit, "column %s exceeds cell cap", cell.ColumnID)
			}
		}
		if cell.ValueJson != nil {
			assert.True(t, json.Valid([]byte(*cell.ValueJson)), "column %s has invalid stored JSON", cell.ColumnID)
		}
	}
}

func TestGoogleMapsPlaceKeys(t *testing.T) {
	places := []any{map[string]any{"placeId": "a", "title": "Cafe"}, map[string]any{"title": "Cafe"}, map[string]any{"placeId": "B", "title": "Cafe"}}
	for _, action := range []string{"texau-google-maps-places-scraper-sync", "texau-google-maps-places-scraper-sync-using-url"} {
		registry := &entities.ActionRegistry{ActionKey: action}
		for _, response := range []any{places, map[string]any{"results": places}} {
			require.Equal(t, []string{"google-maps:a", "", "google-maps:B"}, providerItemKeys(registry, response, 3))
		}
		require.Nil(t, providerItemKeys(registry, places, 4))
		org := uuid.NewString()
		registry.OrganizationID = &org
		require.Nil(t, providerItemKeys(registry, places, 3))
	}
	require.Nil(t, providerItemKeys(&entities.ActionRegistry{ActionKey: "other"}, places, 3))
}

func TestGoogleMapsPaginatedOutputMatchesByUnmappedID(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{"title": {uuid.NewString(), uuid.NewString()}}))
	schema := outputParamSchemaJSON([]struct{ name, path string }{{"title", "$..title"}})
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(&entities.ActionRegistry{ActionKey: "texau-google-maps-places-scraper-sync", OutputParameterSchema: schema}, nil).Once()
	_, count, keys, err := ex.extractProcessorMultiOutputPage(context.Background(), col, `{"results":[{"title":"Cafe","placeId":"a"},{"title":"Cafe","placeId":"b"},{"title":"Cafe","placeId":"b"}]}`)
	require.NoError(t, err)
	require.Equal(t, 3, count)
	rows := identifyExpansionRows(make([]entities.ExpansionRow, count), keys)
	require.Equal(t, []entities.ExpansionRow{{Key: "google-maps:a"}, {Key: "google-maps:b"}}, rows)
}

// ─────────────────────── expand_results: false ────────────────────────────────

func expandOffProcessorConfig(t *testing.T, mapping map[string]string, expand *bool) string {
	t.Helper()
	cfg := map[string]interface{}{"output_mapping": mapping}
	if expand != nil {
		cfg["expand_results"] = *expand
	}
	b, err := json.Marshal(cfg)
	require.NoError(t, err)
	return string(b)
}

func expandOffSchema() string {
	return `[{"name":"full_name","outputPath":"$[*].name"},{"name":"all_names","outputPath":"$[*].name","type":"array"}]`
}

func TestHandleProcessorMultiOutput_ExpandResultsFalse_KeepsListInOneCell(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	rowID := uuid.New().String()
	scalarCol, listCol := uuid.New().String(), uuid.New().String()
	off := false

	col := buildProcessorColumn(expandOffProcessorConfig(t, map[string]string{"full_name": scalarCol, "all_names": listCol}, &off))
	// Self-map full_name onto the column's own cell, as the news templates do.
	selfCfg := expandOffProcessorConfig(t, map[string]string{"full_name": col.ID, "all_names": listCol}, &off)
	col.ProcessorConfig = &selfCfg
	scalarCol = col.ID
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: expandOffSchema()}, nil,
	).Once()

	var upserted []entities.CellData
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { upserted = args.Get(1).([]entities.CellData) }).
		Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(context.Background(), buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()), col, rowID, buildMultiOutputResult(rawAPIResponse3Items))

	dm.mock.AssertNotCalled(t, "BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything)
	require.Len(t, upserted, 2)
	for _, c := range upserted {
		assert.Equal(t, rowID, c.RowID)
		require.NotNil(t, c.ValueJson, "column %s", c.ColumnID)
		if c.ColumnID == scalarCol {
			assert.JSONEq(t, `["Alice","Bob","Charlie"]`, *c.ValueJson, "self-mapped parent cell holds all 3")
		} else {
			assert.JSONEq(t, `[["Alice"],["Bob"],["Charlie"]]`, *c.ValueJson, "array param keeps one nested list per record")
		}
	}
}

func TestHandleProcessorMultiOutput_ExpandResultsNil_StillCreatesRows(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	rowID := uuid.New().String()
	scalarCol := uuid.New().String()

	col := buildProcessorColumn(expandOffProcessorConfig(t, map[string]string{"full_name": scalarCol}, nil))
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: expandOffSchema()}, nil,
	).Once()
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{}, nil).Maybe()
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil).Once()
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything,
		mock.MatchedBy(func(rows []entities.TableRow) bool { return len(rows) == 2 }), mock.Anything,
	).Return(nil).Once()

	_, _ = ex.handleProcessorMultiOutput(context.Background(), buildWorkflowMsg(uuid.New().String(), uuid.New().String(), uuid.New().String()), col, rowID, buildMultiOutputResult(rawAPIResponse3Items))
	dm.mock.AssertExpectations(t)
}

func TestExecuteProcessorMultiOutputPaginated_ExpandResultsFalse_OnePageKeepsTen(t *testing.T) {
	dm := new(MockDataManager)
	actionID := "action-expand-off-paginated"
	rowID := uuid.New().String()
	scalarCol := uuid.New().String()
	off := false

	cfg := expandOffProcessorConfig(t, map[string]string{"full_name": scalarCol}, &off)
	col := &entities.TableColumn{ID: uuid.New().String(), ColumnType: "processor", ActionID: &actionID, ProcessorConfig: &cfg}
	actionConfig := `{"pagination":{"type":"cursor","max_count":200,"page_size":50}}`
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}}),
	}
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)

	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{}, nil)

	var upserted []entities.CellData
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { upserted = args.Get(1).([]entities.CellData) }).
		Return(nil).Once()

	items := make([]string, 60)
	for i := range items {
		items[i] = fmt.Sprintf(`{"name":"n%d"}`, i)
	}
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: "page-1", Status: entities.CellStatusCompleted, Metadata: map[string]any{"raw_response": "[" + strings.Join(items, ",") + "]", "next_cursor": "cursor-2"}},
			{Value: "page-2", Status: entities.CellStatusCompleted, Metadata: map[string]any{"raw_response": `[{"name":"late"}]`, "next_cursor": ""}},
		},
		errors: []error{nil, nil},
	}
	ex := createTestExecutor(dm)
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}
	ex.metricsClient = newTestMetricsClient()
	tracingClient, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
	require.NoError(t, err)
	ex.tracingClient = tracingClient
	jobID := uuid.New().String()
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{CreditsPerAction: map[string]int64{}})

	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), buildWorkflowMsg(uuid.New().String(), jobID, uuid.New().String()), col, rowID, 0, nil)
	require.NoError(t, err)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, 1, mockEng.calls, "only one page may be fetched")
	assert.Equal(t, 10, result.Metadata["results_count"])
	dm.mock.AssertNotCalled(t, "BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything)
	require.Len(t, upserted, 1)
	require.NotNil(t, upserted[0].ValueJson)
	var got []string
	require.NoError(t, json.Unmarshal([]byte(*upserted[0].ValueJson), &got))
	assert.Len(t, got, 10)
	assert.Equal(t, "n0", got[0])
}

func TestExecuteProcessorMultiOutputPaginated_ExpandResultsFalse_SelfMappedValueIsKeptList(t *testing.T) {
	dm := new(MockDataManager)
	actionID := "action-expand-off-selfmap"
	rowID := uuid.New().String()
	off := false
	colID := uuid.New().String()

	cfg := expandOffProcessorConfig(t, map[string]string{"full_name": colID}, &off)
	col := &entities.TableColumn{ID: colID, ColumnType: "processor", ActionID: &actionID, ProcessorConfig: &cfg}
	actionConfig := `{"pagination":{"type":"page","max_count":200,"page_size":50}}`
	registry := &entities.ActionRegistry{
		ID:                    actionID,
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          &actionConfig,
		OutputParameterSchema: outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}}),
	}
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(registry, nil)
	dm.mock.On("GetCellsByRow", mock.Anything, rowID).Return(map[string]*entities.CellData{}, nil)
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil)

	items := make([]string, 50)
	for i := range items {
		items[i] = fmt.Sprintf(`{"name":"n%d"}`, i)
	}
	mockEng := &paginationMockEngine{
		responses: []*utils.ExecutionResult{
			{Value: "page-1", Status: entities.CellStatusCompleted, Metadata: map[string]any{"raw_response": "[" + strings.Join(items, ",") + "]"}},
		},
		errors: []error{nil},
	}
	ex := createTestExecutor(dm)
	ex.engineFactory = &EngineFactory{processorEngine: mockEng}
	ex.metricsClient = newTestMetricsClient()
	tracingClient, err := obsTracing.NewClient(obsTracing.Config{Enabled: false})
	require.NoError(t, err)
	ex.tracingClient = tracingClient
	jobID := uuid.New().String()
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{CreditsPerAction: map[string]int64{}})

	result, err := ex.executeProcessorMultiOutputPaginated(context.Background(), buildWorkflowMsg(uuid.New().String(), jobID, uuid.New().String()), col, rowID, 0, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, mockEng.calls)
	list, ok := result.Value.([]interface{})
	require.True(t, ok, "value saved to the column must be the kept list, got %T", result.Value)
	assert.Len(t, list, 10)
	assert.Equal(t, "n0", list[0])
}

// listRunHarness runs a list column through executeRow with stub engines and records
// which (column, row) pairs ran. The list column (order 2) returns three people mapped
// into nameCol; the other columns are derived stubs.
type listRunHarness struct {
	ex       *WorkflowExecutor
	dm       *MockDataManager
	msg      *entities.WorkflowMessage
	jobCache *entities.JobCache
	listCol  *entities.TableColumn
	rowID    string
	mu       sync.Mutex
	ran      map[string][]string // column ID -> row IDs
	created  [][]string          // row IDs per BulkCreateTableRowsWithCells call
}

func (h *listRunHarness) record(colID, rowID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ran[colID] = append(h.ran[colID], rowID)
}

func (h *listRunHarness) rowsFor(colID string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.ran[colID]...)
}

func (h *listRunHarness) createdRowIDs() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var ids []string
	for _, batch := range h.created {
		ids = append(ids, batch...)
	}
	return ids
}

func newListRunHarness(t *testing.T, registries []*entities.ActionRegistry, listResult func(req *utils.ExecutionRequest) (*utils.ExecutionResult, error), extra ...*entities.TableColumn) *listRunHarness {
	t.Helper()
	h := &listRunHarness{dm: new(MockDataManager), ran: map[string][]string{}, rowID: uuid.New().String()}
	nameCol := uuid.New().String()
	cfg := buildSameTableProcessorConfig(map[string]string{"full_name": nameCol})
	h.listCol = &entities.TableColumn{ID: uuid.New().String(), ColumnName: "people", ColumnType: "processor", ColumnOrder: 2, ActionID: &registries[0].ID, ProcessorConfig: &cfg}

	// Registered before newMemoizationTestExecutor, whose catch-all registry mock would win otherwise.
	for _, r := range registries {
		h.dm.mock.On("GetActionRegistryFromDB", mock.Anything, r.ID).Return(r, nil)
	}
	h.dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(1, nil)
	h.dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil)
	h.dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil)
	h.dm.mock.On("GetJobQueueStatus", mock.Anything, mock.Anything).Return(entities.JobStatusRunning, nil).Maybe()
	h.dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			var ids []string
			for _, r := range args.Get(1).([]entities.TableRow) {
				ids = append(ids, r.ID)
			}
			h.mu.Lock()
			h.created = append(h.created, ids)
			h.mu.Unlock()
		}).Return(nil)

	derived := &countingStubEngine{engineType: "derived", fn: func(_ context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
		h.record(req.Node.ID, req.RowId)
		return utils.NewCompletedResult("ok", nil), nil
	}}
	proc := &countingStubEngine{engineType: "processor", fn: func(_ context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
		h.record(req.Node.ID, req.RowId)
		return listResult(req)
	}}
	h.ex = newMemoizationTestExecutor(t, h.dm, derived, proc)

	cols := map[string]*entities.TableColumn{
		h.listCol.ID: h.listCol,
		nameCol:      {ID: nameCol, ColumnName: "name", ColumnType: "processor", ColumnOrder: 3, ParentColumnID: &h.listCol.ID},
	}
	sequence := []string{h.listCol.ID, nameCol}
	for _, c := range extra {
		cols[c.ID] = c
		sequence = append(sequence, c.ID)
	}
	jobID := uuid.New().String()
	h.jobCache = &entities.JobCache{Columns: cols, ColumnSequence: sequence, ColumnMapping: map[string]string{}}
	h.ex.lruCacheManager.SetJobCache(jobID, h.jobCache)
	h.msg = buildWorkflowMsg(uuid.New().String(), jobID, uuid.New().String())
	return h
}

func derivedCol(name string, order int) *entities.TableColumn {
	cfg := `{"formula":"\"x\""}`
	return &entities.TableColumn{ID: uuid.New().String(), ColumnName: name, ColumnType: "derived", ColumnOrder: order, DerivedConfig: &cfg}
}

func listRegistry(actionConfig *string) *entities.ActionRegistry {
	return &entities.ActionRegistry{
		ID:                    "action-list-" + uuid.New().String(),
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		ActionConfig:          actionConfig,
		OutputParameterSchema: outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}}),
	}
}

func threePeopleResult(*utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	return utils.NewCompletedResult("3 people", map[string]interface{}{"raw_response": rawAPIResponse3Items}), nil
}

// A later column runs on every row a list column creates. Columns are chosen by table
// order, not run order: "late" runs before the list column but sits after it in the
// table, "early" runs after it but sits before it in the table.
func TestExecuteRow_ListColumnRows_RunLaterColumnsByTableOrder(t *testing.T) {
	late, early, ai := derivedCol("late", 5), derivedCol("early", 1), derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil)}, threePeopleResult, early, ai)
	h.jobCache.Columns[late.ID] = late
	h.jobCache.ColumnSequence = append([]string{late.ID}, h.jobCache.ColumnSequence...)

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	children := h.createdRowIDs()
	require.Len(t, children, 2)
	all := append([]string{h.rowID}, children...)
	require.ElementsMatch(t, all, h.rowsFor(ai.ID), "AI column runs on the source row and both new rows")
	require.ElementsMatch(t, all, h.rowsFor(late.ID))
	require.Equal(t, []string{h.rowID}, h.rowsFor(early.ID), "a column before the list column in table order does not run on new rows")
	require.Equal(t, []string{h.rowID}, h.rowsFor(h.listCol.ID), "the list column never runs on rows it created")
	require.Equal(t, int32(2), h.jobCache.ExpandedRowsRun)
	require.Equal(t, int32(2), h.jobCache.ExpandedRowsCompleted)
}

func TestExecuteRow_ListColumnRows_PaginatedPathRunsLaterColumns(t *testing.T) {
	actionConfig := `{"pagination":{"type":"cursor","max_count":20,"page_size":5}}`
	ai := derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(&actionConfig)}, threePeopleResult, ai)
	h.ex.engineFactory.processorEngine = &paginationMockEngine{responses: []*utils.ExecutionResult{
		utils.NewCompletedResult([]interface{}{
			map[string]interface{}{"name": "Alice"}, map[string]interface{}{"name": "Bob"}, map[string]interface{}{"name": "Charlie"},
		}, map[string]interface{}{"raw_response": rawAPIResponse3Items}),
	}, errors: []error{nil}}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	children := h.createdRowIDs()
	require.Len(t, children, 2)
	require.ElementsMatch(t, append([]string{h.rowID}, children...), h.rowsFor(ai.ID))
	for _, call := range h.dm.mock.Calls {
		if call.Method == "SaveCellResultVersioned" {
			cell := call.Arguments.Get(1).(entities.CellData)
			if cell.RowResponse != nil {
				require.NotContains(t, *cell.RowResponse, expandedRowIDsMetadataKey, "new row ids must not be stored on the cell")
			}
		}
	}
}

// A second list column after the first expands each new row again; neither list column
// runs on rows it created, and the AI column after both runs on every row.
func TestExecuteRow_ListColumnRows_NestedListColumns(t *testing.T) {
	registry2 := listRegistry(nil)
	nested := &entities.TableColumn{ID: uuid.New().String(), ColumnName: "pets", ColumnType: "processor", ColumnOrder: 4, ActionID: &registry2.ID}
	cfg2 := buildSameTableProcessorConfig(map[string]string{"full_name": uuid.New().String()})
	nested.ProcessorConfig = &cfg2
	ai := derivedCol("ai", 5)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil), registry2}, func(req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
		if req.Node.ID == nested.ID {
			return utils.NewCompletedResult("2 pets", map[string]interface{}{"raw_response": `[{"name":"Rex"},{"name":"Tom"}]`}), nil
		}
		return threePeopleResult(req)
	}, nested, ai)

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	// 2 people rows, then 1 pet row for each of the 3 people rows.
	created := h.createdRowIDs()
	require.Len(t, created, 5)
	require.Equal(t, []string{h.rowID}, h.rowsFor(h.listCol.ID))
	require.Len(t, h.rowsFor(nested.ID), 3, "the pets column runs once per person row, never on pet rows")
	require.ElementsMatch(t, append([]string{h.rowID}, created...), h.rowsFor(ai.ID))
	require.Equal(t, int32(5), h.jobCache.ExpandedRowsRun)
}

func TestExecuteRow_ListColumnRows_JobCapLimitsCreatedRows(t *testing.T) {
	ai := derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil)}, threePeopleResult, ai)
	h.ex.config.MaxRowExpansionLimit = 1
	h.jobCache.ExpandedRowsCreated = int64(jobRowExpansionFactor) - 1 // one row left in the job budget

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))
	require.Len(t, h.createdRowIDs(), 1)
	require.Equal(t, int64(jobRowExpansionFactor), h.jobCache.ExpandedRowsCreated)

	// Budget spent: the next expansion creates nothing.
	h.created = nil
	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, uuid.New().String(), 1, map[string]*entities.CellData{}))
	require.Empty(t, h.createdRowIDs())
}

func TestExecuteRow_ListColumnRows_CancelledJobSkipsNewRows(t *testing.T) {
	ai := derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil)}, threePeopleResult, ai)
	h.ex.cancelledJobs.Store(h.msg.EventPayload.JobId, struct{}{})

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))
	require.Len(t, h.createdRowIDs(), 2)
	require.Equal(t, []string{h.rowID}, h.rowsFor(ai.ID))
	require.Zero(t, h.jobCache.ExpandedRowsRun)
}

// A rate-limited column on a new row parks that row only; the source row still completes.
func TestExecuteRow_ListColumnRows_ScheduledRetryParksOnlyTheNewRow(t *testing.T) {
	enrich := derivedCol("enrich", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil)}, threePeopleResult, enrich)
	retried := map[string]bool{}
	h.ex.engineFactory.derivedEngine = &countingStubEngine{engineType: "derived", fn: func(_ context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
		h.record(req.Node.ID, req.RowId)
		if req.RowId != h.rowID {
			retried[req.RowId] = true
			return nil, ratelimit.ErrScheduledRetry
		}
		return utils.NewCompletedResult("ok", nil), nil
	}}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))
	require.Len(t, retried, 2)
	require.Equal(t, []string{h.rowID}, h.rowsFor(h.listCol.ID), "the source row is not expanded again")
	require.Equal(t, int32(2), h.jobCache.ExpandedRowsScheduledRetry)
	require.Zero(t, h.jobCache.ExpandedRowsFailed)
	parked := 0
	for _, call := range h.dm.mock.Calls {
		if call.Method == "SaveCellResultVersioned" {
			cell := call.Arguments.Get(1).(entities.CellData)
			if cell.ColumnID == enrich.ID && cell.ProcessingStatus == entities.CellStatusScheduledRetry {
				require.True(t, retried[cell.RowID])
				parked++
			}
		}
	}
	require.Equal(t, 2, parked)
}

// Rows from a list column with expand_results: false are not created, so nothing extra runs.
func TestExecuteRow_ListColumnRows_KeepInOneCellRunsNothingExtra(t *testing.T) {
	ai := derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil)}, threePeopleResult, ai)
	cfg := `{"output_mapping":{"full_name":"` + uuid.New().String() + `"},"expand_results":false}`
	h.listCol.ProcessorConfig = &cfg

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))
	require.Empty(t, h.createdRowIDs())
	require.Equal(t, []string{h.rowID}, h.rowsFor(ai.ID))
	require.Zero(t, h.jobCache.ExpandedRowsRun)
}

// The job's totals count the rows a list column created and ran.
func TestExecuteWorkflow_ListColumnRows_CountInJobTotals(t *testing.T) {
	dm := new(MockDataManager)
	we := newCancellationTestExecutor(t, dm)
	msg := createTestWorkflowMessage(false)
	p := msg.EventPayload

	registry := listRegistry(nil)
	nameCol := uuid.New().String()
	cfg := buildSameTableProcessorConfig(map[string]string{"full_name": nameCol})
	listCol := &entities.TableColumn{ID: uuid.New().String(), TableInstanceID: p.TableInstanceID, ColumnName: "people", ColumnType: "processor", ColumnOrder: 2, ActionID: &registry.ID, ProcessorConfig: &cfg}
	ai := derivedCol("ai", 4)
	ai.TableInstanceID = p.TableInstanceID
	cols := []*entities.TableColumn{
		listCol,
		{ID: nameCol, TableInstanceID: p.TableInstanceID, ColumnName: "name", ColumnType: "processor", ColumnOrder: 3, ParentColumnID: &listCol.ID},
		ai,
	}

	var summary string
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, registry.ID).Return(registry, nil)
	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil).Once()
	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusRunning, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return(cols, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil).Maybe()
	dm.mock.On("GetCellsByRowsAndColumns", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return([]*entities.CellData{}, nil)
	dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil)
	dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(1, nil)
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		if job := args.Get(1).(entities.JobQueue); job.ResultSummary != nil {
			summary = *job.ResultSummary
		}
	}).Return(nil)
	we.engineFactory = &EngineFactory{
		derivedEngine: &countingStubEngine{engineType: "derived", fn: func(context.Context, *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
			return utils.NewCompletedResult("ok", nil), nil
		}},
		processorEngine: &countingStubEngine{engineType: "processor", fn: func(_ context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
			return threePeopleResult(req)
		}},
		logger: we.logger,
	}

	require.NoError(t, we.ExecuteWorkflow(context.Background(), msg))
	require.NotEmpty(t, summary)
	var got map[string]int
	require.NoError(t, json.Unmarshal([]byte(summary), &got))
	assert.Equal(t, map[string]int{"total_rows": 3, "completed_rows": 3, "failed_rows": 0}, got)
}
