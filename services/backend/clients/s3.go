package clients

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	pkgconfig "github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// S3Client represents an S3 client interface
type S3Client interface {
	Upload(ctx context.Context, key string, data []byte, contentType string) error
	UploadStream(ctx context.Context, key string, reader io.Reader, contentType string) error
	Download(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	GetPresignedURL(ctx context.Context, key string, expiration int64) (string, error)
	SumPrefixBytes(ctx context.Context, prefix string) (int64, error)
}

// s3Client wraps the AWS S3 client
type s3Client struct {
	client  *s3.Client
	presign *s3.PresignClient
	bucket  string
	logger  *Logger
}

// s3Options points the client at an S3-compatible endpoint (MinIO) when one is set.
// Checksums are limited to when-required: MinIO rejects the SDK's default CRC32 headers.
func s3Options(endpoint string, pathStyle bool) func(*s3.Options) {
	return func(o *s3.Options) {
		o.UsePathStyle = pathStyle
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
			o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
			o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		}
	}
}

func NewS3(cfg *entities.Config, logger *Logger) (S3Client, error) {
	region := cfg.AWSRegion
	if region == "" && (cfg.S3Endpoint != "" || cfg.S3PublicEndpoint != "") {
		region = "us-east-1"
	}

	var awsCfg aws.Config
	var err error

	if cfg.AWSAccessKeyID != "" && cfg.AWSSecretAccessKey != "" {
		logger.Info(context.Background(), "Using explicit AWS credentials from config")
		awsCfg, err = config.LoadDefaultConfig(context.Background(),
			config.WithRegion(region),
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
				cfg.AWSAccessKeyID,
				cfg.AWSSecretAccessKey,
				"",
			)),
		)
	} else {
		logger.Info(context.Background(), "Using AWS default credential chain")
		awsCfg, err = config.LoadDefaultConfig(context.Background(),
			config.WithRegion(region),
		)
	}

	if err != nil {
		logger.WithError(context.Background(), err).Error("Failed to load AWS configuration")
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	awsS3Client := s3.NewFromConfig(awsCfg, s3Options(cfg.S3Endpoint, cfg.S3ForcePathStyle))
	presignEndpoint := pkgconfig.FirstNonEmpty(cfg.S3PublicEndpoint, cfg.S3Endpoint)
	presignClient := s3.NewPresignClient(s3.NewFromConfig(awsCfg, s3Options(presignEndpoint, cfg.S3ForcePathStyle)))

	logger.Infof(context.Background(), "S3 client initialized successfully - region: %s, bucket: %s",
		region,
		cfg.S3Bucket,
	)

	return &s3Client{
		client:  awsS3Client,
		presign: presignClient,
		bucket:  cfg.S3Bucket,
		logger:  logger,
	}, nil
}

// Upload uploads data to S3
func (s *s3Client) Upload(ctx context.Context, key string, data []byte, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(data),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("failed to upload to S3: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"bucket": s.bucket,
		"key":    key,
		"size":   len(data),
	}).Debug("Successfully uploaded file to S3")

	return nil
}

// UploadStream uploads data from an io.Reader to S3 (for streaming large files)
// Uses S3 transfermanager for multipart upload which doesn't require Content-Length header
func (s *s3Client) UploadStream(ctx context.Context, key string, reader io.Reader, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// Create transfer manager client with default options (5MB part size, concurrent uploads)
	transferClient := transfermanager.New(s.client)

	_, err := transferClient.UploadObject(ctx, &transfermanager.UploadObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        reader,
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("failed to upload stream to S3: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"bucket": s.bucket,
		"key":    key,
	}).Debug("Successfully uploaded stream to S3")

	return nil
}

// maxS3DownloadBytes caps how much of one object Download reads into memory.
const maxS3DownloadBytes = 64 << 20

// Download downloads data from S3 (capped at maxS3DownloadBytes)
func (s *s3Client) Download(ctx context.Context, key string) ([]byte, error) {
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to download from S3: %w", err)
	}
	defer func() {
		_ = result.Body.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(result.Body, maxS3DownloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read S3 object body: %w", err)
	}
	if int64(len(data)) > maxS3DownloadBytes {
		return nil, fmt.Errorf("S3 object %q exceeds the %d byte download limit", key, maxS3DownloadBytes)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"bucket": s.bucket,
		"key":    key,
		"size":   len(data),
	}).Debug("Successfully downloaded file from S3")

	return data, nil
}

// Delete deletes an object from S3
func (s *s3Client) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("failed to delete from S3: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"bucket": s.bucket,
		"key":    key,
	}).Debug("Successfully deleted file from S3")

	return nil
}

// Exists checks if an object exists in S3
func (s *s3Client) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		// Check if it's a not found error
		return false, nil
	}

	return true, nil
}

// GetPresignedURL generates a presigned URL for temporary access.
// The URL host is the public endpoint when one is configured, otherwise the API endpoint.
func (s *s3Client) GetPresignedURL(ctx context.Context, key string, expiration int64) (string, error) {
	var optFns []func(*s3.PresignOptions)
	if expiration > 0 {
		optFns = append(optFns, s3.WithPresignExpires(time.Duration(expiration)*time.Second))
	}
	presignedReq, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(s.bucket),
		Key:                        aws.String(key),
		ResponseContentDisposition: aws.String("attachment"),
	}, optFns...)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}

	return presignedReq.URL, nil
}

// SumPrefixBytes returns the total byte size of all objects under prefix in the configured bucket.
func (s *s3Client) SumPrefixBytes(ctx context.Context, prefix string) (int64, error) {
	var total int64
	paginator := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket),
		Prefix: aws.String(prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return 0, fmt.Errorf("failed to list objects for prefix %q: %w", prefix, err)
		}
		for _, obj := range page.Contents {
			total += aws.ToInt64(obj.Size)
		}
	}
	return total, nil
}
