package clients

import (
	"context"
	"time"

	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/rediscache"
	pkglogging "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// NewGrowthBookClient creates a new GrowthBook feature flag client with Redis cache support.
// Returns a noop client if the client key is missing or GrowthBook is disabled (graceful degradation).
func NewGrowthBookClient(config *entities.Config, logger *Logger) (growthbook.Client, error) {
	pkgLogger := &pkglogging.Logger{
		Logger: logger.Logger,
	}

	// Build the Redis cache client to back GrowthBook feature flag caching
	redisCacheClient, err := rediscache.NewClient(&pkgconfig.RedisConfig{
		Host:         config.RedisHost,
		Port:         config.RedisPort,
		Password:     config.RedisPassword,
		DB:           config.RedisDB,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     10,
		MinIdleConns: 5,
	}, pkgLogger)
	if err != nil {
		// rediscache.NewClient returns a noop on connection failure, so this path
		// is only hit on a hard configuration error; log and proceed without cache.
		logger.WithError(context.TODO(), err).Warn("Failed to create Redis cache client for GrowthBook; proceeding without cache")
	}

	gbConfig := &pkgconfig.GrowthBookConfig{
		ClientKey: config.GrowthBookClientKey,
		APIHost:   config.GrowthBookAPIHost,
	}

	return growthbook.NewClient(gbConfig, pkgLogger, redisCacheClient)
}
