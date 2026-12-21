package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func recoveryMocks(dm *MockDataManager) {
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, mock.Anything).Return(0, nil)
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("GetTableInstance", mock.Anything, mock.Anything).Return(nil, "ws-1", nil)
}

// A job is failed only when two sweeps in a row see its heartbeat stale, so a heartbeat that was
// late once (DB blip, pod busy) does not kill a live job. Every claimed job, queued or running,
// reports its workspace so the slot it may hold is given back; a job that finished or
// heartbeated before the claim is left alone.
func TestRecoverLostJobs_FailsJobsStaleInTwoSweeps(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	recoveryMocks(dm)

	first := []entities.JobQueue{
		{ID: "lost-running", TableInstanceID: "t1", Status: entities.JobStatusRunning, Attempts: maxRecoveryAttempts},
		{ID: "lost-queued", TableInstanceID: "t2", Status: entities.JobStatusQueued, Attempts: maxRecoveryAttempts},
		{ID: "late-heartbeat", TableInstanceID: "t3", Status: entities.JobStatusRunning, Attempts: maxRecoveryAttempts},
		{ID: "finished-meanwhile", TableInstanceID: "t4", Status: entities.JobStatusRunning, Attempts: maxRecoveryAttempts},
	}
	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(first, nil).Once()

	assert.Empty(t, we.RecoverLostJobs(context.Background()))
	dm.mock.AssertNotCalled(t, "FailLostJob", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)

	// Second sweep: late-heartbeat beat again and is no longer listed.
	second := []entities.JobQueue{first[0], first[1], first[3]}
	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(second, nil).Once()
	dm.mock.On("FailLostJob", mock.Anything, "lost-running", "t1", lostJobError, mock.Anything).Return(true, nil)
	dm.mock.On("FailLostJob", mock.Anything, "lost-queued", "t2", lostJobError, mock.Anything).Return(true, nil)
	dm.mock.On("FailLostJob", mock.Anything, "finished-meanwhile", "t4", lostJobError, mock.Anything).Return(false, nil)

	lost := we.RecoverLostJobs(context.Background())

	assert.ElementsMatch(t, []entities.LostJob{{ID: "lost-running", WorkspaceID: "ws-1"}, {ID: "lost-queued", WorkspaceID: "ws-1"}}, lost)
	dm.mock.AssertCalled(t, "UpdateTableInstanceStatus", mock.Anything, "t1", entities.TableInstanceStatusError)
	dm.mock.AssertCalled(t, "UpdateTableInstanceStatus", mock.Anything, "t2", entities.TableInstanceStatusError)
	dm.mock.AssertNotCalled(t, "FailLostJob", mock.Anything, "late-heartbeat", mock.Anything, mock.Anything, mock.Anything)
	dm.mock.AssertNotCalled(t, "UpdateTableInstanceStatus", mock.Anything, "t4", mock.Anything)
}

// The sweep pages through every stale job, not only the first page.
func TestRecoverLostJobs_PagesThroughAllStaleJobs(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	recoveryMocks(dm)

	page := make([]entities.JobQueue, lostJobPage)
	for i := range page {
		page[i] = entities.JobQueue{ID: fmt.Sprintf("job-%03d", i), TableInstanceID: "t", Status: entities.JobStatusRunning, Attempts: maxRecoveryAttempts}
	}
	last := page[lostJobPage-1].ID
	tail := []entities.JobQueue{{ID: "job-zzz", TableInstanceID: "t", Status: entities.JobStatusRunning, Attempts: maxRecoveryAttempts}}
	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(page, nil)
	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, last, lostJobPage).Return(tail, nil)
	dm.mock.On("FailLostJob", mock.Anything, mock.Anything, "t", lostJobError, mock.Anything).Return(true, nil)

	we.RecoverLostJobs(context.Background())
	lost := we.RecoverLostJobs(context.Background())

	assert.Len(t, lost, lostJobPage+1)
	dm.mock.AssertCalled(t, "FailLostJob", mock.Anything, "job-zzz", "t", lostJobError, mock.Anything)
}

