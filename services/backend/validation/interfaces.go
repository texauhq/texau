package validation

import "github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"

// Validator defines all validation methods
type Validator interface {
	// Organization validation methods
	ValidateUpdateOrganization(req *requests.UpdateOrganizationRequest) error
	ValidateOrganizationID(id string) error
}
