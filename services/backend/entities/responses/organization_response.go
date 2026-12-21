package responses

import "time"

// OrganizationResponse represents the response for organization data
type OrganizationResponse struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// GetOrganizationResponse represents the response for GET organization endpoint
type GetOrganizationResponse struct {
	Message string               `json:"message"`
	Data    OrganizationResponse `json:"data"`
}

// UpdateOrganizationResponse represents the response for UPDATE organization endpoint
type UpdateOrganizationResponse struct {
	Message string               `json:"message"`
	Data    OrganizationResponse `json:"data"`
}
