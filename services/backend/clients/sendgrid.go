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

// SendGridClient handles email sending via SendGrid API
type SendGridClient struct {
	apiKey     string
	fromEmail  string
	fromName   string
	httpClient *http.Client
	logger     *Logger
}

// SendGridEmail represents SendGrid email structure
type SendGridEmail struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

// SendGridContent represents email content
type SendGridContent struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// SendGridPersonalization represents email personalization
type SendGridPersonalization struct {
	To []SendGridEmail `json:"to"`
}

// SendGridPayload represents the SendGrid API payload
type SendGridPayload struct {
	Personalizations []SendGridPersonalization `json:"personalizations"`
	From             SendGridEmail             `json:"from"`
	Subject          string                    `json:"subject"`
	Content          []SendGridContent         `json:"content"`
}

// NewSendGridClient creates a new SendGrid client instance
func NewSendGridClient(config *entities.Config, logger *Logger) *SendGridClient {
	return &SendGridClient{
		apiKey:    config.SendGridAPIKey,
		fromEmail: config.SendGridFromEmail,
		fromName:  config.SendGridFromName,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// SendEmail implements the EmailProvider interface for SendGrid
func (s *SendGridClient) SendEmail(ctx context.Context, recipients []string, subject string, body string) error {
	if s.apiKey == "" {
		s.logger.Warn(ctx, "SendGrid API key not configured, skipping email notification")
		return nil
	}

	if len(recipients) == 0 {
		return fmt.Errorf("recipients list cannot be empty")
	}

	// Convert recipients to SendGrid format
	toEmails := make([]SendGridEmail, 0, len(recipients))
	for _, email := range recipients {
		toEmails = append(toEmails, SendGridEmail{
			Email: email,
		})
	}

	payload := SendGridPayload{
		Personalizations: []SendGridPersonalization{
			{
				To: toEmails,
			},
		},
		From: SendGridEmail{
			Email: s.fromEmail,
			Name:  s.fromName,
		},
		Subject: subject,
		Content: []SendGridContent{
			{
				Type:  "text/html",
				Value: body,
			},
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to marshal SendGrid payload")
		return fmt.Errorf("failed to marshal SendGrid payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.sendgrid.com/v3/mail/send", bytes.NewBuffer(jsonData))
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create SendGrid request")
		return fmt.Errorf("failed to create SendGrid request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.apiKey))

	s.logger.WithFields(ctx, map[string]interface{}{
		"recipients_count": len(recipients),
		"subject":          subject,
	}).Info("Sending email via SendGrid")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to send email via SendGrid")
		return fmt.Errorf("failed to send email via SendGrid: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
		}).Error("SendGrid API returned error status")
		return fmt.Errorf("sendgrid API returned status %d", resp.StatusCode)
	}

	s.logger.Info(ctx, "Email sent successfully via SendGrid")
	return nil
}

// Ensure SendGridClient implements EmailProvider interface
var _ EmailProvider = (*SendGridClient)(nil)
