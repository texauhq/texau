package requests

// CleanDomainRequest represents the request to clean a domain URL
type CleanDomainRequest struct {
	MessyURL string `json:"messy_url" binding:"required,is_valid_url"`
}

// PredictGenderRequest represents the request to predict gender from a name
type PredictGenderRequest struct {
	Name string `json:"name" binding:"required"`
}

// EncodeURIComponentsRequest represents the request to encode URI components
type EncodeURIComponentsRequest struct {
	Value string `json:"value" binding:"required,max=1048576"` // Max 1MB
}

// CountOccurrencesRequest represents the request to count item occurrences
type CountOccurrencesRequest struct {
	Input           string `json:"input" binding:"required,max=1048576"` // Max 1MB
	Separator       string `json:"separator"`                            // Default: ","
	CaseInsensitive *bool  `json:"case_insensitive"`                     // Default: true
	Limit           int    `json:"limit" binding:"min=0,max=1000"`       // Default: 0 (no limit)
}

// FindSitemapURLsRequest represents the request to find sitemap URLs
type FindSitemapURLsRequest struct {
	Domain     string `json:"domain" binding:"required,is_valid_url,max=2048"`
	Keywords   string `json:"keywords"`
	ExactMatch bool   `json:"exact_match"`
}

// NormalizeDeduplicateListRequest represents the request to normalize and deduplicate a list
type NormalizeDeduplicateListRequest struct {
	Input             string `json:"input" binding:"required,max=1048576"` // Max 1MB - can be array or comma-separated
	RemoveEmptyValues *bool  `json:"remove_empty_values"`                  // Default: true
}

// IdentifyEmailTypeRequest represents the request to identify email type and extract domain
type IdentifyEmailTypeRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// ExtractURLsEmailsRequest represents the request to extract URLs and emails from text
type ExtractURLsEmailsRequest struct {
	Text string `json:"text" binding:"required,max=10485760"` // Max 10MB
}

// NormalizePhoneNumberRequest represents the request to normalize a phone number
type NormalizePhoneNumberRequest struct {
	PhoneNumber string  `json:"phone_number" binding:"required,max=50"`
	CountryCode *string `json:"country_code" binding:"omitempty,len=2"` // ISO 3166-1 alpha-2 (e.g., "US", "GB"), defaults to "US"
}

// NormalizeCompanyNameRequest represents the request to normalize a company name
type NormalizeCompanyNameRequest struct {
	CompanyName   string `json:"company_name" binding:"required,max=500"`
	NormalizeCase *bool  `json:"normalize_case"` // Default: true - converts ALL CAPS or all lowercase to Title Case
}

// RemoveExtraWhitespaceRequest represents the request to remove extra whitespace from text
type RemoveExtraWhitespaceRequest struct {
	InputText string `json:"input_text" binding:"required,max=10485760"` // Max 10MB
}

// FormatDateTimeRequest represents the request to format a date/time value
type FormatDateTimeRequest struct {
	Date             string  `json:"date" binding:"required,max=500"`
	Format           *string `json:"format"`            // Default: "2006-01-02 15:04:05" (ISO 8601)
	OriginalTimezone *string `json:"original_timezone"` // Default: "UTC"
	NewTimezone      *string `json:"new_timezone"`      // Optional: timezone to convert to
	Locale           *string `json:"locale"`            // Optional: locale for localized outputs (e.g., "en", "fr", "es")
}

// FindRedirectPageRequest represents the request to find the final redirect destination
type FindRedirectPageRequest struct {
	Link string `json:"link" binding:"required,is_valid_url,max=2048"`
}

// DistributeLeadsRoundRobinRequest represents the request to distribute leads in round-robin fashion
type DistributeLeadsRoundRobinRequest struct {
	AssignmentLabels           *string `json:"assignment_labels"`                                // Optional: comma-separated labels (e.g., names)
	ValuesAssociatedWithLabels string  `json:"values_associated_with_labels" binding:"required"` // Required: comma-separated values (e.g., IDs)
	CurrentIndex               *int    `json:"current_index"`                                    // Optional: current rotation index (for stateful rotation)
}
