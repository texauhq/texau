package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

type activeJobsRepo struct {
	estimateRepo
	jobs       []models.JobQueue
	statuses   []string
	cellCounts map[string]map[string]map[string]int // jobID -> columnID -> status -> count
}

func (r *activeJobsRepo) GetJobsByTableInstanceID(_ context.Context, _ string, statuses []string) ([]models.JobQueue, error) {
	r.statuses = statuses
	return r.jobs, nil
}

func (r *activeJobsRepo) CountJobCellStatuses(_ context.Context, jobID string) (map[string]map[string]int, error) {
	if r.cellCounts == nil {
		return nil, nil
	}
	return r.cellCounts[jobID], nil
}

func TestGetActiveJobs(t *testing.T) {
	queuedAt := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	startedAt := queuedAt.Add(time.Minute)
	repo := &activeJobsRepo{estimateRepo: estimateRepo{table: runSelectionTable()}, jobs: []models.JobQueue{
		{ID: "j1", TargetColumns: models.StringArray{"enrich"}, QueuedAt: queuedAt, StartedAt: &startedAt},
		{ID: "j2", QueuedAt: queuedAt},
	}}
	svc := newRunSelectionService(&runSelectionRepo{})
	svc.repo = repo

	got, err := svc.GetActiveJobs(context.Background(), "t1", "ws1")
	require.NoError(t, err)
	require.Equal(t, []string{"queued", "running"}, repo.statuses)
	require.Len(t, got.Jobs, 2)
	require.Equal(t, "j1", got.Jobs[0].JobID)
	require.Equal(t, []string{"enrich"}, got.Jobs[0].ColumnIDs)
	require.Equal(t, startedAt, got.Jobs[0].StartedAt)
	// a table run lists the runnable columns and falls back to the queue time
	require.Equal(t, []string{"enrich"}, got.Jobs[1].ColumnIDs)
	require.Equal(t, queuedAt, got.Jobs[1].StartedAt)
}

func TestGetActiveJobs_ProgressCounts(t *testing.T) {
	queuedAt := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	table := &models.TableInstance{
		Columns: []models.TableColumn{
			{ID: "enrich", ColumnType: "processor"},
			{ID: "colA", ColumnType: "processor"},
			{ID: "colB", ColumnType: "derived"},
		},
	}
	repo := &activeJobsRepo{
		estimateRepo: estimateRepo{table: table},
		jobs: []models.JobQueue{
			{
				ID:            "j1",
				TargetColumns: models.StringArray{"enrich"},
				TargetRows:    models.StringArray{"r1", "r2", "r3", "r4", "r5"},
				QueuedAt:      queuedAt,
			},
			{
				ID:            "j2",
				TargetColumns: models.StringArray{"colA", "colB"},
				TargetRows:    models.StringArray{"r1", "r2", "r3", "r4"},
				QueuedAt:      queuedAt,
			},
			{
				ID:            "j3",
				TargetColumns: models.StringArray{"enrich"},
				QueuedAt:      queuedAt,
			},
		},
		cellCounts: map[string]map[string]map[string]int{
			"j1": {
				"enrich": {"completed": 2, "not_found": 1, "failed": 1, "processing": 1},
			},
			"j2": {
				"colA": {"completed": 3, "queued": 1},
				"colB": {"skipped": 1, "validation_failed": 1, "processing": 2},
			},
			"j3": {
				"enrich": {"completed": 2, "queued": 3},
			},
		},
	}
	svc := newRunSelectionService(&runSelectionRepo{})
	svc.repo = repo

	got, err := svc.GetActiveJobs(context.Background(), "t1", "ws1")
	require.NoError(t, err)
	require.Len(t, got.Jobs, 3)

	// Single-column job gets Done, Total, and per-column breakdown
	require.Equal(t, 4, got.Jobs[0].Done)
	require.Equal(t, 5, got.Jobs[0].Total)
	require.Equal(t, responses.ActiveJobColumnProgress{
		Done: 4, Total: 5, Found: 2, NoMatch: 1, Failed: 1, NotRun: 0,
	}, got.Jobs[0].Columns["enrich"])

	// Multi-column job aggregates Done/Total across columns and keeps per-column progress
	require.Equal(t, 5, got.Jobs[1].Done)
	require.Equal(t, 8, got.Jobs[1].Total)
	require.Equal(t, responses.ActiveJobColumnProgress{
		Done: 3, Total: 4, Found: 3, NoMatch: 0, Failed: 0, NotRun: 0,
	}, got.Jobs[1].Columns["colA"])
	require.Equal(t, responses.ActiveJobColumnProgress{
		Done: 2, Total: 4, Found: 0, NoMatch: 0, Failed: 1, NotRun: 1,
	}, got.Jobs[1].Columns["colB"])

	// Job without TargetRows falls back to total cell status counts
	require.Equal(t, 2, got.Jobs[2].Done)
	require.Equal(t, 5, got.Jobs[2].Total)
}

type columnStatsRepo struct {
	estimateRepo
	stats map[string]models.ColumnCellStats
}

func (r *columnStatsRepo) CountTableRows(_ context.Context, _ string) (int, error) { return 10, nil }

func (r *columnStatsRepo) CountColumnCellStats(_ context.Context, _ string) (map[string]models.ColumnCellStats, error) {
	return r.stats, nil
}

func TestGetColumnStats(t *testing.T) {
	repo := &columnStatsRepo{
		estimateRepo: estimateRepo{table: runSelectionTable()},
		stats:        map[string]models.ColumnCellStats{"enrich": {Filled: 7, Failed: 2}},
	}
	svc := newRunSelectionService(&runSelectionRepo{})
	svc.repo = repo

	got, err := svc.GetColumnStats(context.Background(), "t1", "ws1")
	require.NoError(t, err)
	require.Equal(t, 3, got.Columns["enrich"].Empty)
	require.Equal(t, 2, got.Columns["enrich"].Failed)
	// a column with no cells is empty on every row
	require.Equal(t, 10, got.Columns["src"].Empty)
	require.Zero(t, got.Columns["src"].Failed)
}
