package engines

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type pendingRedis struct {
	clients.RedisClient
	keys   map[string]time.Duration
	setTTL map[string]time.Duration
	client *redis.Client
}

func (r *pendingRedis) Set(_ context.Context, key, _ string, ttl time.Duration) error {
	r.keys[key] = ttl
	r.setTTL[key] = ttl
	return nil
}
func (r *pendingRedis) Del(_ context.Context, key string) error { delete(r.keys, key); return nil }
func (r *pendingRedis) Subscribe(ctx context.Context, ch ...string) *redis.PubSub {
	return r.client.Subscribe(ctx, ch...)
}

func newPendingRedis() *pendingRedis {
	// nothing listens on port 1, so Receive fails; constructing a PubSub does not connect
	return &pendingRedis{keys: map[string]time.Duration{}, setTTL: map[string]time.Duration{}, client: redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})}
}

// The pending marker outlives the wait timeout, and is removed when the wait ends or subscribing fails.
func TestWebhookHelper_PendingMarker(t *testing.T) {
	rds := newPendingRedis()
	h := NewWebhookHelper(rds, clients.NewLogger(&entities.Config{LogLevel: "error"}))
	cfg := &entities.WebhookConfig{TimeoutMs: 600000}
	key := webhookPendingPrefix + "c1"

	_, err := h.Subscribe(context.Background(), "c1", cfg)
	require.Error(t, err)
	assert.NotContains(t, rds.keys, key, "marker removed when the subscription fails")

	// the marker was written with a ttl longer than the wait timeout
	assert.Greater(t, rds.setTTL[key], cfg.GetTimeout())
	rds.keys[key] = rds.setTTL[key]

	resultCh := make(chan string, 1)
	resultCh <- `{"ok":true}`
	sub := &WebhookSubscription{correlationID: "c1", cfg: cfg, ps: rds.client.Subscribe(context.Background()), resultCh: resultCh, helper: h}
	_, _ = sub.Wait(context.Background())
	assert.NotContains(t, rds.keys, key, "marker removed once the wait ends")
}
