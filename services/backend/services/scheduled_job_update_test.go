package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// scheduleUpdateRepo returns one job and records the update map.
type scheduleUpdateRepo struct {
	nopRepo
	job                models.ScheduledJob
	updates            map[string]interface{}
	liveOnTable        *models.ScheduledJob // another active/paused schedule on the same table
	nameTaken          bool                 // another active/paused schedule has this name
	minIntervalSeconds int
}

func (r *scheduleUpdateRepo) GetActiveScheduledJobByTableID(context.Context, string) (*models.ScheduledJob, error) {
	return r.liveOnTable, nil
}

func (r *scheduleUpdateRepo) ScheduledJobExistsByNameAndWorkspace(context.Context, string, string) (bool, error) {
	return r.nameTaken, nil
}

func (r *scheduleUpdateRepo) GetScheduledJobByIDAndWorkspace(context.Context, string, string) (*models.ScheduledJob, error) {
	j := r.job
	if s, ok := r.updates["status"].(models.ScheduledJobStatus); ok {
		j.Status = s
	}
	return &j, nil
}

func (r *scheduleUpdateRepo) GetWorkspaceByID(_ context.Context, id string) (*models.Workspace, error) {
	return &models.Workspace{ID: id, OrgID: "org-1"}, nil
}

func (r *scheduleUpdateRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	return &models.WorkspaceEntitlement{MinIntervalSeconds: max(60, r.minIntervalSeconds)}, nil
}

func (r *scheduleUpdateRepo) UpdateScheduledJob(_ context.Context, _ string, updates map[string]interface{}) error {
	for k, v := range updates {
		r.updates[k] = v
	}
	return nil
}

// fakeSchedulerClient records ScheduleJob calls and can fail them.
type fakeSchedulerClient struct {
	SchedulerClient
	scheduleErr error
	scheduled   int
	cancelled   int
}

func (f *fakeSchedulerClient) ScheduleJob(context.Context, *models.ScheduledJob, string) error {
	f.scheduled++
	return f.scheduleErr
}

func (f *fakeSchedulerClient) CancelJob(context.Context, *models.ScheduledJob) error {
	f.cancelled++
	return nil
}

func updateSchedule(t *testing.T, job models.ScheduledJob, req *requests.UpdateScheduledJobRequest) (*scheduleUpdateRepo, error) {
	t.Helper()
	repo, _, err := updateScheduleWith(t, job, req, nil)
	return repo, err
}

