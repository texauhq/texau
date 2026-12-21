package engines

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// newTestPollingHelper creates a PollingHelper suitable for unit tests.
// Pass a non-nil httpClient to point at an httptest.Server; nil gives a default 5s client.
func newTestPollingHelper(t *testing.T, httpClient *http.Client) *PollingHelper {
	t.Helper()
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	authHelper := utils.NewAuthHelper(logger, httpClient)
	return NewPollingHelper(logger, httpClient, authHelper)
}

// minPollingConfig returns a valid, minimal PollingConfig pointing at pollURL.
// PollingInterval is intentionally short (50 ms) so tests finish quickly.
func minPollingConfig(pollURL string) *entities.PollingConfig {
	return &entities.PollingConfig{
		Enabled:            true,
		IdPath:             "$.job_id",
		PollingUrl:         pollURL,
		PollingMethod:      "GET",
		PollingInterval:    50,
		MaxPollingAttempts: 10,
		TimeoutMs:          5000,
		SuccessCondition: &entities.SuccessCondition{
			StatusPath:   "$.status",
			SuccessValue: "completed",
		},
		FailureCondition: &entities.FailureCondition{
			StatusPath:    "$.status",
			FailureValues: []string{"failed", "error"},
		},
	}
}

// jsonBody serialises v and returns the bytes — test helper only.
func jsonBody(t *testing.T, v interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}

// ---------------------------------------------------------------------------
// ExtractJobID
// ---------------------------------------------------------------------------

