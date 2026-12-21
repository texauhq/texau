package workflow

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// These tests cover output_mapping cross-table references that point outside the workspace of
// the table being run (or at a column that is not in the referenced table). Such a reference
// must not lead to any row lookup, row creation, cell write or row event in the referenced
// table, and the failure must come back as an error. The MockDataManager in
// datasource_executor_test.go refuses the targets listed in outOfScopeTargets, and panics on
// any call the test did not expect, so a write attempt fails the test.

func outOfScopeProcessorColumn(t *testing.T) (*entities.TableColumn, string, string) {
	t.Helper()
	colID, foreignTable := uuid.New().String(), uuid.New().String()
	col := buildProcessorColumn(buildCrossTableProcessorConfig(map[string]struct{ colID, tableID string }{
		"full_name": {colID, foreignTable},
	}))
	col.TableInstanceID = uuid.New().String()
	return col, foreignTable, colID
}

// Processor multi-output extraction refuses an out-of-scope target.
func TestPreExtractChildColumnsForProcessor_OutOfScopeTargetIsError(t *testing.T) {
	col, foreignTable, colID := outOfScopeProcessorColumn(t)
	dm := &MockDataManager{outOfScopeTargets: map[string]bool{foreignTable + ":" + colID: true}}
	ex := createTestExecutor(dm)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})}, nil,
	).Once()

	exts, _, _, err := ex.preExtractChildColumnsForProcessor(context.Background(), col,
		[]interface{}{map[string]interface{}{"name": "Alice"}})
	require.ErrorIs(t, err, data.ErrCrossTableRefOutOfScope)
	assert.Empty(t, exts)
}

// Processor multi-output, cross-table-only path: no row reservation, no
// cell upsert in the referenced table (ReserveExpansionRowsWithCells /
// BulkUpsertCells are not expected and would panic).
func TestHandleProcessorMultiOutput_OutOfScopeTargetWritesNothing(t *testing.T) {
	col, foreignTable, colID := outOfScopeProcessorColumn(t)
	dm := &MockDataManager{outOfScopeTargets: map[string]bool{foreignTable + ":" + colID: true}}
	ex := createTestExecutor(dm)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})}, nil,
	).Once()

	_, _ = ex.handleProcessorMultiOutput(context.Background(), buildWorkflowMsg(col.TableInstanceID, "job", "usr"),
		col, "row-1", buildMultiOutputResult(rawAPIResponse3Items))
	dm.mock.AssertExpectations(t)
}

// Processor pagination pages go through the same extraction and fail the column.
func TestExtractProcessorMultiOutputPage_OutOfScopeTargetIsError(t *testing.T) {
	col, foreignTable, colID := outOfScopeProcessorColumn(t)
	dm := &MockDataManager{outOfScopeTargets: map[string]bool{foreignTable + ":" + colID: true}}
	ex := createTestExecutor(dm)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: outputParamSchemaJSON([]struct{ name, path string }{{"full_name", "$[*].name"}})}, nil,
	).Once()

	_, _, _, err := ex.extractProcessorMultiOutputPage(context.Background(), col, rawAPIResponse3Items)
	require.ErrorIs(t, err, data.ErrCrossTableRefOutOfScope)
}

func outOfScopeDatasourceColumn(t *testing.T, foreignTable, colID string) *entities.TableColumn {
	t.Helper()
	actionID := "action-ds-scope"
	cfg, _ := json.Marshal(entities.ColumnConfig{
		ActionID: actionID,
		OutputMapping: map[string]string{
			"email": `{"tableInstanceId":"` + foreignTable + `","columnId":"` + colID + `"}`,
		},
	})
	cfgStr := string(cfg)
	return &entities.TableColumn{
		ID: "parent-col", TableInstanceID: "run-table", ColumnType: "datasource",
		ActionID: &actionID, DatasourceConfig: &cfgStr,
	}
}

