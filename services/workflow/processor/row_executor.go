package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ohler55/ojg/jp"
	pkgformula "github.com/texauhq/texau-v3-workflows/pkg/formula"
	"github.com/texauhq/texau-v3-workflows/pkg/semantic_formatter"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/prerequisites"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// isTerminalFailureStatus returns true if the cell status indicates a terminal failure
// that should cause child columns to be updated to idle status.
// Centralised here so that adding a new terminal status only requires a single change.
func isTerminalFailureStatus(status string) bool {
	return status == entities.CellStatusFailed ||
		status == entities.CellStatusConditionNotMet ||
		status == entities.CellStatusValidationFailed ||
		status == entities.CellStatusNotFound ||
		// An engine skip (for example a required input that is empty) fills no child either.
		status == entities.CellStatusSkipped
}

func parseCreditsConsumed(metadata map[string]interface{}) (int, bool) {
	if metadata == nil {
		return 0, false
	}

	switch credits := metadata["credits_consumed"].(type) {
	case int:
		return credits, true
	case int64:
		return int(credits), true
	case float64:
		return int(math.Round(credits)), true
	default:
		return 0, false
	}
}

// executeRow executes all columns for a single row.
// rowCells is the pre-extracted cell map for this row (may be nil if batch preload
// failed upstream, in which case a per-row DB query is used as fallback).
// A non-nil but empty rowCells means the preload succeeded but the row had no
// prior cells (e.g. a brand-new row) — the DB fallback is still skipped.
func (we *WorkflowExecutor) executeRow(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	jobCache *entities.JobCache,
	rowID string,
	rowIndex int,
	rowCells map[string]*entities.CellData,
) error {
	return we.executeRowColumns(ctx, workflowMsg, jobCache, rowID, rowIndex, rowCells, jobCache.ColumnSequence)
}

