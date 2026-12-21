package credstore

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// migrationPath is applied to a fresh database when CREDSTORE_TEST_DSN is set.
// TestNewDBStore_BadKey does not use the database and always runs.
const migrationPath = "../../../db/migrations/0006_credential_secret.sql"

var (
	testDB  *gorm.DB
	testKey = strings.Repeat("0123456789abcdef", 2) // 32 bytes
)

func TestMain(m *testing.M) {
	var cleanup func()
	if dsn := os.Getenv("CREDSTORE_TEST_DSN"); dsn != "" {
		db, c, err := openFreshDatabase(dsn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "credstore: fresh database: %v\n", err)
			os.Exit(1)
		}
		testDB = db
		cleanup = c
	}
	code := m.Run()
	if cleanup != nil {
		cleanup()
	}
	os.Exit(code)
}

func openFreshDatabase(dsn string) (*gorm.DB, func(), error) {
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, nil, err
	}
	admin.SetMaxOpenConns(1)
	if err := admin.Ping(); err != nil {
		_ = admin.Close()
		return nil, nil, fmt.Errorf("ping admin: %w", err)
	}

	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		_ = admin.Close()
		return nil, nil, err
	}
	name := "credstore_" + hex.EncodeToString(nonce[:])

	if _, err := admin.Exec("CREATE DATABASE " + quoteIdent(name)); err != nil {
		_ = admin.Close()
		return nil, nil, fmt.Errorf("create fresh database %s: %w", name, err)
	}

	freshDSN, err := withDatabase(dsn, name)
	if err != nil {
		dropFresh(admin, name)
		_ = admin.Close()
		return nil, nil, err
	}
	db, err := gorm.Open(postgres.Open(freshDSN), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		dropFresh(admin, name)
		_ = admin.Close()
		return nil, nil, err
	}
	sqlBytes, err := os.ReadFile(migrationPath)
	if err != nil {
		closeDB(db)
		dropFresh(admin, name)
		_ = admin.Close()
		return nil, nil, fmt.Errorf("read %s: %w", migrationPath, err)
	}
	if err := db.Exec(string(sqlBytes)).Error; err != nil {
		closeDB(db)
		dropFresh(admin, name)
		_ = admin.Close()
		return nil, nil, fmt.Errorf("apply %s to fresh database: %w", migrationPath, err)
	}

	cleanup := func() {
		closeDB(db)
		dropFresh(admin, name)
		_ = admin.Close()
	}
	return db, cleanup, nil
}

func dropFresh(admin *sql.DB, name string) {
	_, _ = admin.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, name)
	_, _ = admin.Exec("DROP DATABASE IF EXISTS " + quoteIdent(name))
}

func closeDB(db *gorm.DB) {
	sqlDB, err := db.DB()
	if err == nil {
		_ = sqlDB.Close()
	}
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func withDatabase(dsn, name string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" {
		return "", fmt.Errorf("CREDSTORE_TEST_DSN must be a postgres URL, got %q", dsn)
	}
	u.Path = "/" + name
	return u.String(), nil
}

func testStore(t *testing.T) secretsmanager.Client {
	t.Helper()
	if os.Getenv("CREDSTORE_TEST_DSN") == "" {
		t.Skip("CREDSTORE_TEST_DSN not set")
	}
	if testDB == nil {
		t.Fatal("fresh database was not created")
	}
	s, err := NewDBStore(testDB, testKey)
	if err != nil {
		t.Fatalf("NewDBStore: %v", err)
	}
	return s
}

