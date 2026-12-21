package ai

import (
	"context"
	"testing"
)

func TestNewProviderFactory(t *testing.T) {
	factory := NewProviderFactory()

	if factory == nil {
		t.Fatal("NewProviderFactory() returned nil")
	}

	// Test that all expected providers are registered
	providers := []string{"openai", "anthropic", "gemini", "perplexity", "openrouter"}
	for _, providerName := range providers {
		t.Run("has_"+providerName, func(t *testing.T) {
			provider, err := factory.GetProvider(providerName)
			if err != nil {
				t.Errorf("GetProvider(%q) unexpected error: %v", providerName, err)
			}
			if provider == nil {
				t.Errorf("GetProvider(%q) returned nil provider", providerName)
			}
			if provider.GetProviderName() != providerName {
				t.Errorf("GetProviderName() = %q, want %q", provider.GetProviderName(), providerName)
			}
		})
	}
}

func TestProviderFactory_GetProvider(t *testing.T) {
	factory := NewProviderFactory()

	tests := []struct {
		name         string
		providerName string
		wantErr      bool
	}{
		{
			name:         "perplexity provider",
			providerName: "perplexity",
			wantErr:      false,
		},
		{
			name:         "openai provider",
			providerName: "openai",
			wantErr:      false,
		},
		{
			name:         "anthropic provider",
			providerName: "anthropic",
			wantErr:      false,
		},
		{
			name:         "gemini provider",
			providerName: "gemini",
			wantErr:      false,
		},
		{
			name:         "openrouter provider",
			providerName: "openrouter",
			wantErr:      false,
		},
		{
			name:         "unknown provider",
			providerName: "unknown",
			wantErr:      true,
		},
		{
			name:         "empty provider name",
			providerName: "",
			wantErr:      true,
		},
		{
			name:         "invalid provider name",
			providerName: "gpt-5",
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := factory.GetProvider(tt.providerName)

			if tt.wantErr {
				if err == nil {
					t.Errorf("GetProvider(%q) expected error, got nil", tt.providerName)
				}
				if provider != nil {
					t.Errorf("GetProvider(%q) expected nil provider on error, got %v", tt.providerName, provider)
				}
			} else {
				if err != nil {
					t.Errorf("GetProvider(%q) unexpected error: %v", tt.providerName, err)
				}
				if provider == nil {
					t.Errorf("GetProvider(%q) returned nil provider", tt.providerName)
				}
			}
		})
	}
}

func TestProviderRequest_Structure(t *testing.T) {
	// Test that ProviderRequest can be created with expected fields
	req := &ProviderRequest{
		SystemPrompt:    "You are a helpful assistant",
		UserPrompt:      "What is 2+2?",
		Temperature:     0.7,
		MaxOutputTokens: 1000,
		OutputType:      "text",
		APIKey:          "test-api-key",
		ModelKey:        "gpt-4",
	}

	if req.SystemPrompt != "You are a helpful assistant" {
		t.Error("SystemPrompt not set correctly")
	}
	if req.UserPrompt != "What is 2+2?" {
		t.Error("UserPrompt not set correctly")
	}
	if req.Temperature != 0.7 {
		t.Error("Temperature not set correctly")
	}
	if req.MaxOutputTokens != 1000 {
		t.Error("MaxOutputTokens not set correctly")
	}
	if req.OutputType != "text" {
		t.Error("OutputType not set correctly")
	}
	if req.APIKey != "test-api-key" {
		t.Error("APIKey not set correctly")
	}
	if req.ModelKey != "gpt-4" {
		t.Error("ModelKey not set correctly")
	}
}

func TestProviderResponse_Structure(t *testing.T) {
	// Test that ProviderResponse can be created with expected fields
	resp := &ProviderResponse{
		Content:        "The answer is 4",
		TokensUsed:     100,
		InputTokens:    20,
		OutputTokens:   80,
		FinishReason:   "stop",
		RawResponse:    `{"content": "The answer is 4"}`,
		CachedResponse: false,
	}

	if resp.Content != "The answer is 4" {
		t.Error("Content not set correctly")
	}
	if resp.TokensUsed != 100 {
		t.Error("TokensUsed not set correctly")
	}
	if resp.InputTokens != 20 {
		t.Error("InputTokens not set correctly")
	}
	if resp.OutputTokens != 80 {
		t.Error("OutputTokens not set correctly")
	}
	if resp.FinishReason != "stop" {
		t.Error("FinishReason not set correctly")
	}
	if resp.RawResponse != `{"content": "The answer is 4"}` {
		t.Error("RawResponse not set correctly")
	}
	if resp.CachedResponse != false {
		t.Error("CachedResponse not set correctly")
	}
}

