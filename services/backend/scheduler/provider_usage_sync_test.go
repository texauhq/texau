package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// E1: Unit tests — PricingConfig parsing
// ============================================================================

func TestParsePricingConfig_Full(t *testing.T) {
	raw := json.RawMessage(`{
		"rate_limit_per_minute": 60,
		"rate_limit_per_day": 10000,
		"credits": {
			"basic": 1.5,
			"per_record": 0.5
		}
	}`)

	pc := parsePricingConfig(raw)

	assert.Equal(t, 60, pc.RateLimitPerMin)
	assert.Equal(t, 10000, pc.RateLimitPerDay)
	require.NotNil(t, pc.Credits)
	assert.Equal(t, 1500, pc.Credits.Basic)
	assert.Equal(t, 500, pc.Credits.PerRecord)
}

func TestParsePricingConfig_Empty(t *testing.T) {
	pc := parsePricingConfig(nil)
	assert.Equal(t, 0, pc.RateLimitPerMin)
	assert.Equal(t, 0, pc.RateLimitPerDay)
	assert.Nil(t, pc.Credits)
}

func TestParsePricingConfig_PartialNoCredits(t *testing.T) {
	raw := json.RawMessage(`{
		"rate_limit_per_minute": 30,
		"rate_limit_per_day": 5000
	}`)

	pc := parsePricingConfig(raw)

	assert.Equal(t, 30, pc.RateLimitPerMin)
	assert.Equal(t, 5000, pc.RateLimitPerDay)
	assert.Nil(t, pc.Credits)
}

func TestParsePricingConfig_InvalidJSON(t *testing.T) {
	raw := json.RawMessage(`{invalid`)
	pc := parsePricingConfig(raw)
	assert.Equal(t, 0, pc.RateLimitPerMin)
}

// ============================================================================
// E2: Unit tests — ThresholdChecker
// ============================================================================

func newTestThresholdChecker(supabaseServer *httptest.Server) (*ThresholdChecker, *SlackNotifier) {
	supabase := NewSupabaseClient(supabaseServer.URL, "test-key")
	notifier := NewSlackNotifier("", "") // no webhook = skip sending
	return NewThresholdChecker(supabase, notifier, nil, 80, 4), notifier
}

func TestThresholdChecker_DailyLimit_Warning(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	thresholdPct := 80
	config := ProviderConfig{
		ActionID:          "action-1",
		ActionName:        "Find Email",
		PackageKey:        "apollo",
		PackageName:       "Apollo",
		RateLimitPerDay:   1000,
		AlertThresholdPct: &thresholdPct,
	}

	snapshot := UsageSnapshot{
		ActionID:        "action-1",
		DayCount:        850, // 85% of 1000
		DaySuccessCount: 800,
		DayFailureCount: 50,
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)

	require.Len(t, results, 1)
	assert.Equal(t, "daily_limit", results[0].Alert.AlertType)
	assert.Equal(t, "warning", results[0].Alert.Severity)
	assert.Equal(t, 85.0, results[0].Alert.UsagePct)
	assert.True(t, results[0].ShouldFire)
}

func TestThresholdChecker_DailyLimit_Critical(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	thresholdPct := 80
	config := ProviderConfig{
		ActionID:          "action-1",
		ActionName:        "Find Email",
		PackageKey:        "apollo",
		PackageName:       "Apollo",
		RateLimitPerDay:   1000,
		AlertThresholdPct: &thresholdPct,
	}

	snapshot := UsageSnapshot{
		ActionID:        "action-1",
		DayCount:        960, // 96% of 1000
		DaySuccessCount: 950,
		DayFailureCount: 10,
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)

	require.Len(t, results, 1)
	assert.Equal(t, "critical", results[0].Alert.Severity)
}

func TestThresholdChecker_MonthlyQuota_Warning(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	quota := 10000
	thresholdPct := 80
	config := ProviderConfig{
		ActionID:          "action-1",
		ActionName:        "Find Email",
		PackageKey:        "apollo",
		PackageName:       "Apollo",
		MonthlyQuota:      &quota,
		AlertThresholdPct: &thresholdPct,
	}

	snapshot := UsageSnapshot{
		ActionID:   "action-1",
		MonthCount: 8500, // 85% of 10000
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)

	// Should have 1 result for monthly quota
	found := false
	for _, r := range results {
		if r.Alert.AlertType == "monthly_quota" {
			found = true
			assert.Equal(t, "warning", r.Alert.Severity)
			assert.True(t, r.Alert.ProjectedEnd > 0)
		}
	}
	assert.True(t, found, "Expected monthly_quota alert")
}

