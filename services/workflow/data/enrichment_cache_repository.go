package data

import (
	"context"
	"sync"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/provider_cache"
)

var enrichmentCacheRepositories sync.Map

func (m *PostgresManager) enrichmentCacheRepository() provider_cache.EnrichmentCacheRepository {
	if repo, ok := enrichmentCacheRepositories.Load(m); ok {
		return repo.(provider_cache.EnrichmentCacheRepository)
	}

	repo := provider_cache.NewEnrichmentCacheRepository(m.DB, m.Logger)
	actual, _ := enrichmentCacheRepositories.LoadOrStore(m, repo)
	return actual.(provider_cache.EnrichmentCacheRepository)
}

// GetEnrichmentCache retrieves an enrichment cache entry by provider, action type, and input hash
func (m *PostgresManager) GetEnrichmentCache(ctx context.Context, provider, actionType, inputHash string) (*entities.EnrichmentCache, error) {
	return m.enrichmentCacheRepository().Get(ctx, provider, actionType, inputHash)
}

// SetEnrichmentCache creates or updates an enrichment cache entry
func (m *PostgresManager) SetEnrichmentCache(ctx context.Context, entry *entities.EnrichmentCache) error {
	return m.enrichmentCacheRepository().Set(ctx, entry)
}
