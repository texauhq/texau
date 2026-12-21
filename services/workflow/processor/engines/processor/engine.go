package processor

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ohler55/ojg/jp"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
	"github.com/texauhq/texau-v3-workflows/pkg/semantic_formatter/formatters"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor/ai"
	"github.com/texauhq/texau-v3-workflows/services/workflow/provider_cache"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils/ssrf"
)

// Engine handles processor-type columns
type Engine struct {
	dataManager            data.Manager
	cacheManager           redis.CacheManager
	redisClient            clients.RedisClient
	secretsManagerClient   secretsmanager.Client
	logger                 *clients.Logger
	httpClient             *http.Client
	httpEndpointClient     *http.Client
	aiHTTPClient           *http.Client
	internalHTTPClient     *http.Client
	credentialsHelper      *engines.CredentialsHelper
	authHelper             *utils.AuthHelper
	httpHelper             *utils.HTTPHelper
	pollingHelper          *engines.PollingHelper
	webhookHelper          *engines.WebhookHelper
	config                 *entities.Config
	mockDataGenerator      MockDataGenerator
	growthbookClient       growthbook.Client
	rateLimiter            ratelimit.ProviderRateLimiter
	dripScheduler          ratelimit.DripScheduler
	enrichmentCacheManager *provider_cache.EnrichmentCacheManager
	composioExecutor       *ComposioExecutor
	s3Uploader             S3Uploader
}

// SetDripScheduler configures the non-blocking workflow:drip_resume scheduler for rate-limited runs.
func (e *Engine) SetDripScheduler(s ratelimit.DripScheduler) {
	e.dripScheduler = s
}

// SetS3Uploader configures S3 offloading for >64KB AI research payloads.
func (e *Engine) SetS3Uploader(u S3Uploader) {
	e.s3Uploader = u
}

func (e *Engine) dripSchedulerForRequest(req *utils.ExecutionRequest) ratelimit.DripScheduler {
	if req.DisableDripRetry {
		return nil
	}
	return e.dripScheduler
}

// NewEngine creates a new processor engine
func NewEngine(dataManager data.Manager, cacheManager redis.CacheManager, redisClient clients.RedisClient, secretsManagerClient secretsmanager.Client, logger *clients.Logger, config *entities.Config, gbClient growthbook.Client, rateLimiter ratelimit.ProviderRateLimiter, enrichmentCacheManager *provider_cache.EnrichmentCacheManager, composioExecutor *ComposioExecutor) *Engine {
	httpClient := engines.NewCatalogHTTPClient(0, config)
	authHTTPClient := engines.NewCatalogHTTPClient(60*time.Second, config)
	internalBackendClient := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// Create dedicated HTTP client for user-authored HTTP endpoints (never mock-rewritten)
	httpEndpointClient := ssrf.NewClient(0)

	var aiHTTPClient *http.Client
	if config != nil && strings.TrimSpace(config.QAMockProviderURL) != "" {
		aiHTTPClient = engines.NewCatalogHTTPClient(5*time.Minute, config)
	}

	authHelper := utils.NewAuthHelper(logger, authHTTPClient)
	credentialsHelper := engines.NewCredentialsHelper(dataManager, secretsManagerClient, logger, config)
	authHelper.SetCredentialsUpdater(credentialsHelper)

	httpHelper := utils.NewHTTPHelper(logger, authHelper)
	if config != nil {
		httpHelper.ConfigureInternalBackend(config.GRPCSharedSecret, config.BackendGRPCAddress)
		httpHelper.ConfigureInternalBackendOrigin(config.WebhookBaseURL)
	}

	return &Engine{
		dataManager:            dataManager,
		cacheManager:           cacheManager,
		redisClient:            redisClient,
		secretsManagerClient:   secretsManagerClient,
		logger:                 logger,
		credentialsHelper:      credentialsHelper,
		authHelper:             authHelper,
		httpHelper:             httpHelper,
		pollingHelper:          engines.NewPollingHelper(logger, authHTTPClient, authHelper),
		webhookHelper:          engines.NewWebhookHelper(redisClient, logger),
		config:                 config,
		mockDataGenerator:      NewMockDataGenerator(),
		httpClient:             httpClient,
		httpEndpointClient:     httpEndpointClient,
		aiHTTPClient:           aiHTTPClient,
		internalHTTPClient:     internalBackendClient,
		growthbookClient:       gbClient,
		rateLimiter:            rateLimiter,
		enrichmentCacheManager: enrichmentCacheManager,
		composioExecutor:       composioExecutor,
	}
}

// ComposioExecutor returns the configured ComposioExecutor (nil when Composio is disabled).
func (e *Engine) ComposioExecutor() *ComposioExecutor {
	if e == nil {
		return nil
	}
	return e.composioExecutor
}

// CredentialsHelper returns the engine's CredentialsHelper (nil when e is nil).
func (e *Engine) CredentialsHelper() *engines.CredentialsHelper {
	if e == nil {
		return nil
	}
	return e.credentialsHelper
}

// clientForActionRequest returns internalHTTPClient strictly for authenticated internal
// CustomFunctionsPackage calls to the backend service, and the SSRF-guarded client for all else.
func (e *Engine) clientForActionRequest(httpReq *http.Request) *http.Client {
	if e != nil && e.internalHTTPClient != nil && e.config != nil && e.config.GRPCSharedSecret != "" &&
		httpReq != nil && httpReq.URL != nil && strings.HasPrefix(httpReq.URL.Path, "/api/v1/custom-functions/") {
		secret := httpReq.Header.Get(utils.InternalSecretHeader)
		if secret != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(e.config.GRPCSharedSecret)) == 1 {
			return e.internalHTTPClient
		}
	}
	return e.httpClient
}

// endpointHTTPClient returns the raw SSRF-guarded client for user-authored
// http_endpoint columns (never mock-rewritten), falling back to e.httpClient
// only for struct-literal unit tests that inject a mock client directly.
func (e *Engine) endpointHTTPClient() *http.Client {
	if e != nil && e.httpEndpointClient != nil {
		return e.httpEndpointClient
	}
	if e != nil && e.httpClient != nil {
		return e.httpClient
	}
	return ssrf.NewClient(0)
}

func isProcessorMultiOutputRegistryAction(actionRegistry *entities.ActionRegistry) bool {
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

// isIPAllowed checks if an IP address is allowed (not in blocked ranges)
func isIPAllowed(ip net.IP) bool {
	return ssrf.IsIPAllowed(ip)
}

// Execute runs the processor logic
func (e *Engine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"column_id": req.Node.ID,
		"row_id":    req.RowId,
	}).Info("Executing processor column")

	// Step 1: Determine column type
	actionID := ""
	functionID := ""
	waterfallTemplateID := ""
	promptID := ""
	var httpEndpoint *entities.HTTPEndpointConfig
	if req.Node.ColumnConfig != nil {
		actionID = req.Node.ColumnConfig.ActionID
		functionID = req.Node.ColumnConfig.FunctionID
		waterfallTemplateID = req.Node.ColumnConfig.WaterfallTemplateID
		promptID = req.Node.ColumnConfig.PromptID
		httpEndpoint = req.Node.ColumnConfig.HTTPEndpoint
	}

	isWorkspaceFunction := functionID != ""
	isWaterfallParent := waterfallTemplateID != "" && actionID == ""
	isWaterfallProvider := waterfallTemplateID != "" && actionID != ""
	isRegularProcessor := actionID != "" && waterfallTemplateID == ""
	isAIColumn := promptID != ""
	isHTTPEndpoint := httpEndpoint != nil

	e.logger.WithFields(ctx, map[string]any{
		"action_id":             actionID,
		"function_id":           functionID,
		"waterfall_template_id": waterfallTemplateID,
		"prompt_id":             promptID,
		"http_endpoint_url":     "", // Don't log full URL with data
		"is_workspace_function": isWorkspaceFunction,
		"is_parent":             isWaterfallParent,
		"is_provider":           isWaterfallProvider,
		"is_regular":            isRegularProcessor,
		"is_ai_column":          isAIColumn,
		"is_http_endpoint":      isHTTPEndpoint,
	}).Debug("Detected column type")

	// Step 1b: Handle WorkspaceFunction subworkflow column
	if isWorkspaceFunction {
		return e.executeWorkspaceFunction(ctx, req, functionID)
	}

	// Step 2: Handle HTTP endpoint column
	if isHTTPEndpoint {
		return e.executeHTTPEndpoint(ctx, req, httpEndpoint)
	}

	// Step 3: Handle AI column (uses prompt-based execution)
	if isAIColumn {
		return e.executeAIColumn(ctx, req, promptID)
	}

	// Step 4: Handle waterfall parent column (formula execution)
	if isWaterfallParent {
		return e.executeWaterfallParent(ctx, req, waterfallTemplateID)
	}

	// Step 5: Handle regular processor or waterfall provider (both need API call)
	if isRegularProcessor || isWaterfallProvider {
		return e.executeAPICall(ctx, req, actionID)
	}

	return utils.NewFailedResult(fmt.Errorf("invalid column configuration: no action_id, waterfall_template_id, prompt_id, or http_endpoint")), nil
}

// executeWaterfallParent executes the waterfall parent column formula
func (e *Engine) executeWaterfallParent(ctx context.Context, req *utils.ExecutionRequest, waterfallTemplateID string) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"waterfall_template_id": waterfallTemplateID,
	}).Info("Executing waterfall parent column")

	// Get waterfall template
	waterfallTemplate, err := e.cacheManager.GetWaterfallTemplate(ctx, waterfallTemplateID)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to get waterfall template")
		return utils.NewFailedResult(fmt.Errorf("failed to get waterfall template: %w", err)), nil
	}

	// Get all provider columns from output_mapping
	// The output_mapping keys are the provider column IDs
	if req.Node.ColumnConfig == nil || req.Node.ColumnConfig.OutputMapping == nil {
		return utils.NewFailedResult(fmt.Errorf("waterfall parent has no output_mapping")), nil
	}

	// Execute OR formula: return first non-empty value from providers
	var finalValue any
	var successfulProviderID string

	for providerName, rawProviderRef := range req.Node.ColumnConfig.OutputMapping {
		providerColumnID := rawProviderRef
		if ref, ok := utils.ParseCrossTableRef(rawProviderRef); ok {
			providerColumnID = ref.ColumnID
		}
		if cellData, exists := req.CellData[providerColumnID]; exists && cellData != nil {
			if cellData.ProcessingStatus == entities.CellStatusCompleted && cellData.Value != nil && cellData.Value != "" {
				finalValue = cellData.Value
				successfulProviderID = providerColumnID
				e.logger.WithFields(ctx, map[string]any{
					"provider_name":      providerName,
					"provider_column_id": providerColumnID,
					"value":              finalValue,
				}).Info("Waterfall parent: Found successful provider value")
				break
			}
		}
	}

	// If no provider returned a value, mark as failed
	if finalValue == nil || finalValue == "" {
		e.logger.Info(ctx, "Waterfall parent: No provider returned a value")
		return utils.NewFailedResult(fmt.Errorf("no provider returned a value")), nil
	}

	// Log successful waterfall execution
	// TODO: Update WaterfallSuccessfulProviderID in CellData once DB write is added
	e.logger.WithFields(ctx, map[string]any{
		"successful_provider_id": successfulProviderID,
		"final_value":            finalValue,
	}).Info("Waterfall parent: Successfully resolved value")

	return utils.NewCompletedResult(
		finalValue,
		map[string]any{
			"source":                 "waterfall_parent",
			"template_key":           waterfallTemplate.TemplateKey,
			"successful_provider_id": successfulProviderID,
		},
	), nil
}

// executeHTTPEndpoint executes an HTTP endpoint request
func (e *Engine) executeHTTPEndpoint(ctx context.Context, req *utils.ExecutionRequest, httpConfig *entities.HTTPEndpointConfig) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"column_id": req.Node.ID,
		"row_id":    req.RowId,
	}).Info("Executing HTTP endpoint column")

	// Step 1: Validate config
	if httpConfig == nil {
		return utils.NewFailedResult(fmt.Errorf("HTTP endpoint config is nil")), nil
	}
	if httpConfig.URL == "" {
		return utils.NewFailedResult(fmt.Errorf("HTTP endpoint URL is required")), nil
	}
	if httpConfig.Method == "" {
		return utils.NewFailedResult(fmt.Errorf("HTTP endpoint method is required")), nil
	}

	creditCost := engines.MilicreditsPerCredit // Default 1 credit for HTTP endpoint execution, in milicredits.

	// Step 1.5: Strictly decrypt all non-empty header values into a fresh map BEFORE {{uuid}} substitution.
	// Plaintext (unprefixed) non-empty headers are rejected with no plaintext read exception path.
	var decryptedHeaders map[string]string
	if len(httpConfig.Headers) > 0 {
		decryptedHeaders = make(map[string]string, len(httpConfig.Headers))
		encKey := e.config.EncryptionKey
		prevKey := e.config.EncryptionKeyPrevious
		if prevKey == "" {
			prevKey = os.Getenv(utils.EnvEncryptionKeyPrevious)
		}
		for k, v := range httpConfig.Headers {
			if v == "" {
				decryptedHeaders[k] = ""
				continue
			}
			decrypted, err := utils.DecryptStrictWithKeys(v, encKey, prevKey)
			if err != nil {
				e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
				e.logger.WithFields(ctx, map[string]any{
					"header_key": k,
					"column_id":  req.Node.ID,
					"error":      err.Error(),
				}).Error("Failed to decrypt HTTP endpoint header")
				return utils.NewFailedResult(fmt.Errorf("failed to decrypt HTTP endpoint header %q: %w", k, err)), nil
			}
			decryptedHeaders[k] = decrypted
		}
	}

	// Step 2: Resolve variables in URL, headers, and body

	// Step 2a: Resolve inline {{column_id}} placeholders already embedded in the URL string
	baseURL := resolveVariables(httpConfig.URL, req.CellData, true)

	// Step 2b: Resolve path_params values (column substitution + path-encoding)
	resolvedPathParams := resolvePathParams(httpConfig.PathParams, req.CellData)

	// Step 2c: Resolve query_params values (column substitution; URL-encoding happens in buildFinalURL)
	resolvedQueryParams := resolveQueryParams(httpConfig.QueryParams, req.CellData)

	// Step 2d: Assemble final URL (path param substitution + query string append)
	resolvedURL, err := buildFinalURL(baseURL, resolvedPathParams, resolvedQueryParams)
	if err != nil {
		e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
		return utils.NewFailedResult(fmt.Errorf("failed to build final URL: %w", err)), nil
	}

	// Step 2.1: SSRF validation — block private IPs, metadata endpoints, non-HTTP schemes
	if err := validateSSRF(resolvedURL); err != nil {
		e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
		return utils.NewFailedResult(fmt.Errorf("URL blocked by security policy: %w", err)), nil
	}

	// Step 2.2: Resolve and sanitize headers (block injection chars and forbidden headers)
	resolvedHeaders := sanitizeHeaders(resolveHeaders(decryptedHeaders, req.CellData))
	explicitContentType, hasExplicitContentType := getHeaderCI(resolvedHeaders, "Content-Type")

	var resolvedBody string
	if len(httpConfig.Body) > 0 {
		bodyStr := string(httpConfig.Body)
		// If body is stored as a JSON string (e.g. "\"hello\""), unwrap the outer quotes
		if len(bodyStr) > 0 && bodyStr[0] == '"' {
			var s string
			if err := json.Unmarshal(httpConfig.Body, &s); err == nil {
				bodyStr = s
			}
		}
		if !hasExplicitContentType || isJSONContentType(explicitContentType) {
			var err error
			resolvedBody, err = buildJSONBody(bodyStr, req.CellData)
			if err != nil {
				e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
				return utils.NewFailedResult(fmt.Errorf("failed to build request body: %w", err)), nil
			}
		} else if isFormURLEncodedContentType(explicitContentType) {
			resolvedBody = resolveFormVariables(bodyStr, req.CellData)
		} else {
			resolvedBody = resolveVariables(bodyStr, req.CellData, false)
		}
	}

	var idempotencyKey string
	if httpConfig.SendIdempotencyKey && isIdempotentWriteMethod(httpConfig.Method) {
		if _, hasManualKey := getHeaderCI(resolvedHeaders, "Idempotency-Key"); !hasManualKey {
			idempotencyKey = buildHTTPIdempotencyKey(req.JobID, req.RowId, req.Node.ID, resolvedBody)
		}
	}

	// Log domain only (not full URL) to avoid leaking sensitive data from query params or substituted values
	e.logger.WithFields(ctx, map[string]any{
		"url_domain": extractDomain(resolvedURL),
		"method":     httpConfig.Method,
	}).Debug("HTTP endpoint resolved variables")

	// Step 3: Check rate limit (per domain, per workspace)
	domain := extractDomain(resolvedURL)
	var httpRateLimitKey string
	if domain != "" {
		// Key includes the workspace so one workspace cannot spend another's domain budget.
		rateLimitCfg := ratelimit.RateLimitConfig{
			// Limit is part of the key: columns on one domain with different limits must not share a bucket (a low-limit column would be starved by a high-limit one); equal limits still share.
			ActionID:       fmt.Sprintf("http:%s:%s:%d", req.WorkspaceID, domain, httpConfig.EffectiveRateLimitPerMinute()),
			PerMinuteLimit: httpConfig.EffectiveRateLimitPerMinute(),
			PerDayLimit:    0, // No daily limit by default
		}
		httpRateLimitKey = rateLimitCfg.Key()
		if err := ratelimit.AcquireOrScheduleDrip(ctx, e.rateLimiter, e.dripScheduler, rateLimitCfg, ratelimit.DripResumePayload{
			JobID:           req.JobID,
			TableInstanceID: req.TableID,
			WorkspaceID:     req.WorkspaceID,
			OrganizationID:  req.OrganizationID,
			UserID:          req.UserID,
			RowID:           req.RowId,
			ColumnID:        req.Node.ID,
			ActionID:        rateLimitCfg.ActionID,
			Attempt:         req.DripAttempt + 1,
		}); err != nil {
			e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
			if errors.Is(err, ratelimit.ErrScheduledRetry) {
				return nil, err
			}
			e.logger.WithFields(ctx, map[string]any{
				"domain": domain,
				"error":  err.Error(),
			}).Warn("Rate limit hit")
			return utils.NewFailedResult(fmt.Errorf("rate limited for domain %s: %w", domain, err)), nil
		}
	}

	// Step 4-7: Build and execute HTTP request with bounded retry, Retry-After handling,
	// and an overall wall-clock cap so a hostile Retry-After cannot tie up a worker.
	timeout := httpConfig.Timeout
	if timeout <= 0 || timeout > 60 {
		timeout = 30
	}
	maxRetries := clampMaxRetries(httpConfig.MaxRetries)

	wallClockCap := maxHTTPEndpointWallClock
	if perAttempt := time.Duration(timeout) * time.Second; perAttempt > wallClockCap {
		wallClockCap = perAttempt
	}
	cellCtx, cellCancel := context.WithTimeout(ctx, wallClockCap)
	defer cellCancel()

	var respStatusCode int
	var respBody []byte

	for attempt := 0; attempt <= maxRetries; attempt++ {
		attemptCtx, attemptCancel := context.WithTimeout(cellCtx, time.Duration(timeout)*time.Second)

		var bodyReader io.Reader
		if resolvedBody != "" {
			bodyReader = bytes.NewBufferString(resolvedBody)
		}

		httpReq, err := http.NewRequestWithContext(attemptCtx, httpConfig.Method, resolvedURL, bodyReader)
		if err != nil {
			attemptCancel()
			e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
			return utils.NewFailedResult(fmt.Errorf("failed to create HTTP request: %w", err)), nil
		}

		// Add headers
		for k, v := range resolvedHeaders {
			httpReq.Header.Set(k, v)
		}

		// Preserve explicit Content-Type; default to application/json only when omitted and body is present
		if resolvedBody != "" {
			if httpReq.Header.Get("Content-Type") == "" {
				httpReq.Header.Set("Content-Type", "application/json")
			}
			httpReq.ContentLength = int64(len(resolvedBody))
		}

		if idempotencyKey != "" {
			httpReq.Header.Set("Idempotency-Key", idempotencyKey)
		}

		resp, err := e.endpointHTTPClient().Do(httpReq)
		if err != nil {
			timedOut := attemptCtx.Err() == context.DeadlineExceeded
			attemptCancel()

			if cellCtx.Err() == nil && attempt < maxRetries && canRetryHTTPTransportError(httpConfig.Method, httpConfig.SendIdempotencyKey) {
				delay := httpRetryDelay(attempt, "", time.Now())
				e.logger.WithFields(ctx, map[string]any{
					"domain":   domain,
					"attempt":  attempt + 1,
					"delay_ms": delay.Milliseconds(),
					"error":    err.Error(),
				}).Warn("HTTP request failed with transient error; retrying")
				if sleepErr := sleepWithContext(cellCtx, delay); sleepErr != nil {
					e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
					return utils.NewFailedResult(fmt.Errorf("HTTP request retry canceled: %w", sleepErr)), nil
				}
				continue
			}

			e.logger.WithError(ctx, err).Error("HTTP request failed")
			e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
			if timedOut {
				return utils.NewFailedResult(fmt.Errorf("HTTP request timeout after %d seconds", timeout)), nil
			}
			return utils.NewFailedResult(fmt.Errorf("HTTP request failed: %w", err)), nil
		}

		// Read response body with 5MB size limit to prevent OOM attacks
		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, MaxHTTPResponseBodySize))
		if closeErr := resp.Body.Close(); closeErr != nil {
			e.logger.Warn(ctx, "failed to close response body", "error", closeErr)
		}
		attemptCancel()

		if readErr != nil {
			if cellCtx.Err() == nil && attempt < maxRetries && canRetryHTTPTransportError(httpConfig.Method, httpConfig.SendIdempotencyKey) {
				delay := httpRetryDelay(attempt, "", time.Now())
				e.logger.WithFields(ctx, map[string]any{
					"domain":   domain,
					"attempt":  attempt + 1,
					"delay_ms": delay.Milliseconds(),
					"error":    readErr.Error(),
				}).Warn("Failed to read HTTP response body; retrying")
				if sleepErr := sleepWithContext(cellCtx, delay); sleepErr != nil {
					e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
					return utils.NewFailedResult(fmt.Errorf("HTTP request retry canceled: %w", sleepErr)), nil
				}
				continue
			}
			e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
			return utils.NewFailedResult(fmt.Errorf("failed to read response body: %w", readErr)), nil
		}

		// Check if response was truncated (body larger than limit)
		if int64(len(bodyBytes)) >= MaxHTTPResponseBodySize {
			e.logger.WithFields(ctx, map[string]any{
				"max_allowed_bytes": MaxHTTPResponseBodySize,
				"actual_size":       len(bodyBytes),
				"status_code":       resp.StatusCode,
			}).Warn("HTTP response body truncated - exceeded maximum size limit")
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			delay := httpRetryDelay(attempt, resp.Header.Get("Retry-After"), time.Now())
			if httpRateLimitKey != "" && e.rateLimiter != nil {
				e.rateLimiter.RecordExternalRateLimit(httpRateLimitKey, delay)
			}
			if attempt >= maxRetries && e.dripScheduler != nil {
				if dripErr := ratelimit.ScheduleDripRetry(ctx, e.dripScheduler, ratelimit.DripResumePayload{
					JobID:           req.JobID,
					TableInstanceID: req.TableID,
					WorkspaceID:     req.WorkspaceID,
					OrganizationID:  req.OrganizationID,
					UserID:          req.UserID,
					RowID:           req.RowId,
					ColumnID:        req.Node.ID,
					ActionID:        httpRateLimitKey,
					Attempt:         req.DripAttempt + 1,
				}, delay); errors.Is(dripErr, ratelimit.ErrScheduledRetry) {
					e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
					return nil, dripErr
				}
			}
		}

		if canRetryHTTPStatus(httpConfig.Method, httpConfig.SendIdempotencyKey, resp.StatusCode) && attempt < maxRetries && cellCtx.Err() == nil {
			delay := httpRetryDelay(attempt, resp.Header.Get("Retry-After"), time.Now())
			e.logger.WithFields(ctx, map[string]any{
				"domain":      domain,
				"status_code": resp.StatusCode,
				"attempt":     attempt + 1,
				"delay_ms":    delay.Milliseconds(),
			}).Warn("HTTP endpoint returned retryable status; retrying")
			if sleepErr := sleepWithContext(cellCtx, delay); sleepErr != nil {
				e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
				return utils.NewFailedResult(fmt.Errorf("HTTP request retry canceled: %w", sleepErr)), nil
			}
			continue
		}

		respStatusCode = resp.StatusCode
		respBody = bodyBytes
		break
	}

	// Step 8: Check HTTP status code
	if respStatusCode >= 400 {
		errMsg := fmt.Sprintf("HTTP %d: %s", respStatusCode, string(respBody[:min(len(respBody), 200)]))
		e.logger.WithFields(ctx, map[string]any{
			"status_code": respStatusCode,
			"error_msg":   redact.Error(errMsg, 500),
		}).Error("HTTP error response")
		e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
		return utils.NewFailedResult(fmt.Errorf("%s", errMsg)), nil
	}

	// Step 9: Parse response (with optional path extraction) or fall back to raw string
	var responseValue interface{}
	if strings.TrimSpace(httpConfig.ResponseExtractPath) != "" {
		extracted, found := extractJSONPath(respBody, httpConfig.ResponseExtractPath)
		if !found {
			e.sendCreditMessage(ctx, req, "fail", creditCost, req.Node.ID)
			return utils.NewFailedResult(fmt.Errorf("response_extract_path %q did not match the response", httpConfig.ResponseExtractPath)), nil
		}
		responseValue = extracted
	} else if err := json.Unmarshal(respBody, &responseValue); err != nil {
		responseValue = string(respBody)
	}

	e.logger.WithFields(ctx, map[string]any{
		"status_code": respStatusCode,
		"value_type":  fmt.Sprintf("%T", responseValue),
	}).Info("HTTP endpoint execution completed successfully")

	// Step 10: Send success credit message
	e.sendCreditMessage(ctx, req, "success", creditCost, req.Node.ID)

	// Step 11: Return result
	return utils.NewCompletedResult(
		responseValue,
		map[string]any{
			"source":           "http_endpoint",
			"status_code":      respStatusCode,
			"response_size":    len(respBody),
			"domain":           domain,
			"credits_consumed": creditCost,
		},
	), nil
}

