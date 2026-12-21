package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// VerificationStatus represents the status of API key verification
type VerificationStatus string

const (
	VerificationStatusVerified VerificationStatus = "verified"
	VerificationStatusExpired  VerificationStatus = "expired"
	VerificationStatusError    VerificationStatus = "error"
	VerificationStatusPending  VerificationStatus = "pending"
)

// WorkspaceApiKey represents a CRM or external service API key stored at workspace level
type WorkspaceApiKey struct {
	ID                      string             `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	OrganizationID          string             `gorm:"column:organizationId;type:uuid;not null;index" json:"organizationId"`
	PackageID               string             `gorm:"column:packageId;type:uuid;not null;index" json:"packageId"`
	WorkspaceID             *string            `gorm:"column:workspaceId;type:uuid;index" json:"workspaceId,omitempty"`
	KeyName                 string             `gorm:"column:keyName;type:varchar(255);not null" json:"keyName"`
	Description             *string            `gorm:"column:description;type:text" json:"description,omitempty"`
	AccountType             string             `gorm:"column:accountType;type:varchar(50);default:'custom'" json:"accountType"`
	ExternalSecretReference *string            `gorm:"column:externalSecretReference;type:varchar(500)" json:"externalSecretReference,omitempty"`
	AuthConfig              JSONB              `gorm:"column:authConfig;type:jsonb" json:"authConfig,omitempty"`
	IsActive                bool               `gorm:"column:isActive;default:true" json:"isActive"`
	LastVerifiedAt          *time.Time         `gorm:"column:lastVerifiedAt;type:timestamptz" json:"lastVerifiedAt,omitempty"`
	VerificationStatus      VerificationStatus `gorm:"column:verificationStatus;type:varchar(50);default:'pending'" json:"verificationStatus"`
	CreatedByUserId         *string            `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	CreatedAt               time.Time          `gorm:"column:createdAt;type:timestamptz;autoCreateTime" json:"createdAt"`
	UpdatedAt               time.Time          `gorm:"column:updatedAt;type:timestamptz;autoUpdateTime" json:"updatedAt"`

	// IsTexauProvider marks a key TexAu provides to hosted workspaces. Read only: it is set in
	// the database.
	IsTexauProvider bool `gorm:"->;column:isTexauProvider" json:"-"`

	// Relations
	Organization *Organization  `gorm:"foreignKey:OrganizationID;references:ID" json:"organization,omitempty"`
	Package      *ActionPackage `gorm:"foreignKey:PackageID;references:ID" json:"package,omitempty"`
	Workspace    *Workspace     `gorm:"foreignKey:WorkspaceID;references:ID" json:"workspace,omitempty"`
	CreatedBy    *User          `gorm:"foreignKey:CreatedByUserId;references:ID" json:"createdBy,omitempty"`
}

// TableName specifies the table name for the WorkspaceApiKey model
func (WorkspaceApiKey) TableName() string {
	// TODO: change table name to workspace_api_keys in future migrations
	return "OrganizationApiKey"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WorkspaceApiKey) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// AuthConfigData represents the auth configuration stored in authConfig JSONB field
type AuthConfigData struct {
	AuthType     string   `json:"auth_type"`               // "oauth2" or "api_key"
	AccountID    string   `json:"account_id,omitempty"`    // CRM account ID
	AccountName  string   `json:"account_name,omitempty"`  // CRM account name
	AccountEmail string   `json:"account_email,omitempty"` // CRM account email
	Scopes       []string `json:"scopes,omitempty"`        // OAuth scopes granted
	ExpiresAt    string   `json:"expires_at,omitempty"`    // Token expiration time
	IssuedAt     string   `json:"issued_at,omitempty"`     // Token issue time
}
