package datasource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// Engine handles data_source-type columns
type Engine struct {
	dataManager          data.Manager
	cacheManager         redis.CacheManager
	redisClient          clients.RedisClient
	secretsManagerClient secretsmanager.Client
	logger               *clients.Logger
	httpClient           *http.Client
	credentialsHelper    *engines.CredentialsHelper
	authHelper           *utils.AuthHelper
	httpHelper           *utils.HTTPHelper
	pollingHelper        *engines.PollingHelper
	rateLimiter          ratelimit.ProviderRateLimiter
	dripScheduler        ratelimit.DripScheduler
	config               *entities.Config
}

// SetDripScheduler configures the non-blocking workflow:drip_resume scheduler for rate-limited runs.
func (e *Engine) SetDripScheduler(s ratelimit.DripScheduler) {
	e.dripScheduler = s
}

// DatasourceConfig stores the offset state for pagination
type DatasourceConfig struct {
	// Can be numeric (for standard offset pagination) or string (for cursor-based pagination like HubSpot)
	CurrentOffset string `json:"current_offset"`
}

// PaginationStrategy defines how to apply pagination parameters to API requests
type PaginationStrategy interface {
	// ApplyPagination adds pagination parameters to query params based on offset and limit
	ApplyPagination(queryParams map[string]string, offset, limit int)
}

// OffsetPaginationStrategy uses standard offset/limit pagination
type OffsetPaginationStrategy struct {
	OffsetParam string // API param name for offset (default: "offset")
	LimitParam  string // API param name for limit (default: "limit")
}

func (s *OffsetPaginationStrategy) ApplyPagination(queryParams map[string]string, offset, limit int) {
	offsetKey := s.OffsetParam
	if offsetKey == "" {
		offsetKey = "offset"
	}
	limitKey := s.LimitParam
	if limitKey == "" {
		limitKey = "limit"
	}
	if _, has := queryParams[offsetKey]; !has {
		queryParams[offsetKey] = fmt.Sprintf("%d", offset)
	}
	if _, has := queryParams[limitKey]; !has {
		queryParams[limitKey] = fmt.Sprintf("%d", limit)
	}
}

// CursorPaginationStrategy uses cursor-based pagination (e.g., HubSpot's "after" parameter)
type CursorPaginationStrategy struct {
	LimitParam string // API param name for limit (default: "limit")
}

func (s *CursorPaginationStrategy) ApplyPagination(queryParams map[string]string, offset, limit int) {
	limitKey := s.LimitParam
	if limitKey == "" {
		limitKey = "limit"
	}
	if _, has := queryParams[limitKey]; !has {
		queryParams[limitKey] = fmt.Sprintf("%d", limit)
	}
	// Cursor value is handled via {{after}}/{{cursor}} template substitution, not here
}

// TemplatePaginationStrategy relies entirely on template variables - no automatic params added
type TemplatePaginationStrategy struct{}

func (s *TemplatePaginationStrategy) ApplyPagination(queryParams map[string]string, offset, limit int) {
	// Do nothing - all pagination params must be defined in action config via templates
}

// paginationVars holds executor-controlled pagination values that must be substituted into
// request templates before user InputMapping so they cannot be overridden by user input.
type paginationVars struct {
	Limit          int
	Offset         int
	Cursor         string
	ZeroBasedIndex bool
}

// substitutePaginationVarsInString replaces {{limit}}, {{offset}}, {{page}}, and {{after}}
// in s with their current pagination values.
// Returns skip=true when {{after}} is present but no cursor is set — callers should omit
// the parameter entirely in that case (e.g. skip query param, drop body key) to avoid
// sending an empty "after" value which most cursor APIs reject on the first page.
func substitutePaginationVarsInString(s string, vars paginationVars) (result string, skip bool) {
	result = s
	if strings.Contains(result, "{{limit}}") {
		result = strings.ReplaceAll(result, "{{limit}}", strconv.Itoa(vars.Limit))
	}
	if strings.Contains(result, "{{offset}}") {
		result = strings.ReplaceAll(result, "{{offset}}", strconv.Itoa(vars.Offset))
	}
	if strings.Contains(result, "{{page}}") {
		page := calculatePage(vars.Offset, vars.Limit, vars.ZeroBasedIndex)
		result = strings.ReplaceAll(result, "{{page}}", strconv.Itoa(page))
	}

	hasAfter := strings.Contains(result, "{{after}}")
	hasCursor := strings.Contains(result, "{{cursor}}")
	if hasAfter || hasCursor {
		if vars.Cursor != "" && vars.Cursor != "0" {
			cursorValue := vars.Cursor
			if parsed, ok := parseCursorJSONArray(vars.Cursor); ok {
				if len(parsed) == 1 {
					if formatted, ok := formatCursorValue(parsed[0]); ok && formatted != "" {
						cursorValue = formatted
					}
				}
			}
			result = strings.ReplaceAll(result, "{{after}}", cursorValue)
			result = strings.ReplaceAll(result, "{{cursor}}", cursorValue)
		} else {
			skip = true
		}
	}

	return result, skip
}

// substitutePaginationVarsInMap recursively pre-substitutes pagination vars in a JSON object.
// Keys whose string value reduces to a skip ({{after}} with no cursor) are omitted from the result.
// When a value is *entirely* an integer pagination variable ({{limit}}, {{offset}}, {{page}}),
// the native int is stored so JSON-serialised request bodies carry the correct numeric type.
func substitutePaginationVarsInMap(m map[string]interface{}, vars paginationVars) map[string]interface{} {
	result := make(map[string]interface{}, len(m))
	cursorValue, cursorIsJSON := parseCursorJSON(vars.Cursor)
	for k, v := range m {
		switch val := v.(type) {
		case string:
			if (val == "{{after}}" || val == "{{cursor}}") && cursorIsJSON {
				result[k] = cursorValue
				continue
			}
			substituted, skip := substitutePaginationVarsInString(val, vars)
			if !skip {
				// Preserve integer type for pure pagination-variable values so that APIs
				// requiring numeric fields (e.g. "limit must be integer") are satisfied.
				switch val {
				case "{{limit}}":
					result[k] = vars.Limit
				case "{{offset}}":
					result[k] = vars.Offset
				case "{{page}}":
					page := calculatePage(vars.Offset, vars.Limit, vars.ZeroBasedIndex)
					result[k] = page
				default:
					result[k] = substituted
				}
			}
		case map[string]interface{}:
			result[k] = substitutePaginationVarsInMap(val, vars)
		case []interface{}:
			result[k] = substitutePaginationVarsInArray(val, vars)
		default:
			result[k] = v
		}
	}
	return result
}

// substitutePaginationVarsInArray recursively pre-substitutes pagination vars in a JSON array.
func substitutePaginationVarsInArray(arr []interface{}, vars paginationVars) []interface{} {
	result := make([]interface{}, 0, len(arr))
	cursorValue, cursorIsJSON := parseCursorJSON(vars.Cursor)
	for _, v := range arr {
		switch val := v.(type) {
		case string:
			if (val == "{{after}}" || val == "{{cursor}}") && cursorIsJSON {
				switch typed := cursorValue.(type) {
				case []interface{}:
					result = append(result, typed...)
				default:
					result = append(result, typed)
				}
				continue
			}
			substituted, skip := substitutePaginationVarsInString(val, vars)
			if !skip {
				// Preserve integer type for pure pagination-variable values (same logic as map).
				switch val {
				case "{{limit}}":
					result = append(result, vars.Limit)
				case "{{offset}}":
					result = append(result, vars.Offset)
				case "{{page}}":
					page := calculatePage(vars.Offset, vars.Limit, vars.ZeroBasedIndex)
					result = append(result, page)
				default:
					result = append(result, substituted)
				}
			}
		case map[string]interface{}:
			result = append(result, substitutePaginationVarsInMap(val, vars))
		case []interface{}:
			result = append(result, substitutePaginationVarsInArray(val, vars))
		default:
			result = append(result, v)
		}
	}
	return result
}

func parseCursorJSON(cursor string) (interface{}, bool) {
	trimmed := strings.TrimSpace(cursor)
	if trimmed == "" {
		return nil, false
	}
	if !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "{") {
		return nil, false
	}
	var decoded interface{}
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return nil, false
	}
	return decoded, true
}

func parseCursorJSONArray(cursor string) ([]interface{}, bool) {
	decoded, ok := parseCursorJSON(cursor)
	if !ok {
		return nil, false
	}
	arr, ok := decoded.([]interface{})
	if !ok {
		return nil, false
	}
	return arr, true
}

