package responses

import "encoding/json"

// GenerateActionResponse represents the response from generating an ActionRegistry
type GenerateActionResponse struct {
	Success  bool                `json:"success"`
	Data     *ActionRegistryData `json:"data,omitempty"`
	Errors   []string            `json:"errors,omitempty"`
	Warnings []string            `json:"warnings,omitempty"`
}

// EditActionJsonResponse represents the response from editing an ActionRegistry
type EditActionJsonResponse struct {
	Success  bool                `json:"success"`
	Data     *ActionRegistryData `json:"data,omitempty"`
	Errors   []string            `json:"errors,omitempty"`
	Warnings []string            `json:"warnings,omitempty"`
}

// SaveActionResponse represents the response from saving an ActionRegistry to the database
type SaveActionResponse struct {
	Success  bool                    `json:"success"`
	ActionID string                  `json:"actionId,omitempty"`
	Data     *ActionResponseForAdmin `json:"data,omitempty"`
	Errors   []string                `json:"errors,omitempty"`
	Warnings []string                `json:"warnings,omitempty"`
}

// UpdateActionResponse represents the response from updating an ActionRegistry
type UpdateActionResponse struct {
	Success  bool                    `json:"success"`
	ActionID string                  `json:"actionId,omitempty"`
	Data     *ActionResponseForAdmin `json:"data,omitempty"`
	Errors   []string                `json:"errors,omitempty"`
	Warnings []string                `json:"warnings,omitempty"`
}

// ActionRegistryData represents the complete ActionRegistry structure
type ActionRegistryData struct {
	ActionKey              string            `json:"actionKey"`
	ActionName             string            `json:"actionName"`
	DisplayName            string            `json:"displayName"`
	Description            string            `json:"description,omitempty"`
	RagDescription         string            `json:"ragDescription,omitempty"`
	Type                   string            `json:"type"`
	ID                     string            `json:"id,omitempty"`
	DocumentationURL       string            `json:"documentationUrl,omitempty"`
	OrganizationID         string            `json:"organizationId,omitempty"`
	MaxLatencyMs           int               `json:"maxLatencyMs,omitempty"`
	UsageCount             int               `json:"usageCount,omitempty"`
	CreatedAt              string            `json:"createdAt,omitempty"`
	UpdatedAt              string            `json:"updatedAt,omitempty"`
	PackageID              string            `json:"packageId"`
	Version                int               `json:"version"`
	IconURL                string            `json:"iconUrl,omitempty"`
	Categories             []string          `json:"categories"`
	DataSemanticType       []string          `json:"dataSemanticType"`
	ActionConfig           json.RawMessage   `json:"actionConfig"`
	InputParameterSchema   []InputParameter  `json:"inputParameterSchema"`
	OutputParameterSchema  []OutputParameter `json:"outputParameterSchema"`
	PricingConfig          json.RawMessage   `json:"pricingConfig"`
	ActionLabels           json.RawMessage   `json:"actionLabels"`
	OutputsMultipleResults bool              `json:"outputsMultipleResults"`
	IsAsync                bool              `json:"isAsync"`
	PollingConfig          json.RawMessage   `json:"pollingConfig,omitempty"`
	IsPublic               *bool             `json:"isPublic,omitempty"`
	IsActive               *bool             `json:"isActive,omitempty"`
}

// SelectConfig represents the configuration for dynamic_select type parameters
type SelectConfig struct {
	ActionID  string `json:"actionId"`
	LabelPath string `json:"labelPath"`
	ValuePath string `json:"valuePath"`
	// ValueType declares the Go/JSON type of the resolved value: "number", "boolean", or "string".
	// When set to "number" or "boolean", the selected value will be coerced to that type in the
	// API request body/query. Defaults to "string" if omitted.
	ValueType string `json:"valueType,omitempty"`
}

// TransformList represents a list of transforms that can be unmarshalled from either an array or a stringified array
type TransformList []json.RawMessage

// UnmarshalJSON implements custom unmarshalling for TransformList
func (t *TransformList) UnmarshalJSON(data []byte) error {
	// If it's "null", do nothing
	if string(data) == "null" {
		return nil
	}

	// If it starts with a quote, it's a stringified JSON
	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		// Now unmarshal the string content as the list
		var list []json.RawMessage
		if err := json.Unmarshal([]byte(s), &list); err != nil {
			return err
		}
		*t = TransformList(list)
		return nil
	}

	// Otherwise, it should be a standard array
	var list []json.RawMessage
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*t = TransformList(list)
	return nil
}

