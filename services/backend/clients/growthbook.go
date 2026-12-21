package clients

import (
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
	pkglogging "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// NewGrowthBookClient creates a new GrowthBook feature flag client.
// It wires the backend's Redis client (which satisfies rediscache.Client) so that
// HandleFeatureEventWebhook can persist per-feature env settings to Redis.
func NewGrowthBookClient(config *entities.Config, logger *Logger, redis RedisClient) (growthbook.Client, error) {
	gbConfig := &pkgconfig.GrowthBookConfig{
		ClientKey: config.GrowthbookClientKey,
		APIHost:   config.GrowthbookAPIHost,
	}

	pkgLogger := &pkglogging.Logger{
		Logger: logger.Logger,
	}

	return growthbook.NewClient(gbConfig, pkgLogger, redis)
}