// executeAPICall executes an API call for regular processor or waterfall provider
func (e *Engine) executeAPICall(ctx context.Context, req *utils.ExecutionRequest, actionID string) (*utils.ExecutionResult, error) {
	// Determine if this is a waterfall provider (for credit cancellation logic)
	waterfallTemplateID := ""
	if req.Node.ColumnConfig != nil {
		waterfallTemplateID = req.Node.ColumnConfig.WaterfallTemplateID
	}
	isWaterfallProvider := waterfallTemplateID != "" && actionID != ""

	// Step 1: Get action registry from Redis/DB (need it for output schema)
	actionRegistry, err := e.cacheManager.GetActionRegistry(ctx, actionID)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to get action registry")
		return utils.NewFailedResult(fmt.Errorf("failed to get action registry: %w", err)), nil
	}

	if skippedRes, shouldSkip := utils.SkipIfActionInactive(ctx, e.logger, actionID, actionRegistry, "processor"); shouldSkip {
		return skippedRes, nil
	}

	// For waterfall providers, skip early if required inputs have empty mappings
	// This means the user didn't map a field that this specific provider needs
	if isWaterfallProvider && req.Node.ColumnConfig != nil &&
		actionRegistry.InputParameterSchema != "" &&
		utils.HasEmptyRequiredInputMappings(req.Node.ColumnConfig.InputMapping, actionRegistry.InputParameterSchema) {
		e.logger.WithFields(ctx, map[string]any{
			"action_id":             actionID,
			"waterfall_template_id": waterfallTemplateID,
		}).Info("Skipping waterfall provider - required input mappings are empty")
		return utils.NewConditionNotMetBecauseResult("required input mappings not configured for this provider"), nil
	}

	// A required input mapped to an empty cell skips the cell here, before any cache,
	// credential, credit or provider step, so a blank input is never charged or served
	// a cached answer for another input.
	if name, empty := emptyRequiredMappedInput(req, actionRegistry); empty {
		e.logger.WithFields(ctx, map[string]any{"action_id": actionID, "input": name}).Info("Skipping cell - required input is empty")
		return utils.NewSkippedResult("Input is empty: " + name), nil
	}

	// Fetch waterfall template if this is a provider (needed for ActionOutputFields logic)
	var waterfallTemplate *entities.WaterfallTemplate
	if isWaterfallProvider {
		wt, err := e.cacheManager.GetWaterfallTemplate(ctx, waterfallTemplateID)
		if err != nil {
			e.logger.WithError(ctx, err).Warn("Failed to get waterfall template for provider")
		} else {
			waterfallTemplate = wt
		}
	}

	actionPackage, err := e.cacheManager.GetActionPackage(ctx, actionRegistry.PackageID)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to get action package")
		return utils.NewFailedResult(fmt.Errorf("failed to get action package: %w", err)), nil
	}

	resolvedNode, credentialPackageID, err := engines.ResolveActionAccount(ctx, e.redisClient, e.dataManager, e.config, e.credentialsHelper, req.WorkspaceID, actionPackage, req.Node)
	if err != nil {
		return utils.NewFailedResult(err), nil
	}
	usedRichAPIOwnAccountID := credentialPackageID != ""
	if usedRichAPIOwnAccountID {
		if req.SkipCreditDeduction {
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
	richAPIVerified := usedRichAPIOwnAccountID

	// Platform providers off: a RichAPI cell with no verified workspace key fails
	// before cache lookup, credential resolution, or any credit message. Scheduled,
	// webhook, and retry runs never pass through RunTable's 409 check.
	if !e.config.Features.PlatformProvidersEnabled && actionPackage.PackageKey == richAPIPackageKey && !usedRichAPIOwnAccountID {
		return utils.NewFailedResult(fmt.Errorf("%s workspace has no verified RichAPI key", data.RichAPINotConnectedPrefix)), nil
	}

	// Check LRU cache first (if available)
	if cachedRes, cacheHit, cacheErr := e.tryProcessFromRowAPICache(ctx, req, actionID, actionRegistry, waterfallTemplate); cacheHit {
		return cachedRes, cacheErr
	}

	// Step 2: Parse action config
	var actionConfig map[string]interface{}
	if actionRegistry.ActionConfig != nil && *actionRegistry.ActionConfig != "" {
		if err := json.Unmarshal([]byte(*actionRegistry.ActionConfig), &actionConfig); err != nil {
			e.logger.WithError(ctx, err).Error("Failed to parse action config")
			return utils.NewFailedResult(fmt.Errorf("failed to parse action config: %w", err)), nil
		}
	}

	actionConfig, authConfig, err := utils.ParseActionAndAuthConfig(ctx, e.logger, actionRegistry.ActionConfig, actionPackage.AuthConfig)
	if err != nil {
		return utils.NewFailedResult(err), nil
	}
	authConfig = utils.AttachPackageAllowedHosts(authConfig, actionPackage.TestConfig, actionPackage.AuthConfig)

	authType := utils.GetString(authConfig, "type")
	skipGlobalCache := ShouldSkipGlobalEnrichmentCache(authType) || isComposioActionConfig(actionConfig)

	// Step 4: Get auth credentials and handle OAuth2 token generation before any
	// global enrichment cache lookup so unauthenticated or invalid-credential
	// calls cannot receive a free cache hit.
	authCredentials, err := e.authHelper.ResolveAuthCredentials(ctx, req, authType, authConfig, credentialPackageID, e.credentialsHelper)
	if err != nil {
		return utils.NewFailedResult(err), nil
	}

	if usedRichAPIOwnAccountID && authType != "none" && len(authCredentials) == 0 {
		return utils.NewFailedResult(fmt.Errorf("%s reconnect the RichAPI key in workspace integrations", data.RichAPINotConnectedPrefix)), nil
	}

	isComposio := IsComposioAction(authType) ||
		IsComposioAction(utils.GetString(authCredentials, "auth_type")) ||
		isComposioActionConfig(actionConfig)
	if isComposio {
		skipGlobalCache = true
	}

	// Step 4.5: Check enrichment cache (Redis L1 + PostgreSQL L2, 30-day cross-job deduplication).
	// Placed after auth resolution and gated by isEligibleForGlobalEnrichmentCache so BYOK/user-account
	// actions, Composio-backed actions, private workspace actions, and sensitive-input actions never share the global cache.
	// Also requires resolved credentials whenever authType requires authentication.
	hasValidAuthForCache := authType == "" || authType == "none" || len(authCredentials) > 0
	if !skipGlobalCache && hasValidAuthForCache && e.enrichmentCacheManager != nil && e.enrichmentCacheManager.IsEnrichmentAction(actionRegistry) {
		inputParams := e.extractRequestDataForCache(ctx, req, actionRegistry)
		if e.isEligibleForGlobalEnrichmentCache(ctx, req, actionRegistry, usedRichAPIOwnAccountID, authType, actionConfig, inputParams) {
			provider, actionType := e.enrichmentCacheManager.GetProviderAndActionType(actionRegistry, actionPackage)

			cachedEntry, cacheLevel, err := e.enrichmentCacheManager.Get(ctx, provider, actionType, inputParams)
			if err == nil && cachedEntry != nil {
				if e.enrichmentCacheManager.IsNotFoundEntry(cachedEntry) {
					if isCacheNotFoundEnabled(req) {
						e.logger.WithFields(ctx, map[string]any{
							"provider":    provider,
							"action_type": actionType,
							"cache_level": cacheLevel,
							"row_id":      req.RowId,
						}).Info("Enrichment cache HIT (48h not_found)")
						creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
						if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
							e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
						}
						return utils.NewNotFoundResult(nil, map[string]any{
							"cache_hit":        true,
							"cache_level":      cacheLevel,
							"cached_not_found": true,
						}), nil
					}
				} else if cachedEntry.ResultRaw != nil && *cachedEntry.ResultRaw != "" {
					cachedResponse := []byte(*cachedEntry.ResultRaw)
					e.logger.WithFields(ctx, map[string]any{
						"provider":    provider,
						"action_type": actionType,
						"cache_level": cacheLevel,
						"row_id":      req.RowId,
						"cache_size":  len(cachedResponse),
					}).Info("Enrichment cache HIT - skipping API call, charging half credits")

					return e.processAPIResponse(ctx, req, cachedResponse, true, actionRegistry, waterfallTemplate)
				}
			}

			e.logger.WithFields(ctx, map[string]any{
				"provider":    provider,
				"action_type": actionType,
				"row_id":      req.RowId,
			}).Debug("Enrichment cache miss - will proceed with API call")
		}
	}

	// MOCK MODE CHECK: Check before async execution
	// Note: Mock mode check happens BEFORE async call to avoid both initial call AND polling calls
	if e.shouldUseMockMode(ctx, actionID, waterfallTemplateID, "", req.WorkspaceID) {
		return e.executeAsyncMockMode(ctx, req, actionID, waterfallTemplateID, actionRegistry, actionConfig, authConfig, authCredentials, waterfallTemplate)
	}

	// Composio-backed action dispatch (tool or proxy mode). Global enrichment cache is always skipped (AG5).
	if isComposio {
		return e.executeComposioAPICall(
			ctx,
			req,
			actionID,
			waterfallTemplateID,
			isWaterfallProvider,
			richAPIVerified,
			actionRegistry,
			actionConfig,
			authCredentials,
			waterfallTemplate,
		)
	}

	// Webhook callback mode: provider POSTs the result back to our callback endpoint.
	// Dispatch priority: webhook > async/polling > sync.
	// The mock mode check above already handles the mock path and returns early,
	// so we only reach here when real API calls are needed.
	if webhookRes, webhookErr, handled := e.executeWebhookCallbackMode(
		ctx,
		req,
		actionID,
		waterfallTemplateID,
		isWaterfallProvider,
		actionRegistry,
		actionConfig,
		authConfig,
		authCredentials,
		waterfallTemplate,
	); handled {
		return webhookRes, webhookErr
	}

	// Check if this is an async action that requires polling
	if actionRegistry.IsAsync && actionRegistry.PollingConfig != nil {
		return e.executeAsyncAPICall(ctx, req, actionID, actionRegistry, actionConfig, authConfig, authCredentials)
	}

	// Step 6: Build HTTP request with templat`e substitution
	offset, cursor, limit := processorPaginationState(req)
	httpReq, err := e.buildHTTPRequest(ctx, req, actionConfig, authConfig, authCredentials, actionRegistry, offset, cursor, limit)
	if err != nil {
		// Check if this is a validation error using errors.As for type-safe checking
		var validationErr *utils.ValidationError
		if errors.As(err, &validationErr) {
			if validationErr.Message == "condition_not_met" {
				e.logger.WithError(ctx, err).Info("Input dependency condition not met")
				return utils.NewConditionNotMetBecauseResult(strings.Join(validationErr.Errors, ", ")), nil
			}

			e.logger.WithError(ctx, err).Error("Input parameter validation failed")

			// Send cancel message to Redis stream (validation failed, no API call made)
			creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
			if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
				e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
			} else {
				e.logger.WithFields(ctx, map[string]any{
					"action_id": actionID,
					"is_last":   false,
				}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
			}

			return utils.NewValidationFailedResult(err), nil
		}
		e.logger.WithError(ctx, err).Error("Failed to build HTTP request")
		return utils.NewFailedResult(fmt.Errorf("failed to build HTTP request: %w", err)), nil
	}

	// MOCK MODE CHECK: If mock mode is enabled, generate mock data instead of calling API
	if e.shouldUseMockMode(ctx, actionID, waterfallTemplateID, "", req.WorkspaceID) {
		return e.executeSchemaBasedMockMode(ctx, req, httpReq, actionConfig, actionID, waterfallTemplateID, actionRegistry, waterfallTemplate)
	}

	providerKey := e.resolveProviderKey(ctx, actionRegistry, actionConfig)
	if strings.EqualFold(providerKey, "salesforce") && IsSalesforceQuotaBreakerTripped(ctx, e.redisClient, req.WorkspaceID) {
		creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
		if !req.SkipCreditDeduction && (!isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID)) {
			e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
		}
		if e.dripSchedulerForRequest(req) != nil {
			if dripErr := ratelimit.ScheduleDripRetry(ctx, e.dripSchedulerForRequest(req), ratelimit.DripResumePayload{
				JobID:           req.JobID,
				TableInstanceID: req.TableID,
				WorkspaceID:     req.WorkspaceID,
				OrganizationID:  req.OrganizationID,
				UserID:          req.UserID,
				RowID:           req.RowId,
				ColumnID:        req.Node.ID,
				ActionID:        actionID,
				Provider:        providerKey,
				Attempt:         req.DripAttempt + 1,
			}, 5*time.Minute); errors.Is(dripErr, ratelimit.ErrScheduledRetry) {
				return nil, dripErr
			}
		}
		return utils.NewFailedResult(ErrSalesforceQuotaBreaker), nil
	}

	if sequencerProviders[strings.ToLower(providerKey)] && httpReq.Body != nil {
		var rawReqBody []byte
		if httpReq.GetBody != nil {
			if rc, bErr := httpReq.GetBody(); bErr == nil {
				rawReqBody, _ = io.ReadAll(rc)
				_ = rc.Close()
			}
		} else {
			rawReqBody, _ = io.ReadAll(httpReq.Body)
			_ = httpReq.Body.Close()
		}
		if len(rawReqBody) > 0 {
			var bodyMap map[string]interface{}
			if json.Unmarshal(rawReqBody, &bodyMap) == nil && bodyMap != nil {
				if gErr := GuardSequencerPayload(providerKey, bodyMap); gErr != nil {
					creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
					if !req.SkipCreditDeduction && (!isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID)) {
						e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
					}
					return utils.NewValidationFailedResult(gErr), nil
				}
				if updated, mErr := json.Marshal(bodyMap); mErr == nil {
					httpReq.Body = io.NopCloser(bytes.NewReader(updated))
					httpReq.ContentLength = int64(len(updated))
					httpReq.GetBody = func() (io.ReadCloser, error) {
						return io.NopCloser(bytes.NewReader(updated)), nil
					}
				}
			} else {
				httpReq.Body = io.NopCloser(bytes.NewReader(rawReqBody))
				httpReq.GetBody = func() (io.ReadCloser, error) {
					return io.NopCloser(bytes.NewReader(rawReqBody)), nil
				}
			}
		}
	}

	// Step 7: Execute HTTP request with retry logic (REAL API CALL)
	var responseBody []byte
	var statusCode int // Track status code for caching
	retryConfig := utils.GetRetryConfig(actionConfig)

	maxRetries := utils.GetIntFromInterface(retryConfig["maxRetries"])
	retryDelay := utils.GetIntFromInterface(retryConfig["retryDelay"])

	// Parse rate limit config from ActionRegistry pricing config
	rlConfig := ratelimit.ParseRateLimitConfig(actionRegistry.PricingConfig, actionID).WithScope(actionRegistry.PackageID, req.WorkspaceID, ratelimit.ScopeCredential(ctx, e.rateLimiter, req.CredentialAccountID()))

	e.logger.WithFields(ctx, map[string]any{
		"action_id": actionID,
		"mock_mode": false,
	}).Debug("Mock mode disabled - calling real API")

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			delay := time.Duration(retryDelay) * time.Millisecond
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
			if err := ratelimit.AcquireOrScheduleDrip(ctx, e.rateLimiter, e.dripSchedulerForRequest(req), rlConfig, ratelimit.DripResumePayload{
				JobID:           req.JobID,
				TableInstanceID: req.TableID,
				WorkspaceID:     req.WorkspaceID,
				OrganizationID:  req.OrganizationID,
				UserID:          req.UserID,
				RowID:           req.RowId,
				ColumnID:        req.Node.ID,
				ActionID:        actionID,
				Provider:        actionRegistry.PackageID,
				Attempt:         req.DripAttempt + 1,
			}); err != nil {
				creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
				if !req.SkipCreditDeduction && (!isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID)) {
					e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
				}
				if errors.Is(err, ratelimit.ErrScheduledRetry) {
					return nil, err
				}
				return utils.NewFailedResult(err), nil
			}
		}

		if attempt > 0 && httpReq.GetBody != nil {
			if freshBody, bodyErr := httpReq.GetBody(); bodyErr == nil {
				httpReq.Body = freshBody
			}
		}
		if attempt == 0 {
			if handled, chunkBody, chunkErr := engines.MaybeExecuteChunkedHTTPRequest(ctx, e.clientForActionRequest(httpReq), httpReq, actionConfig); handled {
				if chunkErr != nil {
					creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
					if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
						e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
					}
					return utils.NewFailedResult(chunkErr), nil
				}
				return e.processAPIResponse(ctx, req, chunkBody, false, actionRegistry, waterfallTemplate)
			}
		}
		resp, err := e.clientForActionRequest(httpReq).Do(httpReq)
		if err != nil {
			if attempt < maxRetries {
				continue
			}
			e.logger.WithError(ctx, err).Error("API call failed after retries")

			// Send cancel message (API call failed)
			// Only cancel if it's a regular processor OR the last waterfall provider
			creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
			if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
				e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
			} else {
				e.logger.WithFields(ctx, map[string]any{
					"action_id": actionID,
					"is_last":   false,
				}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
			}

			return utils.NewFailedResult(fmt.Errorf("API call failed: %w", err)), nil
		}
		defer func() {
			_ = resp.Body.Close()
		}()

		responseBody, err = io.ReadAll(resp.Body)
		if err != nil {
			e.logger.WithError(ctx, err).Error("Failed to read response body")

			// Send cancel message (failed to read response)
			// Only cancel if it's a regular processor OR the last waterfall provider
			creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
			if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
				e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
			} else {
				e.logger.WithFields(ctx, map[string]any{
					"action_id": actionID,
					"is_last":   false,
				}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
			}

			return utils.NewFailedResult(fmt.Errorf("failed to read response: %w", err)), nil
		}

		if qErr := CheckSalesforceQuotaBreaker(resp.Header, nil); qErr != nil {
			TripSalesforceQuotaBreaker(ctx, e.redisClient, req.WorkspaceID, sfQuotaBreakerCooldown)
			e.logger.WithFields(ctx, map[string]any{
				"action_id":    actionID,
				"workspace_id": req.WorkspaceID,
				"status_code":  resp.StatusCode,
			}).Warn("Salesforce quota breaker tripped (>=90%); pausing subsequent rows")
			if resp.StatusCode >= 400 {
				creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
				if !req.SkipCreditDeduction && (!isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID)) {
					e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
				}
				return utils.NewFailedResult(qErr), nil
			}
		}

		// Handle 429 rate-limit responses regardless of retryConfig["retryableStatusCodes"] or 0 configured limits.
		outcome := ratelimit.ClassifyHTTPOutcome(resp.StatusCode, string(responseBody), resp.Header.Get("Retry-After"))
		if outcome.Kind == ratelimit.HTTPOutcomeRateLimited {
			if e.rateLimiter != nil {
				e.rateLimiter.RecordExternalRateLimit(rlConfig.Key(), outcome.RetryAfter)
			}
			e.logger.WithFields(ctx, map[string]any{
				"action_id":       actionID,
				"retry_after_sec": int(outcome.RetryAfter.Seconds()),
				"attempt":         attempt,
			}).Warn("Provider returned 429, recorded backoff")
			if e.dripSchedulerForRequest(req) != nil && attempt >= maxRetries {
				if dripErr := ratelimit.ScheduleDripRetry(ctx, e.dripSchedulerForRequest(req), ratelimit.DripResumePayload{
					JobID:           req.JobID,
					TableInstanceID: req.TableID,
					WorkspaceID:     req.WorkspaceID,
					OrganizationID:  req.OrganizationID,
					UserID:          req.UserID,
					RowID:           req.RowId,
					ColumnID:        req.Node.ID,
					ActionID:        actionID,
					Provider:        actionRegistry.PackageID,
					Attempt:         req.DripAttempt + 1,
				}, outcome.RetryAfter); errors.Is(dripErr, ratelimit.ErrScheduledRetry) {
					creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
					if !req.SkipCreditDeduction && (!isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID)) {
						e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
					}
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
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			statusCode = resp.StatusCode // Capture for caching
			if len(bytes.TrimSpace(responseBody)) == 0 {
				responseBody = []byte(`{"status": "success", "success": true}`)
			}
		}

		// Handle error status codes
		if resp.StatusCode >= 400 {
			fields := map[string]any{"status_code": resp.StatusCode}
			if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
				fields["response"] = redact.Message(string(responseBody), 500)
			}
			e.logger.WithFields(ctx, fields).Error("API returned error status")

			responseBodyStr := string(responseBody)
			responseBodyLower := strings.ToLower(responseBodyStr)

			outcome := ratelimit.ClassifyHTTPOutcome(resp.StatusCode, responseBodyStr, resp.Header.Get("Retry-After"))
			notFoundBodyStatus := resp.StatusCode == 400 || resp.StatusCode == 404 || resp.StatusCode == 422
			if outcome.Kind == ratelimit.HTTPOutcomeNotFound || (notFoundBodyStatus && containsHTTPNotFoundPhrase(responseBodyLower)) {

				// Send cancel message (not found response)
				// Only cancel if it's a regular processor OR the last waterfall provider
				creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
				if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
					e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
				} else {
					e.logger.WithFields(ctx, map[string]any{
						"action_id": actionID,
						"is_last":   false,
					}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
				}

				if !skipGlobalCache && isCacheNotFoundEnabled(req) && e.enrichmentCacheManager != nil && e.enrichmentCacheManager.IsEnrichmentAction(actionRegistry) {
					inputParams := e.extractRequestDataForCache(ctx, req, actionRegistry)
					if e.isEligibleForGlobalEnrichmentCache(ctx, req, actionRegistry, usedRichAPIOwnAccountID, authType, actionConfig, inputParams) {
						provider, actionType := e.enrichmentCacheManager.GetProviderAndActionType(actionRegistry, actionPackage)
						rawResp := responseBodyStr
						go func() {
							if setErr := e.enrichmentCacheManager.SetNotFound(context.Background(), provider, actionType, inputParams, rawResp); setErr != nil {
								e.logger.WithError(ctx, setErr).WithFields(map[string]any{
									"provider":    provider,
									"action_type": actionType,
								}).Warn("Failed to store 48h not_found response in enrichment cache")
							}
						}()
					}
				}

				return utils.NewNotFoundResult(
					fmt.Errorf("API returned not found response: %s", responseBodyStr),
					map[string]any{
						"source":       "processor_api",
						"status_code":  resp.StatusCode,
						"raw_response": responseBodyStr,
					},
				), nil
			}

			// RichAPI returns 402 + body {"error":"Insufficient credits",...} when the
			// connected user's own RichAPI balance is exhausted (confirmed real behavior,
			// texau-v3-apis backend/app/proxy/handler.py:724-728). Only show this specific
			// message when this call actually used the user's own verified RichAPI key —
			// a 402 on TexAu's platform key follows the standard provider error path.
			if resp.StatusCode == http.StatusPaymentRequired && usedRichAPIOwnAccountID {
				creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
				if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
					e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
				} else {
					e.logger.WithFields(ctx, map[string]any{
						"action_id": actionID,
						"is_last":   false,
					}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
				}

				return utils.NewFailedResult(fmt.Errorf("richapi_insufficient_credits_byok: Your RichAPI key has no credits remaining. Top up your RichAPI balance or update your RichAPI key in Integrations.")), nil //nolint:staticcheck // exact user-facing contract
			}

			// Keep action denial on the same connection. A successful allowance probe
			// does not establish access to a particular RichAPI action.
			if (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) && usedRichAPIOwnAccountID {
				creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
				if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
					e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
				} else {
					e.logger.WithFields(ctx, map[string]any{
						"action_id": actionID,
						"is_last":   false,
					}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
				}

				if resp.StatusCode == http.StatusForbidden {
					return utils.NewFailedResult(fmt.Errorf("%s RichAPI denied this action for your connected key. Check your plan and permissions in RichAPI.", data.RichAPIActionForbiddenPrefix)), nil //nolint:staticcheck // exact user-facing contract
				}
				return utils.NewFailedResult(fmt.Errorf("%s RichAPI rejected your key. Update or reconnect it in Integrations.", data.RichAPIInvalidKeyPrefix)), nil //nolint:staticcheck // exact user-facing contract
			}

			// Other 4xx/5xx errors are failures
			// Send cancel message (API error status)
			// Only cancel if it's a regular processor OR the last waterfall provider
			creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
			if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
				e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
			} else {
				e.logger.WithFields(ctx, map[string]any{
					"action_id": actionID,
					"is_last":   false,
				}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
			}

			return utils.NewFailedResult(fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(responseBody))), nil
		}

		break
	}

	actionKey := actionID
	if actionRegistry != nil && strings.TrimSpace(actionRegistry.ActionKey) != "" {
		actionKey = actionRegistry.ActionKey
	}
	if statusCode >= 200 && statusCode < 300 && crmProviders[canonicalProviderKey(providerKey)] && isCRMLookupAction(actionKey) {
		var parsed any
		if len(bytes.TrimSpace(responseBody)) == 0 {
			parsed = nil
		} else {
			_ = json.Unmarshal(responseBody, &parsed)
		}
		normalized := NormalizeCRMZeroMatchEnvelope(providerKey, actionKey, parsed)
		if b, mErr := json.Marshal(normalized); mErr == nil {
			responseBody = b
		}
	}

	// Step 8: Store response in LRU cache
	if req.LRUCacheManager != nil {
		cacheKey := req.RowId + "_" + processorRowAPICacheKey(actionID, req)
		req.LRUCacheManager.SetRowAPICache(req.RowId, processorRowAPICacheKey(actionID, req), &entities.APIResponseCacheEntry{
			Response: responseBody,
			Error:    nil,
			CacheKey: cacheKey,
		})
		e.logger.WithFields(ctx, map[string]any{
			"cache_key":  cacheKey,
			"action_id":  actionID,
			"row_id":     req.RowId,
			"cache_size": len(responseBody),
		}).Info("Stored API response in LRU cache for future use")
	}

	// Step 9: Process response and extract values
	result, err := e.processAPIResponse(ctx, req, responseBody, false, actionRegistry, waterfallTemplate)

	// Step 10: Store response in enrichment cache (global cache across rows/workspaces).
	// Runs after processing so not-found outcomes are never cached — see shouldStoreInEnrichmentCache.
	if !skipGlobalCache && shouldStoreInEnrichmentCache(result, err) && e.enrichmentCacheManager != nil && statusCode >= 200 && statusCode < 300 {
		// Check if we should cache this response. ShouldCache gates on IsEnrichmentAction
		// first, so non-enrichment actions (CRM writes, utilities, etc.) never land in the
		// cache regardless of status code.
		if e.enrichmentCacheManager.ShouldCache(actionRegistry, responseBody, statusCode, nil) {
			// Build input params for cache key from the request
			inputParams := e.extractRequestDataForCache(ctx, req, actionRegistry)
			if e.isEligibleForGlobalEnrichmentCache(ctx, req, actionRegistry, usedRichAPIOwnAccountID, authType, actionConfig, inputParams) {
				// Get provider and action type
				provider, actionType := e.enrichmentCacheManager.GetProviderAndActionType(actionRegistry, actionPackage)

				// Store in enrichment cache asynchronously (don't block response processing)
				go func() {
					cacheCtx := context.Background()
					if err := e.enrichmentCacheManager.Set(cacheCtx, provider, actionType, inputParams, string(responseBody), string(responseBody)); err != nil {
						e.logger.WithError(ctx, err).WithFields(map[string]any{
							"provider":    provider,
							"action_type": actionType,
						}).Warn("Failed to store response in enrichment cache")
					}
				}()

				e.logger.WithFields(ctx, map[string]any{
					"provider":      provider,
					"action_type":   actionType,
					"response_size": len(responseBody),
					"status_code":   statusCode,
				}).Debug("Stored API response in enrichment cache for future use")
			}
		}
	} else if !skipGlobalCache && isCacheNotFoundEnabled(req) && result != nil && result.Status == entities.CellStatusNotFound && e.enrichmentCacheManager != nil && e.enrichmentCacheManager.IsEnrichmentAction(actionRegistry) {
		inputParams := e.extractRequestDataForCache(ctx, req, actionRegistry)
		if e.isEligibleForGlobalEnrichmentCache(ctx, req, actionRegistry, usedRichAPIOwnAccountID, authType, actionConfig, inputParams) {
			provider, actionType := e.enrichmentCacheManager.GetProviderAndActionType(actionRegistry, actionPackage)
			go func() {
				cacheCtx := context.Background()
				if setErr := e.enrichmentCacheManager.SetNotFound(cacheCtx, provider, actionType, inputParams, string(responseBody)); setErr != nil {
					e.logger.WithError(ctx, setErr).WithFields(map[string]any{
						"provider":    provider,
						"action_type": actionType,
					}).Warn("Failed to store 48h not_found response in enrichment cache")
				}
			}()
		}
	}

	return result, err
}

