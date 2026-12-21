package requests

// GetPackagesRequest represents the request parameters for getting packages
type GetPackagesRequest struct {
	Search          string   `form:"search"`
	Categories      []string `form:"categories"`
	IsActive        *bool    `form:"isActive"`
	IsSystemPackage *bool    `form:"isSystemPackage"`
	SortBy          string   `form:"sortBy,default=createdAt"`
	SortOrder       string   `form:"sortOrder,default=desc" binding:"omitempty,oneof=asc desc"`
	Page            int      `form:"page,default=1" binding:"omitempty,min=1"`
	Limit           int      `form:"limit,default=15" binding:"omitempty,min=1,max=100"`
	Minimal         bool     `form:"minimal"`
}

// PackageURI represents the URL parameters for package routes
type PackageURI struct {
	PackageID string `uri:"id" binding:"required,uuid"`
}

// CreatePackageRequest represents the request to create a package
type CreatePackageRequest struct {
	PackageKey      string                 `json:"packageKey" binding:"required"`
	DisplayName     string                 `json:"displayName" binding:"required"`
	Description     *string                `json:"description,omitempty"`
	IsTexauProvided bool                   `json:"isTexauProvided"`
	IconURL         *string                `json:"iconUrl,omitempty"`
	Categories      []string               `json:"categories"`
	TestConfig      map[string]interface{} `json:"testConfig" binding:"required"`
	AuthConfig      map[string]interface{} `json:"authConfig" binding:"required"`
	IsActive        bool                   `json:"isActive"`
	IsSystemPackage bool                   `json:"isSystemPackage"`
}

// GeneratePackageRequest represents the request to generate a package with AI
type GeneratePackageRequest struct {
	ProviderName     string   `json:"providerName" binding:"required"`
	AuthType         string   `json:"authType" binding:"required,oneof=api_key oauth2 bearer_token"`
	APIDocumentation string   `json:"apiDocumentation,omitempty"`
	CurlCommand      string   `json:"curlCommand,omitempty"`
	Categories       []string `json:"categories,omitempty"`
}

// UpdatePackageRequest represents the request to update a package
type UpdatePackageRequest struct {
	DisplayName     *string                `json:"displayName,omitempty"`
	Description     *string                `json:"description,omitempty"`
	IsTexauProvided *bool                  `json:"isTexauProvided,omitempty"`
	IconURL         *string                `json:"iconUrl,omitempty"`
	Categories      []string               `json:"categories,omitempty"`
	TestConfig      map[string]interface{} `json:"testConfig,omitempty"`
	AuthConfig      map[string]interface{} `json:"authConfig,omitempty"`
	IsActive        *bool                  `json:"isActive,omitempty"`
	IsSystemPackage *bool                  `json:"isSystemPackage,omitempty"`
}

// AIEditPackageRequest represents the request to edit a package with AI
type AIEditPackageRequest struct {
	Instruction string `json:"instruction" binding:"required"`
}
