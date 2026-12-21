package entities

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// FlexibleStringMap is a map[string]string that handles non-string JSON values
// (e.g., integers, booleans) by converting them to their string representation
// during unmarshaling. This is needed because input_mapping values can be either
// column IDs (strings) or literal values (integers for select fields, etc.).
type FlexibleStringMap map[string]string

func (m *FlexibleStringMap) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	// Parse into map[string]interface{} to handle mixed types
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*m = make(FlexibleStringMap, len(raw))
	for k, v := range raw {
		switch val := v.(type) {
		case string:
			(*m)[k] = val
		case float64:
			// JSON numbers are float64; format integers without decimal point
			if val == float64(int64(val)) {
				(*m)[k] = fmt.Sprintf("%d", int64(val))
			} else {
				(*m)[k] = fmt.Sprintf("%g", val)
			}
		case bool:
			(*m)[k] = fmt.Sprintf("%t", val)
		case nil:
			(*m)[k] = ""
		default:
			// Objects (e.g. cross-table refs {tableInstanceId, columnId}) are re-serialized
			// to a JSON string so the value survives round-trip through this map[string]string.
			if b, err := json.Marshal(val); err == nil {
				(*m)[k] = string(b)
			} else {
				(*m)[k] = fmt.Sprintf("%v", val)
			}
		}
	}
	return nil
}

// YAMLWorkflow represents the complete workflow configuration parsed from YAML
type YAMLWorkflow struct {
	Metadata Metadata `yaml:"metadata" json:"metadata"`
	Nodes    []Node   `yaml:"nodes" json:"nodes"`
}

// Metadata contains workflow metadata information
type Metadata struct {
	Name               string        `yaml:"name" json:"name"`
	Version            float64       `yaml:"version" json:"version"`
	Category           string        `yaml:"category" json:"category"`
	Description        string        `yaml:"description" json:"description"`
	UseCase            string        `yaml:"use_case" json:"use_case"`
	TargetPersona      TargetPersona `yaml:"target_persona" json:"target_persona"`
	IsSystemTemplate   bool          `yaml:"is_system_template" json:"is_system_template"`
	IsPublic           bool          `yaml:"is_public" json:"is_public"`
	Tags               []string      `yaml:"tags" json:"tags"`
	CreditCostEstimate int           `yaml:"credit_cost_estimate" json:"credit_cost_estimate"`
	IsPremium          bool          `yaml:"is_premium" json:"is_premium"`
	IsActive           bool          `yaml:"is_active" json:"is_active"`
	PreviewImageURL    string        `yaml:"preview_image_url,omitempty" json:"preview_image_url,omitempty"`
	VideoDemoURL       string        `yaml:"video_demo_url,omitempty" json:"video_demo_url,omitempty"`
}

// TargetPersona describes the target users for this workflow
type TargetPersona struct {
	Roles    []string `yaml:"roles" json:"roles"`
	Industry string   `yaml:"industry" json:"industry"`
	Goals    string   `yaml:"goals" json:"goals"`
}

// Node represents a single column/node in the workflow DAG
type Node struct {
	ID               string         `yaml:"id" json:"id"`
	Name             string         `yaml:"name" json:"name"`
	Type             string         `yaml:"type" json:"type"` // static, datasource, processor, derived, out
	IsInput          bool           `yaml:"is_input" json:"is_input"`
	DataType         string         `yaml:"data_type" json:"data_type"`
	DataSemanticType string         `yaml:"data_semantic_type" json:"data_semantic_type"`
	ParentColumnID   *string        `yaml:"parent_column_id,omitempty" json:"parent_column_id,omitempty"`
	ColumnConfig     *ColumnConfig  `yaml:"column_config,omitempty" json:"column_config,omitempty"`
	RunSettings      *RunSettings   `yaml:"run_settings,omitempty" json:"run_settings,omitempty"`
	ErrorHandling    *ErrorHandling `yaml:"error_handling,omitempty" json:"error_handling,omitempty"`
	Scheduler        *Scheduler     `yaml:"scheduler,omitempty" json:"scheduler,omitempty"`
	WebhookID        string         `yaml:"webhook_id,omitempty" json:"webhookConfigId,omitempty"` // Webhook ID
}

