package provider_cache

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	defaultTTLDays        = 14
	contactEmailTTLDays   = 7
	companyDomainTTLDays  = 30
	notFoundCacheTTL      = 48 * time.Hour
	notFoundCacheTTLDays  = 2
	NotFoundCacheSentinel = "__texau_not_found__"
)

// TTLDaysForAction returns the cache TTL in days based on the action category:
// email/contact/person/phone/social actions expire in 7 days, company/domain/firmographic
// actions expire in 30 days, and all other actions default to 14 days.
func (m *EnrichmentCacheManager) TTLDaysForAction(_, actionType string) int {
	lower := strings.ToLower(actionType)
	for _, tok := range []string{"email", "verify", "contact", "person", "people", "phone", "linkedin", "profile"} {
		if strings.Contains(lower, tok) {
			return contactEmailTTLDays
		}
	}
	for _, tok := range []string{"company", "domain", "firmographic", "technographic", "whois", "dns", "tech", "organization", "org"} {
		if strings.Contains(lower, tok) {
			return companyDomainTTLDays
		}
	}
	return defaultTTLDays
}

// EnrichmentCacheManager manages enrichment cache across Redis (L1) and PostgreSQL (L2)
type EnrichmentCacheManager struct {
	cacheRepo    EnrichmentCacheRepository
	redisClient  clients.RedisClient
	logger       *clients.Logger
	keyGenerator *utils.CacheKeyGenerator
}

// NewEnrichmentCacheManager creates a new enrichment cache manager
func NewEnrichmentCacheManager(
	cacheRepo EnrichmentCacheRepository,
	redisClient clients.RedisClient,
	logger *clients.Logger,
) *EnrichmentCacheManager {
	return &EnrichmentCacheManager{
		cacheRepo:    cacheRepo,
		redisClient:  redisClient,
		logger:       logger,
		keyGenerator: utils.NewCacheKeyGenerator(),
	}
}

// Get retrieves a cached response from L1 (Redis) or L2 (PostgreSQL)
// Returns the cache entry, the cache level hit ("redis", "postgres", or ""), and any error
func (m *EnrichmentCacheManager) Get(ctx context.Context, provider, actionType string, inputParams map[string]interface{}) (*entities.EnrichmentCache, string, error) {
	// Step 1: Generate cache key
	_, _, inputHash, _ := m.keyGenerator.GenerateCacheKey(provider, actionType, inputParams)
	redisKey := m.keyGenerator.GenerateRedisKey(provider, actionType, inputHash)

	// Step 2: Check Redis (L1)
	if cached, err := m.getFromRedis(ctx, redisKey); err == nil && cached != nil {
		if !cached.IsExpired() {
			m.logger.WithFields(ctx, map[string]interface{}{
				"provider":    provider,
				"actionType":  actionType,
				"input_hash":  inputHash,
				"cache_level": "redis",
				"hit_count":   cached.HitCount,
				"age_days":    time.Since(cached.EnrichedAt).Hours() / 24,
			}).Info("Enrichment cache HIT in Redis")

			// Increment hit count in background
			go func() {
				_ = m.cacheRepo.IncrementHitCount(context.Background(), cached.ID)
			}()

			// Update Redis TTL
			go func() {
				_ = m.setToRedis(context.Background(), redisKey, cached, 1*time.Hour)
			}()

			return cached, "redis", nil
		}
	}

	// Step 3: Check PostgreSQL (L2)
	cached, err := m.cacheRepo.Get(ctx, provider, actionType, inputHash)
	if err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"provider":   provider,
			"actionType": actionType,
			"inputHash":  inputHash,
		}).Error("Failed to get enrichment cache from PostgreSQL")
		return nil, "", err
	}

	if cached != nil && !cached.IsExpired() {
		// Check if someone is revalidating this entry
		if cached.IsStale() {
			m.logger.WithFields(ctx, map[string]interface{}{
				"provider":      provider,
				"actionType":    actionType,
				"input_hash":    inputHash,
				"cache_level":   "postgres",
				"stale_serving": true,
			}).Info("Enrichment cache STALE HIT in PostgreSQL - serving stale data while revalidating")

			// Increment hit count
			_ = m.cacheRepo.IncrementHitCount(ctx, cached.ID)

			return cached, "postgres_stale", nil
		}

		m.logger.WithFields(ctx, map[string]interface{}{
			"provider":    provider,
			"actionType":  actionType,
			"input_hash":  inputHash,
			"cache_level": "postgres",
			"hit_count":   cached.HitCount,
			"age_days":    time.Since(cached.EnrichedAt).Hours() / 24,
		}).Info("Enrichment cache HIT in PostgreSQL")

		// Increment hit count
		_ = m.cacheRepo.IncrementHitCount(ctx, cached.ID)

		// Update Redis for next time (L1 cache)
		go func() {
			_ = m.setToRedis(context.Background(), redisKey, cached, 1*time.Hour)
		}()

		return cached, "postgres", nil
	}

	// Cache miss
	m.logger.WithFields(ctx, map[string]interface{}{
		"provider":   provider,
		"actionType": actionType,
		"input_hash": inputHash,
	}).Debug("Enrichment cache MISS")

	return nil, "", nil
}

