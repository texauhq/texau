// Package keyrotation provides idempotent, concurrency-safe backfill of unprefixed secrets
// and AES-256-GCM key rotation across TableColumn and WebhookConfig records.
package keyrotation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/fieldenc"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	foldHTTPEndpoint = columncfg.Fold("http_endpoint")
	foldHeaders      = columncfg.Fold("headers")
	foldAuth         = columncfg.Fold("auth")
)

// RotateFieldStats tracks per-field encryption/rotation outcomes.
type RotateFieldStats struct {
	BackfilledPlaintext int
	RotatedCiphertext   int
	SkippedCurrent      int
	SkippedEncrypted    int
}

func (s *RotateFieldStats) add(other RotateFieldStats) {
	s.BackfilledPlaintext += other.BackfilledPlaintext
	s.RotatedCiphertext += other.RotatedCiphertext
	s.SkippedCurrent += other.SkippedCurrent
	s.SkippedEncrypted += other.SkippedEncrypted
}

// RotateSummary summarizes a key-rotation / backfill run.
type RotateSummary struct {
	ColumnsScanned  int
	ColumnsUpdated  int
	WebhooksScanned int
	WebhooksUpdated int
	Fields          RotateFieldStats
	DryRun          bool
}

// RotateOptions configures RunKeyRotation.
type RotateOptions struct {
	CurrentKey   string
	PreviousKeys []string
	BatchSize    int
	DryRun       bool
	// BackfillOnly encrypts unprefixed plaintext secrets under CurrentKey and leaves
	// already-encrypted (enc:/enc:v1:) ciphertexts untouched.
	BackfillOnly bool
}

func rotateSecretValue(val string, opts RotateOptions) (changed bool, updated string, stats RotateFieldStats, err error) {
	if val == "" {
		return false, val, stats, nil
	}
	if opts.BackfillOnly {
		if fieldenc.IsEncrypted(val) {
			if fieldenc.IsEncryptedWithCurrentKey(val, opts.CurrentKey) {
				stats.SkippedCurrent = 1
			} else {
				stats.SkippedEncrypted = 1
			}
			return false, val, stats, nil
		}
		enc, encErr := fieldenc.EncryptV1WithKey(val, opts.CurrentKey)
		if encErr != nil {
			return false, "", stats, encErr
		}
		stats.BackfilledPlaintext = 1
		return true, enc, stats, nil
	}
	if fieldenc.IsEncryptedWithCurrentKey(val, opts.CurrentKey) {
		if _, decErr := fieldenc.DecryptStrictWithKeys(val, opts.CurrentKey); decErr != nil {
			return false, "", stats, fmt.Errorf("failed to verify enc:v1 value tagged with current keyId: %w", decErr)
		}
		stats.SkippedCurrent = 1
		return false, val, stats, nil
	}
	if fieldenc.IsEncrypted(val) {
		pt, decErr := fieldenc.DecryptStrictWithKeys(val, opts.CurrentKey, opts.PreviousKeys...)
		if decErr != nil {
			return false, "", stats, fmt.Errorf("failed to decrypt existing ciphertext: %w", decErr)
		}
		enc, encErr := fieldenc.EncryptV1WithKey(pt, opts.CurrentKey)
		if encErr != nil {
			return false, "", stats, encErr
		}
		stats.RotatedCiphertext = 1
		return true, enc, stats, nil
	}
	enc, encErr := fieldenc.EncryptV1WithKey(val, opts.CurrentKey)
	if encErr != nil {
		return false, "", stats, encErr
	}
	stats.BackfilledPlaintext = 1
	return true, enc, stats, nil
}

func decodeJSONObjectWithNumbers(raw []byte) (map[string]interface{}, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]interface{}
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("value is not a JSON object")
	}
	return m, nil
}

