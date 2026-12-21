package clients

import (
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestValidateSecurityConfig(t *testing.T) {
	db := edition.Features{CredentialStore: edition.CredentialStoreDB}
	if err := ValidateSecurityConfig(&entities.Config{EncryptionKey: strings.Repeat("k", 32), Features: db}); err != nil {
		t.Fatalf("valid key rejected: %v", err)
	}
	if err := ValidateSecurityConfig(&entities.Config{Features: db}); err == nil {
		t.Fatalf("empty key accepted when credential store is db")
	}
	if err := ValidateSecurityConfig(&entities.Config{EncryptionKey: "short", Features: db}); err == nil {
		t.Fatalf("short key accepted when credential store is db")
	}
	if err := ValidateSecurityConfig(&entities.Config{EncryptionKey: strings.Repeat("k", 32), Features: edition.Defaults(edition.Hosted)}); err != nil {
		t.Fatalf("hosted valid ENCRYPTION_KEY rejected: %v", err)
	}
	if err := ValidateSecurityConfig(&entities.Config{Features: edition.Defaults(edition.Hosted)}); err == nil {
		t.Fatalf("hosted missing ENCRYPTION_KEY must fail when CredentialStore != db")
	}
	if err := ValidateSecurityConfig(&entities.Config{EncryptionKey: "short", Features: edition.Defaults(edition.Hosted)}); err == nil {
		t.Fatalf("hosted short ENCRYPTION_KEY must fail when CredentialStore != db")
	}
}

func TestValidateSecurityConfig_RefusesQAMockProviderURLInProduction(t *testing.T) {
	validKey := strings.Repeat("k", 32)
	db := edition.Features{CredentialStore: edition.CredentialStoreDB}

	for _, env := range []string{"production", "PRODUCTION", "prod", "  Prod "} {
		err := ValidateSecurityConfig(&entities.Config{
			AppEnv:            env,
			EncryptionKey:     validKey,
			Features:          db,
			QAMockProviderURL: "http://127.0.0.1:9900",
		})
		if err == nil {
			t.Fatalf("expected ValidateSecurityConfig to fail when APP_ENV=%q and QA_MOCK_PROVIDER_URL is set", env)
		}
		// Must also refuse in hosted edition even without DB credential store.
		if err := ValidateSecurityConfig(&entities.Config{
			AppEnv:            env,
			Features:          edition.Defaults(edition.Hosted),
			QAMockProviderURL: "http://127.0.0.1:9900",
		}); err == nil {
			t.Fatalf("expected hosted ValidateSecurityConfig to refuse QA_MOCK_PROVIDER_URL when APP_ENV=%q", env)
		}
	}

	// Invalid mock URL must also fail startup validation in non-prod.
	if err := ValidateSecurityConfig(&entities.Config{
		AppEnv:            "development",
		EncryptionKey:     validKey,
		Features:          db,
		QAMockProviderURL: "ftp://invalid-scheme:9900",
	}); err == nil {
		t.Fatal("expected ValidateSecurityConfig to reject non-http(s) QA_MOCK_PROVIDER_URL")
	}

	// Non-prod with valid QA_MOCK_PROVIDER_URL must succeed.
	if err := ValidateSecurityConfig(&entities.Config{
		AppEnv:            "development",
		EncryptionKey:     validKey,
		Features:          db,
		QAMockProviderURL: "http://127.0.0.1:9900",
		QAMockSkipHosts:   []string{"api.richapi.ai"},
	}); err != nil {
		t.Fatalf("expected non-prod QA_MOCK_PROVIDER_URL to pass validation, got: %v", err)
	}
}
