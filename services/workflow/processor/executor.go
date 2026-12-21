package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// ExecuteWorkflow executes workflow using TableColumn-based execution logic
func (we *WorkflowExecutor) ExecuteWorkflow(ctx context.Context, workflowMsg *entities.WorkflowMessage) error {
	// Record job started metric
	jobStartTime := time.Now()
	we.metricsClient.RecordJobStarted()

	// Start tracing span for workflow execution
	spanCtx, span := we.startWorkflowSpan(ctx, workflowMsg.EventPayload.JobId, workflowMsg.EventPayload.TableInstanceID)
	defer we.endSpan(span)
	ctx = ratelimit.WithDripCaller(spanCtx, workflowMsg.EventPayload)

	jobCtx, cancelJob := context.WithCancel(ctx)
	defer cancelJob()
	we.registerJobCancel(workflowMsg.EventPayload.JobId, cancelJob)
	defer we.jobCancels.Delete(workflowMsg.EventPayload.JobId)

	// Add user_id to span
	we.tracingClient.SetSpanAttribute(span, "workflow.user_id", workflowMsg.EventPayload.UserID)
	we.tracingClient.SetSpanAttribute(span, "workflow.row_count", len(workflowMsg.EventPayload.RowIDs))

	defer we.lruCacheManager.DeleteJobCache(workflowMsg.EventPayload.JobId)
	defer we.cancelledJobs.Delete(workflowMsg.EventPayload.JobId)
	defer we.cancelPolledAt.Delete(workflowMsg.EventPayload.JobId)
	we.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
		"job_id":            workflowMsg.EventPayload.JobId,
		"user_id":           workflowMsg.EventPayload.UserID,
	}).Info("Starting workflow execution")

	isScheduled := workflowMsg.EventPayload.SchedulerId != nil && *workflowMsg.EventPayload.SchedulerId != ""
	totalRows := len(workflowMsg.EventPayload.RowIDs)
	triggerType := "manual"
	if isScheduled {
		triggerType = "scheduled"
	}

	// Check for cancellation BEFORE updating status to "running".
	// If we update first, the DB write overwrites "cancelled" and the check below
	// always sees "running" — making it useless for queued-job cancellation.
	if status, err := we.dataManager.GetJobQueueStatus(ctx, workflowMsg.EventPayload.JobId); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{
			"job_id": workflowMsg.EventPayload.JobId,
		}).Warn("Failed to check job cancellation status before row loop — proceeding")
	} else if status == entities.JobStatusCancelled {
		we.logger.WithFields(ctx, map[string]any{
			"job_id": workflowMsg.EventPayload.JobId,
		}).Info("Job already cancelled before execution started — skipping")
		we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusCancelled, entities.TableInstanceStatusCompleted, nil, triggerType, jobStartTime)
		return nil
	}

	// Persist original EventPayload in Redis so RecoverLostJobs can re-drive with full
	// security policy, run filters, and entitlement metadata if this pod crashes.
	we.cacheJobPayload(ctx, workflowMsg.EventPayload)

	// Move the job queued -> running only if it is still queued. A job the lost-job sweep
	// failed, or that was cancelled meanwhile, must not run: a late message is a no-op.
	startTime := time.Now()
	if started, err := we.dataManager.StartJob(ctx, workflowMsg.EventPayload.JobId, startTime); err != nil {
		// Never run a job we could not claim: it may have been swept or cancelled meanwhile.
		// The consumer retries it; nothing has been charged yet.
		return fmt.Errorf("start job %s: %w: %w", workflowMsg.EventPayload.JobId, entities.ErrJobNotStarted, err)
	} else if !started {
		status, statusErr := we.dataManager.GetJobQueueStatus(ctx, workflowMsg.EventPayload.JobId)
		if statusErr == nil {
			switch status {
			case entities.JobStatusCompleted, entities.JobStatusFailed, entities.JobStatusCancelled:
				we.logger.WithFields(ctx, map[string]any{
					"job_id": workflowMsg.EventPayload.JobId,
					"status": status,
				}).Warn("Job already ended before execution started — skipping")
				return fmt.Errorf("start job %s (status=%s): %w", workflowMsg.EventPayload.JobId, status, entities.ErrJobAlreadyEnded)
			}
		}
		we.logger.WithFields(ctx, map[string]any{
			"job_id": workflowMsg.EventPayload.JobId,
			"status": status,
		}).Warn("Job is no longer queued (already running elsewhere) — skipping")
		return fmt.Errorf("start job %s: %w", workflowMsg.EventPayload.JobId, entities.ErrJobAlreadyClaimed)
	}

	// Track job started event (async to avoid blocking)
	go func() {
		if err := we.TrackJobStarted(context.Background(), workflowMsg.EventPayload.UserID, workflowMsg.EventPayload.WorkspaceID,
			workflowMsg.EventPayload.JobId, workflowMsg.EventPayload.TableInstanceID, triggerType, totalRows); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"job_id":            workflowMsg.EventPayload.JobId,
				"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
			}).Warn("Failed to track job started event")
		}
	}()

	// Enforce 5-hop cross-table cycle/depth guard at workflow entry as well.
	if workflowMsg.EventPayload.HopDepth > entities.MaxCrossTableHopDepth {
		err := fmt.Errorf("cross-table hop depth %d exceeds maximum of %d", workflowMsg.EventPayload.HopDepth, entities.MaxCrossTableHopDepth)
		we.setSpanError(span, err)
		errMsg := err.Error()
		we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusFailed, entities.TableInstanceStatusError, &errMsg, triggerType, jobStartTime)
		return err
	}

	// Update table instance status to "running"
	if err := we.dataManager.UpdateTableInstanceStatus(ctx, workflowMsg.EventPayload.TableInstanceID, entities.TableInstanceStatusRunning); err != nil {
		we.logger.WithError(ctx, err).Error("Failed to update table instance status to running")
		// Continue execution even if status update fails
	}

	// Step 1: Fetch all columns for this table instance
	columns, err := we.dataManager.GetTableColumns(ctx, workflowMsg.EventPayload.TableInstanceID)
	if err != nil {
		we.logger.WithError(ctx, err).Error("Failed to fetch table columns")
		we.setSpanError(span, err)
		// The cause is logged above. In the job error its words would pick the user message
		// ("failed to get" reads as a column configuration error).
		errMsg := "failed to fetch table columns"
		we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusFailed, entities.TableInstanceStatusError, &errMsg, triggerType, jobStartTime)
		return fmt.Errorf("failed to fetch table columns: %w", err)
	}

	if len(columns) == 0 {
		we.logger.Warn(ctx, "No columns found for table instance")
		err := fmt.Errorf("no columns found for table instance")
		we.setSpanError(span, err)
		errMsg := "no columns found for table instance"
		we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusFailed, entities.TableInstanceStatusError, &errMsg, triggerType, jobStartTime)
		return err
	}

	// Add column count to span
	we.tracingClient.SetSpanAttribute(span, "workflow.column_count", len(columns))

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_count": len(columns),
	}).Info("Fetched table columns")

	// Step 2: Create job-level cache (persists across all rows)
	jobCache := we.getOrCreateJobCache(ctx, workflowMsg.EventPayload.JobId, workflowMsg.EventPayload.TableInstanceID, columns)

	// Extract workspace ID and attach per-cell payload byte cap from entitlement/plan tier.
	workspaceID := workflowMsg.EventPayload.WorkspaceID
	if jobCache != nil {
		if jobCache.WorkspaceID != "" {
			workspaceID = jobCache.WorkspaceID
		}
		jobCache.MaxCellPayloadBytes = MaxCellPayloadBytesForPlan(
			workflowMsg.EventPayload.PlanTier,
			workflowMsg.EventPayload.MaxCellPayloadBytes,
		)
	}

	// Step 2a: Filter columns based on request type
	skipRowLoop := false
	var rowIDs []string
	var upstreamColumnIDs []string

	if workflowMsg.EventPayload.IsMultiColumnExecution() {
		// Several columns in one job: run them in table order in each row, so a column reads
		// what the columns before it wrote in the same row. Cells of other columns are preloaded.
		jobCache.ColumnSequence = we.approvedSequence(ctx, workflowMsg, selectColumnSequence(jobCache, workflowMsg.EventPayload.ColumnIDs))
		we.logger.WithFields(ctx, map[string]interface{}{
			"filtered_column_count": len(jobCache.ColumnSequence),
		}).Info("Multi-column request - running the chosen columns in table order")
	} else if workflowMsg.EventPayload.ColumnID != nil {
		// Single column request - execute only that column + dependencies
		requestedColumnID := *workflowMsg.EventPayload.ColumnID

		// Validate requested column exists
		if _, exists := jobCache.Columns[requestedColumnID]; !exists {
			// Column was deleted after the run was queued: end the job so the table does not
			// stay "running". The table itself is fine, so it goes back to completed.
			err := fmt.Errorf("requested column %s not found", requestedColumnID)
			we.setSpanError(span, err)
			errMsg := "the column was deleted before the run started"
			we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusFailed, entities.TableInstanceStatusCompleted, &errMsg, triggerType, jobStartTime)
			return err
		}

		we.logger.WithFields(ctx, map[string]interface{}{
			"requested_column_id": requestedColumnID,
		}).Info("Single column request - filtering to requested column and dependencies")

		// Filter column sequence to only include requested column and its dependencies
		// When RunDownstream is true, also include all columns after the requested column
		var filteredSequence []string
		filteredSequence, upstreamColumnIDs = we.filterColumnsByDependenciesWithMode(ctx, requestedColumnID, jobCache, workflowMsg.EventPayload.RunDownstream, workflowMsg.EventPayload.AutoTriggerOnly)
		// The datasource-once shape below is decided on the planned sequence, before the agent
		// approval filter: narrowing a planned sequence to one column must not turn a run that
		// executes nothing (a datasource column run going downstream, with no rows) into one
		// that calls the datasource. The backend refuses that shape for tokens too.
		plannedSingle := len(filteredSequence) == 1
		filteredSequence = we.approvedSequence(ctx, workflowMsg, filteredSequence)
		jobCache.ColumnSequence = filteredSequence

		we.logger.WithFields(ctx, map[string]interface{}{
			"filtered_column_count": len(filteredSequence),
		}).Info("Filtered columns for single column request")

		// CHECK: If single column execution and it's a datasource column in column-level mode, skip row loop
		if plannedSingle && len(filteredSequence) == 1 {
			column := jobCache.Columns[filteredSequence[0]]
			isColumnLevel := workflowMsg.EventPayload.IsColumnLevelExecution()

			if isColumnLevel && column.ColumnType == "datasource" {
				we.logger.WithFields(ctx, map[string]interface{}{
					"column_id": column.ID,
				}).Info("Skipping row loop for datasource column in column-level mode")

				// Execute datasource once and get the count of affected rows
				rowsAffected, err := we.executeDatasourceColumnOnce(jobCtx, workflowMsg, column, jobCache)
				if err != nil {
					if errors.Is(err, context.Canceled) || jobCtx.Err() != nil {
						errorMsg := "Job was cancelled by user"
						we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusCancelled, entities.TableInstanceStatusCompleted, &errorMsg, triggerType, jobStartTime)
						return err
					}
					errorMsg := fmt.Sprintf("datasource execution failed: %v", err)
					if strings.Contains(errorMsg, "not_found") {
						errorMsg = "Data Not Found"
					}
					// terminateWorkflow updates both job status AND table instance status (running → error),
					// publishes the SSE event, and sends scheduler notifications.
					we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusFailed, entities.TableInstanceStatusError, &errorMsg, triggerType, jobStartTime)
					return fmt.Errorf("failed to execute datasource column: %w", err)
				}

				// Mark that we should skip row processing loop
				skipRowLoop = true
				we.logger.WithFields(ctx, map[string]interface{}{
					"column_id":     column.ID,
					"rows_affected": rowsAffected,
				}).Info("Datasource column execution completed successfully, skipping to post-processing")

				// Publish row_updated SSE for any rows explicitly specified in the payload
				// (cell run / specific-row column run). For scheduled or bulk datasource
				// runs where RowIDs is empty, job_status_updated at the end is sufficient.
				if specificRowIDs := workflowMsg.EventPayload.GetRowIDs(); len(specificRowIDs) > 0 {
					go we.publishRowUpdatedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, specificRowIDs)
				}
			}
		}
	}

	// A run a personal access token caused executes only the columns the backend approved
	// (whole-table runs keep the sequence getOrCreateJobCache built, so filter it here too).
	jobCache.ColumnSequence = we.approvedSequence(ctx, workflowMsg, jobCache.ColumnSequence)

	// Step 3: Get row IDs to process
	rowIDs = workflowMsg.EventPayload.GetRowIDs()

	// Rows a list column created never run that column again (see executeRowColumns).
	// Loaded before metering, so a failed load does not use the cell-run quota.
	if !skipRowLoop && len(rowIDs) > 0 && jobCache != nil {
		keys, keysErr := we.loadExpansionKeys(ctx, rowIDs)
		if keysErr != nil {
			errMsg := "the run could not load which rows list columns created"
			we.setSpanError(span, keysErr)
			we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusFailed, entities.TableInstanceStatusError, &errMsg, triggerType, jobStartTime)
			return keysErr
		}
		jobCache.ExpansionKeys = keys
	}

	// If datasource column was executed once, skip row processing
	// and fall through to post-processing
	if skipRowLoop {
		we.logger.Info(ctx, "Skipping row processing after datasource column execution")
		// Set rowIDs to empty array so post-processing knows no rows were processed in loop
		rowIDs = []string{}
	} else if len(rowIDs) == 0 {
		we.logger.Warn(ctx, "No rows to process")
		we.terminateWorkflow(ctx, workflowMsg, entities.JobStatusCompleted, entities.TableInstanceStatusCompleted, nil, triggerType, jobStartTime)
		return nil
	} else {
		we.logger.WithFields(ctx, map[string]interface{}{
			"row_count": len(rowIDs),
		}).Info("Processing rows")
	}

	// Batch preload all cells for all rows in a single query before the row loop.
	// For a column-level run, fetch only the columns being executed plus upstream dependency columns.
	// For a full workflow run, pass nil to fetch all columns for all rows.
	//
	// TODO (Option C — chunked preloading): this loads every row's cells at once, which
	// peaks at ~250MB for large jobs (e.g. 5 000 rows × 20 cols × ~2.5 KB/cell).
	// Replace with chunked preloading: iterate rowIDs in batches of RowWorkerPoolSize*2,
	// calling GetCellsByRowsAndColumns per chunk so peak memory is bounded by
	// chunkSize × cells_per_row instead of totalRows × cells_per_row.
	var preloadMap map[string]map[string]*entities.CellData
	if len(rowIDs) > 0 {
		var preloadColumnIDs []string
		if workflowMsg.EventPayload.ColumnID != nil && !workflowMsg.EventPayload.IsMultiColumnExecution() {
			seen := make(map[string]bool)
			for _, colID := range jobCache.ColumnSequence {
				if !seen[colID] {
					preloadColumnIDs = append(preloadColumnIDs, colID)
					seen[colID] = true
				}
			}
			for _, colID := range upstreamColumnIDs {
				if !seen[colID] {
					preloadColumnIDs = append(preloadColumnIDs, colID)
					seen[colID] = true
				}
			}
		}
		preloadFields := []string{"id", "rowId", "columnId", "jobId", "processingStatus", "queuedFromStatus",
			"valueText", "valueNumber", "valueBoolean", "valueDate", "valueJson", "rowResponse",
			"errorMessage", "userErrorMessage", "validationError", "waterfallSuccessfulProviderId",
			"waterfallExecutionLog", "waterfallAttempts", "inputHash", "isManualOverride", "isStale"}
		allCells, err := we.dataManager.GetCellsByRowsAndColumns(ctx, rowIDs, preloadColumnIDs, preloadFields)
		if err != nil {
			we.logger.WithError(ctx, err).Warn("Failed to batch preload cells - executeRow will fall back to GetCellsByRow")
			allCells = nil
		}
		if allCells != nil {
			preloadMap = make(map[string]map[string]*entities.CellData, len(rowIDs))
			for _, cell := range allCells {
				if preloadMap[cell.RowID] == nil {
					preloadMap[cell.RowID] = make(map[string]*entities.CellData)
				}
				preloadMap[cell.RowID][cell.ColumnID] = cell
			}
		}
	}

	// Identify end-of-chain batch-eligible output columns (zero downstream dependents,
	// batch_config.enabled == true) so row workers enqueue payloads and executeDeferredBatchOutputs
	// flushes them in chunks of <= 100 rows after the row loop.
	var deferredCollector *deferredBatchCollector
	if len(rowIDs) > 0 {
		deferredCollector = initDeferredBatches(jobCache, func(actionID string) *entities.BatchConfig {
			reg, err := we.dataManager.GetActionRegistryFromDB(ctx, actionID)
			if err != nil || reg == nil || reg.ActionConfig == nil {
				return nil
			}
			return ParseActionBatchConfig(*reg.ActionConfig)
		})
		if deferredCollector != nil {
			we.deferredBatches.Store(workflowMsg.EventPayload.JobId, deferredCollector)
			defer we.deferredBatches.Delete(workflowMsg.EventPayload.JobId)
		}
	}

	// Step 4: Execute rows - either sequentially or in parallel based on configuration
	var completedRows int32
	var failedRows int32
	var scheduledRetryRows int32
	var lastProcessedRowID string
	var lastProcessedRowIDMutex sync.Mutex
	var jobCancelled atomic.Bool // Thread-safe boolean for cancellation flag

	// Check if parallel processing is enabled
	if we.config.EnableParallelRowProcessing {
		// PARALLEL MODE: Process rows with worker pool
		we.logger.WithFields(ctx, map[string]interface{}{
			"row_count":        len(rowIDs),
			"worker_pool_size": we.config.RowWorkerPoolSize,
		}).Info("Processing rows in parallel mode")

		// Create worker pool with buffered channel
		rowJobs := make(chan struct {
			rowID    string
			rowIndex int
			rowCells map[string]*entities.CellData // pre-extracted slice; nil = preload unavailable
		}, len(rowIDs))

		// WaitGroup to wait for all workers to finish
		var wg sync.WaitGroup

		// Start worker goroutines
		for w := 0; w < we.config.RowWorkerPoolSize; w++ {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()

				for job := range rowJobs {
					// Check if job has been cancelled via context or in-memory flag (set by pub/sub subscriber)
					if jobCtx.Err() != nil || we.isJobCancelled(ctx, workflowMsg.EventPayload.JobId) {
						jobCancelled.Store(true)
						continue // Skip processing but continue draining the channel
					}

					// Skip if job already cancelled
					if jobCancelled.Load() { // Thread-safe read
						continue
					}

					// IMPORTANT: Make local copies to avoid pointer/reference issues across goroutines
					currentRowID := job.rowID
					currentRowIndex := job.rowIndex

					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":         currentRowID,
						"row_index":      currentRowIndex + 1,
						"total_rows":     len(rowIDs),
						"worker_id":      workerID,
						"completed_rows": atomic.LoadInt32(&completedRows),
						"failed_rows":    atomic.LoadInt32(&failedRows),
					}).Info("Processing row in parallel")

					// Execute all columns for this row using job cache
					err := we.executeRow(jobCtx, workflowMsg, jobCache, currentRowID, currentRowIndex, job.rowCells)

					// Cleanup row cache immediately after execution completes.
					// Using an explicit call instead of defer because defer in a loop only
					// executes when the enclosing function returns, causing all row caches
					// to accumulate in memory for the entire workflow duration.
					we.lruCacheManager.DeleteRowCache(currentRowID)

					if err != nil {
						if errors.Is(err, context.Canceled) || jobCtx.Err() != nil {
							jobCancelled.Store(true)
							continue
						}
						if errors.Is(err, ratelimit.ErrScheduledRetry) {
							atomic.AddInt32(&scheduledRetryRows, 1)
							we.logger.WithFields(ctx, map[string]interface{}{
								"row_id":    currentRowID,
								"worker_id": workerID,
							}).Info("Row parked for non-blocking workflow:drip_resume")
							continue
						}
						atomic.AddInt32(&failedRows, 1)
						we.logger.WithError(ctx, redactedErr(err)).WithFields(map[string]interface{}{
							"row_id":    currentRowID,
							"worker_id": workerID,
						}).Error("Failed to execute row")
						// Continue with next row instead of failing entire workflow
						continue
					}

					// Increment completed rows atomically
					atomic.AddInt32(&completedRows, 1)

					// Update last processed row ID with mutex protection
					lastProcessedRowIDMutex.Lock()
					lastProcessedRowID = currentRowID
					lastProcessedRowIDMutex.Unlock()

					// Publish SSE row_updated event so frontend gets real-time progress.
					// Executing synchronously here keeps publish concurrency bounded by the row worker pool.
					we.publishRowUpdatedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, []string{currentRowID})

					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":         currentRowID,
						"worker_id":      workerID,
						"completed_rows": atomic.LoadInt32(&completedRows),
						"failed_rows":    atomic.LoadInt32(&failedRows),
						"progress":       fmt.Sprintf("%d/%d", currentRowIndex+1, len(rowIDs)),
					}).Info("Row completed successfully in parallel")
				}
			}(w)
		}

		// Send all row jobs to the channel.
		// Extract and delete each row's cells from preloadMap here (single goroutine)
		// so workers never touch the shared map — no mutex needed, and memory for
		// dispatched rows is released before later rows even start executing.
		for rowIndex, rowID := range rowIDs {
			var rowCells map[string]*entities.CellData
			if preloadMap != nil {
				rowCells = preloadMap[rowID]
				if rowCells == nil {
					// Row has no prior cells (e.g. brand-new row), but preload was
					// done — use empty non-nil map so executeRow skips the DB fallback.
					rowCells = make(map[string]*entities.CellData)
				}
				delete(preloadMap, rowID)
			}
			rowJobs <- struct {
				rowID    string
				rowIndex int
				rowCells map[string]*entities.CellData
			}{rowID: rowID, rowIndex: rowIndex, rowCells: rowCells}
		}
		close(rowJobs) // Close channel to signal no more jobs

		// Wait for all workers to complete
		wg.Wait()

		we.logger.WithFields(ctx, map[string]interface{}{
			"completed_rows": atomic.LoadInt32(&completedRows),
			"failed_rows":    atomic.LoadInt32(&failedRows),
		}).Info("Parallel row processing completed")

	} else {
		// SEQUENTIAL MODE: Process rows one by one (for local debugging)
		we.logger.WithFields(ctx, map[string]interface{}{
			"row_count": len(rowIDs),
		}).Info("Processing rows in sequential mode (parallel processing disabled)")

		for rowIndex, rowID := range rowIDs {
			// Check if job has been cancelled via context or in-memory flag (set by pub/sub subscriber)
			if jobCtx.Err() != nil || we.isJobCancelled(ctx, workflowMsg.EventPayload.JobId) {
				jobCancelled.Store(true)
				break
			}

			we.logger.WithFields(ctx, map[string]interface{}{
				"row_id":         rowID,
				"row_index":      rowIndex + 1,
				"total_rows":     len(rowIDs),
				"completed_rows": completedRows,
				"failed_rows":    failedRows,
			}).Info("Processing row")

			// Execute all columns for this row using job cache.
			// Extract and delete the row slice from preloadMap before calling executeRow
			// so memory is released as each row completes rather than at job end (Option A).
			var rowCells map[string]*entities.CellData
			if preloadMap != nil {
				rowCells = preloadMap[rowID]
				if rowCells == nil {
					// Row has no prior cells but preload was done — empty non-nil map
					// signals executeRow to skip the DB fallback.
					rowCells = make(map[string]*entities.CellData)
				}
				delete(preloadMap, rowID)
			}
			err := we.executeRow(jobCtx, workflowMsg, jobCache, rowID, rowIndex, rowCells)
			we.lruCacheManager.DeleteRowCache(rowID) // explicit cleanup (not defer) to avoid memory accumulation
			if err != nil {
				if errors.Is(err, context.Canceled) || jobCtx.Err() != nil {
					jobCancelled.Store(true)
					break
				}
				if errors.Is(err, ratelimit.ErrScheduledRetry) {
					atomic.AddInt32(&scheduledRetryRows, 1)
					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id": rowID,
					}).Info("Row parked for non-blocking workflow:drip_resume")
					continue
				}
				atomic.AddInt32(&failedRows, 1)
				we.logger.WithError(ctx, redactedErr(err)).WithFields(map[string]interface{}{
					"row_id": rowID,
				}).Error("Failed to execute row")
				// Continue with next row instead of failing entire workflow
				continue
			}

			atomic.AddInt32(&completedRows, 1)
			lastProcessedRowID = rowID

			// Publish SSE row_updated event so frontend gets real-time progress
			go we.publishRowUpdatedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, []string{rowID})

			we.logger.WithFields(ctx, map[string]interface{}{
				"row_id":         rowID,
				"completed_rows": completedRows,
				"failed_rows":    failedRows,
				"progress":       fmt.Sprintf("%d/%d", rowIndex+1, len(rowIDs)),
			}).Info("Row completed successfully")
		}
	}

	// Execute any deferred end-of-chain batch-eligible output columns in chunks of <= 100 rows.
	// If the job was cancelled (either during the row loop or right after in DB), fail any
	// deferred items already enqueued in "processing" status instead of leaving them stuck.
	if deferredCollector != nil {
		if !jobCancelled.Load() && (jobCtx.Err() != nil || we.isJobCancelled(ctx, workflowMsg.EventPayload.JobId) || we.jobCancelledInDB(ctx, workflowMsg.EventPayload.JobId)) {
			jobCancelled.Store(true)
		}
		if jobCancelled.Load() {
			we.failCancelledDeferredBatches(ctx, workflowMsg, deferredCollector)
		} else {
			we.executeDeferredBatchOutputs(jobCtx, workflowMsg, jobCache, deferredCollector)
		}
	}

	// Convert atomic counters to regular ints for final processing
	// Rows created by list columns ran inline in their source row's worker; count them too.
	finalCompletedRows := int(atomic.LoadInt32(&completedRows) + atomic.LoadInt32(&jobCache.ExpandedRowsCompleted))
	finalFailedRows := int(atomic.LoadInt32(&failedRows) + atomic.LoadInt32(&jobCache.ExpandedRowsFailed))
	jobTotalRows := len(rowIDs) + int(atomic.LoadInt32(&jobCache.ExpandedRowsRun))

	we.logger.WithFields(ctx, map[string]interface{}{
		"job_id":         workflowMsg.EventPayload.JobId,
		"total_rows":     jobTotalRows,
		"completed_rows": finalCompletedRows,
		"failed_rows":    finalFailedRows,
	}).Info("Workflow execution completed")

	// Use the in-process credit counter accumulated by SendCreditMessage during execution.
	// This is more reliable than reading JobQueue.actualCreditsUsed which may not be updated yet.
	totalCredits := int(atomic.LoadInt64(&jobCache.TotalCreditsUsed))

	// Update job status to "completed"
	completedTime := time.Now()
	resultSummary := map[string]interface{}{
		"total_rows":     jobTotalRows,
		"completed_rows": finalCompletedRows,
		"failed_rows":    finalFailedRows,
	}
	var lastRowID *string
	if lastProcessedRowID != "" {
		lastRowID = &lastProcessedRowID
	}

	// A cancel that landed after the last poll (or via per-job context) must not be overwritten with "completed".
	if !jobCancelled.Load() && (jobCtx.Err() != nil || we.jobCancelledInDB(ctx, workflowMsg.EventPayload.JobId)) {
		jobCancelled.Store(true)
	}

	// endedElsewhere: another path (the lost-job sweep) already ended the job and notified the UI,
	// the table and the backend; this run must not overwrite them.
	endedElsewhere := false

	// Check if job was cancelled before updating status
	saveCtx, cancelSave := detachedSaveContext(ctx)
	defer cancelSave()
	if jobCancelled.Load() { // Thread-safe read
		// Job was cancelled, update with cancelled status
		errorMsg := "Job was cancelled by user"
		resultSummary["cancelled"] = true
		if err := we.updateJobStatus(saveCtx, workflowMsg.EventPayload.JobId, entities.JobStatusCancelled, nil, &completedTime, &errorMsg, resultSummary, finalCompletedRows, totalCredits, lastRowID); errors.Is(err, entities.ErrJobStatusChanged) {
			// Stopped because another path ended the job (lost-job sweep); that path notified the UI.
			endedElsewhere = true
			we.logger.WithFields(saveCtx, map[string]any{"job_id": workflowMsg.EventPayload.JobId}).Info("Job was ended by another writer; keeping its status")
		} else {
			if err != nil {
				we.logger.WithError(saveCtx, err).Error("Failed to update job status to cancelled")
			}
			// Notify frontend the job is done via SSE
			go we.publishJobStatusEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, workflowMsg.EventPayload.JobId, "cancelled", &errorMsg)
		}
		// Record job failed metric (cancelled is treated as failed)
		jobDuration := time.Since(jobStartTime).Seconds()
		we.metricsClient.RecordJobFailed(jobDuration)
		// Track job failed event for cancellation (async)
		go func() {
			if err := we.TrackJobFailed(context.Background(), workflowMsg.EventPayload.UserID, workspaceID,
				workflowMsg.EventPayload.JobId, workflowMsg.EventPayload.TableInstanceID, triggerType,
				"job cancelled by user", jobTotalRows, finalCompletedRows, totalCredits); err != nil {
				we.logger.WithError(saveCtx, err).WithFields(map[string]interface{}{
					"job_id":            workflowMsg.EventPayload.JobId,
					"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
				}).Warn("Failed to track job failed event")
			}
		}()
	} else {
		// Update job status to "completed"
		if err := we.updateJobStatus(saveCtx, workflowMsg.EventPayload.JobId, entities.JobStatusCompleted, nil, &completedTime, nil, resultSummary, finalCompletedRows, totalCredits, lastRowID); errors.Is(err, entities.ErrJobStatusChanged) {
			endedElsewhere = true
			we.logger.WithFields(saveCtx, map[string]any{"job_id": workflowMsg.EventPayload.JobId}).Warn("Job was ended by another writer before it completed; keeping its status")
		} else {
			if err != nil {
				we.logger.WithError(saveCtx, err).Error("Failed to update job status to completed")
				// Continue even if status update fails
			}
			// Notify frontend the job is done via SSE
			go we.publishJobStatusEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, workflowMsg.EventPayload.JobId, "completed", nil)
		}
		// Record job completed metric
		jobDuration := time.Since(jobStartTime).Seconds()
		we.metricsClient.RecordJobCompleted(jobDuration)
		// Track job completed event (async)
		durationSeconds := int(time.Since(startTime).Seconds())
		go func() {
			if err := we.TrackJobCompleted(context.Background(), workflowMsg.EventPayload.UserID, workspaceID,
				workflowMsg.EventPayload.JobId, workflowMsg.EventPayload.TableInstanceID, triggerType,
				jobTotalRows, finalCompletedRows, durationSeconds, totalCredits); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"job_id":            workflowMsg.EventPayload.JobId,
					"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
				}).Warn("Failed to track job completed event")
			}
		}()
	}

	// Auth errors (401/403) are flagged on jobCache.HasAuthError during execution
	// by both row_executor.go and datasource_executor.go.
	hasAuthErrors := jobCache.HasAuthError

	// Determine table instance status based on failed rows and error types
	// Priority: Auth errors > All rows failed > Partial failures > Success
	tableStatus := entities.TableInstanceStatusCompleted
	if hasAuthErrors {
		// Auth errors (401/403) present - mark table as error regardless of count
		tableStatus = entities.TableInstanceStatusError
		we.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
			"failed_rows":       finalFailedRows,
			"total_rows":        jobTotalRows,
		}).Error("Authentication/Authorization errors detected - marking table instance as error")
	} else if finalFailedRows > 0 && finalFailedRows == jobTotalRows {
		// All rows failed - mark table as error
		tableStatus = entities.TableInstanceStatusError
		we.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
			"failed_rows":       finalFailedRows,
			"total_rows":        jobTotalRows,
		}).Warn("All rows failed - marking table instance as error")
	} else if finalFailedRows > 0 {
		// Some rows failed - keep as completed but log warning
		we.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
			"failed_rows":       finalFailedRows,
			"completed_rows":    finalCompletedRows,
			"total_rows":        jobTotalRows,
		}).Warn("Some rows failed - table instance marked as completed with partial failures")
	}

	// Update table instance status
	if endedElsewhere {
		// Leave the table status and completion event to the path that ended the job.
	} else if err := we.dataManager.UpdateTableInstanceStatus(saveCtx, workflowMsg.EventPayload.TableInstanceID, tableStatus); err != nil {
		we.logger.WithError(saveCtx, err).WithFields(map[string]interface{}{
			"status": tableStatus,
		}).Error("Failed to update table instance status")
		// Continue even if status update fails
	}

	// Publish table completion event so the backend creates audit-log notifications.
	// Status semantics (must match the backend TableCompletionConsumer contract):
	//   - "cancelled": job was cancelled by user
	//   - "failed":    every row failed (true total failure) — drives scheduled_job_failed
	//   - "completed": at least one row succeeded; partial failures are conveyed via
	//                  failed_rows/error_message, not via the status field.
	completionStatus := "completed"
	completionErrMsg := ""
	processedRows := jobTotalRows
	if jobCancelled.Load() {
		completionStatus = "cancelled"
		completionErrMsg = "Job was cancelled by user"
	} else if processedRows > 0 && finalCompletedRows == 0 && finalFailedRows >= processedRows {
		completionStatus = "failed"
	}
	if !endedElsewhere {
		go we.publishTableCompletionEvent(
			context.Background(),
			workflowMsg.EventPayload.JobId,
			workflowMsg.EventPayload.TableInstanceID,
			jobCache.TableName,
			workflowMsg.EventPayload.OrganizationID,
			jobCache.WorkspaceID,
			workflowMsg.EventPayload.UserID,
			workflowMsg.EventPayload.AgentGrantID,
			workflowMsg.EventPayload.SchedulerId,
			completionStatus,
			jobTotalRows,
			finalCompletedRows,
			finalFailedRows,
			completionErrMsg,
		)
	}

	// Check and award milestones if job completed successfully
	// Only check if job was not cancelled and completed without errors
	if !jobCancelled.Load() && tableStatus == entities.TableInstanceStatusCompleted { // Thread-safe read
		go we.checkAndAwardMilestones(context.Background(), jobCache, workflowMsg, finalCompletedRows)
	}

	if workflowMsg.EventPayload.SchedulerId != nil && *workflowMsg.EventPayload.SchedulerId != "" && !jobCancelled.Load() { // Thread-safe read
		status := entities.JobStatusCompleted
		if finalFailedRows > 0 {
			status = entities.JobStatusFailed
		}
		we.sendScheduledJobNotification(saveCtx, *workflowMsg.EventPayload.SchedulerId, workflowMsg.EventPayload.UserID, workflowMsg.EventPayload.JobId, status)
	}

	if atomic.LoadInt32(&scheduledRetryRows)+atomic.LoadInt32(&jobCache.ExpandedRowsScheduledRetry) > 0 && finalFailedRows == 0 && finalCompletedRows == 0 {
		return ratelimit.ErrScheduledRetry
	}
	return nil
}

