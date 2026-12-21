package clients

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func LoadConfig() (*entities.Config, error) {
	err := godotenv.Load()
	if err != nil && !os.IsNotExist(err) {
		log.Printf("No .env file found or error loading .env file: %v", err)
	}

	features, err := edition.Load(os.Getenv)
	if err != nil {
		return nil, fmt.Errorf("failed to load edition config: %w", err)
	}
	// Hosted keeps the pre-branch defaults. OSS (and compose, which sets these
	// explicitly) uses the values that replaced the baked workflow .env.
	redisPasswordDefault := "localhost"
	rabbitQueueDefault := "workflow_triggers"
	if features.Edition == edition.OSS {
		redisPasswordDefault = ""
		rabbitQueueDefault = "table.run.queue"
	}

	redisDB, _ := strconv.Atoi(getEnv("REDIS_DB", "0"))
	redisPoolSize, _ := strconv.Atoi(getEnv("REDIS_POOL_SIZE", "10"))
	redisMinIdleConns, _ := strconv.Atoi(getEnv("REDIS_MIN_IDLE_CONNS", "5"))
	redisDialTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_DIAL_TIMEOUT_SEC", "5"))
	redisReadTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_READ_TIMEOUT_SEC", "3"))
	redisWriteTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_WRITE_TIMEOUT_SEC", "3"))
	redisPoolTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_POOL_TIMEOUT_SEC", "10"))
	redisTLSEnabled, _ := strconv.ParseBool(getEnv("REDIS_TLS_ENABLED", "false"))
	workerPoolSize, _ := strconv.Atoi(getEnv("WORKER_POOL_SIZE", "10"))
	dbMaxOpenConns, _ := strconv.Atoi(getEnv("DB_MAX_OPEN_CONNS", "50"))
	dbMaxIdleConns, _ := strconv.Atoi(getEnv("DB_MAX_IDLE_CONNS", "10"))
	dbConnMaxLifetimeSec, _ := strconv.Atoi(getEnv("DB_CONN_MAX_LIFETIME_SEC", "300"))
	dbConnMaxIdleTimeSec, _ := strconv.Atoi(getEnv("DB_CONN_MAX_IDLE_TIME_SEC", "120"))
	dbQueryTimeoutSec, _ := strconv.Atoi(getEnv("DB_QUERY_TIMEOUT_SEC", "30"))
	postHogDisabled, _ := strconv.ParseBool(getEnv("POSTHOG_DISABLED", "false"))
	rateLimiterEnabled, _ := strconv.ParseBool(getEnv("RATE_LIMITER_ENABLED", "true"))
	maxWaitPerJob, convErr := strconv.Atoi(getEnv("RATE_LIMIT_MAX_WAIT_PER_JOB_SEC", "0"))
	if convErr != nil || maxWaitPerJob < 0 {
		maxWaitPerJob = 0
	}
	fairSharePct, _ := strconv.Atoi(getEnv("RATE_LIMIT_WORKSPACE_FAIR_SHARE_PCT", "20"))
	if fairSharePct < 1 || fairSharePct > 100 {
		fairSharePct = 20
	}
	composioPlatformRate, _ := strconv.Atoi(getEnv("COMPOSIO_PLATFORM_RATE_LIMIT_PER_MINUTE", "0"))
	if composioPlatformRate < 0 {
		composioPlatformRate = 0
	}
	composioMonthlyCap, err := strconv.ParseInt(getEnv("COMPOSIO_MONTHLY_WORKSPACE_CAP", "0"), 10, 64)
	if err != nil || composioMonthlyCap < 0 {
		composioMonthlyCap = 0
	}

	// Parallel row processing configuration
	// Default: enable in production/staging, disable in local/development for easier debugging
	appEnv := getEnv("APP_ENV", "")
	enableParallelRowProcessing, _ := strconv.ParseBool(getEnv("ENABLE_PARALLEL_ROW_PROCESSING",
		func() string {
			if appEnv == "production" || appEnv == "develop" {
				return "true"
			}
			return "false"
		}()))
	dispatcherMaxPending, _ := strconv.Atoi(getEnv("DISPATCHER_MAX_PENDING", "5000"))
	rowWorkerPoolSize, _ := strconv.Atoi(getEnv("ROW_WORKER_POOL_SIZE", "5"))
	dispatcherPlanPriority, err := loadDispatcherPlanPriority()
	if err != nil {
		return nil, err
	}
	workspaceConcurrencyLimit, err := loadWorkspaceConcurrencyLimit()
	if err != nil {
		return nil, err
	}
	log.Printf("workflow dispatcher plan priority loaded: %+v", dispatcherPlanPriority)
	log.Printf("workflow workspace concurrency limit loaded: %+v", workspaceConcurrencyLimit)

	return &entities.Config{
		Features: features,

		// Database
		DBHost:               getEnv("DB_HOST", "localhost"),
		DBPort:               getEnv("DB_PORT", "5432"),
		DBName:               getEnv("DB_NAME", "temporal_workflows"),
		DBUser:               getEnv("DB_USER", "postgres"),
		DBPassword:           getEnv("DB_PASSWORD", "postgres"),
		DBSSLMode:            getEnv("DB_SSL_MODE", "disable"),
		DatabaseURL:          getEnv("DATABASE_URL", ""), // For template processor
		DBMaxOpenConns:       dbMaxOpenConns,
		DBMaxIdleConns:       dbMaxIdleConns,
		DBConnMaxLifetimeSec: dbConnMaxLifetimeSec,
		DBConnMaxIdleTimeSec: dbConnMaxIdleTimeSec,
		DBQueryTimeoutSec:    dbQueryTimeoutSec,

		// Redis
		RedisHost:            getEnv("REDIS_HOST", "localhost"),
		RedisPort:            getEnv("REDIS_PORT", "6379"),
		RedisPassword:        getEnv("REDIS_PASSWORD", redisPasswordDefault),
		RedisDB:              redisDB,
		RedisPoolSize:        redisPoolSize,
		RedisMinIdleConns:    redisMinIdleConns,
		RedisDialTimeoutSec:  redisDialTimeoutSec,
		RedisReadTimeoutSec:  redisReadTimeoutSec,
		RedisWriteTimeoutSec: redisWriteTimeoutSec,
		RedisPoolTimeoutSec:  redisPoolTimeoutSec,
		RedisTLSEnabled:      redisTLSEnabled,

		// RabbitMQ
		RabbitMQURL:               getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		RabbitMQWorkflowQueue:     getEnv("RABBITMQ_QUEUE", rabbitQueueDefault),
		RabbitMQNotificationQueue: getEnv("RABBITMQ_NOTIFICATION_QUEUE", "notifications"),

		// Application
		AppEnv:                    appEnv,
		LogLevel:                  getEnv("LOG_LEVEL", "info"),
		ServerPort:                getEnv("SERVER_PORT", "8080"),
		WorkerPoolSize:            workerPoolSize,
		DispatcherMaxPending:      dispatcherMaxPending,
		DispatcherPlanPriority:    dispatcherPlanPriority,
		WorkspaceConcurrencyLimit: workspaceConcurrencyLimit,
		GeneratorPath:             getEnv("GENERATOR_PATH", "template/cmd/generate/generate.go"),
		// SYSTEM_* wins over TEXAU_*; empty is the same as unset. No default.
		TexauOrganizationID: pkgconfig.FirstNonEmpty(os.Getenv("SYSTEM_ORGANIZATION_ID"), os.Getenv("TEXAU_ORGANIZATION_ID")),
		TexauWorkspaceID:    pkgconfig.FirstNonEmpty(os.Getenv("SYSTEM_WORKSPACE_ID"), os.Getenv("TEXAU_WORKSPACE_ID")),

		// Parallel Row Processing
		EnableParallelRowProcessing: enableParallelRowProcessing,
		RowWorkerPoolSize:           rowWorkerPoolSize,

		// AWS
		AWSRegion:          getEnv("AWS_REGION", "us-east-1"),
		AWSAccessKeyID:     getEnv("AWS_ACCESS_KEY_ID", ""),
		AWSSecretAccessKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),

		// PostHog
		PostHogAPIKey:   getEnv("POSTHOG_API_KEY", ""),
		PostHogHost:     getEnv("POSTHOG_HOST", "https://app.posthog.com"),
		PostHogDisabled: postHogDisabled,

		// gRPC
		BackendGRPCAddress: getEnv("BACKEND_GRPC_ADDRESS", "localhost:5050"),
		GRPCSharedSecret:   getEnv("GRPC_SHARED_SECRET", ""),

		// GrowthBook Feature Flags
		GrowthBookClientKey: getEnv("GROWTHBOOK_CLIENT_KEY", ""),
		GrowthBookAPIHost:   getEnv("GROWTHBOOK_API_HOST", "https://cdn.growthbook.io"),

		// Legacy mock mode fallback
		MockModeStrategy:             getEnv("MOCK_MODE_STRATEGY", "off"),
		MockModeExcludedActionIDs:    getEnv("MOCK_MODE_EXCLUDED_ACTION_IDS", ""),
		MockModeExcludedWaterfallIDs: getEnv("MOCK_MODE_EXCLUDED_WATERFALL_IDS", ""),
		MockModeExcludedPromptIDs:    getEnv("MOCK_MODE_EXCLUDED_PROMPT_IDS", ""),

		// QA HTTP Mock Provider Redirect (non-production only)
		QAMockProviderURL: strings.TrimSpace(getEnv("QA_MOCK_PROVIDER_URL", "")),
		QAMockSkipHosts:   qamock.ParseSkipHosts(getEnv("QA_MOCK_SKIP_HOSTS", "")),

		// Encryption
		EncryptionKey:         getEnv("ENCRYPTION_KEY", ""),
		EncryptionKeyPrevious: getEnv("ENCRYPTION_KEY_PREVIOUS", ""),

		// Rate Limiter
		RateLimiterEnabled:             rateLimiterEnabled,
		RateLimitWorkspaceFairSharePct: fairSharePct,
		RateLimitMaxWaitPerJobSec:      maxWaitPerJob,

		// Webhook Callbacks
		WebhookBaseURL:    getEnv("WEBHOOK_BASE_URL", ""),
		FrontendURL:       getEnv("FRONTEND_URL", ""),
		WebhookHMACSecret: getEnv("WEBHOOK_HMAC_SECRET", ""),

		// Composio
		ComposioAPIKey:                getEnv("COMPOSIO_API_KEY", ""),
		ComposioBaseURL:               getEnv("COMPOSIO_BASE_URL", ""),
		ComposioPlatformRatePerMinute: composioPlatformRate,
		ComposioMonthlyWorkspaceCap:   composioMonthlyCap,
	}, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func loadDispatcherPlanPriority() (map[string]int, error) {
	priorities := map[string]int{
		"teams_plan":   2,
		"starter_plan": 2,
		"solo_plan":    2,
		"ltd":          2,
	}

	raw := os.Getenv("WORKFLOW_DISPATCHER_PLAN_PRIORITY")
	if raw == "" {
		return priorities, nil
	}

	var overrides map[string]int
	if err := json.Unmarshal([]byte(raw), &overrides); err != nil {
		return nil, fmt.Errorf("parse WORKFLOW_DISPATCHER_PLAN_PRIORITY: %w", err)
	}

	for tier, weight := range overrides {
		if weight <= 0 {
			return nil, fmt.Errorf("WORKFLOW_DISPATCHER_PLAN_PRIORITY[%s] must be > 0", tier)
		}
		priorities[tier] = weight
	}

	return priorities, nil
}

func loadWorkspaceConcurrencyLimit() (map[string]int, error) {
	// This map replaces the limiter's built-in defaults, so every tier that
	// needs a non-default limit must be listed here.
	limits := map[string]int{
		"teams_plan":     10,
		"starter_plan":   5,
		"solo_plan":      3,
		"self_host_plan": 100,
	}

	raw := os.Getenv("WORKFLOW_WORKSPACE_CONCURRENCY_LIMIT")
	if raw == "" {
		return limits, nil
	}

	var overrides map[string]int
	if err := json.Unmarshal([]byte(raw), &overrides); err != nil {
		return nil, fmt.Errorf("parse WORKFLOW_WORKSPACE_CONCURRENCY_LIMIT: %w", err)
	}

	for tier, limit := range overrides {
		if limit <= 0 {
			return nil, fmt.Errorf("WORKFLOW_WORKSPACE_CONCURRENCY_LIMIT[%s] must be > 0", tier)
		}
		limits[tier] = limit
	}

	return limits, nil
}
