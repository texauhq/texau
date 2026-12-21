package secretsmanager

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/rediscache"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Client defines the interface for AWS Secrets Manager operations
// Secret structure: secretName (orgId) contains JSON with keys like "workspaceId/providerId"
type Client interface {
	// Get retrieves a secret value
	// If keyName is empty, returns the entire secret as map[string]interface{}
	// If keyName is provided (e.g., "workspaceId/providerId"), returns the specific key value
	// Returns the value as string if it's a simple string, or map if it's a JSON object
	Get(ctx context.Context, secretName string, keyName string) (interface{}, error)

	// Update updates or creates a key within a secret
	// If the secret doesn't exist, it creates it with the key-value pair
	// If keyName is empty, it replaces the entire secret with the value
	// If keyName is provided (e.g., "workspaceId/providerId"), it updates that specific key
	Update(ctx context.Context, secretName string, keyName string, value interface{}) error

	// DeleteKey deletes a specific key from a secret (e.g., "workspaceId/providerId")
	DeleteKey(ctx context.Context, secretName string, keyName string) error

	// DeleteWorkspaceKeys deletes all keys for a workspace (e.g., all keys starting with "workspaceId/")
	DeleteWorkspaceKeys(ctx context.Context, secretName string, workspaceID string) error

	// DeleteSecret deletes the entire secret (orgId level) with optional recovery window
	DeleteSecret(ctx context.Context, secretName string, recoveryWindowDays int64) error

	// List lists all secrets (optionally filtered by name prefix)
	List(ctx context.Context, namePrefix ...string) ([]SecretMetadata, error)
}

// SecretMetadata represents metadata about a secret
type SecretMetadata struct {
	Name        string
	ARN         string
	Description string
	CreatedDate *time.Time
	LastChanged *time.Time
}

// client wraps the AWS Secrets Manager client with Redis caching
type client struct {
	smClient *secretsmanager.Client
	redis    rediscache.Client
	logger   *logging.Logger
	cacheTTL time.Duration
}

// NewClient creates a new Secrets Manager client with Redis caching
func NewClient(cfg *config.SecretsManagerConfig, log *logging.Logger, redisClient rediscache.Client) (Client, error) {
	if log == nil {
		panic("logger is required")
	}

	var awsCfg aws.Config
	var err error

	if cfg.AccessKeyID != "" && cfg.SecretAccessKey != "" {
		log.Info(context.Background(), "Using explicit AWS credentials from config")
		awsCfg, err = awsConfig.LoadDefaultConfig(context.Background(),
			awsConfig.WithRegion(cfg.Region),
			awsConfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
				cfg.AccessKeyID,
				cfg.SecretAccessKey,
				"",
			)),
		)
	} else {
		log.Info(context.Background(), "Using AWS default credential chain")
		awsCfg, err = awsConfig.LoadDefaultConfig(context.Background(),
			awsConfig.WithRegion(cfg.Region),
		)
	}

	if err != nil {
		log.WithError(context.Background(), err).Error("Failed to load AWS configuration")
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	smClient := secretsmanager.NewFromConfig(awsCfg)

	cacheTTL := cfg.CacheTTL
	if cacheTTL == 0 {
		cacheTTL = 10 * time.Minute
	}

	log.Infof(context.Background(), "Secrets Manager client initialized successfully - region: %s, caching: %v", cfg.Region, redisClient != nil)

	return &client{
		smClient: smClient,
		redis:    redisClient,
		logger:   log,
		cacheTTL: cacheTTL,
	}, nil
}

// buildCacheKey creates a Redis cache key for secrets
func buildCacheKey(secretName string, keyPath string) string {
	if keyPath != "" {
		return fmt.Sprintf("sm:cache:%s:%s", secretName, keyPath)
	}
	return fmt.Sprintf("sm:cache:%s", secretName)
}
