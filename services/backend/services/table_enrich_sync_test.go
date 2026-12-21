package services

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type enrichSyncMockRepo struct {
	nopRepo
	mu          sync.Mutex
	table       *models.TableInstance
	rows        map[string]models.TableRow
	cells       map[string]models.CellData
	jobs        map[string]*models.JobQueue
	hardDeleted []string
	nextRowSeq  int
}

func newEnrichSyncMockRepo(table *models.TableInstance) *enrichSyncMockRepo {
	return &enrichSyncMockRepo{
		table: table,
		rows:  make(map[string]models.TableRow),
		cells: make(map[string]models.CellData),
		jobs:  make(map[string]*models.JobQueue),
	}
}

func (r *enrichSyncMockRepo) GetTableByID(_ context.Context, tableID string, workspaceID string) (*models.TableInstance, error) {
	if r.table == nil || r.table.ID != tableID || r.table.WorkspaceID != workspaceID {
		return nil, errors.New("table not found")
	}
	return r.table, nil
}

func (r *enrichSyncMockRepo) GetTableByIDWithColumns(_ context.Context, tableID string, workspaceID string) (*models.TableInstance, error) {
	if r.table == nil || r.table.ID != tableID || r.table.WorkspaceID != workspaceID {
		return nil, errors.New("table not found")
	}
	return r.table, nil
}

func (r *enrichSyncMockRepo) CreateTableRows(_ context.Context, tableID string, _ string, count int) ([]models.TableRow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]models.TableRow, 0, count)
	for i := 0; i < count; i++ {
		r.nextRowSeq++
		id := "eph-row-" + string(rune('0'+r.nextRowSeq))
		row := models.TableRow{
			ID:              id,
			TableInstanceID: tableID,
		}
		r.rows[id] = row
		out = append(out, row)
	}
	return out, nil
}

func (r *enrichSyncMockRepo) BulkUpsertCellData(_ context.Context, cells []*models.CellData) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range cells {
		key := c.RowID + ":" + c.ColumnID
		cp := *c
		r.cells[key] = cp
	}
	return nil
}

func (r *enrichSyncMockRepo) GetCellsByColumnIDsAndRowIDs(_ context.Context, _ string, _ string, columnIDs []string, rowIDs []string) ([]models.CellData, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	colSet := make(map[string]bool, len(columnIDs))
	for _, c := range columnIDs {
		colSet[c] = true
	}
	rowSet := make(map[string]bool, len(rowIDs))
	for _, id := range rowIDs {
		rowSet[id] = true
	}
	var out []models.CellData
	for _, cell := range r.cells {
		if (len(colSet) == 0 || colSet[cell.ColumnID]) && (len(rowSet) == 0 || rowSet[cell.RowID]) {
			out = append(out, cell)
		}
	}
	return out, nil
}

func (r *enrichSyncMockRepo) GetJobByID(_ context.Context, jobID string) (*models.JobQueue, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, ok := r.jobs[jobID]
	if !ok {
		return nil, errors.New("job not found")
	}
	cp := *j
	return &cp, nil
}

func (r *enrichSyncMockRepo) GetJobsByTableInstanceID(_ context.Context, tableID string, statuses []string) ([]models.JobQueue, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	statusSet := make(map[string]bool, len(statuses))
	for _, st := range statuses {
		statusSet[st] = true
	}
	var out []models.JobQueue
	for _, j := range r.jobs {
		if j.TableInstanceID == tableID && (len(statusSet) == 0 || statusSet[j.Status]) {
			out = append(out, *j)
		}
	}
	return out, nil
}

func (r *enrichSyncMockRepo) BulkUpdateJobStatus(_ context.Context, jobIDs []string, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range jobIDs {
		if j, ok := r.jobs[id]; ok {
			j.Status = status
		}
	}
	return nil
}

func (r *enrichSyncMockRepo) HardDeleteTableRow(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.rows, id)
	for k := range r.cells {
		if len(k) > len(id) && k[:len(id)+1] == id+":" {
			delete(r.cells, k)
		}
	}
	r.hardDeleted = append(r.hardDeleted, id)
	return nil
}

func (r *enrichSyncMockRepo) DeleteTableRows(_ context.Context, rowIDs []string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, id := range rowIDs {
		if _, ok := r.rows[id]; ok {
			delete(r.rows, id)
			count++
		}
	}
	return count, nil
}