// executeRowColumns is executeRow limited to the columns in sequence. Rows created by a
// list column run with only the columns after it (see runExpandedRows).
func (we *WorkflowExecutor) executeRowColumns(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	jobCache *entities.JobCache,
	rowID string,
	rowIndex int,
	rowCells map[string]*entities.CellData,
	sequence []string,
) error {
	// Start tracing span for row execution
	spanCtx, span := we.startRowExecutionSpan(ctx, rowID, rowIndex, len(sequence))
	defer we.endSpan(span)
	ctx = spanCtx

	// Initialize row cache for this row
	we.getOrCreateRowCache(rowID)

	var existingRowCells map[string]*entities.CellData
	if rowCells != nil {
		// Use batch-preloaded data — zero additional DB calls.
		// Caller already extracted and deleted this row's slice from the shared
		// preloadMap so the map shrinks as rows are dispatched (Option A memory fix).
		existingRowCells = rowCells
	} else {
		// Fallback: individual query (batch preload failed upstream)
		var errPreload error
		existingRowCells, errPreload = we.dataManager.GetCellsByRow(ctx, rowID, []string{"id", "rowId", "columnId", "jobId", "processingStatus", "queuedFromStatus", "valueText", "valueNumber", "valueBoolean", "valueDate", "valueJson", "rowResponse", "errorMessage", "userErrorMessage", "validationError", "waterfallSuccessfulProviderId", "waterfallExecutionLog", "waterfallAttempts", "inputHash", "isManualOverride", "isStale"})
		if errPreload != nil {
			we.logger.WithError(ctx, errPreload).WithFields(map[string]interface{}{
				"row_id": rowID,
			}).Warn("Failed to pre-load existing cells for row")
		}
	}
	for columnID, cell := range existingRowCells {
		if cell != nil {
			we.lruCacheManager.SetColumnCache(rowID, columnID, &entities.ColumnCacheEntry{
				CellData: cell,
				Value:    cell.Value,
			})
		}
	}
	we.logger.WithFields(ctx, map[string]interface{}{
		"row_id":          rowID,
		"cells_preloaded": len(existingRowCells),
	}).Debug("Pre-loaded existing cells for row into cache")

	// Build parent-provider mapping upfront
	// Maps parent column ID to its provider column IDs
	parentToProviders := make(map[string][]string)
	// Maps parent column ID to map of provider column IDs that have been executed
	parentExecutedProviders := make(map[string]map[string]bool)
	// Maps parent column ID to parent column object
	parentColumns := make(map[string]*entities.TableColumn)
	// Track which parents have been executed to skip them if encountered later.
	executedParents := make(map[string]bool)
	var rowScheduledRetry bool

	// Build the parent-provider mapping in two passes to handle any column ordering
	// First pass: collect all waterfall parent columns
	for _, column := range jobCache.Columns {
		if column.IsWaterfallParent() {
			parentColumns[column.ID] = column
			parentToProviders[column.ID] = []string{}
			parentExecutedProviders[column.ID] = make(map[string]bool)
		}
	}

	// Second pass: map provider columns to their parents
	for _, column := range jobCache.Columns {
		if column.IsWaterfallProvider() {
			parentID := *column.ParentColumnID
			if _, exists := parentToProviders[parentID]; exists {
				parentToProviders[parentID] = append(parentToProviders[parentID], column.ID)
			}
		}
	}

	// Second pass: collect multi-output waterfall child column IDs AND waterfall template IDs per group.
	// Child columns of waterfall parents have ParentColumnID matching a waterfall parent and no WaterfallGroupID.
	// A non-empty entry signals multi-output waterfall without any DB fetch.
	waterfallParentChildren := make(map[string][]string) // parentID → child column IDs
	waterfallGroupTemplateIDs := make(map[string]string) // groupID  → WaterfallTemplateID
	for _, column := range jobCache.Columns {
		if column.ParentColumnID != nil && *column.ParentColumnID != "" &&
			(column.WaterfallGroupID == nil || *column.WaterfallGroupID == "") {
			parentID := *column.ParentColumnID
			if _, isWaterfallParent := parentColumns[parentID]; isWaterfallParent {
				waterfallParentChildren[parentID] = append(waterfallParentChildren[parentID], column.ID)
			}
		}
		// Extract WaterfallTemplateID from the first provider column seen per group.
		if column.IsWaterfallProvider() && column.WaterfallGroupID != nil && *column.WaterfallGroupID != "" {
			groupID := *column.WaterfallGroupID
			if _, already := waterfallGroupTemplateIDs[groupID]; !already {
				templateID := ""
				if column.ColumnConfig != nil && *column.ColumnConfig != "" {
					var cfg entities.ColumnConfig
					if err := json.Unmarshal([]byte(*column.ColumnConfig), &cfg); err == nil {
						templateID = cfg.WaterfallTemplateID
					}
				}
				if templateID == "" && column.ProcessorConfig != nil && *column.ProcessorConfig != "" {
					var cfg entities.ColumnConfig
					if err := json.Unmarshal([]byte(*column.ProcessorConfig), &cfg); err == nil {
						templateID = cfg.WaterfallTemplateID
					}
				}
				if templateID != "" {
					waterfallGroupTemplateIDs[groupID] = templateID
				}
			}
		}
	}
	// loadedWaterfallTemplates is populated lazily during execution to avoid redundant DB calls.
	loadedWaterfallTemplates := make(map[string]*entities.WaterfallTemplate)
	// loadedActionOutputPathMaps caches actionID -> (field_name -> outputPath) to avoid repeated DB/schema parsing.
	loadedActionOutputPathMaps := make(map[string]map[string]string)

	// Track waterfall parent columns to execute at the end (for any that weren't executed during the loop)
	var waterfallParentColumns []*entities.TableColumn

	// Track waterfall groups and their successful providers
	waterfallSuccessfulProviders := make(map[string]bool) // map[waterfallGroupID]hasSuccessfulProvider

	// Hydrate waterfall provider state from already-completed cells of this job (re-drive)
	// so downstream providers do not re-run or mis-evaluate.
	for _, column := range jobCache.Columns {
		if !column.IsWaterfallProvider() || !cellAlreadyCompletedForJob(workflowMsg.EventPayload.JobId, column, existingRowCells) {
			continue
		}
		if column.ParentColumnID != nil {
			if executed, ok := parentExecutedProviders[*column.ParentColumnID]; ok {
				executed[column.ID] = true
			}
		}
		cell := existingRowCells[column.ID]
		if cell == nil || cell.ProcessingStatus != entities.CellStatusCompleted || cell.Value == nil || cell.Value == "" {
			continue
		}
		if column.WaterfallGroupID != nil && *column.WaterfallGroupID != "" {
			actionID := ""
			if column.ActionID != nil {
				actionID = *column.ActionID
			}
			res := &utils.ExecutionResult{Value: cell.Value}
			if cell.RowResponse != nil && *cell.RowResponse != "" {
				res.Metadata = map[string]interface{}{"raw_response": *cell.RowResponse}
			}
			if we.meetsCompletionThreshold(ctx, res, actionID, *column.WaterfallGroupID, waterfallGroupTemplateIDs, loadedWaterfallTemplates, loadedActionOutputPathMaps) {
				waterfallSuccessfulProviders[*column.WaterfallGroupID] = true
			}
		}
	}

	// Track which waterfall parents have already been saved as "processing".
	// This prevents duplicate DB writes when the parent is encountered in the deferred path
	// (row run: parent appears before providers) AND avoids the gap in column/cell runs where
	// providers appear before the parent in the sequence (filterColumnsByDependencies ordering),
	// so the parent never hits the deferred path and would otherwise stay in its old status
	// until executeWaterfallParent writes the final result.
	parentSetToProcessing := make(map[string]bool)

	// Execute columns in sequence using job cache's column sequence
	for _, columnID := range sequence {
		if ctx.Err() != nil {
			saveCtx, cancelSave := detachedSaveContext(ctx)
			we.failCancelledWaterfallParents(saveCtx, workflowMsg, rowID, parentColumns, parentSetToProcessing, executedParents, waterfallParentChildren)
			cancelSave()
			return ctx.Err()
		}
		column := jobCache.Columns[columnID]

		// Skip datasource columns and their children during row-level execution
		// Data source columns can ONLY execute in column-level mode
		if !workflowMsg.EventPayload.IsColumnLevelExecution() {
			if column.ColumnType == "datasource" {
				we.logger.WithFields(ctx, map[string]interface{}{
					"column_id":   column.ID,
					"column_name": column.ColumnName,
				}).Info("Skipping datasource column in row-level execution")
				// Cell already pre-loaded into cache by GetCellsByRow - no need to load again
				continue
			}

			// Skip child columns of datasource columns in row-level execution
			if column.ParentColumnID != nil && *column.ParentColumnID != "" {
				parentCol, parentExists := jobCache.Columns[*column.ParentColumnID]
				if parentExists && parentCol.ColumnType == "datasource" {
					we.logger.WithFields(ctx, map[string]interface{}{
						"column_id":        column.ID,
						"column_name":      column.ColumnName,
						"parent_column_id": *column.ParentColumnID,
					}).Info("Skipping child of datasource column in row-level execution")
					// Cell already pre-loaded into cache by GetCellsByRow - no need to load again
					continue
				}
			}
		}

		// For static columns, load from cache (pre-loaded by GetCellsByRow) and skip execution.
		// Static columns don't need execution - they already have values from previous runs.
		if column.ColumnType == "static" {
			// PERFORMANCE: Check cache first (should always hit after GetCellsByRow pre-loading)
			entry, exists := we.lruCacheManager.GetColumnCache(rowID, column.ID)
			if !exists || entry == nil || entry.CellData == nil {
				// Fallback to database only if cache miss (rare after pre-loading)
				existingCell, errStatic := we.dataManager.GetCell(ctx, rowID, column.ID)
				if errStatic == nil && existingCell != nil && existingCell.Value != nil {
					we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{
						CellData: existingCell,
						Value:    existingCell.Value,
					})
				}
			}
			continue
		}

		// A row a list column created never runs that list column again ("Run column" or
		// "Run all" listing it would add every result again under it).
		// Its list cell is left as it is.
		if listColumnOf(rowID, jobCache.ExpansionKeys[rowID]) == column.ID {
			continue
		}

		// A run a personal access token caused executes only the columns the backend approved.
		// The sequence is already filtered; this also covers a column added to it later.
		if !workflowMsg.EventPayload.ColumnApproved(column.ID) {
			we.warnNotApproved(ctx, workflowMsg, column.ID, rowID)
			cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusSkipped, nil, AgentColumnNotApprovedMessage, nil)
			we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
			continue
		}

		// A filtered multi-column run leaves cells the filter does not pick as they are.
		if cellFilterSkips(workflowMsg.EventPayload, column, existingRowCells) {
			continue
		}

		// A message that already went out for this row is not sent again when an upstream column re-runs.
		if skipSendOnce(column, existingRowCells[column.ID], workflowMsg.EventPayload) {
			we.logger.WithFields(ctx, map[string]interface{}{
				"row_id":    rowID,
				"column_id": column.ID,
				"reason":    "send_once",
			}).Debug("Skipping send-once column: cell already completed")
			if cell := existingRowCells[column.ID]; cell != nil {
				// Downstream columns read the cache; show the sent cell as completed (memory only).
				we.lruCacheManager.SetColumnCache(rowID, column.ID, sendOnceCacheEntry(cell))
			}
			continue
		}

		// On a re-driven job, skip cells that already reached a terminal state under this jobID
		// so completed work is not re-executed or double-charged.
		if cellAlreadyCompletedForJob(workflowMsg.EventPayload.JobId, column, existingRowCells) {
			// The rows a finished list cell created may not have run before the job stopped.
			we.resumeExpandedRows(ctx, workflowMsg, jobCache, column, rowID, rowIndex)
			continue
		}

		// T24: Manual override lock & pure derived inputHash memoization.
		skipMemo, currentInputHash := we.shouldSkipForMemoizationOrOverride(ctx, workflowMsg, jobCache, rowID, column, existingRowCells)
		if skipMemo {
			if column.IsWaterfallParent() {
				executedParents[column.ID] = true
			}
			continue
		}

		// Check if this is a waterfall parent column (has WaterfallGroupID and ParentColumnID is NULL)
		isWaterfallParent := column.IsWaterfallParent()

		if isWaterfallParent {
			// Check if this parent has already been executed
			if executedParents[column.ID] {
				continue
			}

			// Check if all providers for this parent have been executed
			executedProviders := parentExecutedProviders[column.ID]
			allProviders := parentToProviders[column.ID]

			// Execute parent if all providers have been processed, or if there are no providers
			if len(executedProviders) == len(allProviders) {
				// All providers have been processed (or no providers exist), execute the parent immediately
				we.executeWaterfallParent(ctx, workflowMsg, column, rowID, waterfallParentChildren[column.ID])
				executedParents[column.ID] = true
			} else {
				// Defer waterfall parent columns until all providers are executed
				// Set status to processing now so the UI reflects that this column is waiting for providers
				processingCell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusProcessing, nil, "", nil)
				we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: processingCell, Value: nil})
				parentSetToProcessing[column.ID] = true
				waterfallParentColumns = append(waterfallParentColumns, column)
			}
			continue
		}

		// Check if this is a waterfall provider column
		isWaterfallProvider := column.IsWaterfallProvider()

		// If the waterfall parent is locked by a manual override (or already finalized),
		// skip its providers so they do not execute, spend credits, or overwrite the parent.
		if isWaterfallProvider && column.ParentColumnID != nil {
			parentID := *column.ParentColumnID
			if !executedParents[parentID] && !workflowMsg.EventPayload.ForceRerun {
				if parentCell := existingRowCells[parentID]; parentCell != nil && parentCell.IsManualOverride {
					if parentCol, exists := parentColumns[parentID]; exists {
						we.shouldSkipForMemoizationOrOverride(ctx, workflowMsg, jobCache, rowID, parentCol, existingRowCells)
					}
					executedParents[parentID] = true
				}
			}
			if executedParents[parentID] {
				continue
			}
		}

		// For column/cell runs, filterColumnsByDependencies places providers before the parent in
		// the sequence, so the parent never hits the deferred path above. Pre-set the parent to
		// "processing" when the first provider for it is encountered so the UI reflects the correct
		// state while providers are executing.
		if isWaterfallProvider && !executedParents[*column.ParentColumnID] && !parentSetToProcessing[*column.ParentColumnID] {
			if parentCol, exists := parentColumns[*column.ParentColumnID]; exists {
				preProcessingCell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, parentCol.ID, workflowMsg.EventPayload.JobId, entities.CellStatusProcessing, nil, "", nil)
				we.lruCacheManager.SetColumnCache(rowID, parentCol.ID, &entities.ColumnCacheEntry{CellData: preProcessingCell, Value: nil})
				parentSetToProcessing[parentCol.ID] = true
			}
		}

		// Skip this provider if another provider in the same waterfall group already succeeded
		if isWaterfallProvider {
			if waterfallSuccessfulProviders[*column.WaterfallGroupID] {
				we.logger.WithFields(ctx, map[string]interface{}{
					"column_id":        column.ID,
					"waterfall_group":  *column.WaterfallGroupID,
					"parent_column_id": *column.ParentColumnID,
				}).Info("Skipping waterfall provider - another provider already succeeded")
				cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusSkipped, nil, "waterfall_provider_already_succeeded", nil)
				we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})

				// Mark provider as executed and check if parent should be executed
				we.markProviderExecutedAndCheckParent(ctx, workflowMsg, column.ID, *column.ParentColumnID,
					parentColumns, parentToProviders, parentExecutedProviders, executedParents, rowID, waterfallParentChildren)
				continue
			}
		}

		// Skip regular child columns (not waterfall providers) - parent already populated them
		// Regular child columns have ParentColumnID but NO WaterfallGroupID
		isRegularChildColumn := column.ParentColumnID != nil && *column.ParentColumnID != "" &&
			(column.WaterfallGroupID == nil || *column.WaterfallGroupID == "")
		if isRegularChildColumn {
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":        column.ID,
				"parent_column_id": *column.ParentColumnID,
			}).Debug("Skipping regular child column - parent already populated value")
			continue
		}

		// Parse RunSettings from the appropriate config based on column type
		runSettings := we.parseRunSettings(column)

		// Check dependencies and run conditions
		// This checks that all DependsOn columns have values (default check)
		// and then evaluates custom run conditions if specified
		shouldExecute, blockedStatus, blockedReason := we.evaluateConditionWithDependencies(ctx, runSettings, workflowMsg.EventPayload.JobId, rowID, column)
		if !shouldExecute {
			status := entities.CellStatusConditionNotMet
			reason := "condition_not_met"
			if blockedStatus != "" {
				status = blockedStatus
			}
			if blockedReason != "" {
				reason = blockedReason
			}

			cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, status, nil, reason, nil)
			we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})

			// Update child columns to idle status
			if err := we.updateChildStatusesToIdle(ctx, column, rowID, workflowMsg.EventPayload.JobId); err != nil {
				we.logger.WithError(ctx, err).Warn("Failed to update child statuses to idle")
			}

			// If this is a waterfall provider, mark it as executed and check if parent should be executed
			if isWaterfallProvider {
				we.markProviderExecutedAndCheckParent(ctx, workflowMsg, column.ID, *column.ParentColumnID,
					parentColumns, parentToProviders, parentExecutedProviders, executedParents, rowID, waterfallParentChildren)
			}
			continue
		}

		// Set status to processing before execution
		processingCell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusProcessing, nil, "", nil)
		we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: processingCell, Value: nil})

		// If this end-of-chain output column is deferred for cross-row batch execution,
		// snapshot its resolved input payload now (while row cache is live) and skip per-row execution.
		if rawCollector, ok := we.deferredBatches.Load(workflowMsg.EventPayload.JobId); ok {
			if collector, ok := rawCollector.(*deferredBatchCollector); ok && collector.hasColumn(column.ID) {
				payload, payloadErr := we.buildDeferredBatchRowPayload(rowID, column, jobCache)
				if payloadErr != nil {
					cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, payloadErr.Error(), nil)
					we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
					continue
				}
				collector.enqueue(column.ID, BatchOutputItem{
					RowID:   rowID,
					Payload: payload,
				})
				continue
			}
		}

		// Execute column. A rate-limited column parks its cell; the resume also runs the later
		// columns of this job that read it (they are skipped on this pass).
		colCtx := ratelimit.WithDripDownstream(ctx, func() []string {
			return we.dripDownstream(jobCache, column.ID, func(c *entities.TableColumn) bool {
				return cellFilterSkips(workflowMsg.EventPayload, c, existingRowCells)
			})
		})
		usedPaginatedProcessorMultiOutput := false
		var expandedRowIDs []string
		var result *utils.ExecutionResult
		var err error
		if column.ColumnType == "processor" && !isWaterfallProvider {
			if paginated, paginatedErr := we.isPaginatedProcessorMultiOutputAction(colCtx, column); paginatedErr != nil {
				err = paginatedErr
			} else if paginated {
				usedPaginatedProcessorMultiOutput = true
				result, err = we.executeProcessorMultiOutputPaginated(colCtx, workflowMsg, column, rowID, rowIndex, jobCache)
				if result != nil && result.Metadata != nil {
					expandedRowIDs, _ = result.Metadata[expandedRowIDsMetadataKey].([]string)
					delete(result.Metadata, expandedRowIDsMetadataKey)
				}
			} else {
				result, err = we.executeColumn(colCtx, workflowMsg, column, rowID, rowIndex)
			}
		} else {
			result, err = we.executeColumn(colCtx, workflowMsg, column, rowID, rowIndex)
		}
		if err != nil {
			if errors.Is(err, ratelimit.ErrScheduledRetry) {
				cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusScheduledRetry, nil, "Rate limit reached; scheduled for non-blocking retry", nil)
				we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
				rowScheduledRetry = true
				continue
			}
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				cancelErr := ctx.Err()
				if cancelErr == nil {
					cancelErr = err
				}
				we.persistCancelledCellAndParents(ctx, workflowMsg, rowID, column, entities.CellStatusFailed, "Job was cancelled by user", nil, parentColumns, parentSetToProcessing, executedParents, waterfallParentChildren)
				return cancelErr
			}
			errorMsg := err.Error()
			cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, errorMsg, nil)
			we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})

			// Update child columns to idle status
			if updateErr := we.updateChildStatusesToIdle(ctx, column, rowID, workflowMsg.EventPayload.JobId); updateErr != nil {
				we.logger.WithError(ctx, updateErr).Warn("Failed to update child statuses to idle")
			}

			// Check if this is an auth error (401/403)
			// For waterfall providers, don't fail the row - continue to next provider
			if utils.IsAuthError(errorMsg) {
				if !isWaterfallProvider {
					// Mark job cache with auth error flag
					jobCache.HasAuthError = true

					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":    rowID,
						"column_id": column.ID,
						"error":     redact.Error(errorMsg, 500),
					}).Error("Auth error detected during column execution - failing row")
					return fmt.Errorf("authentication/authorization error in column %s: %w", column.ID, err)
				}
				we.logger.WithFields(ctx, map[string]interface{}{
					"row_id":    rowID,
					"column_id": column.ID,
					"error":     redact.Error(errorMsg, 500),
				}).Warn("Auth error in waterfall provider - continuing to next provider")
			}

			// If this is a waterfall provider, mark it as executed and check if parent should be executed
			if isWaterfallProvider {
				we.markProviderExecutedAndCheckParent(ctx, workflowMsg, column.ID, *column.ParentColumnID,
					parentColumns, parentToProviders, parentExecutedProviders, executedParents, rowID, waterfallParentChildren)
			}
			continue
		}

		// Determine status and error message from result
		status := result.Status
		if status == "" {
			status = entities.CellStatusCompleted // Default to completed if not specified
		}

		errorMsg := ""
		if result.Error != nil {
			if errors.Is(result.Error, context.Canceled) || ctx.Err() != nil {
				cancelErr := ctx.Err()
				if cancelErr == nil {
					cancelErr = result.Error
				}
				cancelStatus := status
				if cancelStatus == "" || errors.Is(result.Error, context.Canceled) {
					cancelStatus = entities.CellStatusFailed
				}
				cancelMsg := result.Error.Error()
				if errors.Is(result.Error, context.Canceled) {
					cancelMsg = "Job was cancelled by user"
				}
				we.persistCancelledCellAndParents(ctx, workflowMsg, rowID, column, cancelStatus, cancelMsg, result.Metadata, parentColumns, parentSetToProcessing, executedParents, waterfallParentChildren)
				return cancelErr
			}
			errorMsg = result.Error.Error()

			// Check if this is an auth error (401/403)
			// For waterfall providers, don't fail the row - continue to next provider
			// A formula error quotes the column name and the cell value, which can read like one.
			if column.ColumnType != "derived" && utils.IsAuthError(errorMsg) {
				if !isWaterfallProvider {
					// Mark job cache with auth error flag
					jobCache.HasAuthError = true

					cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, status, nil, errorMsg, result.Metadata)
					we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})

					// Update child columns to idle status
					if isTerminalFailureStatus(status) {
						if updateErr := we.updateChildStatusesToIdle(ctx, column, rowID, workflowMsg.EventPayload.JobId); updateErr != nil {
							we.logger.WithError(ctx, updateErr).Warn("Failed to update child statuses to idle")
						}
					}
					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":    rowID,
						"column_id": column.ID,
						"error":     redact.Error(errorMsg, 500),
					}).Error("Auth error detected in execution result - failing row")
					return fmt.Errorf("authentication/authorization error in column %s: %s", column.ID, errorMsg)
				}
				we.logger.WithFields(ctx, map[string]interface{}{
					"row_id":    rowID,
					"column_id": column.ID,
					"error":     redact.Error(errorMsg, 500),
				}).Warn("Auth error in waterfall provider result - continuing to next provider")
			}
		} else if result.SkipReason != "" {
			errorMsg = result.SkipReason
		}

		// For not_found and failed statuses, don't save the value to valueJson
		// Only save to rowResponse (via metadata)
		var valueToSave any
		if status == entities.CellStatusCompleted {
			// Check if this is a multi-output waterfall provider.
			// A provider is multi-output when its parent has child columns (pre-computed in the
			// second pass as waterfallParentChildren) OR when provider OutputMapping is configured.
			providerOutputMapping := we.extractProviderOutputMapping(column)
			isMultiOutputProvider := isWaterfallProvider &&
				(len(waterfallParentChildren[*column.ParentColumnID]) > 0 || len(providerOutputMapping) > 0)

			if isMultiOutputProvider && result.Metadata != nil {
				// For multi-output waterfall providers, store the full JSON response
				if rawResponse, ok := result.Metadata["raw_response"].(string); ok && rawResponse != "" {
					var fullJSON interface{}
					if jsonErr := json.Unmarshal([]byte(rawResponse), &fullJSON); jsonErr == nil {
						we.logger.WithFields(ctx, map[string]interface{}{
							"column_id": column.ID,
						}).Info("Storing full JSON response for multi-output waterfall provider")
						valueToSave = fullJSON
					} else {
						// If JSON parsing fails, fall back to scalar value
						we.logger.WithError(ctx, jsonErr).WithFields(map[string]interface{}{
							"column_id": column.ID,
						}).Warn("Failed to parse raw_response as JSON for multi-output provider, using scalar value")
						valueToSave = result.Value
					}
				} else {
					// No raw_response in metadata, use scalar value
					valueToSave = result.Value
				}
			} else {
				// Regular column or single-output waterfall provider: use the scalar value
				valueToSave = result.Value
			}
		} else {
			// For not_found/failed, set value to nil so it doesn't get saved to valueJson
			valueToSave = nil
		}

		// Save result with proper status (and inputHash for memoization/staleness tracking)
		saveMeta := result.Metadata
		if status == entities.CellStatusCompleted && currentInputHash != "" {
			copiedMeta := make(map[string]any, len(result.Metadata)+1)
			for k, v := range result.Metadata {
				copiedMeta[k] = v
			}
			copiedMeta["input_hash"] = currentInputHash
			saveMeta = copiedMeta
		}
		cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, status, valueToSave, errorMsg, saveMeta)
		we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: valueToSave})

		// For processor columns with isProcessorMultiOutput:true, expand the API array response
		// into additional rows — the current row gets item[0], new rows are created for item[1..N-1].
		// Run synchronously (not in a goroutine) so all expansion rows are committed before the job
		// completes, matching the datasource expansion pattern.
		if status == entities.CellStatusCompleted && column.ColumnType == "processor" && !isWaterfallProvider {
			if usedPaginatedProcessorMultiOutput {
				if result != nil && result.Metadata != nil {
					if publishSourceRowUpdated, ok := result.Metadata["processor_multi_output_publish_source_row_updated"].(bool); ok && publishSourceRowUpdated {
						we.publishRowUpdatedEvent(ctx, workflowMsg.EventPayload.TableInstanceID, []string{rowID})
					}
				}
			} else if we.isProcessorMultiOutputAction(ctx, column) {
				var expandErr error
				expandedRowIDs, expandErr = we.handleProcessorMultiOutput(ctx, workflowMsg, column, rowID, result)
				if expandErr != nil {
					// Do not leave the list cell completed when its rows were not saved.
					we.logger.WithError(ctx, expandErr).WithFields(map[string]interface{}{
						"column_id": column.ID,
						"row_id":    rowID,
					}).Error("processor multi-output: failed to save list rows")
					status = entities.CellStatusFailed
					cell = we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, status, nil, "The list rows could not be saved. Run the column again.", nil)
					we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell})
				}
			}
		}
		if len(expandedRowIDs) > 0 {
			we.runExpandedRows(ctx, workflowMsg, jobCache, column, rowID, rowIndex, expandedRowIDs)
		}

		// Update child columns to idle status if parent failed
		if isTerminalFailureStatus(status) {
			if err := we.updateChildStatusesToIdle(ctx, column, rowID, workflowMsg.EventPayload.JobId); err != nil {
				we.logger.WithError(ctx, err).Warn("Failed to update child statuses to idle")
			}
		}

		// Per-cell PostHog usage events are disabled: they fired once per row × column and flooded
		// PostHog with repeated events (Formula Column Used, AI Column Used, Enricher Column Used,
		// HTTP Endpoint Used, Sync to CRM Used, Webhook Outgoing Sent) for the same job.
		// if status == entities.CellStatusCompleted && valueToSave != nil {
		// 	go we.trackColumnUsage(context.Background(), workflowMsg, column, result)
		// }

		// Increment ActionRegistry usageCount on first successful run for this column
		if status == entities.CellStatusCompleted && column.ActionID != nil && !column.ActionUsageIncremented {
			go func(colID, actionID string) {
				if err := we.dataManager.MarkColumnActionUsageIncremented(context.Background(), colID, actionID); err != nil {
					we.logger.WithError(context.Background(), err).WithFields(map[string]interface{}{
						"column_id": colID,
						"action_id": actionID,
					}).Warn("Failed to increment action usage count")
				}
			}(column.ID, *column.ActionID)
		}

		// If this is a waterfall provider, mark it as executed and check if parent should be executed
		if isWaterfallProvider {
			parentID := *column.ParentColumnID
			executedProviders, hasExecutedMap := parentExecutedProviders[parentID]
			if hasExecutedMap {
				executedProviders[column.ID] = true

				// If this provider succeeded, check threshold before marking the group as done.
				if result.Value != nil {
					groupID := *column.WaterfallGroupID
					actionID := ""
					if column.ActionID != nil {
						actionID = *column.ActionID
					}
					if we.meetsCompletionThreshold(ctx, result, actionID, groupID, waterfallGroupTemplateIDs, loadedWaterfallTemplates, loadedActionOutputPathMaps) {
						waterfallSuccessfulProviders[groupID] = true
						we.logger.WithFields(ctx, map[string]interface{}{
							"column_id":        column.ID,
							"waterfall_group":  groupID,
							"parent_column_id": *column.ParentColumnID,
						}).Info("Waterfall provider met completion threshold - will skip remaining providers in this group")
					} else {
						we.logger.WithFields(ctx, map[string]interface{}{
							"column_id":        column.ID,
							"waterfall_group":  groupID,
							"parent_column_id": *column.ParentColumnID,
						}).Info("Waterfall provider returned value but is below completion threshold - continuing to next provider")
					}
				}

				// Check if parent should be executed now that this provider is done
				we.checkAndExecuteParentIfReady(ctx, workflowMsg, parentID, parentColumns, parentToProviders,
					parentExecutedProviders, executedParents, rowID, waterfallParentChildren)
			} else {
				// Log error if provider references a non-existent or unregistered parent
				we.logger.WithFields(ctx, map[string]interface{}{
					"provider_column_id":   column.ID,
					"referenced_parent_id": parentID,
					"waterfall_group": func() string {
						if column.WaterfallGroupID != nil {
							return *column.WaterfallGroupID
						}
						return ""
					}(),
				}).Error("Waterfall provider references a non-existent or unregistered parent column. Parent will not be notified of provider execution.")
			}
		}
	}

	// Execute any remaining waterfall parent columns that weren't executed during the loop
	// (in case some providers were skipped or never encountered in the sequence)
	for _, parentColumn := range waterfallParentColumns {
		if ctx.Err() != nil {
			saveCtx, cancelSave := detachedSaveContext(ctx)
			we.failCancelledWaterfallParents(saveCtx, workflowMsg, rowID, parentColumns, parentSetToProcessing, executedParents, waterfallParentChildren)
			cancelSave()
			return ctx.Err()
		}
		if executedParents[parentColumn.ID] {
			continue
		}
		// Always execute the parent at this point - all providers have had their chance to run.
		// If we only call checkAndExecuteParentIfReady, the parent can get stuck in "processing"
		// when provider tracking is incomplete (e.g., provider references non-existent parent,
		// provider execution panicked, or mapping inconsistencies).
		we.executeWaterfallParent(ctx, workflowMsg, parentColumn, rowID, waterfallParentChildren[parentColumn.ID])
		executedParents[parentColumn.ID] = true
	}

	if rowScheduledRetry {
		return ratelimit.ErrScheduledRetry
	}
	return nil
}

