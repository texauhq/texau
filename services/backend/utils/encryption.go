package utils

import "github.com/texauhq/texau-v3-workflows/services/backend/pkg/fieldenc"

const (
	// EnvEncryptionKey is the active 32-byte AES-256 key used for new enc:v1: writes.
	EnvEncryptionKey = fieldenc.EnvEncryptionKey
	// EnvEncryptionKeyPrevious holds the previous 32-byte key(s) during key rotation.
	EnvEncryptionKeyPrevious = fieldenc.EnvEncryptionKeyPrevious
)

// KeyID returns a stable 8-hex-character identifier derived from an AES-256 key.
func KeyID(key string) string {
	return fieldenc.KeyID(key)
}

// Encrypt encrypts plaintext using AES-256-GCM and returns a versioned enc:v1:<keyId>:<base64> string.
// The key must be 32 bytes (AES-256).
func Encrypt(plaintext string, key string) (string, error) {
	return fieldenc.EncryptV1WithKey(plaintext, key)
}

// EncryptV1 encrypts plaintext using ENCRYPTION_KEY from the environment and emits enc:v1:<keyId>:<base64>.
func EncryptV1(plaintext string) (string, error) {
	return fieldenc.EncryptV1(plaintext)
}

// EncryptV1WithKey encrypts plaintext using the provided 32-byte key and emits enc:v1:<keyId>:<base64>.
func EncryptV1WithKey(plaintext string, key string) (string, error) {
	return fieldenc.EncryptV1WithKey(plaintext, key)
}

// Decrypt decrypts an "enc:v1:..." or legacy "enc:..." string back to plaintext using key
// (falling back to ENCRYPTION_KEY_PREVIOUS if set). Unprefixed values are returned as-is;
// callers requiring strict ciphertext enforcement must use DecryptStrict or DecryptStrictWithKeys.
func Decrypt(encrypted string, key string) (string, error) {
	return fieldenc.Decrypt(encrypted, key)
}

// DecryptStrict decrypts an "enc:v1:<keyId>:<base64>" or legacy "enc:<base64>" ciphertext using
// ENCRYPTION_KEY and ENCRYPTION_KEY_PREVIOUS from the environment. Unprefixed plaintext is rejected.
func DecryptStrict(ciphertext string) (string, error) {
	return fieldenc.DecryptStrict(ciphertext)
}

// DecryptStrictWithKeys decrypts an "enc:v1:<keyId>:<base64>" or legacy "enc:<base64>" ciphertext
// using primaryKey and optional previousKeys. Unprefixed plaintext is always rejected.
func DecryptStrictWithKeys(ciphertext string, primaryKey string, previousKeys ...string) (string, error) {
	return fieldenc.DecryptStrictWithKeys(ciphertext, primaryKey, previousKeys...)
}

// IsEncrypted checks if a string value is encrypted (has the "enc:" prefix, including "enc:v1:").
func IsEncrypted(value string) bool {
	return fieldenc.IsEncrypted(value)
}

// IsEncryptedWithCurrentKey reports whether value uses the enc:v1: format tagged with currentKey's KeyID.
func IsEncryptedWithCurrentKey(value string, currentKey string) bool {
	return fieldenc.IsEncryptedWithCurrentKey(value, currentKey)
}