// buildDeferredBatchRowPayload extracts a row's resolved input map from the live row LRU cache
// according to the column's InputMapping so deferred batch execution can run after row caches are freed.
//
// When a mapped reference points to a column ID in the graph (or a column UUID), the upstream cell
// must exist in the row cache and have completed status; otherwise an error is returned so the caller
// marks the row failed/skipped instead of sending raw column UUIDs to external destinations.
func (we *WorkflowExecutor) buildDeferredBatchRowPayload(rowID string, column *entities.TableColumn, jobCache *entities.JobCache) (map[string]any, error) {
	payload := make(map[string]any)
	if column == nil {
		return payload, nil
	}
	cfg, _, _, err := parseColumnConfigRaw(column)
	if err != nil {
		return nil, fmt.Errorf("failed to parse column config for %s: %w", column.ID, err)
	}
	cfg = applyColumnConfigOverrides(cfg, column)
	if cfg == nil {
		return payload, nil
	}
	for fieldName, ref := range cfg.InputMapping {
		if ref == "" {
			continue
		}
		isGraphColumn := jobCache != nil && jobCache.Columns != nil && jobCache.Columns[ref] != nil
		_, isUUID := uuid.Parse(ref)
		isColumnRef := isGraphColumn || isUUID == nil

		entry, exists := we.lruCacheManager.GetColumnCache(rowID, ref)
		if exists && entry != nil {
			if entry.CellData != nil && entry.CellData.ProcessingStatus != "" && entry.CellData.ProcessingStatus != entities.CellStatusCompleted {
				return nil, fmt.Errorf("upstream column %q for field %q is not completed (status=%s)", ref, fieldName, entry.CellData.ProcessingStatus)
			}
			if entry.Value != nil {
				payload[fieldName] = entry.Value
				continue
			}
			if entry.CellData != nil && entry.CellData.Value != nil {
				payload[fieldName] = entry.CellData.Value
				continue
			}
			if isColumnRef {
				if entry.CellData == nil {
					return nil, fmt.Errorf("upstream column %q for field %q has empty cache entry", ref, fieldName)
				}
				// Upstream cell completed with a nil/empty value: omit field instead of falling back to ref.
				continue
			}
		}

		if isColumnRef {
			return nil, fmt.Errorf("upstream column %q for field %q is missing from row cache", ref, fieldName)
		}

		// Direct literal value (non-column reference).
		payload[fieldName] = ref
	}
	return payload, nil
}