func TestRecoverLostJobs_RedrivesUpToMaxAttemptsThenFails(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	recoveryMocks(dm)

	// Override Redis Get for redrive-0 to return a full cached EventPayload (even with nil CreatedByUserID).
	cachedPayload := entities.EventPayload{
		EventType:              "workflow",
		TableInstanceID:        "t1",
		JobId:                  "redrive-0",
		UserID:                 "agent-user-1",
		OrganizationID:         "org-1",
		WorkspaceID:            "ws-1",
		PlanTier:               "enterprise_plan",
		MaxConcurrentJobs:      15,
		OnlyEmpty:              true,
		AgentRestricted:        true,
		AgentApprovedColumnIDs: []string{"col-a"},
		AgentGrantID:           "grant-1",
		RowIDs:                 []string{"row-1"},
	}
	cachedJSON, err := json.Marshal(cachedPayload)
	require.NoError(t, err)
	cachedJSON1, err := json.Marshal(entities.EventPayload{
		EventType:       "workflow",
		TableInstanceID: "t2",
		JobId:           "redrive-1",
		UserID:          "user-2",
		OrganizationID:  "org-1",
		WorkspaceID:     "ws-1",
		RowIDs:          []string{"row-2"},
	})
	require.NoError(t, err)

	cachedJSONClaimed, err := json.Marshal(entities.EventPayload{
		EventType:       "workflow",
		TableInstanceID: "t4",
		JobId:           "claimed-elsewhere",
		UserID:          "user-2",
		OrganizationID:  "org-1",
		WorkspaceID:     "ws-1",
		RowIDs:          []string{"row-4"},
	})
	require.NoError(t, err)

	r := &MockRedisClient{}
	r.mock.On("XAdd", mock.Anything, mock.Anything, mock.Anything).Return("1-0", nil).Maybe()
	r.mock.On("Get", mock.Anything, jobPayloadKey("redrive-0"), mock.Anything).Run(func(args mock.Arguments) {
		dest := args.Get(2).(*string)
		*dest = string(cachedJSON)
	}).Return(nil)
	r.mock.On("Get", mock.Anything, jobPayloadKey("redrive-1"), mock.Anything).Run(func(args mock.Arguments) {
		dest := args.Get(2).(*string)
		*dest = string(cachedJSON1)
	}).Return(nil)
	r.mock.On("Get", mock.Anything, jobPayloadKey("claimed-elsewhere"), mock.Anything).Run(func(args mock.Arguments) {
		dest := args.Get(2).(*string)
		*dest = string(cachedJSONClaimed)
	}).Return(nil)
	r.mock.On("Get", mock.Anything, mock.Anything, mock.Anything).Return(errors.New("not found")).Maybe()
	we.redisClient = r

	var published [][]byte
	we.redrivePublish = func(_ context.Context, body []byte) error {
		published = append(published, body)
		return nil
	}

	userID := "user-2"
	first := []entities.JobQueue{
		{ID: "redrive-0", TableInstanceID: "t1", OrganizationID: "org-1", Status: entities.JobStatusRunning, Attempts: 0, TargetRows: []string{"row-1"}},
		{ID: "redrive-1", TableInstanceID: "t2", OrganizationID: "org-1", Status: entities.JobStatusRunning, Attempts: 1, CreatedByUserID: &userID, TargetRows: []string{"row-2"}},
		{ID: "exhausted-2", TableInstanceID: "t3", OrganizationID: "org-1", Status: entities.JobStatusRunning, Attempts: 2, CreatedByUserID: &userID},
		{ID: "claimed-elsewhere", TableInstanceID: "t4", OrganizationID: "org-1", Status: entities.JobStatusRunning, Attempts: 0, CreatedByUserID: &userID},
	}
	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(first, nil).Once()
	assert.Empty(t, we.RecoverLostJobs(context.Background()))

	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(first, nil).Once()
	dm.mock.On("RedriveLostJob", mock.Anything, "redrive-0", "t1", mock.Anything, maxRecoveryAttempts).Return(true, nil)
	dm.mock.On("RedriveLostJob", mock.Anything, "redrive-1", "t2", mock.Anything, maxRecoveryAttempts).Return(true, nil)
	dm.mock.On("RedriveLostJob", mock.Anything, "claimed-elsewhere", "t4", mock.Anything, maxRecoveryAttempts).Return(false, nil)
	dm.mock.On("FailLostJob", mock.Anything, "exhausted-2", "t3", lostJobError, mock.Anything).Return(true, nil)

	lost := we.RecoverLostJobs(context.Background())

	assert.ElementsMatch(t, []entities.LostJob{
		{ID: "redrive-0", WorkspaceID: "ws-1"},
		{ID: "redrive-1", WorkspaceID: "ws-1"},
		{ID: "exhausted-2", WorkspaceID: "ws-1"},
	}, lost)
	require.Len(t, published, 2, "only claimed re-driven jobs should be published")

	for _, body := range published {
		var p entities.EventPayload
		require.NoError(t, json.Unmarshal(body, &p))
		v := (&entities.WorkflowMessage{EventPayload: &p}).Validate()
		assert.True(t, v.IsValid, "re-driven payload %s must pass Validate(): %s", p.JobId, v.String())
		if p.JobId == "redrive-0" {
			assert.Equal(t, "agent-user-1", p.UserID)
			assert.True(t, p.AgentRestricted)
			assert.Equal(t, []string{"col-a"}, p.AgentApprovedColumnIDs)
			assert.Equal(t, "grant-1", p.AgentGrantID)
			assert.Equal(t, "enterprise_plan", p.PlanTier)
			assert.Equal(t, 15, p.MaxConcurrentJobs)
			assert.True(t, p.OnlyEmpty)
		}
	}

	dm.mock.AssertNotCalled(t, "FailLostJob", mock.Anything, "redrive-0", mock.Anything, mock.Anything, mock.Anything)
	dm.mock.AssertNotCalled(t, "FailLostJob", mock.Anything, "redrive-1", mock.Anything, mock.Anything, mock.Anything)
	dm.mock.AssertNotCalled(t, "RedriveLostJob", mock.Anything, "exhausted-2", mock.Anything, mock.Anything, mock.Anything)
	dm.mock.AssertCalled(t, "UpdateTableInstanceStatus", mock.Anything, "t3", entities.TableInstanceStatusError)
}

