package engines

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ohler55/ojg/jp"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal/redact"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// PollingHelper provides shared async-polling logic reused by the processor and datasource
// engines. Extracting this here means fixes to timeout handling, ctx-aware sleeps, auth
// injection, or retry policy only need to be made in one place.
type PollingHelper struct {
	logger     *clients.Logger
	httpClient *http.Client
	authHelper *utils.AuthHelper
}

// NewPollingHelper creates a PollingHelper. Pass the same httpClient and authHelper
// that the owning engine already uses so auth tokens / timeouts remain consistent.
func NewPollingHelper(logger *clients.Logger, httpClient *http.Client, authHelper *utils.AuthHelper) *PollingHelper {
	return &PollingHelper{
		logger:     logger,
		httpClient: httpClient,
		authHelper: authHelper,
	}
}

// ExtractJobID extracts the async job ID from the initial API response using JSONPath.
func (h *PollingHelper) ExtractJobID(responseBody []byte, jobIDPath string) (string, error) {
	var responseJSON interface{}
	if err := json.Unmarshal(responseBody, &responseJSON); err != nil {
		return "", fmt.Errorf("response is not valid JSON: %w", err)
	}

	path, err := jp.ParseString(jobIDPath)
	if err != nil {
		return "", fmt.Errorf("invalid JSONPath '%s': %w", jobIDPath, err)
	}

	results := path.Get(responseJSON)
	if len(results) == 0 {
		return "", fmt.Errorf("job ID not found at path '%s'", jobIDPath)
	}

	jobID := fmt.Sprintf("%v", results[0])
	if jobID == "" {
		return "", fmt.Errorf("extracted job ID is empty")
	}

	return jobID, nil
}

// ExtractJobStatus extracts and normalises (lower-cased) the job status from a poll
// response body using JSONPath.
func (h *PollingHelper) ExtractJobStatus(responseBody []byte, statusPath string) (string, error) {
	var responseJSON interface{}
	if err := json.Unmarshal(responseBody, &responseJSON); err != nil {
		return "", fmt.Errorf("poll response is not valid JSON: %w", err)
	}

	path, err := jp.ParseString(statusPath)
	if err != nil {
		return "", fmt.Errorf("invalid JSONPath '%s': %w", statusPath, err)
	}

	results := path.Get(responseJSON)
	if len(results) == 0 {
		return "", fmt.Errorf("status not found at path '%s'", statusPath)
	}

	status := strings.ToLower(fmt.Sprintf("%v", results[0]))
	return status, nil
}

// BuildPollRequest builds an HTTP request for a single polling attempt.
// {{id}} and {{jobId}} placeholders in the poll body are substituted with jobID,
// mirroring the same substitution already performed for the polling URL in
// entities.PollingConfig.BuildPollURL.
func (h *PollingHelper) BuildPollRequest(ctx context.Context, pollURL string, jobID string, config *entities.PollingConfig, authConfig, authCredentials map[string]interface{}) (*http.Request, error) {
	method := config.PollingMethod
	if method == "" {
		method = "GET"
	}

	var bodyBytes []byte
	if config.PollBody != nil {
		var err error
		bodyBytes, err = json.Marshal(config.PollBody)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal poll body: %w", err)
		}
		// Substitute {{id}} / {{jobId}} placeholders in the serialised body.
		if len(bodyBytes) > 0 {
			bodyStr := strings.ReplaceAll(string(bodyBytes), "{{id}}", jobID)
			bodyStr = strings.ReplaceAll(bodyStr, "{{jobId}}", jobID)
			bodyBytes = []byte(bodyStr)
		}
	}

	queryParams := make(map[string]string)
	headers := make(map[string]string)
	if len(bodyBytes) > 0 {
		h.authHelper.InjectAuth(queryParams, headers, &bodyBytes, authConfig, authCredentials)
	} else {
		h.authHelper.InjectAuth(queryParams, headers, nil, authConfig, authCredentials)
	}

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, pollURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create poll request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	for key, value := range config.PollHeaders {
		httpReq.Header.Set(key, value)
	}
	for key, value := range headers {
		httpReq.Header.Set(key, value)
	}

	q := httpReq.URL.Query()
	if config.PollingQueryParam != "" {
		q.Set(config.PollingQueryParam, jobID)
	}
	for key, value := range queryParams {
		q.Set(key, value)
	}
	if len(q) > 0 {
		httpReq.URL.RawQuery = q.Encode()
	}

	return httpReq, nil
}

