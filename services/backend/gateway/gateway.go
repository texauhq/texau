package gateway

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// Gateway provides the main gateway functionality
type Gateway struct {
	QuotaService interfaces.QuotaService
}

// NewGateway creates a new gateway instance with all dependencies.
// Billing off skips the quota service entirely: self-host has no credit reservation.
func NewGateway(cfg *entities.Config, redisClient clients.RedisClient, repo data.RepositoryManager, rabbitMQ *clients.RabbitMQClient, logger *clients.Logger) *Gateway {
	logger.Info(context.TODO(), "Billing disabled; quota gateway not started")
	return &Gateway{QuotaService: nil}
}
