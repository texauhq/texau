package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// BirdClient handles email sending via Bird API
type BirdClient struct {
	channelID   string
	workspaceID string
	apiKey      string
	httpClient  *http.Client
	logger      *Logger
}

// Contact represents an email contact for Bird API
type Contact struct {
	IdentifierKey   string `json:"identifierKey"`
	IdentifierValue string `json:"identifierValue"`
}

// Receiver represents the receiver object for Bird API
type Receiver struct {
	Contacts []Contact `json:"contacts"`
}

// HTMLMetadata represents metadata for HTML email
type HTMLMetadata struct {
	Subject string `json:"subject"`
}

// HTMLContent represents HTML email content for Bird API
type HTMLContent struct {
	HTML     string       `json:"html"`
	Metadata HTMLMetadata `json:"metadata"`
}

// EmailBody represents the email body structure for Bird API
type EmailBody struct {
	Type string       `json:"type"`
	HTML *HTMLContent `json:"html,omitempty"`
}

// EmailPayload represents the Bird API email payload
type EmailPayload struct {
	Receiver Receiver  `json:"receiver"`
	Body     EmailBody `json:"body"`
}

// NewBirdClient creates a new Bird client instance
func NewBirdClient(config *entities.Config, logger *Logger) *BirdClient {
	return &BirdClient{
		channelID:   config.BirdChannelID,
		workspaceID: config.BirdWorkspaceID,
		apiKey:      config.BirdAPIKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// SendEmail sends an email via Bird API
func (b *BirdClient) SendEmail(ctx context.Context, recipients []string, subject string, body string) error {
	if b.channelID == "" || b.workspaceID == "" || b.apiKey == "" {
		return fmt.Errorf("bird client not configured: missing required configuration")
	}

	// Validate that recipients list is not empty
	if len(recipients) == 0 {
		return fmt.Errorf("recipients list cannot be empty")
	}

	url := fmt.Sprintf("https://api.bird.com/workspaces/%s/channels/%s/messages", b.workspaceID, b.channelID)

	// Convert recipients to Contact format and validate email addresses
	contacts := make([]Contact, 0, len(recipients))
	for _, email := range recipients {
		// Validate email format
		if _, err := mail.ParseAddress(email); err != nil {
			b.logger.WithFields(ctx, map[string]interface{}{
				"invalid_email": email,
			}).Warn("Skipping invalid email address")
			continue
		}
		contacts = append(contacts, Contact{
			IdentifierKey:   "emailaddress",
			IdentifierValue: email,
		})
	}

	// Check if we have any valid recipients after validation
	if len(contacts) == 0 {
		return fmt.Errorf("no valid email addresses found in recipients list")
	}

	payload := EmailPayload{
		Receiver: Receiver{
			Contacts: contacts,
		},
		Body: EmailBody{
			Type: "html",
			HTML: &HTMLContent{
				HTML: body,
				Metadata: HTMLMetadata{
					Subject: subject,
				},
			},
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal email payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("AccessKey %s", b.apiKey))

	b.logger.WithFields(ctx, map[string]interface{}{
		"recipients_count": len(contacts),
		"subject":          subject,
	}).Info("Sending email via Bird")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send email request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Parse response body for logging
	var responseBody map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&responseBody)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusAccepted {
		var errMsg string
		if msg, ok := responseBody["message"].(string); ok && msg != "" {
			errMsg = msg
		} else if errStr, ok := responseBody["error"].(string); ok && errStr != "" {
			errMsg = errStr
		} else {
			errMsg = fmt.Sprintf("%v", responseBody)
		}
		b.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
			"response":    responseBody,
		}).Error("Bird API error")
		return fmt.Errorf("bird API returned status %d: %s", resp.StatusCode, errMsg)
	}

	b.logger.Info(ctx, "Email sent successfully via Bird")

	return nil
}
