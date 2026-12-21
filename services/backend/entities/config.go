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
	DBMaxOpenConns       int // Maximum number of open connections to the database (default: 50)
	DBMaxIdleConns       int // Maximum number of idle connections in the pool (default: 10)
	DBConnMaxLifetimeSec int // Maximum connection lifetime in seconds (default: 300)
	DBConnMaxIdleTimeSec int // Maximum connection idle time in seconds (default: 120)
	DBQueryTimeoutSec    int // Query timeout in seconds - prevents infinite blocking when pool exhausted (default: 30)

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
	RabbitMQQueue             string // Default queue for workflow and table execution events
	RabbitMQNotificationQueue string // Queue for notification events (invites, scheduler, jobs)

	// AWS S3
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	S3Bucket           string
	S3Endpoint         string // S3_ENDPOINT. Empty uses AWS.
	S3PublicEndpoint   string // S3_PUBLIC_ENDPOINT. Host written into presigned URLs; empty falls back to S3Endpoint.
	S3ForcePathStyle   bool   // S3_FORCE_PATH_STYLE. Path-style addressing, required by MinIO.

	// Application
	AppEnv             string
	TrustedProxies     []string // CIDRs or IPs of the load balancer. Empty keeps Gin's trust-everyone default.
	LogLevel           string
	ServerPort         string // Port for HTTP server (default: 8080)
	GRPCPort           string // Port for gRPC server (default: 5050, separate from HTTP)
	GRPCBindHost       string // Bind host for gRPC. Empty means 127.0.0.1. "private" picks the first private IPv4 interface. Only loopback or private addresses are accepted.
	GRPCSharedSecret   string // Shared secret every gRPC caller must send. Required (32+ characters) when gRPC does not bind loopback.
	WorkflowServiceURL string // URL for the workflow service (e.g., http://localhost:8081)

	// Agent gRPC
	AgentGRPCAddress string // Address for agent grpc (e.g., localhost:50051)

	// LRU Cache
	LRUCacheCapacity int // Capacity for LRU cache (default: 10000)

	// JWT
	JWTSecret string

	// Clerk
	ClerkSecretKey     string
	ClerkWebhookSecret string
	AllowSignup        bool   // Local auth: whether POST /auth/signup is open (ALLOW_SIGNUP, default true)
	ClerkIssuer        string // Expected `iss` of Clerk session tokens (e.g. https://clerk.example.com)

	// API Gateway
	APIGatewayEnabled bool
	APIGatewayKey     string

	// System organization and workspace. Actions marked IsTexauProvided read
	// API keys stored for this organization. This is different from the
	// caller's organizationID. SYSTEM_ORGANIZATION_ID / SYSTEM_WORKSPACE_ID
	// win over the TEXAU_* names. No default.
	TexauOrganizationID string
	TexauWorkspaceID    string

	// Asynqmon (Asynq monitoring UI)
	EnableAsynqmon bool

	// Worker settings
	WorkerConcurrency     int            // Number of concurrent workers (default: 10)
	WorkerQueuePriorities map[string]int // Queue priorities (default: critical:6, scheduled:3, default:1)

	// Bird (Email Service)
	BirdChannelID   string
	BirdWorkspaceID string
	BirdAPIKey      string

	// SendGrid (Email Service)
	SendGridAPIKey    string
	SendGridFromEmail string
	SendGridFromName  string

	// AWS SES (Email Service)
	AWSEmailFromAddress string // From email address for AWS SES

	// Customer.io (Email Service)
	CustomerIOAPIKey    string
	CustomerIOFromEmail string

	// Resend (Email Service)
	ResendAPIKey    string
	ResendFromEmail string
	ResendFromName  string

	// Email Provider Selection
	// "customerio", "bird", "sendgrid", "aws-ses", "resend", "smtp", "none".
	// Hosted default is customerio. OSS with EMAIL_PROVIDER unset is none.
	EmailProvider string

	// SMTP (EMAIL_PROVIDER=smtp)
	SMTPHost     string // SMTP_HOST
	SMTPPort     int    // SMTP_PORT (default 587)
	SMTPUsername string // SMTP_USERNAME
	SMTPPassword string // SMTP_PASSWORD
	SMTPFrom     string // SMTP_FROM
	SMTPTLSMode  string // SMTP_TLS: starttls (default), tls, none

	// Notification Service - Package IDs
	SlackPackageID string // Slack package ID for fetching OrganizationApiKey
	TeamsPackageID string // Teams package ID for fetching OrganizationApiKey

	// CRM OAuth Configuration
	HubSpotClientID         string
	HubSpotClientSecret     string
	PipedriveClientID       string
	PipedriveClientSecret   string
	GoHighLevelClientID     string
	GoHighLevelClientSecret string

	// Composio (third-party OAuth & tool execution)
	ComposioAPIKey              string // COMPOSIO_API_KEY
	ComposioBaseURL             string // COMPOSIO_BASE_URL (default: https://backend.composio.dev/api)
	ComposioManagedAuthAllowed  bool   // COMPOSIO_MANAGED_AUTH_ALLOWED (defaults via edition.Features)
	ComposioMonthlyWorkspaceCap int    // COMPOSIO_MONTHLY_WORKSPACE_CAP (0 = unlimited)

	BackendURL   string // Base URL for OAuth callbacks (e.g., https://api.texau.com)
	FrontendURL  string // Frontend URL for redirects after OAuth (e.g., https://app.texau.com)
	AppURL       string // Public app origin from APP_URL. Empty keeps hosted link defaults.
	SupportEmail string // Support address from SUPPORT_EMAIL.

	// Self-hosted prompt and formula generation
	LocalAIBaseURL string
	LocalAIModel   string
	LocalAIKey     string `json:"-"`

	// AI Providers
	OpenAIAPIKey     string // OpenAI API key for AI actions (legacy — kept for action_generator.go)
	OpenAIModel      string // OpenAI model for action generator (default: gpt-4o)
	OpenAIModelAdmin string // OpenAI model for admin actions (default: gpt-5.1)
	AnthropicAPIKey  string // Anthropic API key for AI actions (legacy — commented out in provider factory)
	GeminiAPIKey     string // Google Gemini API key for AI actions (legacy — commented out in provider factory)
	PerplexityAPIKey string // Perplexity API key for AI actions (sonar, agent API models)
	OpenRouterAPIKey string // OpenRouter API key for AI actions and formula generation

	// Cohere AI
	CohereAPIKey string // Cohere API key for semantic type recommendations

	// Qdrant Vector Database
	QdrantURL                  string // Qdrant URL (default: http://localhost:6333)
	QdrantAPIKey               string // Qdrant API key (empty for local development)
	QdrantCollection           string // Qdrant collection name for legacy action embeddings (default: action_embeddings)
	QdrantProcessorCollection  string // Qdrant collection name for TexAu processor actions (default: processor_actions)
	QdrantDatasourceCollection string // Qdrant collection name for TexAu datasource actions (default: datasource_actions)
	QdrantCRMInCollection      string // Qdrant collection name for CRM incoming actions (default: crm_incoming)
	QdrantCRMOutCollection     string // Qdrant collection name for CRM outgoing actions (default: crm_outgoing)

	// PostHog
	PostHogAPIKey   string // PostHog API key for analytics
	PostHogHost     string // PostHog host (default: https://app.posthog.com)
	PostHogDisabled bool   // Disable PostHog analytics (useful for dev/test)

	// GrowthBook
	GrowthbookWebhookSecret string // HMAC secret for the GrowthBook webhook (X-GrowthBook-Signature)
	GrowthbookClientKey     string // GrowthBook SDK client key (public; not used to authenticate the webhook)
	GrowthbookAPIHost       string // GrowthBook CDN / API base URL (default: https://cdn.growthbook.io)
	GrowthbookEnv           string // GrowthBook environment name (e.g., "dev", "production")

	// Encryption
	EncryptionKey         string // 32-byte key for AES-256 encryption of sensitive HTTP endpoint headers
	EncryptionKeyPrevious string // Optional previous 32-byte key(s) for decrypting rotated enc:v1:/enc: secrets
	// Provider Dashboard (Supabase + Slack alerting)
	SupabaseURL         string // Supabase project URL (e.g., https://xxx.supabase.co)
	SupabaseServiceKey  string // Supabase service role key (server-side only)
	SlackWebhookURL     string // Slack incoming webhook URL for provider alerts
	SlackAlertChannel   string // Slack channel for alerts (default: #provider-alerts)
	AlertThresholdPct   int    // Default alert threshold percentage (default: 80)
	AlertCooldownHours  int    // Hours between duplicate alerts (default: 4)
	ProviderSyncEnabled bool   // Enable provider usage sync (default: false)
	// Update check (self-host only): one GET a day to the GitHub Releases API
	UpdateCheckEnabled bool   // UPDATE_CHECK_ENABLED (default: true)
	UpdateCheckRepo    string // UPDATE_CHECK_REPO, public owner/name, empty disables checks
	// Cell history: user, agent and webhook cell writes are kept this many days (0 keeps everything)
	CellHistoryRetentionDays int // CELL_HISTORY_RETENTION_DAYS (default: 90)
	// Admin Action Generator
	AdminHTTPTimeoutSeconds  int // HTTP timeout for admin execute-curl/test-action (default: 30)
	AdminMaxResponseBodySize int // Max response body size in bytes for admin endpoints (default: 5MB)

	// Webhook Callbacks
	WebhookHMACSecret string // Shared HMAC-SHA256 secret for validating provider webhook callback signatures

	// Incoming webhooks (public POST /webhooks/:endpoint_id)
	WebhookMaxPayloadBytes   int // Max request body size in bytes (default: 5MB)
	WebhookIdempotencyTTLSec int // TTL for idempotency keys in seconds (default: 24h)
	WebhookMaxInFlight       int // Max concurrent in-flight ingest requests before returning 503 (default: 35000)
	WebhookEndpointRPS       int // Per-endpoint request rate limit (default: 100)

	WebhookConsumerWorkers      int // Concurrent webhook event deliveries per consumer process (default: 16)
	WebhookWorkspaceMaxInflight int // Max concurrent webhook events per workspace per consumer process (default: 4, <=0 disables)
	WebhookRunBatchWindowMs     int // Window to batch RunTable row IDs per table (default: 1500, <=0 runs per event)
	WebhookRunBatchMaxRows      int // Row count that flushes a batch early (default: 500)

	// Per-workspace fixed-window limits, shared across instances (requests per minute).
	WorkspaceRunRPM  int // WORKSPACE_RUN_RPM (default: 120). run, run-estimate, cancel-jobs.
	WorkspaceReadRPM int // WORKSPACE_READ_RPM (default: 600). column-stats, jobs/active.

	// Agent access (personal access tokens on an allow-list of /api/v1 routes)
	AgentAccessEnabled bool // AGENT_ACCESS_ENABLED (default: true). Off: token routes 404 and every txp_ token is refused.

	// QA HTTP Mock Provider Redirect (non-production only)
	QAMockProviderURL string   // QA_MOCK_PROVIDER_URL (default: "")
	QAMockSkipHosts   []string // QA_MOCK_SKIP_HOSTS comma-separated hostnames to keep direct
	// AGENT_MAX_INFLIGHT_WRITES_PER_TOKEN (default 4) and AGENT_MAX_INFLIGHT_WRITES_PER_USER
	// (default 8): token writes one token, and one user across their tokens, may have in flight
	// in one backend process; the next gets 429 with Retry-After. 0 or less: the default.
	AgentMaxInflightWritesPerToken int
	AgentMaxInflightWritesPerUser  int
	AgentTableLockMaxHolders       int  // AGENT_TABLE_LOCK_MAX_HOLDERS (default 0: a quarter of DB_MAX_OPEN_CONNS, minimum 1). Table locks one backend process holds at once for token requests.
	AgentPersonalTokensAllowHTTP   bool // AGENT_PERSONAL_TOKENS_ALLOW_HTTP (default: false). Accept personal tokens over plain HTTP from non-loopback clients.

	// Emailable (disposable email detection)
	EmailableAPIKey string // Emailable API key for detecting disposable/temporary emails

	// CORS configuration
	CORSEnabled          bool     // Enable CORS middleware
	CORSAllowedOrigins   []string // Allowed origins (exact matches); use ["*"] to allow all
	ToolsAllowedOrigins  []string // Opt-in origins (TOOLS_ALLOWED_ORIGINS, e.g. https://tools.texau.com) for browser-direct integration push
	CORSAllowedMethods   []string // Allowed HTTP methods
	CORSAllowedHeaders   []string // Allowed request headers
	CORSExposeHeaders    []string // Headers exposed to the browser
	CORSAllowCredentials bool     // Whether to allow credentials
	CORSMaxAgeSeconds    int      // MaxAge in seconds for preflight

}

// UpdateCheckActive reports whether this install can query public releases.
func (cfg *Config) UpdateCheckActive() bool {
	return !cfg.Features.BillingEnabled && cfg.UpdateCheckEnabled && cfg.UpdateCheckRepo != ""
}
