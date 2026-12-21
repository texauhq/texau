package requests

import "fmt"

// TemplateURI represents URL parameters for template routes
type TemplateURI struct {
	TemplateID string `uri:"id" binding:"required,uuid"`
}

// GetTemplatesRequest represents the request parameters for getting templates
type GetTemplatesRequest struct {
	PaginationQuery
	SortQuery
	Tags             []string `form:"tags"`
	Category         string   `form:"category"`
	OrganizationID   string   `form:"organizationId"`
	WorkspaceID      string   `form:"workspaceId"`
	UserID           string   `form:"userId"`
	IsSystemTemplate *bool    `form:"isSystemTemplate"`
	IsFeatured       *bool    `form:"isFeatured"`
	IsActive         *bool    `form:"isActive"`
	Role             string   `form:"role"`
	Goal             []string `form:"goal"`
	GetDefault       *bool    `form:"getDefault"`
	IsFavorite       *bool    `form:"isFavorite"`
	Minimal          bool     `form:"minimal"` // When true, return only id and displayName (for admin dropdowns)
}

// CloneTemplateRequest represents the request to clone a template
type CloneTemplateRequest struct {
	WorkspaceID string  `json:"workspaceId" binding:"required,uuid"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

// RateTemplateRequest represents the request to rate a template
type RateTemplateRequest struct {
	Rating int     `json:"rating" binding:"required,min=1,max=5"`
	Review *string `json:"review,omitempty"`
}

// CreateTemplateRequest represents the request to create a new template with preview
type CreateTemplateRequest struct {
	YAMLContent string `json:"yamlContent" binding:"required"`
	WorkspaceID string `json:"workspaceId" binding:"required,uuid"`
}

// RefreshTemplatePreviewRequest represents the request to refresh preview data for templates
// or add sample data to existing table instances
// WorkspaceID and OrganizationID are fetched from the template itself for template previews
type RefreshTemplatePreviewRequest struct {
	TemplateIDs      []string `json:"templateIds,omitempty" binding:"omitempty,dive,uuid"`      // Optional: specific template IDs to refresh preview for
	TableInstanceIDs []string `json:"tableInstanceIds,omitempty" binding:"omitempty,dive,uuid"` // Optional: specific table instance IDs to add sample data to
	All              bool     `json:"all,omitempty"`                                            // Optional: if true, refreshes preview tables for all templates
	ForceRegenerate  bool     `json:"forceRegenerate,omitempty"`                                // Optional: if true, forces regeneration even if OpenAI-generated data exists
}
type DeleteTemplateRequest struct {
	TemplateID string `json:"templateId" binding:"required,uuid"`
}

// Validate performs custom validation for RefreshTemplatePreviewRequest
func (r *RefreshTemplatePreviewRequest) Validate() error {
	// Count how many modes are specified
	modesSpecified := 0
	if r.All {
		modesSpecified++
	}
	if len(r.TemplateIDs) > 0 {
		modesSpecified++
	}
	if len(r.TableInstanceIDs) > 0 {
		modesSpecified++
	}

	// Exactly one mode must be specified
	if modesSpecified == 0 {
		return fmt.Errorf("must specify one of: 'all' (true), 'templateIds' (array), or 'tableInstanceIds' (array)")
	}

	if modesSpecified > 1 {
		return fmt.Errorf("cannot specify multiple modes - please use only one of: 'all', 'templateIds', or 'tableInstanceIds'")
	}

	return nil
}

// TargetPersona represents the target persona for a template
type TargetPersona struct {
	Goals    *string  `json:"goals,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	Industry *string  `json:"industry,omitempty"`
}

// SaveTableAsTemplateRequest represents the request to save an existing table as a template
type SaveTableAsTemplateRequest struct {
	TemplateName  string         `json:"templateName" binding:"required"`
	Description   *string        `json:"description,omitempty"`
	Category      *string        `json:"category,omitempty"`
	Tags          []string       `json:"tags,omitempty"`
	UseCase       *string        `json:"useCase,omitempty"`
	TargetPersona *TargetPersona `json:"targetPersona,omitempty"`
}

