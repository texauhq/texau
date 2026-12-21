package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// TestAI directly executes AI prompts with value substitution. A promptId resolves only
// to a prompt of workspaceID or a system prompt.
func (s *service) TestAI(ctx context.Context, workspaceID string, tableID string, req *requests.TestAIRequest) (*responses.TestAIResponse, error) {
	// Validate source type requirements
	if req.Source == "" {
		req.Source = "user" // Default to user
	}

	// Fetch prompts from database if promptId is provided
	var storedPrompt *models.Prompt
	if req.PromptID != "" {
		prompt, err := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, req.PromptID)
		if err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"prompt_id": req.PromptID,
			}).Error("Failed to get prompt from database")
			return nil, fmt.Errorf("failed to get prompt: %w", err)
		}

		storedPrompt = prompt

		// Override userPrompt and systemPrompt with values from the database
		req.UserPrompt = prompt.UserPrompt
		req.SystemPrompt = prompt.SystemPrompt
		req.Source = string(prompt.Source)

		// Override modelID if not explicitly provided
		if req.ModelID == "" {
			req.ModelID = prompt.ModelID
		}

		// Override use_web_search if not explicitly provided in request
		if req.UseWebSearch == nil {
			req.UseWebSearch = &prompt.UseWebSearch
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"prompt_id":      req.PromptID,
			"prompt_name":    prompt.Name,
			"model_id":       req.ModelID,
			"use_web_search": *req.UseWebSearch,
			"source":         prompt.Source,
		}).Info("Using prompts from database")
	} else {
		// source:user requires userPrompt
		if req.Source == "user" && req.UserPrompt == "" {
			return nil, fmt.Errorf("userPrompt is required for source:user prompts")
		}
		// source:system can have empty userPrompt if it uses valueMapping from column config
		if req.Source == "system" && req.UserPrompt == "" && len(req.ValueMapping) == 0 {
			return nil, fmt.Errorf("for source:system, either userPrompt or valueMapping must be provided")
		}
	}

	// Get AI model from database
	model, err := s.repo.GetAIModelByID(ctx, req.ModelID)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"model_id": req.ModelID,
		}).Error("Failed to get AI model")
		return nil, fmt.Errorf("failed to get AI model: %w", err)
	}

	if !model.IsActive {
		return nil, fmt.Errorf("AI model is not active")
	}

	apiKey, err := s.resolveAIProviderAPIKey(ctx, workspaceID, model.Provider)
	if err != nil {
		if s.logger != nil {
			s.logger.WithFields(ctx, map[string]interface{}{
				"provider": model.Provider,
				"error":    err.Error(),
			}).Error("API key not configured for provider")
		}
		return nil, err
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"model_id":           req.ModelID,
		"provider":           model.Provider,
		"model_key":          model.ModelKey,
		"value_mapping_size": len(req.ValueMapping),
	}).Info("Testing AI with direct provider call")

	// Execute AI test
	result := s.executeAITest(ctx, req, storedPrompt, model, apiKey)

	return &responses.TestAIResponse{
		Results: []responses.TestAIRowResult{result},
	}, nil
}

