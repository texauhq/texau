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
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func (we *WorkflowExecutor) isPaginatedProcessorMultiOutputAction(ctx context.Context, column *entities.TableColumn) (bool, error) {
	if column == nil || column.ColumnType != "processor" || column.ActionID == nil || *column.ActionID == "" {
		return false, nil
	}

	actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, *column.ActionID)
	if err != nil {
		return false, fmt.Errorf("load processor action registry: %w", err)
	}
	if !actionRegistryIsProcessorMultiOutput(actionRegistry) {
		return false, nil
	}

	pagConfig, err := entities.ParsePaginationConfig(actionRegistry.ActionConfig)
	if err != nil {
		return false, fmt.Errorf("parse processor pagination config: %w", err)
	}
	return pagConfig != nil, nil
}

func actionRegistryIsProcessorMultiOutput(actionRegistry *entities.ActionRegistry) bool {
	if actionRegistry == nil || actionRegistry.ActionLabels == "" || actionRegistry.ActionLabels == "{}" {
		return false
	}

	var labels map[string]interface{}
	if err := json.Unmarshal([]byte(actionRegistry.ActionLabels), &labels); err != nil {
		return false
	}
	isMultiOutput, ok := labels["isProcessorMultiOutput"].(bool)
	return ok && isMultiOutput
}

func (we *WorkflowExecutor) resolveProcessorPaginationInput(
	ctx context.Context,
	actionRegistry *entities.ActionRegistry,
	column *entities.TableColumn,
	rowID string,
	rowIndex int,
	name string,
) string {
	columnConfig := we.parseColumnConfig(ctx, column)
	if columnConfig == nil || name == "" || strings.TrimSpace(columnConfig.InputMapping[name]) == "" {
		return ""
	}
	req := &utils.ExecutionRequest{
		Ctx: ctx, RowId: rowID, RowIndex: rowIndex, TableID: column.TableInstanceID,
		Node:        &entities.Node{ID: column.ID, Type: column.ColumnType, ColumnConfig: columnConfig},
		DataManager: we.dataManager,
	}
	value, resolved := utils.SubstituteString("{{"+name+"}}", req, utils.SubstitutionOptions{
		InputMappingMode:             utils.InputMappingModeColumnID,
		FieldInputMappingMode:        utils.BuildFieldInputMappingModes(actionRegistry.InputParameterSchema),
		TemplateDirectFields:         utils.TemplateDirectInputFields(actionRegistry.InputParameterSchema),
		DisableColumnMappingFallback: true,
	})
	if !resolved.AllReplaced {
		return ""
	}
	return strings.TrimSpace(value)
}

func (we *WorkflowExecutor) resolveProcessorPaginationUserLimit(
	ctx context.Context,
	actionRegistry *entities.ActionRegistry,
	column *entities.TableColumn,
	rowID string,
	rowIndex int,
	name string,
) (int, bool, error) {
	limitValue := we.resolveProcessorPaginationInput(ctx, actionRegistry, column, rowID, rowIndex, name)
	if limitValue == "" {
		return 0, false, nil
	}

	if err := we.validateProcessorPaginationUserLimit(ctx, actionRegistry, column, rowID, name, limitValue); err != nil {
		return 0, false, err
	}

	userLimit, err := strconv.Atoi(limitValue)
	if err != nil || userLimit <= 0 {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":   column.ID,
			"row_id":      rowID,
			"limit_value": limitValue,
			"parse_err":   err,
		}).Warn("processor pagination limit resolved to a non-positive or non-integer value")
		return 0, false, utils.NewValidationError([]string{name})
	}

	return userLimit, true, nil
}

func (we *WorkflowExecutor) validateProcessorPaginationUserLimit(
	ctx context.Context,
	actionRegistry *entities.ActionRegistry,
	column *entities.TableColumn,
	rowID string,
	name, limitValue string,
) error {
	if actionRegistry == nil || actionRegistry.InputParameterSchema == "" {
		return nil
	}

	validationSchema, warnings, err := utils.ParseInputParameterSchema(actionRegistry.InputParameterSchema)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id": column.ID,
			"row_id":    rowID,
			"action_id": actionRegistry.ID,
		}).Warn("failed to parse input schema while validating processor pagination limit")
		return nil
	}
	for _, warning := range warnings {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id": column.ID,
			"row_id":    rowID,
			"action_id": actionRegistry.ID,
			"warning":   warning,
		}).Warn("input schema warning while validating processor pagination limit")
	}

	validationErrors := utils.ValidateResolvedParams(validationSchema, map[string]utils.ResolvedInputValue{
		name: {Value: limitValue, Found: true},
	})
	if len(validationErrors) > 0 {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":   column.ID,
			"row_id":      rowID,
			"action_id":   actionRegistry.ID,
			"limit_value": limitValue,
		}).Warn("processor pagination user limit failed input schema validation")
		return utils.NewValidationError(validationErrors)
	}

	return nil
}