// executeDeferredBatchOutputs flushes all queued end-of-chain batch-eligible output columns
// using ExecuteOutputBatch (clamped to <= 100 rows per call) and persists per-row results/errors.
func (we *WorkflowExecutor) executeDeferredBatchOutputs(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	jobCache *entities.JobCache,
	collector *deferredBatchCollector,
) {
	if collector == nil || workflowMsg == nil || workflowMsg.EventPayload == nil {
		return
	}

	cleanedRows := make(map[string]struct{})
	for _, colID := range collector.columnOrder {
		node, items := collector.snapshot(colID)
		if node == nil || len(items) == 0 {
			continue
		}
		for _, item := range items {
			cleanedRows[item.RowID] = struct{}{}
		}

		maxBatchSize := DefaultOutputBatchSize
		if node.ColumnConfig != nil && node.ColumnConfig.BatchConfig != nil && node.ColumnConfig.BatchConfig.MaxBatchSize > 0 {
			maxBatchSize = node.ColumnConfig.BatchConfig.MaxBatchSize
		}

		var batchFn OutputBatchFunc
		var buildErr error
		if we.batchOutputExecutor != nil {
			batchFn, buildErr = we.batchOutputExecutor(ctx, workflowMsg, node)
		} else {
			batchFn, buildErr = we.defaultBatchOutputFunc(ctx, workflowMsg, jobCache, node)
		}

		if buildErr != nil || batchFn == nil {
			errMsg := "failed to initialize batch output executor"
			if buildErr != nil {
				errMsg = buildErr.Error()
			}
			saveCtx, cancelSave := detachedSaveContext(ctx)
			updatedRowIDs := make([]string, 0, len(items))
			for _, item := range items {
				we.saveCellAndNotify(saveCtx, workflowMsg.EventPayload.TableInstanceID, item.RowID, colID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, errMsg, nil)
				updatedRowIDs = append(updatedRowIDs, item.RowID)
			}
			cancelSave()
			if len(updatedRowIDs) > 0 {
				we.publishRowUpdatedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, updatedRowIDs)
			}
			continue
		}

		results, batchErr := ExecuteOutputBatch(ctx, items, maxBatchSize, func(ctx context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
			if err := we.checkProviderJob(ctx, workflowMsg.EventPayload.JobId); err != nil {
				return nil, err
			}
			return batchFn(ctx, chunk)
		})
		if batchErr != nil && we.logger != nil {
			we.logger.WithError(ctx, redactedErr(batchErr)).WithFields(map[string]interface{}{
				"job_id":    workflowMsg.EventPayload.JobId,
				"column_id": colID,
			}).Warn("Deferred batch output execution terminated early")
		}

		saveCtx, cancelSave := detachedSaveContext(ctx)
		updatedRowIDs := make([]string, 0, len(results))
		for _, res := range results {
			if res.Err != nil {
				we.saveCellAndNotify(
					saveCtx,
					workflowMsg.EventPayload.TableInstanceID,
					res.RowID,
					colID,
					workflowMsg.EventPayload.JobId,
					entities.CellStatusFailed,
					nil,
					res.Err.Error(),
					nil,
				)
			} else {
				we.saveCellAndNotify(
					saveCtx,
					workflowMsg.EventPayload.TableInstanceID,
					res.RowID,
					colID,
					workflowMsg.EventPayload.JobId,
					entities.CellStatusCompleted,
					res.Data,
					"",
					map[string]any{"source": "batch_output"},
				)
			}
			updatedRowIDs = append(updatedRowIDs, res.RowID)
		}
		cancelSave()

		if len(updatedRowIDs) > 0 {
			we.publishRowUpdatedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, updatedRowIDs)
		}
	}
	if we.lruCacheManager != nil {
		for rowID := range cleanedRows {
			we.lruCacheManager.DeleteRowCache(rowID)
		}
	}
}

