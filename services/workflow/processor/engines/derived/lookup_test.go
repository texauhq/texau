package derived

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type lookupStubRow struct {
	id        string
	tableID   string
	createdAt time.Time
	deleted   bool
	cells     map[string]any
}

type lookupStubDataManager struct {
	workspaces map[string]string // tableID -> workspaceID
	columns    map[string]string // columnID -> tableID
	rows       []*lookupStubRow
}

func newLookupStubDataManager() *lookupStubDataManager {
	return &lookupStubDataManager{
		workspaces: make(map[string]string),
		columns:    make(map[string]string),
	}
}

func (m *lookupStubDataManager) GetCell(_ context.Context, rowID, columnID string) (*entities.CellData, error) {
	for _, r := range m.rows {
		if r.id == rowID && !r.deleted {
			if val, ok := r.cells[columnID]; ok {
				return &entities.CellData{RowID: rowID, ColumnID: columnID, Value: val}, nil
			}
		}
	}
	return nil, errors.New("not found")
}

func (m *lookupStubDataManager) GetCellByTableAndColumn(_ context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error) {
	if sourceTableID == "" || m.workspaces[sourceTableID] == "" || m.workspaces[sourceTableID] != m.workspaces[tableInstanceID] {
		return nil, errors.New("cross-table reference is outside the workspace of the table being run")
	}
	if m.columns[columnID] != tableInstanceID {
		return nil, errors.New("column not in target table")
	}
	var active []*lookupStubRow
	for _, r := range m.rows {
		if r.tableID == tableInstanceID && !r.deleted {
			active = append(active, r)
		}
	}
	sort.Slice(active, func(i, j int) bool {
		if !active[i].createdAt.Equal(active[j].createdAt) {
			return active[i].createdAt.Before(active[j].createdAt)
		}
		return active[i].id < active[j].id
	})
	if rowIndex < 0 || rowIndex >= len(active) {
		return nil, errors.New("row not found")
	}
	val := active[rowIndex].cells[columnID]
	return &entities.CellData{RowID: active[rowIndex].id, ColumnID: columnID, Value: val}, nil
}

func (m *lookupStubDataManager) matchingRows(sourceTableID, targetTableID, matchColumnID, searchValue string) ([]*lookupStubRow, error) {
	if sourceTableID == "" || m.workspaces[sourceTableID] == "" || m.workspaces[sourceTableID] != m.workspaces[targetTableID] {
		return nil, errors.New("cross-table reference is outside the workspace of the table being run")
	}
	if m.columns[matchColumnID] != targetTableID {
		return nil, errors.New("match column does not belong to target table")
	}
	if searchValue == "" {
		return nil, nil
	}
	needle := strings.ToLower(searchValue)
	var matches []*lookupStubRow
	for _, r := range m.rows {
		if r.tableID != targetTableID || r.deleted {
			continue
		}
		if raw, ok := r.cells[matchColumnID]; ok && raw != nil {
			if strings.ToLower(strings.TrimSpace(toStringForStub(raw))) == needle {
				matches = append(matches, r)
			}
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if !matches[i].createdAt.Equal(matches[j].createdAt) {
			return matches[i].createdAt.Before(matches[j].createdAt)
		}
		return matches[i].id < matches[j].id
	})
	return matches, nil
}

func toStringForStub(v any) string {
	switch t := v.(type) {
	case string:
		return t
	default:
		return ""
	}
}

func (m *lookupStubDataManager) LookupCellByKey(_ context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error) {
	if returnColumnID != "" && m.columns[returnColumnID] != targetTableID {
		return nil, errors.New("return column does not belong to target table")
	}
	matches, err := m.matchingRows(sourceTableID, targetTableID, matchColumnID, searchValue)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, nil
	}
	earliest := matches[0]
	if returnColumnID == "" {
		return &entities.CellData{RowID: earliest.id}, nil
	}
	return &entities.CellData{
		RowID:    earliest.id,
		ColumnID: returnColumnID,
		Value:    earliest.cells[returnColumnID],
	}, nil
}

func (m *lookupStubDataManager) LookupCountByKey(_ context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error) {
	matches, err := m.matchingRows(sourceTableID, targetTableID, matchColumnID, searchValue)
	if err != nil {
		return 0, err
	}
	return len(matches), nil
}

