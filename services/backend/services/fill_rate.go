package services

import (
	"context"
	"encoding/json"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const (
	// FillRateWindow is how far back fill rates look.
	FillRateWindow = 90 * 24 * time.Hour
	// globalFillRateMinAttempts hides actions with too few attempts across all workspaces
	// to give a fair rate.
	globalFillRateMinAttempts = 20
	globalFillRateCacheKey    = "fill-rates:global:v1"
	globalFillRateCacheTTL    = 6 * time.Hour
)

// GetActionFillRates returns per-action fill rates for the workspace ("workspace" scope) or
// across all workspaces ("global" scope). The global scope returns only aggregate counts and
// is cached in Redis because it scans every workspace.
func (s *service) GetActionFillRates(ctx context.Context, workspaceID, scope string) ([]models.ActionFillRate, error) {
	since := time.Now().Add(-FillRateWindow)
	switch scope {
	case "", "workspace":
		return s.repo.GetActionFillRates(ctx, workspaceID, since, 1)
	case "global":
	default:
		return nil, errors.NewValidationError("scope must be workspace or global", nil)
	}

	if s.redisClient != nil {
		if cached, err := s.redisClient.Get(ctx, globalFillRateCacheKey); err == nil && cached != "" {
			var rates []models.ActionFillRate
			if err := json.Unmarshal([]byte(cached), &rates); err == nil {
				return rates, nil
			}
		}
	}

	rates, err := s.repo.GetActionFillRates(ctx, "", since, globalFillRateMinAttempts)
	if err != nil {
		return nil, err
	}
	if s.redisClient != nil {
		if raw, err := json.Marshal(rates); err == nil {
			if err := s.redisClient.Set(ctx, globalFillRateCacheKey, string(raw), globalFillRateCacheTTL); err != nil {
				s.logger.WithError(ctx, err).WithFields(logrus.Fields{"cache_key": globalFillRateCacheKey}).Warn("Failed to cache global fill rates")
			}
		}
	}
	return rates, nil
}
