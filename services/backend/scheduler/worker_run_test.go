package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// runRepo fakes only the repo calls handleScheduledJobRun makes.
type runRepo struct {
	data.RepositoryManager
	job      *models.ScheduledJob
	updates  map[string]interface{}   // all writes merged
	writes   []map[string]interface{} // each write, in order
	claimErr error
}

func (r *runRepo) GetScheduledJobByID(context.Context, string) (*models.ScheduledJob, error) {
	return r.job, nil
}

func (r *runRepo) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	return &models.TableInstance{ID: tableID, WorkspaceID: workspaceID}, nil
}

func (r *runRepo) GetAllTableRows(context.Context, string, string) ([]models.TableRow, error) {
	return []models.TableRow{{ID: "a"}, {ID: "b"}}, nil
}

func (r *runRepo) GetCellsByColumnIDs(context.Context, string, string, []string) ([]models.CellData, error) {
	return []models.CellData{
		{RowID: "a", ColumnID: "employees", ValueNumber: 150},
		{RowID: "b", ColumnID: "employees", ValueNumber: 20},
	}, nil
}

func (r *runRepo) GetColumnByTableIDAndColumnID(context.Context, string, string) (*models.TableColumn, error) {
	return &models.TableColumn{ID: "employees", DataType: "number"}, nil
}

func (r *runRepo) GetWorkspaceByID(_ context.Context, workspaceID string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, IsReadOnly: false}, nil
}

func (r *runRepo) GetWorkspaceMember(_ context.Context, workspaceID, userID string) (*models.WorkspaceMember, error) {
	return &models.WorkspaceMember{WorkspaceID: workspaceID, UserID: userID, Role: models.WorkspaceRoleEditor}, nil
}

func (r *runRepo) UpdateScheduledJob(_ context.Context, _ string, updates map[string]interface{}) error {
	r.writes = append(r.writes, updates)
	for k, v := range updates {
		r.updates[k] = v
	}
	return nil
}

type runSvc struct {
	services.Service
	repo        *runRepo
	err         error
	calls       int
	writesAtRun int // writes made before RunTable created any job row
	request     *requests.RunTableRequest
}

func (s *runSvc) RunTable(_ context.Context, _, _, _ string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
	s.calls++
	s.request = req
	s.writesAtRun = len(s.repo.writes)
	if s.err != nil {
		return nil, s.err
	}
	return []map[string]interface{}{{"jobId": "run-1"}}, nil
}

func runScheduled(t *testing.T, job *models.ScheduledJob, runErr error) (*runRepo, *runSvc, error) {
	t.Helper()
	return runScheduledPayload(t, job, newScheduledJobPayload(job, "org1"), runErr)
}

func runScheduledPayload(t *testing.T, job *models.ScheduledJob, payload *ScheduledJobPayload, runErr error) (*runRepo, *runSvc, error) {
	t.Helper()
	repo := &runRepo{job: job, updates: map[string]interface{}{}}
	svc := &runSvc{repo: repo, err: runErr}
	w := &Worker{repo: repo, service: svc, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	task, err := NewScheduledJobTask(payload)
	require.NoError(t, err)
	return repo, svc, w.handleScheduledJobRun(context.Background(), task)
}

// Every replica registers every schedule. The task payload holds only what identifies
// the registration, so asynq.Unique dedupes the same tick across replicas, and settings
// that can change without a re-register (filter, priority) are read from the database.
func TestScheduledJobPayload_OnlyIdentifiesTheRegistration(t *testing.T) {
	job := intervalJob()
	job.Filter = map[string]interface{}{"targetType": "table"}
	job.Priority = 7
	task, err := NewScheduledJobTask(newScheduledJobPayload(job, "org1"))
	require.NoError(t, err)

	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(task.Payload(), &raw))
	assert.NotContains(t, raw, "filter")
	assert.NotContains(t, raw, "priority")
	assert.Equal(t, "0 9 * * *", raw["cronExpression"])
}