func unwrapSingleElementJSONArray(cursor string) (string, bool) {
	arr, ok := parseCursorJSONArray(cursor)
	if !ok || len(arr) != 1 {
		return "", false
	}
	formatted, ok := formatCursorValue(arr[0])
	if !ok || formatted == "" {
		return "", false
	}
	return formatted, true
}

// NewEngine creates a new datasource engine
func NewEngine(dataManager data.Manager, cacheManager redis.CacheManager, redisClient clients.RedisClient, secretsManagerClient secretsmanager.Client, logger *clients.Logger, rateLimiter ratelimit.ProviderRateLimiter) *Engine {
	return NewEngineWithConfig(dataManager, cacheManager, redisClient, secretsManagerClient, logger, rateLimiter, nil)
}

// NewEngineWithConfig creates a new datasource engine using optional config for QA mock transport routing.
func NewEngineWithConfig(dataManager data.Manager, cacheManager redis.CacheManager, redisClient clients.RedisClient, secretsManagerClient secretsmanager.Client, logger *clients.Logger, rateLimiter ratelimit.ProviderRateLimiter, config *entities.Config) *Engine {
	httpClient := engines.NewCatalogHTTPClient(60*time.Second, config)
	authHelper := utils.NewAuthHelper(logger, httpClient)
	credentialsHelper := engines.NewCredentialsHelper(dataManager, secretsManagerClient, logger, config)
	authHelper.SetCredentialsUpdater(credentialsHelper)
	return &Engine{
		dataManager:          dataManager,
		cacheManager:         cacheManager,
		redisClient:          redisClient,
		secretsManagerClient: secretsManagerClient,
		logger:               logger,
		credentialsHelper:    credentialsHelper,
		authHelper:           authHelper,
		httpHelper:           utils.NewHTTPHelper(logger, authHelper),
		pollingHelper:        engines.NewPollingHelper(logger, httpClient, authHelper),
		httpClient:           httpClient,
		rateLimiter:          rateLimiter,
		config:               config,
	}
}

// determinePaginationStrategy determines which pagination strategy to use based on action config.
// Uses PaginationConfig (from ExecutionRequest) for configurable param names (PaginationParam, LimitParam).
// Returns (strategy, nil) if valid strategy is found, (nil, nil) if not specified, or (nil, error) if invalid strategy.
func (e *Engine) determinePaginationStrategy(ctx context.Context, actionConfig map[string]interface{}, pagConfig *entities.PaginationConfig) (PaginationStrategy, error) {
	// Extract configurable param names from PaginationConfig
	var paginationParam, limitParam string
	if pagConfig != nil {
		paginationParam = pagConfig.PaginationParam
		limitParam = pagConfig.LimitParam
	}

	// Check if action config specifies a pagination strategy
	if paginationStrategy, ok := actionConfig["paginationStrategy"].(string); ok {
		switch paginationStrategy {
		case "cursor":
			e.logger.Debug(ctx, "Using cursor pagination strategy from action config")
			return &CursorPaginationStrategy{LimitParam: limitParam}, nil
		case "offset":
			e.logger.Debug(ctx, "Using offset pagination strategy from action config")
			return &OffsetPaginationStrategy{OffsetParam: paginationParam, LimitParam: limitParam}, nil
		case "template":
			e.logger.Debug(ctx, "Using template pagination strategy from action config")
			return &TemplatePaginationStrategy{}, nil
		default:
			err := fmt.Errorf("unknown pagination strategy '%s' specified in action config. Valid values are: 'cursor', 'offset', 'template'", paginationStrategy)
			e.logger.WithError(ctx, err).WithFields(map[string]any{
				"pagination_strategy": paginationStrategy,
			}).Error("Invalid pagination strategy specified in action config")
			return nil, err
		}
	}

	// No pagination strategy specified - return nil (not an error, just means no automatic pagination)
	// Pagination parameters must be handled via templates ({{offset}}, {{limit}}, {{after}}/{{cursor}}) in action config
	e.logger.Debug(ctx, "No pagination strategy specified in action config - pagination params must be defined via templates")
	return nil, nil
}

