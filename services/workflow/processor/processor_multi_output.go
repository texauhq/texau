package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// isProcessorMultiOutputAction returns true if the column's action has isProcessorMultiOutput: true
// in actionLabels. This signals that the processor API returns an array and each item should
// become its own table row.
func (we *WorkflowExecutor) isProcessorMultiOutputAction(ctx context.Context, column *entities.TableColumn) bool {
	if column.ActionID == nil || *column.ActionID == "" {
		return false
	}
	actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, *column.ActionID)
	if err != nil || actionRegistry == nil {
		return false
	}
	if actionRegistry.ActionLabels == "" || actionRegistry.ActionLabels == "{}" {
		return false
	}
	var labels map[string]interface{}
	if err := json.Unmarshal([]byte(actionRegistry.ActionLabels), &labels); err != nil {
		return false
	}
	val, ok := labels["isProcessorMultiOutput"]
	if !ok {
		return false
	}
	b, ok := val.(bool)
	return ok && b
}

// expandResultsOffKeepLimit is how many results a column with expand_results=false keeps.
const expandResultsOffKeepLimit = 10

// expandResultsDisabled reports whether the column asks to keep list results in one cell.
func (we *WorkflowExecutor) expandResultsDisabled(ctx context.Context, column *entities.TableColumn) bool {
	cfg := we.parseColumnConfig(ctx, column)
	return cfg != nil && cfg.ExpandResults != nil && !*cfg.ExpandResults
}

// keepResultsInOneCell turns every per-record extraction into a whole-list one holding at most
// expandResultsOffKeepLimit values, so buildChildCellsForRow writes one array per cell.
// Scalar transforms run per value here, because the whole-list path would apply them to the array.
func keepResultsInOneCell(extractions []childColumnExtraction) ([]childColumnExtraction, int) {
	out := make([]childColumnExtraction, len(extractions))
	count := 0
	for i, ext := range extractions {
		if !ext.isWholeList() {
			if len(ext.values) > expandResultsOffKeepLimit {
				ext.values = ext.values[:expandResultsOffKeepLimit]
			}
			kept := make([]interface{}, 0, len(ext.values))
			for _, v := range ext.values {
				if _, ok := v.([]interface{}); ok { // array param per record: one nested list per record
					kept = append(kept, v)
					continue
				}
				kept = append(kept, applyParamTransformsFromSchema(ext.paramSchema, v))
			}
			ext.values = kept
			schema := make(map[string]interface{}, len(ext.paramSchema))
			for k, v := range ext.paramSchema {
				if k != "transform" {
					schema[k] = v
				}
			}
			ext.paramSchema = schema
			ext.keepAll = true
		}
		out[i] = ext
		count = max(count, min(len(ext.values), expandResultsOffKeepLimit))
	}
	return out, count
}

// handleProcessorMultiOutput expands a processor column result into multiple rows when
// isProcessorMultiOutput: true is set on the action.
//
// Two expansion modes:
//
//   - Cross-table only: when every output_mapping entry targets the same foreign table,
//     N rows are created in THAT table (one per API result item). No new rows are added
//     to the source table. This is the common case where the enrichment "fan-out" belongs
//     in a dedicated results table.
//
//   - Same-table (or mixed): N-1 new rows are appended to the source table. The current
//     row keeps result[0]; each new source row gets result[i]. Cross-table child cells
//     (if any in mixed mode) are upserted separately so duplicates don't break the INSERT.
func (we *WorkflowExecutor) handleProcessorMultiOutput(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	rowID string,
	result *utils.ExecutionResult,
) ([]string, error) {
	if result == nil || result.Metadata == nil {
		return nil, nil
	}

	rawResponseStr, ok := result.Metadata["raw_response"].(string)
	if !ok || rawResponseStr == "" {
		return nil, nil
	}

	var apiResponse interface{}
	if err := json.Unmarshal([]byte(rawResponseStr), &apiResponse); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id": column.ID,
			"row_id":    rowID,
		}).Warn("processor multi-output: failed to parse raw_response as JSON")
		return nil, nil
	}

	extractions, apiResultCount, actionRegistry, err := we.preExtractChildColumnsForProcessor(ctx, column, apiResponse)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id": column.ID,
		}).Warn("processor multi-output: failed to extract child column values")
		return nil, nil
	}

	if apiResultCount <= 0 {
		return nil, nil
	}

	keepInOneCell := we.expandResultsDisabled(ctx, column)
	if keepInOneCell {
		extractions, apiResultCount = keepResultsInOneCell(extractions)
	}

	if actionRegistry != nil {
		pricing := engines.ParsePricingCredits(actionRegistry.PricingConfig)
		if pricing.PerRecord > 0 {
			if maxCount := processorMultiOutputMaxCount(actionRegistry); maxCount > 0 && apiResultCount > maxCount {
				we.logger.WithFields(ctx, map[string]interface{}{
					"column_id":        column.ID,
					"action_id":        *column.ActionID,
					"api_result_count": apiResultCount,
					"max_count":        maxCount,
				}).Warn("processor multi-output: API result count exceeds action max_count, truncating")
				extractions = capChildExtractions(extractions, maxCount)
				apiResultCount = maxCount
			}
		}
	}

	// Deduct credits once for per-record multi-output expansion.
	if actionRegistry != nil && column.ActionID != nil && *column.ActionID != "" {
		pricing := engines.ParsePricingCredits(actionRegistry.PricingConfig)
		if pricing.PerRecord > 0 {
			totalCredits := engines.CalculateTotalCredits(pricing, apiResultCount)
			_ = engines.SendCreditMessage(ctx, we.redisClient, we.logger, engines.CreditMessageParams{
				Action:         "success",
				Credits:        totalCredits,
				JobID:          workflowMsg.EventPayload.JobId,
				ColumnID:       column.ID,
				ActionID:       *column.ActionID,
				OrganizationID: workflowMsg.EventPayload.OrganizationID,
				WorkspaceID:    workflowMsg.EventPayload.WorkspaceID,
				UserID:         workflowMsg.EventPayload.UserID,
				TableID:        workflowMsg.EventPayload.TableInstanceID,
			})
		}
	}

	if keepInOneCell {
		// One call writes the whole arrays to the source row; no rows are created.
		_, _, err := we.expandSameTableOrMixedMultiOutput(ctx, workflowMsg, column, rowID, result.Value, extractions, 1, nil, true)
		return nil, err
	}

	// If every output_mapping entry points to the same target table, create rows there
	// instead of in the source table. The source table is left unchanged (only the parent
	// processor cell was already saved by the caller before this function runs).
	if crossTableID := crossTableOnlyTarget(extractions); crossTableID != "" {
		we.handleCrossTableOnlyMultiOutput(
			ctx, workflowMsg, column, rowID, crossTableID, extractions, apiResultCount,
			providerItemKeys(actionRegistry, apiResponse, apiResultCount),
		)
		return nil, nil
	}

	newRowIDs, _, err := we.expandSameTableOrMixedMultiOutput(
		ctx, workflowMsg, column, rowID, result.Value, extractions, apiResultCount,
		providerItemKeys(actionRegistry, apiResponse, apiResultCount), true,
	)
	return newRowIDs, err
}

