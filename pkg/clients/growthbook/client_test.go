package growthbook

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// mockRedisCache is a simple in-memory mock satisfying rediscache.Client
type mockRedisCache struct {
	data map[string]string
}

func (m *mockRedisCache) Get(ctx context.Context, key string) (string, error) {
	return m.data[key], nil
}

func (m *mockRedisCache) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	m.data[key] = value
	return nil
}

func (m *mockRedisCache) Del(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(m.data, k)
	}
	return nil
}

func (m *mockRedisCache) Exists(ctx context.Context, keys ...string) (int64, error) {
	var count int64
	for _, k := range keys {
		if _, ok := m.data[k]; ok {
			count++
		}
	}
	return count, nil
}

func (m *mockRedisCache) Close() error                { return nil }
func (m *mockRedisCache) GetRawClient() *redis.Client { return nil }

func newMockRedis() *mockRedisCache {
	return &mockRedisCache{data: make(map[string]string)}
}

// seedCache seeds the client's in-memory cache via LoadSDKPayload
func seedCache(t *testing.T, c Client, features map[string]*Feature) {
	t.Helper()
	resp := FeaturesResponse{Features: features}
	payload, _ := json.Marshal(resp)
	if err := c.LoadSDKPayload(context.Background(), payload); err != nil {
		t.Fatalf("Failed to seed cache: %v", err)
	}
}

func newTestLogger() *logging.Logger {
	return logging.NewLogger(logging.Config{Level: logrus.InfoLevel})
}

// ---------------------------------------------------------------------------
// NewClient
// ---------------------------------------------------------------------------

func TestNewClient_Success(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, err := NewClient(cfg, newTestLogger())
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer c.Close()
	if c == nil {
		t.Fatal("Expected client to be non-nil")
	}
}

func TestNewClient_NoOpWhenDisabled(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key", Disabled: true}
	c, err := NewClient(cfg, newTestLogger())
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if _, ok := c.(*noopClient); !ok {
		t.Fatal("Expected noopClient when disabled")
	}
}

func TestNewClient_NoOpWhenMissingKey(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: ""}
	c, err := NewClient(cfg, newTestLogger())
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if _, ok := c.(*noopClient); !ok {
		t.Fatal("Expected noopClient when client key is missing")
	}
}

// ---------------------------------------------------------------------------
// GetFeature
// ---------------------------------------------------------------------------

func TestGetFeature_FromInMemoryCache(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	seedCache(t, c, map[string]*Feature{
		"my-feature": {DefaultValue: "blue"},
	})

	feature, err := c.GetFeature(context.Background(), "my-feature")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if feature.DefaultValue != "blue" {
		t.Errorf("Expected 'blue', got %v", feature.DefaultValue)
	}
}

func TestGetFeature_NotFound(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	_, err := c.GetFeature(context.Background(), "non-existent")
	if err == nil {
		t.Fatal("Expected error for non-existent feature")
	}
}

func TestGetFeature_LoadedFromRedisOnInit(t *testing.T) {
	r := newMockRedis()

	// Pre-populate Redis with the full features payload (new format: growthbook:all_features).
	features := map[string]*Feature{
		"redis-feature": {DefaultValue: "from-redis"},
	}
	raw, _ := json.Marshal(features)
	r.data[allFeaturesCacheKey()] = string(raw)

	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger(), r)
	defer c.Close()

	// SDK pre-loads from Redis on NewClient — feature should be available.
	got, err := c.GetFeature(context.Background(), "redis-feature")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if got.DefaultValue != "from-redis" {
		t.Errorf("Expected 'from-redis', got %v", got.DefaultValue)
	}
}

// ---------------------------------------------------------------------------
// IsFeatureEnabled
// ---------------------------------------------------------------------------

func TestIsFeatureEnabled_True(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	seedCache(t, c, map[string]*Feature{
		"enabled-feature": {DefaultValue: true},
	})

	enabled, err := c.IsFeatureEnabled(context.Background(), "enabled-feature", nil)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !enabled {
		t.Error("Expected feature to be enabled")
	}
}

func TestIsFeatureEnabled_False(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	seedCache(t, c, map[string]*Feature{
		"disabled-feature": {DefaultValue: false},
	})

	enabled, err := c.IsFeatureEnabled(context.Background(), "disabled-feature", nil)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if enabled {
		t.Error("Expected feature to be disabled")
	}
}

// ---------------------------------------------------------------------------
// EvaluateFeature — force rule
// ---------------------------------------------------------------------------

func TestEvaluateFeature_ForceFalseIsNotNil(t *testing.T) {
	// This was the original bug: force:false was treated as "not set".
	// With the official SDK it must be returned as false (not defaultValue).
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	seedCache(t, c, map[string]*Feature{
		"bool-feature": {
			DefaultValue: true,
			Rules: []FeatureRule{
				{Force: false}, // forced to false — condition-less, always matches
			},
		},
	})

	result, err := c.EvaluateFeature(context.Background(), "bool-feature", nil)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if result.Value != false {
		t.Errorf("Expected false from force rule, got %v (source: %s)", result.Value, result.Source)
	}
}

// ---------------------------------------------------------------------------
// GetAllFeatures
// ---------------------------------------------------------------------------

