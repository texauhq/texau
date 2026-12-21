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

const customerIOSendEmailURL = "https://api.customer.io/v1/send/email"

// CustomerIOClient handles email sending via Customer.io API
type CustomerIOClient struct {
	apiKey     string
	fromEmail  string
	httpClient *http.Client
	logger     *Logger
}

// customerIOEmailRequest represents the Customer.io send email request payload
type customerIOEmailRequest struct {
	To          string            `json:"to"`
	From        string            `json:"from"`
	Subject     string            `json:"subject"`
	Body        string            `json:"body"`
	Identifiers map[string]string `json:"identifiers"`
}

// NewCustomerIOClient creates a new Customer.io client instance
func NewCustomerIOClient(config *entities.Config, logger *Logger) *CustomerIOClient {
	return &CustomerIOClient{
		apiKey:    config.CustomerIOAPIKey,
		fromEmail: config.CustomerIOFromEmail,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// SendEmail sends an email via Customer.io API
// recipients: only the first recipient is used (Customer.io send/email is per-recipient)
func (c *CustomerIOClient) SendEmail(ctx context.Context, recipients []string, subject string, body string) error {
	if c.apiKey == "" {
		return fmt.Errorf("customer.io client not configured: missing API key")
	}
	if len(recipients) == 0 {
		return fmt.Errorf("recipients list cannot be empty")
	}

	to := recipients[0]

	payload := customerIOEmailRequest{
		To:      to,
		From:    c.fromEmail,
		Subject: subject,
		Body:    body,
		Identifiers: map[string]string{
			"email": to,
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal customer.io email payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, customerIOSendEmailURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create customer.io request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))

	c.logger.WithFields(ctx, map[string]interface{}{
		"recipient": to,
		"subject":   subject,
	}).Info("Sending email via Customer.io")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send customer.io email request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	var responseBody map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&responseBody)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusAccepted {
		var errMsg string
		if msg, ok := responseBody["message"].(string); ok && msg != "" {
			errMsg = msg
		} else {
			errMsg = fmt.Sprintf("%v", responseBody)
		}
		c.logger.WithFields(ctx, map[string]interface{}{
			"status_code": resp.StatusCode,
			"response":    responseBody,
		}).Error("Customer.io API error")
		return fmt.Errorf("customer.io API returned status %d: %s", resp.StatusCode, errMsg)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"recipient": to,
		"subject":   subject,
	}).Info("Email sent successfully via Customer.io")

	return nil
}

// Ensure CustomerIOClient implements EmailProvider interface
var _ EmailProvider = (*CustomerIOClient)(nil)
