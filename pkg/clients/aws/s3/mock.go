package s3

import (
	"context"
	"fmt"
	"sync"
)

// MockClient is a mock implementation of the S3 Client for testing
type MockClient struct {
	mu sync.RWMutex

	// In-memory storage
	objects map[string][]byte

	// Errors to return for specific methods
	UploadError          error
	DownloadError        error
	DeleteError          error
	ExistsError          error
	GetPresignedURLError error

	// Tracking for assertions
	UploadedObjects  []UploadedObject
	DownloadedKeys   []string
	DeletedKeys      []string
	PresignedURLKeys []string
}

// UploadedObject represents an object that was uploaded through the mock
type UploadedObject struct {
	Key         string
	Data        []byte
	ContentType string
	Context     context.Context
}

// NewMockClient creates a new mock S3 client
func NewMockClient() *MockClient {
	return &MockClient{
		objects:          make(map[string][]byte),
		UploadedObjects:  make([]UploadedObject, 0),
		DownloadedKeys:   make([]string, 0),
		DeletedKeys:      make([]string, 0),
		PresignedURLKeys: make([]string, 0),
	}
}

// Upload uploads data to the mock storage
func (m *MockClient) Upload(ctx context.Context, key string, data []byte, contentType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.UploadError != nil {
		return m.UploadError
	}

	m.objects[key] = data
	m.UploadedObjects = append(m.UploadedObjects, UploadedObject{
		Key:         key,
		Data:        data,
		ContentType: contentType,
		Context:     ctx,
	})

	return nil
}

// Download downloads data from the mock storage
func (m *MockClient) Download(ctx context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.DownloadError != nil {
		return nil, m.DownloadError
	}

	data, exists := m.objects[key]
	if !exists {
		return nil, fmt.Errorf("object not found: %s", key)
	}

	m.DownloadedKeys = append(m.DownloadedKeys, key)
	return data, nil
}

// Delete deletes an object from the mock storage
func (m *MockClient) Delete(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.DeleteError != nil {
		return m.DeleteError
	}

	delete(m.objects, key)
	m.DeletedKeys = append(m.DeletedKeys, key)

	return nil
}

// Exists checks if an object exists in the mock storage
func (m *MockClient) Exists(ctx context.Context, key string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.ExistsError != nil {
		return false, m.ExistsError
	}

	_, exists := m.objects[key]
	return exists, nil
}

// GetPresignedURL generates a mock presigned URL
func (m *MockClient) GetPresignedURL(ctx context.Context, key string, expiration int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.GetPresignedURLError != nil {
		return "", m.GetPresignedURLError
	}

	m.PresignedURLKeys = append(m.PresignedURLKeys, key)
	return fmt.Sprintf("https://mock-s3.example.com/%s?expires=%d", key, expiration), nil
}

// Helper methods for testing

// Clear clears all data in the mock storage
func (m *MockClient) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects = make(map[string][]byte)
	m.UploadedObjects = make([]UploadedObject, 0)
	m.DownloadedKeys = make([]string, 0)
	m.DeletedKeys = make([]string, 0)
	m.PresignedURLKeys = make([]string, 0)
}

// SetUploadError sets the error to return from Upload
func (m *MockClient) SetUploadError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.UploadError = err
}

// SetDownloadError sets the error to return from Download
func (m *MockClient) SetDownloadError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DownloadError = err
}

// SetDeleteError sets the error to return from Delete
func (m *MockClient) SetDeleteError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DeleteError = err
}

// SetExistsError sets the error to return from Exists
func (m *MockClient) SetExistsError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ExistsError = err
}

// SetGetPresignedURLError sets the error to return from GetPresignedURL
func (m *MockClient) SetGetPresignedURLError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.GetPresignedURLError = err
}

// GetUploadedObjects returns all uploaded objects (for assertions)
func (m *MockClient) GetUploadedObjects() []UploadedObject {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.UploadedObjects
}

// GetDownloadedKeys returns all downloaded keys (for assertions)
func (m *MockClient) GetDownloadedKeys() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.DownloadedKeys
}

// GetDeletedKeys returns all deleted keys (for assertions)
func (m *MockClient) GetDeletedKeys() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.DeletedKeys
}

// GetPresignedURLKeys returns all keys for which presigned URLs were generated (for assertions)
func (m *MockClient) GetPresignedURLKeys() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.PresignedURLKeys
}

// GetAllKeys returns all keys in the mock storage (for assertions)
func (m *MockClient) GetAllKeys() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	keys := make([]string, 0, len(m.objects))
	for key := range m.objects {
		keys = append(keys, key)
	}
	return keys
}

// HasObject checks if an object exists (for assertions)
func (m *MockClient) HasObject(key string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	_, exists := m.objects[key]
	return exists
}

// GetObject retrieves an object directly (for assertions)
func (m *MockClient) GetObject(key string) ([]byte, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, exists := m.objects[key]
	return data, exists
}

var _ Client = (*MockClient)(nil)
