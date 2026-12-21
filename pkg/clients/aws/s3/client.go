package s3

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Client represents an S3 client interface
type Client interface {
	Upload(ctx context.Context, key string, data []byte, contentType string) error
	Download(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	GetPresignedURL(ctx context.Context, key string, expiration int64) (string, error)
}

// client wraps the AWS S3 client
type client struct {
	s3Client *s3.Client
	bucket   string
	logger   *logging.Logger
}

// NewClient creates a new S3 client
func NewClient(cfg *config.S3Config, log *logging.Logger) (Client, error) {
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

	s3Client := s3.NewFromConfig(awsCfg)

	log.Infof(context.Background(), "S3 client initialized successfully - region: %s, bucket: %s",
		cfg.Region,
		cfg.Bucket,
	)

	return &client{
		s3Client: s3Client,
		bucket:   cfg.Bucket,
		logger:   log,
	}, nil
}
