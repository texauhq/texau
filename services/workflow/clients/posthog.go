package clients

import (
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
	pkglogging "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// NewPostHogClient creates a new PostHog client
// Returns the pkg posthog.Client directly - no need for wrappers
func NewPostHogClient(config *entities.Config, logger *Logger) (posthog.Client, error) {
	// Create PostHog config from workflow config
	phConfig := &pkgconfig.PostHogConfig{
		APIKey:      config.PostHogAPIKey,
		Host:        config.PostHogHost,
		Disabled:    config.PostHogDisabled,
		Environment: config.AppEnv,
	}

	// Set default host if not provided
	if phConfig.Host == "" {
		phConfig.Host = "https://eu.i.posthog.com"
	}

	// Convert workflow logger to pkg logger
	// Both wrap logrus.Logger, so we create a new pkg logger with the same underlying logrus instance
	pkgLogger := &pkglogging.Logger{
		Logger: logger.Logger, // Use the same underlying logrus.Logger
	}

	// Create and return pkg PostHog client directly
	return posthog.NewClient(phConfig, pkgLogger)
}
