package lru

import (
	"sync"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// CacheManager manages both job-level and row-level LRU caches
type CacheManager interface {
	// Job-level cache operations
	GetJobCache(jobID string) (*entities.JobCache, bool)
	SetJobCache(jobID string, cache *entities.JobCache)
	DeleteJobCache(jobID string)
	ClearJobCache()

	// GetRowCache returns a shallow snapshot of both maps. Use the setters to update the cache.
	GetRowCache(rowID string) (*entities.RowCache, bool)
	SetRowCache(rowID string, cache *entities.RowCache)
	DeleteRowCache(rowID string)
	ClearRowCache()

	// Column cache operations within a row
	GetColumnCache(rowID, columnID string) (*entities.ColumnCacheEntry, bool)
	SetColumnCache(rowID, columnID string, entry *entities.ColumnCacheEntry)

	// Job-level API response cache operations (jobID + actionID)
	GetJobAPICache(jobID, actionID string) (*entities.APIResponseCacheEntry, bool)
	SetJobAPICache(jobID, actionID string, entry *entities.APIResponseCacheEntry)
	DeleteJobAPICache(jobID, actionID string) // Delete specific job API cache entry

	// Row-level API response cache operations (rowID + actionID)
	GetRowAPICache(rowID, actionID string) (*entities.APIResponseCacheEntry, bool)
	SetRowAPICache(rowID, actionID string, entry *entities.APIResponseCacheEntry)
	DeleteRowAPICache(rowID, actionID string) // Delete specific row API cache entry

	// Stats
	JobCacheSize() int
	RowCacheSize() int
}

const (
	// Default LRU cache capacities
	defaultJobCacheCapacity = 1000  // Can hold 1000 jobs in memory
	defaultRowCacheCapacity = 10000 // Can hold 10000 rows in memory
)

// cacheManager implements CacheManager interface
type cacheManager struct {
	jobMu    sync.RWMutex // serializes API response map access and job entry replacement
	rowMu    sync.RWMutex // protects both maps in each cached row
	jobCache clients.LRUCache
	rowCache clients.LRUCache
	logger   *clients.Logger
}

// NewCacheManager creates a new LRU cache manager (FX provider)
func NewCacheManager(logger *clients.Logger, config *entities.Config) CacheManager {
	jobCapacity := defaultJobCacheCapacity
	rowCapacity := defaultRowCacheCapacity

	// Override with config if available
	if config != nil && config.LRUCacheJobCapacity > 0 {
		jobCapacity = config.LRUCacheJobCapacity
	}
	if config != nil && config.LRUCacheRowCapacity > 0 {
		rowCapacity = config.LRUCacheRowCapacity
	}

	return &cacheManager{
		jobCache: clients.NewLRUCache(jobCapacity),
		rowCache: clients.NewLRUCache(rowCapacity),
		logger:   logger,
	}
}
