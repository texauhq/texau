package main

import (
	"context"
	"net/http"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/services/workflow/buildinfo"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/consumer"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/handlers"
	"github.com/texauhq/texau-v3-workflows/services/workflow/internal"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
	workflow "github.com/texauhq/texau-v3-workflows/services/workflow/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/prerequisites"
	"github.com/texauhq/texau-v3-workflows/services/workflow/provider_cache"
	"github.com/texauhq/texau-v3-workflows/services/workflow/publisher"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	workflowredis "github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"go.uber.org/fx"
)

func main() {
	app := fx.New(
		// Configuration and logging
		fx.Provide(clients.LoadConfig),
		fx.Invoke(clients.ValidateSecurityConfig),
		fx.Invoke(func(cfg *entities.Config) { engines.SetCreditStreamEnabled(cfg.Features.BillingEnabled) }),
		fx.Provide(clients.NewLogger),
		fx.Invoke(func(logger *clients.Logger, cfg *entities.Config) {
			logger.WithFields(context.Background(), logrus.Fields{
				"edition": cfg.Features.Edition,
				"version": buildinfo.Version,
				"commit":  buildinfo.Commit,
			}).Info("starting service")
		}),

		// Observability
		fx.Provide(clients.NewTracingClient),
		fx.Provide(clients.NewMetricsClient),

		// External clients
		fx.Provide(clients.NewPostgres),
		fx.Invoke(clients.RequireSchema),
		fx.Provide(clients.NewRabbitMQ),
		fx.Provide(clients.NewRedis),
		fx.Provide(clients.NewSecretsManager),
		fx.Provide(clients.NewPostHogClient),
		fx.Provide(clients.NewGrowthBookClient),
		fx.Provide(clients.NewBackendGRPCClient),
		fx.Provide(clients.NewComposioClient),

		// Data layer
		fx.Provide(data.NewPostgresManager),

		// Cache layer
		fx.Provide(workflowredis.NewCacheManager),

		// LRU Cache for job-level and row-level caching
		fx.Provide(lru.NewCacheManager),

		// Condition evaluator for RunConditions
		fx.Provide(prerequisites.NewEvaluator),

		// Provider rate limiter and non-blocking drip scheduler
		fx.Provide(ratelimit.NewProviderRateLimiter),
		fx.Provide(ratelimit.NewRedisDripScheduler),

		// Enrichment cache repository and manager
		fx.Provide(provider_cache.NewEnrichmentCacheRepository),
		fx.Provide(provider_cache.NewEnrichmentCacheManager),

		// Composio executor (nil when COMPOSIO_API_KEY is unset; AG4)
		fx.Provide(newComposioExecutor),

		// Engine factory
		fx.Provide(workflow.NewEngineFactory),

		// Workflow Executor
		fx.Provide(workflow.NewWorkflowExecutor),

		// Consumer
		fx.Provide(consumer.NewConsumer),

		// Publisher
		fx.Provide(publisher.NewPublisher),

		// Handlers
		fx.Provide(handlers.NewChoicesHandler),
		fx.Provide(fx.Annotate(
			newChoicesRoute,
			fx.ResultTags(`name:"choicesRoute"`),
		)),

		// HTTP Service
		fx.Provide(fx.Annotate(
			clients.NewHTTPService,
			fx.ParamTags(
				``,
				``,
				``,
				`name:"choicesRoute"`,
			),
		)),

		// Application lifecycle
		fx.Invoke(internal.StartServices),
		fx.Invoke(internal.SetupGracefulShutdown),
	)

	app.Run()
}

// newChoicesRoute creates the choices route handler function
func newChoicesRoute(handler *handlers.ChoicesHandler) http.HandlerFunc {
	return handler.Handle
}

// newComposioExecutor constructs a ComposioExecutor when COMPOSIO_API_KEY is configured,
// returning nil cleanly when Composio is disabled (AG4).
func newComposioExecutor(client composio.Client, redisClient clients.RedisClient, cfg *entities.Config) *processor.ComposioExecutor {
	if client == nil {
		return nil
	}
	var rawRedis *redis.Client
	if redisClient != nil {
		rawRedis = redisClient.RawClient()
	}
	monthlyCap := int64(0)
	if cfg != nil && cfg.ComposioMonthlyWorkspaceCap > 0 {
		monthlyCap = cfg.ComposioMonthlyWorkspaceCap
	} else {
		monthlyCap = processor.ParseComposioMonthlyCapFromEnv()
	}
	return processor.NewComposioExecutorWithRedis(client, rawRedis, processor.ComposioExecutorConfig{
		MonthlyWorkspaceCap: monthlyCap,
	})
}
