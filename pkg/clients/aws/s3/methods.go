package s3

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Upload uploads data to S3
func (c *client) Upload(ctx context.Context, key string, data []byte, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	_, err := c.s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(data),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("failed to upload to S3: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"bucket": c.bucket,
		"key":    key,
		"size":   len(data),
	}).Debug("Successfully uploaded file to S3")

	return nil
}

// Download downloads data from S3
func (c *client) Download(ctx context.Context, key string) ([]byte, error) {
	result, err := c.s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to download from S3: %w", err)
	}
	defer result.Body.Close()

	data, err := io.ReadAll(result.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read S3 object body: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"bucket": c.bucket,
		"key":    key,
		"size":   len(data),
	}).Debug("Successfully downloaded file from S3")

	return data, nil
}

// Delete deletes an object from S3
func (c *client) Delete(ctx context.Context, key string) error {
	_, err := c.s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("failed to delete from S3: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"bucket": c.bucket,
		"key":    key,
	}).Debug("Successfully deleted file from S3")

	return nil
}

// Exists checks if an object exists in S3
func (c *client) Exists(ctx context.Context, key string) (bool, error) {
	_, err := c.s3Client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		// Check if it's a not found error
		return false, nil
	}

	return true, nil
}

// GetPresignedURL generates a presigned URL for temporary access
func (c *client) GetPresignedURL(ctx context.Context, key string, expiration int64) (string, error) {
	// Create presign client
	presignClient := s3.NewPresignClient(c.s3Client)

	var optFns []func(*s3.PresignOptions)
	if expiration > 0 {
		optFns = append(optFns, s3.WithPresignExpires(time.Duration(expiration)*time.Second))
	}

	// Generate presigned URL for GetObject
	presignedReq, err := presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}, optFns...)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}

	return presignedReq.URL, nil
}
