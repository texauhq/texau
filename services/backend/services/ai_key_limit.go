package services

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Limit use of the operator's shared key. Workspace-owned keys bypass this check.
func chargeSystemAIKey(ctx context.Context, _ *entities.Config, redis clients.RedisClient, workspaceID string) error {
	if redis == nil {
		return nil
	}
	limit := config.GetEnvInt("AI_SYSTEM_KEY_DAILY_LIMIT", 200)
	if limit < 1 {
		limit = 200
	}
	calls, err := redis.IncrExpire(ctx, "backend:ai_system_calls:"+workspaceID+":"+time.Now().UTC().Format("20060102"), 48*time.Hour)
	if err != nil {
		return backendErrors.NewDomainError(backendErrors.CodeUnavailable, "Unable to verify AI usage", http.StatusServiceUnavailable, nil)
	}
	if calls > int64(limit) {
		return backendErrors.NewDomainError(backendErrors.CodeRateLimited, fmt.Sprintf("Daily shared AI key limit reached (%d). Configure a workspace key or retry tomorrow.", limit), http.StatusTooManyRequests, nil)
	}
	return nil
}
