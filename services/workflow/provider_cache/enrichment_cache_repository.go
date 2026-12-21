package provider_cache

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// enrichmentCacheRepository implements EnrichmentCacheRepository
type enrichmentCacheRepository struct {
	db     *gorm.DB
	logger *clients.Logger
}

// NewEnrichmentCacheRepository creates a new enrichment cache repository
func NewEnrichmentCacheRepository(db *gorm.DB, logger *clients.Logger) EnrichmentCacheRepository {
	return &enrichmentCacheRepository{
		db:     db,
		logger: logger,
	}
}

// Get retrieves a cache entry by provider, action type, and input hash
func (r *enrichmentCacheRepository) Get(ctx context.Context, provider, actionType, inputHash string) (*entities.EnrichmentCache, error) {
	var cache entities.EnrichmentCache

	err := r.db.WithContext(ctx).
		Where("provider = ? AND \"actionType\" = ? AND \"inputHash\" = ?", provider, actionType, inputHash).
		First(&cache).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Return nil instead of error when not found
		}
		r.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"provider":   provider,
			"actionType": actionType,
			"inputHash":  inputHash,
		}).Error("Failed to get enrichment cache entry")
		return nil, err
	}

	return &cache, nil
}

// Set creates or updates a cache entry using upsert
func (r *enrichmentCacheRepository) Set(ctx context.Context, entry *entities.EnrichmentCache) error {
	// Use GORM's Clauses.OnConflict to perform upsert.
	// Preserve usage-tracking fields on conflict updates so cache refreshes do not
	// reset historical hit counts or access timestamps for existing entries.
	err := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "provider"}, {Name: "actionType"}, {Name: "inputHash"}},
			DoUpdates: clause.AssignmentColumns([]string{"resultRaw", "resultNormalized", "enrichedAt", "ttlDays", "expiresAt", "updatedAt"}),
		}).
		Create(entry).Error

	if err != nil {
		r.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"id":         entry.ID,
			"provider":   entry.Provider,
			"actionType": entry.ActionType,
		}).Error("Failed to set enrichment cache entry")
		return err
	}

	r.logger.WithFields(ctx, map[string]interface{}{
		"id":         entry.ID,
		"provider":   entry.Provider,
		"actionType": entry.ActionType,
	}).Debug("Created/updated enrichment cache entry")

	return nil
}

// SetRevalidating sets the revalidation flag for a cache entry
func (r *enrichmentCacheRepository) SetRevalidating(ctx context.Context, id string, isRevalidating bool) error {
	now := time.Now()

	updates := map[string]interface{}{
		"isRevalidating": isRevalidating,
	}

	if isRevalidating {
		updates["revalidationStartedAt"] = now
	}

	err := r.db.WithContext(ctx).
		Model(&entities.EnrichmentCache{}).
		Where("id = ?", id).
		Updates(updates).Error

	if err != nil {
		r.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"id":             id,
			"isRevalidating": isRevalidating,
		}).Error("Failed to set revalidation flag")
		return err
	}

	return nil
}

// IncrementHitCount increments the hit count and updates last accessed time
func (r *enrichmentCacheRepository) IncrementHitCount(ctx context.Context, id string) error {
	err := r.db.WithContext(ctx).
		Model(&entities.EnrichmentCache{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"hitCount":       gorm.Expr("\"hitCount\" + 1"),
			"lastAccessedAt": time.Now(),
		}).Error

	if err != nil {
		r.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"id": id,
		}).Error("Failed to increment hit count")
		return err
	}

	return nil
}

// DeleteExpired deletes all expired cache entries
func (r *enrichmentCacheRepository) DeleteExpired(ctx context.Context) (int64, error) {
	result := r.db.WithContext(ctx).
		Where("\"expiresAt\" < ?", time.Now()).
		Delete(&entities.EnrichmentCache{})

	if result.Error != nil {
		r.logger.WithError(ctx, result.Error).Error("Failed to delete expired cache entries")
		return 0, result.Error
	}

	if result.RowsAffected > 0 {
		r.logger.WithFields(ctx, map[string]interface{}{
			"deleted_count": result.RowsAffected,
		}).Info("Deleted expired enrichment cache entries")
	}

	return result.RowsAffected, nil
}

// DeleteByProviderActionType deletes all cache entries for a provider and action type.
func (r *enrichmentCacheRepository) DeleteByProviderActionType(ctx context.Context, provider, actionType string) (int64, error) {
	result := r.db.WithContext(ctx).
		Where("provider = ? AND \"actionType\" = ?", provider, actionType).
		Delete(&entities.EnrichmentCache{})
	if result.Error != nil {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

// GetByProviderActionType retrieves all cache entries for a provider and action type
func (r *enrichmentCacheRepository) GetByProviderActionType(ctx context.Context, provider, actionType string) ([]*entities.EnrichmentCache, error) {
	var caches []*entities.EnrichmentCache

	err := r.db.WithContext(ctx).
		Where("provider = ? AND \"actionType\" = ?", provider, actionType).
		Find(&caches).Error

	if err != nil {
		r.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"provider":   provider,
			"actionType": actionType,
		}).Error("Failed to get cache entries by provider and action type")
		return nil, err
	}

	return caches, nil
}