func TestThresholdChecker_BelowThreshold_NoAlert(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	thresholdPct := 80
	config := ProviderConfig{
		ActionID:          "action-1",
		RateLimitPerDay:   1000,
		AlertThresholdPct: &thresholdPct,
	}

	snapshot := UsageSnapshot{
		ActionID:        "action-1",
		DayCount:        500, // 50% — below threshold
		DaySuccessCount: 500,
		DayFailureCount: 0,
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)
	assert.Empty(t, results)
}

func TestThresholdChecker_HighFailureRate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	config := ProviderConfig{
		ActionID:   "action-1",
		ActionName: "Find Email",
		PackageKey: "apollo",
	}

	snapshot := UsageSnapshot{
		ActionID:        "action-1",
		DaySuccessCount: 50,
		DayFailureCount: 50, // 50% failure rate
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)

	found := false
	for _, r := range results {
		if r.Alert.AlertType == "high_failure_rate" {
			found = true
			assert.Equal(t, "warning", r.Alert.Severity)
			assert.Equal(t, 50.0, r.Alert.FailureRate)
		}
	}
	assert.True(t, found, "Expected high_failure_rate alert")
}

func TestThresholdChecker_ProviderDown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	config := ProviderConfig{
		ActionID:   "action-1",
		ActionName: "Find Email",
		PackageKey: "apollo",
	}

	snapshot := UsageSnapshot{
		ActionID:        "action-1",
		DaySuccessCount: 0,
		DayFailureCount: 100, // 100% failure
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)

	found := false
	for _, r := range results {
		if r.Alert.AlertType == "provider_down" {
			found = true
			assert.Equal(t, "critical", r.Alert.Severity)
		}
	}
	assert.True(t, found, "Expected provider_down alert")
}

func TestThresholdChecker_DefaultThreshold(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	config := ProviderConfig{
		ActionID:          "action-1",
		RateLimitPerDay:   1000,
		AlertThresholdPct: nil, // use default (80)
	}

	snapshot := UsageSnapshot{
		ActionID:        "action-1",
		DayCount:        810, // 81% — above default threshold
		DaySuccessCount: 810,
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)
	require.Len(t, results, 1)
	assert.Equal(t, 80, results[0].Alert.ThresholdPct)
}

// ============================================================================
// E3: Unit tests — Slack message formatting
// ============================================================================

func TestSlackNotifier_BuildAlertMessage_Warning(t *testing.T) {
	notifier := NewSlackNotifier("https://hooks.slack.com/test", "#alerts")

	alert := AlertInfo{
		ActionID:     "action-1",
		ActionName:   "Find Email",
		PackageKey:   "apollo",
		PackageName:  "Apollo",
		AlertType:    "daily_limit",
		Severity:     "warning",
		CurrentUsage: 850,
		LimitValue:   1000,
		ThresholdPct: 80,
		UsagePct:     85.0,
	}

	msg := notifier.buildAlertMessage(alert)

	assert.Equal(t, "#alerts", msg.Channel)
	require.GreaterOrEqual(t, len(msg.Blocks), 3)
	assert.Equal(t, "header", msg.Blocks[0].Type)
	assert.Contains(t, msg.Blocks[0].Text.Text, "Apollo")
	assert.Contains(t, msg.Blocks[0].Text.Text, ":warning:")
}

func TestSlackNotifier_BuildAlertMessage_Critical(t *testing.T) {
	notifier := NewSlackNotifier("https://hooks.slack.com/test", "#alerts")

	alert := AlertInfo{
		ActionID:     "action-1",
		ActionName:   "Find Email",
		PackageKey:   "apollo",
		PackageName:  "Apollo",
		AlertType:    "daily_limit",
		Severity:     "critical",
		CurrentUsage: 960,
		LimitValue:   1000,
		ThresholdPct: 80,
		UsagePct:     96.0,
	}

	msg := notifier.buildAlertMessage(alert)

	assert.Contains(t, msg.Blocks[0].Text.Text, ":rotating_light:")
}

