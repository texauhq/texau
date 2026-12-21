package entities

import "github.com/texauhq/texau-v3-workflows/pkg/clients/edition"

type Config struct {
	// Features holds the edition (hosted/oss) and the switches derived from it.
	Features edition.Features

	// Database
	DBHost               string
	DBPort               string
	DBName               string
	DBUser               string
	DBPassword           string
	DBSSLMode            string
	DatabaseURL          string // For template processor
	DBMaxOpenConns       int    // Maximum number of open connections to the database (default: 50)
	DBMaxIdleConns       int    // Maximum number of idle connections in the pool (default: 10)
	DBConnMaxLifetimeSec int    // Maximum connection lifetime in seconds (default: 300)
	DBConnMaxIdleTimeSec int    // Maximum connection idle time in seconds (default: 120)
	DBQueryTimeoutSec    int    // Query timeout in seconds - prevents infinite blocking when pool exhausted (default: 30)

	// Redis
	RedisHost            string
	RedisPort            string
	RedisPassword        string
	RedisDB              int
	RedisPoolSize        int  // Maximum number of socket connections (default: 10)
	RedisMinIdleConns    int  // Minimum number of idle connections (default: 5)
	RedisDialTimeoutSec  int  // Dial timeout in seconds (default: 5)
	RedisReadTimeoutSec  int  // Read timeout in seconds (default: 3)
	RedisWriteTimeoutSec int  // Write timeout in seconds (default: 3)
	RedisPoolTimeoutSec  int  // Pool timeout in seconds - max time to wait for connection from pool (default: 10)
	RedisTLSEnabled      bool // TLS to Redis (REDIS_TLS_ENABLED, default: false)

	// RabbitMQ
	RabbitMQURL               string
	RabbitMQWorkflowQueue     string
	RabbitMQNotificationQueue string

	// Application
	AppEnv                    string
	LogLevel                  string
	ServerPort                string
	WorkerPoolSize            int
	DispatcherMaxPending      int            // DISPATCHER_MAX_PENDING: queued jobs one pod holds before it stops reading RabbitMQ (default 5000)
	DispatcherPlanPriority    map[string]int // Optional per-plan scheduler weights for the workflow consumer dispatcher
	WorkspaceConcurrencyLimit map[string]int // Optional per-plan workspace concurrency limits for the workflow consumer limiter
	GeneratorPath             string         // Path to the workflow generator tool (e.g., tools/generate.go)
	TexauOrganizationID       string
	TexauWorkspaceID          string
	MaxRowExpansionLimit      int // Maximum rows per expansion (default: 1000)
	DefaultPaginationMaxRows  int // Default max rows to fetch for pagination (default: 1000)
	DefaultPaginationPageSize int // Default page size (limit) for pagination (default: 100)

	// LRU Cache
	LRUCacheJobCapacity int // Capacity for job-level cache (default: 1000)
	LRUCacheRowCapacity int // Capacity for row-level cache (default: 10000)

	// Parallel Row Processing
	EnableParallelRowProcessing bool // Enable parallel row processing with goroutines (default: true for prod, false for local)
	RowWorkerPoolSize           int  // Number of concurrent workers for row processing (default: 5)

	// AWS
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string

	// PostHog
	PostHogAPIKey   string // PostHog API key for analytics
	PostHogHost     string // PostHog host (default: https://app.posthog.com)
	PostHogDisabled bool   // Disable PostHog analytics (useful for dev/test)

	// gRPC
	BackendGRPCAddress string // Backend service gRPC address (e.g., localhost:5050)
	GRPCSharedSecret   string // Shared secret sent on every backend gRPC call (must match the backend's GRPC_SHARED_SECRET)

	// Mock Mode Strategy - Controls mocking behavior:
	// "full" = Mock ALL APIs (save 100%, development default)
	// "partial" = Mock all EXCEPT IDs listed below (save 90-95%, staging default)
	// "off" = Use real APIs for everything (production default)
	MockModeStrategy string // "full", "partial", or "off"

	// Mock Mode Exclusion Lists (only used when strategy="partial")
	// IDs listed here will use REAL APIs, everything else will be mocked
	MockModeExcludedActionIDs    string // Action IDs to exclude from mocking
	MockModeExcludedWaterfallIDs string // Waterfall IDs to exclude from mocking
	MockModeExcludedPromptIDs    string // Prompt IDs to exclude from mocking

	// QA HTTP Mock Provider Redirect (non-production only)
	QAMockProviderURL string   // QA_MOCK_PROVIDER_URL (default: "")
	QAMockSkipHosts   []string // QA_MOCK_SKIP_HOSTS comma-separated hostnames to keep direct

	// GrowthBook Feature Flags
	GrowthBookClientKey string // GrowthBook client key for fetching features
	GrowthBookAPIHost   string // GrowthBook API host (defaults to https://cdn.growthbook.io)

	// Encryption
	EncryptionKey         string // 32-byte key for AES-256 decryption of HTTP endpoint headers
	EncryptionKeyPrevious string // Optional previous 32-byte key(s) for decrypting rotated enc:v1:/enc: secrets

	// Rate Limiter
	RateLimiterEnabled bool // Kill-switch for provider rate limiting (default: true)
	// RateLimitWorkspaceFairSharePct caps one workspace at this percent of a shared platform key's per-minute budget (default 20, min 1 call)
	RateLimitWorkspaceFairSharePct int
	// RateLimitMaxWaitPerJobSec bounds the time one job (message) may spend waiting on the limiter (RATE_LIMIT_MAX_WAIT_PER_JOB_SEC, default 0 = unlimited; messages are acked before execution, so this only frees workers and fails the tail of slow runs when set)
	RateLimitMaxWaitPerJobSec int

	// Webhook Callbacks
	WebhookBaseURL    string // Base URL for provider webhook callbacks (e.g., https://api.texau.com)
	FrontendURL       string // Public app URL (FRONTEND_URL) for "Open in TexAu" links in Slack alerts
	WebhookHMACSecret string // Shared HMAC-SHA256 secret for signing webhook callback URLs

	// Composio
	ComposioAPIKey                string // Composio API key (COMPOSIO_API_KEY); when empty, Composio is disabled
	ComposioBaseURL               string // Optional Composio API base URL override (COMPOSIO_BASE_URL)
	ComposioPlatformRatePerMinute int    // Global per-minute budget of the shared platform Composio key (COMPOSIO_PLATFORM_RATE_LIMIT_PER_MINUTE, 0 = off)
	ComposioMonthlyWorkspaceCap   int64  // Per-workspace monthly call cap (COMPOSIO_MONTHLY_WORKSPACE_CAP, 0 = unlimited)
}
