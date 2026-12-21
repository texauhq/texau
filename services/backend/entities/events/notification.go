package events

// NotificationType constants
const (
	NotificationTypeInvite                = "invite"
	NotificationTypeInviteReminder        = "invite_reminder"
	NotificationTypeInviteFinal           = "invite_final"
	NotificationTypeScheduler             = "scheduler"
	NotificationTypeJob                   = "job"
	NotificationTypeAccessGranted         = "access_granted"
	NotificationTypeCreditsWarning        = "credits_warning"   // 80% threshold
	NotificationTypeCreditsLow            = "credits_low"       // 90% threshold
	NotificationTypeCreditsExhausted      = "credits_exhausted" // 100% threshold
	NotificationTypeTableLimitReached     = "table_limit_reached"
	NotificationTypeIntegrationDisconnect = "integration_disconnected"
	NotificationTypeIntegrationReminder   = "integration_disconnected_reminder"
	NotificationTypeOwnershipTransferred  = "ownership_transferred"
	NotificationTypeMemberJoined          = "member_joined" // someone joined through the company domain
)

// NotificationChannel represents the channel for sending notifications
type NotificationChannel string

const (
	NotificationChannelEmail NotificationChannel = "email"
	NotificationChannelSlack NotificationChannel = "slack"
	NotificationChannelTeams NotificationChannel = "teams"
	NotificationChannelAll   NotificationChannel = "all"
)

// NotificationPayload represents the notification data structure for RabbitMQ
type NotificationPayload struct {
	Type           string   `json:"type"`
	NotificationID string   `json:"notification_id"`
	RecipientIDs   []string `json:"recipient_ids"`          // Email addresses for recipients
	WorkspaceID    string   `json:"workspace_id,omitempty"` // Workspace ID for fetching org-specific configs
	OrganizationID string   `json:"organization_id,omitempty"`

	// Channel routing
	Channel NotificationChannel `json:"channel,omitempty"` // Preferred channel: email, slack, teams, or all

	JobID   string `json:"job_id,omitempty"`
	Status  string `json:"status,omitempty"`
	Message string `json:"message,omitempty"`

	// Invite specific fields
	WorkspaceName      string `json:"workspace_name,omitempty"`
	InviterName        string `json:"inviter_name,omitempty"`
	InviterEmail       string `json:"inviter_email,omitempty"`
	Role               string `json:"role,omitempty"`
	InviteID           string `json:"invite_id,omitempty"`
	AcceptanceToken    string `json:"acceptance_token,omitempty"`     // local email link only; never persisted
	RecipientFirstName string `json:"recipient_first_name,omitempty"` // First name of the recipient
	DaysUntilExpiry    int    `json:"days_until_expiry,omitempty"`    // Days until invite expires

	// Member joined fields
	MemberName string `json:"member_name,omitempty"` // Name of the new member, or their email address

	// Credits alert fields
	TotalCredits     int    `json:"total_credits,omitempty"`
	UsedCredits      int    `json:"used_credits,omitempty"`
	AvailableCredits int    `json:"available_credits,omitempty"`
	PeriodEndDate    string `json:"period_end_date,omitempty"` // Billing cycle end date

	// Table limit fields
	CurrentTableCount int    `json:"current_table_count,omitempty"`
	TableLimit        int    `json:"table_limit,omitempty"`
	PlanTitle         string `json:"plan_title,omitempty"`

	// Integration disconnected fields
	ProviderName   string   `json:"provider_name,omitempty"`
	AffectedTables []string `json:"affected_tables,omitempty"` // Names of affected tables/schedulers
	TotalAffected  int      `json:"total_affected,omitempty"`

	// Ownership transfer fields
	NewRole           string `json:"new_role,omitempty"`            // Role the user was promoted to
	PreviousOwnerName string `json:"previous_owner_name,omitempty"` // Name of deleted user
}