// executeAITest executes the AI API call with value substitution
func (s *service) executeAITest(
	ctx context.Context,
	req *requests.TestAIRequest,
	prompt *models.Prompt,
	model *models.AIModel,
	apiKey string,
) responses.TestAIRowResult {
	result := responses.TestAIRowResult{}

	// First, resolve input mapping (variable names to keys) if provided
	processedPrompt := req.UserPrompt
	if len(req.InputMapping) > 0 {
		processedPrompt = s.resolveInputMapping(req.UserPrompt, req.InputMapping)
		s.logger.WithFields(ctx, map[string]interface{}{
			"original_prompt": req.UserPrompt,
			"resolved_prompt": processedPrompt,
		}).Debug("Resolved input mapping in prompt")
	}

	// Substitute values in user prompt
	substitutedPrompt := s.substituteValueMapping(processedPrompt, req.ValueMapping)

	s.logger.WithFields(ctx, map[string]interface{}{
		"original_length":    len(req.UserPrompt),
		"substituted_length": len(substitutedPrompt),
	}).Debug("Substituted values in prompt")

	// Validate input character length - prefer DB value, fall back to request payload
	maxInputChars := model.MaxInputCharacter
	if maxInputChars == 0 {
		maxInputChars = req.MaxInputCharacter
	}
	if maxInputChars > 0 && len(substitutedPrompt) > maxInputChars {
		s.logger.WithFields(ctx, map[string]interface{}{
			"prompt_length": len(substitutedPrompt),
			"max_allowed":   maxInputChars,
		}).Warn("Prompt too large")
		errorMsg := fmt.Sprintf("prompt too large (%d characters). Maximum allowed: %d characters",
			len(substitutedPrompt), maxInputChars)
		result.Error = &errorMsg
		return result
	}

	// Get temperature - use from request or default to 0.1
	temperature := 0.1
	if req.Temperature != nil {
		temperature = *req.Temperature
	}

	// Get max output tokens - prefer DB value, fall back to request payload
	maxOutputTokens := model.MaxOutputTokens
	if maxOutputTokens == 0 {
		maxOutputTokens = req.MaxOutputTokens
	}

	// Create AI provider
	provider, err := s.getAIProvider(model.Provider)
	if err != nil {
		errorMsg := fmt.Sprintf("failed to create AI provider: %v", err)
		result.Error = &errorMsg
		return result
	}

	// Build provider request
	// Determine if web search should be used (default to false if not specified)
	use_web_search := false
	if req.UseWebSearch != nil {
		use_web_search = *req.UseWebSearch
	}

	providerReq := &ai.ProviderRequest{
		SystemPrompt:    req.SystemPrompt,
		UserPrompt:      substitutedPrompt,
		Temperature:     temperature,
		MaxOutputTokens: maxOutputTokens,
		OutputType:      "text",
		APIKey:          apiKey,
		ModelKey:        model.ModelKey,
		UseWebSearch:    use_web_search,
	}

	// Parse Perplexity-specific fields from prompt's OutputColumnFormat (JSONB)
	if prompt != nil {
		if len(prompt.OutputColumnFormat) > 0 {
			var outputColFormat map[string]interface{}
			if err := json.Unmarshal(prompt.OutputColumnFormat, &outputColFormat); err == nil {
				// Extract tools (e.g., web_search)
				if toolsRaw, ok := outputColFormat["tools"]; ok {
					if toolsList, ok := toolsRaw.([]interface{}); ok {
						for _, t := range toolsList {
							if toolMap, ok := t.(map[string]interface{}); ok {
								if toolType, ok := toolMap["type"].(string); ok {
									providerReq.Tools = append(providerReq.Tools, ai.ToolConfig{Type: toolType})
								}
							}
						}
					}
				}
				// Extract response_format (e.g., json_schema)
				if rfRaw, ok := outputColFormat["response_format"]; ok {
					if rfMap, ok := rfRaw.(map[string]interface{}); ok {
						rf := &ai.ResponseFormatConfig{}
						if rfType, ok := rfMap["type"].(string); ok {
							rf.Type = rfType
						}
						if jsRaw, ok := rfMap["json_schema"]; ok {
							if jsMap, ok := jsRaw.(map[string]interface{}); ok {
								rf.JSONSchema = &ai.JSONSchemaConfig{
									Schema: jsMap["schema"],
								}
								if name, ok := jsMap["name"].(string); ok {
									rf.JSONSchema.Name = name
								}
							}
						}
						providerReq.ResponseFormat = rf
						providerReq.OutputType = "json"
					}
				}
				// Extract search_domain_filter
				if sdfRaw, ok := outputColFormat["search_domain_filter"]; ok {
					if sdfList, ok := sdfRaw.([]interface{}); ok {
						for _, domain := range sdfList {
							if domainStr, ok := domain.(string); ok && domainStr != "" {
								providerReq.SearchDomainFilter = append(providerReq.SearchDomainFilter, domainStr)
							}
						}
					}
				}
				// Extract search_recency_filter
				if srfRaw, ok := outputColFormat["search_recency_filter"]; ok {
					if srf, ok := srfRaw.(string); ok {
						providerReq.SearchRecencyFilter = srf
					}
				}
			}
		}
	}

	// Backward-compatible toggle: if use_web_search is true, ensure web_search tool is enabled.
	if use_web_search {
		hasWebSearchTool := false
		for _, tool := range providerReq.Tools {
			if tool.Type == "web_search" {
				hasWebSearchTool = true
				break
			}
		}
		if !hasWebSearchTool {
			providerReq.Tools = append(providerReq.Tools, ai.ToolConfig{Type: "web_search"})
		}
		s.logger.WithFields(ctx, map[string]interface{}{
			"provider": model.Provider,
			"model":    model.ModelKey,
		}).Info("Executing AI call with web_search enabled")
	}

	// Execute AI API call
	startTime := time.Now()
	resp, err := provider.Call(ctx, providerReq)
	duration := time.Since(startTime)

	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"provider":    model.Provider,
			"model_key":   model.ModelKey,
			"duration_ms": duration.Milliseconds(),
		}).Error("AI API call failed")
		errorMsg := fmt.Sprintf("AI API call failed: %v", err)
		result.Error = &errorMsg
		return result
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"provider":       model.Provider,
		"model_key":      model.ModelKey,
		"tokens_used":    resp.TokensUsed,
		"input_tokens":   resp.InputTokens,
		"output_tokens":  resp.OutputTokens,
		"duration_ms":    duration.Milliseconds(),
		"content_length": len(resp.Content),
	}).Info("AI API call successful")

	result.Content = resp.Content
	return result
}

