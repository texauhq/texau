package clients

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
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

	redisDB, _ := strconv.Atoi(getEnv("REDIS_DB", "0"))
	redisPoolSize, _ := strconv.Atoi(getEnv("REDIS_POOL_SIZE", "10"))
	redisMinIdleConns, _ := strconv.Atoi(getEnv("REDIS_MIN_IDLE_CONNS", "5"))
	redisDialTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_DIAL_TIMEOUT_SEC", "5"))
	redisReadTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_READ_TIMEOUT_SEC", "3"))
	redisWriteTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_WRITE_TIMEOUT_SEC", "3"))
	redisPoolTimeoutSec, _ := strconv.Atoi(getEnv("REDIS_POOL_TIMEOUT_SEC", "10"))
	redisTLSEnabled, _ := strconv.ParseBool(getEnv("REDIS_TLS_ENABLED", "false"))
	dbMaxOpenConns, _ := strconv.Atoi(getEnv("DB_MAX_OPEN_CONNS", "50"))
	dbMaxIdleConns, _ := strconv.Atoi(getEnv("DB_MAX_IDLE_CONNS", "10"))
	dbConnMaxLifetimeSec, _ := strconv.Atoi(getEnv("DB_CONN_MAX_LIFETIME_SEC", "300"))
	dbConnMaxIdleTimeSec, _ := strconv.Atoi(getEnv("DB_CONN_MAX_IDLE_TIME_SEC", "120"))
	dbQueryTimeoutSec, _ := strconv.Atoi(getEnv("DB_QUERY_TIMEOUT_SEC", "30"))
	lruCacheCapacity, _ := strconv.Atoi(getEnv("LRU_CACHE_CAPACITY", "10000"))
	webhookMaxPayloadBytes, _ := strconv.Atoi(getEnv("WEBHOOK_MAX_PAYLOAD_BYTES", "5242880"))
	webhookIdempotencyTTLSec, _ := strconv.Atoi(getEnv("WEBHOOK_IDEMPOTENCY_TTL_SEC", "86400"))
	webhookMaxInFlight, _ := strconv.Atoi(getEnv("WEBHOOK_MAX_INFLIGHT", "35000"))
	webhookEndpointRPS, _ := strconv.Atoi(getEnv("WEBHOOK_ENDPOINT_RPS", "100"))
	webhookConsumerWorkers, _ := strconv.Atoi(getEnv("WEBHOOK_CONSUMER_WORKERS", "16"))
	webhookWorkspaceMaxInflight, _ := strconv.Atoi(getEnv("WEBHOOK_WORKSPACE_MAX_INFLIGHT", "4"))
	webhookRunBatchWindowMs, _ := strconv.Atoi(getEnv("WEBHOOK_RUN_BATCH_WINDOW_MS", "1500"))
	webhookRunBatchMaxRows, _ := strconv.Atoi(getEnv("WEBHOOK_RUN_BATCH_MAX_ROWS", "500"))
	workspaceRunRPM, _ := strconv.Atoi(getEnv("WORKSPACE_RUN_RPM", "120"))
	workspaceReadRPM, _ := strconv.Atoi(getEnv("WORKSPACE_READ_RPM", "600"))
	allowSignup, err := strconv.ParseBool(getEnv("ALLOW_SIGNUP", "true"))
	if err != nil {
		return nil, fmt.Errorf("invalid ALLOW_SIGNUP: %w", err)
	}
	smtpPort, err := strconv.Atoi(getEnv("SMTP_PORT", "587"))
	if err != nil {
		return nil, fmt.Errorf("invalid SMTP_PORT: %w", err)
	}
	// Edition default only: an explicit EMAIL_PROVIDER still wins. Hosted stays customerio.
	emailProvider := strings.ToLower(strings.TrimSpace(getEnv("EMAIL_PROVIDER", "customerio")))
	if features.Edition == edition.OSS && os.Getenv("EMAIL_PROVIDER") == "" {
		emailProvider = "none"
	}
	apiGatewayEnabled, _ := strconv.ParseBool(getEnv("API_GATEWAY_ENABLED", "false"))
	s3ForcePathStyle, _ := strconv.ParseBool(getEnv("S3_FORCE_PATH_STYLE", "false"))
	enableAsynqmon, _ := strconv.ParseBool(getEnv("ENABLE_ASYNQMON", "false"))
	postHogDisabled, _ := strconv.ParseBool(getEnv("POSTHOG_DISABLED", "false"))
	updateCheckEnabled, err := strconv.ParseBool(getEnv("UPDATE_CHECK_ENABLED", "true"))
	if err != nil {
		return nil, fmt.Errorf("invalid UPDATE_CHECK_ENABLED: %w", err)
	}
	cellHistoryRetentionDays, err := strconv.Atoi(getEnv("CELL_HISTORY_RETENTION_DAYS", "90"))
	if err != nil || cellHistoryRetentionDays < 0 {
		return nil, fmt.Errorf("invalid CELL_HISTORY_RETENTION_DAYS: must be a whole number of days, 0 or more")
	}
	composioMonthlyWorkspaceCap, err := strconv.Atoi(getEnv("COMPOSIO_MONTHLY_WORKSPACE_CAP", "0"))
	if err != nil || composioMonthlyWorkspaceCap < 0 {
		return nil, fmt.Errorf("invalid COMPOSIO_MONTHLY_WORKSPACE_CAP: must be a whole number, 0 or more")
	}
	providerSyncEnabled, _ := strconv.ParseBool(getEnv("PROVIDER_SYNC_ENABLED", "false"))
	// Agent access fails closed: an unparsable value keeps the feature off.
	agentAccessEnabled, _ := strconv.ParseBool(getEnv("AGENT_ACCESS_ENABLED", "true"))
	agentTableLockMaxHolders, _ := strconv.Atoi(getEnv("AGENT_TABLE_LOCK_MAX_HOLDERS", "0"))
	agentMaxInflightWritesPerToken, _ := strconv.Atoi(getEnv("AGENT_MAX_INFLIGHT_WRITES_PER_TOKEN", "4"))
	agentMaxInflightWritesPerUser, _ := strconv.Atoi(getEnv("AGENT_MAX_INFLIGHT_WRITES_PER_USER", "8"))
	agentPersonalTokensAllowHTTP, _ := strconv.ParseBool(getEnv("AGENT_PERSONAL_TOKENS_ALLOW_HTTP", "false"))
	alertThresholdPct, _ := strconv.Atoi(getEnv("ALERT_THRESHOLD_PCT", "80"))
	alertCooldownHours, _ := strconv.Atoi(getEnv("ALERT_COOLDOWN_HOURS", "4"))
	//CORS
	corsEnabled, _ := strconv.ParseBool(getEnv("CORS_ENABLED", "false"))
	frontendURL := getEnv("FRONTEND_URL", "http://localhost:3000")
	// Hosted default is "*" (the value at 5bc96dc). OSS defaults to the frontend origin.
	// An explicit CORS_ALLOWED_ORIGINS still wins in both editions.
	corsDefault := "*"
	if features.Edition == edition.OSS {
		corsDefault = frontendURL
	}
	corsAllowedOrigins := getEnvArray("CORS_ALLOWED_ORIGINS", corsDefault)
	toolsAllowedOrigins := getEnvArray("TOOLS_ALLOWED_ORIGINS", "")
	corsAllowedMethods := getEnvArray("CORS_ALLOWED_METHODS", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
	corsAllowedHeaders := getEnvArray("CORS_ALLOWED_HEADERS", "Origin,Content-Type,Accept,Authorization,X-Request-ID,Idempotency-Key,workspaceId,X-Workspace-Id,x-workspace-id,x-organisation-id,X-Organisation-Id,X-Agent-Intent,X-MCP-Intent")
	corsExposeHeaders := getEnvArray("CORS_EXPOSE_HEADERS", "Content-Length,X-Request-ID")
	// The OAuth connect flow binds itself to the browser with a cookie set on a cross-origin
	// request, so credentials default on whenever the allowed origins are explicit.
	corsCredentialsDefault := "true"
	if len(corsAllowedOrigins) == 1 && corsAllowedOrigins[0] == "*" {
		corsCredentialsDefault = "false"
	}
	corsAllowCredentials, _ := strconv.ParseBool(getEnv("CORS_ALLOW_CREDENTIALS", corsCredentialsDefault))
	corsMaxAgeSeconds, _ := strconv.Atoi(getEnv("CORS_MAX_AGE_SECONDS", "86400"))
	adminHTTPTimeoutSeconds, _ := strconv.Atoi(getEnv("ADMIN_HTTP_TIMEOUT_SECONDS", "30"))
	adminMaxResponseBodySize, _ := strconv.Atoi(getEnv("ADMIN_MAX_RESPONSE_BODY_SIZE", "5242880")) // 5MB
	cfg := &entities.Config{
		Features: features,

		// Database
		DBHost:               getEnv("DB_HOST", "localhost"),
		DBPort:               getEnv("DB_PORT", "5432"),
		DBName:               getEnv("DB_NAME", "texaudb"),
		DBUser:               getEnv("DB_USER", "postgres"),
		DBPassword:           getEnv("DB_PASSWORD", "postgres"),
		DBSSLMode:            getEnv("DB_SSL_MODE", "disable"),
		DBMaxOpenConns:       dbMaxOpenConns,
		DBMaxIdleConns:       dbMaxIdleConns,
		DBConnMaxLifetimeSec: dbConnMaxLifetimeSec,
		DBConnMaxIdleTimeSec: dbConnMaxIdleTimeSec,
		DBQueryTimeoutSec:    dbQueryTimeoutSec,

		// Redis
		RedisHost:            getEnv("REDIS_HOST", "localhost"),
		RedisPort:            getEnv("REDIS_PORT", "6379"),
		RedisPassword:        getEnv("REDIS_PASSWORD", ""),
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
		RabbitMQQueue:             getEnv("RABBITMQ_QUEUE", "backend_events"),
		RabbitMQNotificationQueue: getEnv("RABBITMQ_NOTIFICATION_QUEUE", "notifications"),

		// AWS S3
		AWSRegion:          getEnv("AWS_REGION", ""),
		AWSAccessKeyID:     getEnv("AWS_ACCESS_KEY_ID", ""),
		AWSSecretAccessKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),
		S3Bucket:           getEnv("AWS_S3_BUCKET", ""),
		S3Endpoint:         getEnv("S3_ENDPOINT", ""),
		S3PublicEndpoint:   getEnv("S3_PUBLIC_ENDPOINT", ""),
		S3ForcePathStyle:   s3ForcePathStyle,

		// Application
		AppEnv:             getEnv("APP_ENV", "development"),
		TrustedProxies:     getEnvArray("TRUSTED_PROXIES", ""),
		LogLevel:           getEnv("LOG_LEVEL", "info"),
		ServerPort:         getEnv("SERVER_PORT", "8080"),
		GRPCPort:           getEnv("GRPC_PORT", "5050"),
		GRPCBindHost:       getEnv("GRPC_BIND_HOST", ""),
		GRPCSharedSecret:   getEnv("GRPC_SHARED_SECRET", ""),
		WorkflowServiceURL: getEnv("WORKFLOW_SERVICE_URL", "http://localhost:8081"),
		AgentGRPCAddress:   getEnv("AGENT_GRPC_ADDRESS", "localhost:5051"),

		// Encryption
		EncryptionKey:         getEnv("ENCRYPTION_KEY", ""),
		EncryptionKeyPrevious: getEnv("ENCRYPTION_KEY_PREVIOUS", ""),
		AllowSignup:           allowSignup,

		// CORS configuration
		CORSEnabled:          corsEnabled,
		CORSAllowedOrigins:   corsAllowedOrigins,
		ToolsAllowedOrigins:  toolsAllowedOrigins,
		CORSAllowedMethods:   corsAllowedMethods,
		CORSAllowedHeaders:   corsAllowedHeaders,
		CORSExposeHeaders:    corsExposeHeaders,
		CORSAllowCredentials: corsAllowCredentials,
		CORSMaxAgeSeconds:    corsMaxAgeSeconds,

		// Admin Action Generator
		AdminHTTPTimeoutSeconds:  adminHTTPTimeoutSeconds,
		AdminMaxResponseBodySize: adminMaxResponseBodySize,

		// LRU Cache
		LRUCacheCapacity: lruCacheCapacity,

		// JWT
		JWTSecret: getEnv("JWT_SECRET", ""),

		// Clerk
		ClerkSecretKey:     getEnv("CLERK_SECRET_KEY", ""),
		ClerkWebhookSecret: getEnv("CLERK_WEBHOOK_SECRET", ""),
		ClerkIssuer:        strings.TrimRight(strings.TrimSpace(getEnv("CLERK_ISSUER", "")), "/"),

		// API Gateway
		APIGatewayEnabled: apiGatewayEnabled,
		APIGatewayKey:     getEnv("API_GATEWAY_KEY", ""),

		// TexAU Organization. SYSTEM_* wins over TEXAU_*; empty is the same as unset. No default.
		TexauOrganizationID: pkgconfig.FirstNonEmpty(os.Getenv("SYSTEM_ORGANIZATION_ID"), os.Getenv("TEXAU_ORGANIZATION_ID")),
		TexauWorkspaceID:    pkgconfig.FirstNonEmpty(os.Getenv("SYSTEM_WORKSPACE_ID"), os.Getenv("TEXAU_WORKSPACE_ID")),

		// Asynqmon
		EnableAsynqmon: enableAsynqmon,

		// Bird (Email Service)
		BirdChannelID:   getEnv("BIRD_CHANNEL_ID", ""),
		BirdWorkspaceID: getEnv("BIRD_WORKSPACE_ID", ""),
		BirdAPIKey:      getEnv("BIRD_API_KEY", ""),

		// Customer.io (Email Service)
		CustomerIOAPIKey:    getEnv("CUSTOMERIO_API_KEY", ""),
		CustomerIOFromEmail: getEnv("CUSTOMERIO_FROM_EMAIL", ""),

		// Resend (Email Service)
		ResendAPIKey:    getEnv("RESEND_API_KEY", ""),
		ResendFromEmail: getEnv("RESEND_FROM_EMAIL", ""),
		ResendFromName:  getEnv("RESEND_FROM_NAME", ""),

		// Email Provider Selection
		EmailProvider: emailProvider,

		// SMTP
		SMTPHost:     getEnv("SMTP_HOST", ""),
		SMTPPort:     smtpPort,
		SMTPUsername: getEnv("SMTP_USERNAME", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", ""),
		SMTPTLSMode:  getEnv("SMTP_TLS", "starttls"),

		// CRM OAuth Configuration
		HubSpotClientID:         getEnv("HUBSPOT_CLIENT_ID", ""),
		HubSpotClientSecret:     getEnv("HUBSPOT_CLIENT_SECRET", ""),
		PipedriveClientID:       getEnv("PIPEDRIVE_CLIENT_ID", ""),
		PipedriveClientSecret:   getEnv("PIPEDRIVE_CLIENT_SECRET", ""),
		GoHighLevelClientID:     getEnv("GOHIGHLEVEL_CLIENT_ID", ""),
		GoHighLevelClientSecret: getEnv("GOHIGHLEVEL_CLIENT_SECRET", ""),

		// Composio
		ComposioAPIKey:              strings.TrimSpace(getEnv("COMPOSIO_API_KEY", "")),
		ComposioBaseURL:             strings.TrimSpace(getEnv("COMPOSIO_BASE_URL", "")),
		ComposioManagedAuthAllowed:  features.ComposioManagedAuthAllowed,
		ComposioMonthlyWorkspaceCap: composioMonthlyWorkspaceCap,

		BackendURL:   getEnv("BACKEND_URL", "http://localhost:8080"),
		FrontendURL:  frontendURL,
		AppURL:       getEnv("APP_URL", ""),
		SupportEmail: getEnv("SUPPORT_EMAIL", "support@texau.com"),

		// AI Providers
		OpenAIAPIKey:     getEnv("OPENAI_API_KEY", ""),
		OpenAIModel:      getEnv("OPENAI_MODEL", "gpt-4o"),
		OpenAIModelAdmin: getEnv("OPENAI_MODEL_ADMIN", "gpt-5.1"),
		AnthropicAPIKey:  getEnv("ANTHROPIC_API_KEY", ""),
		GeminiAPIKey:     getEnv("GEMINI_API_KEY", ""),
		PerplexityAPIKey: getEnv("PERPLEXITY_API_KEY", ""),
		OpenRouterAPIKey: getEnv("OPENROUTER_API_KEY", ""),

		// Cohere AI
		CohereAPIKey: getEnv("COHERE_API_KEY", ""),

		// Qdrant Vector Database
		QdrantURL:                  getEnv("QDRANT_URL", "http://localhost:6333"),
		QdrantAPIKey:               getEnv("QDRANT_API_KEY", ""),
		QdrantCollection:           getEnv("QDRANT_COLLECTION", "action_embeddings"),
		QdrantProcessorCollection:  getEnv("QDRANT_PROCESSOR_COLLECTION", "processor_actions"),
		QdrantDatasourceCollection: getEnv("QDRANT_DATASOURCE_COLLECTION", "datasource_actions"),
		QdrantCRMInCollection:      getEnv("QDRANT_CRM_IN_COLLECTION", "crm_incoming"),
		QdrantCRMOutCollection:     getEnv("QDRANT_CRM_OUT_COLLECTION", "crm_outgoing"),

		// PostHog
		PostHogAPIKey:   getEnv("POSTHOG_API_KEY", ""),
		PostHogHost:     getEnv("POSTHOG_HOST", "https://app.posthog.com"),
		PostHogDisabled: postHogDisabled,

		// GrowthBook
		GrowthbookClientKey:     getEnv("GROWTHBOOK_CLIENT_KEY", ""),
		GrowthbookWebhookSecret: getEnv("GROWTHBOOK_WEBHOOK_SECRET", ""),
		GrowthbookAPIHost:       getEnv("GROWTHBOOK_API_HOST", "https://cdn.growthbook.io"),
		GrowthbookEnv:           getEnv("GROWTHBOOK_ENV", "dev"),

		// Provider Dashboard
		SupabaseURL:         getEnv("SUPABASE_URL", ""),
		SupabaseServiceKey:  getEnv("SUPABASE_SERVICE_KEY", ""),
		SlackWebhookURL:     getEnv("SLACK_WEBHOOK_URL", ""),
		SlackAlertChannel:   getEnv("SLACK_ALERT_CHANNEL", "#provider-alerts"),
		AlertThresholdPct:   alertThresholdPct,
		AlertCooldownHours:  alertCooldownHours,
		ProviderSyncEnabled: providerSyncEnabled,

		CellHistoryRetentionDays: cellHistoryRetentionDays,

		// Update check
		UpdateCheckEnabled: updateCheckEnabled,
		UpdateCheckRepo:    strings.TrimSpace(os.Getenv("UPDATE_CHECK_REPO")),

		// Webhook Callbacks
		WebhookHMACSecret:        getEnv("WEBHOOK_HMAC_SECRET", ""),
		WebhookMaxPayloadBytes:   webhookMaxPayloadBytes,
		WebhookIdempotencyTTLSec: webhookIdempotencyTTLSec,
		WebhookMaxInFlight:       webhookMaxInFlight,
		WebhookEndpointRPS:       webhookEndpointRPS,

		WebhookConsumerWorkers:      webhookConsumerWorkers,
		WebhookWorkspaceMaxInflight: webhookWorkspaceMaxInflight,
		WebhookRunBatchWindowMs:     webhookRunBatchWindowMs,
		WebhookRunBatchMaxRows:      webhookRunBatchMaxRows,
		WorkspaceRunRPM:             workspaceRunRPM,
		WorkspaceReadRPM:            workspaceReadRPM,

		AgentAccessEnabled:             agentAccessEnabled,
		AgentTableLockMaxHolders:       agentTableLockMaxHolders,
		AgentMaxInflightWritesPerToken: agentMaxInflightWritesPerToken,
		AgentMaxInflightWritesPerUser:  agentMaxInflightWritesPerUser,
		AgentPersonalTokensAllowHTTP:   agentPersonalTokensAllowHTTP,

		// Emailable (disposable email detection)
		EmailableAPIKey: getEnv("EMAILABLE_API_KEY", ""),

		// QA HTTP Mock Provider Redirect (non-production only)
		QAMockProviderURL: strings.TrimSpace(getEnv("QA_MOCK_PROVIDER_URL", "")),
		QAMockSkipHosts:   qamock.ParseSkipHosts(getEnv("QA_MOCK_SKIP_HOSTS", "")),
	}
	if err := validateJWTSecret(cfg.JWTSecret); err != nil {
		return nil, err
	}
	if features.AuthProvider == edition.AuthProviderClerk && cfg.ClerkIssuer == "" {
		return nil, fmt.Errorf("CLERK_ISSUER is required: every Clerk token is rejected without it")
	}
	if features.AuthProvider == edition.AuthProviderLocal && len(cfg.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters when AUTH_PROVIDER=local")
	}

	if features.Edition == edition.OSS {
		cfg.LocalAIBaseURL = strings.TrimSpace(os.Getenv("LOCAL_AI_BASE_URL"))
		cfg.LocalAIModel = strings.TrimSpace(os.Getenv("LOCAL_AI_MODEL"))
		cfg.LocalAIKey = strings.TrimSpace(os.Getenv("LOCAL_AI_API_KEY"))
		if cfg.LocalAIBaseURL != "" || cfg.LocalAIModel != "" || cfg.LocalAIKey != "" {
			u, err := url.Parse(cfg.LocalAIBaseURL)
			if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || cfg.LocalAIModel == "" {
				return nil, fmt.Errorf("set LOCAL_AI_BASE_URL to an HTTP(S) base URL without credentials, query or fragment and specify LOCAL_AI_MODEL")
			}
		}
	}
	applyEditionOverrides(cfg)
	return cfg, nil
}