func TestDBStore_UpdateGet(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	secret := "upd-" + t.Name()

	if err := s.Update(ctx, secret, "ws/pkg", struct {
		APIKey string `json:"api_key"`
	}{APIKey: "sk-live"}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := s.Get(ctx, secret, "ws/pkg")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	m, ok := got.(map[string]interface{})
	if !ok {
		t.Fatalf("got %T, want map[string]interface{}", got)
	}
	if m["api_key"] != "sk-live" {
		t.Fatalf("api_key = %#v", m["api_key"])
	}

	if err := s.Update(ctx, secret, "ws/pkg", "replaced"); err != nil {
		t.Fatalf("Update replace: %v", err)
	}
	got, err = s.Get(ctx, secret, "ws/pkg")
	if err != nil {
		t.Fatalf("Get replaced: %v", err)
	}
	if got != "replaced" {
		t.Fatalf("got %#v, want replaced", got)
	}
}

func TestDBStore_GetMissing_ErrNotFound(t *testing.T) {
	s := testStore(t)
	_, err := s.Get(context.Background(), "org-1", "ws/missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if !strings.Contains(err.Error(), "org-1") || !strings.Contains(err.Error(), "ws/missing") {
		t.Fatalf("error should name the secret and key: %v", err)
	}
}

func TestDBStore_GetWholeSecret(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	secret := "whole-" + t.Name()

	_, err := s.Get(ctx, secret, "")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty secret: err = %v, want ErrNotFound", err)
	}

	if err := s.Update(ctx, secret, "a", "one"); err != nil {
		t.Fatalf("Update a: %v", err)
	}
	if err := s.Update(ctx, secret, "b", map[string]interface{}{"api_key": "k"}); err != nil {
		t.Fatalf("Update b: %v", err)
	}
	got, err := s.Get(ctx, secret, "")
	if err != nil {
		t.Fatalf("Get whole: %v", err)
	}
	m, ok := got.(map[string]interface{})
	if !ok {
		t.Fatalf("got %T, want map", got)
	}
	if m["a"] != "one" {
		t.Fatalf("a = %#v", m["a"])
	}
	inner, ok := m["b"].(map[string]interface{})
	if !ok || inner["api_key"] != "k" {
		t.Fatalf("b = %#v", m["b"])
	}

	if err := s.Update(ctx, secret, "", "not-a-map"); err == nil {
		t.Fatal("Update of a whole secret with a non-map value returned nil error")
	}
	if err := s.Update(ctx, secret, "", map[string]interface{}{"only": "left"}); err != nil {
		t.Fatalf("replace all: %v", err)
	}
	got, err = s.Get(ctx, secret, "")
	if err != nil {
		t.Fatalf("Get after replace: %v", err)
	}
	m, ok = got.(map[string]interface{})
	if !ok || len(m) != 1 || m["only"] != "left" {
		t.Fatalf("after replace: %#v", got)
	}
}

func TestDBStore_DeleteWorkspaceKeys(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	secret := "del-" + t.Name()
	for _, k := range []string{"ws1/a", "ws1/b", "ws10/a"} {
		if err := s.Update(ctx, secret, k, "v-"+k); err != nil {
			t.Fatalf("Update %s: %v", k, err)
		}
	}
	if err := s.DeleteWorkspaceKeys(ctx, secret, "ws1"); err != nil {
		t.Fatalf("DeleteWorkspaceKeys: %v", err)
	}
	for _, k := range []string{"ws1/a", "ws1/b"} {
		_, err := s.Get(ctx, secret, k)
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("Get %s: %v, want ErrNotFound", k, err)
		}
	}
	got, err := s.Get(ctx, secret, "ws10/a")
	if err != nil {
		t.Fatalf("Get ws10/a: %v", err)
	}
	if got != "v-ws10/a" {
		t.Fatalf("ws10/a = %#v", got)
	}

	// LIKE metacharacters in the workspace id must match literally, not as wildcards.
	for _, k := range []string{"w_s/a", "wXs/a", "100%/a", "100x/a"} {
		if err := s.Update(ctx, secret, k, "v-"+k); err != nil {
			t.Fatalf("Update %s: %v", k, err)
		}
	}
	if err := s.DeleteWorkspaceKeys(ctx, secret, "w_s"); err != nil {
		t.Fatalf("DeleteWorkspaceKeys underscore: %v", err)
	}
	if err := s.DeleteWorkspaceKeys(ctx, secret, "100%"); err != nil {
		t.Fatalf("DeleteWorkspaceKeys percent: %v", err)
	}
	for _, k := range []string{"w_s/a", "100%/a"} {
		if _, err := s.Get(ctx, secret, k); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Get %s: %v, want ErrNotFound", k, err)
		}
	}
	for _, k := range []string{"wXs/a", "100x/a"} {
		got, err := s.Get(ctx, secret, k)
		if err != nil || got != "v-"+k {
			t.Fatalf("neighbour %s = %v %#v", k, err, got)
		}
	}
}

