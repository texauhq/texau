package services

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

func TestBatchRows_UsesDefaultBatchSize(t *testing.T) {
	t.Setenv(maxRowsPerBatchEnvKey, "")

	svc := &service{}
	rows := make([]string, DefaultMaxRowsPerBatch+1)
	for i := range rows {
		rows[i] = "row"
	}

	batches := svc.batchRows(rows)

	require.Len(t, batches, 2)
	require.Len(t, batches[0], DefaultMaxRowsPerBatch)
	require.Len(t, batches[1], 1)
}

func TestBatchRows_UsesEnvOverride(t *testing.T) {
	t.Setenv(maxRowsPerBatchEnvKey, "3")

	svc := &service{}
	rows := []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7"}

	batches := svc.batchRows(rows)

	require.Len(t, batches, 3)
	require.Len(t, batches[0], 3)
	require.Len(t, batches[1], 3)
	require.Len(t, batches[2], 1)
}

func TestBatchRows_InvalidEnvFallsBackToDefault(t *testing.T) {
	t.Setenv(maxRowsPerBatchEnvKey, "0")

	svc := &service{}
	rows := make([]string, DefaultMaxRowsPerBatch+1)
	for i := range rows {
		rows[i] = "row"
	}

	batches := svc.batchRows(rows)

	require.Len(t, batches, 2)
	require.Len(t, batches[0], DefaultMaxRowsPerBatch)
	require.Len(t, batches[1], 1)
}

// selectionRunRepo splits the loaded page from the full table.
// GetAllTableRows returns the loaded page. GetTableRowIDs returns every id,
// which is what a mode "all" selection must use.
type selectionRunRepo struct {
	runSelectionRepo
	table        *models.TableInstance
	loaded       []models.TableRow
	allIDs       []string
	queuedRowIDs []string
}

func (r *selectionRunRepo) GetTableByIDWithColumns(context.Context, string, string) (*models.TableInstance, error) {
	return r.table, nil
}

func (r *selectionRunRepo) GetAllTableRows(context.Context, string, string) ([]models.TableRow, error) {
	return r.loaded, nil
}

func (r *selectionRunRepo) GetTableRowIDs(_ context.Context, _, _ string, limit int) ([]string, int, error) {
	ids := r.allIDs
	if limit >= 0 && limit < len(ids) {
		ids = ids[:limit]
	}
	return append([]string(nil), ids...), len(r.allIDs), nil
}

func (r *selectionRunRepo) GetSubscriptionByWorkspaceID(context.Context, string) (*models.Subscription, error) {
	return &models.Subscription{}, nil
}

func (r *selectionRunRepo) MarkCellsQueued(_ context.Context, _ string, rowIDs []string, _ []string, _ map[string]string) error {
	r.queuedRowIDs = append(r.queuedRowIDs, rowIDs...)
	return nil
}

func newSelectionRunService(repo *selectionRunRepo) *service {
	return &service{
		repo:          repo,
		logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
		config:        &entities.Config{},
		eventProducer: &stubEventProducer{},
	}
}

func selectionRowID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

// threeHundredRows is 300 table rows. The loaded page is the first 100.
// excluded is inside that page, so a run that only sees the page cannot return 299.
func threeHundredRows() (ids []string, excluded string, repo *selectionRunRepo, table *models.TableInstance) {
	ids = make([]string, 300)
	rows := make([]models.TableRow, 300)
	for i := range ids {
		ids[i] = selectionRowID(i + 1)
		rows[i] = models.TableRow{ID: ids[i]}
	}
	excluded = ids[0]
	table = runSelectionTable()
	table.ID = "t1"
	table.WorkspaceID = "ws1"
	table.IsActive = true
	repo = &selectionRunRepo{
		runSelectionRepo: runSelectionRepo{rows: rows},
		table:            table,
		loaded:           append([]models.TableRow(nil), rows[:100]...),
		allIDs:           ids,
	}
	return ids, excluded, repo, table
}

