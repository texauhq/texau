package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/datasource"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/output"
	procengine "github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor"
	wfredis "github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func newCancellationTestExecutor(t *testing.T, dm *MockDataManager) *WorkflowExecutor {
	t.Helper()
	we := newLifecycleTestExecutor(t, dm)
	we.metricsClient = &clients.MetricsClient{
		TotalJobs:                 prometheus.NewCounter(prometheus.CounterOpts{Name: "ct_total_jobs"}),
		CompletedJobs:             prometheus.NewCounter(prometheus.CounterOpts{Name: "ct_completed_jobs"}),
		FailedJobs:                prometheus.NewCounter(prometheus.CounterOpts{Name: "ct_failed_jobs"}),
		JobDuration:               prometheus.NewHistogram(prometheus.HistogramOpts{Name: "ct_job_duration"}),
		JobsInProgress:            prometheus.NewGauge(prometheus.GaugeOpts{Name: "ct_jobs_in_progress"}),
		TotalProcessorColumns:     prometheus.NewCounter(prometheus.CounterOpts{Name: "ct_total_proc_cols"}),
		CompletedProcessorColumns: prometheus.NewCounter(prometheus.CounterOpts{Name: "ct_completed_proc_cols"}),
		FailedProcessorColumns:    prometheus.NewCounter(prometheus.CounterOpts{Name: "ct_failed_proc_cols"}),
		ProcessorColumnDuration:   prometheus.NewHistogram(prometheus.HistogramOpts{Name: "ct_proc_col_duration"}),
		TotalRowsProcessed:        prometheus.NewCounter(prometheus.CounterOpts{Name: "ct_total_rows"}),
		RowProcessingDuration:     prometheus.NewHistogram(prometheus.HistogramOpts{Name: "ct_row_duration"}),
		ColumnExecutionTotal:      prometheus.NewCounterVec(prometheus.CounterOpts{Name: "ct_col_exec_total"}, []string{"type", "status"}),
		ColumnExecutionDuration:   prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "ct_col_exec_duration"}, []string{"type"}),
		ColumnExecutionErrors:     prometheus.NewCounterVec(prometheus.CounterOpts{Name: "ct_col_exec_errors"}, []string{"type", "error_type"}),
	}
	return we
}

func TestExecuteWorkflow_CancelsInFlightSleepImmediately(t *testing.T) {
	dm := new(MockDataManager)
	we := newCancellationTestExecutor(t, dm)
	cacheMgr := wfredis.NewCacheManager(we.redisClient, dm, we.logger)
	we.engineFactory = &EngineFactory{
		datasourceEngine: datasource.NewEngine(dm, cacheMgr, we.redisClient, nil, we.logger, nil),
		logger:           we.logger,
	}

	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload
	colID := *p.ColumnID
	actionID := "ds-retry-action"
	pkgID := "ds-pkg"

	dsCfgBytes, err := json.Marshal(entities.ColumnConfig{
		ActionID:      actionID,
		OutputMapping: map[string]string{"email": "$.results[*].email"},
	})
	require.NoError(t, err)
	dsCfgStr := string(dsCfgBytes)

	actionCfgBytes, err := json.Marshal(map[string]any{
		"url":    "http://127.0.0.1:1/items",
		"method": "GET",
		"retryConfig": map[string]any{
			"maxRetries": 1,
			"retryDelay": 5000,
		},
	})
	require.NoError(t, err)
	actionCfgStr := string(actionCfgBytes)
	authCfgStr := `{}`

	col := &entities.TableColumn{
		ID:               colID,
		TableInstanceID:  p.TableInstanceID,
		ColumnType:       "datasource",
		ActionID:         &actionID,
		DatasourceConfig: &dsCfgStr,
	}

	enteredExec := make(chan struct{})
	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID, mock.Anything).Return(map[string]any{
		"workspaceId": "ws-1",
	}, nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return([]*entities.TableColumn{col}, nil)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID:           actionID,
		PackageID:    pkgID,
		ActionConfig: &actionCfgStr,
		IsActive:     true,
	}, nil)
	dm.mock.On("GetActionPackageFromDB", mock.Anything, pkgID).Return(&entities.ActionPackage{
		ID:         pkgID,
		AuthConfig: authCfgStr,
		IsActive:   true,
	}, nil).Run(func(_ mock.Arguments) {
		select {
		case <-enteredExec:
		default:
			close(enteredExec)
		}
	})
	dm.mock.On("GetEmptyRowIDs", mock.Anything, p.TableInstanceID).Return([]string{}, nil)
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- we.ExecuteWorkflow(ctx, msg)
	}()

	select {
	case <-enteredExec:
	case err := <-done:
		t.Fatalf("ExecuteWorkflow returned before entering retry sleep: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for execution to start")
	}

	cancelStart := time.Now()
	cancel()

	select {
	case <-done:
		elapsed := time.Since(cancelStart)
		assert.Less(t, elapsed, 500*time.Millisecond, "cancellation should abort retry backoff immediately")
	case <-time.After(1 * time.Second):
		t.Fatalf("ExecuteWorkflow did not abort retry backoff within 1s after cancellation")
	}

	dm.mock.AssertCalled(t, "UpdateJobQueue", mock.Anything, mock.MatchedBy(func(j entities.JobQueue) bool {
		return j.Status == entities.JobStatusCancelled
	}))
}

