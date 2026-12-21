package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"gorm.io/gorm"
)

type columnRestoreRepoFake struct {
	nopRepo
	table     *models.TableInstance
	columns   map[string]*models.TableColumn
	restored  []string
	deletedAt map[string]*time.Time
}

func newColumnRestoreRepoFake(tableID, workspaceID string) *columnRestoreRepoFake {
	return &columnRestoreRepoFake{
		table:     &models.TableInstance{ID: tableID, WorkspaceID: workspaceID, Name: "Leads"},
		columns:   make(map[string]*models.TableColumn),
		deletedAt: make(map[string]*time.Time),
	}
}

func (r *columnRestoreRepoFake) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	if r.table != nil && r.table.ID == tableID && (workspaceID == "" || r.table.WorkspaceID == workspaceID) {
		return r.table, nil
	}
	return nil, nil
}

func (r *columnRestoreRepoFake) GetDeletedColumnsByTableID(_ context.Context, tableID string, since time.Time) ([]models.TableColumn, error) {
	var out []models.TableColumn
	for _, col := range r.columns {
		if col.TableInstanceID != tableID || !col.DeletedAt.Valid {
			continue
		}
		if !col.DeletedAt.Time.Before(since) {
			out = append(out, *col)
		}
	}
	return out, nil
}

func (r *columnRestoreRepoFake) GetColumnByIDUnscoped(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	col, ok := r.columns[columnID]
	if !ok || col.TableInstanceID != tableID {
		return nil, nil
	}
	cp := *col
	return &cp, nil
}

func (r *columnRestoreRepoFake) WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (r *columnRestoreRepoFake) GetUserByID(_ context.Context, userID string) (*models.User, error) {
	return &models.User{ID: userID, FirstName: "Test", LastName: "User"}, nil
}

func (r *columnRestoreRepoFake) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	col, ok := r.columns[columnID]
	if !ok || col.TableInstanceID != tableID || col.DeletedAt.Valid {
		return nil, nil
	}
	cp := *col
	return &cp, nil
}

func (r *columnRestoreRepoFake) GetAllTableColumns(_ context.Context, tableID, _ string, _ *data.ColumnFilters) ([]models.TableColumn, error) {
	var out []models.TableColumn
	for _, col := range r.columns {
		if col.TableInstanceID == tableID && !col.DeletedAt.Valid {
			out = append(out, *col)
		}
	}
	return out, nil
}

func (r *columnRestoreRepoFake) UpdateTableColumn(_ context.Context, columnID string, updates map[string]interface{}) error {
	col, ok := r.columns[columnID]
	if !ok || col.DeletedAt.Valid {
		return gorm.ErrRecordNotFound
	}
	if meta, ok := updates["deletedMetadata"].(models.JSONBRaw); ok {
		col.DeletedMetadata = meta
	}
	return nil
}

func (r *columnRestoreRepoFake) DeleteTableColumn(_ context.Context, tableID, columnID string) error {
	col, ok := r.columns[columnID]
	if !ok || col.TableInstanceID != tableID {
		return gorm.ErrRecordNotFound
	}
	col.DeletedAt = gorm.DeletedAt{Time: time.Now().UTC(), Valid: true}
	return nil
}

func (r *columnRestoreRepoFake) UpdateTable(_ context.Context, tableID, _ string, updates map[string]interface{}) error {
	if r.table == nil || r.table.ID != tableID {
		return gorm.ErrRecordNotFound
	}
	if cm, ok := updates["columnMapping"].(map[string]interface{}); ok {
		r.table.ColumnMapping = models.JSONB(cm)
	}
	if gs, ok := updates["graphStructure"].(map[string]interface{}); ok {
		r.table.GraphStructure = models.JSONB(gs)
	}
	return nil
}

func (r *columnRestoreRepoFake) RestoreTableColumn(_ context.Context, tableID, columnID string) error {
	col, ok := r.columns[columnID]
	if !ok || col.TableInstanceID != tableID {
		return gorm.ErrRecordNotFound
	}
	col.DeletedAt = gorm.DeletedAt{}
	col.DeletedMetadata = nil
	r.restored = append(r.restored, columnID)
	return nil
}

