package contextkeys

// ContextKey is a type for context keys to avoid collisions
type ContextKey string

const (
	// UserID is the context key for user ID
	UserID ContextKey = "user_id"
	// WorkspaceID is the context key for workspace ID
	WorkspaceID ContextKey = "workspace_id"
	// WorkspaceRole is the context key for the caller's validated workspace membership role
	WorkspaceRole ContextKey = "workspace_role"
	// WorkspaceEntitlement is the context key for the preloaded workspace entitlement
	WorkspaceEntitlement ContextKey = "workspace_entitlement"
	// ClientIP is the context key for the caller's client IP, recorded on audit rows
	ClientIP ContextKey = "client_ip"
)
