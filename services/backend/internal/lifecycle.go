package internal

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/consumer"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
	"go.uber.org/fx"
)

// Services groups all application services for lifecycle management
type Services struct {
	fx.In

	Config                  *entities.Config
	Logger                  *clients.Logger
	TracingClient           tracing.Client
	MetricsClient           *clients.MetricsClient
	RabbitMQClient          *clients.RabbitMQClient
	CSVConsumer             *consumer.CSVImportConsumer
	CSVExportConsumer       *consumer.CSVExportConsumer
	NotificationConsumer    *consumer.NotificationConsumer
	EmailConsumer           *consumer.EmailConsumer
	TableDataConsumer       *consumer.TableDataConsumer
	WebhookEventConsumer    *consumer.WebhookEventConsumer
	TableCompletionConsumer *consumer.TableCompletionConsumer
	TTLDeleteConsumer       *consumer.TTLDeleteConsumer
	TTLDeleteCron           *services.TTLDeleteCron
	SSEManager              *sse.SSEManager
	HTTPServer              *http.Server
}

// StartServices manages the startup of all application services
func StartServices(lc fx.Lifecycle, services Services) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			services.Logger.Info(ctx, "Starting application services")

			// Start CSV import consumer
			services.Logger.Info(ctx, "Starting CSV import consumer...")
			if err := services.CSVConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start CSV import consumer")
				return err
			}

			// Start CSV export consumer
			services.Logger.Info(ctx, "Starting CSV export consumer...")
			if err := services.CSVExportConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start CSV export consumer")
				return err
			}

			// Start notification consumer
			services.Logger.Info(ctx, "Starting notification consumer...")
			if err := services.NotificationConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start notification consumer")
				return err
			}

			// Start email consumer
			services.Logger.Info(ctx, "Starting email consumer...")
			if err := services.EmailConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start email consumer")
				return err
			}

			// Start table data consumer for SSE
			services.Logger.Info(ctx, "Starting table data consumer...")
			if err := services.TableDataConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start table data consumer")
				return err
			}

			// Start webhook event consumer for incoming webhook deliveries
			services.Logger.Info(ctx, "Starting webhook event consumer...")
			if err := services.WebhookEventConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start webhook event consumer")
				return err
			}

			// Start table completion consumer for failure notifications
			services.Logger.Info(ctx, "Starting table completion consumer...")
			if err := services.TableCompletionConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start table completion consumer")
				return err
			}

			// Start TTL delete consumer
			services.Logger.Info(ctx, "Starting TTL delete consumer...")
			if err := services.TTLDeleteConsumer.Start(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to start TTL delete consumer")
				return err
			}

			// Start TTL delete cron job
			services.Logger.Info(ctx, "Starting TTL delete cron service...")
			services.TTLDeleteCron.Start(ctx)

			services.Logger.Info(ctx, "All services started successfully")
			return nil
		},
		OnStop: func(ctx context.Context) error {
			services.Logger.Info(ctx, "Stopping application services")

			// Stop CSV import consumer
			services.CSVConsumer.Stop()
			services.Logger.Info(ctx, "CSV import consumer stopped")

			// Stop CSV export consumer
			if err := services.CSVExportConsumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop CSV export consumer")
			} else {
				services.Logger.Info(ctx, "CSV export consumer stopped")
			}

			// Stop notification consumer
			if err := services.NotificationConsumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop notification consumer")
			} else {
				services.Logger.Info(ctx, "Notification consumer stopped")
			}

			// Stop email consumer
			if err := services.EmailConsumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop email consumer")
			} else {
				services.Logger.Info(ctx, "Email consumer stopped")
			}

			// Stop table data consumer
			if err := services.TableDataConsumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop table data consumer")
			} else {
				services.Logger.Info(ctx, "Table data consumer stopped")
			}

			// Stop webhook event consumer
			if err := services.WebhookEventConsumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop webhook event consumer")
			} else {
				services.Logger.Info(ctx, "Webhook event consumer stopped")
			}

			// Stop table completion consumer
			if err := services.TableCompletionConsumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop table completion consumer")
			} else {
				services.Logger.Info(ctx, "Table completion consumer stopped")
			}

			// Stop TTL delete consumer
			if err := services.TTLDeleteConsumer.Stop(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to stop TTL delete consumer")
			} else {
				services.Logger.Info(ctx, "TTL delete consumer stopped")
			}

			// Stop TTL delete cron
			services.TTLDeleteCron.Stop()
			services.Logger.Info(ctx, "TTL delete cron stopped")

			// Shutdown SSE manager
			if err := services.SSEManager.Shutdown(ctx); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to shutdown SSE manager")
			} else {
				services.Logger.Info(ctx, "SSE manager stopped")
			}

			// Close RabbitMQ connection
			if err := services.RabbitMQClient.Close(); err != nil {
				services.Logger.WithError(ctx, err).Error("Failed to close RabbitMQ connection")
			} else {
				services.Logger.Info(ctx, "RabbitMQ connection closed")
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

// SetupGracefulShutdown sets up graceful shutdown on SIGINT/SIGTERM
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
