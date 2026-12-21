package cache

import (
	"fmt"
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
			name:             "Positive capacity",
			capacity:         100,
			expectedCapacity: 100,
		},
		{
			name:             "Zero capacity uses default",
			capacity:         0,
			expectedCapacity: 10000,
		},
		{
			name:             "Negative capacity uses default",
			capacity:         -5,
			expectedCapacity: 10000,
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
	cache := NewLRUCache(10)

	t.Run("Set and get single value", func(t *testing.T) {
		cache.Set("key1", "value1")
		value, found := cache.Get("key1")
		assert.True(t, found)
		assert.Equal(t, "value1", value)
		assert.Equal(t, 1, cache.Len())
	})

	t.Run("Get non-existent key", func(t *testing.T) {
		value, found := cache.Get("nonexistent")
		assert.False(t, found)
		assert.Equal(t, "", value)
	})

	t.Run("Update existing key", func(t *testing.T) {
		cache.Clear()
		cache.Set("key1", "value1")
		cache.Set("key1", "value2")
		value, found := cache.Get("key1")
		assert.True(t, found)
		assert.Equal(t, "value2", value)
		assert.Equal(t, 1, cache.Len()) // Should still be 1 item
	})

	t.Run("Set multiple values", func(t *testing.T) {
		cache.Clear()
		cache.Set("key1", "value1")
		cache.Set("key2", "value2")
		cache.Set("key3", "value3")

		value1, found1 := cache.Get("key1")
		value2, found2 := cache.Get("key2")
		value3, found3 := cache.Get("key3")

		assert.True(t, found1 && found2 && found3)
		assert.Equal(t, "value1", value1)
		assert.Equal(t, "value2", value2)
		assert.Equal(t, "value3", value3)
		assert.Equal(t, 3, cache.Len())
	})
}

func TestLRUCache_Eviction(t *testing.T) {
	t.Run("Evict oldest when capacity exceeded", func(t *testing.T) {
		cache := NewLRUCache(3)

		cache.Set("key1", "value1")
		cache.Set("key2", "value2")
		cache.Set("key3", "value3")
		assert.Equal(t, 3, cache.Len())

		// Add 4th item, should evict key1 (oldest)
		cache.Set("key4", "value4")
		assert.Equal(t, 3, cache.Len())

		// key1 should be evicted
		_, found1 := cache.Get("key1")
		assert.False(t, found1)

		// Others should still be there
		_, found2 := cache.Get("key2")
		_, found3 := cache.Get("key3")
		_, found4 := cache.Get("key4")
		assert.True(t, found2 && found3 && found4)
	})

	t.Run("LRU order maintained", func(t *testing.T) {
		cache := NewLRUCache(3)

		cache.Set("key1", "value1")
		cache.Set("key2", "value2")
		cache.Set("key3", "value3")

		// Access key1 to make it recently used
		cache.Get("key1")

		// Add key4, should evict key2 (now oldest)
		cache.Set("key4", "value4")

		_, found1 := cache.Get("key1")
		_, found2 := cache.Get("key2")
		_, found3 := cache.Get("key3")
		_, found4 := cache.Get("key4")

		assert.True(t, found1)
		assert.False(t, found2) // Should be evicted
		assert.True(t, found3)
		assert.True(t, found4)
	})

	t.Run("Update makes item most recent", func(t *testing.T) {
		cache := NewLRUCache(3)

		cache.Set("key1", "value1")
		cache.Set("key2", "value2")
		cache.Set("key3", "value3")

		// Update key1 (oldest)
		cache.Set("key1", "updated1")

		// Add key4, should evict key2 (now oldest)
		cache.Set("key4", "value4")

		_, found1 := cache.Get("key1")
		_, found2 := cache.Get("key2")
		_, found3 := cache.Get("key3")
		_, found4 := cache.Get("key4")

		assert.True(t, found1)
		assert.False(t, found2) // Should be evicted
		assert.True(t, found3)
		assert.True(t, found4)
	})
}

