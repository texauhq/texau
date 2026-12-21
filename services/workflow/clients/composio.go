package clients

import (
	"context"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// NewComposioClient constructs a Composio REST v3/v3.1 client when COMPOSIO_API_KEY is set.
// When COMPOSIO_API_KEY is unset or empty, it returns nil cleanly so OSS deployments boot
// without Composio configured (AG4).
func NewComposioClient(config *entities.Config, logger *Logger) composio.Client {
	if config == nil || strings.TrimSpace(config.ComposioAPIKey) == "" {
		if logger != nil {
			logger.Info(context.Background(), "COMPOSIO_API_KEY not set; Composio integration disabled")
		}
		return nil
	}

	baseURL, err := qamock.ResolveComposioBaseURL(config.ComposioBaseURL, config.QAMockProviderURL, config.QAMockSkipHosts, config.AppEnv)
	if err != nil {
		if logger != nil {
			logger.WithError(context.Background(), err).Error("Invalid QA mock config for Composio client; refusing to initialize")
		}
		return nil
	}

	client := composio.NewClient(composio.Config{
		APIKey:  strings.TrimSpace(config.ComposioAPIKey),
		BaseURL: baseURL,
	})
	if logger != nil {
		logger.Info(context.Background(), "Composio client initialized")
	}
	return client
}
