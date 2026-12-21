package s3

import (
	"context"
	"net/url"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestGetPresignedURL_HonorsRequestedExpirationSeconds(t *testing.T) {
	cfg := aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("test-access-key-id", "test-secret-not-real", ""),
	}
	c := &client{
		s3Client: awss3.NewFromConfig(cfg, func(o *awss3.Options) {
			o.BaseEndpoint = aws.String("http://localhost:9000")
			o.UsePathStyle = true
		}),
		bucket: "test-bucket",
	}

	presigned, err := c.GetPresignedURL(context.Background(), "exports/report.csv", 300)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	u, err := url.Parse(presigned)
	if err != nil {
		t.Fatalf("invalid url: %v", err)
	}
	if got := u.Query().Get("X-Amz-Expires"); got != "300" {
		t.Fatalf("X-Amz-Expires = %q, want 300", got)
	}
}
