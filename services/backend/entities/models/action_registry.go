package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JSONBRaw is a custom type for PostgreSQL JSONB columns that can hold any JSON value (array or object)
type JSONBRaw json.RawMessage

// Value implements the driver.Valuer interface for JSONBRaw
func (j JSONBRaw) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return []byte(j), nil
}

// Scan implements the sql.Scanner interface for JSONBRaw
func (j *JSONBRaw) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	*j = JSONBRaw(bytes)
	return nil
}

// MarshalJSON implements json.Marshaler
func (j JSONBRaw) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return []byte(j), nil
}

// UnmarshalJSON implements json.Unmarshaler
func (j *JSONBRaw) UnmarshalJSON(data []byte) error {
	if data == nil {
		*j = nil
		return nil
	}
	*j = JSONBRaw(data)
	return nil
}

// ActionRegistry represents an action in the actions registry
type ActionRegistry struct {
	ID                     string      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	ActionKey              string      `gorm:"column:actionKey;type:varchar(255);not null;uniqueIndex" json:"actionKey"`
	ActionName             string      `gorm:"column:actionName;type:varchar(255);not null" json:"actionName"`
	DisplayName            string      `gorm:"column:displayName;type:varchar(255);not null" json:"displayName"`
	Description            *string     `gorm:"column:description;type:text" json:"description,omitempty"`
	RagDescription         *string     `gorm:"column:ragDescription;type:text" json:"ragDescription,omitempty"`
	PackageID              *string     `gorm:"column:packageId;type:uuid;index" json:"packageId,omitempty"`
	Type                   *string     `gorm:"column:type;type:varchar(50)" json:"type,omitempty"`
	OrganizationID         *string     `gorm:"column:organizationId;type:uuid" json:"organizationId,omitempty"`
	Version                int         `gorm:"column:version;default:1" json:"version"`
	IconURL                *string     `gorm:"column:iconUrl;type:text" json:"iconUrl,omitempty"`
	DocumentationURL       *string     `gorm:"column:documentationUrl;type:text" json:"documentationUrl,omitempty"`
	Categories             StringArray `gorm:"column:categories;type:text[];default:'{}'" json:"categories"`
	DataSemanticType       StringArray `gorm:"column:dataSemanticType;type:text[];default:'{}'" json:"dataSemanticType"`
	InputParameterSchema   JSONBRaw    `gorm:"column:inputParameterSchema;type:jsonb" json:"inputParameterSchema,omitempty"`
	OutputParameterSchema  JSONBRaw    `gorm:"column:outputParameterSchema;type:jsonb" json:"outputParameterSchema,omitempty"`
	PricingConfig          JSONBRaw    `gorm:"column:pricingConfig;type:jsonb" json:"pricingConfig,omitempty"`
	ActionLabels           JSONBRaw    `gorm:"column:actionLabels;type:jsonb" json:"actionLabels,omitempty"`
	ActionConfig           JSONBRaw    `gorm:"column:actionConfig;type:jsonb" json:"actionConfig,omitempty"`
	OutputsMultipleResults bool        `gorm:"column:outputsMultipleResults;default:false" json:"outputsMultipleResults"`
	IsAsync                bool        `gorm:"column:isAsync;default:false" json:"isAsync"`
	PollingConfig          JSONBRaw    `gorm:"column:pollingConfig;type:jsonb" json:"pollingConfig,omitempty"`
	IsPublic               bool        `gorm:"column:isPublic;default:true" json:"isPublic"`
	IsActive               bool        `gorm:"column:isActive;default:true" json:"isActive"`
	MaxLatencyMs           int         `gorm:"column:maxLatencyMs;default:2000" json:"maxLatencyMs"`
	UsageCount             int         `gorm:"column:usageCount;default:0" json:"usageCount"`
	CreatedAt              time.Time   `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt              time.Time   `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`

	// Relations
	Package *ActionPackage `gorm:"foreignKey:PackageID;references:ID" json:"package,omitempty"`
}

// TableName specifies the table name for ActionRegistry model
func (ActionRegistry) TableName() string {
	return "ActionRegistry"
}

// InputTypeDirect is the InputParameterSchema "input_type" value declaring that a
// parameter is supplied as a literal rather than a column reference.
const InputTypeDirect = "direct"

// IsDirectValueInputParam reports whether an InputParameterSchema entry carries a literal
// value instead of a column reference. Direct fields are exempt from column existence,
// node reference and duplicate reference validation, and resolve as literals at execution.
// Params declaring input_type: "direct" qualify, as do select/dynamic_select params, which
// have always carried direct values.
func IsDirectValueInputParam(param map[string]interface{}) bool {
	if inputType, ok := param["input_type"].(string); ok && inputType == InputTypeDirect {
		return true
	}
	paramType, _ := param["type"].(string)
	return paramType == "select" || paramType == "multi_select" || paramType == "dynamic_select"
}

// DirectValueInputFields parses an InputParameterSchema and returns the names of the
// parameters that carry direct values. Handles both a plain JSON array and a
// double-encoded JSON string (common with JSONB storage).
func DirectValueInputFields(inputParamSchema string) map[string]bool {
	directFields := make(map[string]bool)
	if inputParamSchema == "" {
		return directFields
	}

	var inputParams []map[string]interface{}
	if err := json.Unmarshal([]byte(inputParamSchema), &inputParams); err != nil {
		// Fall back to a double-encoded JSON string.
		var schemaString string
		if err := json.Unmarshal([]byte(inputParamSchema), &schemaString); err != nil {
			return directFields
		}
		if err := json.Unmarshal([]byte(schemaString), &inputParams); err != nil {
			return directFields
		}
	}

	for _, param := range inputParams {
		paramName, _ := param["name"].(string)
		if paramName == "" {
			continue
		}
		if IsDirectValueInputParam(param) {
			directFields[paramName] = true
		}
	}

	return directFields
}

// BeforeCreate generates UUIDv7 for the ID field
func (a *ActionRegistry) BeforeCreate(tx *gorm.DB) error {
	if a.ID == "" {
		a.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
