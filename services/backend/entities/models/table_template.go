package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// JSONMap is a custom type for handling PostgreSQL JSONB fields
type JSONMap map[string]interface{}

// Scan implements the sql.Scanner interface for JSONMap
func (j *JSONMap) Scan(value interface{}) error {
	if value == nil {
		*j = make(map[string]interface{})
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("failed to scan JSONMap: unexpected type %T", value)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(bytes, &result); err != nil {
		return fmt.Errorf("failed to unmarshal JSONMap: %w", err)
	}

	*j = result
	return nil
}

// Value implements the driver.Valuer interface for JSONMap
func (j JSONMap) Value() (driver.Value, error) {
	if j == nil {
		return "{}", nil
	}
	return json.Marshal(j)
}

// StringArray is a custom type for handling PostgreSQL text arrays
type StringArray []string

// Scan implements the sql.Scanner interface
func (s *StringArray) Scan(value interface{}) error {
	if value == nil {
		*s = []string{}
		return nil
	}

	str, ok := value.(string)
	if !ok {
		bytes, ok := value.([]byte)
		if !ok {
			return fmt.Errorf("failed to scan StringArray: unexpected type %T", value)
		}
		str = string(bytes)
	}

	// Handle empty array
	if str == "{}" || str == "" {
		*s = []string{}
		return nil
	}

	// Remove curly braces and split by comma
	str = strings.Trim(str, "{}")
	if str == "" {
		*s = []string{}
		return nil
	}

	// Split and clean up each element
	elements := strings.Split(str, ",")
	result := make([]string, 0, len(elements))
	for _, elem := range elements {
		// Remove quotes if present
		elem = strings.Trim(elem, "\"")
		elem = strings.TrimSpace(elem)
		if elem != "" {
			result = append(result, elem)
		}
	}

	*s = result
	return nil
}

// Value implements the driver.Valuer interface
func (s StringArray) Value() (driver.Value, error) {
	if len(s) == 0 {
		return "{}", nil
	}

	// Quote each element and join with commas
	quoted := make([]string, len(s))
	for i, elem := range s {
		// Escape quotes in the element
		escaped := strings.ReplaceAll(elem, "\"", "\\\"")
		quoted[i] = fmt.Sprintf("\"%s\"", escaped)
	}

	return fmt.Sprintf("{%s}", strings.Join(quoted, ",")), nil
}

// TableTemplate represents a workflow template entity
type TableTemplate struct {
	ID                 string      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TemplateKey        string      `gorm:"column:templateKey;type:varchar(100);uniqueIndex;not null" json:"templateKey"`
	TemplateName       string      `gorm:"column:templateName;type:varchar(255);not null" json:"templateName"`
	Description        *string     `gorm:"column:description;type:text" json:"description,omitempty"`
	TargetPersona      JSONMap     `gorm:"column:targetPersona;type:jsonb;not null" json:"targetPersona"`
	IsSystemTemplate   bool        `gorm:"column:isSystemTemplate;default:false" json:"isSystemTemplate"`
	IsPublic           bool        `gorm:"column:isPublic;default:false" json:"isPublic"`
	OrganizationID     *string     `gorm:"column:organizationId;type:uuid" json:"organizationId,omitempty"`
	WorkspaceID        *string     `gorm:"column:workspaceId;type:uuid" json:"workspaceId,omitempty"`
	Category           *string     `gorm:"column:category;type:varchar(100)" json:"category,omitempty"`
	Tags               StringArray `gorm:"column:tags;type:text[];default:'{}'" json:"tags"`
	UseCase            *string     `gorm:"column:useCase;type:text" json:"useCase,omitempty"`
	Nodes              string      `gorm:"column:nodes;type:jsonb;not null" json:"nodes"`
	Metadata           string      `gorm:"column:metadata;type:jsonb;not null" json:"metadata"`
	GraphStructure     string      `gorm:"column:graphStructure;type:jsonb;default:'{}'" json:"graphStructure"`
	SampleRows         string      `gorm:"column:sampleRows;type:jsonb;default:'[]'" json:"sampleRows,omitempty"`
	Version            int         `gorm:"column:version;default:1" json:"version"`
	UsageCount         int         `gorm:"column:usageCount;default:0" json:"usageCount"`
	LastUsedAt         *time.Time  `gorm:"column:lastUsedAt;type:timestamptz" json:"lastUsedAt,omitempty"`
	PreviewImageURL    *string     `gorm:"column:previewImageUrl;type:varchar(500)" json:"previewImageUrl,omitempty"`
	VideoDemoURL       *string     `gorm:"column:videoDemoUrl;type:varchar(500)" json:"videoDemoUrl,omitempty"`
	IsPremium          bool        `gorm:"column:isPremium;default:false" json:"isPremium"`
	CreditCostEstimate *int        `gorm:"column:creditCostEstimate" json:"creditCostEstimate,omitempty"`
	IsActive           bool        `gorm:"column:isActive;default:true" json:"isActive"`
	IsFeatured         bool        `gorm:"column:isFeatured;default:false" json:"isFeatured"`
	IsDeleted          bool        `gorm:"column:isDeleted;default:false" json:"isDeleted"`
	CreatedAt          time.Time   `gorm:"column:createdAt;type:timestamptz;default:now()" json:"createdAt"`
	UpdatedAt          time.Time   `gorm:"column:updatedAt;type:timestamptz;default:now()" json:"updatedAt"`
	DeletedAt          *time.Time  `gorm:"column:deletedAt;type:timestamptz" json:"deletedAt,omitempty"`
	CreatedByUserID    *string     `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
}

// TableName specifies the table name for the TableTemplate model
func (TableTemplate) TableName() string {
	return "TableTemplate"
}
