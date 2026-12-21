package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type queuedRepo struct {
	nopRepo
	marked    map[string]string // jobID -> waitingOn of "enrich"
	markedCol []string
	cells     []models.CellData
}

func (r *queuedRepo) MarkCellsQueued(_ context.Context, jobID string, _ []string, columnIDs []string, waitingOn map[string]string) error {
	r.marked = map[string]string{jobID: waitingOn["enrich"]}
	r.markedCol = columnIDs
	return nil
}

func (r *queuedRepo) GetCellsByColumnIDsAndRowIDs(_ context.Context, _, _ string, _ []string, _ []string) ([]models.CellData, error) {
	return r.cells, nil
}

func queuedTable() *models.TableInstance {
	group := "g1"
	parent := "wf"
	return &models.TableInstance{ID: "t1", Columns: []models.TableColumn{
		{ID: "src", ColumnType: "static"},
		{ID: "lookup", ColumnType: "processor"},
		{ID: "enrich", ColumnType: "derived", DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"depends_on": []interface{}{"src", "lookup"}},
		}},
		{ID: "wf", ColumnType: "processor", WaterfallGroupID: &group},
		{ID: "wf-provider", ColumnType: "processor", WaterfallGroupID: &group, ParentColumnID: &parent},
	}}
}

func TestQueuedColumns(t *testing.T) {
	table := queuedTable()
	require.Equal(t, []string{"lookup", "enrich", "wf"}, queuedColumns(table, nil))
	require.Equal(t, []string{"enrich"}, queuedColumns(table, []string{"enrich", "wf-provider"}))
}

func TestWaitingOnColumns(t *testing.T) {
	svc := newRunSelectionService(&runSelectionRepo{})
	table := queuedTable()
	// src is not part of the run, so enrich waits on lookup
	require.Equal(t, map[string]string{"enrich": "lookup"}, svc.waitingOnColumns(table, []string{"lookup", "enrich"}))
	require.Empty(t, svc.waitingOnColumns(table, []string{"enrich"}))
}

