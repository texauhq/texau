package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// Tables used below: tbl-a is the table being edited, tbl-c is a sibling in the same workspace
// and workbook, and tbl-b belongs to another workspace.
const (
	scopeSrcTable     = "tbl-a"
	scopeSiblingTable = "tbl-c"
	scopeForeignTable = "tbl-b"
)

type crossTableScopeRepo struct {
	crossTableMockRepo
	tableLookups int
}

func (r *crossTableScopeRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	return &models.TableColumn{ID: columnID, TableInstanceID: tableID, ColumnType: "processor"}, nil
}

func newCrossTableScopeService() (*service, *crossTableScopeRepo) {
	wb1, wb2 := "wb-1", "wb-2"
	tables := map[string]*models.TableInstance{
		scopeSrcTable:     {ID: scopeSrcTable, WorkspaceID: "ws-1", WorkbookID: &wb1},
		scopeSiblingTable: {ID: scopeSiblingTable, WorkspaceID: "ws-1", WorkbookID: &wb1},
		scopeForeignTable: {ID: scopeForeignTable, WorkspaceID: "ws-2", WorkbookID: &wb2},
	}
	columns := map[string]*models.TableColumn{
		"col-c": {ID: "col-c", TableInstanceID: scopeSiblingTable},
		"col-b": {ID: "col-b", TableInstanceID: scopeForeignTable},
	}
	repo := &crossTableScopeRepo{}
	repo.getTableByIDFn = func(_ context.Context, id, wsID string) (*models.TableInstance, error) {
		repo.tableLookups++
		t, ok := tables[id]
		if !ok || (wsID != "" && t.WorkspaceID != wsID) {
			return nil, errors.New("table not found")
		}
		return t, nil
	}
	repo.getColumnByIDFn = func(_ context.Context, id string) (*models.TableColumn, error) {
		if c, ok := columns[id]; ok {
			return c, nil
		}
		return nil, errors.New("column not found")
	}
	s := newCrossTableTestService(&repo.crossTableMockRepo)
	s.repo = repo
	return s, repo
}

const foreignRefString = `{"tableInstanceId":"tbl-b","columnId":"col-b"}`

// A cross-table reference sent as a JSON string is what the workflow service parses as a
// reference, so it must be checked like the object form.
func TestUpdateTableColumn_RejectsStringCrossTableRefToOtherWorkspace(t *testing.T) {
	s, _ := newCrossTableScopeService()
	_, err := s.UpdateTableColumn(context.Background(), scopeSrcTable, "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"email": foreignRefString}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "input_mapping")
}

func TestUpdateTableColumn_RejectsObjectCrossTableRefToOtherWorkspace(t *testing.T) {
	s, _ := newCrossTableScopeService()
	_, err := s.UpdateTableColumn(context.Background(), scopeSrcTable, "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{
			"email": map[string]interface{}{"tableInstanceId": scopeForeignTable, "columnId": "col-b"},
		}},
	})
	require.Error(t, err)
}