func TestRestoreTableColumn_Within30DaysSucceeds(t *testing.T) {
	repo := newColumnRestoreRepoFake("tbl-1", "ws-1")
	deletedRecently := time.Now().UTC().Add(-5 * 24 * time.Hour)
	repo.columns["col-1"] = &models.TableColumn{
		ID:              "col-1",
		TableInstanceID: "tbl-1",
		DisplayName:     "Email",
		DeletedAt:       gorm.DeletedAt{Time: deletedRecently, Valid: true},
	}

	svc := &service{repo: repo}

	deleted, err := svc.ListDeletedTableColumns(context.Background(), "ws-1", "tbl-1")
	require.NoError(t, err)
	require.Len(t, deleted, 1)
	assert.Equal(t, "col-1", deleted[0].ID)

	restored, err := svc.RestoreTableColumn(context.Background(), "ws-1", "tbl-1", "col-1")
	require.NoError(t, err)
	require.NotNil(t, restored)
	assert.False(t, restored.DeletedAt.Valid)
	assert.Equal(t, []string{"col-1"}, repo.restored)
}

func TestRestoreTableColumn_ExpiredPast30DaysRejected(t *testing.T) {
	repo := newColumnRestoreRepoFake("tbl-1", "ws-1")
	deletedExpired := time.Now().UTC().Add(-31 * 24 * time.Hour)
	repo.columns["col-old"] = &models.TableColumn{
		ID:              "col-old",
		TableInstanceID: "tbl-1",
		DisplayName:     "Old Col",
		DeletedAt:       gorm.DeletedAt{Time: deletedExpired, Valid: true},
	}

	svc := &service{repo: repo}

	deleted, err := svc.ListDeletedTableColumns(context.Background(), "ws-1", "tbl-1")
	require.NoError(t, err)
	assert.Empty(t, deleted)

	_, err = svc.RestoreTableColumn(context.Background(), "ws-1", "tbl-1", "col-old")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "30")
	assert.Empty(t, repo.restored)
}

func TestDeleteTableColumnFromWorkspace_RestoreRoundTripSnapshotsMetadata(t *testing.T) {
	repo := newColumnRestoreRepoFake("tbl-1", "ws-1")
	repo.table.ColumnMapping = map[string]interface{}{
		"col-1": map[string]interface{}{"key": "email_col"},
	}
	repo.table.GraphStructure = map[string]interface{}{
		"nodes": []interface{}{
			map[string]interface{}{"id": "email_col"},
			map[string]interface{}{"id": "other_col"},
		},
		"edges": []interface{}{
			map[string]interface{}{"from": "email_col", "to": "other_col"},
		},
	}
	repo.columns["col-1"] = &models.TableColumn{
		ID:              "col-1",
		TableInstanceID: "tbl-1",
		DisplayName:     "Email",
		ColumnType:      "static",
	}

	svc := &service{
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		config: &entities.Config{},
	}

	_, err := svc.DeleteTableColumnFromWorkspace(context.Background(), "ws-1", "tbl-1", "col-1", "")
	require.NoError(t, err)
	assert.True(t, repo.columns["col-1"].DeletedAt.Valid)
	assert.NotEmpty(t, repo.columns["col-1"].DeletedMetadata, "deletedMetadata must be snapshotted before soft-delete")
	cmAfterDel := map[string]interface{}(repo.table.ColumnMapping)
	assert.NotContains(t, cmAfterDel, "col-1")

	restored, err := svc.RestoreTableColumn(context.Background(), "ws-1", "tbl-1", "col-1")
	require.NoError(t, err)
	assert.False(t, restored.DeletedAt.Valid)
	cmAfterRestore := map[string]interface{}(repo.table.ColumnMapping)
	assert.Contains(t, cmAfterRestore, "col-1")
	gsAfterRestore := map[string]interface{}(repo.table.GraphStructure)
	assert.Len(t, gsAfterRestore["nodes"], 2)
	assert.Len(t, gsAfterRestore["edges"], 1)
}