// Execute runs the datasource logic
// TODO: Refactor common code between processor and datasource engines into shared utilities
func (e *Engine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	// Validate required fields - Node is required for datasource execution
	if req.Node == nil {
		return utils.NewFailedResult(fmt.Errorf("node is required for datasource execution")), nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"column_id": req.Node.ID,
		"row_id":    req.RowId,
		"job_id":    req.JobID,
	}).Info("Executing datasource column")

	// Step 1: Check if this is an incoming webhook datasource column
	// If it has a webhook config with webhookId set, it means data is pushed via webhook, not pulled via API
	// In this case, skip processing since data will be provided by the webhook service
	if req.Node.WebhookID != "" {
		e.logger.WithFields(ctx, map[string]any{
			"column_id":  req.Node.ID,
			"row_id":     req.RowId,
			"webhook_id": req.Node.WebhookID,
		}).Debug("Datasource column has webhook config - skipping execution, data will be provided by webhook service")
		return utils.NewCompletedResult(
			time.Now().UTC().Format("Jan 2, 2006 3:04 PM MST"), // same UTC format the backend writes on ingest
			map[string]any{
				"source": "webhook_datasource",
			},
		), nil
	}

	// Step 2: Get action ID and account ID from column config
	actionID := ""
	accountID := ""
	if req.Node.ColumnConfig != nil {
		actionID = req.Node.ColumnConfig.ActionID
		accountID = req.Node.ColumnConfig.AccountID
	}

	if actionID == "" {
		return utils.NewFailedResult(fmt.Errorf("datasource column must have action_id")), nil
	}

	// Step 3: Get action registry from cache
	actionRegistry, earlyReturn := engines.FetchAndValidateActionRegistry(ctx, e.cacheManager, e.logger, actionID, "datasource")
	if earlyReturn != nil {
		return earlyReturn, nil
	}

	// Step 4: Read current offset from DatasourceConfig in Node
	columnID := req.Node.ID

	// Step 4: Determine API offset and cursor from ExecutionRequest (priority) or ColumnConfig (fallback)
	// This supports both numeric offsets and cursor-based pagination
	apiOffset := 0
	apiOffsetStr := ""

	if req.CurrentCursor != "" {
		// Used during pagination loop
		apiOffsetStr = req.CurrentCursor
		if parsedOffset, err := strconv.Atoi(apiOffsetStr); err == nil {
			apiOffset = parsedOffset
		}
	} else if req.Node.ColumnConfig != nil && req.Node.ColumnConfig.CurrentOffset != "" {
		// Initial state from database
		apiOffsetStr = req.Node.ColumnConfig.CurrentOffset
		if parsedOffset, err := strconv.Atoi(apiOffsetStr); err == nil {
			apiOffset = parsedOffset
		}
		e.logger.WithFields(ctx, map[string]any{
			"api_offset_str": apiOffsetStr,
			"column_id":      columnID,
		}).Debug("Retrieved API offset from datasource config (initial)")
	}

	e.logger.WithFields(ctx, map[string]any{
		"api_offset":     apiOffset,
		"api_offset_str": apiOffsetStr,
		"row_index":      req.RowIndex,
		"column_id":      columnID,
	}).Debug("Using API offset/cursor for batch call")

	// Step 5: Determine limit (number of rows to fetch)
	// Priority: 1. Request PageSize, 2. TotalRows, 3. Default 1
	limit := req.PageSize
	if limit <= 0 {
		limit = max(1, req.TotalRows)
	}

	e.logger.WithFields(ctx, map[string]any{
		"limit":      limit,
		"total_rows": req.TotalRows,
	}).Debug("Using API limit")

	// Step 5.5: Get action package and resolve BYOK RichAPI credentials if needed
	actionPackage, err := engines.FetchActionPackage(ctx, e.cacheManager, e.logger, actionRegistry.PackageID)
	if err != nil {
		return utils.NewFailedResult(err), nil
	}

	resolvedNode, credentialPackageID, err := engines.ResolveActionAccount(ctx, e.redisClient, e.dataManager, e.config, e.credentialsHelper, req.WorkspaceID, actionPackage, req.Node)
	if err != nil {
		return utils.NewFailedResult(err), nil
	}
	usedRichAPIOwnAccountID := credentialPackageID != ""
	if usedRichAPIOwnAccountID {
		if req.DeferDatasourceOffset {
			req.UsesOwnRichAPIAccount = true
		}
	} else {
		credentialPackageID = actionRegistry.PackageID
	}
	if resolvedNode != req.Node || req.UsesOwnRichAPIAccount != usedRichAPIOwnAccountID {
		boundRequest := *req
		boundRequest.Node = resolvedNode
		boundRequest.UsesOwnRichAPIAccount = usedRichAPIOwnAccountID
		req = &boundRequest
	}
	if e.config != nil && !e.config.Features.PlatformProvidersEnabled &&
		actionPackage != nil && actionPackage.PackageKey == engines.RichAPIPackageKey && !usedRichAPIOwnAccountID {
		return utils.NewFailedResult(fmt.Errorf("%s workspace has no verified RichAPI key", data.RichAPINotConnectedPrefix)), nil
	}
	if usedRichAPIOwnAccountID && req.Node != nil && req.Node.ColumnConfig != nil {
		accountID = req.Node.ColumnConfig.AccountID
	}

	// Step 6: Check LRU cache for API response at this offset
	// Use a cache key that is column-agnostic to allow multiple columns using the same API to share the cache
	// This prevents calling the same API multiple times for different columns in the same row
	// Use job-level cache since the API response is shared across all rows/columns with same action+offset+account
	// Include accountID to prevent cross-account data mixing for CRM APIs (e.g., HubSpot, Salesforce)
	cacheOffsetKey := apiOffsetStr
	if cacheOffsetKey == "" {
		cacheOffsetKey = "0"
	}
	apiCacheKey := fmt.Sprintf("%s_%s_offset_%s", actionID, accountID, cacheOffsetKey)

	if req.LRUCacheManager != nil {
		if cachedResult, handled, err := e.tryProcessCachedAPIResponse(
			ctx,
			req,
			apiCacheKey,
			apiOffset,
			limit,
			columnID,
			accountID,
			actionRegistry,
		); handled {
			if err != nil {
				return nil, err
			}
			return cachedResult, nil
		}
	}

	// Step 8: Execute API call with offset and limit
	responseBody, err := e.executeAPICall(ctx, req, actionRegistry, actionPackage, credentialPackageID, apiOffset, apiOffsetStr, limit)
	if err != nil {
		if !req.DeferDatasourceOffset {
			// Send credit cancel message for any failed API call (including validation errors)
			failActionID := ""
			if req.Node.ColumnConfig != nil {
				failActionID = req.Node.ColumnConfig.ActionID
			}
			creditsToCancel := 0
			if !req.UsesOwnRichAPIAccount {
				creditsToCancel = e.extractCreditsFromPricing(actionRegistry.PricingConfig, false)
			}
			failCellID := engines.BuildCellID(req.RowId, req.Node.ID)
			// Fire-and-forget: SendCreditMessage logs failures internally; credit message errors
			// must not block workflow execution, so the error is intentionally ignored here.
			_ = engines.SendCreditMessage(ctx, e.redisClient, e.logger, engines.CreditMessageParams{
				Action:             "fail",
				Credits:            creditsToCancel,
				JobID:              req.JobID,
				RowID:              req.RowId,
				ColumnID:           req.Node.ID,
				ActionID:           failActionID,
				OrganizationID:     req.OrganizationID,
				CellID:             failCellID,
				WorkspaceID:        req.WorkspaceID,
				UserID:             req.UserID,
				TableID:            req.TableID,
				ScheduledJobID:     req.ScheduledJobID,
				CreditAccumulator:  req.CreditAccumulator,
				CreditsPerAction:   req.CreditsPerAction,
				CreditsPerActionMu: req.CreditsPerActionMu,
			})

		}

		// Check if it's a validation error using errors.As for type-safe checking
		var validationErr *utils.ValidationError
		if errors.As(err, &validationErr) {
			if validationErr.Message == "condition_not_met" {
				e.logger.WithError(ctx, err).Info("Input dependency condition not met")
				return utils.NewConditionNotMetBecauseResult(strings.Join(validationErr.Errors, ", ")), nil
			}

			e.logger.WithError(ctx, err).Error("Input parameter validation failed")
			return utils.NewValidationFailedResult(err), nil
		}
		// Check if it's a 404 error
		if httpErr, ok := err.(*engines.HTTPError); ok && httpErr.StatusCode == 404 {
			return utils.NewNotFoundResult(
				err,
				map[string]any{
					"source":              "datasource_api",
					"own_richapi_account": req.UsesOwnRichAPIAccount,
					"status_code":         httpErr.StatusCode,
					"raw_response":        httpErr.Body,
					"offset":              apiOffset,
				},
			), nil
		}
		// Check if async polling timed out or exhausted max attempts
		if strings.Contains(err.Error(), "polling timeout exceeded") || strings.Contains(err.Error(), "max poll attempts") {
			return utils.NewNotFoundResult(
				fmt.Errorf("max polling attempts exceeded for async datasource action"),
				map[string]any{
					"action_id": actionID,
					"source":    "datasource_async_polling",
				},
			), nil
		}
		return utils.NewFailedResult(err), nil
	}

	// Step 9: Store response in LRU cache (job-level cache for sharing across rows/columns)
	if req.LRUCacheManager != nil {
		req.LRUCacheManager.SetJobAPICache(req.JobID, apiCacheKey, &entities.APIResponseCacheEntry{
			Response: responseBody,
			Error:    nil,
			CacheKey: apiCacheKey,
		})
		e.logger.WithFields(ctx, map[string]any{
			"cache_key":  apiCacheKey,
			"offset":     apiOffset,
			"job_id":     req.JobID,
			"column_id":  req.Node.ID,
			"account_id": accountID,
			"cache_size": len(responseBody),
		}).Info("Stored API response in job-level LRU cache for future use")
	}

	// Step 10: Process response and extract values, and get next cursor if available
	result, nextCursor, err := e.processAPIResponse(ctx, req, responseBody, false, actionRegistry, apiOffset, actionPackage, req.RowIndex)
	if err != nil {
		return nil, err
	}

	e.finalizeProcessedDatasourceResult(ctx, req, result, nextCursor, apiOffset, columnID, false)
	result.Metadata["own_richapi_account"] = req.UsesOwnRichAPIAccount

	return result, nil
}

func (e *Engine) tryProcessCachedAPIResponse(
	ctx context.Context,
	req *utils.ExecutionRequest,
	apiCacheKey string,
	apiOffset int,
	limit int,
	columnID string,
	accountID string,
	actionRegistry *entities.ActionRegistry,
) (*utils.ExecutionResult, bool, error) {
	if req.LRUCacheManager == nil {
		return nil, false, nil
	}

	cachedEntry, exists := req.LRUCacheManager.GetJobAPICache(req.JobID, apiCacheKey)
	if !exists || cachedEntry == nil || cachedEntry.Error != nil || cachedEntry.Response == nil {
		return nil, false, nil
	}

	cachedResponse := cachedResponseBytes(cachedEntry.Response)
	if len(cachedResponse) == 0 {
		return nil, false, nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"cache_key":  apiCacheKey,
		"offset":     apiOffset,
		"limit":      limit,
		"job_id":     req.JobID,
		"column_id":  req.Node.ID,
		"account_id": accountID,
	}).Info("LRU cache hit - using cached API response with offset")

	actionPackage, err := engines.FetchActionPackage(ctx, e.cacheManager, e.logger, actionRegistry.PackageID)
	if err != nil {
		return utils.NewFailedResult(err), true, nil
	}

	result, nextCursor, err := e.processAPIResponse(ctx, req, cachedResponse, true, actionRegistry, apiOffset, actionPackage, req.RowIndex)
	if err != nil {
		return nil, true, err
	}

	e.finalizeProcessedDatasourceResult(ctx, req, result, nextCursor, apiOffset, columnID, true)
	result.Metadata["own_richapi_account"] = req.UsesOwnRichAPIAccount
	return result, true, nil
}

func cachedResponseBytes(response any) []byte {
	if respBytes, ok := response.([]byte); ok {
		return respBytes
	}
	if respStr, ok := response.(string); ok {
		return []byte(respStr)
	}
	return nil
}

func (e *Engine) finalizeProcessedDatasourceResult(
	ctx context.Context,
	req *utils.ExecutionRequest,
	result *utils.ExecutionResult,
	nextCursor string,
	apiOffset int,
	columnID string,
	fromCache bool,
) {
	// Persist offset only after successful response processing.
	if !req.DeferDatasourceOffset && (req.IsColumnLevel || req.RowIndex == req.TotalRows-1) {
		newOffsetStr := nextDatasourceOffset(req, result, nextCursor, apiOffset)
		if newOffsetStr != "" {
			expected := req.CurrentCursor
			if expected == "" && req.Node.ColumnConfig != nil {
				expected = req.Node.ColumnConfig.CurrentOffset
			}
			fields := map[string]any{
				"column_id": columnID, "expected_offset": expected, "new_offset": newOffsetStr, "from_cache": fromCache,
			}
			updated, err := e.dataManager.UpdateDatasourceOffset(ctx, columnID, expected, newOffsetStr)
			if err != nil {
				e.logger.WithError(ctx, err).WithFields(fields).Error("Failed to persist datasource offset")
			} else if !updated {
				e.logger.WithFields(ctx, fields).Warn("Datasource offset update skipped for stale cursor or inactive column")
			} else {
				e.logger.WithFields(ctx, fields).Debug("Updated datasource offset for next run")
			}
		}
	}

	if result.Metadata == nil {
		result.Metadata = make(map[string]any)
	}
	result.Metadata["next_cursor"] = nextCursor
}