func TestEnrichTableSync_CompletesAndCleansEphemeralRows(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-sync-1",
		WorkspaceID: "ws-1",
		Name:        "Contacts",
		Columns: []models.TableColumn{
			{ID: "col-email", ColumnName: "email", ColumnType: "static"},
			{ID: "col-company", ColumnName: "company", ColumnType: "processor"},
		},
	}
	repo := newEnrichSyncMockRepo(tbl)
	svc := &service{
		repo: repo,
		runTableFn: func(_ context.Context, tableID, _, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
			repo.mu.Lock()
			repo.jobs["job-1"] = &models.JobQueue{ID: "job-1", Status: string(models.JobStatusRunning)}
			repo.mu.Unlock()
			go func() {
				time.Sleep(30 * time.Millisecond)
				company := "Acme Corp"
				repo.mu.Lock()
				for _, rowID := range req.RowIDs {
					repo.cells[rowID+":col-company"] = models.CellData{
						RowID:            rowID,
						ColumnID:         "col-company",
						ValueText:        &company,
						ProcessingStatus: "completed",
					}
				}
				repo.jobs["job-1"].Status = string(models.JobStatusCompleted)
				repo.mu.Unlock()
			}()
			return []map[string]interface{}{{"jobId": "job-1"}}, nil
		},
	}

	resp, err := svc.EnrichTableSync(context.Background(), "tbl-sync-1", "user-1", "ws-1", &EnrichTableSyncRequest{
		Rows:          []map[string]interface{}{{"email": "alice@acme.com"}},
		WaitTimeoutMs: 2000,
		Ephemeral:     true,
	})
	require.NoError(t, err)
	assert.Equal(t, "completed", resp.Status)
	assert.False(t, resp.TimedOut)
	assert.True(t, resp.EphemeralCleaned)
	require.Len(t, resp.Rows, 1)
	assert.Empty(t, repo.rows, "ephemeral mode must leave no persistent rows")
	assert.Empty(t, repo.cells, "ephemeral mode must leave no persistent cells")
	assert.Len(t, repo.hardDeleted, 1)
}

func TestEnrichTableSync_TimeoutBoundsLatencyAndCleansEphemeral(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-sync-2",
		WorkspaceID: "ws-1",
		Name:        "Contacts",
		Columns: []models.TableColumn{
			{ID: "col-email", ColumnName: "email", ColumnType: "static"},
			{ID: "col-company", ColumnName: "company", ColumnType: "processor"},
		},
	}
	repo := newEnrichSyncMockRepo(tbl)
	svc := &service{
		repo: repo,
		runTableFn: func(_ context.Context, _, _, _ string, _ *requests.RunTableRequest) ([]map[string]interface{}, error) {
			repo.mu.Lock()
			repo.jobs["job-slow"] = &models.JobQueue{ID: "job-slow", Status: string(models.JobStatusRunning)}
			repo.mu.Unlock()
			return []map[string]interface{}{{"jobId": "job-slow"}}, nil
		},
	}

	start := time.Now()
	resp, err := svc.EnrichTableSync(context.Background(), "tbl-sync-2", "user-1", "ws-1", &EnrichTableSyncRequest{
		Rows:          []map[string]interface{}{{"email": "slow@acme.com"}},
		WaitTimeoutMs: 120,
		Ephemeral:     true,
	})
	elapsed := time.Since(start)
	require.NoError(t, err)
	assert.Equal(t, "timeout", resp.Status)
	assert.True(t, resp.TimedOut)
	assert.True(t, resp.EphemeralCleaned)
	assert.Less(t, elapsed, 1*time.Second)
	assert.Empty(t, repo.rows, "ephemeral rows must be cleaned even on timeout")
}

func TestEnrichTableSync_WorkspaceIsolation(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-sync-3",
		WorkspaceID: "ws-1",
	}
	repo := newEnrichSyncMockRepo(tbl)
	svc := &service{repo: repo}

	_, err := svc.EnrichTableSync(context.Background(), "tbl-sync-3", "user-1", "ws-other", &EnrichTableSyncRequest{
		Rows: []map[string]interface{}{{"email": "x@y.com"}},
	})
	require.Error(t, err)
}

func TestEnrichTableSync_ColumnIDsUsesColumnTargetAndScopesRun(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-scope",
		WorkspaceID: "ws-1",
		Columns: []models.TableColumn{
			{ID: "col-1", ColumnName: "email", ColumnType: "static", ColumnOrder: 0},
			{ID: "col-2", ColumnName: "company", ColumnType: "processor", ColumnOrder: 1},
			{ID: "col-3", ColumnName: "phone", ColumnType: "processor", ColumnOrder: 2},
		},
	}
	repo := newEnrichSyncMockRepo(tbl)
	var capturedReq *requests.RunTableRequest
	svc := &service{
		repo: repo,
		runTableFn: func(_ context.Context, _, _, _ string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
			capturedReq = req
			return []map[string]interface{}{}, nil
		},
	}
	_, err := svc.EnrichTableSync(context.Background(), "tbl-scope", "user-1", "ws-1", &EnrichTableSyncRequest{
		Rows:      []map[string]interface{}{{"email": "a@b.com"}},
		ColumnIDs: []string{"col-2"},
		Ephemeral: true,
	})
	require.NoError(t, err)
	require.NotNil(t, capturedReq)
	assert.Equal(t, requests.JobTargetTypeColumn, capturedReq.TargetType)
	assert.Equal(t, []string{"col-2"}, capturedReq.ColumnIDs)

	plan := planRunColumns(capturedReq, tbl, capturedReq.ColumnIDs, false)
	assert.False(t, plan.All)
	assert.Equal(t, []string{"col-2"}, plan.Columns)
}

