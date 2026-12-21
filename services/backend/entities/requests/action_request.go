package requests

// ActionURI represents the URL parameters for action routes
type ActionURI struct {
	ActionID string `uri:"id" binding:"required,uuid"`
}

// GetActionsRequest represents query parameters for getting actions
type GetActionsRequest struct {
	PaginationQuery
	PackageID              string   `form:"packageId"`
	Categories             []string `form:"categories"`
	DataSemanticTypes      []string `form:"dataSemanticTypes"`
	Tags                   []string `form:"tags"`
	IsFeatured             *bool    `form:"isFeatured"`
	IsActive               *bool    `form:"isActive"`
	OutputsMultipleResults *bool    `form:"outputsMultipleResults"`
	CRMDirection           string   `form:"crmDirection" binding:"omitempty,oneof=incoming outgoing"`
	SortBy                 string   `form:"sortBy" binding:"omitempty,oneof=displayName createdAt credit usageCount"`
	SortOrder              string   `form:"sortOrder" binding:"omitempty,oneof=asc desc"`
	Minimal                bool     `form:"minimal"` // When true, return only id and displayName (for admin dropdowns)
}
