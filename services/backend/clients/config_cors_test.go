package clients

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadConfig_CORSAllowedHeadersIncludesIdempotencyKey(t *testing.T) {
	t.Setenv("AUTH_PROVIDER", "clerk")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("CLERK_ISSUER", "https://clerk.example.com")
	t.Setenv("CORS_ALLOWED_HEADERS", "")

	cfg, err := LoadConfig()
	require.NoError(t, err)
	require.Contains(t, cfg.CORSAllowedHeaders, "Idempotency-Key")
}