func TestEnrichTableSync_RunTableErrorCleansCreatedRows(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-err-clean",
		WorkspaceID: "ws-1",
		Columns: []models.TableColumn{
			{ID: "col-email", ColumnName: "email", ColumnType: "static"},
		},
	}
	repo := newEnrichSyncMockRepo(tbl)
	svc := &service{
		repo: repo,
		runTableFn: func(_ context.Context, _, _, _ string, _ *requests.RunTableRequest) ([]map[string]interface{}, error) {
			return nil, errors.New("run failed")
		},
	}
	_, err := svc.EnrichTableSync(context.Background(), "tbl-err-clean", "user-1", "ws-1", &EnrichTableSyncRequest{
		Rows:      []map[string]interface{}{{"email": "a@b.com"}},
		Ephemeral: false,
	})
	require.Error(t, err)
	assert.Empty(t, repo.rows, "created rows must be cleaned up when RunTable fails")
}

func TestEnrichTableSync_DoesNotForwardIdempotencyKeyToRunTable(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-idem",
		WorkspaceID: "ws-1",
		Columns: []models.TableColumn{
			{ID: "col-email", ColumnName: "email", ColumnType: "static"},
		},
	}
	repo := newEnrichSyncMockRepo(tbl)
	var capturedReq *requests.RunTableRequest
	svc := &service{
		repo: repo,
		runTableFn: func(_ context.Context, _, _, _ string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
			capturedReq = req
			return []map[string]interface{}{}, nil
		},
	}

	_, err := svc.EnrichTableSync(context.Background(), "tbl-idem", "user-1", "ws-1", &EnrichTableSyncRequest{
		Rows:           []map[string]interface{}{{"email": "a@b.com"}},
		Ephemeral:      true,
		IdempotencyKey: "client-idem-key-123",
	})
	require.NoError(t, err)
	require.NotNil(t, capturedReq)
	assert.Empty(t, capturedReq.IdempotencyKey, "EnrichTableSync must not forward IdempotencyKey to RunTable")
}

func TestEnrichTableSync_RejectsEphemeralWithExistingRowIDs(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-eph-rowids",
		WorkspaceID: "ws-1",
		Columns: []models.TableColumn{
			{ID: "col-email", ColumnName: "email", ColumnType: "static"},
		},
	}
	repo := newEnrichSyncMockRepo(tbl)
	runCalled := false
	svc := &service{
		repo: repo,
		runTableFn: func(_ context.Context, _, _, _ string, _ *requests.RunTableRequest) ([]map[string]interface{}, error) {
			runCalled = true
			return nil, nil
		},
	}

	_, err := svc.EnrichTableSync(context.Background(), "tbl-eph-rowids", "user-1", "ws-1", &EnrichTableSyncRequest{
		RowIDs:    []string{"existing-row-1"},
		Ephemeral: true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ephemeral sync enrich cannot target existing rowIds")
	assert.False(t, runCalled, "RunTable must not be called when ephemeral=true with rowIds")
}

func TestEnrichTableSync_CancelsJobsOnClientDisconnect(t *testing.T) {
	tbl := &models.TableInstance{
		ID:          "tbl-cancel",
		WorkspaceID: "ws-1",
		Columns: []models.TableColumn{
			{ID: "col-email", ColumnName: "email", ColumnType: "static"},
		},
	}
	repo := newEnrichSyncMockRepo(tbl)
	svc := &service{
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		runTableFn: func(_ context.Context, tableID, _, _ string, _ *requests.RunTableRequest) ([]map[string]interface{}, error) {
			repo.mu.Lock()
			repo.jobs["job-cancel-1"] = &models.JobQueue{
				ID:              "job-cancel-1",
				TableInstanceID: tableID,
				Status:          string(models.JobStatusRunning),
			}
			repo.mu.Unlock()
			return []map[string]interface{}{{"jobId": "job-cancel-1"}}, nil
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(40 * time.Millisecond)
		cancel()
	}()

	_, err := svc.EnrichTableSync(ctx, "tbl-cancel", "user-1", "ws-1", &EnrichTableSyncRequest{
		Rows:          []map[string]interface{}{{"email": "a@b.com"}},
		Ephemeral:     true,
		WaitTimeoutMs: 5000,
	})
	require.ErrorIs(t, err, context.Canceled)

	repo.mu.Lock()
	jobStatus := repo.jobs["job-cancel-1"].Status
	rowsLeft := len(repo.rows)
	repo.mu.Unlock()
	assert.Equal(t, "cancelled", jobStatus, "job must be cancelled when client disconnects")
	assert.Zero(t, rowsLeft, "ephemeral rows must be cleaned up when client disconnects")
}
