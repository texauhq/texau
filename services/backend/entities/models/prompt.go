package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PromptSource represents the source type of a prompt
type PromptSource string

const (
	PromptSourceUser   PromptSource = "user"
	PromptSourceSystem PromptSource = "system"
)

// Prompt represents a prompt configuration in the system
// Note: Uses StringArray type defined in table_template.go
type Prompt struct {
	ID                 string          `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name               string          `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Description        string          `gorm:"column:description;type:text;not null" json:"description"`
	Tags               StringArray     `gorm:"column:tags;type:text[];default:'{}'" json:"tags"`
	ModelID            string          `gorm:"column:modelId;type:uuid;not null;index" json:"modelId"`
	Source             PromptSource    `gorm:"column:source;type:varchar(50);not null;default:'user'" json:"source"`
	CreditCostEstimate int             `gorm:"column:creditCostEstimate;default:0" json:"creditCostEstimate"`
	UserPrompt         string          `gorm:"column:userPrompt;type:text;not null" json:"userPrompt"`
	SystemPrompt       string          `gorm:"column:systemPrompt;type:text;not null" json:"systemPrompt"`
	OutputType         string          `gorm:"column:outputType;type:varchar(100);not null" json:"outputType"`
	Temperature        string          `gorm:"column:temperature;type:varchar(20);not null" json:"temperature"`
	MaxTokens          *int            `gorm:"column:maxTokens" json:"maxTokens,omitempty"`
	MaxInputCharacter  int             `gorm:"column:maxInputCharacter;not null" json:"maxInputCharacter"`
	MaxOutputTokens    int             `gorm:"column:maxOutputTokens;not null" json:"maxOutputTokens"`
	UseWebSearch       bool            `gorm:"column:useWebSearch;default:false" json:"use_web_search"`
	UsageCount         int             `gorm:"column:usageCount;default:0" json:"usageCount"`
	IsPublic           bool            `gorm:"column:isPublic;default:true" json:"isPublic"`
	OutputColumnFormat json.RawMessage `gorm:"column:outPutColumnFormat;type:jsonb" json:"outputColumnFormat,omitempty"`
	WorkspaceID        *string         `gorm:"column:workspaceId;type:uuid;index" json:"workspaceId,omitempty"`
	CreatedByUserID    string          `gorm:"column:createdByUserId;type:uuid;not null" json:"createdByUserId"`
	UpdatedByUserID    *string         `gorm:"column:updatedByUserId;type:uuid" json:"updatedByUserId,omitempty"`
	CreatedAt          time.Time       `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt          time.Time       `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt          *time.Time      `gorm:"column:deletedAt;index" json:"deletedAt,omitempty"`

	// Relations (for preloading)
	Model     *AIModel `gorm:"foreignKey:ModelID" json:"model,omitempty"`
	CreatedBy *User    `gorm:"foreignKey:CreatedByUserID" json:"createdBy,omitempty"`
	UpdatedBy *User    `gorm:"foreignKey:UpdatedByUserID" json:"updatedBy,omitempty"`
}

// TableName specifies the table name for Prompt
func (Prompt) TableName() string {
	return "Prompt"
}

// BeforeCreate generates UUIDv7 for the ID field
func (p *Prompt) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.Must(uuid.NewV7()).String()
	}
	if p.Tags == nil {
		p.Tags = StringArray{}
	}
	return nil
}

// IsSystemPrompt returns true if this is a system-level prompt (no workspace)
func (p *Prompt) IsSystemPrompt() bool {
	return p.WorkspaceID == nil
}

// CanBeModifiedByWorkspace checks if the prompt can be modified by the given workspace
// System prompts (workspaceId = nil) cannot be modified by any workspace
func (p *Prompt) CanBeModifiedByWorkspace(workspaceID string) bool {
	if p.WorkspaceID == nil {
		return false
	}
	return *p.WorkspaceID == workspaceID
}
