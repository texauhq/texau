package clients

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/keyrotation"
	"gorm.io/gorm"
)

// BackfillPlaintextSecretsOnStartup idempotently encrypts any legacy unprefixed
// TableColumn (http_endpoint.headers / outConfig.auth.secret) and WebhookConfig.Auth
// secrets using cfg.EncryptionKey. It is non-fatal: empty tables, already-encrypted
// rows, or backfill errors are logged without blocking startup.
func BackfillPlaintextSecretsOnStartup(ctx context.Context, db *gorm.DB, cfg *entities.Config, logger *Logger) {
	if db == nil || cfg == nil || len(cfg.EncryptionKey) != encryptionKeyLength {
		return
	}
	summary, err := keyrotation.RunKeyRotation(ctx, db, keyrotation.RotateOptions{
		CurrentKey:   cfg.EncryptionKey,
		BatchSize:    500,
		BackfillOnly: true,
	})
	if err != nil {
		if logger != nil {
			logger.WithError(ctx, err).Error("Startup plaintext secret backfill failed")
		}
		return
	}
	if logger != nil {
		logger.WithFields(ctx, map[string]interface{}{
			"columns_scanned":      summary.ColumnsScanned,
			"columns_updated":      summary.ColumnsUpdated,
			"webhooks_scanned":     summary.WebhooksScanned,
			"webhooks_updated":     summary.WebhooksUpdated,
			"backfilled_plaintext": summary.Fields.BackfilledPlaintext,
			"skipped_current":      summary.Fields.SkippedCurrent,
			"skipped_encrypted":    summary.Fields.SkippedEncrypted,
		}).Info("Startup plaintext secret backfill completed")
	}
}