func TestExecuteWorkflow_CancelsInFlightProcessorRetry_ViaCancelJob(t *testing.T) {
	dm := new(MockDataManager)
	we := newCancellationTestExecutor(t, dm)
	cacheMgr := wfredis.NewCacheManager(we.redisClient, dm, we.logger)
	we.engineFactory = &EngineFactory{
		processorEngine: procengine.NewEngine(dm, cacheMgr, we.redisClient, nil, we.logger, we.config, nil, nil, nil, nil),
		logger:          we.logger,
	}

	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload
	colID := *p.ColumnID
	actionID := "proc-retry-action"
	pkgID := "proc-pkg"

	procCfgBytes, err := json.Marshal(entities.ColumnConfig{
		ActionID: actionID,
	})
	require.NoError(t, err)
	procCfgStr := string(procCfgBytes)

	actionCfgBytes, err := json.Marshal(map[string]any{
		"url":    "http://127.0.0.1:1/proc",
		"method": "GET",
		"retryConfig": map[string]any{
			"maxRetries": 1,
			"retryDelay": 5000,
		},
	})
	require.NoError(t, err)
	actionCfgStr := string(actionCfgBytes)
	authCfgStr := `{}`

	col := &entities.TableColumn{
		ID:              colID,
		TableInstanceID: p.TableInstanceID,
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &procCfgStr,
	}

	enteredExec := make(chan struct{})
	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return([]*entities.TableColumn{col}, nil)
	dm.mock.On("GetCellsByRowsAndColumns", mock.Anything, p.RowIDs, mock.Anything, mock.Anything).Return([]*entities.CellData{}, nil)
	dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil).Maybe()
	var saveMu sync.Mutex
	type recordedCellSave struct {
		status string
		ctxErr error
	}
	var saved []recordedCellSave
	dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		c := args.Get(0).(context.Context)
		cell := args.Get(1).(entities.CellData)
		if cell.ColumnID == colID {
			saveMu.Lock()
			saved = append(saved, recordedCellSave{status: cell.ProcessingStatus, ctxErr: c.Err()})
			saveMu.Unlock()
		}
	}).Return(1, nil)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID:           actionID,
		PackageID:    pkgID,
		ActionConfig: &actionCfgStr,
		IsActive:     true,
	}, nil)
	dm.mock.On("GetActionPackageFromDB", mock.Anything, pkgID).Return(&entities.ActionPackage{
		ID:         pkgID,
		AuthConfig: authCfgStr,
		IsActive:   true,
	}, nil).Run(func(_ mock.Arguments) {
		select {
		case <-enteredExec:
		default:
			close(enteredExec)
		}
	})
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	done := make(chan error, 1)
	go func() {
		done <- we.ExecuteWorkflow(context.Background(), msg)
	}()

	select {
	case <-enteredExec:
	case err := <-done:
		t.Fatalf("ExecuteWorkflow returned before entering processor retry sleep: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for processor execution to start")
	}

	cancelStart := time.Now()
	we.cancelJob(p.JobId)

	select {
	case err := <-done:
		require.NoError(t, err)
		elapsed := time.Since(cancelStart)
		assert.Less(t, elapsed, 500*time.Millisecond, "cancelJob should abort processor retry backoff immediately")
	case <-time.After(1 * time.Second):
		t.Fatalf("ExecuteWorkflow did not abort processor retry backoff within 1s after cancelJob")
	}

	dm.mock.AssertCalled(t, "UpdateJobQueue", mock.Anything, mock.MatchedBy(func(j entities.JobQueue) bool {
		return j.Status == entities.JobStatusCancelled
	}))

	saveMu.Lock()
	defer saveMu.Unlock()
	require.GreaterOrEqual(t, len(saved), 2, "in-flight cell must be saved to processing and then a terminal state")
	assert.Equal(t, entities.CellStatusProcessing, saved[0].status)
	last := saved[len(saved)-1]
	assert.Equal(t, entities.CellStatusFailed, last.status, "in-flight cell must not stay in processing after cancel")
	assert.NoError(t, last.ctxErr, "terminal cell save must use a non-cancelled context")
}