func (we *WorkflowExecutor) executeProcessorMultiOutputPaginated(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	rowID string,
	rowIndex int,
	jobCache *entities.JobCache,
) (*utils.ExecutionResult, error) {
	if column.ActionID == nil || *column.ActionID == "" {
		return utils.NewFailedResult(fmt.Errorf("paginated processor column missing action_id")), nil
	}

	actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, *column.ActionID)
	if err != nil {
		return nil, fmt.Errorf("load processor action registry: %w", err)
	}
	pagConfig, err := entities.ParsePaginationConfig(actionRegistry.ActionConfig)
	if err != nil {
		return utils.NewFailedResult(fmt.Errorf("parse processor pagination config: %w", err)), nil
	}
	if pagConfig == nil {
		return we.executeColumn(ctx, workflowMsg, column, rowID, rowIndex)
	}

	maxCount := we.config.DefaultPaginationMaxRows
	if maxCount <= 0 {
		maxCount = 1000
	}
	if pagConfig.MaxCount > 0 {
		maxCount = pagConfig.MaxCount
	}
	hasUserLimit := false
	limitInput := "limit"
	if pagConfig.AutoFetch && pagConfig.LimitParam != "" {
		limitInput = pagConfig.LimitParam
	}
	if userLimit, ok, limitErr := we.resolveProcessorPaginationUserLimit(ctx, actionRegistry, column, rowID, rowIndex, limitInput); limitErr != nil {
		return utils.NewValidationFailedResult(limitErr), nil
	} else if ok {
		hasUserLimit = true
		if userLimit < maxCount {
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":      column.ID,
				"row_id":         rowID,
				"user_limit":     userLimit,
				"prev_max_count": maxCount,
			}).Info("processor pagination user limit overrides maxCount")
			maxCount = userLimit
		} else if userLimit > maxCount {
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":  column.ID,
				"row_id":     rowID,
				"user_limit": userLimit,
				"max_count":  maxCount,
			}).Warn("processor pagination user limit exceeds max_count; capping to max_count")
		}
	}

	// expand_results=false: fetch one page and keep at most expandResultsOffKeepLimit results.
	keepInOneCell := we.expandResultsDisabled(ctx, column)
	if keepInOneCell && (maxCount <= 0 || maxCount > expandResultsOffKeepLimit) {
		maxCount = expandResultsOffKeepLimit
	}

	pageSize := we.config.DefaultPaginationPageSize
	if pageSize <= 0 {
		pageSize = 100
	}
	if pagConfig.PageSize > 0 {
		pageSize = pagConfig.PageSize
	}
	paginationType := pagConfig.Type
	if paginationType == "" {
		paginationType = "cursor"
	}
	// Page numbers count pages of page_size items, so the size must stay the same on every
	// page, and some APIs accept only fixed sizes (LinkedIn post search: 25 or 50). For page
	// pagination ask for full pages; the results are trimmed to maxCount below.
	fixedPageSize := paginationType == "page" || (pagConfig.AutoFetch && pagConfig.LimitParam == "")
	if maxCount > 0 && pageSize > maxCount && !fixedPageSize {
		pageSize = maxCount
	}

	maxIterations := max(1000, (maxCount/pageSize)+5)
	currentCursor := ""
	if pagConfig.AutoFetch {
		currentCursor = we.resolveProcessorPaginationInput(ctx, actionRegistry, column, rowID, rowIndex, pagConfig.PaginationParam)
	}
	currentOffset, _ := strconv.Atoi(currentCursor)
	seenCursors := map[string]bool{currentCursor: true}
	seenRecords := make(map[string]bool)
	var pageErr error
	pagesFetched := 0
	pagesWithoutProgress := 0
	var accumulated []childColumnExtraction
	var recordKeys []string
	accumulatedOrder := make([]string, 0)
	accumulatedMeta := make(map[string]childColumnExtraction)
	accumulatedValues := make(map[string][]interface{})
	var pageValues []interface{}
	var firstPageResult *utils.ExecutionResult
	var lastPageResult *utils.ExecutionResult
	platformRows := 0
	platformPageUsed := false
	platformResponseReceived := false
	pricing := engines.ParsePricingCredits(actionRegistry.PricingConfig)
	creditEvent, creditDelta := listCreditSettlement(pricing, pagConfig.MaxCount, 0, false)
	defer func() {
		if !platformPageUsed || we.redisClient == nil || jobCache == nil {
			return
		}
		if err := engines.SendCreditMessage(ctx, we.redisClient, we.logger, engines.CreditMessageParams{
			Action:             creditEvent,
			Credits:            creditDelta,
			JobID:              workflowMsg.EventPayload.JobId,
			RowID:              rowID,
			ColumnID:           column.ID,
			ActionID:           *column.ActionID,
			OrganizationID:     workflowMsg.EventPayload.OrganizationID,
			CellID:             rowID + "_" + column.ID,
			WorkspaceID:        jobCache.WorkspaceID,
			UserID:             workflowMsg.EventPayload.UserID,
			TableID:            workflowMsg.EventPayload.TableInstanceID,
			CreditAccumulator:  &jobCache.TotalCreditsUsed,
			CreditsPerAction:   jobCache.CreditsPerAction,
			CreditsPerActionMu: &jobCache.CreditsPerActionMu,
		}); err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":    column.ID,
				"action_id":    *column.ActionID,
				"credit_delta": creditDelta,
				"credit_event": creditEvent,
			}).Error("failed to send consolidated credit event for paginated processor")
		}
	}()
	targetTableID := ""

