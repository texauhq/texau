package processor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// cancelCreditsIfNeeded sends a credit cancellation message for regular processors
// or the last waterfall provider. For non-last waterfall providers, it logs and skips.
func (e *Engine) cancelCreditsIfNeeded(ctx context.Context, req *utils.ExecutionRequest, actionID string, actionRegistry *entities.ActionRegistry, isWaterfallProvider bool, waterfallTemplateID string) {
	richAPIVerified := req.UsesOwnRichAPIAccount
	creditsToCancel := e.extractCreditsFromPricing(actionRegistry.PricingConfig, false, richAPIVerified)
	if !isWaterfallProvider || e.isLastWaterfallProvider(ctx, waterfallTemplateID, actionID) {
		e.sendCreditMessage(ctx, req, "fail", creditsToCancel, actionID)
	} else {
		e.logger.WithFields(ctx, map[string]any{
			"action_id": actionID,
			"is_last":   false,
		}).Debug("Skipping cancel - not last waterfall provider, will try next provider")
	}
}

// executeAsyncAPICall handles async API calls that return job IDs and require polling
func (e *Engine) executeAsyncAPICall(ctx context.Context, req *utils.ExecutionRequest, actionID string, actionRegistry *entities.ActionRegistry, actionConfig, authConfig, authCredentials map[string]interface{}) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"action_id": actionID,
		"row_id":    req.RowId,
		"column_id": req.Node.ID,
	}).Info("Executing async API call with polling")

	// Determine if this is a waterfall provider (needed for ActionOutputFields logic)
	waterfallTemplateID := ""
	if req.Node.ColumnConfig != nil {
		waterfallTemplateID = req.Node.ColumnConfig.WaterfallTemplateID
	}
	isWaterfallProvider := waterfallTemplateID != "" && actionID != ""

	var waterfallTemplate *entities.WaterfallTemplate
	if isWaterfallProvider {
		wt, err := e.cacheManager.GetWaterfallTemplate(ctx, waterfallTemplateID)
		if err != nil {
			e.logger.WithError(ctx, err).Warn("Failed to get waterfall template for async provider")
		} else {
			waterfallTemplate = wt
		}
	}

	// Parse and validate polling config
	if actionRegistry.PollingConfig == nil || *actionRegistry.PollingConfig == "" {
		return utils.NewFailedResult(fmt.Errorf("polling config is required for async actions")), nil
	}

	pollingConfig, err := entities.ParsePollingConfig(*actionRegistry.PollingConfig)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to parse polling config")
		return utils.NewFailedResult(fmt.Errorf("invalid polling config: %w", err)), nil
	}

	pollingConfig.SetDefaults()

	if err := pollingConfig.Validate(); err != nil {
		e.logger.WithError(ctx, err).Error("Invalid polling config")
		return utils.NewFailedResult(fmt.Errorf("polling config validation failed: %w", err)), nil
	}

	// Step 1: Execute initial API call to get job ID
	e.logger.Debug(ctx, "Executing initial API call to get job ID")
	offset, cursor, limit := processorPaginationState(req)
	httpReq, err := e.buildHTTPRequest(ctx, req, actionConfig, authConfig, authCredentials, actionRegistry, offset, cursor, limit)
	if err != nil {
		// Check if this is a validation error using errors.As for type-safe checking
		var validationErr *utils.ValidationError
		if errors.As(err, &validationErr) {
			e.logger.WithError(ctx, err).Error("Input parameter validation failed")
			e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
			return utils.NewValidationFailedResult(err), nil
		}

		e.logger.WithError(ctx, err).Error("Failed to build initial HTTP request")
		return utils.NewFailedResult(fmt.Errorf("failed to build initial request: %w", err)), nil
	}

	// Execute initial HTTP request with retry logic
	retryConfig := utils.GetRetryConfig(actionConfig)
	maxRetries := utils.GetIntFromInterface(retryConfig["maxRetries"])
	retryDelay := utils.GetIntFromInterface(retryConfig["retryDelay"])
	rlConfig := ratelimit.ParseRateLimitConfig(actionRegistry.PricingConfig, actionID).WithScope(actionRegistry.PackageID, req.WorkspaceID, ratelimit.ScopeCredential(ctx, e.rateLimiter, req.CredentialAccountID()))

	var initialResponseBody []byte
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			delay := time.Duration(retryDelay) * time.Millisecond
			e.logger.WithFields(ctx, map[string]any{
				"attempt":  attempt,
				"delay_ms": delay.Milliseconds(),
			}).Debug("Retrying initial async API call")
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
				e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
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
		resp, err := e.clientForActionRequest(httpReq).Do(httpReq)
		if err != nil {
			if attempt < maxRetries {
				continue
			}
			e.logger.WithError(ctx, err).Error("Initial async API call failed after retries")
			e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
			return utils.NewFailedResult(fmt.Errorf("initial API call failed: %w", err)), nil
		}

		initialResponseBody, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			e.logger.WithError(ctx, err).Error("Failed to read initial async response body")
			e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
			return utils.NewFailedResult(fmt.Errorf("failed to read initial response: %w", err)), nil
		}

		outcome := ratelimit.ClassifyHTTPOutcome(resp.StatusCode, string(initialResponseBody), resp.Header.Get("Retry-After"))
		if outcome.Kind == ratelimit.HTTPOutcomeRateLimited {
			if e.rateLimiter != nil {
				e.rateLimiter.RecordExternalRateLimit(rlConfig.Key(), outcome.RetryAfter)
			}
			e.logger.WithFields(ctx, map[string]any{
				"action_id":       actionID,
				"retry_after_sec": int(outcome.RetryAfter.Seconds()),
				"attempt":         attempt,
			}).Warn("Provider returned 429 on initial async call, recorded backoff")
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
					e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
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

		if resp.StatusCode >= 400 {
			e.logger.WithFields(ctx, map[string]any{
				"status_code": resp.StatusCode,
				"response":    redact.Reply(resp.StatusCode, initialResponseBody, 500),
			}).Error("Initial async API call returned error status")
			e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
			// The user's own RichAPI balance is empty. Without the marker they are told the service is unavailable.
			if resp.StatusCode == 402 && req.UsesOwnRichAPIAccount {
				return utils.NewFailedResult(errors.New("richapi_insufficient_credits_byok: RichAPI replied 402 to the workspace's own key")), nil
			}
			return utils.NewFailedResult(fmt.Errorf("initial API returned status %d: %s", resp.StatusCode, string(initialResponseBody))), nil
		}

		if resp.StatusCode == 200 && strings.Contains(string(initialResponseBody), "validationErrors") {
			e.logger.WithFields(ctx, map[string]any{
				"response": redact.Message(string(initialResponseBody), 500),
			}).Error("Initial async API call returned validation errors")
			e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
			return utils.NewValidationFailedResult(fmt.Errorf("validation errors in initial response: %s", string(initialResponseBody))), nil

		}

		break
	}

	// Step 2: Extract job ID from initial response
	jobID, err := e.pollingHelper.ExtractJobID(initialResponseBody, pollingConfig.IdPath)
	if err != nil {
		e.logger.WithError(ctx, err).WithFields(map[string]any{
			"job_id_path": pollingConfig.IdPath,
			"response":    redact.Message(string(initialResponseBody), 500),
		}).Error("Failed to extract job ID from initial response")
		e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
		return utils.NewFailedResult(fmt.Errorf("could not extract job ID: %w", err)), nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"job_id": jobID,
	}).Info("Successfully extracted job ID, starting polling")

	// Step 3: Poll for completion
	finalResponse, err := e.pollingHelper.PollForCompletion(ctx, jobID, pollingConfig, authConfig, authCredentials)
	if err != nil {
		e.logger.WithError(ctx, err).WithFields(map[string]any{
			"job_id": jobID,
		}).Error("Polling failed")
		e.cancelCreditsIfNeeded(ctx, req, actionID, actionRegistry, isWaterfallProvider, waterfallTemplateID)
		return utils.NewFailedResult(fmt.Errorf("polling failed: %w", err)), nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"job_id": jobID,
	}).Info("Polling completed successfully, processing final response")

	// Step 4: Process final response using existing logic
	return e.processAPIResponse(ctx, req, finalResponse, false, actionRegistry, waterfallTemplate)
}
