package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/openai"
	"github.com/texauhq/texau-v3-workflows/services/backend/buildinfo"
	"github.com/texauhq/texau-v3-workflows/services/backend/cache"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	grpcserver "github.com/texauhq/texau-v3-workflows/services/backend/clients/grpc"
	"github.com/texauhq/texau-v3-workflows/services/backend/consumer"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/lua"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications/types"
	"github.com/texauhq/texau-v3-workflows/services/backend/producer"
	"github.com/texauhq/texau-v3-workflows/services/backend/router"
	"github.com/texauhq/texau-v3-workflows/services/backend/scheduler"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/storage"
	"github.com/texauhq/texau-v3-workflows/services/backend/validation"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

func main() {
	app := fx.New(
		// Stop hooks drain in-flight webhook deliveries and flush run batches; fx default is 15s.
		fx.StopTimeout(60*time.Second),
		// Configuration and logging
		fx.Provide(clients.LoadConfig),
		fx.Provide(clients.NewLogger),
		fx.Invoke(func(logger *clients.Logger, cfg *entities.Config) {
			logger.WithFields(context.Background(), logrus.Fields{
				"edition": cfg.Features.Edition,
				"version": buildinfo.Version,
				"commit":  buildinfo.Commit,
			}).Info("starting service")
		}),
		fx.Invoke(clients.ValidateSecurityConfig),
		fx.Invoke(func(cfg *entities.Config, gw *gateway.Gateway) error {
			return clients.CheckBillingQuotaConfig(cfg, gw != nil, gw != nil && gw.QuotaService != nil)
		}),

		// Observability - Tracing & Metrics
		fx.Provide(clients.NewTracingClient),
		fx.Provide(clients.NewMetricsClient), // Includes OTLP export, runtime metrics, and HTTP metrics

		// External clients
		fx.Provide(clients.NewPostgres),
		fx.Provide(clients.NewRedis),
		fx.Provide(clients.NewRabbitMQ),
		fx.Provide(clients.NewS3),
		fx.Provide(clients.NewClerkClient),
		fx.Provide(clients.NewSecretsManager),
		// OSS only: copy env AI keys into the DB credential store. Hosted never writes.
		fx.Invoke(func(cfg *entities.Config, sm secretsmanager.Client, logger *clients.Logger) error {
			if cfg.Features.CredentialStore != edition.CredentialStoreDB {
				return nil
			}
			n, err := clients.SyncInstanceAIKeys(context.Background(), sm, cfg.TexauOrganizationID, cfg.TexauWorkspaceID, map[string]string{
				"openai":     cfg.OpenAIAPIKey,
				"anthropic":  cfg.AnthropicAPIKey,
				"gemini":     cfg.GeminiAPIKey,
				"perplexity": cfg.PerplexityAPIKey,
				"openrouter": cfg.OpenRouterAPIKey,
			})
			if err != nil {
				logger.WithError(context.Background(), err).Error("failed to sync instance AI keys into credential store")
				return err
			}
			logger.WithFields(context.Background(), map[string]interface{}{
				"count": n,
			}).Info("synced instance AI keys into credential store")
			return nil
		}),
		// Idempotently encrypt any legacy plaintext http_endpoint.headers / auth / webhook secrets at boot.
		fx.Invoke(func(cfg *entities.Config, db *gorm.DB, logger *clients.Logger) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			clients.BackfillPlaintextSecretsOnStartup(ctx, db, cfg, logger)
		}),
		fx.Provide(clients.NewPostHogClient),
		fx.Provide(clients.NewPkgOpenAIClient),
		fx.Provide(clients.NewQdrant),
		fx.Provide(clients.NewGrowthBookClient),

		// Data layer (Repository Pattern)
		fx.Provide(data.NewPostgresRepositoryManager),

		// Storage layer (S3)
		fx.Provide(storage.NewS3StorageManager),

		// Cache layer (Redis + LRU)
		fx.Provide(cache.NewCacheManager),

		// Producer layer (RabbitMQ)
		fx.Provide(producer.NewEventProducer),

		// Consumer layer (RabbitMQ)
		fx.Provide(consumer.NewCSVImportConsumer),
		fx.Provide(consumer.NewCSVExportConsumer),
		fx.Provide(consumer.NewNotificationConsumer),
		fx.Provide(consumer.NewEmailConsumer),
		fx.Provide(consumer.NewTableDataConsumer),
		fx.Provide(consumer.NewTTLDeleteConsumer),
		fx.Provide(consumer.NewWebhookEventConsumer),
		fx.Provide(consumer.NewTableCompletionConsumer),

		// SSE layer (Server-Sent Events for real-time table updates)
		fx.Provide(sse.NewSSEManager),
		fx.Provide(sse.NewHandler),

		// Notification system (AuditLog-backed in-app feed + per-user SSE)
		fx.Provide(notifications.NewRegistry),
		fx.Provide(notifications.NewRepoLookup),
		fx.Provide(func(
			registry *notifications.Registry,
			sseManager *notifsse.Manager,
			lookup notifications.RecipientLookup,
			logger *clients.Logger,
			repo data.RepositoryManager,
		) *notifications.Dispatcher {
			unreadCountFn := func(ctx context.Context, userID string) (int, error) {
				return repo.GetUnreadNotificationCount(ctx, userID, registry.EventTypes())
			}
			return notifications.NewDispatcher(registry, sseManager, lookup, unreadCountFn, logger)
		}),
		fx.Provide(notifsse.NewManager),
		fx.Provide(notifsse.NewHandler),

		// gRPC agent client (used by CopilotService)
		fx.Provide(grpcserver.NewAgentGRPCClient),

		// Gateway layer (Quota & Rate Limiting)
		fx.Provide(gateway.NewGateway),

		// Scheduler layer (Asynq for scheduled jobs)
		fx.Provide(scheduler.NewSchedulerService),
		fx.Provide(func(s *scheduler.SchedulerService) services.SchedulerClient {
			return s
		}),
		fx.Provide(scheduler.NewClient),
		fx.Provide(scheduler.NewWorker),

		// TTL delete cron (daily cleanup of soft-deleted records)
		fx.Provide(services.NewTTLDeleteCron),

		// Services layer (single service for all business logic)
		fx.Provide(func(c *grpcserver.AgentGRPCClient) services.AgentQueryClient { return c }),
		fx.Provide(services.NewCopilotService),
		fx.Provide(services.NewService),
		fx.Provide(data.NewAgentAccessRepository),
		fx.Provide(services.NewAgentAccessService),
		fx.Provide(func(db *gorm.DB, repo data.RepositoryManager, openaiClient *openai.Client, cacheManager cache.CacheManager, logger *clients.Logger, sm secretsmanager.Client, config *entities.Config, redisClient clients.RedisClient) services.FormulaService {
			fs := services.NewFormulaService(db, repo, openaiClient, cacheManager, logger, config.OpenAIModel, sm, config)
			if r, ok := fs.(interface{ SetRedis(clients.RedisClient) }); ok {
				r.SetRedis(redisClient)
			}
			return fs
		}),

		// Validation layer (single validator for all)
		fx.Provide(validation.NewValidator),

		// Handlers layer (single handler for all HTTP endpoints)
		fx.Provide(handlers.NewHandler),
		fx.Provide(handlers.NewAgentTokenHandler),

		// Middleware layer
		fx.Provide(middleware.NewRecovery),
		fx.Provide(middleware.NewRequestID),
		fx.Provide(middleware.NewTracing),
		fx.Provide(middleware.NewLogging),
		fx.Provide(middleware.NewCORS),
		fx.Provide(middleware.NewCacheControl),
		fx.Provide(middleware.NewAuthWithAgentAccess),
		fx.Provide(middleware.NewAPIGateway),
		fx.Provide(middleware.NewWorkspaceMember),
		fx.Provide(middleware.NewWorkspaceReadOnly),
		fx.Provide(middleware.NewWorkspaceEntitlement),
		fx.Provide(middleware.NewBackpressure),

		// Router. The quota enforcer is built here because gateway.NewGateway keeps it private.
		fx.Provide(func(redisClient clients.RedisClient) middleware.QuotaChecker {
			return lua.NewRedisLuaLimitsEnforcer(redisClient.GetRawClient())
		}),
		fx.Provide(router.SetupRouter),

		// HTTP Server
		fx.Provide(internal.NewHTTPServer),

		// gRPC Server
		grpcserver.Module,

		// Application lifecycle
		fx.Invoke(internal.StartServices),
		fx.Invoke(internal.SetupGracefulShutdown),

		fx.Invoke(func(srv *http.Server) {}), // Trigger server startup

		// Start Asynq worker and periodic scheduler for scheduled jobs
		fx.Invoke(func(w *scheduler.Worker) {
			go func() {
				if err := w.Start(context.Background()); err != nil {
					log.Printf("Worker failed: %v", err)
				}
			}()
		}),
		fx.Invoke(func(s *scheduler.SchedulerService) {
			go func() {
				if err := s.GetPeriodicScheduler().Start(context.Background()); err != nil {
					log.Printf("Scheduler failed: %v", err)
				}
			}()
		}),

		// Start SSE cleanup to prevent memory leaks
		fx.Invoke(func(m *sse.SSEManager) {
			go m.StartCleanup(context.Background())
		}),

		// Notification system lifecycle
		// 1. Register all notification type descriptors with the registry
		fx.Invoke(func(r *notifications.Registry) {
			types.RegisterAll(r)
		}),
		// 2. Inject registry event-type list into the service so repo queries work
		fx.Invoke(func(r *notifications.Registry, svc services.Service) {
			services.SetNotificationRegistry(r, svc)
		}),
		// 2b. Wire the agent gRPC client used to persist onboarding answers as Mem0
		// facts. Setter pattern (not constructor param) so NewService stays small.
		fx.Invoke(func(c *grpcserver.AgentGRPCClient) {
			services.SetOnboardingMemoryClient(c)
		}),
		// 3. Wire the dispatcher into the audit-log write path (callback, no circular import)
		fx.Invoke(func(d *notifications.Dispatcher) {
			data.SetAuditLogCreatedHook(func(ctx context.Context, log *models.AuditLog) {
				d.Dispatch(ctx, log)
			})
		}),
		// 4. Start notification SSE cleanup goroutine
		fx.Invoke(func(m *notifsse.Manager) {
			go m.StartCleanup(context.Background())
		}),
	)

	app.Run()
}
