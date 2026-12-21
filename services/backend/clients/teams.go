package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// TeamsClient handles Microsoft Teams message sending via Incoming Webhook
type TeamsClient struct {
	webhookURL string
	httpClient *http.Client
	logger     *Logger
}

// GetWebhookURL returns the default webhook URL (for fallback)
func (t *TeamsClient) GetWebhookURL() string {
	return t.webhookURL
}

// TeamsMessage represents a Microsoft Teams Adaptive Card message
type TeamsMessage struct {
	Type        string              `json:"type"`
	Attachments []TeamsAdaptiveCard `json:"attachments"`
	Summary     string              `json:"summary,omitempty"`
}

// TeamsAdaptiveCard represents an Adaptive Card attachment
type TeamsAdaptiveCard struct {
	ContentType string           `json:"contentType"`
	Content     TeamsCardContent `json:"content"`
}

// TeamsCardContent represents the content of an Adaptive Card
type TeamsCardContent struct {
	Type    string            `json:"type"`
	Schema  string            `json:"$schema"`
	Version string            `json:"version"`
	Body    []TeamsCardBody   `json:"body"`
	Actions []TeamsCardAction `json:"actions,omitempty"`
}

// TeamsCardBody represents elements in the card body
type TeamsCardBody struct {
	Type   string          `json:"type"`
	Text   string          `json:"text,omitempty"`
	Size   string          `json:"size,omitempty"`
	Weight string          `json:"weight,omitempty"`
	Color  string          `json:"color,omitempty"`
	Wrap   bool            `json:"wrap,omitempty"`
	Facts  []TeamsCardFact `json:"facts,omitempty"`
	Style  string          `json:"style,omitempty"`
}

// TeamsCardFact represents a fact in a FactSet
type TeamsCardFact struct {
	Title string `json:"title"`
	Value string `json:"value"`
}

// TeamsCardAction represents an action button in the card
type TeamsCardAction struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Style string `json:"style,omitempty"`
}

