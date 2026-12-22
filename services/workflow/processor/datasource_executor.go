package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// executeDatasourceAPICall executes the datasource API once and returns the raw response
// This reuses the existing datasource engine logic
// Returns interface{} because the API response can be either a map (JSON object) or a slice (JSON array)
func (we *WorkflowExecutor) executeDatasourceAPICall(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	jobCache *entities.JobCache,
	currentCursor string,
	pageSize int,
	pagConfig *entities.PaginationConfig,
) (response any, nextCursor string, ownsRichAPI, notFound bool, err error) {
	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":      column.ID,
		"current_cursor": currentCursor,
		"page_size":      pageSize,
	}).Info("Executing datasource API call (column-level)")

	// Get the datasource engine from engine factory
	engine, err := we.engineFactory.GetEngine(column.ColumnType)
	if err != nil {
		return nil, "", false, false, fmt.Errorf("failed to get datasource engine: %w", err)
	}

	datasourceEngine, ok := engine.(interface {
		Execute(context.Context, *utils.ExecutionRequest) (*utils.ExecutionResult, error)
	})
	if !ok {
		return nil, "", false, false, fmt.Errorf("engine is not a datasource engine")
	}

	// TODO: remove this workspace id call and take workspace id from event payload once priority queue changes are done
	// Get workspace ID only — columnMapping is not needed here
	workspaceID := ""
	if raw, err := we.dataManager.GetTableInstance(ctx, workflowMsg.EventPayload.TableInstanceID, []string{"workspaceId"}); err != nil {
		we.logger.WithError(ctx, err).Warn("Failed to get workspace ID, continuing without it")
	} else {
		workspaceID = raw.WorkspaceID
	}

	// Parse column config to get node structure
	// For datasource columns, config is in DatasourceConfig field which contains ColumnConfig JSON
	node := &entities.Node{
		ID:             column.ID,
		Name:           column.ColumnName,
		Type:           column.ColumnType,
		ParentColumnID: column.ParentColumnID,
	}

	node.ColumnConfig = &entities.ColumnConfig{}

	if err := columnConfigKeysError(column); err != nil {
		return nil, "", false, false, err
	}
	configJSON := column.DatasourceConfig
	if configJSON != nil && *configJSON != "" {
		if err := json.Unmarshal([]byte(*configJSON), node.ColumnConfig); err != nil {
			return nil, "", false, false, fmt.Errorf("failed to parse datasource config: %w", err)
		}
	}

	if column.AccountID != nil && *column.AccountID != "" {
		node.ColumnConfig.AccountID = *column.AccountID
	}
	// Create cell data map (empty for datasource execution)
	cellDataMap := make(map[string]*entities.CellData)

	// Create execution request - note we use RowIndex=0 and TotalRows=pageSize for single execution
	execRequest := &utils.ExecutionRequest{
		JobID:                 workflowMsg.EventPayload.JobId,
		RowId:                 "", // No specific row ID for column-level execution
		RowIndex:              0,  // Not used in column-level mode
		TotalRows:             pageSize,
		OrganizationID:        workflowMsg.EventPayload.OrganizationID,
		WorkspaceID:           workspaceID,
		UserID:                workflowMsg.EventPayload.UserID,
		TableID:               workflowMsg.EventPayload.TableInstanceID,
		IsColumnLevel:         true,
		Node:                  node,
		CellData:              cellDataMap,
		ColumnMapping:         jobCache.ColumnMapping,
		LRUCacheManager:       we.lruCacheManager,
		DataManager:           we.dataManager,
		CurrentCursor:         currentCursor,
		PageSize:              pageSize,
		PaginationConfig:      pagConfig,
		SkipCreditDeduction:   true, // Credits are deducted once after the full pagination loop
		DeferDatasourceOffset: pagConfig != nil,
		CreditAccumulator:     &jobCache.TotalCreditsUsed,
		CreditsPerAction:      jobCache.CreditsPerAction,
		CreditsPerActionMu:    &jobCache.CreditsPerActionMu,
	}

	// Cross-table output references must stay in the run table's workspace. Checked before the
	// API call, so an out-of-scope reference costs nothing and writes nothing.
	if err := utils.CheckCrossTableOutputRefs(ctx, we.dataManager, execRequest.TableID, node.ColumnConfig.OutputMapping); err != nil {
		return nil, "", false, false, fmt.Errorf("output mapping: %w", err)
	}

	if err := we.checkProviderJob(ctx, execRequest.JobID); err != nil {
		return nil, "", false, false, err
	}
	result, err := datasourceEngine.Execute(ctx, execRequest)
	if err != nil {
		if utils.IsAuthError(err.Error()) {
			jobCache.HasAuthError = true
		}
		return nil, "", execRequest.UsesOwnRichAPIAccount, false, fmt.Errorf("datasource engine execution failed: %w", err)
	}

	ownsRichAPI, _ = result.Metadata["own_richapi_account"].(bool)
	ownsRichAPI = ownsRichAPI || execRequest.UsesOwnRichAPIAccount
	if result.Status == entities.CellStatusNotFound {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": column.ID,
			"status":    result.Status,
		}).Info("Datasource API call returned not_found; treating as 0 results")
		return []interface{}{}, "", ownsRichAPI, true, nil
	}

	if result.Status != entities.CellStatusCompleted {
		if result.Error != nil {
			if utils.IsAuthError(result.Error.Error()) {
				jobCache.HasAuthError = true
			}
			return nil, "", ownsRichAPI, false, fmt.Errorf("datasource execution failed: %w", result.Error)
		}
		return nil, "", ownsRichAPI, false, fmt.Errorf("datasource execution failed with status: %s", result.Status)
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id": column.ID,
		"status":    result.Status,
	}).Info("Datasource API call completed successfully")

	// Extract next cursor
	nextCursor = ""
	if result.Metadata != nil {
		if cursor, ok := result.Metadata["next_cursor"].(string); ok {
			nextCursor = cursor
		}
	}

	// Return the raw API response
	// The response value can be either a map (JSON object) or a slice (JSON array)
	switch v := result.Value.(type) {
	case map[string]interface{}:
		return v, nextCursor, ownsRichAPI, false, nil
	case []interface{}:
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":    column.ID,
			"array_length": len(v),
		}).Debug("API response is an array (not a map), returning as-is")
		return v, nextCursor, ownsRichAPI, false, nil
	default:
		return nil, "", ownsRichAPI, false, fmt.Errorf("API response is not a map or array, got %T", result.Value)
	}
}

