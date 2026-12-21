package growthbook

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	gb "github.com/growthbook/growthbook-golang"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/rediscache"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Re-export the official SDK types so callers don't need to import both packages.
type (
	// Feature is an alias for the official GrowthBook Feature type.
	Feature = gb.Feature
	// FeatureRule is an alias for the official GrowthBook FeatureRule type.
	FeatureRule = gb.FeatureRule
	// FeatureMap is an alias for the official GrowthBook FeatureMap type.
	FeatureMap = gb.FeatureMap
	// FeatureResult is the result returned by EvaluateFeature.
	FeatureResult = gb.FeatureResult
)

// FeaturesResponse represents the JSON payload from the GrowthBook API or webhook.
// It mirrors FeatureApiResponse so we can use UpdateFromApiResponseJSON directly.
type FeaturesResponse struct {
	Features          FeatureMap `json:"features"`
	DateUpdated       string     `json:"dateUpdated,omitempty"`
	EncryptedFeatures string     `json:"encryptedFeatures,omitempty"`
}

// Client represents a GrowthBook feature flag client interface.
type Client interface {
	// GetFeature retrieves a specific feature flag by key.
	GetFeature(ctx context.Context, key string) (*Feature, error)

	// GetAllFeatures retrieves all feature flags.
	GetAllFeatures(ctx context.Context) (FeatureMap, error)

	// IsFeatureEnabled checks if a feature is enabled by evaluating rules with the
	// provided attributes and casting the result to bool.
	IsFeatureEnabled(ctx context.Context, key string, attributes map[string]interface{}) (bool, error)

	// EvaluateFeature evaluates a feature with attributes and returns the full result.
	// The result's Value field contains the resolved feature value.
	EvaluateFeature(ctx context.Context, key string, attributes map[string]interface{}) (*FeatureResult, error)

	// LoadSDKPayload loads features into the in-memory SDK client from a full
	// GrowthBook SDK API response payload (the format returned by GET /api/features/<clientKey>
	// or sent by GrowthBook's SDK payload webhook). This replaces all in-memory features
	// and persists the payload to Redis so it survives restarts.
	LoadSDKPayload(ctx context.Context, payload []byte) error

	// HandleFeatureEventWebhook processes a GrowthBook feature-event webhook
	// (event types: feature.created, feature.updated, feature.deleted).
	// It only updates the Redis cache for the given environment — the in-memory
	// SDK client is refreshed separately via LoadSDKPayload.
	HandleFeatureEventWebhook(ctx context.Context, payload []byte, environment string) error

	// Close closes the client and releases resources.
	Close() error
}

// client wraps the official GrowthBook SDK client with Redis-backed caching.
type client struct {
	cfg        *config.GrowthBookConfig
	logger     *logging.Logger
	gbClient   *gb.Client
	gbMu       sync.RWMutex // guards gbClient replacement during webhook updates
	redisCache rediscache.Client
}

// NewClient creates a new GrowthBook client backed by the official SDK.
// Returns a noop client if the client key is missing or Disabled is true.
func NewClient(cfg *config.GrowthBookConfig, log *logging.Logger, redisClient ...rediscache.Client) (Client, error) {
	if log == nil {
		panic("logger is required")
	}

	if cfg.Disabled || cfg.ClientKey == "" {
		if cfg.Disabled {
			log.Info(context.Background(), "GrowthBook is disabled - using no-op client")
		} else {
			log.Warn(context.Background(), "GrowthBook client key is missing - using no-op client")
		}
		return &noopClient{logger: log}, nil
	}

	if cfg.APIHost == "" {
		cfg.APIHost = "https://cdn.growthbook.io"
	}

	// Create an SDK client without a polling/SSE data source.
	// Features are loaded exclusively via LoadSDKPayload.
	gbClient, err := gb.NewClient(context.Background(),
		gb.WithClientKey(cfg.ClientKey),
		gb.WithApiHost(cfg.APIHost),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create GrowthBook SDK client: %w", err)
	}

	c := &client{
		cfg:      cfg,
		logger:   log,
		gbClient: gbClient,
	}
	if len(redisClient) > 0 {
		c.redisCache = redisClient[0]
	}

	// 1. Try Redis cache first (survives restarts without hitting the API).
	loadedFromRedis := false
	if c.redisCache != nil {
		if raw, err := c.redisCache.Get(context.Background(), allFeaturesCacheKey()); err == nil && raw != "" {
			if setErr := c.gbClient.SetJSONFeatures(raw); setErr != nil {
				log.Warnf(context.Background(), "GrowthBook: failed to load features from Redis cache: %v", setErr)
			} else {
				loadedFromRedis = true
				log.Info(context.Background(), "GrowthBook: features loaded from Redis cache")
			}
		}
	}

	// 2. If Redis was empty (cold start or cache miss), fetch via the SDK's own
	//    CallFeatureApi which uses the configured clientKey and apiHost internally.
	if !loadedFromRedis {
		if apiResp, err := gbClient.CallFeatureApi(context.Background(), ""); err != nil {
			log.Warnf(context.Background(), "GrowthBook: failed to fetch features from API on startup: %v", err)
		} else if updateErr := gbClient.UpdateFromApiResponse(apiResp); updateErr != nil {
			log.Warnf(context.Background(), "GrowthBook: failed to apply features from API: %v", updateErr)
		} else {
			log.Info(context.Background(), "GrowthBook: features loaded from API")
			// Persist to Redis so subsequent restarts skip the API call.
			if c.redisCache != nil {
				if featJSON, err := json.Marshal(apiResp.Features); err == nil {
					if setErr := c.redisCache.Set(context.Background(), allFeaturesCacheKey(), string(featJSON), 0); setErr != nil {
						log.Warnf(context.Background(), "GrowthBook: failed to persist API features to Redis: %v", setErr)
					}
				}
			}
		}
	}

	log.Infof(context.Background(), "GrowthBook client initialized - host: %s", cfg.APIHost)
	return c, nil
}