func (e *Engine) executeWebhookCallbackMode(
	ctx context.Context,
	req *utils.ExecutionRequest,
	actionID string,
	waterfallTemplateID string,
	isWaterfallProvider bool,
	actionRegistry *entities.ActionRegistry,
	actionConfig map[string]interface{},
	authConfig map[string]interface{},
	authCredentials map[string]interface{},
	waterfallTemplate *entities.WaterfallTemplate,
) (*utils.ExecutionResult, error, bool) {
	richAPIVerified := req.UsesOwnRichAPIAccount

	webhookCfg, webhookParseErr := entities.ParseWebhookConfigFromActionConfig(actionConfig)
	if webhookParseErr != nil {
		e.logger.WithError(ctx, webhookParseErr).WithFields(map[string]interface{}{
			"action_id": actionID,
		}).Error("malformed webhookConfig in actionConfig — cannot determine dispatch mode")
		return utils.NewFailedResult(fmt.Errorf("invalid webhookConfig: %w", webhookParseErr)), nil, true
	}
	if webhookCfg == nil {
		return nil, nil, false
	}

	webhookCfg.SetDefaults()
	if err := webhookCfg.Validate(); err != nil {
		return utils.NewFailedResult(fmt.Errorf("invalid webhookConfig: %w", err)), nil, true
	}

	// Validate that WEBHOOK_BASE_URL is configured before attempting a webhook action.
	// An empty base URL would produce a hostless callback URL that providers cannot reach,
	// causing every webhook action to silently time out.
	if e.config.WebhookBaseURL == "" {
		return utils.NewFailedResult(fmt.Errorf("WEBHOOK_BASE_URL is not configured — cannot execute webhook action %q", actionID)), nil, true
	}

	// Generate a unique correlationID and build the callback URL.
	// Inject "webhookURL" into req.CellData so the existing SubstituteString
	// mechanism resolves {{webhookURL}} placeholders in the body/URL/headers.
	correlationID := uuid.New().String()
	webhookURL := fmt.Sprintf("%s/api/v1/providers/webhooks/%s", strings.TrimRight(e.config.WebhookBaseURL, "/"), correlationID)
	if e.config.WebhookHMACSecret != "" {
		mac := hmac.New(sha256.New, []byte(e.config.WebhookHMACSecret))
		mac.Write([]byte(correlationID))
		webhookURL = webhookURL + "?sig=" + hex.EncodeToString(mac.Sum(nil))
	}
	if req.CellData == nil {
		req.CellData = make(map[string]*entities.CellData)
	}
	req.CellData["webhookURL"] = &entities.CellData{Value: webhookURL}

	// Rate limit gate — same as sync path
	rlConfig := ratelimit.ParseRateLimitConfig(actionRegistry.PricingConfig, actionID).WithScope(actionRegistry.PackageID, req.WorkspaceID, ratelimit.ScopeCredential(ctx, e.rateLimiter, req.CredentialAccountID()))
	if rlConfig.RequestsPerSecond > 0 || rlConfig.PerMinuteLimit > 0 || rlConfig.PerHourLimit > 0 || rlConfig.PerDayLimit > 0 {
		if err := ratelimit.AcquireOrScheduleDrip(ctx, e.rateLimiter, e.dripSchedulerForRequest(req), rlConfig, ratelimit.DripResumePayload{
			JobID:           req.JobID,
			TableInstanceID: req.TableID,
			WorkspaceID:     req.WorkspaceID,
			OrganizationID:  req.OrganizationID,
			UserID:          req.UserID,
			RowID:           req.RowId,
			ColumnID:        req.Node.ID,
			ActionID:        actionID,
			Provider:        actionRegistry.PackageID,
			Attempt:         req.DripAttempt + 1,
		}); err != nil {
			if errors.Is(err, ratelimit.ErrScheduledRetry) {
				return nil, err, true
			}
			return utils.NewFailedResult(err), nil, true
		}
	}

	// Build the outbound HTTP request (uses existing engine method, includes auth injection)
	offset, cursor, limit := processorPaginationState(req)
	httpReq, err := e.buildHTTPRequest(ctx, req, actionConfig, authConfig, authCredentials, actionRegistry, offset, cursor, limit)
	if err != nil {
		return utils.NewFailedResult(fmt.Errorf("failed to build webhook request: %w", err)), nil, true
	}

	// Phase 1: Subscribe and confirm with Redis BEFORE firing the POST.
	// Subscribe blocks until Redis acknowledges the subscription is active,
	// eliminating the race where the provider responds before we are listening.
	sub, subErr := e.webhookHelper.Subscribe(ctx, correlationID, webhookCfg)
	if subErr != nil {
		return utils.NewFailedResult(fmt.Errorf("failed to subscribe to webhook callback channel: %w", subErr)), nil, true
	}

	// Phase 2: Now that the subscription is confirmed, fire the outbound POST.
	postCtx, postCancel := context.WithTimeout(ctx, 30*time.Second)
	httpReq = httpReq.WithContext(postCtx)
	resp, httpErr := e.clientForActionRequest(httpReq).Do(httpReq)
	if httpErr != nil {
		postCancel()
		creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
		if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
			e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
		}
		return utils.NewFailedResult(fmt.Errorf("webhook initial POST failed: %w", httpErr)), nil, true
	}
	// Read body before cancelling postCtx — cancelling the context before io.ReadAll can
	// interrupt the body read on fast backends, leaving initialBody nil.
	initialBody, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	postCancel()
	if readErr != nil {
		initialBody = nil
	}

	// Phase 3: Block until the provider posts the callback or the timeout fires.
	callbackBody, waitErr := sub.Wait(ctx)
	if waitErr == nil {
		// Nest the callback response under "webhookResponse" inside the initial POST response body.
		callbackBody = nestCallbackUnderKey(initialBody, callbackBody, "webhookResponse")
	}

	if waitErr != nil {
		creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, false, richAPIVerified, waterfallTemplate, actionRegistry)
		if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
			e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
		}
		return utils.NewFailedResult(waitErr), nil, true
	}

	// Store callback response in LRU cache (same as sync path Step 8)
	if req.LRUCacheManager != nil {
		lookupKey := processorRowAPICacheKey(actionID, req)
		cacheKey := req.RowId + "_" + lookupKey
		req.LRUCacheManager.SetRowAPICache(req.RowId, lookupKey, &entities.APIResponseCacheEntry{
			Response: callbackBody,
			Error:    nil,
			CacheKey: cacheKey,
		})
	}

	res, err := e.processAPIResponse(ctx, req, callbackBody, false, actionRegistry, waterfallTemplate)
	return res, err, true
}

