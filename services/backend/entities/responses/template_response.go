package responses

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// TemplateResponse represents a single template in the response
type TemplateResponse struct {
	ID                 string         `json:"id"`
	TemplateKey        string         `json:"templateKey"`
	TemplateName       string         `json:"templateName"`
	Description        *string        `json:"description,omitempty"`
	TargetPersona      models.JSONMap `json:"targetPersona"`
	IsSystemTemplate   bool           `json:"isSystemTemplate"`
	IsPublic           bool           `json:"isPublic"`
	OrganizationID     *string        `json:"organizationId,omitempty"`
	Category           *string        `json:"category,omitempty"`
	Tags               []string       `json:"tags"`
	UseCase            *string        `json:"useCase,omitempty"`
	Nodes              interface{}    `json:"nodes"`
	Metadata           interface{}    `json:"metadata"`
	GraphStructure     interface{}    `json:"graphStructure"`
	Version            int            `json:"version"`
	UsageCount         int            `json:"usageCount"`
	LastUsedAt         *time.Time     `json:"lastUsedAt,omitempty"`
	PreviewImageURL    *string        `json:"previewImageUrl,omitempty"`
	VideoDemoURL       *string        `json:"videoDemoUrl,omitempty"`
	IsPremium          bool           `json:"isPremium"`
	CreditCostEstimate *float64       `json:"creditCostEstimate,omitempty"`
	IsActive           bool           `json:"isActive"`
	IsFeatured         bool           `json:"isFeatured"`
	IsFavorite         bool           `json:"isFavorite"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
	CreatedByUserID    *string        `json:"createdByUserId,omitempty"`
}

// GetTemplatesResponse represents the response for getting templates
type GetTemplatesResponse struct {
	Data       []TemplateResponse `json:"data"`
	Pagination PaginationMeta     `json:"pagination"`
}

// CloneTemplateResponse represents the response for clone template API
// WorkbookIDCamel, Columns and SampleRows are the fields the new frontend reads; the
// snake_case fields stay for existing clients.
type CloneTemplateResponse struct {
	TableInstanceID string   `json:"table_instance_id"`
	WorkbookID      string   `json:"workbook_id"`
	WorkbookIDCamel string   `json:"workbookId"`
	Columns         []string `json:"columns"`
	SampleRows      int      `json:"sampleRows"`
}

// TemplatePreviewResponse represents the response for template preview API
// Returns graphStructure as JSON, columns array, and tableData in the same format as GetTableData endpoint
type TemplatePreviewResponse struct {
	GraphStructure interface{}            `json:"graphStructure"`
	Columns        []ColumnResponse       `json:"columns"`   // Array of column definitions from the template
	TableData      map[string]interface{} `json:"tableData"` // Contains "data" and "pagination" keys, same as GetTableData response
}

// CreateTemplateResponse represents the response for create template API
type CreateTemplateResponse struct {
	TemplateID             string `json:"templateId"`
	PreviewTableInstanceID string `json:"previewTableInstanceId"`
}

// RefreshTemplatePreviewResult represents a single preview refresh result
type RefreshTemplatePreviewResult struct {
	PreviewTableInstanceID string `json:"previewTableInstanceId"`
	Message                string `json:"message"`
	WasCreated             bool   `json:"wasCreated"` // true if preview table was created, false if refreshed
	Error                  string `json:"error,omitempty"`
}

type DeleteTemplateResponse struct {
	TemplateID string `json:"templateId"`
	Message    string `json:"message"`
}

// RefreshTemplatePreviewResponse represents the response for refresh template preview API
type RefreshTemplatePreviewResponse struct {
	Results      []RefreshTemplatePreviewResult `json:"results"`
	TotalCount   int                            `json:"totalCount"`
	SuccessCount int                            `json:"successCount"`
	FailureCount int                            `json:"failureCount"`
}

// SaveTableAsTemplateResponse represents the response for save table as template API
type SaveTableAsTemplateResponse struct {
	TemplateID string `json:"templateId"`
	Message    string `json:"message"`
}

// ToTemplateResponse converts a models.TableTemplate to TemplateResponse
func ToTemplateResponse(tmpl *models.TableTemplate) *TemplateResponse {
	if tmpl == nil {
		return nil
	}

	return &TemplateResponse{
		ID:                 tmpl.ID,
		TemplateKey:        tmpl.TemplateKey,
		TemplateName:       tmpl.TemplateName,
		Description:        tmpl.Description,
		TargetPersona:      tmpl.TargetPersona,
		IsSystemTemplate:   tmpl.IsSystemTemplate,
		IsPublic:           tmpl.IsPublic,
		OrganizationID:     tmpl.OrganizationID,
		Category:           tmpl.Category,
		Tags:               tmpl.Tags,
		UseCase:            tmpl.UseCase,
		Nodes:              redactTemplateNodes(tmpl.Nodes),
		Metadata:           tmpl.Metadata,
		GraphStructure:     tmpl.GraphStructure,
		Version:            tmpl.Version,
		UsageCount:         tmpl.UsageCount,
		LastUsedAt:         tmpl.LastUsedAt,
		PreviewImageURL:    tmpl.PreviewImageURL,
		VideoDemoURL:       tmpl.VideoDemoURL,
		IsPremium:          tmpl.IsPremium,
		CreditCostEstimate: milicreditsPtrToCredits(tmpl.CreditCostEstimate),
		IsActive:           tmpl.IsActive,
		IsFeatured:         tmpl.IsFeatured,
		IsFavorite:         false, // Will be set by caller
		CreatedAt:          tmpl.CreatedAt,
		UpdatedAt:          tmpl.UpdatedAt,
		CreatedByUserID:    tmpl.CreatedByUserID,
	}
}

func milicreditsPtrToCredits(value *int) *float64 {
	if value == nil {
		return nil
	}

	credits := float64(*value) / float64(milicreditsPerCredit)
	return &credits
}

const StoredConfigRedaction = "***REDACTED***"

var (
	pureHeaderPlaceholder = regexp.MustCompile(`^(?i:(?:(?:Bearer|Basic|Digest|Token|Api-?Key)[ \t]+)?)\{\{([^{}\r\n]+)\}\}$`)
	configKeySeparators   = strings.NewReplacer("_", "", "-", "")
)

// IsPureHeaderPlaceholder reports whether the header value carries only a single
// template reference (optionally preceded by a standard auth scheme keyword with
// no literal credential token).
func IsPureHeaderPlaceholder(value string) bool {
	matches := pureHeaderPlaceholder.FindStringSubmatch(strings.TrimSpace(value))
	return len(matches) == 2 && strings.TrimSpace(matches[1]) != ""
}

func redactTemplateNodes(nodes string) string {
	if !json.Valid([]byte(nodes)) {
		return "[]"
	}
	return string(RedactStoredConfig(json.RawMessage(nodes)))
}

// RedactStoredConfig copies JSON configuration for a read-only response,
// dropping command and credential fields and masking stored header values.
func RedactStoredConfig(config interface{}) json.RawMessage {
	if config == nil {
		return nil
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return nil
	}
	var value interface{}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil
	}
	result, err := json.Marshal(scrubStoredConfig(value, ""))
	if err != nil {
		return nil
	}
	return result
}

func scrubStoredConfig(value interface{}, scope string) interface{} {
	switch v := value.(type) {
	case map[string]interface{}:
		for key, entry := range v {
			name := strings.ToLower(configKeySeparators.Replace(columncfg.Fold(key)))
			if scope == "mapping" {
				v[key] = scrubStoredConfig(entry, scope)
				continue
			}
			if scope == "auth" && name != "type" && name != "hmackeyname" && name != "apikeyname" {
				delete(v, key)
				continue
			}
			switch name {
			case "inputmapping", "outputmapping":
				// Mapping keys name target fields and may match credential field names.
				v[key] = scrubStoredConfig(entry, "mapping")
			case "body", "bodyexample", "examplepayload", "validationschema":
				if text, ok := entry.(string); ok && json.Valid([]byte(text)) {
					var payload interface{}
					decoder := json.NewDecoder(strings.NewReader(text))
					decoder.UseNumber()
					if decoder.Decode(&payload) == nil {
						if sanitized, err := json.Marshal(scrubStoredConfig(payload, "")); err == nil {
							v[key] = string(sanitized)
							continue
						}
					}
				}
				v[key] = scrubStoredConfig(entry, "")
			case "curlcommand", "authconfig":
				delete(v, key)
			case "auth":
				if auth, ok := entry.(map[string]interface{}); ok {
					v[key] = scrubStoredConfig(auth, "auth")
				} else {
					delete(v, key)
				}
			case "secret", "webhooksecret", "ssmpath", "password", "authsecret",
				"token", "authtoken", "accesstoken", "refreshtoken", "bearertoken", "apikey", "clientsecret",
				"authorization", "signingsecret", "webhookurl":
				if text, ok := entry.(string); !ok || !IsPureHeaderPlaceholder(text) {
					delete(v, key)
				}
			case "url":
				if scope == "webhook" || (scope == "outconfig" && v["type"] == "OUTGOING") {
					if text, ok := entry.(string); !ok || !IsPureHeaderPlaceholder(text) {
						delete(v, key)
					}
				} else {
					v[key] = scrubStoredConfig(entry, "")
				}
			case "outconfig":
				v[key] = scrubStoredConfig(entry, "outconfig")
			case "webhook", "outconfigwebhook":
				v[key] = scrubStoredConfig(entry, "webhook")
			case "headers":
				if headers, ok := entry.(map[string]interface{}); ok {
					for headerName, raw := range headers {
						if text, ok := raw.(string); !ok || (text != "" && !IsPureHeaderPlaceholder(text)) {
							headers[headerName] = StoredConfigRedaction
						}
					}
				} else {
					v[key] = StoredConfigRedaction
				}
			default:
				v[key] = scrubStoredConfig(entry, "")
			}
		}
	case []interface{}:
		for i, entry := range v {
			v[i] = scrubStoredConfig(entry, scope)
		}
	case string:
		if strings.HasPrefix(strings.TrimSpace(v), "enc:") {
			return StoredConfigRedaction
		}
	}
	return value
}
