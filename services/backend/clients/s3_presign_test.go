package clients

import (
	"context"
	"io"
	"net/url"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestGetPresignedURL_HonorsRequestedExpirationSeconds(t *testing.T) {
	base := logrus.New()
	base.SetOutput(io.Discard)
	s3c, err := NewS3(&entities.Config{
		AWSRegion:          "us-east-1",
		AWSAccessKeyID:     "test-access-key-id",
		AWSSecretAccessKey: "test-secret-not-real",
		S3Bucket:           "test-bucket",
		S3Endpoint:         "http://localhost:9000",
		S3ForcePathStyle:   true,
	}, &Logger{Logger: base})
	require.NoError(t, err)

	presigned, err := s3c.GetPresignedURL(context.Background(), "exports/report.csv", 300)
	require.NoError(t, err)

	u, err := url.Parse(presigned)
	require.NoError(t, err)
	assert.Equal(t, "300", u.Query().Get("X-Amz-Expires"))
}