// allFeaturesCacheKey returns the Redis key used to persist the full features payload.
func allFeaturesCacheKey() string {
	return "growthbook:all_features"
}

// GetFeature returns the Feature for the given key, or an error if not found.
func (c *client) GetFeature(ctx context.Context, key string) (*Feature, error) {
	c.gbMu.RLock()
	features := c.gbClient.Features()
	c.gbMu.RUnlock()

	f, ok := features[key]
	if !ok {
		return nil, fmt.Errorf("feature '%s' not found", key)
	}
	return f, nil
}

// GetAllFeatures returns a snapshot of all currently loaded features.
func (c *client) GetAllFeatures(ctx context.Context) (FeatureMap, error) {
	c.gbMu.RLock()
	features := c.gbClient.Features()
	c.gbMu.RUnlock()

	// Return a shallow copy to prevent external mutation.
	out := make(FeatureMap, len(features))
	for k, v := range features {
		out[k] = v
	}
	return out, nil
}

// IsFeatureEnabled evaluates the feature with the given attributes and returns
// the resolved value cast to bool.  Returns false on any error.
func (c *client) IsFeatureEnabled(ctx context.Context, key string, attributes map[string]interface{}) (bool, error) {
	result, err := c.EvaluateFeature(ctx, key, attributes)
	if err != nil {
		return false, err
	}
	if boolVal, ok := result.Value.(bool); ok {
		return boolVal, nil
	}
	return result.On, nil
}

// EvaluateFeature evaluates a feature using the official SDK, which correctly handles:
//   - force: false  (no longer confused with "not set")
//   - hashAttribute  (proper bucketing attribute)
//   - namespace, ranges, filters, parentConditions, sticky bucketing, etc.
func (c *client) EvaluateFeature(ctx context.Context, key string, attributes map[string]interface{}) (*FeatureResult, error) {
	c.gbMu.RLock()
	base := c.gbClient
	c.gbMu.RUnlock()

	child, err := base.WithAttributes(gb.Attributes(attributes))
	if err != nil {
		return nil, fmt.Errorf("failed to create child client with attributes: %w", err)
	}

	result := child.EvalFeature(ctx, key)
	return result, nil
}

// LoadSDKPayload replaces the in-memory feature cache with the payload received
// from the GrowthBook SDK API or SDK payload webhook.
//
// The payload may be a raw GrowthBook API response (with "features" top-level key)
// or just a features map.  Both formats are handled via UpdateFromApiResponseJSON.
func (c *client) LoadSDKPayload(ctx context.Context, payload []byte) error {
	// Wrap bare {"features":{...}} payloads by adding a "status" field so the
	// SDK's UpdateFromApiResponseJSON parser accepts them.
	// If status is already present we pass through as-is.
	var check map[string]json.RawMessage
	if err := json.Unmarshal(payload, &check); err != nil {
		return fmt.Errorf("growthbook: invalid webhook payload: %w", err)
	}
	if _, hasStatus := check["status"]; !hasStatus {
		// Inject status:200 so UpdateFromApiResponseJSON accepts it.
		check["status"] = json.RawMessage("200")
		wrapped, err := json.Marshal(check)
		if err != nil {
			return fmt.Errorf("growthbook: failed to wrap payload: %w", err)
		}
		payload = wrapped
	}

	c.gbMu.Lock()
	err := c.gbClient.UpdateFromApiResponseJSON(string(payload))
	c.gbMu.Unlock()
	if err != nil {
		return fmt.Errorf("growthbook: failed to update features from webhook: %w", err)
	}

	// Persist only the features map to Redis (SetJSONFeatures format) so it
	// survives restarts and is consistent with what fetchFeaturesFromAPI stores.
	if c.redisCache != nil {
		var envelope struct {
			Features json.RawMessage `json:"features"`
		}
		if err := json.Unmarshal(payload, &envelope); err == nil && len(envelope.Features) > 0 {
			if setErr := c.redisCache.Set(ctx, allFeaturesCacheKey(), string(envelope.Features), 0); setErr != nil {
				c.logger.Warnf(ctx, "GrowthBook: failed to persist features to Redis: %v", setErr)
			}
		}
	}

	c.gbMu.RLock()
	featureCount := len(c.gbClient.Features())
	c.gbMu.RUnlock()
	c.logger.Infof(ctx, "GrowthBook: updated %d features from webhook", featureCount)
	return nil
}

// Close releases resources held by the SDK client.
func (c *client) Close() error {
	c.logger.Info(context.Background(), "GrowthBook client closed")
	return c.gbClient.Close()
}
