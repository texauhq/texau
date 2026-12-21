package responses

import "time"

// AgentTokenResponse describes a personal access token without its secret.
type AgentTokenResponse struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	UserID      string     `json:"userId"`
	WorkspaceID string     `json:"workspaceId"`
	Scopes      []string   `json:"scopes"`
	TokenPrefix string     `json:"tokenPrefix"`
	Status      string     `json:"status"` // active, expired or revoked
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	LastUsedIP  *string    `json:"lastUsedIp"`
	RevokedAt   *time.Time `json:"revokedAt"`
}

// CreatedAgentTokenResponse is returned once, by the create call, and is the only place the
// plaintext token ever appears.
type CreatedAgentTokenResponse struct {
	AgentTokenResponse
	Token string `json:"token"`
}

// AgentTokenSelfResponse is what a personal access token learns about itself.
type AgentTokenSelfResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	WorkspaceID string    `json:"workspaceId"`
	Scopes      []string  `json:"scopes"`
	ExpiresAt   time.Time `json:"expiresAt"`
}