// unmarshalJSONObject parses a jsonb column payload into a map, handling legacy JSON-string-encoded objects.
// Uses json.Decoder.UseNumber() so >2^53 integers are preserved without float64 rounding.
func unmarshalJSONObject(raw []byte) (map[string]interface{}, bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false, nil
	}
	if m, err := decodeJSONObjectWithNumbers(raw); err == nil {
		return m, false, nil
	}
	var inner string
	if err := json.Unmarshal(raw, &inner); err == nil && inner != "" {
		if m, err := decodeJSONObjectWithNumbers([]byte(inner)); err == nil {
			return m, true, nil
		}
	}
	return nil, false, fmt.Errorf("value is not a JSON object")
}

func rotateJSONObject(raw []byte, mutate func(cfg map[string]interface{}) (bool, RotateFieldStats, error)) (bool, []byte, RotateFieldStats, error) {
	var stats RotateFieldStats
	cfg, wasStringWrapped, err := unmarshalJSONObject(raw)
	if err != nil || cfg == nil {
		return false, nil, stats, err
	}

	changed, stats, err := mutate(cfg)
	if err != nil || !changed {
		return false, nil, stats, err
	}

	outBytes, err := json.Marshal(cfg)
	if err != nil {
		return false, nil, stats, err
	}
	if wasStringWrapped {
		wrapped, err := json.Marshal(string(outBytes))
		if err != nil {
			return false, nil, stats, err
		}
		outBytes = wrapped
	}
	return true, outBytes, stats, nil
}

// RotateProcessorConfigHeaders encrypts any plaintext http_endpoint.headers (including {{uuid}})
// and re-encrypts legacy enc: / rotated enc:v1: header values under currentKey.
func RotateProcessorConfigHeaders(raw []byte, currentKey string, previousKeys ...string) (bool, []byte, RotateFieldStats, error) {
	return rotateProcessorConfigHeadersWithOptions(raw, RotateOptions{
		CurrentKey:   currentKey,
		PreviousKeys: previousKeys,
	})
}

func rotateProcessorConfigHeadersWithOptions(raw []byte, opts RotateOptions) (bool, []byte, RotateFieldStats, error) {
	return rotateJSONObject(raw, func(cfg map[string]interface{}) (bool, RotateFieldStats, error) {
		var stats RotateFieldStats
		changed := false
		for k, v := range cfg {
			if columncfg.Fold(k) != foldHTTPEndpoint {
				continue
			}
			ep, ok := v.(map[string]interface{})
			if !ok || ep == nil {
				continue
			}
			for hk, hv := range ep {
				if columncfg.Fold(hk) != foldHeaders {
					continue
				}
				headers, ok := hv.(map[string]interface{})
				if !ok || headers == nil {
					continue
				}
				for hName, hVal := range headers {
					vStr, ok := hVal.(string)
					if !ok || vStr == "" {
						continue
					}
					fieldChanged, nextVal, fStats, rotErr := rotateSecretValue(vStr, opts)
					if rotErr != nil {
						return false, stats, fmt.Errorf("header %q: %w", hName, rotErr)
					}
					stats.add(fStats)
					if fieldChanged {
						headers[hName] = nextVal
						changed = true
					}
				}
			}
		}
		return changed, stats, nil
	})
}

// RotateOutConfigAuth encrypts/rotates outConfig.auth.secret when present.
func RotateOutConfigAuth(raw []byte, currentKey string, previousKeys ...string) (bool, []byte, RotateFieldStats, error) {
	return rotateOutConfigAuthWithOptions(raw, RotateOptions{
		CurrentKey:   currentKey,
		PreviousKeys: previousKeys,
	})
}

