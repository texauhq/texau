package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const adminUsage = "Usage: texau-admin <rotate-encryption-key|backfill-http-headers> [--dry-run] [--batch-size N]\n\nNote: rotates TableColumn (http_endpoint.headers) and WebhookConfig (enc:v1:) records only;\n      it does NOT rotate CredentialSecret rows (CREDENTIAL_STORE=db).\n"

func main() {
	if len(os.Args) < 2 {
		_, _ = os.Stderr.WriteString(adminUsage)
		os.Exit(2)
	}

	logger := logrus.New()
	logger.SetOutput(os.Stderr)
	logger.SetFormatter(&logrus.JSONFormatter{})

	subcmd := os.Args[1]
	switch subcmd {
	case "rotate-encryption-key", "backfill-http-headers":
		fs := flag.NewFlagSet(subcmd, flag.ExitOnError)
		dryRun := fs.Bool("dry-run", false, "Report changes without writing to the database")
		batchSize := fs.Int("batch-size", 500, "Rows processed per transaction batch")
		if err := fs.Parse(os.Args[2:]); err != nil {
			os.Exit(2)
		}

		currentKey := os.Getenv(utils.EnvEncryptionKey)
		if len(currentKey) != 32 {
			logger.WithField("key_length", len(currentKey)).Error("ENCRYPTION_KEY must be exactly 32 bytes")
			os.Exit(2)
		}
		prevKey := os.Getenv(utils.EnvEncryptionKeyPrevious)

		db, err := openPostgresFromEnv()
		if err != nil {
			logger.WithError(err).Error("Failed to connect to PostgreSQL")
			os.Exit(1)
		}
		sqlDB, err := db.DB()
		if err == nil {
			defer func() { _ = sqlDB.Close() }()
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		summary, err := RunKeyRotation(ctx, db, RotateOptions{
			CurrentKey:   currentKey,
			PreviousKeys: []string{prevKey},
			BatchSize:    *batchSize,
			DryRun:       *dryRun,
		})
		if err != nil {
			logger.WithError(err).Error("Key rotation failed")
			os.Exit(1)
		}

		if strings.EqualFold(strings.TrimSpace(os.Getenv("CREDENTIAL_STORE")), "db") || strings.EqualFold(strings.TrimSpace(os.Getenv("EDITION")), "oss") {
			logger.Warn("Note: rotate-encryption-key rotates TableColumn and WebhookConfig (enc:v1:) only; it does NOT rotate CredentialSecret rows (CREDENTIAL_STORE=db)")
		}

		logger.WithFields(logrus.Fields{
			"key_id":               utils.KeyID(currentKey),
			"dry_run":              summary.DryRun,
			"columns_scanned":      summary.ColumnsScanned,
			"columns_updated":      summary.ColumnsUpdated,
			"webhooks_scanned":     summary.WebhooksScanned,
			"webhooks_updated":     summary.WebhooksUpdated,
			"backfilled_plaintext": summary.Fields.BackfilledPlaintext,
			"rotated_ciphertext":   summary.Fields.RotatedCiphertext,
			"skipped_current":      summary.Fields.SkippedCurrent,
			"note":                 "rotates TableColumn and WebhookConfig (enc:v1:) only; does not rotate CredentialSecret (CREDENTIAL_STORE=db)",
		}).Info("Encryption key rotation completed")
	case "-h", "--help", "help":
		_, _ = os.Stdout.WriteString(adminUsage)
	default:
		_, _ = fmt.Fprintf(os.Stderr, "unknown subcommand %q\n%s", subcmd, adminUsage)
		os.Exit(2)
	}
}

func openPostgresFromEnv() (*gorm.DB, error) {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		host := envOrDefault("DB_HOST", "localhost")
		port := envOrDefault("DB_PORT", "5432")
		name := envOrDefault("DB_NAME", "texaudb")
		user := envOrDefault("DB_USER", "texau")
		pass := os.Getenv("DB_PASSWORD")
		sslMode := envOrDefault("DB_SSL_MODE", "disable")
		dsn = fmt.Sprintf(
			"host=%s user=%s password='%s' dbname=%s port=%s sslmode=%s connect_timeout=30 TimeZone=UTC",
			host, user, pass, name, port, sslMode,
		)
	}
	return gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:  gormlogger.Default.LogMode(gormlogger.Silent),
		NowFunc: func() time.Time { return time.Now().UTC() },
	})
}

func envOrDefault(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
