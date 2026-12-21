package credstore

import (
	"bytes"
	"crypto/cipher"
	"encoding/base64"
	"strings"
	"testing"
)

func TestSealOpen_RoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte("k"), 32)
	plain := []byte("crm-token")
	sealed, err := seal(key, plain, "org", "ws/openai")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if !strings.HasPrefix(sealed, sealedPrefixV2) {
		t.Fatalf("sealed %q missing prefix %s", sealed, sealedPrefixV2)
	}
	got, err := open(key, sealed, "org", "ws/openai")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("got %q, want %q", got, plain)
	}
	if _, err := open(key, sealed, "org", "ws/other"); err == nil {
		t.Fatal("sealed value opened under a different key name")
	}
}

func TestOpen_LegacyCS1StillOpens(t *testing.T) {
	key := bytes.Repeat([]byte("k"), 32)
	block, err := aes256(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := bytes.Repeat([]byte("n"), aead.NonceSize())
	blob := append(append([]byte{}, nonce...), aead.Seal(nil, nonce, []byte("legacy"), nil)...)
	sealed := sealedPrefix + base64.StdEncoding.EncodeToString(blob)
	got, err := open(key, sealed, "moved", "elsewhere")
	if err != nil {
		t.Fatalf("legacy cs1 must still open: %v", err)
	}
	if string(got) != "legacy" {
		t.Fatalf("got %q", got)
	}
}

func TestOpen_WrongKey(t *testing.T) {
	key := bytes.Repeat([]byte("a"), 32)
	other := bytes.Repeat([]byte("b"), 32)
	sealed, err := seal(key, []byte("hello"), "org", "k")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := open(other, sealed, "org", "k"); err == nil {
		t.Fatal("expected error opening with the wrong key")
	}
}

func TestOpen_Tampered(t *testing.T) {
	key := bytes.Repeat([]byte("k"), 32)
	sealed, err := seal(key, []byte("hello"), "org", "k")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, sealedPrefixV2))
	if err != nil {
		t.Fatalf("decode sealed: %v", err)
	}
	raw[len(raw)-1] ^= 0xff
	tampered := sealedPrefixV2 + base64.StdEncoding.EncodeToString(raw)
	if _, err := open(key, tampered, "org", "k"); err == nil {
		t.Fatal("expected error opening a tampered value")
	}
}

func TestSeal_NonceUnique(t *testing.T) {
	key := bytes.Repeat([]byte("k"), 32)
	a, err := seal(key, []byte("same"), "org", "k")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	b, err := seal(key, []byte("same"), "org", "k")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if a == b {
		t.Fatal("two seals of the same plaintext were identical")
	}
}

func TestDecodeValue_StringAndStruct(t *testing.T) {
	b, err := encodeValue("k")
	if err != nil {
		t.Fatalf("encodeValue: %v", err)
	}
	v, err := decodeValue(b)
	if err != nil {
		t.Fatalf("decodeValue: %v", err)
	}
	if v != "k" {
		t.Fatalf("string: got %#v, want \"k\"", v)
	}

	b, err = encodeValue(struct {
		APIKey string `json:"api_key"`
	}{APIKey: "sk"})
	if err != nil {
		t.Fatalf("encodeValue struct: %v", err)
	}
	v, err = decodeValue(b)
	if err != nil {
		t.Fatalf("decodeValue struct: %v", err)
	}
	m, ok := v.(map[string]interface{})
	if !ok {
		t.Fatalf("struct came back %T, want map[string]interface{}", v)
	}
	if m["api_key"] != "sk" {
		t.Fatalf("api_key = %#v", m["api_key"])
	}
}