func TestExecuteWorkflow_CancelsInFlightOutputRetry_ViaCancelJob(t *testing.T) {
	dm := new(MockDataManager)
	we := newCancellationTestExecutor(t, dm)
	cacheMgr := wfredis.NewCacheManager(we.redisClient, dm, we.logger)
	we.engineFactory = &EngineFactory{
		outputEngine: output.NewEngine(dm, cacheMgr, we.redisClient, nil, we.logger, we.config, nil),
		logger:       we.logger,
	}

	msg := createTestWorkflowMessage(true)
	p := msg.EventPayload
	colID := *p.ColumnID
	actionID := "out-retry-action"
	pkgID := "out-pkg"

	outCfgBytes, err := json.Marshal(entities.ColumnConfig{
		ActionID: actionID,
	})
	require.NoError(t, err)
	outCfgStr := string(outCfgBytes)

	actionCfgBytes, err := json.Marshal(map[string]any{
		"url":    "http://127.0.0.1:1/out",
		"method": "POST",
		"retryConfig": map[string]any{
			"maxRetries": 1,
			"retryDelay": 5000,
		},
	})
	require.NoError(t, err)
	actionCfgStr := string(actionCfgBytes)
	authCfgStr := `{}`

	col := &entities.TableColumn{
		ID:              colID,
		TableInstanceID: p.TableInstanceID,
		ColumnType:      "out",
		ActionID:        &actionID,
		OutConfig:       &outCfgStr,
	}

	enteredExec := make(chan struct{})
	dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil)
	dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
	dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
	dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return([]*entities.TableColumn{col}, nil)
	dm.mock.On("GetCellsByRowsAndColumns", mock.Anything, p.RowIDs, mock.Anything, mock.Anything).Return([]*entities.CellData{}, nil)
	dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil).Maybe()
	var saveMu sync.Mutex
	type recordedCellSave struct {
		status string
		ctxErr error
	}
	var saved []recordedCellSave
	dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		c := args.Get(0).(context.Context)
		cell := args.Get(1).(entities.CellData)
		if cell.ColumnID == colID {
			saveMu.Lock()
			saved = append(saved, recordedCellSave{status: cell.ProcessingStatus, ctxErr: c.Err()})
			saveMu.Unlock()
		}
	}).Return(1, nil)
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID:           actionID,
		PackageID:    pkgID,
		ActionConfig: &actionCfgStr,
		IsActive:     true,
	}, nil)
	dm.mock.On("GetActionPackageFromDB", mock.Anything, pkgID).Return(&entities.ActionPackage{
		ID:         pkgID,
		AuthConfig: authCfgStr,
		IsActive:   true,
	}, nil).Run(func(_ mock.Arguments) {
		select {
		case <-enteredExec:
		default:
			close(enteredExec)
		}
	})
	dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
	dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)
	dm.mock.On("GetTotalCreditsUsedByJobID", mock.Anything, p.JobId).Return(0, nil)

	done := make(chan error, 1)
	go func() {
		done <- we.ExecuteWorkflow(context.Background(), msg)
	}()

	select {
	case <-enteredExec:
	case err := <-done:
		t.Fatalf("ExecuteWorkflow returned before entering output retry sleep: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for output execution to start")
	}

	cancelStart := time.Now()
	we.cancelJob(p.JobId)

	select {
	case err := <-done:
		require.NoError(t, err)
		elapsed := time.Since(cancelStart)
		assert.Less(t, elapsed, 500*time.Millisecond, "cancelJob should abort output retry backoff immediately")
	case <-time.After(1 * time.Second):
		t.Fatalf("ExecuteWorkflow did not abort output retry backoff within 1s after cancelJob")
	}

	dm.mock.AssertCalled(t, "UpdateJobQueue", mock.Anything, mock.MatchedBy(func(j entities.JobQueue) bool {
		return j.Status == entities.JobStatusCancelled
	}))

	saveMu.Lock()
	defer saveMu.Unlock()
	require.GreaterOrEqual(t, len(saved), 2, "in-flight cell must be saved to processing and then a terminal state")
	assert.Equal(t, entities.CellStatusProcessing, saved[0].status)
	last := saved[len(saved)-1]
	assert.Equal(t, entities.CellStatusFailed, last.status, "in-flight cell must not stay in processing after cancel")
	assert.NoError(t, last.ctxErr, "terminal cell save must use a non-cancelled context")
}

