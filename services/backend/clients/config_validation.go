package clients

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/qamock"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// encryptionKeyLength is the required ENCRYPTION_KEY length (AES-256, see utils.Encrypt).
const encryptionKeyLength = 32

// minRecommendedJWTSecretLength is the recommended minimum length for JWT_SECRET.
const minRecommendedJWTSecretLength = 32

// CheckSecurityConfig returns an error describing every security-critical misconfiguration.
// JWT_SECRET and CLERK_ISSUER are hard-validated in LoadConfig, so they are not repeated here.
// A valid 32-byte ENCRYPTION_KEY is required in all editions because HTTP endpoint headers
// and webhook auth secrets are encrypted at rest in Postgres.
// It is pure so it can be unit tested without a logger.
func CheckSecurityConfig(cfg *entities.Config) error {
	if cfg == nil {
		return errors.New("config is nil")
	}
	if _, err := qamock.ValidateConfig(cfg.QAMockProviderURL, cfg.AppEnv); err != nil {
		return err
	}
	if problem := encryptionKeyProblem(cfg); problem != "" {
		return fmt.Errorf("insecure configuration, refusing to start: %s", problem)
	}
	return nil
}

// CheckBillingQuotaConfig fails boot when BillingEnabled is true but the quota gateway
// or its QuotaService is nil (for example when Redis is unconfigured).
func CheckBillingQuotaConfig(cfg *entities.Config, hasGateway, hasQuotaService bool) error {
	if cfg == nil {
		return errors.New("config is nil")
	}
	if cfg.Features.BillingEnabled && (!hasGateway || !hasQuotaService) {
		return errors.New("billing enabled but quota gateway or QuotaService is nil; refusing to start")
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

// ValidateSecurityConfig is invoked at startup. It blocks boot on critical problems and
// logs non-blocking warnings for weaker-but-acceptable settings.
func ValidateSecurityConfig(cfg *entities.Config, logger *Logger) error {
	if err := CheckSecurityConfig(cfg); err != nil {
		return err
	}

	ctx := context.Background()

	if len(strings.TrimSpace(cfg.JWTSecret)) < minRecommendedJWTSecretLength {
		logger.WithFields(ctx, map[string]interface{}{
			"component": "security_config",
			"env":       "JWT_SECRET",
			"blocking":  false,
		}).Warn(fmt.Sprintf("JWT_SECRET is shorter than %d characters; use a longer random value", minRecommendedJWTSecretLength))
	}

	if cfg.CORSEnabled {
		for _, origin := range cfg.CORSAllowedOrigins {
			if origin == "*" {
				logger.WithFields(ctx, map[string]interface{}{
					"component": "security_config",
					"env":       "CORS_ALLOWED_ORIGINS",
					"blocking":  false,
				}).Warn("CORS allows all origins; set CORS_ALLOWED_ORIGINS to explicit origins")
				break
			}
		}
	}

	if cfg.ClerkSecretKey != "" && cfg.ClerkWebhookSecret == "" {
		logger.WithFields(ctx, map[string]interface{}{
			"component": "security_config",
			"env":       "CLERK_WEBHOOK_SECRET",
			"blocking":  false,
		}).Warn("CLERK_WEBHOOK_SECRET is not set; Clerk webhooks will be rejected")
	}

	return nil
}