// childColumnExtraction holds pre-extracted values for a single child column.
// Values are extracted from the full API response using the outputPath JSONPath,
// so values[i] corresponds to the i-th result row.
type childColumnExtraction struct {
	paramName     string
	childColID    string // resolved column ID (always the actual UUID, not a JSON ref)
	targetTableID string // non-empty when the output column is in a different table (cross-table)
	values        []interface{}
	paramSchema   map[string]interface{}
	perRecord     bool
	keepAll       bool // expand_results=false: store every value in one cell
}

func (ext childColumnExtraction) isWholeList() bool {
	return ext.keepAll || (utils.IsArrayParam(ext.paramSchema) && !ext.perRecord)
}

func (ext childColumnExtraction) resultCount() int {
	if ext.isWholeList() && len(ext.values) > 0 {
		return 1
	}
	return len(ext.values)
}

// preExtractChildColumns extracts mapped child values and returns the parent row count.
func (we *WorkflowExecutor) preExtractChildColumns(
	ctx context.Context,
	column *entities.TableColumn,
	apiResponse interface{},
) ([]childColumnExtraction, int, error) {
	var columnConfig entities.ColumnConfig
	configJSON := column.DatasourceConfig
	if configJSON != nil && *configJSON != "" {
		if err := json.Unmarshal([]byte(*configJSON), &columnConfig); err != nil {
			return nil, 0, fmt.Errorf("failed to parse datasource config: %w", err)
		}
	}

	if len(columnConfig.OutputMapping) == 0 {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": column.ID,
		}).Warn("No output mapping found in column config")
		return nil, 0, nil
	}

	var outputParamSchema []map[string]interface{}
	if column.ActionID != nil && *column.ActionID != "" {
		actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, *column.ActionID)
		if err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"action_id": *column.ActionID,
			}).Warn("Failed to get ActionRegistry")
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

		// Resolve cross-table output ref: plain UUID or {"tableInstanceId":..., "columnId":...}
		childColID := rawColRef
		var targetTableID string
		if ref, ok := utils.ParseCrossTableRef(rawColRef); ok {
			// Nothing may be written to a table outside the run table's workspace.
			if err := we.dataManager.CheckCrossTableTarget(ctx, column.TableInstanceID, ref.TableInstanceID, ref.ColumnID); err != nil {
				return nil, 0, fmt.Errorf("output %q: %w", paramName, err)
			}
			childColID = ref.ColumnID
			targetTableID = ref.TableInstanceID
		}

		results, perRecord, err := utils.ExtractOutputParamValues(apiResponse, jsonPath, paramSchema, outputParamSchema)
		if err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"param_name": paramName,
				"json_path":  jsonPath,
			}).Warn("Failed to extract child column values from full response, skipping")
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

		we.logger.WithFields(ctx, map[string]interface{}{
			"param_name":   paramName,
			"child_col_id": childColID,
			"json_path":    jsonPath,
			"values_count": len(results),
		}).Debug("Pre-extracted child column values from full API response")
	}

	// --- Page-level scalar expansion ---
	// When the API response is a top-level array of page objects (e.g. multi-page SERP results),
	// some output params produce one value per page (e.g. $..searchQuery.term → ["texau","texau","texau"])
	// while array-expanding params produce one value per result row (e.g. $..organicResults[*].title → 26).
	// To keep rows aligned, repeat each page-level scalar value for every result row in that page.
	topLevelArr := utils.ToInterfaceSlice(apiResponse)
	numTopLevelItems := len(topLevelArr)
	if topLevelArr != nil && numTopLevelItems > 0 && maxLen > numTopLevelItems {
		// Find the base path of the driving [*] extraction to compute per-page group sizes.
		// The driving extraction is the one whose flattened values drive maxLen.
		var groupSizes []int
		for _, ext := range extractions {
			op := utils.GetString(ext.paramSchema, "outputPath")
			if strings.Contains(op, "[*]") && len(ext.values) == maxLen {
				basePath, _, splitErr := utils.SplitArrayPath(op)
				if splitErr == nil && basePath != "" && basePath != "$" {
					groupSizes = utils.ExtractSubarraySizes(topLevelArr, basePath)
				}
				break
			}
		}

		// Validate: group sizes must sum to maxLen before we expand anything.
		if len(groupSizes) == numTopLevelItems {
			total := 0
			for _, s := range groupSizes {
				total += s
			}
			if total == maxLen {
				for i, ext := range extractions {
					op := utils.GetString(ext.paramSchema, "outputPath")
					// Only expand scalar params (no [*]) that have exactly one value per page.
					if !strings.Contains(op, "[*]") && len(ext.values) == numTopLevelItems {
						expanded := make([]interface{}, 0, maxLen)
						for j, val := range ext.values {
							for k := 0; k < groupSizes[j]; k++ {
								expanded = append(expanded, val)
							}
						}
						extractions[i].values = expanded
						we.logger.WithFields(ctx, map[string]interface{}{
							"param_name":   ext.paramName,
							"original_len": numTopLevelItems,
							"expanded_len": len(expanded),
						}).Debug("Expanded page-level scalar to match driving array row count")
					}
				}
			}
		}
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":       column.ID,
		"extractions":     len(extractions),
		"max_results_len": maxLen,
	}).Info("Pre-extracted all child column values")

	return extractions, maxLen, nil
}

