package responses

import (
	"regexp"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

const milicreditsPerCredit = 1000

var promptPlaceholderRe = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// extractPlaceholderNames extracts placeholder names like {{name}} or {{name?}} from a prompt string.
func extractPlaceholderNames(promptText string) []string {
	matches := promptPlaceholderRe.FindAllStringSubmatch(promptText, -1)
	seen := make(map[string]struct{})
	names := []string{}
	for _, m := range matches {
		if len(m) > 1 {
			name := strings.TrimSuffix(strings.TrimSpace(m[1]), "?")
			if name == "" {
				continue
			}
			if _, exists := seen[name]; !exists {
				seen[name] = struct{}{}
				names = append(names, name)
			}
		}
	}
	return names
}

// AIModelResponse represents an AI model in responses
type AIModelResponse struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	Provider             string  `json:"provider"`
	ModelKey             string  `json:"modelKey"`
	Description          *string `json:"description,omitempty"`
	CreditCostEstimate   float64 `json:"creditCostEstimate"`
	MaxTokens            *int    `json:"maxTokens,omitempty"`
	MaxInputCharacter    int     `json:"maxInputCharacter"`
	MaxOutputTokens      int     `json:"maxOutputTokens"`
	IsActive             bool    `json:"isActive"`
	IsWebSearchAvailable bool    `json:"isWebSearchAvailable"`
}

// AIModelListResponse represents the response for listing AI models
type AIModelListResponse struct {
	Data []AIModelResponse `json:"data"`
}

// PromptListItemResponse represents a prompt in a list response
type PromptListItemResponse struct {
	ID                 string              `json:"id"`
	Name               string              `json:"name"`
	Description        string              `json:"description"`
	Model              *AIModelResponse    `json:"model,omitempty"`
	ModelID            string              `json:"modelId"`
	Source             models.PromptSource `json:"source"`
	Tags               []string            `json:"tags"`
	CreditCostEstimate float64             `json:"creditCostEstimate"`
	UserPrompt         string              `json:"userPrompt,omitempty"`
	SystemPrompt       string              `json:"systemPrompt,omitempty"`
	OutputType         string              `json:"outputType"`
	Temperature        string              `json:"temperature,omitempty"`
	MaxTokens          *int                `json:"maxTokens,omitempty"`
	MaxInputCharacter  int                 `json:"maxInputCharacter"`
	MaxOutputTokens    int                 `json:"maxOutputTokens"`
	UsageCount         int                 `json:"usageCount"`
	IsPublic           bool                `json:"isPublic"`
	IsFavorite         bool                `json:"isFavorite"`
	// RequiredVariables is only populated for system prompts (source == "system").
	// It lists the {{placeholder}} names extracted from the user prompt so callers know
	// which variables must be mapped before the prompt can be used.
	// User prompts may also contain {{placeholders}}, but those are not extracted here
	// because the caller owns the prompt text and is responsible for its own variable bindings.
	RequiredVariables []string  `json:"requiredVariables,omitempty"`
	WorkspaceID       *string   `json:"workspaceId,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
	UseWebSearch      bool      `json:"use_web_search"`
}

// PromptResponse represents a single prompt detail response
type PromptResponse struct {
	ID                 string              `json:"id"`
	Name               string              `json:"name"`
	Description        string              `json:"description"`
	Tags               []string            `json:"tags"`
	ModelID            string              `json:"modelId"`
	Model              *AIModelResponse    `json:"model,omitempty"`
	Source             models.PromptSource `json:"source"`
	CreditCostEstimate float64             `json:"creditCostEstimate"`
	UserPrompt         string              `json:"userPrompt,omitempty"`
	SystemPrompt       string              `json:"systemPrompt,omitempty"`
	OutputType         string              `json:"outputType"`
	Temperature        string              `json:"temperature,omitempty"`
	MaxTokens          *int                `json:"maxTokens,omitempty"`
	MaxInputCharacter  int                 `json:"maxInputCharacter"`
	MaxOutputTokens    int                 `json:"maxOutputTokens"`
	UsageCount         int                 `json:"usageCount"`
	IsPublic           bool                `json:"isPublic"`
	IsFavorite         bool                `json:"isFavorite"`
	// RequiredVariables is only populated for system prompts (source == "system").
	// It lists the {{placeholder}} names extracted from the user prompt so callers know
	// which variables must be mapped before the prompt can be used.
	// User prompts may also contain {{placeholders}}, but those are not extracted here
	// because the caller owns the prompt text and is responsible for its own variable bindings.
	RequiredVariables  []string       `json:"requiredVariables,omitempty"`
	OutputColumnFormat interface{}    `json:"outputColumnFormat,omitempty"`
	WorkspaceID        *string        `json:"workspaceId,omitempty"`
	CreatedByUserID    string         `json:"createdByUserId"`
	CreatedBy          *UserBasicInfo `json:"createdBy,omitempty"`
	UpdatedByUserID    *string        `json:"updatedByUserId,omitempty"`
	UpdatedBy          *UserBasicInfo `json:"updatedBy,omitempty"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
	UseWebSearch       bool           `json:"use_web_search"`
}

