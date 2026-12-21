package main

import (
	"bufio"
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoginPromptsOmittedWhenStdinIsPipe(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()

	orig := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = orig })

	var out bytes.Buffer
	promptOnTerminal(&out, "Email: ")
	promptOnTerminal(&out, "Password: ")
	assert.Empty(t, out.String())
}

func TestReadPasswordFromPipe(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = r.Close() }()

	_, err = w.WriteString("s3cret\n")
	require.NoError(t, err)
	require.NoError(t, w.Close())

	var prompt bytes.Buffer
	got, err := readPassword(bufio.NewReader(r), int(r.Fd()), &prompt)
	require.NoError(t, err)
	assert.Equal(t, "s3cret", got)
	assert.Empty(t, prompt.String())
}
