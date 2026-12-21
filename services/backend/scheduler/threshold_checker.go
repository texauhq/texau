package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

// ThresholdChecker evaluates provider usage against configured thresholds
type ThresholdChecker struct {
	supabase            *SupabaseClient
	notifier            *SlackNotifier
	logger              *clients.Logger
	defaultThresholdPct int
	cooldownHours       int
}

// NewThresholdChecker creates a new threshold checker
func NewThresholdChecker(supabase *SupabaseClient, notifier *SlackNotifier, logger *clients.Logger, defaultThresholdPct, cooldownHours int) *ThresholdChecker {
	if defaultThresholdPct <= 0 {
		defaultThresholdPct = 80
	}
	if cooldownHours <= 0 {
		cooldownHours = 4
	}
	return &ThresholdChecker{
		supabase:            supabase,
		notifier:            notifier,
		logger:              logger,
		defaultThresholdPct: defaultThresholdPct,
		cooldownHours:       cooldownHours,
	}
}

// CheckResult represents a single threshold check result
type CheckResult struct {
	Alert      AlertInfo
	ShouldFire bool
}

// EvaluateUsage checks a snapshot against provider config and returns alerts to fire
func (tc *ThresholdChecker) EvaluateUsage(ctx context.Context, snapshot UsageSnapshot, config ProviderConfig) []CheckResult {
	var results []CheckResult

	thresholdPct := tc.defaultThresholdPct
	if config.AlertThresholdPct != nil && *config.AlertThresholdPct > 0 {
		thresholdPct = *config.AlertThresholdPct
	}

	// Check daily rate limit
	if config.RateLimitPerDay > 0 {
		usagePct := float64(snapshot.DayCount) / float64(config.RateLimitPerDay) * 100
		if usagePct >= float64(thresholdPct) {
			severity := "warning"
			if usagePct >= 95 {
				severity = "critical"
			}
			results = append(results, CheckResult{
				Alert: AlertInfo{
					ActionID:     config.ActionID,
					ActionName:   config.ActionName,
					PackageKey:   config.PackageKey,
					PackageName:  config.PackageName,
					AlertType:    "daily_limit",
					Severity:     severity,
					CurrentUsage: float64(snapshot.DayCount),
					LimitValue:   int64(config.RateLimitPerDay),
					ThresholdPct: thresholdPct,
					UsagePct:     usagePct,
				},
				ShouldFire: true,
			})
		}
	}

	// Check monthly quota
	if config.MonthlyQuota != nil && *config.MonthlyQuota > 0 {
		usagePct := float64(snapshot.MonthCount) / float64(*config.MonthlyQuota) * 100
		projectedEnd := tc.projectMonthEnd(float64(snapshot.MonthCount))

		if usagePct >= float64(thresholdPct) {
			severity := "warning"
			if usagePct >= 95 {
				severity = "critical"
			}
			results = append(results, CheckResult{
				Alert: AlertInfo{
					ActionID:     config.ActionID,
					ActionName:   config.ActionName,
					PackageKey:   config.PackageKey,
					PackageName:  config.PackageName,
					AlertType:    "monthly_quota",
					Severity:     severity,
					CurrentUsage: float64(snapshot.MonthCount),
					LimitValue:   int64(*config.MonthlyQuota),
					ThresholdPct: thresholdPct,
					UsagePct:     usagePct,
					ProjectedEnd: projectedEnd,
				},
				ShouldFire: true,
			})
		}
	}

	// Check high failure rate (>20% in last 24h)
	totalDay := snapshot.DaySuccessCount + snapshot.DayFailureCount
	if totalDay > 10 { // only alert if there's meaningful traffic
		failureRate := float64(snapshot.DayFailureCount) / float64(totalDay) * 100
		if failureRate >= 100 {
			results = append(results, CheckResult{
				Alert: AlertInfo{
					ActionID:    config.ActionID,
					ActionName:  config.ActionName,
					PackageKey:  config.PackageKey,
					PackageName: config.PackageName,
					AlertType:   "provider_down",
					Severity:    "critical",
					FailureRate: failureRate,
				},
				ShouldFire: true,
			})
		} else if failureRate > 20 {
			results = append(results, CheckResult{
				Alert: AlertInfo{
					ActionID:    config.ActionID,
					ActionName:  config.ActionName,
					PackageKey:  config.PackageKey,
					PackageName: config.PackageName,
					AlertType:   "high_failure_rate",
					Severity:    "warning",
					FailureRate: failureRate,
				},
				ShouldFire: true,
			})
		}
	}

	return results
}

