package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

// PricingConfig represents the parsed JSONB PricingConfig from ActionRegistry
type PricingConfig struct {
	Credits         *PricingCredits `json:"credits,omitempty"`
	RateLimitPerMin int             `json:"rate_limit_per_minute"`
	RateLimitPerDay int             `json:"rate_limit_per_day"`
}

// PricingCredits holds credit cost info
type PricingCredits struct {
	Basic     int `json:"basic"`
	PerRecord int `json:"per_record"`
}

// actionWithPackage holds joined ActionRegistry + ActionPackage data
type actionWithPackage struct {
	ActionID      string          `gorm:"column:action_id"`
	ActionKey     string          `gorm:"column:action_key"`
	ActionName    string          `gorm:"column:action_name"`
	PackageKey    string          `gorm:"column:package_key"`
	PackageName   string          `gorm:"column:package_name"`
	PricingConfig json.RawMessage `gorm:"column:pricing_config"`
	IsActive      bool            `gorm:"column:is_active"`
}

// cellDataAggregation holds results from CellData aggregation queries
type cellDataAggregation struct {
	ActionID     string
	TotalCalls   int64
	SuccessCalls int64
	FailedCalls  int64
	CreditsUsed  float64
}

// handleProviderUsageSync is the main Asynq task handler for provider usage sync
func (w *Worker) handleProviderUsageSync(ctx context.Context, task *asynq.Task) error {
	startTime := time.Now()

	w.logger.Info(ctx, "Starting provider usage sync")

	// Check if feature is enabled
	if !w.config.ProviderSyncEnabled {
		w.logger.Info(ctx, "Provider usage sync disabled, skipping")
		return nil
	}

	// Check if Supabase is configured
	if w.config.SupabaseURL == "" || w.config.SupabaseServiceKey == "" {
		w.logger.Warn(ctx, "Supabase not configured, skipping provider usage sync")
		return nil
	}

	// Initialize clients
	supabase := NewSupabaseClient(w.config.SupabaseURL, w.config.SupabaseServiceKey)
	notifier := NewSlackNotifier(w.config.SlackWebhookURL, w.config.SlackAlertChannel)
	checker := NewThresholdChecker(supabase, notifier, w.logger, w.config.AlertThresholdPct, w.config.AlertCooldownHours)

	// Step 1: Query active API actions with PricingConfig
	actions, err := w.queryActiveActions(ctx)
	if err != nil {
		w.logger.WithError(ctx, err).Error("Failed to query active actions")
		return fmt.Errorf("failed to query active actions: %w", err)
	}

	w.logger.WithFields(ctx, map[string]interface{}{
		"action_count": len(actions),
	}).Info("Queried active API actions")

	if len(actions) == 0 {
		w.logger.Info(ctx, "No active API actions found, skipping sync")
		return nil
	}

	// Step 2: Read Redis rate limit counters
	redisCounters := w.readRedisCounters(ctx, actions)

	// Step 3: Query CellData daily aggregation
	dailyAgg, err := w.queryCellDataDaily(ctx)
	if err != nil {
		w.logger.WithError(ctx, err).Error("Failed to query daily CellData aggregation")
		return fmt.Errorf("failed to query daily CellData: %w", err)
	}

	// Step 4: Query CellData monthly cumulative
	monthlyAgg, err := w.queryCellDataMonthly(ctx)
	if err != nil {
		w.logger.WithError(ctx, err).Error("Failed to query monthly CellData aggregation")
		return fmt.Errorf("failed to query monthly CellData: %w", err)
	}

	// Step 5: Build and upsert provider configs
	configs := w.buildProviderConfigs(actions)
	if err = supabase.UpsertProviderConfigs(ctx, configs); err != nil {
		w.logger.WithError(ctx, err).Error("Failed to upsert provider configs to Supabase")
		return fmt.Errorf("failed to upsert provider configs: %w", err)
	}

	// Pull active configs back from Supabase so alert checks use Supabase-managed values
	// (e.g., monthly_quota and per-provider alert_threshold_pct overrides).
	alertConfigs := configs
	activeConfigs, fetchErr := supabase.GetActiveProviderConfigs(ctx)
	if fetchErr != nil {
		w.logger.WithError(ctx, fetchErr).Warn("Failed to fetch active provider configs from Supabase, using local defaults")
	} else if len(activeConfigs) > 0 {
		alertConfigs = activeConfigs
	}

	// Step 6: Build and insert snapshots
	now := time.Now().UTC()
	snapshots := w.buildSnapshots(actions, redisCounters, dailyAgg, monthlyAgg, now)
	if err := supabase.InsertSnapshots(ctx, snapshots); err != nil {
		w.logger.WithError(ctx, err).Error("Failed to insert snapshots to Supabase")
		return fmt.Errorf("failed to insert snapshots: %w", err)
	}

	// Step 7: Build and upsert daily summaries
	summaries := w.buildDailySummaries(actions, dailyAgg, redisCounters, now)
	if err := supabase.UpsertDailySummaries(ctx, summaries); err != nil {
		w.logger.WithError(ctx, err).Error("Failed to upsert daily summaries to Supabase")
		return fmt.Errorf("failed to upsert daily summaries: %w", err)
	}

	// Step 8: Evaluate thresholds and fire alerts
	alertsFired := 0
	configMap := w.buildConfigMap(alertConfigs)
	for _, snap := range snapshots {
		if cfg, ok := configMap[snap.ActionID]; ok {
			checks := checker.EvaluateUsage(ctx, snap, cfg)
			alertsFired += checker.ProcessAlerts(ctx, checks)
		}
	}

	// Step 9: Data retention cleanup (non-fatal)
	w.runRetentionCleanup(ctx, supabase)

	duration := time.Since(startTime)
	w.logger.WithFields(ctx, map[string]interface{}{
		"action_count":   len(actions),
		"snapshot_count": len(snapshots),
		"summary_count":  len(summaries),
		"alerts_fired":   alertsFired,
		"duration_ms":    duration.Milliseconds(),
	}).Info("Provider usage sync completed")

	return nil
}