// expandSameTableOrMixedMultiOutput writes a list column's results to the source table.
// itemKeys holds a provider id per result ("" when there is none). A result whose id a row
// of this list already holds is written to that row (only its list values), so a re-run does
// not add it again; the rest become new rows. Only new row IDs are returned, so later columns
// run on them and not again on matched rows. stored counts the results written to any row.
func (we *WorkflowExecutor) expandSameTableOrMixedMultiOutput(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	rowID string,
	parentValue interface{},
	extractions []childColumnExtraction,
	apiResultCount int,
	itemKeys []string,
	publishSourceRowUpdated bool,
) ([]string, int, error) {
	newRowIDs, stored, err := we.expandListRowsOnce(ctx, workflowMsg, column, rowID, parentValue, extractions, apiResultCount, itemKeys, publishSourceRowUpdated)
	if isUniqueViolation(err) {
		// Another run of this row inserted one of the same results first: match again.
		// One retry; a third run racing on the same row fails the list cell.
		newRowIDs, stored, err = we.expandListRowsOnce(ctx, workflowMsg, column, rowID, parentValue, extractions, apiResultCount, itemKeys, publishSourceRowUpdated)
	}
	return newRowIDs, stored, err
}

func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
}

func (we *WorkflowExecutor) expandListRowsOnce(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	rowID string,
	parentValue interface{},
	extractions []childColumnExtraction,
	apiResultCount int,
	itemKeys []string,
	publishSourceRowUpdated bool,
) (newRowIDs []string, stored int, err error) {
	if apiResultCount <= 0 {
		return nil, 0, nil
	}

	jobID := workflowMsg.EventPayload.JobId
	tableInstanceID := workflowMsg.EventPayload.TableInstanceID
	userID := workflowMsg.EventPayload.UserID
	maxCellBytes := we.expansionCellPayloadLimit(workflowMsg.EventPayload)

	keys := listItemKeys(rowID, column.ID, itemKeys, apiResultCount)
	owners, err := we.listItemOwners(ctx, tableInstanceID, keys)
	if err != nil {
		return nil, 0, err
	}
	srcIdx := sourceResultIndex(rowID, keys, owners, we.storedSourceKey(jobID, rowID, column.ID))
	if srcIdx == 0 && keys[0] != "" && owners[keys[0]] != rowID {
		// Remember which business the source row holds so a re-run maps it back here.
		if err := we.dataManager.SetRowExpansionKey(ctx, rowID, keys[0]); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id": column.ID,
				"row_id":    rowID,
			}).Warn("processor multi-output: failed to store the source row's item key")
		}
	}

	// ── Same-table (or mixed) path ────────────────────────────────────────────────────
	// Save child cells for the current row (result srcIdx, usually 0). With srcIdx -1 the
	// source row keeps the business it holds, which is not in this run's results.
	var firstErr error
	childCellsSaved := false
	if srcIdx >= 0 && len(extractions) > 0 {
		childCells := we.buildChildCellsForRow(ctx, rowID, jobID, srcIdx, extractions, userID, tableInstanceID)
		var upsertedCells []entities.CellData
		if len(childCells) > 0 {
			upsertedCells = deduplicateCells(childCells)
			for i := range upsertedCells {
				capExpansionCell(&upsertedCells[i], maxCellBytes)
			}
			if err := we.dataManager.BulkUpsertCells(ctx, upsertedCells); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"column_id": column.ID,
					"row_id":    rowID,
				}).Warn("processor multi-output: failed to save child cells for current row")
				firstErr = fmt.Errorf("upsert child cells for current row: %w", err)
			} else {
				childCellsSaved = true
			}
		}

		// Keep lruCacheManager in sync for rowID's same-table child cells so downstream
		// derived columns, run_conditions, and re-runs see the updated values (and never
		// read stale cached values when a child extraction is nil/skipped on a re-run).
		if firstErr == nil && we.lruCacheManager != nil {
			upsertedRowColIDs := make(map[string]struct{}, len(upsertedCells))
			for i := range upsertedCells {
				if upsertedCells[i].RowID != rowID {
					continue
				}
				cellCopy := upsertedCells[i]
				we.lruCacheManager.SetColumnCache(rowID, cellCopy.ColumnID, &entities.ColumnCacheEntry{
					CellData: &cellCopy,
					Value:    cellCopy.Value,
				})
				upsertedRowColIDs[cellCopy.ColumnID] = struct{}{}
			}
			for _, ext := range extractions {
				if ext.targetTableID != "" {
					continue
				}
				if _, ok := upsertedRowColIDs[ext.childColID]; ok {
					continue
				}
				idleCell := entities.CellData{
					RowID:                 rowID,
					ColumnID:              ext.childColID,
					JobID:                 jobID,
					ProcessingStatus:      entities.CellStatusIdle,
					WaterfallExecutionLog: "[]",
				}
				we.lruCacheManager.SetColumnCache(rowID, ext.childColID, &entities.ColumnCacheEntry{
					CellData: &idleCell,
					Value:    nil,
				})
			}
		}
	}
	if srcIdx >= 0 {
		stored = 1
	}

	// Split the other results into rows of this list that already hold them and new rows.
	seen := make(map[string]bool)
	if srcIdx >= 0 && keys[srcIdx] != "" {
		seen[keys[srcIdx]] = true
	}
	var matchedIDs []string
	var matchedCells []entities.CellData
	candidates := make([]int, 0, apiResultCount)
	for i := 0; i < apiResultCount; i++ {
		if i == srcIdx {
			continue
		}
		if k := keys[i]; k != "" {
			if seen[k] {
				continue // the provider returned the same record twice
			}
			seen[k] = true
			if owner := owners[k]; owner != "" {
				// Only the list values: copied inputs and the list cell stay as the user left them.
				matchedIDs = append(matchedIDs, owner)
				for _, c := range we.buildChildCellsForRow(ctx, owner, jobID, i, extractions, userID, tableInstanceID) {
					// The list cell with this job's id marks rows this job created (resumeExpandedRows).
					if c.ColumnID != column.ID {
						matchedCells = append(matchedCells, c)
					}
				}
				continue
			}
		}
		candidates = append(candidates, i)
	}
	if len(matchedCells) > 0 {
		for i := range matchedCells {
			capExpansionCell(&matchedCells[i], maxCellBytes)
		}
		if err := we.dataManager.BulkUpsertCells(ctx, deduplicateCells(matchedCells)); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":    column.ID,
				"matched_rows": len(matchedIDs),
			}).Warn("processor multi-output: failed to refresh existing list rows")
			if firstErr == nil {
				firstErr = fmt.Errorf("upsert child cells for existing list rows: %w", err)
			}
		}
	}
	stored += len(matchedIDs)

	updatedRowIDs := matchedIDs
	if childCellsSaved && publishSourceRowUpdated {
		updatedRowIDs = append([]string{rowID}, matchedIDs...)
	}
	if len(updatedRowIDs) > 0 {
		go we.publishRowUpdatedEvent(context.Background(), tableInstanceID, updatedRowIDs)
	}

	if len(candidates) == 0 {
		return nil, stored, firstErr
	}

	// Apply plan row expansion limit to the new rows
	maxExpansion := we.config.MaxRowExpansionLimit
	if maxExpansion <= 0 {
		maxExpansion = 1000
	}
	newRowsCount := len(candidates)
	if newRowsCount > maxExpansion {
		we.logger.WithFields(ctx, map[string]interface{}{
			"rows_to_create": newRowsCount,
			"max_limit":      maxExpansion,
			"column_id":      column.ID,
		}).Warn("processor multi-output: new row count exceeds plan limit, truncating")
		newRowsCount = maxExpansion
	}
	newRowsCount, releaseRows := we.reserveJobExpansionRows(ctx, jobID, column.ID, newRowsCount)
	if newRowsCount == 0 {
		return nil, stored, firstErr
	}
	candidates = candidates[:newRowsCount]

	newRows := make([]entities.TableRow, 0, newRowsCount)
	newRowIDs = make([]string, 0, newRowsCount)
	now := time.Now()
	for i, resultIndex := range candidates {
		rowUUID, _ := uuid.NewV7()
		rowIDStr := rowUUID.String()
		// A result without a provider id still records which list column made the row.
		key := keys[resultIndex]
		if key == "" {
			key = rowID + ":" + column.ID + ":new:" + rowIDStr
		}
		newRows = append(newRows, entities.TableRow{
			ID:              rowIDStr,
			TableInstanceID: tableInstanceID,
			Version:         1,
			ExecutionCount:  0,
			CreatedByUserID: &userID,
			UpdatedByUserID: &userID,
			CreatedAt:       now.Add(time.Duration(i) * time.Microsecond),
			UpdatedAt:       now.Add(time.Duration(i) * time.Microsecond),
			ExpansionKey:    &key,
		})
		newRowIDs = append(newRowIDs, rowIDStr)
	}

	// Build a set of the new source-table row IDs to distinguish same-table cells from
	// cross-table cells: same-table go into BulkCreateTableRowsWithCells (plain INSERT
	// is safe since the rows are brand-new); cross-table go into BulkUpsertCells (ON
	// CONFLICT DO UPDATE) because target rows already exist after GetOrCreateRowIDByIndex.
	newRowIDSet := make(map[string]struct{}, len(newRowIDs))
	for _, id := range newRowIDs {
		newRowIDSet[id] = struct{}{}
	}

	sameTableCells := make([]entities.CellData, 0)
	crossTableCells := make([]entities.CellData, 0)
	sourceCells := we.fanOutSourceCells(ctx, jobID, column, rowID, extractions)
	copiedCells := make([]entities.CellData, 0, len(sourceCells))
	for _, src := range sourceCells {
		cell := *src
		cell.ID = ""
		cell.RowVersion = 0
		cell.CreatedAt, cell.UpdatedAt = time.Time{}, time.Time{}
		capExpansionCell(&cell, maxCellBytes)
		copiedCells = append(copiedCells, cell)
	}

	parentCell := entities.CellData{
		ColumnID:              column.ID,
		JobID:                 jobID,
		ProcessingStatus:      entities.CellStatusCompleted,
		WaterfallExecutionLog: "[]",
	}
	parentErr := data.SetValueInCell(&parentCell, parentValue)
	if parentErr != nil {
		we.logger.WithError(ctx, parentErr).WithFields(map[string]interface{}{
			"row_id":    rowID,
			"column_id": column.ID,
		}).Warn("processor multi-output: failed to set parent cell value for new rows")
	} else {
		capExpansionCell(&parentCell, maxCellBytes)
	}

	for i, newRowID := range newRowIDs {
		resultIndex := candidates[i]

		// Copy earlier inputs and enrichments so later columns can run on the expanded rows.
		for _, cell := range copiedCells {
			cell.RowID = newRowID
			sameTableCells = append(sameTableCells, cell)
		}
		if parentErr == nil {
			cell := parentCell
			cell.RowID = newRowID
			sameTableCells = append(sameTableCells, cell)
		}

		rowChildCells := we.buildChildCellsForRow(ctx, newRowID, jobID, resultIndex, extractions, userID, tableInstanceID)
		for _, cell := range rowChildCells {
			capExpansionCell(&cell, maxCellBytes)
			if _, isSameTable := newRowIDSet[cell.RowID]; isSameTable {
				sameTableCells = append(sameTableCells, cell)
			} else {
				crossTableCells = append(crossTableCells, cell)
			}
		}
	}

	if err := we.dataManager.BulkCreateTableRowsWithCells(ctx, newRows, sameTableCells); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id":  column.ID,
			"rows_count": len(newRows),
		}).Error("processor multi-output: failed to create new source rows")
		releaseRows()
		return nil, stored, fmt.Errorf("create new source rows: %w", err)
	}
	stored += len(newRowIDs)

	if len(crossTableCells) > 0 {
		if err := we.dataManager.BulkUpsertCells(ctx, deduplicateCells(crossTableCells)); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":   column.ID,
				"cells_count": len(crossTableCells),
			}).Warn("processor multi-output: failed to upsert cross-table cells for new rows")
			if firstErr == nil {
				firstErr = fmt.Errorf("upsert cross-table cells for new rows: %w", err)
			}
		}
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":         column.ID,
		"row_id":            rowID,
		"rows_created":      len(newRows),
		"rows_matched":      len(matchedIDs),
		"same_table_cells":  len(sameTableCells),
		"cross_table_cells": len(crossTableCells),
	}).Info("processor multi-output: created new source rows")

	// Notify the new rows as "row_added" so the frontend appends them to its data array
	// and bumps its totalRows counter — a "row_updated" for an unknown rowId is silently
	// dropped by the frontend, which is why the expanded rows were previously invisible.
	go we.publishRowAddedEvent(context.Background(), tableInstanceID, newRowIDs)

	return newRowIDs, stored, firstErr
}