// substituteValueMapping replaces {{columnKey}} and {{columnKey?}} placeholders with values from the mapping.
// Optional placeholders (suffixed with ?) are substituted with an empty string when the key has no value,
// rather than being left as literal {{...}} text in the prompt sent to the AI provider.
func (s *service) substituteValueMapping(prompt string, valueMapping map[string]string) string {
	pattern := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	result := pattern.ReplaceAllStringFunc(prompt, func(match string) string {
		key := strings.TrimSpace(match[2 : len(match)-2])

		isOptional := strings.HasSuffix(key, "?")
		lookupKey := key
		if isOptional {
			lookupKey = strings.TrimSuffix(key, "?")
		}

		if value, exists := valueMapping[lookupKey]; exists {
			return value
		}

		if isOptional {
			return ""
		}

		return match
	})

	return result
}

// resolveInputMapping replaces {{variable_name}} with {{key}} using the inputMapping
func (s *service) resolveInputMapping(prompt string, inputMapping map[string]string) string {
	// Regex pattern to match {{variable_name}}
	pattern := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	result := pattern.ReplaceAllStringFunc(prompt, func(match string) string {
		// Extract the variable name (remove {{ and }})
		variableName := match[2 : len(match)-2]

		// Look up the key in the input mapping
		if key, exists := inputMapping[variableName]; exists {
			return "{{" + key + "}}"
		}

		// If not found in mapping, return as is (might be a direct key)
		return match
	})

	return result
}

// getAIProvider creates an AI provider instance based on the provider name
func (s *service) getAIProvider(providerName string) (ai.Provider, error) {
	if s.aiProviderFactory != nil {
		return s.aiProviderFactory.GetProvider(strings.TrimSpace(strings.ToLower(providerName)))
	}
	factory := newCatalogAIProviderFactory(s.config, 5*time.Minute)
	return factory.GetProvider(strings.TrimSpace(strings.ToLower(providerName)))
}

// onlyPlatformAIKeys reports whether AI calls must run on TexAu's key. On hosted, a key that the
// workspace connected for an AI provider is never used.
func onlyPlatformAIKeys(cfg *entities.Config) bool {
	return cfg != nil && cfg.Features.PlatformProvidersEnabled
}

// errTexauAIKeyMissing is returned on hosted when TexAu has no key for the AI provider. Only TexAu
// can fix it, so the message does not ask for a key.
func errTexauAIKeyMissing() error {
	return backenderr.NewDomainError(backenderr.CodeUnavailable, "AI is not available right now. Contact TexAu support.", http.StatusServiceUnavailable, nil)
}