// queryActiveActions fetches all active API actions with their package info
func (w *Worker) queryActiveActions(ctx context.Context) ([]actionWithPackage, error) {
	var results []actionWithPackage

	db := w.db
	err := db.WithContext(ctx).
		Table(`"ActionRegistry" ar`).
		Select(`ar."id" as action_id, ar."actionKey" as action_key, ar."actionName" as action_name,
			COALESCE(ap."packageKey", 'unknown') as package_key, COALESCE(ap."displayName", 'Unknown') as package_name,
			ar."pricingConfig" as pricing_config, ar."isActive" as is_active`).
		Joins(`LEFT JOIN "ActionPackage" ap ON ar."packageId" = ap."id"`).
		Where(`ar."isActive" = ? AND ar."type" = ?`, true, "api").
		Scan(&results).Error

	if err != nil {
		return nil, fmt.Errorf("failed to query active actions: %w", err)
	}

	return results, nil
}

// readRedisCounters reads rate limit counters from Redis for each action
func (w *Worker) readRedisCounters(ctx context.Context, actions []actionWithPackage) map[string]redisCounter {
	counters := make(map[string]redisCounter)
	rawRedis := w.redis.GetRawClient()
	nowUTC := time.Now().UTC()
	today := nowUTC.Format("20060102")
	windowStart := strconv.FormatInt(nowUTC.Add(-60*time.Second).Unix(), 10)
	windowEnd := strconv.FormatInt(nowUTC.Unix(), 10)

	dayKeys := make([]string, 0, len(actions))
	actionIDs := make([]string, 0, len(actions))
	for _, action := range actions {
		actionIDs = append(actionIDs, action.ActionID)
		dayKeys = append(dayKeys, fmt.Sprintf("ratelimit:%s:day:%s", action.ActionID, today))
	}

	dayVals, err := rawRedis.MGet(ctx, dayKeys...).Result()
	if err != nil && err != redis.Nil {
		w.logger.WithError(ctx, err).Warn("Failed to read Redis daily rate-limit counters")
	}

	pipe := rawRedis.Pipeline()
	minuteCmds := make(map[string]*redis.IntCmd, len(actions))
	for _, action := range actions {
		slidingKey := fmt.Sprintf("ratelimit:%s:sliding", action.ActionID)
		minuteCmds[action.ActionID] = pipe.ZCount(ctx, slidingKey, windowStart, windowEnd)
	}

	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		w.logger.WithError(ctx, err).Warn("Failed to read Redis minute rate-limit counters")
	}

	for idx, actionID := range actionIDs {
		var counter redisCounter

		if idx < len(dayVals) {
			switch v := dayVals[idx].(type) {
			case string:
				counter.DayCount, _ = strconv.ParseInt(v, 10, 64)
			case []byte:
				counter.DayCount, _ = strconv.ParseInt(string(v), 10, 64)
			case int64:
				counter.DayCount = v
			}
		}

		if cmd, ok := minuteCmds[actionID]; ok {
			if minuteCount, err := cmd.Result(); err == nil {
				counter.MinuteCount = minuteCount
			}
		}

		counters[actionID] = counter
	}

	return counters
}

type redisCounter struct {
	DayCount    int64
	MinuteCount int64
}

