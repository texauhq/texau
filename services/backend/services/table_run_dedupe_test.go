package services

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// dedupeRepo keeps queued cells and live jobs in memory, as MarkCellsQueued would.
type dedupeRepo struct {
	nopRepo
	mu    sync.Mutex
	cells []models.CellData
	jobs  []models.JobQueue
}

func (r *dedupeRepo) GetCellsByColumnIDsAndRowIDs(_ context.Context, _, _ string, _ []string, _ []string) ([]models.CellData, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]models.CellData(nil), r.cells...), nil
}

func (r *dedupeRepo) GetJobsByTableInstanceID(_ context.Context, _ string, _ []string) ([]models.JobQueue, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]models.JobQueue(nil), r.jobs...), nil
}

// A double click sends the same run twice at once: exactly one may queue (and so charge) the cells.
func TestRunClaim_ConcurrentRunsOfSameCellsChargeOnce(t *testing.T) {
	repo := &dedupeRepo{}
	svc := &service{
		repo:        repo,
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		redisClient: &memRedisClient{data: map[string]string{}},
	}
	table := &models.TableInstance{ID: "t1", Columns: []models.TableColumn{{ID: "enrich", ColumnType: "processor"}}}

	var charged, conflicts int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := svc.withRunClaim(context.Background(), "ws1", "t1", func() error {
				rows, err := svc.dropActiveRunCells(context.Background(), table, "ws1", []string{"enrich"}, []string{"r1"})
				if err != nil {
					return err
				}
				// createJobBatches + markRunCellsQueued
				repo.mu.Lock()
				job := "job-" + rows[0]
				repo.jobs = append(repo.jobs, models.JobQueue{ID: job})
				repo.cells = append(repo.cells, models.CellData{RowID: "r1", ColumnID: "enrich", ProcessingStatus: "queued", JobID: &job})
				repo.mu.Unlock()
				mu.Lock()
				charged++
				mu.Unlock()
				return nil
			})
			if err != nil {
				mu.Lock()
				conflicts++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	require.Equal(t, 1, charged)
	require.Equal(t, 1, conflicts)
}

func TestDropActiveRunCells(t *testing.T) {
	live, dead := "live", "dead"
	repo := &dedupeRepo{
		jobs: []models.JobQueue{{ID: live}},
		cells: []models.CellData{
			{RowID: "r1", ColumnID: "enrich", ProcessingStatus: "queued", JobID: &live},
			{RowID: "r2", ColumnID: "enrich", ProcessingStatus: "processing", JobID: &dead}, // job ended: free
			{RowID: "r3", ColumnID: "enrich", ProcessingStatus: "completed", JobID: &live},  // filled: run again allowed
		},
	}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	table := &models.TableInstance{ID: "t1", Columns: []models.TableColumn{{ID: "enrich", ColumnType: "processor"}}}

	rows, err := svc.dropActiveRunCells(context.Background(), table, "ws1", []string{"enrich"}, []string{"r1", "r2", "r3"})
	require.NoError(t, err)
	require.Equal(t, []string{"r2", "r3"}, rows)

	_, err = svc.dropActiveRunCells(context.Background(), table, "ws1", []string{"enrich"}, []string{"r1"})
	require.Error(t, err)
}

// A run that outlives runClaimTTL must not delete the claim a later run took in the meantime.
func TestRunClaim_ReleasesOnlyItsOwnClaim(t *testing.T) {
	redis := &memRedisClient{data: map[string]string{}}
	svc := &service{logger: clients.NewLogger(&entities.Config{LogLevel: "error"}), redisClient: redis}
	ctx := context.Background()

	require.NoError(t, svc.withRunClaim(ctx, "ws1", "t1", func() error {
		// The claim expired and another run took it.
		return redis.Set(ctx, "run:claim:ws1:t1", "other-run", runClaimTTL)
	}))
	held, err := redis.Get(ctx, "run:claim:ws1:t1")
	require.NoError(t, err)
	require.Equal(t, "other-run", held)

	require.NoError(t, redis.Del(ctx, "run:claim:ws1:t1"))
	require.NoError(t, svc.withRunClaim(ctx, "ws1", "t1", func() error { return nil }))
	held, _ = redis.Get(ctx, "run:claim:ws1:t1")
	require.Empty(t, held)
}

// A background run (auto-trigger, webhook, drip, schedule) does not wait on the table claim a
// user-started run holds: a burst of them would time out behind it and be dropped.
func TestRunTable_BackgroundRunSkipsClaim(t *testing.T) {
	redis := &memRedisClient{data: map[string]string{"run:claim:ws1:t1": "held-by-a-user-run"}}
	svc := &service{repo: &dedupeRepo{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"}), redisClient: redis}

	start := time.Now()
	_, err := svc.RunTable(context.Background(), "t1", "u1", "ws1", &requests.RunTableRequest{JobType: "auto_trigger"})
	// It got past the claim and failed inside runTable (the fake repo has no table).
	require.Error(t, err)
	require.NotContains(t, err.Error(), "Another run on this table is starting")
	require.Less(t, time.Since(start), runIdemInflightWait)
}