// listItemKeys builds each result's expansion key, <sourceRowID>:<columnID>:<provider id>,
// or "" when the result has no provider id. Never keyed by name or result order.
func listItemKeys(rowID, columnID string, itemKeys []string, count int) []string {
	keys := make([]string, count)
	for i := 0; i < count && i < len(itemKeys); i++ {
		if itemKeys[i] != "" {
			keys[i] = rowID + ":" + columnID + ":" + itemKeys[i]
		}
	}
	return keys
}

// listItemOwners maps each key a live row already holds to that row.
func (we *WorkflowExecutor) listItemOwners(ctx context.Context, tableInstanceID string, keys []string) (map[string]string, error) {
	var lookup []string
	for _, k := range keys {
		if k != "" {
			lookup = append(lookup, k)
		}
	}
	if len(lookup) == 0 {
		return nil, nil
	}
	owners, err := we.dataManager.MatchExpansionKeys(ctx, tableInstanceID, lookup)
	if err != nil {
		return nil, fmt.Errorf("match list rows: %w", err)
	}
	return owners, nil
}

// storedSourceKey is the item key the source row stored for this list column on an earlier run.
func (we *WorkflowExecutor) storedSourceKey(jobID, rowID, columnID string) string {
	jobCache, ok := we.lruCacheManager.GetJobCache(jobID)
	if !ok || jobCache == nil {
		return ""
	}
	if key := jobCache.ExpansionKeys[rowID]; strings.HasPrefix(key, rowID+":"+columnID+":") {
		return key
	}
	return ""
}