func TestRecoverLostJobs_RedisMissFailsClosed(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	recoveryMocks(dm)

	published := 0
	we.redrivePublish = func(_ context.Context, _ []byte) error {
		published++
		return nil
	}

	first := []entities.JobQueue{
		{ID: "missing-payload", TableInstanceID: "t1", OrganizationID: "org-1", Status: entities.JobStatusRunning, Attempts: 0},
	}
	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(first, nil).Once()
	assert.Empty(t, we.RecoverLostJobs(context.Background()))

	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(first, nil).Once()
	dm.mock.On("FailLostJob", mock.Anything, "missing-payload", "t1", lostJobError, mock.Anything).Return(true, nil)

	lost := we.RecoverLostJobs(context.Background())
	assert.Equal(t, []entities.LostJob{{ID: "missing-payload", WorkspaceID: "ws-1"}}, lost)
	assert.Equal(t, 0, published, "must not publish when cached EventPayload is missing")
	dm.mock.AssertNotCalled(t, "RedriveLostJob", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	dm.mock.AssertCalled(t, "FailLostJob", mock.Anything, "missing-payload", "t1", lostJobError, mock.Anything)
}

func TestRecoverLostJobs_PublishFailureMarksJobFailed(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)
	recoveryMocks(dm)

	cachedJSON, err := json.Marshal(entities.EventPayload{
		EventType:       "workflow",
		TableInstanceID: "t1",
		JobId:           "redrive-fail",
		UserID:          "user-1",
		OrganizationID:  "org-1",
		WorkspaceID:     "ws-1",
		RowIDs:          []string{"row-1"},
	})
	require.NoError(t, err)
	r := &MockRedisClient{}
	r.mock.On("XAdd", mock.Anything, mock.Anything, mock.Anything).Return("1-0", nil).Maybe()
	r.mock.On("Get", mock.Anything, jobPayloadKey("redrive-fail"), mock.Anything).Run(func(args mock.Arguments) {
		dest := args.Get(2).(*string)
		*dest = string(cachedJSON)
	}).Return(nil)
	we.redisClient = r

	we.redrivePublish = func(_ context.Context, _ []byte) error {
		return errors.New("rabbitmq down")
	}

	userID := "user-1"
	first := []entities.JobQueue{
		{ID: "redrive-fail", TableInstanceID: "t1", OrganizationID: "org-1", Status: entities.JobStatusRunning, Attempts: 0, CreatedByUserID: &userID, TargetRows: []string{"row-1"}},
	}
	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(first, nil).Once()
	assert.Empty(t, we.RecoverLostJobs(context.Background()))

	dm.mock.On("ListStaleJobs", mock.Anything, mock.Anything, "", lostJobPage).Return(first, nil).Once()
	dm.mock.On("RedriveLostJob", mock.Anything, "redrive-fail", "t1", mock.Anything, maxRecoveryAttempts).Return(true, nil)
	dm.mock.On("FailLostJob", mock.Anything, "redrive-fail", "t1", lostJobError, mock.Anything).Return(true, nil)

	lost := we.RecoverLostJobs(context.Background())
	assert.Len(t, lost, 1)
	dm.mock.AssertCalled(t, "FailLostJob", mock.Anything, "redrive-fail", "t1", lostJobError, mock.Anything)
	dm.mock.AssertCalled(t, "UpdateTableInstanceStatus", mock.Anything, "t1", entities.TableInstanceStatusError)
}