func TestUpdateTableColumn_RejectsCrossTableOutputRefToOtherWorkspace(t *testing.T) {
	s, _ := newCrossTableScopeService()
	_, err := s.UpdateTableColumn(context.Background(), scopeSrcTable, "ws-1", "col-a", &requests.UpdateColumnRequest{
		ProcessorConfig: map[string]interface{}{"output_mapping": map[string]interface{}{
			"email": map[string]interface{}{"tableInstanceId": scopeForeignTable, "columnId": "col-b"},
		}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "output_mapping")
}

func TestCreateWaterfallGroup_RejectsCrossTableRefToOtherWorkspace(t *testing.T) {
	s, _ := newCrossTableScopeService()
	_, err := s.CreateWaterfallGroup(context.Background(), scopeSrcTable, "ws-1", &requests.CreateWaterfallGroupRequest{
		Name:                   "wf",
		AggregatedInputMapping: map[string]interface{}{"email": foreignRefString},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "aggregatedInputMapping")
}

func TestUpdateWaterfallGroup_RejectsCrossTableRefToOtherWorkspace(t *testing.T) {
	s, _ := newCrossTableScopeService()
	_, err := s.UpdateWaterfallGroup(context.Background(), scopeSrcTable, "ws-1", "grp-1", &requests.UpdateWaterfallGroupRequest{
		AggregatedInputMapping: map[string]interface{}{"email": foreignRefString},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "aggregatedInputMapping")
}

func TestValidateCrossTableRefsInConfigs_SameWorkspaceRefsAccepted(t *testing.T) {
	s, _ := newCrossTableScopeService()
	err := s.validateCrossTableRefsInConfigs(context.Background(), scopeSrcTable,
		map[string]interface{}{"input_mapping": map[string]interface{}{
			"a": `{"tableInstanceId":"tbl-c","columnId":"col-c"}`,
			"b": map[string]interface{}{"tableInstanceId": scopeSiblingTable, "columnId": "col-c"},
		}},
		nil,
		map[string]interface{}{"output_mapping": map[string]interface{}{
			"c": map[string]interface{}{"tableInstanceId": scopeSiblingTable, "columnId": "col-c"},
			"d": true,
		}},
	)
	assert.NoError(t, err)
}

// Values that are not cross-table references stay literals and are not looked up.
func TestValidateCrossTableRefsInConfigs_LiteralsUntouched(t *testing.T) {
	s, repo := newCrossTableScopeService()
	err := s.validateCrossTableRefsInConfigs(context.Background(), scopeSrcTable,
		map[string]interface{}{"input_mapping": map[string]interface{}{
			"plain":    "hello",
			"brace":    "{not json}",
			"object":   `{"name":"x","columnId":"col-b"}`,
			"empty":    `{"tableInstanceId":""}`,
			"template": "{{0190b0c5-8f17-7b37-873a-972c5ce71834}}",
			"number":   42,
			"list":     []interface{}{"tbl-b"},
			"no_table": map[string]interface{}{"columnId": "col-b"},
		}},
	)
	assert.NoError(t, err)
	assert.Zero(t, repo.tableLookups)
}

// The workflow service decodes keys case-insensitively, so a differently cased key is still a
// reference and is checked.
func TestValidateCrossTableRefsInConfigs_CaseVariantKeyIsChecked(t *testing.T) {
	s, _ := newCrossTableScopeService()
	err := s.validateCrossTableRefsInConfigs(context.Background(), scopeSrcTable,
		map[string]interface{}{"input_mapping": map[string]interface{}{
			"email": map[string]interface{}{"TableInstanceID": scopeForeignTable, "columnId": "col-b"},
		}},
	)
	require.Error(t, err)
}

func TestValidateCrossTableRef_OtherWorkspaceLooksLikeMissing(t *testing.T) {
	s, _ := newCrossTableScopeService()
	err := s.validateCrossTableRef(context.Background(), scopeSrcTable, scopeForeignTable, "col-b")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.NotContains(t, err.Error(), "workspace")
}

func TestCrossTableRefFromValue(t *testing.T) {
	tbl, col, ok := crossTableRefFromValue(`{"tableInstanceId":"t1","columnId":"c1"}`)
	assert.True(t, ok)
	assert.Equal(t, "t1", tbl)
	assert.Equal(t, "c1", col)

	tbl, col, ok = crossTableRefFromValue(map[string]interface{}{"tableInstanceId": "t2", "columnId": "c2", "extra": 1})
	assert.True(t, ok)
	assert.Equal(t, "t2", tbl)
	assert.Equal(t, "c2", col)

	_, _, ok = crossTableRefFromValue(` {"tableInstanceId":"t1"}`) // leading space: workflow treats it as a literal
	assert.False(t, ok)
	_, _, ok = crossTableRefFromValue(`{"tableInstanceId":7}`)
	assert.False(t, ok)
}

// Column writes other than the waterfall template path require the same workspace only: a
// reference to a table of another workbook in the same workspace is accepted.
func TestValidateCrossTableRefsInConfigs_OtherWorkbookSameWorkspaceAccepted(t *testing.T) {
	s, repo := newCrossTableScopeService()
	wb9 := "wb-9"
	inner := repo.getTableByIDFn
	repo.getTableByIDFn = func(ctx context.Context, id, wsID string) (*models.TableInstance, error) {
		if id == "tbl-d" {
			return &models.TableInstance{ID: "tbl-d", WorkspaceID: "ws-1", WorkbookID: &wb9}, nil
		}
		return inner(ctx, id, wsID)
	}
	innerCol := repo.getColumnByIDFn
	repo.getColumnByIDFn = func(ctx context.Context, id string) (*models.TableColumn, error) {
		if id == "col-d" {
			return &models.TableColumn{ID: "col-d", TableInstanceID: "tbl-d"}, nil
		}
		return innerCol(ctx, id)
	}
	err := s.validateCrossTableRefsInConfigs(context.Background(), scopeSrcTable,
		map[string]interface{}{"input_mapping": map[string]interface{}{"a": `{"tableInstanceId":"tbl-d","columnId":"col-d"}`}})
	assert.NoError(t, err)

	// The waterfall template path keeps its same-workbook rule.
	err = s.validateCrossTableRef(context.Background(), scopeSrcTable, "tbl-d", "col-d")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "same workbook")
}
