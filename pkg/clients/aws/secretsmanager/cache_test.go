package secretsmanager

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

type fakeCache struct {
	data map[string]string
}

func (f *fakeCache) Get(_ context.Context, k string) (string, error) { return f.data[k], nil }
func (f *fakeCache) Set(_ context.Context, k, v string, _ time.Duration) error {
	f.data[k] = v
	return nil
}
func (f *fakeCache) Exists(context.Context, ...string) (int64, error) { return 0, nil }
func (f *fakeCache) Close() error                                     { return nil }
func (f *fakeCache) GetRawClient() *redis.Client                      { return nil }
func (f *fakeCache) Del(_ context.Context, keys ...string) error {
	for _, k := range keys {
		delete(f.data, k)
	}
	return nil
}
func (f *fakeCache) ScanKeys(_ context.Context, pattern string) ([]string, error) {
	prefix := strings.TrimSuffix(pattern, "*")
	var out []string
	for k := range f.data {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out, nil
}

// Whole-secret invalidation (delete, full update) must evict every per-key entry, and only that secret's.
func TestInvalidateCache_EvictsPerKeyEntries(t *testing.T) {
	cache := &fakeCache{data: map[string]string{
		buildCacheKey("ws1", ""):          "all",
		buildCacheKey("ws1", "openai"):    "sk-old",
		buildCacheKey("ws1", "anthropic"): "sk-old2",
		buildCacheKey("ws2", "openai"):    "other-tenant",
	}}
	c := &client{redis: cache, logger: logging.NewLogger(logging.Config{})}

	c.invalidateCache(context.Background(), "ws1", "")
	if len(cache.data) != 1 || cache.data[buildCacheKey("ws2", "openai")] == "" {
		t.Fatalf("expected only the other tenant's entry to remain, got %v", cache.data)
	}

	cache.data[buildCacheKey("ws2", "x")] = "y"
	c.invalidateCache(context.Background(), "ws2", "x")
	if _, ok := cache.data[buildCacheKey("ws2", "x")]; ok {
		t.Fatal("single key not evicted")
	}
	if _, ok := cache.data[buildCacheKey("ws2", "openai")]; !ok {
		t.Fatal("single-key invalidation must leave siblings")
	}
}
