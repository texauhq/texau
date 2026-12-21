package responses

import (
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// IntegrationProviderResponse represents an integration provider (ActionPackage)
type IntegrationProviderResponse struct {
	ID               string          `json:"id"`
	PackageKey       string          `json:"packageKey"`
	DisplayName      string          `json:"displayName"`
	Description      *string         `json:"description,omitempty"`
	IconURL          *string         `json:"iconUrl,omitempty"`
	Categories       []string        `json:"categories"`
	IsActive         bool            `json:"isActive"`
	IsConnected      bool            `json:"isConnected"`
	ConnectionID     *string         `json:"connectionId,omitempty"`
	ConnectionStatus *string         `json:"connectionStatus,omitempty"`
	AuthConfig       json.RawMessage `json:"authConfig,omitempty"`
}

// IntegrationProvidersResponse represents the response for listing integration providers
type IntegrationProvidersResponse struct {
	Data []IntegrationProviderResponse `json:"data"`
}

// IntegrationActionResponse represents an integration action (ActionRegistry)
type IntegrationActionResponse struct {
	ID                    string          `json:"id"`
	ActionKey             string          `json:"actionKey"`
	ActionName            string          `json:"actionName"`
	DisplayName           string          `json:"displayName"`
	Description           *string         `json:"description,omitempty"`
	InputParameterSchema  json.RawMessage `json:"inputParameterSchema,omitempty"`
	OutputParameterSchema json.RawMessage `json:"outputParameterSchema,omitempty"`
	IsActive              bool            `json:"isActive"`
}

// IntegrationActionsResponse represents the response for listing integration actions
type IntegrationActionsResponse struct {
	Data       []IntegrationActionResponse `json:"data"`
	PackageID  string                      `json:"packageId"`
	PackageKey string                      `json:"packageKey"`
}

// IntegrationConnectionResponse represents an integration connection (WorkspaceApiKey)
type IntegrationConnectionResponse struct {
	ID                 string                    `json:"id"`
	PackageID          string                    `json:"packageId"`
	PackageKey         string                    `json:"packageKey"`
	ProviderName       string                    `json:"providerName"`
	IconURL            string                    `json:"iconUrl,omitempty"`
	KeyName            string                    `json:"keyName"`
	Description        *string                   `json:"description,omitempty"`
	AuthType           string                    `json:"authType"`
	AccountID          string                    `json:"accountId,omitempty"`
	AccountName        string                    `json:"accountName,omitempty"`
	AccountEmail       string                    `json:"accountEmail,omitempty"`
	IsActive           bool                      `json:"isActive"`
	VerificationStatus models.VerificationStatus `json:"verificationStatus"`
	LastVerifiedAt     *time.Time                `json:"lastVerifiedAt,omitempty"`
	ExpiresAt          *string                   `json:"expiresAt,omitempty"`
	CreatedAt          time.Time                 `json:"createdAt"`
	UpdatedAt          time.Time                 `json:"updatedAt"`
}

// IntegrationConnectionListResponse represents the response for listing connections
type IntegrationConnectionListResponse struct {
	Data       []IntegrationConnectionResponse `json:"data"`
	Pagination PaginationResponse              `json:"pagination"`
}

// OAuthInitiateResponse represents the response for initiating OAuth flow
type OAuthInitiateResponse struct {
	AuthorizationURL string `json:"authorizationUrl"`
	State            string `json:"state"`
	Provider         string `json:"provider"`
}

// TestConnectionResponse represents the response for testing a connection
type TestConnectionResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	AccountID string `json:"accountId,omitempty"`
}

// KeyTestResponse is the body of POST /integrations/test. Success and Message mirror Ok
// for clients that read the older TestConnectionResponse shape. Charged is always false.
type KeyTestResponse struct {
	Ok      bool     `json:"ok"`
	Balance *float64 `json:"balance"`
	Charged bool     `json:"charged"`
	Success bool     `json:"success"`
	Message string   `json:"message"`
}

// KeyDependentsResponse lists what uses a workspace key: column and schedule names.
type KeyDependentsResponse struct {
	Columns   []string `json:"columns"`
	Schedules []string `json:"schedules"`
}