// A replica that still holds a schedule's old cron (edited on another replica) fires a
// tick the schedule no longer has; it must be skipped, not run.
func TestScheduledRun_StaleRegistrationIsSkipped(t *testing.T) {
	job := intervalJob()
	old := *job
	oldCron := "0 8 * * *"
	old.CronExpression = &oldCron
	repo, svc, err := runScheduledPayload(t, job, newScheduledJobPayload(&old, "org1"), nil)

	require.NoError(t, err)
	assert.Zero(t, svc.calls)
	assert.Empty(t, repo.writes)
}

func intervalJob() *models.ScheduledJob {
	cron := "0 9 * * *"
	userID := "user-1"
	return &models.ScheduledJob{ID: "sj1", Mode: models.ScheduledJobModeInterval, Status: models.ScheduledJobStatusActive, CronExpression: &cron, CreatedByUserID: &userID}
}

func TestScheduledRun_TransientRunErrorKeepsScheduleActive(t *testing.T) {
	repo, _, err := runScheduled(t, intervalJob(), errors.New("failed to publish job: broker down"))

	require.Error(t, err)
	assert.NotContains(t, repo.updates, "status", "a transient failure must not pause the schedule")
	assert.Equal(t, models.JobStatusFailed, repo.updates["lastExecutionStatus"])
	assert.Contains(t, repo.updates["errorMsg"], "broker down")
	assert.Contains(t, repo.updates, "lastExecutedJobId", "a failed start must not keep the previous run's job id")
	assert.Nil(t, repo.updates["lastExecutedJobId"])
}

func TestScheduledRun_PermanentRunErrorPausesSchedule(t *testing.T) {
	for _, runErr := range []error{
		backendErrors.NewInsufficientCreditsError(0),
		backendErrors.NewRichAPINotConnectedError(),
		backendErrors.NewNotFoundError("Table not found"),
	} {
		repo, _, err := runScheduled(t, intervalJob(), runErr)

		require.Error(t, err)
		assert.True(t, errors.Is(err, asynq.SkipRetry), "no point retrying %v", runErr)
		assert.Equal(t, models.ScheduledJobStatusPaused, repo.updates["status"], "%v", runErr)
	}
}

func TestScheduledRun_LongErrorIsTruncatedToColumnSize(t *testing.T) {
	long := make([]rune, 400)
	for i := range long {
		long[i] = 'é'
	}
	repo, _, _ := runScheduled(t, intervalJob(), errors.New(string(long)))

	assert.Len(t, []rune(repo.updates["errorMsg"].(string)), 255)
}

func TestScheduledRun_BeforeStartDateSkips(t *testing.T) {
	job := intervalJob()
	start := time.Now().Add(48 * time.Hour)
	job.StartDate = &start
	repo, svc, err := runScheduled(t, job, nil)

	require.NoError(t, err)
	assert.Zero(t, svc.calls, "must not run before the start date")
	assert.Empty(t, repo.updates)
}

func TestScheduledRun_AfterEndDateCompletesSchedule(t *testing.T) {
	job := intervalJob()
	end := time.Now().Add(-time.Hour)
	job.EndDate = &end
	repo, svc, err := runScheduled(t, job, nil)

	require.NoError(t, err)
	assert.Zero(t, svc.calls, "must not run after the end date")
	assert.Equal(t, models.ScheduledJobStatusCompleted, repo.updates["status"])
}

func TestScheduledRun_InsideDateRangeRuns(t *testing.T) {
	job := intervalJob()
	start, end := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	job.StartDate, job.EndDate = &start, &end
	_, svc, err := runScheduled(t, job, nil)

	require.NoError(t, err)
	assert.Equal(t, 1, svc.calls)
}

// The run is marked running (with its start time) before RunTable creates job rows, so a
// completion event can never arrive first; the write after RunTable must not touch the
// run's status, which the completion consumer may already have finished.
func TestScheduledRun_MarkedRunningBeforeStartAndNeverBackToRunning(t *testing.T) {
	repo, svc, err := runScheduled(t, intervalJob(), nil)

	require.NoError(t, err)
	require.Equal(t, 1, svc.writesAtRun, "one write before RunTable")
	assert.Equal(t, models.JobStatusRunning, repo.writes[0]["lastExecutionStatus"])
	assert.Contains(t, repo.writes[0], "lastExecutionAt")
	assert.Contains(t, repo.writes[0], "errorMsg")
	after := repo.writes[len(repo.writes)-1]
	assert.Equal(t, "run-1", after["lastExecutedJobId"])
	for _, k := range []string{"lastExecutionStatus", "lastExecutionAt", "errorMsg"} {
		assert.NotContains(t, after, k)
	}
}