func TestLookup_KeyedMatchSurvivesReorderAndDeleteAndReturnsEarliest(t *testing.T) {
	dm := newLookupStubDataManager()
	dm.workspaces["tbl-src"] = "ws-1"
	dm.workspaces["tbl-accounts"] = "ws-1"
	dm.workspaces["tbl-foreign"] = "ws-2"

	dm.columns["col-domain"] = "tbl-accounts"
	dm.columns["col-tier"] = "tbl-accounts"
	dm.columns["col-foreign"] = "tbl-foreign"

	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	// Insert out of chronological order (later row first in slice) to prove createdAt ASC wins over slice/insertion order.
	rowDeleted := &lookupStubRow{
		id:        "row-deleted",
		tableID:   "tbl-accounts",
		createdAt: t0,
		deleted:   true,
		cells:     map[string]any{"col-domain": "acme.com", "col-tier": "Deleted"},
	}
	rowLatest := &lookupStubRow{
		id:        "row-latest",
		tableID:   "tbl-accounts",
		createdAt: t0.Add(2 * time.Hour),
		cells:     map[string]any{"col-domain": "ACME.COM", "col-tier": "Starter"},
	}
	rowEarliest := &lookupStubRow{
		id:        "row-earliest",
		tableID:   "tbl-accounts",
		createdAt: t0.Add(1 * time.Hour),
		cells:     map[string]any{"col-domain": "Acme.com", "col-tier": "Enterprise"},
	}
	rowOther := &lookupStubRow{
		id:        "row-other",
		tableID:   "tbl-accounts",
		createdAt: t0.Add(30 * time.Minute),
		cells:     map[string]any{"col-domain": "beta.io", "col-tier": "Pro"},
	}
	dm.rows = []*lookupStubRow{rowDeleted, rowLatest, rowOther, rowEarliest}

	fe := NewFormulaEvaluatorWithContext(
		map[string]any{"col-src-domain": "acme.com"},
		FormulaContext{
			Ctx:         context.Background(),
			TableID:     "tbl-src",
			RowID:       "src-row-42",
			DataManager: dm,
		},
	)

	// 1. Keyed LOOKUP returns earliest non-deleted match ("Enterprise" from row-earliest), case-insensitively.
	val, err := fe.Evaluate(`LOOKUP("tbl-accounts", "col-domain", {{col-src-domain}}, "col-tier")`)
	require.NoError(t, err)
	assert.Equal(t, "Enterprise", val)

	// 2. Reordering rows in target table (e.g. prepending new rows) still finds the exact keyed match.
	dm.rows = append([]*lookupStubRow{
		{id: "row-new-top", tableID: "tbl-accounts", createdAt: t0.Add(-1 * time.Hour), cells: map[string]any{"col-domain": "gamma.ai", "col-tier": "Free"}},
	}, dm.rows...)
	valAfterReorder, err := fe.Evaluate(`LOOKUP("tbl-accounts", "col-domain", {{col-src-domain}}, "col-tier")`)
	require.NoError(t, err)
	assert.Equal(t, "Enterprise", valAfterReorder)

	// 3. Soft-deleting the earliest match falls back cleanly to the next earliest ("Starter").
	rowEarliest.deleted = true
	valAfterDelete, err := fe.Evaluate(`LOOKUP("tbl-accounts", "col-domain", {{col-src-domain}}, "col-tier")`)
	require.NoError(t, err)
	assert.Equal(t, "Starter", valAfterDelete)

	// 4. LOOKUP_COUNT counts only non-deleted matches.
	countVal, err := fe.Evaluate(`LOOKUP_COUNT("tbl-accounts", "col-domain", {{col-src-domain}})`)
	require.NoError(t, err)
	assert.Equal(t, float64(1), countVal)

	// 5. LOOKUP_ROW_ID returns the earliest active matching row ID.
	rowIDVal, err := fe.Evaluate(`LOOKUP_ROW_ID("tbl-accounts", "col-domain", {{col-src-domain}})`)
	require.NoError(t, err)
	assert.Equal(t, "row-latest", rowIDVal)

	// 6. No match returns nil (not an error) and LOOKUP_COUNT returns 0.
	missVal, err := fe.Evaluate(`LOOKUP("tbl-accounts", "col-domain", "unknown.org", "col-tier")`)
	require.NoError(t, err)
	assert.Nil(t, missVal)

	missCount, err := fe.Evaluate(`LOOKUP_COUNT("tbl-accounts", "col-domain", "unknown.org")`)
	require.NoError(t, err)
	assert.Equal(t, float64(0), missCount)

	// 7. ROW_ID() returns the current source row ID.
	curRowID, err := fe.Evaluate(`ROW_ID()`)
	require.NoError(t, err)
	assert.Equal(t, "src-row-42", curRowID)

	// 8. Cross-workspace lookup is rejected.
	_, err = fe.Evaluate(`LOOKUP("tbl-foreign", "col-foreign", "acme.com", "col-foreign")`)
	require.Error(t, err)
}

func TestLookup_DerivedEngineExecuteAndLegacyPositionalFallback(t *testing.T) {
	dm := newLookupStubDataManager()
	dm.workspaces["tbl-src"] = "ws-1"
	dm.workspaces["tbl-target"] = "ws-1"
	dm.columns["col-key"] = "tbl-target"
	dm.columns["col-val"] = "tbl-target"
	dm.rows = []*lookupStubRow{
		{
			id:        "target-row-1",
			tableID:   "tbl-target",
			createdAt: time.Now(),
			cells:     map[string]any{"col-key": "lead@acme.com", "col-val": "VIP"},
		},
	}

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	eng := NewEngine(nil, nil, logger)

	req := &utils.ExecutionRequest{
		TableID:     "tbl-src",
		RowId:       "src-row-99",
		DataManager: dm,
		Node: &entities.Node{
			ID:   "derived-col",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: `IF(LOOKUP_COUNT("tbl-target", "col-key", {{email}}) > 0, CONCAT(LOOKUP("tbl-target", "col-key", {{email}}, "col-val"), ":", ROW_ID()), "none")`,
			},
		},
		CellData: map[string]*entities.CellData{
			"email": {Value: "lead@acme.com"},
		},
	}

	res, err := eng.Execute(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, entities.CellStatusCompleted, res.Status)
	assert.Equal(t, "VIP:src-row-99", res.Value)

	// Verify legacy positional {tableInstanceId, columnId} cross-table ref still resolves as fallback.
	subReq := &utils.ExecutionRequest{
		TableID:     "tbl-src",
		RowId:       "src-row-99",
		RowIndex:    0,
		DataManager: dm,
		Node: &entities.Node{
			ID:   "proc-col",
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{
					"tier": `{"tableInstanceId":"tbl-target","columnId":"col-val"}`,
				},
			},
		},
	}
	subMap, subRes := utils.SubstituteMap(
		map[string]interface{}{"tier": "{{tier}}"},
		subReq,
		utils.SubstitutionOptions{
			InputMappingMode: utils.InputMappingModeColumnID,
		},
	)
	assert.True(t, subRes.AllReplaced)
	assert.Equal(t, "VIP", subMap["tier"])
}
