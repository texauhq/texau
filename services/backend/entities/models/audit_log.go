package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type AuditSource string

type AuditLog struct {
	ID                string       `json:"id" gorm:"column:id;primaryKey;type:uuid"`
	EventType         string       `json:"eventType" gorm:"column:eventType;not null"`
	AffectedUserID    *string      `json:"affectedUserId,omitempty" gorm:"column:affectedUserId;type:uuid"`
	AffectedUserEmail *string      `json:"affectedUserEmail,omitempty" gorm:"column:affectedUserEmail"`
	InitiatedByUserID *string      `json:"initiatedByUserId,omitempty" gorm:"column:initiatedByUserId;type:uuid"`
	OrganizationID    *string      `json:"organizationId,omitempty" gorm:"column:organizationId;type:uuid"`
	WorkspaceID       *string      `json:"workspaceId,omitempty" gorm:"column:workspaceId;type:uuid"`
	Message           *string      `json:"message,omitempty" gorm:"column:message"`
	Details           interface{}  `json:"details" gorm:"column:details;type:jsonb"`
	Status            string       `json:"status" gorm:"column:status;default:success"`
	ErrorMessage      *string      `json:"errorMessage,omitempty" gorm:"column:errorMessage"`
	Source            *AuditSource `json:"source,omitempty" gorm:"column:source"`
	ExternalReference *string      `json:"externalReference,omitempty" gorm:"column:externalReference"`
	SourceIP          *string      `json:"sourceIp,omitempty" gorm:"column:sourceIp"`
	Intent            *string      `json:"intent,omitempty" gorm:"column:intent"`
	CreatedAt         time.Time    `json:"createdAt" gorm:"column:createdAt;autoCreateTime"`
}

func (AuditLog) TableName() string {
	return "AuditLog"
}

// BeforeCreate generates UUIDv7 for the ID field and ensures empty strings are nil
func (a *AuditLog) BeforeCreate(tx *gorm.DB) error {
	// Generate ID if empty
	if a.ID == "" {
		a.ID = uuid.Must(uuid.NewV7()).String()
	}

	// Convert empty strings to nil for nullable UUID fields
	if a.AffectedUserID != nil && *a.AffectedUserID == "" {
		a.AffectedUserID = nil
	}
	if a.InitiatedByUserID != nil && *a.InitiatedByUserID == "" {
		a.InitiatedByUserID = nil
	}
	if a.OrganizationID != nil && *a.OrganizationID == "" {
		a.OrganizationID = nil
	}
	if a.WorkspaceID != nil && *a.WorkspaceID == "" {
		a.WorkspaceID = nil
	}
	if a.ExternalReference != nil && *a.ExternalReference == "" {
		a.ExternalReference = nil
	}

	return nil
}

// Event types as constants
const (
	EventTypeUserDeletion                   = "user_deletion"
	EventTypeOrgOwnershipTransfer           = "org_ownership_transfer"
	EventTypeWorkspaceOwnershipTransfer     = "workspace_ownership_transfer"
	EventTypeWorkspaceCreation              = "workspace_created"
	EventTypeWorkspaceDeletion              = "workspace_deletion"
	EventTypeWorkspaceMemberRoleChange      = "workspace_member_role_change"
	EventTypeWorkspaceMemberInvited         = "workspace_member_invited"
	EventTypeWorkspaceMemberRemoved         = "workspace_member_removed"
	EventTypeWorkspaceMemberJoined          = "workspace_member_joined"
	EventTypeWorkspaceInviteLinkRegenerated = "workspace_invite_link_regenerated"
	EventTypeWorkspaceUpdation              = "workspace_updated"
	EventTypeTableColumnCreated             = "table_column_created"
	EventTypeTableColumnUpdated             = "table_column_changed"
	EventTypeTableCreated                   = "table_created"
	EventTypeTableDeleted                   = "table_deleted"
	EventTypeTableUpdated                   = "table_updated"
	EventTypeTableRan                       = "table_ran"
	EventTypeTableExported                  = "table_exported"
	EventTypeScheduledJobFailed             = "scheduled_job_failed"
	EventTypeCreditsThreshold               = "credits_threshold"
	EventTypeUserSignup                     = "user_signup"
	EventTypeUserLogin                      = "user_login"
	EventTypeUserLoginFailed                = "user_login_failed"
	EventTypeUserLogout                     = "user_logout"
	EventTypePasswordResetRequested         = "password_reset_requested"
	EventTypePasswordResetCompleted         = "password_reset_completed"
	EventTypeEmailVerified                  = "email_verified"
	EventTypePasswordChanged                = "password_changed"
	EventTypeAdminPasswordReset             = "admin_password_reset"
	EventTypeAdminEmailChanged              = "admin_email_changed"
	EventTypeIntegrationConnected           = "integration_connected"
	EventTypeIntegrationUpdated             = "integration_updated"
	EventTypeIntegrationDeleted             = "integration_deleted"
	EventTypeAgentGrantCreated              = "agent_grant.created"
	EventTypeAgentGrantRevoked              = "agent_grant.revoked"
	EventTypeAgentGrantFirstUsed            = "agent_grant.first_used"
)

// Status types
const (
	AuditStatusSuccess        = "success"
	AuditStatusPartialSuccess = "partial_success"
	AuditStatusFailed         = "failed"
)

// Source types
const (
	AuditSourceClerkWebhook AuditSource = "clerk_webhook"
	AuditSourceAdminAction  AuditSource = "admin_action"
	AuditSourceScheduledJob AuditSource = "scheduled_job"
	AuditSourceSystem       AuditSource = "system"
	AuditSourceUser         AuditSource = "user"
	AuditSourceAgent        AuditSource = "agent"
)