func nextDatasourceOffset(req *utils.ExecutionRequest, result *utils.ExecutionResult, nextCursor string, apiOffset int) string {
	if req.PaginationConfig != nil && req.PaginationConfig.Type == "cursor" {
		return nextCursor
	}
	if result.Metadata != nil {
		if count, ok := result.Metadata["api_result_count"].(int); ok && count > 0 {
			return fmt.Sprintf("%d", apiOffset+count)
		}
	}
	return ""
}

// executeAPICall executes an API call for datasource with offset and limit
func (e *Engine) executeAPICall(ctx context.Context, req *utils.ExecutionRequest, actionRegistry *entities.ActionRegistry, actionPackage *entities.ActionPackage, credentialPackageID string, offset int, cursor string, limit int) ([]byte, error) {
	actionConfig, authConfig, err := utils.ParseActionAndAuthConfig(ctx, e.logger, actionRegistry.ActionConfig, actionPackage.AuthConfig)
	if err != nil {
		return nil, err
	}
	if actionPackage != nil {
		authConfig = utils.AttachPackageAllowedHosts(authConfig, actionPackage.TestConfig, actionPackage.AuthConfig)
	}

	authType := utils.GetString(authConfig, "type")

	// Step 4: Get auth credentials and handle OAuth2 token generation.
	authCredentials, err := e.authHelper.ResolveAuthCredentials(ctx, req, authType, authConfig, credentialPackageID, e.credentialsHelper)
	if err != nil {
		return nil, err
	}

	if req.UsesOwnRichAPIAccount && authType != "none" && len(authCredentials) == 0 {
		return nil, fmt.Errorf("%s reconnect the RichAPI key in workspace integrations", data.RichAPINotConnectedPrefix)
	}

	// Check if this is an async action that requires polling
	if actionRegistry.IsAsync && actionRegistry.PollingConfig != nil {
		e.logger.WithFields(ctx, map[string]any{
			"action_id": actionRegistry.ID,
		}).Info("Detected async datasource action, delegating to async polling handler")
		return e.executeAsyncAPICall(ctx, req, actionRegistry, actionPackage, actionConfig, authConfig, authCredentials, offset, cursor, limit)
	}

	// Step 5: Build HTTP request with template substitution, offset, and limit
	httpReq, err := e.buildHTTPRequest(ctx, req, actionConfig, authConfig, authCredentials, actionPackage, actionRegistry, offset, cursor, limit)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to build HTTP request")
		return nil, fmt.Errorf("failed to build HTTP request: %w", err)
	}

	// Step 6: Execute HTTP request with retry logic
	var responseBody []byte
	retryConfig := utils.GetRetryConfig(actionConfig)

	// Parse rate limit config from ActionRegistry pricing config
	// The retry worker resumes a row, so it cannot park a whole-column import.
	dripScheduler := e.dripScheduler
	if req.DeferDatasourceOffset && req.RowId == "" {
		dripScheduler = nil
	}
	rlConfig := ratelimit.ParseRateLimitConfig(actionRegistry.PricingConfig, actionRegistry.ID).WithScope(actionRegistry.PackageID, req.WorkspaceID, ratelimit.ScopeCredential(ctx, e.rateLimiter, req.CredentialAccountID()))

	for attempt := 0; attempt <= utils.GetIntFromInterface(retryConfig["maxRetries"]); attempt++ {
		if attempt > 0 {
			delay := time.Duration(utils.GetIntFromInterface(retryConfig["retryDelay"])) * time.Millisecond
			e.logger.WithFields(ctx, map[string]any{
				"attempt":  attempt,
				"delay_ms": delay.Milliseconds(),
			}).Debug("Retrying API call")
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}

		// Rate limit gate: non-blocking drip_resume (also honors pod-wide 429 backoff when static limits are 0)
		if e.rateLimiter != nil {
			if err := ratelimit.AcquireOrScheduleDrip(ctx, e.rateLimiter, dripScheduler, rlConfig, ratelimit.DripResumePayload{
				JobID:           req.JobID,
				TableInstanceID: req.TableID,
				WorkspaceID:     req.WorkspaceID,
				OrganizationID:  req.OrganizationID,
				UserID:          req.UserID,
				RowID:           req.RowId,
				ColumnID:        req.Node.ID,
				ActionID:        rlConfig.ActionID,
				Provider:        rlConfig.Provider,
				Attempt:         req.DripAttempt + 1,
			}); err != nil {
				return nil, err
			}
		}

		if handled, chunkBody, chunkErr := MaybeExecuteChunkedApifyRead(ctx, e.httpClient, httpReq, actionConfig); handled {
			if chunkErr != nil {
				if !errors.Is(chunkErr, ErrApifyBatchBytesExceeded) && ctx.Err() == nil && attempt < utils.GetIntFromInterface(retryConfig["maxRetries"]) {
					continue
				}
				return nil, chunkErr
			}
			responseBody = chunkBody
			break
		}

		resp, err := e.httpClient.Do(httpReq)
		if err != nil {
			if attempt < utils.GetIntFromInterface(retryConfig["maxRetries"]) {
				continue
			}
			e.logger.WithError(ctx, err).Error("API call failed after retries")
			return nil, fmt.Errorf("API call failed: %w", err)
		}
		responseBody, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close() // Close immediately after reading
		if err != nil {
			e.logger.WithError(ctx, err).Error("Failed to read response body")
			return nil, fmt.Errorf("failed to read response: %w", err)
		}

		maxRetries := utils.GetIntFromInterface(retryConfig["maxRetries"])
		outcome := ratelimit.ClassifyHTTPOutcome(resp.StatusCode, string(responseBody), resp.Header.Get("Retry-After"))
		if outcome.Kind == ratelimit.HTTPOutcomeRateLimited {
			if e.rateLimiter != nil {
				e.rateLimiter.RecordExternalRateLimit(rlConfig.Key(), outcome.RetryAfter)
			}
			e.logger.WithFields(ctx, map[string]any{
				"action_id":       actionRegistry.ID,
				"retry_after_sec": int(outcome.RetryAfter.Seconds()),
				"attempt":         attempt,
			}).Warn("Provider returned 429, recorded backoff")
			if dripScheduler != nil && attempt >= maxRetries {
				if dripErr := ratelimit.ScheduleDripRetry(ctx, dripScheduler, ratelimit.DripResumePayload{
					JobID:           req.JobID,
					TableInstanceID: req.TableID,
					WorkspaceID:     req.WorkspaceID,
					OrganizationID:  req.OrganizationID,
					UserID:          req.UserID,
					RowID:           req.RowId,
					ColumnID:        req.Node.ID,
					ActionID:        rlConfig.ActionID,
					Provider:        rlConfig.Provider,
					Attempt:         req.DripAttempt + 1,
				}, outcome.RetryAfter); errors.Is(dripErr, ratelimit.ErrScheduledRetry) {
					return nil, dripErr
				}
			}
			if utils.IsRetryableStatus(resp.StatusCode, retryConfig["retryableStatusCodes"]) && attempt < maxRetries {
				continue
			}
		} else if utils.IsRetryableStatus(resp.StatusCode, retryConfig["retryableStatusCodes"]) {
			if attempt < maxRetries {
				continue
			}
		}

		// Handle success call and empty response
		if resp.StatusCode >= 204 {
			if len(bytes.TrimSpace(responseBody)) == 0 {
				responseBody = []byte(`{"status": "success", "success": true}`)
			}
		}

		// Handle error status codes
		if resp.StatusCode >= 400 {
			// A 401 or 403 reply can quote the key that was sent: keep it out of the logs.
			fields := map[string]any{"status_code": resp.StatusCode}
			if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
				fields["response"] = redact.Message(string(responseBody), 500)
			}
			e.logger.WithFields(ctx, fields).Error("API returned error status")

			// Create error with status code for handling in Execute
			if resp.StatusCode == 404 {
				return nil, &engines.HTTPError{
					StatusCode: resp.StatusCode,
					Message:    fmt.Sprintf("API returned 404 Not Found: %s", string(responseBody)),
					Body:       string(responseBody),
				}
			}

			// The user's own RichAPI balance is empty. Without the marker they are told to contact support.
			if resp.StatusCode == http.StatusPaymentRequired && req.UsesOwnRichAPIAccount {
				return nil, errors.New("richapi_insufficient_credits_byok: RichAPI replied 402 to the workspace's own key")
			}
			return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(responseBody))
		}

		break
	}

	return responseBody, nil
}