paginationLoop:
	for maxCount <= 0 || childExtractionResultCount(accumulated) < maxCount {
		if pagesFetched >= maxIterations {
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":      column.ID,
				"pages_fetched":  pagesFetched,
				"max_iterations": maxIterations,
			}).Warn("processor multi-output pagination hit safety iteration limit")
			pageErr = errListPageLimit
			break
		}

		effectivePageSize := pageSize
		if maxCount > 0 && !fixedPageSize {
			remaining := maxCount - childExtractionResultCount(accumulated)
			if remaining > 0 && remaining < effectivePageSize {
				effectivePageSize = remaining
			}
		}

		var pageRequest *utils.ExecutionRequest
		pageResult, execErr := we.executeColumnWithOverrides(ctx, workflowMsg, column, rowID, rowIndex, func(req *utils.ExecutionRequest) {
			pageRequest = req
			req.CurrentCursor = currentCursor
			req.PageSize = effectivePageSize
			req.PaginationConfig = pagConfig
			req.SkipCreditDeduction = true
			req.DisableDripRetry = pagesFetched > 0
		})
		if pagesFetched == 0 && errors.Is(execErr, ratelimit.ErrScheduledRetry) {
			platformPageUsed = false
			return nil, execErr
		}
		ownsRichAPI := pageRequest != nil && pageRequest.UsesOwnRichAPIAccount
		if pageResult != nil {
			metadataOwnsRichAPI, _ := pageResult.Metadata["own_richapi_account"].(bool)
			ownsRichAPI = ownsRichAPI || metadataOwnsRichAPI
		}
		if !errors.Is(execErr, errProviderCallStopped) {
			platformPageUsed = platformPageUsed || !ownsRichAPI
		}
		if execErr != nil {
			pageErr = execErr
			break
		}
		if pageResult == nil {
			pageErr = fmt.Errorf("processor pagination returned nil result")
			break
		}
		if pageResult.Status != entities.CellStatusCompleted {
			if pagesFetched == 0 {
				return pageResult, nil
			}
			if exhausted, _ := pageResult.Metadata["list_exhausted"].(bool); exhausted {
				break
			}
			pageErr = pageResult.Error
			if pageErr == nil {
				pageErr = fmt.Errorf("provider returned %s on a later page", pageResult.Status)
			}
			break
		}

		rawResponse, _ := pageResult.Metadata["raw_response"].(string)
		pageExtractions, pageResultCount, pageKeys, extractErr := we.extractProcessorMultiOutputPage(ctx, column, rawResponse)
		var pageResponse any
		if extractErr == nil && pagConfig.IdentityPath != "" {
			extractErr = json.Unmarshal([]byte(rawResponse), &pageResponse)
			if extractErr == nil {
				var ids []any
				pageExtractions, pageResultCount, _, ids, extractErr = prepareListPage(pageResponse, pageExtractions, pageResultCount, pagConfig, seenRecords)
				// The page was filtered by id, so provider keys no longer line up; key by the id.
				pageKeys = itemKeys(actionRegistry.ActionKey, ids)
			}
		}
		if extractErr != nil {
			pageErr = fmt.Errorf("extract processor pagination page: %w", extractErr)
			break
		}

		if pagesFetched == 0 {
			firstPageResult = pageResult
			if len(pageExtractions) > 0 {
				targetTableID = crossTableOnlyTarget(pageExtractions)
			}
			if targetTableID == "" && !hasUserLimit && !pagConfig.AutoFetch {
				singlePageCap := pageSize
				if singlePageCap <= 0 {
					singlePageCap = pagConfig.MaxCount
				}
				if singlePageCap > 0 && (maxCount <= 0 || singlePageCap < maxCount) {
					maxCount = singlePageCap
				}
			}
		}
		lastPageResult = pageResult
		pageValues = append(pageValues, pageResult.Value)

		previousCount := childExtractionResultCount(accumulated)
		for _, ext := range pageExtractions {
			if pagConfig.IdentityPath == "" && ext.paramName == pagConfig.DedupKey {
				pageExtractions, _ = filterExtractionsForDedup(pageExtractions, ext.childColID, seenRecords)
				pageKeys = nil
				for _, kept := range pageExtractions {
					if kept.childColID == ext.childColID && !kept.isWholeList() && len(kept.values) == childExtractionResultCount(pageExtractions) {
						pageKeys = itemKeys(actionRegistry.ActionKey, kept.values)
					}
				}
				break
			}
		}
		if len(pageKeys) > 0 {
			if previousCount > len(recordKeys) {
				recordKeys = append(recordKeys, make([]string, previousCount-len(recordKeys))...)
			}
			recordKeys = append(recordKeys, pageKeys...)
		}
		var mergeErr error
		accumulatedOrder, accumulatedMeta, accumulatedValues, mergeErr = mergePaginatedProcessorExtractions(
			accumulatedOrder,
			accumulatedMeta,
			accumulatedValues,
			pageExtractions,
		)
		if mergeErr != nil {
			return utils.NewFailedResult(fmt.Errorf("merge processor pagination page: %w", mergeErr)), nil
		}
		accumulated = buildPaginatedProcessorExtractions(accumulatedOrder, accumulatedMeta, accumulatedValues)

		pagesFetched++

		currentCount := childExtractionResultCount(accumulated)
		if currentCount == previousCount {
			pagesWithoutProgress++
		} else {
			pagesWithoutProgress = 0
		}
		if !ownsRichAPI {
			platformResponseReceived = true
			platformRows += currentCount - previousCount
		}
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":         column.ID,
			"source_row_id":     rowID,
			"page_index":        pagesFetched,
			"page_extractions":  len(pageExtractions),
			"accumulated_len":   len(accumulated),
			"accumulated":       summarizeProcessorExtractionsForDebug(accumulated),
			"current_count":     currentCount,
			"target_table_id":   targetTableID,
			"page_result_count": pageResultCount,
		}).Debug("paginated processor: loop state after merge")

		if maxCount > 0 && currentCount > maxCount {
			accumulated = capChildExtractions(accumulated, maxCount)
			currentCount = maxCount
		}
		if maxCount > 0 && currentCount >= maxCount {
			we.logger.WithFields(ctx, map[string]interface{}{
				"column_id":         column.ID,
				"source_row_id":     rowID,
				"page_index":        pagesFetched,
				"page_extractions":  summarizeProcessorExtractionsForDebug(pageExtractions),
				"accumulated_len":   len(accumulated),
				"accumulated":       summarizeProcessorExtractionsForDebug(accumulated),
				"current_count":     currentCount,
				"target_table_id":   targetTableID,
				"page_result_count": pageResultCount,
			}).Warn("paginated processor: breaking loop after merge")
			break
		}
		if keepInOneCell || (targetTableID == "" && !hasUserLimit && !pagConfig.AutoFetch) {
			break
		}

		if pagesWithoutProgress >= 5 {
			pageErr = errListWithoutProgress
			break
		}
		switch paginationType {
		case "offset", "page":
			currentOffset += pageResultCount
			currentCursor = strconv.Itoa(currentOffset)
			if pageResultCount == 0 || isLastOffsetPage(pageResponse, pagConfig, currentOffset, pageResultCount, effectivePageSize) {
				break paginationLoop
			}
		default:
			nextCursor, _ := pageResult.Metadata["next_cursor"].(string)
			if nextCursor == "" {
				break paginationLoop
			}
			if seenCursors[nextCursor] {
				pageErr = errRepeatedListCursor
				break paginationLoop
			}
			seenCursors[nextCursor] = true
			currentCursor = nextCursor
		}
	}

	finalCount := childExtractionResultCount(accumulated)
	if pageErr != nil && finalCount == 0 {
		return utils.NewFailedResult(pageErr), nil
	}
	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":          column.ID,
		"source_row_id":      rowID,
		"pages_fetched":      pagesFetched,
		"accumulated_len":    len(accumulated),
		"accumulated":        summarizeProcessorExtractionsForDebug(accumulated),
		"final_count":        finalCount,
		"target_table_id":    targetTableID,
		"last_page_metadata": summarizeExecutionMetadataForDebug(lastPageResult),
	}).Debug("paginated processor: loop finished before expansion")

	if finalCount == 0 {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":       column.ID,
			"source_row_id":   rowID,
			"pages_fetched":   pagesFetched,
			"accumulated_len": len(accumulated),
			"accumulated":     summarizeProcessorExtractionsForDebug(accumulated),
			"target_table_id": targetTableID,
		}).Warn("paginated processor: skipping expansion because final_count is zero")
	}

	maxExpansion := we.config.MaxRowExpansionLimit
	if maxExpansion <= 0 {
		maxExpansion = 1000
	}
	if finalCount > maxExpansion {
		accumulated = capChildExtractions(accumulated, maxExpansion)
		finalCount = maxExpansion
	}

	finalValue, finalRawResponse := buildPaginatedProcessorResult(pageValues, firstPageResult, lastPageResult)

	var newRowIDs []string
	if finalCount > 0 {
		if keepInOneCell {
			var kept int
			accumulated, kept = keepResultsInOneCell(accumulated)
			finalCount = min(finalCount, kept)
			// The row executor saves finalValue to column.ID after this returns, so it must not
			// overwrite a self-mapped list cell with the raw page.
			finalValue = keptColumnValue(accumulated, column.ID, finalValue, finalCount)
			if _, _, err := we.expandSameTableOrMixedMultiOutput(ctx, workflowMsg, column, rowID, nil, accumulated, 1, nil, false); err != nil {
				return utils.NewFailedResult(fmt.Errorf("write paginated processor results: %w", err)), nil
			}
		} else if crossTableOnlyTarget(accumulated) != "" {
			if err := we.expandProcessorMultiOutputFromExtractions(ctx, workflowMsg, column, rowID, accumulated, finalCount, recordKeys); err != nil {
				return utils.NewFailedResult(fmt.Errorf("write paginated processor expansion: %w", err)), nil
			}
		} else {
			// The aggregate belongs to the source result. Expanded rows carry a completed
			// parent marker and store their extracted values in the mapped child cells.
			ids, stored, err := we.expandSameTableOrMixedMultiOutput(ctx, workflowMsg, column, rowID, nil, accumulated, finalCount, recordKeys, false)
			if err != nil {
				return utils.NewFailedResult(fmt.Errorf("write paginated processor expansion: %w", err)), nil
			}
			// The job's expansion cap may have created fewer rows than finalCount-1, and
			// a provider record returned twice is stored once.
			finalCount = min(finalCount, stored)
			newRowIDs = ids
		}
	}

	committedPlatformRows := min(platformRows, finalCount)
	completedPlatformRun := committedPlatformRows > 0 || (platformResponseReceived && pageErr == nil)
	creditEvent, creditDelta = listCreditSettlement(pricing, pagConfig.MaxCount, committedPlatformRows, completedPlatformRun)
	totalCredits := 0
	if platformPageUsed && creditEvent == "success" {
		totalCredits = creditDelta
	}

	metadata := cloneExecutionMetadata(lastPageResult)
	metadata["paginated"] = true
	metadata["pages_fetched"] = pagesFetched
	metadata["results_count"] = finalCount
	metadata["credits_consumed"] = totalCredits
	metadata["processor_multi_output_publish_source_row_updated"] = true
	if len(newRowIDs) > 0 {
		// Read and removed by the row executor, which runs later columns on these rows
		// after it saves the source cell.
		metadata[expandedRowIDsMetadataKey] = newRowIDs
	}
	if finalRawResponse != "" {
		metadata["raw_response"] = finalRawResponse
	}

	// A cursor can lead through empty pages. The response envelope alone is
	// not a match when no records in the list survived extraction.
	if finalCount == 0 && pagConfig.IdentityPath != "" {
		metadata["list_exhausted"] = true
		return utils.NewNotFoundResult(nil, metadata), nil
	}

	result := utils.NewCompletedResult(finalValue, metadata)
	if pageErr != nil {
		result.Error = partialListError(finalCount, pageErr)
	}
	return result, nil
}

