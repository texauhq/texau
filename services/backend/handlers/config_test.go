package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/buildinfo"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

func TestBuildPublicConfig_HostedAndOSS(t *testing.T) {
	hosted := BuildPublicConfig(&entities.Config{Features: edition.Defaults(edition.Hosted)})
	if hosted.Edition != "hosted" || hosted.Auth.Provider != "clerk" || !hosted.BillingEnabled || !hosted.CopilotEnabled || hosted.RichAPIRequired {
		t.Fatalf("unexpected hosted config: %+v", hosted)
	}

	oss := BuildPublicConfig(&entities.Config{Features: edition.Defaults(edition.OSS)})
	if oss.Edition != "oss" || oss.Auth.Provider != "local" || oss.BillingEnabled || oss.CopilotEnabled || !oss.RichAPIRequired {
		t.Fatalf("unexpected oss config: %+v", oss)
	}
}

func TestGetPublicConfig_NeverLeaksSecrets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secrets := []string{"jwt-secret-value", "enc-key-value", "sk_live_stripe", "clerk-secret", "hubspot-secret", "re_resend_key", "phc_posthog_secret", "gb_sdk_secret"}
	cfg := &entities.Config{
		Features:            edition.Defaults(edition.Hosted),
		JWTSecret:           secrets[0],
		EncryptionKey:       secrets[1],
		ClerkSecretKey:      secrets[3],
		HubSpotClientID:     "hubspot-id",
		HubSpotClientSecret: secrets[4],
		EmailProvider:       "resend",
		ResendAPIKey:        secrets[5],
		PostHogAPIKey:       secrets[6],
		GrowthbookClientKey: secrets[7],
	}
	h := &handler{config: cfg}

	router := gin.New()
	router.GET("/api/v1/config", h.GetPublicConfig)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/config", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, s := range append(secrets, "hubspot-id") {
		if strings.Contains(body, s) {
			t.Fatalf("response leaks %q: %s", s, body)
		}
	}

	var got responses.PublicConfigResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.Integrations.HubSpot || got.Integrations.Pipedrive || !got.EmailEnabled {
		t.Fatalf("unexpected capabilities: %+v", got)
	}
}

func TestBuildPublicConfig_EmailSMTP(t *testing.T) {
	on := BuildPublicConfig(&entities.Config{
		EmailProvider: "smtp",
		SMTPHost:      "smtp.example.com",
		SMTPFrom:      "noreply@example.com",
	})
	if !on.EmailEnabled {
		t.Fatal("smtp with host and from should set EmailEnabled")
	}

	missingFrom := BuildPublicConfig(&entities.Config{
		EmailProvider: "smtp",
		SMTPHost:      "smtp.example.com",
	})
	if missingFrom.EmailEnabled {
		t.Fatal("smtp without SMTPFrom should not set EmailEnabled")
	}

	none := BuildPublicConfig(&entities.Config{
		EmailProvider: "none",
		SMTPHost:      "smtp.example.com",
		SMTPFrom:      "noreply@example.com",
	})
	if none.EmailEnabled {
		t.Fatal("none provider should not set EmailEnabled")
	}
}

func TestBuildPublicConfig_Services(t *testing.T) {
	unset := BuildPublicConfig(&entities.Config{})
	if unset.Services != (responses.PublicServicesConfig{}) {
		t.Fatalf("unset services: %+v", unset.Services)
	}

	on := BuildPublicConfig(&entities.Config{
		S3Bucket:            "bucket",
		PostHogAPIKey:       "ph",
		GrowthbookClientKey: "gb",
	})
	if !on.Services.Storage || !on.Services.Analytics || !on.Services.FeatureFlags {
		t.Fatalf("expected storage/analytics/featureFlags true: %+v", on.Services)
	}
	if on.Services.Email || on.Services.Tracing {
		t.Fatalf("email and tracing must stay false: %+v", on.Services)
	}

	disabled := BuildPublicConfig(&entities.Config{
		S3Bucket:            "bucket",
		PostHogAPIKey:       "ph",
		PostHogDisabled:     true,
		GrowthbookClientKey: "gb",
	})
	if disabled.Services.Analytics {
		t.Fatal("PostHogDisabled must force analytics false")
	}
	if !disabled.Services.Storage || !disabled.Services.FeatureFlags {
		t.Fatalf("other flags: %+v", disabled.Services)
	}
}

