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

// SlackClient handles Slack message sending via Slack API
type SlackClient struct {
	webhookURL string
	token      string
	httpClient *http.Client
	logger     *Logger
	footerIcon string
}

// SlackMessage represents a Slack message payload
type SlackMessage struct {
	Channel     string            `json:"channel,omitempty"`
	Text        string            `json:"text,omitempty"`
	Username    string            `json:"username,omitempty"`
	IconEmoji   string            `json:"icon_emoji,omitempty"`
	Attachments []SlackAttachment `json:"attachments,omitempty"`
	Blocks      []SlackBlock      `json:"blocks,omitempty"`
}

// SlackAttachment represents a Slack message attachment
type SlackAttachment struct {
	Color      string        `json:"color,omitempty"`
	Title      string        `json:"title,omitempty"`
	Text       string        `json:"text,omitempty"`
	Footer     string        `json:"footer,omitempty"`
	FooterIcon string        `json:"footer_icon,omitempty"`
	Timestamp  int64         `json:"ts,omitempty"`
	Fields     []SlackField  `json:"fields,omitempty"`
	Actions    []SlackAction `json:"actions,omitempty"`
}

// SlackField represents a field in a Slack attachment
type SlackField struct {
	Title string `json:"title"`
	Value string `json:"value"`
	Short bool   `json:"short"`
}

// SlackAction represents an action button in a Slack attachment
type SlackAction struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	URL   string `json:"url"`
	Style string `json:"style,omitempty"`
}

// SlackBlock represents a Slack Block Kit block
type SlackBlock struct {
	Type      string      `json:"type"`
	Text      *SlackText  `json:"text,omitempty"`
	Fields    []SlackText `json:"fields,omitempty"`
	Accessory interface{} `json:"accessory,omitempty"`
}

// SlackText represents text in a Slack block
type SlackText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// NewSlackClient creates a new Slack client instance.
// footerIcon is the attachment footer image. The caller builds it with
// appLink so an empty APP_URL keeps the hosted favicon.
func NewSlackClient(config *entities.Config, logger *Logger, footerIcon string) *SlackClient {
	return &SlackClient{
		webhookURL: "", // Webhook URL is fetched from SSM per-workspace
		token:      "", // Token can be configured per-workspace if needed
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger:     logger,
		footerIcon: footerIcon,
	}
}

// SendMessage sends a message to a Slack channel
func (s *SlackClient) SendMessage(ctx context.Context, channel string, message *SlackMessage) error {
	if s.webhookURL == "" && s.token == "" {
		s.logger.Warn(ctx, "Slack webhook URL and bot token not configured, skipping Slack notification")
		return nil
	}

	// Set the channel if provided
	if channel != "" {
		message.Channel = channel
	}

	// Default username and icon if not set
	if message.Username == "" {
		message.Username = "TexAU"
	}
	if message.IconEmoji == "" {
		message.IconEmoji = ":robot_face:"
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"channel": message.Channel,
	}).Info("Sending Slack message")

	// Use webhook URL if available, otherwise use API with token
	var endpoint string
	var headers map[string]string

	if s.webhookURL != "" {
		endpoint = s.webhookURL
		headers = map[string]string{
			"Content-Type": "application/json",
		}
	} else {
		endpoint = "https://slack.com/api/chat.postMessage"
		headers = map[string]string{
			"Content-Type":  "application/json",
			"Authorization": fmt.Sprintf("Bearer %s", s.token),
		}
	}

	payload, err := json.Marshal(message)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to marshal Slack message")
		return fmt.Errorf("failed to marshal Slack message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBuffer(payload))
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create Slack request")
		return fmt.Errorf("failed to create Slack request: %w", err)
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to send Slack message")
		return fmt.Errorf("failed to send Slack message: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		s.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
		}).Error("Slack API returned non-200 status")
		return fmt.Errorf("slack API returned status %d", resp.StatusCode)
	}

	s.logger.Info(ctx, "Slack message sent successfully")
	return nil
}

// SendInviteNotification sends an invite notification to Slack
func (s *SlackClient) SendInviteNotification(ctx context.Context, channel, workspaceName, inviterName, inviterEmail, role, inviteURL string) error {
	message := &SlackMessage{
		Text: fmt.Sprintf("*You've been invited to join TexAU*\n\n*%s* (%s) has invited you to join the *%s* workspace on TexAU as a *%s*.", inviterName, inviterEmail, workspaceName, role),
		Attachments: []SlackAttachment{
			{
				Color: "#4A9EFF",
				Fields: []SlackField{
					{
						Title: "Workspace",
						Value: workspaceName,
						Short: true,
					},
					{
						Title: "Role",
						Value: role,
						Short: true,
					},
					{
						Title: "Invited By",
						Value: fmt.Sprintf("%s (%s)", inviterName, inviterEmail),
						Short: false,
					},
				},
				Actions: []SlackAction{
					{
						Type:  "button",
						Text:  "Accept Invitation",
						URL:   inviteURL,
						Style: "primary",
					},
				},
				Footer:     "TexAU",
				FooterIcon: s.footerIcon,
				Timestamp:  time.Now().Unix(),
			},
		},
	}
	return s.SendMessage(ctx, channel, message)
}

// SendSchedulerNotification sends a scheduler notification to Slack
func (s *SlackClient) SendSchedulerNotification(ctx context.Context, channel, jobID, status, statusMessage, jobURL string) error {
	message := &SlackMessage{
		Attachments: []SlackAttachment{
			{
				Color: "#10B981",
				Title: "Workflow Scheduled Successfully",
				Text:  statusMessage,
				Fields: []SlackField{
					{
						Title: "Job ID",
						Value: jobID,
						Short: true,
					},
					{
						Title: "Status",
						Value: status,
						Short: true,
					},
				},
				Actions: []SlackAction{
					{
						Type:  "button",
						Text:  "View Job Details",
						URL:   jobURL,
						Style: "primary",
					},
				},
				Footer:     "TexAU",
				FooterIcon: s.footerIcon,
				Timestamp:  time.Now().Unix(),
			},
		},
	}
	return s.SendMessage(ctx, channel, message)
}

// SendJobNotification sends a job completion notification to Slack
func (s *SlackClient) SendJobNotification(ctx context.Context, channel, jobID, status, message, jobURL string) error {
	color := "#10B981" // green for success
	switch status {
	case "failed", "error":
		color = "#EF4444" // red for failure
	case "warning":
		color = "#F59E0B" // orange for warning
	}

	slackMessage := &SlackMessage{
		Attachments: []SlackAttachment{
			{
				Color: color,
				Title: "Job Status Update",
				Text:  message,
				Fields: []SlackField{
					{
						Title: "Job ID",
						Value: jobID,
						Short: true,
					},
					{
						Title: "Status",
						Value: status,
						Short: true,
					},
				},
				Actions: []SlackAction{
					{
						Type: "button",
						Text: "View Job Details",
						URL:  jobURL,
					},
				},
				Footer:     "TexAU",
				FooterIcon: s.footerIcon,
				Timestamp:  time.Now().Unix(),
			},
		},
	}
	return s.SendMessage(ctx, channel, slackMessage)
}