func TestModelConfig_Structure(t *testing.T) {
	maxTokens := 4096
	config := &ModelConfig{
		ModelID:           "model-123",
		ModelKey:          "gpt-4",
		Provider:          "openai",
		Name:              "GPT-4",
		MaxTokens:         &maxTokens,
		MaxInputCharacter: 8000,
		MaxOutputTokens:   2000,
		IsActive:          true,
	}

	if config.ModelID != "model-123" {
		t.Error("ModelID not set correctly")
	}
	if config.ModelKey != "gpt-4" {
		t.Error("ModelKey not set correctly")
	}
	if config.Provider != "openai" {
		t.Error("Provider not set correctly")
	}
	if config.Name != "GPT-4" {
		t.Error("Name not set correctly")
	}
	if config.MaxTokens == nil || *config.MaxTokens != 4096 {
		t.Error("MaxTokens not set correctly")
	}
	if config.MaxInputCharacter != 8000 {
		t.Error("MaxInputCharacter not set correctly")
	}
	if config.MaxOutputTokens != 2000 {
		t.Error("MaxOutputTokens not set correctly")
	}
	if config.IsActive != true {
		t.Error("IsActive not set correctly")
	}
}

func TestPromptConfig_Structure(t *testing.T) {
	config := &PromptConfig{
		PromptID:           "prompt-123",
		Name:               "Test Prompt",
		ModelID:            "model-123",
		UserPrompt:         "User prompt text",
		SystemPrompt:       "System prompt text",
		Temperature:        "0.7",
		MaxOutputTokens:    1000,
		MaxInputCharacter:  5000,
		CreditCostEstimate: 10,
		OutputType:         "json",
		OutputColumnFormat: map[string]interface{}{"type": "object"},
	}

	if config.PromptID != "prompt-123" {
		t.Error("PromptID not set correctly")
	}
	if config.Name != "Test Prompt" {
		t.Error("Name not set correctly")
	}
	if config.ModelID != "model-123" {
		t.Error("ModelID not set correctly")
	}
	if config.Temperature != "0.7" {
		t.Error("Temperature not set correctly")
	}
	if config.MaxOutputTokens != 1000 {
		t.Error("MaxOutputTokens not set correctly")
	}
	if config.OutputType != "json" {
		t.Error("OutputType not set correctly")
	}
}

func TestRetryConfig_Structure(t *testing.T) {
	config := &RetryConfig{
		MaxRetries:        3,
		RetryDelaySeconds: 5,
		RetryableErrors:   []string{"timeout", "rate_limit"},
	}

	if config.MaxRetries != 3 {
		t.Error("MaxRetries not set correctly")
	}
	if config.RetryDelaySeconds != 5 {
		t.Error("RetryDelaySeconds not set correctly")
	}
	if len(config.RetryableErrors) != 2 {
		t.Error("RetryableErrors length not correct")
	}
}

// Mock provider for testing
type mockProvider struct {
	name string
}

func (m *mockProvider) Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error) {
	return &ProviderResponse{
		Content:      "mock response",
		TokensUsed:   10,
		InputTokens:  5,
		OutputTokens: 5,
		FinishReason: "stop",
	}, nil
}

func (m *mockProvider) ValidateConfig(config *ModelConfig) error {
	return nil
}

func (m *mockProvider) GetProviderName() string {
	return m.name
}

func TestProvider_Interface(t *testing.T) {
	// Test that mockProvider implements Provider interface
	var _ Provider = (*mockProvider)(nil)

	provider := &mockProvider{name: "mock"}

	// Test GetProviderName
	if provider.GetProviderName() != "mock" {
		t.Errorf("GetProviderName() = %q, want %q", provider.GetProviderName(), "mock")
	}

	// Test Call
	ctx := context.Background()
	req := &ProviderRequest{
		UserPrompt: "test",
	}
	resp, err := provider.Call(ctx, req)
	if err != nil {
		t.Errorf("Call() unexpected error: %v", err)
	}
	if resp == nil {
		t.Error("Call() returned nil response")
		return
	}
	if resp.Content != "mock response" {
		t.Errorf("Call() response content = %q, want %q", resp.Content, "mock response")
	}

	// Test ValidateConfig
	config := &ModelConfig{Provider: "mock"}
	err = provider.ValidateConfig(config)
	if err != nil {
		t.Errorf("ValidateConfig() unexpected error: %v", err)
	}
}

// =============================================================================
// Anthropic Provider Tests
// =============================================================================