// signupOpenService answers the one question GET /config asks the service layer.
type signupOpenService struct {
	services.Service
	open bool
	err  error
}

func (s *signupOpenService) SignupOpen(ctx context.Context) (bool, error) { return s.open, s.err }

func TestGetPublicConfig_AllowSignup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name        string
		features    edition.Features
		allowSignup bool
		noUsers     bool
		want        bool
	}{
		{"local open", edition.Defaults(edition.OSS), true, false, true},
		{"local closed with users", edition.Defaults(edition.OSS), false, false, false},
		{"local closed with no users", edition.Defaults(edition.OSS), false, true, true},
		{"clerk", edition.Defaults(edition.Hosted), false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &handler{
				config:  &entities.Config{Features: tc.features, AllowSignup: tc.allowSignup},
				service: &signupOpenService{open: tc.noUsers},
			}
			router := gin.New()
			router.GET("/api/v1/config", h.GetPublicConfig)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/config", nil))

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			var got map[string]interface{}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got["allowSignup"] != tc.want {
				t.Fatalf("allowSignup = %v, want %v", got["allowSignup"], tc.want)
			}
		})
	}
}

func TestBuildPublicConfig_IncludesBuildIdentity(t *testing.T) {
	version, commit := buildinfo.Version, buildinfo.Commit
	buildinfo.Version = "0.2.0"
	buildinfo.Commit = strings.Repeat("a", 40)
	t.Cleanup(func() { buildinfo.Version, buildinfo.Commit = version, commit })

	resp := BuildPublicConfig(&entities.Config{Features: edition.Defaults(edition.OSS)})
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Version != "0.2.0" || resp.Commit != buildinfo.Commit || !strings.Contains(string(raw), `"commit":"`+buildinfo.Commit+`"`) {
		t.Fatalf("build identity missing from %s", raw)
	}
}

func TestBuildPublicConfig_AIProviders(t *testing.T) {
	none := BuildPublicConfig(&entities.Config{})
	if none.AIProviders == nil || len(none.AIProviders) != 0 {
		t.Fatalf("want empty non-nil list, got %#v", none.AIProviders)
	}
	got := BuildPublicConfig(&entities.Config{PerplexityAPIKey: "k", OpenAIAPIKey: " "}).AIProviders
	if len(got) != 1 || got[0] != "perplexity" {
		t.Fatalf("got %#v", got)
	}
}

func TestBuildPublicConfig_ActionBuilderAICapability(t *testing.T) {
	off := BuildPublicConfig(&entities.Config{})
	if off.Capabilities.ActionBuilderAI {
		t.Fatal("expected capabilities.actionBuilderAI false when OpenAIAPIKey is empty")
	}

	whitespace := BuildPublicConfig(&entities.Config{OpenAIAPIKey: "   "})
	if whitespace.Capabilities.ActionBuilderAI {
		t.Fatal("expected capabilities.actionBuilderAI false when OpenAIAPIKey is whitespace")
	}

	syntheticKey := "sk-" + "test-" + "secret-openai-key"
	on := BuildPublicConfig(&entities.Config{OpenAIAPIKey: syntheticKey})
	if !on.Capabilities.ActionBuilderAI {
		t.Fatal("expected capabilities.actionBuilderAI true when OpenAIAPIKey is configured")
	}
	raw, err := json.Marshal(on)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"capabilities":{"actionBuilderAI":true}`) {
		t.Fatalf("expected capabilities.actionBuilderAI in JSON: %s", raw)
	}
	if strings.Contains(string(raw), syntheticKey) {
		t.Fatalf("OpenAIAPIKey leaked in public config JSON: %s", raw)
	}
}