// PromptListResponse represents the response for listing prompts
type PromptListResponse struct {
	Data       []PromptListItemResponse `json:"data"`
	Pagination PaginationResponse       `json:"pagination"`
}

// ToAIModelResponse converts an AIModel to AIModelResponse
func ToAIModelResponse(model *models.AIModel) *AIModelResponse {
	if model == nil {
		return nil
	}
	return &AIModelResponse{
		ID:                   model.ID,
		Name:                 model.Name,
		Provider:             model.Provider,
		ModelKey:             model.ModelKey,
		Description:          model.Description,
		CreditCostEstimate:   float64(model.CreditCostEstimate) / milicreditsPerCredit,
		MaxTokens:            model.MaxTokens,
		MaxInputCharacter:    model.MaxInputCharacter,
		MaxOutputTokens:      model.MaxOutputTokens,
		IsActive:             model.IsActive,
		IsWebSearchAvailable: model.IsWebSearchAvailable,
	}
}

// ToAIModelResponseForSystemPrompt converts an AIModel to AIModelResponse with token fields hidden
func ToAIModelResponseForSystemPrompt(model *models.AIModel) *AIModelResponse {
	if model == nil {
		return nil
	}
	return &AIModelResponse{
		ID:                 model.ID,
		Name:               model.Name,
		Provider:           model.Provider,
		ModelKey:           model.ModelKey,
		Description:        model.Description,
		CreditCostEstimate: float64(model.CreditCostEstimate) / milicreditsPerCredit,
		// MaxTokens, MaxInputCharacter, MaxOutputTokens are intentionally omitted for system prompts
		IsActive:             model.IsActive,
		IsWebSearchAvailable: model.IsWebSearchAvailable,
	}
}

// ToPromptListItemResponse converts a Prompt model to PromptListItemResponse
func ToPromptListItemResponse(prompt *models.Prompt) *PromptListItemResponse {
	if prompt == nil {
		return nil
	}

	tags := []string{}
	if prompt.Tags != nil {
		tags = prompt.Tags
	}

	isSystemPrompt := prompt.Source == models.PromptSourceSystem

	creditCostEstimate := prompt.CreditCostEstimate
	if prompt.Model != nil {
		creditCostEstimate = prompt.Model.CreditCostEstimate
	}
	if prompt.UseWebSearch {
		creditCostEstimate += milicreditsPerCredit
	}

	response := &PromptListItemResponse{
		ID:                 prompt.ID,
		Name:               prompt.Name,
		Description:        prompt.Description,
		ModelID:            prompt.ModelID,
		Source:             prompt.Source,
		Tags:               tags,
		CreditCostEstimate: float64(creditCostEstimate) / milicreditsPerCredit,
		OutputType:         prompt.OutputType,
		MaxInputCharacter:  prompt.MaxInputCharacter,
		MaxOutputTokens:    prompt.MaxOutputTokens,
		UsageCount:         prompt.UsageCount,
		IsPublic:           prompt.IsPublic,
		IsFavorite:         false, // Will be set by caller
		WorkspaceID:        prompt.WorkspaceID,
		CreatedAt:          prompt.CreatedAt,
		UpdatedAt:          prompt.UpdatedAt,
		UseWebSearch:       prompt.UseWebSearch,
	}

	// Only include sensitive fields for non-system prompts
	if !isSystemPrompt {
		response.UserPrompt = prompt.UserPrompt
		response.SystemPrompt = prompt.SystemPrompt
		response.Temperature = prompt.Temperature
		response.MaxTokens = prompt.MaxTokens
	} else {
		// For system prompts, expose only the required variable names extracted from the user prompt.
		// The actual prompt content (systemPrompt, userPrompt, temperature, maxTokens) is redacted.
		response.RequiredVariables = extractPlaceholderNames(prompt.UserPrompt)
	}

	// Use appropriate model converter based on prompt type
	if prompt.Model != nil {
		if isSystemPrompt {
			response.Model = ToAIModelResponseForSystemPrompt(prompt.Model)
		} else {
			response.Model = ToAIModelResponse(prompt.Model)
		}
	}

	return response
}