func (we *WorkflowExecutor) failCancelledDeferredBatches(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	collector *deferredBatchCollector,
) {
	if collector == nil || workflowMsg == nil || workflowMsg.EventPayload == nil {
		return
	}
	const cancelErrMsg = "Job was cancelled by user"
	saveCtx, cancelSave := detachedSaveContext(ctx)
	defer cancelSave()

	for _, colID := range collector.columnOrder {
		_, items := collector.snapshot(colID)
		if len(items) == 0 {
			continue
		}
		updatedRowIDs := make([]string, 0, len(items))
		for _, item := range items {
			we.saveCellAndNotify(saveCtx, workflowMsg.EventPayload.TableInstanceID, item.RowID, colID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, cancelErrMsg, nil)
			updatedRowIDs = append(updatedRowIDs, item.RowID)
		}
		if len(updatedRowIDs) > 0 {
			we.publishRowUpdatedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, updatedRowIDs)
		}
	}
}

func detachedSaveContext(ctx context.Context) (context.Context, context.CancelFunc) {
	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	return context.WithTimeout(baseCtx, 10*time.Second)
}

func (we *WorkflowExecutor) credentialsHelper(logger *clients.Logger) *engines.CredentialsHelper {
	if we != nil && we.engineFactory != nil {
		if procEngine := we.engineFactory.ProcessorEngine(); procEngine != nil {
			if helper := procEngine.CredentialsHelper(); helper != nil {
				return helper
			}
		}
	}
	var dm data.Manager
	if we != nil {
		dm = we.dataManager
	}
	return engines.NewCredentialsHelper(dm, nil, logger, nil)
}

