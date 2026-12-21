package output

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils/ssrf"
	"gorm.io/gorm"
)

// WriteToTableConfig re-exports entities.WriteToTableConfig for callers of the output engine.
type WriteToTableConfig = entities.WriteToTableConfig

// MaxCrossTableHopDepth caps cross-table Write-to-Table chains and cycles.
const MaxCrossTableHopDepth = entities.MaxCrossTableHopDepth

// ErrCrossTableHopLimitExceeded is returned when a Write-to-Table chain exceeds MaxCrossTableHopDepth.
var ErrCrossTableHopLimitExceeded = errors.New("cross-table hop depth limit exceeded")

// EventPublisher publishes workflow trigger messages to RabbitMQ.
type EventPublisher interface {
	PublishWithRoutingKey(ctx context.Context, exchange, routingKey string, body []byte) error
}

// Engine handles out-type columns (output/sync columns)
type Engine struct {
	dataManager          data.Manager
	cacheManager         redis.CacheManager
	redisClient          clients.RedisClient
	secretsManagerClient secretsmanager.Client
	logger               *clients.Logger
	config               *entities.Config
	rateLimiter          ratelimit.ProviderRateLimiter
	httpClient           *http.Client
	webhookClient        *http.Client
	credentialsHelper    *engines.CredentialsHelper
	authHelper           *utils.AuthHelper
	httpHelper           *utils.HTTPHelper
	eventPublisher       EventPublisher
	dripScheduler        ratelimit.DripScheduler
}

// SetDripScheduler configures the non-blocking workflow:drip_resume scheduler for rate-limited runs.
func (e *Engine) SetDripScheduler(s ratelimit.DripScheduler) {
	e.dripScheduler = s
}

// SetEventPublisher configures the publisher used by Write-to-Table to dispatch destination auto_trigger runs.
func (e *Engine) SetEventPublisher(pub EventPublisher) {
	e.eventPublisher = pub
}

// NewEngineWithConfig creates a new output engine using optional config for catalog HTTP calls.
func NewEngineWithConfig(dataManager data.Manager, cacheManager redis.CacheManager, redisClient clients.RedisClient, secretsManagerClient secretsmanager.Client, logger *clients.Logger, config *entities.Config) *Engine {
	return NewEngine(dataManager, cacheManager, redisClient, secretsManagerClient, logger, config, nil)
}

// NewEngine creates a new output engine using optional config for catalog HTTP calls
// while keeping outgoing user webhook deliveries strictly SSRF-guarded.
func NewEngine(dataManager data.Manager, cacheManager redis.CacheManager, redisClient clients.RedisClient, secretsManagerClient secretsmanager.Client, logger *clients.Logger, config *entities.Config, rateLimiter ratelimit.ProviderRateLimiter) *Engine {
	httpClient := engines.NewCatalogHTTPClient(60*time.Second, config)

	// Dedicated client for user-configured webhook URLs: pins the resolved IP
	// before dialing and re-validates every redirect hop
	webhookClient := ssrf.NewClient(60 * time.Second)

	authHelper := utils.NewAuthHelper(logger, httpClient)
	credentialsHelper := engines.NewCredentialsHelper(dataManager, secretsManagerClient, logger, config)
	authHelper.SetCredentialsUpdater(credentialsHelper)
	return &Engine{
		dataManager:          dataManager,
		cacheManager:         cacheManager,
		redisClient:          redisClient,
		secretsManagerClient: secretsManagerClient,
		logger:               logger,
		config:               config,
		rateLimiter:          rateLimiter,
		credentialsHelper:    credentialsHelper,
		authHelper:           authHelper,
		httpHelper:           utils.NewHTTPHelper(logger, authHelper),
		httpClient:           httpClient,
		webhookClient:        webhookClient,
	}
}

