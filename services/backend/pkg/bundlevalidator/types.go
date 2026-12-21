package bundlevalidator

const (
	// BundleFormat is the canonical format identifier for portable integration bundles.
	BundleFormat = "texau.integration-bundle"
	// BundleVersion is the current supported bundle schema version.
	BundleVersion = 1

	// SeverityError marks a blocking validation error.
	SeverityError = "error"
	// SeverityWarning marks a non-blocking validation warning.
	SeverityWarning = "warning"
)

// ValidActionCategories aligns with services/backend/services/action_generator_utils.go.
var ValidActionCategories = []string{"crm", "enrichment", "integration"}

// ValidDataSemanticTypes aligns with DATA_SEMANTIC_TYPES in services/backend/services/action_generator_utils.go.
var ValidDataSemanticTypes = []string{
	"id",
	"firstName", "lastName", "fullName", "namePrefix", "nameSuffix",
	"email",
	"phone",
	"jobTitle", "jobLevel", "department", "seniorityLevel", "employmentStatus", "yearsExperience",
	"linkedinProfileUrl",
	"twitterUrl", "twitterHandle",
	"githubUsername",
	"companyName", "companyDomain", "companyWebsite", "companyLinkedinUrl", "companyDescription", "companyTagline",
	"stockTicker", "crunchbaseUrl",
	"employeeCount", "employeeRange",
	"city", "state", "country", "countryCode", "postalCode",
	"date",
	"currency", "number",
	"text",
	"url",
	"boolean",
}

// ValidAuthTypes lists all supported package authentication types.
var ValidAuthTypes = []string{
	"api_key",
	"bearer_token",
	"basic",
	"oauth2",
	"none",
	"composio",
}

// ValidHTTPMethods lists allowed HTTP methods for testConfig and actionConfig requests.
var ValidHTTPMethods = []string{
	"GET",
	"POST",
	"PUT",
	"PATCH",
	"DELETE",
	"HEAD",
	"OPTIONS",
}

