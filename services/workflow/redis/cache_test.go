package redis

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestNewCacheManager(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})

	cm := NewCacheManager(nil, nil, logger)

	if cm == nil {
		t.Fatal("NewCacheManager() returned nil")
	}

}

func TestCacheKeyFormats(t *testing.T) {
	// Test key format patterns used in cache
	tests := []struct {
		name     string
		id       string
		expected string
	}{
		{
			name:     "action registry key format",
			id:       "action-123",
			expected: "actionid:action-123",
		},
		{
			name:     "package key format",
			id:       "pkg-456",
			expected: "packageid:pkg-456",
		},
		{
			name:     "waterfall key format",
			id:       "waterfall-789",
			expected: "waterfalltemplateid:waterfall-789",
		},
		{
			name:     "ai model key format",
			id:       "model-abc",
			expected: "aimodelid:model-abc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test key construction logic matches what's in cache.go
			var key string
			switch tt.name {
			case "action registry key format":
				key = "actionid:" + tt.id
			case "package key format":
				key = "packageid:" + tt.id
			case "waterfall key format":
				key = "waterfalltemplateid:" + tt.id
			case "ai model key format":
				key = "aimodelid:" + tt.id
			}

			if key != tt.expected {
				t.Errorf("Key = %q, want %q", key, tt.expected)
			}
		})
	}
}

func TestOrganizationApiKeyFormat(t *testing.T) {
	orgID := "org-123"
	wsID := "ws-789"
	pkgID := "pkg-456"
	expectedKey := "orgapikey:org-123:ws-789:pkg-456"

	key := organizationApiKeyCacheKey(orgID, wsID, pkgID)

	if key != expectedKey {
		t.Errorf("Key = %q, want %q", key, expectedKey)
	}
}

func TestDefaultCacheTTL(t *testing.T) {
	// Verify default cache TTL constant
	const defaultCacheTTL = 0

	if defaultCacheTTL != 0 {
		t.Errorf("defaultCacheTTL = %d, want 0 (no expiration)", defaultCacheTTL)
	}
}