// buildChildCellsForRow builds child CellData entries for a single row at the given result index,
// using the pre-extracted value arrays from preExtractChildColumns.
//
// resultIndex is the 0-based position within the API-response value arrays (used to pick which
// value to write into this row's cell).
//
// sourceTableInstanceID is the table the source rowID belongs to. When writing to a cross-table
// child column, the source row's *absolute* position in its own table (not the batch index) is
// used to align the target row so that source row N always writes into target row N regardless
// of which batch offset or trigger type was used. The absolute position is looked up once per
// call (lazy, cached). For rows that are not yet committed to the DB (new rows in append mode),
// the lookup will fail and we fall back to resultIndex — both tables grow in sync in that case.
//
// userID is used for attribution when auto-creating placeholder rows in the target table; may be "".
func (we *WorkflowExecutor) buildChildCellsForRow(
	ctx context.Context,
	rowID string,
	jobID string,
	resultIndex int,
	extractions []childColumnExtraction,
	userID string,
	sourceTableInstanceID string,
) []entities.CellData {
	cells := make([]entities.CellData, 0, len(extractions))

	// crossTableIndex is the absolute position of the source row in its table.
	// -1 means "not yet resolved". We resolve it lazily on first cross-table write and
	// cache it for the rest of the child columns in this call. If the row isn't in the DB
	// yet (new rows in append mode), the lookup fails and we fall back to resultIndex.
	crossTableIndex := -1

	for _, ext := range extractions {
		var childValue interface{}
		if ext.isWholeList() {
			// For array-typed params, store ALL results as a single cell value.
			// The UI renders this as comma-separated rather than creating new rows.
			if len(ext.values) == 0 {
				continue
			}
			childValue = ext.values
		} else if resultIndex >= 0 && resultIndex < len(ext.values) {
			childValue = ext.values[resultIndex]
		} else {
			continue
		}

		// Apply transforms before the nil check so that IF('nill','A','B') can
		// produce a non-nil value even when the field is absent in the response.
		childValue = applyParamTransformsFromSchema(ext.paramSchema, childValue)

		if childValue == nil {
			continue
		}

		// Resolve target row ID: same-table uses the passed rowID, cross-table
		// looks up the corresponding row in the target table by absolute source position —
		// creating placeholder target rows when the index is beyond the target's current size.
		targetRowID := rowID
		if ext.targetTableID != "" {
			// Resolve the source row's absolute index on first cross-table child.
			if crossTableIndex < 0 {
				if idx, err := we.dataManager.GetRowIndexByID(ctx, sourceTableInstanceID, rowID); err == nil {
					crossTableIndex = idx
				} else {
					// Row not yet in DB (new rows in append mode): fall back to resultIndex.
					crossTableIndex = resultIndex
					we.logger.WithFields(ctx, map[string]interface{}{
						"source_table_id": sourceTableInstanceID,
						"row_id":          rowID,
						"fallback_index":  resultIndex,
					}).Debug("Source row not found for absolute index lookup, using resultIndex as fallback")
				}
			}
			resolvedRowID, err := we.dataManager.GetOrCreateRowIDByIndex(ctx, ext.targetTableID, crossTableIndex, userID)
			if err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"target_table_id":   ext.targetTableID,
					"cross_table_index": crossTableIndex,
					"child_column_id":   ext.childColID,
				}).Warn("Failed to resolve cross-table row for output, skipping")
				continue
			}
			targetRowID = resolvedRowID
		}

		childCell := entities.CellData{
			RowID:                 targetRowID,
			ColumnID:              ext.childColID,
			JobID:                 jobID,
			ProcessingStatus:      entities.CellStatusCompleted,
			WaterfallExecutionLog: "[]",
		}

		if err := data.SetValueInCell(&childCell, childValue); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"row_id":          targetRowID,
				"child_column_id": ext.childColID,
				"param_name":      ext.paramName,
			}).Warn("Failed to set child cell value")
			continue
		}

		cells = append(cells, childCell)
	}

	return cells
}

