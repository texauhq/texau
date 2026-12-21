package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

const resendSendEmailURL = "https://api.resend.com/emails"

// ResendClient handles email sending via the Resend API
type ResendClient struct {
	apiKey     string
	fromEmail  string
	fromName   string
	httpClient *http.Client
	logger     *Logger
}

// resendEmailRequest is the JSON payload for the Resend /emails endpoint
type resendEmailRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
}

// resendEmailResponse is the success response from the Resend API
type resendEmailResponse struct {
	ID string `json:"id"`
}

// resendErrorResponse is the error response from the Resend API
type resendErrorResponse struct {
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
	Name       string `json:"name"`
}

// NewResendClient creates a new Resend email client instance
func NewResendClient(config *entities.Config, logger *Logger) *ResendClient {
	return &ResendClient{
		apiKey:    config.ResendAPIKey,
		fromEmail: config.ResendFromEmail,
		fromName:  config.ResendFromName,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// SendEmail implements the EmailProvider interface for Resend
func (r *ResendClient) SendEmail(ctx context.Context, recipients []string, subject string, body string) error {
	if r.apiKey == "" {
		r.logger.Warn(ctx, "Resend API key not configured, skipping email notification")
		return nil
	}

	if len(recipients) == 0 {
		return fmt.Errorf("recipients list cannot be empty")
	}

	from := r.fromEmail
	if r.fromName != "" {
		from = fmt.Sprintf("%s <%s>", r.fromName, r.fromEmail)
	}

	payload := resendEmailRequest{
		From:    from,
		To:      recipients,
		Subject: subject,
		HTML:    body,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		r.logger.WithError(ctx, err).Error("Failed to marshal Resend payload")
		return fmt.Errorf("failed to marshal Resend payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resendSendEmailURL, bytes.NewBuffer(jsonData))
	if err != nil {
		r.logger.WithError(ctx, err).Error("Failed to create Resend request")
		return fmt.Errorf("failed to create Resend request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", r.apiKey))

	r.logger.WithFields(ctx, map[string]interface{}{
		"recipients_count": len(recipients),
		"subject":          subject,
	}).Info("Sending email via Resend")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		r.logger.WithError(ctx, err).Error("Failed to send email via Resend")
		return fmt.Errorf("failed to send email via Resend: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read Resend response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp resendErrorResponse
		if jsonErr := json.Unmarshal(respBody, &errResp); jsonErr == nil && errResp.Message != "" {
			r.logger.WithFields(ctx, map[string]interface{}{
				"status_code": resp.StatusCode,
				"error_name":  errResp.Name,
				"error":       errResp.Message,
			}).Error("Resend API returned error")
			return fmt.Errorf("resend API error (%s): %s", errResp.Name, errResp.Message)
		}
		r.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
		}).Error("Resend API returned error status")
		return fmt.Errorf("resend API returned status %d", resp.StatusCode)
	}

	var successResp resendEmailResponse
	if err := json.Unmarshal(respBody, &successResp); err == nil && successResp.ID != "" {
		r.logger.WithFields(ctx, map[string]interface{}{
			"email_id":         successResp.ID,
			"recipients_count": len(recipients),
			"subject":          subject,
		}).Info("Email sent successfully via Resend")
	} else {
		r.logger.WithFields(ctx, map[string]interface{}{
			"recipients_count": len(recipients),
			"subject":          subject,
		}).Info("Email sent successfully via Resend")
	}

	return nil
}

// Ensure ResendClient implements EmailProvider interface
var _ EmailProvider = (*ResendClient)(nil)
