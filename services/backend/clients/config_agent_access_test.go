package clients

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Agent access defaults to on unless explicitly disabled; plain-HTTP opt-in stays off unless switched on.
func TestLoadConfigAgentAccessFlags(t *testing.T) {
	t.Setenv("JWT_SECRET", "a-real-secret-that-is-not-the-example")
	t.Setenv("CLERK_ISSUER", "https://clerk.example.com")

	for _, tc := range []struct {
		enabled, allowHTTP         string
		wantEnabled, wantAllowHTTP bool
	}{
		{"", "", true, false},
		{"false", "", false, false},
		{"true", "", true, false},
		{"true", "true", true, true},
		{"yes-please", "maybe", false, false},
	} {
		t.Setenv("AGENT_ACCESS_ENABLED", tc.enabled)
		t.Setenv("AGENT_PERSONAL_TOKENS_ALLOW_HTTP", tc.allowHTTP)
		config, err := LoadConfig()
		require.NoError(t, err)
		assert.Equal(t, tc.wantEnabled, config.AgentAccessEnabled, "AGENT_ACCESS_ENABLED=%q", tc.enabled)
		assert.Equal(t, tc.wantAllowHTTP, config.AgentPersonalTokensAllowHTTP, "AGENT_PERSONAL_TOKENS_ALLOW_HTTP=%q", tc.allowHTTP)
	}
}
