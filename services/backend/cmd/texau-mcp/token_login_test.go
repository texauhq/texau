package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLoginArgsForAPITokens(t *testing.T) {
	got, err := parseLoginArgs([]string{"--token"})
	require.NoError(t, err)
	assert.True(t, got.token)
	assert.Empty(t, got.tokenFile)

	got, err = parseLoginArgs([]string{"--token-file-in", "/tmp/t"})
	require.NoError(t, err)
	assert.True(t, got.token)
	assert.Equal(t, "/tmp/t", got.tokenFile)

	got, err = parseLoginArgs([]string{"--email", "a@b.c"})
	require.NoError(t, err)
	assert.False(t, got.token)
	assert.Equal(t, "a@b.c", got.email)

	secret := "txp_" + strings.Repeat("Z", 43)
	for _, args := range [][]string{{"--token", secret}, {"--token=" + secret}, {secret}, {"--token-file-in"}} {
		_, err := parseLoginArgs(args)
		require.Error(t, err, "%v", args)
		assert.NotContains(t, err.Error(), secret)
	}
	_, err = parseLoginArgs([]string{"--token", "txp_x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "texau-mcp login --token <")
	_, err = parseLoginArgs([]string{"--token", "--email", "a@b.c"})
	assert.Error(t, err)
}

func TestReadTokenInput(t *testing.T) {
	secret := "txp_" + strings.Repeat("Q", 43)
	got, err := readTokenFrom(bufio.NewReader(strings.NewReader(secret + "\r\n")))
	require.NoError(t, err)
	assert.Equal(t, secret, got)

	_, err = readTokenFrom(bufio.NewReader(strings.NewReader("")))
	assert.Error(t, err)

	path := filepath.Join(t.TempDir(), "tok")
	require.NoError(t, os.WriteFile(path, []byte(secret+"\n"), 0o600))
	got, err = readTokenFile(path, io.Discard)
	require.NoError(t, err)
	assert.Equal(t, secret, got)

	big := filepath.Join(t.TempDir(), "big")
	require.NoError(t, os.WriteFile(big, []byte(strings.Repeat("x", 10000)), 0o600))
	_, err = readTokenFile(big, io.Discard)
	assert.Error(t, err)

	_, err = readTokenFile(t.TempDir(), io.Discard)
	assert.Error(t, err)
}

// endless is a reader that never ends a line, and counts what it gave.
type endless struct{ n int }

func (e *endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'A'
	}
	e.n += len(p)
	return len(p), nil
}

// Review 5, m5-9: the pipe is read up to the limit only, and a source file others can read
// gets a warning.
func TestTokenInputIsBoundedAndWarnsAboutOpenFiles(t *testing.T) {
	src := &endless{}
	_, err := readTokenFrom(src)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too long")
	assert.LessOrEqual(t, src.n, 2*maxTokenInput+8192, "the input was read past the limit")

	if runtime.GOOS == "windows" {
		return
	}
	secret := "txp_" + strings.Repeat("Q", 43)
	path := filepath.Join(t.TempDir(), "tok")
	require.NoError(t, os.WriteFile(path, []byte(secret+"\n"), 0o644))
	var warn bytes.Buffer
	got, err := readTokenFile(path, &warn)
	require.NoError(t, err)
	assert.Equal(t, secret, got)
	assert.Contains(t, warn.String(), "other users")
	assert.NotContains(t, warn.String(), secret)

	require.NoError(t, os.Chmod(path, 0o600))
	warn.Reset()
	_, err = readTokenFile(path, &warn)
	require.NoError(t, err)
	assert.Empty(t, warn.String())
}
