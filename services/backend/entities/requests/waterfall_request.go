package requests

// WaterfallTemplateURI represents URL parameters for waterfall template routes
type WaterfallTemplateURI struct {
	TemplateID string `uri:"id" binding:"required,uuid"`
}

// GetWaterfallTemplatesRequest represents request parameters for getting waterfall templates
type GetWaterfallTemplatesRequest struct {
	PaginationQuery
	SortQuery
	Tags             []string `form:"tags"`
	Category         string   `form:"category"`
	OrganizationID   string   `form:"organizationId"`
	IsSystemTemplate *bool    `form:"isSystemTemplate"`
	IsPublic         *bool    `form:"isPublic"`
	IsFeatured       *bool    `form:"isFeatured"`
	IsActive         *bool    `form:"isActive"`
	IsPremium        *bool    `form:"isPremium"`
}

// ==================== WATERFALL GROUP REQUESTS ====================

// WaterfallGroupURI represents URL parameters for waterfall group routes
type WaterfallGroupURI struct {
	TableID string `uri:"tableId" binding:"required,uuid"`
	GroupID string `uri:"groupId" binding:"required,uuid"`
}

// WaterfallActionSequence represents a single action in the waterfall sequence
type WaterfallActionSequence struct {
	ActionID      string  `json:"actionId" binding:"required,uuid"`
	ActionOutKey  string  `json:"actionOutKey" binding:"required"`
	AttributeType string  `json:"attributeType" binding:"required"`
	SequenceOrder int     `json:"sequenceOrder" binding:"required,min=1"`
	AccountID     *string `json:"accountId,omitempty" binding:"omitempty,uuid"`
}

// CreateWaterfallGroupRequest represents request parameters for creating a waterfall group
type CreateWaterfallGroupRequest struct {
	Name                     string                    `json:"name" binding:"required,min=1,max=255"`
	Description              *string                   `json:"description,omitempty"`
	RunSettings              map[string]interface{}    `json:"runSettings,omitempty"`
	AggregatedInputMapping   map[string]interface{}    `json:"aggregatedInputMapping,omitempty"`
	WaterFallActionSequences []WaterfallActionSequence `json:"waterFallActionSequences" binding:"required,min=1,dive"`
}

// UpdateWaterfallGroupRequest represents request parameters for updating a waterfall group
type UpdateWaterfallGroupRequest struct {
	Name                               *string                   `json:"name,omitempty" binding:"omitempty,min=1,max=255"`
	Description                        *string                   `json:"description,omitempty"`
	StopOnFirstSuccess                 *bool                     `json:"stopOnFirstSuccess,omitempty"`
	MaxProvidersToTry                  *int                      `json:"maxProvidersToTry,omitempty"`
	AggregatedRequiredInputColumnIDs   []string                  `json:"aggregatedRequiredInputColumnIds,omitempty"`
	AggregatedRequiredInputColumnNames []string                  `json:"aggregatedRequiredInputColumnNames,omitempty"`
	ValidationConfig                   map[string]interface{}    `json:"validationConfig,omitempty"`
	AdditionalSettings                 map[string]interface{}    `json:"additionalSettings,omitempty"`
	RunSettings                        map[string]interface{}    `json:"runSettings,omitempty"`
	ConditionConfig                    map[string]interface{}    `json:"conditionConfig,omitempty"`
	AggregatedInputMapping             map[string]interface{}    `json:"aggregatedInputMapping,omitempty"`
	WaterFallActionSequences           []WaterfallActionSequence `json:"waterFallActionSequences,omitempty"`
}

