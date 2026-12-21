package lrucache

import (
	"container/list"
	"sync"
)

// Cache represents an LRU cache interface
type Cache interface {
	Get(key string) (interface{}, bool)
	Set(key string, value interface{})
	Delete(key string)
	Clear()
	Len() int
}

// cache implements the Cache interface
type cache struct {
	capacity int
	mu       sync.RWMutex
	items    map[string]*list.Element
	lruList  *list.List
}

// entry represents a cache entry
type entry struct {
	key   string
	value interface{}
}

// NewCache creates a new LRU cache with the given capacity
func NewCache(capacity int) Cache {
	if capacity <= 0 {
		capacity = 1000 // default capacity
	}
	return &cache{
		capacity: capacity,
		items:    make(map[string]*list.Element),
		lruList:  list.New(),
	}
}

// Get retrieves a value from the cache
func (c *cache) Get(key string) (interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, exists := c.items[key]; exists {
		// Move to front (most recently used)
		c.lruList.MoveToFront(elem)
		return elem.Value.(*entry).value, true
	}
	return nil, false
}

// Set adds or updates a value in the cache
func (c *cache) Set(key string, value interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// If key exists, update and move to front
	if elem, exists := c.items[key]; exists {
		c.lruList.MoveToFront(elem)
		elem.Value.(*entry).value = value
		return
	}

	// Add new entry
	elem := c.lruList.PushFront(&entry{key: key, value: value})
	c.items[key] = elem

	// Evict oldest if over capacity
	if c.lruList.Len() > c.capacity {
		c.evictOldest()
	}
}

// Delete removes a value from the cache
func (c *cache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, exists := c.items[key]; exists {
		c.removeElement(elem)
	}
}

// Clear removes all entries from the cache
func (c *cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[string]*list.Element)
	c.lruList = list.New()
}

// Len returns the number of items in the cache
func (c *cache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lruList.Len()
}

// evictOldest removes the least recently used item
func (c *cache) evictOldest() {
	elem := c.lruList.Back()
	if elem != nil {
		c.removeElement(elem)
	}
}

// removeElement removes an element from the cache
func (c *cache) removeElement(elem *list.Element) {
	c.lruList.Remove(elem)
	delete(c.items, elem.Value.(*entry).key)
}