// NewTeamsClient creates a new Microsoft Teams client instance
func NewTeamsClient(config *entities.Config, logger *Logger) *TeamsClient {
	return &TeamsClient{
		webhookURL: "", // Webhook URL is fetched from SSM per-workspace
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// SendMessage sends a message to a Microsoft Teams channel via webhook
func (t *TeamsClient) SendMessage(ctx context.Context, message *TeamsMessage) error {
	return t.SendMessageToWebhook(ctx, t.webhookURL, message)
}

// SendMessageToWebhook sends a message to a specific Microsoft Teams webhook URL
func (t *TeamsClient) SendMessageToWebhook(ctx context.Context, webhookURL string, message *TeamsMessage) error {
	if webhookURL == "" {
		t.logger.Warn(ctx, "Microsoft Teams webhook URL not provided, skipping Teams notification")
		return nil
	}

	t.logger.WithFields(ctx, map[string]interface{}{
		"webhook_host": getMaskedWebhookURL(webhookURL),
	}).Info("Sending Microsoft Teams message")

	payload, err := json.Marshal(message)
	if err != nil {
		t.logger.WithError(ctx, err).Error("Failed to marshal Teams message")
		return fmt.Errorf("failed to marshal Teams message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewBuffer(payload))
	if err != nil {
		t.logger.WithError(ctx, err).Error("Failed to create Teams request")
		return fmt.Errorf("failed to create Teams request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := t.httpClient.Do(req)
	if err != nil {
		t.logger.WithError(ctx, err).Error("Failed to send Teams message")
		return fmt.Errorf("failed to send Teams message: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		t.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
		}).Error("Teams webhook returned non-200 status")
		return fmt.Errorf("teams webhook returned status %d", resp.StatusCode)
	}

	t.logger.Info(ctx, "Teams message sent successfully")
	return nil
}

// getMaskedWebhookURL returns a masked version of webhook URL for logging
func getMaskedWebhookURL(webhookURL string) string {
	if len(webhookURL) > 50 {
		return webhookURL[:50] + "..."
	}
	return webhookURL
}

// SendInviteNotification sends an invite notification to Teams
func (t *TeamsClient) SendInviteNotification(ctx context.Context, workspaceName, inviterName, inviterEmail, role, inviteURL string) error {
	message := &TeamsMessage{
		Type: "message",
		Attachments: []TeamsAdaptiveCard{
			{
				ContentType: "application/vnd.microsoft.card.adaptive",
				Content: TeamsCardContent{
					Type:    "AdaptiveCard",
					Schema:  "http://adaptivecards.io/schemas/adaptive-card.json",
					Version: "1.4",
					Body: []TeamsCardBody{
						{
							Type:   "TextBlock",
							Text:   "You've been invited to join TexAU",
							Size:   "Large",
							Weight: "Bolder",
							Color:  "Accent",
						},
						{
							Type: "TextBlock",
							Text: fmt.Sprintf("**%s** (%s) has invited you to join the **%s** workspace on TexAU as a **%s**.",
								inviterName, inviterEmail, workspaceName, role),
							Wrap: true,
						},
						{
							Type: "FactSet",
							Facts: []TeamsCardFact{
								{
									Title: "Workspace",
									Value: workspaceName,
								},
								{
									Title: "Role",
									Value: role,
								},
								{
									Title: "Invited By",
									Value: fmt.Sprintf("%s (%s)", inviterName, inviterEmail),
								},
							},
						},
					},
					Actions: []TeamsCardAction{
						{
							Type:  "Action.OpenUrl",
							Title: "Accept Invitation",
							URL:   inviteURL,
							Style: "positive",
						},
					},
				},
			},
		},
		Summary: fmt.Sprintf("You've been invited to join %s on TexAU", workspaceName),
	}
	return t.SendMessage(ctx, message)
}

// SendInviteNotificationToWebhook sends an invite notification to a specific Teams webhook URL
func (t *TeamsClient) SendInviteNotificationToWebhook(ctx context.Context, webhookURL, workspaceName, inviterName, inviterEmail, role, inviteURL string) error {
	message := t.buildInviteMessage(workspaceName, inviterName, inviterEmail, role, inviteURL)
	return t.SendMessageToWebhook(ctx, webhookURL, message)
}

// SendSchedulerNotification sends a scheduler notification to Teams
func (t *TeamsClient) SendSchedulerNotification(ctx context.Context, jobID, status, statusMessage, jobURL string) error {
	message := &TeamsMessage{
		Type: "message",
		Attachments: []TeamsAdaptiveCard{
			{
				ContentType: "application/vnd.microsoft.card.adaptive",
				Content: TeamsCardContent{
					Type:    "AdaptiveCard",
					Schema:  "http://adaptivecards.io/schemas/adaptive-card.json",
					Version: "1.4",
					Body: []TeamsCardBody{
						{
							Type:   "TextBlock",
							Text:   "Workflow Scheduled Successfully",
							Size:   "Large",
							Weight: "Bolder",
							Color:  "Good",
						},
						{
							Type: "TextBlock",
							Text: statusMessage,
							Wrap: true,
						},
						{
							Type: "FactSet",
							Facts: []TeamsCardFact{
								{
									Title: "Job ID",
									Value: jobID,
								},
								{
									Title: "Status",
									Value: status,
								},
							},
						},
					},
					Actions: []TeamsCardAction{
						{
							Type:  "Action.OpenUrl",
							Title: "View Job Details",
							URL:   jobURL,
							Style: "positive",
						},
					},
				},
			},
		},
		Summary: "Workflow Scheduled Successfully",
	}
	return t.SendMessage(ctx, message)
}

// SendSchedulerNotificationToWebhook sends a scheduler notification to a specific Teams webhook URL
func (t *TeamsClient) SendSchedulerNotificationToWebhook(ctx context.Context, webhookURL, jobID, status, statusMessage, jobURL string) error {
	message := t.buildSchedulerMessage(jobID, status, statusMessage, jobURL)
	return t.SendMessageToWebhook(ctx, webhookURL, message)
}

// SendJobNotification sends a job completion notification to Teams
func (t *TeamsClient) SendJobNotification(ctx context.Context, jobID, status, message, jobURL string) error {
	color := "Good" // green for success
	switch status {
	case "failed", "error":
		color = "Attention" // red for failure
	case "warning":
		color = "Warning" // orange for warning
	}

	teamsMessage := &TeamsMessage{
		Type: "message",
		Attachments: []TeamsAdaptiveCard{
			{
				ContentType: "application/vnd.microsoft.card.adaptive",
				Content: TeamsCardContent{
					Type:    "AdaptiveCard",
					Schema:  "http://adaptivecards.io/schemas/adaptive-card.json",
					Version: "1.4",
					Body: []TeamsCardBody{
						{
							Type:   "TextBlock",
							Text:   "Job Status Update",
							Size:   "Large",
							Weight: "Bolder",
							Color:  color,
						},
						{
							Type: "TextBlock",
							Text: message,
							Wrap: true,
						},
						{
							Type: "FactSet",
							Facts: []TeamsCardFact{
								{
									Title: "Job ID",
									Value: jobID,
								},
								{
									Title: "Status",
									Value: status,
								},
							},
						},
					},
					Actions: []TeamsCardAction{
						{
							Type:  "Action.OpenUrl",
							Title: "View Job Details",
							URL:   jobURL,
						},
					},
				},
			},
		},
		Summary: fmt.Sprintf("Job %s: %s", jobID, status),
	}
	return t.SendMessage(ctx, teamsMessage)
}

// SendJobNotificationToWebhook sends a job completion notification to a specific Teams webhook URL
func (t *TeamsClient) SendJobNotificationToWebhook(ctx context.Context, webhookURL, jobID, status, statusMessage, jobURL string) error {
	message := t.buildJobMessage(jobID, status, statusMessage, jobURL)
	return t.SendMessageToWebhook(ctx, webhookURL, message)
}

// SendInviteNotificationToMultipleWebhooks sends invite notification to multiple Teams webhooks
func (t *TeamsClient) SendInviteNotificationToMultipleWebhooks(ctx context.Context, webhookURLs []string, workspaceName, inviterName, inviterEmail, role, inviteURL string) error {
	var lastErr error
	for _, webhookURL := range webhookURLs {
		if webhookURL == "" {
			continue
		}
		err := t.SendInviteNotificationToWebhook(ctx, webhookURL, workspaceName, inviterName, inviterEmail, role, inviteURL)
		if err != nil {
			t.logger.WithError(ctx, err).Error("Failed to send Teams notification to webhook")
			lastErr = err
		}
	}
	return lastErr
}

// SendSchedulerNotificationToMultipleWebhooks sends scheduler notification to multiple Teams webhooks
func (t *TeamsClient) SendSchedulerNotificationToMultipleWebhooks(ctx context.Context, webhookURLs []string, jobID, status, statusMessage, jobURL string) error {
	var lastErr error
	for _, webhookURL := range webhookURLs {
		if webhookURL == "" {
			continue
		}
		err := t.SendSchedulerNotificationToWebhook(ctx, webhookURL, jobID, status, statusMessage, jobURL)
		if err != nil {
			t.logger.WithError(ctx, err).Error("Failed to send Teams notification to webhook")
			lastErr = err
		}
	}
	return lastErr
}

// SendJobNotificationToMultipleWebhooks sends job notification to multiple Teams webhooks
func (t *TeamsClient) SendJobNotificationToMultipleWebhooks(ctx context.Context, webhookURLs []string, jobID, status, message, jobURL string) error {
	var lastErr error
	for _, webhookURL := range webhookURLs {
		if webhookURL == "" {
			continue
		}
		err := t.SendJobNotificationToWebhook(ctx, webhookURL, jobID, status, message, jobURL)
		if err != nil {
			t.logger.WithError(ctx, err).Error("Failed to send Teams notification to webhook")
			lastErr = err
		}
	}
	return lastErr
}

// Helper methods to build messages (avoiding code duplication)

func (t *TeamsClient) buildInviteMessage(workspaceName, inviterName, inviterEmail, role, inviteURL string) *TeamsMessage {
	return &TeamsMessage{
		Type: "message",
		Attachments: []TeamsAdaptiveCard{
			{
				ContentType: "application/vnd.microsoft.card.adaptive",
				Content: TeamsCardContent{
					Type:    "AdaptiveCard",
					Schema:  "http://adaptivecards.io/schemas/adaptive-card.json",
					Version: "1.4",
					Body: []TeamsCardBody{
						{
							Type:   "TextBlock",
							Text:   "You've been invited to join TexAU",
							Size:   "Large",
							Weight: "Bolder",
							Color:  "Accent",
						},
						{
							Type: "TextBlock",
							Text: fmt.Sprintf("**%s** (%s) has invited you to join the **%s** workspace on TexAU as a **%s**.",
								inviterName, inviterEmail, workspaceName, role),
							Wrap: true,
						},
						{
							Type: "FactSet",
							Facts: []TeamsCardFact{
								{Title: "Workspace", Value: workspaceName},
								{Title: "Role", Value: role},
								{Title: "Invited By", Value: fmt.Sprintf("%s (%s)", inviterName, inviterEmail)},
							},
						},
					},
					Actions: []TeamsCardAction{
						{Type: "Action.OpenUrl", Title: "Accept Invitation", URL: inviteURL, Style: "positive"},
					},
				},
			},
		},
		Summary: fmt.Sprintf("You've been invited to join %s on TexAU", workspaceName),
	}
}

func (t *TeamsClient) buildSchedulerMessage(jobID, status, statusMessage, jobURL string) *TeamsMessage {
	return &TeamsMessage{
		Type: "message",
		Attachments: []TeamsAdaptiveCard{
			{
				ContentType: "application/vnd.microsoft.card.adaptive",
				Content: TeamsCardContent{
					Type:    "AdaptiveCard",
					Schema:  "http://adaptivecards.io/schemas/adaptive-card.json",
					Version: "1.4",
					Body: []TeamsCardBody{
						{Type: "TextBlock", Text: "Workflow Scheduled Successfully", Size: "Large", Weight: "Bolder", Color: "Good"},
						{Type: "TextBlock", Text: statusMessage, Wrap: true},
						{Type: "FactSet", Facts: []TeamsCardFact{{Title: "Job ID", Value: jobID}, {Title: "Status", Value: status}}},
					},
					Actions: []TeamsCardAction{{Type: "Action.OpenUrl", Title: "View Job Details", URL: jobURL, Style: "positive"}},
				},
			},
		},
		Summary: "Workflow Scheduled Successfully",
	}
}

func (t *TeamsClient) buildJobMessage(jobID, status, message, jobURL string) *TeamsMessage {
	color := "Good"
	switch status {
	case "failed", "error":
		color = "Attention"
	case "warning":
		color = "Warning"
	}
	return &TeamsMessage{
		Type: "message",
		Attachments: []TeamsAdaptiveCard{
			{
				ContentType: "application/vnd.microsoft.card.adaptive",
				Content: TeamsCardContent{
					Type:    "AdaptiveCard",
					Schema:  "http://adaptivecards.io/schemas/adaptive-card.json",
					Version: "1.4",
					Body: []TeamsCardBody{
						{Type: "TextBlock", Text: "Job Status Update", Size: "Large", Weight: "Bolder", Color: color},
						{Type: "TextBlock", Text: message, Wrap: true},
						{Type: "FactSet", Facts: []TeamsCardFact{{Title: "Job ID", Value: jobID}, {Title: "Status", Value: status}}},
					},
					Actions: []TeamsCardAction{{Type: "Action.OpenUrl", Title: "View Job Details", URL: jobURL}},
				},
			},
		},
		Summary: fmt.Sprintf("Job %s: %s", jobID, status),
	}
}
