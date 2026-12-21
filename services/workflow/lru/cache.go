package lru

import (
	"maps"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type jobCacheEntry struct {
	job       *entities.JobCache
	responses map[string]*entities.APIResponseCacheEntry
}

// Job-level cache operations

func (cm *cacheManager) GetJobCache(jobID string) (*entities.JobCache, bool) {
	entry, found := cm.getJobEntry(jobID)
	if !found {
		return nil, false
	}
	return entry.job, true
}

func (cm *cacheManager) getJobEntry(jobID string) (*jobCacheEntry, bool) {
	value, found := cm.jobCache.Get(jobID)
	if !found {
		return nil, false
	}
	return value.(*jobCacheEntry), true
}

func (cm *cacheManager) SetJobCache(jobID string, cache *entities.JobCache) {
	cm.jobMu.Lock()
	defer cm.jobMu.Unlock()
	cm.jobCache.Set(jobID, &jobCacheEntry{job: cache})
}

func (cm *cacheManager) DeleteJobCache(jobID string) {
	cm.jobMu.Lock()
	defer cm.jobMu.Unlock()
	cm.jobCache.Delete(jobID)
}

func (cm *cacheManager) ClearJobCache() {
	cm.jobMu.Lock()
	defer cm.jobMu.Unlock()
	cm.jobCache.Clear()
}

func (cm *cacheManager) GetJobAPICache(jobID, actionID string) (*entities.APIResponseCacheEntry, bool) {
	cm.jobMu.RLock()
	defer cm.jobMu.RUnlock()
	job, found := cm.getJobEntry(jobID)
	if !found {
		return nil, false
	}
	entry, found := job.responses[actionID]
	return entry, found
}

func (cm *cacheManager) SetJobAPICache(jobID, actionID string, entry *entities.APIResponseCacheEntry) {
	cm.jobMu.Lock()
	defer cm.jobMu.Unlock()
	job, found := cm.getJobEntry(jobID)
	if !found {
		return
	}
	if job.responses == nil {
		job.responses = make(map[string]*entities.APIResponseCacheEntry)
	}
	job.responses[actionID] = entry
}

func (cm *cacheManager) DeleteJobAPICache(jobID, actionID string) {
	cm.jobMu.Lock()
	defer cm.jobMu.Unlock()
	if job, found := cm.getJobEntry(jobID); found {
		delete(job.responses, actionID)
	}
}

// Row-level cache operations

func (cm *cacheManager) GetRowCache(rowID string) (*entities.RowCache, bool) {
	cm.rowMu.RLock()
	defer cm.rowMu.RUnlock()
	row, found := cm.getRowEntry(rowID)
	if !found {
		return nil, false
	}
	return cloneRowCache(row), true
}

// getRowEntry returns the cache-owned row. Callers hold rowMu while using it.
func (cm *cacheManager) getRowEntry(rowID string) (*entities.RowCache, bool) {
	value, found := cm.rowCache.Get(rowID)
	if !found {
		return nil, false
	}
	return value.(*entities.RowCache), true
}

// getOrCreateRowEntry also requires rowMu to be held for writing.
func (cm *cacheManager) getOrCreateRowEntry(rowID string) *entities.RowCache {
	row, found := cm.getRowEntry(rowID)
	if !found || row == nil {
		row = &entities.RowCache{}
		cm.rowCache.Set(rowID, row)
	}
	return row
}

func cloneRowCache(row *entities.RowCache) *entities.RowCache {
	if row == nil {
		return nil
	}
	return &entities.RowCache{Columns: maps.Clone(row.Columns), APICache: maps.Clone(row.APICache)}
}

func (cm *cacheManager) SetRowCache(rowID string, cache *entities.RowCache) {
	cm.rowMu.Lock()
	defer cm.rowMu.Unlock()
	cm.rowCache.Set(rowID, cloneRowCache(cache))
}

func (cm *cacheManager) DeleteRowCache(rowID string) {
	cm.rowMu.Lock()
	defer cm.rowMu.Unlock()
	cm.rowCache.Delete(rowID)
}

func (cm *cacheManager) ClearRowCache() {
	cm.rowMu.Lock()
	defer cm.rowMu.Unlock()
	cm.rowCache.Clear()
}

func (cm *cacheManager) GetColumnCache(rowID, columnID string) (*entities.ColumnCacheEntry, bool) {
	cm.rowMu.RLock()
	defer cm.rowMu.RUnlock()
	row, found := cm.getRowEntry(rowID)
	if !found || row == nil {
		return nil, false
	}
	entry, found := row.Columns[columnID]
	return entry, found
}

func (cm *cacheManager) SetColumnCache(rowID, columnID string, entry *entities.ColumnCacheEntry) {
	cm.rowMu.Lock()
	defer cm.rowMu.Unlock()
	row := cm.getOrCreateRowEntry(rowID)
	if row.Columns == nil {
		row.Columns = make(map[string]*entities.ColumnCacheEntry)
	}
	row.Columns[columnID] = entry
}

func (cm *cacheManager) GetRowAPICache(rowID, actionID string) (*entities.APIResponseCacheEntry, bool) {
	cm.rowMu.RLock()
	defer cm.rowMu.RUnlock()
	row, found := cm.getRowEntry(rowID)
	if !found || row == nil {
		return nil, false
	}
	entry, found := row.APICache[actionID]
	return entry, found
}

func (cm *cacheManager) SetRowAPICache(rowID, actionID string, entry *entities.APIResponseCacheEntry) {
	cm.rowMu.Lock()
	defer cm.rowMu.Unlock()
	row := cm.getOrCreateRowEntry(rowID)
	if row.APICache == nil {
		row.APICache = make(map[string]*entities.APIResponseCacheEntry)
	}
	row.APICache[actionID] = entry
}

func (cm *cacheManager) DeleteRowAPICache(rowID, actionID string) {
	cm.rowMu.Lock()
	defer cm.rowMu.Unlock()
	if row, found := cm.getRowEntry(rowID); found && row != nil {
		delete(row.APICache, actionID)
	}
}

func (cm *cacheManager) JobCacheSize() int {
	return cm.jobCache.Len()
}

func (cm *cacheManager) RowCacheSize() int {
	return cm.rowCache.Len()
}