// PollForCompletion polls the job status endpoint until the job completes, fails, or
// times out. The sleep between attempts is context-aware: cancelling the context
// unblocks immediately rather than waiting for the full poll interval.
func (h *PollingHelper) PollForCompletion(ctx context.Context, jobID string, config *entities.PollingConfig, authConfig, authCredentials map[string]interface{}) ([]byte, error) {
	pollURL := config.BuildPollURL(jobID)
	startTime := time.Now()
	timeout := config.GetTimeout()
	pollInterval := config.GetPollInterval()

	h.logger.WithFields(ctx, map[string]any{
		"job_id":           jobID,
		"poll_url":         pollURL,
		"poll_method":      config.PollingMethod,
		"max_attempts":     config.MaxPollingAttempts,
		"poll_interval_ms": config.PollingInterval,
		"timeout_ms":       config.TimeoutMs,
	}).Info("Starting polling loop")

	for attempt := 1; attempt <= config.MaxPollingAttempts; attempt++ {
		if time.Since(startTime) >= timeout {
			return nil, fmt.Errorf("polling timeout exceeded after %v", timeout)
		}

		// Default sleep for this iteration; overridden to Retry-After on 429.
		rateLimitSleep := pollInterval

		h.logger.WithFields(ctx, map[string]any{
			"attempt":    attempt,
			"max":        config.MaxPollingAttempts,
			"elapsed_ms": time.Since(startTime).Milliseconds(),
		}).Debug("Polling for job status")

		pollReq, err := h.BuildPollRequest(ctx, pollURL, jobID, config, authConfig, authCredentials)
		if err != nil {
			h.logger.WithError(ctx, err).Warn("Failed to build poll request, will retry")
		} else {
			resp, err := h.httpClient.Do(pollReq)
			if err != nil {
				h.logger.WithError(ctx, err).Warn("Poll request failed, will retry")
			} else {
				pollResponseBody, err := io.ReadAll(resp.Body)
				_ = resp.Body.Close()

				if err != nil {
					h.logger.WithError(ctx, err).Warn("Failed to read poll response body, will retry")
				} else if resp.StatusCode == 429 {
					retryAfterSec := utils.ParseRetryAfter(resp.Header.Get("Retry-After"), int(pollInterval.Seconds()))
					rateLimitSleep = time.Duration(retryAfterSec) * time.Second
					h.logger.WithFields(ctx, map[string]any{
						"retry_after_sec": retryAfterSec,
						"attempt":         attempt,
					}).Warn("Poll request rate-limited (429), sleeping for Retry-After duration")
				} else if resp.StatusCode >= 400 {
					h.logger.WithFields(ctx, map[string]any{
						"status_code": resp.StatusCode,
						"response":    redact.Reply(resp.StatusCode, pollResponseBody, 500),
					}).Warn("Poll request returned error status, will retry")
				} else {
					statusPath := config.GetStatusPath()
					status, err := h.ExtractJobStatus(pollResponseBody, statusPath)
					if err != nil {
						h.logger.WithError(ctx, err).Warn("Failed to extract job status, will retry")
					} else {
						h.logger.WithFields(ctx, map[string]any{
							"status":  status,
							"attempt": attempt,
						}).Debug("Extracted job status")

						if config.IsCompletionStatus(status) {
							h.logger.WithFields(ctx, map[string]any{
								"status":        status,
								"attempts":      attempt,
								"total_time_ms": time.Since(startTime).Milliseconds(),
							}).Info("Job completed successfully")
							return pollResponseBody, nil
						}

						if config.IsFailureStatus(status) {
							h.logger.WithFields(ctx, map[string]any{
								"status":   status,
								"attempt":  attempt,
								"response": redact.Message(string(pollResponseBody), 500),
							}).Error("Job failed with failure status")
							return nil, fmt.Errorf("job failed with status '%s'", status)
						}

						h.logger.WithFields(ctx, map[string]any{
							"status":  status,
							"attempt": attempt,
						}).Debug("Job still running, will continue polling")
					}
				}
			}
		}

		// Sleep after every iteration; 429 responses override this with Retry-After (context-aware).
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("context cancelled while polling: %w", ctx.Err())
		case <-time.After(rateLimitSleep):
		}
	}

	return nil, fmt.Errorf("max poll attempts (%d) exceeded", config.MaxPollingAttempts)
}