// defaultBatchOutputFunc resolves the concrete OutputBatchFunc for a deferred batch column.
// For Salesforce SObject Collections proxy actions backed by Composio, it dispatches each chunk
// in a single proxy request and fans out per-row outcomes via MapSalesforceCollectionsResponse.
// For other batch-eligible columns, it executes each row in the chunk via executeColumn.
func (we *WorkflowExecutor) defaultBatchOutputFunc(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	jobCache *entities.JobCache,
	node *entities.Node,
) (OutputBatchFunc, error) {
	if node == nil || node.ColumnConfig == nil {
		return nil, fmt.Errorf("batch output node %v missing column config", node)
	}

	// Check if this column is a Composio Salesforce Collections proxy batch action.
	if node.ColumnConfig.ActionID != "" && we.dataManager != nil {
		actionReg, err := we.dataManager.GetActionRegistryFromDB(ctx, node.ColumnConfig.ActionID)
		if err == nil && actionReg != nil && actionReg.ActionConfig != nil && *actionReg.ActionConfig != "" {
			var actionCfg map[string]any
			if json.Unmarshal([]byte(*actionReg.ActionConfig), &actionCfg) == nil {
				provider, _ := actionCfg["provider"].(string)
				mode, _ := actionCfg["mode"].(string)
				endpoint, _ := actionCfg["endpoint"].(string)
				if strings.EqualFold(strings.TrimSpace(provider), "composio") &&
					strings.EqualFold(strings.TrimSpace(mode), "proxy") &&
					strings.Contains(endpoint, "/composite/sobjects") {
					method, _ := actionCfg["method"].(string)
					sobjectType, _ := actionCfg["sobject_type"].(string)
					workspaceID := ""
					if workflowMsg != nil && workflowMsg.EventPayload != nil {
						workspaceID = workflowMsg.EventPayload.WorkspaceID
					}
					if workspaceID == "" && jobCache != nil {
						workspaceID = jobCache.WorkspaceID
					}
					workspaceID = strings.TrimSpace(workspaceID)
					if workspaceID == "" {
						return nil, fmt.Errorf("composio connection %s requires workspace_id", node.ColumnConfig.AccountID)
					}

					accountID := strings.TrimSpace(node.ColumnConfig.AccountID)
					if accountID == "" {
						return nil, fmt.Errorf("composio batch action %s requires account_id", node.ColumnConfig.ActionID)
					}

					if strings.TrimSpace(actionReg.PackageID) == "" {
						return nil, fmt.Errorf("composio action %s is missing package_id", node.ColumnConfig.ActionID)
					}
					actionPkg, err := we.dataManager.GetActionPackageFromDB(ctx, actionReg.PackageID)
					if err != nil {
						return nil, fmt.Errorf("failed to get action package %s: %w", actionReg.PackageID, err)
					}
					if actionPkg == nil {
						return nil, fmt.Errorf("action package %s not found", actionReg.PackageID)
					}

					logger := we.logger
					if logger == nil {
						logger = clients.NewLogger(&entities.Config{LogLevel: "error"})
					}
					_, authConfig, err := utils.ParseActionAndAuthConfig(ctx, logger, nil, actionPkg.AuthConfig)
					if err != nil {
						return nil, err
					}
					pkgAuthType := strings.TrimSpace(utils.GetString(authConfig, "type"))
					if pkgAuthType == "" {
						pkgAuthType = strings.TrimSpace(utils.GetString(authConfig, "auth_type"))
					}
					if !strings.EqualFold(pkgAuthType, "composio") {
						return nil, fmt.Errorf("action package %s has unsupported auth_type %q for composio batch", actionReg.PackageID, pkgAuthType)
					}

					pkgToolkit := strings.TrimSpace(utils.GetString(authConfig, "toolkit"))
					actionToolkit, _ := actionCfg["toolkit"].(string)
					actionToolkit = strings.TrimSpace(actionToolkit)
					if pkgToolkit != "" && actionToolkit != "" && !strings.EqualFold(pkgToolkit, actionToolkit) {
						return nil, fmt.Errorf("action %s toolkit %q does not match package toolkit %q", node.ColumnConfig.ActionID, actionToolkit, pkgToolkit)
					}
					if pkgToolkit == "" && actionToolkit != "" {
						if authConfig == nil {
							authConfig = make(map[string]interface{})
						}
						authConfig["toolkit"] = actionToolkit
					}

					creds, err := we.credentialsHelper(logger).GetCredentials(ctx, workspaceID, accountID, actionReg.PackageID, "composio", authConfig)
					if err != nil {
						return nil, err
					}
					if creds == nil {
						return nil, fmt.Errorf("composio connection %s is not available in workspace %s", accountID, workspaceID)
					}
					connID := strings.TrimSpace(utils.GetString(creds, "composio_connected_account_id"))
					if connID == "" {
						return nil, fmt.Errorf("composio connection %s missing composio_connected_account_id", accountID)
					}

					var compExec = we.engineFactory.ComposioExecutor()
					procEngine := we.engineFactory.ProcessorEngine()
					return func(batchCtx context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
						// One outbound call per chunk: same limiter as the column engine path.
						if err := procEngine.WaitComposioPermission(batchCtx, node.ColumnConfig.ActionID, actionReg, workspaceID, connID); err != nil {
							return nil, err
						}
						res, err := ExecuteSalesforceCollectionsBatch(batchCtx, compExec, workspaceID, connID, endpoint, method, sobjectType, chunk)
						procEngine.NoteComposioError(node.ColumnConfig.ActionID, actionReg, workspaceID, connID, err)
						return res, err
					}, nil
				}
			}
		}
	}

	// Generic fallback: execute each row in the chunk through the column's engine.
	var col *entities.TableColumn
	if jobCache != nil {
		col = jobCache.Columns[node.ID]
	}
	return func(batchCtx context.Context, chunk []BatchOutputItem) ([]BatchOutputResult, error) {
		out := make([]BatchOutputResult, 0, len(chunk))
		for idx, item := range chunk {
			if col == nil {
				out = append(out, BatchOutputResult{RowID: item.RowID, Err: fmt.Errorf("column %s not found in job cache", node.ID)})
				continue
			}
			res, err := we.executeColumn(batchCtx, workflowMsg, col, item.RowID, idx)
			if err != nil {
				out = append(out, BatchOutputResult{RowID: item.RowID, Err: err})
				continue
			}
			if res != nil && res.Error != nil {
				out = append(out, BatchOutputResult{RowID: item.RowID, Err: res.Error})
				continue
			}
			var val any
			if res != nil {
				val = res.Value
			}
			out = append(out, BatchOutputResult{RowID: item.RowID, Data: val})
		}
		return out, nil
	}, nil
}

