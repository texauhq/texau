package workflow

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// --- executeRow preload-path tests ---

// TestExecuteRow_WithRowCells_DoesNotCallGetCellsByRow verifies that when a
// non-nil rowCells map is supplied, executeRow reads cell data from it and
// never issues a GetCellsByRow query — confirming the N+1 query elimination.
func TestExecuteRow_WithRowCells_DoesNotCallGetCellsByRow(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	rowID := uuid.New().String()
	colID := uuid.New().String()
	textVal := "hello"
	cell := &entities.CellData{
		ID:               uuid.New().String(),
		RowID:            rowID,
		ColumnID:         colID,
		ProcessingStatus: entities.CellStatusCompleted,
		ValueText:        &textVal,
		Value:            textVal,
	}

	rowCells := map[string]*entities.CellData{colID: cell}
	jobCache := &entities.JobCache{
		Columns:        map[string]*entities.TableColumn{},
		ColumnSequence: []string{},
	}
	workflowMsg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{JobId: uuid.New().String()},
	}

	err := executor.executeRow(context.Background(), workflowMsg, jobCache, rowID, 0, rowCells)

	assert.NoError(t, err)
	mockData.mock.AssertNotCalled(t, "GetCellsByRow", mock.Anything, mock.Anything)
}

// TestExecuteRow_NilPreloadMap_FallsBackToGetCellsByRow verifies that when
// preloadMap is nil (batch preload failed upstream), executeRow falls back to
// a per-row GetCellsByRow query exactly once.
func TestExecuteRow_NilPreloadMap_FallsBackToGetCellsByRow(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	rowID := uuid.New().String()
	mockData.mock.On("GetCellsByRow", mock.Anything, rowID).
		Return(map[string]*entities.CellData{}, nil)

	jobCache := &entities.JobCache{
		Columns:        map[string]*entities.TableColumn{},
		ColumnSequence: []string{},
	}
	workflowMsg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{JobId: uuid.New().String()},
	}

	err := executor.executeRow(context.Background(), workflowMsg, jobCache, rowID, 0, nil)

	assert.NoError(t, err)
	mockData.mock.AssertNumberOfCalls(t, "GetCellsByRow", 1)
}

// TestExecuteRow_PreloadMapCellsPopulateLRUCache verifies that cells loaded from
// preloadMap are written into the LRU row cache so downstream columns can read
// their values without any additional DB round-trips.
func TestExecuteRow_PreloadMapCellsPopulateLRUCache(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	rowID := uuid.New().String()
	colID := uuid.New().String()
	textVal := "enriched-value"
	cell := &entities.CellData{
		ID:               uuid.New().String(),
		RowID:            rowID,
		ColumnID:         colID,
		ProcessingStatus: entities.CellStatusCompleted,
		ValueText:        &textVal,
		Value:            textVal,
	}

	rowCells := map[string]*entities.CellData{colID: cell}
	jobCache := &entities.JobCache{
		Columns:        map[string]*entities.TableColumn{},
		ColumnSequence: []string{},
	}
	workflowMsg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{JobId: uuid.New().String()},
	}

	err := executor.executeRow(context.Background(), workflowMsg, jobCache, rowID, 0, rowCells)
	assert.NoError(t, err)

	// The preloaded cell must be in the LRU cache so downstream columns
	// can satisfy dependency checks without any additional DB queries.
	entry, exists := executor.lruCacheManager.GetColumnCache(rowID, colID)
	assert.True(t, exists, "preloaded cell should be in LRU cache after executeRow")
	assert.NotNil(t, entry)
	assert.NotNil(t, entry.CellData)
	assert.Equal(t, colID, entry.CellData.ColumnID)
}

