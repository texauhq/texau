package utils

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/mr-tron/base58"
)

// WebhookSlugPrefix is the prefix of public webhook endpoint slugs.
const WebhookSlugPrefix = "wh_"

// UUIDToSlug converts a UUID string to a URL-safe base58 slug with "wh_" prefix.
// If the input is already a slug (starts with "wh_"), it is returned unchanged (idempotent).
// If the input is not a valid UUID and not already a slug, it returns an empty string.
// Example: "01933e4e-8f2a-7890-a456-123456789012" -> "wh_CHKyGrtudUbDzGvzxqhAR"
func UUIDToSlug(id string) string {
	if strings.HasPrefix(id, WebhookSlugPrefix) {
		return id
	}

	parsed, err := uuid.Parse(id)
	if err != nil {
		return ""
	}

	return WebhookSlugPrefix + base58.Encode(parsed[:])
}

// SlugToUUID resolves a webhook endpoint identifier to its UUID string.
// It accepts either a "wh_" slug or a plain UUID.
// Example: "wh_CHKyGrtudUbDzGvzxqhAR" -> "01933e4e-8f2a-7890-a456-123456789012"
func SlugToUUID(identifier string) (string, error) {
	if parsed, err := uuid.Parse(identifier); err == nil {
		return parsed.String(), nil
	}

	if !strings.HasPrefix(identifier, WebhookSlugPrefix) || len(identifier) == len(WebhookSlugPrefix) {
		return "", fmt.Errorf("invalid webhook slug: must start with %q", WebhookSlugPrefix)
	}

	decoded, err := base58.Decode(strings.TrimPrefix(identifier, WebhookSlugPrefix))
	if err != nil {
		return "", fmt.Errorf("failed to decode webhook slug: %w", err)
	}

	id, err := uuid.FromBytes(decoded)
	if err != nil {
		return "", fmt.Errorf("invalid webhook slug: %w", err)
	}

	return id.String(), nil
}