// Set stores a response in both L1 (Redis) and L2 (PostgreSQL)
func (m *EnrichmentCacheManager) Set(ctx context.Context, provider, actionType string, inputParams map[string]interface{}, resultRaw, resultNormalized string) error {
	ttlDays := m.TTLDaysForAction(provider, actionType)
	return m.setWithTTL(ctx, provider, actionType, inputParams, resultRaw, resultNormalized, ttlDays, time.Duration(ttlDays)*24*time.Hour)
}

// SetNotFound stores an opt-in 48h negative cache entry for a not_found outcome.
func (m *EnrichmentCacheManager) SetNotFound(ctx context.Context, provider, actionType string, inputParams map[string]interface{}, resultRaw string) error {
	return m.setWithTTL(ctx, provider, actionType, inputParams, resultRaw, NotFoundCacheSentinel, notFoundCacheTTLDays, notFoundCacheTTL)
}

// IsNotFoundEntry reports whether cached entry is a 48h negative cache sentinel.
func (m *EnrichmentCacheManager) IsNotFoundEntry(entry *entities.EnrichmentCache) bool {
	return entry != nil && entry.ResultNormalized != nil && *entry.ResultNormalized == NotFoundCacheSentinel
}

func (m *EnrichmentCacheManager) setWithTTL(ctx context.Context, provider, actionType string, inputParams map[string]interface{}, resultRaw, resultNormalized string, ttlDays int, ttlDuration time.Duration) error {
	// Generate cache key
	_, _, inputHash, normalizedInput := m.keyGenerator.GenerateCacheKey(provider, actionType, inputParams)
	redisKey := m.keyGenerator.GenerateRedisKey(provider, actionType, inputHash)

	now := time.Now()
	expiresAt := now.Add(ttlDuration)

	// Create cache entry
	entry := &entities.EnrichmentCache{
		ID:               "", // Will be generated by database
		Provider:         provider,
		ActionType:       actionType,
		InputHash:        inputHash,
		InputRaw:         m.marshalJSON(redactSensitiveInput(normalizedInput)),
		ResultRaw:        &resultRaw,
		ResultNormalized: &resultNormalized,
		EnrichedAt:       now,
		TtlDays:          ttlDays,
		ExpiresAt:        expiresAt,
		HitCount:         0,
		LastAccessedAt:   now,
		IsRevalidating:   nil,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	// Store in PostgreSQL (L2)
	if err := m.cacheRepo.Set(ctx, entry); err != nil {
		m.logger.WithError(ctx, err).Error("Failed to store enrichment cache in PostgreSQL")
		return err
	}

	// Store in Redis (L1) with shorter TTL
	redisTTL := 1 * time.Hour
	if ttlDuration < redisTTL {
		redisTTL = ttlDuration
	}
	if err := m.setToRedis(ctx, redisKey, entry, redisTTL); err != nil {
		m.logger.WithError(ctx, err).Warn("Failed to store enrichment cache in Redis")
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"provider":   provider,
		"actionType": actionType,
		"input_hash": inputHash,
		"ttl_days":   ttlDays,
		"expires_at": expiresAt,
	}).Info("Stored enrichment cache in PostgreSQL and Redis")

	return nil
}

// SetRevalidating sets the revalidation flag to prevent thundering herd
func (m *EnrichmentCacheManager) SetRevalidating(ctx context.Context, cacheID string, isRevalidating bool) error {
	return m.cacheRepo.SetRevalidating(ctx, cacheID, isRevalidating)
}

// getFromRedis retrieves a cache entry from Redis
func (m *EnrichmentCacheManager) getFromRedis(ctx context.Context, redisKey string) (*entities.EnrichmentCache, error) {
	var cached string
	if err := m.redisClient.Get(ctx, redisKey, &cached); err != nil {
		return nil, err
	}

	if cached == "" {
		return nil, nil
	}

	var entry entities.EnrichmentCache
	if err := json.Unmarshal([]byte(cached), &entry); err != nil {
		m.logger.WithError(ctx, err).WithField("redis_key", redisKey).Warn("Failed to unmarshal enrichment cache from Redis")
		return nil, err
	}

	return &entry, nil
}

// setToRedis stores a cache entry in Redis
func (m *EnrichmentCacheManager) setToRedis(ctx context.Context, redisKey string, entry *entities.EnrichmentCache, ttl time.Duration) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	return m.redisClient.Set(ctx, redisKey, string(data), ttl)
}

// marshalJSON safely marshals a value to JSON string
func (m *EnrichmentCacheManager) marshalJSON(value interface{}) string {
	if value == nil {
		return "{}"
	}

	data, err := json.Marshal(value)
	if err != nil {
		m.logger.WithError(context.Background(), err).Warn("Failed to marshal value to JSON")
		return "{}"
	}

	return string(data)
}