// checkAndExecuteParentIfReady checks if all providers for a parent are done and executes the parent if ready
func (we *WorkflowExecutor) checkAndExecuteParentIfReady(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	parentID string,
	parentColumns map[string]*entities.TableColumn,
	parentToProviders map[string][]string,
	parentExecutedProviders map[string]map[string]bool,
	executedParents map[string]bool,
	rowID string,
	waterfallParentChildren map[string][]string,
) {
	if executedParents[parentID] {
		return // Already executed
	}

	executedProviders, hasExecutedMap := parentExecutedProviders[parentID]
	allProviders, hasProvidersList := parentToProviders[parentID]

	if !hasExecutedMap {
		return // Parent not found in executedProviders map
	}
	if !hasProvidersList {
		we.logger.WithFields(ctx, map[string]interface{}{
			"row_id":    rowID,
			"parent_id": parentID,
		}).Warn("parentID found in parentExecutedProviders but missing from parentToProviders")
		return // Defensive: should not happen
	}

	// Execute parent if all providers have been processed (or if there are no providers)
	if len(executedProviders) == len(allProviders) {
		if parentColumn, ok := parentColumns[parentID]; ok {
			we.executeWaterfallParent(ctx, workflowMsg, parentColumn, rowID, waterfallParentChildren[parentID])
			executedParents[parentID] = true
		}
	}
}

// markProviderExecutedAndCheckParent marks a provider as executed and checks if its parent should be executed
func (we *WorkflowExecutor) markProviderExecutedAndCheckParent(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	providerColumnID string,
	parentID string,
	parentColumns map[string]*entities.TableColumn,
	parentToProviders map[string][]string,
	parentExecutedProviders map[string]map[string]bool,
	executedParents map[string]bool,
	rowID string,
	waterfallParentChildren map[string][]string,
) {
	executedProviders, hasExecutedMap := parentExecutedProviders[parentID]
	if !hasExecutedMap {
		return // Parent not found in map
	}

	executedProviders[providerColumnID] = true
	we.checkAndExecuteParentIfReady(ctx, workflowMsg, parentID, parentColumns, parentToProviders, parentExecutedProviders, executedParents, rowID, waterfallParentChildren)
}

// saveCell creates and saves a cell to the database
func (we *WorkflowExecutor) saveCell(
	ctx context.Context,
	rowID string,
	columnID string,
	jobID string,
	status string,
	value any,
	errorMsg string,
	metadata map[string]any,
) *entities.CellData {
	cell := &entities.CellData{
		RowID:            rowID,
		ColumnID:         columnID,
		JobID:            jobID,
		ProcessingStatus: status,
	}

	// Use SetValueInCell to properly populate typed fields
	if err := data.SetValueInCell(cell, value); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"row_id":    rowID,
			"column_id": columnID,
		}).Error("Failed to set value in cell")
	}

	// Extract and store raw response from metadata if available
	if metadata != nil {
		if rawResponse, ok := metadata["raw_response"].(string); ok && rawResponse != "" {
			// RowResponse is a JSONB column — only store if the value is valid JSON.
			// Non-JSON bodies (e.g. "404 page not found" from CDN/nginx) would cause
			// a PostgreSQL "invalid input syntax for type json" error.
			if json.Valid([]byte(rawResponse)) {
				cell.RowResponse = &rawResponse
			} else {
				// Wrap as a JSON string so the raw text is still preserved.
				if b, err := json.Marshal(rawResponse); err == nil {
					s := string(b)
					cell.RowResponse = &s
				}
			}
		}

		// Extract waterfall successful provider ID from metadata
		if providerID, ok := metadata["waterfall_successful_provider_id"].(string); ok && providerID != "" {
			cell.WaterfallSuccessfulProviderID = &providerID
		}

		if inputHash, ok := metadata["input_hash"].(string); ok && inputHash != "" {
			cell.InputHash = &inputHash
		}
	}

	if errorMsg != "" {
		cell.ErrorMessage = &errorMsg
	}

	// Apply formatting and validation based on semantic type before saving, and enforce per-cell payload byte cap.
	// Column metadata is looked up from the job cache (populated during cache creation)
	// instead of calling we.dataManager.GetColumn() per cell, which was an N+1 query problem.
	if jobCache, exists := we.lruCacheManager.GetJobCache(jobID); exists && jobCache != nil {
		if jobCache.MaxCellPayloadBytes > 0 {
			if cell.RowResponse != nil {
				if capped, changed := CapCellPayload(*cell.RowResponse, jobCache.MaxCellPayloadBytes); changed {
					cell.RowResponse = &capped
				}
			}
			if cell.ValueJson != nil {
				if capped, changed := CapCellPayload(*cell.ValueJson, jobCache.MaxCellPayloadBytes); changed {
					cell.ValueJson = &capped
				}
			}
			if cell.ValueText != nil {
				if capped, changed := CapTextPayload(*cell.ValueText, jobCache.MaxCellPayloadBytes); changed {
					cell.ValueText = &capped
				}
			}
		}
		if column, ok := jobCache.Columns[columnID]; ok && column.DataSemanticType != nil && *column.DataSemanticType != "" {
			if cell.ValueText != nil && *cell.ValueText != "" {
				formattedValue, valErr := semantic_formatter.FormatAndValidateCellValue(
					*column.DataSemanticType,
					*cell.ValueText,
					column.SkipFormatting,
				)

				cell.ValueText = &formattedValue

				if valErr != "" {
					cell.ValidationError = &valErr
				} else {
					cell.ValidationError = nil
				}
			}
		}
	}

	saveCtx, cancelSave := detachedSaveContext(ctx)
	defer cancelSave()
	rowVersion, err := we.dataManager.SaveCellResultVersioned(saveCtx, *cell)
	if err != nil {
		we.logger.WithError(saveCtx, err).WithFields(map[string]interface{}{
			"row_id":    rowID,
			"column_id": columnID,
		}).Error("Failed to save cell")
	} else {
		cell.RowVersion = rowVersion
	}

	return cell
}

// saveCellAndNotify saves a cell to the database and publishes a real-time cell_updated
// SSE event so the frontend shows cell-level status changes without waiting for the full
// row to complete.
func (we *WorkflowExecutor) saveCellAndNotify(
	ctx context.Context,
	tableID string,
	rowID string,
	columnID string,
	jobID string,
	status string,
	value any,
	errorMsg string,
	metadata map[string]any,
) *entities.CellData {
	cell := we.saveCell(ctx, rowID, columnID, jobID, status, value, errorMsg, metadata)
	if we.rabbitMQ != nil {
		go we.publishCellUpdatedEvent(context.WithoutCancel(ctx), tableID, cell)
	}
	return cell
}

// updateChildStatusesToIdle updates all child columns of a parent column to idle status
// when the parent column fails or doesn't meet conditions. This ensures child columns
// accurately reflect that the parent did not succeed.
func (we *WorkflowExecutor) updateChildStatusesToIdle(
	ctx context.Context,
	column *entities.TableColumn,
	rowID string,
	jobID string,
) error {
	// Skip waterfall providers - their children are handled by the waterfall parent
	if column.WaterfallGroupID != nil && *column.WaterfallGroupID != "" &&
		column.ParentColumnID != nil && *column.ParentColumnID != "" {
		return nil
	}

	// Parse column config using existing helper (handles errors and uses switch statement)
	columnConfig := we.parseColumnConfig(ctx, column)
	if columnConfig == nil {
		// No config found or parsing failed - not a parent column
		return nil
	}

	// Override with top-level ActionID (highest priority)
	if column.ActionID != nil && *column.ActionID != "" {
		columnConfig.ActionID = *column.ActionID
	}

	// Check if this is a parent column: has action_id, has OutputMapping, not a child column
	hasActionID := columnConfig.ActionID != ""
	isChildColumn := column.ParentColumnID != nil && *column.ParentColumnID != ""
	hasOutputMapping := len(columnConfig.OutputMapping) > 0
	isParentColumn := hasActionID && hasOutputMapping && !isChildColumn

	if !isParentColumn {
		// Not a parent column with children, nothing to update
		return nil
	}

	saveCtx, cancelSave := detachedSaveContext(ctx)
	defer cancelSave()

	// Extract child column IDs from OutputMapping (resolve cross-table refs to plain column IDs)
	childColumnIDs := make([]string, 0, len(columnConfig.OutputMapping))
	for _, rawRef := range columnConfig.OutputMapping {
		if ref, ok := utils.ParseCrossTableRef(rawRef); ok {
			// A column outside the run table's workspace gets no cell.
			if err := we.dataManager.CheckCrossTableTarget(saveCtx, column.TableInstanceID, ref.TableInstanceID, ref.ColumnID); err != nil {
				continue
			}
			childColumnIDs = append(childColumnIDs, ref.ColumnID)
		} else {
			childColumnIDs = append(childColumnIDs, rawRef)
		}
	}

	if len(childColumnIDs) == 0 {
		// No child columns to update
		we.logger.WithFields(saveCtx, map[string]interface{}{
			"parent_column_id": column.ID,
		}).Debug("Parent column has no child columns in OutputMapping")
		return nil
	}

	// Create CellData objects for each child column with idle status
	childCells := make([]entities.CellData, 0, len(childColumnIDs))
	for _, childColumnID := range childColumnIDs {
		childCell := entities.CellData{
			RowID:                 rowID,
			ColumnID:              childColumnID,
			JobID:                 jobID,
			ProcessingStatus:      entities.CellStatusIdle,
			WaterfallExecutionLog: "[]",
			// All value fields are nil/empty (cleared)
			// ErrorMessage is nil (no error message)
		}
		childCells = append(childCells, childCell)
	}

	// Bulk upsert child cells
	if err := we.dataManager.BulkUpsertCells(saveCtx, childCells); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"parent_column_id": column.ID,
			"child_count":      len(childCells),
		}).Error("Failed to bulk upsert child column cells to idle status")
		// Don't fail parent save, just log the error
	} else {
		we.logger.WithFields(ctx, map[string]interface{}{
			"parent_column_id": column.ID,
			"child_count":      len(childCells),
		}).Info("Successfully updated child columns to idle status")

		// Update LRU cache with child values to keep cache in sync with DB
		for i := range childCells {
			we.lruCacheManager.SetColumnCache(rowID, childCells[i].ColumnID, &entities.ColumnCacheEntry{
				CellData: &childCells[i],
				Value:    nil, // Values are cleared
			})
		}
		we.logger.WithFields(ctx, map[string]interface{}{
			"parent_column_id": column.ID,
			"child_count":      len(childCells),
		}).Debug("Updated LRU cache with child column idle status")
	}

	return nil
}

// executeColumn executes a column and returns the execution result
func (we *WorkflowExecutor) executeColumn(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	rowID string,
	rowIndex int,
) (*utils.ExecutionResult, error) {
	return we.executeColumnWithOverrides(ctx, workflowMsg, column, rowID, rowIndex, nil)
}