// Execute runs the output logic
// Output columns sync data to external systems via API calls or outgoing webhooks
func (e *Engine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"column_id": req.Node.ID,
		"row_id":    req.RowId,
		"job_id":    req.JobID,
	}).Info("Executing output column")

	// Step 0: Check if this is a Write-to-Table output column
	if wttCfg := parseWriteToTableConfig(req.Node); wttCfg != nil {
		return e.executeWriteToTable(ctx, req, wttCfg)
	}

	// Step 1: Check if this is an outgoing webhook column
	// If it has webhook config with IsActive=true and Type="OUTGOING", it means this is a webhook-based output
	// The actual webhook will be triggered by the webhook service when the configured event occurs
	// Here we just need to prepare/validate the data and return success
	isOutgoingWebhook := false
	if req.Node.ColumnConfig != nil {
		// Check if this is an outgoing webhook configuration
		if req.Node.ColumnConfig.Type == "OUTGOING" && req.Node.ColumnConfig.IsActive {
			isOutgoingWebhook = true
		}
	}

	if isOutgoingWebhook {
		e.logger.WithFields(ctx, map[string]any{
			"column_id": req.Node.ID,
			"row_id":    req.RowId,
		}).Debug("Output column has outgoing webhook config - executing webhook call")

		webhookCredits := engines.MilicreditsPerCredit // Default credit per outgoing webhook call
		cellID := engines.BuildCellID(req.RowId, req.Node.ID)

		// For outgoing webhooks, prepare the payload and make the HTTP call
		webhookPayload, err := e.prepareWebhookPayload(ctx, req)
		if err != nil {
			e.logger.WithError(ctx, err).Error("Failed to prepare webhook payload")
			// Fire-and-forget: SendCreditMessage logs failures internally; credit message errors
			// must not block workflow execution, so the error is intentionally ignored here.
			_ = engines.SendCreditMessage(ctx, e.redisClient, e.logger, engines.CreditMessageParams{
				Action:         "fail",
				Credits:        webhookCredits,
				JobID:          req.JobID,
				RowID:          req.RowId,
				ColumnID:       req.Node.ID,
				OrganizationID: req.OrganizationID,
				CellID:         cellID,
				WorkspaceID:    req.WorkspaceID,
				UserID:         req.UserID,
				TableID:        req.TableID,
				ScheduledJobID: req.ScheduledJobID,
			})
			return utils.NewFailedResult(fmt.Errorf("failed to prepare webhook payload: %w", err)), nil
		}

		// Make the actual HTTP call to the webhook URL
		responseBody, err := e.executeOutgoingWebhook(ctx, req, webhookPayload)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				return nil, err
			}
			// Fire-and-forget: SendCreditMessage logs failures internally; credit message errors
			// must not block workflow execution, so the error is intentionally ignored here.
			_ = engines.SendCreditMessage(ctx, e.redisClient, e.logger, engines.CreditMessageParams{
				Action:         "fail",
				Credits:        webhookCredits,
				JobID:          req.JobID,
				RowID:          req.RowId,
				ColumnID:       req.Node.ID,
				OrganizationID: req.OrganizationID,
				CellID:         cellID,
				WorkspaceID:    req.WorkspaceID,
				UserID:         req.UserID,
				TableID:        req.TableID,
				ScheduledJobID: req.ScheduledJobID,
			})

			// Check if it's a 404 error
			if httpErr, ok := err.(*engines.HTTPError); ok && httpErr.StatusCode == 404 {
				return utils.NewNotFoundResult(
					err,
					map[string]any{
						"source":       "outgoing_webhook",
						"status_code":  httpErr.StatusCode,
						"raw_response": httpErr.Body,
					},
				), nil
			}
			return utils.NewFailedResult(err), nil
		}

		// Fire-and-forget: SendCreditMessage logs failures internally; credit message errors
		// must not block workflow execution, so the error is intentionally ignored here.
		_ = engines.SendCreditMessage(ctx, e.redisClient, e.logger, engines.CreditMessageParams{
			Action:             "success",
			Credits:            webhookCredits,
			JobID:              req.JobID,
			RowID:              req.RowId,
			ColumnID:           req.Node.ID,
			ActionID:           req.Node.ID, // no registry action for outgoing webhooks; use column ID so CreditsPerAction is populated for usage event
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

		e.logger.WithFields(ctx, map[string]any{
			"column_id": req.Node.ID,
			"row_id":    req.RowId,
			"payload":   webhookPayload,
			"response":  redact.Message(string(responseBody), 500),
		}).Info("Outgoing webhook executed successfully")

		// Return completed result with webhook response
		return utils.NewCompletedResult(
			"✅",
			map[string]any{
				"source":      "outgoing_webhook",
				"webhook_url": req.Node.ColumnConfig.URL,
				// "raw_response": string(responseBody),
			},
		), nil
	}

	// Step 2: Get action ID from column config (for API-based output)
	actionID := ""
	if req.Node.ColumnConfig != nil {
		actionID = req.Node.ColumnConfig.ActionID
	}

	if actionID == "" {
		return utils.NewFailedResult(fmt.Errorf("output column must have action_id or webhook config")), nil
	}

	// Step 3: Get action registry from cache
	actionRegistry, earlyReturn := engines.FetchAndValidateActionRegistry(ctx, e.cacheManager, e.logger, actionID, "output")
	if earlyReturn != nil {
		return earlyReturn, nil
	}

	// Step 4: Execute API call
	responseBody, err := e.executeAPICall(ctx, req, actionRegistry)
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		creditsToCancel := engines.MilicreditsPerCredit // Default credit per outgoing webhook call
		cellID := engines.BuildCellID(req.RowId, req.Node.ID)
		// Fire-and-forget: SendCreditMessage logs failures internally; credit message errors
		// must not block workflow execution, so the error is intentionally ignored here.
		_ = engines.SendCreditMessage(ctx, e.redisClient, e.logger, engines.CreditMessageParams{
			Action:             "fail",
			Credits:            creditsToCancel,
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

		// Check if it's a 404 error
		if httpErr, ok := err.(*engines.HTTPError); ok && httpErr.StatusCode == 404 {
			return utils.NewNotFoundResult(
				err,
				map[string]any{
					"source":       "output_api",
					"status_code":  httpErr.StatusCode,
					"raw_response": httpErr.Body,
				},
			), nil
		}
		return utils.NewFailedResult(err), nil
	}

	// Send credit success for successful API call
	creditsConsumed := engines.MilicreditsPerCredit // Default credit per outgoing webhook call
	cellID := engines.BuildCellID(req.RowId, req.Node.ID)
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

	// Step 5: Process response
	return e.processAPIResponse(ctx, req, responseBody)
}

// GetType returns the engine type
func (e *Engine) GetType() string {
	return "out"
}

// Validate validates the node configuration
func (e *Engine) Validate(node *entities.Node) error {
	if node.ColumnConfig == nil {
		return fmt.Errorf("output column must have column_config")
	}

	if wttCfg := parseWriteToTableConfig(node); wttCfg != nil {
		return validateWriteToTableConfig(wttCfg)
	}

	// Output column must have either action_id (for API-based output) or webhook config (for webhook-based output)
	hasActionID := node.ColumnConfig.ActionID != ""
	hasWebhook := node.ColumnConfig.Type == "OUTGOING" && node.ColumnConfig.IsActive

	if !hasActionID && !hasWebhook {
		return fmt.Errorf("output column must have either action_id or outgoing webhook config with Type=OUTGOING and isActive=true")
	}

	// If this is a webhook output, validate the webhook configuration
	if hasWebhook {
		if node.ColumnConfig.URL == "" {
			return fmt.Errorf("outgoing webhook must have a URL configured")
		}
		if node.ColumnConfig.Method == "" {
			return fmt.Errorf("outgoing webhook must have an HTTP method configured")
		}
	}

	return nil
}

// executeAPICall executes the API call to sync data to external system
func (e *Engine) executeAPICall(ctx context.Context, req *utils.ExecutionRequest, actionRegistry *entities.ActionRegistry) ([]byte, error) {
	// Step 1: Get action package for auth config
	actionPackage, err := engines.FetchActionPackage(ctx, e.cacheManager, e.logger, actionRegistry.PackageID)
	if err != nil {
		return nil, err
	}

	// Step 2: Parse action and auth config
	actionConfig, authConfig, err := utils.ParseActionAndAuthConfig(ctx, e.logger, actionRegistry.ActionConfig, actionPackage.AuthConfig)
	if err != nil {
		return nil, err
	}
	if actionPackage != nil {
		authConfig = utils.AttachPackageAllowedHosts(authConfig, actionPackage.TestConfig, actionPackage.AuthConfig)
	}

	authType := utils.GetString(authConfig, "type")

	// Step 3: Get auth credentials and handle OAuth2 token generation
	authCredentials, err := e.authHelper.ResolveAuthCredentials(ctx, req, authType, authConfig, actionRegistry.PackageID, e.credentialsHelper)
	if err != nil {
		return nil, err
	}

	// Step 4: Build HTTP request with template substitution
	httpReq, err := e.buildHTTPRequest(ctx, req, actionConfig, authConfig, authCredentials)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to build HTTP request")
		return nil, fmt.Errorf("failed to build HTTP request: %w", err)
	}

	// Step 5: Execute HTTP request with retry logic and rate limiting
	var responseBody []byte
	retryConfig := utils.GetRetryConfig(actionConfig)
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
			if httpReq.GetBody != nil {
				body, err := httpReq.GetBody()
				if err != nil {
					return nil, fmt.Errorf("failed to reset request body for retry: %w", err)
				}
				httpReq.Body = body
			}
		}

		if e.rateLimiter != nil {
			if err := ratelimit.AcquireOrScheduleDrip(ctx, e.rateLimiter, e.dripScheduler, rlConfig, ratelimit.DripResumePayload{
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

		// Execute in bounded chunks when batchConfig / Sheets / Apify payload exceeds chunk limits.
		if handled, chunkBody, chunkErr := engines.MaybeExecuteChunkedHTTPRequest(ctx, e.httpClient, httpReq, actionConfig); handled {
			if chunkErr == nil {
				return chunkBody, nil
			}
			maxRetries := utils.GetIntFromInterface(retryConfig["maxRetries"])
			var httpErr *engines.HTTPError
			if errors.As(chunkErr, &httpErr) {
				outcome := ratelimit.ClassifyHTTPOutcome(httpErr.StatusCode, httpErr.Body, "")
				if outcome.Kind == ratelimit.HTTPOutcomeRateLimited {
					if e.rateLimiter != nil {
						e.rateLimiter.RecordExternalRateLimit(rlConfig.Key(), outcome.RetryAfter)
					}
					if e.dripScheduler != nil && attempt >= maxRetries {
						if dripErr := ratelimit.ScheduleDripRetry(ctx, e.dripScheduler, ratelimit.DripResumePayload{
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
					if utils.IsRetryableStatus(httpErr.StatusCode, retryConfig["retryableStatusCodes"]) && attempt < maxRetries {
						continue
					}
				} else if utils.IsRetryableStatus(httpErr.StatusCode, retryConfig["retryableStatusCodes"]) && attempt < maxRetries {
					continue
				}
			} else if attempt < maxRetries &&
				!errors.Is(chunkErr, context.Canceled) &&
				!errors.Is(chunkErr, context.DeadlineExceeded) &&
				!errors.Is(chunkErr, engines.ErrBatchItemExceedsMaxBytes) &&
				!strings.Contains(chunkErr.Error(), "exceeds") {
				continue
			}
			return nil, chunkErr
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
		_ = resp.Body.Close()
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
			if e.dripScheduler != nil && attempt >= maxRetries {
				if dripErr := ratelimit.ScheduleDripRetry(ctx, e.dripScheduler, ratelimit.DripResumePayload{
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

		// Handle error status codes
		if resp.StatusCode >= 400 {
			// A 401 or 403 reply can quote the key that was sent: keep it out of the logs.
			fields := map[string]any{"status_code": resp.StatusCode}
			if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
				fields["response"] = redact.Message(string(responseBody), 500)
			}
			e.logger.WithFields(ctx, fields).Error("API returned error status")

			// Return not_found for 404 responses
			if resp.StatusCode == 404 {
				return nil, &engines.HTTPError{
					StatusCode: resp.StatusCode,
					Message:    fmt.Sprintf("API returned 404 Not Found: %s", string(responseBody)),
					Body:       string(responseBody),
				}
			}

			// Other 4xx/5xx errors are failures
			return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(responseBody))
		}

		break
	}

	return responseBody, nil
}

// buildHTTPRequest builds an HTTP request with input_mapping substitution
func (e *Engine) buildHTTPRequest(ctx context.Context, req *utils.ExecutionRequest, actionConfig, authConfig, authCredentials map[string]interface{}) (*http.Request, error) {
	// Get URL and method from action config. Zoho: the data-center host comes from the connection.
	urlStr, err := utils.ResolveDataCenterURL(utils.GetString(actionConfig, "url"), authCredentials)
	if err != nil {
		return nil, err
	}
	method := utils.GetString(actionConfig, "method")
	if method == "" {
		method = "POST" // Output operations typically use POST/PUT
	}

	// Substitute template variables in URL
	urlStr = e.substituteTemplates(urlStr, req)

	// Build query parameters
	queryParams := make(map[string]string)
	if queryMap, ok := actionConfig["query"].(map[string]interface{}); ok {
		for k, v := range queryMap {
			if vStr, ok := v.(string); ok {
				substituted := e.substituteTemplates(vStr, req)
				// Only add non-empty values (skip unresolved templates)
				if substituted != "" && !strings.Contains(substituted, "{{") {
					queryParams[k] = substituted
				}
			}
		}
	}

	// Build headers
	headers := make(map[string]string)
	if headerMap, ok := actionConfig["headers"].(map[string]interface{}); ok {
		for k, v := range headerMap {
			if vStr, ok := v.(string); ok {
				headers[k] = e.substituteTemplates(vStr, req)
			}
		}
	}

	// Build body with input_mapping substitution
	var bodyBytes []byte
	if actionConfig["body"] != nil {
		var substitutedBody interface{}
		emptyBody := []byte("{}")

		switch body := actionConfig["body"].(type) {
		case map[string]interface{}:
			substitutedBody = e.substituteTemplatesInMap(body, req)
			// Clean up unresolved templates
			substitutedBody = e.cleanupUnresolvedTemplates(substitutedBody)
		case []interface{}:
			emptyBody = []byte("[]")
			substitutedBody = e.substituteTemplatesInArray(body, req)
			// Clean up unresolved templates
			substitutedBody = e.cleanupUnresolvedTemplates(substitutedBody)
		default:
			substitutedBody = body
		}

		substitutedBody = utils.PruneNilAndEmpty(substitutedBody)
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

	// Use HTTPHelper to build the request with pre-substituted values
	// Output engine uses string concatenation with URL-escaped query values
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

// substituteTemplates replaces {{variable}} with actual values from cell data
func (e *Engine) substituteTemplates(template string, req *utils.ExecutionRequest) string {
	// Find all {{variable}} patterns
	re := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	return re.ReplaceAllStringFunc(template, func(placeholder string) string {
		// Extract variable name from {{variable}}
		varName := strings.TrimSpace(placeholder[2 : len(placeholder)-2])

		// Strategy 1: Get column UUID from input mapping
		columnID := ""
		if req.Node.ColumnConfig != nil && req.Node.ColumnConfig.InputMapping != nil {
			columnID = req.Node.ColumnConfig.InputMapping[varName]
		}

		// Strategy 2: If not found in InputMapping, try column mapping (normalized key -> UUID)
		if columnID == "" && req.ColumnMapping != nil {
			if colID, exists := req.ColumnMapping[varName]; exists {
				columnID = colID
			}
		}

		// Strategy 3: If still not found, check if varName itself is a UUID in CellData
		// This handles cases where templates directly use column UUIDs (common in AI columns)
		if columnID == "" && req.CellData != nil {
			if _, exists := req.CellData[varName]; exists {
				columnID = varName
			}
		}

		// Get cell value and substitute
		if columnID != "" {
			if cellData, exists := req.CellData[columnID]; exists && cellData != nil {
				if cellData.Value == nil {
					return placeholder
				}
				return fmt.Sprintf("%v", cellData.Value)
			}
		}

		// Return placeholder unchanged if no value found
		return placeholder
	})
}

// substituteTemplatesInMap recursively substitutes templates in a map
func (e *Engine) substituteTemplatesInMap(m map[string]interface{}, req *utils.ExecutionRequest) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range m {
		switch val := v.(type) {
		case string:
			result[k] = e.substituteTemplates(val, req)
		case map[string]interface{}:
			result[k] = e.substituteTemplatesInMap(val, req)
		case []interface{}:
			result[k] = e.substituteTemplatesInArray(val, req)
		default:
			result[k] = v
		}
	}
	return result
}

// substituteTemplatesInArray recursively substitutes templates in an array
func (e *Engine) substituteTemplatesInArray(arr []interface{}, req *utils.ExecutionRequest) []interface{} {
	result := make([]interface{}, len(arr))
	for i, v := range arr {
		switch val := v.(type) {
		case string:
			result[i] = e.substituteTemplates(val, req)
		case map[string]interface{}:
			result[i] = e.substituteTemplatesInMap(val, req)
		case []interface{}:
			result[i] = e.substituteTemplatesInArray(val, req)
		default:
			result[i] = v
		}
	}
	return result
}

// cleanupUnresolvedTemplates removes fields that still contain {{}} placeholders
func (e *Engine) cleanupUnresolvedTemplates(data interface{}) interface{} {
	switch v := data.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{})
		for key, value := range v {
			cleaned := e.cleanupUnresolvedTemplates(value)
			// Only include if it doesn't contain unresolved templates
			if cleaned != nil {
				result[key] = cleaned
			}
		}
		return result

	case []interface{}:
		result := make([]interface{}, 0)
		for _, value := range v {
			cleaned := e.cleanupUnresolvedTemplates(value)
			if cleaned != nil {
				result = append(result, cleaned)
			}
		}
		return result

	case string:
		// If string contains {{}} pattern, return nil to remove it
		if strings.Contains(v, "{{") && strings.Contains(v, "}}") {
			return nil
		}
		return v

	default:
		return v
	}
}

// processAPIResponse processes the API response from output/sync operation
func (e *Engine) processAPIResponse(ctx context.Context, req *utils.ExecutionRequest, responseBody []byte) (*utils.ExecutionResult, error) {
	rawResponseStr := string(responseBody)

	// Parse response as JSON
	var responseJSON interface{}
	if err := json.Unmarshal(responseBody, &responseJSON); err != nil {
		e.logger.WithFields(ctx, map[string]any{
			"row_id":    req.RowId,
			"column_id": req.Node.ID,
		}).Warn("API response is not JSON, returning as string")

		return utils.NewCompletedResult(rawResponseStr, map[string]any{
			"source":       "output_api",
			"raw_response": rawResponseStr,
		}), nil
	}

	// For output operations, we typically just care about success/failure
	// The response itself is stored in metadata for debugging
	e.logger.WithFields(ctx, map[string]any{
		"row_id":       req.RowId,
		"column_id":    req.Node.ID,
		"response_len": len(responseBody),
	}).Info("Output API call completed successfully")

	return utils.NewCompletedResult(
		"sync_completed",
		map[string]any{
			"source":       "output_api",
			"raw_response": rawResponseStr,
		},
	), nil
}

// prepareWebhookPayload prepares the webhook payload by substituting body_mapping templates
// with actual cell values from the current row
func (e *Engine) prepareWebhookPayload(ctx context.Context, req *utils.ExecutionRequest) (map[string]interface{}, error) {
	if req.Node.ColumnConfig == nil {
		return nil, fmt.Errorf("column config not found")
	}

	if len(req.Node.ColumnConfig.BodyMapping) == 0 {
		e.logger.WithFields(ctx, map[string]any{
			"column_id": req.Node.ID,
			"row_id":    req.RowId,
		}).Debug("No body mapping found, returning empty payload")
		return map[string]interface{}{}, nil
	}

	// Substitute templates in body mapping
	payload := e.substituteTemplatesInMap(req.Node.ColumnConfig.BodyMapping, req)

	// Validate that all required fields are present
	// Remove any fields that still contain unresolved templates
	cleanedPayload := e.cleanupUnresolvedTemplates(payload)
	cleanedPayload = utils.PruneNilAndEmpty(cleanedPayload)
	if cleanedPayload == nil {
		payload = map[string]interface{}{}
	} else {
		payload = cleanedPayload.(map[string]interface{})
	}

	e.logger.WithFields(ctx, map[string]any{
		"column_id": req.Node.ID,
		"row_id":    req.RowId,
		"payload":   payload,
	}).Debug("Prepared webhook payload with substituted values")

	return payload, nil
}

// executeOutgoingWebhook makes an HTTP call to the outgoing webhook URL with the prepared payload
func (e *Engine) executeOutgoingWebhook(ctx context.Context, req *utils.ExecutionRequest, payload map[string]interface{}) ([]byte, error) {
	if req.Node.ColumnConfig == nil {
		return nil, fmt.Errorf("column config not found")
	}

	webhookURL := req.Node.ColumnConfig.URL
	if err := ssrf.ValidateURL(webhookURL); err != nil {
		return nil, fmt.Errorf("webhook url rejected: %w", err)
	}

	method := req.Node.ColumnConfig.Method
	if method == "" {
		method = "POST" // Default to POST for webhooks
	}

	// Marshal payload to JSON (done once, will be reused for retries)
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	e.logger.WithFields(ctx, map[string]any{
		"webhook_url": webhookURL,
		"method":      method,
		"payload":     payload,
	}).Debug("Sending outgoing webhook request")

	// Execute HTTP request with retry logic
	retryConfig := map[string]interface{}{
		"maxRetries":           3.0,
		"retryDelay":           1000.0,
		"retryableStatusCodes": []interface{}{429.0, 500.0, 502.0, 503.0, 504.0},
	}

	var responseBody []byte
	var lastErr error

	for attempt := 0; attempt <= int(retryConfig["maxRetries"].(float64)); attempt++ {
		if attempt > 0 {
			delay := time.Duration(retryConfig["retryDelay"].(float64)) * time.Millisecond
			e.logger.WithFields(ctx, map[string]any{
				"attempt":  attempt,
				"delay_ms": delay.Milliseconds(),
			}).Debug("Retrying webhook call")
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}

		// Create a new HTTP request for each attempt (requests cannot be reused after Do())
		httpReq, err := http.NewRequestWithContext(ctx, method, webhookURL, bytes.NewReader(bodyBytes))
		if err != nil {
			lastErr = fmt.Errorf("failed to create webhook request: %w", err)
			if attempt < int(retryConfig["maxRetries"].(float64)) {
				continue
			}
			return nil, lastErr
		}

		// Set Content-Type header
		httpReq.Header.Set("Content-Type", "application/json")

		// Add authentication if configured. Unsupported or invalid modes fail the cell
		// before the request is sent.
		if req.Node.ColumnConfig.Auth != nil {
			if err := e.injectWebhookAuth(httpReq, req.Node.ColumnConfig.Auth, bodyBytes); err != nil {
				e.logger.WithFields(ctx, map[string]any{
					"auth_type": req.Node.ColumnConfig.Auth.Type,
					"error":     err.Error(),
				}).Error("failed to inject outgoing webhook auth")
				return nil, err
			}
		}

		resp, err := e.webhookClient.Do(httpReq)
		if err != nil {
			if attempt < int(retryConfig["maxRetries"].(float64)) {
				continue
			}
			e.logger.WithError(ctx, err).Error("Webhook call failed after retries")
			return nil, fmt.Errorf("webhook call failed: %w", err)
		}

		responseBody, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("failed to read webhook response: %w", err)
			if attempt < int(retryConfig["maxRetries"].(float64)) {
				continue
			}
			return nil, lastErr
		}

		// Check if status code is retryable
		if utils.IsRetryableStatus(resp.StatusCode, retryConfig["retryableStatusCodes"].([]interface{})) {
			if attempt < int(retryConfig["maxRetries"].(float64)) {
				continue
			}
		}

		// Handle error status codes
		if resp.StatusCode >= 400 {
			// A 401 or 403 reply can quote the key that was sent: keep it out of the logs.
			fields := map[string]any{"status_code": resp.StatusCode}
			if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
				fields["response"] = redact.Message(string(responseBody), 500)
			}
			e.logger.WithFields(ctx, fields).Error("Webhook returned error status")

			// Return not_found for 404 responses
			if resp.StatusCode == 404 {
				return nil, &engines.HTTPError{
					StatusCode: resp.StatusCode,
					Message:    fmt.Sprintf("Webhook returned 404 Not Found: %s", string(responseBody)),
					Body:       string(responseBody),
				}
			}

			// Other 4xx/5xx errors are failures
			return nil, fmt.Errorf("webhook returned status %d: %s", resp.StatusCode, string(responseBody))
		}

		// Success - break out of retry loop
		break
	}

	e.logger.WithFields(ctx, map[string]any{
		"webhook_url": webhookURL,
		"status":      "success",
	}).Info("Outgoing webhook executed successfully")

	return responseBody, nil
}

// injectWebhookAuth injects authentication credentials into the webhook request.
// Supports none, hmac (X-TexAu-Timestamp + X-TexAu-Signature: sha256=<hex> over <ts>.<body>),
// api_key (custom header), and bearer (Authorization: Bearer <token>).
// Encrypted secrets are decrypted using the configured EncryptionKey (with EncryptionKeyPrevious fallback during key rotation).
func (e *Engine) injectWebhookAuth(req *http.Request, auth *entities.WebhookAuth, bodyBytes []byte) error {
	if auth == nil || auth.Type == "" || auth.Type == "none" {
		return nil
	}

	switch auth.Type {
	case "hmac", "api_key", "bearer":
	default:
		return fmt.Errorf("auth type %q is not supported", auth.Type)
	}

	secret := auth.Secret
	if utils.IsEncrypted(secret) {
		if e.config == nil || strings.TrimSpace(e.config.EncryptionKey) == "" {
			return fmt.Errorf("encryption key is required to decrypt webhook auth secret")
		}
		prevKey := e.config.EncryptionKeyPrevious
		if prevKey == "" {
			prevKey = os.Getenv(utils.EnvEncryptionKeyPrevious)
		}
		decrypted, err := utils.DecryptStrictWithKeys(secret, e.config.EncryptionKey, prevKey)
		if err != nil {
			return fmt.Errorf("failed to decrypt webhook auth secret: %w", err)
		}
		secret = decrypted
	}
	if secret == "" {
		return fmt.Errorf("auth secret is required for auth type %q", auth.Type)
	}

	switch auth.Type {
	case "hmac":
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts))
		mac.Write([]byte("."))
		mac.Write(bodyBytes)
		sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		sigHeader := strings.TrimSpace(auth.Header)
		if sigHeader == "" {
			sigHeader = strings.TrimSpace(auth.HmacKeyName)
		}
		if sigHeader == "" {
			sigHeader = "X-TexAu-Signature"
		}
		req.Header.Set("X-TexAu-Timestamp", ts)
		req.Header.Set(sigHeader, sig)
	case "api_key":
		headerName := strings.TrimSpace(auth.Header)
		if headerName == "" {
			headerName = strings.TrimSpace(auth.ApiKeyName)
		}
		if headerName == "" {
			headerName = "X-API-Key"
		}
		req.Header.Set(headerName, secret)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	return nil
}

func parseWriteToTableConfig(node *entities.Node) *WriteToTableConfig {
	if node == nil || node.ColumnConfig == nil {
		return nil
	}
	if node.ColumnConfig.WriteToTable != nil {
		return node.ColumnConfig.WriteToTable
	}
	if strings.EqualFold(strings.TrimSpace(node.ColumnConfig.Type), "write_to_table") {
		return &WriteToTableConfig{}
	}
	return nil
}

func validateWriteToTableConfig(cfg *WriteToTableConfig) error {
	if cfg == nil {
		return fmt.Errorf("write_to_table configuration is required")
	}
	if strings.TrimSpace(cfg.TargetTableID) == "" {
		return fmt.Errorf("write_to_table requires targetTableId")
	}
	if len(cfg.ColumnMappings) == 0 {
		return fmt.Errorf("write_to_table requires at least one column mapping")
	}
	if cfg.HopDepth < 0 || cfg.HopDepth > MaxCrossTableHopDepth {
		return fmt.Errorf("%w: hopDepth %d must be between 0 and %d", ErrCrossTableHopLimitExceeded, cfg.HopDepth, MaxCrossTableHopDepth)
	}
	if cfg.DedupKeyColumnID != "" {
		if _, ok := cfg.ColumnMappings[cfg.DedupKeyColumnID]; !ok {
			return fmt.Errorf("write_to_table dedupKeyColumnId %q must be mapped in columnMappings", cfg.DedupKeyColumnID)
		}
	}
	return nil
}

func (e *Engine) executeWriteToTable(ctx context.Context, req *utils.ExecutionRequest, cfg *WriteToTableConfig) (*utils.ExecutionResult, error) {
	currentHop := req.HopDepth
	if cfg.HopDepth > currentHop {
		currentHop = cfg.HopDepth
	}
	nextHop := currentHop + 1
	if nextHop > MaxCrossTableHopDepth {
		return utils.NewFailedResult(fmt.Errorf("%w: hop depth %d exceeds maximum of %d", ErrCrossTableHopLimitExceeded, nextHop, MaxCrossTableHopDepth)), nil
	}

	if err := validateWriteToTableConfig(cfg); err != nil {
		return utils.NewFailedResult(err), nil
	}
	if e.dataManager == nil {
		return utils.NewFailedResult(fmt.Errorf("write_to_table requires data manager")), nil
	}

	if cfg.DedupKeyColumnID != "" {
		if err := e.dataManager.CheckCrossTableTarget(ctx, req.TableID, cfg.TargetTableID, cfg.DedupKeyColumnID); err != nil {
			return utils.NewFailedResult(fmt.Errorf("write_to_table dedupKeyColumnId: %w", err)), nil
		}
	}

	targetColIDs := make([]string, 0, len(cfg.ColumnMappings))
	for targetColID := range cfg.ColumnMappings {
		targetColIDs = append(targetColIDs, targetColID)
	}
	sort.Strings(targetColIDs)

	resolvedValues := make(map[string]any, len(targetColIDs))
	for _, targetColID := range targetColIDs {
		if targetColID != cfg.DedupKeyColumnID {
			if err := e.dataManager.CheckCrossTableTarget(ctx, req.TableID, cfg.TargetTableID, targetColID); err != nil {
				return utils.NewFailedResult(fmt.Errorf("write_to_table target column %q: %w", targetColID, err)), nil
			}
		}
		val, err := e.resolveWriteToTableValue(ctx, req, cfg.ColumnMappings[targetColID])
		if err != nil {
			return utils.NewFailedResult(fmt.Errorf("write_to_table resolve column %q: %w", targetColID, err)), nil
		}
		resolvedValues[targetColID] = val
	}

	dedupKeyStr := ""
	if cfg.DedupKeyColumnID != "" {
		if rawKey, exists := resolvedValues[cfg.DedupKeyColumnID]; exists && rawKey != nil {
			if s, ok := utils.FormatScalarValue(rawKey); ok {
				dedupKeyStr = s
			} else {
				dedupKeyStr = fmt.Sprintf("%v", rawKey)
			}
		}
	}

	targetRowID, created, err := e.dataManager.UpsertRowByKey(
		ctx,
		req.TableID,
		cfg.TargetTableID,
		cfg.DedupKeyColumnID,
		dedupKeyStr,
		req.UserID,
		resolvedValues,
	)
	if err != nil {
		return utils.NewFailedResult(fmt.Errorf("write_to_table upsert failed: %w", err)), nil
	}

	triggeredCols, err := e.fireDestinationAutoTriggers(ctx, req, cfg.TargetTableID, targetRowID, targetColIDs, created, nextHop)
	if err != nil {
		return utils.NewFailedResult(fmt.Errorf("write_to_table destination auto_trigger failed: %w", err)), nil
	}

	return utils.NewCompletedResult(
		map[string]any{
			"rowId":     targetRowID,
			"created":   created,
			"hopDepth":  nextHop,
			"triggered": triggeredCols,
		},
		map[string]any{
			"source":          "write_to_table",
			"target_table_id": cfg.TargetTableID,
			"target_row_id":   targetRowID,
			"created":         created,
			"hop_depth":       nextHop,
		},
	), nil
}

var wttSinglePlaceholderRe = regexp.MustCompile(`^\{\{([^}]+)\}\}$`)
var wttTemplateVarRe = regexp.MustCompile(`\{\{([^}]+)\}\}`)

func (e *Engine) resolveWriteToTableValue(ctx context.Context, req *utils.ExecutionRequest, sourceExpr string) (any, error) {
	trimmed := strings.TrimSpace(sourceExpr)
	if trimmed == "" {
		return nil, nil
	}

	if m := wttSinglePlaceholderRe.FindStringSubmatch(trimmed); len(m) == 2 {
		key := strings.TrimSpace(m[1])
		return e.lookupSourceColumnValue(ctx, req, key)
	}

	if strings.Contains(sourceExpr, "{{") {
		var lookupErr error
		substituted := wttTemplateVarRe.ReplaceAllStringFunc(sourceExpr, func(placeholder string) string {
			inner := strings.TrimSpace(placeholder[2 : len(placeholder)-2])
			val, err := e.lookupSourceColumnValue(ctx, req, inner)
			if err != nil && lookupErr == nil {
				lookupErr = err
				return ""
			}
			if val == nil {
				return ""
			}
			if s, ok := utils.FormatScalarValue(val); ok {
				return s
			}
			return fmt.Sprintf("%v", val)
		})
		if lookupErr != nil {
			return nil, lookupErr
		}
		return substituted, nil
	}

	if req.CellData != nil {
		if cell, ok := req.CellData[trimmed]; ok {
			if cell == nil {
				return nil, nil
			}
			return cell.Value, nil
		}
	}
	if req.ColumnMapping != nil {
		if colID, ok := req.ColumnMapping[trimmed]; ok && req.CellData != nil {
			if cell, exists := req.CellData[colID]; exists {
				if cell == nil {
					return nil, nil
				}
				return cell.Value, nil
			}
		}
	}
	if _, err := uuid.Parse(trimmed); err == nil {
		return e.lookupSourceColumnValue(ctx, req, trimmed)
	}

	return sourceExpr, nil
}

func (e *Engine) lookupSourceColumnValue(ctx context.Context, req *utils.ExecutionRequest, key string) (any, error) {
	colID := key
	if req.ColumnMapping != nil {
		if mapped, ok := req.ColumnMapping[key]; ok && mapped != "" {
			colID = mapped
		}
	}
	if req.CellData != nil {
		if cell, ok := req.CellData[colID]; ok {
			if cell == nil {
				return nil, nil
			}
			return cell.Value, nil
		}
	}
	if e.dataManager != nil && req.RowId != "" {
		cell, err := e.dataManager.GetCell(ctx, req.RowId, colID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil
			}
			return nil, err
		}
		if cell == nil {
			return nil, nil
		}
		return cell.Value, nil
	}
	return nil, nil
}

func (e *Engine) fireDestinationAutoTriggers(
	ctx context.Context,
	req *utils.ExecutionRequest,
	targetTableID string,
	targetRowID string,
	writtenColIDs []string,
	created bool,
	nextHop int,
) ([]string, error) {
	if e.dataManager == nil {
		return nil, nil
	}
	destCols, err := e.dataManager.GetTableColumns(ctx, targetTableID)
	if err != nil {
		return nil, fmt.Errorf("fetch destination columns for %s: %w", targetTableID, err)
	}

	targetColumnIDs := findDestinationAutoTriggerColumns(destCols, writtenColIDs, created)
	var skipColumnIDs map[string][]string // by target
	if len(targetColumnIDs) > 0 {
		if rest := e.withoutPerRecordWaterfalls(ctx, destCols); len(rest) < len(destCols) {
			planned := targetColumnIDs
			targetColumnIDs = findDestinationAutoTriggerColumns(rest, writtenColIDs, created)
			skipColumnIDs = e.skippedDestinationColumns(ctx, targetTableID, destCols, rest, planned, targetColumnIDs)
		}
	}
	if len(targetColumnIDs) == 0 || e.eventPublisher == nil {
		return targetColumnIDs, nil
	}

	for _, colID := range targetColumnIDs {
		jobUUID, _ := uuid.NewV7()
		jobID := jobUUID.String()
		var userPtr *string
		if req.UserID != "" {
			u := req.UserID
			userPtr = &u
		}
		cID := colID
		payload := entities.EventPayload{
			EventType:              "workflow",
			TableInstanceID:        targetTableID,
			JobId:                  jobID,
			UserID:                 req.UserID,
			OrganizationID:         req.OrganizationID,
			WorkspaceID:            req.WorkspaceID,
			PlanTier:               req.PlanTier,
			ColumnID:               &cID,
			RunDownstream:          true,
			AutoTriggerOnly:        true,
			MaxConcurrentJobs:      req.MaxConcurrentJobs,
			MonthlyCellRunsLimit:   req.MonthlyCellRunsLimit,
			MaxCellPayloadBytes:    req.MaxCellPayloadBytes,
			PriorityQueue:          req.PriorityQueue,
			RowIDs:                 []string{targetRowID},
			Timestamp:              time.Now().UTC(),
			HopDepth:               nextHop,
			SkipColumnIDs:          skipColumnIDs[colID],
			AgentRestricted:        req.AgentRestricted,
			AgentApprovedColumnIDs: append([]string(nil), req.AgentApprovedColumnIDs...),
			AgentGrantID:           req.AgentGrantID,
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal destination auto_trigger payload: %w", err)
		}

		job := &entities.JobQueue{
			ID:              jobID,
			OrganizationID:  req.OrganizationID,
			TableInstanceID: targetTableID,
			JobType:         "auto_trigger",
			TargetType:      "column",
			TargetRows:      pq.StringArray{targetRowID},
			TargetColumns:   pq.StringArray{colID},
			StartingRow:     1,
			Status:          entities.JobStatusQueued,
			Priority:        5,
			MaxAttempts:     3,
			CreatedByUserID: userPtr,
		}
		if err := e.dataManager.CreateJobQueue(ctx, job); err != nil {
			return nil, fmt.Errorf("create destination auto_trigger job for column %s: %w", colID, err)
		}

		routingKey := "table.run"
		if payload.PriorityQueue {
			routingKey = "table.run.priority"
		}
		if err := e.eventPublisher.PublishWithRoutingKey(ctx, "texau.events", routingKey, body); err != nil {
			errMsg := err.Error()
			job.Status = entities.JobStatusFailed
			job.ErrorMessage = &errMsg
			if cleanupErr := e.dataManager.UpdateJobQueue(ctx, *job); cleanupErr != nil && e.logger != nil {
				e.logger.WithError(ctx, cleanupErr).WithField("job_id", jobID).Warn("Failed to mark unpublished destination auto_trigger job as failed")
			}
			return nil, fmt.Errorf("publish destination auto_trigger job %s: %w", jobID, err)
		}
	}

	return targetColumnIDs, nil
}

func findDestinationAutoTriggerColumns(destCols []*entities.TableColumn, writtenColIDs []string, created bool) []string {
	writtenSet := make(map[string]bool, len(writtenColIDs))
	for _, id := range writtenColIDs {
		writtenSet[id] = true
	}

	g := newDestGraph(destCols, false)

	feedsAutoTrigger := func(startID string) bool {
		if g.autoTrig[startID] {
			return true
		}
		if !g.pureDerived[startID] {
			return false
		}
		visited := map[string]bool{startID: true}
		queue := []string{startID}
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			for _, nextID := range g.dependents[curr] {
				if g.autoTrig[nextID] {
					return true
				}
				if g.pureDerived[nextID] && !visited[nextID] {
					visited[nextID] = true
					queue = append(queue, nextID)
				}
			}
		}
		return false
	}

	var matched []*entities.TableColumn
	for _, col := range destCols {
		if col == nil || g.regularChild[col.ID] {
			continue
		}
		if col.ColumnType != "processor" && col.ColumnType != "derived" && col.ColumnType != "out" {
			continue
		}
		if !feedsAutoTrigger(col.ID) {
			continue
		}
		deps := g.depsByCol[col.ID]
		dependsOnWritten := false
		for _, depID := range deps {
			if writtenSet[depID] {
				dependsOnWritten = true
				break
			}
		}
		if dependsOnWritten || (created && len(deps) == 0 && g.autoTrig[col.ID]) {
			matched = append(matched, col)
		}
	}

	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].ColumnOrder != matched[j].ColumnOrder {
			return matched[i].ColumnOrder < matched[j].ColumnOrder
		}
		return matched[i].ID < matched[j].ID
	})

	// Prune any target already reached downstream by another target through the
	// destination auto-cascade graph so overlapping auto_trigger columns are not
	// queued and billed twice.
	reaches := make(map[string]map[string]bool, len(matched))
	for _, col := range matched {
		reaches[col.ID] = g.reachFrom(col.ID)
	}

	out := make([]string, 0, len(matched))
	for i, col := range matched {
		dominated := false
		for j, other := range matched {
			if i == j {
				continue
			}
			if reaches[other.ID][col.ID] && (!reaches[col.ID][other.ID] || j < i) {
				dominated = true
				break
			}
		}
		if !dominated {
			out = append(out, col.ID)
		}
	}
	return out
}