// UpdateTemplateMetadataRequest represents the request to update template metadata.
// This request supports partial updates - only provided (non-nil/non-empty) fields will be updated.
// Fields can be categorized as:
//   - Direct fields: Update both the database column and the metadata JSONB field
//   - Metadata-only fields: Update only the metadata JSONB field, not database columns
type UpdateTemplateMetadataRequest struct {
	// TemplateName is a direct field. Updates both the "templateName" database column
	// and the metadata["name"] field. If nil, the field is not updated.
	TemplateName *string `json:"templateName,omitempty"`

	// Description is a direct field. Updates both the "description" database column
	// and the metadata["description"] field. If nil, the field is not updated.
	Description *string `json:"description,omitempty"`

	// Category is a direct field. Updates both the "category" database column
	// and the metadata["category"] field. If nil, the field is not updated.
	Category *string `json:"category,omitempty"`

	// Tags is a direct field. Updates both the "tags" database column (as StringArray)
	// and the metadata["tags"] field. If nil or empty, the field is not updated.
	Tags []string `json:"tags,omitempty"`

	// UseCase is a direct field. Updates both the "useCase" database column
	// and the metadata["use_case"] field. If nil, the field is not updated.
	UseCase *string `json:"useCase,omitempty"`

	// TargetPersona is a direct field. Updates only the "targetPersona" database column
	// (as JSONB). Supports partial updates - only provided sub-fields (Goals, Roles, Industry)
	// are updated, preserving existing values for omitted sub-fields. If nil, the field is not updated.
	TargetPersona *TargetPersona `json:"targetPersona,omitempty"`

	// Is System Template is a direct field, responsible for adding the official badge on frontend
	IsSystemTemplate *bool `json:"isSystemTemplate,omitempty"`

	// IsPublic is a direct field. Updates both the "isPublic" database column
	// and the metadata["is_public"] field. If nil, the field is not updated.
	IsPublic *bool `json:"isPublic,omitempty"`

	// IsFeatured is a direct field. Updates only the "isFeatured" database column.
	// This field is not stored in metadata. If nil, the field is not updated.
	IsFeatured *bool `json:"isFeatured,omitempty"`

	// IsActive is a direct field. Updates both the "isActive" database column
	// and the metadata["is_active"] field. If nil, the field is not updated.
	IsActive *bool `json:"isActive,omitempty"`

	// PreviewImageURL is a direct field. Updates both the "previewImageUrl" database column
	// and the metadata["preview_image_url"] field. If nil, the field is not updated.
	PreviewImageURL *string `json:"previewImageUrl,omitempty"`

	// VideoDemoURL is a direct field. Updates both the "videoDemoUrl" database column
	// and the metadata["video_demo_url"] field. If nil, the field is not updated.
	VideoDemoURL *string `json:"videoDemoUrl,omitempty"`

	// IsPremium is a direct field. Updates both the "isPremium" database column
	// and the metadata["is_premium"] field. If nil, the field is not updated.
	IsPremium *bool `json:"isPremium,omitempty"`

	// CreditCostEstimate is a direct field. Updates both the "creditCostEstimate" database column
	// and the metadata["credit_cost_estimate"] field. If nil, the field is not updated.
	CreditCostEstimate *int `json:"creditCostEstimate,omitempty"`

	// Steps is a metadata-only field. Updates only the metadata["steps"] field in the JSONB column.
	// Does not update any database column. If empty or nil, the field is not updated.
	Steps []string `json:"steps,omitempty"`

	// Integrations is a metadata-only field. Updates only the metadata["integrations"] field in the JSONB column.
	// Does not update any database column. If empty or nil, the field is not updated.
	Integrations []string `json:"integrations,omitempty"`
}
