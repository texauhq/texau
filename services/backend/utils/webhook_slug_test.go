package utils

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUUIDToSlug(t *testing.T) {
	id := "01933e4e-8f2a-7890-a456-123456789012"

	slug := UUIDToSlug(id)
	assert.True(t, strings.HasPrefix(slug, WebhookSlugPrefix))
	assert.Greater(t, len(slug), len(WebhookSlugPrefix))

	// Idempotent on an existing slug
	assert.Equal(t, slug, UUIDToSlug(slug))

	// Invalid input yields an empty slug
	assert.Empty(t, UUIDToSlug(""))
	assert.Empty(t, UUIDToSlug("not-a-uuid"))
}

func TestSlugToUUID_RoundTrip(t *testing.T) {
	for i := 0; i < 100; i++ {
		original := uuid.Must(uuid.NewV7()).String()

		got, err := SlugToUUID(UUIDToSlug(original))
		require.NoError(t, err)
		assert.Equal(t, original, got)
	}
}

func TestSlugToUUID_AcceptsPlainUUID(t *testing.T) {
	id := "01933e4e-8f2a-7890-a456-123456789012"

	got, err := SlugToUUID(id)
	require.NoError(t, err)
	assert.Equal(t, id, got)
}

func TestSlugToUUID_InvalidInputs(t *testing.T) {
	tests := map[string]string{
		"empty string":         "",
		"no prefix":            "2VfUX67ZC9SiF8cV9xHDPF",
		"wrong prefix":         "wk_2VfUX67ZC9SiF8cV9xHDPF",
		"just prefix":          "wh_",
		"invalid base58":       "wh_0OIl",
		"wrong decoded length": "wh_2VfU",
	}

	for name, slug := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := SlugToUUID(slug)
			assert.Error(t, err)
		})
	}
}