// redactedErr is err for a log line. A cell or row error can end in a provider's reply, and a
// 401 or 403 reply can quote the key that was sent.
func redactedErr(err error) error {
	return errors.New(redact.Error(err.Error(), 500))
}

// jobErrorWrappers are the prefixes this package puts in front of an engine's message on
// the way to a job error.
var jobErrorWrappers = []string{
	"datasource execution failed: ",
	"failed to execute datasource API: ",
	"datasource engine execution failed: ",
}

// jobErrorMarkers are the engine messages the converter knows only at the start of the text.
var jobErrorMarkers = []string{
	data.RichAPINotConnectedPrefix,
	data.RichAPIInvalidKeyPrefix,
	data.RichAPIActionForbiddenPrefix,
	"richapi_insufficient_credits",
	"Partial import saved ",
}

// unwrapJobError returns the engine's own message when it is one the converter has a fixed
// answer for. Any other message keeps its wrappers: their "failed to" is what makes the
// converter treat an unknown error as technical instead of showing it as written, and an
// unknown engine error can carry a provider reply ("apify chunk HTTP 500: <body>").
func unwrapJobError(msg string) string {
	bare := msg
	for trimmed := true; trimmed; {
		trimmed = false
		for _, wrapper := range jobErrorWrappers {
			if rest, ok := strings.CutPrefix(bare, wrapper); ok {
				bare, trimmed = rest, true
			}
		}
	}
	for _, marker := range jobErrorMarkers {
		if strings.HasPrefix(bare, marker) {
			return bare
		}
	}
	return msg
}

