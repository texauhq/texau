package validation

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// TestValidateUpdateOrganization tests organization update validation
func TestValidateUpdateOrganization(t *testing.T) {
	validator := NewValidator()

	tests := []struct {
		name          string
		req           *requests.UpdateOrganizationRequest
		expectError   bool
		errorContains string
	}{
		{
			name: "Valid name update",
			req: &requests.UpdateOrganizationRequest{
				Name: "Acme Corporation",
			},
			expectError: false,
		},
		{
			name: "Valid slug update",
			req: &requests.UpdateOrganizationRequest{
				Slug: "acme-corp",
			},
			expectError: false,
		},
		{
			name: "Valid name and slug update",
			req: &requests.UpdateOrganizationRequest{
				Name: "Acme Corporation",
				Slug: "acme-corp",
			},
			expectError: false,
		},
		{
			name: "Slug with underscores",
			req: &requests.UpdateOrganizationRequest{
				Slug: "acme_corp_2024",
			},
			expectError: false,
		},
		{
			name: "No fields provided",
			req: &requests.UpdateOrganizationRequest{
				Name: "",
				Slug: "",
			},
			expectError:   true,
			errorContains: "at least one field",
		},
		{
			name: "Name only whitespace",
			req: &requests.UpdateOrganizationRequest{
				Name: "   ",
			},
			expectError:   true,
			errorContains: "cannot be empty or contain only whitespace",
		},
		{
			name: "Name too long",
			req: &requests.UpdateOrganizationRequest{
				Name: string(make([]byte, 256)),
			},
			expectError:   true,
			errorContains: "cannot exceed 255 characters",
		},
		{
			name: "Slug only whitespace",
			req: &requests.UpdateOrganizationRequest{
				Slug: "   ",
			},
			expectError:   true,
			errorContains: "cannot be empty or contain only whitespace",
		},
		{
			name: "Slug too long",
			req: &requests.UpdateOrganizationRequest{
				Slug: string(make([]byte, 101)),
			},
			expectError:   true,
			errorContains: "cannot exceed 100 characters",
		},
		{
			name: "Slug with invalid characters - spaces",
			req: &requests.UpdateOrganizationRequest{
				Slug: "acme corp",
			},
			expectError:   true,
			errorContains: "can only contain alphanumeric characters, hyphens, and underscores",
		},
		{
			name: "Slug with invalid characters - special chars",
			req: &requests.UpdateOrganizationRequest{
				Slug: "acme@corp!",
			},
			expectError:   true,
			errorContains: "can only contain alphanumeric characters, hyphens, and underscores",
		},
		{
			name: "Slug with dots",
			req: &requests.UpdateOrganizationRequest{
				Slug: "acme.corp",
			},
			expectError:   true,
			errorContains: "can only contain alphanumeric characters, hyphens, and underscores",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateUpdateOrganization(tt.req)

			if tt.expectError {
				assert.Error(t, err)
				if tt.errorContains != "" {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestValidateOrganizationID tests organization ID validation
func TestValidateOrganizationID(t *testing.T) {
	validator := NewValidator()

	tests := []struct {
		name          string
		id            string
		expectError   bool
		errorContains string
	}{
		{
			name:        "Valid UUID v4",
			id:          "550e8400-e29b-41d4-a716-446655440000",
			expectError: false,
		},
		{
			name:        "Valid UUID v1",
			id:          "f47ac10b-58cc-11e6-8b77-86f30ca893d3",
			expectError: false,
		},
		{
			name:          "Empty ID",
			id:            "",
			expectError:   true,
			errorContains: "cannot be empty",
		},
		{
			name:          "Whitespace only",
			id:            "   ",
			expectError:   true,
			errorContains: "cannot be empty",
		},
		{
			name:          "Invalid UUID - too short",
			id:            "550e8400",
			expectError:   true,
			errorContains: "must be a valid UUID",
		},
		{
			name:          "Invalid UUID - wrong format",
			id:            "not-a-uuid",
			expectError:   true,
			errorContains: "must be a valid UUID",
		},
		{
			name:          "Invalid UUID - wrong character",
			id:            "550e8400-e29b-41d4-a716-44665544000g",
			expectError:   true,
			errorContains: "must be a valid UUID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateOrganizationID(tt.id)

			if tt.expectError {
				assert.Error(t, err)
				if tt.errorContains != "" {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestValidateUpdateOrganization_EdgeCases tests edge cases
func TestValidateUpdateOrganization_EdgeCases(t *testing.T) {
	validator := NewValidator()

	t.Run("Name with leading/trailing spaces (should be trimmed)", func(t *testing.T) {
		req := &requests.UpdateOrganizationRequest{
			Name: "  Acme Corp  ",
		}
		err := validator.ValidateUpdateOrganization(req)
		assert.NoError(t, err)
		assert.Equal(t, "Acme Corp", req.Name)
	})

	t.Run("Slug with leading/trailing spaces (should be trimmed)", func(t *testing.T) {
		req := &requests.UpdateOrganizationRequest{
			Slug: "  acme-corp  ",
		}
		err := validator.ValidateUpdateOrganization(req)
		assert.NoError(t, err)
		assert.Equal(t, "acme-corp", req.Slug)
	})

	t.Run("Name exactly 255 characters", func(t *testing.T) {
		req := &requests.UpdateOrganizationRequest{
			Name: string(make([]byte, 255)),
		}
		err := validator.ValidateUpdateOrganization(req)
		assert.NoError(t, err)
	})

	t.Run("Slug exactly 100 characters", func(t *testing.T) {
		slug := ""
		for i := 0; i < 100; i++ {
			slug += "a"
		}
		req := &requests.UpdateOrganizationRequest{
			Slug: slug,
		}
		err := validator.ValidateUpdateOrganization(req)
		assert.NoError(t, err)
	})
}
