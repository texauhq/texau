package rediscache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// noopClient is a no-op Redis client that doesn't fail the service
// Used when Redis is unavailable - all operations succeed but don't actually do anything
type noopClient struct {
	logger *logging.Logger
}

// Get for noopClient always returns cache miss (no error, empty value)
func (n *noopClient) Get(ctx context.Context, key string) (string, error) {
	// Return empty string (cache miss) - service will fetch from DB
	return "", nil
}

// Set for noopClient is a no-op (does nothing, returns success)
func (n *noopClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	// No-op - just return success
	return nil
}

// Del for noopClient is a no-op
func (n *noopClient) Del(ctx context.Context, keys ...string) error {
	// No-op - just return success
	return nil
}

// Exists for noopClient always returns 0
func (n *noopClient) Exists(ctx context.Context, keys ...string) (int64, error) {
	// No-op - return 0 (keys don't exist)
	return 0, nil
}

// Close for noopClient is a no-op
func (n *noopClient) Close() error {
	// No-op - nothing to close
	return nil
}

// GetRawClient for noopClient returns nil (no underlying client)
func (n *noopClient) GetRawClient() *redis.Client {
	return nil
}
