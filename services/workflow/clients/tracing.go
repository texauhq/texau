package clients

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// NewTracingClient creates a new tracing client using pkg/observability
func NewTracingClient(config *entities.Config, logger *Logger) (tracing.Client, error) {
	// Tracing is disabled
	logger.Logger.Info("Tracing is disabled")
	return tracing.NewClient(tracing.Config{Enabled: false})
}

// ShutdownTracing gracefully shuts down the tracing client
func ShutdownTracing(ctx context.Context, client tracing.Client, logger *Logger) error {
	if client == nil {
		return nil
	}

	logger.Logger.Info("Shutting down tracing client...")
	if err := client.Shutdown(ctx); err != nil {
		logger.Logger.WithError(err).Error("Failed to shutdown tracing client")
		return err
	}

	logger.Logger.Info("Tracing client shutdown successfully")
	return nil
}
