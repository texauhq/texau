package ssm

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/rediscache"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Client defines the interface for AWS SSM Parameter Store operations
type Client interface {
	GetParameter(ctx context.Context, name string) (string, error)
	PutParameter(ctx context.Context, name string, value string, overwrite bool) error
	DeleteParameter(ctx context.Context, name string) error
	GetCrmCredentials(ctx context.Context, path string) (*CrmCredentials, error)
	StoreCrmCredentials(ctx context.Context, path string, creds *CrmCredentials) error
	BuildCrmSecretPath(workspaceID, provider string) string
}

// CrmCredentials represents the credentials stored in SSM for CRM integrations
type CrmCredentials struct {
	// OAuth credentials
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type,omitempty"`
	ExpiresIn    int    `json:"expires_in,omitempty"`
	IssuedAt     string `json:"issued_at,omitempty"`
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`

	// API Key credentials
	APIKey string `json:"api_key,omitempty"`

	// Pipedrive specific
	APIToken string `json:"api_token,omitempty"`
}

// client wraps the AWS SSM client with Redis caching
type client struct {
	ssmClient *ssm.Client
	redis     rediscache.Client
	logger    *logging.Logger
	cacheTTL  time.Duration
}

// NewClient creates a new SSM client with Redis caching
func NewClient(cfg *config.SSMConfig, log *logging.Logger, redisClient rediscache.Client) (Client, error) {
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
		log.WithError(context.Background(), err).Warn("Failed to load AWS config - using no-op SSM client")
		return &noopClient{
			logger: log,
		}, nil
	}

	ssmClient := ssm.NewFromConfig(awsCfg)

	cacheTTL := cfg.CacheTTL
	if cacheTTL == 0 {
		cacheTTL = 10 * time.Minute
	}

	log.Infof(context.Background(), "SSM client initialized successfully - region: %s, caching: %v", cfg.Region, redisClient != nil)

	return &client{
		ssmClient: ssmClient,
		redis:     redisClient,
		logger:    log,
		cacheTTL:  cacheTTL,
	}, nil
}

// buildCacheKey creates a Redis cache key for SSM parameters
func buildCacheKey(path string) string {
	return fmt.Sprintf("ssm:cache:%s", path)
}
