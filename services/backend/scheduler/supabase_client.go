package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SupabaseClient handles REST API communication with Supabase
type SupabaseClient struct {
	baseURL    string
	serviceKey string
	httpClient *http.Client
}

// NewSupabaseClient creates a new Supabase REST API client
func NewSupabaseClient(url, serviceKey string) *SupabaseClient {
	return &SupabaseClient{
		baseURL:    strings.TrimRight(url, "/"),
		serviceKey: serviceKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// ProviderConfig represents a row in provider_config table
type ProviderConfig struct {
	ActionID          string  `json:"action_id"`
	ActionKey         string  `json:"action_key"`
	ActionName        string  `json:"action_name"`
	PackageKey        string  `json:"package_key"`
	PackageName       string  `json:"package_name"`
	RateLimitPerMin   int     `json:"rate_limit_per_min"`
	RateLimitPerDay   int     `json:"rate_limit_per_day"`
	MonthlyQuota      *int    `json:"monthly_quota,omitempty"`
	AlertThresholdPct *int    `json:"alert_threshold_pct,omitempty"`
	CreditCostBasic   float64 `json:"credit_cost_basic"`
	IsActive          bool    `json:"is_active"`
	UpdatedAt         string  `json:"updated_at"`
}

// UsageSnapshot represents a row in provider_usage_snapshot table
type UsageSnapshot struct {
	ActionID          string  `json:"action_id"`
	PackageKey        string  `json:"package_key"`
	SnapshotTime      string  `json:"snapshot_time"`
	MinuteCount       int64   `json:"minute_count"`
	DayCount          int64   `json:"day_count"`
	DaySuccessCount   int64   `json:"day_success_count"`
	DayFailureCount   int64   `json:"day_failure_count"`
	DayCreditsUsed    float64 `json:"day_credits_used"`
	MonthCount        int64   `json:"month_count"`
	MonthSuccessCount int64   `json:"month_success_count"`
	MonthCreditsUsed  float64 `json:"month_credits_used"`
}

// DailySummary represents a row in provider_daily_summary table
type DailySummary struct {
	ActionID       string  `json:"action_id"`
	PackageKey     string  `json:"package_key"`
	SummaryDate    string  `json:"summary_date"`
	TotalCalls     int64   `json:"total_calls"`
	SuccessCalls   int64   `json:"success_calls"`
	FailedCalls    int64   `json:"failed_calls"`
	CreditsUsed    float64 `json:"credits_used"`
	AvgLatencyMs   float64 `json:"avg_latency_ms"`
	PeakMinuteRate int64   `json:"peak_minute_rate"`
}

// AlertRecord represents a row in alert_history table
type AlertRecord struct {
	AlertKey      string  `json:"alert_key"`
	ActionID      string  `json:"action_id"`
	PackageKey    string  `json:"package_key"`
	AlertType     string  `json:"alert_type"`
	AlertSeverity string  `json:"alert_severity"`
	Message       string  `json:"message"`
	CurrentUsage  float64 `json:"current_usage"`
	ThresholdPct  int     `json:"threshold_pct"`
	LimitValue    int64   `json:"limit_value"`
	AlertStatus   string  `json:"alert_status"`
	FiredAt       string  `json:"fired_at"`
	CooldownUntil string  `json:"cooldown_until"`
}

// UpsertProviderConfigs upserts provider configs to Supabase
func (c *SupabaseClient) UpsertProviderConfigs(ctx context.Context, configs []ProviderConfig) error {
	if len(configs) == 0 {
		return nil
	}
	return c.doRequest(ctx, "POST", "/rest/v1/provider_config?on_conflict=action_id", configs,
		map[string]string{
			"Prefer": "resolution=merge-duplicates",
		})
}

// InsertSnapshots inserts usage snapshots to Supabase
func (c *SupabaseClient) InsertSnapshots(ctx context.Context, snapshots []UsageSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	return c.doRequest(ctx, "POST", "/rest/v1/provider_usage_snapshot", snapshots, nil)
}

// UpsertDailySummaries upserts daily summaries to Supabase
func (c *SupabaseClient) UpsertDailySummaries(ctx context.Context, summaries []DailySummary) error {
	if len(summaries) == 0 {
		return nil
	}
	return c.doRequest(ctx, "POST", "/rest/v1/provider_daily_summary?on_conflict=action_id,summary_date", summaries,
		map[string]string{
			"Prefer": "resolution=merge-duplicates",
		})
}

// GetActiveProviderConfigs retrieves active provider configs from Supabase
func (c *SupabaseClient) GetActiveProviderConfigs(ctx context.Context) ([]ProviderConfig, error) {
	var configs []ProviderConfig
	err := c.doGetRequest(ctx, "/rest/v1/provider_config?is_active=eq.true&select=*", &configs)
	if err != nil {
		return nil, fmt.Errorf("failed to get provider configs: %w", err)
	}
	return configs, nil
}

// InsertAlertHistory inserts an alert record (ignores duplicates on alert_key)
func (c *SupabaseClient) InsertAlertHistory(ctx context.Context, alert AlertRecord) error {
	return c.doRequest(ctx, "POST", "/rest/v1/alert_history", []AlertRecord{alert},
		map[string]string{
			"Prefer": "resolution=ignore-duplicates",
		})
}

// CheckAlertCooldown checks if an alert is currently in cooldown
func (c *SupabaseClient) CheckAlertCooldown(ctx context.Context, alertKey string) (bool, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	path := fmt.Sprintf("/rest/v1/alert_history?alert_key=eq.%s&cooldown_until=gt.%s&select=alert_key", url.QueryEscape(alertKey), url.QueryEscape(now))

	var results []map[string]interface{}
	err := c.doGetRequest(ctx, path, &results)
	if err != nil {
		return false, fmt.Errorf("failed to check alert cooldown: %w", err)
	}
	return len(results) > 0, nil
}

// DeleteOldSnapshots deletes snapshots older than the given number of days
func (c *SupabaseClient) DeleteOldSnapshots(ctx context.Context, retentionDays int) (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays).Format(time.RFC3339)
	path := fmt.Sprintf("/rest/v1/provider_usage_snapshot?snapshot_time=lt.%s", cutoff)
	return c.doDeleteRequest(ctx, path)
}

// DeleteOldDailySummaries deletes daily summaries older than the given number of days
func (c *SupabaseClient) DeleteOldDailySummaries(ctx context.Context, retentionDays int) (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays).Format("2006-01-02")
	path := fmt.Sprintf("/rest/v1/provider_daily_summary?summary_date=lt.%s", cutoff)
	return c.doDeleteRequest(ctx, path)
}

