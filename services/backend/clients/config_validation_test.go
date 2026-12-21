package clients

import (
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// setRequiredEnv sets the env vars LoadConfig refuses to start without.
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_SECRET", strings.Repeat("s", 40))
	t.Setenv("CLERK_ISSUER", "https://clerk.example.com")
}

func TestCheckSecurityConfig(t *testing.T) {
	validKey := strings.Repeat("k", 32)
	db := edition.Features{CredentialStore: edition.CredentialStoreDB}
	hosted := edition.Defaults(edition.Hosted)
	cases := []struct {
		name    string
		cfg     entities.Config
		wantErr string
	}{
		{"valid db", entities.Config{JWTSecret: strings.Repeat("s", 40), EncryptionKey: validKey, Features: db}, ""},
		{"missing encryption key db", entities.Config{JWTSecret: strings.Repeat("s", 40), Features: db}, "ENCRYPTION_KEY is not set"},
		{"short encryption key db", entities.Config{JWTSecret: strings.Repeat("s", 40), EncryptionKey: "short", Features: db}, "exactly 32 bytes"},
		{"valid hosted", entities.Config{JWTSecret: strings.Repeat("s", 40), EncryptionKey: validKey, Features: hosted}, ""},
		{"hosted missing key fails", entities.Config{Features: hosted}, "ENCRYPTION_KEY is not set"},
		{"hosted short key fails", entities.Config{EncryptionKey: "short", Features: hosted}, "exactly 32 bytes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := c.cfg
			err := CheckSecurityConfig(&cfg)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("got %v, want error containing %q", err, c.wantErr)
			}
		})
	}
}

func TestLoadConfig_OSSCORSDefaultsToFrontendOrigin(t *testing.T) {
	t.Setenv("EDITION", "oss")
	t.Setenv("FRONTEND_URL", "https://app.example.com")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	setRequiredEnv(t)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "https://app.example.com" {
		t.Fatalf("oss CORSAllowedOrigins = %v", cfg.CORSAllowedOrigins)
	}
}

func TestLoadConfig_EditionDefaultsAndInternalServices(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("EMAILABLE_API_KEY", "emailable")
	t.Setenv("PROVIDER_SYNC_ENABLED", "true")
	t.Setenv("API_GATEWAY_ENABLED", "true")

	t.Setenv("EDITION", "oss")
	oss, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if oss.EmailableAPIKey != "" || oss.ProviderSyncEnabled || oss.APIGatewayEnabled {
		t.Fatalf("oss must disable TexAu-internal services")
	}

	t.Setenv("EDITION", "bogus")
	if _, err := LoadConfig(); err == nil {
		t.Fatalf("invalid EDITION must fail")
	}
}

func TestLoadConfig_QAMockProviderSettings(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("QA_MOCK_PROVIDER_URL", "http://127.0.0.1:9900")
	t.Setenv("QA_MOCK_SKIP_HOSTS", "api.richapi.ai, OpenRouter.ai ")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.QAMockProviderURL != "http://127.0.0.1:9900" {
		t.Fatalf("QAMockProviderURL = %q, want http://127.0.0.1:9900", cfg.QAMockProviderURL)
	}
	if len(cfg.QAMockSkipHosts) != 2 || cfg.QAMockSkipHosts[0] != "api.richapi.ai" || cfg.QAMockSkipHosts[1] != "openrouter.ai" {
		t.Fatalf("QAMockSkipHosts = %v", cfg.QAMockSkipHosts)
	}
}

func TestCheckSecurityConfig_RefusesQAMockProviderURLInProduction(t *testing.T) {
	validKey := strings.Repeat("k", 32)
	db := edition.Features{CredentialStore: edition.CredentialStoreDB}
	hosted := edition.Defaults(edition.Hosted)

	for _, env := range []string{"production", "PRODUCTION", "prod", "  Prod "} {
		if err := CheckSecurityConfig(&entities.Config{
			AppEnv:            env,
			JWTSecret:         strings.Repeat("s", 40),
			EncryptionKey:     validKey,
			Features:          db,
			QAMockProviderURL: "http://127.0.0.1:9900",
		}); err == nil {
			t.Fatalf("expected db CheckSecurityConfig to refuse QA_MOCK_PROVIDER_URL when APP_ENV=%q", env)
		}
		if err := CheckSecurityConfig(&entities.Config{
			AppEnv:            env,
			Features:          hosted,
			QAMockProviderURL: "http://127.0.0.1:9900",
		}); err == nil {
			t.Fatalf("expected hosted CheckSecurityConfig to refuse QA_MOCK_PROVIDER_URL when APP_ENV=%q", env)
		}
	}

	if err := CheckSecurityConfig(&entities.Config{
		AppEnv:            "development",
		EncryptionKey:     validKey,
		Features:          db,
		QAMockProviderURL: "ftp://invalid:9900",
	}); err == nil {
		t.Fatal("expected CheckSecurityConfig to reject non-http(s) QA_MOCK_PROVIDER_URL")
	}

	if err := CheckSecurityConfig(&entities.Config{
		AppEnv:            "development",
		EncryptionKey:     validKey,
		Features:          db,
		QAMockProviderURL: "http://127.0.0.1:9900",
		QAMockSkipHosts:   []string{"api.richapi.ai"},
	}); err != nil {
		t.Fatalf("expected valid non-prod QA mock config to pass CheckSecurityConfig, got %v", err)
	}
}

func TestCheckBillingQuotaConfig(t *testing.T) {
	billingOn := &entities.Config{Features: edition.Features{BillingEnabled: true}}
	billingOff := &entities.Config{Features: edition.Features{BillingEnabled: false}}

	if err := CheckBillingQuotaConfig(billingOn, false, false); err == nil {
		t.Fatal("expected error when BillingEnabled=true and gateway is nil")
	}
	if err := CheckBillingQuotaConfig(billingOn, true, false); err == nil {
		t.Fatal("expected error when BillingEnabled=true and QuotaService is nil")
	}
	if err := CheckBillingQuotaConfig(billingOn, true, true); err != nil {
		t.Fatalf("unexpected error when BillingEnabled=true and QuotaService is present: %v", err)
	}
	if err := CheckBillingQuotaConfig(billingOff, false, false); err != nil {
		t.Fatalf("unexpected error when BillingEnabled=false: %v", err)
	}
}

func TestLoadConfig_LocalGeneratorOSSOnly(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("EDITION", "oss")
	t.Setenv("LOCAL_AI_MODEL", "test")
	t.Setenv("LOCAL_AI_BASE_URL", "http://user:pass@localhost/v1")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("accepted credentials in URL")
	}
	t.Setenv("LOCAL_AI_BASE_URL", "http://localhost:11434/v1")
	cfg, err := LoadConfig()
	if err != nil || cfg.LocalAIModel != "test" {
		t.Fatalf("OSS local generator: %v", err)
	}
}