func (we *WorkflowExecutor) executeColumnWithOverrides(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	rowID string,
	rowIndex int,
	requestMutator func(*utils.ExecutionRequest),
) (*utils.ExecutionResult, error) {
	// Every engine call goes through here: refuse a column the agent run was not approved for.
	// This comes first, so a column outside the approved set is reported as skipped (not
	// approved), never as failed for its config.
	if !workflowMsg.EventPayload.ColumnApproved(column.ID) {
		we.warnNotApproved(ctx, workflowMsg, column.ID, rowID)
		return nil, errAgentColumnNotApproved
	}
	if err := columnConfigKeysError(column); err != nil {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": column.ID,
			"row_id":    rowID,
		}).Warn("Not executing column: config has conflicting keys")
		return utils.NewFailedResult(err), nil
	}

	// Convert TableColumn to Node for engine compatibility
	node := &entities.Node{
		ID:             column.ID,
		Name:           column.ColumnName,
		Type:           column.ColumnType,
		ParentColumnID: column.ParentColumnID,
	}

	// Parse column config using the type-aware parser (switches on column type instead of
	// blindly trying all 4 config fields sequentially, which could silently overwrite).
	node.ColumnConfig = applyColumnConfigOverrides(we.parseColumnConfig(ctx, column), column)
	if node.ColumnConfig == nil {
		node.ColumnConfig = &entities.ColumnConfig{}
	}

	if column.WebhookConfigId != nil && *column.WebhookConfigId != "" {
		node.WebhookID = *column.WebhookConfigId
	}

	// Parse RunSettings from the dedicated RunSettings field
	if column.RunSettings != nil && *column.RunSettings != "" {
		var runSettings entities.RunSettings
		if err := json.Unmarshal([]byte(*column.RunSettings), &runSettings); err == nil {
			node.RunSettings = &runSettings
		}
	}

	// Start engine execution span and metrics tracking
	engineStartTime := time.Now()
	actionID := ""
	if column.ActionID != nil {
		actionID = *column.ActionID
	}

	// Track processor column start if this is a processor column
	isProcessorColumn := column.ColumnType == "processor"
	if isProcessorColumn {
		we.metricsClient.RecordProcessorColumnStarted()
	}

	engineSpanCtx, engineSpan := we.startEngineExecutionSpan(ctx, column.ColumnType, actionID)
	defer we.endSpan(engineSpan)
	ctx = engineSpanCtx

	// Add more attributes to engine span
	we.tracingClient.SetSpanAttribute(engineSpan, "workflow.column_name", column.ColumnName)
	we.tracingClient.SetSpanAttribute(engineSpan, "workflow.row_id", rowID)

	// Get the appropriate engine for this column type
	engine, err := we.engineFactory.GetEngine(column.ColumnType)
	if err != nil {
		we.setSpanError(engineSpan, err)
		return nil, fmt.Errorf("failed to get engine for type %s: %w", column.ColumnType, err)
	}

	// Get job cache from LRU cache manager to access column mapping
	jobCache, _ := we.lruCacheManager.GetJobCache(workflowMsg.EventPayload.JobId)

	// Get row cache from LRU cache manager
	rowCache, _ := we.lruCacheManager.GetRowCache(rowID)
	// If rowCache is nil (e.g. already evicted before deferred batch fallback) or has at most 1 entry
	// (only the current processing column), batch-fetch all cells for this row to avoid individual DB
	// calls during prompt substitution or input mapping resolution.
	if (rowCache == nil || len(rowCache.Columns) <= 1) && we.dataManager != nil {
		dbCells, err := we.dataManager.GetCellsByRow(ctx, rowID, []string{"id", "rowId", "columnId", "jobId", "processingStatus", "queuedFromStatus", "valueText", "valueNumber", "valueBoolean", "valueDate", "valueJson", "rowResponse", "errorMessage", "userErrorMessage", "validationError", "waterfallSuccessfulProviderId", "waterfallExecutionLog", "waterfallAttempts", "inputHash", "isManualOverride", "isStale"})
		if err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"row_id": rowID,
			}).Warn("Failed to batch-fetch cells for row cache preload")
		} else {
			for colID, cell := range dbCells {
				if cell == nil {
					continue
				}
				// Don't overwrite the current column's processing entry
				if rowCache != nil && rowCache.Columns != nil {
					if _, exists := rowCache.Columns[colID]; exists {
						continue
					}
				}
				we.lruCacheManager.SetColumnCache(rowID, colID, &entities.ColumnCacheEntry{
					CellData: cell,
					Value:    cell.Value,
				})
			}
			we.logger.WithFields(ctx, map[string]interface{}{
				"row_id":          rowID,
				"preloaded_cells": len(dbCells),
			}).Debug("Preloaded row cache with batch-fetched cells")
		}
	}

	// Convert rowCache to CellData map for engine
	// Re-read rowCache since we may have just populated it
	rowCache, _ = we.lruCacheManager.GetRowCache(rowID)
	cellDataMap := make(map[string]*entities.CellData)
	if rowCache != nil && rowCache.Columns != nil {
		for colID, entry := range rowCache.Columns {
			if entry != nil && entry.CellData != nil {
				cellDataMap[colID] = entry.CellData
			}
		}
	}

	// Build execution request
	var columnMapping map[string]string
	var jobColumns map[string]*entities.TableColumn
	var workspaceID string
	if jobCache != nil {
		columnMapping = jobCache.ColumnMapping
		jobColumns = jobCache.Columns
		workspaceID = jobCache.WorkspaceID
	}

	// Get ScheduledJobID from EventPayload
	scheduledJobID := ""
	if workflowMsg.EventPayload.SchedulerId != nil {
		scheduledJobID = *workflowMsg.EventPayload.SchedulerId
	}

	var creditAccumulator *int64
	var creditsPerAction map[string]int64
	var creditsPerActionMu *sync.Mutex
	if jobCache != nil {
		creditAccumulator = &jobCache.TotalCreditsUsed
		creditsPerAction = jobCache.CreditsPerAction
		creditsPerActionMu = &jobCache.CreditsPerActionMu
	}

	execRequest := &utils.ExecutionRequest{
		JobID:                  workflowMsg.EventPayload.JobId,
		RowId:                  rowID,
		RowIndex:               rowIndex,                             // Row index for batch API response extraction for datasource
		TotalRows:              len(workflowMsg.EventPayload.RowIDs), // Total rows to process in this job
		OrganizationID:         workflowMsg.EventPayload.OrganizationID,
		WorkspaceID:            workspaceID,
		UserID:                 workflowMsg.EventPayload.UserID,
		TableID:                workflowMsg.EventPayload.TableInstanceID,
		ScheduledJobID:         scheduledJobID,
		IsColumnLevel:          workflowMsg.EventPayload.IsColumnLevelExecution(),
		Node:                   node,
		CellData:               cellDataMap,
		ColumnMapping:          columnMapping, // Pass column mapping for resolving normalized keys to UUIDs
		JobColumns:             jobColumns,
		LRUCacheManager:        we.lruCacheManager,
		DataManager:            we.dataManager, // Pass data manager for lazy-loading missing cell data
		CreditAccumulator:      creditAccumulator,
		CreditsPerAction:       creditsPerAction,
		CreditsPerActionMu:     creditsPerActionMu,
		HopDepth:               workflowMsg.EventPayload.HopDepth,
		PlanTier:               workflowMsg.EventPayload.PlanTier,
		MaxConcurrentJobs:      workflowMsg.EventPayload.MaxConcurrentJobs,
		MonthlyCellRunsLimit:   workflowMsg.EventPayload.MonthlyCellRunsLimit,
		MaxCellPayloadBytes:    workflowMsg.EventPayload.MaxCellPayloadBytes,
		PriorityQueue:          workflowMsg.EventPayload.PriorityQueue,
		AgentRestricted:        workflowMsg.EventPayload.AgentRestricted,
		AgentApprovedColumnIDs: append([]string(nil), workflowMsg.EventPayload.AgentApprovedColumnIDs...),
		AgentGrantID:           workflowMsg.EventPayload.AgentGrantID,
		DripAttempt:            workflowMsg.EventPayload.DripAttempt,
		WorkspaceAIContext:     workflowMsg.EventPayload.WorkspaceAIContext,
	}
	if requestMutator != nil {
		requestMutator(execRequest)
	}

	// Cross-table output references must stay in the run table's workspace. Checked before the
	// engine runs, so an out-of-scope reference costs no provider call and writes nothing.
	if err := utils.CheckCrossTableOutputRefs(ctx, we.dataManager, execRequest.TableID, node.ColumnConfig.OutputMapping); err != nil {
		we.setSpanError(engineSpan, err)
		return utils.NewFailedResult(fmt.Errorf("output mapping: %w", err)), nil
	}

	if column.ColumnType == "processor" || column.ColumnType == "out" || column.ColumnType == "datasource" {
		if err := we.checkProviderJob(ctx, execRequest.JobID); err != nil {
			return nil, err
		}
	}
	result, err := engine.Execute(ctx, execRequest)

	// Calculate execution duration
	executionDuration := time.Since(engineStartTime).Seconds()

	if err != nil {
		we.setSpanError(engineSpan, err)

		// Record metrics for failed execution
		we.metricsClient.RecordColumnExecution(column.ColumnType, false, executionDuration)
		if isProcessorColumn {
			we.metricsClient.RecordProcessorColumnFailed(executionDuration)
		}

		// Record error by type
		we.metricsClient.RecordColumnError(column.ColumnType, "execution_error")

		return nil, fmt.Errorf("engine execution failed: %w", err)
	}

	// Record metrics for successful execution
	we.metricsClient.RecordColumnExecution(column.ColumnType, true, executionDuration)
	if isProcessorColumn {
		we.metricsClient.RecordProcessorColumnCompleted(executionDuration)
	}

	// Add result status to span
	if result != nil {
		we.tracingClient.SetSpanAttribute(engineSpan, "workflow.result_status", result.Status)
		if result.Value != nil {
			we.tracingClient.SetSpanAttribute(engineSpan, "workflow.has_value", true)
		}
	}

	return result, nil
}

type suppressionRankProvider interface {
	IsSuppressed(ctx context.Context, workspaceID, kind, value string) (bool, error)
	RankByGroup(ctx context.Context, tableID, groupColID, groupVal, sortColID, sortVal, rowID, order string) (int, error)
}

// evaluateCondition evaluates RunConditions formula
// If result is true/null/empty → return true (continue execution)
// If result is false → return false (skip execution)
func (we *WorkflowExecutor) evaluateCondition(
	ctx context.Context,
	condition string,
	rowID string,
	jobAndTable ...string,
) bool {
	// Empty condition means always execute
	if condition == "" {
		return true
	}

	// Get row cache from LRU cache manager
	rowCache, exists := we.lruCacheManager.GetRowCache(rowID)
	if !exists || rowCache == nil {
		// If no cache exists, condition cannot be evaluated
		return false
	}

	// Build data and cell metadata maps from rowCache for evaluation
	data := make(map[string]any)
	cellMeta := make(map[string]pkgformula.CellMeta)
	if rowCache.Columns != nil {
		for columnID, entry := range rowCache.Columns {
			if entry == nil || entry.CellData == nil {
				continue
			}
			if entry.CellData.ProcessingStatus == entities.CellStatusCompleted {
				data[columnID] = entry.Value
			}
			meta := pkgformula.CellMeta{Status: entry.CellData.ProcessingStatus}
			if entry.CellData.UserErrorMessage != nil && *entry.CellData.UserErrorMessage != "" {
				meta.Error = *entry.CellData.UserErrorMessage
			} else if entry.CellData.ErrorMessage != nil {
				meta.Error = *entry.CellData.ErrorMessage
			}
			if entry.CellData.WaterfallSuccessfulProviderID != nil {
				meta.Provider = *entry.CellData.WaterfallSuccessfulProviderID
			}
			cellMeta[columnID] = meta
		}
	}

	var opts *prerequisites.EvaluateOptions
	if srp, ok := we.dataManager.(suppressionRankProvider); ok && srp != nil {
		var jobID, tableID, workspaceID string
		if len(jobAndTable) > 0 {
			jobID = jobAndTable[0]
		}
		if len(jobAndTable) > 1 {
			tableID = jobAndTable[1]
		}
		if jobID != "" && we.lruCacheManager != nil {
			if jobCache, jcOK := we.lruCacheManager.GetJobCache(jobID); jcOK && jobCache != nil {
				workspaceID = jobCache.WorkspaceID
			}
		}
		opts = &prerequisites.EvaluateOptions{
			WorkspaceID:     workspaceID,
			TableInstanceID: tableID,
			RowID:           rowID,
			SuppressionChecker: func(c context.Context, wsID, kind, value string) (bool, error) {
				return srp.IsSuppressed(c, wsID, kind, value)
			},
			GroupRankLookup: func(c context.Context, groupColID, groupVal, sortColID, sortVal, order string) (int, error) {
				return srp.RankByGroup(c, tableID, groupColID, groupVal, sortColID, sortVal, rowID, order)
			},
		}
	}

	// Use the condition evaluator with full cell metadata context (STATUS/ERROR/PROVIDER) and per-call options (thread-safe).
	result, err := we.conditionEvaluator.EvaluateConditionWithContextAndOptions(ctx, condition, &pkgformula.EvalContext{
		Values:   data,
		CellMeta: cellMeta,
		RowID:    rowID,
	}, opts)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"condition": condition,
		}).Error("Failed to evaluate condition")
		return false
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"condition": condition,
		"result":    result,
	}).Debug("Condition evaluated")

	return result
}

// multiOutputChildIDs returns the same-table columns named in the output_mapping of column colID.
func (we *WorkflowExecutor) multiOutputChildIDs(ctx context.Context, jobID, colID string) []string {
	jobCache, ok := we.lruCacheManager.GetJobCache(jobID)
	if !ok || jobCache == nil {
		return nil
	}
	col := jobCache.Columns[colID]
	// Same parent test as updateChildStatusesToIdle, which clears children only for action columns.
	if col == nil || col.ActionID == nil || *col.ActionID == "" {
		return nil
	}
	cfg := we.parseColumnConfig(ctx, col)
	if cfg == nil {
		return nil
	}
	var children []string
	for _, ref := range cfg.OutputMapping {
		if jobCache.Columns[ref] != nil && ref != colID {
			children = append(children, ref)
		}
	}
	return children
}

// anyCellHasValue reports whether any of the columns holds a non-empty value on the row,
// reading the cache first and the database second.
func (we *WorkflowExecutor) anyCellHasValue(ctx context.Context, rowID string, colIDs []string) bool {
	for _, id := range colIDs {
		if entry, ok := we.lruCacheManager.GetColumnCache(rowID, id); ok && entry != nil && entry.CellData != nil {
			v := entry.Value
			if v == nil {
				v = entry.CellData.Value
			}
			if !isEmptyDependencyValue(v) {
				return true
			}
			continue
		}
		if cell, err := we.dataManager.GetCell(ctx, rowID, id); err == nil && cell != nil && !isEmptyDependencyValue(cell.Value) {
			return true
		}
	}
	return false
}

