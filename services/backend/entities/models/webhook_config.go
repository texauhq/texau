package models

import (
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Base64JSONB is a custom type for PostgreSQL JSONB columns that may contain base64 encoded JSON strings.
// It automatically decodes base64 strings when scanning from the database.
type Base64JSONB map[string]interface{}

// Value implements the driver.Valuer interface for Base64JSONB
func (j Base64JSONB) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

// Scan implements the sql.Scanner interface for Base64JSONB
// It handles both regular JSON objects and base64-encoded JSON strings
func (j *Base64JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}

	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}

	// First, try to unmarshal as a regular JSON object
	var result map[string]interface{}
	if err := json.Unmarshal(bytes, &result); err == nil {
		*j = result
		return nil
	}

	// If that fails, try to unmarshal as a string (which might be base64 encoded)
	var str string
	if err := json.Unmarshal(bytes, &str); err == nil {
		// Try to decode from base64
		decoded, err := base64.StdEncoding.DecodeString(str)
		if err == nil {
			// Try to parse the decoded bytes as JSON
			if err := json.Unmarshal(decoded, &result); err == nil {
				*j = result
				return nil
			}
		}
	}

	// If all else fails, return an error
	return errors.New("failed to scan Base64JSONB: value is neither a JSON object nor a base64 encoded JSON string")
}

// MarshalJSON implements json.Marshaler
func (j Base64JSONB) MarshalJSON() ([]byte, error) {
	if j == nil {
		return []byte("null"), nil
	}
	return json.Marshal(map[string]interface{}(j))
}

// ToBase64JSONB converts an interface{} to Base64JSONB
// Returns nil if the input is nil or not a map[string]interface{}
func ToBase64JSONB(v interface{}) Base64JSONB {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]interface{}); ok {
		return Base64JSONB(m)
	}
	return nil
}

// WebhookDirection represents the direction/type of webhook
type WebhookDirection string

const (
	WebhookDirectionIncoming WebhookDirection = "INCOMING"
	WebhookDirectionOutgoing WebhookDirection = "OUTGOING"
)

// HTTPMethod represents the HTTP method for outgoing webhooks
type HTTPMethod string

const (
	HTTPMethodGet    HTTPMethod = "GET"
	HTTPMethodPost   HTTPMethod = "POST"
	HTTPMethodPut    HTTPMethod = "PUT"
	HTTPMethodPatch  HTTPMethod = "PATCH"
	HTTPMethodDelete HTTPMethod = "DELETE"
)

// WebhookEventStatus represents the status of a webhook event
type WebhookEventStatus string

const (
	WebhookEventStatusPending    WebhookEventStatus = "PENDING"
	WebhookEventStatusProcessing WebhookEventStatus = "PROCESSING"
	WebhookEventStatusSuccess    WebhookEventStatus = "SUCCESS"
	WebhookEventStatusFailed     WebhookEventStatus = "FAILED"
	WebhookEventStatusRetrying   WebhookEventStatus = "RETRYING"
)

// WebhookConfig represents a webhook configuration in the system
type WebhookConfig struct {
	ID              string           `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TableInstanceID string           `gorm:"column:tableInstanceId;type:uuid;not null" json:"tableInstanceId"`
	ColumnID        string           `gorm:"column:columnId;type:uuid;not null;uniqueIndex" json:"columnId"`
	WorkspaceID     string           `gorm:"column:workspaceId;type:uuid;not null" json:"workspaceId"`
	Type            WebhookDirection `gorm:"column:type;not null" json:"type"`
	URL             string           `gorm:"column:url;type:varchar(2048)" json:"url,omitempty"`
	Method          HTTPMethod       `gorm:"column:method" json:"method,omitempty"`
	Auth            Base64JSONB      `gorm:"column:auth;type:jsonb" json:"auth,omitempty"`
	// Auth Structure:
	// {
	//   "type": "hmac" | "api_key",
	//   "api_key_name": "X-API-KEY", // for api_key
	//   "hmac_key_name": "X-Signature", // for hmac
	//   "ssm_path": "/path/to/secret", // for both
	// }
	ValidationSchema Base64JSONB `gorm:"column:validationSchema;type:jsonb" json:"validationSchema,omitempty"`
	// Validation Schema Structure:
	// {
	//   "type": "object",
	//   "properties": {
	//     "email": { "type": "string" },
	//     "firstName": { "type": "string" },
	//     "lastName": { "type": "string" }
	//   },
	//   "required": ["email", "firstName", "lastName"]
	// }
	Event Base64JSONB `gorm:"column:event;type:jsonb" json:"event,omitempty"`
	// Event Structure:
	// {
	//   "event_type": "insert_row" | "update_row",
	//   "upsert_key": ["email"] // for upsert events
	// }
	BodyMapping Base64JSONB `gorm:"column:bodyMapping;type:jsonb" json:"bodyMapping,omitempty"`
	// Body Mapping Structure:
	// {
	//   "email": "{{019aa605-07f2-7dc1-8f74-3b428009ed4b}}",
	//   "first_name": "{{019aa605-07f2-7dc1-8f74-3b428009ed4b}}",
	//   "last_name": "{{019aa605-07f2-7dc1-8f74-3b428009ed4b}}"
	// }
	ExamplePayload Base64JSONB `gorm:"column:examplePayload;type:jsonb" json:"examplePayload,omitempty"`
	// Example Payload Structure:
	// {
	//   "email": "jane@example.com",
	//   "first_name": "Jane",
	//   "last_name": "Doe"
	// }
	RunConditions Base64JSONB `gorm:"column:runConditions;type:jsonb" json:"runConditions,omitempty"`
	// Run Conditions Structure:
	// {
	//   "type": "and",
	//   "conditions": [
	//     { "columnId": "xxx", "operator": "equals", "value": "test" }
	//   ]
	// }
	OrganizationID  string    `gorm:"column:organizationId;type:uuid;not null" json:"organizationId"`
	CreatedByUserID string    `gorm:"column:createdByUserId;type:uuid;not null" json:"createdByUserId"`
	IsActive        bool      `gorm:"column:isActive;default:true" json:"isActive"`
	CreatedAt       time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`

	// Relations (for preloading)
	TableInstance *TableInstance `gorm:"foreignKey:TableInstanceID" json:"tableInstance,omitempty"`
	Column        *TableColumn   `gorm:"foreignKey:ColumnID" json:"column,omitempty"`
}

// TableName specifies the table name for WebhookConfig model
func (WebhookConfig) TableName() string {
	return "WebhookConfig"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WebhookConfig) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// WebhookEvent represents a webhook event/request in the system
type WebhookEvent struct {
	ID              string             `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WebhookConfigID string             `gorm:"column:webhookConfigId;type:uuid;not null;index" json:"webhookConfigId"`
	Payload         interface{}        `gorm:"column:payload;type:jsonb" json:"payload"`
	Status          WebhookEventStatus `gorm:"column:status;not null" json:"status"`
	ErrorMessage    *string            `gorm:"column:errorMessage" json:"errorMessage,omitempty"`
	CreatedAt       time.Time          `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time          `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	TTL             *time.Time         `gorm:"column:ttl;type:timestamptz" json:"ttl,omitempty"`

	// Relations (for preloading)
	Config *WebhookConfig `gorm:"foreignKey:WebhookConfigID" json:"config,omitempty"`
}

// TableName specifies the table name for WebhookEvent model
func (WebhookEvent) TableName() string {
	return "WebhookEvent"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WebhookEvent) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
