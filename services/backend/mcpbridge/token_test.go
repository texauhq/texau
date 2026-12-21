package mcpbridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenSaveLoadRoundTripMode(t *testing.T) {
	dir := t.TempDir()
	store := TokenStore{Path: filepath.Join(dir, "texau", "token")}

	require.NoError(t, store.Save("session-token", "http://localhost:8080/api/v1"))

	got, err := store.Load()
	require.NoError(t, err)
	assert.Equal(t, "session-token", got)

	info, err := os.Stat(store.Path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	dirInfo, err := os.Stat(filepath.Dir(store.Path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
}

func TestTokenLoadMissing(t *testing.T) {
	store := TokenStore{Path: filepath.Join(t.TempDir(), "missing")}
	_, err := store.Load()
	assert.ErrorIs(t, err, ErrNoToken)
}

func TestTokenLoadInsecureMode(t *testing.T) {
	dir := t.TempDir()
	store := TokenStore{Path: filepath.Join(dir, "token")}
	require.NoError(t, store.Save("session-token", "http://localhost:8080/api/v1"))
	require.NoError(t, os.Chmod(store.Path, 0o644))

	_, err := store.Load()
	assert.ErrorIs(t, err, ErrInsecureTokenFile)
}

func TestTokenLoadTrimsWhitespace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(path, []byte("  session-token  \n"), 0o600))

	got, err := TokenStore{Path: path}.Load()
	require.NoError(t, err)
	assert.Equal(t, "session-token", got)
}

func TestTokenLoadEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(path, nil, 0o600))

	_, err := TokenStore{Path: path}.Load()
	assert.ErrorIs(t, err, ErrNoToken)
}

func TestTokenDeleteTwice(t *testing.T) {
	dir := t.TempDir()
	store := TokenStore{Path: filepath.Join(dir, "token")}
	require.NoError(t, store.Save("session-token", "http://localhost:8080/api/v1"))
	require.NoError(t, store.Delete())
	require.NoError(t, store.Delete())

	_, err := os.Stat(store.Path)
	assert.True(t, os.IsNotExist(err))
}