// buildHTTPRequest builds an HTTP request with template substitution, auth injection, and pagination
func (e *Engine) buildHTTPRequest(ctx context.Context, req *utils.ExecutionRequest, actionConfig, authConfig, authCredentials map[string]interface{}, actionPackage *entities.ActionPackage, actionRegistry *entities.ActionRegistry, offset int, cursor string, limit int) (*http.Request, error) {
	// Build substitution options: direct mode + transform map + optional validation
	transformMap := utils.BuildTransformMapFromSchema("", e.logger, ctx)
	variableTypes := utils.BuildVariableTypesFromSchema("", e.logger, ctx)

	if actionRegistry != nil && actionRegistry.InputParameterSchema != "" {
		transformMap = utils.BuildTransformMapFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)
		variableTypes = utils.BuildVariableTypesFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)
	}
	subOpts := utils.SubstitutionOptions{
		InputMappingMode: utils.InputMappingModeDirect,
		TransformMap:     transformMap,
		VariableTypes:    variableTypes,
	}
	var validationSchema *utils.ValidationSchema
	if actionRegistry != nil && actionRegistry.InputParameterSchema != "" {
		schema, warnings, err := utils.ParseInputParameterSchema(actionRegistry.InputParameterSchema)
		if err != nil {
			e.logger.WithError(ctx, err).Warn("Failed to parse input parameter schema")
		} else {
			validationSchema = schema
			for _, w := range warnings {
				e.logger.WithFields(ctx, map[string]interface{}{"warning": w}).Warn("Input parameter schema warning")
			}
			schemaRef := schema
			subOpts.Validator = func(varName, value string, found bool) []string {
				return utils.ValidateParam(schemaRef, varName, value, found)
			}
			subOpts.OptionalFields = schema.OptionalFields()
		}
	}

	// Inject credential-supplied fields (e.g. GHL locationId) into InputMapping.
	// Datasource uses InputMappingModeDirect so values are read from InputMapping directly.
	// Clones Node/ColumnConfig/InputMapping to avoid concurrent map write panics.
	injectCredentialFields(req, authCredentials)

	// Get URL and method from action config
	// Zoho: the data-center host comes from the connection, before any InputMapping value is read.
	urlStr, err := utils.ResolveDataCenterURL(utils.GetString(actionConfig, "url"), authCredentials)
	if err != nil {
		return nil, err
	}
	method := utils.GetString(actionConfig, "method")
	if method == "" {
		method = "GET"
	}

	var allValidationErrors []string
	var dependsValidationErrors []string

	// pagVars holds executor-controlled values pre-substituted into all request sections
	// (URL, query params, body) before user InputMapping so they cannot be overridden.
	pagVars := paginationVars{Limit: limit, Offset: offset, Cursor: cursor}
	if req != nil && req.PaginationConfig != nil {
		pagVars.ZeroBasedIndex = req.PaginationConfig.ZeroBasedIndex
	}
	if validationSchema != nil {
		page := calculatePage(pagVars.Offset, pagVars.Limit, pagVars.ZeroBasedIndex)
		paginationValidationErrors := utils.ValidateResolvedParams(validationSchema, map[string]utils.ResolvedInputValue{
			"limit":  {Value: strconv.Itoa(pagVars.Limit), Found: true},
			"offset": {Value: strconv.Itoa(pagVars.Offset), Found: true},
			"page":   {Value: strconv.Itoa(page), Found: true},
		})
		allValidationErrors = append(allValidationErrors, paginationValidationErrors...)
	}

	// Substitute template variables in URL
	// Pre-substitute pagination vars first so {{limit}}/{{offset}}/{{page}}/{{after}}
	// in the URL path are executor-controlled and cannot be overridden by user InputMapping.
	// For {{after}} with no cursor we replace with "" — a URL cannot be omitted the way a
	// query param can, so an empty string is the safest fallback on the first page.
	urlStr, afterSkipped := substitutePaginationVarsInString(urlStr, pagVars)
	if afterSkipped {
		urlStr = strings.ReplaceAll(urlStr, "{{after}}", "")
		urlStr = strings.ReplaceAll(urlStr, "{{cursor}}", "")
	}
	urlStr, urlRes := utils.SubstituteString(urlStr, req, subOpts)
	allValidationErrors = append(allValidationErrors, urlRes.ValidationErrors...)

	// Build query parameters
	queryParams := make(map[string]string)
	if queryMap, ok := actionConfig["query"].(map[string]interface{}); ok {
		for k, v := range queryMap {
			if vStr, ok := v.(string); ok {
				// Pre-substitute pagination vars before SubstituteString so user
				// InputMapping cannot override executor-controlled values.
				vStr, skipParam := substitutePaginationVarsInString(vStr, pagVars)
				if skipParam {
					// {{after}} with no cursor: omit param — most cursor APIs reject after=""
					continue
				}

				substituted, res := utils.SubstituteString(vStr, req, subOpts)
				allReplaced := res.AllReplaced
				allValidationErrors = append(allValidationErrors, res.ValidationErrors...)

				if substituted != "" && allReplaced && !strings.Contains(substituted, "{{") {
					queryParams[k] = substituted
				}
			}
		}
	}

	// Apply pagination strategy to add pagination parameters (if specified)
	paginationStrategy, paginationErr := e.determinePaginationStrategy(ctx, actionConfig, req.PaginationConfig)
	if paginationErr != nil {
		return nil, fmt.Errorf("failed to determine pagination strategy: %w", paginationErr)
	}
	if paginationStrategy != nil {
		paginationStrategy.ApplyPagination(queryParams, offset, limit)
	} else {
		e.logger.Debug(ctx, "No pagination strategy - pagination params must be defined via templates in action config")
	}

	// Build headers
	headers := make(map[string]string)
	if headerMap, ok := actionConfig["headers"].(map[string]interface{}); ok {
		for k, v := range headerMap {
			if vStr, ok := v.(string); ok {
				substituted, res := utils.SubstituteString(vStr, req, subOpts)
				allValidationErrors = append(allValidationErrors, res.ValidationErrors...)
				if res.AllReplaced && !strings.Contains(substituted, "{{") {
					headers[k] = substituted
				}
			}
		}
	}

	// Build body
	var bodyBytes []byte
	if actionConfig["body"] != nil {
		var substitutedBody interface{}
		emptyBody := []byte("{}")
		switch body := actionConfig["body"].(type) {
		case map[string]interface{}:
			// Pre-substitute pagination vars before user substitution so user
			// InputMapping cannot override executor-controlled values.
			body = substitutePaginationVarsInMap(body, pagVars)
			var bodyRes utils.SubstitutionResult
			substitutedBody, bodyRes = substituteDatasourceMap(body, req, subOpts, validationSchema)
			allValidationErrors = append(allValidationErrors, bodyRes.ValidationErrors...)
		case []interface{}:
			emptyBody = []byte("[]")
			// Pre-substitute pagination vars before user substitution so user
			// InputMapping cannot override executor-controlled values.
			body = substitutePaginationVarsInArray(body, pagVars)
			var bodyRes utils.SubstitutionResult
			substitutedBody, bodyRes = substituteDatasourceArray(body, req, subOpts, validationSchema)
			allValidationErrors = append(allValidationErrors, bodyRes.ValidationErrors...)
		default:
			substitutedBody = body
		}

		substitutedBody = utils.PruneRequestBody(substitutedBody, validationSchema.HasSplitOnComma())
		if substitutedBody != nil {
			var err error
			bodyBytes, err = json.Marshal(substitutedBody)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal body: %w", err)
			}
		} else {
			bodyBytes = emptyBody
		}
	}

	// Post-pass validation for depends-based conditional required inputs
	if validationSchema != nil {
		resolved := utils.ResolveInputsForSchema(validationSchema, req, subOpts)
		dependsValidationErrors = append(dependsValidationErrors, utils.ValidateDependsRequirements(validationSchema, resolved)...)
	}

	// For depends-rule failures, return condition_not_met instead of validation_failed
	if len(dependsValidationErrors) > 0 {
		return nil, &utils.ValidationError{
			Message: "condition_not_met",
			Errors:  dependsValidationErrors,
		}
	}

	// Return validation error if any
	if len(allValidationErrors) > 0 {
		return nil, utils.NewValidationError(allValidationErrors)
	}

	// Use HTTPHelper to build the request with pre-substituted values
	// Datasource engine uses string concatenation with URL-escaped query values
	httpReq, err := e.httpHelper.BuildHTTPRequest(ctx, utils.BuildHTTPRequestOptions{
		URL:               urlStr,
		Method:            method,
		QueryParams:       queryParams,
		Headers:           headers,
		BodyBytes:         bodyBytes,
		AuthConfig:        authConfig,
		AuthCredentials:   authCredentials,
		UseURLParse:       false,
		QueryEscapeValues: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to build HTTP request: %w", err)
	}

	return httpReq, nil
}