// resolveAIProviderAPIKey resolves an API key for the given AI provider. On self-host the
// workspace's own key comes before the environment and system keys. Hosted uses only the latter.
func (s *service) resolveAIProviderAPIKey(ctx context.Context, workspaceID, provider string) (string, error) {
	providerKey := strings.TrimSpace(strings.ToLower(provider))
	switch providerKey {
	case "openrouter", "openai", "anthropic", "gemini", "perplexity":
	default:
		return "", fmt.Errorf("unsupported AI provider: %s", provider)
	}

	if byokKey := resolveWorkspaceBYOKAIKey(ctx, s.config, s.repo, s.secretsManagerClient, workspaceID, providerKey); byokKey != "" {
		return byokKey, nil
	}

	if envKey := envAIKeyForProvider(s.config, providerKey); envKey != "" {
		return envKey, chargeSystemAIKey(ctx, s.config, s.redisClient, workspaceID)
	}

	if sysKey := resolveSystemAIKey(ctx, s.secretsManagerClient, s.config, providerKey); sysKey != "" {
		return sysKey, chargeSystemAIKey(ctx, s.config, s.redisClient, workspaceID)
	}

	if onlyPlatformAIKeys(s.config) {
		s.logger.WithFields(ctx, map[string]interface{}{"workspace_id": workspaceID, "provider": providerKey}).Error("No TexAu key configured for an AI provider")
		return "", errTexauAIKeyMissing()
	}
	return "", backenderr.NewAIKeyNotConnectedError(aiProviderDisplayName(providerKey))
}

func aiProviderDisplayName(provider string) string {
	switch provider {
	case "openrouter":
		return "OpenRouter"
	case "openai":
		return "OpenAI"
	case "anthropic":
		return "Anthropic"
	case "gemini":
		return "Gemini"
	case "perplexity":
		return "Perplexity"
	}
	return provider
}

func envAIKeyForProvider(cfg *entities.Config, provider string) string {
	if cfg == nil {
		return ""
	}
	switch strings.TrimSpace(strings.ToLower(provider)) {
	case "openrouter":
		return strings.TrimSpace(cfg.OpenRouterAPIKey)
	case "openai":
		return strings.TrimSpace(cfg.OpenAIAPIKey)
	case "anthropic":
		return strings.TrimSpace(cfg.AnthropicAPIKey)
	case "gemini":
		return strings.TrimSpace(cfg.GeminiAPIKey)
	case "perplexity":
		return strings.TrimSpace(cfg.PerplexityAPIKey)
	default:
		return ""
	}
}

// resolveWorkspaceBYOKAIKey returns the workspace's own key for the provider, or "" when there is
// none or the edition does not use it.
func resolveWorkspaceBYOKAIKey(
	ctx context.Context,
	cfg *entities.Config,
	repo data.RepositoryManager,
	sm secretsmanager.Client,
	workspaceID string,
	provider string,
) string {
	if onlyPlatformAIKeys(cfg) || repo == nil || sm == nil || strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(provider) == "" {
		return ""
	}
	pkg, err := repo.GetActionPackageByKey(ctx, strings.TrimSpace(strings.ToLower(provider)))
	if err != nil || pkg == nil {
		return ""
	}
	conn, err := repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, pkg.ID)
	if err != nil || conn == nil || !conn.IsActive || conn.VerificationStatus != models.VerificationStatusVerified {
		return ""
	}
	keyName := fmt.Sprintf("%s/%s", workspaceID, pkg.ID)
	if conn.ExternalSecretReference != nil && strings.TrimSpace(*conn.ExternalSecretReference) != "" {
		keyName = strings.TrimSpace(*conn.ExternalSecretReference)
	}
	raw, err := sm.Get(ctx, conn.OrganizationID, keyName)
	if err != nil {
		return ""
	}
	return extractSecretAPIKey(raw)
}

func resolveSystemAIKey(ctx context.Context, sm secretsmanager.Client, cfg *entities.Config, provider string) string {
	if sm == nil || cfg == nil || cfg.TexauOrganizationID == "" || cfg.TexauWorkspaceID == "" || provider == "" {
		return ""
	}
	raw, err := sm.Get(ctx, cfg.TexauOrganizationID, cfg.TexauWorkspaceID+"/"+strings.TrimSpace(strings.ToLower(provider)))
	if err != nil {
		return ""
	}
	return extractSecretAPIKey(raw)
}

func extractSecretAPIKey(raw interface{}) string {
	if raw == nil {
		return ""
	}
	switch v := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return ""
		}
		if strings.HasPrefix(trimmed, "{") {
			var parsed map[string]interface{}
			if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
				if extracted := extractSecretAPIKeyFromMap(parsed); extracted != "" {
					return extracted
				}
			}
		}
		return trimmed
	case map[string]interface{}:
		return extractSecretAPIKeyFromMap(v)
	default:
		return ""
	}
}

func extractSecretAPIKeyFromMap(m map[string]interface{}) string {
	for _, field := range []string{"api_key", "apiKey", "access_token", "token", "Authorization"} {
		if val, ok := m[field].(string); ok && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	return ""
}