// destGraph is the auto-cascade graph of a table, as the executor follows it.
type destGraph struct {
	autoTrig          map[string]bool
	pureDerived       map[string]bool
	regularChild      map[string]bool
	regularChildrenOf map[string][]string
	depsByCol         map[string][]string
	dependents        map[string][]string
}

// newDestGraph builds the graph from the columns a write can start, or from all column types: the
// executor also goes on through a datasource column.
func newDestGraph(cols []*entities.TableColumn, allTypes bool) *destGraph {
	g := &destGraph{
		autoTrig:          make(map[string]bool, len(cols)),
		pureDerived:       make(map[string]bool, len(cols)),
		regularChild:      make(map[string]bool, len(cols)),
		regularChildrenOf: make(map[string][]string, len(cols)),
		depsByCol:         make(map[string][]string, len(cols)),
		dependents:        make(map[string][]string, len(cols)),
	}
	for _, col := range cols {
		if col == nil {
			continue
		}
		if col.ParentColumnID != nil && *col.ParentColumnID != "" &&
			(col.WaterfallGroupID == nil || *col.WaterfallGroupID == "") {
			g.regularChild[col.ID] = true
			g.regularChildrenOf[*col.ParentColumnID] = append(g.regularChildrenOf[*col.ParentColumnID], col.ID)
			continue
		}
		if !allTypes && col.ColumnType != "processor" && col.ColumnType != "derived" && col.ColumnType != "out" {
			continue
		}
		g.pureDerived[col.ID] = col.ColumnType == "derived" && !col.IsWaterfallParent()
		rs := parseDestRunSettings(col)
		if rs != nil {
			g.autoTrig[col.ID] = rs.AutoTrigger
		}
		deps := extractDestColumnDeps(col, rs)
		g.depsByCol[col.ID] = deps
		for _, depID := range deps {
			g.dependents[depID] = append(g.dependents[depID], col.ID)
		}
	}
	return g
}

