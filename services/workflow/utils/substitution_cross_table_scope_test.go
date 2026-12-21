package utils

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// recordingCrossTableDM records the cross-table lookups it receives and answers every one with
// a cell, like the old unscoped query did for any table and column id.
type recordingCrossTableDM struct {
	calls []string
}

func (d *recordingCrossTableDM) GetCell(context.Context, string, string) (*entities.CellData, error) {
	return nil, nil
}

func (d *recordingCrossTableDM) GetCellByTableAndColumn(_ context.Context, sourceTableID, tableInstanceID, columnID string, _ int) (*entities.CellData, error) {
	d.calls = append(d.calls, sourceTableID+">"+tableInstanceID+":"+columnID)
	return &entities.CellData{Value: "foreign value"}, nil
}

func (d *recordingCrossTableDM) LookupCellByKey(_ context.Context, _, _, _, _, _ string) (*entities.CellData, error) {
	return nil, nil
}

func (d *recordingCrossTableDM) LookupCountByKey(_ context.Context, _, _, _, _ string) (int, error) {
	return 0, nil
}

func crossTableScopeRequest(tableID string, dm DataManagerInterface) *ExecutionRequest {
	return &ExecutionRequest{
		TableID:  tableID,
		RowIndex: 0,
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{InputMapping: map[string]string{
			"email": `{"tableInstanceId":"tbl-other","columnId":"col-email"}`,
		}}},
		DataManager: dm,
	}
}

// Without the executing table the lookup cannot be limited to its workspace, so the reference
// must resolve as not found without reading anything.
func TestResolveValue_CrossTableRef_WithoutExecutingTableIsNotRead(t *testing.T) {
	dm := &recordingCrossTableDM{}
	_, found := resolveValue("email", crossTableScopeRequest("", dm), SubstitutionOptions{InputMappingMode: InputMappingModeColumnID})
	assert.False(t, found)
	assert.Empty(t, dm.calls, "no cross-table read without the executing table")
}

// The table being run is passed to the data manager, which limits the read to its workspace.
func TestResolveValue_CrossTableRef_PassesExecutingTable(t *testing.T) {
	dm := &recordingCrossTableDM{}
	value, found := resolveValue("email", crossTableScopeRequest("tbl-run", dm), SubstitutionOptions{InputMappingMode: InputMappingModeColumnID})
	assert.True(t, found)
	assert.Equal(t, "foreign value", value)
	assert.Equal(t, []string{"tbl-run>tbl-other:col-email"}, dm.calls)
}

// A reference the data manager refuses (other workspace) resolves as not found.
func TestResolveValue_CrossTableRef_RefusedLookupIsNotFound(t *testing.T) {
	dm := &MockDataManager{} // answers every cross-table lookup with no cell
	_, found := resolveValue("email", crossTableScopeRequest("tbl-run", dm), SubstitutionOptions{InputMappingMode: InputMappingModeColumnID})
	assert.False(t, found)
}

// Strings that start with "{" but are not cross-table references stay literal values: no lookup.
func TestParseCrossTableRef_LiteralBraceStrings(t *testing.T) {
	for _, raw := range []string{`{`, `{not json}`, `{"columnId":"c"}`, `{"tableInstanceId":""}`, `{"tableInstanceId":5}`, `{{col-uuid}}`} {
		_, ok := ParseCrossTableRef(raw)
		assert.False(t, ok, raw)
	}
}

type scopeChecker struct {
	refused map[string]bool
	calls   []string
}

func (c *scopeChecker) CheckCrossTableTarget(_ context.Context, sourceTableID, targetTableID, columnID string) error {
	c.calls = append(c.calls, sourceTableID+">"+targetTableID+":"+columnID)
	if c.refused[targetTableID+":"+columnID] {
		return errors.New("out of scope")
	}
	return nil
}

// The pre-execution gate checks every cross-table output reference against the table being
// run and stops at the first refused one; plain column ids and literals are not references.
func TestCheckCrossTableOutputRefs(t *testing.T) {
	mapping := map[string]string{
		"a": "plain-col",
		"b": `{"tableInstanceId":"tbl-ok","columnId":"col-ok"}`,
		"c": `{"tableInstanceId":"tbl-foreign","columnId":"col-x"}`,
	}
	c := &scopeChecker{refused: map[string]bool{"tbl-foreign:col-x": true}}
	err := CheckCrossTableOutputRefs(context.Background(), c, "tbl-run", mapping)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), `output "c"`)
	assert.Equal(t, []string{"tbl-run>tbl-ok:col-ok", "tbl-run>tbl-foreign:col-x"}, c.calls)

	c = &scopeChecker{}
	assert.NoError(t, CheckCrossTableOutputRefs(context.Background(), c, "tbl-run", map[string]string{"a": "plain-col", "b": "{literal"}))
	assert.Empty(t, c.calls)

	assert.Error(t, CheckCrossTableOutputRefs(context.Background(), nil, "tbl-run", mapping), "nil checker fails closed")
}