// BundleMetadata holds optional descriptive metadata for an IntegrationBundle.
type BundleMetadata struct {
	Name        string   `json:"name,omitempty"`
	Description string   `json:"description,omitempty"`
	Author      string   `json:"author,omitempty"`
	Source      string   `json:"source,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// IntegrationBundle is the portable JSON format for exporting, validating, and
// importing integration packages, actions, and waterfall templates.
type IntegrationBundle struct {
	Format     string          `json:"format"`
	Version    int             `json:"version"`
	ExportedAt string          `json:"exportedAt,omitempty"`
	Metadata   *BundleMetadata `json:"metadata,omitempty"`
	Packages   []PackageSpec   `json:"packages,omitempty"`
	Actions    []ActionSpec    `json:"actions,omitempty"`
	Waterfalls []WaterfallSpec `json:"waterfalls,omitempty"`
}

// PackageSpec defines a portable ActionPackage specification.
type PackageSpec struct {
	PackageKey      string         `json:"packageKey"`
	DisplayName     string         `json:"displayName"`
	Description     string         `json:"description,omitempty"`
	IsTexauProvided bool           `json:"isTexauProvided,omitempty"`
	IconURL         string         `json:"iconUrl,omitempty"`
	Categories      []string       `json:"categories,omitempty"`
	AllowedHosts    []string       `json:"allowedHosts,omitempty"`
	AuthConfig      map[string]any `json:"authConfig,omitempty"`
	TestConfig      map[string]any `json:"testConfig,omitempty"`
	IsActive        *bool          `json:"isActive,omitempty"`
	IsSystemPackage *bool          `json:"isSystemPackage,omitempty"`
}

// ActionSpec defines a portable ActionRegistry specification.
type ActionSpec struct {
	ActionKey              string           `json:"actionKey"`
	ActionName             string           `json:"actionName,omitempty"`
	DisplayName            string           `json:"displayName"`
	Description            string           `json:"description,omitempty"`
	RagDescription         string           `json:"ragDescription,omitempty"`
	PackageKey             string           `json:"packageKey"`
	Type                   string           `json:"type"`
	Version                int              `json:"version,omitempty"`
	IconURL                string           `json:"iconUrl,omitempty"`
	DocumentationURL       string           `json:"documentationUrl,omitempty"`
	Categories             []string         `json:"categories,omitempty"`
	DataSemanticType       []string         `json:"dataSemanticType,omitempty"`
	InputParameterSchema   []map[string]any `json:"inputParameterSchema,omitempty"`
	OutputParameterSchema  []map[string]any `json:"outputParameterSchema,omitempty"`
	PricingConfig          map[string]any   `json:"pricingConfig,omitempty"`
	ActionLabels           map[string]any   `json:"actionLabels,omitempty"`
	ActionConfig           map[string]any   `json:"actionConfig,omitempty"`
	OutputsMultipleResults bool             `json:"outputsMultipleResults,omitempty"`
	IsAsync                bool             `json:"isAsync,omitempty"`
	PollingConfig          map[string]any   `json:"pollingConfig,omitempty"`
	IsPublic               *bool            `json:"isPublic,omitempty"`
	IsActive               *bool            `json:"isActive,omitempty"`
	MaxLatencyMs           int              `json:"maxLatencyMs,omitempty"`
}

// WaterfallSpec defines a portable WaterfallTemplate specification.
type WaterfallSpec struct {
	TemplateKey             string         `json:"templateKey"`
	TemplateName            string         `json:"templateName"`
	Description             string         `json:"description,omitempty"`
	Category                string         `json:"category,omitempty"`
	Tags                    []string       `json:"tags,omitempty"`
	UseCase                 string         `json:"useCase,omitempty"`
	Version                 int            `json:"version,omitempty"`
	StopOnFirstSuccess      *bool          `json:"stopOnFirstSuccess,omitempty"`
	MaxProvidersToTry       *int           `json:"maxProvidersToTry,omitempty"`
	AggregatedInputMapping  map[string]any `json:"aggregatedInputMapping,omitempty"`
	AggregatedOutputMapping map[string]any `json:"aggregatedOutputMapping,omitempty"`
	ActionOutputFields      map[string]any `json:"actionOutputFields,omitempty"`
	ValidationConfig        map[string]any `json:"validationConfig,omitempty"`
	ActionSequence          []string       `json:"actionSequence"`
	AdditionalSettings      map[string]any `json:"additionalSettings,omitempty"`
	RunSettings             map[string]any `json:"runSettings,omitempty"`
	ConditionConfig         map[string]any `json:"conditionConfig,omitempty"`
	IsPremium               bool           `json:"isPremium,omitempty"`
	CreditCostEstimate      *int           `json:"creditCostEstimate,omitempty"`
	IsPublic                *bool          `json:"isPublic,omitempty"`
	IsActive                *bool          `json:"isActive,omitempty"`
	IsFeatured              bool           `json:"isFeatured,omitempty"`
	IsSystemTemplate        bool           `json:"isSystemTemplate,omitempty"`
}

// Diagnostic describes a single validation error or warning at a JSON path.
type Diagnostic struct {
	Path     string `json:"path"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

// Result aggregates all errors and warnings produced by a validation pass.
type Result struct {
	Valid         bool         `json:"valid"`
	Errors        []Diagnostic `json:"errors,omitempty"`
	Warnings      []Diagnostic `json:"warnings,omitempty"`
	OutboundHosts []string     `json:"outboundHosts,omitempty"`
}

// Lookup resolves existing packages and actions by key when validating
// standalone specs or incremental bundles against a target environment.
type Lookup interface {
	PackageByKey(key string) (*PackageSpec, bool)
	ActionByKey(key string) (*ActionSpec, bool)
}

// Options controls validation strictness and external reference resolution.
type Options struct {
	AllowLegacyKeys              bool
	AllowMissingLegacyTestConfig bool
	AllowNonAPIActionTypes       bool
	PreferLookupPackages         bool
	PackageAuthConfig            map[string]any
	Lookup                       Lookup
}

// NewResult returns an empty valid Result.
func NewResult() Result {
	return Result{Valid: true}
}

// AddError appends an error diagnostic and marks the result invalid.
func (r *Result) AddError(path, code, message string) {
	r.Errors = append(r.Errors, Diagnostic{
		Path:     path,
		Code:     code,
		Message:  message,
		Severity: SeverityError,
	})
	r.Valid = false
}

// AddWarning appends a warning diagnostic without invalidating the result.
func (r *Result) AddWarning(path, code, message string) {
	r.Warnings = append(r.Warnings, Diagnostic{
		Path:     path,
		Code:     code,
		Message:  message,
		Severity: SeverityWarning,
	})
}

// Add appends diagnostics according to their Severity (defaults to error).
func (r *Result) Add(diags ...Diagnostic) {
	for _, d := range diags {
		if d.Severity == SeverityWarning {
			r.Warnings = append(r.Warnings, d)
		} else {
			if d.Severity == "" {
				d.Severity = SeverityError
			}
			r.Errors = append(r.Errors, d)
			r.Valid = false
		}
	}
}

// Merge combines another Result into r.
func (r *Result) Merge(other Result) {
	r.Add(other.Errors...)
	r.Add(other.Warnings...)
}
