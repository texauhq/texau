package services

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type memS3Client struct {
	mu    sync.Mutex
	files map[string][]byte
}

func newMemS3Client() *memS3Client {
	return &memS3Client{files: make(map[string][]byte)}
}

func (m *memS3Client) Upload(_ context.Context, key string, data []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	m.files[key] = cp
	return nil
}

func (m *memS3Client) UploadStream(_ context.Context, key string, reader io.Reader, contentType string) error {
	data, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	return m.Upload(context.Background(), key, data, contentType)
}

func (m *memS3Client) Download(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.files[key]
	if !ok {
		return nil, fmt.Errorf("file not found: %s", key)
	}
	return data, nil
}

func (m *memS3Client) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, key)
	return nil
}

func (m *memS3Client) Exists(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.files[key]
	return ok, nil
}

func (m *memS3Client) GetPresignedURL(_ context.Context, key string, _ int64) (string, error) {
	return "https://s3.example.test/" + key, nil
}

func (m *memS3Client) SumPrefixBytes(_ context.Context, prefix string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var total int64
	for k, b := range m.files {
		if strings.HasPrefix(k, prefix) {
			total += int64(len(b))
		}
	}
	return total, nil
}

type csvImportProducerFake struct {
	stubEventProducer
	mu         sync.Mutex
	csvImports []*events.CSVImportPayload
	tableData  []*events.TableDataEventPayload
}

func (p *csvImportProducerFake) PublishCSVImport(_ context.Context, payload *events.CSVImportPayload) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.csvImports = append(p.csvImports, payload)
	return nil
}

func (p *csvImportProducerFake) PublishTableData(_ context.Context, payload *events.TableDataEventPayload) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tableData = append(p.tableData, payload)
	return nil
}

type csvImportRepoFake struct {
	nopRepo
	mu              sync.Mutex
	table           *models.TableInstance
	columns         []models.TableColumn
	entitlement     *models.WorkspaceEntitlement
	currentRowCount int
	createdColumns  []models.TableColumn
	createdRows     []models.TableRow
	createdCells    []models.CellData
	deletedEmpty    int
}

func (r *csvImportRepoFake) GetTableWithColumnCount(_ context.Context, tableID string, workspaceID string) (*models.TableInstance, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.table == nil || r.table.ID != tableID || r.table.WorkspaceID != workspaceID {
		return nil, 0, fmt.Errorf("table not found")
	}
	return r.table, len(r.columns), nil
}

func (r *csvImportRepoFake) GetTableByID(_ context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.table == nil || r.table.ID != id || r.table.WorkspaceID != workspaceID {
		return nil, fmt.Errorf("table not found")
	}
	return r.table, nil
}

func (r *csvImportRepoFake) UpdateTable(_ context.Context, _ string, _ string, _ map[string]interface{}) error {
	return nil
}

func (r *csvImportRepoFake) GetColumnsByIDs(_ context.Context, columnIDs []string, _ string) ([]models.TableColumn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wanted := make(map[string]bool, len(columnIDs))
	for _, id := range columnIDs {
		wanted[id] = true
	}
	var out []models.TableColumn
	for _, c := range r.columns {
		if wanted[c.ID] {
			out = append(out, c)
		}
	}
	for _, c := range r.createdColumns {
		if wanted[c.ID] {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *csvImportRepoFake) GetTableColumnNameMetadata(_ context.Context, _ string, _ string) ([]models.TableColumn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]models.TableColumn{}, r.columns...), nil
}

func (r *csvImportRepoFake) BulkCreateTableColumns(_ context.Context, columns []models.TableColumn) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.createdColumns = append(r.createdColumns, columns...)
	return nil
}

func (r *csvImportRepoFake) GetWorkspaceEntitlement(_ context.Context, _ string) (*models.WorkspaceEntitlement, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.entitlement, nil
}

func (r *csvImportRepoFake) CountTableRows(_ context.Context, _ string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.currentRowCount, nil
}

func (r *csvImportRepoFake) BulkCreateTableRowsRaw(_ context.Context, rows []models.TableRow) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.createdRows = append(r.createdRows, rows...)
	return nil
}

func (r *csvImportRepoFake) BulkCreateCellData(_ context.Context, cells []models.CellData) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.createdCells = append(r.createdCells, cells...)
	return nil
}

func (r *csvImportRepoFake) DeleteEmptyRowsForTable(_ context.Context, _ string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deletedEmpty++
	return 0, nil
}

func newCSVImportTestService(repo *csvImportRepoFake, s3 *memS3Client, producer *csvImportProducerFake) *service {
	cfg := &entities.Config{LogLevel: "error"}
	return &service{
		config:        cfg,
		repo:          repo,
		logger:        clients.NewLogger(cfg),
		s3Client:      s3,
		eventProducer: producer,
		postHogClient: &fakePostHogClient{},
	}
}

