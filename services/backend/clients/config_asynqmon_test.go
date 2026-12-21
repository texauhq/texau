package clients

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The queue monitoring UI must stay off unless it is explicitly switched on.
func TestLoadConfigAsynqmonDisabledByDefault(t *testing.T) {
	t.Setenv("JWT_SECRET", "a-real-secret-that-is-not-the-example")
	t.Setenv("CLERK_ISSUER", "https://clerk.example.com")
	t.Setenv("ENABLE_ASYNQMON", "")

	config, err := LoadConfig()
	require.NoError(t, err)

	assert.False(t, config.EnableAsynqmon, "ENABLE_ASYNQMON must default to false")
}

func TestLoadConfigAsynqmonEnabledByEnv(t *testing.T) {
	t.Setenv("JWT_SECRET", "a-real-secret-that-is-not-the-example")
	t.Setenv("CLERK_ISSUER", "https://clerk.example.com")
	t.Setenv("ENABLE_ASYNQMON", "true")

	config, err := LoadConfig()
	require.NoError(t, err)

	assert.True(t, config.EnableAsynqmon, "ENABLE_ASYNQMON=true must enable the queue monitoring UI")
}

func TestLoadConfigCellHistoryRetention(t *testing.T) {
	t.Setenv("JWT_SECRET", "a-real-secret-that-is-not-the-example")
	t.Setenv("CLERK_ISSUER", "https://clerk.example.com")

	for _, tc := range []struct {
		value string
		want  int
	}{{"", 90}, {"30", 30}, {"0", 0}} {
		t.Setenv("CELL_HISTORY_RETENTION_DAYS", tc.value)
		config, err := LoadConfig()
		require.NoError(t, err, tc.value)
		assert.Equal(t, tc.want, config.CellHistoryRetentionDays, "CELL_HISTORY_RETENTION_DAYS=%q", tc.value)
	}

	for _, bad := range []string{"-1", "abc"} {
		t.Setenv("CELL_HISTORY_RETENTION_DAYS", bad)
		_, err := LoadConfig()
		assert.Error(t, err, "CELL_HISTORY_RETENTION_DAYS=%q must be rejected", bad)
	}
}