func allButOneSelection(excluded string) *requests.RowSelection {
	return &requests.RowSelection{Mode: "all", ExcludedRowIDs: []string{excluded}}
}

func columnSelectionRun(sel *requests.RowSelection) *requests.RunTableRequest {
	return &requests.RunTableRequest{
		OrganizationID: "00000000-0000-4000-8000-0000000000aa",
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      []string{"enrich"},
		JobType:        "manual",
		Selection:      sel,
	}
}

func sumRunRowCount(result []map[string]interface{}) int {
	n := 0
	for _, batch := range result {
		n += batch["rowCount"].(int)
	}
	return n
}

func requireBadRequest(t *testing.T, err error) {
	t.Helper()
	var domain *backenderr.DomainError
	require.ErrorAs(t, err, &domain)
	require.Equal(t, http.StatusBadRequest, domain.StatusCode)
}

func TestRunTable_SelectionAllTargetsEveryRowExceptExcluded(t *testing.T) {
	ids, excluded, repo, table := threeHundredRows()
	svc := newSelectionRunService(repo)
	sel := allButOneSelection(excluded)
	ctx := context.Background()

	got, err := svc.RunTable(ctx, "t1", "user-1", "ws1", columnSelectionRun(sel))
	require.NoError(t, err)
	require.Equal(t, 299, sumRunRowCount(got))

	rowReq := &requests.RunTableRequest{TargetType: requests.JobTargetTypeRow, Selection: sel}
	rowSel, err := svc.selectRunRows(ctx, "t1", "ws1", rowReq, table)
	require.NoError(t, err)
	require.NoError(t, rowSel.emptyErr)
	require.Len(t, rowSel.rows, 299)
	require.NotContains(t, rowSel.rows, excluded)
	require.Contains(t, rowSel.rows, ids[250])

	est, err := svc.EstimateRun(ctx, "t1", "ws1", &requests.RunEstimateRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
		Selection:  sel,
	})
	require.NoError(t, err)
	require.Equal(t, 299, est.WillRun)
	require.Equal(t, sumRunRowCount(got), est.WillRun)
}

func TestEstimateRun_SelectionAllReportsResolvedCount(t *testing.T) {
	_, excluded, repo, _ := threeHundredRows()
	svc := newSelectionRunService(repo)

	est, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
		Selection:  allButOneSelection(excluded),
	})
	require.NoError(t, err)
	require.Equal(t, 299, est.WillRun)
	require.Equal(t, 0, est.Skipped)
}

func TestRunTable_SelectionWithRowIDsOrWrongTargetIs400(t *testing.T) {
	ids, _, repo, table := threeHundredRows()
	svc := newSelectionRunService(repo)
	ctx := context.Background()
	sel := &requests.RowSelection{Mode: "all"}

	_, err := svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
		RowIDs:     []string{ids[1]},
		Selection:  sel,
	}, table)
	requireBadRequest(t, err)

	_, err = svc.EstimateRun(ctx, "t1", "ws1", &requests.RunEstimateRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
		RowIDs:     []string{ids[1]},
		Selection:  sel,
	})
	requireBadRequest(t, err)

	for _, target := range []requests.JobTargetType{requests.JobTargetTypeCell} {
		_, err = svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{
			TargetType: target,
			ColumnIDs:  []string{"enrich"},
			Selection:  sel,
		}, table)
		requireBadRequest(t, err)
	}

	_, err = svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
		Selection:  &requests.RowSelection{Mode: "nope"},
	}, table)
	requireBadRequest(t, err)
}

func TestSelectRunRows_ColumnWithoutSelectionUsesLoadedPage(t *testing.T) {
	ids, _, repo, table := threeHundredRows()
	svc := newSelectionRunService(repo)

	sel, err := svc.selectRunRows(context.Background(), "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
	}, table)
	require.NoError(t, err)
	require.NoError(t, sel.emptyErr)
	require.Len(t, sel.rows, len(ids))
	require.Equal(t, ids[0], sel.rows[0])
}

