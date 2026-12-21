package clients

import (
	"context"
)

// EmailProvider defines the interface for email sending services
// Any email provider (Bird, SendGrid, AWS SES, etc.) should implement this interface
type EmailProvider interface {
	// SendEmail sends an email to the specified recipients
	// recipients: list of email addresses
	// subject: email subject line
	// body: HTML body content
	SendEmail(ctx context.Context, recipients []string, subject string, body string) error
}

// Ensure BirdClient implements EmailProvider interface
var _ EmailProvider = (*BirdClient)(nil)