func TestAnthropicProvider_ValidateConfig(t *testing.T) {
	provider := NewAnthropicProvider()

	tests := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: &ModelConfig{
				Provider: "anthropic",
				ModelKey: "claude-3-opus-20240229",
			},
			wantErr: false,
		},
		{
			name: "valid config with different claude model",
			config: &ModelConfig{
				Provider: "anthropic",
				ModelKey: "claude-3-sonnet-20240229",
			},
			wantErr: false,
		},
		{
			name: "invalid provider name",
			config: &ModelConfig{
				Provider: "openai",
				ModelKey: "claude-3-opus-20240229",
			},
			wantErr: true,
			errMsg:  "invalid provider",
		},
		{
			name: "empty model key",
			config: &ModelConfig{
				Provider: "anthropic",
				ModelKey: "",
			},
			wantErr: true,
			errMsg:  "model_key is required",
		},
		{
			name: "invalid model key format",
			config: &ModelConfig{
				Provider: "anthropic",
				ModelKey: "gpt-4",
			},
			wantErr: true,
			errMsg:  "expected claude-",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := provider.ValidateConfig(tt.config)
			if tt.wantErr {
				if err == nil {
					t.Error("ValidateConfig() expected error, got nil")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("ValidateConfig() error = %q, want error containing %q", err.Error(), tt.errMsg)
				}
			} else {
				if err != nil {
					t.Errorf("ValidateConfig() unexpected error: %v", err)
				}
			}
		})
	}
}

// =============================================================================
// OpenAI Provider Tests (ValidateConfig only — GetProviderName in openai_test.go)
// =============================================================================

func TestOpenAIProvider_ValidateConfig(t *testing.T) {
	provider := NewOpenAIProvider()

	tests := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid gpt-4 config",
			config: &ModelConfig{
				Provider: "openai",
				ModelKey: "gpt-4",
			},
			wantErr: false,
		},
		{
			name: "valid gpt-3.5-turbo config",
			config: &ModelConfig{
				Provider: "openai",
				ModelKey: "gpt-3.5-turbo",
			},
			wantErr: false,
		},
		{
			name: "valid o1 model",
			config: &ModelConfig{
				Provider: "openai",
				ModelKey: "o1-preview",
			},
			wantErr: false,
		},
		{
			name: "valid o3 model",
			config: &ModelConfig{
				Provider: "openai",
				ModelKey: "o3-mini",
			},
			wantErr: false,
		},
		{
			name: "invalid provider name",
			config: &ModelConfig{
				Provider: "anthropic",
				ModelKey: "gpt-4",
			},
			wantErr: true,
			errMsg:  "invalid provider",
		},
		{
			name: "empty model key",
			config: &ModelConfig{
				Provider: "openai",
				ModelKey: "",
			},
			wantErr: true,
			errMsg:  "model_key is required",
		},
		{
			name: "invalid model key format",
			config: &ModelConfig{
				Provider: "openai",
				ModelKey: "claude-3",
			},
			wantErr: true,
			errMsg:  "expected gpt-",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := provider.ValidateConfig(tt.config)
			if tt.wantErr {
				if err == nil {
					t.Error("ValidateConfig() expected error, got nil")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("ValidateConfig() error = %q, want error containing %q", err.Error(), tt.errMsg)
				}
			} else {
				if err != nil {
					t.Errorf("ValidateConfig() unexpected error: %v", err)
				}
			}
		})
	}
}

// =============================================================================
// Gemini Provider Tests (ValidateConfig only — GetProviderName in gemini_test.go)
// =============================================================================

func TestGeminiProvider_ValidateConfig(t *testing.T) {
	provider := NewGeminiProvider()

	tests := []struct {
		name    string
		config  *ModelConfig
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: &ModelConfig{
				Provider:        "gemini",
				ModelKey:        "gemini-pro",
				MaxOutputTokens: 1000,
			},
			wantErr: false,
		},
		{
			name: "empty model key",
			config: &ModelConfig{
				Provider:        "gemini",
				ModelKey:        "",
				MaxOutputTokens: 1000,
			},
			wantErr: true,
			errMsg:  "model_key is required",
		},
		{
			name: "zero max output tokens",
			config: &ModelConfig{
				Provider:        "gemini",
				ModelKey:        "gemini-pro",
				MaxOutputTokens: 0,
			},
			wantErr: true,
			errMsg:  "max_output_tokens must be greater than 0",
		},
		{
			name: "negative max output tokens",
			config: &ModelConfig{
				Provider:        "gemini",
				ModelKey:        "gemini-pro",
				MaxOutputTokens: -100,
			},
			wantErr: true,
			errMsg:  "max_output_tokens must be greater than 0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := provider.ValidateConfig(tt.config)
			if tt.wantErr {
				if err == nil {
					t.Error("ValidateConfig() expected error, got nil")
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("ValidateConfig() error = %q, want error containing %q", err.Error(), tt.errMsg)
				}
			} else {
				if err != nil {
					t.Errorf("ValidateConfig() unexpected error: %v", err)
				}
			}
		})
	}
}

// =============================================================================
// Helper Functions
// =============================================================================

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && containsHelper(s, substr)))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
