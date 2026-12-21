package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

type crossTableRBACRepo struct {
	nopRepo
	tables         map[string]*models.TableInstance
	columns        map[string]*models.TableColumn
	workbooks      map[string]*models.Workbook
	wsMembers      map[string]models.WorkspaceRole
	wbMemberCounts map[string]int64
	wbMembers      map[string]map[string]models.WorkspaceRole
	rows           []models.TableRow
	createdJobs    int
	getTableErr    error
	errTableID     string
}

func (r *crossTableRBACRepo) GetTableByID(_ context.Context, id, wsID string) (*models.TableInstance, error) {
	if r.getTableErr != nil && (r.errTableID == "" || r.errTableID == id) {
		return nil, r.getTableErr
	}
	t, ok := r.tables[id]
	if !ok || (wsID != "" && t.WorkspaceID != wsID) {
		return nil, errors.New("table not found")
	}
	return t, nil
}

func (r *crossTableRBACRepo) GetTableByIDWithColumns(_ context.Context, id, wsID string) (*models.TableInstance, error) {
	t, ok := r.tables[id]
	if !ok || (wsID != "" && t.WorkspaceID != wsID) {
		return nil, errors.New("table not found")
	}
	cp := *t
	return &cp, nil
}

func (r *crossTableRBACRepo) GetColumnByID(_ context.Context, colID string) (*models.TableColumn, error) {
	c, ok := r.columns[colID]
	if !ok {
		return nil, errors.New("column not found")
	}
	return c, nil
}

func (r *crossTableRBACRepo) GetColumnByTableIDAndColumnID(_ context.Context, tableID, colID string) (*models.TableColumn, error) {
	c, ok := r.columns[colID]
	if !ok || c.TableInstanceID != tableID {
		return nil, errors.New("column not found")
	}
	return c, nil
}

