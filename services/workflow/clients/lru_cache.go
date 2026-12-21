package clients

import (
	"container/list"
	"sync"
)

// LRUCache is a thread-safe in-memory LRU cache
type LRUCache interface {
	Get(key string) (interface{}, bool)
	Set(key string, value interface{})
	Delete(key string)
	Clear()
	Len() int
}

// lruCache implements LRUCache interface
type lruCache struct {
	capacity int
	mu       sync.RWMutex
	cache    map[string]*list.Element
	lruList  *list.List
}

// cacheEntry represents a key-value pair in the cache
type cacheEntry struct {
	key   string
	value interface{}
}

// NewLRUCache creates a new LRU cache with the given capacity
func NewLRUCache(capacity int) LRUCache {
	if capacity <= 0 {
		capacity = 1000 // default capacity
	}
	return &lruCache{
		capacity: capacity,
		cache:    make(map[string]*list.Element),
		lruList:  list.New(),
	}
}

// Get retrieves a value from the cache and marks it as recently used
func (c *lruCache) Get(key string) (interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if element, found := c.cache[key]; found {
		// Move to front (most recently used)
		c.lruList.MoveToFront(element)
		return element.Value.(*cacheEntry).value, true
	}
	return nil, false
}

// Set adds or updates a value in the cache
func (c *lruCache) Set(key string, value interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// If key exists, update value and move to front
	if element, found := c.cache[key]; found {
		c.lruList.MoveToFront(element)
		element.Value.(*cacheEntry).value = value
		return
	}

	// Add new entry
	entry := &cacheEntry{key: key, value: value}
	element := c.lruList.PushFront(entry)
	c.cache[key] = element

	// Evict least recently used if over capacity
	if c.lruList.Len() > c.capacity {
		c.evictOldest()
	}
}

// Delete removes a key from the cache
func (c *lruCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if element, found := c.cache[key]; found {
		c.removeElement(element)
	}
}

// Clear removes all entries from the cache
func (c *lruCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cache = make(map[string]*list.Element)
	c.lruList = list.New()
}

// Len returns the number of items in the cache
func (c *lruCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.lruList.Len()
}

// evictOldest removes the least recently used item
func (c *lruCache) evictOldest() {
	oldest := c.lruList.Back()
	if oldest != nil {
		c.removeElement(oldest)
	}
}

// removeElement removes an element from the cache and list
func (c *lruCache) removeElement(element *list.Element) {
	c.lruList.Remove(element)
	entry := element.Value.(*cacheEntry)
	delete(c.cache, entry.key)
}
