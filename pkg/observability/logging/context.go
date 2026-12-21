package logging

import "context"

// ContextKey type for context keys
type ContextKey string

// Common context keys for logging
const (
	KeyUserID         ContextKey = "user_id"
	KeyRequestID      ContextKey = "request_id"
	KeyCorrelationID  ContextKey = "correlation_id"
	KeyOrganizationID ContextKey = "organization_id"
	KeyWorkspaceID    ContextKey = "workspace_id"
	KeyWorkflowID     ContextKey = "workflow_id"
	KeyExecutionID    ContextKey = "execution_id"
	KeyTraceID        ContextKey = "trace_id"
)

// WithValue adds a value to context only if it's non-empty
func WithValue(ctx context.Context, key ContextKey, value string) context.Context {
	if value != "" {
		return context.WithValue(ctx, key, value)
	}
	return ctx
}

// GetValue gets a value from context, returns the value and whether it exists and is non-empty
func GetValue(ctx context.Context, key ContextKey) (string, bool) {
	if value := ctx.Value(key); value != nil {
		if str, ok := value.(string); ok && str != "" {
			return str, true
		}
	}
	return "", false
}

// WithRequest adds request tracking context
func WithRequest(ctx context.Context, requestID, correlationID string) context.Context {
	ctx = WithValue(ctx, KeyRequestID, requestID)
	ctx = WithValue(ctx, KeyCorrelationID, correlationID)
	return ctx
}

// WithUser adds user context
func WithUser(ctx context.Context, userID, organizationID string) context.Context {
	ctx = WithValue(ctx, KeyUserID, userID)
	ctx = WithValue(ctx, KeyOrganizationID, organizationID)
	return ctx
}

// WithWorkflow adds workflow context
func WithWorkflow(ctx context.Context, workflowID, executionID string) context.Context {
	ctx = WithValue(ctx, KeyWorkflowID, workflowID)
	ctx = WithValue(ctx, KeyExecutionID, executionID)
	return ctx
}

// WithTrace adds trace ID to context
func WithTrace(ctx context.Context, traceID string) context.Context {
	return WithValue(ctx, KeyTraceID, traceID)
}