func TestMarkRunCellsQueued_PublishesQueuedCells(t *testing.T) {
	repo := &queuedRepo{cells: []models.CellData{
		{RowID: "r1", ColumnID: "lookup", ProcessingStatus: "queued"},
		{RowID: "r1", ColumnID: "enrich", ProcessingStatus: "queued"},
	}}
	producer := &webhookProducerFake{}
	svc := &service{repo: repo, eventProducer: producer, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	svc.markRunCellsQueued(context.Background(), queuedTable(), "ws1", nil, []JobBatch{
		{JobID: "job1", Payload: &events.TableExecutionPayload{RowIDs: []string{"r1"}}},
	})

	require.Equal(t, map[string]string{"job1": "lookup"}, repo.marked)
	require.Equal(t, []string{"lookup", "enrich", "wf"}, repo.markedCol)
	require.Len(t, producer.tableData, 1)
	require.Equal(t, "row_updated", producer.tableData[0].EventType)

	var rows map[string]map[string]map[string]interface{}
	require.NoError(t, json.Unmarshal(producer.tableData[0].Rows, &rows))
	require.Equal(t, "queued", rows["r1"]["enrich"]["status"])
	require.Equal(t, "lookup", rows["r1"]["enrich"]["waitingOnColumnId"])
	require.NotContains(t, rows["r1"]["lookup"], "waitingOnColumnId")
}

func TestMarkRunCellsQueued_SkipsLargeRuns(t *testing.T) {
	repo := &queuedRepo{}
	producer := &webhookProducerFake{}
	svc := &service{repo: repo, eventProducer: producer, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	columns := len(queuedColumns(queuedTable(), nil))
	rows := make([]string, maxQueuedCells/columns+1)

	svc.markRunCellsQueued(context.Background(), queuedTable(), "ws1", nil, []JobBatch{
		{JobID: "job1", Payload: &events.TableExecutionPayload{RowIDs: rows}},
	})

	require.Nil(t, repo.marked)
	require.Empty(t, producer.tableData)
}

type releaseRepo struct {
	nopRepo
	active    []models.JobQueue
	released  [][]string
	cancelled [][]string
}

func (r *releaseRepo) BulkUpdateJobStatus(_ context.Context, jobIDs []string, _ string) error {
	r.cancelled = append(r.cancelled, jobIDs)
	return nil
}

func (r *releaseRepo) GetTableByID(_ context.Context, id, _ string) (*models.TableInstance, error) {
	return &models.TableInstance{ID: id}, nil
}

func (r *releaseRepo) GetJobsByTableInstanceID(_ context.Context, _ string, _ []string) ([]models.JobQueue, error) {
	return r.active, nil
}

func (r *releaseRepo) ReleaseQueuedCells(_ context.Context, jobIDs []string) error {
	r.released = append(r.released, jobIDs)
	return nil
}

func TestCancelTableJobs_ReleasesQueuedCells(t *testing.T) {
	repo := &releaseRepo{active: []models.JobQueue{{ID: "j1"}, {ID: "j2"}}}
	svc := &service{repo: repo, redisClient: &stubRedisClient{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	n, err := svc.CancelTableJobs(context.Background(), "t1", "ws1", "")
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Equal(t, [][]string{{"j1", "j2"}}, repo.released)
	require.Equal(t, [][]string{{"j1", "j2"}}, repo.cancelled)
}

// A jobId cancels only that job and leaves the other job running.
func TestCancelTableJobs_OneJob(t *testing.T) {
	repo := &releaseRepo{active: []models.JobQueue{{ID: "j1"}, {ID: "j2"}}}
	svc := &service{repo: repo, redisClient: &stubRedisClient{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	n, err := svc.CancelTableJobs(context.Background(), "t1", "ws1", "j2")
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, [][]string{{"j2"}}, repo.cancelled)
	require.Equal(t, [][]string{{"j2"}}, repo.released)
}

// A jobId that is not an active job of this table (another table, another workspace, ended) is a 404.
func TestCancelTableJobs_UnknownJobIsNotFound(t *testing.T) {
	repo := &releaseRepo{active: []models.JobQueue{{ID: "j1"}}}
	svc := &service{repo: repo, redisClient: &stubRedisClient{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	n, err := svc.CancelTableJobs(context.Background(), "t1", "ws1", "other-table-job")
	require.Error(t, err)
	var de *backenderr.DomainError
	require.ErrorAs(t, err, &de)
	require.Equal(t, 404, de.StatusCode)
	require.Equal(t, 0, n)
	require.Empty(t, repo.cancelled)
	require.Empty(t, repo.released)
}

// A table read frees cells queued by a job that ended without a completion event, and leaves
// cells of live jobs and cells the job already processed alone.
func TestReleaseStaleQueuedRows(t *testing.T) {
	ended, live, prior := "ended", "live", "failed"
	repo := &releaseRepo{active: []models.JobQueue{{ID: live}}}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	rows := []models.TableRow{{CellDatas: []models.CellData{
		{ColumnID: "a", ProcessingStatus: "queued", JobID: &ended, QueuedFromStatus: &prior},
		{ColumnID: "b", ProcessingStatus: "queued", JobID: &ended},
		{ColumnID: "c", ProcessingStatus: "queued", JobID: &live},
		{ColumnID: "d", ProcessingStatus: "completed", JobID: &ended},
	}}}

	svc.releaseStaleQueuedRows(context.Background(), "t1", rows)

	require.Equal(t, [][]string{{ended}}, repo.released)
	got := map[string]string{}
	for _, c := range rows[0].CellDatas {
		got[c.ColumnID] = c.ProcessingStatus
	}
	require.Equal(t, map[string]string{"a": "failed", "b": "idle", "c": "queued", "d": "completed"}, got)
}

func TestReleaseStaleQueuedRows_NoQueuedCellsSkipsJobQuery(t *testing.T) {
	repo := &releaseRepo{}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	svc.releaseStaleQueuedRows(context.Background(), "t1", []models.TableRow{{CellDatas: []models.CellData{{ProcessingStatus: "completed"}}}})
	require.Empty(t, repo.released)
}

type perColumnQueuedRepo struct {
	nopRepo
	cells  []models.CellData
	marked map[string][]string // columnID -> rows
}

func (r *perColumnQueuedRepo) MarkCellsQueued(_ context.Context, _ string, rowIDs []string, columnIDs []string, _ map[string]string) error {
	for _, col := range columnIDs {
		r.marked[col] = append(r.marked[col], rowIDs...)
	}
	return nil
}

func (r *perColumnQueuedRepo) GetCellsByColumnIDsAndRowIDs(_ context.Context, _, _ string, _ []string, _ []string) ([]models.CellData, error) {
	return r.cells, nil
}

func TestMarkRunCellsQueued_FilteredMultiColumnMarksOnlyMatchingCells(t *testing.T) {
	filled := "x"
	repo := &perColumnQueuedRepo{marked: map[string][]string{}, cells: []models.CellData{
		{RowID: "r1", ColumnID: "lookup", ProcessingStatus: "completed", ValueText: &filled},
		{RowID: "r2", ColumnID: "lookup", ProcessingStatus: "failed"},
	}}
	svc := &service{repo: repo, eventProducer: &webhookProducerFake{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	svc.markRunCellsQueued(context.Background(), queuedTable(), "ws1", []string{"lookup", "enrich"}, []JobBatch{
		{JobID: "job1", Payload: &events.TableExecutionPayload{RowIDs: []string{"r1", "r2"}, OnlyEmpty: true}},
	})

	// r1.lookup holds a value, so only r2.lookup and both enrich cells (missing = empty) run.
	require.Equal(t, map[string][]string{"lookup": {"r2"}, "enrich": {"r1", "r2"}}, repo.marked)
}

func TestCheckCellFilterRun_MultiColumn(t *testing.T) {
	svc := newRunSelectionService(&runSelectionRepo{})
	table := queuedTable()
	table.Columns = append(table.Columns, models.TableColumn{ID: "ds", ColumnType: "datasource"})
	run := func(cols ...string) *requests.RunTableRequest {
		return &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: cols, OnlyEmpty: true}
	}
	// Several columns take the filter, including a waterfall parent: the workflow applies it per cell.
	require.NoError(t, svc.checkCellFilterRun(run("lookup", "enrich", "wf"), table))
	require.Error(t, svc.checkCellFilterRun(run("lookup", "ds"), table))
	// One column keeps the old rule.
	require.Error(t, svc.checkCellFilterRun(run("wf"), table))
}