// evaluateConditionWithDependencies evaluates RunConditions with dependency check
// First checks that all DependsOn columns have values, then evaluates the condition
func (we *WorkflowExecutor) evaluateConditionWithDependencies(
	ctx context.Context,
	runSettings *entities.RunSettings,
	jobID string,
	rowID string,
	column *entities.TableColumn,
) (bool, string, string) {
	// Step 1: Check that all DependsOn columns and required input_mapping columns have values
	var dependsOn []string
	if runSettings != nil {
		dependsOn = runSettings.DependsOn
	}

	var depsToCheck []string
	var optionalColumnIDs map[string]bool
	if len(dependsOn) > 0 || (column != nil && column.ColumnType == "processor") {
		optionalColumnIDs = we.getOptionalInputMappingColumnIDs(ctx, column)
		extraInputDeps := we.getRequiredInputMappingColumnIDs(ctx, jobID, column, dependsOn, optionalColumnIDs)
		for _, colID := range extraInputDeps {
			delete(optionalColumnIDs, colID)
		}
		depsToCheck = make([]string, 0, len(dependsOn)+len(extraInputDeps))
		depsToCheck = append(depsToCheck, dependsOn...)
		depsToCheck = append(depsToCheck, extraInputDeps...)
	}

	if len(depsToCheck) > 0 {
		// For derived columns, all depends_on columns are implicitly optional —
		// the formula engine handles empty/null inputs itself (COALESCE, IF, CONCAT, etc.).
		// Blocking execution here would prevent valid formulas from running.
		if column != nil && column.ColumnType == "derived" {
			for _, depColumnID := range depsToCheck {
				optionalColumnIDs[depColumnID] = true
			}
			we.logger.WithFields(ctx, map[string]interface{}{
				"row_id":     rowID,
				"depends_on": depsToCheck,
			}).Debug("Derived column: treating all depends_on columns as optional")
		}

		we.logger.WithFields(ctx, map[string]interface{}{
			"row_id":           rowID,
			"depends_on":       depsToCheck,
			"optional_columns": len(optionalColumnIDs),
		}).Debug("Checking DependsOn columns have values before evaluating run conditions")

		// A multi-output parent is satisfied by its child columns: rows a list column creates
		// fill the children and leave the parent empty, and a prompt that reads a child
		// optionally does not need the parent to have succeeded. Required child refs are
		// already in depsToCheck, so they still block.
		outputChildren := make(map[string][]string, len(depsToCheck))
		optionalViaChild := make(map[string]bool)
		for _, depColumnID := range depsToCheck {
			children := we.multiOutputChildIDs(ctx, jobID, depColumnID)
			outputChildren[depColumnID] = children
			for _, childID := range children {
				if optionalColumnIDs[childID] && !optionalColumnIDs[depColumnID] {
					optionalColumnIDs[depColumnID] = true
					optionalViaChild[depColumnID] = true
				}
			}
		}

		for _, depColumnID := range depsToCheck {
			if len(outputChildren[depColumnID]) > 0 {
				// A rate-limited or running parent has not refreshed its children yet, so the
				// reader is skipped rather than run on empty or stale child values.
				if pending, ok := we.lruCacheManager.GetColumnCache(rowID, depColumnID); ok && pending != nil && pending.CellData != nil {
					switch pending.CellData.ProcessingStatus {
					case entities.CellStatusScheduledRetry, entities.CellStatusProcessing:
						return false, entities.CellStatusConditionNotMet, we.dependencySkipReason(jobID, depColumnID, pending.CellData)
					}
				}
				if we.anyCellHasValue(ctx, rowID, outputChildren[depColumnID]) {
					continue
				}
			}
			// Check cache for the dependency column
			entry, exists := we.lruCacheManager.GetColumnCache(rowID, depColumnID)
			if !exists || entry == nil || entry.CellData == nil {
				// Fallback to database
				depCell, err := we.dataManager.GetCell(ctx, rowID, depColumnID)
				if err != nil {
					if optionalColumnIDs[depColumnID] {
						we.logger.WithFields(ctx, map[string]interface{}{
							"row_id":     rowID,
							"dependency": depColumnID,
						}).Debug("DependsOn column missing but optional, allowing")
						continue
					}
					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":     rowID,
						"dependency": depColumnID,
					}).Debug("DependsOn column not found, skipping run condition evaluation")
					return false, entities.CellStatusConditionNotMet, we.dependencySkipReason(jobID, depColumnID, nil)
				}
				if depCell == nil {
					if optionalColumnIDs[depColumnID] {
						we.logger.WithFields(ctx, map[string]interface{}{
							"row_id":     rowID,
							"dependency": depColumnID,
						}).Debug("DependsOn column is nil but optional, allowing")
						continue
					}
					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":     rowID,
						"dependency": depColumnID,
					}).Debug("DependsOn column is nil, skipping run condition evaluation")
					return false, entities.CellStatusConditionNotMet, we.dependencySkipReason(jobID, depColumnID, nil)
				}
				// Add to cache for future use
				we.lruCacheManager.SetColumnCache(rowID, depColumnID, &entities.ColumnCacheEntry{
					CellData: depCell,
					Value:    depCell.Value,
				})
				entry, _ = we.lruCacheManager.GetColumnCache(rowID, depColumnID)
			}

			// Same check for a parent read from the database: optional via its children must
			// not let the reader run before a rate-limited or running parent finishes.
			if optionalViaChild[depColumnID] && entry != nil && entry.CellData != nil {
				switch entry.CellData.ProcessingStatus {
				case entities.CellStatusScheduledRetry, entities.CellStatusProcessing:
					return false, entities.CellStatusConditionNotMet, we.dependencySkipReason(jobID, depColumnID, entry.CellData)
				}
			}

			// If dependency was explicitly skipped, propagate skipped status to dependent column.
			if entry != nil && entry.CellData != nil && entry.CellData.ProcessingStatus == entities.CellStatusSkipped {
				if optionalColumnIDs[depColumnID] {
					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":     rowID,
						"dependency": depColumnID,
					}).Debug("DependsOn column is skipped but optional, allowing")
					continue
				}
				return false, entities.CellStatusSkipped, "skipped because parent column was skipped"
			}

			// If dependency failed or had its own condition not met, treat as missing input.
			if entry != nil && entry.CellData != nil {
				switch entry.CellData.ProcessingStatus {
				case entities.CellStatusFailed, entities.CellStatusValidationFailed, entities.CellStatusConditionNotMet:
					if optionalColumnIDs[depColumnID] {
						we.logger.WithFields(ctx, map[string]interface{}{
							"row_id":     rowID,
							"dependency": depColumnID,
							"status":     entry.CellData.ProcessingStatus,
						}).Debug("Dependency column failed/skipped but optional, allowing")
						continue
					}
					return false, entities.CellStatusConditionNotMet, we.dependencySkipReason(jobID, depColumnID, entry.CellData)
				}
			}

			// Check if dependency column has a value (not null/empty)
			// First check entry.Value, then fallback to entry.CellData.Value
			valueToCheck := entry.Value
			if valueToCheck == nil && entry.CellData != nil {
				valueToCheck = entry.CellData.Value
			}

			if isEmptyDependencyValue(valueToCheck) {
				if optionalColumnIDs[depColumnID] {
					we.logger.WithFields(ctx, map[string]interface{}{
						"row_id":     rowID,
						"dependency": depColumnID,
					}).Debug("DependsOn column has no value but optional, allowing")
					continue
				}
				we.logger.WithFields(ctx, map[string]interface{}{
					"row_id":      rowID,
					"dependency":  depColumnID,
					"entry_value": entry.Value,
					"cell_value": func() any {
						if entry.CellData != nil {
							return entry.CellData.Value
						}
						return nil
					}(),
				}).Debug("DependsOn column has no value, skipping run condition evaluation")
				return false, entities.CellStatusConditionNotMet, we.dependencySkipReason(jobID, depColumnID, entry.CellData)
			}
		}
	}

	// Step 2: Evaluate the custom run condition (if provided)
	if runSettings != nil && runSettings.RunConditions != nil {
		// Check if it's a string (legacy format)
		if condStr, ok := runSettings.RunConditions.(string); ok {
			if condStr == "" {
				return true, "", "" // Empty string means no condition
			}
			var tableID string
			if column != nil {
				tableID = column.TableInstanceID
			}
			if we.evaluateCondition(ctx, condStr, rowID, jobID, tableID) {
				return true, "", ""
			}
			return false, entities.CellStatusConditionNotMet, "run_condition_not_met"
		}

		// Handle AdvancedFilter structure (new format)
		if we.evaluateAdvancedFilterCondition(ctx, runSettings.RunConditions, rowID) {
			return true, "", ""
		}
		return false, entities.CellStatusConditionNotMet, "run_condition_not_met"
	}

	// No run condition specified, proceed with execution
	return true, "", ""
}

// evaluateAdvancedFilterCondition evaluates an AdvancedFilter-style run_conditions
func (we *WorkflowExecutor) evaluateAdvancedFilterCondition(
	ctx context.Context,
	runConditions interface{},
	rowID string,
) bool {
	filterMap, err := utils.ToFilterMap(runConditions)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"row_id": rowID,
		}).Warn("Failed to convert run_conditions to filter map")
		return true // On error, proceed with execution
	}

	// Empty filter means no condition
	if len(filterMap) == 0 {
		return true
	}

	// Build cell data map from row cache
	cellDataMap := make(map[string]interface{})
	rowCache, exists := we.lruCacheManager.GetRowCache(rowID)
	if exists && rowCache != nil && rowCache.Columns != nil {
		for columnID, entry := range rowCache.Columns {
			if entry != nil && entry.CellData != nil {
				if entry.Value != nil {
					cellDataMap[columnID] = entry.Value
				} else {
					cellDataMap[columnID] = entry.CellData.Value
				}
			}
		}
	}

	// Evaluate the filter
	result := utils.EvaluateFilterForRow(filterMap, cellDataMap)

	we.logger.WithFields(ctx, map[string]interface{}{
		"row_id":        rowID,
		"filter_result": result,
	}).Debug("Evaluated advanced filter run_conditions")

	return result
}

// parseRunSettings unmarshals RunSettings from column.RunSettings which is
// populated during cache creation by extractColumnConfigAndRunSettings.
// Previously this function contained 5 duplicate JSON parse+extract blocks (one per column type).
// Now it simply unmarshals the pre-extracted RunSettings field.
func (we *WorkflowExecutor) parseRunSettings(column *entities.TableColumn) *entities.RunSettings {
	if column.RunSettings == nil || *column.RunSettings == "" {
		return nil
	}
	var runSettings entities.RunSettings
	if err := json.Unmarshal([]byte(*column.RunSettings), &runSettings); err != nil {
		return nil
	}
	return &runSettings
}

// extractProviderOutputMapping returns OutputMapping for a provider column by trying
// ColumnConfig first and then ProcessorConfig as fallback.
func (we *WorkflowExecutor) extractProviderOutputMapping(column *entities.TableColumn) map[string]string {
	if column == nil {
		return nil
	}

	if column.ColumnConfig != nil && *column.ColumnConfig != "" {
		var cfg entities.ColumnConfig
		if err := json.Unmarshal([]byte(*column.ColumnConfig), &cfg); err == nil && len(cfg.OutputMapping) > 0 {
			return cfg.OutputMapping
		}
	}

	if column.ProcessorConfig != nil && *column.ProcessorConfig != "" {
		var cfg entities.ColumnConfig
		if err := json.Unmarshal([]byte(*column.ProcessorConfig), &cfg); err == nil && len(cfg.OutputMapping) > 0 {
			return cfg.OutputMapping
		}
	}

	return nil
}

// executeWaterfallParent executes a waterfall parent column by evaluating its COALESCE formula
func (we *WorkflowExecutor) executeWaterfallParent(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	rowID string,
	childColumnIDs []string,
) {
	if !workflowMsg.EventPayload.ColumnApproved(column.ID) {
		we.warnNotApproved(ctx, workflowMsg, column.ID, rowID)
		cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusSkipped, nil, AgentColumnNotApprovedMessage, nil)
		we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
		return
	}
	// Parse the derivedConfig to get the formula
	var derivedConfig map[string]interface{}
	if column.DerivedConfig != nil && *column.DerivedConfig != "" {
		if err := json.Unmarshal([]byte(*column.DerivedConfig), &derivedConfig); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id": column.ID,
			}).Error("Failed to parse derivedConfig for waterfall parent")
			cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, "failed_to_parse_config", nil)
			we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
			return
		}
	}

	formula, ok := derivedConfig["formula"].(string)
	if !ok || formula == "" {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": column.ID,
		}).Error("Waterfall parent missing formula in derivedConfig")
		cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, "missing_formula", nil)
		we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
		return
	}

	// Detect multi-output waterfall: the caller already resolved child column IDs in the
	// second pass, so we can avoid a DB fetch here.
	isMultiOutput := len(childColumnIDs) > 0

	// Set status to processing before execution
	processingCell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusProcessing, nil, "", nil)
	we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: processingCell, Value: nil})

	// Load completion threshold from WaterfallTemplate and build columnID→actionID map.
	completionThreshold := 0
	totalOutputCount := 0
	var aggregatedOutputFields map[string]interface{}
	columnIDToActionID := make(map[string]string)
	loadedActionOutputPathMaps := make(map[string]map[string]string)
	if jobCache, exists := we.lruCacheManager.GetJobCache(workflowMsg.EventPayload.JobId); exists && jobCache != nil {
		templateLoaded := false
		for _, providerID := range extractColumnIDsFromFormula(formula) {
			col, ok := jobCache.Columns[providerID]
			if !ok {
				continue
			}
			// Collect action ID for every provider
			if col.ActionID != nil && *col.ActionID != "" {
				columnIDToActionID[providerID] = *col.ActionID
			}
			// Load template only once (all providers in a group share the same template)
			if !templateLoaded {
				templateID := ""
				if col.ColumnConfig != nil && *col.ColumnConfig != "" {
					var cfg entities.ColumnConfig
					if err := json.Unmarshal([]byte(*col.ColumnConfig), &cfg); err == nil {
						templateID = cfg.WaterfallTemplateID
					}
				}
				if templateID == "" && col.ProcessorConfig != nil && *col.ProcessorConfig != "" {
					var cfg entities.ColumnConfig
					if err := json.Unmarshal([]byte(*col.ProcessorConfig), &cfg); err == nil {
						templateID = cfg.WaterfallTemplateID
					}
				}
				if templateID != "" {
					tmpl, err := we.dataManager.GetWaterfallTemplateFromDB(ctx, templateID)
					if err == nil && tmpl != nil {
						if tmpl.CompletionThreshold != nil {
							completionThreshold = *tmpl.CompletionThreshold
						}
						totalOutputCount = parseTotalAggregatedFields(tmpl.AggregatedOutputMapping)
						if unmarshalErr := json.Unmarshal([]byte(tmpl.ActionOutputFields), &aggregatedOutputFields); unmarshalErr != nil {
							we.logger.WithError(ctx, unmarshalErr).WithFields(map[string]interface{}{
								"template_id": templateID,
							}).Warn("Failed to unmarshal ActionOutputFields")
						}
						templateLoaded = true
					}
				}
			}
		}
	}

	// Evaluate the COALESCE formula
	value, successfulProviderID, providerStatuses, providerCellData, err := we.evaluateWaterfallCoalesceFormula(
		ctx,
		formula,
		rowID,
		completionThreshold,
		aggregatedOutputFields,
		columnIDToActionID,
		totalOutputCount,
		loadedActionOutputPathMaps,
	)
	if err != nil {
		// No provider returned a value, derive parent status from provider statuses
		parentStatus := we.deriveWaterfallParentStatus(providerStatuses)
		parentReason := "no_provider_returned_value"
		if completionThreshold > 0 && allProviderStatusesMatch(providerStatuses, entities.CellStatusConditionNotMet) {
			parentReason = "completion_threshold_not_met"
		}

		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id":         column.ID,
			"formula":           formula,
			"provider_statuses": providerStatuses,
			"derived_status":    parentStatus,
			"reason":            parentReason,
			"is_multi_output":   isMultiOutput,
		}).Info("No waterfall provider returned value, derived parent status from providers")

		cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, parentStatus, nil, parentReason, nil)
		we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})

		// For multi-output waterfall, reset child columns to idle when parent fails
		if isMultiOutput && len(childColumnIDs) > 0 {
			we.resetChildColumnsToIdle(ctx, rowID, column.ID, workflowMsg.EventPayload.JobId, childColumnIDs)
		}
		return
	}

	// Determine the value to save for the parent
	var valueToSave any

	// Debug logging for multi-output waterfall
	we.logger.WithFields(ctx, map[string]interface{}{
		"is_multi_output":        isMultiOutput,
		"has_provider_cell_data": providerCellData != nil,
		"has_row_response":       providerCellData != nil && providerCellData.RowResponse != nil,
		"row_response_empty":     providerCellData != nil && providerCellData.RowResponse != nil && *providerCellData.RowResponse == "",
	}).Debug("Multi-output waterfall parent value determination")

	if isMultiOutput && providerCellData != nil && providerCellData.RowResponse != nil && *providerCellData.RowResponse != "" {
		// Multi-output: store the full JSON response from the successful provider
		var fullJSON interface{}
		if jsonErr := json.Unmarshal([]byte(*providerCellData.RowResponse), &fullJSON); jsonErr != nil {
			we.logger.WithError(ctx, jsonErr).WithFields(map[string]interface{}{
				"column_id":              column.ID,
				"successful_provider_id": successfulProviderID,
			}).Warn("Failed to parse provider RowResponse as JSON, falling back to scalar value")
			valueToSave = value
		} else {
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":              column.ID,
				"successful_provider_id": successfulProviderID,
			}).Info("Successfully using full JSON from provider RowResponse for multi-output waterfall parent")
			valueToSave = fullJSON
		}
	} else {
		// Single-output: store the scalar value as before
		if isMultiOutput {
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":              column.ID,
				"successful_provider_id": successfulProviderID,
			}).Warn("Multi-output waterfall but RowResponse not available, falling back to scalar value")
		}
		valueToSave = value
	}

	// Save successful result with the successful provider ID
	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":              column.ID,
		"value":                  valueToSave,
		"successful_provider_id": successfulProviderID,
		"is_multi_output":        isMultiOutput,
	}).Info("Waterfall parent executed successfully")

	// Pass the successful provider ID via metadata so saveCellAndNotify writes it in a single upsert.
	cell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, entities.CellStatusCompleted, valueToSave, "", map[string]any{
		"source":                           "waterfall_parent",
		"successful_provider_column":       successfulProviderID,
		"waterfall_successful_provider_id": successfulProviderID,
	})
	we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: valueToSave})
}