// ColumnConfig contains configuration specific to the node type
type ColumnConfig struct {
	// For datasource, processor, and out types
	ActionID            string `yaml:"action_id,omitempty" json:"action_id,omitempty"`
	FunctionID          string `yaml:"function_id,omitempty" json:"function_id,omitempty"`
	WaterfallTemplateID string `yaml:"waterfall_template_id,omitempty" json:"waterfall_template_id,omitempty"`
	AccountID           string `yaml:"account_id,omitempty" json:"account_id,omitempty"`
	PromptID            string `yaml:"prompt_id,omitempty" json:"prompt_id,omitempty"` // For AI columns
	CacheNotFound       bool   `yaml:"cache_not_found,omitempty" json:"cache_not_found,omitempty"`
	// ExpandResults false keeps a list action's results in one cell instead of creating rows. Nil leaves it to the action label.
	ExpandResults *bool             `yaml:"expand_results,omitempty" json:"expand_results,omitempty"`
	InputMapping  FlexibleStringMap `yaml:"input_mapping,omitempty" json:"input_mapping,omitempty"`
	OutputMapping FlexibleStringMap `yaml:"output_mapping,omitempty" json:"output_mapping,omitempty"`

	// For AI columns - nested prompt configuration
	PromptConfig *PromptConfig `yaml:"prompt_config,omitempty" json:"prompt_config,omitempty"`

	// For derived type
	Formula string `yaml:"formula,omitempty" json:"formula,omitempty"`

	// For datasource type - pagination offset
	// Can be numeric (for standard offset pagination) or string (for cursor-based pagination like HubSpot)
	CurrentOffset string `yaml:"current_offset,omitempty" json:"current_offset,omitempty"`

	// For webhook type (datasource or out)
	Type             string                 `yaml:"type,omitempty" json:"type,omitempty"`                // webhook, http_endpoint, etc.
	Method           string                 `yaml:"method,omitempty" json:"method,omitempty"`            // POST, GET, etc.
	URL              string                 `yaml:"url,omitempty" json:"url,omitempty"`                  // Webhook URL
	IsActive         bool                   `yaml:"enabled" json:"isActive"`                             // Active status
	Auth             *WebhookAuth           `yaml:"auth,omitempty" json:"auth,omitempty"`                // Authentication config
	BodyExample      map[string]interface{} `yaml:"body_example,omitempty" json:"examplePayload"`        // Example payload
	BodyMapping      map[string]interface{} `yaml:"body_mapping,omitempty" json:"bodyMapping"`           // Column mapping
	ValidationSchema map[string]interface{} `yaml:"validation_schema,omitempty" json:"validationSchema"` // JSON schema
	Event            *WebhookEvent          `yaml:"event,omitempty" json:"event,omitempty"`              // Event configuration

	// For http_endpoint type (processor)
	HTTPEndpoint *HTTPEndpointConfig `yaml:"http_endpoint,omitempty" json:"http_endpoint,omitempty"` // HTTP endpoint configuration

	// For end-of-chain single-message cross-row output batching (native or Composio proxy)
	BatchConfig *BatchConfig `yaml:"batch_config,omitempty" json:"batch_config,omitempty"`

	// For write_to_table mode (out)
	WriteToTable *WriteToTableConfig `yaml:"write_to_table,omitempty" json:"write_to_table,omitempty"`
}

// WriteToTableConfig configures an out-type column operating in "write_to_table" mode.
type WriteToTableConfig struct {
	TargetTableID    string            `yaml:"target_table_id,omitempty" json:"targetTableId,omitempty"`
	DedupKeyColumnID string            `yaml:"dedup_key_column_id,omitempty" json:"dedupKeyColumnId,omitempty"`
	ColumnMappings   map[string]string `yaml:"column_mappings,omitempty" json:"columnMappings,omitempty"`
	HopDepth         int               `yaml:"hop_depth,omitempty" json:"hopDepth,omitempty"`
}

// BatchConfig configures single-message cross-row output batching for an output column.
type BatchConfig struct {
	Enabled      bool `yaml:"enabled" json:"enabled"`
	MaxBatchSize int  `yaml:"max_batch_size,omitempty" json:"max_batch_size,omitempty"`
}