func TestCellAlreadyCompletedForJob_SkipsTerminalCellsOfSameJobOnly(t *testing.T) {
	col := &entities.TableColumn{ID: "col-1"}
	cells := map[string]*entities.CellData{
		"col-1": {ColumnID: "col-1", JobID: "job-1", ProcessingStatus: entities.CellStatusCompleted},
	}
	assert.True(t, cellAlreadyCompletedForJob("job-1", col, cells))
	assert.False(t, cellAlreadyCompletedForJob("job-other", col, cells))

	for _, status := range []string{
		entities.CellStatusFailed,
		entities.CellStatusSkipped,
		entities.CellStatusConditionNotMet,
		entities.CellStatusNotFound,
		entities.CellStatusValidationFailed,
	} {
		cells["col-1"].ProcessingStatus = status
		assert.True(t, cellAlreadyCompletedForJob("job-1", col, cells), "status %s should be skipped", status)
	}

	cells["col-1"].ProcessingStatus = "queued"
	assert.False(t, cellAlreadyCompletedForJob("job-1", col, cells))

	// Waterfall provider checks its own column ID, not ParentColumnID (which is queued on re-drive).
	parentID := "wf-parent"
	groupID := "wf-group"
	provider := &entities.TableColumn{ID: "wf-prov-1", ParentColumnID: &parentID, WaterfallGroupID: &groupID}
	wfCells := map[string]*entities.CellData{
		"wf-parent": {ColumnID: "wf-parent", JobID: "job-1", ProcessingStatus: "queued"},
		"wf-prov-1": {ColumnID: "wf-prov-1", JobID: "job-1", ProcessingStatus: entities.CellStatusCompleted},
	}
	assert.True(t, cellAlreadyCompletedForJob("job-1", provider, wfCells))
}

type stubWaterfallEngine struct {
	executed bool
}

func (s *stubWaterfallEngine) Execute(_ context.Context, _ *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	s.executed = true
	return &utils.ExecutionResult{Value: "from-prov2", Status: "completed"}, nil
}

func (s *stubWaterfallEngine) GetType() string                 { return "processor" }
func (s *stubWaterfallEngine) Validate(_ *entities.Node) error { return nil }

var _ engines.ColumnEngine = (*stubWaterfallEngine)(nil)