func (we *WorkflowExecutor) persistCancelledCellAndParents(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	rowID string,
	column *entities.TableColumn,
	status string,
	errMsg string,
	metadata map[string]any,
	parentColumns map[string]*entities.TableColumn,
	parentSetToProcessing map[string]bool,
	executedParents map[string]bool,
	waterfallParentChildren map[string][]string,
) {
	saveCtx, cancelSave := detachedSaveContext(ctx)
	defer cancelSave()
	cell := we.saveCellAndNotify(saveCtx, workflowMsg.EventPayload.TableInstanceID, rowID, column.ID, workflowMsg.EventPayload.JobId, status, nil, errMsg, metadata)
	we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
	if isTerminalFailureStatus(status) {
		if updateErr := we.updateChildStatusesToIdle(saveCtx, column, rowID, workflowMsg.EventPayload.JobId); updateErr != nil {
			we.logger.WithError(saveCtx, updateErr).Warn("Failed to update child statuses to idle")
		}
	}
	we.failCancelledWaterfallParents(saveCtx, workflowMsg, rowID, parentColumns, parentSetToProcessing, executedParents, waterfallParentChildren)
}

func (we *WorkflowExecutor) failCancelledWaterfallParents(
	saveCtx context.Context,
	workflowMsg *entities.WorkflowMessage,
	rowID string,
	parentColumns map[string]*entities.TableColumn,
	parentSetToProcessing map[string]bool,
	executedParents map[string]bool,
	waterfallParentChildren map[string][]string,
) {
	if len(parentSetToProcessing) == 0 {
		return
	}
	parentIDs := make([]string, 0, len(parentSetToProcessing))
	for parentID, wasProcessing := range parentSetToProcessing {
		if !wasProcessing || executedParents[parentID] {
			continue
		}
		if _, ok := parentColumns[parentID]; !ok {
			continue
		}
		parentIDs = append(parentIDs, parentID)
	}
	sort.Strings(parentIDs)

	for _, parentID := range parentIDs {
		cell := we.saveCellAndNotify(saveCtx, workflowMsg.EventPayload.TableInstanceID, rowID, parentID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, "Job was cancelled by user", nil)
		we.lruCacheManager.SetColumnCache(rowID, parentID, &entities.ColumnCacheEntry{CellData: cell, Value: nil})
		executedParents[parentID] = true
		if childIDs := waterfallParentChildren[parentID]; len(childIDs) > 0 {
			we.resetChildColumnsToIdle(saveCtx, rowID, parentID, workflowMsg.EventPayload.JobId, childIDs)
		}
	}
}

// resetChildColumnsToIdle resets child columns to idle status when a waterfall parent fails
func (we *WorkflowExecutor) resetChildColumnsToIdle(
	ctx context.Context,
	rowID string,
	parentColumnID string,
	jobID string,
	childColumnIDs []string,
) {
	saveCtx, cancelSave := detachedSaveContext(ctx)
	defer cancelSave()
	childCells := make([]entities.CellData, 0, len(childColumnIDs))
	for _, childColumnID := range childColumnIDs {
		childCell := entities.CellData{
			RowID:                 rowID,
			ColumnID:              childColumnID,
			JobID:                 jobID,
			ProcessingStatus:      entities.CellStatusIdle,
			WaterfallExecutionLog: "[]",
		}
		childCells = append(childCells, childCell)
	}

	if err := we.dataManager.BulkUpsertCells(saveCtx, childCells); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"parent_column_id": parentColumnID,
			"child_count":      len(childCells),
		}).Error("Failed to reset waterfall child columns to idle")
	} else {
		we.logger.WithFields(ctx, map[string]interface{}{
			"parent_column_id": parentColumnID,
			"child_count":      len(childCells),
		}).Info("Reset waterfall child columns to idle after parent failure")

		// Update LRU cache
		for i := range childCells {
			we.lruCacheManager.SetColumnCache(rowID, childCells[i].ColumnID, &entities.ColumnCacheEntry{
				CellData: &childCells[i],
				Value:    nil,
			})
		}
	}
}

// evaluateWaterfallCoalesceFormula evaluates a COALESCE formula for waterfall parent columns.
// Formula format: "COALESCE({{provider_uuid_1}}, {{provider_uuid_2}}, {{provider_uuid_3}})"
// Returns the first non-null, non-empty value from the provider columns along with the successful
// provider column ID, all provider statuses, and the successful provider's CellData.
// When completionThreshold > 0, providers with a value but below the threshold are recorded as
// CellStatusConditionNotMet so deriveWaterfallParentStatus reflects that correctly.
func (we *WorkflowExecutor) evaluateWaterfallCoalesceFormula(
	ctx context.Context,
	formula string,
	rowID string,
	completionThreshold int,
	aggregatedOutputFields map[string]interface{},
	columnIDToActionID map[string]string,
	totalOutputCount int,
	loadedActionOutputPathMaps map[string]map[string]string,
) (any, string, []string, *entities.CellData, error) {
	providerColumnIDs := extractColumnIDsFromFormula(formula)

	we.logger.WithFields(ctx, map[string]interface{}{
		"provider_columns":     providerColumnIDs,
		"formula":              formula,
		"completion_threshold": completionThreshold,
	}).Debug("Evaluating waterfall COALESCE formula")

	// Track all provider statuses for status derivation
	var providerStatuses []string

	// Iterate through provider column UUIDs and return first non-null, non-empty value
	for _, providerColumnID := range providerColumnIDs {
		if entry, exists := we.lruCacheManager.GetColumnCache(rowID, providerColumnID); exists {
			if entry.CellData != nil {
				if entry.CellData.ProcessingStatus == entities.CellStatusCompleted &&
					entry.Value != nil && entry.Value != "" {

					// Check completion threshold if configured
					if completionThreshold > 0 && len(aggregatedOutputFields) > 0 {
						actionID := columnIDToActionID[providerColumnID]
						if !we.providerCellMeetsThreshold(
							ctx,
							entry.CellData,
							actionID,
							completionThreshold,
							aggregatedOutputFields,
							totalOutputCount,
							loadedActionOutputPathMaps,
						) {
							// Below threshold: record as condition_not_met so parent status is derived correctly
							providerStatuses = append(providerStatuses, entities.CellStatusConditionNotMet)
							continue
						}
					}

					we.logger.WithFields(ctx, map[string]interface{}{
						"provider_column_id": providerColumnID,
						"value":              entry.Value,
					}).Info("Waterfall: Found successful provider value")

					providerStatuses = append(providerStatuses, entry.CellData.ProcessingStatus)
					return entry.Value, providerColumnID, providerStatuses, entry.CellData, nil
				}
				providerStatuses = append(providerStatuses, entry.CellData.ProcessingStatus)
			}
		}
	}

	// No provider returned a value
	return nil, "", providerStatuses, nil, fmt.Errorf("no provider returned a value")
}

// deriveWaterfallParentStatus derives the parent column status based on provider statuses
// Priority (most severe to least): failed > not_found > skipped > condition_not_met
// If all providers have the same status, parent gets that status
// If mixed statuses, parent gets the most severe status
// Examples:
//   - All not_found → not_found
//   - All condition_not_met → condition_not_met
//   - failed + condition_not_met → failed
//   - failed + not_found → failed
//   - not_found + condition_not_met → not_found
//   - skipped + condition_not_met → skipped
//   - skipped + not_found → skipped
func (we *WorkflowExecutor) deriveWaterfallParentStatus(providerStatuses []string) string {
	if len(providerStatuses) == 0 {
		return entities.CellStatusFailed
	}

	// Count status occurrences
	statusCounts := make(map[string]int)
	for _, status := range providerStatuses {
		statusCounts[status]++
	}

	// If all providers have the same status, return that status
	if len(statusCounts) == 1 {
		for status := range statusCounts {
			return status
		}
	}

	// Mixed statuses - apply priority order (most severe first)
	// Priority: failed > not_found > skipped > condition_not_met
	if statusCounts[entities.CellStatusFailed] > 0 {
		return entities.CellStatusFailed
	}
	if statusCounts[entities.CellStatusNotFound] > 0 {
		return entities.CellStatusNotFound
	}
	if statusCounts[entities.CellStatusSkipped] > 0 {
		return entities.CellStatusSkipped
	}
	if statusCounts[entities.CellStatusConditionNotMet] > 0 {
		return entities.CellStatusConditionNotMet
	}

	// Default fallback (should not reach here in normal cases)
	return entities.CellStatusFailed
}

func allProviderStatusesMatch(providerStatuses []string, expected string) bool {
	if len(providerStatuses) == 0 {
		return false
	}
	for _, status := range providerStatuses {
		if status != expected {
			return false
		}
	}
	return true
}

// extractColumnIDsFromFormula parses {{uuid}} references from a COALESCE formula string.
func extractColumnIDsFromFormula(formula string) []string {
	var columnIDs []string
	start := 0
	for {
		openIdx := strings.Index(formula[start:], "{{")
		if openIdx == -1 {
			break
		}
		openIdx += start
		closeIdx := strings.Index(formula[openIdx:], "}}")
		if closeIdx == -1 {
			break
		}
		closeIdx += openIdx
		columnID := strings.TrimSpace(formula[openIdx+2 : closeIdx])
		if columnID != "" {
			columnIDs = append(columnIDs, columnID)
		}
		start = closeIdx + 2
	}
	return columnIDs
}

// extractProviderFieldNames returns the field names that a specific provider is expected to fill,
// by looking up actionID in the ActionOutputFields map.
// The mapping value can be a single string or a JSON array of strings.
func extractProviderFieldNames(mapping map[string]interface{}, actionID string) []string {
	val, ok := mapping[actionID]
	if !ok || val == nil {
		return nil
	}
	switch v := val.(type) {
	case string:
		if v != "" {
			return []string{v}
		}
	case []interface{}:
		var fields []string
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				fields = append(fields, s)
			}
		}
		return fields
	}
	return nil
}

// parseTotalAggregatedFields parses AggregatedOutputMapping JSON (array of field objects)
// and returns the total field count across all providers. Returns 0 on empty/error.
func parseTotalAggregatedFields(raw string) int {
	if raw == "" || raw == "{}" || raw == "null" || raw == "[]" {
		return 0
	}
	var mapping []map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &mapping); err != nil {
		return 0
	}
	return len(mapping)
}

// resolveOutputPaths converts provider output field names to JSONPaths using output schema mapping.
func resolveOutputPaths(fieldNames []string, outputPathByField map[string]string) []string {
	var outputPaths []string
	seen := make(map[string]bool)
	for _, name := range fieldNames {
		path := outputPathByField[name]
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		outputPaths = append(outputPaths, path)
	}
	return outputPaths
}

// countFilledFields counts how many JSONPaths resolve to at least one non-empty value
// in the provider response map.
func countFilledFields(response map[string]interface{}, outputPaths []string) int {
	count := 0
	for _, outputPath := range outputPaths {
		path, err := jp.ParseString(outputPath)
		if err != nil {
			continue
		}
		results := path.Get(response)
		isFilled := false
		for _, val := range results {
			if val == nil {
				continue
			}
			if strVal, isStr := val.(string); isStr {
				if strVal == "" {
					continue
				}
				isFilled = true
				break
			}
			isFilled = true
			break
		}
		if isFilled {
			count++
		}
	}
	return count
}

// getActionOutputPathMap returns a mapping of output parameter name -> outputPath for an action.
// Results are cached in loadedActionOutputPathMaps for the current row/parent execution.
func (we *WorkflowExecutor) getActionOutputPathMap(
	ctx context.Context,
	actionID string,
	loadedActionOutputPathMaps map[string]map[string]string,
) (map[string]string, bool) {
	if actionID == "" {
		return nil, false
	}
	if loadedActionOutputPathMaps != nil {
		if cached, ok := loadedActionOutputPathMaps[actionID]; ok {
			if cached == nil {
				return nil, false
			}
			return cached, true
		}
	}

	actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, actionID)
	if err != nil || actionRegistry == nil || actionRegistry.OutputParameterSchema == "" {
		if loadedActionOutputPathMaps != nil {
			loadedActionOutputPathMaps[actionID] = nil
		}
		return nil, false
	}

	var outputParams []map[string]interface{}
	if err := json.Unmarshal([]byte(actionRegistry.OutputParameterSchema), &outputParams); err != nil {
		if loadedActionOutputPathMaps != nil {
			loadedActionOutputPathMaps[actionID] = nil
		}
		return nil, false
	}

	outputPathByField := make(map[string]string, len(outputParams))
	for _, param := range outputParams {
		name := utils.GetString(param, "name")
		outputPath := utils.GetString(param, "outputPath")
		if name != "" && outputPath != "" {
			outputPathByField[name] = outputPath
		}
	}

	if loadedActionOutputPathMaps != nil {
		loadedActionOutputPathMaps[actionID] = outputPathByField
	}
	return outputPathByField, true
}