func (r *crossTableRBACRepo) GetAllTableColumns(_ context.Context, tableID, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
	var out []models.TableColumn
	for _, c := range r.columns {
		if c.TableInstanceID == tableID {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (r *crossTableRBACRepo) GetWorkbookByID(_ context.Context, wbID, wsID string) (*models.Workbook, error) {
	wb, ok := r.workbooks[wbID]
	if !ok || (wsID != "" && wb.WorkspaceID != wsID) {
		return nil, errors.New("workbook not found")
	}
	return wb, nil
}

func (r *crossTableRBACRepo) GetWorkspaceMember(_ context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
	role, ok := r.wsMembers[userID]
	if !ok {
		return nil, nil
	}
	return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: role}, nil
}

func (r *crossTableRBACRepo) CountWorkbookMembers(_ context.Context, wbID string) (int64, error) {
	return r.wbMemberCounts[wbID], nil
}

func (r *crossTableRBACRepo) GetWorkbookMember(_ context.Context, wbID, userID string) (*models.WorkbookMember, error) {
	if r.wbMembers[wbID] == nil {
		return nil, nil
	}
	role, ok := r.wbMembers[wbID][userID]
	if !ok {
		return nil, nil
	}
	return &models.WorkbookMember{WorkbookID: wbID, UserID: userID, Role: role}, nil
}

func (r *crossTableRBACRepo) GetAllTableRows(_ context.Context, _, _ string) ([]models.TableRow, error) {
	return r.rows, nil
}

func (r *crossTableRBACRepo) GetTableRowIDs(_ context.Context, _, _ string, _ int) ([]string, int, error) {
	ids := make([]string, len(r.rows))
	for i, row := range r.rows {
		ids[i] = row.ID
	}
	return ids, len(ids), nil
}

func (r *crossTableRBACRepo) FilterRowIDsWithCells(_ context.Context, rowIDs []string) ([]string, error) {
	return rowIDs, nil
}

func (r *crossTableRBACRepo) GetSubscriptionByWorkspaceID(_ context.Context, _ string) (*models.Subscription, error) {
	return &models.Subscription{}, nil
}

func (r *crossTableRBACRepo) CreateJobQueue(_ context.Context, _ *models.JobQueue) error {
	r.createdJobs++
	return nil
}

func newCrossTableRBACFixture() (*service, *crossTableRBACRepo) {
	const (
		wsID = "00000000-0000-4000-8000-000000000001"
	)
	wbOpen := "wb-open"
	wbRestricted := "wb-restricted"

	srcTableID := "00000000-0000-4000-8000-000000000010"
	dstTableID := "00000000-0000-4000-8000-000000000020"
	srcColID := "00000000-0000-4000-8000-000000000101"
	srcStaticColID := "00000000-0000-4000-8000-000000000102"
	dstColID := "00000000-0000-4000-8000-000000000201"
	dstKeyColID := "00000000-0000-4000-8000-000000000202"

	srcCol := models.TableColumn{ID: srcColID, TableInstanceID: srcTableID, ColumnType: "processor", ColumnOrder: 0}
	srcStaticCol := models.TableColumn{ID: srcStaticColID, TableInstanceID: srcTableID, ColumnType: "static", ColumnOrder: 1}
	dstCol := models.TableColumn{ID: dstColID, TableInstanceID: dstTableID, ColumnType: "static", ColumnOrder: 0}
	dstKeyCol := models.TableColumn{ID: dstKeyColID, TableInstanceID: dstTableID, ColumnType: "static", ColumnOrder: 1}

	repo := &crossTableRBACRepo{
		tables: map[string]*models.TableInstance{
			srcTableID: {
				ID:          srcTableID,
				WorkspaceID: wsID,
				WorkbookID:  &wbOpen,
				Columns:     []models.TableColumn{srcCol, srcStaticCol},
			},
			dstTableID: {
				ID:          dstTableID,
				WorkspaceID: wsID,
				WorkbookID:  &wbRestricted,
				Columns:     []models.TableColumn{dstCol, dstKeyCol},
			},
		},
		columns: map[string]*models.TableColumn{
			srcColID:       &srcCol,
			srcStaticColID: &srcStaticCol,
			dstColID:       &dstCol,
			dstKeyColID:    &dstKeyCol,
		},
		workbooks: map[string]*models.Workbook{
			wbOpen:       {ID: wbOpen, WorkspaceID: wsID, Name: "Open WB"},
			wbRestricted: {ID: wbRestricted, WorkspaceID: wsID, Name: "Restricted WB"},
		},
		wsMembers: map[string]models.WorkspaceRole{
			"user-nonmember": models.WorkspaceRoleEditor,
			"user-wb-viewer": models.WorkspaceRoleEditor,
			"user-wb-editor": models.WorkspaceRoleEditor,
			"user-ws-admin":  models.WorkspaceRoleAdmin,
		},
		wbMemberCounts: map[string]int64{
			wbOpen:       0,
			wbRestricted: 2,
		},
		wbMembers: map[string]map[string]models.WorkspaceRole{
			wbRestricted: {
				"user-wb-viewer": models.WorkspaceRoleViewer,
				"user-wb-editor": models.WorkspaceRoleEditor,
			},
		},
		rows: []models.TableRow{{ID: "row-1", TableInstanceID: srcTableID}},
	}

	cfg := &entities.Config{LogLevel: "error"}
	svc := &service{
		config:        cfg,
		repo:          repo,
		logger:        clients.NewLogger(cfg),
		eventProducer: &stubEventProducer{},
	}
	return svc, repo
}

func assertCrossTableForbidden(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	de, ok := backenderr.IsDomainError(err)
	require.True(t, ok, "expected DomainError, got %T: %v", err, err)
	assert.Equal(t, http.StatusForbidden, de.StatusCode)
}

func TestCrossTableWorkbookRBAC_ConfigValidation(t *testing.T) {
	const (
		srcTableID  = "00000000-0000-4000-8000-000000000010"
		dstTableID  = "00000000-0000-4000-8000-000000000020"
		srcStaticID = "00000000-0000-4000-8000-000000000102"
		dstColID    = "00000000-0000-4000-8000-000000000201"
		dstKeyColID = "00000000-0000-4000-8000-000000000202"
	)
	svc, _ := newCrossTableRBACFixture()

	inputCfg := map[string]interface{}{
		"input_mapping": map[string]interface{}{
			"domain": map[string]interface{}{"tableInstanceId": dstTableID, "columnId": dstColID},
		},
	}
	outputCfg := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"email": `{"tableInstanceId":"` + dstTableID + `","columnId":"` + dstColID + `"}`,
		},
	}
	wttCfg := map[string]interface{}{
		"type": "write_to_table",
		"write_to_table": map[string]interface{}{
			"targetTableId":    dstTableID,
			"dedupKeyColumnId": dstKeyColID,
			"columnMappings":   map[string]interface{}{dstKeyColID: srcStaticID},
		},
	}
	lookupCfg := map[string]interface{}{
		"formula": `LOOKUP("` + dstTableID + `", "` + dstKeyColID + `", {{` + srcStaticID + `}}, "` + dstColID + `")`,
	}

	t.Run("non-member of restricted target workbook is denied read, lookup, output, and write_to_table", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-nonmember")

		assertCrossTableForbidden(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, inputCfg))
		assertCrossTableForbidden(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, outputCfg))
		assertCrossTableForbidden(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, wttCfg))
		assertCrossTableForbidden(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, lookupCfg))
		assertCrossTableForbidden(t, svc.validateCrossTableRefsInMapping(ctx, srcTableID, "aggregatedInputMapping", inputCfg["input_mapping"].(map[string]interface{})))
	})

	t.Run("workbook VIEWER on target allows read and lookup, denies write/output_mapping/write_to_table", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-wb-viewer")

		require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, inputCfg))
		require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, lookupCfg))
		require.NoError(t, svc.validateCrossTableRefsInMapping(ctx, srcTableID, "aggregatedInputMapping", inputCfg["input_mapping"].(map[string]interface{})))

		assertCrossTableForbidden(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, outputCfg))
		assertCrossTableForbidden(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, wttCfg))
	})

	t.Run("workbook EDITOR on target allows write/output_mapping/write_to_table", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-wb-editor")

		require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, inputCfg))
		require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, lookupCfg))
		require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, outputCfg))
		require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, wttCfg))
	})

	t.Run("workspace ADMIN retains cross-table access across restricted workbooks", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-ws-admin")

		require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, inputCfg, outputCfg, wttCfg, lookupCfg))
	})
}

