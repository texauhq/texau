package requests

import "github.com/texauhq/texau-v3-workflows/services/backend/entities/models"

// PromptURI represents the URL parameters for prompt routes
type PromptURI struct {
	WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	PromptID    string `uri:"promptId" binding:"required,uuid"`
}

// ListPromptsQuery represents the query parameters for listing prompts
type ListPromptsQuery struct {
	Page       int                 `form:"page" binding:"omitempty,min=1"`
	Limit      int                 `form:"limit" binding:"omitempty,min=1,max=100"`
	Search     string              `form:"search" binding:"omitempty,max=255"`
	Source     models.PromptSource `form:"source" binding:"omitempty,oneof=user system"`
	Tags       []string            `form:"tags" binding:"omitempty"`
	IsPublic   *bool               `form:"isPublic" binding:"omitempty"`
	IsFavorite *bool               `form:"isFavorite" binding:"omitempty"`
	ModelID    string              `form:"modelId" binding:"omitempty,uuid"`
}

// SetDefaults sets default values for pagination
func (r *ListPromptsQuery) SetDefaults() {
	if r.Page == 0 {
		r.Page = 1
	}
	if r.Limit == 0 {
		r.Limit = 20
	}
}

// CreatePromptRequest represents the request body for creating a prompt
type CreatePromptRequest struct {
	Name               string              `json:"name" binding:"required,min=1,max=255"`
	Description        string              `json:"description" binding:"required"`
	Tags               []string            `json:"tags,omitempty"`
	ModelID            string              `json:"modelId" binding:"required,uuid"`
	Source             models.PromptSource `json:"source" binding:"omitempty,oneof=user system"`
	UserPrompt         string              `json:"userPrompt" binding:"required"`
	SystemPrompt       string              `json:"systemPrompt"`
	OutputType         string              `json:"outputType" binding:"required,max=100"`
	Temperature        string              `json:"temperature" binding:"required,max=20"`
	MaxTokens          *int                `json:"maxTokens,omitempty" binding:"omitempty,min=1"`
	MaxInputCharacter  int                 `json:"maxInputCharacter" binding:"required,min=1"`
	MaxOutputTokens    int                 `json:"maxOutputTokens" binding:"required,min=1"`
	UseWebSearch       bool                `json:"use_web_search,omitempty"`
	IsPublic           *bool               `json:"isPublic,omitempty"`
	OutputColumnFormat interface{}         `json:"outputColumnFormat,omitempty"`
	// Optional: if provided, UUIDs in UserPrompt/SystemPrompt are substituted with column keys before saving
	TableID string `json:"tableId,omitempty" binding:"omitempty,uuid"`
}

// UpdatePromptRequest represents the request body for updating a prompt
type UpdatePromptRequest struct {
	Name               *string              `json:"name,omitempty" binding:"omitempty,min=1,max=255"`
	Description        *string              `json:"description,omitempty"`
	Tags               []string             `json:"tags,omitempty"`
	ModelID            *string              `json:"modelId,omitempty" binding:"omitempty,uuid"`
	Source             *models.PromptSource `json:"source,omitempty" binding:"omitempty,oneof=user system"`
	UserPrompt         *string              `json:"userPrompt,omitempty"`
	SystemPrompt       *string              `json:"systemPrompt,omitempty"`
	OutputType         *string              `json:"outputType,omitempty" binding:"omitempty,max=100"`
	Temperature        *string              `json:"temperature,omitempty" binding:"omitempty,max=20"`
	MaxTokens          *int                 `json:"maxTokens,omitempty" binding:"omitempty,min=1"`
	MaxInputCharacter  *int                 `json:"maxInputCharacter,omitempty" binding:"omitempty,min=1"`
	MaxOutputTokens    *int                 `json:"maxOutputTokens,omitempty" binding:"omitempty,min=1"`
	UseWebSearch       *bool                `json:"use_web_search,omitempty"`
	IsPublic           *bool                `json:"isPublic,omitempty"`
	OutputColumnFormat interface{}          `json:"outputColumnFormat,omitempty"`
	// Optional: if provided, UUIDs in UserPrompt/SystemPrompt are substituted with column keys before saving
	TableID *string `json:"tableId,omitempty" binding:"omitempty,uuid"`
}

// HasUpdates checks if the update request contains any updates
func (r *UpdatePromptRequest) HasUpdates() bool {
	return r.Name != nil ||
		r.Description != nil ||
		r.Tags != nil ||
		r.ModelID != nil ||
		r.Source != nil ||
		r.UserPrompt != nil ||
		r.SystemPrompt != nil ||
		r.OutputType != nil ||
		r.Temperature != nil ||
		r.MaxTokens != nil ||
		r.MaxInputCharacter != nil ||
		r.MaxOutputTokens != nil ||
		r.UseWebSearch != nil ||
		r.IsPublic != nil ||
		r.OutputColumnFormat != nil
}

// PromptColumnInfo represents information about a table column for AI prompt generation
type PromptColumnInfo struct {
	ID           string  `json:"id" binding:"required"`
	Name         string  `json:"name" binding:"required"`
	DataType     string  `json:"dataType" binding:"required"`
	SemanticType *string `json:"semanticType,omitempty"`
}

// GeneratePromptRequest represents the request for AI-powered prompt generation
type GeneratePromptRequest struct {
	ModelID          string             `json:"modelId,omitempty" binding:"omitempty,uuid"`
	Description      string             `json:"description" binding:"required,min=10,max=1000"`
	AvailableColumns []PromptColumnInfo `json:"availableColumns"`
	OutputFormat     string             `json:"outputFormat,omitempty" binding:"omitempty,oneof=json text"`
}