// applyParamTransformsFromSchema applies transform rules from an output parameter schema to a value.
// A nil value (field absent in API response) is converted to the sentinel string "nill" before
// transforms run, allowing IF('nill','A','B') to produce a meaningful result for sparse fields.
func applyParamTransformsFromSchema(paramSchema map[string]interface{}, value interface{}) interface{} {
	if paramSchema == nil {
		return value
	}
	transforms, ok := paramSchema["transform"].([]interface{})
	if !ok || len(transforms) == 0 {
		return value
	}

	var strValue string
	if value == nil {
		strValue = "nill"
	} else if s, ok := value.(string); ok {
		strValue = s
	} else {
		b, err := json.Marshal(value)
		if err == nil {
			strValue = string(b)
			if strValue == "null" {
				strValue = "nill"
			}
		} else {
			return value
		}
	}

	return utils.ApplyTransforms(strValue, transforms)
}

// executeDatasourceColumnOnce executes a datasource column once for the entire table
// (instead of per-row) in column-level mode
// Returns the number of rows affected (filled existing empty rows + newly created rows)
func (we *WorkflowExecutor) executeDatasourceColumnOnce(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	jobCache *entities.JobCache,
) (int, error) {
	if !workflowMsg.EventPayload.ColumnApproved(column.ID) {
		we.warnNotApproved(ctx, workflowMsg, column.ID, "")
		return 0, errAgentColumnNotApproved
	}
	tableInstanceID := workflowMsg.EventPayload.TableInstanceID

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":         column.ID,
		"table_instance_id": tableInstanceID,
	}).Info("Executing datasource column once (column-level mode)")

	// STEP 2: Configure Pagination from ActionRegistry
	maxCount := we.config.DefaultPaginationMaxRows
	if maxCount == 0 {
		maxCount = 1000 // Fallback default
	}
	pageSize := we.config.DefaultPaginationPageSize
	if pageSize == 0 {
		pageSize = 100 // Fallback default
	}
	paginationType := "cursor" // Default: cursor-based (backward compatible)
	var pagConfig *entities.PaginationConfig
	var actionRegistry *entities.ActionRegistry // hoisted for credit deduction after loop

	if column.ActionID != nil && *column.ActionID != "" {
		var regErr error
		actionRegistry, regErr = we.dataManager.GetActionRegistryFromDB(ctx, *column.ActionID)
		if we.config.Features.PlatformProvidersEnabled {
			if regErr != nil {
				return 0, fmt.Errorf("load datasource action pricing for %s: %w", *column.ActionID, regErr)
			}
			if actionRegistry == nil {
				return 0, fmt.Errorf("load datasource action pricing for %s: action not found", *column.ActionID)
			}
		}
		if regErr == nil && actionRegistry != nil {
			parsed, parseErr := entities.ParsePaginationConfig(actionRegistry.ActionConfig)
			if parseErr != nil {
				we.logger.WithError(ctx, parseErr).Warn("Failed to parse pagination config, using defaults")
			} else if parsed != nil {
				pagConfig = parsed
				if pagConfig.MaxCount > 0 {
					maxCount = pagConfig.MaxCount
				}
				if pagConfig.PageSize > 0 {
					pageSize = pagConfig.PageSize
				}
				if pagConfig.Type != "" {
					paginationType = pagConfig.Type
				}
			}
		}
	}

	if actionRegistry != nil && actionRegistry.ActionKey == "pipedrive-list-users" {
		maxCount = min(maxCount, 1000)
	}

	// Parse column datasource config once — used for user limit, initial cursor, and output mapping.
	var columnCfg entities.ColumnConfig
	if column.DatasourceConfig != nil && *column.DatasourceConfig != "" {
		if jsonErr := json.Unmarshal([]byte(*column.DatasourceConfig), &columnCfg); jsonErr != nil {
			we.logger.WithError(ctx, jsonErr).Warn("Failed to parse datasource config for limit/cursor/dedup")
		}
	}

	// STEP 2b: If the user specified a "limit" in the column's InputMapping, treat it
	// as the total number of rows to fetch across all pages.  It takes priority over
	// PaginationConfig.MaxCount but is still bounded by the system maxCount so a
	// single user cannot request unlimited rows.
	//
	// Example: limit=57, pageSize=25  →  iterations fetch 25, 25, 7
	if column.DatasourceConfig != nil && *column.DatasourceConfig != "" {
		var colCfg entities.ColumnConfig
		if jsonErr := json.Unmarshal([]byte(*column.DatasourceConfig), &colCfg); jsonErr == nil {
			limitName := "limit"
			if pagConfig != nil && pagConfig.AutoFetch && pagConfig.LimitParam != "" {
				limitName = pagConfig.LimitParam
			}
			if limitStr, ok := colCfg.InputMapping[limitName]; ok && limitStr != "" {
				if userLimit, parseErr := strconv.Atoi(limitStr); parseErr != nil || userLimit <= 0 {
					we.logger.WithFields(ctx, map[string]interface{}{
						"limit_str": limitStr,
						"parse_err": parseErr,
					}).Warn("User-supplied limit is invalid, ignoring")
				} else if userLimit < maxCount {
					we.logger.WithFields(ctx, map[string]interface{}{
						"user_limit":     userLimit,
						"prev_max_count": maxCount,
						"page_size":      pageSize,
					}).Info("User-supplied limit overrides maxCount for pagination")
					maxCount = userLimit
				} else if userLimit > maxCount {
					we.logger.WithFields(ctx, map[string]interface{}{
						"user_limit": userLimit,
						"max_count":  maxCount,
					}).Warn("User-supplied limit exceeds max_count, capping to max_count")
				}
			}
		}
	}

	// Safety cap: prevent infinite loops from buggy APIs or misconfiguration
	maxIterations := max(1000, (maxCount/pageSize)+2)

	we.logger.WithFields(ctx, map[string]interface{}{
		"pagination_type": paginationType,
		"max_count":       maxCount,
		"page_size":       pageSize,
		"max_iterations":  maxIterations,
	}).Info("Pagination configured")

	// STEP 3: Pagination Loop
	totalRowsAffected := 0
	platformRowsAffected := 0
	platformPageUsed := false
	platformResponseReceived := false
	// allAffectedRowIDs accumulates every row ID written across all pagination pages.
	// A final aggregate SSE event is fired after the loop so the frontend always
	// receives a complete, consistent picture even when there are multiple pages.
	var allAffectedRowIDs []string
	// Incremental: resume from the cursor persisted after the previous run's last successful page.
	// Empty string on the first ever run — starts from page 1 (no cursor).
	committedCursor := columnCfg.CurrentOffset
	currentCursor := committedCursor
	if currentCursor == "" && pagConfig != nil && pagConfig.AutoFetch && paginationType == "offset" {
		if offset, err := strconv.Atoi(columnCfg.InputMapping[pagConfig.PaginationParam]); err == nil && offset > 0 {
			currentCursor = strconv.Itoa(offset)
		}
	}
	currentOffset := 0
	if resumeOffset, err := strconv.Atoi(currentCursor); err == nil {
		currentOffset = resumeOffset
	}
	loopCount := 0

	// Check the mapped ID across pages, and against the last committed page on resume.
	dedupExistingKeys := make(map[string]bool)
	var dedupChildColID string
	if pagConfig != nil && pagConfig.DedupKey != "" {
		dedupChildColID = columnCfg.OutputMapping[pagConfig.DedupKey]
		if ref, ok := utils.ParseCrossTableRef(dedupChildColID); ok {
			dedupChildColID = ref.ColumnID
		}
		// A page-type list with a Limit below the page size saves no cursor and reads the
		// same page again, so it needs the written IDs on every run.
		if (committedCursor != "" || pagConfig.AutoFetch || paginationType == "page") && dedupChildColID != "" {
			keys, _, err := we.loadIncrementalDedupKeys(ctx, tableInstanceID, columnCfg.OutputMapping, pagConfig.DedupKey, pageSize)
			if err != nil {
				return 0, fmt.Errorf("incremental dedup: %w", err)
			}
			if keys != nil {
				dedupExistingKeys = keys
			}
		}
	}
	seenCursors := map[string]bool{currentCursor: true}
	pagesWithoutProgress := 0
	var pageErr error