// queryCellDataDaily queries CellData aggregation for the last 24 hours
func (w *Worker) queryCellDataDaily(ctx context.Context) (map[string]cellDataAggregation, error) {
	db := w.db
	cutoff := time.Now().UTC().Add(-24 * time.Hour)

	var rows []struct {
		ActionID     string  `gorm:"column:action_id"`
		TotalCalls   int64   `gorm:"column:total_calls"`
		SuccessCalls int64   `gorm:"column:success_calls"`
		FailedCalls  int64   `gorm:"column:failed_calls"`
		CreditsUsed  float64 `gorm:"column:credits_used"`
	}

	err := db.WithContext(ctx).Raw(`
		SELECT tc."actionId" as action_id,
			COUNT(*) as total_calls,
			COUNT(*) FILTER (WHERE cd."processingStatus" = 'completed') as success_calls,
			COUNT(*) FILTER (WHERE cd."processingStatus" NOT IN ('completed', 'idle', 'processing', 'queued')) as failed_calls,
			0::double precision as credits_used
		FROM "CellData" cd
		JOIN "TableColumn" tc ON cd."columnId" = tc."id"
		WHERE cd."createdAt" >= ?
			AND tc."actionId" IS NOT NULL
		GROUP BY tc."actionId"
	`, cutoff).Scan(&rows).Error

	if err != nil {
		return nil, fmt.Errorf("failed to query daily CellData: %w", err)
	}

	result := make(map[string]cellDataAggregation)
	for _, r := range rows {
		result[r.ActionID] = cellDataAggregation{
			ActionID:     r.ActionID,
			TotalCalls:   r.TotalCalls,
			SuccessCalls: r.SuccessCalls,
			FailedCalls:  r.FailedCalls,
			CreditsUsed:  r.CreditsUsed,
		}
	}

	return result, nil
}

// queryCellDataMonthly queries CellData aggregation for the current month
func (w *Worker) queryCellDataMonthly(ctx context.Context) (map[string]cellDataAggregation, error) {
	db := w.db
	monthStartUTC := time.Now().UTC().Truncate(24 * time.Hour)
	monthStartUTC = time.Date(monthStartUTC.Year(), monthStartUTC.Month(), 1, 0, 0, 0, 0, time.UTC)

	var rows []struct {
		ActionID     string  `gorm:"column:action_id"`
		TotalCalls   int64   `gorm:"column:total_calls"`
		SuccessCalls int64   `gorm:"column:success_calls"`
		CreditsUsed  float64 `gorm:"column:credits_used"`
	}

	err := db.WithContext(ctx).Raw(`
		SELECT tc."actionId" as action_id,
			COUNT(*) as total_calls,
			COUNT(*) FILTER (WHERE cd."processingStatus" = 'completed') as success_calls,
			0::double precision as credits_used
		FROM "CellData" cd
		JOIN "TableColumn" tc ON cd."columnId" = tc."id"
		WHERE cd."createdAt" >= ?
			AND tc."actionId" IS NOT NULL
		GROUP BY tc."actionId"
	`, monthStartUTC).Scan(&rows).Error

	if err != nil {
		return nil, fmt.Errorf("failed to query monthly CellData: %w", err)
	}

	result := make(map[string]cellDataAggregation)
	for _, r := range rows {
		result[r.ActionID] = cellDataAggregation{
			ActionID:     r.ActionID,
			TotalCalls:   r.TotalCalls,
			SuccessCalls: r.SuccessCalls,
			CreditsUsed:  r.CreditsUsed,
		}
	}

	return result, nil
}

// buildProviderConfigs constructs ProviderConfig records from action data
func (w *Worker) buildProviderConfigs(actions []actionWithPackage) []ProviderConfig {
	configs := make([]ProviderConfig, 0, len(actions))

	for _, action := range actions {
		pc := parsePricingConfig(action.PricingConfig)

		config := ProviderConfig{
			ActionID:        action.ActionID,
			ActionKey:       action.ActionKey,
			ActionName:      action.ActionName,
			PackageKey:      action.PackageKey,
			PackageName:     action.PackageName,
			RateLimitPerMin: pc.RateLimitPerMin,
			RateLimitPerDay: pc.RateLimitPerDay,
			CreditCostBasic: 0,
			IsActive:        action.IsActive,
			UpdatedAt:       time.Now().UTC().Format(time.RFC3339),
		}

		if pc.Credits != nil {
			config.CreditCostBasic = float64(pc.Credits.Basic) / 1000
		}

		configs = append(configs, config)
	}

	return configs
}