func TestFirstRunFrom_FutureStartDate(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC)
	job := intervalJob()
	job.StartDate = &start

	next, err := CalculateNextExecution("0 9 * * *", "UTC", firstRunFrom(job, now))
	require.NoError(t, err)
	assert.Equal(t, start, next)

	job.StartDate = nil
	next, _ = CalculateNextExecution("0 9 * * *", "UTC", firstRunFrom(job, now))
	assert.Equal(t, time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC), next)
}

func TestPeriodicTaskOpts_NoFixedTaskIDAndNoRetry(t *testing.T) {
	var unique, maxRetry bool
	for _, o := range periodicTaskOpts() {
		assert.NotEqual(t, asynq.TaskIDOpt, o.Type(), "a fixed task id blocks every tick after one failure")
		if o.Type() == asynq.UniqueOpt {
			unique = o.Value().(time.Duration) < time.Minute
		}
		if o.Type() == asynq.MaxRetryOpt {
			maxRetry = o.Value().(int) == 0
		}
	}
	assert.True(t, unique, "replica dedupe must expire before the next tick")
	assert.True(t, maxRetry)
}

func TestCalculateNextExecution_ZonedCronKeepsLocalTimeAcrossDST(t *testing.T) {
	cron := "CRON_TZ=America/New_York 0 9 * * *"

	summer, err := CalculateNextExecution(cron, "UTC", time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 7, 1, 13, 0, 0, 0, time.UTC), summer)

	winter, err := CalculateNextExecution(cron, "UTC", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC), winter)
}

func TestScheduleRequest_AcceptsZonedCronAndMidnightWindow(t *testing.T) {
	for _, cron := range []string{
		"CRON_TZ=Asia/Kolkata */30 22-23,0-2 * * *",
		"CRON_TZ=America/New_York 0 17-23,0-1 * * *",
	} {
		req := requests.CreateScheduledJobRequest{Mode: models.ScheduledJobModeInterval, CronExpression: &cron}
		assert.NoError(t, req.Validate(), cron)
	}
}

type loadRepo struct {
	data.RepositoryManager
	jobs    []models.ScheduledJob
	updated []string
}

func (r *loadRepo) GetAllActivePeriodicJobs(context.Context) ([]models.ScheduledJob, error) {
	return r.jobs, nil
}

func (r *loadRepo) GetWorkspaceByID(_ context.Context, id string) (*models.Workspace, error) {
	return &models.Workspace{ID: id, OrgID: "org1"}, nil
}

func (r *loadRepo) UpdateScheduledJob(_ context.Context, id string, _ map[string]interface{}) error {
	r.updated = append(r.updated, id)
	return nil
}