paginationLoop:
	for {
		if ctx.Err() != nil {
			pageErr = ctx.Err()
			break
		}

		if totalRowsAffected >= maxCount {
			we.logger.WithField("max_count", maxCount).Info("Pagination reached max count limit")
			break
		}

		if loopCount >= maxIterations {
			we.logger.WithFields(ctx, map[string]interface{}{
				"loop_count":     loopCount,
				"max_iterations": maxIterations,
			}).Warn("Pagination reached max iteration safety limit, stopping")
			pageErr = errListPageLimit
			break
		}

		// Clamp page size to remaining rows needed to avoid over-fetching from the API
		effectivePageSize := pageSize
		if remaining := maxCount - totalRowsAffected; remaining < effectivePageSize && paginationType != "page" {
			effectivePageSize = remaining
		}

		we.logger.WithFields(ctx, map[string]interface{}{
			"loop_count":          loopCount,
			"current_cursor":      currentCursor,
			"current_offset":      currentOffset,
			"pagination_type":     paginationType,
			"page_size":           pageSize,
			"effective_page_size": effectivePageSize,
		}).Debug("Starting pagination loop iteration")

		// Execute datasource API call
		apiResponse, nextCursor, ownsRichAPI, notFound, err := we.executeDatasourceAPICall(ctx, workflowMsg, column, jobCache, currentCursor, effectivePageSize, pagConfig)
		if !errors.Is(err, errProviderCallStopped) {
			platformPageUsed = platformPageUsed || !ownsRichAPI
		}
		if err != nil {
			pageErr = fmt.Errorf("failed to execute datasource API: %w", err)
			break
		}
		if pagConfig != nil && notFound {
			break
		}
		platformResponseReceived = platformResponseReceived || !ownsRichAPI

		// Pre-extract child column values from the full API response
		extractions, apiResultCount, err := we.preExtractChildColumns(ctx, column, apiResponse)
		if err != nil {
			pageErr = fmt.Errorf("failed to extract results from API response: %w", err)
			break
		}

		extractions, fetchedCount, apiResultCount, _, err := prepareListPage(apiResponse, extractions, apiResultCount, pagConfig, dedupExistingKeys)
		if err != nil {
			pageErr = err
			break
		}
		if dedupChildColID != "" && pagConfig.IdentityPath == "" {
			extractions, apiResultCount = filterExtractionsForDedup(extractions, dedupChildColID, dedupExistingKeys)
		}
		pendingRows := apiResultCount
		remaining := maxCount - totalRowsAffected
		if we.config.MaxRowExpansionLimit > 0 {
			remaining = min(remaining, we.config.MaxRowExpansionLimit)
		}
		if apiResultCount > remaining {
			apiResultCount = remaining
			extractions = capChildExtractions(extractions, remaining)
		}

		we.logger.WithFields(ctx, map[string]interface{}{
			"api_result_count": apiResultCount,
		}).Info("Extracted results from API response")

		if apiResultCount > 0 {
			// Reserve rows for this page under the table lock: blank rows first (table order),
			// overflow rows appended. Reserving per page means the next page sees the rows this
			// page filled, and a concurrent run on the same table never gets the same blank rows.
			affectedRowIDs, reusedCount, err := we.reserveDatasourcePageRows(ctx, workflowMsg, column, extractions, apiResultCount, apiResponse)
			if err != nil {
				pageErr = err
				break
			}

			totalRowsAffected += len(affectedRowIDs)
			if !ownsRichAPI {
				platformRowsAffected += len(affectedRowIDs)
			}

			// Accumulate all row IDs across pages for the final aggregate SSE event.
			allAffectedRowIDs = append(allAffectedRowIDs, affectedRowIDs...)

			// Fire a per-page SSE event so the frontend sees incremental progress on
			// multi-page fetches (e.g. page 1 appears while page 2 is still fetching).
			if reusedCount > 0 {
				go we.publishRowUpdatedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, affectedRowIDs[:reusedCount])
			}
			if reusedCount < len(affectedRowIDs) {
				go we.publishRowAddedEvent(context.Background(), workflowMsg.EventPayload.TableInstanceID, affectedRowIDs[reusedCount:])
			}
		}

		loopCount++
		if apiResultCount == 0 {
			pagesWithoutProgress++
		} else {
			pagesWithoutProgress = 0
		}

		// A continuation becomes durable after its rows. If the provider sent
		// more rows than we wrote, retain the previous cursor for the next run.
		if paginationType == "offset" || paginationType == "page" {
			if fetchedCount == 0 {
				break
			}
			if paginationType == "page" {
				// The saved count ends inside a page when the last page was short. A rerun
				// reads that page again, so count it from its start, not on top of itself.
				currentOffset -= currentOffset % pageSize
			}
			currentOffset += fetchedCount
			nextCursor = strconv.Itoa(currentOffset)
			if nextCursor == currentCursor {
				break // the reread page has nothing new
			}
		}
		if nextCursor == "" || pendingRows > apiResultCount {
			break
		}
		if pagesWithoutProgress >= 5 {
			pageErr = errListWithoutProgress
			break
		}
		if seenCursors[nextCursor] {
			pageErr = errRepeatedListCursor
			break
		}
		if pagConfig != nil {
			updated, err := we.dataManager.UpdateDatasourceOffset(ctx, column.ID, committedCursor, nextCursor)
			if err != nil {
				pageErr = fmt.Errorf("save pagination cursor: %w", err)
				break
			}
			if !updated {
				pageErr = fmt.Errorf("pagination cursor changed during import")
				break
			}
			committedCursor = nextCursor
		}
		seenCursors[nextCursor] = true
		currentCursor = nextCursor
		if (paginationType == "offset" || paginationType == "page") && isLastOffsetPage(apiResponse, pagConfig, currentOffset, fetchedCount, effectivePageSize) {
			break paginationLoop
		}

	}

	// STEP 3b: Fire one final aggregate SSE event with ALL affected row IDs across
	// all pagination pages. This is the authoritative update the frontend uses to
	// render the complete result set. Unlike the per-page goroutines (which are
	// best-effort and fire while subsequent pages are still being fetched), this
	// event fires synchronously after the loop so all DB writes are guaranteed to
	// be committed and visible before GetCellsByRow is called inside publishRowUpdatedEvent.
	//
	// This fixes the symptom where only 1 row appears in the UI immediately after
	// execution but all rows appear after a page refresh.
	if len(allAffectedRowIDs) > 0 {
		we.publishRowUpdatedEvent(ctx, workflowMsg.EventPayload.TableInstanceID, allAffectedRowIDs)
	}

	// STEP 4: Deduct credits once for the entire column execution.
	// - If credits.per_record is set: charge per_record × totalRowsAffected (volume-based).
	// - Otherwise: charge credits.basic once (flat per-execution).
	// Fires even on partial failure so rows already delivered are charged.
	// NOTE: SendCreditMessage is fire-and-forget (Redis XAdd). If it fails, credits are silently
	// lost — there is no retry or compensating transaction. For large paginated fetches this can
	// mean thousands of rows go uncharged. This is a known limitation; revisit if credit accuracy
	// becomes a hard requirement.
	if actionRegistry != nil && platformPageUsed && we.redisClient != nil && (pagConfig != nil || pageErr == nil || totalRowsAffected > 0) {
		pricing := engines.ParsePricingCredits(actionRegistry.PricingConfig)
		event := "success"
		totalCredits := engines.CalculateTotalCredits(pricing, platformRowsAffected)
		if pagConfig != nil {
			completed := platformRowsAffected > 0 || (platformResponseReceived && pageErr == nil)
			reservedMax := pagConfig.MaxCount
			// The backend reserves against the requested limit for hosted RichAPI V2 search actions.
			if we.config.Features.PlatformProvidersEnabled && (actionRegistry.ActionKey == "texau-lead-search" || actionRegistry.ActionKey == "texau-company-search" || actionRegistry.ActionKey == "texau-job-search") {
				reservedMax = maxCount
			}
			event, totalCredits = listCreditSettlement(pricing, reservedMax, platformRowsAffected, completed)
		}

		actionID := ""
		if column.ActionID != nil {
			actionID = *column.ActionID
		}
		if err := engines.SendCreditMessage(ctx, we.redisClient, we.logger, engines.CreditMessageParams{
			Action:  event,
			Credits: totalCredits,
			JobID:   workflowMsg.EventPayload.JobId,
			// RowID intentionally omitted: this is a single consolidated charge for the
			// entire column execution (potentially many rows across multiple pages). There
			// is no single row to attribute — billing is at the column level here.
			ColumnID:       column.ID,
			ActionID:       actionID,
			OrganizationID: workflowMsg.EventPayload.OrganizationID,
			// CellID intentionally omitted: no individual cell applies for a column-level charge.
			WorkspaceID: jobCache.WorkspaceID,
			UserID:      workflowMsg.EventPayload.UserID,
			TableID:     workflowMsg.EventPayload.TableInstanceID,
		}); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]any{
				"total_credits": totalCredits,
				"total_rows":    totalRowsAffected,
				"action_id":     actionID,
				"column_id":     column.ID,
			}).Error("Failed to deduct credits for datasource column — credits for fetched rows were not charged")
		}
	}

	if pageErr != nil && totalRowsAffected > 0 {
		return totalRowsAffected, partialListError(totalRowsAffected, pageErr)
	}
	return totalRowsAffected, pageErr
}

