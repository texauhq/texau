package responses

import (
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/utils"
)

// ActionResponse represents the response for an action (without actionConfig)
type ActionResponse struct {
	ID                     string           `json:"id"`
	ActionKey              string           `json:"actionKey"`
	ActionName             string           `json:"actionName"`
	DisplayName            string           `json:"displayName"`
	Description            *string          `json:"description,omitempty"`
	Type                   *string          `json:"type,omitempty"`
	DataSemanticType       []string         `json:"dataSemanticType"`
	PackageID              *string          `json:"packageId,omitempty"`
	OrganizationID         *string          `json:"organizationId,omitempty"`
	ActionConfig           json.RawMessage  `json:"actionConfig,omitempty"`
	Version                int              `json:"version"`
	IconURL                *string          `json:"iconUrl,omitempty"`
	DocumentationURL       *string          `json:"documentationUrl,omitempty"`
	Categories             []string         `json:"categories"`
	InputParameterSchema   json.RawMessage  `json:"inputParameterSchema,omitempty"`
	OutputParameterSchema  json.RawMessage  `json:"outputParameterSchema,omitempty"`
	PricingConfig          json.RawMessage  `json:"pricingConfig,omitempty"`
	ActionLabels           json.RawMessage  `json:"actionLabels,omitempty"`
	OutputsMultipleResults bool             `json:"outputsMultipleResults"`
	IsPublic               bool             `json:"isPublic"`
	IsActive               bool             `json:"isActive"`
	MaxLatencyMs           int              `json:"maxLatencyMs"`
	UsageCount             int              `json:"usageCount"`
	CreatedAt              time.Time        `json:"createdAt"`
	UpdatedAt              time.Time        `json:"updatedAt"`
	IsTexauProvided        bool             `json:"isTexauProvided"`
	Package                *PackageResponse `json:"package,omitempty"`
}

// GetActionsResponse represents the response for getting all actions
type GetActionsResponse struct {
	Data struct {
		All       []ActionResponse `json:"all"`
		Suggested []ActionResponse `json:"suggested"`
	} `json:"data"`
	Pagination PaginationResponse `json:"pagination"`
}

// normalizeJSONBRaw unwraps double-encoded JSON strings stored in JSONB columns.
// e.g. if the DB stores `"[{\"name\":\"x\"}]"` as a JSONB text value,
// this returns `[{"name":"x"}]` so the API always returns proper JSON types.
func normalizeJSONBRaw(raw models.JSONBRaw) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	data := json.RawMessage(raw)
	// Check if it's a JSON string (starts with `"`)
	if len(data) > 0 && data[0] == '"' {
		var str string
		if err := json.Unmarshal(data, &str); err == nil {
			// Validate that the inner string is valid JSON
			if json.Valid([]byte(str)) {
				return json.RawMessage(str)
			}
		}
	}
	return data
}

// ToActionResponse converts an ActionRegistry model to ActionResponse
func ToActionResponse(action *models.ActionRegistry) *ActionResponse {
	response := &ActionResponse{
		ID:                     action.ID,
		ActionKey:              action.ActionKey,
		ActionName:             action.ActionName,
		DisplayName:            action.DisplayName,
		Description:            action.Description,
		Type:                   action.Type,
		IconURL:                action.IconURL,
		DataSemanticType:       action.DataSemanticType,
		PackageID:              action.PackageID,
		OrganizationID:         action.OrganizationID,
		Version:                action.Version,
		DocumentationURL:       action.DocumentationURL,
		Categories:             action.Categories,
		OutputsMultipleResults: action.OutputsMultipleResults,
		IsPublic:               action.IsPublic,
		IsActive:               action.IsActive,
		MaxLatencyMs:           action.MaxLatencyMs,
		UsageCount:             action.UsageCount,
		CreatedAt:              action.CreatedAt,
		UpdatedAt:              action.UpdatedAt,
	}

	// Convert JSONBRaw fields to json.RawMessage, normalizing double-encoded strings
	response.InputParameterSchema = normalizeJSONBRaw(action.InputParameterSchema)
	response.OutputParameterSchema = normalizeJSONBRaw(action.OutputParameterSchema)
	response.PricingConfig = normalizeJSONBRaw(action.PricingConfig)
	response.ActionLabels = normalizeJSONBRaw(action.ActionLabels)
	response.ActionConfig = normalizeJSONBRaw(action.ActionConfig)

	// Convert Package relation
	if action.Package != nil {
		response.Package = ToPackageResponse(action.Package)
	}
	// added isTexauProvided field based on whether the action belongs to the Texau provided package
	if action.Package != nil {
		response.IsTexauProvided = action.Package.IsTexauProvided
		response.IconURL = action.Package.IconURL
	}

	return response
}

