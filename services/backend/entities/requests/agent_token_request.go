package requests

// CreateAgentTokenRequest is the body of POST /api/v1/agent-tokens. The service validates it:
// name 1..80 characters after trimming, workspaceId a UUID, scopes a non-empty subset of the
// fixed list, expiresInDays 1..90 (30 when omitted).
type CreateAgentTokenRequest struct {
	Name          string   `json:"name"`
	WorkspaceID   string   `json:"workspaceId"`
	Scopes        []string `json:"scopes"`
	ExpiresInDays *int     `json:"expiresInDays"`
}