func rotateOutConfigAuthWithOptions(raw []byte, opts RotateOptions) (bool, []byte, RotateFieldStats, error) {
	return rotateJSONObject(raw, func(cfg map[string]interface{}) (bool, RotateFieldStats, error) {
		var stats RotateFieldStats
		changed := false
		for k, v := range cfg {
			if columncfg.Fold(k) != foldAuth {
				continue
			}
			authMap, ok := v.(map[string]interface{})
			if !ok || authMap == nil {
				continue
			}
			secret, ok := authMap["secret"].(string)
			if !ok || secret == "" {
				continue
			}
			fieldChanged, nextVal, fStats, rotErr := rotateSecretValue(secret, opts)
			if rotErr != nil {
				return false, stats, fmt.Errorf("outConfig.auth.secret: %w", rotErr)
			}
			stats.add(fStats)
			if fieldChanged {
				authMap["secret"] = nextVal
				changed = true
			}
		}
		return changed, stats, nil
	})
}

// RotateWebhookAuth encrypts/rotates WebhookConfig.Auth["secret"] when present.
func RotateWebhookAuth(auth models.Base64JSONB, currentKey string, previousKeys ...string) (bool, models.Base64JSONB, RotateFieldStats, error) {
	return rotateWebhookAuthWithOptions(auth, RotateOptions{
		CurrentKey:   currentKey,
		PreviousKeys: previousKeys,
	})
}

func rotateWebhookAuthWithOptions(auth models.Base64JSONB, opts RotateOptions) (bool, models.Base64JSONB, RotateFieldStats, error) {
	var stats RotateFieldStats
	if len(auth) == 0 {
		return false, nil, stats, nil
	}
	secret, ok := auth["secret"].(string)
	if !ok || secret == "" {
		return false, nil, stats, nil
	}
	fieldChanged, nextVal, fStats, err := rotateSecretValue(secret, opts)
	if err != nil {
		return false, nil, stats, fmt.Errorf("webhook.auth.secret: %w", err)
	}
	stats.add(fStats)
	if !fieldChanged {
		return false, nil, stats, nil
	}
	cloned := make(models.Base64JSONB, len(auth))
	for k, v := range auth {
		cloned[k] = v
	}
	cloned["secret"] = nextVal
	return true, cloned, stats, nil
}

type columnRow struct {
	ID              string `gorm:"column:id"`
	ProcessorConfig []byte `gorm:"column:processorConfig"`
	OutConfig       []byte `gorm:"column:outConfig"`
}

type webhookRow struct {
	ID   string             `gorm:"column:id"`
	Auth models.Base64JSONB `gorm:"column:auth;type:jsonb"`
}

// RunKeyRotation backfills plaintext http_endpoint.headers / auth secrets and rotates legacy enc:
// or older enc:v1: ciphertexts to the current ENCRYPTION_KEY across TableColumn and WebhookConfig.
func RunKeyRotation(ctx context.Context, db *gorm.DB, opts RotateOptions) (RotateSummary, error) {
	summary := RotateSummary{DryRun: opts.DryRun}
	if len(opts.CurrentKey) != 32 {
		return summary, fmt.Errorf("ENCRYPTION_KEY must be exactly 32 bytes, got %d", len(opts.CurrentKey))
	}
	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = 500
	}

	if err := rotateTableColumns(ctx, db, opts, batchSize, &summary); err != nil {
		return summary, err
	}
	if err := rotateWebhooks(ctx, db, opts, batchSize, &summary); err != nil {
		return summary, err
	}
	return summary, nil
}

func computeColumnUpdates(row columnRow, opts RotateOptions) (map[string]interface{}, RotateFieldStats, error) {
	var stats RotateFieldStats
	updates := make(map[string]interface{})
	if len(row.ProcessorConfig) > 0 {
		changed, nextRaw, fStats, rotErr := rotateProcessorConfigHeadersWithOptions(row.ProcessorConfig, opts)
		if rotErr != nil {
			return nil, stats, fmt.Errorf("TableColumn %s processorConfig: %w", row.ID, rotErr)
		}
		stats.add(fStats)
		if changed {
			updates["processorConfig"] = gorm.Expr("?::jsonb", string(nextRaw))
		}
	}
	if len(row.OutConfig) > 0 {
		changed, nextRaw, fStats, rotErr := rotateOutConfigAuthWithOptions(row.OutConfig, opts)
		if rotErr != nil {
			return nil, stats, fmt.Errorf("TableColumn %s outConfig: %w", row.ID, rotErr)
		}
		stats.add(fStats)
		if changed {
			updates["outConfig"] = gorm.Expr("?::jsonb", string(nextRaw))
		}
	}
	return updates, stats, nil
}