// ToPromptResponse converts a Prompt model to PromptResponse
func ToPromptResponse(prompt *models.Prompt) *PromptResponse {
	if prompt == nil {
		return nil
	}

	tags := []string{}
	if prompt.Tags != nil {
		tags = prompt.Tags
	}

	isSystemPrompt := prompt.Source == models.PromptSourceSystem

	creditCostEstimate := prompt.CreditCostEstimate
	if prompt.Model != nil {
		creditCostEstimate = prompt.Model.CreditCostEstimate
	}
	if prompt.UseWebSearch {
		creditCostEstimate += milicreditsPerCredit
	}

	response := &PromptResponse{
		ID:                 prompt.ID,
		Name:               prompt.Name,
		Description:        prompt.Description,
		Tags:               tags,
		ModelID:            prompt.ModelID,
		Source:             prompt.Source,
		CreditCostEstimate: float64(creditCostEstimate) / milicreditsPerCredit,
		OutputType:         prompt.OutputType,
		MaxInputCharacter:  prompt.MaxInputCharacter,
		MaxOutputTokens:    prompt.MaxOutputTokens,
		UsageCount:         prompt.UsageCount,
		IsPublic:           prompt.IsPublic,
		IsFavorite:         false, // Will be set by caller
		WorkspaceID:        prompt.WorkspaceID,
		CreatedByUserID:    prompt.CreatedByUserID,
		UpdatedByUserID:    prompt.UpdatedByUserID,
		CreatedAt:          prompt.CreatedAt,
		UpdatedAt:          prompt.UpdatedAt,
		UseWebSearch:       prompt.UseWebSearch,
	}

	// Only include sensitive fields for non-system prompts
	if !isSystemPrompt {
		response.UserPrompt = prompt.UserPrompt
		response.SystemPrompt = prompt.SystemPrompt
		response.Temperature = prompt.Temperature
		response.MaxTokens = prompt.MaxTokens
		response.OutputColumnFormat = prompt.OutputColumnFormat
	} else {
		// For system prompts, expose only the required variable names.
		// All sensitive fields (userPrompt, systemPrompt, temperature, maxTokens, outputColumnFormat) are redacted.
		response.RequiredVariables = extractPlaceholderNames(prompt.UserPrompt)
	}

	// Use appropriate model converter based on prompt type
	if prompt.Model != nil {
		if isSystemPrompt {
			response.Model = ToAIModelResponseForSystemPrompt(prompt.Model)
		} else {
			response.Model = ToAIModelResponse(prompt.Model)
		}
	}

	if prompt.CreatedBy != nil {
		response.CreatedBy = &UserBasicInfo{
			ID:        prompt.CreatedBy.ID,
			Email:     prompt.CreatedBy.Email,
			FirstName: prompt.CreatedBy.FirstName,
			LastName:  prompt.CreatedBy.LastName,
		}
	}

	if prompt.UpdatedBy != nil {
		response.UpdatedBy = &UserBasicInfo{
			ID:        prompt.UpdatedBy.ID,
			Email:     prompt.UpdatedBy.Email,
			FirstName: prompt.UpdatedBy.FirstName,
			LastName:  prompt.UpdatedBy.LastName,
		}
	}

	return response
}

// SuggestedColumnMapping represents a suggested mapping between variable and column
type SuggestedColumnMapping struct {
	VariableName string `json:"variableName"` // e.g., "company_name"
	ColumnID     string `json:"columnId"`     // UUID of the column
	ColumnName   string `json:"columnName"`   // Display name of the column
	Confidence   string `json:"confidence"`   // "high", "medium", "low"
}

// GeneratePromptResponse represents the AI-generated prompt with mappings
type GeneratePromptResponse struct {
	SystemPrompt      string                   `json:"systemPrompt"`
	UserPrompt        string                   `json:"userPrompt"`
	SuggestedMappings []SuggestedColumnMapping `json:"suggestedMappings"`
	OutputType        string                   `json:"outputType"` // json or text
}