func (we *WorkflowExecutor) extractProcessorMultiOutputPage(
	ctx context.Context,
	column *entities.TableColumn,
	rawResponse string,
) ([]childColumnExtraction, int, []string, error) {
	if rawResponse == "" {
		return nil, 0, nil, fmt.Errorf("processor pagination page missing raw_response")
	}

	var apiResponse interface{}
	if err := json.Unmarshal([]byte(rawResponse), &apiResponse); err != nil {
		return nil, 0, nil, fmt.Errorf("parse processor pagination page raw_response: %w", err)
	}

	values, count, action, err := we.preExtractChildColumnsForProcessor(ctx, column, apiResponse)
	return values, count, providerItemKeys(action, apiResponse, count), err
}

func mergeProcessorExtractions(accumulated []childColumnExtraction, page []childColumnExtraction) ([]childColumnExtraction, int, error) {
	if len(accumulated) == 0 && len(page) == 0 {
		return []childColumnExtraction{}, 0, nil
	}
	if len(accumulated) == 0 {
		cloned := cloneChildExtractions(page)
		return cloned, childExtractionResultCount(cloned), nil
	}
	if len(page) == 0 {
		cloned := cloneChildExtractions(accumulated)
		return cloned, childExtractionResultCount(cloned), nil
	}

	orderedKeys := make([]string, 0, len(accumulated)+len(page))
	mergedByKey := make(map[string]childColumnExtraction, len(accumulated)+len(page))

	for _, ext := range accumulated {
		key := processorExtractionKey(ext)
		if _, exists := mergedByKey[key]; !exists {
			orderedKeys = append(orderedKeys, key)
			mergedByKey[key] = cloneChildExtractions([]childColumnExtraction{ext})[0]
			continue
		}

		existing := mergedByKey[key]
		existing.values = append(existing.values, ext.values...)
		mergedByKey[key] = existing
	}

	for _, ext := range page {
		key := processorExtractionKey(ext)
		if existing, exists := mergedByKey[key]; exists {
			existing.values = append(existing.values, ext.values...)
			mergedByKey[key] = existing
			continue
		}

		orderedKeys = append(orderedKeys, key)
		mergedByKey[key] = cloneChildExtractions([]childColumnExtraction{ext})[0]
	}

	merged := make([]childColumnExtraction, 0, len(orderedKeys))
	for _, key := range orderedKeys {
		merged = append(merged, mergedByKey[key])
	}

	return merged, childExtractionResultCount(merged), nil
}

