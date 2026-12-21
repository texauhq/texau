package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func TestRowsMatchingCellFilter(t *testing.T) {
	rows := []string{"r-missing", "r-empty", "r-value", "r-failed", "r-failed-value", "r-processing"}
	cells := []models.CellData{
		{RowID: "r-empty", ColumnID: "c1", ProcessingStatus: "idle", ValueText: strPtr("")},
		{RowID: "r-value", ColumnID: "c1", ProcessingStatus: "completed", ValueText: strPtr("x")},
		{RowID: "r-failed", ColumnID: "c1", ProcessingStatus: "failed"},
		{RowID: "r-failed-value", ColumnID: "c1", ProcessingStatus: "failed", ValueText: strPtr("old")},
		{RowID: "r-processing", ColumnID: "c1", ProcessingStatus: "processing"},
	}

	require.Equal(t, []string{"r-missing", "r-empty", "r-failed"},
		rowsMatchingCellFilter(rows, []string{"c1"}, cells, true, false))
	require.Equal(t, []string{"r-failed", "r-failed-value"},
		rowsMatchingCellFilter(rows, []string{"c1"}, cells, false, true))
	require.Equal(t, []string{"r-missing", "r-empty", "r-failed", "r-failed-value"},
		rowsMatchingCellFilter(rows, []string{"c1"}, cells, true, true))
}

func TestCellMatchesRunFilter_NotFoundAndValidationFailed(t *testing.T) {
	notFound := &models.CellData{ProcessingStatus: "not_found", ValueText: strPtr("stale")}
	invalid := &models.CellData{ProcessingStatus: "validation_failed", ValueText: strPtr("bad")}
	require.True(t, cellMatchesRunFilter(notFound, true, false))
	require.False(t, cellMatchesRunFilter(notFound, false, true))
	require.True(t, cellMatchesRunFilter(invalid, false, true))
	require.False(t, cellMatchesRunFilter(invalid, true, false))
}

func TestSelectRunRows_CellFilterNeedsOneColumn(t *testing.T) {
	table := runSelectionTable()
	table.Columns = append(table.Columns,
		models.TableColumn{ID: "auto", ColumnType: "processor", ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true}}},
		models.TableColumn{ID: "auto-next", ColumnType: "processor", ProcessorConfig: map[string]interface{}{"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{"auto"}}}},
		models.TableColumn{ID: "wf", ColumnType: "processor", WaterfallGroupID: strPtr("g1")},
	)
	svc := newRunSelectionService(&runSelectionRepo{rows: []models.TableRow{{ID: "r1"}}})
	rejected := []*requests.RunTableRequest{
		{TargetType: requests.JobTargetTypeTable, OnlyEmpty: true},
		{TargetType: requests.JobTargetTypeRow, RowIDs: []string{"r1"}, OnlyEmpty: true},
		{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich"}, RunDownstream: true, StatusIn: []string{"failed"}},
		{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"src"}, OnlyEmpty: true},
		{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"auto"}, OnlyEmpty: true},
		{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"wf"}, OnlyEmpty: true},
	}
	for _, req := range rejected {
		_, err := svc.selectRunRows(context.Background(), "t1", "ws1", req, table)
		require.Error(t, err, "%+v", req)
	}
	// Without a cell filter the same multi-column run is allowed.
	_, err := svc.selectRunRows(context.Background(), "t1", "ws1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeTable}, table)
	require.NoError(t, err)
	// A multi-column run takes the filter: the workflow applies it per cell and does not
	// append auto-trigger columns.
	_, err = svc.selectRunRows(context.Background(), "t1", "ws1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich", "auto"}, OnlyEmpty: true}, table)
	require.NoError(t, err)
}

func TestSelectRunRows_AutoTriggerFollowedByDatasourceRejectsCellFilter(t *testing.T) {
	// Datasource is first in the slice and depends on echo with auto_trigger.
	table := &models.TableInstance{Columns: []models.TableColumn{
		{ID: "feed", ColumnType: "datasource", ColumnOrder: 4, DatasourceConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{"echo"}},
		}},
		{ID: "echo", ColumnType: "derived", ColumnOrder: 1, DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true},
		}},
	}}
	svc := newRunSelectionService(&runSelectionRepo{rows: []models.TableRow{{ID: "r1"}}})
	_, err := svc.selectRunRows(context.Background(), "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"echo"},
		OnlyEmpty:  true,
	}, table)
	require.Error(t, err)
}