// buildSnapshots constructs UsageSnapshot records
func (w *Worker) buildSnapshots(actions []actionWithPackage, counters map[string]redisCounter, dailyAgg, monthlyAgg map[string]cellDataAggregation, now time.Time) []UsageSnapshot {
	snapshots := make([]UsageSnapshot, 0, len(actions))
	snapshotTime := now.Format(time.RFC3339)

	for _, action := range actions {
		counter := counters[action.ActionID]
		daily := dailyAgg[action.ActionID]
		monthly := monthlyAgg[action.ActionID]

		snap := UsageSnapshot{
			ActionID:          action.ActionID,
			PackageKey:        action.PackageKey,
			SnapshotTime:      snapshotTime,
			MinuteCount:       counter.MinuteCount,
			DayCount:          counter.DayCount,
			DaySuccessCount:   daily.SuccessCalls,
			DayFailureCount:   daily.FailedCalls,
			DayCreditsUsed:    daily.CreditsUsed / 1000,
			MonthCount:        monthly.TotalCalls,
			MonthSuccessCount: monthly.SuccessCalls,
			MonthCreditsUsed:  monthly.CreditsUsed / 1000,
		}

		// If Redis day counter is 0 but CellData has data, use CellData total
		if snap.DayCount == 0 && daily.TotalCalls > 0 {
			snap.DayCount = daily.TotalCalls
		}

		snapshots = append(snapshots, snap)
	}

	return snapshots
}

// buildDailySummaries constructs DailySummary records
func (w *Worker) buildDailySummaries(actions []actionWithPackage, dailyAgg map[string]cellDataAggregation, counters map[string]redisCounter, now time.Time) []DailySummary {
	summaries := make([]DailySummary, 0, len(actions))
	today := now.Format("2006-01-02")

	for _, action := range actions {
		daily := dailyAgg[action.ActionID]
		counter := counters[action.ActionID]

		summary := DailySummary{
			ActionID:       action.ActionID,
			PackageKey:     action.PackageKey,
			SummaryDate:    today,
			TotalCalls:     daily.TotalCalls,
			SuccessCalls:   daily.SuccessCalls,
			FailedCalls:    daily.FailedCalls,
			CreditsUsed:    daily.CreditsUsed / 1000,
			PeakMinuteRate: counter.MinuteCount,
		}

		summaries = append(summaries, summary)
	}

	return summaries
}

// buildConfigMap creates a lookup map from action ID to ProviderConfig
func (w *Worker) buildConfigMap(configs []ProviderConfig) map[string]ProviderConfig {
	m := make(map[string]ProviderConfig, len(configs))
	for _, c := range configs {
		m[c.ActionID] = c
	}
	return m
}

// runRetentionCleanup deletes old data from Supabase tables
func (w *Worker) runRetentionCleanup(ctx context.Context, supabase *SupabaseClient) {
	// Snapshots: 90 days
	if count, err := supabase.DeleteOldSnapshots(ctx, 90); err != nil {
		w.logger.WithError(ctx, err).Warn("Failed to clean up old snapshots")
	} else if count > 0 {
		w.logger.WithFields(ctx, map[string]interface{}{
			"deleted_snapshots": count,
		}).Info("Cleaned up old snapshots")
	}

	// Daily summaries: 365 days
	if count, err := supabase.DeleteOldDailySummaries(ctx, 365); err != nil {
		w.logger.WithError(ctx, err).Warn("Failed to clean up old daily summaries")
	} else if count > 0 {
		w.logger.WithFields(ctx, map[string]interface{}{
			"deleted_summaries": count,
		}).Info("Cleaned up old daily summaries")
	}

	// Alert history: 180 days
	if count, err := supabase.DeleteOldAlertHistory(ctx, 180); err != nil {
		w.logger.WithError(ctx, err).Warn("Failed to clean up old alert history")
	} else if count > 0 {
		w.logger.WithFields(ctx, map[string]interface{}{
			"deleted_alerts": count,
		}).Info("Cleaned up old alert history")
	}
}

// parsePricingConfig parses PricingConfig JSONB from ActionRegistry
func parsePricingConfig(raw json.RawMessage) PricingConfig {
	var pc PricingConfig
	if len(raw) == 0 {
		return pc
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return pc
	}

	if perMinute, ok := parsed["rate_limit_per_minute"].(float64); ok {
		pc.RateLimitPerMin = int(perMinute)
	}
	if perDay, ok := parsed["rate_limit_per_day"].(float64); ok {
		pc.RateLimitPerDay = int(perDay)
	}

	if creditsMap, ok := parsed["credits"].(map[string]interface{}); ok {
		credits := &PricingCredits{}
		hasCredits := false
		if basic, ok := creditsMap["basic"].(float64); ok {
			credits.Basic = int(math.Round(basic * 1000))
			hasCredits = true
		}
		if perRecord, ok := creditsMap["per_record"].(float64); ok {
			credits.PerRecord = int(math.Round(perRecord * 1000))
			hasCredits = true
		}
		if hasCredits {
			pc.Credits = credits
		}
	}

	return pc
}
