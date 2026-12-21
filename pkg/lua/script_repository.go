package lua

import (
	"context"
	"crypto/sha1"
	"embed"
	"fmt"
	"strings"
	"sync"

	"github.com/redis/go-redis/v9"
)

//go:embed scripts
var scriptFS embed.FS

// Registered embedded Lua script filenames.
const (
	ScriptComposioCapCheck = "composio_cap_check.lua"
	// ScriptProviderRateLimit checks all rate limit buckets of one outbound call atomically.
	ScriptProviderRateLimit = "provider_rate_limit_multi.lua"
	// ScriptProviderTokenBucket checks sub-1-RPS token bucket + hourly + daily limits non-blockingly.
	ScriptProviderTokenBucket = "provider_token_bucket.lua"
)

// ScriptCacheEntry holds the SHA and content hash for a script
type ScriptCacheEntry struct {
	SHA         string
	ContentHash string
}

// ScriptRepository manages Redis Lua scripts
// - Loads Lua script content from embedded filesystem
// - Caches EVALSHA values keyed by the file content hash (auto-invalidates on file changes)
// - Deduplicates concurrent loads per filename to avoid thundering herd
// - On SCRIPT_NOT_FOUND from Redis, reloads script and retries transparently
type ScriptRepository struct {
	redis         *redis.Client
	cache         map[string]*ScriptCacheEntry
	inflightLoads map[string]*sync.WaitGroup
	mu            sync.RWMutex
}

// NewScriptRepository creates a new script repository
func NewScriptRepository(redisClient *redis.Client) *ScriptRepository {
	return &ScriptRepository{
		redis:         redisClient,
		cache:         make(map[string]*ScriptCacheEntry),
		inflightLoads: make(map[string]*sync.WaitGroup),
	}
}

// ReadEmbeddedScript returns the raw Lua source of an embedded script.
func ReadEmbeddedScript(filename string) (string, error) {
	if !strings.HasSuffix(filename, ".lua") {
		filename += ".lua"
	}
	b, err := scriptFS.ReadFile("scripts/" + filename)
	if err != nil {
		return "", fmt.Errorf("failed to load script %s: %w", filename, err)
	}
	return string(b), nil
}

// loadScript loads a script from the embedded filesystem.
func (sr *ScriptRepository) loadScript(filename string) (string, error) {
	return ReadEmbeddedScript(filename)
}

// computeContentHash computes SHA1 hash of script content
func (sr *ScriptRepository) computeContentHash(content string) string {
	h := sha1.New()
	h.Write([]byte(content))
	return fmt.Sprintf("%x", h.Sum(nil))
}

// loadAndCache loads a script and caches it in Redis
func (sr *ScriptRepository) loadAndCache(ctx context.Context, filename string) (string, error) {
	sr.mu.Lock()

	// Check if there's already an inflight load for this file
	if wg, exists := sr.inflightLoads[filename]; exists {
		sr.mu.Unlock()
		// Wait for the inflight load to complete
		wg.Wait()
		// After waiting, the cache should be populated
		sr.mu.RLock()
		entry := sr.cache[filename]
		sr.mu.RUnlock()
		if entry != nil {
			return entry.SHA, nil
		}
		return "", fmt.Errorf("inflight load failed for %s", filename)
	}

	// Create a new wait group for this load
	wg := &sync.WaitGroup{}
	wg.Add(1)
	sr.inflightLoads[filename] = wg
	sr.mu.Unlock()

	defer func() {
		sr.mu.Lock()
		delete(sr.inflightLoads, filename)
		sr.mu.Unlock()
		wg.Done()
	}()

	// Load script content
	script, err := sr.loadScript(filename)
	if err != nil {
		return "", err
	}

	// Compute content hash
	contentHash := sr.computeContentHash(script)

	// Load script into Redis
	sha, err := sr.redis.ScriptLoad(ctx, script).Result()
	if err != nil {
		return "", fmt.Errorf("failed to load script %s into Redis: %w", filename, err)
	}

	// Cache the result
	sr.mu.Lock()
	sr.cache[filename] = &ScriptCacheEntry{
		SHA:         sha,
		ContentHash: contentHash,
	}
	sr.mu.Unlock()

	return sha, nil
}

// GetSHA gets the SHA for a script, loading it if necessary
func (sr *ScriptRepository) GetSHA(ctx context.Context, filename string) (string, error) {
	// Load script content to check if it has changed
	script, err := sr.loadScript(filename)
	if err != nil {
		return "", err
	}

	contentHash := sr.computeContentHash(script)

	// Check cache
	sr.mu.RLock()
	cached := sr.cache[filename]
	sr.mu.RUnlock()

	if cached != nil && cached.ContentHash == contentHash {
		return cached.SHA, nil
	}

	// Cache miss or content changed, load and cache
	return sr.loadAndCache(ctx, filename)
}

// EvalWithAutoReload evaluates a Lua script with automatic reload on SCRIPT_NOT_FOUND
func (sr *ScriptRepository) EvalWithAutoReload(ctx context.Context, filename string, keys []string, args []interface{}) (interface{}, error) {
	sha, err := sr.GetSHA(ctx, filename)
	if err != nil {
		return nil, err
	}

	// Try to execute the script
	result, err := sr.redis.EvalSha(ctx, sha, keys, args...).Result()
	if err != nil {
		// Check if error is NOSCRIPT
		if strings.Contains(err.Error(), "NOSCRIPT") || strings.Contains(err.Error(), "SCRIPT_NOT_FOUND") {
			// Clear cache and reload
			sr.mu.Lock()
			delete(sr.cache, filename)
			sr.mu.Unlock()

			// Reload script
			sha, err = sr.loadAndCache(ctx, filename)
			if err != nil {
				return nil, err
			}

			// Retry execution
			result, err = sr.redis.EvalSha(ctx, sha, keys, args...).Result()
			if err != nil {
				return nil, fmt.Errorf("script execution failed after reload: %w", err)
			}
		} else {
			return nil, fmt.Errorf("script execution failed: %w", err)
		}
	}

	return result, nil
}