// DeleteOldAlertHistory deletes alert history older than the given number of days
func (c *SupabaseClient) DeleteOldAlertHistory(ctx context.Context, retentionDays int) (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays).Format(time.RFC3339)
	path := fmt.Sprintf("/rest/v1/alert_history?fired_at=lt.%s", cutoff)
	return c.doDeleteRequest(ctx, path)
}

// doRequest performs a POST/PATCH request to Supabase REST API
func (c *SupabaseClient) doRequest(ctx context.Context, method, path string, body interface{}, extraHeaders map[string]string) error {
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to marshal request body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(jsonBody))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", c.serviceKey)
	req.Header.Set("Authorization", "Bearer "+c.serviceKey)

	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("supabase request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("supabase %s %s returned %d: %s", method, path, resp.StatusCode, string(respBody))
	}

	return nil
}

// doGetRequest performs a GET request to Supabase REST API
func (c *SupabaseClient) doGetRequest(ctx context.Context, path string, result interface{}) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("apikey", c.serviceKey)
	req.Header.Set("Authorization", "Bearer "+c.serviceKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("supabase request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("supabase GET %s returned %d: %s", path, resp.StatusCode, string(respBody))
	}

	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return fmt.Errorf("failed to decode supabase response: %w", err)
	}

	return nil
}

// doDeleteRequest performs a DELETE request and returns count of deleted rows
func (c *SupabaseClient) doDeleteRequest(ctx context.Context, path string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "DELETE", c.baseURL+path, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("apikey", c.serviceKey)
	req.Header.Set("Authorization", "Bearer "+c.serviceKey)
	req.Header.Set("Prefer", "return=minimal,count=exact")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("supabase delete request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("supabase DELETE %s returned %d: %s", path, resp.StatusCode, string(respBody))
	}

	// Parse count from Content-Range header (e.g., "*/5" means 5 rows deleted)
	contentRange := resp.Header.Get("Content-Range")
	if idx := strings.LastIndex(contentRange, "/"); idx >= 0 {
		countStr := contentRange[idx+1:]
		if countStr != "" && countStr != "*" {
			if count, err := strconv.Atoi(countStr); err == nil {
				return count, nil
			}
		}
	}

	return 0, nil
}