func TestGetAllFeatures(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	seedCache(t, c, map[string]*Feature{
		"feature1": {DefaultValue: true},
		"feature2": {DefaultValue: "test"},
	})

	features, err := c.GetAllFeatures(context.Background())
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(features) != 2 {
		t.Errorf("Expected 2 features, got %d", len(features))
	}
}

// ---------------------------------------------------------------------------
// LoadSDKPayload
// ---------------------------------------------------------------------------

func TestLoadSDKPayload_ReplacesCache(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	seedCache(t, c, map[string]*Feature{
		"old-feature": {DefaultValue: true},
	})

	newPayload, _ := json.Marshal(FeaturesResponse{
		Features: map[string]*Feature{
			"new-feature": {DefaultValue: "new"},
		},
	})
	if err := c.LoadSDKPayload(context.Background(), newPayload); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	feature, err := c.GetFeature(context.Background(), "new-feature")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if feature.DefaultValue != "new" {
		t.Errorf("Expected 'new', got %v", feature.DefaultValue)
	}

	features, _ := c.GetAllFeatures(context.Background())
	if len(features) != 1 {
		t.Errorf("Expected 1 feature after webhook update, got %d", len(features))
	}
	if _, exists := features["old-feature"]; exists {
		t.Error("Expected old-feature to be gone after webhook update")
	}
}

func TestLoadSDKPayload_InvalidPayload(t *testing.T) {
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger())
	defer c.Close()

	err := c.LoadSDKPayload(context.Background(), []byte("not-json"))
	if err == nil {
		t.Fatal("Expected error for invalid JSON payload")
	}
}

// ---------------------------------------------------------------------------
// HandleFeatureEventWebhook — only updates Redis, not the in-memory SDK client
// ---------------------------------------------------------------------------

func TestHandleFeatureEventWebhook_UpdatedWritesToRedis(t *testing.T) {
	r := newMockRedis()
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger(), r)
	defer c.Close()

	payload := []byte(`{
		"event": "feature.updated",
		"object": "feature",
		"data": {
			"object": {
				"id": "my-flag",
				"valueType": "boolean",
				"environments": {
					"production": {
						"enabled": true,
						"defaultValue": true,
						"rules": [
							{
								"id": "rule1",
								"type": "force",
								"enabled": true,
								"condition": "{\"workspaceId\": {\"$eq\": \"ws-123\"}}",
								"value": false
							}
						]
					}
				}
			}
		}
	}`)

	if err := c.HandleFeatureEventWebhook(context.Background(), payload, "production"); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Redis must contain the env settings for the feature.
	cached, ok := r.data[featureEventCacheKey("my-flag")]
	if !ok || cached == "" {
		t.Fatal("Expected feature env settings to be written to Redis")
	}
	// In-memory SDK client is NOT updated by HandleFeatureEventWebhook.
	if _, err := c.GetFeature(context.Background(), "my-flag"); err == nil {
		t.Error("HandleFeatureEventWebhook must not update the in-memory SDK client")
	}
}

func TestHandleFeatureEventWebhook_DeletedRemovesFromRedis(t *testing.T) {
	r := newMockRedis()
	// Pre-populate Redis as if the feature was previously cached.
	r.data[featureEventCacheKey("to-delete")] = `{"enabled":true,"defaultValue":true,"rules":[]}`

	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger(), r)
	defer c.Close()

	payload := []byte(`{
		"event": "feature.deleted",
		"object": "feature",
		"data": {
			"object": {"id": "to-delete"}
		}
	}`)

	if err := c.HandleFeatureEventWebhook(context.Background(), payload, "production"); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if _, ok := r.data[featureEventCacheKey("to-delete")]; ok {
		t.Error("Expected to-delete to be removed from Redis after delete event")
	}
}

func TestHandleFeatureEventWebhook_EnvNotFound(t *testing.T) {
	r := newMockRedis()
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger(), r)
	defer c.Close()

	payload := []byte(`{
		"event": "feature.updated",
		"object": "feature",
		"data": {
			"object": {
				"id": "my-flag",
				"environments": {
					"staging": {"enabled": true, "defaultValue": true, "rules": []}
				}
			}
		}
	}`)

	// Requesting "production" env which isn't in the payload — should return nil (no-op).
	if err := c.HandleFeatureEventWebhook(context.Background(), payload, "production"); err != nil {
		t.Fatalf("Expected nil error for missing env, got %v", err)
	}
	// Nothing written to Redis.
	if _, ok := r.data[featureEventCacheKey("my-flag")]; ok {
		t.Error("Expected nothing written to Redis when env is missing")
	}
}

func TestHandleFeatureEventWebhook_NoRedis_IsNoop(t *testing.T) {
	// Without a Redis client, HandleFeatureEventWebhook is a no-op — no error.
	cfg := &config.GrowthBookConfig{ClientKey: "test-key"}
	c, _ := NewClient(cfg, newTestLogger()) // no redis
	defer c.Close()

	payload := []byte(`{
		"event": "feature.updated",
		"object": "feature",
		"data": {
			"object": {
				"id": "my-flag",
				"environments": {
					"production": {"enabled": true, "defaultValue": true, "rules": []}
				}
			}
		}
	}`)

	if err := c.HandleFeatureEventWebhook(context.Background(), payload, "production"); err != nil {
		t.Fatalf("Expected no error without Redis, got %v", err)
	}
}
