package credstore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"gorm.io/gorm"
)

// ErrNotFound is returned when a secret has no keys, or a requested key is missing.
var ErrNotFound = errors.New("credstore: secret not found")

type dbStore struct {
	db  *gorm.DB
	key []byte
}

// NewDBStore returns a secretsmanager.Client backed by Postgres.
// encryptionKey is the raw AES-256 key and must be 32 bytes.
// The caller owns db; this store does not migrate the schema.
func NewDBStore(db *gorm.DB, encryptionKey string) (secretsmanager.Client, error) {
	if len(encryptionKey) != 32 {
		return nil, fmt.Errorf("credstore: encryption key must be 32 bytes, got %d", len(encryptionKey))
	}
	return &dbStore{db: db, key: []byte(encryptionKey)}, nil
}

var _ secretsmanager.Client = (*dbStore)(nil)

func (s *dbStore) Get(ctx context.Context, secretName string, keyName string) (interface{}, error) {
	if keyName == "" {
		var rows []struct {
			KeyName string
			Value   string
		}
		err := s.db.WithContext(ctx).Raw(
			`SELECT "keyName" AS key_name, "value" FROM public."CredentialSecret" WHERE "secretName" = ?`,
			secretName,
		).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("credstore: get secret %s: %w", secretName, err)
		}
		if len(rows) == 0 {
			return nil, ErrNotFound
		}
		out := make(map[string]interface{}, len(rows))
		for _, row := range rows {
			v, err := s.decode(row.Value, secretName, row.KeyName)
			if err != nil {
				return nil, fmt.Errorf("credstore: decode %s/%s: %w", secretName, row.KeyName, err)
			}
			out[row.KeyName] = v
		}
		return out, nil
	}

	var rows []struct {
		Value string
	}
	err := s.db.WithContext(ctx).Raw(
		`SELECT "value" FROM public."CredentialSecret" WHERE "secretName" = ? AND "keyName" = ?`,
		secretName, keyName,
	).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("credstore: get %s/%s: %w", secretName, keyName, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("credstore: key %s not found in secret %s: %w", keyName, secretName, ErrNotFound)
	}
	v, err := s.decode(rows[0].Value, secretName, keyName)
	if err != nil {
		return nil, fmt.Errorf("credstore: decode %s/%s: %w", secretName, keyName, err)
	}
	return v, nil
}

func (s *dbStore) Update(ctx context.Context, secretName string, keyName string, value interface{}) error {
	db := s.db.WithContext(ctx)
	if keyName != "" {
		return upsert(db, s.key, secretName, keyName, value)
	}
	m, ok := value.(map[string]interface{})
	if !ok {
		return fmt.Errorf("credstore: replacing secret %s requires map[string]interface{}, got %T", secretName, value)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			`DELETE FROM public."CredentialSecret" WHERE "secretName" = ?`,
			secretName,
		).Error; err != nil {
			return fmt.Errorf("credstore: replace secret %s: %w", secretName, err)
		}
		for k, v := range m {
			if err := upsert(tx, s.key, secretName, k, v); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *dbStore) DeleteKey(ctx context.Context, secretName string, keyName string) error {
	if keyName == "" {
		return fmt.Errorf("credstore: keyName cannot be empty for DeleteKey")
	}
	err := s.db.WithContext(ctx).Exec(
		`DELETE FROM public."CredentialSecret" WHERE "secretName" = ? AND "keyName" = ?`,
		secretName, keyName,
	).Error
	if err != nil {
		return fmt.Errorf("credstore: delete key %s/%s: %w", secretName, keyName, err)
	}
	return nil
}

func (s *dbStore) DeleteWorkspaceKeys(ctx context.Context, secretName string, workspaceID string) error {
	if workspaceID == "" {
		return fmt.Errorf("credstore: workspaceID cannot be empty")
	}
	err := s.db.WithContext(ctx).Exec(
		`DELETE FROM public."CredentialSecret" WHERE "secretName" = ? AND "keyName" LIKE ? ESCAPE E'\\'`,
		secretName, escapeLike(workspaceID)+"/%",
	).Error
	if err != nil {
		return fmt.Errorf("credstore: delete workspace keys %s/%s: %w", secretName, workspaceID, err)
	}
	return nil
}

func (s *dbStore) DeleteSecret(ctx context.Context, secretName string, _ int64) error {
	err := s.db.WithContext(ctx).Exec(
		`DELETE FROM public."CredentialSecret" WHERE "secretName" = ?`,
		secretName,
	).Error
	if err != nil {
		return fmt.Errorf("credstore: delete secret %s: %w", secretName, err)
	}
	return nil
}

func (s *dbStore) List(ctx context.Context, namePrefix ...string) ([]secretsmanager.SecretMetadata, error) {
	q := `SELECT "secretName" AS name, MAX("updatedAt") AS last_changed FROM public."CredentialSecret"`
	var args []interface{}
	if len(namePrefix) > 0 && namePrefix[0] != "" {
		q += ` WHERE "secretName" LIKE ? ESCAPE E'\\'`
		args = append(args, escapeLike(namePrefix[0])+"%")
	}
	q += ` GROUP BY "secretName" ORDER BY "secretName"`

	var rows []struct {
		Name        string
		LastChanged time.Time
	}
	if err := s.db.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("credstore: list: %w", err)
	}
	out := make([]secretsmanager.SecretMetadata, 0, len(rows))
	for _, row := range rows {
		changed := row.LastChanged
		out = append(out, secretsmanager.SecretMetadata{
			Name:        row.Name,
			LastChanged: &changed,
		})
	}
	return out, nil
}

func (s *dbStore) decode(sealed, secretName, keyName string) (interface{}, error) {
	plain, err := open(s.key, sealed, secretName, keyName)
	if err != nil {
		return nil, err
	}
	return decodeValue(plain)
}

func upsert(db *gorm.DB, key []byte, secretName, keyName string, value interface{}) error {
	raw, err := encodeValue(value)
	if err != nil {
		return fmt.Errorf("credstore: encode %s/%s: %w", secretName, keyName, err)
	}
	sealed, err := seal(key, raw, secretName, keyName)
	if err != nil {
		return fmt.Errorf("credstore: seal %s/%s: %w", secretName, keyName, err)
	}
	err = db.Exec(`
		INSERT INTO public."CredentialSecret" ("secretName", "keyName", "value")
		VALUES (?, ?, ?)
		ON CONFLICT ("secretName", "keyName") DO UPDATE
		SET "value" = EXCLUDED."value", "updatedAt" = now()`,
		secretName, keyName, sealed,
	).Error
	if err != nil {
		return fmt.Errorf("credstore: upsert %s/%s: %w", secretName, keyName, err)
	}
	return nil
}

// escapeLike escapes \, % and _ so they match literally under LIKE ... ESCAPE '\'.
func escapeLike(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '%', '_':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
