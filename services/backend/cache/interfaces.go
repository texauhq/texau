package cache

import (
	"context"
	"time"
)

// CacheManager defines the interface for cache operations
type CacheManager interface {
	// Get retrieves a value from cache (L1 LRU -> L2 Redis)
	Get(ctx context.Context, key string) (string, error)

	// Set stores a value in cache (both L1 LRU and L2 Redis)
	Set(ctx context.Context, key string, value string, expiration time.Duration) error

	// Delete removes a value from cache (both L1 LRU and L2 Redis)
	Delete(ctx context.Context, key string) error

	// Exists checks if a key exists in cache
	Exists(ctx context.Context, key string) (bool, error)

	// Clear clears the L1 LRU cache
	Clear()
}
