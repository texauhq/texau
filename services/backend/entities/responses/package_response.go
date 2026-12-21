package responses

import (
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/utils"
)

// PackageResponse represents a single package in the response
type PackageResponse struct {
	ID              string                 `json:"id"`
	PackageKey      string                 `json:"packageKey"`
	DisplayName     string                 `json:"displayName"`
	Description     *string                `json:"description,omitempty"`
	IsTexauProvided bool                   `json:"isTexauProvided"`
	IconURL         *string                `json:"iconUrl,omitempty"`
	Categories      []string               `json:"categories"`
	TestConfig      map[string]interface{} `json:"testConfig,omitempty"`
	AuthConfig      map[string]interface{} `json:"authConfig,omitempty"`
	IsActive        bool                   `json:"isActive"`
	IsSystemPackage bool                   `json:"isSystemPackage"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

// RedactForPublic drops testConfig and reduces authConfig to type and fields
// (reusing publicAuthConfig) so non-admin callers never see secrets.
func (p *PackageResponse) RedactForPublic() {
	p.TestConfig = nil
	raw, err := json.Marshal(p.AuthConfig)
	if err != nil || len(p.AuthConfig) == 0 {
		p.AuthConfig = nil
		return
	}
	var pub map[string]interface{}
	if json.Unmarshal(publicAuthConfig(raw), &pub) != nil {
		pub = nil
	}
	p.AuthConfig = pub
}

// PaginationMeta represents pagination metadata
type PaginationMeta struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"totalPages"`
}

// GetPackagesResponse represents the response for getting packages
type GetPackagesResponse struct {
	Data       []PackageResponse `json:"data"`
	Pagination PaginationMeta    `json:"pagination"`
}

// ToPackageResponse converts a models.ActionPackage to PackageResponse
func ToPackageResponse(pkg *models.ActionPackage) *PackageResponse {
	if pkg == nil {
		return nil
	}

	response := &PackageResponse{
		ID:              pkg.ID,
		PackageKey:      pkg.PackageKey,
		DisplayName:     pkg.DisplayName,
		Description:     pkg.Description,
		IsTexauProvided: pkg.IsTexauProvided,
		IconURL:         pkg.IconURL,
		Categories:      pkg.Categories,
		IsActive:        pkg.IsActive,
		IsSystemPackage: pkg.IsSystemPackage,
		CreatedAt:       pkg.CreatedAt,
		UpdatedAt:       pkg.UpdatedAt,
	}

	// Convert JSONB fields from json.RawMessage to map
	if testConfig := utils.UnmarshalJSONBToMap(pkg.TestConfig); testConfig != nil {
		response.TestConfig = testConfig
	}
	if authConfig := utils.UnmarshalJSONBToMap(pkg.AuthConfig); authConfig != nil {
		response.AuthConfig = authConfig
	}

	return response
}

// CreatePackageResponse represents the response for creating a package
type CreatePackageResponse struct {
	Success  bool             `json:"success"`
	Data     *PackageResponse `json:"data,omitempty"`
	Errors   []string         `json:"errors,omitempty"`
	Warnings []string         `json:"warnings,omitempty"`
}

// GeneratedPackageData represents the AI-generated package data (before saving to database)
type GeneratedPackageData struct {
	PackageKey      string                 `json:"packageKey"`
	DisplayName     string                 `json:"displayName"`
	Description     *string                `json:"description,omitempty"`
	IsTexauProvided bool                   `json:"isTexauProvided"`
	IconURL         *string                `json:"iconUrl,omitempty"`
	Categories      []string               `json:"categories"`
	TestConfig      map[string]interface{} `json:"testConfig"`
	AuthConfig      map[string]interface{} `json:"authConfig"`
	IsActive        bool                   `json:"isActive"`
	IsSystemPackage bool                   `json:"isSystemPackage"`
}

// ToCreatePackageRequest converts GeneratedPackageData to CreatePackageRequest
func (g *GeneratedPackageData) ToCreatePackageRequest() *requests.CreatePackageRequest {
	return &requests.CreatePackageRequest{
		PackageKey:      g.PackageKey,
		DisplayName:     g.DisplayName,
		Description:     g.Description,
		IsTexauProvided: g.IsTexauProvided,
		IconURL:         g.IconURL,
		Categories:      g.Categories,
		TestConfig:      g.TestConfig,
		AuthConfig:      g.AuthConfig,
		IsActive:        g.IsActive,
		IsSystemPackage: g.IsSystemPackage,
	}
}

// GeneratePackageResponse represents the response for generating a package with AI
type GeneratePackageResponse struct {
	Success  bool                  `json:"success"`
	Data     *GeneratedPackageData `json:"data,omitempty"`
	Errors   []string              `json:"errors,omitempty"`
	Warnings []string              `json:"warnings,omitempty"`
}

// UpdatePackageResponse represents the response for updating a package
type UpdatePackageResponse struct {
	Success  bool             `json:"success"`
	Data     *PackageResponse `json:"data,omitempty"`
	Errors   []string         `json:"errors,omitempty"`
	Warnings []string         `json:"warnings,omitempty"`
}

// AIEditPackageResponse represents the response for AI editing a package
type AIEditPackageResponse struct {
	Success  bool             `json:"success"`
	Data     *PackageResponse `json:"data,omitempty"`
	Errors   []string         `json:"errors,omitempty"`
	Warnings []string         `json:"warnings,omitempty"`
}