// resolveProviderOutputPaths resolves a provider's configured field names to JSONPaths.
// Returns false when mapping is missing or cannot be resolved.
func (we *WorkflowExecutor) resolveProviderOutputPaths(
	ctx context.Context,
	actionID string,
	aggregatedOutputFields map[string]interface{},
	loadedActionOutputPathMaps map[string]map[string]string,
) ([]string, bool) {
	fieldNames := extractProviderFieldNames(aggregatedOutputFields, actionID)
	if len(fieldNames) == 0 {
		return nil, false
	}
	outputPathByField, ok := we.getActionOutputPathMap(ctx, actionID, loadedActionOutputPathMaps)
	if !ok || len(outputPathByField) == 0 {
		return nil, false
	}
	outputPaths := resolveOutputPaths(fieldNames, outputPathByField)
	if len(outputPaths) == 0 {
		return nil, false
	}
	return outputPaths, true
}

// providerCellMeetsThreshold checks whether a provider's saved cell meets the completion threshold.
// It unmarshals RowResponse and computes (filledFields / totalFields) * 100 >= threshold.
// Returns true only when threshold is 0 (no threshold). For threshold-enabled flows,
// missing/invalid mapping or response data is treated as below-threshold (fail-closed).
func (we *WorkflowExecutor) providerCellMeetsThreshold(
	ctx context.Context,
	cellData *entities.CellData,
	actionID string,
	completionThreshold int,
	aggregatedOutputFields map[string]interface{},
	totalOutputCount int,
	loadedActionOutputPathMaps map[string]map[string]string,
) bool {
	if completionThreshold == 0 {
		return true
	}
	if len(aggregatedOutputFields) == 0 {
		we.logger.WithFields(ctx, map[string]interface{}{
			"action_id":            actionID,
			"completion_threshold": completionThreshold,
		}).Warn("No ActionOutputFields mapping for threshold check - treating as below threshold")
		return false
	}
	outputPaths, ok := we.resolveProviderOutputPaths(ctx, actionID, aggregatedOutputFields, loadedActionOutputPathMaps)
	if !ok {
		we.logger.WithFields(ctx, map[string]interface{}{
			"action_id": actionID,
		}).Warn("Failed to resolve provider output JSONPaths for threshold check - treating as below threshold")
		return false
	}
	if cellData.RowResponse == nil || *cellData.RowResponse == "" {
		we.logger.WithFields(ctx, map[string]interface{}{
			"action_id":            actionID,
			"completion_threshold": completionThreshold,
		}).Warn("Provider cell has no RowResponse for threshold check - treating as below threshold")
		return false
	}
	var providerResponse map[string]interface{}
	if err := json.Unmarshal([]byte(*cellData.RowResponse), &providerResponse); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_id": actionID,
		}).Warn("Failed to parse provider RowResponse for threshold check - treating as below threshold")
		return false
	}
	// Denominator is total fields across ALL providers (AggregatedOutputMapping count).
	// Fallback to this provider's own resolved output count if aggregated total is unavailable.
	totalFields := totalOutputCount
	if totalFields == 0 {
		totalFields = len(outputPaths)
	}
	filledFields := countFilledFields(providerResponse, outputPaths)
	percentage := (filledFields * 100) / totalFields
	meets := percentage >= completionThreshold
	we.logger.WithFields(ctx, map[string]interface{}{
		"action_id":       actionID,
		"total_fields":    totalFields,
		"filled_fields":   filledFields,
		"percentage":      percentage,
		"threshold":       completionThreshold,
		"meets_threshold": meets,
	}).Info("Provider completion threshold check")
	return meets
}

// meetsCompletionThreshold lazily loads the WaterfallTemplate for a group and checks
// whether the provider result meets the configured completion threshold.
// Caches loaded templates in loadedWaterfallTemplates to avoid duplicate DB calls.
// Returns true when no threshold is configured. For threshold-enabled flows,
// missing/invalid mapping or response data is treated as below-threshold (fail-closed).
func (we *WorkflowExecutor) meetsCompletionThreshold(
	ctx context.Context,
	result *utils.ExecutionResult,
	actionID string,
	groupID string,
	waterfallGroupTemplateIDs map[string]string,
	loadedWaterfallTemplates map[string]*entities.WaterfallTemplate,
	loadedActionOutputPathMaps map[string]map[string]string,
) bool {
	template, alreadyLoaded := loadedWaterfallTemplates[groupID]
	if !alreadyLoaded {
		templateID, hasID := waterfallGroupTemplateIDs[groupID]
		if !hasID || templateID == "" {
			loadedWaterfallTemplates[groupID] = nil
			return true
		}
		var err error
		template, err = we.dataManager.GetWaterfallTemplateFromDB(ctx, templateID)
		if err != nil || template == nil {
			we.logger.WithFields(ctx, map[string]interface{}{
				"group_id":    groupID,
				"template_id": templateID,
			}).Warn("Failed to load WaterfallTemplate for threshold check - treating as below threshold")
			loadedWaterfallTemplates[groupID] = nil
			return false
		}
		loadedWaterfallTemplates[groupID] = template
	}
	if template == nil || template.CompletionThreshold == nil || *template.CompletionThreshold == 0 {
		return true
	}
	threshold := *template.CompletionThreshold
	var aggregatedOutputFields map[string]interface{}
	if err := json.Unmarshal([]byte(template.ActionOutputFields), &aggregatedOutputFields); err != nil || len(aggregatedOutputFields) == 0 {
		we.logger.WithFields(ctx, map[string]interface{}{
			"group_id":  groupID,
			"action_id": actionID,
		}).Warn("Failed to parse ActionOutputFields for threshold check - treating as below threshold")
		return false
	}
	rawResponse := ""
	if result.Metadata != nil {
		if raw, ok := result.Metadata["raw_response"].(string); ok {
			rawResponse = raw
		}
	}
	if rawResponse == "" {
		we.logger.WithFields(ctx, map[string]interface{}{
			"group_id":  groupID,
			"action_id": actionID,
		}).Warn("Missing raw_response for threshold check - treating as below threshold")
		return false
	}
	var providerResponse map[string]interface{}
	if err := json.Unmarshal([]byte(rawResponse), &providerResponse); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"group_id":  groupID,
			"action_id": actionID,
		}).Warn("Failed to parse raw_response for threshold check - treating as below threshold")
		return false
	}
	outputPaths, ok := we.resolveProviderOutputPaths(ctx, actionID, aggregatedOutputFields, loadedActionOutputPathMaps)
	if !ok {
		we.logger.WithFields(ctx, map[string]interface{}{
			"group_id":  groupID,
			"action_id": actionID,
		}).Warn("Failed to resolve provider output JSONPaths for threshold check - treating as below threshold")
		return false
	}
	// Denominator is total fields across ALL providers (AggregatedOutputMapping count).
	// Fallback to this provider's own resolved output count if aggregated total is unavailable.
	totalFields := parseTotalAggregatedFields(template.AggregatedOutputMapping)
	if totalFields == 0 {
		totalFields = len(outputPaths)
	}
	filledFields := countFilledFields(providerResponse, outputPaths)
	percentage := (filledFields * 100) / totalFields
	meets := percentage >= threshold
	we.logger.WithFields(ctx, map[string]interface{}{
		"group_id":        groupID,
		"action_id":       actionID,
		"threshold":       threshold,
		"total_fields":    totalFields,
		"filled_fields":   filledFields,
		"percentage":      percentage,
		"meets_threshold": meets,
	}).Info("Waterfall group completion threshold check")
	return meets
}

// trackColumnUsage tracks PostHog events for successful column execution.
// Currently not called: the per-cell call site in executeRow is commented out.
//
//nolint:unused
func (we *WorkflowExecutor) trackColumnUsage(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	result *utils.ExecutionResult,
) {
	// Get workspace ID from job cache
	jobCache, _ := we.lruCacheManager.GetJobCache(workflowMsg.EventPayload.JobId)
	workspaceID := ""
	if jobCache != nil {
		workspaceID = jobCache.WorkspaceID
	}

	userID := workflowMsg.EventPayload.UserID
	tableInstanceID := workflowMsg.EventPayload.TableInstanceID
	jobID := workflowMsg.EventPayload.JobId

	// Track based on column type and configuration
	switch column.ColumnType {
	case "datasource":
		//TODO: Add events
	case "derived":
		// Track formula column usage
		formulaType := "derived"
		if column.DerivedConfig != nil && *column.DerivedConfig != "" {
			var derivedConfig map[string]interface{}
			if err := json.Unmarshal([]byte(*column.DerivedConfig), &derivedConfig); err == nil {
				if formula, ok := derivedConfig["formula"].(string); ok && formula != "" {
					// Determine formula type based on formula content
					if strings.Contains(formula, "COALESCE") {
						formulaType = "coalesce"
					} else if strings.Contains(formula, "CONCAT") {
						formulaType = "concat"
					} else if strings.Contains(formula, "IF") {
						formulaType = "conditional"
					}
				}
			}
		}
		if err := we.TrackFormulaColumnUsed(ctx, userID, workspaceID, jobID, tableInstanceID, formulaType, 1); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"user_id":           userID,
				"workspace_id":      workspaceID,
				"job_id":            jobID,
				"table_instance_id": tableInstanceID,
				"formula_type":      formulaType,
			}).Warn("Failed to track formula column usage")
		}

	case "processor":
		// Check if this is an AI column, enricher, or CRM sync
		var processorConfig map[string]interface{}
		if column.ProcessorConfig != nil && *column.ProcessorConfig != "" {
			if err := json.Unmarshal([]byte(*column.ProcessorConfig), &processorConfig); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"column_id": column.ID,
				}).Warn("Failed to parse processor config for tracking")
			}
		}

		// Check for prompt_id to identify AI columns
		promptID := ""
		if processorConfig != nil {
			if pid, ok := processorConfig["prompt_id"].(string); ok {
				promptID = pid
			}
		}

		// Check for action_id to identify enricher or CRM sync
		actionID := ""
		if column.ActionID != nil && *column.ActionID != "" {
			actionID = *column.ActionID
		} else if processorConfig != nil {
			if aid, ok := processorConfig["action_id"].(string); ok {
				actionID = aid
			}
		}

		if promptID != "" {
			// This is an AI column
			creditsConsumed := 0

			// Extract model info from metadata
			if credits, ok := parseCreditsConsumed(result.Metadata); ok {
				creditsConsumed = credits
			}

			if err := we.TrackAIColumnUsed(ctx, userID, workspaceID, jobID, tableInstanceID, promptID, 1, creditsConsumed); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"user_id":           userID,
					"workspace_id":      workspaceID,
					"job_id":            jobID,
					"table_instance_id": tableInstanceID,
					"prompt_id":         promptID,
				}).Warn("Failed to track AI column usage")
			}

		} else if actionID != "" {
			// This is an enricher or CRM sync - need to determine which
			// Check metadata or action name to distinguish
			provider := "unknown"
			creditsConsumed := 0
			isCRMSync := false

			if result.Metadata != nil {
				// Extract provider/action info
				if p, ok := result.Metadata["provider"].(string); ok {
					provider = p
				}
				if pkg, ok := result.Metadata["package_id"].(string); ok {
					provider = pkg
				}
				if credits, ok := parseCreditsConsumed(result.Metadata); ok {
					creditsConsumed = credits
				}

				// Check if this is a CRM sync action
				if actionName, ok := result.Metadata["action_name"].(string); ok {
					actionNameLower := strings.ToLower(actionName)
					if strings.Contains(actionNameLower, "crm") ||
						strings.Contains(actionNameLower, "salesforce") ||
						strings.Contains(actionNameLower, "hubspot") ||
						strings.Contains(actionNameLower, "sync") {
						isCRMSync = true
					}
				}
			}

			if isCRMSync {
				// Track CRM sync usage
				syncDirection := "export" // Most CRM syncs are exports
				if err := we.TrackSyncToCRMUsed(ctx, userID, workspaceID, jobID, tableInstanceID, provider, 1, syncDirection); err != nil {
					we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
						"user_id":           userID,
						"workspace_id":      workspaceID,
						"job_id":            jobID,
						"table_instance_id": tableInstanceID,
						"provider":          provider,
					}).Warn("Failed to track CRM sync usage")
				}
			} else {
				// Track enricher usage
				enrichmentType := actionID
				if err := we.TrackEnricherColumnUsed(ctx, userID, workspaceID, jobID, tableInstanceID, enrichmentType, actionID, 1, creditsConsumed); err != nil {
					we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
						"user_id":           userID,
						"workspace_id":      workspaceID,
						"job_id":            jobID,
						"table_instance_id": tableInstanceID,
						"enrichment_type":   enrichmentType,
						"provider":          provider,
					}).Warn("Failed to track enricher column usage")
				}
			}
		} else if processorConfig != nil {
			// Check if this is an HTTP endpoint column (has http_endpoint config but no prompt_id or action_id)
			if _, ok := processorConfig["http_endpoint"].(map[string]interface{}); ok {
				// This is an HTTP endpoint column
				var endpointURL string
				statusCode := 200

				// Extract endpoint config
				if httpEndpointConfig, ok := processorConfig["http_endpoint"].(map[string]interface{}); ok {
					if url, ok := httpEndpointConfig["url"].(string); ok {
						endpointURL = url
					}
				}

				// Extract status code from metadata
				if result.Metadata != nil {
					if status, ok := result.Metadata["status_code"].(int); ok {
						statusCode = status
					} else if status, ok := result.Metadata["status_code"].(float64); ok {
						statusCode = int(status)
					}
				}

				if err := we.TrackHttpEndpointUsed(ctx, userID, workspaceID, jobID, tableInstanceID, endpointURL, 1, statusCode); err != nil {
					we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
						"user_id":           userID,
						"workspace_id":      workspaceID,
						"job_id":            jobID,
						"table_instance_id": tableInstanceID,
						"endpoint_url":      endpointURL,
					}).Warn("Failed to track HTTP endpoint column usage")
				}
			}
		}

	case "out":
		// Track webhook export or CRM sync for output columns
		var outConfig map[string]interface{}
		if column.OutConfig != nil && *column.OutConfig != "" {
			if err := json.Unmarshal([]byte(*column.OutConfig), &outConfig); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"column_id": column.ID,
				}).Warn("Failed to parse out config for tracking")
			}
		}

		// Extract provider/destination info
		provider := "unknown"
		destination := "unknown"
		statusCode := 200
		webhookURL := ""

		if outConfig != nil {
			if dest, ok := outConfig["destination"].(string); ok {
				destination = dest
			}
			if url, ok := outConfig["webhook_url"].(string); ok {
				webhookURL = url
			}
			if prov, ok := outConfig["provider"].(string); ok {
				provider = prov
			}
		}

		// Extract status code from metadata
		if result.Metadata != nil {
			if status, ok := result.Metadata["status_code"].(int); ok {
				statusCode = status
			} else if status, ok := result.Metadata["status_code"].(float64); ok {
				statusCode = int(status)
			}
			// Override provider if available in metadata
			if prov, ok := result.Metadata["provider"].(string); ok && prov != "" {
				provider = prov
			}
		}

		// Determine if this is a webhook or CRM sync
		isWebhook := webhookURL != "" || provider == "webhook" || strings.Contains(strings.ToLower(destination), "webhook")
		isCRM := strings.Contains(strings.ToLower(destination), "crm") ||
			strings.Contains(strings.ToLower(destination), "salesforce") ||
			strings.Contains(strings.ToLower(destination), "hubspot") ||
			strings.Contains(strings.ToLower(provider), "salesforce") ||
			strings.Contains(strings.ToLower(provider), "hubspot")

		if isWebhook {
			// Track webhook outgoing
			webhookDest := destination
			if webhookURL != "" {
				webhookDest = webhookURL
			}
			if err := we.TrackWebhookOutgoingSent(ctx, userID, workspaceID, jobID, tableInstanceID, webhookDest, provider, 1, statusCode); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"user_id":             userID,
					"workspace_id":        workspaceID,
					"job_id":              jobID,
					"table_instance_id":   tableInstanceID,
					"webhook_destination": webhookDest,
					"provider":            provider,
				}).Warn("Failed to track webhook outgoing event")
			}
		} else if isCRM {
			// Track CRM sync - if not webhook, then it's CRM only
			syncDirection := "export"
			crmProvider := provider
			if crmProvider == "unknown" {
				crmProvider = destination
			}
			if err := we.TrackSyncToCRMUsed(ctx, userID, workspaceID, jobID, tableInstanceID, crmProvider, 1, syncDirection); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"user_id":           userID,
					"workspace_id":      workspaceID,
					"job_id":            jobID,
					"table_instance_id": tableInstanceID,
					"crm_provider":      crmProvider,
				}).Warn("Failed to track CRM sync usage")
			}
		}
	}
}