func TestCrossTableWorkbookRBAC_ExecutionEnforcement(t *testing.T) {
	const (
		wsID         = "00000000-0000-4000-8000-000000000001"
		srcTableID   = "00000000-0000-4000-8000-000000000010"
		dstTableID   = "00000000-0000-4000-8000-000000000020"
		srcColID     = "00000000-0000-4000-8000-000000000101"
		srcStaticID  = "00000000-0000-4000-8000-000000000102"
		dstColID     = "00000000-0000-4000-8000-000000000201"
		dstKeyColID  = "00000000-0000-4000-8000-000000000202"
		localOnlyCol = "00000000-0000-4000-8000-000000000103"
	)

	makeCol := func(id, colType string, proc, derived, out map[string]interface{}) models.TableColumn {
		return models.TableColumn{
			ID:              id,
			TableInstanceID: srcTableID,
			ColumnType:      colType,
			ColumnOrder:     0,
			ProcessorConfig: proc,
			DerivedConfig:   derived,
			OutConfig:       out,
		}
	}

	t.Run("non-member cannot execute input_mapping, lookup, or write_to_table targeting restricted workbook", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			col  models.TableColumn
		}{
			{
				name: "input_mapping",
				col: makeCol(srcColID, "processor", map[string]interface{}{
					"input_mapping": map[string]interface{}{
						"email": map[string]interface{}{"tableInstanceId": dstTableID, "columnId": dstColID},
					},
				}, nil, nil),
			},
			{
				name: "output_mapping",
				col: makeCol(srcColID, "processor", map[string]interface{}{
					"output_mapping": map[string]interface{}{
						"email": map[string]interface{}{"tableInstanceId": dstTableID, "columnId": dstColID},
					},
				}, nil, nil),
			},
			{
				name: "write_to_table",
				col: makeCol(srcColID, "out", nil, nil, map[string]interface{}{
					"type": "write_to_table",
					"write_to_table": map[string]interface{}{
						"targetTableId":    dstTableID,
						"dedupKeyColumnId": dstKeyColID,
						"columnMappings":   map[string]interface{}{dstKeyColID: srcStaticID},
					},
				}),
			},
			{
				name: "lookup_formula",
				col: makeCol(srcColID, "derived", nil, map[string]interface{}{
					"formula": `LOOKUP("` + dstTableID + `", "` + dstKeyColID + `", {{` + srcStaticID + `}}, "` + dstColID + `")`,
				}, nil),
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc, repo := newCrossTableRBACFixture()
				repo.tables[srcTableID].Columns = []models.TableColumn{
					tc.col,
					{ID: srcStaticID, TableInstanceID: srcTableID, ColumnType: "static", ColumnOrder: 1},
				}

				_, err := svc.RunTable(context.Background(), srcTableID, "user-nonmember", wsID, &requests.RunTableRequest{
					TargetType: requests.JobTargetTypeTable,
					JobType:    "manual",
				})
				assertCrossTableForbidden(t, err)
				assert.Zero(t, repo.createdJobs, "must not queue any jobs when target workbook RBAC fails")
			})
		}
	})

	t.Run("workbook VIEWER can execute read/lookup column but cannot execute write_to_table or output_mapping", func(t *testing.T) {
		svc, repo := newCrossTableRBACFixture()
		readCol := makeCol(srcColID, "derived", nil, map[string]interface{}{
			"formula": `LOOKUP_COUNT("` + dstTableID + `", "` + dstKeyColID + `", {{` + srcStaticID + `}})`,
		}, nil)
		wttCol := makeCol(localOnlyCol, "out", nil, nil, map[string]interface{}{
			"type": "write_to_table",
			"write_to_table": map[string]interface{}{
				"targetTableId":    dstTableID,
				"dedupKeyColumnId": dstKeyColID,
				"columnMappings":   map[string]interface{}{dstKeyColID: srcStaticID},
			},
		})
		wttCol.ColumnOrder = 2
		repo.tables[srcTableID].Columns = []models.TableColumn{
			readCol,
			{ID: srcStaticID, TableInstanceID: srcTableID, ColumnType: "static", ColumnOrder: 1},
			wttCol,
		}

		// Column run targeting only readCol succeeds for workbook VIEWER.
		_, err := svc.RunTable(context.Background(), srcTableID, "user-wb-viewer", wsID, &requests.RunTableRequest{
			TargetType: requests.JobTargetTypeColumn,
			ColumnIDs:  []string{srcColID},
			JobType:    "manual",
		})
		require.NoError(t, err)
		assert.Equal(t, 1, repo.createdJobs)

		// Column run targeting wttCol is forbidden for workbook VIEWER.
		_, err = svc.RunTable(context.Background(), srcTableID, "user-wb-viewer", wsID, &requests.RunTableRequest{
			TargetType: requests.JobTargetTypeColumn,
			ColumnIDs:  []string{localOnlyCol},
			JobType:    "manual",
		})
		assertCrossTableForbidden(t, err)
		assert.Equal(t, 1, repo.createdJobs)
	})

	t.Run("workbook EDITOR can execute write_to_table targeting restricted workbook", func(t *testing.T) {
		svc, repo := newCrossTableRBACFixture()
		wttCol := makeCol(srcColID, "out", nil, nil, map[string]interface{}{
			"type": "write_to_table",
			"write_to_table": map[string]interface{}{
				"targetTableId":    dstTableID,
				"dedupKeyColumnId": dstKeyColID,
				"columnMappings":   map[string]interface{}{dstKeyColID: srcStaticID},
			},
		})
		repo.tables[srcTableID].Columns = []models.TableColumn{
			wttCol,
			{ID: srcStaticID, TableInstanceID: srcTableID, ColumnType: "static", ColumnOrder: 1},
		}

		_, err := svc.RunTable(context.Background(), srcTableID, "user-wb-editor", wsID, &requests.RunTableRequest{
			TargetType: requests.JobTargetTypeColumn,
			ColumnIDs:  []string{srcColID},
			JobType:    "manual",
		})
		require.NoError(t, err)
		assert.Equal(t, 1, repo.createdJobs)
	})
}