func validateJWTSecret(secret string) error {
	s := strings.ToLower(strings.TrimSpace(secret))
	if s == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}
	if strings.Contains(s, "your-secret-key") || strings.Contains(s, "change-this") {
		return fmt.Errorf("JWT_SECRET must not be the published example value")
	}
	return nil
}

// applyEditionOverrides disables settings the resolved edition does not allow.
func applyEditionOverrides(cfg *entities.Config) {
	if !cfg.Features.InternalServicesEnabled {
		// TexAu-internal services: Emailable sign-up check, Supabase provider sync, API gateway key.
		cfg.EmailableAPIKey = ""
		cfg.ProviderSyncEnabled = false
		cfg.APIGatewayEnabled = false
	}
	if !cfg.Features.CopilotEnabled {
		// Agent client skips dialling when the address is empty (clients/grpc/agent_client.go).
		cfg.AgentGRPCAddress = ""
		// Unset or empty QDRANT_URL must not keep the localhost default, or NewQdrant dials.
		if strings.TrimSpace(os.Getenv("QDRANT_URL")) == "" {
			cfg.QdrantURL = ""
		}
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvArray(key string, defaultValue string) []string {
	s := getEnv(key, defaultValue)
	if s == "" {
		return []string{}
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"'`) // strip stray quotes
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