// reserveDatasourcePageRows writes one API page into the run table. In one transaction under the
// table's advisory lock (ReserveExpansionRowsWithCells) it takes the first blank rows in table
// order, creates overflow rows for the rest, and writes the parent + same-table child cells.
// Cross-table child cells are written afterwards, once the real row IDs are known.
//
// Only apiResultCount rows are requested, so no row is created while blank rows remain
// (the old "update mode") and overflow rows are created otherwise (the old "append mode").
// Returns the affected row IDs (reused blank rows first, then new rows) and how many were reused.
func (we *WorkflowExecutor) reserveDatasourcePageRows(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	extractions []childColumnExtraction,
	apiResultCount int,
	apiResponse interface{},
) ([]string, int, error) {
	jobID := workflowMsg.EventPayload.JobId
	tableInstanceID := workflowMsg.EventPayload.TableInstanceID
	userID := workflowMsg.EventPayload.UserID

	// Plan limit: at most MaxRowExpansionLimit rows per page.
	maxExpansion := we.config.MaxRowExpansionLimit
	if maxExpansion <= 0 {
		maxExpansion = 1000
	}
	rowCount := apiResultCount
	if rowCount > maxExpansion {
		we.logger.WithFields(ctx, map[string]interface{}{
			"api_results": apiResultCount,
			"max_limit":   maxExpansion,
		}).Warn("Datasource page exceeds plan limit, truncating")
		rowCount = maxExpansion
	}

	// Split extractions: same-table cells go through the reservation (RowID assigned under the
	// lock); cross-table cells need the real source row ID to resolve their target row.
	sameTable := make([]childColumnExtraction, 0, len(extractions))
	crossTable := make([]childColumnExtraction, 0)
	for _, ext := range extractions {
		if ext.targetTableID != "" {
			crossTable = append(crossTable, ext)
		} else {
			sameTable = append(sameTable, ext)
		}
	}

	rowCells := make([]entities.ExpansionRow, 0, rowCount)
	for i := 0; i < rowCount; i++ {
		cells := make([]entities.CellData, 0, 1+len(sameTable))
		parentCell := entities.CellData{
			ColumnID:              column.ID,
			JobID:                 jobID,
			ProcessingStatus:      entities.CellStatusCompleted,
			WaterfallExecutionLog: "[]",
		}
		if err := data.SetValueInCell(&parentCell, apiResponse); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"result_index": i,
				"column_id":    column.ID,
			}).Warn("Failed to set parent cell value")
		} else {
			cells = append(cells, parentCell)
			cells = append(cells, we.buildChildCellsForRow(ctx, "", jobID, i, sameTable, userID, tableInstanceID)...)
		}
		rowCells = append(rowCells, entities.ExpansionRow{Cells: deduplicateCells(cells)})
	}

	rowIDs, reusedCount, err := we.dataManager.ReserveExpansionRowsWithCells(ctx, tableInstanceID, rowCells, userID)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"column_id":         column.ID,
			"rows_count":        len(rowCells),
		}).Error("Failed to reserve datasource rows and write cells")
		return nil, 0, fmt.Errorf("failed to reserve rows with cells: %w", err)
	}
	if len(rowIDs) != len(rowCells) {
		return nil, 0, fmt.Errorf("reserved %d rows, expected %d", len(rowIDs), len(rowCells))
	}

	if len(crossTable) > 0 {
		crossCells := make([]entities.CellData, 0, len(rowIDs)*len(crossTable))
		for i, rowID := range rowIDs {
			crossCells = append(crossCells, we.buildChildCellsForRow(ctx, rowID, jobID, i, crossTable, userID, tableInstanceID)...)
		}
		if len(crossCells) > 0 {
			// The page's rows are already committed. Failing here would make a rerun append the
			// same results again as new rows, so log and keep going with the rows we have.
			if err := we.dataManager.BulkUpsertCells(ctx, crossCells); err != nil {
				we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"table_instance_id": tableInstanceID,
					"column_id":         column.ID,
					"cells_count":       len(crossCells),
				}).Warn("Failed to save cross-table cells, keeping the page's rows")
			}
		}
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"column_id":         column.ID,
		"rows_reused":       reusedCount,
		"rows_created":      len(rowIDs) - reusedCount,
	}).Info("Successfully saved datasource column cells")

	return rowIDs, reusedCount, nil
}