// sourceResultIndex picks the result written to the source row: the one whose key the source
// row holds, else result 0. It is -1 when the source row holds a business this run did not
// return, or result 0 belongs to another row; the source row then keeps what it has.
func sourceResultIndex(rowID string, keys []string, owners map[string]string, storedKey string) int {
	for i, k := range keys {
		if k != "" && owners[k] == rowID {
			return i
		}
	}
	if storedKey != "" || (keys[0] != "" && owners[keys[0]] != "") {
		return -1
	}
	return 0
}

// listItemIDParams names the output param that holds each result's stable provider id.
var listItemIDParams = map[string]string{
	"texau-linkedin-job-search":               "job_id",
	"texau-lead-search":                       "linkedin_url",
	"texau-linkedin-company-employees-search": "profile_id",
	"texau-post-comments":                     "comment_id",
	"texau-post-keyword-search":               "post_urn",
	"texau-profile-posts":                     "post_id",
	"texau-youtube-search":                    "video_id",
	"texau-youtube-channel-videos":            "video_id",
	"texau-search-bing":                       "result_url",
	"lemlist-get-many-campaigns":              "campaign_id",
}

// providerItemKeys returns one key per result from the provider's own id, read from the
// raw response even when the user did not map it. Google Maps returns placeId outside the
// output schema. Never match by name, result order, or a key supplied by a custom action.
func providerItemKeys(action *entities.ActionRegistry, response any, count int) []string {
	if action == nil || action.OrganizationID != nil {
		return nil
	}
	switch action.ActionKey {
	case "texau-google-maps-places-scraper-sync", "texau-google-maps-places-scraper-sync-using-url":
		if wrapped, ok := response.(map[string]any); ok {
			response = wrapped["results"]
		}
		records, ok := response.([]any)
		if !ok || len(records) < count {
			return nil
		}
		keys := make([]string, count)
		for i, raw := range records[:count] {
			record, _ := raw.(map[string]any)
			keys[i] = itemKey("google-maps", record["placeId"])
		}
		return keys
	}
	param := listItemIDParams[action.ActionKey]
	if param == "" {
		return nil
	}
	var schema []struct{ Name, OutputPath string }
	if err := json.Unmarshal([]byte(action.OutputParameterSchema), &schema); err != nil {
		return nil
	}
	for _, p := range schema {
		if p.Name != param || p.OutputPath == "" {
			continue
		}
		ids, err := utils.ExtractWithPositionPreservation(response, p.OutputPath)
		if err != nil || len(ids) != count {
			return nil
		}
		return itemKeys(action.ActionKey, ids)
	}
	return nil
}