// extractNextCursor extracts the next cursor value from the API response based on PaginationConfig
func (e *Engine) extractNextCursor(ctx context.Context, responseJSON interface{}, paginationConfig *entities.PaginationConfig) (string, error) {
	if paginationConfig == nil || paginationConfig.NextValuePath == "" {
		return "", nil
	}

	results, err := utils.ExtractWithPositionPreservation(responseJSON, paginationConfig.NextValuePath)
	if err != nil {
		e.logger.WithError(ctx, err).WithField("path", paginationConfig.NextValuePath).Warn("Failed to extract next cursor using path, pagination will stop")
		return "", nil
	}
	if len(results) == 1 {
		if cursor, ok := results[0].(string); ok && (cursor == "" || paginationConfig.AutoFetch) {
			return cursor, nil
		}
	}
	if len(results) > 0 && results[0] != nil {
		if cursor, ok := formatCursorValue(results); ok {
			if paginationConfig.PaginationParam == "" {
				if singleValue, ok := unwrapSingleElementJSONArray(cursor); ok {
					return singleValue, nil
				}
			}
			if arrayCursor := extractArrayCursor(responseJSON, paginationConfig, cursor); arrayCursor != "" {
				return arrayCursor, nil
			}
			return cursor, nil
		}
	}

	return "", nil
}

func extractArrayCursor(responseJSON interface{}, paginationConfig *entities.PaginationConfig, cursor string) string {
	if paginationConfig == nil || paginationConfig.PaginationParam == "" {
		return ""
	}

	var responseMap map[string]interface{}
	switch v := responseJSON.(type) {
	case map[string]interface{}:
		responseMap = v
	default:
		return ""
	}

	value, ok := responseMap[paginationConfig.PaginationParam]
	if !ok {
		return ""
	}

	arrayValue, ok := value.([]interface{})
	if !ok || len(arrayValue) == 0 {
		return ""
	}

	if cursor == "" {
		marshaled, err := json.Marshal(arrayValue)
		if err != nil {
			return ""
		}
		return string(marshaled)
	}

	firstValue, ok := formatCursorValue(arrayValue[0])
	if !ok || firstValue != cursor {
		return ""
	}

	marshaled, err := json.Marshal(arrayValue)
	if err != nil {
		return ""
	}
	return string(marshaled)
}

func formatCursorValue(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, v != ""
	case json.Number:
		return v.String(), v.String() != ""
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false
		}
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10), true
		}
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case float32:
		fv := float64(v)
		if math.IsNaN(fv) || math.IsInf(fv, 0) {
			return "", false
		}
		if fv == math.Trunc(fv) {
			return strconv.FormatInt(int64(fv), 10), true
		}
		return strconv.FormatFloat(fv, 'f', -1, 64), true
	case int:
		return strconv.FormatInt(int64(v), 10), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int32:
		return strconv.FormatInt(int64(v), 10), true
	case int16:
		return strconv.FormatInt(int64(v), 10), true
	case int8:
		return strconv.FormatInt(int64(v), 10), true
	case uint:
		return strconv.FormatUint(uint64(v), 10), true
	case uint64:
		return strconv.FormatUint(v, 10), true
	case uint32:
		return strconv.FormatUint(uint64(v), 10), true
	case uint16:
		return strconv.FormatUint(uint64(v), 10), true
	case uint8:
		return strconv.FormatUint(uint64(v), 10), true
	case []interface{}:
		marshaled, err := json.Marshal(v)
		if err != nil {
			return "", false
		}
		return string(marshaled), true
	default:
		return fmt.Sprintf("%v", v), true
	}
}

