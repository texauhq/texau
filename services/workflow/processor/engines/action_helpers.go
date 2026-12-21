package engines

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// FetchAndValidateActionRegistry fetches an action registry and checks if it is active.
// Returns (registry, nil) on success, or (nil, result) if the registry errored or is inactive —
// callers should return (result, nil) immediately when result is non-nil.
func FetchAndValidateActionRegistry(
	ctx context.Context,
	cacheManager redis.CacheManager,
	logger *clients.Logger,
	actionID, engineType string,
) (*entities.ActionRegistry, *utils.ExecutionResult) {
	actionRegistry, err := cacheManager.GetActionRegistry(ctx, actionID)
	if err != nil {
		logger.WithError(ctx, err).Error("Failed to get action registry")
		return nil, utils.NewFailedResult(fmt.Errorf("failed to get action registry: %w", err))
	}
	if skippedRes, shouldSkip := utils.SkipIfActionInactive(ctx, logger, actionID, actionRegistry, engineType); shouldSkip {
		return nil, skippedRes
	}
	return actionRegistry, nil
}

// FetchActionPackage fetches the action package for the given package ID.
// The error is already logged and wrapped; callers only need to handle the returned value.
func FetchActionPackage(
	ctx context.Context,
	cacheManager redis.CacheManager,
	logger *clients.Logger,
	packageID string,
) (*entities.ActionPackage, error) {
	actionPackage, err := cacheManager.GetActionPackage(ctx, packageID)
	if err != nil {
		logger.WithError(ctx, err).Error("Failed to get action package")
		return nil, fmt.Errorf("failed to get action package: %w", err)
	}
	return actionPackage, nil
}