func mergePaginatedProcessorExtractions(
	accumulatedOrder []string,
	accumulatedMeta map[string]childColumnExtraction,
	accumulatedValues map[string][]interface{},
	page []childColumnExtraction,
) ([]string, map[string]childColumnExtraction, map[string][]interface{}, error) {
	if accumulatedMeta == nil {
		accumulatedMeta = make(map[string]childColumnExtraction)
	}
	if accumulatedValues == nil {
		accumulatedValues = make(map[string][]interface{})
	}

	for _, ext := range page {
		key := processorExtractionKey(ext)
		if _, exists := accumulatedMeta[key]; !exists {
			meta := cloneChildExtractions([]childColumnExtraction{ext})[0]
			meta.values = nil
			accumulatedMeta[key] = meta
			accumulatedOrder = append(accumulatedOrder, key)
		}
		accumulatedValues[key] = append(accumulatedValues[key], ext.values...)
	}

	return accumulatedOrder, accumulatedMeta, accumulatedValues, nil
}

func buildPaginatedProcessorExtractions(
	accumulatedOrder []string,
	accumulatedMeta map[string]childColumnExtraction,
	accumulatedValues map[string][]interface{},
) []childColumnExtraction {
	if len(accumulatedOrder) == 0 {
		return []childColumnExtraction{}
	}

	merged := make([]childColumnExtraction, 0, len(accumulatedOrder))
	for _, key := range accumulatedOrder {
		meta, ok := accumulatedMeta[key]
		if !ok {
			continue
		}
		meta.values = append([]interface{}(nil), accumulatedValues[key]...)
		merged = append(merged, meta)
	}

	return merged
}

