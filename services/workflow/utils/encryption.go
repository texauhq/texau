package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	encryptedPrefix   = "enc:"
	encryptedV1Prefix = "enc:v1:"

	// EnvEncryptionKey is the active 32-byte AES-256 key used for new enc:v1: writes.
	EnvEncryptionKey = "ENCRYPTION_KEY"
	// EnvEncryptionKeyPrevious holds the previous 32-byte key(s) during key rotation.
	EnvEncryptionKeyPrevious = "ENCRYPTION_KEY_PREVIOUS"
)

// KeyID returns a stable 8-hex-character identifier derived from an AES-256 key.
// Used in enc:v1:<keyId>:<base64> so key rotation can detect which key encrypted a value.
func KeyID(key string) string {
	if key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:4])
}

// Encrypt encrypts plaintext using AES-256-GCM and returns a versioned enc:v1:<keyId>:<base64> string.
// The key must be 32 bytes (AES-256).
func Encrypt(plaintext string, key string) (string, error) {
	return EncryptV1WithKey(plaintext, key)
}

// EncryptV1 encrypts plaintext using ENCRYPTION_KEY from the environment and emits enc:v1:<keyId>:<base64>.
func EncryptV1(plaintext string) (string, error) {
	return EncryptV1WithKey(plaintext, os.Getenv(EnvEncryptionKey))
}

// EncryptV1WithKey encrypts plaintext using the provided 32-byte key and emits enc:v1:<keyId>:<base64>.
func EncryptV1WithKey(plaintext string, key string) (string, error) {
	if len(key) != 32 {
		return "", fmt.Errorf("encryption key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encryptedV1Prefix + KeyID(key) + ":" + base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt decrypts an "enc:v1:..." or legacy "enc:..." string back to plaintext using key
// (falling back to ENCRYPTION_KEY_PREVIOUS if set). Unprefixed values are returned as-is;
// callers requiring strict ciphertext enforcement must use DecryptStrict or DecryptStrictWithKeys.
func Decrypt(encrypted string, key string) (string, error) {
	if !strings.HasPrefix(encrypted, encryptedPrefix) {
		return encrypted, nil // not encrypted, return as-is
	}
	return DecryptStrictWithKeys(encrypted, key, os.Getenv(EnvEncryptionKeyPrevious))
}

// DecryptStrict decrypts an "enc:v1:<keyId>:<base64>" or legacy "enc:<base64>" ciphertext using
// ENCRYPTION_KEY and ENCRYPTION_KEY_PREVIOUS from the environment. Unprefixed plaintext is rejected.
func DecryptStrict(ciphertext string) (string, error) {
	return DecryptStrictWithKeys(ciphertext, os.Getenv(EnvEncryptionKey), os.Getenv(EnvEncryptionKeyPrevious))
}

// DecryptStrictWithKeys decrypts an "enc:v1:<keyId>:<base64>" or legacy "enc:<base64>" ciphertext
// using primaryKey and optional previousKeys. Unprefixed plaintext is always rejected.
func DecryptStrictWithKeys(ciphertext string, primaryKey string, previousKeys ...string) (string, error) {
	if !strings.HasPrefix(ciphertext, encryptedPrefix) {
		return "", fmt.Errorf("ciphertext missing required %q prefix", encryptedPrefix)
	}

	candidates := collectCandidateKeys(primaryKey, previousKeys...)
	if len(candidates) == 0 {
		return "", fmt.Errorf("no valid 32-byte encryption key configured")
	}

	if strings.HasPrefix(ciphertext, encryptedV1Prefix) {
		rest := strings.TrimPrefix(ciphertext, encryptedV1Prefix)
		parts := strings.SplitN(rest, ":", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return "", fmt.Errorf("malformed enc:v1 ciphertext")
		}
		keyID, encoded := parts[0], parts[1]
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return "", fmt.Errorf("failed to decode base64: %w", err)
		}
		ordered := orderKeysByID(candidates, keyID)
		var lastErr error
		for _, k := range ordered {
			pt, decErr := decryptGCM(data, k)
			if decErr == nil {
				return pt, nil
			}
			lastErr = decErr
		}
		return "", lastErr
	}

	// Legacy unversioned "enc:<base64>" format.
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, encryptedPrefix))
	if err != nil {
		return "", fmt.Errorf("failed to decode base64: %w", err)
	}
	var lastErr error
	for _, k := range candidates {
		pt, decErr := decryptGCM(data, k)
		if decErr == nil {
			return pt, nil
		}
		lastErr = decErr
	}
	return "", lastErr
}

// IsEncrypted checks if a string value is encrypted (has the "enc:" prefix, including "enc:v1:").
func IsEncrypted(value string) bool {
	return strings.HasPrefix(value, encryptedPrefix)
}

// IsEncryptedWithCurrentKey reports whether value uses the enc:v1: format tagged with currentKey's KeyID.
func IsEncryptedWithCurrentKey(value string, currentKey string) bool {
	if len(currentKey) != 32 {
		return false
	}
	return strings.HasPrefix(value, encryptedV1Prefix+KeyID(currentKey)+":")
}

func collectCandidateKeys(primaryKey string, previousKeys ...string) []string {
	var out []string
	seen := make(map[string]struct{})
	addKey := func(k string) {
		if len(k) != 32 {
			return
		}
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}

	addKey(primaryKey)
	for _, raw := range previousKeys {
		if raw == "" {
			continue
		}
		if len(raw) == 32 {
			addKey(raw)
			continue
		}
		if strings.Contains(raw, ",") {
			for _, part := range strings.Split(raw, ",") {
				addKey(strings.TrimSpace(part))
			}
		}
	}
	return out
}

func orderKeysByID(candidates []string, keyID string) []string {
	matched := make([]string, 0, len(candidates))
	others := make([]string, 0, len(candidates))
	for _, k := range candidates {
		if KeyID(k) == keyID {
			matched = append(matched, k)
		} else {
			others = append(others, k)
		}
	}
	return append(matched, others...)
}

func decryptGCM(data []byte, key string) (string, error) {
	if len(key) != 32 {
		return "", fmt.Errorf("encryption key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}
	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, data[:nonceSize], data[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}
	return string(plaintext), nil
}