// reachFrom returns the columns an auto-trigger run of startID goes on to.
func (g *destGraph) reachFrom(startID string) map[string]bool {
	visited := map[string]bool{startID: true}
	queue := []string{startID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		nexts := append([]string(nil), g.dependents[curr]...)
		nexts = append(nexts, g.regularChildrenOf[curr]...)
		for _, nextID := range nexts {
			if visited[nextID] {
				continue
			}
			if !g.autoTrig[nextID] && !g.pureDerived[nextID] && !g.regularChild[nextID] {
				continue
			}
			visited[nextID] = true
			queue = append(queue, nextID)
		}
	}
	delete(visited, startID)
	return visited
}

func rawConfigForDestColumn(col *entities.TableColumn) *string {
	if col.ColumnConfig != nil && *col.ColumnConfig != "" {
		return col.ColumnConfig
	}
	switch col.ColumnType {
	case "static", "processor":
		return col.ProcessorConfig
	case "derived":
		return col.DerivedConfig
	case "datasource":
		return col.DatasourceConfig
	case "out":
		return col.OutConfig
	default:
		return nil
	}
}

func parseDestRunSettings(col *entities.TableColumn) *entities.RunSettings {
	if col.RunSettings != nil && *col.RunSettings != "" {
		var rs entities.RunSettings
		if json.Unmarshal([]byte(*col.RunSettings), &rs) == nil {
			return &rs
		}
	}
	raw := rawConfigForDestColumn(col)
	if raw == nil || *raw == "" {
		return nil
	}
	var wrapper struct {
		RunSettings *entities.RunSettings `json:"run_settings"`
	}
	if json.Unmarshal([]byte(*raw), &wrapper) == nil {
		return wrapper.RunSettings
	}
	return nil
}

