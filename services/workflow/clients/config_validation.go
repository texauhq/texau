package clients

import (
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// encryptionKeyLength is the required ENCRYPTION_KEY length (AES-256, see utils.Decrypt).
const encryptionKeyLength = 32

// ValidateSecurityConfig blocks startup when security-critical settings are missing.
// ENCRYPTION_KEY must match the backend's key so encrypted column secrets can be decrypted
// in both OSS (db) and Hosted (secretsmanager) editions.
func ValidateSecurityConfig(cfg *entities.Config) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if _, err := qamock.ValidateConfig(cfg.QAMockProviderURL, cfg.AppEnv); err != nil {
		return err
	}
	if problem := encryptionKeyProblem(cfg); problem != "" {
		return fmt.Errorf("insecure configuration, refusing to start: %s", problem)
	}
	return nil
}

func encryptionKeyProblem(cfg *entities.Config) string {
	encKey := strings.TrimSpace(cfg.EncryptionKey)
	if encKey == "" {
		return "ENCRYPTION_KEY is not set"
	}
	if len(encKey) != encryptionKeyLength {
		return fmt.Sprintf("ENCRYPTION_KEY must be exactly %d bytes, got %d", encryptionKeyLength, len(encKey))
	}
	return ""
}