func TestDBStore_ValueIsEncryptedAtRest(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	secret := "enc-" + t.Name()
	const plain = "plaintext-token-9f3a7c2e-do-not-leak"
	if err := s.Update(ctx, secret, "k", plain); err != nil {
		t.Fatalf("Update: %v", err)
	}
	var raws []string
	if err := testDB.WithContext(ctx).Raw(
		`SELECT "value" FROM public."CredentialSecret" WHERE "secretName" = ? AND "keyName" = ?`,
		secret, "k",
	).Scan(&raws).Error; err != nil {
		t.Fatalf("read raw value: %v", err)
	}
	if len(raws) != 1 {
		t.Fatalf("got %d rows, want 1", len(raws))
	}
	// New values are sealed as v2 (names bound as associated data), never as the legacy v1.
	if !strings.HasPrefix(raws[0], sealedPrefixV2) {
		t.Fatalf("value %q does not start with %s", raws[0], sealedPrefixV2)
	}
	if strings.HasPrefix(raws[0], sealedPrefix) {
		t.Fatalf("new value %q was written with the legacy prefix %s", raws[0], sealedPrefix)
	}
	if strings.Contains(raws[0], plain) {
		t.Fatalf("plaintext leaked into value column: %s", raws[0])
	}
	got, err := s.Get(ctx, secret, "k")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != plain {
		t.Fatalf("Get = %#v, want %q", got, plain)
	}
}

// Rows written before v2 carry the cs1: prefix and no associated data. They must still open.
func TestDBStore_LegacyV1RowStillReadable(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	secret := "legacy-" + t.Name()

	block, err := aes256([]byte(testKey))
	if err != nil {
		t.Fatalf("aes256: %v", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatalf("gcm: %v", err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("nonce: %v", err)
	}
	blob := append(append([]byte{}, nonce...), aead.Seal(nil, nonce, []byte(`"old-value"`), nil)...)
	legacy := sealedPrefix + base64.StdEncoding.EncodeToString(blob)
	if err := testDB.WithContext(ctx).Exec(
		`INSERT INTO public."CredentialSecret" ("secretName", "keyName", "value") VALUES (?, ?, ?)`,
		secret, "k", legacy,
	).Error; err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}
	got, err := s.Get(ctx, secret, "k")
	if err != nil {
		t.Fatalf("Get legacy row: %v", err)
	}
	if got != "old-value" {
		t.Fatalf("Get = %#v, want old-value", got)
	}

	// Rewriting it upgrades it to v2.
	if err := s.Update(ctx, secret, "k", "new-value"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	var raws []string
	if err := testDB.WithContext(ctx).Raw(
		`SELECT "value" FROM public."CredentialSecret" WHERE "secretName" = ? AND "keyName" = ?`, secret, "k",
	).Scan(&raws).Error; err != nil || len(raws) != 1 {
		t.Fatalf("read back: %v (%d rows)", err, len(raws))
	}
	if !strings.HasPrefix(raws[0], sealedPrefixV2) {
		t.Fatalf("rewritten value %q is not v2", raws[0])
	}
}

func TestNewDBStore_BadKey(t *testing.T) {
	for _, key := range []string{"", "short", strings.Repeat("k", 31), strings.Repeat("k", 33)} {
		_, err := NewDBStore(nil, key)
		if err == nil {
			t.Fatalf("NewDBStore(%d bytes) returned nil error", len(key))
		}
	}
}

func TestDBStore_ListDelete(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	org := "list-" + t.Name()
	other := "other-" + t.Name()
	if err := s.Update(ctx, org, "k", "v"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if err := s.Update(ctx, other, "k", "v"); err != nil {
		t.Fatalf("Update other: %v", err)
	}

	if err := s.DeleteKey(ctx, org, "missing"); err != nil {
		t.Fatalf("DeleteKey missing: %v", err)
	}
	if err := s.DeleteKey(ctx, org, "k"); err != nil {
		t.Fatalf("DeleteKey: %v", err)
	}
	if _, err := s.Get(ctx, org, "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after DeleteKey: %v", err)
	}

	if err := s.Update(ctx, org, "k", "v"); err != nil {
		t.Fatalf("Update again: %v", err)
	}
	listed, err := s.List(ctx, "list-")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed) != 1 || listed[0].Name != org || listed[0].LastChanged == nil || listed[0].LastChanged.IsZero() {
		t.Fatalf("List prefix = %+v", listed)
	}

	if err := s.DeleteSecret(ctx, org, 0); err != nil {
		t.Fatalf("DeleteSecret: %v", err)
	}
	if _, err := s.Get(ctx, org, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after DeleteSecret: %v", err)
	}
}