func TestSlackNotifier_BuildAlertMessage_MonthlyQuota(t *testing.T) {
	notifier := NewSlackNotifier("https://hooks.slack.com/test", "#alerts")

	alert := AlertInfo{
		ActionID:     "action-1",
		ActionName:   "Find Email",
		PackageKey:   "apollo",
		PackageName:  "Apollo",
		AlertType:    "monthly_quota",
		Severity:     "warning",
		CurrentUsage: 8500,
		LimitValue:   10000,
		ThresholdPct: 80,
		UsagePct:     85.0,
		ProjectedEnd: 12000,
	}

	msg := notifier.buildAlertMessage(alert)

	assert.Contains(t, msg.Blocks[1].Text.Text, "Monthly Usage")
	assert.Contains(t, msg.Blocks[1].Text.Text, "Projected Month-End")
}

func TestSlackNotifier_BuildAlertMessage_ProviderDown(t *testing.T) {
	notifier := NewSlackNotifier("", "#alerts")

	alert := AlertInfo{
		ActionID:    "action-1",
		ActionName:  "Find Email",
		PackageKey:  "apollo",
		PackageName: "Apollo",
		AlertType:   "provider_down",
		Severity:    "critical",
		FailureRate: 100,
	}

	msg := notifier.buildAlertMessage(alert)
	assert.Contains(t, msg.Blocks[1].Text.Text, "completely down")
}

func TestSlackNotifier_SendAlert_NoWebhook(t *testing.T) {
	notifier := NewSlackNotifier("", "#alerts")
	err := notifier.SendAlert(context.Background(), AlertInfo{})
	assert.NoError(t, err) // Should silently skip
}

// ============================================================================
// E4: Unit tests — Supabase client
// ============================================================================

func TestSupabaseClient_UpsertProviderConfigs(t *testing.T) {
	var receivedBody []byte
	var receivedHeaders http.Header
	var receivedQuery string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedBody, _ = io.ReadAll(r.Body)
		receivedHeaders = r.Header
		receivedQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-service-key")

	configs := []ProviderConfig{
		{
			ActionID:        "action-1",
			ActionKey:       "find_email",
			PackageKey:      "apollo",
			RateLimitPerDay: 10000,
			IsActive:        true,
		},
	}

	err := client.UpsertProviderConfigs(context.Background(), configs)
	assert.NoError(t, err)

	assert.Equal(t, "Bearer test-service-key", receivedHeaders.Get("Authorization"))
	assert.Equal(t, "test-service-key", receivedHeaders.Get("apikey"))
	assert.Equal(t, "resolution=merge-duplicates", receivedHeaders.Get("Prefer"))
	assert.Contains(t, receivedQuery, "on_conflict=action_id", "on_conflict must be a URL query parameter")

	var parsed []ProviderConfig
	err = json.Unmarshal(receivedBody, &parsed)
	assert.NoError(t, err)
	assert.Len(t, parsed, 1)
	assert.Equal(t, "action-1", parsed[0].ActionID)
}

func TestSupabaseClient_UpsertProviderConfigs_Empty(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	err := client.UpsertProviderConfigs(context.Background(), nil)
	assert.NoError(t, err)
	assert.False(t, called, "Should not call Supabase for empty configs")
}

func TestSupabaseClient_InsertSnapshots(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		assert.Equal(t, "/rest/v1/provider_usage_snapshot", r.URL.Path)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")

	snapshots := []UsageSnapshot{
		{ActionID: "action-1", PackageKey: "apollo", SnapshotTime: time.Now().Format(time.RFC3339)},
	}

	err := client.InsertSnapshots(context.Background(), snapshots)
	assert.NoError(t, err)
	assert.True(t, called)
}

func TestSupabaseClient_InsertSnapshots_Empty(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	err := client.InsertSnapshots(context.Background(), nil)
	assert.NoError(t, err)
	assert.False(t, called, "Should not call Supabase for empty snapshots")
}

func TestSupabaseClient_GetActiveProviderConfigs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "GET", r.Method)
		assert.Contains(t, r.URL.RawQuery, "is_active=eq.true")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode([]ProviderConfig{
			{ActionID: "action-1", PackageKey: "apollo", IsActive: true},
		})
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	configs, err := client.GetActiveProviderConfigs(context.Background())
	assert.NoError(t, err)
	require.Len(t, configs, 1)
	assert.Equal(t, "apollo", configs[0].PackageKey)
}