// filterExtractionsForDedup removes result rows whose dedup-key value is already present
// in existingKeys.  It operates on all extractions in lock-step: once a keep-mask is built
// from the dedup column (dedupChildColID), the same mask is applied to every extraction so
// all per-row value arrays stay aligned.
//
// Returns the filtered extractions and the new row count.
func filterExtractionsForDedup(
	extractions []childColumnExtraction,
	dedupChildColID string,
	existingKeys map[string]bool,
) ([]childColumnExtraction, int) {
	rowCount := childExtractionResultCount(extractions)
	if existingKeys == nil || dedupChildColID == "" {
		return extractions, rowCount
	}

	var dedupValues []interface{}
	for _, e := range extractions {
		if e.childColID == dedupChildColID && !e.isWholeList() {
			dedupValues = e.values
			break
		}
	}
	if dedupValues == nil {
		return extractions, rowCount
	}

	// Build keep-mask: true = row is new (not in existing keys).
	keep := make([]bool, rowCount)
	newCount := 0
	for i := range keep {
		v := utils.GetValueAtIndex(dedupValues, i)
		var key string
		switch val := v.(type) {
		case string:
			key = val
		case float64:
			key = fmt.Sprintf("%g", val)
		default:
			if v != nil {
				key = fmt.Sprintf("%v", v)
			}
		}
		keep[i] = key == "" || !existingKeys[key]
		if keep[i] {
			if key != "" {
				existingKeys[key] = true
			}
			newCount++
		}
	}

	// Keep each record's fields together and carry whole-response lists through unchanged.
	result := append([]childColumnExtraction(nil), extractions...)
	for i, ext := range result {
		if ext.isWholeList() {
			continue
		}
		filtered := make([]interface{}, 0, newCount)
		for index, keepRow := range keep {
			if keepRow {
				filtered = append(filtered, utils.GetValueAtIndex(ext.values, index))
			}
		}
		result[i].values = filtered
	}

	return result, newCount
}