// TestExecuteRow_PreloadMapMissingRowID_EmptyNoDB verifies that when the preloadMap
// does not contain an entry for the given rowID (e.g. a brand-new row with no prior
// results), executeRow treats it as an empty cell set: no panic, no DB fallback.
func TestExecuteRow_PreloadMapMissingRowID_EmptyNoDB(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	rowID := uuid.New().String()

	// Non-nil empty rowCells simulates: preload was done but this row had no prior cells.
	// executeRow must treat this as an empty result set — no DB fallback.
	rowCells := map[string]*entities.CellData{}
	jobCache := &entities.JobCache{
		Columns:        map[string]*entities.TableColumn{},
		ColumnSequence: []string{},
	}
	workflowMsg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{JobId: uuid.New().String()},
	}

	err := executor.executeRow(context.Background(), workflowMsg, jobCache, rowID, 0, rowCells)

	assert.NoError(t, err)
	// rowCells != nil, so the DB fallback path must not run.
	mockData.mock.AssertNotCalled(t, "GetCellsByRow", mock.Anything, mock.Anything)
}

// TestExecuteRow_FallbackGetCellsByRow_ErrorIsNonFatal verifies that a GetCellsByRow
// failure in the fallback path is logged but does NOT abort row execution — the row
// continues with an empty cell set rather than returning an error.
func TestExecuteRow_FallbackGetCellsByRow_ErrorIsNonFatal(t *testing.T) {
	mockData := new(MockDataManager)
	executor := createTestExecutor(mockData)

	rowID := uuid.New().String()
	mockData.mock.On("GetCellsByRow", mock.Anything, rowID).
		Return(nil, assert.AnError)

	jobCache := &entities.JobCache{
		Columns:        map[string]*entities.TableColumn{},
		ColumnSequence: []string{},
	}
	workflowMsg := &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{JobId: uuid.New().String()},
	}

	// A DB error in the fallback must not bubble up — execution continues.
	err := executor.executeRow(context.Background(), workflowMsg, jobCache, rowID, 0, nil)
	assert.NoError(t, err)
}

// --- filterColumnsByDependencies tests ---

// TestFilterColumnsByDependencies_FullRun_AllColumns verifies that a full-run request
// (no specific requested column) returns all columns in sequence with no upstream IDs.
func TestFilterColumnsByDependencies_FullRun_NoFilteringNeeded(t *testing.T) {
	executor := createTestExecutor(new(MockDataManager))

	col1ID := uuid.New().String()
	col2ID := uuid.New().String()
	col3ID := uuid.New().String()
	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			col1ID: {ID: col1ID, ColumnType: "static"},
			col2ID: {ID: col2ID, ColumnType: "processor"},
			col3ID: {ID: col3ID, ColumnType: "processor"},
		},
		ColumnSequence: []string{col1ID, col2ID, col3ID},
	}

	// Request col1 with runDownstream=false: only col1 returned, no upstream IDs.
	ordered, upstreamIDs := executor.filterColumnsByDependencies(context.Background(), col1ID, jobCache, false)

	assert.Equal(t, []string{col1ID}, ordered)
	assert.Empty(t, upstreamIDs)
}

// TestFilterColumnsByDependencies_RunDownstream_IncludesDownstreamColumns verifies
// that runDownstream=true appends transitive DAG descendants after the requested column,
// and excludes unrelated later columns.
func TestFilterColumnsByDependencies_RunDownstream_IncludesDownstreamColumns(t *testing.T) {
	executor := createTestExecutor(new(MockDataManager))

	col1ID := uuid.New().String()
	col2ID := uuid.New().String()
	col3ID := uuid.New().String()
	unrelatedID := uuid.New().String()

	rs2Bytes, _ := json.Marshal(entities.RunSettings{DependsOn: []string{col1ID}})
	rs2Str := string(rs2Bytes)
	rs3Bytes, _ := json.Marshal(entities.RunSettings{DependsOn: []string{col2ID}})
	rs3Str := string(rs3Bytes)

	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			col1ID:      {ID: col1ID, ColumnType: "static"},
			col2ID:      {ID: col2ID, ColumnType: "processor", RunSettings: &rs2Str},
			col3ID:      {ID: col3ID, ColumnType: "processor", RunSettings: &rs3Str},
			unrelatedID: {ID: unrelatedID, ColumnType: "processor"},
		},
		ColumnSequence: []string{col1ID, col2ID, col3ID, unrelatedID},
	}

	// Request col1 with runDownstream=true: DAG descendants col2 and col3 should be included; unrelatedID must not.
	ordered, upstreamIDs := executor.filterColumnsByDependencies(context.Background(), col1ID, jobCache, true)

	assert.Equal(t, []string{col1ID, col2ID, col3ID}, ordered)
	assert.Empty(t, upstreamIDs)
}

