package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

func TestTableOpsQA_ScheduledJobListItemResponse_PreservesUserTimezone(t *testing.T) {
	job := &models.ScheduledJob{
		ID:              "job-1",
		Name:            "Morning Enrichment",
		WorkspaceID:     "ws-1",
		TableInstanceID: "tbl-1",
		Mode:            models.ScheduledJobModeInterval,
		Status:          models.ScheduledJobStatusActive,
		UserTimezone:    strPtr("Asia/Kolkata"),
	}

	resp := responses.ToScheduledJobListItemResponse(job)
	require.NotNil(t, resp)
	assert.Equal(t, "Asia/Kolkata", resp.UserTimezone)

	encoded, err := json.Marshal(resp)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"userTimezone":"Asia/Kolkata"`)

	jobWithoutTZ := &models.ScheduledJob{
		ID:              "job-2",
		Name:            "UTC Run",
		WorkspaceID:     "ws-1",
		TableInstanceID: "tbl-1",
		Mode:            models.ScheduledJobModeOnce,
		Status:          models.ScheduledJobStatusActive,
	}
	respNoTZ := responses.ToScheduledJobListItemResponse(jobWithoutTZ)
	require.NotNil(t, respNoTZ)
	assert.Equal(t, "", respNoTZ.UserTimezone)

	encodedNoTZ, err := json.Marshal(respNoTZ)
	require.NoError(t, err)
	assert.NotContains(t, string(encodedNoTZ), `"userTimezone"`)
}

func TestTableOpsQA_ToTableResponse_IncludesWorkbookOrderAndName(t *testing.T) {
	wbID := "wb-1"
	table := &models.TableInstance{
		ID:            "tbl-1",
		Name:          "Prospects",
		Status:        models.TableInstanceStatusDraft,
		WorkbookID:    &wbID,
		WorkbookOrder: 3,
		Workbook: &models.Workbook{
			ID:   wbID,
			Name: "Outbound Pipeline",
		},
	}

	resp := responses.ToTableResponse(table, "")
	require.NotNil(t, resp)
	assert.Equal(t, 3, resp.WorkbookOrder)
	assert.Equal(t, "Outbound Pipeline", resp.WorkbookName)

	encoded, err := json.Marshal(resp)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"workbookOrder":3`)
	assert.Contains(t, string(encoded), `"workbookName":"Outbound Pipeline"`)

	tableZero := &models.TableInstance{
		ID:            "tbl-2",
		Name:          "No Workbook Preload",
		Status:        models.TableInstanceStatusDraft,
		WorkbookOrder: 0,
	}
	respZero := responses.ToTableResponse(tableZero, "")
	encodedZero, err := json.Marshal(respZero)
	require.NoError(t, err)
	assert.Contains(t, string(encodedZero), `"workbookOrder":0`)
	assert.NotContains(t, string(encodedZero), `"workbookName"`)
}

type duplicateTableMockRepo struct {
	nopRepo

	tables           map[string]*models.TableInstance
	workbooks        map[string]*models.Workbook
	waterfallGroups  map[string]*models.WaterfallGroup
	createdTables    []*models.TableInstance
	createdCols      []models.TableColumn
	createdWFs       []*models.WaterfallGroup
	rowIDsByTable    map[string][]string
	copyRowsCalled   int
	lastCopiedColMap map[string]string
	lastCopiedTable  string
	lastCopiedRowIDs []string
	entitlement      *models.WorkspaceEntitlement
	colUpdates       map[string]map[string]interface{}
	wfUpdates        map[string]map[string]interface{}
}

func newDuplicateTableMockRepo() *duplicateTableMockRepo {
	return &duplicateTableMockRepo{
		tables:          make(map[string]*models.TableInstance),
		workbooks:       make(map[string]*models.Workbook),
		waterfallGroups: make(map[string]*models.WaterfallGroup),
		rowIDsByTable:   make(map[string][]string),
		entitlement: &models.WorkspaceEntitlement{
			WorkspaceID:     "ws-1",
			TotalLiveTables: 10,
		},
	}
}

func (m *duplicateTableMockRepo) GetWorkspaceEntitlement(_ context.Context, _ string) (*models.WorkspaceEntitlement, error) {
	return m.entitlement, nil
}