func itemKeys(prefix string, ids []any) []string {
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = itemKey(prefix, id)
	}
	return keys
}

// itemKey is "" when the id is missing or unusable as a key.
func itemKey(prefix string, v any) string {
	var id string
	switch val := v.(type) {
	case string:
		id = strings.TrimSpace(val)
	case float64:
		id = strconv.FormatFloat(val, 'f', -1, 64)
	}
	if id == "" || len(id) > 512 || strings.ContainsRune(id, 0) {
		return ""
	}
	return prefix + ":" + id
}

// Keep the first occurrence of a provider ID within a run. Results without
// a stable ID remain separate, even when their names are identical.
func identifyExpansionRows(rows []entities.ExpansionRow, keys []string) []entities.ExpansionRow {
	if len(keys) == 0 {
		return rows
	}
	seen := make(map[string]bool)
	kept := rows[:0]
	for i, row := range rows {
		if i < len(keys) && keys[i] != "" {
			if seen[keys[i]] {
				continue
			}
			seen[keys[i]] = true
			row.Key = keys[i]
		}
		kept = append(kept, row)
	}
	return kept
}

// Reserve all target rows and write their cells under one table lock.
func (we *WorkflowExecutor) handleCrossTableOnlyMultiOutput(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	sourceRowID string,
	targetTableID string,
	extractions []childColumnExtraction,
	apiResultCount int,
	recordKeys []string,
) {
	jobID := workflowMsg.EventPayload.JobId
	maxCellBytes := we.expansionCellPayloadLimit(workflowMsg.EventPayload)
	userID := workflowMsg.EventPayload.UserID
	sourceTableID := workflowMsg.EventPayload.TableInstanceID

	maxExpansion := we.config.MaxRowExpansionLimit
	if maxExpansion <= 0 {
		maxExpansion = 1000
	}
	if apiResultCount > maxExpansion {
		we.logger.WithFields(ctx, map[string]interface{}{
			"rows_to_create": apiResultCount,
			"max_limit":      maxExpansion,
			"column_id":      column.ID,
		}).Warn("processor multi-output: cross-table result count exceeds plan limit, truncating")
		apiResultCount = maxExpansion
	}

	// Build one cell group per result. Row IDs are assigned by ReserveExpansionRowsWithCells.
	rowCells := make([]entities.ExpansionRow, 0, apiResultCount)
	for i := 0; i < apiResultCount; i++ {
		seen := make(map[string]struct{}, len(extractions))
		cellsForRow := make([]entities.CellData, 0, len(extractions))
		for _, ext := range extractions {
			var childValue interface{}
			if utils.IsArrayParam(ext.paramSchema) {
				if len(ext.values) > 0 {
					childValue = ext.values
				}
			} else if i < len(ext.values) {
				childValue = ext.values[i]
			}
			childValue = applyParamTransformsFromSchema(ext.paramSchema, childValue)
			if childValue == nil {
				continue
			}
			if _, dup := seen[ext.childColID]; dup {
				continue
			}
			seen[ext.childColID] = struct{}{}
			cell := entities.CellData{
				ColumnID:              ext.childColID,
				JobID:                 jobID,
				ProcessingStatus:      entities.CellStatusCompleted,
				WaterfallExecutionLog: "[]",
			}
			if err := data.SetValueInCell(&cell, childValue); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"result_index": i,
					"column_id":    ext.childColID,
				}).Warn("processor multi-output: failed to set cross-table cell value")
				continue
			}
			capExpansionCell(&cell, maxCellBytes)
			cellsForRow = append(cellsForRow, cell)
		}
		rowCells = append(rowCells, entities.ExpansionRow{Cells: deduplicateCells(cellsForRow)})
	}

	rowCells = identifyExpansionRows(rowCells, recordKeys)
	reservedRowIDs, existingReservedCount, err := we.dataManager.ReserveExpansionRowsWithCells(ctx, targetTableID, rowCells, userID)
	if err == nil && len(reservedRowIDs) != len(rowCells) {
		err = fmt.Errorf("reserved %d rows, expected %d", len(reservedRowIDs), len(rowCells))
	}
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id":    column.ID,
			"target_table": targetTableID,
			"rows_count":   len(rowCells),
		}).Error("processor multi-output: failed to reserve cross-table rows and write cells")
		// Fall through to notify the source row even on failure.
	} else {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":    column.ID,
			"target_table": targetTableID,
			"rows_filled":  existingReservedCount,
			"rows_created": len(reservedRowIDs) - existingReservedCount,
		}).Info("processor multi-output: cross-table expansion complete")

		// Reused rows already existed -> row_updated; overflow rows are new -> row_added.
		if existingReservedCount > 0 {
			go we.publishRowUpdatedEvent(context.Background(), targetTableID, reservedRowIDs[:existingReservedCount])
		}
		if existingReservedCount < len(reservedRowIDs) {
			go we.publishRowAddedEvent(context.Background(), targetTableID, reservedRowIDs[existingReservedCount:])
		}
	}
	// Notify source table subscribers that the triggering row finished processing.
	go we.publishRowUpdatedEvent(context.Background(), sourceTableID, []string{sourceRowID})
}

