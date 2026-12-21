package clients

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func presignURL(t *testing.T, cfg *entities.Config) string {
	t.Helper()
	cfg.LogLevel = "error"
	logger := NewLogger(cfg)
	client, err := NewS3(cfg, logger)
	require.NoError(t, err)
	got, err := client.GetPresignedURL(context.Background(), "k", 60)
	require.NoError(t, err)
	return got
}

func TestPresign_Hosted_DefaultAWSHost(t *testing.T) {
	// Bucket "b" is not a DNS label. This SDK then keeps the bucket in the
	// path, so an unmodified client (and therefore the hosted default) signs
	// host s3.us-east-1.amazonaws.com, not b.s3.us-east-1.amazonaws.com.
	// Forcing that host would replace the resolver and change hosted URLs.
	// A 3-character bucket proves virtual-hosted style is still the default
	// when the name allows it.
	raw := presignURL(t, &entities.Config{
		AWSRegion:          "us-east-1",
		AWSAccessKeyID:     "AKIATEST",
		AWSSecretAccessKey: "secret",
		S3Bucket:           "b",
	})
	u, err := url.Parse(raw)
	require.NoError(t, err)
	require.Equal(t, "s3.us-east-1.amazonaws.com", u.Host)
	require.Equal(t, "/b/k", u.Path)

	raw = presignURL(t, &entities.Config{
		AWSRegion:          "us-east-1",
		AWSAccessKeyID:     "AKIATEST",
		AWSSecretAccessKey: "secret",
		S3Bucket:           "bbb",
	})
	u, err = url.Parse(raw)
	require.NoError(t, err)
	require.Equal(t, "bbb.s3.us-east-1.amazonaws.com", u.Host)
}

func TestPresign_MinIO_UsesPublicEndpointPathStyle(t *testing.T) {
	raw := presignURL(t, &entities.Config{
		AWSAccessKeyID:     "AKIATEST",
		AWSSecretAccessKey: "secret",
		S3Bucket:           "b",
		S3Endpoint:         "http://minio:9000",
		S3PublicEndpoint:   "http://localhost:9000",
		S3ForcePathStyle:   true,
	})
	require.True(t, strings.HasPrefix(raw, "http://localhost:9000/b/k"), raw)
}

func TestPresign_EndpointWithoutPublic(t *testing.T) {
	raw := presignURL(t, &entities.Config{
		AWSAccessKeyID:     "AKIATEST",
		AWSSecretAccessKey: "secret",
		S3Bucket:           "b",
		S3Endpoint:         "http://minio:9000",
		S3ForcePathStyle:   true,
	})
	require.True(t, strings.HasPrefix(raw, "http://minio:9000/b/k"), raw)
}