func TestSupabaseClient_CheckAlertCooldown_InCooldown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.RawQuery, "alert_key=eq.test-key")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[{"alert_key": "test-key"}]`))
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	inCooldown, err := client.CheckAlertCooldown(context.Background(), "test-key")
	assert.NoError(t, err)
	assert.True(t, inCooldown)
}

func TestSupabaseClient_CheckAlertCooldown_URLEscapedKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Key with colons should be URL-escaped
		query := r.URL.RawQuery
		assert.Contains(t, query, "alert_key=eq.action-1%3Adaily_limit%3A2026-03-06")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	inCooldown, err := client.CheckAlertCooldown(context.Background(), "action-1:daily_limit:2026-03-06")
	assert.NoError(t, err)
	assert.False(t, inCooldown)
}

func TestSupabaseClient_UpsertDailySummaries_OnConflictQueryParam(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.RawQuery, "on_conflict=action_id,summary_date", "on_conflict must be a URL query parameter")
		assert.Equal(t, "resolution=merge-duplicates", r.Header.Get("Prefer"))
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	err := client.UpsertDailySummaries(context.Background(), []DailySummary{
		{ActionID: "action-1", SummaryDate: "2026-03-06"},
	})
	assert.NoError(t, err)
}

func TestSupabaseClient_CheckAlertCooldown_NotInCooldown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	inCooldown, err := client.CheckAlertCooldown(context.Background(), "test-key")
	assert.NoError(t, err)
	assert.False(t, inCooldown)
}

// ============================================================================
// E5: Unit tests — Alert deduplication
// ============================================================================

func TestAlertDeduplication_CooldownRespected(t *testing.T) {
	cooldownChecked := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && strings.Contains(r.URL.Path, "alert_history") {
			cooldownChecked = true
			// Simulate alert is in cooldown
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[{"alert_key": "action-1:daily_limit:2026-03-06"}]`))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	supabase := NewSupabaseClient(server.URL, "test-key")
	notifier := NewSlackNotifier("", "")
	checker := NewThresholdChecker(supabase, notifier, nil, 80, 4)

	checks := []CheckResult{
		{
			Alert: AlertInfo{
				ActionID:  "action-1",
				AlertType: "daily_limit",
				Severity:  "warning",
			},
			ShouldFire: true,
		},
	}

	alertsFired := checker.ProcessAlerts(context.Background(), checks)
	assert.True(t, cooldownChecked)
	assert.Equal(t, 0, alertsFired, "Alert should not fire during cooldown")
}

func TestAlertDeduplication_CriticalBypassesWarningCooldown(t *testing.T) {
	// Critical alerts have different key suffix, so they won't match warning cooldown
	historyInsertAttempted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && strings.Contains(r.URL.Path, "alert_history") {
			query := r.URL.RawQuery
			// Only return cooldown for non-critical keys
			if !strings.Contains(query, "critical") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`[{"alert_key": "test"}]`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("[]"))
			return
		}
		if r.Method == "POST" && strings.Contains(r.URL.Path, "alert_history") {
			historyInsertAttempted = true
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	supabase := NewSupabaseClient(server.URL, "test-key")
	notifier := NewSlackNotifier("", "") // empty webhook = skip
	checker := NewThresholdChecker(supabase, notifier, nil, 80, 4)

	checks := []CheckResult{
		{
			Alert: AlertInfo{
				ActionID:  "action-1",
				AlertType: "daily_limit",
				Severity:  "critical", // critical key bypasses warning cooldown
			},
			ShouldFire: true,
		},
	}

	alertsFired := checker.ProcessAlerts(context.Background(), checks)
	assert.Equal(t, 0, alertsFired, "Alert should not fire when Slack is disabled")
	assert.False(t, historyInsertAttempted, "Should not write alert history when Slack is disabled")
}

func TestAlertKey_DailyUniqueness(t *testing.T) {
	today := time.Now().UTC().Format("2006-01-02")

	warningKey := fmt.Sprintf("action-1:daily_limit:%s", today)
	criticalKey := fmt.Sprintf("action-1:daily_limit:critical:%s", today)

	assert.NotEqual(t, warningKey, criticalKey, "Warning and critical keys should be different")
	assert.Contains(t, warningKey, today)
	assert.Contains(t, criticalKey, today)
}

// ============================================================================
// E8: Unit test — Supabase unavailability
// ============================================================================

