package clients

// CrmCredentials represents the credentials stored for CRM integrations
type CrmCredentials struct {
	// OAuth credentials
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type,omitempty"`
	ExpiresIn    int    `json:"expires_in,omitempty"`
	IssuedAt     string `json:"issued_at,omitempty"`
	ClientId     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`

	// API Key credentials
	APIKey string `json:"api_key,omitempty"`

	// Pipedrive specific
	APIToken string `json:"api_token,omitempty"`
}