// ToIntegrationProviderResponse converts an ActionPackage to IntegrationProviderResponse
func ToIntegrationProviderResponse(pkg *models.ActionPackage, connection *models.WorkspaceApiKey) *IntegrationProviderResponse {
	response := &IntegrationProviderResponse{
		ID:          pkg.ID,
		PackageKey:  pkg.PackageKey,
		DisplayName: pkg.DisplayName,
		Description: pkg.Description,
		IconURL:     pkg.IconURL,
		Categories:  pkg.Categories,
		IsActive:    pkg.IsActive,
		IsConnected: connection != nil,
	}

	response.AuthConfig = publicAuthConfig(pkg.AuthConfig)

	// Add connection info if connected
	if connection != nil {
		response.ConnectionID = &connection.ID
		status := string(connection.VerificationStatus)
		response.ConnectionStatus = &status
	}

	return response
}

// ToIntegrationConnectionResponse converts a WorkspaceApiKey to IntegrationConnectionResponse
func ToIntegrationConnectionResponse(apiKey *models.WorkspaceApiKey) *IntegrationConnectionResponse {
	response := &IntegrationConnectionResponse{
		ID:                 apiKey.ID,
		PackageID:          apiKey.PackageID,
		KeyName:            apiKey.KeyName,
		Description:        apiKey.Description,
		IsActive:           apiKey.IsActive,
		VerificationStatus: apiKey.VerificationStatus,
		LastVerifiedAt:     apiKey.LastVerifiedAt,
		CreatedAt:          apiKey.CreatedAt,
		UpdatedAt:          apiKey.UpdatedAt,
	}

	// Extract auth config data
	if apiKey.AuthConfig != nil {
		if authType, ok := apiKey.AuthConfig["auth_type"].(string); ok {
			response.AuthType = authType
		}
		if accountID, ok := apiKey.AuthConfig["account_id"].(string); ok {
			response.AccountID = accountID
		}
		if accountName, ok := apiKey.AuthConfig["account_name"].(string); ok {
			response.AccountName = accountName
		}
		if accountEmail, ok := apiKey.AuthConfig["account_email"].(string); ok {
			response.AccountEmail = accountEmail
		}
		if expiresAt, ok := apiKey.AuthConfig["expires_at"].(string); ok {
			response.ExpiresAt = &expiresAt
		}
	}

	// Add package info if available
	if apiKey.Package != nil {
		response.PackageKey = apiKey.Package.PackageKey
		response.ProviderName = apiKey.Package.DisplayName
		if apiKey.Package.IconURL != nil {
			response.IconURL = *apiKey.Package.IconURL
		}
	}

	return response
}

// ToIntegrationActionResponse converts an ActionRegistry to IntegrationActionResponse
func ToIntegrationActionResponse(action *models.ActionRegistry) *IntegrationActionResponse {
	response := &IntegrationActionResponse{
		ID:          action.ID,
		ActionKey:   action.ActionKey,
		ActionName:  action.ActionName,
		DisplayName: action.DisplayName,
		Description: action.Description,
		IsActive:    action.IsActive,
	}

	if len(action.InputParameterSchema) > 0 {
		response.InputParameterSchema = json.RawMessage(action.InputParameterSchema)
	}
	if len(action.OutputParameterSchema) > 0 {
		response.OutputParameterSchema = json.RawMessage(action.OutputParameterSchema)
	}

	return response
}

// publicAuthConfig keeps only the keys the web app reads (type, fields) so OAuth
// client secrets and URLs never reach the browser. Returns nil for empty or invalid input.
func publicAuthConfig(raw json.RawMessage) json.RawMessage {
	// Pick only form metadata. Stored fields can also contain credential values.
	var public struct {
		Type   string `json:"type,omitempty"`
		Fields []struct {
			Key         string `json:"key,omitempty"`
			Name        string `json:"name,omitempty"`
			Type        string `json:"type,omitempty"`
			Label       string `json:"label,omitempty"`
			Required    *bool  `json:"required,omitempty"`
			Placeholder string `json:"placeholder,omitempty"`
			Description string `json:"description,omitempty"`
			HelpText    string `json:"helpText,omitempty"`
			Placement   string `json:"placement,omitempty"`
		} `json:"fields,omitempty"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &public) != nil {
		return nil
	}
	out, err := json.Marshal(public)
	if err != nil {
		return nil
	}
	return out
}