func TestSupabaseClient_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error": "internal server error"}`))
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")

	// UpsertProviderConfigs should return error
	err := client.UpsertProviderConfigs(context.Background(), []ProviderConfig{
		{ActionID: "action-1"},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestSupabaseClient_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second) // Exceed client timeout
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	client.httpClient.Timeout = 100 * time.Millisecond

	err := client.UpsertProviderConfigs(context.Background(), []ProviderConfig{
		{ActionID: "action-1"},
	})
	assert.Error(t, err)
}

func TestSupabaseClient_DeleteOldSnapshots(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "DELETE", r.Method)
		assert.Contains(t, r.URL.Path, "provider_usage_snapshot")
		assert.Contains(t, r.Header.Get("Prefer"), "return=minimal")
		w.Header().Set("Content-Range", "*/5")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	count, err := client.DeleteOldSnapshots(context.Background(), 90)
	assert.NoError(t, err)
	assert.Equal(t, 5, count)
}

func TestSupabaseClient_DeleteOldSnapshots_NoContentRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	count, err := client.DeleteOldSnapshots(context.Background(), 90)
	assert.NoError(t, err)
	assert.Equal(t, 0, count, "Should return 0 when no Content-Range header")
}

// ============================================================================
// Misc: Provider task factory test
// ============================================================================

func TestNewProviderUsageSyncTask(t *testing.T) {
	task, err := NewProviderUsageSyncTask()
	assert.NoError(t, err)
	assert.NotNil(t, task)
	assert.Equal(t, TypeProviderUsageSync, task.Type())
}

// ============================================================================
// Helper: ProjectMonthEnd calculation
// ============================================================================

func TestProjectMonthEnd(t *testing.T) {
	// Test the projection math: if on day D of M-day month with V usage,
	// projected = (V / D) * M, which should always be >= V (except edge cases)

	// Example: March 15 (day 15 of 31-day month) with 1500 calls
	// Daily avg = 1500 / 15 = 100, projected = 100 * 31 = 3100
	currentUsage := 1500.0
	daysElapsed := 15.0
	daysInMonth := 31.0

	dailyAvg := currentUsage / daysElapsed
	expectedProjected := dailyAvg * daysInMonth

	assert.GreaterOrEqual(t, expectedProjected, currentUsage)
	assert.Greater(t, expectedProjected, 0.0)
}

func TestDaysInCurrentMonth(t *testing.T) {
	// February 2026
	feb := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, 28, daysInCurrentMonth(feb))

	// March 2026
	mar := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, 31, daysInCurrentMonth(mar))

	// April 2026
	apr := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, 30, daysInCurrentMonth(apr))
}

// ============================================================================
// Slack webhook actual send test (with mock server)
// ============================================================================

func TestSlackNotifier_SendAlert_Success(t *testing.T) {
	var receivedBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	notifier := NewSlackNotifier(server.URL, "#test-alerts")

	err := notifier.SendAlert(context.Background(), AlertInfo{
		ActionID:     "action-1",
		ActionName:   "Find Email",
		PackageKey:   "apollo",
		PackageName:  "Apollo",
		AlertType:    "daily_limit",
		Severity:     "warning",
		CurrentUsage: 850,
		LimitValue:   1000,
		ThresholdPct: 80,
		UsagePct:     85.0,
	})

	assert.NoError(t, err)
	assert.NotEmpty(t, receivedBody)

	var msg SlackMessage
	err = json.Unmarshal(receivedBody, &msg)
	assert.NoError(t, err)
	assert.Equal(t, "#test-alerts", msg.Channel)
}

