package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WaterfallTemplate represents a reusable waterfall configuration template
type WaterfallTemplate struct {
	ID           string  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TemplateKey  string  `gorm:"column:templateKey;type:varchar(100);uniqueIndex;not null" json:"templateKey"`
	TemplateName string  `gorm:"column:templateName;type:varchar(255);not null" json:"templateName"`
	Description  *string `gorm:"column:description;type:text" json:"description,omitempty"`

	// Template ownership
	IsSystemTemplate bool    `gorm:"column:isSystemTemplate;default:false;index:idx_waterfall_templates_system" json:"isSystemTemplate"`
	IsPublic         bool    `gorm:"column:isPublic;default:false;index:idx_waterfall_templates_public" json:"isPublic"`
	OrganizationID   *string `gorm:"column:organizationId;type:uuid;index:idx_waterfall_templates_org" json:"organizationId,omitempty"`
	WorkspaceID      *string `gorm:"column:workspaceId;type:uuid" json:"workspaceId,omitempty"`
	ParentID         *string `gorm:"column:parentId;type:uuid;index:idx_waterfall_templates_parent" json:"parentId,omitempty"`

	// Template metadata
	Category *string     `gorm:"column:category;type:varchar(100)" json:"category,omitempty"`
	Tags     StringArray `gorm:"column:tags;type:text[];index:idx_waterfall_templates_tags,type:gin" json:"tags"`
	UseCase  *string     `gorm:"column:useCase;type:text" json:"useCase,omitempty"`

	// Version control
	Version int `gorm:"column:version;default:1" json:"version"`

	// Waterfall configuration
	StopOnFirstSuccess      bool            `gorm:"column:stopOnFirstSuccess;default:true" json:"stopOnFirstSuccess"`
	MaxProvidersToTry       *int            `gorm:"column:maxProvidersToTry" json:"maxProvidersToTry,omitempty"`
	AggregatedInputMapping  json.RawMessage `gorm:"column:aggregatedInputMapping;type:jsonb" json:"aggregatedInputMapping"`
	AggregatedOutputMapping json.RawMessage `gorm:"column:aggregatedOutputMapping;type:jsonb" json:"aggregatedOutputMapping"`
	ActionOutputFields      json.RawMessage `gorm:"column:actionOutputFields;type:jsonb" json:"actionOutputFields"`
	/*
	 * Action Output Fields:
	 * Maps action IDs to their output field keys for formula generation
	 * Example:
	 * {
	 *   "action_id_1": "email",
	 *   "action_id_2": "work_email"
	 * }
	 */

	ValidationConfig interface{} `gorm:"column:validationConfig;type:jsonb" json:"validationConfig,omitempty"`
	/*
	 * Validation Config:
	 * {
	 *   "enabled": true,
	 *   "provider_key": "zerobounce",
	 *   "only_validate_mobile": false,
	 *   "require_validation_success": false,
	 *   "account_selection": {
	 *     "use_texau_account": true,
	 *     "custom_api_key_id": null
	 *   }
	 * }
	 */
	ActionSequence     StringArray     `gorm:"column:actionSequence;type:text[]" json:"actionSequence"`
	AdditionalSettings json.RawMessage `gorm:"column:additionalSettings;type:jsonb" json:"additionalSettings"`
	/*
	 * Additional Settings:
	 * {
	 *   "output_successful_provider": true,
	 *   "hide_provider_columns": true,
	 *   "auto_shorten_large_outputs": true
	 * }
	 */
	RunSettings json.RawMessage `gorm:"column:runSettings;type:jsonb" json:"runSettings"`
	/*
	 * Run Settings:
	 * {
	 *   "auto_update": false,
	 *   "run_condition": "{{work_email}} IS NOT NULL"
	 * }
	 */
	ConditionConfig interface{} `gorm:"column:conditionConfig;type:jsonb" json:"conditionConfig,omitempty"`

	// Usage tracking
	UsageCount int        `gorm:"column:usageCount;default:0" json:"usageCount"`
	LastUsedAt *time.Time `gorm:"column:lastUsedAt;type:timestamptz" json:"lastUsedAt,omitempty"`

	// Pricing
	IsPremium          bool `gorm:"column:isPremium;default:false" json:"isPremium"`
	CreditCostEstimate *int `gorm:"column:creditCostEstimate" json:"creditCostEstimate,omitempty"`

	// Status
	IsActive   bool `gorm:"column:isActive;default:true;index:idx_waterfall_templates_active" json:"isActive"`
	IsFeatured bool `gorm:"column:isFeatured;default:false;index:idx_waterfall_templates_featured" json:"isFeatured"`

	CreatedAt       time.Time `gorm:"column:createdAt;type:timestamptz;default:now();autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time `gorm:"column:updatedAt;type:timestamptz;default:now();autoUpdateTime" json:"updatedAt"`
	CreatedByUserID *string   `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`

	// Relations
	Organization *Organization `gorm:"foreignKey:OrganizationID" json:"organization,omitempty"`
	Workspace    *Workspace    `gorm:"foreignKey:WorkspaceID" json:"workspace,omitempty"`
	CreatedBy    *User         `gorm:"foreignKey:CreatedByUserID;references:ID" json:"createdBy,omitempty"`
}

// TableName specifies the table name for WaterfallTemplate model
func (WaterfallTemplate) TableName() string {
	return "WaterfallTemplate"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WaterfallTemplate) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