func (we *WorkflowExecutor) expandProcessorMultiOutputFromExtractions(
	ctx context.Context,
	workflowMsg *entities.WorkflowMessage,
	column *entities.TableColumn,
	sourceRowID string,
	extractions []childColumnExtraction,
	apiResultCount int,
	recordKeys []string,
) error {
	if apiResultCount <= 0 {
		return nil
	}

	targetTableID := crossTableOnlyTarget(extractions)
	if targetTableID == "" {
		we.logger.WithFields(ctx, map[string]interface{}{
			"column_id":   column.ID,
			"source_row":  sourceRowID,
			"extractions": summarizeProcessorExtractionsForDebug(extractions),
		}).Warn("paginated processor expansion: no single foreign target table resolved")
		return fmt.Errorf("paginated processor multi-output requires a single foreign target table")
	}

	maxCellBytes := we.expansionCellPayloadLimit(workflowMsg.EventPayload)
	rowCells := make([]entities.ExpansionRow, 0, apiResultCount)
	for i := 0; i < apiResultCount; i++ {
		seen := make(map[string]struct{}, len(extractions))
		cellsForRow := make([]entities.CellData, 0, len(extractions))
		for _, ext := range extractions {
			var childValue interface{}
			if ext.isWholeList() {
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
				JobID:                 workflowMsg.EventPayload.JobId,
				ProcessingStatus:      entities.CellStatusCompleted,
				WaterfallExecutionLog: "[]",
			}
			if err := data.SetValueInCell(&cell, childValue); err != nil {
				return fmt.Errorf("set processor expansion cell value: %w", err)
			}
			capExpansionCell(&cell, maxCellBytes)
			cellsForRow = append(cellsForRow, cell)
		}
		rowCells = append(rowCells, entities.ExpansionRow{Cells: deduplicateCells(cellsForRow)})
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":         column.ID,
		"source_row_id":     sourceRowID,
		"target_table_id":   targetTableID,
		"api_result_count":  apiResultCount,
		"row_cells_summary": summarizeRowCellsForDebug(rowCells),
		"extractions":       summarizeProcessorExtractionsForDebug(extractions),
	}).Debug("paginated processor expansion: prepared row cells for target table write")

	rowCells = identifyExpansionRows(rowCells, recordKeys)
	reservedRowIDs, existingReservedCount, err := we.dataManager.ReserveExpansionRowsWithCells(ctx, targetTableID, rowCells, workflowMsg.EventPayload.UserID)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id":         column.ID,
			"source_row_id":     sourceRowID,
			"target_table_id":   targetTableID,
			"api_result_count":  apiResultCount,
			"row_cells_summary": summarizeRowCellsForDebug(rowCells),
		}).Error("paginated processor expansion: target table reservation/write failed")
		return fmt.Errorf("reserve expansion rows with cells: %w", err)
	}
	if len(reservedRowIDs) != len(rowCells) {
		return fmt.Errorf("reserved %d rows, expected %d", len(reservedRowIDs), len(rowCells))
	}

	we.logger.WithFields(ctx, map[string]interface{}{
		"column_id":               column.ID,
		"source_row_id":           sourceRowID,
		"target_table_id":         targetTableID,
		"reserved_row_ids":        reservedRowIDs,
		"existing_reserved_count": existingReservedCount,
		"new_reserved_count":      len(reservedRowIDs) - existingReservedCount,
	}).Debug("paginated processor expansion: target table rows reserved and cells written")

	if existingReservedCount > 0 {
		we.publishRowUpdatedEvent(ctx, targetTableID, reservedRowIDs[:existingReservedCount])
	}
	if existingReservedCount < len(reservedRowIDs) {
		we.publishRowAddedEvent(ctx, targetTableID, reservedRowIDs[existingReservedCount:])
	}

	return nil
}

