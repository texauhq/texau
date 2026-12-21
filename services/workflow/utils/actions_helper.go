package utils

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// SkipIfActionInactive returns a skipped result when the action is inactive.
// actionKind is used only for log context (for example: "processor", "datasource").
func SkipIfActionInactive(
	ctx context.Context,
	logger *clients.Logger,
	actionID string,
	actionRegistry *entities.ActionRegistry,
	actionKind string,
) (*ExecutionResult, bool) {
	if actionRegistry == nil || actionRegistry.IsActive {
		return nil, false
	}

	reason := fmt.Sprintf("action %s is currently under maintenance", actionRegistry.ActionName)
	logger.WithFields(ctx, map[string]any{
		"action_id":   actionID,
		"action_name": actionRegistry.ActionName,
	}).Warn(fmt.Sprintf("Skipping %s action because it is inactive", actionKind))

	return NewSkippedResult(reason), true
}

// ParseActionAndAuthConfig parses action config JSON and auth config JSON into maps.
func ParseActionAndAuthConfig(
	ctx context.Context,
	logger *clients.Logger,
	actionConfigJSON *string,
	authConfigJSON string,
) (map[string]interface{}, map[string]interface{}, error) {
	var actionConfig map[string]interface{}
	if actionConfigJSON != nil && *actionConfigJSON != "" {
		if err := json.Unmarshal([]byte(*actionConfigJSON), &actionConfig); err != nil {
			logger.WithError(ctx, err).Error("Failed to parse action config")
			return nil, nil, fmt.Errorf("failed to parse action config: %w", err)
		}
	}

	var authConfig map[string]interface{}
	if authConfigJSON != "" {
		if err := json.Unmarshal([]byte(authConfigJSON), &authConfig); err != nil {
			logger.WithError(ctx, err).Error("Failed to parse auth config")
			return nil, nil, fmt.Errorf("failed to parse auth config: %w", err)
		}
	}

	return actionConfig, authConfig, nil
}