// crossTableOnlyTarget returns the target table ID when every extraction in the output_mapping
// points to the same foreign table. Returns "" if any extraction is same-table or if
// extractions map to different target tables.
func crossTableOnlyTarget(extractions []childColumnExtraction) string {
	if len(extractions) == 0 {
		return ""
	}
	targetTableID := extractions[0].targetTableID
	if targetTableID == "" {
		return ""
	}
	for _, ext := range extractions[1:] {
		if ext.targetTableID != targetTableID {
			return ""
		}
	}
	return targetTableID
}

// deduplicateCells returns a new slice with only the last cell for each (rowID, columnID) pair,
// preserving first-occurrence order. This prevents PostgreSQL's "ON CONFLICT DO UPDATE command
// cannot affect row a second time" error when two output_mapping params resolve to the same
// target column.
func deduplicateCells(cells []entities.CellData) []entities.CellData {
	// Two-pass: first pass builds ordered keys and tracks last value per key.
	keyOrder := make([]string, 0, len(cells))
	lastValue := make(map[string]entities.CellData, len(cells))
	for _, c := range cells {
		key := c.RowID + "\x00" + c.ColumnID
		if _, exists := lastValue[key]; !exists {
			keyOrder = append(keyOrder, key)
		}
		lastValue[key] = c
	}
	if len(keyOrder) == len(cells) {
		return cells // no duplicates
	}
	out := make([]entities.CellData, len(keyOrder))
	for i, key := range keyOrder {
		out[i] = lastValue[key]
	}
	return out
}

func processorMultiOutputMaxCount(actionRegistry *entities.ActionRegistry) int {
	if actionRegistry == nil || actionRegistry.ActionConfig == nil || *actionRegistry.ActionConfig == "" {
		return 0
	}

	var actionConfig map[string]interface{}
	if err := json.Unmarshal([]byte(*actionRegistry.ActionConfig), &actionConfig); err != nil {
		var tempStr string
		if err2 := json.Unmarshal([]byte(*actionRegistry.ActionConfig), &tempStr); err2 != nil {
			return 0
		}
		if err3 := json.Unmarshal([]byte(tempStr), &actionConfig); err3 != nil {
			return 0
		}
	}
	pagination, ok := actionConfig["pagination"].(map[string]interface{})
	if !ok {
		return 0
	}

	switch v := pagination["max_count"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		var maxCount int
		if _, err := fmt.Sscanf(v, "%d", &maxCount); err == nil {
			return maxCount
		}
	}
	return 0
}

func capChildExtractions(extractions []childColumnExtraction, maxCount int) []childColumnExtraction {
	if maxCount <= 0 {
		return extractions
	}
	capped := make([]childColumnExtraction, len(extractions))
	for i, ext := range extractions {
		capped[i] = ext
		if !ext.isWholeList() && len(ext.values) > maxCount {
			values := make([]interface{}, maxCount)
			copy(values, ext.values[:maxCount])
			capped[i].values = values
		}
	}
	return capped
}

