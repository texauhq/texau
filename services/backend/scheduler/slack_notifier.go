package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// SlackNotifier sends alert messages to Slack via incoming webhook
type SlackNotifier struct {
	webhookURL string
	channel    string
	httpClient *http.Client
}

// NewSlackNotifier creates a new Slack notifier
func NewSlackNotifier(webhookURL, channel string) *SlackNotifier {
	return &SlackNotifier{
		webhookURL: webhookURL,
		channel:    channel,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// IsConfigured reports whether Slack webhook delivery is enabled.
func (n *SlackNotifier) IsConfigured() bool {
	if n == nil {
		return false
	}
	return n.webhookURL != ""
}

// SlackMessage represents a Slack Block Kit message
type SlackMessage struct {
	Channel string       `json:"channel,omitempty"`
	Blocks  []SlackBlock `json:"blocks"`
}

// SlackBlock represents a single block in a Slack message
type SlackBlock struct {
	Type     string         `json:"type"`
	Text     *SlackText     `json:"text,omitempty"`
	Fields   []SlackText    `json:"fields,omitempty"`
	Elements []SlackElement `json:"elements,omitempty"`
}

// SlackText represents text content in a Slack block
type SlackText struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Emoji bool   `json:"emoji,omitempty"`
}

// SlackElement represents an element in a Slack block
type SlackElement struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// AlertInfo contains the data needed to send a Slack alert
type AlertInfo struct {
	ActionID     string
	ActionName   string
	PackageKey   string
	PackageName  string
	AlertType    string // "daily_limit", "monthly_quota", "high_failure_rate", "provider_down"
	Severity     string // "warning", "critical"
	CurrentUsage float64
	LimitValue   int64
	ThresholdPct int
	UsagePct     float64
	ProjectedEnd float64 // projected month-end usage (only for monthly)
	FailureRate  float64 // only for failure alerts
}

// SendAlert sends an alert message to Slack
func (n *SlackNotifier) SendAlert(ctx context.Context, alert AlertInfo) error {
	if n.webhookURL == "" {
		return nil // Slack not configured, skip silently
	}

	msg := n.buildAlertMessage(alert)

	jsonBody, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal slack message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", n.webhookURL, bytes.NewReader(jsonBody))
	if err != nil {
		return fmt.Errorf("failed to create slack request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("slack webhook request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("slack webhook returned %d", resp.StatusCode)
	}

	return nil
}

func (n *SlackNotifier) buildAlertMessage(alert AlertInfo) SlackMessage {
	emoji := ":warning:"
	if alert.Severity == "critical" {
		emoji = ":rotating_light:"
	}

	headerText := fmt.Sprintf("%s Provider Alert: %s", emoji, alert.PackageName)

	var detailText string
	switch alert.AlertType {
	case "daily_limit":
		detailText = fmt.Sprintf(
			"*Action:* %s\n*Daily Usage:* %.0f / %d (%.1f%%)\n*Threshold:* %d%%\n*Severity:* %s",
			alert.ActionName, alert.CurrentUsage, alert.LimitValue, alert.UsagePct, alert.ThresholdPct, alert.Severity,
		)
	case "monthly_quota":
		detailText = fmt.Sprintf(
			"*Action:* %s\n*Monthly Usage:* %.0f / %d (%.1f%%)\n*Projected Month-End:* %.0f\n*Threshold:* %d%%\n*Severity:* %s",
			alert.ActionName, alert.CurrentUsage, alert.LimitValue, alert.UsagePct, alert.ProjectedEnd, alert.ThresholdPct, alert.Severity,
		)
	case "high_failure_rate":
		detailText = fmt.Sprintf(
			"*Action:* %s\n*Failure Rate:* %.1f%%\n*Severity:* %s\nMore than 20%% of calls are failing in the last 24 hours.",
			alert.ActionName, alert.FailureRate, alert.Severity,
		)
	case "provider_down":
		detailText = fmt.Sprintf(
			"*Action:* %s\n*Status:* 100%% failure rate\n*Severity:* critical\nProvider appears to be completely down.",
			alert.ActionName,
		)
	}

	blocks := []SlackBlock{
		{
			Type: "header",
			Text: &SlackText{Type: "plain_text", Text: headerText, Emoji: true},
		},
		{
			Type: "section",
			Text: &SlackText{Type: "mrkdwn", Text: detailText},
		},
		{
			Type: "context",
			Elements: []SlackElement{
				{Type: "mrkdwn", Text: fmt.Sprintf("Provider: *%s* | Action: `%s` | Time: %s",
					alert.PackageKey, alert.ActionID, time.Now().UTC().Format(time.RFC3339))},
			},
		},
		{
			Type: "divider",
		},
	}

	return SlackMessage{
		Channel: n.channel,
		Blocks:  blocks,
	}
}