// ActionResponseForAdmin represents the response for an action in admin API with parsed JSONB fields
type ActionResponseForAdmin struct {
	ID                    string           `json:"id"`
	ActionKey             string           `json:"actionKey"`
	ActionName            string           `json:"actionName"`
	DisplayName           string           `json:"displayName"`
	Description           *string          `json:"description,omitempty"`
	Type                  *string          `json:"type,omitempty"`
	DataSemanticType      []string         `json:"dataSemanticType"`
	PackageID             *string          `json:"packageId,omitempty"`
	OrganizationID        *string          `json:"organizationId,omitempty"`
	ActionConfig          interface{}      `json:"actionConfig,omitempty"`
	Version               int              `json:"version"`
	IconURL               *string          `json:"iconUrl,omitempty"`
	DocumentationURL      *string          `json:"documentationUrl,omitempty"`
	Categories            []string         `json:"categories"`
	InputParameterSchema  interface{}      `json:"inputParameterSchema,omitempty"`
	OutputParameterSchema interface{}      `json:"outputParameterSchema,omitempty"`
	PricingConfig         interface{}      `json:"pricingConfig,omitempty"`
	ActionLabels          interface{}      `json:"actionLabels,omitempty"`
	IsPublic              bool             `json:"isPublic"`
	IsActive              bool             `json:"isActive"`
	MaxLatencyMs          int              `json:"maxLatencyMs"`
	CreatedAt             time.Time        `json:"createdAt"`
	UpdatedAt             time.Time        `json:"updatedAt"`
	Package               *PackageResponse `json:"package,omitempty"`
}

// GetActionForAdminResponse represents the response structure for GetActionForAdmin API
type GetActionForAdminResponse struct {
	Success bool                    `json:"success"`
	Data    *ActionResponseForAdmin `json:"data,omitempty"`
	Errors  []string                `json:"errors,omitempty"`
}

// ToActionResponseForAdmin converts an ActionResponse to ActionResponseForAdmin with parsed JSONB fields
func ToActionResponseForAdmin(actionResponse *ActionResponse) *ActionResponseForAdmin {
	adminResponse := &ActionResponseForAdmin{
		ID:               actionResponse.ID,
		ActionKey:        actionResponse.ActionKey,
		ActionName:       actionResponse.ActionName,
		DisplayName:      actionResponse.DisplayName,
		Description:      actionResponse.Description,
		Type:             actionResponse.Type,
		DataSemanticType: actionResponse.DataSemanticType,
		PackageID:        actionResponse.PackageID,
		OrganizationID:   actionResponse.OrganizationID,
		Version:          actionResponse.Version,
		IconURL:          actionResponse.IconURL,
		DocumentationURL: actionResponse.DocumentationURL,
		Categories:       actionResponse.Categories,
		IsPublic:         actionResponse.IsPublic,
		IsActive:         actionResponse.IsActive,
		MaxLatencyMs:     actionResponse.MaxLatencyMs,
		CreatedAt:        actionResponse.CreatedAt,
		UpdatedAt:        actionResponse.UpdatedAt,
		Package:          actionResponse.Package,
	}

	// Parse JSONB fields into actual objects
	adminResponse.InputParameterSchema = utils.UnmarshalJSONB(actionResponse.InputParameterSchema)
	adminResponse.OutputParameterSchema = utils.UnmarshalJSONB(actionResponse.OutputParameterSchema)
	adminResponse.PricingConfig = utils.UnmarshalJSONB(actionResponse.PricingConfig)
	adminResponse.ActionLabels = utils.UnmarshalJSONB(actionResponse.ActionLabels)
	adminResponse.ActionConfig = utils.UnmarshalJSONB(actionResponse.ActionConfig)

	return adminResponse
}
