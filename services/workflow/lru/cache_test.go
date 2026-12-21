package lru

import (
	"sync"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestRowCache_ConcurrentUpdates_KeepSnapshotsStable(t *testing.T) {
	cm := NewCacheManager(nil, nil)
	original := &entities.ColumnCacheEntry{Value: "original"}
	input := &entities.RowCache{Columns: map[string]*entities.ColumnCacheEntry{"column": original}}
	cm.SetRowCache("row", input)
	snapshot, _ := cm.GetRowCache("row")

	var wg sync.WaitGroup
	wg.Go(func() {
		cm.SetColumnCache("row", "column", &entities.ColumnCacheEntry{Value: "updated"})
	})
	wg.Go(func() {
		cm.SetRowAPICache("row", "action", &entities.APIResponseCacheEntry{})
	})
	wg.Wait()

	if snapshot.Columns["column"] != original || input.Columns["column"] != original {
		t.Fatal("column update changed a previously returned or supplied row map")
	}
	if len(snapshot.APICache) != 0 {
		t.Fatal("API update changed a previously returned row map")
	}
	if _, found := cm.GetRowAPICache("row", "action"); !found {
		t.Fatal("concurrent column update lost the API entry")
	}

	// Readers can traverse their own snapshot while the cache continues to change.
	wg.Go(func() {
		for range 100 {
			cm.SetColumnCache("row", "column", original)
			cm.DeleteRowAPICache("row", "action")
			cm.SetRowAPICache("row", "action", &entities.APIResponseCacheEntry{})
		}
	})
	wg.Go(func() {
		for range 100 {
			row, _ := cm.GetRowCache("row")
			for key := range row.Columns {
				delete(row.Columns, key)
			}
			for key := range row.APICache {
				delete(row.APICache, key)
			}
		}
	})
	wg.Wait()
	if _, found := cm.GetColumnCache("row", "column"); !found {
		t.Fatal("editing a snapshot removed a cached column")
	}
	if _, found := cm.GetRowAPICache("row", "action"); !found {
		t.Fatal("editing a snapshot removed a cached API entry")
	}
}