func TestRunTable_SelectionAllOnlyEmptyQueuesEmptyCells(t *testing.T) {
	const filled, empty, missing = "row-filled", "row-empty", "row-missing"
	table := runSelectionTable()
	table.ID = "t1"
	table.WorkspaceID = "ws1"
	table.IsActive = true
	repo := &selectionRunRepo{
		runSelectionRepo: runSelectionRepo{
			rows: []models.TableRow{{ID: filled}, {ID: empty}, {ID: missing}},
			cells: []models.CellData{
				{RowID: filled, ColumnID: "enrich", ProcessingStatus: "completed", ValueText: strPtr("acme")},
				{RowID: empty, ColumnID: "enrich", ProcessingStatus: "idle", ValueText: strPtr("")},
			},
		},
		table:  table,
		loaded: []models.TableRow{{ID: filled}},
		allIDs: []string{filled, empty, missing},
	}
	svc := newSelectionRunService(repo)
	req := &requests.RunTableRequest{
		OrganizationID: "00000000-0000-4000-8000-0000000000aa",
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      []string{"enrich"},
		JobType:        "manual",
		OnlyEmpty:      true,
		Selection:      &requests.RowSelection{Mode: "all"},
	}

	got, err := svc.RunTable(context.Background(), "t1", "user-1", "ws1", req)
	require.NoError(t, err)
	require.Equal(t, 2, sumRunRowCount(got))
	require.ElementsMatch(t, []string{empty, missing}, repo.queuedRowIDs)
	require.NotContains(t, repo.queuedRowIDs, filled)

	est, err := svc.EstimateRun(context.Background(), "t1", "ws1", &requests.RunEstimateRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
		OnlyEmpty:  true,
		Selection:  &requests.RowSelection{Mode: "all"},
	})
	require.NoError(t, err)
	require.Equal(t, sumRunRowCount(got), est.WillRun)
	require.Equal(t, 1, est.Skipped)
}

func TestResolveTargetData_RejectsForeignColumnIDs(t *testing.T) {
	s := &service{logger: quietLogger()}
	table := &models.TableInstance{ID: "t1", Columns: []models.TableColumn{{ID: "c1"}}}
	for _, tt := range []requests.JobTargetType{requests.JobTargetTypeColumn, requests.JobTargetTypeRow, requests.JobTargetTypeTable} {
		req := &requests.RunTableRequest{TargetType: tt, ColumnIDs: []string{"c1", "foreign"}}
		_, _, _, err := s.resolveTargetData(context.Background(), "t1", "ws", req, table)
		require.Error(t, err, tt)
		require.Contains(t, err.Error(), "do not belong", tt)
	}
}

func TestRunTable_TableTargetAcceptsRowSelectionFirstN(t *testing.T) {
	_, _, repo, _ := threeHundredRows()
	svc := newSelectionRunService(repo)
	ctx := context.Background()
	firstN := 10
	sel := &requests.RowSelection{Mode: "all", FirstN: &firstN}

	got, err := svc.RunTable(ctx, "t1", "user-1", "ws1", &requests.RunTableRequest{
		OrganizationID: "00000000-0000-4000-8000-0000000000aa",
		TargetType:     requests.JobTargetTypeTable,
		JobType:        "manual",
		Selection:      sel,
	})
	require.NoError(t, err)
	require.Equal(t, 10, sumRunRowCount(got))

	est, err := svc.EstimateRun(ctx, "t1", "ws1", &requests.RunEstimateRequest{
		TargetType: requests.JobTargetTypeTable,
		Selection:  sel,
	})
	require.NoError(t, err)
	require.Equal(t, 10, est.WillRun)
}

