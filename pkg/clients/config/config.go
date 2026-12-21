package config

import "time"

// RabbitMQConfig represents RabbitMQ connection configuration
type RabbitMQConfig struct {
	URL              string
	Queue            string
	Exchange         string
	RoutingKey       string
	Durable          bool
	AutoDelete       bool
	AutoReconnect    bool
	ReconnectDelay   time.Duration
	MaxReconnectTime time.Duration
}

// RedisConfig represents Redis connection configuration
type RedisConfig struct {
	Host         string
	Port         string
	Password     string
	DB           int
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
	MinIdleConns int
	PoolTimeout  time.Duration // Max wait time for connection from pool
}

// PostgresConfig represents PostgreSQL connection configuration
type PostgresConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Database        string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime int    // in seconds, connection max lifetime
	ConnMaxIdleTime int    // in seconds, connection max idle time
	QueryTimeout    int    // in seconds, query timeout - prevents infinite blocking when pool exhausted (default: 30)
	Environment     string // for controlling log level (GORM only)
}

// AWSConfig represents AWS service configuration
type AWSConfig struct {
	Region          string
	AccessKeyID     string
	SecretAccessKey string
}

// SSMConfig represents AWS SSM-specific configuration
type SSMConfig struct {
	AWSConfig
	CacheTTL time.Duration
}

// S3Config represents AWS S3-specific configuration
type S3Config struct {
	AWSConfig
	Bucket string
}

// SecretsManagerConfig represents AWS Secrets Manager-specific configuration
type SecretsManagerConfig struct {
	AWSConfig
	CacheTTL time.Duration
}

// PostHogConfig represents PostHog analytics configuration
type PostHogConfig struct {
	APIKey      string
	Host        string // Optional: custom PostHog host (defaults to https://app.posthog.com)
	Disabled    bool   // Disable event tracking (useful for dev/test environments)
	Environment string // Application environment (production, development, etc.) - only enables PostHog in production
}

// GrowthBookConfig represents GrowthBook feature flag configuration
type GrowthBookConfig struct {
	ClientKey     string // GrowthBook client key for fetching features
	APIHost       string // Optional: custom GrowthBook API host (defaults to https://cdn.growthbook.io)
	Disabled      bool   // Disable feature flags (useful for dev/test environments)
	WebhookSecret string // Secret for webhook verification (for real-time cache updates)
}

// DefaultRabbitMQConfig returns default RabbitMQ configuration
func DefaultRabbitMQConfig() *RabbitMQConfig {
	return &RabbitMQConfig{
		Durable:          true,
		AutoDelete:       false,
		AutoReconnect:    true,
		ReconnectDelay:   time.Second,
		MaxReconnectTime: 30 * time.Second,
	}
}

// DefaultRedisConfig returns default Redis configuration
func DefaultRedisConfig() *RedisConfig {
	return &RedisConfig{
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     10,
		MinIdleConns: 5,
		PoolTimeout:  10 * time.Second, // Max wait time for connection from pool
	}
}

// DefaultPostgresConfig returns default PostgreSQL configuration
func DefaultPostgresConfig() *PostgresConfig {
	return &PostgresConfig{
		SSLMode:      "disable",
		MaxOpenConns: 25,
		MaxIdleConns: 25,
		QueryTimeout: 30, // 30 seconds default query timeout
		Environment:  "production",
	}
}

// DefaultSSMConfig returns default SSM configuration
func DefaultSSMConfig() *SSMConfig {
	return &SSMConfig{
		CacheTTL: 10 * time.Minute,
	}
}

// DefaultSecretsManagerConfig returns default Secrets Manager configuration
func DefaultSecretsManagerConfig() *SecretsManagerConfig {
	return &SecretsManagerConfig{
		CacheTTL: 10 * time.Minute,
	}
}

// DefaultPostHogConfig returns default PostHog configuration
func DefaultPostHogConfig() *PostHogConfig {
	return &PostHogConfig{
		Host:     "https://app.posthog.com",
		Disabled: false,
	}
}

// DefaultGrowthBookConfig returns default GrowthBook configuration
func DefaultGrowthBookConfig() *GrowthBookConfig {
	return &GrowthBookConfig{
		APIHost:  "https://cdn.growthbook.io",
		Disabled: false,
	}
}