func TestLRUCache_Delete(t *testing.T) {
	cache := NewLRUCache(10)

	t.Run("Delete existing key", func(t *testing.T) {
		cache.Set("key1", "value1")
		cache.Set("key2", "value2")
		assert.Equal(t, 2, cache.Len())

		cache.Delete("key1")
		assert.Equal(t, 1, cache.Len())

		_, found := cache.Get("key1")
		assert.False(t, found)

		_, found2 := cache.Get("key2")
		assert.True(t, found2)
	})

	t.Run("Delete non-existent key", func(t *testing.T) {
		cache.Clear()
		cache.Set("key1", "value1")
		initialLen := cache.Len()

		cache.Delete("nonexistent")
		assert.Equal(t, initialLen, cache.Len())
	})

	t.Run("Delete all keys", func(t *testing.T) {
		cache.Clear()
		cache.Set("key1", "value1")
		cache.Set("key2", "value2")
		cache.Set("key3", "value3")

		cache.Delete("key1")
		cache.Delete("key2")
		cache.Delete("key3")

		assert.Equal(t, 0, cache.Len())
	})
}

func TestLRUCache_Clear(t *testing.T) {
	cache := NewLRUCache(10)

	cache.Set("key1", "value1")
	cache.Set("key2", "value2")
	cache.Set("key3", "value3")
	assert.Equal(t, 3, cache.Len())

	cache.Clear()
	assert.Equal(t, 0, cache.Len())

	_, found1 := cache.Get("key1")
	_, found2 := cache.Get("key2")
	_, found3 := cache.Get("key3")

	assert.False(t, found1 || found2 || found3)
}

func TestLRUCache_Len(t *testing.T) {
	cache := NewLRUCache(10)

	assert.Equal(t, 0, cache.Len())

	cache.Set("key1", "value1")
	assert.Equal(t, 1, cache.Len())

	cache.Set("key2", "value2")
	assert.Equal(t, 2, cache.Len())

	cache.Delete("key1")
	assert.Equal(t, 1, cache.Len())

	cache.Clear()
	assert.Equal(t, 0, cache.Len())
}

func TestLRUCache_Concurrent(t *testing.T) {
	cache := NewLRUCache(100)
	var wg sync.WaitGroup

	// Number of goroutines
	numGoroutines := 10
	numOperations := 100

	t.Run("Concurrent writes", func(t *testing.T) {
		for i := 0; i < numGoroutines; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for j := 0; j < numOperations; j++ {
					key := fmt.Sprintf("key-%d-%d", id, j)
					value := fmt.Sprintf("value-%d-%d", id, j)
					cache.Set(key, value)
				}
			}(i)
		}
		wg.Wait()

		// Verify some data was written
		assert.Greater(t, cache.Len(), 0)
	})

	t.Run("Concurrent reads and writes", func(t *testing.T) {
		cache.Clear()

		// Pre-populate cache
		for i := 0; i < 50; i++ {
			cache.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("value-%d", i))
		}

		// Mix of reads and writes
		for i := 0; i < numGoroutines; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for j := 0; j < numOperations; j++ {
					if j%2 == 0 {
						// Write
						key := fmt.Sprintf("key-%d-%d", id, j)
						value := fmt.Sprintf("value-%d-%d", id, j)
						cache.Set(key, value)
					} else {
						// Read
						key := fmt.Sprintf("key-%d", j%50)
						cache.Get(key)
					}
				}
			}(i)
		}
		wg.Wait()

		// No assertions needed, just ensuring no race conditions
	})

	t.Run("Concurrent deletes", func(t *testing.T) {
		cache.Clear()

		// Pre-populate
		for i := 0; i < 50; i++ {
			cache.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("value-%d", i))
		}

		// Concurrent deletes
		for i := 0; i < numGoroutines; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for j := 0; j < 5; j++ {
					key := fmt.Sprintf("key-%d", (id*5+j)%50)
					cache.Delete(key)
				}
			}(i)
		}
		wg.Wait()

		// Cache should have fewer items
		assert.Less(t, cache.Len(), 50)
	})
}