func TestSelectRunRows_EqualColumnOrderCountsAsLater(t *testing.T) {
	// The other executable column is earlier in the slice, shares ColumnOrder, and auto-triggers on echo.
	table := &models.TableInstance{Columns: []models.TableColumn{
		{ID: "feed", ColumnType: "datasource", ColumnOrder: 2, DatasourceConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{"echo"}},
		}},
		{ID: "echo", ColumnType: "derived", ColumnOrder: 2, DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true},
		}},
	}}
	svc := newRunSelectionService(&runSelectionRepo{rows: []models.TableRow{{ID: "r1"}}})
	_, err := svc.selectRunRows(context.Background(), "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"echo"},
		OnlyEmpty:  true,
	}, table)
	require.Error(t, err)
}

func TestSelectRunRows_AutoTriggerWithNothingAfterAllowsCellFilter(t *testing.T) {
	table := &models.TableInstance{Columns: []models.TableColumn{
		{ID: "src", ColumnType: "static", ColumnOrder: 0},
		{ID: "echo", ColumnType: "derived", ColumnOrder: 1, DerivedConfig: map[string]interface{}{
			"run_settings": map[string]interface{}{"auto_trigger": true},
		}},
		{ID: "note", ColumnType: "static", ColumnOrder: 2},
	}}
	svc := newRunSelectionService(&runSelectionRepo{rows: []models.TableRow{{ID: "r1"}}})
	sel, err := svc.selectRunRows(context.Background(), "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"echo"},
		OnlyEmpty:  true,
	}, table)
	require.NoError(t, err)
	require.Equal(t, []string{"r1"}, sel.rows)
}

func TestRowsMatchingCellFilter_AnyColumnMatches(t *testing.T) {
	cells := []models.CellData{
		{RowID: "r1", ColumnID: "c1", ProcessingStatus: "completed", ValueText: strPtr("x")},
		{RowID: "r1", ColumnID: "c2", ProcessingStatus: "completed", ValueText: strPtr("y")},
		{RowID: "r2", ColumnID: "c1", ProcessingStatus: "completed", ValueText: strPtr("x")},
	}
	require.Equal(t, []string{"r2"},
		rowsMatchingCellFilter([]string{"r1", "r2"}, []string{"c1", "c2"}, cells, true, false))
}

type runSelectionRepo struct {
	nopRepo
	rows       []models.TableRow
	cells      []models.CellData
	activeJobs []models.JobQueue
}

func (r *runSelectionRepo) GetJobsByTableInstanceID(ctx context.Context, tableInstanceID string, statuses []string) ([]models.JobQueue, error) {
	return r.activeJobs, nil
}

