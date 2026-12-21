package clients

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An unset JWT_SECRET must stop startup. An empty default only fails later, when
// the OAuth resume signer reads the secret.
func TestLoadConfigRejectsEmptyJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")

	config, err := LoadConfig()

	require.Error(t, err)
	assert.Nil(t, config)
	assert.Contains(t, err.Error(), "JWT_SECRET")
}

// The published fallback must not boot. Anyone who has read the repository can
// sign a token with it.
func TestLoadConfigRejectsExampleJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "your-secret-key")

	config, err := LoadConfig()

	require.Error(t, err)
	assert.Nil(t, config)
	assert.Contains(t, err.Error(), "JWT_SECRET")
}

func TestLoadConfigAcceptsConfiguredJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "a-real-secret-that-is-not-the-example")
	t.Setenv("CLERK_ISSUER", "https://clerk.example.com")

	config, err := LoadConfig()

	require.NoError(t, err)
	assert.Equal(t, "a-real-secret-that-is-not-the-example", config.JWTSecret)
}