// PromptConfig defines AI prompt configuration for AI columns
type PromptConfig struct {
	ModelID                 string `yaml:"model_id,omitempty" json:"model_id,omitempty"`
	UserPrompt              string `yaml:"user_prompt,omitempty" json:"user_prompt,omitempty"`
	SystemPrompt            string `yaml:"system_prompt,omitempty" json:"system_prompt,omitempty"`
	Temperature             string `yaml:"temperature,omitempty" json:"temperature,omitempty"`
	MaxOutputTokens         int    `yaml:"max_output_tokens,omitempty" json:"max_output_tokens,omitempty"`
	MaxInputCharacter       int    `yaml:"max_input_character,omitempty" json:"max_input_character,omitempty"`
	OutputType              string `yaml:"output_type,omitempty" json:"output_type,omitempty"`     // "text", "json"
	OutputFormat            string `yaml:"output_format,omitempty" json:"output_format,omitempty"` // "split", "whole" (for JSON responses)
	UseWebSearch            bool   `yaml:"use_web_search,omitempty" json:"use_web_search,omitempty"`
	IncludeWorkspaceContext *bool  `yaml:"include_workspace_context,omitempty" json:"include_workspace_context,omitempty"`
	// Perplexity-specific fields (populated from OutputColumnFormat JSONB)
	Tools               []PromptToolConfig  `yaml:"tools,omitempty" json:"tools,omitempty"`                               // e.g., [{"type": "web_search"}]
	OutputColumnFormat  *OutputColumnFormat `yaml:"output_column_format,omitempty" json:"output_column_format,omitempty"` // Provider-specific output config
	SearchDomainFilter  []string            `yaml:"search_domain_filter,omitempty" json:"search_domain_filter,omitempty"`
	SearchRecencyFilter string              `yaml:"search_recency_filter,omitempty" json:"search_recency_filter,omitempty"`
}

// OutputColumnFormat holds provider-specific output configuration stored in the
// output_column_format field of the processor config.
type OutputColumnFormat struct {
	ResponseFormat *PromptResponseFormatConfig `yaml:"response_format,omitempty" json:"response_format,omitempty"`
}

// UnmarshalJSON decodes a provider output object. A JSON string, array, number,
// bool, or null is the zero value, which means plain text. Older column snapshots
// stored that text mode as the string "text", and a strict object decode rejected
// the whole processor config.
func (o *OutputColumnFormat) UnmarshalJSON(data []byte) error {
	if o == nil {
		return fmt.Errorf("unmarshal output_column_format: nil receiver")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		*o = OutputColumnFormat{}
		return nil
	}
	type object OutputColumnFormat
	var decoded object
	if err := json.Unmarshal(trimmed, &decoded); err != nil {
		return fmt.Errorf("unmarshal output_column_format: %w", err)
	}
	*o = OutputColumnFormat(decoded)
	return nil
}

// PromptToolConfig defines a tool available to the AI provider
type PromptToolConfig struct {
	Type string `yaml:"type" json:"type"` // e.g., "web_search"
}

// PromptResponseFormatConfig defines the expected response format for AI providers
type PromptResponseFormatConfig struct {
	Type       string                  `yaml:"type" json:"type"`                                   // e.g., "json_schema"
	JSONSchema *PromptJSONSchemaConfig `yaml:"json_schema,omitempty" json:"json_schema,omitempty"` // Schema definition
}

// PromptJSONSchemaConfig holds the JSON schema definition for structured output
type PromptJSONSchemaConfig struct {
	Name   string      `yaml:"name" json:"name"`     // Schema name identifier
	Schema interface{} `yaml:"schema" json:"schema"` // The actual JSON schema
}

// WebhookAuth defines webhook authentication configuration
type WebhookAuth struct {
	Type        string `yaml:"type" json:"type"` // none, hmac, api_key, or bearer
	Header      string `yaml:"header,omitempty" json:"header,omitempty"`
	Secret      string `yaml:"secret,omitempty" json:"secret,omitempty"`
	HmacKeyName string `yaml:"hmac_key_name,omitempty" json:"hmac_key_name,omitempty"`
	ApiKeyName  string `yaml:"api_key_name,omitempty" json:"api_key_name,omitempty"`
}