// SaveWaterfallAsTemplateRequest represents request parameters for saving a waterfall group as a template
type SaveWaterfallAsTemplateRequest struct {
	TemplateName *string  `json:"templateName" binding:"required,min=1,max=255"`
	Description  *string  `json:"description,omitempty"`
	Category     *string  `json:"category,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	UseCase      *string  `json:"useCase,omitempty"`
}

// DeleteWaterfallGroupQuery represents query parameters for deleting a waterfall group
type DeleteWaterfallGroupQuery struct {
	Force bool `form:"force"`
}

// SaveWaterfallAsTemplateURI represents URL parameters for saving waterfall as template
type SaveWaterfallAsTemplateURI struct {
	TableID string `uri:"tableId" binding:"required,uuid"`
	GroupID string `uri:"groupId" binding:"required,uuid"`
}

// CreateWaterfallTemplateAdminRequest represents the platform-admin request to create a waterfall template.
type CreateWaterfallTemplateAdminRequest struct {
	TemplateKey             string                 `json:"templateKey"`
	TemplateName            string                 `json:"templateName"`
	Description             *string                `json:"description,omitempty"`
	Category                *string                `json:"category,omitempty"`
	Tags                    []string               `json:"tags,omitempty"`
	UseCase                 *string                `json:"useCase,omitempty"`
	Version                 int                    `json:"version,omitempty"`
	StopOnFirstSuccess      *bool                  `json:"stopOnFirstSuccess,omitempty"`
	MaxProvidersToTry       *int                   `json:"maxProvidersToTry,omitempty"`
	AggregatedInputMapping  map[string]interface{} `json:"aggregatedInputMapping,omitempty"`
	AggregatedOutputMapping map[string]interface{} `json:"aggregatedOutputMapping,omitempty"`
	ActionOutputFields      map[string]interface{} `json:"actionOutputFields,omitempty"`
	ValidationConfig        map[string]interface{} `json:"validationConfig,omitempty"`
	ActionSequence          []string               `json:"actionSequence"`
	AdditionalSettings      map[string]interface{} `json:"additionalSettings,omitempty"`
	RunSettings             map[string]interface{} `json:"runSettings,omitempty"`
	ConditionConfig         map[string]interface{} `json:"conditionConfig,omitempty"`
	IsPremium               bool                   `json:"isPremium,omitempty"`
	CreditCostEstimate      *int                   `json:"creditCostEstimate,omitempty"`
	IsPublic                *bool                  `json:"isPublic,omitempty"`
	IsActive                *bool                  `json:"isActive,omitempty"`
	IsFeatured              bool                   `json:"isFeatured,omitempty"`
	IsSystemTemplate        *bool                  `json:"isSystemTemplate,omitempty"`
}

// UpdateWaterfallTemplateAdminRequest represents the platform-admin partial update request for a waterfall template.
type UpdateWaterfallTemplateAdminRequest struct {
	TemplateName            *string                `json:"templateName,omitempty"`
	Description             *string                `json:"description,omitempty"`
	Category                *string                `json:"category,omitempty"`
	Tags                    []string               `json:"tags,omitempty"`
	UseCase                 *string                `json:"useCase,omitempty"`
	Version                 *int                   `json:"version,omitempty"`
	StopOnFirstSuccess      *bool                  `json:"stopOnFirstSuccess,omitempty"`
	MaxProvidersToTry       *int                   `json:"maxProvidersToTry,omitempty"`
	AggregatedInputMapping  map[string]interface{} `json:"aggregatedInputMapping,omitempty"`
	AggregatedOutputMapping map[string]interface{} `json:"aggregatedOutputMapping,omitempty"`
	ActionOutputFields      map[string]interface{} `json:"actionOutputFields,omitempty"`
	ValidationConfig        map[string]interface{} `json:"validationConfig,omitempty"`
	ActionSequence          []string               `json:"actionSequence,omitempty"`
	AdditionalSettings      map[string]interface{} `json:"additionalSettings,omitempty"`
	RunSettings             map[string]interface{} `json:"runSettings,omitempty"`
	ConditionConfig         map[string]interface{} `json:"conditionConfig,omitempty"`
	IsPremium               *bool                  `json:"isPremium,omitempty"`
	CreditCostEstimate      *int                   `json:"creditCostEstimate,omitempty"`
	IsPublic                *bool                  `json:"isPublic,omitempty"`
	IsActive                *bool                  `json:"isActive,omitempty"`
	IsFeatured              *bool                  `json:"isFeatured,omitempty"`
	IsSystemTemplate        *bool                  `json:"isSystemTemplate,omitempty"`
}