func TestCrossTableWorkbookRBAC_StringTemplateWithLookupWordAllowed(t *testing.T) {
	const (
		wsID        = "00000000-0000-4000-8000-000000000001"
		srcTableID  = "00000000-0000-4000-8000-000000000010"
		srcColID    = "00000000-0000-4000-8000-000000000101"
		srcStaticID = "00000000-0000-4000-8000-000000000102"
	)

	svc, repo := newCrossTableRBACFixture()
	templateCfg := map[string]interface{}{
		"formula": "Lookup result: {{" + srcStaticID + "}}",
	}
	ctx := context.WithValue(context.Background(), contextkeys.UserID, "user-nonmember")
	require.NoError(t, svc.validateCrossTableRefsInConfigs(ctx, srcTableID, templateCfg))

	repo.tables[srcTableID].Columns = []models.TableColumn{
		{ID: srcColID, TableInstanceID: srcTableID, ColumnType: "derived", ColumnOrder: 0, DerivedConfig: templateCfg},
		{ID: srcStaticID, TableInstanceID: srcTableID, ColumnType: "static", ColumnOrder: 1},
	}
	_, err := svc.RunTable(context.Background(), srcTableID, "user-nonmember", wsID, &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeTable,
		JobType:    "manual",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, repo.createdJobs)
}