func TestExecuteRow_RedriveWaterfallHydration_RespectsCompletionThreshold(t *testing.T) {
	parentID := "wf-parent"
	groupID := "wf-group"
	prov1ID := "wf-prov-1"
	prov2ID := "wf-prov-2"
	action1ID := "act-1"
	action2ID := "act-2"
	jobID := "job-wf-redrive"
	tableID := "tbl-wf"
	rowID := "row-wf-1"

	derivedCfg := `{"formula":"{{wf-prov-1}} || {{wf-prov-2}}"}`
	provCfg := `{"waterfall_template_id":"tmpl-1"}`
	threshold := 50
	tmpl := &entities.WaterfallTemplate{
		ID:                      "tmpl-1",
		CompletionThreshold:     &threshold,
		ActionOutputFields:      `{"act-1":["email","phone"]}`,
		AggregatedOutputMapping: `{"email":{},"phone":{}}`,
	}
	outSchema := `[{"name":"email","outputPath":"email"},{"name":"phone","outputPath":"phone"}]`

	buildJobCache := func() *entities.JobCache {
		parentCol := &entities.TableColumn{ID: parentID, ColumnName: "Email", ColumnType: "derived", WaterfallGroupID: &groupID, DerivedConfig: &derivedCfg}
		prov1Col := &entities.TableColumn{ID: prov1ID, ColumnName: "Prov1", ColumnType: "processor", ParentColumnID: &parentID, WaterfallGroupID: &groupID, ActionID: &action1ID, ColumnConfig: &provCfg}
		prov2Col := &entities.TableColumn{ID: prov2ID, ColumnName: "Prov2", ColumnType: "processor", ParentColumnID: &parentID, WaterfallGroupID: &groupID, ActionID: &action2ID, ColumnConfig: &provCfg}
		return &entities.JobCache{
			Columns: map[string]*entities.TableColumn{
				parentID: parentCol,
				prov1ID:  prov1Col,
				prov2ID:  prov2Col,
			},
			ColumnSequence: []string{parentID, prov1ID, prov2ID},
		}
	}

	setupBaseMocks := func(dm *MockDataManager, we *WorkflowExecutor, eng *stubWaterfallEngine) {
		we.engineFactory = &EngineFactory{processorEngine: eng}
		we.metricsClient.TotalProcessorColumns = prometheus.NewCounter(prometheus.CounterOpts{Name: "t_proc_total"})
		we.metricsClient.CompletedProcessorColumns = prometheus.NewCounter(prometheus.CounterOpts{Name: "t_proc_completed"})
		we.metricsClient.FailedProcessorColumns = prometheus.NewCounter(prometheus.CounterOpts{Name: "t_proc_failed"})
		we.metricsClient.ProcessorColumnDuration = prometheus.NewHistogram(prometheus.HistogramOpts{Name: "t_proc_duration"})
		we.metricsClient.ColumnExecutionTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "t_col_total"}, []string{"type", "status"})
		we.metricsClient.ColumnExecutionDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "t_col_duration"}, []string{"type"})
		dm.mock.On("GetWaterfallTemplateFromDB", mock.Anything, "tmpl-1").Return(tmpl, nil)
		dm.mock.On("GetActionRegistryFromDB", mock.Anything, action1ID).Return(&entities.ActionRegistry{ID: action1ID, ActionKey: "k1", OutputParameterSchema: outSchema}, nil)
		dm.mock.On("GetActionRegistryFromDB", mock.Anything, action2ID).Return(&entities.ActionRegistry{ID: action2ID, ActionKey: "k2", OutputParameterSchema: outSchema}, nil)
		dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(1, nil)
	}

	t.Run("provider 1 below threshold lets provider 2 execute", func(t *testing.T) {
		dm := new(MockDataManager)
		we := newLifecycleTestExecutor(t, dm)
		eng := &stubWaterfallEngine{}
		setupBaseMocks(dm, we, eng)

		val1 := "partial"
		respBelow := `{"email":"","phone":""}`
		rowCells := map[string]*entities.CellData{
			parentID: {ColumnID: parentID, RowID: rowID, JobID: jobID, ProcessingStatus: "queued"},
			prov1ID:  {ColumnID: prov1ID, RowID: rowID, JobID: jobID, ProcessingStatus: entities.CellStatusCompleted, Value: val1, ValueText: &val1, RowResponse: &respBelow},
		}
		msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: jobID, TableInstanceID: tableID, UserID: "u1"}}

		err := we.executeRow(context.Background(), msg, buildJobCache(), rowID, 0, rowCells)
		require.NoError(t, err)
		assert.True(t, eng.executed, "provider 2 must execute when provider 1 failed threshold")
	})

	t.Run("provider 1 meets threshold skips provider 2 and completes parent", func(t *testing.T) {
		dm := new(MockDataManager)
		we := newLifecycleTestExecutor(t, dm)
		eng := &stubWaterfallEngine{}
		setupBaseMocks(dm, we, eng)

		val1 := "a@b.com"
		respAbove := `{"email":"a@b.com","phone":"123"}`
		rowCells := map[string]*entities.CellData{
			parentID: {ColumnID: parentID, RowID: rowID, JobID: jobID, ProcessingStatus: "queued"},
			prov1ID:  {ColumnID: prov1ID, RowID: rowID, JobID: jobID, ProcessingStatus: entities.CellStatusCompleted, Value: val1, ValueText: &val1, RowResponse: &respAbove},
		}
		msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{JobId: jobID, TableInstanceID: tableID, UserID: "u1"}}

		err := we.executeRow(context.Background(), msg, buildJobCache(), rowID, 0, rowCells)
		require.NoError(t, err)
		assert.False(t, eng.executed, "provider 2 engine must not execute when provider 1 met threshold")

		var prov2Skipped, parentCompleted bool
		for _, call := range dm.mock.Calls {
			if call.Method == "SaveCellResultVersioned" {
				if cell, ok := call.Arguments.Get(1).(entities.CellData); ok {
					if cell.ColumnID == prov2ID && cell.ProcessingStatus == entities.CellStatusSkipped {
						prov2Skipped = true
					}
					if cell.ColumnID == parentID && cell.ProcessingStatus == entities.CellStatusCompleted {
						parentCompleted = true
					}
				}
			}
		}
		assert.True(t, prov2Skipped, "provider 2 must be skipped when preloaded provider 1 RowResponse meets threshold")
		assert.True(t, parentCompleted, "parent column must complete using preloaded provider 1 result")
	})
}