type csvMergeRepoFake struct {
	nopRepo
	table        *models.TableInstance
	columns      []models.TableColumn
	rows         []models.TableRow
	cells        map[string]map[string]models.CellData // rowID -> colID -> cell
	deletedTable bool
	upserted     []models.CellData
}

func newCSVMergeRepoFake(tableID, workspaceID string, cols []models.TableColumn) *csvMergeRepoFake {
	return &csvMergeRepoFake{
		table:   &models.TableInstance{ID: tableID, WorkspaceID: workspaceID, Name: "Leads"},
		columns: cols,
		cells:   make(map[string]map[string]models.CellData),
	}
}

func (r *csvMergeRepoFake) GetTableWithColumnCount(_ context.Context, tableID, workspaceID string) (*models.TableInstance, int, error) {
	if r.table != nil && r.table.ID == tableID && r.table.WorkspaceID == workspaceID {
		return r.table, len(r.columns), nil
	}
	return nil, 0, gorm.ErrRecordNotFound
}

func (r *csvMergeRepoFake) GetColumnsByIDs(_ context.Context, columnIDs []string, tableID string) ([]models.TableColumn, error) {
	want := make(map[string]bool, len(columnIDs))
	for _, id := range columnIDs {
		want[id] = true
	}
	var out []models.TableColumn
	for _, c := range r.columns {
		if c.TableInstanceID == tableID && want[c.ID] {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *csvMergeRepoFake) GetColumnByTableIDAndColumnID(_ context.Context, tableID, columnID string) (*models.TableColumn, error) {
	for i := range r.columns {
		if r.columns[i].TableInstanceID == tableID && r.columns[i].ID == columnID {
			return &r.columns[i], nil
		}
	}
	return nil, nil
}

func (r *csvMergeRepoFake) GetWorkspaceEntitlement(_ context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	return &models.WorkspaceEntitlement{WorkspaceID: workspaceID, PlanKey: "platform_plan", RowsPerTable: 10000}, nil
}

func (r *csvMergeRepoFake) CountTableRows(_ context.Context, tableID string) (int, error) {
	return len(r.rows), nil
}

func (r *csvMergeRepoFake) BulkCreateTableRowsRaw(_ context.Context, rows []models.TableRow) error {
	r.rows = append(r.rows, rows...)
	return nil
}

func (r *csvMergeRepoFake) BulkCreateCellData(_ context.Context, cells []models.CellData) error {
	for _, c := range cells {
		if r.cells[c.RowID] == nil {
			r.cells[c.RowID] = make(map[string]models.CellData)
		}
		r.cells[c.RowID][c.ColumnID] = c
	}
	return nil
}

func (r *csvMergeRepoFake) FindRowIDByCellValueNormalized(ctx context.Context, tableID, columnID string, value interface{}) (string, error) {
	return r.FindRowIDByCellValue(ctx, tableID, columnID, value)
}

func (r *csvMergeRepoFake) FindRowIDByCellValue(_ context.Context, tableID, columnID string, value interface{}) (string, error) {
	target := ""
	if value != nil {
		target = value.(string)
	}
	for _, row := range r.rows {
		if row.TableInstanceID != tableID {
			continue
		}
		if c, ok := r.cells[row.ID][columnID]; ok && c.ValueText != nil && *c.ValueText == target {
			return row.ID, nil
		}
	}
	return "", nil
}

func (r *csvMergeRepoFake) UpsertCellVersioned(_ context.Context, cell *models.CellData) (int, *models.CellData, error) {
	r.upserted = append(r.upserted, *cell)
	if r.cells[cell.RowID] == nil {
		r.cells[cell.RowID] = make(map[string]models.CellData)
	}
	r.cells[cell.RowID][cell.ColumnID] = *cell
	return 2, nil, nil
}

func (r *csvMergeRepoFake) DeleteAllTableRows(_ context.Context, tableID string) (int64, error) {
	n := int64(len(r.rows))
	r.rows = nil
	r.cells = make(map[string]map[string]models.CellData)
	r.deletedTable = true
	return n, nil
}

func TestHandleImportMessage_ModesUpsertAndReplace(t *testing.T) {
	wsID := "019aa605-0000-7000-8000-000000000001"
	tblID := "019aa605-0000-7000-8000-000000000002"
	colEmail := "019aa605-0000-7000-8000-000000000011"
	colName := "019aa605-0000-7000-8000-000000000012"
	fileKey := wsID + "/26/12/14/abcd_merge.csv"

	cols := []models.TableColumn{
		{ID: colEmail, TableInstanceID: tblID, ColumnName: "email", DisplayName: "Email", DataType: "text"},
		{ID: colName, TableInstanceID: tblID, ColumnName: "name", DisplayName: "Name", DataType: "text"},
	}

	t.Run("upsert updates matched row and appends new row", func(t *testing.T) {
		repo := newCSVMergeRepoFake(tblID, wsID, cols)
		repo.rows = []models.TableRow{{ID: "existing-r1", TableInstanceID: tblID}}
		repo.cells["existing-r1"] = map[string]models.CellData{
			colEmail: {RowID: "existing-r1", ColumnID: colEmail, ValueText: strPtr("alice@example.com")},
			colName:  {RowID: "existing-r1", ColumnID: colName, ValueText: strPtr("Old Alice")},
		}
		s3 := newMemS3Client()
		require.NoError(t, s3.Upload(context.Background(), fileKey, []byte("email,name\nalice@example.com,New Alice\nbob@example.com,Bob\n"), "text/csv"))

		svc := &service{
			repo:          repo,
			s3Client:      s3,
			eventProducer: &webhookProducerFake{},
			postHogClient: &fakePostHogClient{},
			logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
			config:        &entities.Config{},
		}

		err := svc.HandleImportMessage(context.Background(), &events.CSVImportPayload{
			FileID:            fileKey,
			WorkspaceID:       wsID,
			TargetTableID:     &tblID,
			UserID:            "user-1",
			ImportMode:        "upsert",
			UpsertKeyColumnID: &colEmail,
			ColumnMappings: []requests.ColumnMapping{
				{CSVColumn: "email", TableColumnID: &colEmail},
				{CSVColumn: "name", TableColumnID: &colName},
			},
		})
		require.NoError(t, err)
		assert.Len(t, repo.rows, 2)
		assert.Equal(t, "New Alice", *repo.cells["existing-r1"][colName].ValueText)
	})

	t.Run("replace clears existing rows before inserting", func(t *testing.T) {
		repo := newCSVMergeRepoFake(tblID, wsID, cols)
		repo.rows = []models.TableRow{{ID: "old-r1", TableInstanceID: tblID}}
		repo.cells["old-r1"] = map[string]models.CellData{
			colEmail: {RowID: "old-r1", ColumnID: colEmail, ValueText: strPtr("stale@example.com")},
		}
		s3 := newMemS3Client()
		require.NoError(t, s3.Upload(context.Background(), fileKey, []byte("email,name\nfresh@example.com,Fresh\n"), "text/csv"))

		svc := &service{
			repo:          repo,
			s3Client:      s3,
			eventProducer: &webhookProducerFake{},
			postHogClient: &fakePostHogClient{},
			logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
			config:        &entities.Config{},
		}

		err := svc.HandleImportMessage(context.Background(), &events.CSVImportPayload{
			FileID:        fileKey,
			WorkspaceID:   wsID,
			TargetTableID: &tblID,
			UserID:        "user-1",
			ImportMode:    "replace",
			ColumnMappings: []requests.ColumnMapping{
				{CSVColumn: "email", TableColumnID: &colEmail},
				{CSVColumn: "name", TableColumnID: &colName},
			},
		})
		require.NoError(t, err)
		assert.True(t, repo.deletedTable)
		require.Len(t, repo.rows, 1)
		assert.NotEqual(t, "old-r1", repo.rows[0].ID)
	})
}