// Datasource extraction (feeds GetOrCreateRowIDByIndex and the append/update writers) refuses
// an out-of-scope target.
func TestPreExtractChildColumns_OutOfScopeTargetIsError(t *testing.T) {
	dm := &MockDataManager{outOfScopeTargets: map[string]bool{"foreign-table:foreign-col": true}}
	ex := createTestExecutor(dm)
	col := outOfScopeDatasourceColumn(t, "foreign-table", "foreign-col")
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, *col.ActionID).Return(
		&entities.ActionRegistry{OutputParameterSchema: buildOutputSchema([]map[string]string{{"name": "email", "outputPath": "$.email"}})}, nil)

	exts, _, err := ex.preExtractChildColumns(context.Background(), col, map[string]interface{}{"email": "a@b.c"})
	require.ErrorIs(t, err, data.ErrCrossTableRefOutOfScope)
	assert.Empty(t, exts)
}

// Incremental dedup reads the last cells of the dedup column only when that column is in
// scope; GetLastNCellsByColumn is not expected here and would panic.
func TestLoadIncrementalDedupKeys_OutOfScopeColumnIsNotRead(t *testing.T) {
	dm := &MockDataManager{outOfScopeTargets: map[string]bool{"foreign-table:foreign-col": true}}
	ex := createTestExecutor(dm)
	mapping := map[string]string{"email": `{"tableInstanceId":"foreign-table","columnId":"foreign-col"}`}

	keys, _, err := ex.loadIncrementalDedupKeys(context.Background(), "run-table", mapping, "email", 10)
	require.ErrorIs(t, err, data.ErrCrossTableRefOutOfScope)
	assert.Empty(t, keys)
}

// A plain column id used as dedup key must belong to the table being run.
func TestLoadIncrementalDedupKeys_PlainColumnOfOtherTableIsNotRead(t *testing.T) {
	dm := &MockDataManager{outOfScopeTargets: map[string]bool{"run-table:foreign-col": true}}
	ex := createTestExecutor(dm)

	_, _, err := ex.loadIncrementalDedupKeys(context.Background(), "run-table", map[string]string{"email": "foreign-col"}, "email", 10)
	require.ErrorIs(t, err, data.ErrCrossTableRefOutOfScope)
}

func TestLoadIncrementalDedupKeys_InScopeColumnIsRead(t *testing.T) {
	dm := &MockDataManager{}
	ex := createTestExecutor(dm)
	v := "a@b.c"
	dm.mock.On("GetLastNCellsByColumn", mock.Anything, "own-col", 10, mock.Anything).
		Return([]*entities.CellData{{ValueText: &v}}, nil).Once()

	keys, colID, err := ex.loadIncrementalDedupKeys(context.Background(), "run-table", map[string]string{"email": "own-col"}, "email", 10)
	require.NoError(t, err)
	assert.Equal(t, "own-col", colID)
	assert.True(t, keys[v])
}

// Resetting child cells to idle writes no cell for an out-of-scope cross-table column; the
// same-table child is still reset.
func TestUpdateChildStatusesToIdle_SkipsOutOfScopeCrossTableColumn(t *testing.T) {
	dm := &MockDataManager{outOfScopeTargets: map[string]bool{"foreign-table:foreign-col": true}}
	ex := createTestExecutor(dm)
	cfg, _ := json.Marshal(map[string]interface{}{"output_mapping": map[string]interface{}{
		"a": "own-child",
		"b": map[string]interface{}{"tableInstanceId": "foreign-table", "columnId": "foreign-col"},
	}})
	col := buildProcessorColumn(string(cfg))
	col.TableInstanceID = "run-table"
	dm.mock.On("BulkUpsertCells", mock.Anything, mock.MatchedBy(func(cells []entities.CellData) bool {
		return len(cells) == 1 && cells[0].ColumnID == "own-child"
	})).Return(nil).Once()

	require.NoError(t, ex.updateChildStatusesToIdle(context.Background(), col, "row-1", "job-1"))
	dm.mock.AssertExpectations(t)
}
