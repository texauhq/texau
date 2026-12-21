package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// Test helper functions that don't require complex setup

func TestDeduplicateURLs(t *testing.T) {
	s := &service{}

	tests := []struct {
		name     string
		input    []string
		expected int
	}{
		{
			name:     "No duplicates",
			input:    []string{"https://example.com/1", "https://example.com/2", "https://example.com/3"},
			expected: 3,
		},
		{
			name:     "With duplicates",
			input:    []string{"https://example.com/1", "https://example.com/1", "https://example.com/2"},
			expected: 2,
		},
		{
			name:     "All duplicates",
			input:    []string{"https://example.com", "https://example.com", "https://example.com"},
			expected: 1,
		},
		{
			name:     "Empty list",
			input:    []string{},
			expected: 0,
		},
		{
			name:     "Single URL",
			input:    []string{"https://example.com"},
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := s.deduplicateURLs(tt.input)
			assert.Equal(t, tt.expected, len(result))

			// Verify no duplicates
			seen := make(map[string]bool)
			for _, url := range result {
				assert.False(t, seen[url])
				seen[url] = true
			}
		})
	}
}

func TestGetLastPathSegment(t *testing.T) {
	s := &service{}

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"Simple path", "/path/to/file", "file"},
		{"Trailing slash", "/path/to/folder/", "folder"},
		{"Root path", "/", ""},
		{"Empty", "", ""},
		{"Single segment", "/file", "file"},
		{"No leading slash", "path/to/file", "file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := s.getLastPathSegment(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGuessNameFromUsername(t *testing.T) {
	s := &service{}

	tests := []struct {
		name     string
		username string
		expected string
	}{
		{"Dot separator", "john.doe", "John Doe"},
		{"Underscore", "jane_smith", "Jane Smith"},
		{"Hyphen", "bob-wilson", "Bob Wilson"},
		{"Single name", "alice", "Alice"},
		{"All caps", "JOHN.DOE", "JOHN DOE"},
		{"With numbers", "john.doe123", "John Doe"},
		{"Empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := s.guessNameFromUsername(tt.username)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIdentifyEmailProvider(t *testing.T) {
	s := &service{}

	tests := []struct {
		domain   string
		expected string
	}{
		{"gmail.com", "Gmail"},
		{"hotmail.com", "Hotmail/Outlook"},
		{"outlook.com", "Hotmail/Outlook"},
		{"yahoo.com", "Yahoo"},
		{"icloud.com", "iCloud"},
		{"protonmail.com", "Proton Mail"},
		{"yandex.com", "Yandex"},
		{"example.com", "Other"},
	}

	for _, tt := range tests {
		t.Run(tt.domain, func(t *testing.T) {
			result := s.identifyEmailProvider(tt.domain)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsGmailDomain(t *testing.T) {
	s := &service{}

	assert.True(t, s.isGmailDomain("gmail.com"))
	assert.True(t, s.isGmailDomain("googlemail.com"))
	assert.False(t, s.isGmailDomain("hotmail.com"))
	assert.False(t, s.isGmailDomain(""))
}

func TestIsHotmailDomain(t *testing.T) {
	s := &service{}

	assert.True(t, s.isHotmailDomain("hotmail.com"))
	assert.True(t, s.isHotmailDomain("outlook.com"))
	assert.True(t, s.isHotmailDomain("live.com"))
	assert.False(t, s.isHotmailDomain("gmail.com"))
}

func TestIsYahooDomain(t *testing.T) {
	s := &service{}

	assert.True(t, s.isYahooDomain("yahoo.com"))
	assert.True(t, s.isYahooDomain("ymail.com"))
	assert.True(t, s.isYahooDomain("yahoo.co.uk"))
	assert.False(t, s.isYahooDomain("gmail.com"))
}

func TestIsICloudDomain(t *testing.T) {
	s := &service{}

	assert.True(t, s.isICloudDomain("icloud.com"))
	assert.True(t, s.isICloudDomain("me.com"))
	assert.True(t, s.isICloudDomain("mac.com"))
	assert.False(t, s.isICloudDomain("gmail.com"))
}

func TestIsProtonDomain(t *testing.T) {
	s := &service{}

	assert.True(t, s.isProtonDomain("protonmail.com"))
	assert.True(t, s.isProtonDomain("proton.me"))
	assert.True(t, s.isProtonDomain("pm.me"))
	assert.False(t, s.isProtonDomain("gmail.com"))
}

func TestIsYandexDomain(t *testing.T) {
	s := &service{}

	assert.True(t, s.isYandexDomain("yandex.com"))
	assert.True(t, s.isYandexDomain("yandex.ru"))
	assert.True(t, s.isYandexDomain("ya.ru"))
	assert.False(t, s.isYandexDomain("gmail.com"))
}

func TestIsPersonalEmail(t *testing.T) {
	s := &service{}

	assert.True(t, s.isPersonalEmail("ltdmail.io"))
	assert.True(t, s.isPersonalEmail("mailinator.com"))
	assert.True(t, s.isPersonalEmail("aol.com"))
	assert.False(t, s.isPersonalEmail("acme.com"))
	assert.False(t, s.isPersonalEmail("texau.com"))
}

func TestIdentifyEmailType_PublicDomains(t *testing.T) {
	s := &service{}
	ctx := context.Background()

	resp, err := s.IdentifyEmailType(ctx, &requests.IdentifyEmailTypeRequest{
		Email: "texautomate@ltdmail.io",
	})
	require.NoError(t, err)
	assert.Equal(t, "ltdmail.io", resp.Domain)
	assert.True(t, resp.IsLikelyPersonal)
	assert.False(t, resp.IsLikelyCompany)

	isPersonal, domain := s.classifyEmailDomain(ctx, "texau.t5@ltdmail.io")
	assert.True(t, isPersonal)
	assert.Equal(t, "ltdmail.io", domain)

	// Uppercase input should still be normalized and treated as personal
	isPersonalUpper, domainUpper := s.classifyEmailDomain(ctx, "User@LTDMAIL.IO")
	assert.True(t, isPersonalUpper)
	assert.Equal(t, "LTDMAIL.IO", domainUpper)

	// Company domain should remain non-personal
	isPersonalCompany, companyDomain := s.classifyEmailDomain(ctx, "founder@acme.io")
	assert.False(t, isPersonalCompany)
	assert.Equal(t, "acme.io", companyDomain)
}

func TestIsOnlyTLD(t *testing.T) {
	s := &service{}

	assert.True(t, s.isOnlyTLD("com"))
	assert.True(t, s.isOnlyTLD("org"))
	assert.False(t, s.isOnlyTLD("example.com"))
	assert.False(t, s.isOnlyTLD(""))
}

func TestGetRootDomain(t *testing.T) {
	s := &service{}

	tests := []struct {
		hostname string
		expected string
	}{
		{"example.com", "example.com"},
		{"www.example.com", "example.com"},
		{"mail.server.example.com", "example.com"},
		{"example.co.uk", "example.co.uk"},
		{"www.example.co.uk", "example.co.uk"},
		{"localhost", "localhost"},
	}

	for _, tt := range tests {
		t.Run(tt.hostname, func(t *testing.T) {
			result := s.getRootDomain(tt.hostname)
			assert.Equal(t, tt.expected, result)
		})
	}
}