// terminateWorkflow consolidates the common workflow termination flow: update job status,
// update table instance status, send scheduled notification, and track PostHog event.
// This replaces 3 near-identical ~30-line blocks that previously handled column fetch failure,
// no-columns, and no-rows termination. Accepts jobStatus/tableStatus to support both
// failure (JobStatusFailed) and completion (JobStatusCompleted) flows.
func (we *WorkflowExecutor) terminateWorkflow(ctx context.Context, workflowMsg *entities.WorkflowMessage, jobStatus string, tableStatus string, errorMsg *string, triggerType string, jobStartTime time.Time) {
	// Job errors are stored, streamed and shown to users: never let a raw provider reply
	// reach them. Full detail stays in the (redacted) log line.
	if errorMsg != nil && jobStatus == entities.JobStatusFailed {
		we.logger.WithFields(ctx, map[string]any{"job_id": workflowMsg.EventPayload.JobId, "error": redact.Error(*errorMsg, 500)}).Error("Job failed")
		friendly := data.ConvertErrorToUserFriendly(unwrapJobError(*errorMsg))
		errorMsg = &friendly
	}
	saveCtx, cancelSave := detachedSaveContext(ctx)
	defer cancelSave()
	completedTime := time.Now()
	jobDuration := time.Since(jobStartTime).Seconds()
	totalCredits := we.getTotalCreditsUsedForJob(saveCtx, workflowMsg.EventPayload.JobId)

	// Record metrics based on job status
	switch jobStatus {
	case entities.JobStatusFailed:
		we.metricsClient.RecordJobFailed(jobDuration)
	case entities.JobStatusCompleted:
		we.metricsClient.RecordJobCompleted(jobDuration)
	}

	var resultSummary map[string]interface{}
	if errorMsg != nil {
		resultSummary = map[string]interface{}{"error": *errorMsg}
	}
	if updateErr := we.updateJobStatus(saveCtx, workflowMsg.EventPayload.JobId, jobStatus, nil, &completedTime, errorMsg, resultSummary, 0, totalCredits, nil); errors.Is(updateErr, entities.ErrJobStatusChanged) {
		// Another path (a cancel, the lost-job sweep) already ended the job and notified everyone.
		we.logger.WithFields(saveCtx, map[string]any{"job_id": workflowMsg.EventPayload.JobId, "status": jobStatus}).Info("Job was ended by another writer; keeping its status")
		return
	} else if updateErr != nil {
		we.logger.WithError(saveCtx, updateErr).Error("Failed to update job status to " + jobStatus)
	}
	// Notify frontend via SSE that the job reached a terminal state.
	// Use a detached context with a short timeout so this best-effort notification
	// is less likely to be dropped if the parent context is already cancelled.
	go func(tableInstanceID, jobID, status string, errMsg *string) {
		publishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		we.publishJobStatusEvent(publishCtx, tableInstanceID, jobID, status, errMsg)
	}(workflowMsg.EventPayload.TableInstanceID, workflowMsg.EventPayload.JobId, jobStatus, errorMsg)
	if updateErr := we.dataManager.UpdateTableInstanceStatus(saveCtx, workflowMsg.EventPayload.TableInstanceID, tableStatus); updateErr != nil {
		we.logger.WithError(saveCtx, updateErr).Error("Failed to update table instance status to " + tableStatus)
	}
	if workflowMsg.EventPayload.SchedulerId != nil && *workflowMsg.EventPayload.SchedulerId != "" {
		we.sendScheduledJobNotification(saveCtx, *workflowMsg.EventPayload.SchedulerId, workflowMsg.EventPayload.UserID, workflowMsg.EventPayload.JobId, jobStatus)
	}

	// Publish table completion event for early-termination paths (no rows processed).
	terminateErrMsg := ""
	if errorMsg != nil {
		terminateErrMsg = *errorMsg
	}
	go we.publishTableCompletionEvent(
		context.Background(),
		workflowMsg.EventPayload.JobId,
		workflowMsg.EventPayload.TableInstanceID,
		"", // table name unavailable at early termination
		workflowMsg.EventPayload.OrganizationID,
		workflowMsg.EventPayload.WorkspaceID,
		workflowMsg.EventPayload.UserID,
		workflowMsg.EventPayload.AgentGrantID,
		workflowMsg.EventPayload.SchedulerId,
		jobStatus,
		0, 0, 0,
		terminateErrMsg,
	)

	if jobStatus == entities.JobStatusFailed && errorMsg != nil {
		go func() {
			if err := we.TrackJobFailed(context.Background(), workflowMsg.EventPayload.UserID, workflowMsg.EventPayload.WorkspaceID,
				workflowMsg.EventPayload.JobId, workflowMsg.EventPayload.TableInstanceID, triggerType,
				*errorMsg, len(workflowMsg.EventPayload.RowIDs), 0, totalCredits); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"job_id":            workflowMsg.EventPayload.JobId,
					"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
				}).Warn("Failed to track job failed event")
			}
		}()
	}
}

