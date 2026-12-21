package clients

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Without an issuer every Clerk token is rejected, so the service must not boot.
func TestLoadConfigRejectsEmptyClerkIssuer(t *testing.T) {
	t.Setenv("AUTH_PROVIDER", "clerk")
	t.Setenv("JWT_SECRET", "a-real-secret-that-is-not-the-example")
	t.Setenv("CLERK_ISSUER", "")

	config, err := LoadConfig()

	require.Error(t, err)
	assert.Nil(t, config)
	assert.Contains(t, err.Error(), "CLERK_ISSUER")
}

// Clerk's iss claim has no trailing slash, so a pasted URL with one must still match.
func TestLoadConfigTrimsClerkIssuerTrailingSlash(t *testing.T) {
	t.Setenv("JWT_SECRET", "a-real-secret-that-is-not-the-example")
	t.Setenv("CLERK_ISSUER", " https://clerk.example.com/ ")

	config, err := LoadConfig()

	require.NoError(t, err)
	assert.Equal(t, "https://clerk.example.com", config.ClerkIssuer)
}

const localTestSecret = "0123456789abcdef0123456789abcdef"

func TestLoadConfig_ClerkModeRequiresIssuer(t *testing.T) {
	t.Setenv("AUTH_PROVIDER", "clerk")
	t.Setenv("CLERK_ISSUER", "")
	t.Setenv("JWT_SECRET", localTestSecret)
	t.Setenv("ENCRYPTION_KEY", localTestSecret)

	_, err := LoadConfig()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "CLERK_ISSUER")
}

func TestLoadConfig_LocalModeDoesNotRequireIssuer(t *testing.T) {
	t.Setenv("AUTH_PROVIDER", "local")
	t.Setenv("CLERK_ISSUER", "")
	t.Setenv("JWT_SECRET", localTestSecret)

	_, err := LoadConfig()

	require.NoError(t, err)
}

func TestLoadConfig_LocalModeRequiresLongSecret(t *testing.T) {
	t.Setenv("AUTH_PROVIDER", "local")
	t.Setenv("JWT_SECRET", localTestSecret[:31])

	_, err := LoadConfig()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least 32")
}

func TestLoadConfig_AllowSignupDefaultsTrue(t *testing.T) {
	t.Setenv("AUTH_PROVIDER", "local")
	t.Setenv("JWT_SECRET", localTestSecret)

	config, err := LoadConfig()

	require.NoError(t, err)
	assert.True(t, config.AllowSignup)
}

func TestLoadConfig_AllowSignupFalse(t *testing.T) {
	t.Setenv("AUTH_PROVIDER", "local")
	t.Setenv("JWT_SECRET", localTestSecret)
	t.Setenv("ALLOW_SIGNUP", "false")

	config, err := LoadConfig()

	require.NoError(t, err)
	assert.False(t, config.AllowSignup)
}
