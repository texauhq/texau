package clients

import (
	"os"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/credstore"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	pkglogging "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

// loadSecretsManagerConfig loads Secrets Manager configuration from environment variables
func loadSecretsManagerConfig() *pkgconfig.SecretsManagerConfig {
	cacheTTL := 10 * time.Minute
	if ttlStr := os.Getenv("SECRETS_MANAGER_CACHE_TTL"); ttlStr != "" {
		if duration, err := time.ParseDuration(ttlStr); err == nil {
			cacheTTL = duration
		}
	}

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}

	return &pkgconfig.SecretsManagerConfig{
		AWSConfig: pkgconfig.AWSConfig{
			Region:          region,
			AccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
			SecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		},
		CacheTTL: cacheTTL,
	}
}

// NewSecretsManager returns the credential store selected by cfg.Features.CredentialStore.
// CREDENTIAL_STORE=db uses the Postgres store; otherwise the AWS client (db is unused).
func NewSecretsManager(cfg *entities.Config, logger *Logger, redis RedisClient, db *gorm.DB) (secretsmanager.Client, error) {
	if cfg.Features.CredentialStore == edition.CredentialStoreDB {
		return credstore.NewDBStore(db, cfg.EncryptionKey)
	}

	// Load Secrets Manager config
	smConfig := loadSecretsManagerConfig()

	// Create a pkg logger from the service logger
	pkgLogger := &pkglogging.Logger{
		Logger: logger.Logger,
	}

	// Workflow RedisClient has a different interface than pkg's rediscache.Client
	// Pass nil for now - secrets manager will work without caching
	// TODO: Update workflow RedisClient to match rediscache.Client interface if caching is needed
	return secretsmanager.NewClient(smConfig, pkgLogger, nil)
}