func TestSelectRunRows_StaleQueuedCellIsFree(t *testing.T) {
	repo := &runSelectionRepo{
		rows: []models.TableRow{{ID: "r-live"}, {ID: "r-stale"}},
		cells: []models.CellData{
			{RowID: "r-live", ColumnID: "enrich", ProcessingStatus: "queued", JobID: strPtr("job-live")},
			{RowID: "r-stale", ColumnID: "enrich", ProcessingStatus: "queued", JobID: strPtr("job-dead")},
		},
		activeJobs: []models.JobQueue{{ID: "job-live"}},
	}
	sel, err := newRunSelectionService(repo).selectRunRows(context.Background(), "t1", "ws1",
		&requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich"}, OnlyEmpty: true}, runSelectionTable())
	require.NoError(t, err)
	require.Equal(t, []string{"r-stale"}, sel.rows)
}

func TestSelectRunRows_StaleQueuedCellKeepsPriorStatus(t *testing.T) {
	repo := &runSelectionRepo{
		rows: []models.TableRow{{ID: "r-failed"}, {ID: "r-done"}},
		cells: []models.CellData{
			{RowID: "r-failed", ColumnID: "enrich", ProcessingStatus: "queued", JobID: strPtr("job-dead"), QueuedFromStatus: strPtr("failed")},
			{RowID: "r-done", ColumnID: "enrich", ProcessingStatus: "queued", JobID: strPtr("job-dead"), QueuedFromStatus: strPtr("completed"), ValueText: strPtr("x")},
		},
	}
	sel, err := newRunSelectionService(repo).selectRunRows(context.Background(), "t1", "ws1",
		&requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich"}, StatusIn: []string{"failed"}}, runSelectionTable())
	require.NoError(t, err)
	require.Equal(t, []string{"r-failed"}, sel.rows)
}

func (r *runSelectionRepo) GetAllTableRows(ctx context.Context, tableID, workspaceID string) ([]models.TableRow, error) {
	return r.rows, nil
}

func (r *runSelectionRepo) GetTableRowIDs(_ context.Context, _, _ string, limit int) ([]string, int, error) {
	ids := make([]string, 0, len(r.rows))
	for _, row := range r.rows {
		ids = append(ids, row.ID)
	}
	if limit > 0 && limit < len(ids) {
		ids = ids[:limit]
	}
	return ids, len(r.rows), nil
}

func (r *runSelectionRepo) GetRowsByIDs(ctx context.Context, tableID, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	var out []models.TableRow
	for _, row := range r.rows {
		for _, id := range rowIDs {
			if row.ID == id {
				out = append(out, row)
			}
		}
	}
	return out, nil
}

func (r *runSelectionRepo) FilterRowIDsWithCells(ctx context.Context, rowIDs []string) ([]string, error) {
	return rowIDs, nil
}

func (r *runSelectionRepo) GetCellsByColumnIDs(ctx context.Context, tableID, workspaceID string, columnIDs []string) ([]models.CellData, error) {
	return r.cells, nil
}

func newRunSelectionService(repo *runSelectionRepo) *service {
	return &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
}

func runSelectionTable() *models.TableInstance {
	return &models.TableInstance{Columns: []models.TableColumn{
		{ID: "src", ColumnType: "static"},
		{ID: "enrich", ColumnType: "derived"},
	}}
}

func TestSelectRunRows_OnlyEmptyAndFailed(t *testing.T) {
	repo := &runSelectionRepo{
		rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}, {ID: "r3"}},
		cells: []models.CellData{
			{RowID: "r1", ColumnID: "enrich", ProcessingStatus: "completed", ValueText: strPtr("done")},
			{RowID: "r2", ColumnID: "enrich", ProcessingStatus: "failed"},
		},
	}
	svc := newRunSelectionService(repo)
	ctx := context.Background()

	sel, err := svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeTable}, runSelectionTable())
	require.NoError(t, err)
	require.NoError(t, sel.emptyErr)
	require.Equal(t, []string{"r1", "r2", "r3"}, sel.rows)

	sel, err = svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich"}, OnlyEmpty: true}, runSelectionTable())
	require.NoError(t, err)
	require.Equal(t, []string{"r2", "r3"}, sel.rows)
	require.Equal(t, 3, sel.candidates)

	sel, err = svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich"}, StatusIn: []string{"failed"}}, runSelectionTable())
	require.NoError(t, err)
	require.Equal(t, []string{"r2"}, sel.rows)
}

func TestSelectRunRows_NothingMatchesSetsEmptyErr(t *testing.T) {
	repo := &runSelectionRepo{
		rows:  []models.TableRow{{ID: "r1"}},
		cells: []models.CellData{{RowID: "r1", ColumnID: "enrich", ProcessingStatus: "completed", ValueText: strPtr("done")}},
	}
	sel, err := newRunSelectionService(repo).selectRunRows(context.Background(), "t1", "ws1",
		&requests.RunTableRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich"}, OnlyEmpty: true}, runSelectionTable())
	require.NoError(t, err)
	require.Error(t, sel.emptyErr)
	require.Empty(t, sel.rows)
	require.Equal(t, 1, sel.candidates)
}

func TestSelectRunRows_TableTargetHonoursRowIDs(t *testing.T) {
	repo := &runSelectionRepo{rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}, {ID: "r3"}}}
	sel, err := newRunSelectionService(repo).selectRunRows(context.Background(), "t1", "ws1",
		&requests.RunTableRequest{TargetType: requests.JobTargetTypeTable, RowIDs: []string{"r2"}}, runSelectionTable())
	require.NoError(t, err)
	require.Equal(t, []string{"r2"}, sel.rows)
}

func TestEvaluateCondition_Failed(t *testing.T) {
	svc := newRunSelectionService(&runSelectionRepo{})
	cond := filterCondition{ColumnID: "c1", Operator: conditionOpFailed}

	require.True(t, svc.evaluateCondition(context.Background(), cond, map[string]*models.CellData{"c1": {ProcessingStatus: "failed"}}, nil))
	require.False(t, svc.evaluateCondition(context.Background(), cond, map[string]*models.CellData{"c1": {ProcessingStatus: "completed"}}, nil))
	require.False(t, svc.evaluateCondition(context.Background(), cond, map[string]*models.CellData{}, nil))
}

