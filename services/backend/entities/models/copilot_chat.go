package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CopilotChat represents a chat session in the system
type CopilotChat struct {
	ID             string     `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Title          string     `gorm:"column:title;not null" json:"title"`
	UserID         string     `gorm:"column:userId;not null;index" json:"userId"`
	WorkspaceID    string     `gorm:"column:workspaceId;not null;index" json:"workspaceId"`
	OrganizationID string     `gorm:"column:organizationId;not null;index" json:"organizationId"`
	CreatedAt      time.Time  `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt      time.Time  `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt      *time.Time `gorm:"column:deletedAt" json:"deletedAt,omitempty"`

	// Relations
	Messages []CopilotMessage `gorm:"foreignKey:ChatID" json:"messages,omitempty"`
}

// TableName specifies the table name for CopilotChat model
func (CopilotChat) TableName() string {
	return "CopilotChat"
}

// BeforeCreate generates UUIDv7 for the ID field
func (c *CopilotChat) BeforeCreate(tx *gorm.DB) error {
	if c.ID == "" {
		c.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}

// CopilotMessageRole represents the role of the message sender
type CopilotMessageRole string

const (
	CopilotMessageRoleUser CopilotMessageRole = "user"
	CopilotMessageRoleAI   CopilotMessageRole = "ai"
)

// CopilotMessageType represents the type of message
type CopilotMessageType string

const (
	CopilotMessageTypeText                  CopilotMessageType = "text"                    // Regular text message (default)
	CopilotMessageTypeQuestion              CopilotMessageType = "question"                // AI asking user a question with options
	CopilotMessageTypeAnswer                CopilotMessageType = "answer"                  // User's answer to a question
	CopilotMessageTypeNodeStructure         CopilotMessageType = "node_structure"          // Workflow node structure from AI
	CopilotMessageTypePreview               CopilotMessageType = "preview"                 // Workflow preview data from AI
	CopilotMessageTypeFinal                 CopilotMessageType = "final"                   // Final result with table_id/template_id
	CopilotMessageTypeValidationError       CopilotMessageType = "validation_error"        // Pipeline validation errors
	CopilotMessageTypePlanProposal          CopilotMessageType = "plan_proposal"           // AI-proposed plan awaiting user approval
	CopilotMessageTypeIncomingWebhookConfig CopilotMessageType = "incoming_webhook_config" // AI asking user to configure incoming webhook form
	CopilotMessageTypeOutgoingWebhookConfig CopilotMessageType = "outgoing_webhook_config" // AI asking user to configure outgoing webhook form
	CopilotMessageTypeFormResponse          CopilotMessageType = "form_response"           // User's structured form submission
	CopilotMessageTypeRecommendationSet     CopilotMessageType = "recommendation_set"      // Onboarding recommender output: {summary, cards[]}
	CopilotMessageTypeStateSnapshot         CopilotMessageType = "state_snapshot"          // Internal carrier row holding a resume snapshot; never surfaced to the chat UI
)

// CopilotMessage represents a message in a chat session
type CopilotMessage struct {
	ID            string             `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	ChatID        string             `gorm:"column:chatId;not null;index" json:"chatId"`
	Role          CopilotMessageRole `gorm:"column:role;type:varchar(10);not null" json:"role"`
	MessageType   CopilotMessageType `gorm:"column:messageType;type:varchar(20);not null;default:'text'" json:"message_type"`
	Content       string             `gorm:"column:content;type:text;not null" json:"content"`
	Metadata      string             `gorm:"column:metadata;type:text" json:"metadata,omitempty"`
	NodeName      string             `gorm:"column:nodeName;type:varchar(255)" json:"node_name,omitempty"`
	IsError       bool               `gorm:"column:isError;default:false" json:"is_error"`
	IsFinal       bool               `gorm:"column:isFinal;default:false" json:"is_final"`
	StateSnapshot *string            `gorm:"column:state_snapshot;type:text" json:"state_snapshot,omitempty"`
	CreatedAt     time.Time          `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	DeletedAt     *time.Time         `gorm:"column:deletedAt" json:"deletedAt,omitempty"`

	// Relations
	Chat *CopilotChat `gorm:"foreignKey:ChatID" json:"chat,omitempty"`
}

// TableName specifies the table name for CopilotMessage model
func (CopilotMessage) TableName() string {
	return "CopilotMessage"
}

// BeforeCreate generates UUIDv7 for the ID field
func (m *CopilotMessage) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
