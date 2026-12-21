package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	formulaValidator "github.com/texauhq/texau-v3-workflows/services/backend/internal/formula/validator"
)

type crossTableWriteRepo struct {
	nopRepo
	tables  map[string]*models.TableInstance
	columns map[string]*models.TableColumn
}

func (r *crossTableWriteRepo) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	t, ok := r.tables[tableID]
	if !ok || (workspaceID != "" && t.WorkspaceID != workspaceID) {
		return nil, errors.New("table not found")
	}
	return t, nil
}

func (r *crossTableWriteRepo) GetColumnByID(_ context.Context, columnID string) (*models.TableColumn, error) {
	c, ok := r.columns[columnID]
	if !ok {
		return nil, errors.New("column not found")
	}
	return c, nil
}

func (r *crossTableWriteRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	c, ok := r.columns[columnID]
	if !ok || c.TableInstanceID != tableID {
		return nil, errors.New("column not found")
	}
	return c, nil
}

func TestCrossTableWriteToTable_ValidationAndHopGuard(t *testing.T) {
	const (
		ws1       = "00000000-0000-4000-8000-000000000001"
		ws2       = "00000000-0000-4000-8000-000000000002"
		srcTable  = "00000000-0000-4000-8000-000000000010"
		dstTable  = "00000000-0000-4000-8000-000000000020"
		forTable  = "00000000-0000-4000-8000-000000000030"
		srcCol    = "00000000-0000-4000-8000-000000000101"
		dstKeyCol = "00000000-0000-4000-8000-000000000201"
		forCol    = "00000000-0000-4000-8000-000000000301"
	)

	repo := &crossTableWriteRepo{
		tables: map[string]*models.TableInstance{
			srcTable: {ID: srcTable, WorkspaceID: ws1},
			dstTable: {ID: dstTable, WorkspaceID: ws1},
			forTable: {ID: forTable, WorkspaceID: ws2},
		},
		columns: map[string]*models.TableColumn{
			srcCol:    {ID: srcCol, TableInstanceID: srcTable},
			dstKeyCol: {ID: dstKeyCol, TableInstanceID: dstTable},
			forCol:    {ID: forCol, TableInstanceID: forTable},
		},
	}

	svc := &service{
		repo:   repo,
		logger: quietLogger(),
		config: &entities.Config{},
	}

	ctx := context.Background()

	// Valid Write-to-Table config in same workspace passes (max saved hopDepth is 4).
	err := svc.validateCrossTableRefsInConfigs(ctx, srcTable, map[string]interface{}{
		"type": "write_to_table",
		"write_to_table": map[string]interface{}{
			"targetTableId":    dstTable,
			"dedupKeyColumnId": dstKeyCol,
			"columnMappings": map[string]interface{}{
				dstKeyCol: srcCol,
			},
			"hopDepth": 4,
		},
	})
	require.NoError(t, err)

	// HopDepth >= 5 is rejected so saved columns can execute at least one hop.
	err = svc.validateCrossTableRefsInConfigs(ctx, srcTable, map[string]interface{}{
		"type": "write_to_table",
		"write_to_table": map[string]interface{}{
			"targetTableId":    dstTable,
			"dedupKeyColumnId": dstKeyCol,
			"columnMappings": map[string]interface{}{
				dstKeyCol: srcCol,
			},
			"hopDepth": 5,
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "hopDepth")

	// Flat root type="write_to_table" without nested write_to_table block is rejected.
	err = svc.validateCrossTableRefsInConfigs(ctx, srcTable, map[string]interface{}{
		"type":             "write_to_table",
		"targetTableId":    dstTable,
		"dedupKeyColumnId": dstKeyCol,
		"columnMappings": map[string]interface{}{
			dstKeyCol: srcCol,
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nested")

	// Cross-workspace target is rejected.
	err = svc.validateCrossTableRefsInConfigs(ctx, srcTable, map[string]interface{}{
		"type": "write_to_table",
		"write_to_table": map[string]interface{}{
			"targetTableId":    forTable,
			"dedupKeyColumnId": forCol,
			"columnMappings": map[string]interface{}{
				forCol: srcCol,
			},
		},
	})
	require.Error(t, err)

	// dedupKeyColumnId missing from columnMappings is rejected.
	err = svc.validateCrossTableRefsInConfigs(ctx, srcTable, map[string]interface{}{
		"type": "write_to_table",
		"write_to_table": map[string]interface{}{
			"targetTableId":    dstTable,
			"dedupKeyColumnId": dstKeyCol,
			"columnMappings": map[string]interface{}{
				"other-col": srcCol,
			},
		},
	})
	require.Error(t, err)
}

func TestFormulaValidator_SupportsLookupAndRowID(t *testing.T) {
	v := formulaValidator.NewWithMetadata(map[string]string{
		"email": "text",
	})

	for _, formula := range []string{
		`LOOKUP("tbl-1", "col-m", {{email}}, "col-r")`,
		`LOOKUP_COUNT("tbl-1", "col-m", {{email}})`,
		`LOOKUP_ROW_ID("tbl-1", "col-m", {{email}})`,
		`ROW_ID()`,
	} {
		res := v.Validate(formula)
		assert.True(t, res.Valid, "expected valid formula %q, got errors: %+v", formula, res.Errors)
	}

	// ROW_ID() with extra argument must fail validation.
	bad := v.Validate(`ROW_ID("unexpected")`)
	assert.False(t, bad.Valid)
}

func TestAgentGuardCellWrites_BlocksWriteToTableAutoTrigger(t *testing.T) {
	wttCol := models.TableColumn{
		ID:              colID(2),
		TableInstanceID: polTable,
		ColumnType:      "out",
		ColumnOrder:     1,
		OutConfig: models.JSONB{
			"type": "write_to_table",
			"write_to_table": map[string]interface{}{
				"targetTableId":    "00000000-0000-4000-8000-000000000099",
				"dedupKeyColumnId": "00000000-0000-4000-8000-000000000901",
				"columnMappings": map[string]interface{}{
					"00000000-0000-4000-8000-000000000901": colID(1),
				},
			},
			"run_settings": map[string]interface{}{
				"auto_trigger": true,
			},
		},
	}
	s, _ := newPolicyService(t, staticCol(1, 0), wttCol, staticCol(3, 2))

	requireRefused(t, s.agentGuardCellWrites(agentCtx(), polTable, polWS, edits(colID(1))))
	assert.NoError(t, s.agentGuardCellWrites(agentCtx(), polTable, polWS, edits(colID(3))), "nothing auto-triggers from column 3")
}

func TestHandleInputMappingChanges_WriteToTableCleanup(t *testing.T) {
	const (
		tblID = "00000000-0000-4000-8000-000000000010"
		col1  = "00000000-0000-4000-8000-000000000101"
		col2  = "00000000-0000-4000-8000-000000000102"
		dst1  = "00000000-0000-4000-8000-000000000901"
		dst2  = "00000000-0000-4000-8000-000000000902"
	)
	svc := &service{
		repo: &crossTableWriteRepo{
			columns: map[string]*models.TableColumn{
				col1: {ID: col1, TableInstanceID: tblID, ColumnType: "static"},
				col2: {ID: col2, TableInstanceID: tblID, ColumnType: "static"},
			},
		},
		logger: quietLogger(),
		config: &entities.Config{},
	}
	col := &models.TableColumn{
		ID:              "00000000-0000-4000-8000-000000000201",
		TableInstanceID: tblID,
		ColumnType:      "out",
		AutoUpdate:      true,
		OutConfig: models.JSONB{
			"type": "write_to_table",
			"write_to_table": map[string]interface{}{
				"targetTableId":    "00000000-0000-4000-8000-000000000099",
				"dedupKeyColumnId": dst1,
				"columnMappings": map[string]interface{}{
					dst1: col1,
					dst2: "{{" + col2 + "}}",
				},
			},
			"run_settings": map[string]interface{}{
				"auto_trigger":    true,
				"depends_on":      []interface{}{col1, col2},
				"trigger_columns": []interface{}{col1, col2},
			},
		},
	}

	ctx := context.Background()
	extracted := svc.extractInputMappingIDsFromColumn(ctx, col)
	assert.ElementsMatch(t, []string{col1, col2}, extracted)

	// Re-map dst1 from col1 to col2 on update; col1 must be cleaned from depends_on.
	req := &requests.UpdateColumnRequest{
		OutConfig: map[string]interface{}{
			"type": "write_to_table",
			"write_to_table": map[string]interface{}{
				"targetTableId":    "00000000-0000-4000-8000-000000000099",
				"dedupKeyColumnId": dst1,
				"columnMappings": map[string]interface{}{
					dst1: col2,
					dst2: "{{" + col2 + "}}",
				},
			},
			"run_settings": map[string]interface{}{
				"auto_trigger":    true,
				"depends_on":      []interface{}{col1, col2},
				"trigger_columns": []interface{}{col1, col2},
			},
		},
	}
	require.NoError(t, svc.handleInputMappingChanges(ctx, col, req))

	rs, ok := req.OutConfig["run_settings"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, []interface{}{col2}, rs["depends_on"])
}