func processorExtractionKey(ext childColumnExtraction) string {
	return ext.paramName + "\x00" + ext.childColID + "\x00" + ext.targetTableID
}

func summarizeProcessorExtractionsForDebug(extractions []childColumnExtraction) []map[string]interface{} {
	summary := make([]map[string]interface{}, 0, len(extractions))
	for _, ext := range extractions {
		summary = append(summary, map[string]interface{}{
			"key":             processorExtractionKey(ext),
			"param_name":      ext.paramName,
			"child_column_id": ext.childColID,
			"target_table_id": ext.targetTableID,
			"values_count":    len(ext.values),
			"is_array_param":  utils.IsArrayParam(ext.paramSchema),
		})
	}
	return summary
}

func summarizeRowCellsForDebug(rowCells []entities.ExpansionRow) []map[string]interface{} {
	summary := make([]map[string]interface{}, 0, len(rowCells))
	for i, row := range rowCells {
		cells := row.Cells
		columnIDs := make([]string, 0, len(cells))
		for _, cell := range cells {
			columnIDs = append(columnIDs, cell.ColumnID)
		}
		summary = append(summary, map[string]interface{}{
			"row_index":   i,
			"cells_count": len(cells),
			"column_ids":  columnIDs,
		})
	}
	return summary
}