func (e *Engine) tryProcessFromRowAPICache(
	ctx context.Context,
	req *utils.ExecutionRequest,
	actionID string,
	actionRegistry *entities.ActionRegistry,
	waterfallTemplate *entities.WaterfallTemplate,
) (*utils.ExecutionResult, bool, error) {
	if req.LRUCacheManager == nil {
		return nil, false, nil
	}

	cacheLookupKey := processorRowAPICacheKey(actionID, req)
	cachedEntry, exists := req.LRUCacheManager.GetRowAPICache(req.RowId, cacheLookupKey)
	if !exists || cachedEntry.Error != nil || cachedEntry.Response == nil {
		return nil, false, nil
	}

	// Convert cached response back to bytes.
	var cachedResponse []byte
	if respBytes, ok := cachedEntry.Response.([]byte); ok {
		cachedResponse = respBytes
	} else if respStr, ok := cachedEntry.Response.(string); ok {
		cachedResponse = []byte(respStr)
	}
	if len(cachedResponse) == 0 {
		return nil, false, nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"cache_key":  cachedEntry.CacheKey,
		"action_id":  actionID,
		"row_id":     req.RowId,
		"cache_size": len(cachedResponse),
	}).Info("Using cached API response from LRU cache - skipping API call")

	res, err := e.processAPIResponse(ctx, req, cachedResponse, true, actionRegistry, waterfallTemplate)
	return res, true, err
}

// executeAsyncMockMode handles mock mode for async actions
// This generates mock data instead of executing the actual async API call and polling
func (e *Engine) executeAsyncMockMode(
	ctx context.Context,
	req *utils.ExecutionRequest,
	actionID string,
	waterfallTemplateID string,
	actionRegistry *entities.ActionRegistry,
	actionConfig map[string]interface{},
	authConfig map[string]interface{},
	authCredentials map[string]interface{},
	waterfallTemplate *entities.WaterfallTemplate,
) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"action_id":             actionID,
		"waterfall_template_id": waterfallTemplateID,
		"is_async":              actionRegistry.IsAsync,
		"mock_mode":             true,
	}).Info("Mock mode enabled - generating mock data for async action (skipping polling)")

	// Build HTTP request to extract request data (but won't execute it)
	offset, cursor, limit := processorPaginationState(req)
	httpReq, buildErr := e.buildHTTPRequest(ctx, req, actionConfig, authConfig, authCredentials, actionRegistry, offset, cursor, limit)
	if buildErr != nil {
		e.logger.WithError(ctx, buildErr).Error("Failed to build HTTP request for async mock generation")
		return utils.NewFailedResult(fmt.Errorf("failed to build request for mock: %w", buildErr)), nil
	}

	// Extract request data for mock generation
	requestData := e.extractRequestData(httpReq, actionConfig)

	// Generate mock using schema-based approach
	var mockResponse map[string]interface{}
	var err error

	// Parse output schema from ActionRegistry (it's an array of parameter objects)
	var outputParamsSchema []map[string]interface{}
	if actionRegistry.OutputParameterSchema != "" {
		if parseErr := json.Unmarshal([]byte(actionRegistry.OutputParameterSchema), &outputParamsSchema); parseErr != nil {
			e.logger.WithError(ctx, parseErr).Warn("Failed to parse output parameter schema for async action, will use generic fallback")
			outputParamsSchema = nil
		} else {
			e.logger.WithFields(ctx, map[string]any{
				"action_id":     actionID,
				"schema_fields": len(outputParamsSchema),
			}).Debug("Using output parameter schema for async mock generation")
		}
	}

	mockResponse, err = e.mockDataGenerator.GenerateFromOutputParams(outputParamsSchema, requestData)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to generate mock data for async action")
		return utils.NewFailedResult(fmt.Errorf("failed to generate mock data: %w", err)), nil
	}

	// Convert mock response to JSON bytes
	mockResponseBytes, err := json.Marshal(mockResponse)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to marshal async mock response")
		return utils.NewFailedResult(fmt.Errorf("failed to marshal mock response: %w", err)), nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"action_id":          actionID,
		"mock_data_size":     len(mockResponseBytes),
		"async_polling_skip": true,
	}).Info("Returning async mock data (polling skipped)")

	// Process mock response using existing logic
	return e.processAPIResponse(ctx, req, mockResponseBytes, false, actionRegistry, waterfallTemplate)
}

func (e *Engine) executeSchemaBasedMockMode(
	ctx context.Context,
	req *utils.ExecutionRequest,
	httpReq *http.Request,
	actionConfig map[string]interface{},
	actionID string,
	waterfallTemplateID string,
	actionRegistry *entities.ActionRegistry,
	waterfallTemplate *entities.WaterfallTemplate,
) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"action_id":             actionID,
		"waterfall_template_id": waterfallTemplateID,
		"mock_mode":             true,
	}).Info("Mock mode enabled - generating schema-based mock data instead of calling API")

	// Extract request data for mock generation
	requestData := e.extractRequestData(httpReq, actionConfig)

	// SMART MOCK: Use output schema from ActionRegistry for realistic mocking
	var outputParamsSchema []map[string]interface{}
	if actionRegistry.OutputParameterSchema != "" {
		if parseErr := json.Unmarshal([]byte(actionRegistry.OutputParameterSchema), &outputParamsSchema); parseErr != nil {
			e.logger.WithError(ctx, parseErr).Warn("Failed to parse output parameter schema array, will use generic fallback")
			outputParamsSchema = nil
		} else {
			e.logger.WithFields(ctx, map[string]any{
				"action_id":     actionID,
				"schema_fields": len(outputParamsSchema),
			}).Debug("Using output parameter schema for mock generation")
		}
	} else {
		e.logger.Debug(ctx, "No output parameter schema found, using generic mock generation")
	}

	// Generate mock using schema-based approach (works with or without schema)
	mockResponse, err := e.mockDataGenerator.GenerateFromOutputParams(outputParamsSchema, requestData)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to generate mock data")
		return utils.NewFailedResult(fmt.Errorf("failed to generate mock data: %w", err)), nil
	}

	// Convert mock response to JSON bytes
	mockResponseBytes, err := json.Marshal(mockResponse)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to marshal mock response")
		return utils.NewFailedResult(fmt.Errorf("failed to marshal mock response: %w", err)), nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"action_id":      actionID,
		"mock_data_size": len(mockResponseBytes),
		"schema_based":   actionRegistry.OutputParameterSchema != "",
	}).Debug("Mock data generated successfully")

	// Process mock response same as real API response
	return e.processAPIResponse(ctx, req, mockResponseBytes, false, actionRegistry, waterfallTemplate)
}

func validIntercomQuery(query map[string]interface{}) bool {
	operator, _ := query["operator"].(string)
	value, exists := query["value"]
	if operator == "AND" || operator == "OR" {
		children, _ := value.([]interface{})
		for _, child := range children {
			q, _ := child.(map[string]interface{})
			if !validIntercomQuery(q) {
				return false
			}
		}
		return len(children) > 0
	}
	field, _ := query["field"].(string)
	return strings.TrimSpace(field) != "" && strings.TrimSpace(operator) != "" && exists
}

// normalizeIntercomSearchBody unwraps a query that a mapped cell supplied as the whole search
// body ({"query": {"query": ...}}) and reports whether the result is a valid Intercom query.
func normalizeIntercomSearchBody(substitutedBody interface{}) bool {
	body, _ := substitutedBody.(map[string]interface{})
	query, _ := body["query"].(map[string]interface{})
	if inner, ok := query["query"].(map[string]interface{}); ok && len(query) == 1 {
		query = inner
		body["query"] = query
	}
	return validIntercomQuery(query)
}

// keepAttioEntryValues puts back an empty data.entry_values that pruning removed: Attio
// requires the key on POST /v2/lists/{list}/entries, and an empty object is valid.
func keepAttioEntryValues(substitutedBody interface{}) {
	body, _ := substitutedBody.(map[string]interface{})
	if data, ok := body["data"].(map[string]interface{}); ok && data["entry_values"] == nil {
		data["entry_values"] = map[string]interface{}{}
	}
}

// buildHTTPRequest builds an HTTP request with template substitution and auth injection
func (e *Engine) buildHTTPRequest(ctx context.Context, req *utils.ExecutionRequest, actionConfig, authConfig, authCredentials map[string]interface{}, actionRegistry *entities.ActionRegistry, offset int, cursor string, limit int) (*http.Request, error) {
	// Parse validation schema once (optional fields + validator)
	var validationSchema *utils.ValidationSchema
	var optionalFields map[string]bool
	var splitOnCommaFields map[string]bool

	// Determine input mapping mode based on schema for individual fields
	fieldInputMappingMode := make(map[string]string) // Initialize map for per-field mode overrides
	var templateDirectFields map[string]bool
	transformMap := utils.BuildTransformMapFromSchema("", e.logger, ctx)
	variableTypes := utils.BuildVariableTypesFromSchema("", e.logger, ctx)
	defaultValues := utils.BuildInputDefaultsFromSchema("", e.logger, ctx)
	if actionRegistry != nil && actionRegistry.InputParameterSchema != "" {
		// Parse schema for validation
		schema, warnings, err := utils.ParseInputParameterSchema(actionRegistry.InputParameterSchema)
		if err != nil {
			e.logger.WithError(ctx, err).Warn("Failed to parse input parameter schema")
		} else {
			validationSchema = schema
			optionalFields = schema.OptionalFields()
			splitOnCommaFields = schema.SplitOnCommaFields()
			for _, w := range warnings {
				e.logger.WithFields(ctx, map[string]interface{}{"warning": w}).Warn("Input parameter schema warning")
			}
		}

		// Build transform map from schema (enables ENCODE() and other
		// schema-defined transforms to be applied during query/body/header substitution)
		transformMap = utils.BuildTransformMapFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)
		// Build variable types map from schema for number/boolean coercion during substitution
		variableTypes = utils.BuildVariableTypesFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)
		// Build default values for unmapped optional inputs
		defaultValues = utils.BuildInputDefaultsFromSchema(actionRegistry.InputParameterSchema, e.logger, ctx)

		// Populate per-field mode map for direct-value parameters (input_type: "direct",
		// select and dynamic_select). Everything else resolves as a column reference.
		fieldInputMappingMode = utils.BuildFieldInputMappingModes(actionRegistry.InputParameterSchema)
		templateDirectFields = utils.TemplateDirectInputFields(actionRegistry.InputParameterSchema)
		if len(fieldInputMappingMode) > 0 {
			directFields := make([]string, 0, len(fieldInputMappingMode))
			for paramName := range fieldInputMappingMode {
				directFields = append(directFields, paramName)
			}
			e.logger.WithFields(ctx, map[string]interface{}{
				"action_id":     actionRegistry.ID,
				"direct_fields": directFields,
			}).Debug("Using direct input mapping mode for parameters")
		}
	}
	subOpts := utils.SubstitutionOptions{
		InputMappingMode:             utils.InputMappingModeColumnID, // Default global mode (column ID)
		FieldInputMappingMode:        fieldInputMappingMode,          // Per-field overrides
		TemplateDirectFields:         templateDirectFields,
		OptionalFields:               optionalFields,
		TransformMap:                 transformMap,
		VariableTypes:                variableTypes,
		DefaultValues:                defaultValues,
		SplitOnCommaFields:           splitOnCommaFields,
		DisableColumnMappingFallback: true,
	}
	if validationSchema != nil {
		schema := validationSchema
		subOpts.Validator = func(varName, value string, found bool) []string {
			return utils.ValidateParam(schema, varName, value, found)
		}
	}

	// Inject credential-supplied fields into CellData so {{placeholder}} variables
	// in action body/URL resolve automatically — no user input or column needed.
	// locationId is sourced from OrganizationApiKey.AuthConfig, not from the user.
	if authCredentials != nil {
		if locID, ok := authCredentials["location_id"].(string); ok && locID != "" {
			if req.CellData == nil {
				req.CellData = make(map[string]*entities.CellData)
			}
			req.CellData["locationId"] = &entities.CellData{Value: locID}
		}
	}

	// Get URL and method from action config
	url, err := utils.ResolveDataCenterURL(utils.GetString(actionConfig, "url"), authCredentials)
	if err != nil {
		return nil, err
	}
	method := utils.GetString(actionConfig, "method")
	if method == "" {
		method = "GET"
	}

	var allValidationErrors []string
	var dependsValidationErrors []string

	pagVars := paginationVars{Limit: limit, Offset: offset, Cursor: cursor, PageSize: limit}
	if req != nil && req.PaginationConfig != nil && req.PaginationConfig.PageSize > 0 {
		pagVars.PageSize = req.PaginationConfig.PageSize
	}
	if req != nil && req.PaginationConfig != nil {
		pagVars.ZeroBasedIndex = req.PaginationConfig.ZeroBasedIndex
	}
	applyPaginationVars := shouldApplyPaginationVars(req)
	if applyPaginationVars && validationSchema != nil {
		pageValue := paginationPageNumber(pagVars)
		paginationValidationErrors := utils.ValidateResolvedParams(validationSchema, map[string]utils.ResolvedInputValue{
			"limit":  {Value: strconv.Itoa(pagVars.Limit), Found: true},
			"offset": {Value: strconv.Itoa(pagVars.Offset), Found: true},
			"page":   {Value: strconv.Itoa(pageValue), Found: true},
		})
		allValidationErrors = append(allValidationErrors, paginationValidationErrors...)
	}

	// Substitute template variables in URL
	if applyPaginationVars {
		var afterSkipped bool
		url, afterSkipped = substitutePaginationVarsInString(url, pagVars)
		if afterSkipped {
			url = strings.ReplaceAll(url, "{{after}}", "")
			url = strings.ReplaceAll(url, "{{cursor}}", "")
		}
	}
	// Row values are escaped for the part of the URL they land in, so a value cannot add
	// path segments or query parameters. Values with an ENCODE transform are already escaped.
	urlPath, urlQuery, hasQuery := strings.Cut(url, "?")
	urlPath, urlRes, err := utils.SubstituteEndpointString(urlPath, req, subOpts, urlValueEscaper(subOpts.TransformMap, escapeURLPathValue))
	if err != nil {
		return nil, err
	}
	allValidationErrors = append(allValidationErrors, urlRes.ValidationErrors...)
	url = urlPath
	if hasQuery {
		urlQuery, urlRes, _ = utils.SubstituteEndpointString(urlQuery, req, subOpts, urlValueEscaper(subOpts.TransformMap, escapeURLQueryValue))
		allValidationErrors = append(allValidationErrors, urlRes.ValidationErrors...)
		url += "?" + urlQuery
	}

	// Build query parameters
	queryParams := make(map[string]string)
	if queryMap, ok := actionConfig["query"].(map[string]interface{}); ok {
		for k, v := range queryMap {
			if vStr, ok := v.(string); ok {
				if applyPaginationVars {
					var skipParam bool
					vStr, skipParam = substitutePaginationVarsInString(vStr, pagVars)
					if skipParam {
						continue
					}
				}
				substituted, res, _ := utils.SubstituteEndpointString(vStr, req, subOpts, urlValueEscaper(subOpts.TransformMap, escapeURLQueryValue))
				allValidationErrors = append(allValidationErrors, res.ValidationErrors...)
				if substituted != "" && res.AllReplaced && !strings.Contains(substituted, "{{") {
					queryParams[k] = substituted
				}
			}
		}
	}

	paginationStrategy, paginationErr := e.determinePaginationStrategy(ctx, actionConfig, req.PaginationConfig)
	if paginationErr != nil {
		return nil, fmt.Errorf("failed to determine pagination strategy: %w", paginationErr)
	}
	if applyPaginationVars && paginationStrategy != nil {
		paginationStrategy.ApplyPagination(queryParams, offset, limit)
	}

	// Build headers
	headers := make(map[string]string)
	if headerMap, ok := actionConfig["headers"].(map[string]interface{}); ok {
		for k, v := range headerMap {
			if vStr, ok := v.(string); ok {
				substituted, res := utils.SubstituteString(vStr, req, subOpts)
				allValidationErrors = append(allValidationErrors, res.ValidationErrors...)
				headers[k] = substituted
			}
		}
	}

	// Build body - handle both map and array of maps
	var bodyBytes []byte
	if actionConfig["body"] != nil {
		var substitutedBody interface{}
		emptyBody := []byte("{}")

		switch body := actionConfig["body"].(type) {
		case map[string]interface{}:
			if applyPaginationVars {
				body = substitutePaginationVarsInMap(body, pagVars)
			}
			var bodyRes utils.SubstitutionResult
			substitutedBody, bodyRes = utils.SubstituteMap(body, req, subOpts)
			allValidationErrors = append(allValidationErrors, bodyRes.ValidationErrors...)
		case []interface{}:
			emptyBody = []byte("[]")
			if applyPaginationVars {
				body = substitutePaginationVarsInArray(body, pagVars)
			}
			var bodyRes utils.SubstitutionResult
			substitutedBody, bodyRes = utils.SubstituteArray(body, req, subOpts)
			allValidationErrors = append(allValidationErrors, bodyRes.ValidationErrors...)
		default:
			substitutedBody = body
		}

		// A filter wrapper such as {"mode":"SMART","content":[...]} whose content is empty is
		// dropped whole; a bare {"mode":"SMART"} makes providers like AI Ark answer 400.
		substitutedBody = utils.PruneRequestBody(substitutedBody, true)
		if actionRegistry != nil && actionRegistry.ActionKey == "intercom-search-contacts" && !normalizeIntercomSearchBody(substitutedBody) {
			allValidationErrors = append(allValidationErrors, "Intercom search needs a JSON query with field, operator and value, or AND/OR with a list of queries.")
		}
		if actionRegistry != nil && actionRegistry.ActionKey == "attio-add-list-entry" {
			keepAttioEntryValues(substitutedBody)
		}
		substitutedBody = sanitizeSheetsWriteBody(url, substitutedBody)
		substitutedBody = applySlackFields(url, substitutedBody, req, e.config.FrontendURL)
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
		uniqueDependsErrors := e.uniqueStrings(dependsValidationErrors)
		return nil, &utils.ValidationError{
			Message: "condition_not_met",
			Errors:  uniqueDependsErrors,
		}
	}

	// Return validation error if any (before auth injection)
	if len(allValidationErrors) > 0 {
		uniqueErrors := e.uniqueStrings(allValidationErrors)
		return nil, utils.NewValidationError(uniqueErrors)
	}

	var packageID string
	if actionRegistry != nil {
		packageID = actionRegistry.PackageID
	}

	// Use HTTPHelper to build the request with pre-substituted values
	// Processor engine uses string concatenation for query params (not url.Parse)
	httpReq, err := e.httpHelper.BuildHTTPRequest(ctx, utils.BuildHTTPRequestOptions{
		PackageID:         packageID,
		URL:               url,
		Method:            method,
		QueryParams:       queryParams,
		Headers:           headers,
		BodyBytes:         bodyBytes,
		AuthConfig:        authConfig,
		AuthCredentials:   authCredentials,
		UseURLParse:       false,
		QueryEscapeValues: false,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to build HTTP request: %w", err)
	}

	return httpReq, nil
}