func updateScheduleWith(t *testing.T, job models.ScheduledJob, req *requests.UpdateScheduledJobRequest, scheduleErr error) (*scheduleUpdateRepo, *fakeSchedulerClient, error) {
	t.Helper()
	repo := &scheduleUpdateRepo{job: job, updates: map[string]interface{}{}}
	sched := &fakeSchedulerClient{scheduleErr: scheduleErr}
	svc := &service{repo: repo, schedulerClient: sched, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	_, err := svc.UpdateScheduledJob(context.Background(), "ws-1", job.ID, "user-1", req)
	return repo, sched, err
}

func TestQA18UpdateScheduleEnforcesMinimumInterval(t *testing.T) {
	for _, tc := range []struct {
		cron  string
		valid bool
	}{
		{cron: "* * * * *"},
		{cron: "*/14 * * * *"},
		{cron: "*/15 * * * *", valid: true},
	} {
		t.Run(tc.cron, func(t *testing.T) {
			repo := &scheduleUpdateRepo{job: activeInterval(), updates: map[string]interface{}{}, minIntervalSeconds: 900}
			scheduler := &fakeSchedulerClient{}
			svc := &service{repo: repo, schedulerClient: scheduler, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
			_, err := svc.UpdateScheduledJob(context.Background(), "ws-1", repo.job.ID, "user-1",
				&requests.UpdateScheduledJobRequest{CronExpression: &tc.cron})
			if !tc.valid {
				require.ErrorContains(t, err, "minimum allowed interval is 15 minutes")
				require.Empty(t, repo.updates)
				require.Zero(t, scheduler.scheduled)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.cron, repo.updates["cronExpression"])
			require.Equal(t, 1, scheduler.scheduled)
		})
	}
}

func TestUpdateScheduledJob_ResumeFailureIsReportedAndVisible(t *testing.T) {
	job := activeInterval()
	job.Status = models.ScheduledJobStatusPaused
	active := models.ScheduledJobStatusActive
	repo, _, err := updateScheduleWith(t, job, &requests.UpdateScheduledJobRequest{Status: &active}, errors.New("redis down"))

	require.Error(t, err, "the caller must learn the schedule is not running")
	assert.Equal(t, models.ScheduledJobStatusFailed, repo.updates["status"])
	assert.NotEmpty(t, repo.updates["errorMsg"])
}

func TestUpdateScheduledJob_RescheduleFailureIsReported(t *testing.T) {
	cron := "0 10 * * *"
	_, _, err := updateScheduleWith(t, activeInterval(), &requests.UpdateScheduledJobRequest{CronExpression: &cron}, errors.New("redis down"))
	require.Error(t, err)
}

func TestUpdateScheduledJob_ResumingFailedScheduleSchedulesIt(t *testing.T) {
	job := activeInterval()
	job.Status = models.ScheduledJobStatusFailed
	active := models.ScheduledJobStatusActive
	_, sched, err := updateScheduleWith(t, job, &requests.UpdateScheduledJobRequest{Status: &active}, nil)

	require.NoError(t, err)
	assert.Equal(t, 1, sched.scheduled)
}

func TestUpdateScheduledJob_EditingPausedScheduleDoesNotSchedule(t *testing.T) {
	job := activeInterval()
	job.Status = models.ScheduledJobStatusPaused
	cron := "0 10 * * *"
	_, sched, err := updateScheduleWith(t, job, &requests.UpdateScheduledJobRequest{CronExpression: &cron}, nil)

	require.NoError(t, err)
	assert.Zero(t, sched.scheduled)
}

// Re-arming or resuming a finished schedule makes it live again, so it must pass the
// same one-live-schedule-per-table and unique-name checks as create.
func TestUpdateScheduledJob_ReviveConflicts(t *testing.T) {
	cron := "0 10 * * *"
	active := models.ScheduledJobStatusActive
	cases := map[string]struct {
		req       requests.UpdateScheduledJobRequest
		liveTable bool
		nameTaken bool
	}{
		"re-arm by edit, table has a live schedule": {req: requests.UpdateScheduledJobRequest{CronExpression: &cron}, liveTable: true},
		"resume, table has a live schedule":         {req: requests.UpdateScheduledJobRequest{Status: &active}, liveTable: true},
		"re-arm by edit, name taken":                {req: requests.UpdateScheduledJobRequest{CronExpression: &cron}, nameTaken: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			job := activeInterval()
			job.Status = models.ScheduledJobStatusCompleted
			repo := &scheduleUpdateRepo{job: job, updates: map[string]interface{}{}, nameTaken: tc.nameTaken}
			if tc.liveTable {
				repo.liveOnTable = &models.ScheduledJob{ID: "other"}
			}
			sched := &fakeSchedulerClient{}
			svc := &service{repo: repo, schedulerClient: sched, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
			req := tc.req
			_, err := svc.UpdateScheduledJob(context.Background(), "ws-1", job.ID, "user-1", &req)

			var de *backendErrors.DomainError
			require.ErrorAs(t, err, &de)
			assert.Equal(t, http.StatusConflict, de.StatusCode)
			assert.Empty(t, repo.updates, "nothing is saved on conflict")
			assert.Zero(t, sched.scheduled)
		})
	}
}

// The schedule's own row is not a conflict with itself.
func TestUpdateScheduledJob_ReviveWithoutConflictSucceeds(t *testing.T) {
	job := activeInterval()
	job.Status = models.ScheduledJobStatusCompleted
	active := models.ScheduledJobStatusActive
	_, sched, err := updateScheduleWith(t, job, &requests.UpdateScheduledJobRequest{Status: &active}, nil)

	require.NoError(t, err)
	assert.Equal(t, 1, sched.scheduled)
}

func activeInterval() models.ScheduledJob {
	cron := "0 9 * * *"
	return models.ScheduledJob{ID: "sj1", Mode: models.ScheduledJobModeInterval, Status: models.ScheduledJobStatusActive, CronExpression: &cron}
}

func TestUpdateScheduledJob_ClearEndDate(t *testing.T) {
	job := activeInterval()
	end := time.Now().Add(24 * time.Hour)
	job.EndDate = &end
	repo, err := updateSchedule(t, job, &requests.UpdateScheduledJobRequest{ClearEndDate: true})

	require.NoError(t, err)
	v, ok := repo.updates["endDate"]
	assert.True(t, ok, "endDate must be written")
	assert.Nil(t, v)
}

func TestUpdateScheduledJob_EditingPausedScheduleKeepsItPaused(t *testing.T) {
	job := activeInterval()
	job.Status = models.ScheduledJobStatusPaused
	cron, tz := "0 10 * * *", "Asia/Kolkata"
	repo, err := updateSchedule(t, job, &requests.UpdateScheduledJobRequest{CronExpression: &cron, UserTimezone: &tz})

	require.NoError(t, err)
	_, written := repo.updates["status"]
	assert.False(t, written, "a paused schedule must stay paused after an edit")
}

func TestUpdateScheduledJob_EditingFailedScheduleReactivatesIt(t *testing.T) {
	job := activeInterval()
	job.Status = models.ScheduledJobStatusFailed
	cron := "0 10 * * *"
	repo, err := updateSchedule(t, job, &requests.UpdateScheduledJobRequest{CronExpression: &cron})

	require.NoError(t, err)
	assert.Equal(t, models.ScheduledJobStatusActive, repo.updates["status"])
}

func TestUpdateScheduledJob_ExplicitStatusWinsOverEdit(t *testing.T) {
	job := activeInterval()
	job.Mode = models.ScheduledJobModeOnce
	at := time.Now().Add(time.Hour)
	paused := models.ScheduledJobStatusPaused
	repo, err := updateSchedule(t, job, &requests.UpdateScheduledJobRequest{ScheduledAt: &at, Status: &paused})

	require.NoError(t, err)
	assert.Equal(t, models.ScheduledJobStatusPaused, repo.updates["status"])
}

func TestUpdateScheduledJob_ClearEndDateWithEndDateRejected(t *testing.T) {
	end := time.Now().Add(24 * time.Hour)
	_, err := updateSchedule(t, activeInterval(), &requests.UpdateScheduledJobRequest{ClearEndDate: true, EndDate: &end})

	require.Error(t, err)
}

type cappedScheduleRepo struct {
	scheduleUpdateRepo
	live int
}

func (r *cappedScheduleRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	limit := 2
	return &models.WorkspaceEntitlement{MinIntervalSeconds: 60, MaxConcurrentSchedules: &limit}, nil
}

func (r *cappedScheduleRepo) GetWorkspaceActiveScheduleCount(context.Context, string) (int, error) {
	return r.live, nil
}

// Reviving a finished schedule past the plan's concurrent-schedule cap is refused.
func TestUpdateScheduledJob_ReviveEnforcesScheduleCap(t *testing.T) {
	for live, wantErr := range map[int]bool{2: true, 1: false} {
		job := activeInterval()
		job.Status = models.ScheduledJobStatusCompleted
		repo := &cappedScheduleRepo{scheduleUpdateRepo: scheduleUpdateRepo{job: job, updates: map[string]interface{}{}}, live: live}
		svc := &service{repo: repo, schedulerClient: &fakeSchedulerClient{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
		active := models.ScheduledJobStatusActive
		_, err := svc.UpdateScheduledJob(context.Background(), "ws-1", job.ID, "user-1", &requests.UpdateScheduledJobRequest{Status: &active})
		if wantErr {
			var de *backendErrors.DomainError
			require.ErrorAs(t, err, &de)
			assert.Equal(t, http.StatusForbidden, de.StatusCode)
			assert.Empty(t, repo.updates)
		} else {
			require.NoError(t, err)
		}
	}
}