// WebhookEvent defines webhook event configuration
type WebhookEvent struct {
	EventType string   `yaml:"event_type" json:"event_type"` // insert_row or update_row
	UpsertKey []string `yaml:"upsert_key,omitempty" json:"upsert_key,omitempty"`
}

// HTTPEndpointConfig defines HTTP endpoint configuration for processor columns
type HTTPEndpointConfig struct {
	URL                 string            `yaml:"url" json:"url"`                                                         // URL with {{column}} placeholders and optional :param_name segments
	Method              string            `yaml:"method" json:"method"`                                                   // GET, POST, PUT, PATCH, DELETE
	Headers             map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`                             // Custom headers with {{}} support
	Body                json.RawMessage   `yaml:"body,omitempty" json:"body,omitempty"`                                   // Request body for POST/PUT/PATCH (can be string or JSON object)
	Timeout             int               `yaml:"timeout,omitempty" json:"timeout,omitempty"`                             // Request timeout in seconds (default: 30)
	CurlCommand         string            `yaml:"curl_command,omitempty" json:"curl_command,omitempty"`                   // Original curl command for reference
	QueryParams         map[string]string `yaml:"query_params,omitempty" json:"query_params,omitempty"`                   // Query parameters appended to URL; values support {{column_id}} placeholders
	PathParams          map[string]string `yaml:"path_params,omitempty" json:"path_params,omitempty"`                     // Path parameters substituted into :param_name segments in the URL; values support {{column_id}} placeholders
	MaxRetries          int               `yaml:"max_retries,omitempty" json:"max_retries,omitempty"`                     // Max retries on transient errors, 429, and 5xx (0..5, default 0)
	ResponseExtractPath string            `yaml:"response_extract_path,omitempty" json:"response_extract_path,omitempty"` // Optional dotted/array JSON path to extract from response body
	SendIdempotencyKey  bool              `yaml:"send_idempotency_key,omitempty" json:"send_idempotency_key,omitempty"`   // Adds Idempotency-Key header on POST/PUT/PATCH if not already set
	RateLimitPerMinute  int               `yaml:"rate_limit_per_minute,omitempty" json:"rate_limit_per_minute,omitempty"` // Optional per workspace+domain limit (default 60, clamped 1..600)
}

// RunSettings defines when and how this node should execute
type RunSettings struct {
	RunConditions  interface{} `yaml:"run_conditions" json:"run_conditions"` // Can be string (legacy) or AdvancedFilter structure
	DependsOn      []string    `yaml:"depends_on" json:"depends_on"`
	AutoTrigger    bool        `yaml:"auto_trigger" json:"auto_trigger"`
	TriggerColumns []string    `yaml:"trigger_columns" json:"trigger_columns"`
}

// ErrorHandling defines how to handle errors for this node
type ErrorHandling struct {
	OnNotFound   string      `yaml:"on_not_found" json:"on_not_found"` // skip, use_default, etc.
	DefaultValue interface{} `yaml:"default_value" json:"default_value"`
}

// Scheduler defines scheduled trigger configuration
type Scheduler struct {
	Cron      string           `yaml:"cron" json:"cron"`
	Notify    *SchedulerNotify `yaml:"notify,omitempty" json:"notify,omitempty"`
	BatchSize int              `yaml:"batch_size,omitempty" json:"batch_size,omitempty"`
}

// SchedulerNotify defines notification settings for scheduled jobs
type SchedulerNotify struct {
	OnSuccess bool `yaml:"on_success" json:"on_success"`
	OnFailure bool `yaml:"on_failure" json:"on_failure"`
}

// EffectiveRateLimitPerMinute returns the configured HTTP column rate limit: default 60, clamped to 1..600.
func (c *HTTPEndpointConfig) EffectiveRateLimitPerMinute() int {
	if c == nil || c.RateLimitPerMinute == 0 {
		return 60
	}
	return min(600, max(1, c.RateLimitPerMinute))
}