type noGetAllRowsRepo struct {
	runSelectionRepo
	rowIDsCalled int
}

func (r *noGetAllRowsRepo) GetAllTableRows(_ context.Context, _, _ string) ([]models.TableRow, error) {
	panic("GetAllTableRows must not be called by resolveTableTarget or resolveColumnTarget")
}

func (r *noGetAllRowsRepo) GetTableRowIDs(_ context.Context, _, _ string, limit int) ([]string, int, error) {
	r.rowIDsCalled++
	ids := make([]string, 0, len(r.rows))
	for _, row := range r.rows {
		ids = append(ids, row.ID)
	}
	if limit > 0 && len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, len(r.rows), nil
}

func TestResolveTarget_UsesGetTableRowIDsInsteadOfGetAllTableRows(t *testing.T) {
	repo := &noGetAllRowsRepo{
		runSelectionRepo: runSelectionRepo{
			rows: []models.TableRow{{ID: "r1"}, {ID: "r2"}, {ID: "r3"}},
		},
	}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	ids, _, _, err := svc.resolveColumnTarget(context.Background(), "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn,
		ColumnIDs:  []string{"enrich"},
	}, runSelectionTable())
	require.NoError(t, err)
	require.Equal(t, []string{"r1", "r2", "r3"}, ids)

	ids2, _, _, err := svc.resolveTableTarget(context.Background(), "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeTable,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"r1", "r2", "r3"}, ids2)
	require.Equal(t, 2, repo.rowIDsCalled)
}

func TestQA02NumericFilterSelection(t *testing.T) {
	repo := &runSelectionRepo{
		rows: []models.TableRow{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}},
		cells: []models.CellData{
			{RowID: "a", ColumnID: "src", ValueNumber: strPtr("150")},
			{RowID: "b", ColumnID: "src", ValueNumber: strPtr("20")},
			{RowID: "c", ColumnID: "src", ValueNumber: strPtr("5000")},
			{RowID: "d", ColumnID: "src", ValueNumber: strPtr("100")},
		},
	}
	ctx := context.Background()
	svc := newRunSelectionService(repo)
	for _, tc := range []struct {
		value string
		want  []string
	}{
		{"100", []string{"a", "c"}},
		{"10000", nil},
	} {
		filter := map[string]any{"advancedFilter": map[string]any{
			"conditions": []any{map[string]any{"columnId": "src", "operator": "greater_than", "value": tc.value}},
		}}
		ids, limited, err := svc.resolveFilteredRowIDs(ctx, "t1", "ws1", filter, "")
		require.NoError(t, err)
		require.True(t, limited)
		require.ElementsMatch(t, tc.want, ids)
		sel, err := svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{
			TargetType: requests.JobTargetTypeColumn,
			ColumnIDs:  []string{"enrich"},
			Selection:  &requests.RowSelection{Mode: "all", Filter: filter},
		}, runSelectionTable())
		require.NoError(t, err)
		require.ElementsMatch(t, tc.want, sel.rows)
	}
}

func TestQA02ScheduledDatasourceRejectsRowScope(t *testing.T) {
	scheduleID := "schedule"
	table := runSelectionTable()
	table.Columns = append(table.Columns, models.TableColumn{ID: "feed", ColumnType: "datasource"})
	svc := newRunSelectionService(&runSelectionRepo{rows: []models.TableRow{{ID: "a"}}})
	ctx := context.Background()

	for _, req := range []requests.RunTableRequest{
		{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"feed"}, RowIDs: []string{"a"}},
		{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"enrich", "feed"}, RowIDs: []string{"a"}},
		{TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"feed"}, Selection: &requests.RowSelection{Mode: "ids", RowIDs: []string{"a"}}},
	} {
		req.ScheduledJobID = &scheduleID
		_, err := svc.selectRunRows(ctx, "t1", "ws1", &req, table)
		require.ErrorContains(t, err, "scheduled datasource columns do not support row filters or selected rows")
	}

	limit := 20
	start := 2
	sel, err := svc.selectRunRows(ctx, "t1", "ws1", &requests.RunTableRequest{
		TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"feed"}, ScheduledJobID: &scheduleID,
		RowLimit: &limit, StartingRow: &start,
	}, table)
	require.NoError(t, err)
	require.True(t, sel.datasourceRun)
}