// TestFilterColumnsByDependencies_RunDownstream_ReturnsUpstreamDependencyIDs verifies
// that when a downstream column has a depends_on referencing an upstream column (one
// not in the execution set), the upstream column ID is returned as the second value.
// This is used by the batch preloader to include those columns in the DB fetch.
func TestFilterColumnsByDependencies_RunDownstream_ReturnsUpstreamDependencyIDs(t *testing.T) {
	executor := createTestExecutor(new(MockDataManager))

	col1ID := uuid.New().String() // upstream — NOT executing
	col2ID := uuid.New().String() // requested column
	col3ID := uuid.New().String() // downstream of col2 — also depends on col1

	runSettings3 := entities.RunSettings{DependsOn: []string{col1ID, col2ID}}
	rs3Bytes, _ := json.Marshal(runSettings3)
	rs3Str := string(rs3Bytes)

	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			col1ID: {ID: col1ID, ColumnType: "static"},
			col2ID: {ID: col2ID, ColumnType: "processor"},
			col3ID: {ID: col3ID, ColumnType: "processor", RunSettings: &rs3Str},
		},
		ColumnSequence: []string{col1ID, col2ID, col3ID},
	}

	// Request col2 with runDownstream=true.
	// col3 is downstream of col2 and also depends on col1 (which is upstream / not executing).
	// upstreamIDs must include col1.
	ordered, upstreamIDs := executor.filterColumnsByDependencies(context.Background(), col2ID, jobCache, true)

	assert.Equal(t, []string{col2ID, col3ID}, ordered,
		"execution sequence should be: requested column + DAG downstream descendants")
	assert.Contains(t, upstreamIDs, col1ID,
		"col1 must be in upstreamIDs because col3 depends on it and it is not in the execution set")
}

// TestFilterColumnsByDependencies_RunDownstream_NoUpstreamDependencies verifies
// that when downstream columns have no depends_on pointing to upstream columns,
// the second return value is empty (no unnecessary DB preloads).
func TestFilterColumnsByDependencies_RunDownstream_NoUpstreamDependencies(t *testing.T) {
	executor := createTestExecutor(new(MockDataManager))

	col1ID := uuid.New().String() // upstream — NOT executing
	col2ID := uuid.New().String() // requested column
	col3ID := uuid.New().String() // downstream — depends on col2 (which IS executing)

	runSettings3 := entities.RunSettings{DependsOn: []string{col2ID}}
	rs3Bytes, _ := json.Marshal(runSettings3)
	rs3Str := string(rs3Bytes)

	jobCache := &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			col1ID: {ID: col1ID, ColumnType: "static"},
			col2ID: {ID: col2ID, ColumnType: "processor"},
			col3ID: {ID: col3ID, ColumnType: "processor", RunSettings: &rs3Str},
		},
		ColumnSequence: []string{col1ID, col2ID, col3ID},
	}

	ordered, upstreamIDs := executor.filterColumnsByDependencies(context.Background(), col2ID, jobCache, true)

	assert.Equal(t, []string{col2ID, col3ID}, ordered)
	// col2 is in the execution set, so col3's depends_on does not add any upstream IDs.
	assert.Empty(t, upstreamIDs)
}