// ProcessAlerts sends alerts with deduplication via Supabase alert_history
func (tc *ThresholdChecker) ProcessAlerts(ctx context.Context, checks []CheckResult) int {
	alertsFired := 0

	for _, check := range checks {
		if !check.ShouldFire {
			continue
		}

		now := time.Now().UTC()
		today := now.Format("2006-01-02")
		alertKey := fmt.Sprintf("%s:%s:%s", check.Alert.ActionID, check.Alert.AlertType, today)

		// For critical severity, use a different key so it bypasses warning cooldown
		if check.Alert.Severity == "critical" {
			alertKey = fmt.Sprintf("%s:%s:critical:%s", check.Alert.ActionID, check.Alert.AlertType, today)
		}

		// Check cooldown
		inCooldown, err := tc.supabase.CheckAlertCooldown(ctx, alertKey)
		if err != nil && tc.logger != nil {
			tc.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"alert_key": alertKey,
			}).Warn("Failed to check alert cooldown, sending anyway")
		}
		if inCooldown {
			if tc.logger != nil {
				tc.logger.WithFields(ctx, map[string]interface{}{
					"alert_key": alertKey,
				}).Debug("Alert in cooldown, skipping")
			}
			continue
		}

		if tc.notifier == nil || !tc.notifier.IsConfigured() {
			if tc.logger != nil {
				tc.logger.WithFields(ctx, map[string]interface{}{
					"alert_key": alertKey,
				}).Debug("Slack is not configured, skipping alert send and dedup record")
			}
			continue
		}

		// Send Slack notification
		if err := tc.notifier.SendAlert(ctx, check.Alert); err != nil {
			if tc.logger != nil {
				tc.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"alert_key": alertKey,
				}).Error("Failed to send Slack alert")
			}
			continue
		}

		// Record alert in history for dedup
		cooldownUntil := now.Add(time.Duration(tc.cooldownHours) * time.Hour)
		record := AlertRecord{
			AlertKey:      alertKey,
			ActionID:      check.Alert.ActionID,
			PackageKey:    check.Alert.PackageKey,
			AlertType:     check.Alert.AlertType,
			AlertSeverity: check.Alert.Severity,
			Message:       fmt.Sprintf("%s: %s %.1f%% of limit", check.Alert.PackageName, check.Alert.AlertType, check.Alert.UsagePct),
			CurrentUsage:  check.Alert.CurrentUsage,
			ThresholdPct:  check.Alert.ThresholdPct,
			LimitValue:    check.Alert.LimitValue,
			AlertStatus:   "sent",
			FiredAt:       now.Format(time.RFC3339),
			CooldownUntil: cooldownUntil.Format(time.RFC3339),
		}

		if err := tc.supabase.InsertAlertHistory(ctx, record); err != nil {
			if tc.logger != nil {
				tc.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"alert_key": alertKey,
				}).Warn("Failed to record alert history")
			}
		}

		alertsFired++
	}

	return alertsFired
}

// projectMonthEnd calculates projected month-end usage using linear extrapolation
func (tc *ThresholdChecker) projectMonthEnd(currentMonthlyUsage float64) float64 {
	now := time.Now().UTC()
	daysElapsed := float64(now.Day())
	if daysElapsed == 0 {
		daysElapsed = 1
	}

	daysInMonth := float64(daysInCurrentMonth(now))
	dailyAvg := currentMonthlyUsage / daysElapsed
	return dailyAvg * daysInMonth
}

// daysInCurrentMonth returns the number of days in the current month
func daysInCurrentMonth(t time.Time) int {
	year, month, _ := t.Date()
	return time.Date(year, month+1, 0, 0, 0, 0, 0, t.Location()).Day()
}