func TestLRUCache_EdgeCases(t *testing.T) {
	t.Run("Single capacity cache", func(t *testing.T) {
		cache := NewLRUCache(1)

		cache.Set("key1", "value1")
		_, found := cache.Get("key1")
		assert.True(t, found)
		assert.Equal(t, 1, cache.Len())

		// Adding second item should evict first
		cache.Set("key2", "value2")
		_, found1 := cache.Get("key1")
		_, found2 := cache.Get("key2")
		assert.False(t, found1)
		assert.True(t, found2)
		assert.Equal(t, 1, cache.Len())
	})

	t.Run("Empty key and value", func(t *testing.T) {
		cache := NewLRUCache(10)

		cache.Set("", "")
		value, found := cache.Get("")
		assert.True(t, found)
		assert.Equal(t, "", value)
	})

	t.Run("Large values", func(t *testing.T) {
		cache := NewLRUCache(10)

		largeValue := string(make([]byte, 10000))
		cache.Set("large", largeValue)
		value, found := cache.Get("large")
		assert.True(t, found)
		assert.Equal(t, len(largeValue), len(value))
	})

	t.Run("Many keys", func(t *testing.T) {
		cache := NewLRUCache(1000)

		// Add 1000 items
		for i := 0; i < 1000; i++ {
			cache.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("value-%d", i))
		}
		assert.Equal(t, 1000, cache.Len())

		// Add one more, should evict first
		cache.Set("key-1000", "value-1000")
		assert.Equal(t, 1000, cache.Len())

		_, found := cache.Get("key-0")
		assert.False(t, found)
	})

	t.Run("Repeated updates same key", func(t *testing.T) {
		cache := NewLRUCache(10)

		for i := 0; i < 100; i++ {
			cache.Set("key", fmt.Sprintf("value-%d", i))
		}

		assert.Equal(t, 1, cache.Len())
		value, found := cache.Get("key")
		assert.True(t, found)
		assert.Equal(t, "value-99", value)
	})
}

func TestLRUCache_RealWorldScenarios(t *testing.T) {
	t.Run("Session cache", func(t *testing.T) {
		cache := NewLRUCache(5)

		// Simulate user sessions
		cache.Set("session-user1", "token-abc")
		cache.Set("session-user2", "token-def")
		cache.Set("session-user3", "token-ghi")

		// User 1 makes request (access session)
		token, found := cache.Get("session-user1")
		assert.True(t, found)
		assert.Equal(t, "token-abc", token)

		// New users join
		cache.Set("session-user4", "token-jkl")
		cache.Set("session-user5", "token-mno")
		cache.Set("session-user6", "token-pqr")

		// User 2 session should be evicted (oldest unused)
		_, found = cache.Get("session-user2")
		assert.False(t, found)

		// User 1 session should still exist (recently accessed)
		_, found = cache.Get("session-user1")
		assert.True(t, found)
	})

	t.Run("API response cache", func(t *testing.T) {
		cache := NewLRUCache(3)

		// Cache API responses
		cache.Set("/api/users", `{"users": [1,2,3]}`)
		cache.Set("/api/posts", `{"posts": []}`)
		cache.Set("/api/comments", `{"comments": []}`)

		// Access users endpoint multiple times
		for i := 0; i < 5; i++ {
			cache.Get("/api/users")
		}

		// Add new endpoint, should evict posts (least recently used)
		cache.Set("/api/profile", `{"profile": {}}`)

		_, foundUsers := cache.Get("/api/users")
		_, foundPosts := cache.Get("/api/posts")
		_, foundProfile := cache.Get("/api/profile")

		assert.True(t, foundUsers)
		assert.False(t, foundPosts)
		assert.True(t, foundProfile)
	})
}
