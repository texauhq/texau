package main

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/keyrotation"
	"gorm.io/gorm"
)

// RotateFieldStats tracks per-field encryption/rotation outcomes.
type RotateFieldStats = keyrotation.RotateFieldStats

// RotateSummary summarizes a key-rotation / backfill run.
type RotateSummary = keyrotation.RotateSummary

// RotateOptions configures RunKeyRotation.
type RotateOptions = keyrotation.RotateOptions

// RotateProcessorConfigHeaders encrypts any plaintext http_endpoint.headers (including {{uuid}})
// and re-encrypts legacy enc: / rotated enc:v1: header values under currentKey.
func RotateProcessorConfigHeaders(raw []byte, currentKey string, previousKeys ...string) (bool, []byte, RotateFieldStats, error) {
	return keyrotation.RotateProcessorConfigHeaders(raw, currentKey, previousKeys...)
}

// RotateOutConfigAuth encrypts/rotates outConfig.auth.secret when present.
func RotateOutConfigAuth(raw []byte, currentKey string, previousKeys ...string) (bool, []byte, RotateFieldStats, error) {
	return keyrotation.RotateOutConfigAuth(raw, currentKey, previousKeys...)
}

// RotateWebhookAuth encrypts/rotates WebhookConfig.Auth["secret"] when present.
func RotateWebhookAuth(auth models.Base64JSONB, currentKey string, previousKeys ...string) (bool, models.Base64JSONB, RotateFieldStats, error) {
	return keyrotation.RotateWebhookAuth(auth, currentKey, previousKeys...)
}

// RunKeyRotation backfills plaintext http_endpoint.headers / auth secrets and rotates legacy enc:
// or older enc:v1: ciphertexts to the current ENCRYPTION_KEY across TableColumn and WebhookConfig.
func RunKeyRotation(ctx context.Context, db *gorm.DB, opts RotateOptions) (RotateSummary, error) {
	return keyrotation.RunKeyRotation(ctx, db, opts)
}
