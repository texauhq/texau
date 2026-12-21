package clients

import (
	"context"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

const supportedEmailProviders = "customerio, bird, resend, smtp, none"

// NewEmailProvider creates an email provider based on configuration
// This factory function makes it easy to switch between different email providers
// by simply changing the EMAIL_PROVIDER environment variable
func NewEmailProvider(config *entities.Config, logger *Logger) (EmailProvider, error) {
	provider := strings.ToLower(strings.TrimSpace(config.EmailProvider))
	if provider == "" {
		provider = "customerio"
	}

	logger.WithFields(context.TODO(), map[string]interface{}{
		"provider": provider,
	}).Info("Initializing email provider")

	switch provider {
	case "customerio":
		return NewCustomerIOClient(config, logger), nil
	case "bird":
		return NewBirdClient(config, logger), nil
	case "sendgrid", "aws-ses", "ses":
		return nil, fmt.Errorf("email provider %q is not configurable: its settings are not read from the environment (supported: %s)", provider, supportedEmailProviders)
	case "resend":
		return NewResendClient(config, logger), nil
	case "smtp":
		return NewSMTPClient(config, logger), nil
	case "none":
		return &NoopEmailProvider{logger: logger}, nil
	default:
		return nil, fmt.Errorf("unsupported email provider: %s (supported: %s)", provider, supportedEmailProviders)
	}
}