// uniqueStrings returns a deduplicated slice of strings
func (e *Engine) uniqueStrings(strs []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(strs))
	for _, s := range strs {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
}

// applyParameterTransforms applies transform operations defined in parameter schema to a value
// Returns the transformed value
func (e *Engine) applyParameterTransforms(value interface{}, param map[string]interface{}) interface{} {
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

// validateValueMustExist checks if a required value exists and returns NotFoundResult if validation fails
// Returns nil if validation passes or valueMustExist is not set
func (e *Engine) validateValueMustExist(ctx context.Context, value interface{}, param map[string]interface{}, logFields map[string]any, metadata map[string]any) (*utils.ExecutionResult, error) {
	if param == nil || param["valueMustExist"] != true {
		return nil, nil // Validation not required
	}

	if !isEmptyValue(value) {
		return nil, nil // Validation passed
	}

	// Value is required but missing/empty
	e.logger.WithFields(ctx, logFields).Warn("Required value is missing or empty")

	return utils.NewNotFoundResult(
		fmt.Errorf("required value not found"),
		metadata,
	), nil
}

// processAPIResponse processes the API response and extracts output values
func (e *Engine) processAPIResponse(ctx context.Context, req *utils.ExecutionRequest, responseBody []byte, fromCache bool, actionRegistry *entities.ActionRegistry, waterfallTemplate *entities.WaterfallTemplate) (*utils.ExecutionResult, error) {
	rawResponseStr := string(responseBody)

	// Get action ID and waterfall info for credit tracking
	actionID := ""
	waterfallTemplateID := ""
	if req.Node.ColumnConfig != nil {
		actionID = req.Node.ColumnConfig.ActionID
		waterfallTemplateID = req.Node.ColumnConfig.WaterfallTemplateID
	}
	isWaterfallProvider := waterfallTemplateID != "" && actionID != ""
	richAPIVerified := req.UsesOwnRichAPIAccount
	hostedWorkEmail := e.isHostedWorkEmailProvider(isWaterfallProvider, waterfallTemplate)

	creditsConsumed := e.getSuccessCredits(isWaterfallProvider, fromCache, richAPIVerified, waterfallTemplate, actionRegistry)
	responseMetadata := map[string]any{
		"source":           "processor_api",
		"from_cache":       fromCache,
		"raw_response":     rawResponseStr,
		"credits_consumed": creditsConsumed,
	}
	if req.UsesOwnRichAPIAccount {
		responseMetadata["own_richapi_account"] = true
	}

	workEmailMiss := func(err error) (*utils.ExecutionResult, error) {
		responseMetadata["credits_consumed"] = 0
		if e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
			reserved := e.getCreditsToCharge(true, false, richAPIVerified, waterfallTemplate, actionRegistry)
			e.sendCreditMessage(ctx, req, "fail", reserved, actionID)
		}
		return utils.NewNotFoundResult(err, responseMetadata), nil
	}

	if isWaterfallProvider {
		e.logger.WithFields(ctx, map[string]any{
			"waterfall_template_id": waterfallTemplateID,
			"credits_consumed":      creditsConsumed,
			"from_cache":            fromCache,
		}).Debug("Calculated waterfall provider charge")
	} else {
		e.logger.WithFields(ctx, map[string]any{
			"action_id":        actionID,
			"credits_consumed": creditsConsumed,
			"from_cache":       fromCache,
		}).Debug("Using action registry pricing for credit deduction")
	}

	// Parse response as JSON
	var responseJSON interface{}
	if err := json.Unmarshal(responseBody, &responseJSON); err != nil {
		if hostedWorkEmail {
			return workEmailMiss(fmt.Errorf("invalid work email response: %w", err))
		}
		// Not JSON, return as string
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"column_id": req.Node.ID,
		}).Warn("API response is not JSON, returning as string")

		// Send commit message (successful response)
		if !req.SkipCreditDeduction {
			e.sendCreditMessage(ctx, req, "success", creditsConsumed, actionID)
		}

		return utils.NewCompletedResult(rawResponseStr, responseMetadata), nil
	}

	var nextCursor string
	if req.PaginationConfig != nil && req.PaginationConfig.Type == "cursor" {
		var err error
		nextCursor, err = e.extractNextCursor(ctx, responseJSON, req.PaginationConfig)
		if err != nil {
			e.logger.WithError(ctx, err).Warn("Error extracting next cursor")
		}
	}

	// Check if response contains an error object indicating "not found"
	// Handles cases where HTTP status is 200 but body has error info: {error: {data: "Not Found!", status: 404}}
	// Some actions set skip_not_found_check: true in their actionConfig to opt out of this heuristic.
	skipNotFoundCheck := false
	if actionRegistry.ActionConfig != nil && *actionRegistry.ActionConfig != "" {
		var ac map[string]any
		if json.Unmarshal([]byte(*actionRegistry.ActionConfig), &ac) == nil {
			skipNotFoundCheck = utils.GetBoolFromMap(ac, "skipNotFoundCheck", false)
		}
	}
	if !skipNotFoundCheck && e.isNotFoundInResponseBody(responseJSON) {
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"column_id": req.Node.ID,
		}).Info("API response body contains 'not found' indicator")

		notFoundErr := fmt.Errorf("API response indicates not found: %s", rawResponseStr)
		if hostedWorkEmail {
			return workEmailMiss(notFoundErr)
		}

		creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, fromCache, richAPIVerified, waterfallTemplate, actionRegistry)
		if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
			e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
		}

		return utils.NewNotFoundResult(
			notFoundErr,
			map[string]any{
				"source":       "processor_api",
				"raw_response": rawResponseStr,
			},
		), nil
	}

	// A 2xx body can still say it failed: Slack-style {"ok":false,...}, or an action that
	// lists bodies it treats as failure (HeyReach answers 0 when it added no leads).
	failMsg, failDetail := "", ""
	if body, isMap := responseJSON.(map[string]any); isMap {
		label := "Provider"
		if strings.HasPrefix(actionRegistry.ActionKey, "slack-") {
			label = "Slack"
		}
		if msg, detail, failed := data.ProviderFailureMessage(label, body); failed {
			failMsg, failDetail = msg, detail
			if label != "Slack" {
				// Only the user's own Slack text is shown as is. Other providers may run on a
				// platform key, so their text stays internal and goes through the converter.
				failMsg = "provider returned an error: " + strings.TrimPrefix(strings.TrimPrefix(msg, data.ProviderFailurePrefix), "Provider error: ")
			}
		}
	}
	if failMsg == "" && actionRegistry.ActionConfig != nil && *actionRegistry.ActionConfig != "" {
		var ac map[string]any
		if json.Unmarshal([]byte(*actionRegistry.ActionConfig), &ac) == nil {
			if bad, isList := ac["failIfBodyEquals"].([]any); isList {
				got := strings.Trim(strings.TrimSpace(rawResponseStr), `"'`)
				got = strings.TrimSpace(got)
				for _, b := range bad {
					if s, isStr := b.(string); isStr && s == got {
						text := utils.GetStringFromMap(ac, "failIfBodyEqualsMessage", "")
						if text == "" {
							text = fmt.Sprintf("The provider returned %s, which means nothing was done", got)
						}
						failMsg = data.ProviderFailurePrefix + text
						break
					}
				}
			}
		}
	}
	if failMsg != "" {
		if failDetail != "" {
			e.logger.WithFields(ctx, map[string]any{
				"row_id": req.RowId, "column_id": req.Node.ID, "detail": failDetail,
			}).Warn("Provider reported failure in a 2xx body")
		}
		providerErr := errors.New(failMsg)
		if hostedWorkEmail {
			return workEmailMiss(providerErr)
		}
		creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, fromCache, richAPIVerified, waterfallTemplate, actionRegistry)
		if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
			e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
		}
		return utils.NewFailedResult(providerErr), nil
	}

	if actionRegistry.ActionKey == "slack-list-channel-members" && nextCursor == "" {
		if members, ok := utils.ExtractValueWithJSONPath(responseJSON, "$.members").([]any); ok && len(members) == 0 {
			responseMetadata["list_exhausted"] = true
			return utils.NewNotFoundResult(nil, responseMetadata), nil
		}
	}

	// Parse output parameter schema from action registry
	var outputParams []map[string]interface{}
	if err := json.Unmarshal([]byte(actionRegistry.OutputParameterSchema), &outputParams); err != nil {
		e.logger.WithError(ctx, err).Error("Failed to parse output parameter schema")
		if hostedWorkEmail {
			return workEmailMiss(fmt.Errorf("invalid work email output schema: %w", err))
		}

		// Send commit message (successful response)
		if !req.SkipCreditDeduction {
			e.sendCreditMessage(ctx, req, "success", creditsConsumed, actionID)
		}

		// Return full response if can't parse schema
		return utils.NewCompletedResult(responseJSON, responseMetadata), nil
	}

	// Extract field using output_mapping and JSONPath
	// The output_mapping contains keys like {"email": "uuid"} where:
	// - "email" is the field name to look up in the action registry's output parameters
	// - "uuid" is the target column ID (not used for extraction, only for mapping during clone)
	// During runtime, we use the key to find the corresponding outputPath in the action registry
	//
	// IMPORTANT: Determine if this is a parent column with children or a regular column
	// - Parent column: has action_id (makes API call) AND has output_mapping (has child columns)
	// - Child column: has parent_column_id (doesn't make API call, parent already did)
	// - Regular column: has action_id but no child columns
	//
	// Parent columns should ALWAYS store the full JSON response, regardless of output_mapping count
	// Child columns should extract their specific field from the parent's response
	var extractedValue interface{}
	var extractionAttempted bool
	var isParentColumn bool

	// Check ActionOutputFields from waterfall template (PRIORITY EXTRACTION for waterfall providers)
	if waterfallTemplate != nil && waterfallTemplate.ActionOutputFields != "" && actionID != "" {
		var actionOutputFields map[string]string
		if err := json.Unmarshal([]byte(waterfallTemplate.ActionOutputFields), &actionOutputFields); err == nil {
			if outputKey, ok := actionOutputFields[actionID]; ok && outputKey != "" {
				extractionAttempted = true
				e.logger.WithFields(ctx, map[string]any{
					"action_id":  actionID,
					"output_key": outputKey,
				}).Debug("Attempting to extract value based on waterfall ActionOutputFields")

				// Find matching output parameter in schema
				var matchedParam map[string]interface{}
				for _, param := range outputParams {
					if utils.GetString(param, "name") == outputKey {
						matchedParam = param
						jsonPath := utils.GetString(param, "outputPath")
						if jsonPath != "" {
							path, err := jp.ParseString(jsonPath)
							if err != nil {
								e.logger.WithError(ctx, err).Warn("Failed to parse JSONPath from ActionOutputFields")
							} else {
								results := path.Get(responseJSON)
								if len(results) > 0 {
									extractedValue = results[0]
								}
							}
						}
						break
					}
				}

				// Apply transforms if defined in parameter schema
				extractedValue = e.applyParameterTransforms(extractedValue, matchedParam)

				if !hostedWorkEmail {
					// Check if value is required but missing/empty
					if result, err := e.validateValueMustExist(ctx, extractedValue, matchedParam,
						map[string]any{
							"action_id":  actionID,
							"output_key": outputKey,
						},
						map[string]any{
							"source":     "waterfall_provider",
							"action_id":  actionID,
							"output_key": outputKey,
						},
					); result != nil {
						return result, err
					}
				}
			}
		} else {
			e.logger.WithError(ctx, err).Warn("Failed to parse ActionOutputFields")
		}
	}

	if hostedWorkEmail {
		email, ok := extractedValue.(string)
		if !ok || formatters.ValidateEmail(email) != nil {
			return workEmailMiss(errors.New("valid work email not found in provider response"))
		}
	}

	if !hostedWorkEmail && req.Node.ColumnConfig != nil && req.Node.ColumnConfig.OutputMapping != nil {
		outputMappingCount := len(req.Node.ColumnConfig.OutputMapping)

		// Check if this is a parent column (has action_id and has children via output_mapping)
		// For parent columns, we ALWAYS store the full JSON response
		hasActionID := req.Node.ColumnConfig.ActionID != ""
		isParentColumn = hasActionID && outputMappingCount > 0
		isDeferredMultiOutputParent := isProcessorMultiOutputRegistryAction(actionRegistry)

		// Check if this is a child column (has parent_column_id, meaning it doesn't make API calls)
		isChildColumn := req.Node.ParentColumnID != nil && *req.Node.ParentColumnID != ""

		if isParentColumn && !isChildColumn && !isDeferredMultiOutputParent {
			// This is a parent column with child columns
			// Store the full JSON response in parent AND extract all child values
			e.logger.WithFields(ctx, map[string]any{
				"row_id":               req.RowId,
				"column_id":            req.Node.ID,
				"output_mapping_count": outputMappingCount,
			}).Debug("Parent column with child outputs - storing full JSON response and extracting child values")
			extractedValue = responseJSON
			extractionAttempted = true

			// Resolve source row index once (shared by all cross-table children in this execution).
			sourceRowIndex := -1 // -1 = not yet resolved
			// Extract and bulk save child column values
			childCells := make([]entities.CellData, 0, outputMappingCount)
			for outputKey, rawChildRef := range req.Node.ColumnConfig.OutputMapping {
				// Resolve cross-table ref if present
				childColumnID := rawChildRef
				var targetTableID string
				if ref, ok := utils.ParseCrossTableRef(rawChildRef); ok {
					childColumnID = ref.ColumnID
					targetTableID = ref.TableInstanceID
				}

				// Extract value for this child column using JSONPath
				var childValue interface{}
				var matchedParam map[string]interface{}

				for _, param := range outputParams {
					paramName := utils.GetString(param, "name")
					if paramName == outputKey {
						matchedParam = param
						jsonPath := utils.GetString(param, "outputPath")
						if jsonPath != "" {
							path, err := jp.ParseString(jsonPath)
							if err != nil {
								e.logger.WithError(ctx, err).WithFields(map[string]any{
									"json_path":       jsonPath,
									"output_key":      outputKey,
									"child_column_id": childColumnID,
								}).Warn("Failed to parse JSONPath for child column, skipping")
								continue
							}

							results := path.Get(responseJSON)
							if len(results) > 0 {

								outputType := utils.GetString(param, "type")
								if outputType == "array" {
									// For array type, return all results
									childValue = results
								} else {
									childValue = results[0]
								}

								e.logger.WithFields(ctx, map[string]any{
									"output_key":      outputKey,
									"json_path":       jsonPath,
									"child_column_id": childColumnID,
									"extracted_value": childValue,
								}).Debug("Extracted child column value using JSONPath")
							}
						}
						break
					}
				}

				// Apply transforms if defined in parameter schema
				childValue = e.applyParameterTransforms(childValue, matchedParam)

				// Check if value is required but missing/empty
				if result, err := e.validateValueMustExist(ctx, childValue, matchedParam,
					map[string]any{
						"child_column_id": childColumnID,
						"output_key":      outputKey,
					},
					map[string]any{
						"source":       "processor_api",
						"output_key":   outputKey,
						"child_column": childColumnID,
					},
				); result != nil {
					return result, err
				}

				// Resolve target row. Same-table uses req.RowId; cross-table resolves the
				// source row's absolute position so single-row triggers write to the correct
				// target row and missing target rows are auto-created 1:1.
				targetRowID := req.RowId
				if targetTableID != "" {
					resolvedRowID, resolveErr := e.resolveCrossTableTargetRow(ctx, req, targetTableID, childColumnID, &sourceRowIndex)
					if errors.Is(resolveErr, data.ErrCrossTableRefOutOfScope) {
						return utils.NewFailedResult(fmt.Errorf("output %q: %w", outputKey, resolveErr)), nil
					}
					if resolveErr != nil {
						e.logger.WithError(ctx, resolveErr).WithFields(map[string]any{
							"target_table_id": targetTableID,
							"child_column_id": childColumnID,
						}).Warn("Failed to resolve cross-table row for output, skipping child")
						continue
					}
					targetRowID = resolvedRowID
				}

				// Create CellData for this child column
				childCell := entities.CellData{
					RowID:                 targetRowID,
					ColumnID:              childColumnID,
					JobID:                 req.JobID,
					ProcessingStatus:      entities.CellStatusCompleted,
					WaterfallExecutionLog: "[]",
				}

				// Set the value in the cell using the helper function
				if err := data.SetValueInCell(&childCell, childValue); err != nil {
					e.logger.WithError(ctx, err).WithFields(map[string]any{
						"child_column_id": childColumnID,
						"output_key":      outputKey,
					}).Warn("Failed to set value in child cell, skipping")
					continue
				}

				childCells = append(childCells, childCell)
			}

			// Bulk insert/update all child cells in a single DB operation
			if len(childCells) > 0 {
				if err := e.dataManager.BulkUpsertCells(ctx, childCells); err != nil {
					e.logger.WithError(ctx, err).WithFields(map[string]any{
						"parent_column_id": req.Node.ID,
						"child_count":      len(childCells),
					}).Error("Failed to bulk upsert child column values")
					// Don't fail the parent column execution, log and continue
				} else {
					e.logger.WithFields(ctx, map[string]any{
						"parent_column_id": req.Node.ID,
						"child_count":      len(childCells),
					}).Info("Successfully bulk saved child column values")

					// Update LRU cache with child values to avoid DB calls during child column execution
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
		} else if isParentColumn && !isChildColumn && isDeferredMultiOutputParent {
			e.logger.WithFields(ctx, map[string]any{
				"row_id":    req.RowId,
				"column_id": req.Node.ID,
				"action_id": actionID,
			}).Debug("Skipping eager child extraction for processor multi-output parent; row executor will expand children")
			extractedValue = responseJSON
			extractionAttempted = true
		} else {
			// This is either:
			// 1. A child column (has parent_column_id) - should not execute in processor engine
			// 2. A regular column with output_mapping but no children
			// Extract the specific field for this column
			for outputKey := range req.Node.ColumnConfig.OutputMapping {
				extractionAttempted = true
				// Find matching output parameter in schema using the outputKey
				for _, param := range outputParams {
					paramName := utils.GetString(param, "name")
					if paramName == outputKey {
						// Get JSONPath from outputPath field
						jsonPath := utils.GetString(param, "outputPath")
						if jsonPath != "" {
							// Use ojg/jp library to extract value
							path, err := jp.ParseString(jsonPath)
							if err != nil {
								e.logger.WithError(ctx, err).WithFields(map[string]any{
									"json_path":  jsonPath,
									"output_key": outputKey,
								}).Error("Failed to parse JSONPath")
								continue
							}

							results := path.Get(responseJSON)
							if len(results) > 0 {
								extractedValue = results[0]
								e.logger.WithFields(ctx, map[string]any{
									"output_key":      outputKey,
									"json_path":       jsonPath,
									"extracted_value": extractedValue,
								}).Debug("Extracted value using JSONPath from output_mapping key")
								break
							}
						}
					}
				}
				// Only process first (and only) output mapping entry
				break
			}
		}
	}

	// Multi-output waterfall provider: extract child column values
	// Waterfall providers have ParentColumnID (pointing to waterfall parent) AND may have output_mapping
	// for populating shared child columns. We extract children here without changing extractedValue
	// (which holds the scalar from ActionOutputFields for the COALESCE formula).
	if req.Node.ParentColumnID != nil && *req.Node.ParentColumnID != "" &&
		req.Node.ColumnConfig != nil &&
		req.Node.ColumnConfig.WaterfallTemplateID != "" &&
		req.Node.ColumnConfig.OutputMapping != nil &&
		len(req.Node.ColumnConfig.OutputMapping) > 0 {

		e.logger.WithFields(ctx, map[string]any{
			"row_id":               req.RowId,
			"column_id":            req.Node.ID,
			"output_mapping_count": len(req.Node.ColumnConfig.OutputMapping),
		}).Debug("Multi-output waterfall provider - extracting child column values")

		waterfallSourceRowIndex := -1 // lazy-resolved once, reused across all waterfall children
		childCells := make([]entities.CellData, 0, len(req.Node.ColumnConfig.OutputMapping))
		for outputKey, rawChildRef := range req.Node.ColumnConfig.OutputMapping {
			// Resolve cross-table ref if present
			childColumnID := rawChildRef
			var targetTableID string
			if ref, ok := utils.ParseCrossTableRef(rawChildRef); ok {
				childColumnID = ref.ColumnID
				targetTableID = ref.TableInstanceID
			}

			var childValue interface{}
			var matchedParam map[string]interface{}

			for _, param := range outputParams {
				paramName := utils.GetString(param, "name")
				if paramName == outputKey {
					matchedParam = param
					jsonPath := utils.GetString(param, "outputPath")
					if jsonPath != "" {
						path, err := jp.ParseString(jsonPath)
						if err != nil {
							e.logger.WithError(ctx, err).WithFields(map[string]any{
								"json_path":       jsonPath,
								"output_key":      outputKey,
								"child_column_id": childColumnID,
							}).Warn("Failed to parse JSONPath for waterfall child column, skipping")
							continue
						}

						results := path.Get(responseJSON)
						if len(results) > 0 {
							outputType := utils.GetString(param, "type")
							if outputType == "array" {
								childValue = results
							} else {
								childValue = results[0]
							}

							e.logger.WithFields(ctx, map[string]any{
								"output_key":      outputKey,
								"json_path":       jsonPath,
								"child_column_id": childColumnID,
								"extracted_value": childValue,
							}).Debug("Extracted waterfall child column value using JSONPath")
						}
					}
					break
				}
			}

			// Apply transforms if defined in parameter schema
			childValue = e.applyParameterTransforms(childValue, matchedParam)

			// Resolve target row. Same-table uses req.RowId; cross-table resolves the
			// source row's absolute position so single-row triggers write to the correct
			// target row and missing target rows are auto-created 1:1.
			targetRowID := req.RowId
			if targetTableID != "" {
				resolvedRowID, resolveErr := e.resolveCrossTableTargetRow(ctx, req, targetTableID, childColumnID, &waterfallSourceRowIndex)
				if errors.Is(resolveErr, data.ErrCrossTableRefOutOfScope) {
					return utils.NewFailedResult(fmt.Errorf("output %q: %w", outputKey, resolveErr)), nil
				}
				if resolveErr != nil {
					e.logger.WithError(ctx, resolveErr).WithFields(map[string]any{
						"target_table_id": targetTableID,
						"child_column_id": childColumnID,
					}).Warn("Failed to resolve cross-table row for waterfall output, skipping")
					continue
				}
				targetRowID = resolvedRowID
			}

			// Create CellData for this child column
			childCell := entities.CellData{
				RowID:                 targetRowID,
				ColumnID:              childColumnID,
				JobID:                 req.JobID,
				ProcessingStatus:      entities.CellStatusCompleted,
				WaterfallExecutionLog: "[]",
			}

			if err := data.SetValueInCell(&childCell, childValue); err != nil {
				e.logger.WithError(ctx, err).WithFields(map[string]any{
					"child_column_id": childColumnID,
					"output_key":      outputKey,
				}).Warn("Failed to set value in waterfall child cell, skipping")
				continue
			}

			childCells = append(childCells, childCell)
		}

		// Bulk insert/update all child cells
		if len(childCells) > 0 {
			if err := e.dataManager.BulkUpsertCells(ctx, childCells); err != nil {
				e.logger.WithError(ctx, err).WithFields(map[string]any{
					"provider_column_id": req.Node.ID,
					"child_count":        len(childCells),
				}).Error("Failed to bulk upsert waterfall child column values")
			} else {
				e.logger.WithFields(ctx, map[string]any{
					"provider_column_id": req.Node.ID,
					"child_count":        len(childCells),
				}).Info("Successfully bulk saved waterfall child column values")

				// Update LRU cache with child values
				for i := range childCells {
					req.LRUCacheManager.SetColumnCache(req.RowId, childCells[i].ColumnID, &entities.ColumnCacheEntry{
						CellData: &childCells[i],
					})
				}
			}
		}
	}

	// If extraction was attempted but value is null/empty/invalid, return not_found
	// Skip this check for parent columns - they should always store the full JSON response
	if extractionAttempted && !isParentColumn && (extractedValue == nil || extractedValue == "" || isEmptyValue(extractedValue)) {
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"column_id": req.Node.ID,
		}).Warn("Extracted value is null, empty, or invalid")

		// Send cancel message (extracted value not found)
		// Only cancel if it's a regular processor OR the last waterfall provider
		if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
			creditsToCancel := e.getCreditsToCharge(isWaterfallProvider, fromCache, richAPIVerified, waterfallTemplate, actionRegistry)
			e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
		} else {
			e.logger.WithFields(ctx, map[string]any{
				"action_id": actionID,
				"is_last":   false,
			}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
		}

		return utils.NewNotFoundResult(
			fmt.Errorf("extracted value not found or invalid in API response"),
			map[string]any{
				"source":           "processor_api",
				"from_cache":       fromCache,
				"raw_response":     rawResponseStr,
				"credits_consumed": creditsConsumed,
			},
		), nil
	}

	// If no extraction was attempted (no output_mapping), return full response
	if extractedValue == nil {
		extractedValue = responseJSON
	}

	e.logger.WithFields(ctx, map[string]any{
		"row_id":           req.RowId,
		"column_id":        req.Node.ID,
		"from_cache":       fromCache,
		"response_len":     len(responseBody),
		"credits_consumed": creditsConsumed,
	}).Debug("Processed API response with credits")

	// Send commit message (successful extraction)
	if !req.SkipCreditDeduction {
		e.sendCreditMessage(ctx, req, "success", creditsConsumed, actionID)
	}

	if nextCursor != "" {
		responseMetadata["next_cursor"] = nextCursor
	}
	result := utils.NewCompletedResult(extractedValue, responseMetadata)
	if actionRegistry.ActionKey == "salesforce-soql-query" {
		if done, ok := utils.ExtractValueWithJSONPath(responseJSON, "$.data.done").(bool); ok && !done {
			result.Error = fmt.Errorf("Partial Salesforce import. The first response was saved. Narrow the SOQL query to retrieve the remaining records.") //nolint:staticcheck // user-facing message
		}
	}
	return result, nil
}

