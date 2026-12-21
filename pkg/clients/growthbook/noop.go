package growthbook

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// noopClient is a no-op implementation of the GrowthBook client.
// Used when GrowthBook is disabled or configuration is invalid.
type noopClient struct {
	logger *logging.Logger
}

func (n *noopClient) GetFeature(ctx context.Context, key string) (*Feature, error) {
	n.logger.Debugf(ctx, "GrowthBook no-op: GetFeature called for key '%s'", key)
	return nil, fmt.Errorf("feature '%s' not available - GrowthBook is disabled", key)
}

func (n *noopClient) GetAllFeatures(ctx context.Context) (FeatureMap, error) {
	n.logger.Debug(ctx, "GrowthBook no-op: GetAllFeatures called")
	return make(FeatureMap), nil
}

func (n *noopClient) IsFeatureEnabled(ctx context.Context, key string, attributes map[string]interface{}) (bool, error) {
	n.logger.Debugf(ctx, "GrowthBook no-op: IsFeatureEnabled called for key '%s' - returning false", key)
	return false, nil
}

func (n *noopClient) EvaluateFeature(ctx context.Context, key string, attributes map[string]interface{}) (*FeatureResult, error) {
	n.logger.Debugf(ctx, "GrowthBook no-op: EvaluateFeature called for key '%s'", key)
	return nil, fmt.Errorf("feature '%s' not available - GrowthBook is disabled", key)
}

func (n *noopClient) LoadSDKPayload(ctx context.Context, payload []byte) error {
	n.logger.Debug(ctx, "GrowthBook no-op: LoadSDKPayload called")
	return nil
}

func (n *noopClient) HandleFeatureEventWebhook(ctx context.Context, payload []byte, environment string) error {
	n.logger.Debug(ctx, "GrowthBook no-op: HandleFeatureEventWebhook called")
	return nil
}

func (n *noopClient) Close() error {
	return nil
}
