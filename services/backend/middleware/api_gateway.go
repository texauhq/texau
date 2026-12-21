package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// APIGateway middleware
type APIGateway struct {
	config *entities.Config
	logger *clients.Logger
}

// NewAPIGateway creates a new API gateway middleware
func NewAPIGateway(config *entities.Config, logger *clients.Logger) *APIGateway {
	return &APIGateway{
		config: config,
		logger: logger,
	}
}

// Handler returns the Gin API gateway middleware handler
func (ag *APIGateway) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip if API gateway is not enabled
		if !ag.config.APIGatewayEnabled {
			c.Next()
			return
		}

		// Check for API gateway key in header
		apiKey := c.GetHeader("X-API-Gateway-Key")
		if apiKey == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
				Success: false,
				Error:   "API Gateway key required",
				Code:    "API_GATEWAY_KEY_REQUIRED",
			})
			return
		}

		// Validate API gateway key
		if subtle.ConstantTimeCompare([]byte(apiKey), []byte(ag.config.APIGatewayKey)) != 1 {
			ag.logger.WithFields(c.Request.Context(), map[string]interface{}{
				"path":      c.FullPath(),
				"client_ip": c.ClientIP(),
			}).Warn("Invalid API gateway key")
			c.AbortWithStatusJSON(http.StatusUnauthorized, responses.ErrorResponse{
				Success: false,
				Error:   "Invalid API Gateway key",
				Code:    "INVALID_API_GATEWAY_KEY",
			})
			return
		}

		c.Next()
	}
}
