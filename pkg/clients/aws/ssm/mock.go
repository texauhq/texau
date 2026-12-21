package ssm

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// MockClient is a mock implementation of the SSM Client for testing
type MockClient struct {
	mu sync.RWMutex

	// In-memory storage
	parameters map[string]string

	// Errors to return for specific methods
	GetParameterError        error
	PutParameterError        error
	DeleteParameterError     error
	GetCrmCredentialsError   error
	StoreCrmCredentialsError error

	// Tracking for assertions
	GetParameterCalls        []string
	PutParameterCalls        []PutParameterCall
	DeleteParameterCalls     []string
	GetCrmCredentialsCalls   []string
	StoreCrmCredentialsCalls []StoreCrmCredentialsCall
}

// PutParameterCall represents a call to PutParameter
type PutParameterCall struct {
	Name      string
	Value     string
	Overwrite bool
	Context   context.Context
}

// StoreCrmCredentialsCall represents a call to StoreCrmCredentials
type StoreCrmCredentialsCall struct {
	Path        string
	Credentials *CrmCredentials
	Context     context.Context
}

// NewMockClient creates a new mock SSM client
func NewMockClient() *MockClient {
	return &MockClient{
		parameters:               make(map[string]string),
		GetParameterCalls:        make([]string, 0),
		PutParameterCalls:        make([]PutParameterCall, 0),
		DeleteParameterCalls:     make([]string, 0),
		GetCrmCredentialsCalls:   make([]string, 0),
		StoreCrmCredentialsCalls: make([]StoreCrmCredentialsCall, 0),
	}
}

// GetParameter retrieves a parameter from the mock storage
func (m *MockClient) GetParameter(ctx context.Context, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.GetParameterError != nil {
		return "", m.GetParameterError
	}

	m.GetParameterCalls = append(m.GetParameterCalls, name)

	value, exists := m.parameters[name]
	if !exists {
		return "", fmt.Errorf("parameter not found: %s", name)
	}

	return value, nil
}

// PutParameter stores a parameter in the mock storage
func (m *MockClient) PutParameter(ctx context.Context, name string, value string, overwrite bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.PutParameterError != nil {
		return m.PutParameterError
	}

	m.PutParameterCalls = append(m.PutParameterCalls, PutParameterCall{
		Name:      name,
		Value:     value,
		Overwrite: overwrite,
		Context:   ctx,
	})

	if !overwrite {
		if _, exists := m.parameters[name]; exists {
			return fmt.Errorf("parameter already exists: %s", name)
		}
	}

	m.parameters[name] = value
	return nil
}

// DeleteParameter removes a parameter from the mock storage
func (m *MockClient) DeleteParameter(ctx context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.DeleteParameterError != nil {
		return m.DeleteParameterError
	}

	m.DeleteParameterCalls = append(m.DeleteParameterCalls, name)
	delete(m.parameters, name)

	return nil
}

// GetCrmCredentials retrieves CRM credentials from the mock storage
func (m *MockClient) GetCrmCredentials(ctx context.Context, path string) (*CrmCredentials, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.GetCrmCredentialsError != nil {
		return nil, m.GetCrmCredentialsError
	}

	m.GetCrmCredentialsCalls = append(m.GetCrmCredentialsCalls, path)

	value, exists := m.parameters[path]
	if !exists {
		return nil, fmt.Errorf("credentials not found: %s", path)
	}

	var creds CrmCredentials
	if err := json.Unmarshal([]byte(value), &creds); err != nil {
		// Treat as plain string API key
		creds.APIKey = value
	}

	return &creds, nil
}

// StoreCrmCredentials stores CRM credentials in the mock storage
func (m *MockClient) StoreCrmCredentials(ctx context.Context, path string, creds *CrmCredentials) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.StoreCrmCredentialsError != nil {
		return m.StoreCrmCredentialsError
	}

	m.StoreCrmCredentialsCalls = append(m.StoreCrmCredentialsCalls, StoreCrmCredentialsCall{
		Path:        path,
		Credentials: creds,
		Context:     ctx,
	})

	data, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("failed to marshal credentials: %w", err)
	}

	m.parameters[path] = string(data)
	return nil
}

// BuildCrmSecretPath builds the SSM path for CRM credentials
func (m *MockClient) BuildCrmSecretPath(workspaceID, provider string) string {
	return fmt.Sprintf("/%s/%s", workspaceID, provider)
}

// Helper methods for testing

// Clear clears all data in the mock storage
func (m *MockClient) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.parameters = make(map[string]string)
	m.GetParameterCalls = make([]string, 0)
	m.PutParameterCalls = make([]PutParameterCall, 0)
	m.DeleteParameterCalls = make([]string, 0)
	m.GetCrmCredentialsCalls = make([]string, 0)
	m.StoreCrmCredentialsCalls = make([]StoreCrmCredentialsCall, 0)
}

// SetGetParameterError sets the error to return from GetParameter
func (m *MockClient) SetGetParameterError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.GetParameterError = err
}

// SetPutParameterError sets the error to return from PutParameter
func (m *MockClient) SetPutParameterError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.PutParameterError = err
}

// SetDeleteParameterError sets the error to return from DeleteParameter
func (m *MockClient) SetDeleteParameterError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DeleteParameterError = err
}

// SetGetCrmCredentialsError sets the error to return from GetCrmCredentials
func (m *MockClient) SetGetCrmCredentialsError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.GetCrmCredentialsError = err
}

// SetStoreCrmCredentialsError sets the error to return from StoreCrmCredentials
func (m *MockClient) SetStoreCrmCredentialsError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.StoreCrmCredentialsError = err
}

// GetGetParameterCalls returns all GetParameter calls (for assertions)
func (m *MockClient) GetGetParameterCalls() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.GetParameterCalls
}

// GetPutParameterCalls returns all PutParameter calls (for assertions)
func (m *MockClient) GetPutParameterCalls() []PutParameterCall {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.PutParameterCalls
}

// GetDeleteParameterCalls returns all DeleteParameter calls (for assertions)
func (m *MockClient) GetDeleteParameterCalls() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.DeleteParameterCalls
}

// GetGetCrmCredentialsCalls returns all GetCrmCredentials calls (for assertions)
func (m *MockClient) GetGetCrmCredentialsCalls() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.GetCrmCredentialsCalls
}

// GetStoreCrmCredentialsCalls returns all StoreCrmCredentials calls (for assertions)
func (m *MockClient) GetStoreCrmCredentialsCalls() []StoreCrmCredentialsCall {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.StoreCrmCredentialsCalls
}

// GetAllParameters returns all parameters in the mock storage (for assertions)
func (m *MockClient) GetAllParameters() map[string]string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	params := make(map[string]string)
	for k, v := range m.parameters {
		params[k] = v
	}
	return params
}

// HasParameter checks if a parameter exists (for assertions)
func (m *MockClient) HasParameter(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	_, exists := m.parameters[name]
	return exists
}

// GetParameterValue retrieves a parameter value directly (for assertions)
func (m *MockClient) GetParameterValue(name string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	value, exists := m.parameters[name]
	return value, exists
}

// SetParameter sets a parameter directly (for test setup)
func (m *MockClient) SetParameter(name, value string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.parameters[name] = value
}

var _ Client = (*MockClient)(nil)