func buildCSV(colCount int, rows [][]string) []byte {
	headers := make([]string, colCount)
	for i := 0; i < colCount; i++ {
		headers[i] = fmt.Sprintf("col_%d", i+1)
	}
	var sb strings.Builder
	sb.WriteString(strings.Join(headers, ","))
	sb.WriteByte('\n')
	for _, r := range rows {
		sb.WriteString(strings.Join(r, ","))
		sb.WriteByte('\n')
	}
	return []byte(sb.String())
}

func TestCSVImport_ValidateAndUploadCSV_Allows120Columns(t *testing.T) {
	const wsID = "11111111-1111-4111-8111-111111111111"
	s3 := newMemS3Client()
	svc := newCSVImportTestService(&csvImportRepoFake{}, s3, &csvImportProducerFake{})

	row := make([]string, 120)
	for i := range row {
		row[i] = fmt.Sprintf("val_%d", i+1)
	}
	csvBytes := buildCSV(120, [][]string{row})

	resp, err := svc.ValidateAndUploadCSV(context.Background(), csvBytes, "wide.csv", "text/csv", wsID, 1000)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Len(t, resp.Columns, 120)
	assert.Equal(t, "col_1", resp.Columns[0])
	assert.Equal(t, "col_120", resp.Columns[119])
	assert.Equal(t, 1, resp.RowCount)

	tooWide := buildCSV(MaxUploadCSVCols+1, nil)
	_, err = svc.ValidateAndUploadCSV(context.Background(), tooWide, "too_wide.csv", "text/csv", wsID, 1000)
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
}

func TestCSVImport_EnqueueImportJob_EnforcesSelectedColumnCap(t *testing.T) {
	const wsID = "11111111-1111-4111-8111-111111111111"
	const tableID = "33333333-3333-4333-8333-333333333333"
	fileID := wsID + "/26/12/08/abcd_wide.csv"

	makeMappings := func(n int) []requests.ColumnMapping {
		m := make([]requests.ColumnMapping, n)
		for i := 0; i < n; i++ {
			m[i] = requests.ColumnMapping{CSVColumn: fmt.Sprintf("col_%d", i+1)}
		}
		return m
	}

	t.Run("rejects more than 100 selected columns", func(t *testing.T) {
		producer := &csvImportProducerFake{}
		repo := &csvImportRepoFake{table: &models.TableInstance{ID: tableID, WorkspaceID: wsID}}
		svc := newCSVImportTestService(repo, newMemS3Client(), producer)
		target := tableID

		_, err := svc.EnqueueImportJob(context.Background(), &requests.CreateImportRequest{
			FileID:         fileID,
			WorkspaceID:    wsID,
			TargetTableID:  &target,
			ColumnMappings: makeMappings(MaxCSVCols + 1),
		}, "user-1")

		var domainErr *backenderr.DomainError
		require.ErrorAs(t, err, &domainErr)
		assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
		assert.Empty(t, producer.csvImports)
	})

	t.Run("accepts 100 selected columns from a 120-column CSV", func(t *testing.T) {
		producer := &csvImportProducerFake{}
		repo := &csvImportRepoFake{table: &models.TableInstance{ID: tableID, WorkspaceID: wsID}}
		svc := newCSVImportTestService(repo, newMemS3Client(), producer)
		target := tableID

		resp, err := svc.EnqueueImportJob(context.Background(), &requests.CreateImportRequest{
			FileID:         fileID,
			WorkspaceID:    wsID,
			TargetTableID:  &target,
			ColumnMappings: makeMappings(MaxCSVCols),
		}, "user-1")

		require.NoError(t, err)
		require.NotNil(t, resp)
		require.Len(t, producer.csvImports, 1)
		assert.Len(t, producer.csvImports[0].ColumnMappings, MaxCSVCols)
	})
}

func TestCSVImport_IsRowEmptyForMappings(t *testing.T) {
	assert.True(t, isRowEmptyForMappings([]string{"", "   ", "unmapped-has-data"}, []int{0, 1}))
	assert.True(t, isRowEmptyForMappings([]string{"\t\n", ""}, []int{0, 1}))
	assert.True(t, isRowEmptyForMappings([]string{"only-col-0"}, []int{1, 2}))
	assert.True(t, isRowEmptyForMappings([]string{"a", "b"}, nil))
	assert.False(t, isRowEmptyForMappings([]string{"", "  hello  ", ""}, []int{0, 1}))
	assert.False(t, isRowEmptyForMappings([]string{"first", ""}, []int{0, 1}))
}