var sensitiveInputKeyTokens = []string{
	"cookie",
	"token",
	"api_key",
	"apikey",
	"password",
	"secret",
	"authorization",
	"access_token",
}

func isSensitiveInputKey(key string) bool {
	lower := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "-", "_"), " ", "_"))
	for _, token := range sensitiveInputKeyTokens {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

// redactSensitiveInput returns a deep copy of value with sensitive credential
// fields replaced by "[REDACTED]" so plaintext secrets are never persisted to
// PostgreSQL or Redis in InputRaw.
func redactSensitiveInput(value interface{}) interface{} {
	switch v := value.(type) {
	case map[string]interface{}:
		redacted := make(map[string]interface{}, len(v))
		for k, elem := range v {
			if isSensitiveInputKey(k) {
				redacted[k] = "[REDACTED]"
			} else {
				redacted[k] = redactSensitiveInput(elem)
			}
		}
		return redacted
	case []interface{}:
		redacted := make([]interface{}, len(v))
		for i, elem := range v {
			redacted[i] = redactSensitiveInput(elem)
		}
		return redacted
	default:
		return value
	}
}

// GetProviderAndActionType extracts provider and action type from an action registry
// This is a helper function for the engine
func (m *EnrichmentCacheManager) GetProviderAndActionType(actionRegistry *entities.ActionRegistry, actionPackage *entities.ActionPackage) (string, string) {
	if actionPackage == nil {
		return "", ""
	}

	// Provider is the package key
	provider := actionPackage.PackageKey

	// Action type is the action key
	actionType := actionRegistry.ActionKey

	return provider, actionType
}

// IsEnrichmentAction reports whether an action should participate in the
// enrichment cache. Only actions whose Categories identify them as enrichment
// (e.g. "enrichment", "data-enrichment") are cacheable; CRM writes, utilities,
// processors, and similar non-idempotent actions must always hit the live API.
//
// The match is case-insensitive and substring-based so seed data using either
// "enrichment" or "data-enrichment" (or camel/space variants) is accepted.
func (m *EnrichmentCacheManager) IsEnrichmentAction(actionRegistry *entities.ActionRegistry) bool {
	if actionRegistry == nil {
		return false
	}

	for _, category := range actionRegistry.Categories {
		if strings.Contains(strings.ToLower(category), "enrichment") {
			return true
		}
	}
	return false
}

// ShouldCache determines if a response should be cached based on the action
// and the result. Non-enrichment actions are never cached — the cache is
// scoped strictly to the enrichment category to avoid caching write-path
// actions like CRM inserts or idempotent-unsafe utility calls.
func (m *EnrichmentCacheManager) ShouldCache(actionRegistry *entities.ActionRegistry, result []byte, statusCode int, err error) bool {
	// Only cache enrichment-category actions.
	if !m.IsEnrichmentAction(actionRegistry) {
		return false
	}

	// Don't cache errors
	if err != nil {
		return false
	}

	// Don't cache non-success status codes
	if statusCode < 200 || statusCode >= 300 {
		return false
	}

	// Don't cache empty responses
	if len(result) == 0 {
		return false
	}

	// Don't cache 404 responses (not found)
	if statusCode == 404 {
		return false
	}

	return true
}

// InvalidateCache invalidates cache entries for a specific provider and action type
// across both Redis (L1) and PostgreSQL (L2).
func (m *EnrichmentCacheManager) InvalidateCache(ctx context.Context, provider, actionType string) error {
	entries, err := m.cacheRepo.GetByProviderActionType(ctx, provider, actionType)
	if err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"provider":   provider,
			"actionType": actionType,
		}).Error("Failed to get cache entries for invalidation")
		return err
	}

	if m.redisClient != nil {
		for _, entry := range entries {
			if entry == nil || entry.InputHash == "" {
				continue
			}
			redisKey := m.keyGenerator.GenerateRedisKey(provider, actionType, entry.InputHash)
			if delErr := m.redisClient.Del(ctx, redisKey); delErr != nil {
				m.logger.WithError(ctx, delErr).WithField("redis_key", redisKey).Warn("Failed to delete enrichment cache key from Redis")
			}
		}
	}

	deletedCount, err := m.cacheRepo.DeleteByProviderActionType(ctx, provider, actionType)
	if err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"provider":   provider,
			"actionType": actionType,
		}).Error("Failed to delete enrichment cache entries from PostgreSQL")
		return err
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"provider":      provider,
		"actionType":    actionType,
		"deleted_count": deletedCount,
	}).Info("Invalidated enrichment cache entries")

	return nil
}

// CleanupExpired cleans up expired cache entries
func (m *EnrichmentCacheManager) CleanupExpired(ctx context.Context) (int64, error) {
	return m.cacheRepo.DeleteExpired(ctx)
}
