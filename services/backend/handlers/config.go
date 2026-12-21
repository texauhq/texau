package handlers

import (
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/buildinfo"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// GetPublicConfig handles GET /api/v1/config (public).
// It reports deployment capabilities so the frontend can adapt (sign-in flow, billing UI, ...).
func (h *handler) GetPublicConfig(ctx *gin.Context) {
	ctx.Header("Cache-Control", "public, max-age=60")
	resp := BuildPublicConfig(h.config)
	if h.config.Features.AuthProvider == edition.AuthProviderLocal && !h.config.AllowSignup {
		open, err := h.service.SignupOpen(ctx.Request.Context())
		if err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Could not load configuration"})
			return
		}
		resp.AllowSignup = open
	}
	ctx.JSON(http.StatusOK, resp)
}

// BuildPublicConfig maps the server config to its public, secret-free representation.
func BuildPublicConfig(cfg *entities.Config) responses.PublicConfigResponse {
	f := cfg.Features
	aiProviders := []string{}
	for name, key := range map[string]string{
		"openai": cfg.OpenAIAPIKey, "anthropic": cfg.AnthropicAPIKey, "gemini": cfg.GeminiAPIKey,
		"perplexity": cfg.PerplexityAPIKey, "openrouter": cfg.OpenRouterAPIKey,
	} {
		if strings.TrimSpace(key) != "" {
			aiProviders = append(aiProviders, name)
		}
	}
	sort.Strings(aiProviders)
	return responses.PublicConfigResponse{
		Edition:            string(f.Edition),
		Version:            buildinfo.Version,
		Commit:             buildinfo.Commit,
		Auth:               responses.PublicAuthConfig{Provider: f.AuthProvider},
		BillingEnabled:     f.BillingEnabled,
		CopilotEnabled:     f.CopilotEnabled,
		RichAPIRequired:    !f.PlatformProvidersEnabled,
		EmailEnabled:       cfg.EmailConfigured(),
		AllowSignup:        cfg.Features.AuthProvider != edition.AuthProviderLocal || cfg.AllowSignup,
		AgentAccessEnabled: cfg.AgentAccessEnabled,
		Integrations: responses.PublicIntegrationsConfig{
			HubSpot:     cfg.HubSpotClientID != "" && cfg.HubSpotClientSecret != "",
			Pipedrive:   cfg.PipedriveClientID != "" && cfg.PipedriveClientSecret != "",
			GoHighLevel: cfg.GoHighLevelClientID != "" && cfg.GoHighLevelClientSecret != "",
		},
		AIProviders: aiProviders,
		Capabilities: responses.PublicCapabilitiesConfig{
			ActionBuilderAI: strings.TrimSpace(cfg.OpenAIAPIKey) != "",
		},
		Services: responses.PublicServicesConfig{
			Storage:      cfg.S3Bucket != "",
			Email:        cfg.EmailConfigured(),
			Analytics:    cfg.PostHogAPIKey != "" && !cfg.PostHogDisabled,
			FeatureFlags: cfg.GrowthbookClientKey != "",
			Tracing:      false, // no exporter exists in clients/tracing.go
		},
	}
}
