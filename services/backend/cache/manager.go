package cache

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// cacheManager implements CacheManager with L1 (LRU) and L2 (Redis) caching
type cacheManager struct {
	lruCache    LRUCache
	redisClient clients.RedisClient
	logger      *clients.Logger
}

// NewCacheManager creates a new two-level cache manager
func NewCacheManager(redisClient clients.RedisClient, config *entities.Config, logger *clients.Logger) CacheManager {
	capacity := 10000 // default
	if config.LRUCacheCapacity > 0 {
		capacity = config.LRUCacheCapacity
	}

	return &cacheManager{
		lruCache:    NewLRUCache(capacity),
		redisClient: redisClient,
		logger:      logger,
	}
}

// Get retrieves a value from cache (L1 LRU -> L2 Redis)
func (cm *cacheManager) Get(ctx context.Context, key string) (string, error) {
	// Try L1 cache (LRU) first
	if value, found := cm.lruCache.Get(key); found {
		cm.logger.WithFields(ctx, map[string]interface{}{
			"key":   key,
			"level": "L1_LRU",
		}).Debug("Cache hit")
		return value, nil
	}

	// Try L2 cache (Redis)
	value, err := cm.redisClient.Get(ctx, key)
	if err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"key": key,
		}).Warn("Failed to get from Redis cache")
		return "", err
	}

	if value != "" {
		// Cache hit in L2, store in L1 for faster access next time
		cm.lruCache.Set(key, value)
		cm.logger.WithFields(ctx, map[string]interface{}{
			"key":   key,
			"level": "L2_Redis",
		}).Debug("Cache hit, promoted to L1")
		return value, nil
	}

	// Cache miss
	cm.logger.WithFields(ctx, map[string]interface{}{
		"key": key,
	}).Debug("Cache miss")
	return "", nil
}

// Set stores a value in both L1 and L2 cache
func (cm *cacheManager) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	// Store in L1 cache (LRU)
	cm.lruCache.Set(key, value)

	// Store in L2 cache (Redis)
	if err := cm.redisClient.Set(ctx, key, value, expiration); err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"key": key,
		}).Warn("Failed to set in Redis cache")
		return err
	}

	cm.logger.WithFields(ctx, map[string]interface{}{
		"key": key,
	}).Debug("Cache set in both L1 and L2")
	return nil
}

// Delete removes a value from both L1 and L2 cache
func (cm *cacheManager) Delete(ctx context.Context, key string) error {
	// Delete from L1 cache (LRU)
	cm.lruCache.Delete(key)

	// Delete from L2 cache (Redis)
	if err := cm.redisClient.Del(ctx, key); err != nil {
		cm.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"key": key,
		}).Warn("Failed to delete from Redis cache")
		return err
	}

	cm.logger.WithFields(ctx, map[string]interface{}{
		"key": key,
	}).Debug("Cache deleted from both L1 and L2")
	return nil
}

// Exists checks if a key exists in cache (L1 or L2)
func (cm *cacheManager) Exists(ctx context.Context, key string) (bool, error) {
	// Check L1 cache first
	if _, found := cm.lruCache.Get(key); found {
		return true, nil
	}

	// Check L2 cache (Redis)
	count, err := cm.redisClient.Exists(ctx, key)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// Clear clears the L1 LRU cache
func (cm *cacheManager) Clear() {
	cm.lruCache.Clear()
	cm.logger.Info(context.Background(), "L1 LRU cache cleared")
}
