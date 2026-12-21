package requests

type GetAuditLogsRequest struct {
	// Primary Identifiers
	ID        string `form:"id" binding:"omitempty,uuid"`
	EventType string `form:"eventType" binding:"omitempty"`

	// User Context
	AffectedUserID    string `form:"affectedUserId" binding:"omitempty,uuid"`
	AffectedUserEmail string `form:"affectedUserEmail" binding:"omitempty,email"`
	InitiatedByUserID string `form:"initiatedByUserId" binding:"omitempty,uuid"`

	// Organization Context
	OrganizationID string `form:"organizationId" binding:"omitempty,uuid"`
	WorkspaceID    string `form:"workspaceId" binding:"omitempty,uuid"`

	// Content & Metadata
	Message  string `form:"message" binding:"omitempty"`
	Status   string `form:"status" binding:"omitempty"`
	Source   string `form:"source" binding:"omitempty"`
	SourceIP string `form:"sourceIp" binding:"omitempty,ip"`

	// Pagination (Required for the handler to function)
	Page  int `form:"page" binding:"omitempty,min=1"`
	Limit int `form:"limit" binding:"omitempty,min=1,max=100"`
}

// AdminAuditLogsRequest is the query of GET /api/v1/admin/audit-logs. From and To are
// RFC 3339 timestamps; the handler parses them. Limit above the handler's cap is lowered to it.
type AdminAuditLogsRequest struct {
	Action      string `form:"action"`
	UserID      string `form:"userId" binding:"omitempty,uuid"`
	WorkspaceID string `form:"workspaceId" binding:"omitempty,uuid"`
	From        string `form:"from"`
	To          string `form:"to"`
	Page        int    `form:"page"`
	Limit       int    `form:"limit"`
}

// AuditLogURI is used for the GetByID endpoint
type AuditLogURI struct {
	AuditLogID string `uri:"auditLogId" binding:"required,uuid"`
}