// preExtractChildColumnsForProcessor extracts child column values from a processor column's
// API response, mirroring preExtractChildColumns in datasource_executor.go but reading
// ProcessorConfig.OutputMapping instead of DatasourceConfig.OutputMapping.
func (we *WorkflowExecutor) preExtractChildColumnsForProcessor(
	ctx context.Context,
	column *entities.TableColumn,
	apiResponse interface{},
) ([]childColumnExtraction, int, *entities.ActionRegistry, error) {
	columnConfig := we.parseColumnConfig(ctx, column)
	if columnConfig == nil || len(columnConfig.OutputMapping) == 0 {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": column.ID,
		}).Warn("processor multi-output: no output mapping found in column config")
		return nil, 0, nil, nil
	}

	var outputParamSchema []map[string]interface{}
	var actionRegistry *entities.ActionRegistry
	if column.ActionID != nil && *column.ActionID != "" {
		var err error
		actionRegistry, err = we.dataManager.GetActionRegistryFromDB(ctx, *column.ActionID)
		if err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"action_id": *column.ActionID,
			}).Warn("processor multi-output: failed to get ActionRegistry")
		} else if actionRegistry != nil && actionRegistry.OutputParameterSchema != "" {
			var schemaArray []interface{}
			if err := json.Unmarshal([]byte(actionRegistry.OutputParameterSchema), &schemaArray); err == nil {
				for _, item := range schemaArray {
					if m, ok := item.(map[string]interface{}); ok {
						outputParamSchema = append(outputParamSchema, m)
					}
				}
			}
		}
	}

	if len(outputParamSchema) == 0 {
		return nil, 0, actionRegistry, fmt.Errorf("no output parameter schema found for action %v", column.ActionID)
	}

	var extractions []childColumnExtraction
	maxLen := 0

	for _, paramSchema := range outputParamSchema {
		paramName := utils.GetString(paramSchema, "name")
		jsonPath := utils.GetString(paramSchema, "outputPath")
		if jsonPath == "" {
			continue
		}

		rawColRef, exists := columnConfig.OutputMapping[paramName]
		if !exists {
			continue
		}

		childColID := rawColRef
		var targetTableID string
		if ref, ok := utils.ParseCrossTableRef(rawColRef); ok {
			// Nothing may be written to a table outside the run table's workspace.
			if err := we.dataManager.CheckCrossTableTarget(ctx, column.TableInstanceID, ref.TableInstanceID, ref.ColumnID); err != nil {
				return nil, 0, actionRegistry, fmt.Errorf("output %q: %w", paramName, err)
			}
			childColID = ref.ColumnID
			targetTableID = ref.TableInstanceID
		}

		results, perRecord, err := utils.ExtractOutputParamValues(apiResponse, jsonPath, paramSchema, outputParamSchema)
		if err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"param_name": paramName,
				"json_path":  jsonPath,
			}).Warn("processor multi-output: failed to extract values, skipping param")
			continue
		}

		ext := childColumnExtraction{
			paramName:     paramName,
			childColID:    childColID,
			targetTableID: targetTableID,
			values:        results,
			paramSchema:   paramSchema,
			perRecord:     perRecord,
		}
		extractions = append(extractions, ext)
		maxLen = max(maxLen, ext.resultCount())
	}

	return extractions, maxLen, actionRegistry, nil
}

// fanOutSourceCells returns the source row's cells for the columns before the fan-out column
// in table order, which a row added by the fan-out copies. Cells written by the fan-out
// itself are left out. It returns nil when the job cache is gone or the read fails.
func (we *WorkflowExecutor) fanOutSourceCells(
	ctx context.Context,
	jobID string,
	column *entities.TableColumn,
	rowID string,
	extractions []childColumnExtraction,
) []*entities.CellData {
	jobCache, ok := we.lruCacheManager.GetJobCache(jobID)
	if !ok || jobCache == nil {
		return nil
	}
	skip := map[string]bool{column.ID: true}
	for _, ext := range extractions {
		skip[ext.childColID] = true
	}
	earlier := make(map[string]bool)
	for id, col := range jobCache.Columns {
		if col != nil && !skip[id] && col.ColumnOrder < column.ColumnOrder {
			earlier[id] = true
		}
	}
	if len(earlier) == 0 {
		return nil
	}
	cells, err := we.dataManager.GetCellsByRow(ctx, rowID, nil)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id": column.ID,
			"row_id":    rowID,
		}).Warn("processor multi-output: failed to read source row cells; new rows get only fan-out cells")
		return nil
	}
	out := make([]*entities.CellData, 0, len(earlier))
	for id, cell := range cells {
		if earlier[id] && cell != nil {
			out = append(out, cell)
		}
	}
	return out
}

// jobRowExpansionFactor caps the rows list columns may add in one job at
// MaxRowExpansionLimit times this factor (MaxRowExpansionLimit alone caps one call).
const jobRowExpansionFactor = 5

// reserveJobExpansionRows takes up to want rows from the job's expansion budget and
// returns how many it took plus a func that gives them back (for a failed insert).
// Without a job cache there is no job budget and want is returned as is.
func (we *WorkflowExecutor) reserveJobExpansionRows(ctx context.Context, jobID, columnID string, want int) (int, func()) {
	jobCache, ok := we.lruCacheManager.GetJobCache(jobID)
	if !ok || jobCache == nil || want <= 0 {
		return want, func() {}
	}
	limit := we.config.MaxRowExpansionLimit
	if limit <= 0 {
		limit = 1000
	}
	jobCap := int64(limit * jobRowExpansionFactor)
	total := atomic.AddInt64(&jobCache.ExpandedRowsCreated, int64(want))
	got := int64(want)
	if total > jobCap {
		got = max(0, jobCap-(total-int64(want)))
		atomic.AddInt64(&jobCache.ExpandedRowsCreated, got-int64(want))
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":      columnID,
			"rows_requested": want,
			"rows_allowed":   got,
			"job_cap":        jobCap,
		}).Warn("processor multi-output: job row expansion cap reached, truncating")
	}
	return int(got), func() { atomic.AddInt64(&jobCache.ExpandedRowsCreated, -got) }
}

