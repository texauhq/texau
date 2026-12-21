package requests

// RecommendColumnsRequest represents the request to recommend columns for action input parameters
type RecommendColumnsRequest struct {
	TableID     string `json:"tableId" binding:"required,uuid"`
	WorkspaceID string `json:"-"` // Set from headers, not JSON
}