func TestCSVImport_HandleImportMessage_SkipsEmptyRowsAndPublishesSSE(t *testing.T) {
	const wsID = "11111111-1111-4111-8111-111111111111"
	const tableID = "33333333-3333-4333-8333-333333333333"
	const nameColID = "44444444-4444-4444-8444-444444444444"
	const emailColID = "55555555-5555-4555-8555-555555555555"
	fileID := wsID + "/26/12/08/abcd_leads.csv"

	csvBody := strings.Join([]string{
		"Name,Email,Unmapped",
		"Alice,alice@example.com,ignored1",
		"   ,  ,has_unmapped_only",
		",,",
		"Bob,,ignored4",
	}, "\n")

	t.Run("skips empty mapped rows, skips blank CellData, counts only non-empty rows toward limit, and emits row_added SSE", func(t *testing.T) {
		s3 := newMemS3Client()
		require.NoError(t, s3.Upload(context.Background(), fileID, []byte(csvBody), "text/csv"))

		nameCol := nameColID
		emailCol := emailColID
		target := tableID

		repo := &csvImportRepoFake{
			table: &models.TableInstance{ID: tableID, WorkspaceID: wsID, ColumnMapping: models.JSONB{}},
			columns: []models.TableColumn{
				{ID: nameColID, TableInstanceID: tableID, ColumnName: "name", DisplayName: "Name", ColumnType: "static", DataType: "text"},
				{ID: emailColID, TableInstanceID: tableID, ColumnName: "email", DisplayName: "Email", ColumnType: "static", DataType: "text"},
			},
			entitlement: &models.WorkspaceEntitlement{WorkspaceID: wsID, RowsPerTable: 2},
		}
		producer := &csvImportProducerFake{}
		svc := newCSVImportTestService(repo, s3, producer)

		err := svc.HandleImportMessage(context.Background(), &events.CSVImportPayload{
			FileID:        fileID,
			WorkspaceID:   wsID,
			TargetTableID: &target,
			UserID:        "user-1",
			ColumnMappings: []requests.ColumnMapping{
				{CSVColumn: "Name", TableColumnID: &nameCol},
				{CSVColumn: "Email", TableColumnID: &emailCol},
			},
		})
		require.NoError(t, err)

		// Only Alice and Bob should become TableRow entries (2 non-empty rows, 2 skipped)
		require.Len(t, repo.createdRows, 2)
		// Alice has 2 cells (Name + Email), Bob has 1 cell (Name only, Email is blank and skipped)
		require.Len(t, repo.createdCells, 3)
		for _, c := range repo.createdCells {
			require.NotNil(t, c.ValueText)
			assert.NotEmpty(t, *c.ValueText)
		}

		// SSE row_added event published for the table with the 2 imported row IDs
		producer.mu.Lock()
		defer producer.mu.Unlock()
		require.Len(t, producer.tableData, 1)
		evt := producer.tableData[0]
		assert.Equal(t, "row_added", evt.EventType)
		assert.Equal(t, tableID, evt.TableID)
		assert.ElementsMatch(t, []string{repo.createdRows[0].ID, repo.createdRows[1].ID}, evt.RowIDs)
	})

	t.Run("enforces row limit using non-empty row count", func(t *testing.T) {
		s3 := newMemS3Client()
		require.NoError(t, s3.Upload(context.Background(), fileID, []byte(csvBody), "text/csv"))

		nameCol := nameColID
		target := tableID
		repo := &csvImportRepoFake{
			table: &models.TableInstance{ID: tableID, WorkspaceID: wsID, ColumnMapping: models.JSONB{}},
			columns: []models.TableColumn{
				{ID: nameColID, TableInstanceID: tableID, ColumnName: "name", DisplayName: "Name", ColumnType: "static", DataType: "text"},
			},
			// 1 existing row + 2 non-empty CSV rows = 3 > limit 2
			currentRowCount: 1,
			entitlement:     &models.WorkspaceEntitlement{WorkspaceID: wsID, RowsPerTable: 2},
		}
		producer := &csvImportProducerFake{}
		svc := newCSVImportTestService(repo, s3, producer)

		err := svc.HandleImportMessage(context.Background(), &events.CSVImportPayload{
			FileID:        fileID,
			WorkspaceID:   wsID,
			TargetTableID: &target,
			UserID:        "user-1",
			ColumnMappings: []requests.ColumnMapping{
				{CSVColumn: "Name", TableColumnID: &nameCol},
			},
		})
		var domainErr *backenderr.DomainError
		require.ErrorAs(t, err, &domainErr)
		assert.Equal(t, http.StatusForbidden, domainErr.StatusCode)
		assert.Empty(t, repo.createdRows)
		assert.Empty(t, producer.tableData)
	})
}

func TestQA05NumberPrecision(t *testing.T) {
	for _, raw := range []string{"37.125", "-0.5", "0", "0.00000000001"} {
		value, err := parseImportNumber(raw)
		require.NoError(t, err)
		require.EqualValues(t, value, formatNumber(&raw))
	}
	const longID = "9007199254740993"
	_, err := parseImportNumber(longID)
	require.ErrorIs(t, err, errUnsafeImportNumber)
	require.Equal(t, longID, parseTypedImportKey(longID, "number"))
	require.Equal(t, longID, parseTypedImportKey(longID, "text"))
}