func TestRunTable_IdempotencyKeyReturnsCachedRunWithoutDoubleReserving(t *testing.T) {
	_, _, repo, _ := threeHundredRows()
	redis := &memRedisClient{data: make(map[string]string)}
	svc := newSelectionRunService(repo)
	svc.redisClient = redis

	ctx := context.Background()
	firstN := 10
	req := &requests.RunTableRequest{
		OrganizationID: "00000000-0000-4000-8000-0000000000aa",
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      []string{"enrich"},
		JobType:        "manual",
		Selection:      &requests.RowSelection{Mode: "all", FirstN: &firstN},
		IdempotencyKey: "idem-seq-1",
	}

	first, err := svc.RunTable(ctx, "t1", "user-1", "ws1", req)
	require.NoError(t, err)
	require.Equal(t, 10, sumRunRowCount(first))
	require.Len(t, repo.queuedRowIDs, 10)

	// Redis key must follow run:idem:{wsID}:{tableID}:{key}
	cachedVal, err := redis.Get(ctx, "run:idem:ws1:t1:idem-seq-1")
	require.NoError(t, err)
	require.NotEmpty(t, cachedVal)

	// Duplicate sequential request returns the same job without re-queuing
	second, err := svc.RunTable(ctx, "t1", "user-1", "ws1", req)
	require.NoError(t, err)
	require.Len(t, second, len(first))
	require.Equal(t, first[0]["jobId"], second[0]["jobId"])
	require.Len(t, repo.queuedRowIDs, 10)
}

func TestRunTable_ConcurrentIdempotencyKeyReturnsSameJob(t *testing.T) {
	_, _, repo, _ := threeHundredRows()
	redis := &memRedisClient{data: make(map[string]string)}
	svc := newSelectionRunService(repo)
	svc.redisClient = redis

	const workers = 5
	start := make(chan struct{})
	results := make([][]map[string]interface{}, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup

	firstN := 10
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			req := &requests.RunTableRequest{
				OrganizationID: "00000000-0000-4000-8000-0000000000aa",
				TargetType:     requests.JobTargetTypeColumn,
				ColumnIDs:      []string{"enrich"},
				JobType:        "manual",
				Selection:      &requests.RowSelection{Mode: "all", FirstN: &firstN},
				IdempotencyKey: "idem-concurrent-1",
			}
			results[idx], errs[idx] = svc.RunTable(context.Background(), "t1", "user-1", "ws1", req)
		}(i)
	}

	close(start)
	wg.Wait()

	for i := 0; i < workers; i++ {
		require.NoError(t, errs[i])
		require.NotEmpty(t, results[i])
		require.Equal(t, results[0][0]["jobId"], results[i][0]["jobId"])
	}
	require.Len(t, repo.queuedRowIDs, 10)
}

type cancelCheckingRedis struct {
	*memRedisClient
	setCtxErr error
	delCtxErr error
}

func (r *cancelCheckingRedis) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	r.setCtxErr = ctx.Err()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return r.memRedisClient.Set(ctx, key, value, expiration)
}

func (r *cancelCheckingRedis) Del(ctx context.Context, keys ...string) error {
	r.delCtxErr = ctx.Err()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return r.memRedisClient.Del(ctx, keys...)
}

func TestRunTable_IdempotencyCachesEvenIfRequestContextCancelled(t *testing.T) {
	redis := &cancelCheckingRedis{memRedisClient: &memRedisClient{data: make(map[string]string)}}
	svc := &service{
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		redisClient: redis,
	}

	ctx, cancel := context.WithCancel(context.Background())
	out, err := svc.withRunIdempotency(ctx, "ws1", "t1", "idem-cancel-1", func() ([]map[string]interface{}, error) {
		cancel() // simulate client disconnect right after publishJobBatches
		return []map[string]interface{}{{"jobId": "job-1"}}, nil
	})
	require.NoError(t, err)
	require.Equal(t, "job-1", out[0]["jobId"])
	require.NoError(t, redis.setCtxErr)

	cached, gErr := redis.Get(context.Background(), "run:idem:ws1:t1:idem-cancel-1")
	require.NoError(t, gErr)
	require.Contains(t, cached, "job-1")
}
