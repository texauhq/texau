package workflow

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
)

// ExecuteColumn executes a single column for a specific row
// This is useful for:
// - Running a single column independently
// - Re-running a failed column
// - Triggered columns execution
func (we *WorkflowExecutor) ExecuteColumn(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	columnID string,
	rowID string,
	rowIndex int,
) error {
	// Start tracing span for column execution
	spanCtx, span := we.startColumnExecutionSpan(ctx, columnID, "unknown", rowID)
	defer we.endSpan(span)
	ctx = ratelimit.WithDripCaller(spanCtx, workflowMsg.EventPayload)

	we.tracingClient.SetSpanAttribute(span, "workflow.job_id", workflowMsg.EventPayload.JobId)
	we.tracingClient.SetSpanAttribute(span, "workflow.table_instance_id", workflowMsg.EventPayload.TableInstanceID)

	we.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": workflowMsg.EventPayload.TableInstanceID,
		"job_id":            workflowMsg.EventPayload.JobId,
		"column_id":         columnID,
		"row_id":            rowID,
	}).Info("Starting single column execution")

	// Step 1: Fetch all columns and create job cache
	columns, err := we.dataManager.GetTableColumns(ctx, workflowMsg.EventPayload.TableInstanceID)
	if err != nil {
		we.logger.WithError(ctx, err).Error("Failed to fetch table columns")
		return fmt.Errorf("failed to fetch table columns: %w", err)
	}

	// Create job cache (needed for column mapping) - will be cached in LRU
	jobCache := we.getOrCreateJobCache(ctx, workflowMsg.EventPayload.JobId, workflowMsg.EventPayload.TableInstanceID, columns)

	// Find the specific column
	var targetColumn *entities.TableColumn
	for _, col := range columns {
		if col.ID == columnID {
			targetColumn = col
			break
		}
	}

	if targetColumn == nil {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": columnID,
		}).Error("Column not found")
		return fmt.Errorf("column %s not found", columnID)
	}

	// Step 2: Build row cache from existing cells in this row
	we.getOrCreateRowCache(rowID)
	existingCells, err := we.dataManager.GetCellsByRow(ctx, rowID, []string{"id", "rowId", "columnId", "jobId", "processingStatus", "queuedFromStatus", "valueText", "valueNumber", "valueBoolean", "valueDate", "valueJson", "rowResponse", "errorMessage", "userErrorMessage", "validationError", "waterfallSuccessfulProviderId", "waterfallExecutionLog", "waterfallAttempts", "inputHash", "isManualOverride", "isStale"})
	if err != nil {
		we.logger.WithError(ctx, err).Warn("Failed to fetch existing cells, using empty cache")
	} else {
		// Populate row cache with existing cells
		for colID, cellData := range existingCells {
			we.lruCacheManager.SetColumnCache(rowID, colID, &entities.ColumnCacheEntry{
				CellData: cellData,
				Value:    cellData.Value,
			})
		}
	}

	// Step 2.4: Check isManualOverride lock & pure derived inputHash memoization (applies to waterfall parents too)
	skipMemo, currentInputHash := we.shouldSkipForMemoizationOrOverride(ctx, workflowMsg, jobCache, rowID, targetColumn, existingCells)
	if skipMemo {
		return nil
	}

	// Step 2.5: Check if this is a waterfall parent column
	isWaterfallParent := targetColumn.IsWaterfallParent()

	if isWaterfallParent {
		// For waterfall parent columns, execute all provider columns first
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":       targetColumn.ID,
			"waterfall_group": *targetColumn.WaterfallGroupID,
		}).Info("Detected waterfall parent column - executing provider columns first")

		// Find all provider columns in this waterfall group
		// The columns are already ordered by columnOrder (from GetTableColumns query)
		var providerColumns []*entities.TableColumn
		var waterfallTemplateID string
		var childColumnIDs []string

		for _, col := range columns {
			isProvider := col.IsWaterfallProvider() &&
				*col.WaterfallGroupID == *targetColumn.WaterfallGroupID && *col.ParentColumnID == targetColumn.ID
			if isProvider {
				providerColumns = append(providerColumns, col)

				// Try to extract waterfall template ID from one of the providers
				if waterfallTemplateID == "" && col.ProcessorConfig != nil && *col.ProcessorConfig != "" {
					var config entities.ColumnConfig
					if err := json.Unmarshal([]byte(*col.ProcessorConfig), &config); err == nil && config.WaterfallTemplateID != "" {
						waterfallTemplateID = config.WaterfallTemplateID
					}
				}
			}

			// Identify child columns (for multi-output)
			// Child columns of waterfall parents have ParentColumnID matching the parent and NO WaterfallGroupID
			if col.ParentColumnID != nil && *col.ParentColumnID == targetColumn.ID &&
				(col.WaterfallGroupID == nil || *col.WaterfallGroupID == "") {
				childColumnIDs = append(childColumnIDs, col.ID)
			}
		}

		we.logger.WithFields(ctx, map[string]interface{}{
			"provider_count": len(providerColumns),
		}).Info("Found provider columns for waterfall parent")

		// Load WaterfallTemplate once before the provider loop so we can apply
		// the completion threshold without a DB call per provider.
		var loadedTemplate *entities.WaterfallTemplate
		if waterfallTemplateID != "" {
			if tmpl, err := we.dataManager.GetWaterfallTemplateFromDB(ctx, waterfallTemplateID); err == nil && tmpl != nil {
				loadedTemplate = tmpl
			} else if err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"waterfall_template_id": waterfallTemplateID,
				}).Warn("Failed to load WaterfallTemplate for completion threshold check")
			}
		}

		// Execute each provider column like a normal run
		loadedActionOutputPathMaps := make(map[string]map[string]string)
		for _, col := range providerColumns {
			we.logger.WithFields(ctx, map[string]interface{}{
				"provider_column_id": col.ID,
			}).Info("Executing waterfall provider column")

			// Parse provider's RunSettings
			providerRunSettings := we.parseRunSettings(col)

			// Check dependencies and run conditions for provider
			shouldExecute, blockedStatus, blockedReason := we.evaluateConditionWithDependencies(ctx, providerRunSettings, workflowMsg.EventPayload.JobId, rowID, col)
			if !shouldExecute {
				status := entities.CellStatusConditionNotMet
				reason := "condition_not_met"
				if blockedStatus != "" {
					status = blockedStatus
				}
				if blockedReason != "" {
					reason = blockedReason
				}
				providerConditionNotMetCell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, col.ID, workflowMsg.EventPayload.JobId, status, nil, reason, nil)
				// Clear any existing cached data for this cell
				we.lruCacheManager.SetColumnCache(rowID, col.ID, &entities.ColumnCacheEntry{
					CellData: providerConditionNotMetCell,
					Value:    nil,
				})
				we.logger.WithFields(ctx, map[string]interface{}{
					"provider_column_id": col.ID,
				}).Info("Provider column skipped due to unmet dependencies or run conditions")
				continue
			}

			// Set status to processing before execution
			we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, col.ID, workflowMsg.EventPayload.JobId, entities.CellStatusProcessing, nil, "", nil)

			// Execute provider column
			providerResult, providerErr := we.executeColumn(ctx, workflowMsg, col, rowID, rowIndex)
			if providerErr != nil {
				errorMsg := providerErr.Error()
				we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, col.ID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, errorMsg, nil)
				we.logger.WithError(ctx, redactedErr(providerErr)).WithFields(map[string]interface{}{
					"provider_column_id": col.ID,
				}).Warn("Provider column execution failed, continuing to next provider")
				continue
			}

			// Determine provider status and save result
			providerStatus := providerResult.Status
			if providerStatus == "" {
				providerStatus = entities.CellStatusCompleted
			}

			providerErrorMsg := ""
			if providerResult.Error != nil {
				providerErrorMsg = providerResult.Error.Error()
			} else if providerResult.SkipReason != "" {
				providerErrorMsg = providerResult.SkipReason
			}

			var providerValueToSave any
			if providerStatus == entities.CellStatusCompleted {
				// For multi-output providers, store the full JSON response so child columns
				// can be populated later and so providerCellMeetsThreshold can read RowResponse.
				providerOutputMapping := we.extractProviderOutputMapping(col)
				isMultiOutput := len(childColumnIDs) > 0 || len(providerOutputMapping) > 0
				if isMultiOutput && providerResult.Metadata != nil {
					if rawResponse, ok := providerResult.Metadata["raw_response"].(string); ok && rawResponse != "" {
						var fullJSON interface{}
						if jsonErr := json.Unmarshal([]byte(rawResponse), &fullJSON); jsonErr == nil {
							providerValueToSave = fullJSON
						} else {
							providerValueToSave = providerResult.Value
						}
					} else {
						providerValueToSave = providerResult.Value
					}
				} else {
					providerValueToSave = providerResult.Value
				}
			} else {
				providerValueToSave = nil
			}

			providerCell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, col.ID, workflowMsg.EventPayload.JobId, providerStatus, providerValueToSave, providerErrorMsg, providerResult.Metadata)
			we.lruCacheManager.SetColumnCache(rowID, col.ID, &entities.ColumnCacheEntry{
				CellData: providerCell,
				Value:    providerValueToSave,
			})

			we.logger.WithFields(ctx, map[string]interface{}{
				"provider_column_id": col.ID,
				"status":             providerStatus,
				"has_value":          providerValueToSave != nil,
			}).Info("Provider column execution completed")

			// Apply completion threshold: if a threshold is configured, only stop after
			// a provider whose response fills enough of the aggregated output fields.
			if providerStatus == entities.CellStatusCompleted && providerValueToSave != nil {
				if loadedTemplate != nil && loadedTemplate.CompletionThreshold != nil && *loadedTemplate.CompletionThreshold > 0 {
					var aggregatedOutputFields map[string]interface{}
					if err := json.Unmarshal([]byte(loadedTemplate.ActionOutputFields), &aggregatedOutputFields); err == nil && len(aggregatedOutputFields) > 0 {
						colActionID := ""
						if col.ActionID != nil {
							colActionID = *col.ActionID
						}
						totalOutputCount := parseTotalAggregatedFields(loadedTemplate.AggregatedOutputMapping)
						if we.providerCellMeetsThreshold(
							ctx,
							providerCell,
							colActionID,
							*loadedTemplate.CompletionThreshold,
							aggregatedOutputFields,
							totalOutputCount,
							loadedActionOutputPathMaps,
						) {
							we.logger.WithFields(ctx, map[string]interface{}{
								"provider_column_id": col.ID,
							}).Info("Provider met completion threshold - stopping provider execution early")
							break
						}
						we.logger.WithFields(ctx, map[string]interface{}{
							"provider_column_id": col.ID,
						}).Info("Provider below completion threshold - continuing to next provider")
						continue
					}
				}
				// No threshold configured: classic stop-after-first-success behaviour.
				break
			}
		}

		// Now execute the waterfall parent using the special waterfall parent handler
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":       targetColumn.ID,
			"waterfall_group": *targetColumn.WaterfallGroupID,
		}).Info("Executing waterfall parent column after providers")

		we.executeWaterfallParent(ctx, workflowMsg, targetColumn, rowID, childColumnIDs)
		return nil
	}

	// Step 3: Parse RunSettings from the appropriate config based on column type
	runSettings := we.parseRunSettings(targetColumn)

	// Step 4 & 5: Check dependencies and run conditions
	// This checks that all DependsOn columns have values (default check)
	// and then evaluates custom run conditions if specified
	shouldExecute, blockedStatus, blockedReason := we.evaluateConditionWithDependencies(ctx, runSettings, workflowMsg.EventPayload.JobId, rowID, targetColumn)
	if !shouldExecute {
		status := entities.CellStatusConditionNotMet
		reason := "condition_not_met"
		if blockedStatus != "" {
			status = blockedStatus
		}
		if blockedReason != "" {
			reason = blockedReason
		}
		conditionNotMetCell := we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, targetColumn.ID, workflowMsg.EventPayload.JobId, status, nil, reason, nil)
		// Clear any existing cached data for this cell
		we.lruCacheManager.SetColumnCache(rowID, targetColumn.ID, &entities.ColumnCacheEntry{
			CellData: conditionNotMetCell,
			Value:    nil,
		})
		we.logger.Info(ctx, "Column skipped due to unmet dependencies or run conditions")
		// Update child columns to idle status
		if err := we.updateChildStatusesToIdle(ctx, targetColumn, rowID, workflowMsg.EventPayload.JobId); err != nil {
			we.logger.WithError(ctx, err).Warn("Failed to update child statuses to idle")
		}
		return nil
	}

	// Set status to processing before execution
	we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, targetColumn.ID, workflowMsg.EventPayload.JobId, entities.CellStatusProcessing, nil, "", nil)

	// Step 6: Execute the column
	result, err := we.executeColumn(ctx, workflowMsg, targetColumn, rowID, rowIndex)
	if err != nil {
		errorMsg := err.Error()
		we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, targetColumn.ID, workflowMsg.EventPayload.JobId, entities.CellStatusFailed, nil, errorMsg, nil)
		we.logger.WithError(ctx, redactedErr(err)).Error("Column execution failed")
		// Update child columns to idle status
		if updateErr := we.updateChildStatusesToIdle(ctx, targetColumn, rowID, workflowMsg.EventPayload.JobId); updateErr != nil {
			we.logger.WithError(ctx, updateErr).Warn("Failed to update child statuses to idle")
		}
		return fmt.Errorf("column execution failed: %w", err)
	}

	// Step 7: Determine status and save result
	status := result.Status
	if status == "" {
		status = entities.CellStatusCompleted // Default to completed if not specified
	}

	errorMsg := ""
	if result.Error != nil {
		errorMsg = result.Error.Error()
	} else if result.SkipReason != "" {
		errorMsg = result.SkipReason
	}

	// For not_found and failed statuses, don't save the value to valueJson
	var valueToSave any
	if status == entities.CellStatusCompleted {
		valueToSave = result.Value
	} else {
		valueToSave = nil
	}

	saveMeta := result.Metadata
	if status == entities.CellStatusCompleted && currentInputHash != "" {
		copiedMeta := make(map[string]any, len(result.Metadata)+1)
		for k, v := range result.Metadata {
			copiedMeta[k] = v
		}
		copiedMeta["input_hash"] = currentInputHash
		saveMeta = copiedMeta
	}
	we.saveCellAndNotify(ctx, workflowMsg.EventPayload.TableInstanceID, rowID, targetColumn.ID, workflowMsg.EventPayload.JobId, status, valueToSave, errorMsg, saveMeta)

	// Update child columns to idle status if parent failed
	if isTerminalFailureStatus(status) {
		if err := we.updateChildStatusesToIdle(ctx, targetColumn, rowID, workflowMsg.EventPayload.JobId); err != nil {
			we.logger.WithError(ctx, err).Warn("Failed to update child statuses to idle")
		}
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id": columnID,
		"row_id":    rowID,
	}).Info("Column execution completed successfully")

	return nil
}
