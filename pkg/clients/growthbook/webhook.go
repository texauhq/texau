package growthbook

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// FeatureEventRule is a single rule from a GrowthBook feature-event webhook payload.
// This mirrors the shape GrowthBook sends inside data.object.environments[env].rules.
type FeatureEventRule struct {
	ID            string        `json:"id"`
	Type          string        `json:"type"` // "force", "rollout", "experiment"
	Description   string        `json:"description"`
	Enabled       bool          `json:"enabled"`
	Condition     string        `json:"condition"` // raw JSON string of the condition
	Value         interface{}   `json:"value"`     // forced value (for force rules)
	Coverage      float64       `json:"coverage"`
	HashAttribute string        `json:"hashAttribute"`
	Variations    []interface{} `json:"variations"`
	Weights       []float64     `json:"weights"`
	Key           string        `json:"key"`
}

// FeatureEventEnvironment is the per-environment block inside the feature-event webhook.
type FeatureEventEnvironment struct {
	Enabled      bool               `json:"enabled"`
	DefaultValue interface{}        `json:"defaultValue"`
	Rules        []FeatureEventRule `json:"rules"`
}

// FeatureEventObject is the feature object carried inside data.object.
type FeatureEventObject struct {
	ID           string                             `json:"id"`
	Description  string                             `json:"description"`
	Archived     bool                               `json:"archived"`
	DefaultValue interface{}                        `json:"defaultValue"`
	ValueType    string                             `json:"valueType"`
	Environments map[string]FeatureEventEnvironment `json:"environments"`
}

// FeatureEventPayload is the top-level body sent by GrowthBook for
// feature.created / feature.updated / feature.deleted webhook events.
type FeatureEventPayload struct {
	Event  string `json:"event"`
	Object string `json:"object"`
	Data   struct {
		Object FeatureEventObject `json:"object"`
	} `json:"data"`
}

// featureEventCacheKey returns the Redis key for a single feature's env settings.
func featureEventCacheKey(featureKey string) string {
	return "feature_flag:" + featureKey
}

// HandleFeatureEventWebhook processes a per-feature GrowthBook webhook event
// (feature.created, feature.updated, feature.deleted).
//
// It only updates the Redis cache — the in-memory SDK client is kept fresh
// separately via LoadSDKPayload (which receives the full SDK API payload).
// Redis acts as the persistent store so other services / restarts can read it.
func (c *client) HandleFeatureEventWebhook(ctx context.Context, payload []byte, environment string) error {
	if c.redisCache == nil {
		// Nothing to cache — no-op.
		return nil
	}

	var event FeatureEventPayload
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("growthbook: invalid feature-event webhook payload: %w", err)
	}

	featureKey := event.Data.Object.ID
	if featureKey == "" {
		return fmt.Errorf("growthbook: feature-event webhook missing feature id")
	}

	cacheKey := featureEventCacheKey(featureKey)

	switch event.Event {
	case "feature.deleted":
		if err := c.redisCache.Del(ctx, cacheKey); err != nil {
			c.logger.Warnf(ctx, "GrowthBook: failed to delete '%s' from Redis: %v", featureKey, err)
		} else {
			c.logger.Infof(ctx, "GrowthBook: deleted feature '%s' from Redis cache", featureKey)
		}

	case "feature.created", "feature.updated":
		envSettings, ok := event.Data.Object.Environments[environment]
		if !ok {
			c.logger.Warnf(ctx, "GrowthBook: env '%s' not found in feature-event for '%s'", environment, featureKey)
			return nil
		}

		raw, err := json.Marshal(envSettings)
		if err != nil {
			return fmt.Errorf("growthbook: failed to marshal env settings for feature '%s': %w", featureKey, err)
		}

		// Store with 24h TTL; the next webhook will refresh it.
		if err := c.redisCache.Set(ctx, cacheKey, string(raw), 24*time.Hour); err != nil {
			c.logger.Warnf(ctx, "GrowthBook: failed to cache feature '%s': %v", featureKey, err)
		} else {
			c.logger.Infof(ctx, "GrowthBook: cached feature '%s' for env '%s'", featureKey, environment)
		}

	default:
		c.logger.Warnf(ctx, "GrowthBook: unhandled feature-event type '%s' for key '%s'", event.Event, featureKey)
	}

	return nil
}
