package storage

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

// s3StorageManager implements StorageManager using S3
type s3StorageManager struct {
	s3Client clients.S3Client
	logger   *clients.Logger
}

// NewS3StorageManager creates a new S3 storage manager
func NewS3StorageManager(s3Client clients.S3Client, logger *clients.Logger) StorageManager {
	return &s3StorageManager{
		s3Client: s3Client,
		logger:   logger,
	}
}

func (s *s3StorageManager) Upload(ctx context.Context, key string, data []byte, contentType string) error {
	return s.s3Client.Upload(ctx, key, data, contentType)
}

func (s *s3StorageManager) Download(ctx context.Context, key string) ([]byte, error) {
	return s.s3Client.Download(ctx, key)
}

func (s *s3StorageManager) Delete(ctx context.Context, key string) error {
	return s.s3Client.Delete(ctx, key)
}

func (s *s3StorageManager) Exists(ctx context.Context, key string) (bool, error) {
	return s.s3Client.Exists(ctx, key)
}

func (s *s3StorageManager) GetPresignedURL(ctx context.Context, key string, expiration int64) (string, error) {
	return s.s3Client.GetPresignedURL(ctx, key, expiration)
}