func extractDestColumnDeps(col *entities.TableColumn, rs *entities.RunSettings) []string {
	seen := make(map[string]bool)
	var deps []string
	add := func(id string) {
		id = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(id), "?"))
		if id == "" || id == col.ID || seen[id] {
			return
		}
		seen[id] = true
		deps = append(deps, id)
	}

	addRefsInString := func(s string) {
		for _, m := range wttTemplateVarRe.FindAllStringSubmatch(s, -1) {
			if len(m) > 1 {
				add(m[1])
			}
		}
	}

	if rs != nil {
		for _, dep := range rs.DependsOn {
			add(dep)
		}
		for _, trig := range rs.TriggerColumns {
			add(trig)
		}
		if rs.RunConditions != nil {
			var extractRC func(v interface{})
			extractRC = func(v interface{}) {
				switch rc := v.(type) {
				case string:
					addRefsInString(rc)
				case map[string]interface{}:
					if conds, ok := rc["conditions"].([]interface{}); ok {
						for _, cond := range conds {
							if cm, ok := cond.(map[string]interface{}); ok {
								if cid, ok := cm["columnId"].(string); ok {
									add(cid)
								}
							}
						}
					}
					if groups, ok := rc["groups"].([]interface{}); ok {
						for _, g := range groups {
							extractRC(g)
						}
					}
				}
			}
			extractRC(rs.RunConditions)
		}
	}

	raw := rawConfigForDestColumn(col)
	if raw != nil && *raw != "" {
		var cfg entities.ColumnConfig
		if json.Unmarshal([]byte(*raw), &cfg) == nil {
			addRefsInString(cfg.Formula)
			for _, val := range cfg.InputMapping {
				matches := wttTemplateVarRe.FindAllStringSubmatch(val, -1)
				if len(matches) > 0 {
					for _, m := range matches {
						if len(m) > 1 {
							add(m[1])
						}
					}
				} else if _, err := uuid.Parse(strings.TrimSpace(val)); err == nil {
					add(val)
				}
			}
			if cfg.PromptConfig != nil {
				addRefsInString(cfg.PromptConfig.UserPrompt)
				addRefsInString(cfg.PromptConfig.SystemPrompt)
			}
			if cfg.HTTPEndpoint != nil {
				addRefsInString(cfg.HTTPEndpoint.URL)
				addRefsInString(string(cfg.HTTPEndpoint.Body))
				for _, v := range cfg.HTTPEndpoint.Headers {
					addRefsInString(v)
				}
				for _, v := range cfg.HTTPEndpoint.QueryParams {
					addRefsInString(v)
				}
				for _, v := range cfg.HTTPEndpoint.PathParams {
					addRefsInString(v)
				}
			}
			if cfg.WriteToTable != nil {
				for _, val := range cfg.WriteToTable.ColumnMappings {
					matches := wttTemplateVarRe.FindAllStringSubmatch(val, -1)
					if len(matches) > 0 {
						for _, m := range matches {
							if len(m) > 1 {
								add(m[1])
							}
						}
					} else if _, err := uuid.Parse(strings.TrimSpace(val)); err == nil {
						add(val)
					}
				}
			}
		}
	}

	return deps
}
