package redis

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// CacheManager interface defines all cache operations
type CacheManager interface {
	// Get cached reference data
	GetActionRegistry(ctx context.Context, actionID string) (*entities.ActionRegistry, error)
	GetActionPackage(ctx context.Context, packageID string) (*entities.ActionPackage, error)
	GetWaterfallTemplate(ctx context.Context, waterfallID string) (*entities.WaterfallTemplate, error)
	GetOrganizationApiKey(ctx context.Context, organizationID, workspaceID, packageID string) (*entities.OrganizationApiKey, error)

	// Get AI-related cached data
	GetAIModel(ctx context.Context, modelID string) (*entities.AIModel, error)

	// Preload cache on startup
	PreloadCache() error
}

const (
	// No TTL - cache forever (0 means no expiration in Redis)
	defaultCacheTTL = 0
)

// cacheManager implements CacheManager interface
type cacheManager struct {
	redisClient clients.RedisClient
	pgManager   data.Manager
	logger      *clients.Logger
}

// NewCacheManager creates a new cache manager (FX provider)
func NewCacheManager(redisClient clients.RedisClient, pgManager data.Manager, logger *clients.Logger) CacheManager {
	return &cacheManager{
		redisClient: redisClient,
		pgManager:   pgManager,
		logger:      logger,
	}
}
