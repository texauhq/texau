package clients

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
)

type recordedUpdate struct {
	orgID   string
	keyName string
	value   interface{}
}

type fakeSecretStore struct {
	updates []recordedUpdate
	deleted []string
}

func (f *fakeSecretStore) Get(context.Context, string, string) (interface{}, error) {
	return nil, nil
}

func (f *fakeSecretStore) Update(_ context.Context, secretName, keyName string, value interface{}) error {
	f.updates = append(f.updates, recordedUpdate{orgID: secretName, keyName: keyName, value: value})
	return nil
}

func (f *fakeSecretStore) DeleteKey(_ context.Context, secretName, keyName string) error {
	f.deleted = append(f.deleted, secretName+"/"+keyName)
	return nil
}

func (f *fakeSecretStore) DeleteWorkspaceKeys(context.Context, string, string) error { return nil }

func (f *fakeSecretStore) DeleteSecret(context.Context, string, int64) error { return nil }

func (f *fakeSecretStore) List(context.Context, ...string) ([]secretsmanager.SecretMetadata, error) {
	return nil, nil
}

func TestSyncInstanceAIKeys(t *testing.T) {
	store := &fakeSecretStore{}
	n, err := SyncInstanceAIKeys(context.Background(), store, "org", "ws", map[string]string{
		"openai": "sk1",
		"gemini": "",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	require.Len(t, store.updates, 1)
	assert.Equal(t, "org", store.updates[0].orgID)
	assert.Equal(t, "ws/openai", store.updates[0].keyName)
	assert.Equal(t, "sk1", store.updates[0].value)
	assert.Equal(t, []string{"org/ws/gemini"}, store.deleted)
}

func TestSyncInstanceAIKeys_ClearsEnvKey(t *testing.T) {
	store := &fakeSecretStore{}
	n, err := SyncInstanceAIKeys(context.Background(), store, "org", "ws", map[string]string{
		"openai":    "",
		"anthropic": "sk-ant",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	require.Len(t, store.deleted, 1)
	assert.Equal(t, "org/ws/openai", store.deleted[0])
	assert.Equal(t, "ws/anthropic", store.updates[0].keyName)
}

func TestSyncInstanceAIKeys_MissingSystemIDs(t *testing.T) {
	store := &fakeSecretStore{}
	_, err := SyncInstanceAIKeys(context.Background(), store, "", "ws", map[string]string{"openai": "sk1"})
	require.Error(t, err)

	_, err = SyncInstanceAIKeys(context.Background(), store, "org", "", map[string]string{"openai": "sk1"})
	require.Error(t, err)

	n, err := SyncInstanceAIKeys(context.Background(), store, "", "", map[string]string{"gemini": ""})
	require.NoError(t, err)
	assert.Equal(t, 0, n)
	assert.Empty(t, store.updates)
}