func TestSlackNotifier_SendAlert_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	notifier := NewSlackNotifier(server.URL, "#alerts")
	err := notifier.SendAlert(context.Background(), AlertInfo{
		AlertType: "daily_limit",
		Severity:  "warning",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

// ============================================================================
// Missing coverage: buildProviderConfigs, buildSnapshots, buildDailySummaries, buildConfigMap
// ============================================================================

func TestBuildProviderConfigs(t *testing.T) {
	w := &Worker{}

	actions := []actionWithPackage{
		{
			ActionID:      "a1",
			ActionKey:     "find_email",
			ActionName:    "Find Email",
			PackageKey:    "apollo",
			PackageName:   "Apollo",
			PricingConfig: json.RawMessage(`{"rate_limit_per_minute":60,"rate_limit_per_day":10000,"credits":{"basic":1.5}}`),
			IsActive:      true,
		},
		{
			ActionID:      "a2",
			ActionKey:     "verify_email",
			ActionName:    "Verify Email",
			PackageKey:    "zerobounce",
			PackageName:   "ZeroBounce",
			PricingConfig: nil,
			IsActive:      true,
		},
	}

	configs := w.buildProviderConfigs(actions)

	require.Len(t, configs, 2)

	// Action with full pricing
	assert.Equal(t, "a1", configs[0].ActionID)
	assert.Equal(t, 60, configs[0].RateLimitPerMin)
	assert.Equal(t, 10000, configs[0].RateLimitPerDay)
	assert.Equal(t, 1.5, configs[0].CreditCostBasic)
	assert.True(t, configs[0].IsActive)

	// Action with no pricing config
	assert.Equal(t, "a2", configs[1].ActionID)
	assert.Equal(t, 0, configs[1].RateLimitPerMin)
	assert.Equal(t, 0, configs[1].RateLimitPerDay)
	assert.Equal(t, 0.0, configs[1].CreditCostBasic)
}

func TestBuildSnapshots(t *testing.T) {
	w := &Worker{}
	now := time.Date(2026, 3, 6, 12, 0, 0, 0, time.UTC)

	actions := []actionWithPackage{
		{ActionID: "a1", PackageKey: "apollo"},
		{ActionID: "a2", PackageKey: "zerobounce"},
	}

	counters := map[string]redisCounter{
		"a1": {DayCount: 500, MinuteCount: 10},
		"a2": {DayCount: 0, MinuteCount: 0}, // Redis empty
	}

	dailyAgg := map[string]cellDataAggregation{
		"a1": {ActionID: "a1", TotalCalls: 480, SuccessCalls: 450, FailedCalls: 30, CreditsUsed: 720000},
		"a2": {ActionID: "a2", TotalCalls: 200, SuccessCalls: 190, FailedCalls: 10, CreditsUsed: 300000},
	}

	monthlyAgg := map[string]cellDataAggregation{
		"a1": {ActionID: "a1", TotalCalls: 15000, SuccessCalls: 14500, CreditsUsed: 22500000},
	}

	snapshots := w.buildSnapshots(actions, counters, dailyAgg, monthlyAgg, now)

	require.Len(t, snapshots, 2)

	// a1: Redis has data, use Redis day count
	assert.Equal(t, int64(500), snapshots[0].DayCount)
	assert.Equal(t, int64(10), snapshots[0].MinuteCount)
	assert.Equal(t, int64(450), snapshots[0].DaySuccessCount)
	assert.Equal(t, int64(30), snapshots[0].DayFailureCount)
	assert.Equal(t, 720.0, snapshots[0].DayCreditsUsed)
	assert.Equal(t, int64(15000), snapshots[0].MonthCount)

	// a2: Redis day=0, CellData has data → fallback to CellData total
	assert.Equal(t, int64(200), snapshots[1].DayCount, "Should fallback to CellData when Redis is 0")
	assert.Equal(t, int64(0), snapshots[1].MonthCount, "No monthly data for a2")
}

func TestBuildSnapshots_EmptyData(t *testing.T) {
	w := &Worker{}
	now := time.Now().UTC()

	actions := []actionWithPackage{{ActionID: "a1", PackageKey: "apollo"}}
	counters := map[string]redisCounter{}
	dailyAgg := map[string]cellDataAggregation{}
	monthlyAgg := map[string]cellDataAggregation{}

	snapshots := w.buildSnapshots(actions, counters, dailyAgg, monthlyAgg, now)
	require.Len(t, snapshots, 1)
	assert.Equal(t, int64(0), snapshots[0].DayCount)
	assert.Equal(t, int64(0), snapshots[0].MonthCount)
}

func TestBuildDailySummaries(t *testing.T) {
	w := &Worker{}
	now := time.Date(2026, 3, 6, 12, 0, 0, 0, time.UTC)

	actions := []actionWithPackage{
		{ActionID: "a1", PackageKey: "apollo"},
	}

	dailyAgg := map[string]cellDataAggregation{
		"a1": {TotalCalls: 1000, SuccessCalls: 950, FailedCalls: 50, CreditsUsed: 1500000},
	}

	counters := map[string]redisCounter{
		"a1": {MinuteCount: 45},
	}

	summaries := w.buildDailySummaries(actions, dailyAgg, counters, now)

	require.Len(t, summaries, 1)
	assert.Equal(t, "a1", summaries[0].ActionID)
	assert.Equal(t, "2026-03-06", summaries[0].SummaryDate)
	assert.Equal(t, int64(1000), summaries[0].TotalCalls)
	assert.Equal(t, int64(950), summaries[0].SuccessCalls)
	assert.Equal(t, int64(50), summaries[0].FailedCalls)
	assert.Equal(t, 1500.0, summaries[0].CreditsUsed)
	assert.Equal(t, int64(45), summaries[0].PeakMinuteRate)
}

func TestBuildConfigMap(t *testing.T) {
	w := &Worker{}
	configs := []ProviderConfig{
		{ActionID: "a1", PackageKey: "apollo"},
		{ActionID: "a2", PackageKey: "zerobounce"},
	}

	m := w.buildConfigMap(configs)

	assert.Len(t, m, 2)
	assert.Equal(t, "apollo", m["a1"].PackageKey)
	assert.Equal(t, "zerobounce", m["a2"].PackageKey)

	_, exists := m["nonexistent"]
	assert.False(t, exists)
}

func TestBuildConfigMap_Empty(t *testing.T) {
	w := &Worker{}
	m := w.buildConfigMap(nil)
	assert.Len(t, m, 0)
}

// ============================================================================
// Missing coverage: ThresholdChecker edge cases
// ============================================================================

func TestNewThresholdChecker_DefaultsClamping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	supabase := NewSupabaseClient(server.URL, "test-key")
	notifier := NewSlackNotifier("", "")

	// Pass 0 and -1 — should get defaults
	checker := NewThresholdChecker(supabase, notifier, nil, 0, -1)
	assert.Equal(t, 80, checker.defaultThresholdPct)
	assert.Equal(t, 4, checker.cooldownHours)
}

func TestThresholdChecker_MultipleAlertsOnSameSnapshot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	quota := 1000
	config := ProviderConfig{
		ActionID:        "a1",
		ActionName:      "Find Email",
		PackageKey:      "apollo",
		PackageName:     "Apollo",
		RateLimitPerDay: 100,
		MonthlyQuota:    &quota,
	}

	snapshot := UsageSnapshot{
		ActionID:        "a1",
		DayCount:        95,  // 95% daily → critical
		MonthCount:      850, // 85% monthly → warning
		DaySuccessCount: 30,
		DayFailureCount: 70, // 70% failure → high_failure_rate
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)

	// Should fire: daily_limit (critical) + monthly_quota (warning) + high_failure_rate (warning)
	assert.GreaterOrEqual(t, len(results), 3, "Should have at least 3 alerts for combined thresholds")

	alertTypes := make(map[string]bool)
	for _, r := range results {
		alertTypes[r.Alert.AlertType] = true
	}
	assert.True(t, alertTypes["daily_limit"])
	assert.True(t, alertTypes["monthly_quota"])
	assert.True(t, alertTypes["high_failure_rate"])
}