// loadIncrementalDedupKeys returns the values already stored in the column that dedupKey maps
// to in outputMapping (the last pageSize cells), for first-page dedup of an incremental run,
// and that column's id. It returns nil keys when dedupKey is not mapped or the read fails.
func (we *WorkflowExecutor) loadIncrementalDedupKeys(
	ctx context.Context,
	sourceTableID string,
	outputMapping map[string]string,
	dedupKey string,
	pageSize int,
) (map[string]bool, string, error) {
	rawColRef, exists := outputMapping[dedupKey]
	if !exists {
		we.logger.WithFields(ctx, map[string]interface{}{
			"dedup_key": dedupKey,
		}).Warn("Incremental dedup: dedup_key not found in column OutputMapping, skipping dedup")
		return nil, "", nil
	}
	// Resolve cross-table ref if present to get the real column ID. The column is read only
	// when it is in scope: a column of the run table, or of a referenced table in the run
	// table's workspace. Otherwise its contents would be probed across workspaces.
	colID, scopeTableID := rawColRef, sourceTableID
	if ref, ok := utils.ParseCrossTableRef(rawColRef); ok {
		colID, scopeTableID = ref.ColumnID, ref.TableInstanceID
	}
	if err := we.dataManager.CheckCrossTableTarget(ctx, sourceTableID, scopeTableID, colID); err != nil {
		return nil, "", fmt.Errorf("dedup key %q: %w", dedupKey, err)
	}
	existingCells, queryErr := we.dataManager.GetLastNCellsByColumn(ctx, colID, pageSize,
		[]string{"valueText", "valueNumber"})
	if queryErr != nil {
		we.logger.WithError(ctx, queryErr).Warn("Incremental dedup: failed to load existing cells, skipping first-page dedup")
		return nil, colID, nil
	}
	keys := make(map[string]bool, len(existingCells))
	for _, cell := range existingCells {
		if cell.ValueText != nil && *cell.ValueText != "" {
			keys[*cell.ValueText] = true
		} else if cell.ValueNumber != nil {
			keys[fmt.Sprintf("%g", *cell.ValueNumber)] = true
		}
	}
	we.logger.WithFields(ctx, map[string]interface{}{
		"dedup_key":      dedupKey,
		"dedup_col_id":   colID,
		"existing_count": len(keys),
	}).Info("Incremental dedup: loaded existing key set for first-page dedup")
	return keys, colID, nil
}