// isNotFoundInResponseBody checks if the response body contains "not found" indicators
// It recursively searches for status 404 or "not found" text patterns anywhere in the response
func (e *Engine) isNotFoundInResponseBody(responseJSON interface{}) bool {
	return e.searchNotFoundInValue(responseJSON)
}

// searchNotFoundInValue recursively searches a value for "not found" indicators
func (e *Engine) searchNotFoundInValue(val interface{}) bool {
	switch v := val.(type) {
	case map[string]interface{}:
		// Check if this map has a status field with 404
		if status, hasStatus := v["status"]; hasStatus {
			switch s := status.(type) {
			case float64:
				if int(s) == 404 {
					return true
				}
			case int:
				if s == 404 {
					return true
				}
			case string:
				if s == "404" {
					return true
				}
			}
		}

		// Check all string values in this map for "not found" patterns
		for _, fieldVal := range v {
			if str, isStr := fieldVal.(string); isStr {
				lowerStr := strings.ToLower(str)
				if lowerStr == "not_found" ||
					lowerStr == "not found" || lowerStr == "no mobile number found" ||
					strings.Contains(lowerStr, "not found") && len(str) < 100 {
					return true
				}
			}
			// Recursively check nested objects
			if e.searchNotFoundInValue(fieldVal) {
				return true
			}
		}

	case []interface{}:
		// Recursively check array elements
		for _, item := range v {
			if e.searchNotFoundInValue(item) {
				return true
			}
		}
	}

	return false
}

// CacheHitCreditDivisor applies a 50% discount (half credit) when an enrichment
// result is served from cache instead of a live API call. Credits are stored as
// int milicredits (1 credit = 1000 milicredits); integer division by 2 preserves
// precision for all even milicredit values without rounding.
const CacheHitCreditDivisor = 2

// richAPIPackageKey is the ActionPackage.PackageKey identifying the real RichAPI
// enrichment package that ActionRegistry rows actually execute through in production
// (displayName "Rich Api", isSystemPackage: true). This is NOT the "richapi" package
// key seeded by db/seeds/0004_action_packages.sql (Phase 3)
// — that one is only the user-facing "connect your own RichAPI key" entry in the
// Integrations tab and has zero ActionRegistry rows, so gating on it here would never
// match a real enrichment call.
const richAPIPackageKey = "texau-v3-package"

// extractCreditsFromPricing extracts credits.basic from PricingConfig JSON.
// When fromCache is true, the returned amount is halved to reflect the
// enrichment-cache discount (50%). When richAPIVerified is true, TexAu charges
// nothing — RichAPI itself bills the user's own key directly for the call.
func (e *Engine) extractCreditsFromPricing(pricingConfigJSON string, fromCache bool, richAPIVerified bool) int {
	if richAPIVerified {
		return 0
	}
	base := engines.ParsePricingCredits(pricingConfigJSON).Basic
	if fromCache {
		base = base / CacheHitCreditDivisor
	}
	return base
}

func (e *Engine) isHostedWorkEmailProvider(isWaterfallProvider bool, waterfallTemplate *entities.WaterfallTemplate) bool {
	return isWaterfallProvider && e.config != nil && e.config.Features.PlatformProvidersEnabled &&
		waterfallTemplate != nil && waterfallTemplate.TemplateKey == "work-email-finder"
}

// getSuccessCredits uses the winning action's price for the hosted work-email waterfall.
func (e *Engine) getSuccessCredits(isWaterfallProvider, fromCache, richAPIVerified bool, waterfallTemplate *entities.WaterfallTemplate, actionRegistry *entities.ActionRegistry) int {
	if e.isHostedWorkEmailProvider(isWaterfallProvider, waterfallTemplate) {
		return e.getCreditsToCharge(false, fromCache, richAPIVerified, nil, actionRegistry)
	}
	return e.getCreditsToCharge(isWaterfallProvider, fromCache, richAPIVerified, waterfallTemplate, actionRegistry)
}

// getCreditsToCharge determines the correct credits to charge based on whether it's a waterfall or regular processor.
// For waterfall providers: uses waterfallTemplate.CreditCostEstimate.
// For regular processors: uses actionRegistry.PricingConfig.
// When fromCache is true, the amount is halved (50% enrichment-cache discount).
// When richAPIVerified is true, TexAu charges nothing — RichAPI itself bills the
// user's own key directly for the call.
func (e *Engine) getCreditsToCharge(isWaterfallProvider bool, fromCache bool, richAPIVerified bool, waterfallTemplate *entities.WaterfallTemplate, actionRegistry *entities.ActionRegistry) int {
	if richAPIVerified {
		return 0
	}

	var base int
	if isWaterfallProvider && waterfallTemplate != nil && waterfallTemplate.CreditCostEstimate != nil {
		base = *waterfallTemplate.CreditCostEstimate
	} else {
		pricing := engines.ParsePricingCredits(actionRegistry.PricingConfig)
		if processorActionUsesPerRecordPricing(actionRegistry, pricing) {
			return 0
		}
		base = pricing.Basic
	}

	if fromCache {
		base = base / CacheHitCreditDivisor
	}
	return base
}

func processorActionUsesPerRecordPricing(actionRegistry *entities.ActionRegistry, pricing engines.PricingCredits) bool {
	if actionRegistry == nil || pricing.PerRecord <= 0 {
		return false
	}
	if actionRegistry.ActionLabels == "" || actionRegistry.ActionLabels == "{}" {
		return false
	}
	var labels map[string]interface{}
	if err := json.Unmarshal([]byte(actionRegistry.ActionLabels), &labels); err != nil {
		return false
	}
	isMultiOutput, ok := labels["isProcessorMultiOutput"].(bool)
	return ok && isMultiOutput
}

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

