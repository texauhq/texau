package datasource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// executeAsyncAPICall handles async datasource API calls that return job IDs and require polling.
// It makes the initial API call, extracts a job ID, polls until completion (or timeout/failure),
// and returns the final response body as raw bytes.
// The caller (executeAPICall) continues the normal flow: LRU caching, processAPIResponse,
// and offset persistence all work as usual on the returned response bytes.
func (e *Engine) executeAsyncAPICall(ctx context.Context, req *utils.ExecutionRequest, actionRegistry *entities.ActionRegistry, actionPackage *entities.ActionPackage, actionConfig, authConfig, authCredentials map[string]interface{}, offset int, cursor string, limit int) ([]byte, error) {
	e.logger.WithFields(ctx, map[string]any{
		"action_id": actionRegistry.ID,
		"row_id":    req.RowId,
		"column_id": req.Node.ID,
	}).Info("Executing async datasource API call with polling")

	// Parse and validate polling config
	if actionRegistry.PollingConfig == nil || *actionRegistry.PollingConfig == "" {
		return nil, fmt.Errorf("polling config is required for async actions")
	}

	pollingConfig, err := entities.ParsePollingConfig(*actionRegistry.PollingConfig)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to parse polling config")
		return nil, fmt.Errorf("invalid polling config: %w", err)
	}

	pollingConfig.SetDefaults()

	if err := pollingConfig.Validate(); err != nil {
		e.logger.WithError(ctx, err).Error("Invalid polling config")
		return nil, fmt.Errorf("polling config validation failed: %w", err)
	}

	// Step 1: Build and execute initial API call to obtain job ID
	e.logger.Debug(ctx, "Executing initial datasource API call to get job ID")
	httpReq, err := e.buildHTTPRequest(ctx, req, actionConfig, authConfig, authCredentials, actionPackage, actionRegistry, offset, cursor, limit)
	if err != nil {
		e.logger.WithError(ctx, err).Error("Failed to build initial HTTP request for async datasource")
		return nil, fmt.Errorf("failed to build initial request: %w", err)
	}

	// Execute initial HTTP request with retry logic
	retryConfig := utils.GetRetryConfig(actionConfig)
	// The retry worker resumes a row, so it cannot park a whole-column import.
	dripScheduler := e.dripScheduler
	if req.DeferDatasourceOffset && req.RowId == "" {
		dripScheduler = nil
	}
	rlConfig := ratelimit.ParseRateLimitConfig(actionRegistry.PricingConfig, actionRegistry.ID).WithScope(actionRegistry.PackageID, req.WorkspaceID, ratelimit.ScopeCredential(ctx, e.rateLimiter, req.CredentialAccountID()))
	maxRetries := utils.GetIntFromInterface(retryConfig["maxRetries"])
	retryDelay := utils.GetIntFromInterface(retryConfig["retryDelay"])

	var initialResponseBody []byte
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			delay := time.Duration(retryDelay) * time.Millisecond
			e.logger.WithFields(ctx, map[string]any{
				"attempt":  attempt,
				"delay_ms": delay.Milliseconds(),
			}).Debug("Retrying initial async datasource API call")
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

		resp, err := e.httpClient.Do(httpReq)
		if err != nil {
			if attempt < maxRetries {
				continue
			}
			e.logger.WithError(ctx, err).Error("Initial async datasource API call failed after retries")
			return nil, fmt.Errorf("initial API call failed: %w", err)
		}

		initialResponseBody, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			e.logger.WithError(ctx, err).Error("Failed to read initial async datasource response body")
			return nil, fmt.Errorf("failed to read initial response: %w", err)
		}

		outcome := ratelimit.ClassifyHTTPOutcome(resp.StatusCode, string(initialResponseBody), resp.Header.Get("Retry-After"))
		if outcome.Kind == ratelimit.HTTPOutcomeRateLimited {
			if e.rateLimiter != nil {
				e.rateLimiter.RecordExternalRateLimit(rlConfig.Key(), outcome.RetryAfter)
			}
			e.logger.WithFields(ctx, map[string]any{
				"action_id":       actionRegistry.ID,
				"retry_after_sec": int(outcome.RetryAfter.Seconds()),
				"attempt":         attempt,
			}).Warn("Provider returned 429 on initial async datasource call, recorded backoff")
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

		if resp.StatusCode >= 400 {
			e.logger.WithFields(ctx, map[string]any{
				"status_code": resp.StatusCode,
				"response":    redact.Reply(resp.StatusCode, initialResponseBody, 500),
			}).Error("Initial async datasource API call returned error status")
			if resp.StatusCode == 404 {
				return nil, &engines.HTTPError{
					StatusCode: resp.StatusCode,
					Message:    fmt.Sprintf("API returned 404 Not Found: %s", string(initialResponseBody)),
					Body:       string(initialResponseBody),
				}
			}
			// The user's own RichAPI balance is empty. Without the marker they are told to contact support.
			if resp.StatusCode == 402 && req.UsesOwnRichAPIAccount {
				return nil, errors.New("richapi_insufficient_credits_byok: RichAPI replied 402 to the workspace's own key")
			}
			return nil, fmt.Errorf("initial API returned status %d: %s", resp.StatusCode, string(initialResponseBody))
		}

		break
	}

	// Step 2: Extract job ID from initial response
	jobID, err := e.pollingHelper.ExtractJobID(initialResponseBody, pollingConfig.IdPath)
	if err != nil {
		e.logger.WithError(ctx, err).WithFields(map[string]any{
			"job_id_path": pollingConfig.IdPath,
			"response":    redact.Message(string(initialResponseBody), 500),
		}).Error("Failed to extract job ID from initial datasource response")
		return nil, fmt.Errorf("could not extract job ID: %w", err)
	}

	e.logger.WithFields(ctx, map[string]any{
		"job_id": jobID,
	}).Info("Successfully extracted job ID from datasource, starting polling")

	// Step 3: Poll until completion, failure, or timeout
	finalResponse, err := e.pollingHelper.PollForCompletion(ctx, jobID, pollingConfig, authConfig, authCredentials)
	if err != nil {
		e.logger.WithError(ctx, err).WithFields(map[string]any{
			"job_id": jobID,
		}).Error("Datasource polling failed")
		return nil, fmt.Errorf("polling failed: %w", err)
	}

	e.logger.WithFields(ctx, map[string]any{
		"job_id": jobID,
	}).Info("Datasource polling completed successfully, returning final response")

	return finalResponse, nil
}