func TestRegisterJobCancel_AbortsInFlightJobAndHandlesPreCancel(t *testing.T) {
	dm := new(MockDataManager)
	we := newLifecycleTestExecutor(t, dm)

	// Case 1: cancel arrives before registerJobCancel — cancel func is invoked immediately.
	preCtx, preCancel := context.WithCancel(context.Background())
	we.cancelJob("pre-cancelled-job")
	we.registerJobCancel("pre-cancelled-job", preCancel)
	assert.ErrorIs(t, preCtx.Err(), context.Canceled)

	// Case 2: registerJobCancel before cancelJob — cancelJob aborts the job context.
	inFlightCtx, inFlightCancel := context.WithCancel(context.Background())
	we.registerJobCancel("inflight-job", inFlightCancel)
	assert.NoError(t, inFlightCtx.Err())

	we.cancelJob("inflight-job")
	assert.ErrorIs(t, inFlightCtx.Err(), context.Canceled)
}

type cancelTestEngine struct {
	engineType string
	fn         func(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error)
}

func (e *cancelTestEngine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	return e.fn(ctx, req)
}
func (e *cancelTestEngine) GetType() string               { return e.engineType }
func (e *cancelTestEngine) Validate(*entities.Node) error { return nil }

func TestExecuteWorkflow_Cancellation_PersistsChargedCellAndTransitionsInFlightCells(t *testing.T) {
	t.Run("already-charged cell and credit message persist after concurrent cancel", func(t *testing.T) {
		dm := new(MockDataManager)
		we := newCancellationTestExecutor(t, dm)

		redisMock := &MockRedisClient{}
		var xaddMu sync.Mutex
		var xaddCtxErrs []error
		redisMock.mock.On("Set", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
		redisMock.mock.On("Get", mock.Anything, mock.Anything, mock.Anything).Return(fmt.Errorf("not found")).Maybe()
		redisMock.mock.On("XAdd", mock.Anything, "mystream", mock.MatchedBy(func(v map[string]interface{}) bool {
			return v["event"] == "success"
		})).Run(func(args mock.Arguments) {
			c := args.Get(0).(context.Context)
			xaddMu.Lock()
			xaddCtxErrs = append(xaddCtxErrs, c.Err())
			xaddMu.Unlock()
		}).Return("1-0", nil).Once()
		redisMock.mock.On("XAdd", mock.Anything, mock.Anything, mock.Anything).Return("1-0", nil).Maybe()
		we.redisClient = redisMock

		msg := createTestWorkflowMessage(true)
		p := msg.EventPayload
		colID := *p.ColumnID

		we.engineFactory = &EngineFactory{
			processorEngine: &cancelTestEngine{
				engineType: "processor",
				fn: func(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
					// Cancel happens concurrently right as the provider returns and charges credits.
					we.cancelJob(p.JobId)
					err := engines.SendCreditMessage(ctx, we.redisClient, we.logger, engines.CreditMessageParams{
						Action:             "success",
						Credits:            engines.MilicreditsPerCredit,
						JobID:              req.JobID,
						RowID:              req.RowId,
						ColumnID:           req.Node.ID,
						ActionID:           "act-1",
						OrganizationID:     req.OrganizationID,
						CellID:             req.RowId + "_" + req.Node.ID,
						WorkspaceID:        req.WorkspaceID,
						UserID:             req.UserID,
						TableID:            req.TableID,
						CreditAccumulator:  req.CreditAccumulator,
						CreditsPerAction:   req.CreditsPerAction,
						CreditsPerActionMu: req.CreditsPerActionMu,
					})
					require.NoError(t, err)
					return utils.NewCompletedResult("paid-value", nil), nil
				},
			},
			logger: we.logger,
		}

		actionID := "act-1"
		procCfg := `{"action_id":"act-1"}`
		col := &entities.TableColumn{
			ID:              colID,
			TableInstanceID: p.TableInstanceID,
			ColumnType:      "processor",
			ActionID:        &actionID,
			ProcessorConfig: &procCfg,
		}

		var saveMu sync.Mutex
		type cellSave struct {
			status string
			value  any
			ctxErr error
		}
		var saves []cellSave
		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil).Once()
		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusRunning, nil).Maybe()
		dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
		dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
		dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return([]*entities.TableColumn{col}, nil)
		dm.mock.On("GetCellsByRowsAndColumns", mock.Anything, p.RowIDs, mock.Anything, mock.Anything).Return([]*entities.CellData{}, nil)
		dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil).Maybe()
		dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{ID: actionID, IsActive: true}, nil).Maybe()
		dm.mock.On("MarkColumnActionUsageIncremented", mock.Anything, colID, actionID).Return(nil).Maybe()
		dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			c := args.Get(0).(context.Context)
			cell := args.Get(1).(entities.CellData)
			if cell.ColumnID == colID {
				saveMu.Lock()
				saves = append(saves, cellSave{status: cell.ProcessingStatus, value: cell.ValueText, ctxErr: c.Err()})
				saveMu.Unlock()
			}
		}).Return(1, nil)
		dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
		dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)

		err := we.ExecuteWorkflow(context.Background(), msg)
		require.NoError(t, err)

		saveMu.Lock()
		defer saveMu.Unlock()
		require.Len(t, saves, 2)
		assert.Equal(t, entities.CellStatusProcessing, saves[0].status)
		assert.Equal(t, entities.CellStatusCompleted, saves[1].status, "already-charged cell result must be persisted")
		assert.NoError(t, saves[1].ctxErr, "final SaveCellResultVersioned must use a non-cancelled context")
		require.NotNil(t, saves[1].value)
		assert.Equal(t, "paid-value", *saves[1].value.(*string))
	})

	t.Run("in-flight failed result with context.Canceled transitions out of processing", func(t *testing.T) {
		dm := new(MockDataManager)
		we := newCancellationTestExecutor(t, dm)

		msg := createTestWorkflowMessage(true)
		p := msg.EventPayload
		colID := *p.ColumnID

		we.engineFactory = &EngineFactory{
			processorEngine: &cancelTestEngine{
				engineType: "processor",
				fn: func(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
					we.cancelJob(p.JobId)
					return utils.NewFailedResult(fmt.Errorf("API call failed: %w", context.Canceled)), nil
				},
			},
			logger: we.logger,
		}

		procCfg := `{"action_id":"act-1"}`
		actionID := "act-1"
		col := &entities.TableColumn{
			ID:              colID,
			TableInstanceID: p.TableInstanceID,
			ColumnType:      "processor",
			ActionID:        &actionID,
			ProcessorConfig: &procCfg,
		}

		var saveMu sync.Mutex
		type cellSave struct {
			status string
			ctxErr error
		}
		var saves []cellSave
		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil).Once()
		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusRunning, nil).Maybe()
		dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
		dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
		dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return([]*entities.TableColumn{col}, nil)
		dm.mock.On("GetCellsByRowsAndColumns", mock.Anything, p.RowIDs, mock.Anything, mock.Anything).Return([]*entities.CellData{}, nil)
		dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil).Maybe()
		dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{ID: actionID, IsActive: true}, nil).Maybe()
		dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			c := args.Get(0).(context.Context)
			cell := args.Get(1).(entities.CellData)
			if cell.ColumnID == colID {
				saveMu.Lock()
				saves = append(saves, cellSave{status: cell.ProcessingStatus, ctxErr: c.Err()})
				saveMu.Unlock()
			}
		}).Return(1, nil)
		dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
		dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)

		err := we.ExecuteWorkflow(context.Background(), msg)
		require.NoError(t, err)

		saveMu.Lock()
		defer saveMu.Unlock()
		require.Len(t, saves, 2)
		assert.Equal(t, entities.CellStatusProcessing, saves[0].status)
		assert.Equal(t, entities.CellStatusFailed, saves[1].status)
		assert.NoError(t, saves[1].ctxErr)
	})

	t.Run("in-flight waterfall parent and provider both leave processing on cancel", func(t *testing.T) {
		dm := new(MockDataManager)
		we := newCancellationTestExecutor(t, dm)

		msg := createTestWorkflowMessage(false)
		p := msg.EventPayload
		p.ColumnID = nil
		p.RowIDs = []string{"row-wf-1"}

		parentID := "col-wf-parent"
		provID := "col-wf-prov"
		groupID := "wf-group-1"
		actionID := "act-wf"
		parentCfg := fmt.Sprintf(`{"formula":"COALESCE({{%s}})"}`, provID)
		provCfg := `{"action_id":"act-wf"}`

		cols := []*entities.TableColumn{
			{
				ID:               parentID,
				TableInstanceID:  p.TableInstanceID,
				ColumnType:       "derived",
				ColumnOrder:      1,
				WaterfallGroupID: &groupID,
				DerivedConfig:    &parentCfg,
			},
			{
				ID:               provID,
				TableInstanceID:  p.TableInstanceID,
				ColumnType:       "processor",
				ColumnOrder:      2,
				ParentColumnID:   &parentID,
				WaterfallGroupID: &groupID,
				ActionID:         &actionID,
				ProcessorConfig:  &provCfg,
			},
		}

		we.engineFactory = &EngineFactory{
			processorEngine: &cancelTestEngine{
				engineType: "processor",
				fn: func(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
					we.cancelJob(p.JobId)
					return nil, ctx.Err()
				},
			},
			logger: we.logger,
		}

		var saveMu sync.Mutex
		byCol := map[string][]string{}
		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusQueued, nil).Once()
		dm.mock.On("GetJobQueueStatus", mock.Anything, p.JobId).Return(entities.JobStatusRunning, nil).Maybe()
		dm.mock.On("StartJob", mock.Anything, p.JobId, mock.Anything).Return(true, nil)
		dm.mock.On("GetTableInstance", mock.Anything, p.TableInstanceID).Return(nil, "ws-1", nil)
		dm.mock.On("GetTableColumns", mock.Anything, p.TableInstanceID).Return(cols, nil)
		dm.mock.On("GetCellsByRowsAndColumns", mock.Anything, p.RowIDs, mock.Anything, mock.Anything).Return([]*entities.CellData{}, nil)
		dm.mock.On("GetCellsByRow", mock.Anything, mock.Anything).Return(map[string]*entities.CellData{}, nil).Maybe()
		dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{ID: actionID, IsActive: true}, nil).Maybe()
		dm.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			c := args.Get(0).(context.Context)
			cell := args.Get(1).(entities.CellData)
			require.NoError(t, c.Err(), "cell save for %s must use non-cancelled context", cell.ColumnID)
			saveMu.Lock()
			byCol[cell.ColumnID] = append(byCol[cell.ColumnID], cell.ProcessingStatus)
			saveMu.Unlock()
		}).Return(1, nil)
		dm.mock.On("UpdateJobQueue", mock.Anything, mock.Anything).Return(nil)
		dm.mock.On("UpdateTableInstanceStatus", mock.Anything, p.TableInstanceID, mock.Anything).Return(nil)

		err := we.ExecuteWorkflow(context.Background(), msg)
		require.NoError(t, err)

		saveMu.Lock()
		defer saveMu.Unlock()
		assert.Equal(t, []string{entities.CellStatusProcessing, entities.CellStatusFailed}, byCol[provID])
		assert.Equal(t, []string{entities.CellStatusProcessing, entities.CellStatusFailed}, byCol[parentID])
	})
}