// executeAIColumn executes an AI column using prompt-based LLM calls
func (e *Engine) executeAIColumn(ctx context.Context, req *utils.ExecutionRequest, promptID string) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"prompt_id": promptID,
		"row_id":    req.RowId,
		"column_id": req.Node.ID,
	}).Info("Executing AI column")

	// Step 1: Validate prompt config exists and has required fields
	if req.Node.ColumnConfig.PromptConfig == nil {
		return utils.NewFailedResult(fmt.Errorf("prompt_config is required for AI columns")), nil
	}
	promptCfg := req.Node.ColumnConfig.PromptConfig
	if promptCfg.ModelID == "" {
		return utils.NewFailedResult(fmt.Errorf("model_id is required in prompt_config")), nil
	}
	if promptCfg.UserPrompt == "" {
		return utils.NewFailedResult(fmt.Errorf("user_prompt is required in prompt_config")), nil
	}

	// Step 2: Get AI model configuration from cache
	model, err := e.cacheManager.GetAIModel(ctx, promptCfg.ModelID)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to get AI model")
		return utils.NewFailedResult(fmt.Errorf("failed to get AI model: %w", err)), nil
	}

	// Step 3: Validate model is active
	if !model.IsActive {
		return utils.NewFailedResult(fmt.Errorf("AI model %s is not active", model.Name)), nil
	}

	// Step 4: Check if AI response is already cached in LRU cache
	// Uses row-level API cache (same as waterfall) - automatically cleared with ClearRowCache()
	// Cache key is rowID + promptID - if same column exists in multiple rows, each row gets cached separately
	if req.LRUCacheManager != nil {
		if cachedEntry, exists := req.LRUCacheManager.GetRowAPICache(req.RowId, promptID); exists {
			if cachedEntry.Error == nil && cachedEntry.Response != nil {
				// Get cached response as string
				var cachedResponse string
				if respBytes, ok := cachedEntry.Response.([]byte); ok {
					cachedResponse = string(respBytes)
				} else if respStr, ok := cachedEntry.Response.(string); ok {
					cachedResponse = respStr
				}

				if cachedResponse != "" {
					e.logger.WithFields(ctx, map[string]any{
						"row_id":    req.RowId,
						"prompt_id": promptID,
					}).Debug("Found cached AI response in LRU cache")

					// Handle output based on output_format setting
					var cellValue any = cachedResponse

					// For JSON output type, parse the cached response into map[string]any so
					// SetValueInCell stores it in value_json instead of value_text.
					if promptCfg.OutputType == "json" {
						var jsonResponse map[string]any
						if err := json.Unmarshal([]byte(cachedResponse), &jsonResponse); err == nil {
							cellValue = jsonResponse
						} else {
							e.logger.WithFields(ctx, map[string]any{
								"from_cache": true,
							}).Warn("Failed to parse cached AI response as JSON; storing as text")
						}
					}

					return utils.NewCompletedResult(cellValue, map[string]any{
						"source":        "ai_lru_cache",
						"prompt_id":     promptID,
						"output_format": promptCfg.OutputFormat,
						"from_cache":    true,
					}), nil
				}
			}
		}
	}

	// Step 5: Build user prompt with template variable substitution
	// AI columns don't need input parameter validation, so no Validator
	aiSubOpts := utils.SubstitutionOptions{
		InputMappingMode:           utils.InputMappingModeColumnID,
		AllowColumnMappingFallback: true,
	}
	userPrompt, _ := utils.SubstituteString(promptCfg.UserPrompt, req, aiSubOpts)

	// Step 6: Validate input character length
	maxInputChars := promptCfg.MaxInputCharacter
	if maxInputChars == 0 {
		// Use model's max input character if not specified in config
		maxInputChars = model.MaxInputCharacter
	}
	if maxInputChars > 0 && len(userPrompt) > maxInputChars {
		e.logger.WithFields(ctx, map[string]any{
			"input_length": len(userPrompt),
			"max_allowed":  maxInputChars,
		}).Error("User prompt exceeds max input character limit")

		// Return user-friendly error message that will be displayed in the UI
		return utils.NewFailedResult(fmt.Errorf(
			"AI prompt input is too large (%d characters). Maximum allowed: %d characters. "+
				"To fix: (1) Reduce input data, or (2) Increase 'max_input_character' in AI column settings",
			len(userPrompt),
			maxInputChars,
		)), nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"model_provider":    model.Provider,
		"model_key":         model.ModelKey,
		"user_prompt_len":   len(userPrompt),
		"temperature":       promptCfg.Temperature,
		"max_output_tokens": promptCfg.MaxOutputTokens,
	}).Debug("Prepared AI request")

	// Step 7: Parse temperature from string to float64
	temperature, err := strconv.ParseFloat(promptCfg.Temperature, 64)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to parse temperature")
		return utils.NewFailedResult(fmt.Errorf("invalid temperature value: %s", promptCfg.Temperature)), nil
	}

	// Step 8: Resolve API key for the AI provider.
	// Prefer the workspace's own BYOK OrganizationApiKey (ActionPackage.packageKey = model.Provider)
	// before falling back to the system TexauWorkspaceID key in Secrets Manager.
	apiKey, usedBYOK, err := e.resolveAIProviderAPIKey(ctx, req.WorkspaceID, model.Provider)
	if err != nil {
		return utils.NewFailedResult(err), nil
	}

	// Step 9: Get provider instance (create factory on-demand)
	var providerFactory ai.ProviderFactory
	if e.aiHTTPClient != nil {
		providerFactory = ai.NewProviderFactoryWithHTTPClient(e.aiHTTPClient)
	} else {
		providerFactory = ai.NewProviderFactory()
	}
	provider, err := providerFactory.GetProvider(model.Provider)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to get AI provider")
		return utils.NewFailedResult(fmt.Errorf("failed to get provider: %w", err)), nil
	}

	// Step 10: Build provider request
	maxOutputTokens := promptCfg.MaxOutputTokens
	if maxOutputTokens == 0 {
		// Use model's max output tokens if not specified in config
		maxOutputTokens = model.MaxOutputTokens
	}

	includeWorkspaceCtx := true
	if promptCfg.IncludeWorkspaceContext != nil {
		includeWorkspaceCtx = *promptCfg.IncludeWorkspaceContext
	}

	providerReq := &ai.ProviderRequest{
		SystemPrompt:    InjectWorkspaceAIContextIfEnabled(promptCfg.SystemPrompt, req.WorkspaceAIContext, includeWorkspaceCtx),
		UserPrompt:      userPrompt,
		Temperature:     temperature,
		MaxOutputTokens: maxOutputTokens,
		OutputType:      promptCfg.OutputType,
		APIKey:          apiKey,
		ModelKey:        model.ModelKey,
		UseWebSearch:    promptCfg.UseWebSearch,
	}

	// Populate Perplexity-specific fields from PromptConfig (sourced from OutputColumnFormat JSONB)
	if len(promptCfg.Tools) > 0 {
		for _, tool := range promptCfg.Tools {
			providerReq.Tools = append(providerReq.Tools, ai.ToolConfig{Type: tool.Type})
		}
	}
	if promptCfg.OutputColumnFormat != nil {
		ocf := promptCfg.OutputColumnFormat
		if ocf.ResponseFormat != nil {
			providerReq.ResponseFormat = &ai.ResponseFormatConfig{
				Type: ocf.ResponseFormat.Type,
			}
			if ocf.ResponseFormat.JSONSchema != nil {
				providerReq.ResponseFormat.JSONSchema = &ai.JSONSchemaConfig{
					Name:   ocf.ResponseFormat.JSONSchema.Name,
					Schema: ocf.ResponseFormat.JSONSchema.Schema,
				}
			}
		}
	}
	if len(promptCfg.SearchDomainFilter) > 0 && len(providerReq.SearchDomainFilter) == 0 {
		providerReq.SearchDomainFilter = promptCfg.SearchDomainFilter
	}
	if promptCfg.SearchRecencyFilter != "" && providerReq.SearchRecencyFilter == "" {
		providerReq.SearchRecencyFilter = promptCfg.SearchRecencyFilter
	}

	// Calculate credit cost: BYOK AI runs cost 0 TexAu credits (including web search);
	// otherwise base model cost + 1 extra credit in milicredits if use_web_search is enabled.
	creditCost := 0
	hasWebSearch := promptCfg.UseWebSearch
	if !usedBYOK {
		creditCost = model.CreditCostEstimate
		if hasWebSearch {
			creditCost += engines.MilicreditsPerCredit
			e.logger.WithFields(ctx, map[string]any{
				"base_credits":    model.CreditCostEstimate,
				"web_search_cost": engines.MilicreditsPerCredit,
				"total_credits":   creditCost,
			}).Debug("Web search enabled: +1 credit in milicredits applied")
		}
	} else {
		e.logger.WithFields(ctx, map[string]any{
			"provider":       model.Provider,
			"workspace_id":   req.WorkspaceID,
			"use_web_search": promptCfg.UseWebSearch,
		}).Debug("BYOK AI key used: 0 TexAu credits charged")
	}

	// Web-research reachability preflight: detect unreachable/bot-blocked/parked URLs with 0 LLM calls.
	if promptCfg.UseWebSearch && !e.shouldUseMockMode(ctx, "", "", promptID, req.WorkspaceID) {
		if targetURL := extractFirstResearchURL(userPrompt); targetURL != "" {
			pf := PreflightWebResearchURL(ctx, e.httpClient, targetURL)
			if !pf.Reachable {
				if creditCost > 0 {
					e.sendCreditMessage(ctx, req, "fail", creditCost, promptID)
				}
				return utils.NewNotFoundResult(fmt.Errorf("web research preflight: %s (%s)", pf.Status, pf.Reason), map[string]any{
					"preflight_status": string(pf.Status),
					"url":              targetURL,
				}), nil
			}
			if pf.PrunedText != "" {
				pruned := pf.PrunedText
				if e.s3Uploader != nil && len(pruned) > s3OffloadThreshold {
					if ref, offloaded, s3Err := OffloadLargePayloadToS3(ctx, e.s3Uploader, req.WorkspaceID, req.TableID, req.RowId, req.Node.ID+"_preflight", pruned); s3Err == nil && offloaded {
						if b, mErr := json.Marshal(ref); mErr == nil {
							pruned = string(b)
						}
					}
				}
				providerReq.UserPrompt = providerReq.UserPrompt + "\n\n<preflight_extracted_content>\n" + pruned + "\n</preflight_extracted_content>"
			}
		}
	}

	// Step 11: Execute AI API call
	startTime := time.Now()

	// MOCK MODE CHECK for AI calls
	var resp *ai.ProviderResponse
	var aiErr error

	if e.shouldUseMockMode(ctx, "", "", promptID, req.WorkspaceID) {
		e.logger.WithFields(ctx, map[string]any{
			"provider":  model.Provider,
			"model":     model.ModelKey,
			"prompt_id": promptID,
			"mock_mode": true,
		}).Info("Mock mode enabled - generating model-specific mock AI response instead of calling API")

		// SMART MOCK: Generate model and provider-specific AI response
		mockAIData := map[string]interface{}{
			"messages": []map[string]interface{}{
				{"role": "user", "content": userPrompt},
			},
			"prompt":   userPrompt,
			"model":    model.ModelKey,
			"provider": model.Provider,
		}

		// Use model-specific generator
		mockResponse, mockErr := e.mockDataGenerator.GenerateAIResponse(model.ModelKey, model.Provider, mockAIData)
		if mockErr != nil {
			e.logger.WithError(ctx, mockErr).Error("Failed to generate mock AI data")
			aiErr = mockErr
		} else {
			resp = parseMockAIProviderResponse(model.Provider, mockResponse)

			e.logger.WithFields(ctx, map[string]any{
				"provider":         model.Provider,
				"model":            model.ModelKey,
				"mock_content_len": len(resp.Content),
				"input_tokens":     resp.InputTokens,
				"output_tokens":    resp.OutputTokens,
			}).Debug("Model-specific mock AI response generated successfully")
		}
	} else {
		// Real API call
		e.logger.WithFields(ctx, map[string]any{
			"provider":  model.Provider,
			"model":     model.ModelKey,
			"mock_mode": false,
		}).Debug("Mock mode disabled - calling real AI API")

		resp, aiErr = provider.Call(ctx, providerReq)
	}

	duration := time.Since(startTime)

	if aiErr != nil {
		// The error ends in the provider's reply, and a 401 or 403 reply can quote the key that was sent.
		e.logger.WithError(ctx, errors.New(redact.Error(aiErr.Error(), 500))).WithFields(map[string]any{
			"provider":    model.Provider,
			"model_key":   model.ModelKey,
			"duration_ms": duration.Milliseconds(),
		}).Error("AI API call failed")

		// Send cancel message for credits (includes web_search +1 if applicable)
		e.sendCreditMessage(ctx, req, "fail", creditCost, promptID)

		// Preserve raw response body even on failure so row_executor can store it.
		var failedMetadata map[string]any
		var pe *ai.ProviderError
		if errors.As(aiErr, &pe) && pe.RawResponse != "" {
			failedMetadata = map[string]any{"raw_response": pe.RawResponse}
		}

		// Check if error is due to empty content - mark as "not_found" instead of "failed"
		// This happens when search results are returned but synthesis produces no text output
		if strings.Contains(aiErr.Error(), "could not be processed") || strings.Contains(aiErr.Error(), "empty content") {
			return utils.NewNotFoundResult(fmt.Errorf("AI response returned empty content"), failedMetadata), nil
		}

		result := utils.NewFailedResult(fmt.Errorf("AI API call failed: %w", aiErr))
		result.Metadata = failedMetadata
		return result, nil
	}

	// Step 11b: Text output with placeholders such as "[Your Name]" gets one retry, then fails.
	// Runs before the cache write so a failed output is never cached.
	if promptCfg.OutputType != "json" && !e.shouldUseMockMode(ctx, "", "", promptID, req.WorkspaceID) {
		retried, stillBad, retryErr := e.retryOnAIPlaceholder(ctx, provider, providerReq, resp, promptCfg.UserPrompt, promptCfg.SystemPrompt)
		if retryErr != nil {
			e.sendCreditMessage(ctx, req, "fail", creditCost, promptID)
			return utils.NewFailedResult(fmt.Errorf("AI API call failed: %w", retryErr)), nil
		}
		resp = retried
		if stillBad {
			e.sendCreditMessage(ctx, req, "fail", creditCost, promptID)
			result := utils.NewFailedResult(errors.New(aiPlaceholderFailMsg)) //nolint:staticcheck // ST1005: user-facing cell text keeps its period
			result.Metadata = map[string]any{
				"source":        "ai_provider",
				"provider":      model.Provider,
				"model_key":     model.ModelKey,
				"prompt_id":     promptID,
				"tokens_used":   resp.TokensUsed,
				"input_tokens":  resp.InputTokens,
				"output_tokens": resp.OutputTokens,
				"raw_response":  resp.RawResponse,
			}
			return result, nil
		}
	}

	// Step 12: Store AI response in LRU cache
	// This allows reusing the same AI response if the same column appears in multiple rows
	// Uses row-level API cache (same as waterfall) - automatically cleared with ClearRowCache()
	// Cache key is rowID + promptID - each row gets its own cached response
	if resp.Content != "" && req.LRUCacheManager != nil {
		req.LRUCacheManager.SetRowAPICache(req.RowId, promptID, &entities.APIResponseCacheEntry{
			Response: resp.Content,
			Error:    nil,
		})
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"prompt_id": promptID,
		}).Debug("Cached AI response in LRU for reuse")
	}

	// Step 13: Log successful response
	e.logger.WithFields(ctx, map[string]any{
		"provider":       model.Provider,
		"model_key":      model.ModelKey,
		"tokens_used":    resp.TokensUsed,
		"input_tokens":   resp.InputTokens,
		"output_tokens":  resp.OutputTokens,
		"finish_reason":  resp.FinishReason,
		"duration_ms":    duration.Milliseconds(),
		"content_length": len(resp.Content),
	}).Info("AI API call successful")

	// Step 14: Handle output based on output_format setting
	var cellValue any = resp.Content

	// For JSON output type, parse resp.Content into map[string]any so
	// SetValueInCell stores it in value_json instead of value_text.
	if promptCfg.OutputType == "json" {
		var jsonResponse map[string]any
		if err := json.Unmarshal([]byte(resp.Content), &jsonResponse); err == nil {
			cellValue = jsonResponse
		} else {
			e.logger.WithError(ctx, err).Warn("Failed to parse AI response as JSON; storing as text")
		}
	}

	// Step 15: Send commit message for credits (includes web_search +1 if applicable)
	e.sendCreditMessage(ctx, req, "success", creditCost, promptID)

	// Step 16: Return result with metadata
	metadata := map[string]any{
		"source":           "ai_provider",
		"provider":         model.Provider,
		"model_key":        model.ModelKey,
		"prompt_id":        promptID,
		"tokens_used":      resp.TokensUsed,
		"input_tokens":     resp.InputTokens,
		"output_tokens":    resp.OutputTokens,
		"finish_reason":    resp.FinishReason,
		"credits_consumed": creditCost,
		"web_search":       hasWebSearch,
		"duration_ms":      duration.Milliseconds(),
		"raw_response":     resp.RawResponse,
	}
	if len(resp.Citations) > 0 {
		metadata["citations"] = resp.Citations
	}
	return utils.NewCompletedResult(cellValue, metadata), nil
}

// Mock mode is temporarily disabled for all workspaces.
func (e *Engine) shouldUseMockMode(_ context.Context, _, _, _, _ string) bool {
	return false
}

// shouldUseMockModeLegacy is the legacy environment variable-based mock mode logic
// It is retained for future use when mock mode is re-enabled.
//
//nolint:unused // Retained while mock mode is temporarily disabled.
func (e *Engine) shouldUseMockModeLegacy(ctx context.Context, actionID string, waterfallID string, promptID string) bool {
	strategy := strings.ToLower(e.config.MockModeStrategy)
	if strategy == "" {
		strategy = "off"
	}

	// Strategy "off" - no mocking at all
	if strategy == "off" {
		return false
	}

	// Strategy "full" - mock everything
	if strategy == "full" {
		return true
	}

	// Strategy "partial" - mock everything EXCEPT excluded IDs
	if strategy == "partial" {
		// Determine which ID to check
		var checkID string
		var listToCheck string
		var idType string

		if actionID != "" {
			checkID = actionID
			listToCheck = e.config.MockModeExcludedActionIDs
			idType = "action"
		} else if waterfallID != "" {
			checkID = waterfallID
			listToCheck = e.config.MockModeExcludedWaterfallIDs
			idType = "waterfall"
		} else if promptID != "" {
			checkID = promptID
			listToCheck = e.config.MockModeExcludedPromptIDs
			idType = "prompt"
		}

		if checkID == "" {
			// No ID to check, use mock by default
			return true
		}

		isInList := e.isInList(checkID, listToCheck)

		if isInList {
			// ID is excluded, use real API
			e.logger.WithFields(ctx, map[string]any{
				"id":       checkID,
				"type":     idType,
				"strategy": "partial",
				"reason":   "id_excluded_using_real_api",
			}).Debug("Mock mode disabled - ID is excluded, using real API")
			return false
		}

		// Not in exclusion list, use mock
		return true
	}

	// Unknown strategy, default to using mock
	e.logger.WithFields(ctx, map[string]any{
		"strategy": strategy,
		"reason":   "unknown_strategy_defaulting_to_mock",
	}).Warn("Unknown mock mode strategy, defaulting to mock")
	return true
}

// isInList checks if an ID is in a comma-separated list
func (e *Engine) isInList(id string, list string) bool {
	if list == "" || id == "" {
		return false
	}

	// Split by comma and check each item
	items := strings.Split(list, ",")
	for _, item := range items {
		if strings.TrimSpace(item) == id {
			return true
		}
	}

	return false
}

// extractRequestData extracts data from HTTP request for mock generation
func (e *Engine) extractRequestData(httpReq *http.Request, actionConfig map[string]interface{}) map[string]interface{} {
	requestData := make(map[string]interface{})

	// Extract query parameters
	queryParams := httpReq.URL.Query()
	for key, values := range queryParams {
		if len(values) > 0 {
			requestData[key] = values[0]
		}
	}

	// Extract body if present
	if httpReq.Body != nil {
		bodyBytes, err := io.ReadAll(httpReq.Body)
		if err == nil && len(bodyBytes) > 0 {
			// Reset body for potential later use
			httpReq.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

			// Try to parse as JSON
			var bodyData map[string]interface{}
			if err := json.Unmarshal(bodyBytes, &bodyData); err == nil {
				for key, value := range bodyData {
					requestData[key] = value
				}
			} else {
				// If not JSON, store as raw string
				requestData["_raw_body"] = string(bodyBytes)
			}
		}
	}

	// Add URL path segments if useful
	requestData["_url_path"] = httpReq.URL.Path

	// Add action config fields that might be useful
	if actionConfig != nil {
		if endpoint, ok := actionConfig["endpoint"].(string); ok {
			requestData["_endpoint"] = endpoint
		}
		if method, ok := actionConfig["method"].(string); ok {
			requestData["_method"] = method
		}
	}

	return requestData
}

