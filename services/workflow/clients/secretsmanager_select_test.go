package clients

import (
	"fmt"
	"io"
	"log"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestNewSecretsManager_DBStoreWhenConfigured(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=invalid"}), &gorm.Config{DisableAutomaticPing: true})
	require.NoError(t, err)

	cfg := &entities.Config{
		Features:      edition.Defaults(edition.OSS),
		EncryptionKey: "0123456789abcdef0123456789abcdef",
	}
	c, err := NewSecretsManager(cfg, NewLogger(&entities.Config{LogLevel: "error"}), nil, db)
	require.NoError(t, err)
	assert.Contains(t, fmt.Sprintf("%T", c), "credstore")
}

func TestNewSecretsManager_HostedUsesAWS(t *testing.T) {
	cfg := &entities.Config{Features: edition.Defaults(edition.Hosted)}
	c, err := NewSecretsManager(cfg, NewLogger(&entities.Config{LogLevel: "error"}), nil, nil)
	require.NoError(t, err)
	assert.Contains(t, fmt.Sprintf("%T", c), "secretsmanager")
}

func TestLoadConfig_SystemIDsPreferred(t *testing.T) {
	silenceConfigLogs(t)
	t.Setenv("SYSTEM_ORGANIZATION_ID", "sys-org")
	t.Setenv("SYSTEM_WORKSPACE_ID", "sys-ws")
	t.Setenv("TEXAU_ORGANIZATION_ID", "texau-org")
	t.Setenv("TEXAU_WORKSPACE_ID", "texau-ws")

	cfg, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "sys-org", cfg.TexauOrganizationID)
	assert.Equal(t, "sys-ws", cfg.TexauWorkspaceID)

	t.Setenv("SYSTEM_ORGANIZATION_ID", "")
	t.Setenv("SYSTEM_WORKSPACE_ID", "")

	cfg, err = LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "texau-org", cfg.TexauOrganizationID)
	assert.Equal(t, "texau-ws", cfg.TexauWorkspaceID)
}

// An empty SYSTEM_* var must not mask TEXAU_*, same as the var being unset.
func TestLoadConfig_SystemIDsEmptySameAsUnset(t *testing.T) {
	silenceConfigLogs(t)
	t.Setenv("TEXAU_ORGANIZATION_ID", "texau-org")
	t.Setenv("TEXAU_WORKSPACE_ID", "texau-ws")
	// Snapshot first so t.Setenv restores the parent value after Unsetenv.
	t.Setenv("SYSTEM_ORGANIZATION_ID", "")
	t.Setenv("SYSTEM_WORKSPACE_ID", "")
	require.NoError(t, os.Unsetenv("SYSTEM_ORGANIZATION_ID"))
	require.NoError(t, os.Unsetenv("SYSTEM_WORKSPACE_ID"))
	unset, err := LoadConfig()
	require.NoError(t, err)

	t.Setenv("SYSTEM_ORGANIZATION_ID", "")
	t.Setenv("SYSTEM_WORKSPACE_ID", "")
	empty, err := LoadConfig()
	require.NoError(t, err)

	assert.Equal(t, unset.TexauOrganizationID, empty.TexauOrganizationID)
	assert.Equal(t, unset.TexauWorkspaceID, empty.TexauWorkspaceID)
	assert.Equal(t, "texau-org", empty.TexauOrganizationID)
	assert.Equal(t, "texau-ws", empty.TexauWorkspaceID)
}

func TestLoadConfig_HostedQueueAndRedisDefaults(t *testing.T) {
	silenceConfigLogs(t)
	t.Setenv("RABBITMQ_QUEUE", "")
	t.Setenv("REDIS_PASSWORD", "")

	t.Setenv("EDITION", "oss")
	oss, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "table.run.queue", oss.RabbitMQWorkflowQueue)
	assert.Equal(t, "", oss.RedisPassword)
}

// LoadConfig logs dispatcher settings with the standard logger. Discard that for these tests.
func silenceConfigLogs(t *testing.T) {
	t.Helper()
	prev := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(prev) })
}