// One unreadable schedule is skipped at startup; the ones after it still load (S11).
func TestLoadActivePeriodicJobs_SkipsBadRowAndLoadsTheRest(t *testing.T) {
	bad, good := "not a cron", "0 9 * * *"
	repo := &loadRepo{jobs: []models.ScheduledJob{
		{ID: "bad", Mode: models.ScheduledJobModeInterval, CronExpression: &bad},
		{ID: "good", Mode: models.ScheduledJobModeInterval, CronExpression: &good},
	}}
	ps := &PeriodicScheduler{
		scheduler: asynq.NewScheduler(asynq.RedisClientOpt{Addr: "127.0.0.1:0"}, nil), // Register does not touch Redis
		repo:      repo,
		logger:    clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	require.NoError(t, ps.loadActivePeriodicJobs(context.Background()))
	assert.Equal(t, []string{"good"}, repo.updated)
}

// ClaimScheduledJobRun mirrors the conditional UPDATE: it wins only when the last run started
// before this tick's slot.
func (r *runRepo) ClaimScheduledJobRun(_ context.Context, _ string, tickStart, startTime time.Time) (bool, error) {
	if r.claimErr != nil {
		return false, r.claimErr
	}
	if r.job.LastExecutionAt != nil && !r.job.LastExecutionAt.Before(tickStart) {
		return false, nil
	}
	running := models.JobStatusRunning
	r.job.LastExecutionAt, r.job.LastExecutionStatus = &startTime, &running
	return true, r.UpdateScheduledJob(context.Background(), r.job.ID, map[string]interface{}{
		"lastExecutionAt": startTime, "lastExecutionStatus": running, "errorMsg": nil,
	})
}

// I1: an old pod (TaskID) and a new pod (Unique) both enqueue the 12:00 tick during a rolling
// deploy. The second delivery must not run the table again; the 12:01 tick must.
func TestScheduledRun_SameTickDeliveredTwiceRunsOnce(t *testing.T) {
	clock := time.Date(2026, 12, 3, 12, 0, 1, 0, time.UTC)
	timeNow = func() time.Time { return clock }
	t.Cleanup(func() { timeNow = time.Now })

	job := intervalJob()
	cronEvery := "* * * * *"
	job.CronExpression = &cronEvery
	repo := &runRepo{job: job, updates: map[string]interface{}{}}
	svc := &runSvc{repo: repo}
	w := &Worker{repo: repo, service: svc, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	run := func() error {
		task, err := NewScheduledJobTask(newScheduledJobPayload(job, "org1"))
		require.NoError(t, err)
		return w.handleScheduledJobRun(context.Background(), task)
	}

	require.NoError(t, run())
	clock = clock.Add(40 * time.Second) // late duplicate of the same tick
	require.NoError(t, run())
	assert.Equal(t, 1, svc.calls, "one tick, one run, one charge")

	clock = time.Date(2026, 12, 3, 12, 1, 0, 500, time.UTC)
	require.NoError(t, run())
	assert.Equal(t, 2, svc.calls, "the next tick still runs")
}

// A failed claim is not a licence to run: the tick is skipped with an error.
func TestScheduledRun_ClaimErrorSkipsRun(t *testing.T) {
	job := intervalJob()
	repo := &runRepo{job: job, updates: map[string]interface{}{}, claimErr: errors.New("db down")}
	svc := &runSvc{repo: repo}
	w := &Worker{repo: repo, service: svc, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	task, err := NewScheduledJobTask(newScheduledJobPayload(job, "org1"))
	require.NoError(t, err)

	require.Error(t, w.handleScheduledJobRun(context.Background(), task))
	assert.Zero(t, svc.calls)
	assert.Empty(t, repo.writes)
}

func TestQA02ScheduledRunPreservesRowAndColumnScope(t *testing.T) {
	for _, tc := range []struct {
		name      string
		target    string
		columns   []string
		threshold string
		wantType  requests.JobTargetType
	}{
		{"scoped column", "column", []string{"formula"}, "100", requests.JobTargetTypeColumn},
		{"legacy column list", "table", []string{"formula"}, "100", requests.JobTargetTypeColumn},
		{"rows across the table", "table", nil, "100", requests.JobTargetTypeRow},
		{"empty match", "column", []string{"formula"}, "200", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job := intervalJob()
			job.TableInstanceID = "table-1"
			job.WorkspaceID = "workspace-1"
			job.Filter = map[string]any{
				"targetType": tc.target,
				"columnIds":  tc.columns,
				"advancedFilter": map[string]any{
					"conditions": []any{map[string]any{"columnId": "employees", "operator": "greater_than", "value": tc.threshold}},
				},
			}
			repo, svc, err := runScheduled(t, job, nil)
			require.NoError(t, err)
			if tc.wantType == "" {
				require.Zero(t, svc.calls)
				require.NotContains(t, repo.updates, "lastExecutedJobId")
				return
			}
			require.Equal(t, 1, svc.calls)
			require.Equal(t, tc.wantType, svc.request.TargetType)
			require.Equal(t, tc.columns, svc.request.ColumnIDs)
			require.Equal(t, []string{"a"}, svc.request.RowIDs)
		})
	}
}
