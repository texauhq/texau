package config

import (
	"os"
	"strconv"
	"time"
)

// Environment variable constants
const (
	// Database
	EnvDBHost      = "DB_HOST"
	EnvDBPort      = "DB_PORT"
	EnvDBName      = "DB_NAME"
	EnvDBUser      = "DB_USER"
	EnvDBPassword  = "DB_PASSWORD"
	EnvDBSSLMode   = "DB_SSL_MODE"
	EnvDatabaseURL = "DATABASE_URL"

	// Redis
	EnvRedisHost     = "REDIS_HOST"
	EnvRedisPort     = "REDIS_PORT"
	EnvRedisPassword = "REDIS_PASSWORD"
	EnvRedisDB       = "REDIS_DB"

	// RabbitMQ
	EnvRabbitMQURL   = "RABBITMQ_URL"
	EnvRabbitMQQueue = "RABBITMQ_QUEUE"

	// AWS
	EnvAWSRegion          = "AWS_REGION"
	EnvAWSAccessKeyID     = "AWS_ACCESS_KEY_ID"
	EnvAWSSecretAccessKey = "AWS_SECRET_ACCESS_KEY"
	EnvAWSS3Bucket        = "AWS_S3_BUCKET"

	// PostHog
	EnvPostHogAPIKey   = "POSTHOG_API_KEY"
	EnvPostHogHost     = "POSTHOG_HOST"
	EnvPostHogDisabled = "POSTHOG_DISABLED"

	// Application
	EnvAppEnv     = "APP_ENV"
	EnvLogLevel   = "LOG_LEVEL"
	EnvServerPort = "SERVER_PORT"
)

// FirstNonEmpty is the shared firstNonEmpty helper. Do not declare a second copy.
// It returns a when a is non-empty, otherwise b.
func FirstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// GetEnv retrieves an environment variable or returns a default value
func GetEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// GetEnvInt retrieves an environment variable as an integer or returns a default value
func GetEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

// GetEnvBool retrieves an environment variable as a boolean or returns a default value
func GetEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	}
	return defaultValue
}

// GetEnvDuration retrieves an environment variable as a duration or returns a default value
func GetEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}

// LoadPostgresConfigFromEnv loads PostgreSQL configuration from environment variables
func LoadPostgresConfigFromEnv() *PostgresConfig {
	return &PostgresConfig{
		Host:            GetEnv(EnvDBHost, "localhost"),
		Port:            GetEnv(EnvDBPort, "5432"),
		User:            GetEnv(EnvDBUser, "postgres"),
		Password:        GetEnv(EnvDBPassword, "postgres"),
		Database:        GetEnv(EnvDBName, "postgres"),
		SSLMode:         GetEnv(EnvDBSSLMode, "disable"),
		MaxOpenConns:    GetEnvInt("DB_MAX_OPEN_CONNS", 25),
		MaxIdleConns:    GetEnvInt("DB_MAX_IDLE_CONNS", 25),
		ConnMaxLifetime: GetEnvInt("DB_CONN_MAX_LIFETIME", 3600),
		ConnMaxIdleTime: GetEnvInt("DB_CONN_MAX_IDLE_TIME", 600),
		Environment:     GetEnv(EnvAppEnv, "production"),
	}
}

// LoadRedisConfigFromEnv loads Redis configuration from environment variables
func LoadRedisConfigFromEnv() *RedisConfig {
	return &RedisConfig{
		Host:         GetEnv(EnvRedisHost, "localhost"),
		Port:         GetEnv(EnvRedisPort, "6379"),
		Password:     GetEnv(EnvRedisPassword, ""),
		DB:           GetEnvInt(EnvRedisDB, 0),
		DialTimeout:  GetEnvDuration("REDIS_DIAL_TIMEOUT", 5*time.Second),
		ReadTimeout:  GetEnvDuration("REDIS_READ_TIMEOUT", 3*time.Second),
		WriteTimeout: GetEnvDuration("REDIS_WRITE_TIMEOUT", 3*time.Second),
		PoolSize:     GetEnvInt("REDIS_POOL_SIZE", 10),
		MinIdleConns: GetEnvInt("REDIS_MIN_IDLE_CONNS", 5),
	}
}

// LoadRabbitMQConfigFromEnv loads RabbitMQ configuration from environment variables
func LoadRabbitMQConfigFromEnv() *RabbitMQConfig {
	return &RabbitMQConfig{
		URL:              GetEnv(EnvRabbitMQURL, "amqp://guest:guest@localhost:5672/"),
		Queue:            GetEnv(EnvRabbitMQQueue, "default"),
		Exchange:         GetEnv("RABBITMQ_EXCHANGE", ""),
		RoutingKey:       GetEnv("RABBITMQ_ROUTING_KEY", ""),
		Durable:          GetEnvBool("RABBITMQ_DURABLE", true),
		AutoDelete:       GetEnvBool("RABBITMQ_AUTO_DELETE", false),
		AutoReconnect:    GetEnvBool("RABBITMQ_AUTO_RECONNECT", true),
		ReconnectDelay:   GetEnvDuration("RABBITMQ_RECONNECT_DELAY", time.Second),
		MaxReconnectTime: GetEnvDuration("RABBITMQ_MAX_RECONNECT_TIME", 30*time.Second),
	}
}

// LoadS3ConfigFromEnv loads S3 configuration from environment variables
func LoadS3ConfigFromEnv() *S3Config {
	return &S3Config{
		AWSConfig: AWSConfig{
			Region:          GetEnv(EnvAWSRegion, "us-east-1"),
			AccessKeyID:     GetEnv(EnvAWSAccessKeyID, ""),
			SecretAccessKey: GetEnv(EnvAWSSecretAccessKey, ""),
		},
		Bucket: GetEnv(EnvAWSS3Bucket, ""),
	}
}

// LoadSSMConfigFromEnv loads SSM configuration from environment variables
func LoadSSMConfigFromEnv() *SSMConfig {
	return &SSMConfig{
		AWSConfig: AWSConfig{
			Region:          GetEnv(EnvAWSRegion, "us-east-1"),
			AccessKeyID:     GetEnv(EnvAWSAccessKeyID, ""),
			SecretAccessKey: GetEnv(EnvAWSSecretAccessKey, ""),
		},
		CacheTTL: GetEnvDuration("SSM_CACHE_TTL", 10*time.Minute),
	}
}

// LoadSecretsManagerConfigFromEnv loads Secrets Manager configuration from environment variables
func LoadSecretsManagerConfigFromEnv() *SecretsManagerConfig {
	return &SecretsManagerConfig{
		AWSConfig: AWSConfig{
			Region:          GetEnv(EnvAWSRegion, "us-east-1"),
			AccessKeyID:     GetEnv(EnvAWSAccessKeyID, ""),
			SecretAccessKey: GetEnv(EnvAWSSecretAccessKey, ""),
		},
		CacheTTL: GetEnvDuration("SECRETS_MANAGER_CACHE_TTL", 10*time.Minute),
	}
}

// LoadPostHogConfigFromEnv loads PostHog configuration from environment variables
func LoadPostHogConfigFromEnv() *PostHogConfig {
	return &PostHogConfig{
		APIKey:      GetEnv(EnvPostHogAPIKey, ""),
		Host:        GetEnv(EnvPostHogHost, "https://app.posthog.com"),
		Disabled:    GetEnvBool(EnvPostHogDisabled, false),
		Environment: GetEnv(EnvAppEnv, ""),
	}
}