// InputParameter represents an input parameter in the schema
type InputParameter struct {
	Name             string            `json:"name"`
	Type             string            `json:"type"`
	Optional         bool              `json:"optional"`
	Description      string            `json:"description,omitempty"`
	DisplayName      string            `json:"displayName,omitempty"`
	DataSemanticType string            `json:"dataSemanticType,omitempty"`
	DefaultValue     interface{}       `json:"defaultValue,omitempty"`
	Options          []string          `json:"options,omitempty"`
	Pattern          string            `json:"pattern,omitempty"` // regex pattern for validation
	Transform        TransformList     `json:"transform,omitempty"`
	Choices          []json.RawMessage `json:"choices,omitempty"`
	SelectConfig     *SelectConfig     `json:"selectConfig,omitempty"`
	Depends          []string          `json:"depends,omitempty"`
	Field            []json.RawMessage `json:"field,omitempty"`
	Operator         []json.RawMessage `json:"operator,omitempty"`
	// InputType declares how the parameter value is sourced at runtime.
	// "column" means the value comes from a table column reference.
	// "direct" means the value is passed directly (literal or template variable).
	// Defaults to "column" if omitted.
	InputType string `json:"input_type,omitempty"`
}

// ValidateActionResponse represents the response from validating an ActionRegistry
type ValidateActionResponse struct {
	IsValid  bool     `json:"isValid"`
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// CloneActionResponse represents the response from cloning an action
type CloneActionResponse struct {
	Success bool                `json:"success"`
	Data    *ActionRegistryData `json:"data,omitempty"`
	Errors  []string            `json:"errors,omitempty"`
}

// BatchGenerateResponse represents the response from batch generating actions
type BatchGenerateResponse struct {
	TotalRequested int           `json:"totalRequested"`
	Succeeded      int           `json:"succeeded"`
	Failed         int           `json:"failed"`
	Results        []BatchResult `json:"results"`
}

// BatchResult represents a single result in a batch generate response
type BatchResult struct {
	Index   int                 `json:"index"`
	Success bool                `json:"success"`
	Data    *ActionRegistryData `json:"data,omitempty"`
	Errors  []string            `json:"errors,omitempty"`
}

// ExecuteCurlResponse represents the response from executing a cURL command
type ExecuteCurlResponse struct {
	Success        bool            `json:"success"`
	StatusCode     int             `json:"statusCode,omitempty"`
	LatencyMs      int64           `json:"latencyMs,omitempty"`
	Body           json.RawMessage `json:"body,omitempty"`
	RequestDetails *RequestDetails `json:"requestDetails,omitempty"`
	Errors         []string        `json:"errors,omitempty"`
}

// TestActionResponse represents the response from testing an action
type TestActionResponse struct {
	Success          bool                        `json:"success"`
	RequestDetails   *RequestDetails             `json:"requestDetails,omitempty"`
	RawResponse      json.RawMessage             `json:"rawResponse,omitempty"`
	ExtractedOutputs map[string]*ExtractedOutput `json:"extractedOutputs,omitempty"`
	Errors           []string                    `json:"errors,omitempty"`
}

// RequestDetails represents HTTP request details with masked credentials
type RequestDetails struct {
	URL        string            `json:"url"`
	Method     string            `json:"method"`
	Headers    map[string]string `json:"headers"`
	StatusCode int               `json:"statusCode,omitempty"`
	LatencyMs  int64             `json:"latencyMs,omitempty"`
}

// ExtractedOutput represents a single extracted output field
type ExtractedOutput struct {
	Path    string      `json:"path"`
	Value   interface{} `json:"value"`
	Matched bool        `json:"matched"`
}

// OutputParameter represents an output parameter in the schema
type OutputParameter struct {
	Name             string        `json:"name"`
	Type             string        `json:"type"`
	OutputPath       string        `json:"outputPath"`
	Optional         bool          `json:"optional"`
	DisplayName      string        `json:"displayName,omitempty"`
	DataSemanticType string        `json:"dataSemanticType,omitempty"`
	Transform        TransformList `json:"transform,omitempty"`
	ValueMustExist   bool          `json:"valueMustExist,omitempty"`
}
