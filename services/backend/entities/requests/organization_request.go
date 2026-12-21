package requests

// UpdateOrganizationRequest represents the request body for updating an organization
type UpdateOrganizationRequest struct {
	Name string `json:"name,omitempty" binding:"omitempty,min=1,max=255"`
	Slug string `json:"slug,omitempty" binding:"omitempty,min=1,max=100,alphanum"`
}

// GetOrganizationByIDRequest represents the URL parameter for getting organization by ID
type GetOrganizationByIDRequest struct {
	ID string `uri:"id" binding:"required,uuid"`
}
