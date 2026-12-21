package validation

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// ==================== ORGANIZATION VALIDATION ====================

// ValidateUpdateOrganization validates the update organization request
func (v *validator) ValidateUpdateOrganization(req *requests.UpdateOrganizationRequest) error {
	// At least one field must be provided
	if req.Name == "" && req.Slug == "" {
		return fmt.Errorf("at least one field (name or slug) must be provided for update")
	}

	// Validate name if provided
	if req.Name != "" {
		req.Name = strings.TrimSpace(req.Name)
		if len(req.Name) == 0 {
			return fmt.Errorf("name cannot be empty or contain only whitespace")
		}
		if len(req.Name) > 255 {
			return fmt.Errorf("name cannot exceed 255 characters")
		}
	}

	// Validate slug if provided
	if req.Slug != "" {
		req.Slug = strings.TrimSpace(req.Slug)
		if len(req.Slug) == 0 {
			return fmt.Errorf("slug cannot be empty or contain only whitespace")
		}
		if len(req.Slug) > 100 {
			return fmt.Errorf("slug cannot exceed 100 characters")
		}
		// Slug should only contain alphanumeric characters, hyphens, and underscores
		slugRegex := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
		if !slugRegex.MatchString(req.Slug) {
			return fmt.Errorf("slug can only contain alphanumeric characters, hyphens, and underscores")
		}
	}

	return nil
}

// ValidateOrganizationID validates if the provided string is a valid UUID
func (v *validator) ValidateOrganizationID(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("organization ID cannot be empty")
	}

	// Validate UUID format
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("organization ID must be a valid UUID: %w", err)
	}

	return nil
}