func TestExtractJobID(t *testing.T) {
	h := newTestPollingHelper(t, nil)

	t.Run("extracts string job ID at top-level path", func(t *testing.T) {
		id, err := h.ExtractJobID(jsonBody(t, map[string]any{"job_id": "abc-123"}), "$.job_id")
		require.NoError(t, err)
		assert.Equal(t, "abc-123", id)
	})

	t.Run("converts numeric job ID to string", func(t *testing.T) {
		id, err := h.ExtractJobID(jsonBody(t, map[string]any{"id": 42}), "$.id")
		require.NoError(t, err)
		assert.Equal(t, "42", id)
	})

	t.Run("extracts nested job ID", func(t *testing.T) {
		body := jsonBody(t, map[string]any{"data": map[string]any{"job": map[string]any{"id": "nested-id"}}})
		id, err := h.ExtractJobID(body, "$.data.job.id")
		require.NoError(t, err)
		assert.Equal(t, "nested-id", id)
	})

	t.Run("invalid JSON returns error", func(t *testing.T) {
		_, err := h.ExtractJobID([]byte(`not json`), "$.job_id")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not valid JSON")
	})

	t.Run("path not found returns error", func(t *testing.T) {
		_, err := h.ExtractJobID(jsonBody(t, map[string]any{"other": "field"}), "$.job_id")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "job ID not found")
	})

	t.Run("invalid JSONPath returns error", func(t *testing.T) {
		_, err := h.ExtractJobID(jsonBody(t, map[string]any{"job_id": "x"}), "[[[invalid")
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// ExtractJobStatus
// ---------------------------------------------------------------------------

func TestExtractJobStatus(t *testing.T) {
	h := newTestPollingHelper(t, nil)

	t.Run("upper-case status is lower-cased", func(t *testing.T) {
		status, err := h.ExtractJobStatus(jsonBody(t, map[string]any{"status": "COMPLETED"}), "$.status")
		require.NoError(t, err)
		assert.Equal(t, "completed", status)
	})

	t.Run("mixed-case status is lower-cased", func(t *testing.T) {
		status, err := h.ExtractJobStatus(jsonBody(t, map[string]any{"status": "Running"}), "$.status")
		require.NoError(t, err)
		assert.Equal(t, "running", status)
	})

	t.Run("already lower-case status is returned unchanged", func(t *testing.T) {
		status, err := h.ExtractJobStatus(jsonBody(t, map[string]any{"status": "failed"}), "$.status")
		require.NoError(t, err)
		assert.Equal(t, "failed", status)
	})

	t.Run("invalid JSON returns error", func(t *testing.T) {
		_, err := h.ExtractJobStatus([]byte(`bad`), "$.status")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not valid JSON")
	})

	t.Run("path not found returns error", func(t *testing.T) {
		_, err := h.ExtractJobStatus(jsonBody(t, map[string]any{"other": "val"}), "$.status")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "status not found")
	})

	t.Run("nested status path", func(t *testing.T) {
		body := jsonBody(t, map[string]any{"job": map[string]any{"state": "PENDING"}})
		status, err := h.ExtractJobStatus(body, "$.job.state")
		require.NoError(t, err)
		assert.Equal(t, "pending", status)
	})
}

// ---------------------------------------------------------------------------
// BuildPollRequest
// ---------------------------------------------------------------------------

func TestBuildPollRequest(t *testing.T) {
	h := newTestPollingHelper(t, nil)
	ctx := context.Background()

	t.Run("GET request, no body, no query param", func(t *testing.T) {
		cfg := minPollingConfig("https://api.example.com/status")
		req, err := h.BuildPollRequest(ctx, "https://api.example.com/status", "job-1", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Nil(t, req.Body)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
	})

	t.Run("defaults to GET when PollingMethod is empty", func(t *testing.T) {
		cfg := minPollingConfig("https://api.example.com/status")
		cfg.PollingMethod = ""
		req, err := h.BuildPollRequest(ctx, "https://api.example.com/status", "job-1", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, http.MethodGet, req.Method)
	})

	t.Run("POST with body substitutes {{id}} and {{jobId}} placeholders", func(t *testing.T) {
		cfg := minPollingConfig("https://api.example.com/status")
		cfg.PollingMethod = "POST"
		cfg.PollBody = map[string]string{"id_field": "{{id}}", "job_field": "{{jobId}}"}

		req, err := h.BuildPollRequest(ctx, "https://api.example.com/status", "job-99", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, http.MethodPost, req.Method)
		require.NotNil(t, req.Body)

		var body map[string]string
		require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		assert.Equal(t, "job-99", body["id_field"], "{{id}} should be replaced")
		assert.Equal(t, "job-99", body["job_field"], "{{jobId}} should be replaced")
	})

	t.Run("PollingQueryParam is appended to URL query string", func(t *testing.T) {
		cfg := minPollingConfig("https://api.example.com/status")
		cfg.PollingQueryParam = "run_id"

		req, err := h.BuildPollRequest(ctx, "https://api.example.com/status", "abc-456", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "abc-456", req.URL.Query().Get("run_id"))
	})

	t.Run("custom PollHeaders are applied", func(t *testing.T) {
		cfg := minPollingConfig("https://api.example.com/status")
		cfg.PollHeaders = map[string]string{
			"X-Custom-Token": "tok-xyz",
			"X-Version":      "2",
		}

		req, err := h.BuildPollRequest(ctx, "https://api.example.com/status", "j1", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "tok-xyz", req.Header.Get("X-Custom-Token"))
		assert.Equal(t, "2", req.Header.Get("X-Version"))
	})

	t.Run("Content-Type is always application/json", func(t *testing.T) {
		cfg := minPollingConfig("https://api.example.com/status")
		req, err := h.BuildPollRequest(ctx, "https://api.example.com/status", "j1", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
	})

	t.Run("request carries the context", func(t *testing.T) {
		type ctxKey struct{}
		ctx2 := context.WithValue(ctx, ctxKey{}, "sentinel")
		cfg := minPollingConfig("https://api.example.com/status")
		req, err := h.BuildPollRequest(ctx2, "https://api.example.com/status", "j1", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "sentinel", req.Context().Value(ctxKey{}))
	})
}

// ---------------------------------------------------------------------------
// PollForCompletion
// ---------------------------------------------------------------------------

func TestPollForCompletion(t *testing.T) {
	t.Run("returns body immediately on first successful response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"completed","result":"ok"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")

		body, err := h.PollForCompletion(context.Background(), "job-1", cfg, nil, nil)
		require.NoError(t, err)
		assert.Contains(t, string(body), "completed")
	})

	t.Run("poll URL {{id}} placeholder is substituted with jobID", func(t *testing.T) {
		var gotPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"completed"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/jobs/{{id}}/status")

		_, err := h.PollForCompletion(context.Background(), "job-xyz", cfg, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "/jobs/job-xyz/status", gotPath)
	})

	t.Run("retries on 5xx responses then succeeds", func(t *testing.T) {
		var callCount int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			n := atomic.AddInt32(&callCount, 1)
			if n < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"not ready"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"completed"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")

		body, err := h.PollForCompletion(context.Background(), "job-2", cfg, nil, nil)
		require.NoError(t, err)
		assert.Contains(t, string(body), "completed")
		assert.GreaterOrEqual(t, atomic.LoadInt32(&callCount), int32(3), "should have retried at least 3 times")
	})

	t.Run("returns running status multiple times before completing", func(t *testing.T) {
		var callCount int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			n := atomic.AddInt32(&callCount, 1)
			w.Header().Set("Content-Type", "application/json")
			if n < 4 {
				_, _ = w.Write([]byte(`{"status":"running"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"completed"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")

		body, err := h.PollForCompletion(context.Background(), "job-3", cfg, nil, nil)
		require.NoError(t, err)
		assert.Contains(t, string(body), "completed")
		assert.Equal(t, int32(4), atomic.LoadInt32(&callCount))
	})

	t.Run("returns error immediately on failure status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"failed"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")

		_, err := h.PollForCompletion(context.Background(), "job-4", cfg, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed")
	})

	t.Run("returns error on second failure value", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"error"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")

		_, err := h.PollForCompletion(context.Background(), "job-5", cfg, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error")
	})

	t.Run("returns error after max polling attempts exceeded", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"running"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")
		cfg.MaxPollingAttempts = 3

		_, err := h.PollForCompletion(context.Background(), "job-6", cfg, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "max poll attempts (3) exceeded")
	})

	t.Run("failure status value is case-insensitive", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			// API returns upper-case "FAILED" — should still match FailureValues ["failed"]
			_, _ = w.Write([]byte(`{"status":"FAILED"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")

		_, err := h.PollForCompletion(context.Background(), "job-7", cfg, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed")
	})

	t.Run("context cancellation unblocks sleep between polls", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			// Always running — won't complete on its own
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"running"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")
		cfg.MaxPollingAttempts = 100
		cfg.PollingInterval = 1000 // 1s between polls — context fires first

		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		start := time.Now()
		_, err := h.PollForCompletion(ctx, "job-8", cfg, nil, nil)
		elapsed := time.Since(start)

		require.Error(t, err)
		// Should have errored well before the 1s poll interval expired
		assert.Less(t, elapsed, 800*time.Millisecond, "ctx cancel should unblock the sleep immediately")
		assert.True(t,
			strings.Contains(err.Error(), "context") || strings.Contains(err.Error(), "deadline"),
			"expected a context-related error, got: %v", err)
	})

	t.Run("timeout exceeded error when no context deadline", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"running"}`))
		}))
		defer srv.Close()

		h := newTestPollingHelper(t, &http.Client{})
		cfg := minPollingConfig(srv.URL + "/status")
		// Very short timeout so the time.Since(startTime) >= timeout path is triggered
		cfg.TimeoutMs = 1 // 1ms — will expire before second attempt
		cfg.MaxPollingAttempts = 10
		cfg.PollingInterval = 500

		_, err := h.PollForCompletion(context.Background(), "job-9", cfg, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "timeout")
	})
}
