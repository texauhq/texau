package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func encryptLegacyV0ForTest(t *testing.T, plaintext, key string) string {
	t.Helper()
	block, err := aes.NewCipher([]byte(key))
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)
	nonce := make([]byte, gcm.NonceSize())
	_, err = io.ReadFull(rand.Reader, nonce)
	require.NoError(t, err)
	ct := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return "enc:" + base64.StdEncoding.EncodeToString(ct)
}

func TestEncryptV1_RoundTrip(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	t.Setenv("ENCRYPTION_KEY", key)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")

	ct, err := EncryptV1("Bearer secret-token-123")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(ct, "enc:v1:"), "expected enc:v1: prefix, got %q", ct)

	parts := strings.SplitN(ct, ":", 4)
	require.Len(t, parts, 4)
	assert.Equal(t, "enc", parts[0])
	assert.Equal(t, "v1", parts[1])
	assert.NotEmpty(t, parts[2], "keyId must be non-empty")
	assert.Equal(t, KeyID(key), parts[2])
	_, err = base64.StdEncoding.DecodeString(parts[3])
	assert.NoError(t, err, "payload must be valid base64")

	pt, err := DecryptStrict(ct)
	require.NoError(t, err)
	assert.Equal(t, "Bearer secret-token-123", pt)
}

func TestDecryptStrict_PreviousKeyFallback(t *testing.T) {
	const oldKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const newKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	t.Setenv("ENCRYPTION_KEY", oldKey)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")
	ct, err := EncryptV1("Bearer rotated-secret")
	require.NoError(t, err)

	// Rotate to newKey without ENCRYPTION_KEY_PREVIOUS -> must fail.
	t.Setenv("ENCRYPTION_KEY", newKey)
	_, err = DecryptStrict(ct)
	require.Error(t, err)

	// With ENCRYPTION_KEY_PREVIOUS set to oldKey -> must decrypt.
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", oldKey)
	pt, err := DecryptStrict(ct)
	require.NoError(t, err)
	assert.Equal(t, "Bearer rotated-secret", pt)
}

func TestDecryptStrict_LegacyEncPrefixSupported(t *testing.T) {
	const oldKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const newKey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	legacy := encryptLegacyV0ForTest(t, "Bearer legacy-v0-secret", oldKey)

	// Decrypt via primary key.
	t.Setenv("ENCRYPTION_KEY", oldKey)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")
	pt, err := DecryptStrict(legacy)
	require.NoError(t, err)
	assert.Equal(t, "Bearer legacy-v0-secret", pt)

	// Decrypt via ENCRYPTION_KEY_PREVIOUS after rotation.
	t.Setenv("ENCRYPTION_KEY", newKey)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", oldKey)
	pt, err = DecryptStrict(legacy)
	require.NoError(t, err)
	assert.Equal(t, "Bearer legacy-v0-secret", pt)
}

func TestDecryptStrict_RejectsUnprefixedPlaintext(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	t.Setenv("ENCRYPTION_KEY", key)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")

	for _, input := range []string{
		"",
		"Bearer plain-secret",
		"{{11111111-1111-4111-8111-111111111111}}",
		"v1:abc:def",
	} {
		_, err := DecryptStrict(input)
		assert.Error(t, err, "unprefixed input %q must be rejected", input)
	}
}

func TestDecryptStrict_RejectsMalformedV1(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	t.Setenv("ENCRYPTION_KEY", key)
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")

	for _, input := range []string{
		"enc:v1:",
		"enc:v1:onlykey",
		"enc:v1::AAAA",
		"enc:v1:keyid:!!!not-base64!!!",
	} {
		_, err := DecryptStrict(input)
		assert.Error(t, err, "malformed input %q must be rejected", input)
	}
}

func TestEncryptV1_InvalidKeyRejected(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY", "")
	_, err := EncryptV1("secret")
	assert.Error(t, err)

	t.Setenv("ENCRYPTION_KEY", "too-short")
	_, err = EncryptV1("secret")
	assert.Error(t, err)
}