// cellFilterSkips reports whether a filtered multi-column run leaves this column alone in this row.
// The backend queued exactly the cells the filter picks, so a cell queued by this job runs.
// A provider follows its waterfall parent's cell. The rules match the backend's cellMatchesRunFilter.
func cellFilterSkips(p *entities.EventPayload, column *entities.TableColumn, cells map[string]*entities.CellData) bool {
	if !p.IsMultiColumnExecution() || (!p.OnlyEmpty && !p.FailedOnly) {
		return false
	}
	id := column.ID
	if column.IsWaterfallProvider() {
		id = *column.ParentColumnID
	}
	cell := cells[id]
	if cell == nil {
		return !p.OnlyEmpty
	}
	switch cell.ProcessingStatus {
	case "queued":
		return cell.JobID != p.JobId
	case "processing":
		return true
	case "failed", "validation_failed":
		if p.FailedOnly {
			return false
		}
	case "not_found":
		return !p.OnlyEmpty
	}
	return !p.OnlyEmpty || (cell.Value != nil && cell.Value != "")
}

// sendOnceActionIDs are actions with an outside effect (a sent message) that must not repeat per row.
var sendOnceActionIDs = map[string]bool{"019e0019-0003-7000-8000-000000000001": true} // Slack send message

// skipSendOnce reports whether a send-once column already sent for the row and the run does not
// target that column alone. Only a run of the Slack column itself (ColumnID, or a ColumnIDs list of
// exactly that column) sends again; a multi-column run that includes it (the toolbar Run popover
// ticks every column) does not.
// "Already sent" is a completed cell, or a cell this job's backend queued from completed (table,
// row, scheduled and webhook runs queue every runnable cell first). The cell is left as is: the
// backend's completion release restores queuedFromStatus. A cell queued by another job is not skipped.
func skipSendOnce(column *entities.TableColumn, existing *entities.CellData, p *entities.EventPayload) bool {
	if column.ActionID == nil || !sendOnceActionIDs[*column.ActionID] || existing == nil {
		return false
	}
	sent := existing.ProcessingStatus == entities.CellStatusCompleted ||
		(existing.ProcessingStatus == "queued" && existing.JobID == p.JobId &&
			existing.QueuedFromStatus != nil && *existing.QueuedFromStatus == entities.CellStatusCompleted)
	if !sent {
		return false
	}
	if p.ColumnID != nil && *p.ColumnID == column.ID {
		return false
	}
	return len(p.ColumnIDs) != 1 || p.ColumnIDs[0] != column.ID
}

// sendOnceCacheEntry is the row-cache entry for a skipped send-once cell: a copy marked completed,
// so downstream columns and conditions can read it. The DB row is not written.
func sendOnceCacheEntry(cell *entities.CellData) *entities.ColumnCacheEntry {
	c := *cell
	c.ProcessingStatus = entities.CellStatusCompleted
	return &entities.ColumnCacheEntry{CellData: &c, Value: c.Value}
}

// cellAlreadyCompletedForJob reports whether a column's own cell already reached a terminal
// state under the same jobID, preventing duplicate execution and credit charges on re-drive.
func cellAlreadyCompletedForJob(jobID string, column *entities.TableColumn, cells map[string]*entities.CellData) bool {
	if jobID == "" || column == nil || cells == nil {
		return false
	}
	cell := cells[column.ID]
	if cell == nil || cell.JobID != jobID {
		return false
	}
	switch cell.ProcessingStatus {
	case entities.CellStatusCompleted,
		entities.CellStatusFailed,
		entities.CellStatusSkipped,
		entities.CellStatusConditionNotMet,
		entities.CellStatusNotFound,
		entities.CellStatusValidationFailed:
		return true
	}
	return false
}

// isEmptyDependencyValue reports whether a cell value is missing, empty, or whitespace-only.
func isEmptyDependencyValue(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

// dependencySkipReason is the cell error for a column skipped because a dependency has no
// value. It names the dependency and whether it failed, was empty or has not run on this row,
// so the user knows which column to fix. data.ConvertErrorToUserFriendly reads this format.
func (we *WorkflowExecutor) dependencySkipReason(jobID, depColumnID string, depCell *entities.CellData) string {
	name := depColumnID
	if jobCache, ok := we.lruCacheManager.GetJobCache(jobID); ok && jobCache != nil {
		if col := jobCache.Columns[depColumnID]; col != nil {
			if col.DisplayName != "" {
				name = col.DisplayName
			} else if col.ColumnName != "" {
				name = col.ColumnName
			}
		}
	}
	state := "not_run"
	if depCell != nil {
		switch depCell.ProcessingStatus {
		case entities.CellStatusFailed, entities.CellStatusValidationFailed:
			state = "failed"
		case entities.CellStatusConditionNotMet, entities.CellStatusSkipped:
			state = "skipped"
		case entities.CellStatusCompleted, entities.CellStatusNotFound:
			state = "empty"
		}
	}
	return fmt.Sprintf("dependency_value_empty: %s: %s", state, name)
}

// computeColumnInputHash computes a deterministic SHA-256 hash of a column's configuration
// and all upstream dependency cell values for the given row. Used for pure derived
// memoization and for detecting stale manual overrides when upstream values change.
func (we *WorkflowExecutor) computeColumnInputHash(
	rowID string,
	column *entities.TableColumn,
	existingRowCells map[string]*entities.CellData,
	jobCache *entities.JobCache,
) string {
	if column == nil {
		return ""
	}
	var allCols map[string]*entities.TableColumn
	var colMapping map[string]string
	if jobCache != nil {
		allCols = jobCache.Columns
		colMapping = jobCache.ColumnMapping
	}

	depSet := make(map[string]struct{})
	for _, depID := range we.columnDependenciesForCache(column, allCols) {
		depSet[depID] = struct{}{}
	}
	// Also resolve {{columnName}} references via ColumnMapping if present.
	for _, raw := range []*string{column.DerivedConfig, column.ProcessorConfig, column.DatasourceConfig, column.OutConfig, column.RunSettings} {
		if raw == nil || *raw == "" {
			continue
		}
		for _, m := range workflowTemplateRefRe.FindAllStringSubmatch(*raw, -1) {
			if len(m) <= 1 {
				continue
			}
			ref := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "?"))
			if ref == "" || ref == column.ID {
				continue
			}
			if allCols != nil && allCols[ref] != nil {
				depSet[ref] = struct{}{}
			} else if colMapping != nil {
				if mappedID, ok := colMapping[ref]; ok && mappedID != "" && mappedID != column.ID {
					depSet[mappedID] = struct{}{}
				}
			}
		}
	}

	deps := make([]string, 0, len(depSet))
	for id := range depSet {
		deps = append(deps, id)
	}
	sort.Strings(deps)

	var rowCache *entities.RowCache
	if we.lruCacheManager != nil && rowID != "" {
		rowCache, _ = we.lruCacheManager.GetRowCache(rowID)
	}

	type depSnapshot struct {
		ColumnID string `json:"columnId"`
		Status   string `json:"status"`
		Value    any    `json:"value,omitempty"`
	}
	depSnapshots := make([]depSnapshot, 0, len(deps))
	for _, depID := range deps {
		var cell *entities.CellData
		if rowCache != nil && rowCache.Columns != nil {
			if entry := rowCache.Columns[depID]; entry != nil && entry.CellData != nil {
				cell = entry.CellData
			}
		}
		if cell == nil && existingRowCells != nil {
			cell = existingRowCells[depID]
		}
		snap := depSnapshot{ColumnID: depID}
		if cell != nil {
			snap.Status = cell.ProcessingStatus
			switch {
			case cell.Value != nil:
				snap.Value = cell.Value
			case cell.ValueText != nil:
				snap.Value = *cell.ValueText
			case cell.ValueNumber != nil:
				snap.Value = *cell.ValueNumber
			case cell.ValueBoolean != nil:
				snap.Value = *cell.ValueBoolean
			case cell.ValueDate != nil:
				snap.Value = cell.ValueDate.UTC().Format(time.RFC3339Nano)
			case cell.ValueJson != nil:
				snap.Value = *cell.ValueJson
			}
		}
		depSnapshots = append(depSnapshots, snap)
	}

	payload := struct {
		ColumnID         string        `json:"columnId"`
		ColumnType       string        `json:"columnType"`
		ActionID         *string       `json:"actionId,omitempty"`
		DerivedConfig    *string       `json:"derivedConfig,omitempty"`
		ProcessorConfig  *string       `json:"processorConfig,omitempty"`
		DatasourceConfig *string       `json:"datasourceConfig,omitempty"`
		OutConfig        *string       `json:"outConfig,omitempty"`
		RunSettings      *string       `json:"runSettings,omitempty"`
		DataSemanticType *string       `json:"dataSemanticType,omitempty"`
		SkipFormatting   bool          `json:"skipFormatting"`
		Deps             []depSnapshot `json:"deps"`
	}{
		ColumnID:         column.ID,
		ColumnType:       column.ColumnType,
		ActionID:         column.ActionID,
		DerivedConfig:    column.DerivedConfig,
		ProcessorConfig:  column.ProcessorConfig,
		DatasourceConfig: column.DatasourceConfig,
		OutConfig:        column.OutConfig,
		RunSettings:      column.RunSettings,
		DataSemanticType: column.DataSemanticType,
		SkipFormatting:   column.SkipFormatting,
		Deps:             depSnapshots,
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func cellIsCompletedForMemoization(cell *entities.CellData, jobID string) bool {
	if cell == nil {
		return false
	}
	if cell.ProcessingStatus == entities.CellStatusCompleted {
		return true
	}
	return cell.ProcessingStatus == "queued" &&
		cell.JobID == jobID &&
		cell.QueuedFromStatus != nil &&
		*cell.QueuedFromStatus == entities.CellStatusCompleted
}

func completedCacheEntry(cell *entities.CellData) *entities.ColumnCacheEntry {
	c := *cell
	c.ProcessingStatus = entities.CellStatusCompleted
	return &entities.ColumnCacheEntry{CellData: &c, Value: c.Value}
}

// shouldSkipForMemoizationOrOverride enforces isManualOverride locks (marking isStale when
// upstream inputs changed) and skips pure derived columns when inputHash matches a completed cell.
func (we *WorkflowExecutor) shouldSkipForMemoizationOrOverride(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	jobCache *entities.JobCache,
	rowID string,
	column *entities.TableColumn,
	existingRowCells map[string]*entities.CellData,
) (bool, string) {
	currentInputHash := we.computeColumnInputHash(rowID, column, existingRowCells, jobCache)
	var existingCell *entities.CellData
	if existingRowCells != nil {
		existingCell = existingRowCells[column.ID]
	}
	if existingCell == nil || workflowMsg == nil || workflowMsg.EventPayload == nil {
		return false, currentInputHash
	}

	jobID := workflowMsg.EventPayload.JobId

	if existingCell.IsManualOverride && !workflowMsg.EventPayload.ForceRerun {
		upstreamChanged := (existingCell.InputHash != nil && *existingCell.InputHash != currentInputHash) ||
			(existingCell.InputHash == nil && workflowMsg.EventPayload.AutoTriggerOnly)
		restoreFromQueued := existingCell.ProcessingStatus == "queued" &&
			existingCell.JobID == jobID &&
			existingCell.QueuedFromStatus != nil

		if (upstreamChanged && !existingCell.IsStale) || restoreFromQueued {
			updated := *existingCell
			if upstreamChanged {
				updated.IsStale = true
			}
			if restoreFromQueued {
				updated.ProcessingStatus = *existingCell.QueuedFromStatus
			}
			saveCtx, cancelSave := detachedSaveContext(ctx)
			if rowVersion, saveErr := we.dataManager.SaveCellResultVersioned(saveCtx, updated); saveErr == nil {
				updated.RowVersion = rowVersion
			}
			cancelSave()
			if existingRowCells != nil {
				existingRowCells[column.ID] = &updated
			}
			if we.rabbitMQ != nil {
				go we.publishCellUpdatedEvent(context.WithoutCancel(ctx), workflowMsg.EventPayload.TableInstanceID, &updated)
			}
			existingCell = &updated
		}

		isIdleManual := existingCell.ProcessingStatus == entities.CellStatusIdle ||
			(existingCell.ProcessingStatus == "queued" && existingCell.QueuedFromStatus != nil && *existingCell.QueuedFromStatus == entities.CellStatusIdle)
		if cellIsCompletedForMemoization(existingCell, jobID) || isIdleManual {
			we.lruCacheManager.SetColumnCache(rowID, column.ID, completedCacheEntry(existingCell))
		} else {
			we.lruCacheManager.SetColumnCache(rowID, column.ID, &entities.ColumnCacheEntry{
				CellData: existingCell,
				Value:    existingCell.Value,
			})
		}
		return true, currentInputHash
	}

	// Pure derived columns (excluding waterfall parents) skip execution when inputHash matches a completed cell.
	// Paid processor/datasource columns do NOT skip on inputHash match.
	if column.ColumnType == "derived" && !column.IsWaterfallParent() && !workflowMsg.EventPayload.ForceRerun && !workflowMsg.EventPayload.RecomputeFormulas &&
		cellIsCompletedForMemoization(existingCell, jobID) &&
		existingCell.InputHash != nil && *existingCell.InputHash == currentInputHash {
		if existingCell.ProcessingStatus == "queued" &&
			existingCell.JobID == jobID &&
			existingCell.QueuedFromStatus != nil {
			restored := *existingCell
			restored.ProcessingStatus = *existingCell.QueuedFromStatus
			saveCtx, cancelSave := detachedSaveContext(ctx)
			if rowVersion, saveErr := we.dataManager.SaveCellResultVersioned(saveCtx, restored); saveErr == nil {
				restored.RowVersion = rowVersion
			}
			cancelSave()
			if existingRowCells != nil {
				existingRowCells[column.ID] = &restored
			}
			existingCell = &restored
		}
		we.lruCacheManager.SetColumnCache(rowID, column.ID, completedCacheEntry(existingCell))
		return true, currentInputHash
	}

	return false, currentInputHash
}
