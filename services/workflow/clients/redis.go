package clients

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// RedisClient represents a Redis client interface
type RedisClient interface {
	Get(ctx context.Context, key string, dest *string) error
	Set(ctx context.Context, key string, value string, expiration time.Duration) error
	Del(ctx context.Context, key string) error
	XAdd(ctx context.Context, stream string, values map[string]interface{}) (string, error)
	Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error)
	Subscribe(ctx context.Context, channels ...string) *redis.PubSub
	Publish(ctx context.Context, channel string, message string) error
	// RawClient returns the underlying *redis.Client for operations that require
	// direct access (e.g. ScriptLoad / EvalSha used by pkg/lua ScriptRepository).
	RawClient() *redis.Client
}

// redisClient wraps the go-redis client
type redisClient struct {
	client *redis.Client
	logger *Logger
}

// TODO: Switch this to use pkg/clients/rediscache.Client so the workflow service shares
// a single, consistent Redis client implementation with the rest of the platform.
// Once migrated, RedisClient interface and redisClient struct below can be removed,
// and callers (e.g. NewGrowthBookClient) can receive rediscache.Client directly via DI
// instead of constructing a second connection to Redis.
func NewRedis(config *entities.Config, logger *Logger) (RedisClient, error) {
	// Create Redis client options
	opts := &redis.Options{
		Addr:         fmt.Sprintf("%s:%s", config.RedisHost, config.RedisPort),
		Password:     config.RedisPassword,
		DB:           config.RedisDB,
		DialTimeout:  time.Duration(config.RedisDialTimeoutSec) * time.Second,
		ReadTimeout:  time.Duration(config.RedisReadTimeoutSec) * time.Second,
		WriteTimeout: time.Duration(config.RedisWriteTimeoutSec) * time.Second,
		PoolSize:     config.RedisPoolSize,
		MinIdleConns: config.RedisMinIdleConns,
		PoolTimeout:  time.Duration(config.RedisPoolTimeoutSec) * time.Second, // Max wait time for connection from pool
	}

	// TLS to Redis only when REDIS_TLS_ENABLED=true (e.g. ElastiCache)
	if config.RedisTLSEnabled {
		opts.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			// AWS ElastiCache uses AWS-managed certificates
			// No custom certificates needed - system CA bundle is used
		}
		logger.Info(context.Background(), "TLS enabled for Redis connection")
	}

	rdb := redis.NewClient(opts)

	// Try to ping Redis - fail the service if unavailable
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		logger.WithFields(context.Background(), map[string]interface{}{
			"host":  config.RedisHost,
			"port":  config.RedisPort,
			"db":    config.RedisDB,
			"env":   config.AppEnv,
			"error": err.Error(),
		}).Error("Failed to connect to Redis")

		// Close the client before returning error
		_ = rdb.Close()

		return nil, fmt.Errorf("failed to connect to Redis at %s:%s: %w", config.RedisHost, config.RedisPort, err)
	}

	logger.Info(context.Background(), "Redis client initialized successfully",
		"host", config.RedisHost,
		"port", config.RedisPort,
		"db", config.RedisDB,
		"env", config.AppEnv,
		"tls", config.RedisTLSEnabled,
	)

	return &redisClient{
		client: rdb,
		logger: logger,
	}, nil
}

// Get retrieves a value from Redis
func (r *redisClient) Get(ctx context.Context, key string, dest *string) error {
	val, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			// Key doesn't exist - this is not an error, just cache miss
			return nil
		}
		return fmt.Errorf("redis get failed for key %s: %w", key, err)
	}

	*dest = val
	return nil
}

// Set stores a value in Redis with expiration
func (r *redisClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	err := r.client.Set(ctx, key, value, expiration).Err()
	if err != nil {
		return fmt.Errorf("redis set failed for key %s: %w", key, err)
	}
	return nil
}

// Del removes a key from Redis. Deleting a key that doesn't exist is a no-op (not an error).
func (r *redisClient) Del(ctx context.Context, key string) error {
	if err := r.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("redis del failed for key %s: %w", key, err)
	}
	return nil
}

// XAdd adds a message to a Redis Stream
func (r *redisClient) XAdd(ctx context.Context, stream string, values map[string]interface{}) (string, error) {
	result, err := r.client.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		Values: values,
	}).Result()
	if err != nil {
		return "", fmt.Errorf("redis xadd failed for stream %s: %w", stream, err)
	}
	return result, nil
}

// Eval executes a Lua script on Redis
func (r *redisClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
	result, err := r.client.Eval(ctx, script, keys, args...).Result()
	if err != nil {
		return nil, fmt.Errorf("redis eval failed: %w", err)
	}
	return result, nil
}

// Subscribe subscribes to one or more Redis channels and returns a PubSub handle.
// The caller must call ps.Receive(ctx) once to confirm the subscription is active
// before making any API calls that depend on the callback being received.
// The caller owns the PubSub and must call ps.Close() when done.
func (r *redisClient) Subscribe(ctx context.Context, channels ...string) *redis.PubSub {
	return r.client.Subscribe(ctx, channels...)
}

// Publish publishes a message to a Redis channel
func (r *redisClient) Publish(ctx context.Context, channel string, message string) error {
	if err := r.client.Publish(ctx, channel, message).Err(); err != nil {
		return fmt.Errorf("redis publish failed for channel %s: %w", channel, err)
	}
	return nil
}

// RawClient returns the underlying *redis.Client for use with pkg/lua ScriptRepository.
func (r *redisClient) RawClient() *redis.Client {
	return r.client
}