// cancelPollInterval bounds how often a running job re-reads its status from the DB.
const cancelPollInterval = 5 * time.Second

// isJobCancelled reports whether a job has been cancelled. The Redis pub/sub signal is
// fire-and-forget (lost if this pod was not subscribed at that moment), so it also
// re-reads the job status from the DB at most once per cancelPollInterval.
func (we *WorkflowExecutor) isJobCancelled(ctx context.Context, jobID string) bool {
	if _, ok := we.cancelledJobs.Load(jobID); ok {
		return true
	}
	v, _ := we.cancelPolledAt.LoadOrStore(jobID, new(atomic.Int64))
	last := v.(*atomic.Int64)
	prev := last.Load()
	now := time.Now().UnixNano()
	if now-prev < int64(cancelPollInterval) || !last.CompareAndSwap(prev, now) {
		return false
	}
	return we.jobCancelledInDB(ctx, jobID)
}

var errProviderCallStopped = errors.New("provider call stopped before execution")

// checkProviderJob reads persisted job state before an external call. A missed
// cancellation signal cannot let a cancelled job start another provider call.
func (we *WorkflowExecutor) checkProviderJob(ctx context.Context, jobID string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", errProviderCallStopped, err)
	}
	if _, runningHere := we.jobCancels.Load(jobID); !runningHere {
		return nil
	}
	status, err := we.dataManager.GetJobQueueStatus(ctx, jobID)
	if err != nil {
		return fmt.Errorf("%w: read job status: %w", errProviderCallStopped, err)
	}
	switch status {
	case entities.JobStatusCancelled, entities.JobStatusFailed, entities.JobStatusCompleted:
		we.cancelJob(jobID)
		return fmt.Errorf("%w: %w", errProviderCallStopped, context.Canceled)
	}
	return nil
}

// jobCancelledInDB reads the job status from the DB and records in cancelledJobs a job that
// reached any terminal status.
func (we *WorkflowExecutor) jobCancelledInDB(ctx context.Context, jobID string) bool {
	status, err := we.dataManager.GetJobQueueStatus(ctx, jobID)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{"job_id": jobID}).Warn("Failed to check job cancellation status")
		return false
	}
	// Any terminal status stops the job, not only a cancel: the lost-job sweep may have failed it.
	switch status {
	case entities.JobStatusCancelled, entities.JobStatusFailed, entities.JobStatusCompleted:
		we.cancelJob(jobID)
		return true
	}
	return false
}

func (we *WorkflowExecutor) getTotalCreditsUsedForJob(ctx context.Context, jobID string) int {
	totalCredits, err := we.dataManager.GetTotalCreditsUsedByJobID(ctx, jobID)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id": jobID,
		}).Warn("Failed to calculate total credits used for job")
		return 0
	}

	return totalCredits
}

// updateJobStatus updates the job queue status and related fields
func (we *WorkflowExecutor) updateJobStatus(
	ctx context.Context,
	jobID string,
	status string,
	startedAt *time.Time,
	completedAt *time.Time,
	errorMessage *string,
	resultSummary map[string]interface{},
	actualRowsProcessed int,
	actualCreditsUsed int,
	lastProcessedRowID *string,
) error {
	// Convert resultSummary to JSON string
	var resultSummaryJSON *string
	if resultSummary != nil {
		summaryBytes, err := json.Marshal(resultSummary)
		if err != nil {
			we.logger.WithError(ctx, err).Error("Failed to marshal result summary")
			return fmt.Errorf("failed to marshal result summary: %w", err)
		}
		summaryStr := string(summaryBytes)
		resultSummaryJSON = &summaryStr
	}

	// Create job update with only the fields we want to update
	// Pass by value (not pointer) to prevent data races in concurrent scenarios
	job := entities.JobQueue{
		ID:                  jobID,
		Status:              status,
		StartedAt:           startedAt,
		CompletedAt:         completedAt,
		ErrorMessage:        errorMessage,
		ResultSummary:       resultSummaryJSON,
		ActualRowsProcessed: actualRowsProcessed,
		ActualCreditsUsed:   actualCreditsUsed,
		LastProcessedRowID:  lastProcessedRowID,
	}

	if err := we.dataManager.UpdateJobQueue(ctx, job); err != nil {
		return fmt.Errorf("failed to update job queue: %w", err)
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"job_id": jobID,
		"status": status,
	}).Info("Updated job status")

	return nil
}
