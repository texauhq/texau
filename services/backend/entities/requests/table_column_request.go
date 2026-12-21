package requests

// CreateColumnRequest represents the request to create a new table column
type CreateColumnRequest struct {
	DisplayName       string                 `json:"displayName" binding:"required"`
	ColumnType        string                 `json:"columnType" binding:"required,oneof=static processor derived datasource response_data out"`
	DataType          string                 `json:"dataType" binding:"required,oneof=text number boolean date json"`
	DataSemanticType  *string                `json:"dataSemanticType,omitempty"`
	ColumnOrder       *int                   `json:"columnOrder,omitempty"`
	IsVisible         *bool                  `json:"isVisible,omitempty"`
	IsRequired        *bool                  `json:"isRequired,omitempty"`
	IsHiddenByDefault *bool                  `json:"isHiddenByDefault,omitempty"`
	ParentColumnID    *string                `json:"parentColumnId,omitempty" binding:"omitempty,uuid"`
	WaterfallGroupID  *string                `json:"waterfallGroupId,omitempty" binding:"omitempty,uuid"`
	ActionID          *string                `json:"actionId,omitempty" binding:"omitempty,uuid"`
	WebhookConfigID   *string                `json:"webhookConfigId,omitempty" binding:"omitempty,uuid"`
	ProcessorConfig   map[string]interface{} `json:"processorConfig,omitempty"`
	DerivedConfig     map[string]interface{} `json:"derivedConfig,omitempty"`
	DatasourceConfig  map[string]interface{} `json:"datasourceConfig,omitempty"`
	OutConfig         map[string]interface{} `json:"outConfig,omitempty"`
	AccountID         *string                `json:"accountId,omitempty" binding:"omitempty,uuid"`
	ValidationRules   map[string]interface{} `json:"validationRules,omitempty"`
	AutoUpdate        *bool                  `json:"autoUpdate,omitempty"` // If true, update this column when dependencies change

	// AI Column specific fields
	PromptID        *string `json:"promptId,omitempty" binding:"omitempty,uuid"` // Reference to an existing Prompt entity for AI columns
	SplitJSONOutput *bool   `json:"splitJsonOutput,omitempty"`                   // If true and prompt outputType is "json", create child columns from outputColumnFormat

	// Inline Prompt Creation - Extracted from processorConfig.prompt_config in service layer
	// Use processorConfig.prompt_config in JSON request to create both prompt and column together
	PromptConfig *CreatePromptInlineRequest `json:"-"` // Extracted from processorConfig["prompt_config"]

	// Waterfall Column specific fields
	WaterfallTemplateID *string `json:"waterfallTemplateId,omitempty" binding:"omitempty,uuid"` // ID of the waterfall template to use for creating waterfall columns
}

// CreatePromptInlineRequest contains prompt fields for inline creation with AI column
// These fields mirror CreatePromptRequest but are used when creating prompt + column together
type CreatePromptInlineRequest struct {
	Name               string      `json:"name" binding:"required,min=1,max=255"`
	Description        string      `json:"description" binding:"required"`
	Tags               []string    `json:"tags,omitempty"`
	ModelID            string      `json:"modelId" binding:"required,uuid"`
	Source             string      `json:"source" binding:"omitempty,oneof=user system"` // "user" or "system" - defaults to "user"
	UserPrompt         string      `json:"userPrompt" binding:"required"`
	SystemPrompt       string      `json:"systemPrompt"`
	OutputType         string      `json:"outputType" binding:"required,max=100"`
	Temperature        string      `json:"temperature" binding:"required,max=20"`
	MaxTokens          *int        `json:"maxTokens,omitempty" binding:"omitempty,min=1"`
	MaxInputCharacter  int         `json:"maxInputCharacter" binding:"required,min=1"`
	MaxOutputTokens    int         `json:"maxOutputTokens" binding:"required,min=1"`
	UseWebSearch       bool        `json:"use_web_search,omitempty"`
	IsPublic           *bool       `json:"isPublic,omitempty"`
	OutputColumnFormat interface{} `json:"outputColumnFormat,omitempty"`
}

// BulkUpdateColumnVisibilityRequest represents the request to bulk hide/unhide columns.
// If AllColumns is true, the visibility update applies to all columns in the table
// and ColumnIDs is ignored. Otherwise, ColumnIDs must contain at least one column ID.
type BulkUpdateColumnVisibilityRequest struct {
	ColumnIDs  []string `json:"columnIds"`
	IsVisible  bool     `json:"isVisible"`
	AllColumns bool     `json:"allColumns"`
}

// UpdateColumnRequest represents the request to update a table column
type UpdateColumnRequest struct {
	DisplayName       *string                `json:"displayName,omitempty"`
	DataType          *string                `json:"dataType,omitempty" binding:"omitempty,oneof=text number boolean date json"`
	DataSemanticType  *string                `json:"dataSemanticType,omitempty"`
	ColumnOrder       *int                   `json:"columnOrder,omitempty"`
	IsVisible         *bool                  `json:"isVisible,omitempty"`
	IsRequired        *bool                  `json:"isRequired,omitempty"`
	IsHiddenByDefault *bool                  `json:"isHiddenByDefault,omitempty"`
	ParentColumnID    *string                `json:"parentColumnId,omitempty" binding:"omitempty,uuid"`
	WaterfallGroupID  *string                `json:"waterfallGroupId,omitempty" binding:"omitempty,uuid"`
	ActionID          *string                `json:"actionId,omitempty" binding:"omitempty,uuid"`
	WebhookConfigID   *string                `json:"webhookConfigId,omitempty" binding:"omitempty,uuid"`
	ProcessorConfig   map[string]interface{} `json:"processorConfig,omitempty"`
	DerivedConfig     map[string]interface{} `json:"derivedConfig,omitempty"`
	DatasourceConfig  map[string]interface{} `json:"datasourceConfig,omitempty"`
	OutConfig         map[string]interface{} `json:"outConfig,omitempty"`
	AccountID         *string                `json:"accountId,omitempty" binding:"omitempty,uuid"`
	ValidationRules   map[string]interface{} `json:"validationRules,omitempty"`
	AutoUpdate        *bool                  `json:"autoUpdate,omitempty"` // If true, update this column when dependencies change

	// AI Column specific fields
	PromptID        *string `json:"promptId,omitempty" binding:"omitempty,uuid"` // Reference to a Prompt entity for AI columns
	SplitJSONOutput *bool   `json:"splitJsonOutput,omitempty"`                   // If true and prompt outputType is "json", create child columns from outputColumnFormat
	UpdatePrompt    *bool   `json:"updatePrompt,omitempty"`                      // If true, also update the Prompt entity with changes from processorConfig.prompt_config
}
