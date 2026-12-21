package clients

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// RedisClient represents a Redis client interface
type RedisClient interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, expiration time.Duration) error
	SetNX(ctx context.Context, key string, value string, expiration time.Duration) (bool, error)
	Del(ctx context.Context, keys ...string) error
	// GetDel atomically reads and deletes key. A missing key returns "" and no error.
	GetDel(ctx context.Context, key string) (string, error)
	Exists(ctx context.Context, keys ...string) (int64, error)
	Publish(ctx context.Context, channel string, message string) error
	Close() error
	GetRawClient() *redis.Client
	DeleteByPattern(ctx context.Context, pattern string) error
	// IncrExpire atomically increments key and sets its TTL if it has none.
	IncrExpire(ctx context.Context, key string, expiration time.Duration) (int64, error)
}

// redisClient wraps the go-redis client
type redisClient struct {
	client *redis.Client
	logger *Logger
}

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
func (r *redisClient) Get(ctx context.Context, key string) (string, error) {
	val, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			// Key doesn't exist - this is not an error, just cache miss
			return "", nil
		}
		return "", fmt.Errorf("redis get failed for key %s: %w", key, err)
	}

	return val, nil
}

// GetDel atomically reads and deletes a key
func (r *redisClient) GetDel(ctx context.Context, key string) (string, error) {
	val, err := r.client.GetDel(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return "", nil
		}
		return "", fmt.Errorf("redis getdel failed for key %s: %w", key, err)
	}
	return val, nil
}

// Set stores a value in Redis with expiration
func (r *redisClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	err := r.client.Set(ctx, key, value, expiration).Err()
	if err != nil {
		return fmt.Errorf("redis set failed for key %s: %w", key, err)
	}
	return nil
}

// SetNX stores a value only if key does not already exist.
func (r *redisClient) SetNX(ctx context.Context, key string, value string, expiration time.Duration) (bool, error) {
	ok, err := r.client.SetNX(ctx, key, value, expiration).Result()
	if err != nil {
		return false, fmt.Errorf("redis setnx failed for key %s: %w", key, err)
	}
	return ok, nil
}

// Del deletes keys from Redis
func (r *redisClient) Del(ctx context.Context, keys ...string) error {
	err := r.client.Del(ctx, keys...).Err()
	if err != nil {
		return fmt.Errorf("redis del failed: %w", err)
	}
	return nil
}

// Exists checks if keys exist in Redis
func (r *redisClient) Exists(ctx context.Context, keys ...string) (int64, error) {
	count, err := r.client.Exists(ctx, keys...).Result()
	if err != nil {
		return 0, fmt.Errorf("redis exists failed: %w", err)
	}
	return count, nil
}

// Close closes the Redis connection
func (r *redisClient) Close() error {
	return r.client.Close()
}

// Publish publishes a message to a Redis channel
func (r *redisClient) Publish(ctx context.Context, channel string, message string) error {
	if err := r.client.Publish(ctx, channel, message).Err(); err != nil {
		return fmt.Errorf("redis publish failed for channel %s: %w", channel, err)
	}
	return nil
}

// GetRawClient returns the underlying redis.Client for advanced operations
func (r *redisClient) GetRawClient() *redis.Client {
	return r.client
}

// DeleteByPattern deletes all keys matching a glob pattern. Uses SCAN to avoid blocking.
func (r *redisClient) DeleteByPattern(ctx context.Context, pattern string) error {
	var cursor uint64
	for {
		keys, nextCursor, err := r.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("redis scan failed for pattern %s: %w", pattern, err)
		}
		if len(keys) > 0 {
			if err := r.client.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("redis del failed for pattern %s: %w", pattern, err)
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return nil
}

// incrExpireScript increments a key and sets its expiry only when the key has
// no TTL, so a parallel burst counts every failure and the window does not slide.
var incrExpireScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if redis.call('TTL', KEYS[1]) < 0 then
  redis.call('EXPIRE', KEYS[1], ARGV[1])
end
return n
`)

// IncrExpire increments key and sets expiration if the key has no TTL.
func (r *redisClient) IncrExpire(ctx context.Context, key string, expiration time.Duration) (int64, error) {
	sec := int(expiration.Seconds())
	if sec < 1 {
		sec = 1
	}
	n, err := incrExpireScript.Run(ctx, r.client, []string{key}, sec).Int64()
	if err != nil {
		return 0, fmt.Errorf("redis incr expire failed for key %s: %w", key, err)
	}
	return n, nil
}