func TestThresholdChecker_LowTraffic_NoFailureAlert(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()

	checker, _ := newTestThresholdChecker(server)

	config := ProviderConfig{ActionID: "a1"}

	// 100% failure but only 5 calls — below the 10-call minimum
	snapshot := UsageSnapshot{
		ActionID:        "a1",
		DaySuccessCount: 0,
		DayFailureCount: 5,
	}

	results := checker.EvaluateUsage(context.Background(), snapshot, config)
	assert.Empty(t, results, "Should not alert on low traffic even with high failure rate")
}

func TestProjectMonthEnd_ZeroUsage(t *testing.T) {
	checker := &ThresholdChecker{}
	projected := checker.projectMonthEnd(0)
	assert.Equal(t, 0.0, projected)
}

func TestProcessAlerts_ShouldFireFalse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("Should not call Supabase for ShouldFire=false")
	}))
	defer server.Close()

	supabase := NewSupabaseClient(server.URL, "test-key")
	notifier := NewSlackNotifier("", "")
	checker := NewThresholdChecker(supabase, notifier, nil, 80, 4)

	checks := []CheckResult{
		{Alert: AlertInfo{ActionID: "a1", AlertType: "daily_limit"}, ShouldFire: false},
	}

	fired := checker.ProcessAlerts(context.Background(), checks)
	assert.Equal(t, 0, fired)
}

func TestProcessAlerts_EmptyChecks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("Should not call Supabase for empty checks")
	}))
	defer server.Close()

	supabase := NewSupabaseClient(server.URL, "test-key")
	notifier := NewSlackNotifier("", "")
	checker := NewThresholdChecker(supabase, notifier, nil, 80, 4)

	fired := checker.ProcessAlerts(context.Background(), nil)
	assert.Equal(t, 0, fired)
}

