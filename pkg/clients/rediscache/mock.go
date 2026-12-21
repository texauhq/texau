package rediscache

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// MockClient is a mock implementation of the Redis Client for testing
type MockClient struct {
	mu sync.RWMutex

	// In-memory storage
	data map[string]mockValue

	// Errors to return for specific methods
	GetError    error
	SetError    error
	DelError    error
	ExistsError error
}

type mockValue struct {
	value      string
	expiration time.Time
}

// NewMockClient creates a new mock Redis client
func NewMockClient() *MockClient {
	return &MockClient{
		data: make(map[string]mockValue),
	}
}

// Get retrieves a value from the mock storage
func (m *MockClient) Get(ctx context.Context, key string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.GetError != nil {
		return "", m.GetError
	}

	val, exists := m.data[key]
	if !exists {
		return "", nil // Cache miss
	}

	// Check if expired
	if !val.expiration.IsZero() && time.Now().After(val.expiration) {
		return "", nil // Expired
	}

	return val.value, nil
}

// Set stores a value in the mock storage
func (m *MockClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.SetError != nil {
		return m.SetError
	}

	var exp time.Time
	if expiration > 0 {
		exp = time.Now().Add(expiration)
	}

	m.data[key] = mockValue{
		value:      value,
		expiration: exp,
	}

	return nil
}

// Del deletes keys from the mock storage
func (m *MockClient) Del(ctx context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.DelError != nil {
		return m.DelError
	}

	for _, key := range keys {
		delete(m.data, key)
	}

	return nil
}

// Exists checks if keys exist in the mock storage
func (m *MockClient) Exists(ctx context.Context, keys ...string) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.ExistsError != nil {
		return 0, m.ExistsError
	}

	var count int64
	for _, key := range keys {
		if val, exists := m.data[key]; exists {
			// Check if not expired
			if val.expiration.IsZero() || time.Now().Before(val.expiration) {
				count++
			}
		}
	}

	return count, nil
}

// Close closes the mock client (no-op)
func (m *MockClient) Close() error {
	return nil
}

// GetRawClient returns nil for mock (not applicable)
func (m *MockClient) GetRawClient() *redis.Client {
	return nil
}

// Helper methods for testing

// Clear clears all data in the mock storage
func (m *MockClient) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = make(map[string]mockValue)
}

// SetGetError sets the error to return from Get
func (m *MockClient) SetGetError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.GetError = err
}

// SetSetError sets the error to return from Set
func (m *MockClient) SetSetError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.SetError = err
}

// SetDelError sets the error to return from Del
func (m *MockClient) SetDelError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DelError = err
}

// SetExistsError sets the error to return from Exists
func (m *MockClient) SetExistsError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ExistsError = err
}

// GetAllKeys returns all keys in the mock storage (for assertions)
func (m *MockClient) GetAllKeys() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	keys := make([]string, 0, len(m.data))
	for key := range m.data {
		keys = append(keys, key)
	}
	return keys
}

// HasKey checks if a key exists (for assertions)
func (m *MockClient) HasKey(key string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	val, exists := m.data[key]
	if !exists {
		return false
	}

	// Check if not expired
	if !val.expiration.IsZero() && time.Now().After(val.expiration) {
		return false
	}

	return true
}

// GetValue retrieves a value directly (for assertions, bypasses expiration check)
func (m *MockClient) GetValue(key string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	val, exists := m.data[key]
	return val.value, exists
}

var _ Client = (*MockClient)(nil)
