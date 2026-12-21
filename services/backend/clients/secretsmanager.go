package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/credstore"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/rediscache"
	pkglogging "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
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

	// Backend RedisClient already implements rediscache.Client interface
	// Cast it directly
	var redisClient rediscache.Client
	if redis != nil {
		redisClient = redis
	}

	// Create and return the pkg secrets manager client directly
	return secretsmanager.NewClient(smConfig, pkgLogger, redisClient)
}

// Helper functions for CRM credentials management

// BuildSecretReference builds the secret reference string for storing in database
// Format: "workspaceID/packageID" (orgID is stored in the database record, not in the reference)
func BuildSecretReference(orgID string, workspaceID string, packageID string) string {
	return fmt.Sprintf("%s/%s", workspaceID, packageID)
}

// GetCrmCredentials retrieves CRM credentials from Secrets Manager
func GetCrmCredentials(ctx context.Context, client secretsmanager.Client, orgID string, workspaceID string, packageID string) (*CrmCredentials, error) {
	return GetCrmCredentialsByReference(ctx, client, orgID, BuildSecretReference(orgID, workspaceID, packageID))
}

// GetCrmCredentialsByReference reads credentials from a saved connection's secret reference.
func GetCrmCredentialsByReference(ctx context.Context, client secretsmanager.Client, orgID, secretRef string) (*CrmCredentials, error) {
	value, err := client.Get(ctx, orgID, secretRef)
	if err != nil {
		return nil, fmt.Errorf("failed to get credentials from Secrets Manager: %w", err)
	}

	// Parse the value
	var creds CrmCredentials

	// Try to parse as JSON first
	if strValue, ok := value.(string); ok {
		if err := json.Unmarshal([]byte(strValue), &creds); err != nil {
			// Not JSON, treat as plain API key
			creds.APIKey = strValue
		}
	} else if mapValue, ok := value.(map[string]interface{}); ok {
		// Already parsed as map, convert to CrmCredentials
		jsonBytes, err := json.Marshal(mapValue)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal credentials: %w", err)
		}
		if err := json.Unmarshal(jsonBytes, &creds); err != nil {
			return nil, fmt.Errorf("failed to unmarshal credentials: %w", err)
		}
	} else {
		return nil, fmt.Errorf("unexpected value type: %T", value)
	}

	return &creds, nil
}

// StoreCrmCredentials stores CRM credentials in Secrets Manager
func StoreCrmCredentials(ctx context.Context, client secretsmanager.Client, orgID string, workspaceID string, packageID string, creds *CrmCredentials) error {
	keyName := fmt.Sprintf("%s/%s", workspaceID, packageID)

	// Pass the struct directly - pkg handles JSON marshalling
	if err := client.Update(ctx, orgID, keyName, creds); err != nil {
		return fmt.Errorf("failed to store credentials in Secrets Manager: %w", err)
	}

	return nil
}

// DeleteCrmCredentials removes credentials from Secrets Manager
func DeleteCrmCredentials(ctx context.Context, client secretsmanager.Client, orgID string, workspaceID string, packageID string) error {
	keyName := fmt.Sprintf("%s/%s", workspaceID, packageID)

	if err := client.DeleteKey(ctx, orgID, keyName); err != nil {
		return fmt.Errorf("failed to delete credentials from Secrets Manager: %w", err)
	}

	return nil
}
