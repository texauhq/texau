package internal

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/consumer"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	workflow "github.com/texauhq/texau-v3-workflows/services/workflow/processor"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

type Services struct {
	fx.In

	Config           *entities.Config
	Logger           *clients.Logger
	TracingClient    tracing.Client
	MetricsClient    *clients.MetricsClient
	Consumer         *consumer.Consumer
	HTTPService      *clients.HTTPService
	DB               *gorm.DB
	RabbitMQ         *clients.RabbitMQClient
	GRPCClient       *clients.BackendGRPCClient
	DataManager      data.Manager
	CacheManager     redis.CacheManager
	WorkflowExecutor workflow.Executor
}

func StartServices(lc fx.Lifecycle, services Services) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			services.Logger.Info(ctx, "Starting application services")

			// Log gRPC client initialization
			services.Logger.Info(ctx, "Backend gRPC client is ready")

			// Preload Redis cache with reference data asynchronously
			// This prevents blocking startup if preload takes too long
			go func() {
				bgCtx := context.Background()
				services.Logger.Info(bgCtx, "Preloading Redis cache with reference data...")
				if err := services.CacheManager.PreloadCache(); err != nil {
					services.Logger.WithError(bgCtx, err).Error("Failed to preload Redis cache")
					// Don't fail startup if cache preload fails, just log warning
					services.Logger.Warn(bgCtx, "Continuing without preloaded cache - data will be cached on first access")
				} else {
					services.Logger.Info(bgCtx, "Redis cache preloaded successfully")
				}
			}()

			// Start HTTP server
			err := services.HTTPService.Start(ctx)
			if err != nil {
				services.Logger.Error(ctx, "Failed to start HTTP server", err)
				return err
			}

			// Start RabbitMQ consumer
			err = services.Consumer.Start(ctx)
			if err != nil {
				services.Logger.Error(ctx, "Failed to start RabbitMQ consumer", err)
				return err
			}

			// Start Redis pub/sub listener for instant job cancellation signals.
			// Must use context.Background() — the FX OnStart ctx is cancelled after
			// startup completes, which would silently kill the subscriber goroutine.
			services.WorkflowExecutor.StartCancellationSubscriber(context.Background())

			services.Logger.Info(ctx, "All services started successfully")
			return nil
		},
		OnStop: func(ctx context.Context) error {
			services.Logger.Info(ctx, "Stopping application services")

			// Stop consumer first
			if err := services.Consumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop RabbitMQ consumer")
			}

			// Stop HTTP server
			if err := services.HTTPService.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop HTTP server")
			}

			// Close gRPC client connection
			if err := services.GRPCClient.Close(); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to close gRPC client connection")
			} else {
				services.Logger.Info(ctx, "gRPC client connection closed")
			}

			// Close RabbitMQ connection
			if err := services.RabbitMQ.Close(); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to close RabbitMQ connection")
			} else {
				services.Logger.Info(ctx, "RabbitMQ connection closed")
			}

			// Close database connection
			if sqlDB, err := services.DB.DB(); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to get underlying sql.DB")
			} else if err := sqlDB.Close(); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to close database connection")
			} else {
				services.Logger.Info(ctx, "Database connection closed")
			}

			// Shutdown tracing client
			if err := clients.ShutdownTracing(ctx, services.TracingClient, services.Logger); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to shutdown tracing client")
			}

			// Shutdown metrics exporter
			if err := clients.ShutdownMetrics(ctx, services.MetricsClient, services.Logger); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to shutdown metrics exporter")
			}

			services.Logger.Info(ctx, "All services stopped")
			return nil
		},
	})
}

func SetupGracefulShutdown(lc fx.Lifecycle, logger *clients.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			// Setup signal handling for graceful shutdown
			go func() {
				sigChan := make(chan os.Signal, 1)
				signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

				sig := <-sigChan
				logger.WithFields(context.Background(), map[string]interface{}{
					"signal": sig.String(),
				}).Info("Received shutdown signal")

				// The shutdown will be handled by FX lifecycle hooks
			}()

			return nil
		},
	})
}
