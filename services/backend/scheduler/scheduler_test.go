package scheduler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_Scheduler runs all scheduler tests in this file
// Usage: go test -v -run TestAll_Scheduler
// Or from VSCode: Click "run test" on this function
func TestAll_Scheduler(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		{"TC-001: Task Payload Creation and Parsing", TestTC001_TaskPayloadCreationAndParsing},
		{"TC-002: Filter Parsing Nil", TestTC002_FilterParsingNil},
		{"TC-003: Filter Parsing With Map", TestTC003_FilterParsingWithMap},
		{"TC-007: Advanced Filter Structure", TestTC007_AdvancedFilterStructure},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// TC-001: Test task payload creation and parsing
func TestTC001_TaskPayloadCreationAndParsing(t *testing.T) {
	payload := &ScheduledJobPayload{
		ScheduledJobID:  "job-123",
		TableInstanceID: "table-456",
		WorkspaceID:     "workspace-789",
		OrganizationID:  "org-101",
		UserID:          "user-202",
		CronExpression:  "0 9 * * *",
	}

	// Create task
	task, err := NewScheduledJobTask(payload)
	if err != nil {
		t.Errorf("Task creation should succeed: %v", err)
	}
	if task == nil {
		t.Error("Task should not be nil")
	}

	// Verify task type
	if task.Type() != TypeScheduledJobRun {
		t.Errorf("Task type should be %s, got %s", TypeScheduledJobRun, task.Type())
	}

	// Parse the payload back
	parsedPayload, err := ParseScheduledJobPayload(task)
	if err != nil {
		t.Errorf("Payload parsing should succeed: %v", err)
	}

	// Verify parsed payload matches original
	if parsedPayload.ScheduledJobID != payload.ScheduledJobID {
		t.Errorf("ScheduledJobID should be %s, got %s", payload.ScheduledJobID, parsedPayload.ScheduledJobID)
	}
	if parsedPayload.TableInstanceID != payload.TableInstanceID {
		t.Errorf("TableInstanceID should be %s, got %s", payload.TableInstanceID, parsedPayload.TableInstanceID)
	}
	if parsedPayload.WorkspaceID != payload.WorkspaceID {
		t.Errorf("WorkspaceID should be %s, got %s", payload.WorkspaceID, parsedPayload.WorkspaceID)
	}
	if parsedPayload.CronExpression != payload.CronExpression {
		t.Errorf("CronExpression should be %s, got %s", payload.CronExpression, parsedPayload.CronExpression)
	}
}

// TC-002: Test filter parsing with nil input
func TestTC002_FilterParsingNil(t *testing.T) {
	filter, err := ParseFilter(nil)
	if err != nil {
		t.Errorf("Filter parsing should succeed with nil: %v", err)
	}
	if filter == nil {
		t.Error("Filter should not be nil")
		return
	}

	// Verify defaults are set
	if filter.TargetType != "table" {
		t.Errorf("Default TargetType should be 'table', got %s", filter.TargetType)
	}
	if filter.JobType != "scheduled" {
		t.Errorf("Default JobType should be 'scheduled', got %s", filter.JobType)
	}
}

// TC-003: Test filter parsing with map
func TestTC003_FilterParsingWithMap(t *testing.T) {
	filterData := map[string]interface{}{
		"targetType": "row",
		"jobType":    "manual",
		"rowIds":     []string{"row-1", "row-2"},
	}

	filter, err := ParseFilter(filterData)
	if err != nil {
		t.Errorf("Filter parsing should succeed: %v", err)
	}

	if filter.TargetType != "row" {
		t.Errorf("TargetType should be 'row', got %s", filter.TargetType)
	}
	if filter.JobType != "manual" {
		t.Errorf("JobType should be 'manual', got %s", filter.JobType)
	}
	if len(filter.RowIDs) != 2 {
		t.Errorf("RowIDs should have 2 elements, got %d", len(filter.RowIDs))
	}
}

// TC-007: Test filter with advanced filter structure
func TestTC007_AdvancedFilterStructure(t *testing.T) {
	filterData := map[string]interface{}{
		"targetType": "table",
		"jobType":    "scheduled",
		"advancedFilter": map[string]interface{}{
			"operator": "AND",
			"conditions": []map[string]interface{}{
				{
					"columnId": "status",
					"operator": "is",
					"value":    "pending",
				},
			},
		},
	}

	filter, err := ParseFilter(filterData)
	if err != nil {
		t.Errorf("Filter parsing should succeed: %v", err)
	}
	if filter.TargetType != "table" {
		t.Errorf("TargetType should be 'table', got %s", filter.TargetType)
	}
	if filter.JobType != "scheduled" {
		t.Errorf("JobType should be 'scheduled', got %s", filter.JobType)
	}
	if filter.AdvancedFilter == nil {
		t.Error("AdvancedFilter should not be nil")
	}
}

func TestPeriodicScheduler_PeriodicTaskManagerAndGetConfigs(t *testing.T) {
	cron1 := "*/5 * * * *"
	cron2 := "0 9 * * *"
	repo := &loadRepo{
		jobs: []models.ScheduledJob{
			{ID: "job-1", TableInstanceID: "tbl-1", WorkspaceID: "ws-1", Mode: models.ScheduledJobModeInterval, CronExpression: &cron1},
		},
	}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	cfg := &entities.Config{RedisHost: "127.0.0.1", RedisPort: "6379"}

	ps, err := NewPeriodicScheduler(cfg, repo, logger)
	require.NoError(t, err)
	require.NotNil(t, ps.manager)

	configs, err := ps.GetConfigs()
	require.NoError(t, err)
	require.Len(t, configs, 1)
	assert.Equal(t, cron1, configs[0].Cronspec)
	payload, err := ParseScheduledJobPayload(configs[0].Task)
	require.NoError(t, err)
	assert.Equal(t, "job-1", payload.ScheduledJobID)

	// Simulate another replica adding job-2 and removing job-1 in DB:
	repo.jobs = []models.ScheduledJob{
		{ID: "job-2", TableInstanceID: "tbl-2", WorkspaceID: "ws-1", Mode: models.ScheduledJobModeInterval, CronExpression: &cron2},
	}
	configs, err = ps.GetConfigs()
	require.NoError(t, err)
	require.Len(t, configs, 1)
	assert.Equal(t, cron2, configs[0].Cronspec)
	payload, err = ParseScheduledJobPayload(configs[0].Task)
	require.NoError(t, err)
	assert.Equal(t, "job-2", payload.ScheduledJobID)
}

type flakyPeriodicRepo struct {
	data.RepositoryManager
	mu           sync.Mutex
	jobs         []models.ScheduledJob
	jobsErr      error
	workspaceErr error
	workspaces   map[string]*models.Workspace
}

func (r *flakyPeriodicRepo) GetAllActivePeriodicJobs(context.Context) ([]models.ScheduledJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.jobsErr != nil {
		return nil, r.jobsErr
	}
	return append([]models.ScheduledJob(nil), r.jobs...), nil
}

func (r *flakyPeriodicRepo) GetWorkspaceByID(_ context.Context, id string) (*models.Workspace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.workspaceErr != nil {
		return nil, r.workspaceErr
	}
	if r.workspaces != nil {
		ws, ok := r.workspaces[id]
		if !ok {
			return nil, fmt.Errorf("workspace not found")
		}
		return ws, nil
	}
	return &models.Workspace{ID: id, OrgID: "org-1"}, nil
}

func (r *flakyPeriodicRepo) UpdateScheduledJob(context.Context, string, map[string]interface{}) error {
	return nil
}

func TestPeriodicScheduler_GetConfigs_ReturnsCachedOrEmptyAndKeepsSchedulerRunningOnError(t *testing.T) {
	cron1 := "*/5 * * * *"
	repo := &flakyPeriodicRepo{
		jobsErr: errors.New("postgres connection refused"),
	}
	base := logrus.New()
	base.SetOutput(io.Discard)
	hook := logtest.NewLocal(base)
	logger := &clients.Logger{Logger: base}

	cfg := &entities.Config{
		RedisHost: "127.0.0.1",
		RedisPort: "0",
		Features:  edition.Defaults(edition.Hosted),
	}
	ps, err := NewPeriodicScheduler(cfg, repo, logger)
	require.NoError(t, err)
	t.Cleanup(ps.Stop)

	// Boot must succeed even when GetAllActivePeriodicJobs fails on initial GetConfigs(),
	// leaving system crons (billing:trial_expiry, billing:scheduled_deletions, billing:seat_sync) active.
	require.NoError(t, ps.Start(context.Background()))

	// Direct GetConfigs call on first boot failure returns non-nil empty slice and logs error.
	configs, err := ps.GetConfigs()
	require.NoError(t, err)
	require.NotNil(t, configs)
	assert.Empty(t, configs)

	loggedErr := false
	for _, entry := range hook.AllEntries() {
		if entry.Level == logrus.ErrorLevel && entry.Message == "Failed to fetch active periodic jobs for sync" {
			loggedErr = true
			break
		}
	}
	assert.True(t, loggedErr, "GetConfigs failure must be logged")

	// DB recovers and returns a job -> cached.
	repo.mu.Lock()
	repo.jobsErr = nil
	repo.jobs = []models.ScheduledJob{
		{ID: "job-1", TableInstanceID: "tbl-1", WorkspaceID: "ws-1", Mode: models.ScheduledJobModeInterval, CronExpression: &cron1},
	}
	repo.mu.Unlock()

	configs, err = ps.GetConfigs()
	require.NoError(t, err)
	require.Len(t, configs, 1)
	p, err := ParseScheduledJobPayload(configs[0].Task)
	require.NoError(t, err)
	assert.Equal(t, "job-1", p.ScheduledJobID)

	// DB fails on a later tick -> returns last good configs.
	repo.mu.Lock()
	repo.jobsErr = errors.New("connection reset by peer")
	repo.mu.Unlock()

	configs, err = ps.GetConfigs()
	require.NoError(t, err)
	require.Len(t, configs, 1)
	p, err = ParseScheduledJobPayload(configs[0].Task)
	require.NoError(t, err)
	assert.Equal(t, "job-1", p.ScheduledJobID)
}

func TestPeriodicScheduler_GetConfigs_WorkspaceLookupFailureUsesLastGoodConfig(t *testing.T) {
	cron1 := "0 9 * * *"
	repo := &flakyPeriodicRepo{
		jobs: []models.ScheduledJob{
			{ID: "job-1", TableInstanceID: "tbl-1", WorkspaceID: "ws-1", Mode: models.ScheduledJobModeInterval, CronExpression: &cron1},
		},
		workspaceErr: errors.New("db timeout"),
	}
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}
	cfg := &entities.Config{RedisHost: "127.0.0.1", RedisPort: "0"}
	ps, err := NewPeriodicScheduler(cfg, repo, logger)
	require.NoError(t, err)

	// First boot with workspace lookup failure returns empty slice, no error.
	configs, err := ps.GetConfigs()
	require.NoError(t, err)
	require.NotNil(t, configs)
	assert.Empty(t, configs)

	// Workspace lookup succeeds -> cached.
	repo.mu.Lock()
	repo.workspaceErr = nil
	repo.workspaces = map[string]*models.Workspace{"ws-1": {ID: "ws-1", OrgID: "org-1"}}
	repo.mu.Unlock()

	configs, err = ps.GetConfigs()
	require.NoError(t, err)
	require.Len(t, configs, 1)

	// Transient workspace lookup error on later tick preserves last good config.
	repo.mu.Lock()
	repo.workspaceErr = errors.New("transient db error")
	repo.mu.Unlock()

	configs, err = ps.GetConfigs()
	require.NoError(t, err)
	require.Len(t, configs, 1)
	p, err := ParseScheduledJobPayload(configs[0].Task)
	require.NoError(t, err)
	assert.Equal(t, "job-1", p.ScheduledJobID)

	// Workspace genuinely not found removes the stale job cleanly.
	repo.mu.Lock()
	repo.workspaceErr = nil
	repo.workspaces = map[string]*models.Workspace{}
	repo.mu.Unlock()

	configs, err = ps.GetConfigs()
	require.NoError(t, err)
	assert.Empty(t, configs)
}
