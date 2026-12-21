package provider_cache

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// EnrichmentCacheRepository defines the interface for enrichment cache operations
type EnrichmentCacheRepository interface {
	// Get retrieves a cache entry by provider, action type, and input hash
	Get(ctx context.Context, provider, actionType, inputHash string) (*entities.EnrichmentCache, error)

	// Set creates or updates a cache entry
	Set(ctx context.Context, entry *entities.EnrichmentCache) error

	// SetRevalidating sets the revalidation flag for a cache entry
	SetRevalidating(ctx context.Context, id string, isRevalidating bool) error

	// IncrementHitCount increments the hit count and updates last accessed time
	IncrementHitCount(ctx context.Context, id string) error

	// DeleteExpired deletes all expired cache entries
	DeleteExpired(ctx context.Context) (int64, error)

	// GetByProviderActionType retrieves all cache entries for a provider and action type
	GetByProviderActionType(ctx context.Context, provider, actionType string) ([]*entities.EnrichmentCache, error)

	// DeleteByProviderActionType deletes all cache entries for a provider and action type
	DeleteByProviderActionType(ctx context.Context, provider, actionType string) (int64, error)

	// GetStaleRevalidatingEntries retrieves entries that have been revalidating for too long
	GetStaleRevalidatingEntries(ctx context.Context, timeoutDuration int) ([]*entities.EnrichmentCache, error)
}
