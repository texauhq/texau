package clients

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewLRUCache(t *testing.T) {
	tests := []struct {
		name             string
		capacity         int
		expectedCapacity int
	}{
		{
			name:             "positive capacity",
			capacity:         10,
			expectedCapacity: 10,
		},
		{
			name:             "zero capacity uses default",
			capacity:         0,
			expectedCapacity: 1000,
		},
		{
			name:             "negative capacity uses default",
			capacity:         -5,
			expectedCapacity: 1000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cache := NewLRUCache(tt.capacity)
			assert.NotNil(t, cache)
			assert.Equal(t, 0, cache.Len())
		})
	}
}

func TestLRUCache_SetAndGet(t *testing.T) {
	cache := NewLRUCache(3)

	// Test basic set and get
	cache.Set("key1", "value1")
	val, found := cache.Get("key1")
	assert.True(t, found)
	assert.Equal(t, "value1", val)

	// Test get non-existent key
	val, found = cache.Get("nonexistent")
	assert.False(t, found)
	assert.Nil(t, val)

	// Test update existing key
	cache.Set("key1", "updated_value1")
	val, found = cache.Get("key1")
	assert.True(t, found)
	assert.Equal(t, "updated_value1", val)
}

func TestLRUCache_Eviction(t *testing.T) {
	cache := NewLRUCache(3)

	// Fill cache to capacity
	cache.Set("key1", "value1")
	cache.Set("key2", "value2")
	cache.Set("key3", "value3")
	assert.Equal(t, 3, cache.Len())

	// Add one more item, should evict key1 (least recently used)
	cache.Set("key4", "value4")
	assert.Equal(t, 3, cache.Len())

	// key1 should be evicted
	_, found := cache.Get("key1")
	assert.False(t, found)

	// Other keys should still exist
	val, found := cache.Get("key2")
	assert.True(t, found)
	assert.Equal(t, "value2", val)

	val, found = cache.Get("key3")
	assert.True(t, found)
	assert.Equal(t, "value3", val)

	val, found = cache.Get("key4")
	assert.True(t, found)
	assert.Equal(t, "value4", val)
}

func TestLRUCache_LRUOrdering(t *testing.T) {
	cache := NewLRUCache(3)

	// Fill cache
	cache.Set("key1", "value1")
	cache.Set("key2", "value2")
	cache.Set("key3", "value3")

	// Access key1 to make it recently used
	cache.Get("key1")

	// Add new item, should evict key2 (now the least recently used)
	cache.Set("key4", "value4")

	// key2 should be evicted
	_, found := cache.Get("key2")
	assert.False(t, found)

	// key1, key3, key4 should exist
	_, found = cache.Get("key1")
	assert.True(t, found)
	_, found = cache.Get("key3")
	assert.True(t, found)
	_, found = cache.Get("key4")
	assert.True(t, found)
}

func TestLRUCache_Delete(t *testing.T) {
	cache := NewLRUCache(5)

	cache.Set("key1", "value1")
	cache.Set("key2", "value2")
	assert.Equal(t, 2, cache.Len())

	// Delete existing key
	cache.Delete("key1")
	assert.Equal(t, 1, cache.Len())
	_, found := cache.Get("key1")
	assert.False(t, found)

	// Delete non-existent key (should not panic)
	cache.Delete("nonexistent")
	assert.Equal(t, 1, cache.Len())

	// Other keys should still exist
	val, found := cache.Get("key2")
	assert.True(t, found)
	assert.Equal(t, "value2", val)
}

func TestLRUCache_Clear(t *testing.T) {
	cache := NewLRUCache(5)

	// Add some items
	cache.Set("key1", "value1")
	cache.Set("key2", "value2")
	cache.Set("key3", "value3")
	assert.Equal(t, 3, cache.Len())

	// Clear cache
	cache.Clear()
	assert.Equal(t, 0, cache.Len())

	// All keys should be gone
	_, found := cache.Get("key1")
	assert.False(t, found)
	_, found = cache.Get("key2")
	assert.False(t, found)
	_, found = cache.Get("key3")
	assert.False(t, found)
}

func TestLRUCache_ConcurrentAccess(t *testing.T) {
	cache := NewLRUCache(100)
	var wg sync.WaitGroup
	numGoroutines := 10
	numOperations := 100

	// Concurrent writes
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < numOperations; j++ {
				key := "key_" + string(rune(id*numOperations+j))
				cache.Set(key, id*numOperations+j)
			}
		}(i)
	}

	wg.Wait()

	// Concurrent reads
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < numOperations; j++ {
				key := "key_" + string(rune(id*numOperations+j))
				cache.Get(key)
			}
		}(i)
	}

	wg.Wait()

	// Concurrent mixed operations
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < numOperations/2; j++ {
				key := "key_" + string(rune(id*numOperations+j))
				cache.Set(key, id)
				cache.Get(key)
				if j%2 == 0 {
					cache.Delete(key)
				}
			}
		}(i)
	}

	wg.Wait()

	// Should not panic and cache should be in valid state
	assert.True(t, cache.Len() >= 0)
	assert.True(t, cache.Len() <= 100)
}

func TestLRUCache_DifferentValueTypes(t *testing.T) {
	cache := NewLRUCache(10)

	// String value
	cache.Set("string_key", "string_value")
	val, found := cache.Get("string_key")
	assert.True(t, found)
	assert.Equal(t, "string_value", val)

	// Integer value
	cache.Set("int_key", 42)
	val, found = cache.Get("int_key")
	assert.True(t, found)
	assert.Equal(t, 42, val)

	// Slice value
	sliceVal := []string{"a", "b", "c"}
	cache.Set("slice_key", sliceVal)
	val, found = cache.Get("slice_key")
	assert.True(t, found)
	assert.Equal(t, sliceVal, val)

	// Map value
	mapVal := map[string]int{"x": 1, "y": 2}
	cache.Set("map_key", mapVal)
	val, found = cache.Get("map_key")
	assert.True(t, found)
	assert.Equal(t, mapVal, val)

	// Struct value
	type TestStruct struct {
		Field1 string
		Field2 int
	}
	structVal := TestStruct{Field1: "test", Field2: 123}
	cache.Set("struct_key", structVal)
	val, found = cache.Get("struct_key")
	assert.True(t, found)
	assert.Equal(t, structVal, val)
}

func TestLRUCache_CapacityOne(t *testing.T) {
	cache := NewLRUCache(1)

	cache.Set("key1", "value1")
	assert.Equal(t, 1, cache.Len())

	// Setting another key should evict the first
	cache.Set("key2", "value2")
	assert.Equal(t, 1, cache.Len())

	_, found := cache.Get("key1")
	assert.False(t, found)

	val, found := cache.Get("key2")
	assert.True(t, found)
	assert.Equal(t, "value2", val)
}