func summarizeExecutionMetadataForDebug(result *utils.ExecutionResult) map[string]interface{} {
	if result == nil || result.Metadata == nil {
		return map[string]interface{}{}
	}

	summary := map[string]interface{}{}
	if nextCursor, ok := result.Metadata["next_cursor"]; ok {
		summary["next_cursor"] = nextCursor
	}
	if rawResponse, ok := result.Metadata["raw_response"].(string); ok {
		summary["raw_response_length"] = len(rawResponse)
	}
	if paginated, ok := result.Metadata["paginated"]; ok {
		summary["paginated"] = paginated
	}
	if resultsCount, ok := result.Metadata["results_count"]; ok {
		summary["results_count"] = resultsCount
	}
	return summary
}

func cloneChildExtractions(extractions []childColumnExtraction) []childColumnExtraction {
	cloned := make([]childColumnExtraction, len(extractions))
	for i, ext := range extractions {
		cloned[i] = ext
		if ext.values != nil {
			cloned[i].values = append([]interface{}(nil), ext.values...)
		}
	}
	return cloned
}

func childExtractionResultCount(extractions []childColumnExtraction) int {
	maxLen := 0
	for _, ext := range extractions {
		maxLen = max(maxLen, ext.resultCount())
	}
	return maxLen
}

func cloneExecutionMetadata(result *utils.ExecutionResult) map[string]any {
	if result == nil || result.Metadata == nil {
		return make(map[string]any)
	}
	cloned := make(map[string]any, len(result.Metadata))
	for k, v := range result.Metadata {
		cloned[k] = v
	}
	return cloned
}

// keptColumnValue returns the list kept for the column's own cell: the self-mapped extraction's
// values, else the page value cut to the kept count.
func keptColumnValue(extractions []childColumnExtraction, columnID string, pageValue interface{}, keep int) interface{} {
	for _, ext := range extractions {
		if ext.childColID == columnID && ext.targetTableID == "" {
			return ext.values
		}
	}
	if list, ok := pageValue.([]interface{}); ok && len(list) > keep {
		return list[:keep]
	}
	return pageValue
}

func buildPaginatedProcessorResult(pageValues []interface{}, firstPageResult, lastPageResult *utils.ExecutionResult) (interface{}, string) {
	if len(pageValues) == 0 {
		if lastPageResult != nil {
			if raw, ok := lastPageResult.Metadata["raw_response"].(string); ok {
				return lastPageResult.Value, raw
			}
			return lastPageResult.Value, ""
		}
		return nil, ""
	}

	flattened := make([]interface{}, 0)
	allArrays := true
	for _, pageValue := range pageValues {
		values, ok := pageValue.([]interface{})
		if !ok {
			allArrays = false
			break
		}
		flattened = append(flattened, values...)
	}
	if allArrays {
		raw, _ := json.Marshal(flattened)
		return flattened, string(raw)
	}

	if len(pageValues) == 1 {
		if firstPageResult != nil && firstPageResult.Metadata != nil {
			if raw, ok := firstPageResult.Metadata["raw_response"].(string); ok {
				return pageValues[0], raw
			}
		}
	}

	synthetic := map[string]interface{}{
		"paginated": true,
		"pages":     pageValues,
	}
	raw, _ := json.Marshal(synthetic)
	return synthetic, string(raw)
}
