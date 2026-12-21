package requests

// IntegrationProviderURI represents URL parameters for integration provider routes
type IntegrationProviderURI struct {
	PackageID string `uri:"packageId" binding:"required,uuid"`
}

// IntegrationConnectionURI represents URL parameters for integration connection routes
type IntegrationConnectionURI struct {
	ConnectionID string `uri:"connectionId" binding:"required,uuid"`
}

// WorkspaceConnectionURI represents URL parameters for workspace connection routes
type WorkspaceConnectionURI struct {
	WorkspaceID  string `uri:"workspaceId" binding:"required,uuid"`
	ConnectionID string `uri:"connectionId" binding:"required,uuid"`
}

// IntegrationCallbackURI represents URL parameters for OAuth callback
type IntegrationCallbackURI struct {
	Provider string `uri:"provider" binding:"required"`
}

// InitiateOAuthRequest represents the request to initiate OAuth flow
type InitiateOAuthRequest struct {
	PackageID string `json:"packageId" binding:"required,uuid"`
}

// ConnectWithAPIKeyRequest represents the request to connect via API key
type ConnectWithAPIKeyRequest struct {
	PackageID   string            `json:"packageId" binding:"required,uuid"`
	Credentials map[string]string `json:"credentials" binding:"required"`
	KeyName     string            `json:"keyName"`
	Description string            `json:"description"`
}

// ReplaceAPIKeyRequest is the body of PUT /workspaces/:workspaceId/integrations/connections/:connectionId/api-key.
type ReplaceAPIKeyRequest struct {
	Credentials map[string]string `json:"credentials" binding:"required"`
}

// TestProviderKeyRequest is the body of POST /integrations/test. The client sends
// integrationCatalogId (package ID or packageKey) and credentials; provider and key are
// the short form from docs/contracts/auth.md. Credentials are never stored.
// For a saved key the client sends connectionId and workspaceId instead.
// "richapi" resolves the verified RichAPI connection for the workspace.
type TestProviderKeyRequest struct {
	WorkspaceID          string            `json:"workspaceId"`
	ConnectionID         string            `json:"connectionId"`
	IntegrationCatalogID string            `json:"integrationCatalogId"`
	Credentials          map[string]string `json:"credentials"`
	Provider             string            `json:"provider"`
	Key                  string            `json:"key"`
}

// OAuthCallbackQuery represents query parameters for OAuth callback
type OAuthCallbackQuery struct {
	Code  string `form:"code" binding:"required"`
	State string `form:"state"`
	// AccountsServer is added by Zoho (multi-data-center clients) and names the DC that owns the account.
	AccountsServer string `form:"accounts-server"`
}

// ListIntegrationConnectionsQuery represents query parameters for listing connections
type ListIntegrationConnectionsQuery struct {
	PackageID string `form:"packageId"`
	IsActive  *bool  `form:"isActive"`
}

// ListIntegrationProvidersQuery represents query parameters for listing integration providers
type ListIntegrationProvidersQuery struct {
	Category        string `form:"category"`
	ExcludeCategory string `form:"excludeCategory"`
}