// GetStaleRevalidatingEntries retrieves entries that have been revalidating for too long
func (r *enrichmentCacheRepository) GetStaleRevalidatingEntries(ctx context.Context, timeoutMinutes int) ([]*entities.EnrichmentCache, error) {
	timeout := time.Now().Add(-time.Duration(timeoutMinutes) * time.Minute)

	var caches []*entities.EnrichmentCache

	err := r.db.WithContext(ctx).
		Where("\"isRevalidating\" = ? AND \"revalidationStartedAt\" < ?", true, timeout).
		Find(&caches).Error

	if err != nil {
		r.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"timeout_minutes": timeoutMinutes,
		}).Error("Failed to get stale revalidating entries")
		return nil, err
	}

	return caches, nil
}

// Upsert is a helper method that creates or updates a cache entry with the given parameters
func (r *enrichmentCacheRepository) Upsert(ctx context.Context, provider, actionType, inputHash string, resultRaw, resultNormalized string, ttlDays int) error {
	now := time.Now()
	expiresAt := now.Add(time.Duration(ttlDays) * 24 * time.Hour)

	entry := &entities.EnrichmentCache{
		Provider:         provider,
		ActionType:       actionType,
		InputHash:        inputHash,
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

	return r.Set(ctx, entry)
}

// GetCacheStats returns statistics about the enrichment cache
func (r *enrichmentCacheRepository) GetCacheStats(ctx context.Context) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	// Total entries
	var totalEntries int64
	r.db.WithContext(ctx).Model(&entities.EnrichmentCache{}).Count(&totalEntries)
	stats["total_entries"] = totalEntries

	// Expired entries
	var expiredEntries int64
	r.db.WithContext(ctx).Model(&entities.EnrichmentCache{}).Where("\"expiresAt\" < ?", time.Now()).Count(&expiredEntries)
	stats["expired_entries"] = expiredEntries

	// Revalidating entries
	var revalidatingEntries int64
	r.db.WithContext(ctx).Model(&entities.EnrichmentCache{}).Where("\"isRevalidating\" = ?", true).Count(&revalidatingEntries)
	stats["revalidating_entries"] = revalidatingEntries

	// Entries by provider
	var providerStats []struct {
		Provider string
		Count    int64
	}
	r.db.WithContext(ctx).Model(&entities.EnrichmentCache{}).
		Select("provider, count(*) as count").
		Group("provider").
		Scan(&providerStats)

	providerMap := make(map[string]int64)
	for _, stat := range providerStats {
		providerMap[stat.Provider] = stat.Count
	}
	stats["entries_by_provider"] = providerMap

	// Total hits
	var totalHits int64
	r.db.WithContext(ctx).Model(&entities.EnrichmentCache{}).Select("COALESCE(SUM(hitCount), 0)").Scan(&totalHits)
	stats["total_hits"] = totalHits

	return stats, nil
}

// CleanupOldEntries deletes entries older than the specified number of days
func (r *enrichmentCacheRepository) CleanupOldEntries(ctx context.Context, daysOld int) (int64, error) {
	cutoffDate := time.Now().AddDate(0, 0, -daysOld)

	result := r.db.WithContext(ctx).
		Where("\"createdAt\" < ? AND (\"expiresAt\" < ? OR COALESCE(\"isRevalidating\", false) = false)", cutoffDate, time.Now()).
		Delete(&entities.EnrichmentCache{})

	if result.Error != nil {
		r.logger.WithError(ctx, result.Error).WithFields(map[string]interface{}{
			"days_old": daysOld,
		}).Error("Failed to cleanup old cache entries")
		return 0, result.Error
	}

	if result.RowsAffected > 0 {
		r.logger.WithFields(ctx, map[string]interface{}{
			"deleted_count": result.RowsAffected,
			"days_old":      daysOld,
		}).Info("Cleaned up old enrichment cache entries")
	}

	return result.RowsAffected, nil
}

// GetEntryForLogging returns a cache entry formatted for logging
func (r *enrichmentCacheRepository) GetEntryForLogging(ctx context.Context, id string) (map[string]interface{}, error) {
	var cache entities.EnrichmentCache

	err := r.db.WithContext(ctx).
		Select("id", "provider", "\"actionType\"", "\"inputHash\"", "\"enrichedAt\"", "\"expiresAt\"", "\"hitCount\"", "\"lastAccessedAt\"", "\"isRevalidating\"").
		Where("id = ?", id).
		First(&cache).Error

	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":               cache.ID,
		"provider":         cache.Provider,
		"action_type":      cache.ActionType,
		"input_hash":       cache.InputHash,
		"enriched_at":      cache.EnrichedAt,
		"expires_at":       cache.ExpiresAt,
		"hit_count":        cache.HitCount,
		"last_accessed_at": cache.LastAccessedAt,
		"is_revalidating":  cache.IsRevalidating,
		"age_days":         time.Since(cache.EnrichedAt).Hours() / 24,
	}, nil
}