// processAPIResponse processes the API response and extracts output values
// Returns: result, nextCursor (for pagination), error
func (e *Engine) processAPIResponse(ctx context.Context, req *utils.ExecutionRequest, responseBody []byte, fromCache bool, actionRegistry *entities.ActionRegistry, offset int, actionPackage *entities.ActionPackage, rowIndex int) (*utils.ExecutionResult, string, error) {
	rawResponseStr := string(responseBody)

	// Extract credits for metadata and (conditionally) deduction.
	creditsConsumed := 0
	if !req.UsesOwnRichAPIAccount {
		creditsConsumed = e.extractCreditsFromPricing(actionRegistry.PricingConfig, fromCache)
	}

	// Send credit success message for successful API response.
	// Skip when SkipCreditDeduction is set — the pagination loop in executeDatasourceColumnOnce
	// will send a single consolidated message after all pages are fetched.
	if !req.SkipCreditDeduction {
		actionID := ""
		if req.Node.ColumnConfig != nil {
			actionID = req.Node.ColumnConfig.ActionID
		}
		cellID := req.RowId + "_" + req.Node.ID
		// Fire-and-forget: SendCreditMessage logs failures internally; credit message errors
		// must not block workflow execution, so the error is intentionally ignored here.
		_ = engines.SendCreditMessage(ctx, e.redisClient, e.logger, engines.CreditMessageParams{
			Action:             "success",
			Credits:            creditsConsumed,
			JobID:              req.JobID,
			RowID:              req.RowId,
			ColumnID:           req.Node.ID,
			ActionID:           actionID,
			OrganizationID:     req.OrganizationID,
			CellID:             cellID,
			WorkspaceID:        req.WorkspaceID,
			UserID:             req.UserID,
			TableID:            req.TableID,
			ScheduledJobID:     req.ScheduledJobID,
			CreditAccumulator:  req.CreditAccumulator,
			CreditsPerAction:   req.CreditsPerAction,
			CreditsPerActionMu: req.CreditsPerActionMu,
		})
	}

	// Parse response as JSON
	var responseJSON interface{}
	if err := json.Unmarshal(responseBody, &responseJSON); err != nil {
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"column_id": req.Node.ID,
		}).Warn("API response is not JSON, returning as string")

		return utils.NewCompletedResult(rawResponseStr, map[string]any{
			"source":           "datasource_api",
			"from_cache":       fromCache,
			"offset":           offset,
			"raw_response":     rawResponseStr,
			"credits_consumed": creditsConsumed,
		}), "", nil
	}

	var dsPkgKey, dsActionID string
	if actionPackage != nil {
		dsPkgKey = actionPackage.PackageKey
	}
	if actionRegistry != nil {
		dsActionID = actionRegistry.ActionKey
	}
	responseJSON = engines.NormalizeCRMZeroMatchEnvelope(dsPkgKey, dsActionID, responseJSON)
	if dsPkgKey == "slack-package" {
		if body, ok := responseJSON.(map[string]any); ok {
			if msg, detail, failed := data.ProviderFailureMessage("Slack", body); failed {
				e.logger.WithFields(ctx, map[string]any{"detail": detail}).Warn("Slack returned ok:false")
				return utils.NewFailedResult(errors.New(msg)), "", nil
			}
		}
	}
	// Extract next cursor only for cursor-based pagination (offset/page self-advance in the executor)
	var nextCursor string
	if req.PaginationConfig != nil && req.PaginationConfig.Type == "cursor" {
		var err error
		nextCursor, err = e.extractNextCursor(ctx, responseJSON, req.PaginationConfig)
		if err != nil {
			e.logger.WithError(ctx, err).Warn("Error extracting next cursor")
		}
	}

	if dsActionID == "slack-list-channel-members" && nextCursor == "" {
		if members, ok := utils.ExtractValueWithJSONPath(responseJSON, "$.members").([]any); ok && len(members) == 0 {
			return utils.NewNotFoundResult(nil, nil), "", nil
		}
	}

	// If the response body contains "no relevant data" (e.g. quality_warning from firecrawl-based
	// scrapers), treat it as not found. This must happen BEFORE the parent-column path sets
	// extractedValue = responseJSON, since the full object is never empty and the downstream
	// isEmptyValue check would not fire.
	if strings.Contains(strings.ToLower(rawResponseStr), "no relevant data") {
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"column_id": req.Node.ID,
		}).Warn("API response contains 'no relevant data', treating as not found")
		return utils.NewNotFoundResult(
			fmt.Errorf("API returned no relevant data"),
			map[string]any{
				"source":       "datasource_api",
				"from_cache":   fromCache,
				"offset":       offset,
				"raw_response": rawResponseStr,
			},
		), nextCursor, nil
	}

	// Parse output parameter schema from action registry
	var outputParams []map[string]interface{}
	if err := json.Unmarshal([]byte(actionRegistry.OutputParameterSchema), &outputParams); err != nil {
		e.logger.WithError(ctx, err).Error("Failed to parse output parameter schema")
		return utils.NewCompletedResult(responseJSON, map[string]any{
			"source":           "datasource_api",
			"from_cache":       fromCache,
			"offset":           offset,
			"raw_response":     rawResponseStr,
			"credits_consumed": creditsConsumed,
		}), nextCursor, nil
	}

	// Extract field using output_mapping and JSONPath
	var extractedValue interface{}
	var extractionAttempted bool
	maxResultsLen := 0

	if req.Node.ColumnConfig != nil && req.Node.ColumnConfig.OutputMapping != nil {
		outputMappingCount := len(req.Node.ColumnConfig.OutputMapping)
		hasActionID := req.Node.ColumnConfig.ActionID != ""
		isParentColumn := hasActionID && outputMappingCount > 0
		isChildColumn := req.Node.ParentColumnID != nil && *req.Node.ParentColumnID != ""

		if isParentColumn && !isChildColumn {
			// Parent datasource column with child outputs
			extractedValue = responseJSON
			extractionAttempted = true

			// Pre-extract all result arrays once (Issue #1: avoid O(Rows×Params) re-extraction)
			type paramExtraction struct {
				paramName  string
				childColID string
				results    []interface{}
				param      map[string]interface{}
				perRecord  bool
			}
			var extractions []paramExtraction

			for outputKey, rawChildRef := range req.Node.ColumnConfig.OutputMapping {
				// Resolve cross-table ref if present
				childColumnID := rawChildRef
				if ref, ok := utils.ParseCrossTableRef(rawChildRef); ok {
					// No cell may be written for a column outside the run table's workspace.
					if err := e.dataManager.CheckCrossTableTarget(ctx, req.TableID, ref.TableInstanceID, ref.ColumnID); err != nil {
						return utils.NewFailedResult(fmt.Errorf("output %q: %w", outputKey, err)), "", nil
					}
					childColumnID = ref.ColumnID
				}
				for _, param := range outputParams {
					paramName := utils.GetString(param, "name")
					if paramName == outputKey {
						jsonPath := utils.GetString(param, "outputPath")
						if jsonPath != "" {
							results, perRecord, err := utils.ExtractOutputParamValues(responseJSON, jsonPath, param, outputParams)
							if err != nil {
								e.logger.WithError(ctx, err).WithFields(map[string]any{
									"json_path":       jsonPath,
									"output_key":      outputKey,
									"child_column_id": childColumnID,
								}).Warn("Failed to parse JSONPath for child column, skipping")
								break
							}
							countForMax := len(results)
							if !perRecord && countForMax > 0 {
								countForMax = 1
							}
							if countForMax > maxResultsLen {
								maxResultsLen = countForMax
							}
							extractions = append(extractions, paramExtraction{
								paramName:  paramName,
								childColID: childColumnID,
								results:    results,
								param:      param,
								perRecord:  perRecord,
							})
						}
						break
					}
				}
			}

			// Build child cells for the current row using pre-extracted arrays
			childCells := make([]entities.CellData, 0, len(extractions))
			for _, ext := range extractions {
				var childValue interface{}
				if !ext.perRecord {
					// For array type, store all results as an array value (rendered as comma-separated in the UI)
					childValue = ext.results
					e.logger.WithFields(ctx, map[string]any{
						"output_key":      ext.paramName,
						"child_column_id": ext.childColID,
						"results_count":   len(ext.results),
					}).Debug("Array-type param: storing all results as single cell value (comma-separated)")
				} else if rowIndex < len(ext.results) {
					childValue = ext.results[rowIndex]
					e.logger.WithFields(ctx, map[string]any{
						"output_key":      ext.paramName,
						"child_column_id": ext.childColID,
						"row_index":       rowIndex,
						"results_count":   len(ext.results),
					}).Debug("Extracted child column value using JSONPath with rowIndex (position-preserved)")
				} else if len(ext.results) > 0 {
					e.logger.WithFields(ctx, map[string]any{
						"output_key":    ext.paramName,
						"row_index":     rowIndex,
						"results_count": len(ext.results),
						"total_rows":    req.TotalRows,
					}).Warn("RowIndex exceeds results array length for child column - skipping value")
				}

				childValue = applyParamTransforms(ext.param, childValue)

				childCell := entities.CellData{
					RowID:                 req.RowId,
					ColumnID:              ext.childColID,
					JobID:                 req.JobID,
					ProcessingStatus:      entities.CellStatusCompleted,
					WaterfallExecutionLog: "[]",
				}

				if err := data.SetValueInCell(&childCell, childValue); err != nil {
					e.logger.WithError(ctx, err).WithFields(map[string]any{
						"child_column_id": ext.childColID,
						"output_key":      ext.paramName,
					}).Warn("Failed to set value in child cell, skipping")
					continue
				}

				childCells = append(childCells, childCell)
			}

			if len(childCells) > 0 {
				if err := e.dataManager.BulkUpsertCells(ctx, childCells); err != nil {
					e.logger.WithError(ctx, err).WithFields(map[string]any{
						"parent_column_id": req.Node.ID,
						"child_count":      len(childCells),
					}).Error("Failed to bulk upsert child column values")
				} else {
					e.logger.WithFields(ctx, map[string]any{
						"parent_column_id": req.Node.ID,
						"child_count":      len(childCells),
					}).Info("Successfully bulk saved child column values")

					if req.LRUCacheManager != nil {
						for i := range childCells {
							req.LRUCacheManager.SetColumnCache(req.RowId, childCells[i].ColumnID, &entities.ColumnCacheEntry{
								CellData: &childCells[i],
							})
						}
						e.logger.WithFields(ctx, map[string]any{
							"parent_column_id": req.Node.ID,
							"child_count":      len(childCells),
						}).Debug("Updated LRU cache with child column values")
					}
				}
			}

			// Detect row expansion opportunity using pre-extracted arrays.
			// Whole-response lists already belong to a single cell.
			if req.IsColumnLevel && maxResultsLen > req.TotalRows {
				expandedResults := make([]map[string]interface{}, 0, maxResultsLen-req.TotalRows)

				for extraIdx := req.TotalRows; extraIdx < maxResultsLen; extraIdx++ {
					rowValues := make(map[string]interface{})
					for _, ext := range extractions {
						if !ext.perRecord {
							continue
						}
						if extraIdx < len(ext.results) {
							childValue := applyParamTransforms(ext.param, ext.results[extraIdx])
							rowValues[ext.childColID] = childValue
						}
					}
					if len(rowValues) > 0 {
						expandedResults = append(expandedResults, rowValues)
					}
				}

				if len(expandedResults) > 0 {
					e.logger.WithFields(ctx, map[string]any{
						"column_id":       req.Node.ID,
						"total_rows":      req.TotalRows,
						"max_results_len": maxResultsLen,
						"expanded_count":  len(expandedResults),
					}).Info("Row expansion detected - API returned more results than existing rows")

					if req.LRUCacheManager != nil {
						expansionCacheKey := fmt.Sprintf("expansion_%s_%s", req.Node.ID, req.JobID)
						req.LRUCacheManager.SetJobAPICache(req.JobID, expansionCacheKey, &entities.APIResponseCacheEntry{
							Response: map[string]interface{}{
								"expanded_results":  expandedResults,
								"expanded_count":    len(expandedResults),
								"total_results":     maxResultsLen,
								"parent_column_id":  req.Node.ID,
								"table_instance_id": req.TableID,
							},
							CacheKey: expansionCacheKey,
						})
					}
				}
			}
		} else {
			// Regular extraction path (or child column fallback)
			for outputKey := range req.Node.ColumnConfig.OutputMapping {
				extractionAttempted = true
				for _, param := range outputParams {
					paramName := utils.GetString(param, "name")
					if paramName == outputKey {
						jsonPath := utils.GetString(param, "outputPath")
						if jsonPath != "" {
							// Use position-preserving extraction to handle missing fields
							results, err := utils.ExtractWithPositionPreservation(responseJSON, jsonPath)
							if err != nil {
								e.logger.WithError(ctx, err).WithFields(map[string]any{
									"json_path": jsonPath,
								}).Error("Failed to parse JSONPath")
								continue
							}

							if rowIndex < len(results) {
								extractedValue = results[rowIndex]
								e.logger.WithFields(ctx, map[string]any{
									"output_key":      outputKey,
									"json_path":       jsonPath,
									"extracted_value": extractedValue,
									"row_index":       rowIndex,
									"results_count":   len(results),
								}).Debug("Extracted value using JSONPath with rowIndex (position-preserved)")
								break
							}

							if len(results) > 0 {
								e.logger.WithFields(ctx, map[string]any{
									"output_key":    outputKey,
									"json_path":     jsonPath,
									"row_index":     rowIndex,
									"results_count": len(results),
									"total_rows":    req.TotalRows,
								}).Warn("RowIndex exceeds results array length - API returned fewer records than requested")
							}
						}
					}
				}
				break
			}
		}
	}

	// If extraction was attempted but value is null/empty/invalid, return not_found
	if extractionAttempted && (extractedValue == nil || extractedValue == "" || isEmptyValue(extractedValue)) {
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"column_id": req.Node.ID,
		}).Warn("Extracted value is null, empty, or invalid")

		return utils.NewNotFoundResult(
			fmt.Errorf("extracted value not found or invalid in API response"),
			map[string]any{
				"source":           "datasource_api",
				"from_cache":       fromCache,
				"offset":           offset,
				"raw_response":     rawResponseStr,
				"credits_consumed": creditsConsumed,
			},
		), nextCursor, nil
	}

	// If no extraction was attempted (no output_mapping), return full response
	if extractedValue == nil {
		extractedValue = responseJSON
	}

	e.logger.WithFields(ctx, map[string]any{
		"row_id":           req.RowId,
		"column_id":        req.Node.ID,
		"from_cache":       fromCache,
		"offset":           offset,
		"response_len":     len(responseBody),
		"credits_consumed": creditsConsumed,
	}).Debug("Processed datasource API response with credits")

	return utils.NewCompletedResult(extractedValue, map[string]any{
		"source":           "datasource_api",
		"from_cache":       fromCache,
		"offset":           offset,
		"raw_response":     rawResponseStr,
		"credits_consumed": creditsConsumed,
		"api_result_count": maxResultsLen,
	}), nextCursor, nil
}

