package rediscache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Client represents a Redis client interface
type Client interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, expiration time.Duration) error
	Del(ctx context.Context, keys ...string) error
	Exists(ctx context.Context, keys ...string) (int64, error)
	Close() error
	GetRawClient() *redis.Client
}

// client wraps the go-redis client
type client struct {
	rdb    *redis.Client
	logger *logging.Logger
}

// NewClient creates a new Redis client
// Returns a noop client if connection fails (graceful degradation)
func NewClient(cfg *config.RedisConfig, log *logging.Logger) (Client, error) {
	if log == nil {
		panic("logger is required")
	}

	// Create Redis client with configuration
	rdb := redis.NewClient(&redis.Options{
		Addr:         fmt.Sprintf("%s:%s", cfg.Host, cfg.Port),
		Password:     cfg.Password,
		DB:           cfg.DB,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		PoolSize:     cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns,
		PoolTimeout:  cfg.PoolTimeout, // Max wait time for connection from pool
	})

	// Try to ping Redis, but don't fail if it's unavailable
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.WithError(context.Background(), err).WithFields(map[string]interface{}{
			"host": cfg.Host,
			"port": cfg.Port,
		}).Warn("Failed to connect to Redis - using no-op client (cache disabled)")

		// Return a no-op client instead of failing
		return &noopClient{
			logger: log,
		}, nil
	}

	log.Infof(context.Background(), "Redis client initialized successfully - host: %s, port: %s, db: %d",
		cfg.Host,
		cfg.Port,
		cfg.DB,
	)

	return &client{
		rdb:    rdb,
		logger: log,
	}, nil
}

// Get retrieves a value from Redis
func (c *client) Get(ctx context.Context, key string) (string, error) {
	val, err := c.rdb.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			// Key doesn't exist - this is not an error, just cache miss
			return "", nil
		}
		return "", fmt.Errorf("redis get failed for key %s: %w", key, err)
	}

	return val, nil
}

// Set stores a value in Redis with expiration
func (c *client) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	err := c.rdb.Set(ctx, key, value, expiration).Err()
	if err != nil {
		return fmt.Errorf("redis set failed for key %s: %w", key, err)
	}
	return nil
}

// Del deletes keys from Redis
func (c *client) Del(ctx context.Context, keys ...string) error {
	err := c.rdb.Del(ctx, keys...).Err()
	if err != nil {
		return fmt.Errorf("redis del failed: %w", err)
	}
	return nil
}

// Exists checks if keys exist in Redis
func (c *client) Exists(ctx context.Context, keys ...string) (int64, error) {
	count, err := c.rdb.Exists(ctx, keys...).Result()
	if err != nil {
		return 0, fmt.Errorf("redis exists failed: %w", err)
	}
	return count, nil
}

// Close closes the Redis connection
func (c *client) Close() error {
	return c.rdb.Close()
}

// GetRawClient returns the underlying redis.Client for advanced operations
func (c *client) GetRawClient() *redis.Client {
	return c.rdb
}