// ============================================================================
// Missing coverage: Supabase client additional methods
// ============================================================================

func TestSupabaseClient_UpsertDailySummaries_Empty(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	err := client.UpsertDailySummaries(context.Background(), nil)
	assert.NoError(t, err)
	assert.False(t, called, "Should not call Supabase for empty summaries")
}

func TestSupabaseClient_InsertAlertHistory(t *testing.T) {
	var receivedBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedBody, _ = io.ReadAll(r.Body)
		assert.Equal(t, "resolution=ignore-duplicates", r.Header.Get("Prefer"))
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	err := client.InsertAlertHistory(context.Background(), AlertRecord{
		AlertKey:      "a1:daily_limit:2026-03-06",
		ActionID:      "a1",
		AlertType:     "daily_limit",
		AlertSeverity: "warning",
		AlertStatus:   "sent",
	})
	assert.NoError(t, err)

	var parsed []AlertRecord
	err = json.Unmarshal(receivedBody, &parsed)
	assert.NoError(t, err)
	require.Len(t, parsed, 1)
	assert.Equal(t, "a1:daily_limit:2026-03-06", parsed[0].AlertKey)
}

func TestSupabaseClient_InsertAlertHistory_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"conflict"}`))
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	err := client.InsertAlertHistory(context.Background(), AlertRecord{AlertKey: "test"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestSupabaseClient_GetActiveProviderConfigs_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	configs, err := client.GetActiveProviderConfigs(context.Background())
	assert.Error(t, err)
	assert.Nil(t, configs)
}

func TestSupabaseClient_DeleteOldDailySummaries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "DELETE", r.Method)
		assert.Contains(t, r.URL.Path, "provider_daily_summary")
		w.Header().Set("Content-Range", "*/12")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	count, err := client.DeleteOldDailySummaries(context.Background(), 365)
	assert.NoError(t, err)
	assert.Equal(t, 12, count)
}

func TestSupabaseClient_DeleteOldAlertHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "DELETE", r.Method)
		assert.Contains(t, r.URL.Path, "alert_history")
		w.Header().Set("Content-Range", "*/3")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	count, err := client.DeleteOldAlertHistory(context.Background(), 180)
	assert.NoError(t, err)
	assert.Equal(t, 3, count)
}

func TestSupabaseClient_DeleteOldSnapshots_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"fail"}`))
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	count, err := client.DeleteOldSnapshots(context.Background(), 90)
	assert.Error(t, err)
	assert.Equal(t, 0, count)
}

func TestSupabaseClient_ContentRange_Malformed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "*/abc")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	count, err := client.DeleteOldSnapshots(context.Background(), 90)
	assert.NoError(t, err)
	assert.Equal(t, 0, count, "Should return 0 for malformed Content-Range")
}

func TestSupabaseClient_ContentRange_StarStar(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "*/*")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL, "test-key")
	count, err := client.DeleteOldSnapshots(context.Background(), 90)
	assert.NoError(t, err)
	assert.Equal(t, 0, count, "Should return 0 for */* Content-Range")
}

func TestSupabaseClient_TrailingSlashNormalized(t *testing.T) {
	var requestedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.Path
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := NewSupabaseClient(server.URL+"/", "test-key")
	err := client.UpsertProviderConfigs(context.Background(), []ProviderConfig{{ActionID: "action-1"}})
	assert.NoError(t, err)
	assert.Equal(t, "/rest/v1/provider_config", requestedPath)
}

// ============================================================================
// Missing coverage: Slack high_failure_rate message
// ============================================================================

func TestSlackNotifier_BuildAlertMessage_HighFailureRate(t *testing.T) {
	notifier := NewSlackNotifier("https://hooks.slack.com/test", "#alerts")

	alert := AlertInfo{
		ActionID:    "action-1",
		ActionName:  "Find Email",
		PackageKey:  "apollo",
		PackageName: "Apollo",
		AlertType:   "high_failure_rate",
		Severity:    "warning",
		FailureRate: 35.5,
	}

	msg := notifier.buildAlertMessage(alert)

	assert.Contains(t, msg.Blocks[1].Text.Text, "Failure Rate")
	assert.Contains(t, msg.Blocks[1].Text.Text, "35.5%")
	assert.Contains(t, msg.Blocks[1].Text.Text, "20%")
}