func (m *duplicateTableMockRepo) GetWorkspaceTableCount(_ context.Context, workspaceID string) (int64, error) {
	var count int64
	for _, t := range m.tables {
		if t.WorkspaceID == workspaceID && !t.IsPreview {
			count++
		}
	}
	return count, nil
}

func (m *duplicateTableMockRepo) GetWorkbooksByIDs(_ context.Context, ids []string, workspaceID string) ([]models.Workbook, error) {
	var out []models.Workbook
	for _, id := range ids {
		if wb, ok := m.workbooks[id]; ok && wb.WorkspaceID == workspaceID {
			out = append(out, *wb)
		}
	}
	return out, nil
}

func (m *duplicateTableMockRepo) GetTablesInWorkbook(_ context.Context, workbookID string) ([]models.TableInstance, error) {
	var out []models.TableInstance
	for _, t := range m.tables {
		if t.WorkbookID != nil && *t.WorkbookID == workbookID {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (m *duplicateTableMockRepo) GetTableByIDWithColumns(_ context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	t, ok := m.tables[id]
	if !ok || (workspaceID != "" && t.WorkspaceID != workspaceID) {
		return nil, errors.New("table not found")
	}
	return t, nil
}

func (m *duplicateTableMockRepo) CreateTable(_ context.Context, table *models.TableInstance) error {
	cp := *table
	cp.Columns = append([]models.TableColumn(nil), table.Columns...)
	m.tables[cp.ID] = &cp
	m.createdTables = append(m.createdTables, &cp)
	return nil
}

func (m *duplicateTableMockRepo) CreateWaterfallGroup(_ context.Context, group *models.WaterfallGroup) error {
	cp := *group
	m.waterfallGroups[cp.ID] = &cp
	m.createdWFs = append(m.createdWFs, &cp)
	return nil
}

func (m *duplicateTableMockRepo) GetWaterfallGroupByID(_ context.Context, id string) (*models.WaterfallGroup, error) {
	wf, ok := m.waterfallGroups[id]
	if !ok {
		return nil, fmt.Errorf("waterfall group not found")
	}
	return wf, nil
}

func (m *duplicateTableMockRepo) CreateTableColumn(_ context.Context, column *models.TableColumn) error {
	m.createdCols = append(m.createdCols, *column)
	if tbl, ok := m.tables[column.TableInstanceID]; ok {
		tbl.Columns = append(tbl.Columns, *column)
	}
	return nil
}

func (m *duplicateTableMockRepo) GetTableRowIDs(_ context.Context, tableID string, _ string, _ int) ([]string, int, error) {
	ids := m.rowIDsByTable[tableID]
	return ids, len(ids), nil
}

func (m *duplicateTableMockRepo) CopyRowsAndCells(_ context.Context, _ string, destTableID string, rowIDs []string, columnIDMap map[string]string) (int, error) {
	m.copyRowsCalled++
	m.lastCopiedTable = destTableID
	m.lastCopiedRowIDs = append([]string(nil), rowIDs...)
	m.lastCopiedColMap = make(map[string]string, len(columnIDMap))
	for k, v := range columnIDMap {
		m.lastCopiedColMap[k] = v
	}
	return len(rowIDs), nil
}

func TestTableOpsQA_DuplicateTable_UniqueNameRemapsColumnsAndCopiesRows(t *testing.T) {
	repo := newDuplicateTableMockRepo()
	wbID := "wb-1"
	repo.workbooks[wbID] = &models.Workbook{ID: wbID, WorkspaceID: "ws-1", Name: "Sales"}

	wfGroupID := "wf-1"
	wfGroup := &models.WaterfallGroup{
		ID:                               wfGroupID,
		TableInstanceID:                  strPtr("tbl-src"),
		Name:                             "Email Waterfall",
		StopOnFirstSuccess:               true,
		AggregatedRequiredInputColumnIDs: models.StringArray{"col-1"},
	}
	repo.waterfallGroups[wfGroupID] = wfGroup

	src := &models.TableInstance{
		ID:            "tbl-src",
		WorkspaceID:   "ws-1",
		WorkbookID:    &wbID,
		WorkbookOrder: 0,
		Workbook:      repo.workbooks[wbID],
		Name:          "Leads",
		Description:   strPtr("All outbound leads"),
		Columns: []models.TableColumn{
			{
				ID:              "col-3",
				TableInstanceID: "tbl-src",
				ColumnName:      "work_email",
				DisplayName:     "Work Email",
				ColumnType:      "static",
				DataType:        "email",
				ParentColumnID:  strPtr("col-2"),
				ColumnOrder:     2,
				IsVisible:       true,
				ProcessorConfig: map[string]interface{}{
					"run_settings": map[string]interface{}{"depends_on": []interface{}{"col-2"}},
				},
			},
			{
				ID:              "col-1",
				TableInstanceID: "tbl-src",
				ColumnName:      "domain",
				DisplayName:     "Domain",
				ColumnType:      "static",
				DataType:        "url",
				ColumnOrder:     0,
				IsVisible:       true,
			},
			{
				ID:              "col-2",
				TableInstanceID: "tbl-src",
				ColumnName:      "enrich_company",
				DisplayName:     "Enrich Company",
				ColumnType:      "processor",
				DataType:        "json",
				ColumnOrder:     1,
				IsVisible:       true,
				ProcessorConfig: map[string]interface{}{
					"input_mapping":  map[string]interface{}{"domain": "{{col-1}}"},
					"output_mapping": map[string]interface{}{"email": "col-3"},
					"run_settings":   map[string]interface{}{"depends_on": []interface{}{"col-1"}},
				},
			},
			{
				ID:               "col-4",
				TableInstanceID:  "tbl-src",
				ColumnName:       "summary",
				DisplayName:      "Summary",
				ColumnType:       "derived",
				DataType:         "text",
				ColumnOrder:      3,
				IsVisible:        true,
				WaterfallGroupID: &wfGroupID,
				WaterfallGroup:   wfGroup,
				DerivedConfig: map[string]interface{}{
					"formula": "CONCAT({{col-1}}, ' / ', {{columnId:col-3}})",
					"run_settings": map[string]interface{}{
						"depends_on":      []interface{}{"col-1", "col-3"},
						"trigger_columns": []interface{}{"col-3"},
					},
				},
			},
		},
	}
	repo.tables[src.ID] = src
	repo.rowIDsByTable[src.ID] = []string{"row-1", "row-2"}

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	svc := &service{repo: repo, logger: logger, config: &entities.Config{}}

	dup1, err := svc.DuplicateTable(context.Background(), src.ID, "ws-1", "user-1")
	require.NoError(t, err)
	require.NotNil(t, dup1)

	assert.NotEqual(t, src.ID, dup1.ID)
	assert.Equal(t, "Leads (Copy)", dup1.Name)
	require.NotNil(t, dup1.WorkbookID)
	assert.Equal(t, wbID, *dup1.WorkbookID)
	assert.Equal(t, 1, dup1.WorkbookOrder)
	require.Len(t, dup1.Columns, 4)

	// Verify old->new ID mapping
	newByName := make(map[string]models.TableColumn, len(dup1.Columns))
	for _, c := range dup1.Columns {
		newByName[c.ColumnName] = c
	}
	newCol1 := newByName["domain"]
	newCol2 := newByName["enrich_company"]
	newCol3 := newByName["work_email"]
	newCol4 := newByName["summary"]

	assert.NotEqual(t, "col-1", newCol1.ID)
	assert.NotEqual(t, "col-2", newCol2.ID)
	assert.NotEqual(t, "col-3", newCol3.ID)
	assert.NotEqual(t, "col-4", newCol4.ID)

	// ParentColumnID remapped to new parent ID
	require.NotNil(t, newCol3.ParentColumnID)
	assert.Equal(t, newCol2.ID, *newCol3.ParentColumnID)

	// Processor input_mapping and output_mapping remapped
	pCfg2 := newCol2.ProcessorConfig.(map[string]interface{})
	assert.Equal(t, "{{"+newCol1.ID+"}}", pCfg2["input_mapping"].(map[string]interface{})["domain"])
	assert.Equal(t, newCol3.ID, pCfg2["output_mapping"].(map[string]interface{})["email"])

	// Derived formula, depends_on, trigger_columns remapped
	dCfg4 := newCol4.DerivedConfig.(map[string]interface{})
	assert.Equal(t, fmt.Sprintf("CONCAT({{%s}}, ' / ', {{columnId:%s}})", newCol1.ID, newCol3.ID), dCfg4["formula"])
	rs4 := dCfg4["run_settings"].(map[string]interface{})
	assert.Equal(t, []interface{}{newCol1.ID, newCol3.ID}, rs4["depends_on"])
	assert.Equal(t, []interface{}{newCol3.ID}, rs4["trigger_columns"])

	// Waterfall group cloned with new ID and remapped input IDs
	require.NotNil(t, newCol4.WaterfallGroupID)
	assert.NotEqual(t, wfGroupID, *newCol4.WaterfallGroupID)
	require.Len(t, repo.createdWFs, 1)
	assert.Equal(t, models.StringArray{newCol1.ID}, repo.createdWFs[0].AggregatedRequiredInputColumnIDs)

	// Rows/cells copied with exact columnIDMap
	assert.Equal(t, 1, repo.copyRowsCalled)
	assert.Equal(t, dup1.ID, repo.lastCopiedTable)
	assert.Equal(t, []string{"row-1", "row-2"}, repo.lastCopiedRowIDs)
	assert.Equal(t, newCol1.ID, repo.lastCopiedColMap["col-1"])
	assert.Equal(t, newCol3.ID, repo.lastCopiedColMap["col-3"])

	// Second duplicate of "Leads" should become "Leads (Copy 2)"
	dup2, err := svc.DuplicateTable(context.Background(), src.ID, "ws-1", "user-1")
	require.NoError(t, err)
	assert.Equal(t, "Leads (Copy 2)", dup2.Name)
	assert.Equal(t, 2, dup2.WorkbookOrder)

	// Third duplicate of "Leads" should become "Leads (Copy 3)"
	dup3, err := svc.DuplicateTable(context.Background(), src.ID, "ws-1", "user-1")
	require.NoError(t, err)
	assert.Equal(t, "Leads (Copy 3)", dup3.Name)

	// Verify topological insertion order: col-2 (parent) was inserted before col-3 (child)
	// even though src.Columns listed col-3 before col-2.
	firstPassCols := repo.createdCols[:4]
	parentIdx := -1
	childIdx := -1
	for i, c := range firstPassCols {
		if c.ColumnName == "enrich_company" {
			parentIdx = i
		}
		if c.ColumnName == "work_email" {
			childIdx = i
		}
	}
	require.NotEqual(t, -1, parentIdx)
	require.NotEqual(t, -1, childIdx)
	assert.Less(t, parentIdx, childIdx, "parent column must be created before child column")
}

func TestQA31CloneRemapsDatabaseConfigPointers(t *testing.T) {
	var stored interface{} = []byte(`{"formula":"CONCAT(\"echo-\", {{old-column}})","run_settings":{"depends_on":["old-column"]}}`)
	mapped := cloneAndRemapConfig(&stored, map[string]string{"old-column": "new-column"}, strings.NewReplacer("old-column", "new-column"))
	config, ok := mapped.(map[string]interface{})
	require.True(t, ok, "cloned table configuration must remain a JSON object")
	require.Equal(t, `CONCAT("echo-", {{new-column}})`, config["formula"])
	require.Equal(t, []interface{}{"new-column"}, config["run_settings"].(map[string]interface{})["depends_on"])
}

func TestTableOpsQA_DuplicateTable_LongestIDMatchPreventsPrefixCorruption(t *testing.T) {
	repo := newDuplicateTableMockRepo()
	wbID := "wb-1"
	repo.workbooks[wbID] = &models.Workbook{ID: wbID, WorkspaceID: "ws-1", Name: "Sales"}

	src := &models.TableInstance{
		ID:          "tbl-prefix",
		WorkspaceID: "ws-1",
		WorkbookID:  &wbID,
		Name:        "Prefix Test",
		Columns: []models.TableColumn{
			{ID: "col-1", TableInstanceID: "tbl-prefix", ColumnName: "c1", DisplayName: "C1", ColumnType: "static", DataType: "text", ColumnOrder: 0},
			{ID: "col-10", TableInstanceID: "tbl-prefix", ColumnName: "c10", DisplayName: "C10", ColumnType: "static", DataType: "text", ColumnOrder: 1},
			{
				ID:              "col-f",
				TableInstanceID: "tbl-prefix",
				ColumnName:      "formula_col",
				DisplayName:     "Formula",
				ColumnType:      "derived",
				DataType:        "text",
				ColumnOrder:     2,
				DerivedConfig: map[string]interface{}{
					"formula": "CONCAT({{col-1}}, '-', {{col-10}})",
				},
			},
		},
	}
	repo.tables[src.ID] = src

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	svc := &service{repo: repo, logger: logger, config: &entities.Config{}}

	dup, err := svc.DuplicateTable(context.Background(), src.ID, "ws-1", "user-1")
	require.NoError(t, err)

	byName := make(map[string]models.TableColumn, len(dup.Columns))
	for _, c := range dup.Columns {
		byName[c.ColumnName] = c
	}
	expectedFormula := fmt.Sprintf("CONCAT({{%s}}, '-', {{%s}})", byName["c1"].ID, byName["c10"].ID)
	assert.Equal(t, expectedFormula, byName["formula_col"].DerivedConfig.(map[string]interface{})["formula"])
}

func TestTableOpsQA_DuplicateTable_WorkbookLimitEnforced(t *testing.T) {
	repo := newDuplicateTableMockRepo()
	wbID := "wb-1"
	repo.workbooks[wbID] = &models.Workbook{ID: wbID, WorkspaceID: "ws-1", Name: "Full Workbook"}

	for i := 0; i < maxTablesPerWorkbook; i++ {
		id := fmt.Sprintf("tbl-%d", i)
		repo.tables[id] = &models.TableInstance{
			ID:          id,
			WorkspaceID: "ws-1",
			WorkbookID:  &wbID,
			Name:        fmt.Sprintf("Table %d", i),
		}
	}

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	svc := &service{repo: repo, logger: logger, config: &entities.Config{}}

	_, err := svc.DuplicateTable(context.Background(), "tbl-0", "ws-1", "user-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "maximum limit")
}

type updateTableQuotaMockRepo struct {
	nopRepo

	workbook          *models.Workbook
	table             *models.TableInstance
	getTableErr       error
	workbookTables    []models.TableInstance
	getTablesErr      error
	updateTableCalled bool
}

func (m *updateTableQuotaMockRepo) GetWorkbookByID(_ context.Context, workbookID string, workspaceID string) (*models.Workbook, error) {
	if m.workbook != nil && m.workbook.ID == workbookID && m.workbook.WorkspaceID == workspaceID {
		return m.workbook, nil
	}
	return nil, errors.New("workbook not found")
}

func (m *updateTableQuotaMockRepo) GetTableByID(_ context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	if m.getTableErr != nil {
		return nil, m.getTableErr
	}
	if m.table != nil && m.table.ID == id && m.table.WorkspaceID == workspaceID {
		return m.table, nil
	}
	return nil, errors.New("table not found")
}

func (m *updateTableQuotaMockRepo) GetTablesInWorkbook(_ context.Context, _ string) ([]models.TableInstance, error) {
	if m.getTablesErr != nil {
		return nil, m.getTablesErr
	}
	return m.workbookTables, nil
}

func (m *updateTableQuotaMockRepo) UpdateTable(_ context.Context, _ string, _ string, _ map[string]interface{}) error {
	m.updateTableCalled = true
	return nil
}

func (m *updateTableQuotaMockRepo) GetTableByIDWithColumns(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return m.GetTableByID(ctx, id, workspaceID)
}

func TestTableOpsQA_UpdateTable_WorkbookMoveQuotaErrorPropagation(t *testing.T) {
	srcWB := "wb-src"
	destWB := "wb-dest"
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	t.Run("propagates GetTableByID error and fails closed", func(t *testing.T) {
		dbErr := errors.New("db connection reset")
		repo := &updateTableQuotaMockRepo{
			workbook:    &models.Workbook{ID: destWB, WorkspaceID: "ws-1", Name: "Dest"},
			getTableErr: dbErr,
		}
		svc := &service{repo: repo, logger: logger, config: &entities.Config{}}

		_, err := svc.UpdateTable(context.Background(), "tbl-1", "ws-1", map[string]interface{}{
			"workbookId": destWB,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
		assert.False(t, repo.updateTableCalled, "UpdateTable repo must not be called when GetTableByID fails")
	})

	t.Run("propagates GetTablesInWorkbook error and fails closed", func(t *testing.T) {
		listErr := errors.New("workbook tables query timeout")
		repo := &updateTableQuotaMockRepo{
			workbook: &models.Workbook{ID: destWB, WorkspaceID: "ws-1", Name: "Dest"},
			table: &models.TableInstance{
				ID:          "tbl-1",
				WorkspaceID: "ws-1",
				WorkbookID:  &srcWB,
				Name:        "Moved Table",
			},
			getTablesErr: listErr,
		}
		svc := &service{repo: repo, logger: logger, config: &entities.Config{}}

		_, err := svc.UpdateTable(context.Background(), "tbl-1", "ws-1", map[string]interface{}{
			"workbookId": destWB,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, listErr)
		assert.False(t, repo.updateTableCalled, "UpdateTable repo must not be called when GetTablesInWorkbook fails")
	})

	t.Run("rejects move when destination workbook is at maxTablesPerWorkbook", func(t *testing.T) {
		existing := make([]models.TableInstance, maxTablesPerWorkbook)
		for i := range existing {
			existing[i] = models.TableInstance{ID: fmt.Sprintf("t-%d", i), WorkbookID: &destWB}
		}
		repo := &updateTableQuotaMockRepo{
			workbook: &models.Workbook{ID: destWB, WorkspaceID: "ws-1", Name: "Dest"},
			table: &models.TableInstance{
				ID:          "tbl-1",
				WorkspaceID: "ws-1",
				WorkbookID:  &srcWB,
				Name:        "Moved Table",
			},
			workbookTables: existing,
		}
		svc := &service{repo: repo, logger: logger, config: &entities.Config{}}

		_, err := svc.UpdateTable(context.Background(), "tbl-1", "ws-1", map[string]interface{}{
			"workbookId": destWB,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "maximum limit")
		assert.False(t, repo.updateTableCalled, "UpdateTable repo must not be called when destination workbook is full")
	})
}

func (m *duplicateTableMockRepo) UpdateTableColumn(_ context.Context, id string, updates map[string]interface{}) error {
	if m.colUpdates == nil {
		m.colUpdates = map[string]map[string]interface{}{}
	}
	m.colUpdates[id] = updates
	return nil
}

func (m *duplicateTableMockRepo) UpdateWaterfallGroup(_ context.Context, id string, updates map[string]interface{}) error {
	if m.wfUpdates == nil {
		m.wfUpdates = map[string]map[string]interface{}{}
	}
	m.wfUpdates[id] = updates
	return nil
}

// GORM drops zero-valued fields that carry a `default:true` tag on INSERT, so a duplicate must
// explicitly write back isVisible=false and stopOnFirstSuccess=false.
func TestTableOpsQA_DuplicateTable_PreservesFalseDefaultTrueFlags(t *testing.T) {
	repo := newDuplicateTableMockRepo()
	wbID := "wb-1"
	repo.workbooks[wbID] = &models.Workbook{ID: wbID, WorkspaceID: "ws-1", Name: "Sales"}
	wfID := "wf-1"
	wf := &models.WaterfallGroup{ID: wfID, Name: "WF", StopOnFirstSuccess: false}
	repo.waterfallGroups[wfID] = wf
	repo.tables["tbl-src"] = &models.TableInstance{
		ID: "tbl-src", WorkspaceID: "ws-1", WorkbookID: &wbID, Name: "Leads",
		Columns: []models.TableColumn{
			{ID: "col-1", TableInstanceID: "tbl-src", ColumnName: "hidden", DisplayName: "Hidden", ColumnType: "static", DataType: "text", IsVisible: false, WaterfallGroupID: &wfID, WaterfallGroup: wf},
		},
	}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"}), config: &entities.Config{}}

	_, err := svc.DuplicateTable(context.Background(), "tbl-src", "ws-1", "user-1")
	require.NoError(t, err)

	require.Len(t, repo.createdCols, 1)
	assert.Equal(t, false, repo.colUpdates[repo.createdCols[0].ID]["isVisible"])
	require.Len(t, repo.createdWFs, 1)
	assert.Equal(t, false, repo.wfUpdates[repo.createdWFs[0].ID]["stopOnFirstSuccess"])
}
