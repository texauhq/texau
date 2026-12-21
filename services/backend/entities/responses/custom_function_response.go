package responses

// CleanDomainResponse represents the response from cleaning a domain URL
type CleanDomainResponse struct {
	CleanURL        *string `json:"clean_url"`
	CleanDomain     *string `json:"clean_domain"`
	ValidatedDomain bool    `json:"validated_domain"`
}

// PredictGenderResponse represents the response from gender prediction
type PredictGenderResponse struct {
	Name        string   `json:"name"`
	Gender      string   `json:"gender"` // male, female, or unknown
	Probability *float64 `json:"probability,omitempty"`
	Count       *int     `json:"count,omitempty"`
}

// EncodeURIComponentsResponse represents the response from encoding URI components
type EncodeURIComponentsResponse struct {
	OriginalValue string `json:"original_value"`
	EncodedValue  string `json:"encoded_value"`
}

// OccurrenceItem represents a single item with its count
type OccurrenceItem struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
}

// CountOccurrencesResponse represents the response from counting occurrences
type CountOccurrencesResponse struct {
	TotalItems  int              `json:"total_items"`
	UniqueItems int              `json:"unique_items"`
	Results     []OccurrenceItem `json:"results"`
}

// FindSitemapURLsResponse represents the response from finding sitemap URLs
type FindSitemapURLsResponse struct {
	Domain       string   `json:"domain"`
	SitemapURLs  []string `json:"sitemap_urls"`
	TotalURLs    int      `json:"total_urls"`
	FilteredURLs int      `json:"filtered_urls"`
	URLs         []string `json:"urls"`
}

// NormalizeDeduplicateListResponse represents the response from normalizing and deduplicating a list
type NormalizeDeduplicateListResponse struct {
	OriginalCount     int      `json:"original_count"`
	DeduplicatedCount int      `json:"deduplicated_count"`
	DedupedList       []string `json:"deduped_list"`
	DedupedString     string   `json:"deduped_string"`
}

// IdentifyEmailTypeResponse represents the response from identifying email type
type IdentifyEmailTypeResponse struct {
	GuessedName       string `json:"guessed_name"`
	Address           string `json:"address"`
	Username          string `json:"username"`
	Domain            string `json:"domain"`
	EmailProvider     string `json:"email_provider"`
	IsGmail           bool   `json:"is_gmail"`
	IsHotmail         bool   `json:"is_hotmail"`
	IsYahoo           bool   `json:"is_yahoo"`
	IsICloud          bool   `json:"is_icloud"`
	IsProton          bool   `json:"is_proton"`
	IsYandex          bool   `json:"is_yandex"`
	IsLikelyEducation bool   `json:"is_likely_education_email"`
	IsLikelyPersonal  bool   `json:"is_likely_personal_email"`
	IsLikelyCompany   bool   `json:"is_likely_company_email"`
}

// ExtractURLsEmailsResponse represents the response from extracting URLs and emails
type ExtractURLsEmailsResponse struct {
	URLs          []string `json:"urls"`
	Emails        []string `json:"emails"`
	URLCount      int      `json:"url_count"`
	EmailCount    int      `json:"email_count"`
	TotalCount    int      `json:"total_count"`
	URLsAndEmails []string `json:"urls_and_emails"`
	URLsString    string   `json:"urls_string"`   // Comma-separated URLs for easier consumption
	EmailsString  string   `json:"emails_string"` // Comma-separated emails for easier consumption
}

// NormalizePhoneNumberResponse represents the response from normalizing a phone number
type NormalizePhoneNumberResponse struct {
	SuccessfullyParsed         bool    `json:"successfully_parsed"`
	IsValid                    bool    `json:"is_valid"`
	IsPossible                 bool    `json:"is_possible"`
	RegionCode                 *string `json:"region_code"`
	CountryCode                *int    `json:"country_code"`
	CanBeInternationallyDialed bool    `json:"can_be_internationally_dialed"`
	E164Format                 *string `json:"e164_format"`
	InternationalFormat        *string `json:"international_format"`
	NationalFormat             *string `json:"national_format"`
	RFC3966Format              *string `json:"rfc3966_format"`
	NumberType                 *string `json:"number_type"` // FIXED_LINE, MOBILE, FIXED_LINE_OR_MOBILE, TOLL_FREE, PREMIUM_RATE, SHARED_COST, VOIP, PERSONAL_NUMBER, PAGER, UAN, VOICEMAIL, UNKNOWN
}

// NormalizeCompanyNameResponse represents the response from normalizing a company name
type NormalizeCompanyNameResponse struct {
	OriginalName    string   `json:"original_name"`
	NormalizedName  string   `json:"normalized_name"`
	RemovedSuffixes []string `json:"removed_suffixes"`
	CaseNormalized  bool     `json:"case_normalized"`
	ChangesApplied  bool     `json:"changes_applied"`
}

// RemoveExtraWhitespaceResponse represents the response from removing extra whitespace
type RemoveExtraWhitespaceResponse struct {
	OriginalText      string `json:"original_text"`
	NormalizedText    string `json:"normalized_text"`
	OriginalLength    int    `json:"original_length"`
	NormalizedLength  int    `json:"normalized_length"`
	CharactersRemoved int    `json:"characters_removed"`
	ChangesApplied    bool   `json:"changes_applied"`
}

// FormatDateTimeResponse represents the response from formatting a date/time value
type FormatDateTimeResponse struct {
	// Text outputs
	FormattedDate              string  `json:"formatted_date"`
	LocalizedShortDate         *string `json:"localized_short_date"`
	LocalizedDateWithMonthName *string `json:"localized_date_with_month_name"`
	LocalizedDateWithWeekday   *string `json:"localized_date_with_weekday"`
	FullDateTime               string  `json:"full_date_time"`
	LocalizedTime              *string `json:"localized_time"`
	LocalizedDateTime          *string `json:"localized_date_time"`
	MonthName                  string  `json:"month_name"`
	Time                       string  `json:"time"`

	// Numeric outputs
	Year          int   `json:"year"`
	ShortYear     int   `json:"short_year"`
	Day           int   `json:"day"`
	MonthNumber   int   `json:"month_number"`
	UnixTimestamp int64 `json:"unix_timestamp"`

	// Metadata
	OriginalInput      string  `json:"original_input"`
	ParsedSuccessfully bool    `json:"parsed_successfully"`
	AppliedTimezone    *string `json:"applied_timezone"`
	AppliedLocale      *string `json:"applied_locale"`
}

// FindRedirectPageResponse represents the response from finding the final redirect destination
type FindRedirectPageResponse struct {
	OriginalLink         string   `json:"original_link"`
	RedirectLink         string   `json:"redirect_link"`
	RedirectChain        []string `json:"redirect_chain"`
	RedirectCount        int      `json:"redirect_count"`
	FinalStatusCode      int      `json:"final_status_code"`
	IsRedirected         bool     `json:"is_redirected"`
	ResolvedSuccessfully bool     `json:"resolved_successfully"`
}

// DistributeLeadsRoundRobinResponse represents the response from round-robin distribution
type DistributeLeadsRoundRobinResponse struct {
	AssignedLabel    string `json:"assigned_label"`    // The label assigned (name, if provided)
	AssignedValue    string `json:"assigned_value"`    // The value assigned (ID, email, etc.)
	AssignmentIndex  int    `json:"assignment_index"`  // Index of assignment in the list (0-based)
	NextIndex        int    `json:"next_index"`        // Next index for subsequent rotation
	TotalAssignments int    `json:"total_assignments"` // Total number of possible assignments
}