// extractCreditsFromPricing extracts credits.basic from PricingConfig JSON
func (e *Engine) extractCreditsFromPricing(pricingConfigJSON string, fromCache bool) int {
	if fromCache {
		return 0
	}

	return engines.ParsePricingCredits(pricingConfigJSON).Basic
}

// Helper functions

// isEmptyValue checks if a value is considered empty/invalid
// Returns true for:
// - Empty strings
// - Empty objects {}
// - Empty arrays []
// - Null values
func isEmptyValue(value interface{}) bool {
	if value == nil {
		return true
	}

	switch v := value.(type) {
	case string:
		return v == ""
	case map[string]interface{}:
		return len(v) == 0
	case []interface{}:
		return len(v) == 0
	default:
		return false
	}
}

// GetType returns the engine type
func (e *Engine) GetType() string {
	return "datasource"
}

// Validate validates the node configuration
func (e *Engine) Validate(node *entities.Node) error {
	if node.ColumnConfig == nil {
		return fmt.Errorf("datasource column must have column_config")
	}

	if node.ColumnConfig.ActionID == "" {
		return fmt.Errorf("datasource column must have action_id")
	}

	return nil
}

// applyParamTransforms applies transform rules from an output parameter schema to a value.

// Shared by both the normal child-cell extraction path and the row expansion path.
func applyParamTransforms(param map[string]interface{}, value interface{}) interface{} {
	if param == nil {
		return value
	}
	transforms, ok := param["transform"].([]interface{})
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

// calculatePage calculates the page number based on offset and limit for page-based pagination
func calculatePage(offset, limit int, zeroBased bool) int {
	if limit <= 0 {
		if zeroBased {
			return 0
		}
		return 1
	}
	page := offset / limit
	if !zeroBased {
		page++
		if page < 1 {
			return 1
		}
		return page
	}
	if page < 0 {
		return 0
	}
	return page
}

// injectCredentialFields injects credential-derived values into req's InputMapping so that
// {{placeholder}} variables in action body/URL resolve automatically without user input.
//
// The datasource engine uses InputMappingModeDirect: resolveValue() reads
// InputMapping[key] as the literal value, so this is the correct injection point.
//
// To avoid concurrent map-write panics (req.Node is a shared pointer across row
// goroutines), this function creates private copies of Node, ColumnConfig, and
// InputMapping before writing and reassigns req.Node to the local copy.
//
// Currently injected: "location_id" → InputMapping["locationId"]
func injectCredentialFields(req *utils.ExecutionRequest, authCredentials map[string]interface{}) {
	if authCredentials == nil || req == nil || req.Node == nil || req.Node.ColumnConfig == nil {
		return
	}
	locID, ok := authCredentials["location_id"].(string)
	if !ok || locID == "" {
		return
	}

	// Clone to avoid mutating the shared Node/ColumnConfig pointer.
	nodeCopy := *req.Node
	columnConfigCopy := *req.Node.ColumnConfig
	inputMappingCopy := make(entities.FlexibleStringMap, len(columnConfigCopy.InputMapping)+1)
	for k, v := range columnConfigCopy.InputMapping {
		inputMappingCopy[k] = v
	}
	inputMappingCopy["locationId"] = locID
	columnConfigCopy.InputMapping = inputMappingCopy
	nodeCopy.ColumnConfig = &columnConfigCopy
	req.Node = &nodeCopy
}

// singlePlaceholderName returns the variable name when s is exactly one {{name}}
// placeholder, else "". Comma splitting applies only to inputs that set
// splitOnComma in the action input schema.
func singlePlaceholderName(s string) string {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "{{") || !strings.HasSuffix(trimmed, "}}") {
		return ""
	}
	inner := trimmed[2 : len(trimmed)-2]
	if strings.Contains(inner, "{{") || strings.Contains(inner, "}}") {
		return ""
	}
	return strings.TrimSpace(inner)
}

func splitCommaValues(s string) []interface{} {
	parts := strings.Split(s, ",")
	out := make([]interface{}, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func substituteDatasourceMap(m map[string]interface{}, req *utils.ExecutionRequest, opts utils.SubstitutionOptions, schema *utils.ValidationSchema) (map[string]interface{}, utils.SubstitutionResult) {
	result := utils.SubstitutionResult{AllReplaced: true}
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		switch val := v.(type) {
		case map[string]interface{}:
			nested, res := substituteDatasourceMap(val, req, opts, schema)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil || len(nested) > 0 {
				out[k] = nested
			}
		case []interface{}:
			nested, res := substituteDatasourceArray(val, req, opts, schema)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			// Always retain "content" slices so utils.PruneRequestBody can prune the
			// entire filter wrapper object (e.g. {"mode":"SMART","content":[]}).
			if k == "content" || opts.OptionalFields != nil || len(nested) > 0 {
				out[k] = nested
			}
		default:
			leaf, res := utils.SubstituteMap(map[string]interface{}{k: v}, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if substituted, exists := leaf[k]; exists {
				out[k] = substituted
			}
		}
	}
	return out, result
}

func substituteDatasourceArray(arr []interface{}, req *utils.ExecutionRequest, opts utils.SubstitutionOptions, schema *utils.ValidationSchema) ([]interface{}, utils.SubstitutionResult) {
	result := utils.SubstitutionResult{AllReplaced: true}
	out := make([]interface{}, 0, len(arr))
	for _, v := range arr {
		switch val := v.(type) {
		case map[string]interface{}:
			nested, res := substituteDatasourceMap(val, req, opts, schema)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil || len(nested) > 0 {
				out = append(out, nested)
			}
		case []interface{}:
			nested, res := substituteDatasourceArray(val, req, opts, schema)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil || len(nested) > 0 {
				out = append(out, nested)
			}
		case string:
			leaf, res := utils.SubstituteArray([]interface{}{val}, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			singlePlaceholder := schema.SplitOnComma(singlePlaceholderName(val))
			for _, item := range leaf {
				if singlePlaceholder {
					if strItem, ok := item.(string); ok {
						out = append(out, splitCommaValues(strItem)...)
						continue
					}
				}
				out = append(out, item)
			}
		default:
			leaf, res := utils.SubstituteArray([]interface{}{v}, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			out = append(out, leaf...)
		}
	}
	return out, result
}