// expandedRowIDsMetadataKey carries the rows a paginated list column created back to the
// row executor, which removes it before saving the cell.
const expandedRowIDsMetadataKey = "processor_multi_output_new_row_ids"

// runExpandedRows runs the columns after a list column on the rows it just created, one by
// one in the source row's worker. A created row never runs the list column that made it or
// that column's mapped outputs; a later list column can still expand it again.
func (we *WorkflowExecutor) runExpandedRows(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	jobCache *entities.JobCache,
	column *entities.TableColumn,
	sourceRowID string,
	rowIndex int,
	childRowIDs []string,
) {
	sequence := expandedRowSequence(jobCache, column, we.parseColumnConfig(ctx, column))
	if len(sequence) == 0 {
		return
	}
	jobID := workflowMsg.EventPayload.JobId
	tableID := workflowMsg.EventPayload.TableInstanceID

	for _, childRowID := range childRowIDs {
		if ctx.Err() != nil || we.isJobCancelled(ctx, jobID) {
			return
		}
		atomic.AddInt32(&jobCache.ExpandedRowsRun, 1)
		err := we.executeRowColumns(ctx, workflowMsg, jobCache, childRowID, rowIndex, nil, sequence)
		we.lruCacheManager.DeleteRowCache(childRowID)
		switch {
		case err == nil:
			atomic.AddInt32(&jobCache.ExpandedRowsCompleted, 1)
			we.publishRowUpdatedEvent(context.Background(), tableID, []string{childRowID})
		case errors.Is(err, ratelimit.ErrScheduledRetry):
			atomic.AddInt32(&jobCache.ExpandedRowsScheduledRetry, 1)
		case errors.Is(err, context.Canceled) || ctx.Err() != nil:
			return
		default:
			atomic.AddInt32(&jobCache.ExpandedRowsFailed, 1)
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":     column.ID,
				"source_row_id": sourceRowID,
				"row_id":        childRowID,
			}).Warn("Row added by list column failed")
		}
	}
}

// expandedRowSequence returns the job's columns that come after column in table order,
// leaving out column and the columns its output_mapping fills. Waterfall providers take
// their parent's order so a waterfall group runs whole or not at all.
func expandedRowSequence(jobCache *entities.JobCache, column *entities.TableColumn, cfg *entities.ColumnConfig) []string {
	skip := map[string]bool{column.ID: true}
	if cfg != nil {
		for _, ref := range cfg.OutputMapping {
			if crossRef, ok := utils.ParseCrossTableRef(ref); ok {
				ref = crossRef.ColumnID
			}
			skip[ref] = true
		}
	}
	var sequence []string
	for _, id := range jobCache.ColumnSequence {
		col := jobCache.Columns[id]
		if col == nil || skip[id] {
			continue
		}
		order := col.ColumnOrder
		if col.IsWaterfallProvider() {
			if parent := jobCache.Columns[*col.ParentColumnID]; parent != nil {
				order = parent.ColumnOrder
			}
		}
		if order > column.ColumnOrder {
			sequence = append(sequence, id)
		}
	}
	return sequence
}

// listColumnOf returns the list column that created rowID, read from the row's expansion key
// (<sourceRowID>:<columnID>:<item>). A source row's own key and a cross-table key name none.
func listColumnOf(rowID, key string) string {
	parts := strings.SplitN(key, ":", 3)
	if len(parts) < 3 || parts[0] == rowID {
		return ""
	}
	return parts[1]
}

// resumeExpandedRows runs later columns on the rows a list cell created in this job when a
// re-driven job skips that finished cell. Rows already run are skipped cell by cell.
func (we *WorkflowExecutor) resumeExpandedRows(ctx context.Context, workflowMsg *entities.WorkflowMessage, jobCache *entities.JobCache, column *entities.TableColumn, rowID string, rowIndex int) {
	if column.ColumnType != "processor" || !we.isProcessorMultiOutputAction(ctx, column) {
		return
	}
	p := workflowMsg.EventPayload
	ids, err := we.dataManager.GetExpansionChildRowIDs(ctx, p.TableInstanceID, rowID, column.ID, p.JobId)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id": column.ID,
			"row_id":    rowID,
		}).Warn("processor multi-output: failed to load created rows to resume")
		return
	}
	if len(ids) > 0 {
		we.runExpandedRows(ctx, workflowMsg, jobCache, column, rowID, rowIndex, ids)
	}
}

// loadExpansionKeys retries once: running without the keys would let a list column run
// again on rows it created.
func (we *WorkflowExecutor) loadExpansionKeys(ctx context.Context, rowIDs []string) (map[string]string, error) {
	keys, err := we.dataManager.GetRowExpansionKeys(ctx, rowIDs)
	if err != nil {
		we.logger.WithError(ctx, err).Warn("Failed to load row expansion keys, retrying once")
		keys, err = we.dataManager.GetRowExpansionKeys(ctx, rowIDs)
	}
	if err != nil {
		return nil, fmt.Errorf("load row expansion keys: %w", err)
	}
	return keys, nil
}
