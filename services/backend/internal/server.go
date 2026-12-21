package internal

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"go.uber.org/fx"
)

// NewHTTPServer creates and configures the HTTP server
func NewHTTPServer(
	lc fx.Lifecycle,
	config *entities.Config,
	router *gin.Engine,
	logger *clients.Logger,
) *http.Server {
	srv := &http.Server{
		Addr:           fmt.Sprintf(":%s", config.ServerPort),
		Handler:        router,
		ReadTimeout:    30 * time.Second,
		WriteTimeout:   0, // Disabled: SSE requires long-lived connections; AI providers enforce their own client timeouts (max 5m)
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 20, // 1 MB
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			logger.WithFields(ctx, map[string]interface{}{
				"port":        config.ServerPort,
				"environment": config.AppEnv,
				"gin_mode":    gin.Mode(),
			}).Info("Starting HTTP server")

			// Start server in goroutine
			go func() {
				if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					logger.WithError(ctx, err).Fatal("Failed to start HTTP server")
				}
			}()

			// Wait for server to be ready
			time.Sleep(100 * time.Millisecond)

			logger.WithFields(ctx, map[string]interface{}{
				"address": srv.Addr,
			}).Info("HTTP server started successfully")

			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info(ctx, "Shutting down HTTP server gracefully...")

			// Create shutdown context with timeout
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			// Shutdown server
			if err := srv.Shutdown(shutdownCtx); err != nil {
				logger.WithError(ctx, err).Error("Failed to shutdown HTTP server gracefully")
				return err
			}

			logger.Info(ctx, "HTTP server stopped successfully")
			return nil
		},
	})

	return srv
}
