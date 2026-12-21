package credstore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// sealedPrefix marks a value written before names were bound as associated data.
// Those rows still open. New writes use sealedPrefixV2 so a sealed value cannot
// be moved to another (secretName, keyName) pair.
const (
	sealedPrefix   = "cs1:"
	sealedPrefixV2 = "cs2:"
)

func aad(secretName, keyName string) []byte {
	return []byte(secretName + "\x00" + keyName)
}

func seal(key []byte, plaintext []byte, secretName, keyName string) (string, error) {
	block, err := aes256(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("credstore: gcm: %w", err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("credstore: nonce: %w", err)
	}
	ciphertext := aead.Seal(nil, nonce, plaintext, aad(secretName, keyName))
	blob := make([]byte, 0, len(nonce)+len(ciphertext))
	blob = append(blob, nonce...)
	blob = append(blob, ciphertext...)
	return sealedPrefixV2 + base64.StdEncoding.EncodeToString(blob), nil
}

func open(key []byte, sealed, secretName, keyName string) ([]byte, error) {
	switch {
	case strings.HasPrefix(sealed, sealedPrefixV2):
		return openPrefixed(key, sealed, sealedPrefixV2, aad(secretName, keyName))
	case strings.HasPrefix(sealed, sealedPrefix):
		// Legacy rows have no associated data. They still open; new writes do not use this prefix.
		return openPrefixed(key, sealed, sealedPrefix, nil)
	default:
		return nil, fmt.Errorf("credstore: value is not sealed")
	}
}

func openPrefixed(key []byte, sealed, prefix string, extra []byte) ([]byte, error) {
	block, err := aes256(key)
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, prefix))
	if err != nil {
		return nil, fmt.Errorf("credstore: decode sealed value: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("credstore: gcm: %w", err)
	}
	nonceSize := aead.NonceSize()
	if len(raw) < nonceSize {
		return nil, fmt.Errorf("credstore: sealed value is too short")
	}
	plain, err := aead.Open(nil, raw[:nonceSize], raw[nonceSize:], extra)
	if err != nil {
		return nil, fmt.Errorf("credstore: open: %w", err)
	}
	return plain, nil
}

func aes256(key []byte) (cipher.Block, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("credstore: encryption key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("credstore: aes: %w", err)
	}
	return block, nil
}

func encodeValue(v interface{}) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("credstore: marshal: %w", err)
	}
	return b, nil
}

func decodeValue(b []byte) (interface{}, error) {
	var v interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("credstore: unmarshal: %w", err)
	}
	return v, nil
}
