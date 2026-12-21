package entities

import (
	"encoding/json"
	"fmt"
	"time"
)

// WebhookConfig defines configuration for provider webhook callback actions.
// It is stored as a nested key ("webhookConfig") inside the actionConfig JSONB field —
// no separate DB column or migration required.
//
// Example actionConfig JSON:
//
//	{
//	  "url": "https://api.provider.com/enrich",
//	  "method": "POST",
//	  "body": { "linkedin_url": "{{linkedinUrl}}", "callback_url": "{{webhookURL}}" },
//	  "webhookConfig": { "timeoutMs": 90000, "dataPath": "$.data" }
//	}
//
// The engine injects {{webhookURL}} as a substitution variable before building the
// HTTP request, so no extra config key is needed for the URL injection point.
type WebhookConfig struct {
	TimeoutMs int    `json:"timeoutMs"` // How long to wait for the provider callback (default: 120000ms)
	DataPath  string `json:"dataPath"`  // JSONPath to extract result from callback payload (optional — uses full body if empty)
}

// ParseWebhookConfigFromActionConfig extracts the "webhookConfig" key from an already-parsed
// actionConfig map. Returns nil (no error) if the key is absent — absence means the action
// is not a webhook action and the caller should fall through to polling or sync dispatch.
func ParseWebhookConfigFromActionConfig(actionConfig map[string]interface{}) (*WebhookConfig, error) {
	raw, ok := actionConfig["webhookConfig"]
	if !ok {
		return nil, nil
	}

	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal webhookConfig: %w", err)
	}

	var wc WebhookConfig
	if err := json.Unmarshal(b, &wc); err != nil {
		return nil, fmt.Errorf("failed to parse webhookConfig: %w", err)
	}

	return &wc, nil
}

// SetDefaults fills in zero-value fields with sensible defaults.
func (wc *WebhookConfig) SetDefaults() {
	if wc.TimeoutMs <= 0 {
		wc.TimeoutMs = 120000 // 2 minutes — enough for most async providers
	}
}

// Validate checks that the config is within acceptable bounds.
func (wc *WebhookConfig) Validate() error {
	if wc.TimeoutMs > 600000 {
		return fmt.Errorf("webhookConfig.timeoutMs must be <= 600000ms (10 minutes)")
	}
	return nil
}

// GetTimeout returns the wait timeout as time.Duration.
func (wc *WebhookConfig) GetTimeout() time.Duration {
	return time.Duration(wc.TimeoutMs) * time.Millisecond
}