// GetType returns the engine type
func (e *Engine) GetType() string {
	return "processor"
}

// Validate validates the node configuration
func (e *Engine) Validate(node *entities.Node) error {
	if node.ColumnConfig == nil {
		return fmt.Errorf("processor column must have column_config")
	}

	// Processor columns must have either action_id, waterfall_template_id, prompt_id, or http_endpoint
	hasActionID := node.ColumnConfig.ActionID != ""
	hasWaterfallTemplateID := node.ColumnConfig.WaterfallTemplateID != ""
	hasPromptID := node.ColumnConfig.PromptID != ""
	hasHTTPEndpoint := node.ColumnConfig.HTTPEndpoint != nil

	if !hasActionID && !hasWaterfallTemplateID && !hasPromptID && !hasHTTPEndpoint {
		return fmt.Errorf("processor column must have either action_id, waterfall_template_id, prompt_id, or http_endpoint")
	}

	return nil
}

// extractRequestDataForCache resolves the action's input mapping to the effective request values used
// for the provider call, so the cache key matches the outbound request shape.
func (e *Engine) extractRequestDataForCache(_ context.Context, req *utils.ExecutionRequest, actionRegistry *entities.ActionRegistry) map[string]interface{} {
	if req.Node.ColumnConfig == nil || req.Node.ColumnConfig.InputMapping == nil {
		return map[string]interface{}{}
	}

	// Direct-value fields are used literally during request substitution, so they must
	// participate in the cache key as literals. Resolving them as column IDs would miss
	// and silently drop them from the key.
	directFields := make(map[string]bool)
	if actionRegistry != nil {
		directFields = utils.DirectInputFields(actionRegistry.InputParameterSchema)
	}
	var templateFields map[string]bool
	if actionRegistry != nil {
		templateFields = utils.TemplateDirectInputFields(actionRegistry.InputParameterSchema)
	}
	resolved := make(map[string]interface{})
	for fieldName, columnRef := range req.Node.ColumnConfig.InputMapping {
		if columnRef == "" {
			continue
		}

		// Select-like and direct fields are used directly from InputMapping during request
		// substitution, so they normally participate in the cache key as literal values.
		// When a direct field holds a column UUID present in CellData (e.g. a template
		// mapped a column to a direct field), hash the runtime cell value instead of the
		// constant column UUID.
		if directFields[fieldName] {
			// Template direct fields expand per row, so the expanded text is the key value.
			// A failed expansion means the request is not reproducible from the key: skip the cache.
			if templateFields[fieldName] && strings.Contains(columnRef, "{{") {
				if expanded, hasCol, ok := utils.ExpandDirectTemplate(columnRef, req); hasCol {
					if !ok {
						return nil
					}
					resolved[fieldName] = expanded
					continue
				}
			}
			if _, err := uuid.Parse(columnRef); err == nil && req.CellData != nil {
				if cell, exists := req.CellData[columnRef]; exists {
					if cell != nil && cell.Value != nil {
						resolved[fieldName] = cell.Value
					}
					continue
				}
			}
			resolved[fieldName] = columnRef
			continue
		}

		// Attempt 1: direct column UUID lookup in CellData.
		cell, found := req.CellData[columnRef]
		// Attempt 2: column name -> UUID via ColumnMapping, then CellData.
		if !found {
			if colID, ok := req.ColumnMapping[columnRef]; ok {
				cell, found = req.CellData[colID]
			}
		}
		if !found {
			// The input reads something this row's data does not hold (a cross-table
			// reference, for example). Its value is not in the key, so two different
			// requests would share one: return nil so the shared cache is not used.
			return nil
		}
		if cell != nil && cell.Value != nil {
			resolved[fieldName] = cell.Value
		}
	}

	return resolved
}

// shouldUseEnrichmentCache disables cross-job enrichment cache for paginated processor
// executions. The current enrichment cache key only reflects resolved input mapping values,
// so page/cursor-based requests would otherwise replay the first cached page across the loop.
func (e *Engine) shouldUseEnrichmentCache(req *utils.ExecutionRequest) bool {
	return req == nil || req.PaginationConfig == nil
}

// isEligibleForGlobalEnrichmentCache enforces tenant isolation on the shared enrichment cache.
// Actions using BYOK / user-owned accounts, private workspace integrations, or inputs carrying
// credentials/cookies must never read from or write to the cross-tenant global cache.
func (e *Engine) isEligibleForGlobalEnrichmentCache(
	ctx context.Context,
	req *utils.ExecutionRequest,
	actionRegistry *entities.ActionRegistry,
	usedRichAPIOwnAccountID bool,
	authType string,
	actionConfig map[string]interface{},
	inputParams map[string]interface{},
) bool {
	if ShouldSkipGlobalEnrichmentCache(authType) || isComposioActionConfig(actionConfig) {
		return false
	}
	if !e.shouldUseEnrichmentCache(req) {
		return false
	}
	if usedRichAPIOwnAccountID {
		return false
	}
	if actionRegistry != nil &&
		(strings.EqualFold(actionRegistry.ActionKey, "texau-slack-channel-members") ||
			strings.EqualFold(actionRegistry.ID, "texau-slack-channel-members")) {
		return false
	}
	if req != nil && req.Node != nil && req.Node.ColumnConfig != nil && req.Node.ColumnConfig.AccountID != "" {
		if !e.isPlatformAccount(ctx, req.Node.ColumnConfig.AccountID) {
			return false
		}
	}
	if len(inputParams) == 0 || containsSensitiveCacheKeys(inputParams) {
		// An empty key is shared by every request whose inputs did not resolve.
		return false
	}
	return true
}

// isPlatformAccount reports whether accountID belongs to the platform workspace
// (SYSTEM_WORKSPACE_ID / TEXAU_WORKSPACE_ID). Fails closed on missing config or lookup errors.
func (e *Engine) isPlatformAccount(ctx context.Context, accountID string) bool {
	if accountID == "" || e.config == nil || e.config.TexauWorkspaceID == "" || e.dataManager == nil {
		return false
	}
	apiKey, err := e.dataManager.GetOrganizationApiKeyByID(ctx, accountID)
	if err != nil || apiKey == nil || apiKey.WorkspaceID == nil || *apiKey.WorkspaceID == "" {
		return false
	}
	return *apiKey.WorkspaceID == e.config.TexauWorkspaceID
}

var sensitiveCacheKeyTokens = []string{
	"cookie",
	"token",
	"api_key",
	"apikey",
	"password",
	"secret",
	"authorization",
	"access_token",
}

func isSensitiveCacheKey(key string) bool {
	lower := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "-", "_"), " ", "_"))
	for _, token := range sensitiveCacheKeyTokens {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

func containsSensitiveCacheKeys(v interface{}) bool {
	switch val := v.(type) {
	case map[string]interface{}:
		for k, elem := range val {
			if isSensitiveCacheKey(k) || containsSensitiveCacheKeys(elem) {
				return true
			}
		}
	case []interface{}:
		for _, elem := range val {
			if containsSensitiveCacheKeys(elem) {
				return true
			}
		}
	}
	return false
}

// shouldStoreInEnrichmentCache reports whether a processed live response may be written to the
// enrichment cache. Only completed results qualify: not-found outcomes (not-found indicators in
// the body, empty extracted values, valueMustExist failures) return 2xx from many providers, and
// caching them would replay the miss for the full TTL instead of asking the provider again.
func shouldStoreInEnrichmentCache(result *utils.ExecutionResult, err error) bool {
	return err == nil && result != nil && result.Status == entities.CellStatusCompleted
}

func isCacheNotFoundEnabled(req *utils.ExecutionRequest) bool {
	if req == nil {
		return false
	}
	return req.Node != nil && req.Node.ColumnConfig != nil && req.Node.ColumnConfig.CacheNotFound
}

// resolveCrossTableTargetRow maps a source row to its 1:1 aligned row in targetTableID.
// The source row's absolute position in its own table (not its batch index) is used so
// single-row triggers write to the correct target row instead of always row 0. Missing
// target rows are created on demand.
//
// sourceRowIndexCache is a pointer to a -1-initialized int reused across multiple calls
// within the same execution so the source-position lookup only hits the DB once per row.
// Pass req.UserID for attribution when a placeholder row has to be created. targetColumnID is
// the column the value goes to; the target must pass CheckCrossTableTarget first.
func (e *Engine) resolveCrossTableTargetRow(
	ctx context.Context,
	req *utils.ExecutionRequest,
	targetTableID string,
	targetColumnID string,
	sourceRowIndexCache *int,
) (string, error) {
	if targetTableID == "" {
		return "", fmt.Errorf("targetTableID is empty")
	}
	if sourceRowIndexCache == nil {
		return "", fmt.Errorf("sourceRowIndexCache must not be nil")
	}
	// No row of a table outside the run table's workspace may be looked up or created.
	if err := e.dataManager.CheckCrossTableTarget(ctx, req.TableID, targetTableID, targetColumnID); err != nil {
		return "", err
	}
	if *sourceRowIndexCache < 0 {
		idx, err := e.dataManager.GetRowIndexByID(ctx, req.TableID, req.RowId)
		if err != nil {
			return "", fmt.Errorf("resolve source row index (sourceTableId=%s, rowId=%s): %w", req.TableID, req.RowId, err)
		}
		*sourceRowIndexCache = idx
	}
	targetRowID, err := e.dataManager.GetOrCreateRowIDByIndex(ctx, targetTableID, *sourceRowIndexCache, req.UserID)
	if err != nil {
		return "", fmt.Errorf("get-or-create target row (targetTableId=%s, rowIndex=%d): %w", targetTableID, *sourceRowIndexCache, err)
	}
	return targetRowID, nil
}

// mergeJSONBodies merges two JSON objects at the top level.
// Keys from b overwrite keys from a on conflict.
// If either body is not valid JSON, returns the other body unchanged.
// If both are invalid, returns b.
// nestCallbackUnderKey nests b as a JSON value under the given key inside a.
// If a is not a valid JSON object, returns b unchanged.
func nestCallbackUnderKey(a, b []byte, key string) []byte {
	var mapA map[string]any
	if len(a) == 0 || json.Unmarshal(a, &mapA) != nil {
		// initialBody is absent or not a JSON object — still wrap callbackBody under the key
		// so JSONPaths like $.webhookResponse.field always resolve correctly.
		mapA = make(map[string]any)
	}
	var valB any
	if len(b) > 0 && json.Unmarshal(b, &valB) == nil {
		mapA[key] = valB
	}
	result, err := json.Marshal(mapA)
	if err != nil {
		return b
	}
	return result
}

func (e *Engine) resolveAIProviderAPIKey(ctx context.Context, reqWorkspaceID, provider string) (string, bool, error) {
	if e.secretsManagerClient == nil {
		return "", false, fmt.Errorf("secrets manager client not configured for provider %s", provider)
	}

	// Self-hosted installs prefer a verified workspace key.
	if (e.config == nil || !e.config.Features.PlatformProvidersEnabled) && e.dataManager != nil && reqWorkspaceID != "" {
		orgKey, err := e.dataManager.GetVerifiedWorkspaceAPIKeyByPackageKey(ctx, reqWorkspaceID, provider)
		if err == nil && orgKey != nil {
			keyName := fmt.Sprintf("%s/%s", reqWorkspaceID, orgKey.PackageID)
			if orgKey.ExternalSecretReference != nil && *orgKey.ExternalSecretReference != "" {
				keyName = *orgKey.ExternalSecretReference
			}
			value, secErr := e.secretsManagerClient.Get(ctx, orgKey.OrganizationID, keyName)
			if secErr != nil {
				e.logger.WithError(ctx, secErr).WithFields(map[string]any{
					"provider":     provider,
					"workspace_id": reqWorkspaceID,
					"org_id":       orgKey.OrganizationID,
				}).Error("Failed to read workspace BYOK AI key from Secrets Manager")
				return "", false, fmt.Errorf("BYOK key unavailable for provider %s: %w", provider, secErr)
			}
			apiKey, extractErr := extractAIProviderAPIKey(provider, value)
			if extractErr != nil {
				e.logger.WithError(ctx, extractErr).WithFields(map[string]any{
					"provider":     provider,
					"workspace_id": reqWorkspaceID,
					"org_id":       orgKey.OrganizationID,
				}).Error("Failed to parse workspace BYOK AI key from Secrets Manager")
				return "", false, fmt.Errorf("BYOK key unavailable for provider %s: %w", provider, extractErr)
			}
			if apiKey == "" {
				e.logger.WithFields(ctx, map[string]any{
					"provider":     provider,
					"workspace_id": reqWorkspaceID,
					"org_id":       orgKey.OrganizationID,
				}).Error("Workspace BYOK AI key in Secrets Manager is empty")
				return "", false, fmt.Errorf("BYOK key unavailable for provider %s: key is empty", provider)
			}
			return apiKey, true, nil
		}
	}

	// Hosted installs use the system key for every workspace.
	if e.config == nil || e.config.TexauOrganizationID == "" {
		e.logger.Error(ctx, "TexauOrganizationID is required for AI provider key retrieval")
		return "", false, fmt.Errorf("TexauOrganizationID not configured")
	}
	if e.config.TexauWorkspaceID == "" {
		e.logger.Error(ctx, "TexauWorkspaceID is required for AI provider key retrieval")
		return "", false, fmt.Errorf("TexauWorkspaceID not configured")
	}

	keyName := fmt.Sprintf("%s/%s", e.config.TexauWorkspaceID, provider)
	value, err := e.secretsManagerClient.Get(ctx, e.config.TexauOrganizationID, keyName)
	if err != nil {
		e.logger.WithError(ctx, err).WithFields(map[string]any{
			"provider":     provider,
			"org_id":       e.config.TexauOrganizationID,
			"workspace_id": e.config.TexauWorkspaceID,
			"key_name":     keyName,
		}).Error("Failed to get AI provider API key from Secrets Manager")
		return "", false, fmt.Errorf("API key for provider %s not found in Secrets Manager: %w", provider, err)
	}

	apiKey, err := extractAIProviderAPIKey(provider, value)
	if err != nil {
		return "", false, err
	}
	if apiKey == "" {
		return "", false, fmt.Errorf("API key for provider %s is empty", provider)
	}
	return apiKey, false, nil
}

func extractAIProviderAPIKey(provider string, value interface{}) (string, error) {
	switch v := value.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if strings.HasPrefix(trimmed, "{") {
			var parsed map[string]interface{}
			if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
				if key, exists := parsed["api_key"]; exists {
					return strings.TrimSpace(fmt.Sprintf("%v", key)), nil
				}
			}
		}
		return trimmed, nil
	case map[string]interface{}:
		if key, exists := v["api_key"]; exists && key != nil {
			return strings.TrimSpace(fmt.Sprintf("%v", key)), nil
		}
		return "", fmt.Errorf("API key field not found for provider %s", provider)
	default:
		return "", fmt.Errorf("unexpected value type for provider %s: %T", provider, value)
	}
}

func parseMockAIProviderResponse(provider string, mockResponse map[string]interface{}) *ai.ProviderResponse {
	mockContent := ""
	mockInputTokens := 100
	mockOutputTokens := 50

	if provider == "perplexity" || provider == "openai" || provider == "openrouter" || strings.Contains(provider, "gpt") {
		if choices, ok := mockResponse["choices"].([]map[string]interface{}); ok && len(choices) > 0 {
			if message, ok := choices[0]["message"].(map[string]interface{}); ok {
				if content, ok := message["content"].(string); ok {
					mockContent = content
				}
			}
		}
		if usage, ok := mockResponse["usage"].(map[string]interface{}); ok {
			if pt, ok := usage["prompt_tokens"].(int); ok {
				mockInputTokens = pt
			}
			if ct, ok := usage["completion_tokens"].(int); ok {
				mockOutputTokens = ct
			}
		}
	} else if provider == "anthropic" || strings.Contains(provider, "claude") {
		if contentArray, ok := mockResponse["content"].([]map[string]interface{}); ok && len(contentArray) > 0 {
			if text, ok := contentArray[0]["text"].(string); ok {
				mockContent = text
			}
		}
		if usage, ok := mockResponse["usage"].(map[string]interface{}); ok {
			if it, ok := usage["input_tokens"].(int); ok {
				mockInputTokens = it
			}
			if ot, ok := usage["output_tokens"].(int); ok {
				mockOutputTokens = ot
			}
		}
	} else if provider == "gemini" || provider == "google" {
		if candidates, ok := mockResponse["candidates"].([]map[string]interface{}); ok && len(candidates) > 0 {
			if content, ok := candidates[0]["content"].(map[string]interface{}); ok {
				if parts, ok := content["parts"].([]map[string]interface{}); ok && len(parts) > 0 {
					if text, ok := parts[0]["text"].(string); ok {
						mockContent = text
					}
				}
			}
		}
		if usage, ok := mockResponse["usageMetadata"].(map[string]interface{}); ok {
			if pt, ok := usage["promptTokenCount"].(int); ok {
				mockInputTokens = pt
			}
			if ct, ok := usage["candidatesTokenCount"].(int); ok {
				mockOutputTokens = ct
			}
		}
	} else if result, ok := mockResponse["result"].(string); ok {
		mockContent = result
	}

	return &ai.ProviderResponse{
		Content:      mockContent,
		TokensUsed:   mockInputTokens + mockOutputTokens,
		InputTokens:  mockInputTokens,
		OutputTokens: mockOutputTokens,
		FinishReason: "stop",
	}
}

// emptyRequiredMappedInput returns the first required input that the column maps to a cell
// and that resolves to nothing on this row. Inputs with no mapping (credentials, pagination,
// defaults) are left to buildHTTPRequest validation.
func emptyRequiredMappedInput(req *utils.ExecutionRequest, actionRegistry *entities.ActionRegistry) (string, bool) {
	if req == nil || req.Node == nil || req.Node.ColumnConfig == nil || actionRegistry == nil || actionRegistry.InputParameterSchema == "" {
		return "", false
	}
	mapping := req.Node.ColumnConfig.InputMapping
	schema, _, err := utils.ParseInputParameterSchema(actionRegistry.InputParameterSchema)
	if err != nil || len(mapping) == 0 {
		return "", false
	}
	opts := utils.SubstitutionOptions{
		InputMappingMode:      utils.InputMappingModeColumnID,
		FieldInputMappingMode: utils.BuildFieldInputMappingModes(actionRegistry.InputParameterSchema),
		TemplateDirectFields:  utils.TemplateDirectInputFields(actionRegistry.InputParameterSchema),
		DefaultValues:         utils.BuildInputDefaultsFromSchema(actionRegistry.InputParameterSchema, nil, context.Background()),
	}
	resolved := utils.ResolveInputsForSchema(schema, req, opts)
	names := make([]string, 0, len(mapping))
	for name := range mapping {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		// A paginated run fills these placeholders itself (substitutePaginationVarsInString),
		// so a blank mapping is not an empty input.
		if shouldApplyPaginationVars(req) && slices.Contains([]string{"limit", "offset", "page", "after", "cursor"}, name) {
			continue
		}
		if in, ok := resolved[name]; ok && len(utils.ValidateParam(schema, name, in.Value, in.Found)) > 0 && strings.TrimSpace(in.Value) == "" {
			return name, true
		}
	}
	return "", false
}