func computeWebhookUpdates(row webhookRow, opts RotateOptions) (map[string]interface{}, RotateFieldStats, error) {
	changed, nextAuth, fStats, rotErr := rotateWebhookAuthWithOptions(row.Auth, opts)
	if rotErr != nil {
		return nil, fStats, fmt.Errorf("WebhookConfig %s: %w", row.ID, rotErr)
	}
	if !changed {
		return nil, fStats, nil
	}
	authBytes, err := json.Marshal(nextAuth)
	if err != nil {
		return nil, fStats, fmt.Errorf("marshal WebhookConfig %s auth: %w", row.ID, err)
	}
	return map[string]interface{}{
		"auth": gorm.Expr("?::jsonb", string(authBytes)),
	}, fStats, nil
}

func processBatches[R any](
	ctx context.Context,
	db *gorm.DB,
	batchSize int,
	dryRun bool,
	fetchBatch func(lastID string) ([]R, error),
	rowID func(R) string,
	lockRow func(tx *gorm.DB, id string) (R, bool, error),
	computeUpdates func(R) (map[string]interface{}, RotateFieldStats, error),
	applyUpdates func(tx *gorm.DB, id string, updates map[string]interface{}) error,
) (scanned int, updated int, stats RotateFieldStats, err error) {
	lastID := ""
	for {
		rows, fetchErr := fetchBatch(lastID)
		if fetchErr != nil {
			return scanned, updated, stats, fetchErr
		}
		if len(rows) == 0 {
			return scanned, updated, stats, nil
		}
		lastID = rowID(rows[len(rows)-1])

		if dryRun {
			for _, row := range rows {
				scanned++
				updates, fStats, compErr := computeUpdates(row)
				if compErr != nil {
					return scanned, updated, stats, compErr
				}
				stats.add(fStats)
				if len(updates) > 0 {
					updated++
				}
			}
			if len(rows) < batchSize {
				return scanned, updated, stats, nil
			}
			continue
		}

		var candidateIDs []string
		var batchFields RotateFieldStats
		for _, row := range rows {
			updates, fStats, compErr := computeUpdates(row)
			if compErr != nil {
				return scanned, updated, stats, compErr
			}
			if len(updates) > 0 {
				candidateIDs = append(candidateIDs, rowID(row))
			} else {
				batchFields.add(fStats)
			}
		}

		batchUpdated := 0
		if len(candidateIDs) > 0 {
			var txUpdated int
			var txFields RotateFieldStats
			txErr := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				txUpdated = 0
				txFields = RotateFieldStats{}
				for _, id := range candidateIDs {
					locked, found, lockErr := lockRow(tx, id)
					if lockErr != nil {
						return lockErr
					}
					if !found {
						continue
					}
					updates, fStats, compErr := computeUpdates(locked)
					if compErr != nil {
						return compErr
					}
					txFields.add(fStats)
					if len(updates) == 0 {
						continue
					}
					txUpdated++
					updates["updatedAt"] = gorm.Expr("NOW()")
					if updErr := applyUpdates(tx, id, updates); updErr != nil {
						return updErr
					}
				}
				return nil
			})
			if txErr != nil {
				return scanned, updated, stats, txErr
			}
			batchUpdated = txUpdated
			batchFields.add(txFields)
		}

		scanned += len(rows)
		updated += batchUpdated
		stats.add(batchFields)

		if len(rows) < batchSize {
			return scanned, updated, stats, nil
		}
	}
}