func TestCrossTableWorkbookRBAC_StaleAndDBErrorExecutionPrecheck(t *testing.T) {
	const (
		wsID         = "00000000-0000-4000-8000-000000000001"
		srcTableID   = "00000000-0000-4000-8000-000000000010"
		missingTblID = "00000000-0000-4000-8000-000000000999"
		missingColID = "00000000-0000-4000-8000-000000000998"
		srcColID     = "00000000-0000-4000-8000-000000000101"
		srcStaticID  = "00000000-0000-4000-8000-000000000102"
		unrelatedCol = "00000000-0000-4000-8000-000000000103"
	)

	t.Run("column save still rejects missing target table while runtime precheck allows unrelated columns to run", func(t *testing.T) {
		svc, repo := newCrossTableRBACFixture()
		staleCfg := map[string]interface{}{
			"input_mapping": map[string]interface{}{
				"email": map[string]interface{}{"tableInstanceId": missingTblID, "columnId": missingColID},
			},
		}
		err := svc.validateCrossTableRefsInConfigs(context.Background(), srcTableID, staleCfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")

		repo.tables[srcTableID].Columns = []models.TableColumn{
			{ID: srcColID, TableInstanceID: srcTableID, ColumnType: "processor", ColumnOrder: 0, ProcessorConfig: staleCfg},
			{ID: srcStaticID, TableInstanceID: srcTableID, ColumnType: "static", ColumnOrder: 1},
			{ID: unrelatedCol, TableInstanceID: srcTableID, ColumnType: "processor", ColumnOrder: 2},
		}
		_, err = svc.RunTable(context.Background(), srcTableID, "user-ws-admin", wsID, &requests.RunTableRequest{
			TargetType: requests.JobTargetTypeTable,
			JobType:    "manual",
		})
		require.NoError(t, err)
		assert.Equal(t, 1, repo.createdJobs)
	})

	t.Run("unexpected DB error during runtime precheck fails closed", func(t *testing.T) {
		svc, repo := newCrossTableRBACFixture()
		dstTableID := "00000000-0000-4000-8000-000000000020"
		dstColID := "00000000-0000-4000-8000-000000000201"
		repo.tables[srcTableID].Columns = []models.TableColumn{
			{
				ID:              srcColID,
				TableInstanceID: srcTableID,
				ColumnType:      "processor",
				ColumnOrder:     0,
				ProcessorConfig: map[string]interface{}{
					"input_mapping": map[string]interface{}{
						"email": map[string]interface{}{"tableInstanceId": dstTableID, "columnId": dstColID},
					},
				},
			},
			{ID: srcStaticID, TableInstanceID: srcTableID, ColumnType: "static", ColumnOrder: 1},
		}
		repo.errTableID = dstTableID
		repo.getTableErr = errors.New("postgres connection refused")

		_, err := svc.RunTable(context.Background(), srcTableID, "user-wb-editor", wsID, &requests.RunTableRequest{
			TargetType: requests.JobTargetTypeTable,
			JobType:    "manual",
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "postgres connection refused")
		assert.Zero(t, repo.createdJobs)
	})
}
