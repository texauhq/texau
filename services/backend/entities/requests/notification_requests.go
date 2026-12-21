package requests

// ListNotificationsRequest defines query parameters for the notification feed.
type ListNotificationsRequest struct {
	PaginationQuery
}

// MarkReadRequest lists specific audit-log-backed notification IDs to mark read.
type MarkReadRequest struct {
	AuditLogIDs []string `json:"auditLogIds" binding:"required,min=1"`
}