func rotateTableColumns(ctx context.Context, db *gorm.DB, opts RotateOptions, batchSize int, summary *RotateSummary) error {
	scanned, updated, fStats, err := processBatches(
		ctx,
		db,
		batchSize,
		opts.DryRun,
		func(lastID string) ([]columnRow, error) {
			var rows []columnRow
			q := db.WithContext(ctx).Table(`public."TableColumn"`).
				Select(`id, "processorConfig", "outConfig"`).
				Where(`("processorConfig" IS NOT NULL OR "outConfig" IS NOT NULL)`).
				Order(`id ASC`).
				Limit(batchSize)
			if lastID != "" {
				q = q.Where(`id > ?`, lastID)
			}
			if err := q.Scan(&rows).Error; err != nil {
				return nil, fmt.Errorf("query TableColumn batch: %w", err)
			}
			return rows, nil
		},
		func(r columnRow) string { return r.ID },
		func(tx *gorm.DB, id string) (columnRow, bool, error) {
			var rows []columnRow
			if err := tx.Table(`public."TableColumn"`).
				Clauses(clause.Locking{Strength: "UPDATE"}).
				Select(`id, "processorConfig", "outConfig"`).
				Where(`id = ?`, id).
				Find(&rows).Error; err != nil {
				return columnRow{}, false, fmt.Errorf("lock TableColumn %s: %w", id, err)
			}
			if len(rows) == 0 {
				return columnRow{}, false, nil
			}
			return rows[0], true, nil
		},
		func(r columnRow) (map[string]interface{}, RotateFieldStats, error) {
			return computeColumnUpdates(r, opts)
		},
		func(tx *gorm.DB, id string, updates map[string]interface{}) error {
			if err := tx.Table(`public."TableColumn"`).Where(`id = ?`, id).Updates(updates).Error; err != nil {
				return fmt.Errorf("update TableColumn %s: %w", id, err)
			}
			return nil
		},
	)
	summary.ColumnsScanned += scanned
	summary.ColumnsUpdated += updated
	summary.Fields.add(fStats)
	return err
}

func rotateWebhooks(ctx context.Context, db *gorm.DB, opts RotateOptions, batchSize int, summary *RotateSummary) error {
	scanned, updated, fStats, err := processBatches(
		ctx,
		db,
		batchSize,
		opts.DryRun,
		func(lastID string) ([]webhookRow, error) {
			var rows []webhookRow
			q := db.WithContext(ctx).Table(`public."WebhookConfig"`).
				Select(`id, auth`).
				Where(`auth IS NOT NULL`).
				Order(`id ASC`).
				Limit(batchSize)
			if lastID != "" {
				q = q.Where(`id > ?`, lastID)
			}
			if err := q.Scan(&rows).Error; err != nil {
				return nil, fmt.Errorf("query WebhookConfig batch: %w", err)
			}
			return rows, nil
		},
		func(r webhookRow) string { return r.ID },
		func(tx *gorm.DB, id string) (webhookRow, bool, error) {
			var rows []webhookRow
			if err := tx.Table(`public."WebhookConfig"`).
				Clauses(clause.Locking{Strength: "UPDATE"}).
				Select(`id, auth`).
				Where(`id = ?`, id).
				Find(&rows).Error; err != nil {
				return webhookRow{}, false, fmt.Errorf("lock WebhookConfig %s: %w", id, err)
			}
			if len(rows) == 0 {
				return webhookRow{}, false, nil
			}
			return rows[0], true, nil
		},
		func(r webhookRow) (map[string]interface{}, RotateFieldStats, error) {
			return computeWebhookUpdates(r, opts)
		},
		func(tx *gorm.DB, id string, updates map[string]interface{}) error {
			if err := tx.Table(`public."WebhookConfig"`).Where(`id = ?`, id).Updates(updates).Error; err != nil {
				return fmt.Errorf("update WebhookConfig %s: %w", id, err)
			}
			return nil
		},
	)
	summary.WebhooksScanned += scanned
	summary.WebhooksUpdated += updated
	summary.Fields.add(fStats)
	return err
}
