package entities

import (
	"fmt"
	"slices"
	"time"
)

// WorkflowMessage represents the main message structure
type WorkflowMessage struct {
	// Core event payload (from RabbitMQ body)
	EventPayload *EventPayload `json:"event_payload"`

	// Event metadata (from RabbitMQ headers/properties)
	EventConfig *EventConfig `json:"event_config,omitempty"`

	// Workflow configuration (enriched from database)
	WorkflowConfig *WorkflowConfig `json:"workflow_config,omitempty"`
}

// MaxCrossTableHopDepth caps cross-table Write-to-Table chains and cycles.
const MaxCrossTableHopDepth = 5

// EventPayload represents the core business data from RabbitMQ message body
type EventPayload struct {
	EventType       string  `json:"event_type,omitempty"`                  // "workflow" or "template" (defaults to "workflow")
	TableInstanceID string  `json:"table_instance_id" validate:"required"` // Maps to TemplateID
	JobId           string  `json:"job_id" validate:"required"`            // Maps to JobID
	UserID          string  `json:"user_id" validate:"required"`
	OrganizationID  string  `json:"organization_id"`
	WorkspaceID     string  `json:"workspace_id"`                // Workspace that owns this execution
	PlanTier        string  `json:"plan_tier"`                   // "solo_plan" | "starter_plan" | "teams_plan"
	ColumnID        *string `json:"column_id,omitempty"`         // Optional: for column-level execution
	SchedulerId     *string `json:"scheduler_id,omitempty"`      // Optional: for scheduled executions
	RunDownstream   bool    `json:"run_downstream,omitempty"`    // Optional: execute downstream columns from the requested column onwards
	AutoTriggerOnly bool    `json:"auto_trigger_only,omitempty"` // Optional: automatic cascade — only auto_trigger descendants or pure derived feeding them
	// RecomputeFormulas bypasses only the derived-column inputHash memo. Manual overrides are kept.
	RecomputeFormulas    bool      `json:"recompute_formulas,omitempty"`
	ForceRerun           bool      `json:"force_rerun,omitempty"`             // Optional: explicit forced re-run bypasses inputHash memoization and isManualOverride lock
	ColumnIDs            []string  `json:"column_ids,omitempty"`              // Optional: a run of several columns, executed in table order per row
	OnlyEmpty            bool      `json:"only_empty,omitempty"`              // Multi-column run: compute only cells without a value
	FailedOnly           bool      `json:"failed_only,omitempty"`             // Multi-column run: recompute failed cells
	MaxConcurrentJobs    int       `json:"max_concurrent_jobs,omitempty"`     // Entitlement override for concurrent workspace jobs
	MonthlyCellRunsLimit int       `json:"monthly_cell_runs_limit,omitempty"` // Entitlement cap on monthly cell executions
	MaxCellPayloadBytes  int       `json:"max_cell_payload_bytes,omitempty"`  // Entitlement cap on stored cell JSON bytes
	PriorityQueue        bool      `json:"priority_queue,omitempty"`          // Enterprise priority queue marker
	HopDepth             int       `json:"hop_depth,omitempty"`               // Cross-table Write-to-Table hop depth (0 for initial run)
	RowIDs               []string  `json:"row_ids" validate:"required"`       // Array of row UUIDs to process
	Timestamp            time.Time `json:"timestamp,omitempty"`
	// AgentRestricted marks a run a personal access token caused. The backend checked the
	// columns in AgentApprovedColumnIDs against its token column policy when it built the
	// payload; the executor runs no other column (see ColumnApproved). Absent on every other
	// run (sessions, schedules, webhooks), which are not restricted.
	AgentRestricted        bool     `json:"agent_restricted,omitempty"`
	AgentApprovedColumnIDs []string `json:"agent_approved_column_ids,omitempty"`
	// SkipColumnIDs are columns the backend left out of this run, such as a waterfall it cannot
	// charge for. They are never executed and their cells stay as they are.
	SkipColumnIDs []string `json:"skip_column_ids,omitempty"`
	// AgentGrantID is the grant of the token that caused the run; it is echoed in the
	// completion event so the backend's completion audit rows carry it.
	AgentGrantID       string `json:"agent_grant_id,omitempty"`
	DripAttempt        int    `json:"drip_attempt,omitempty"`
	WorkspaceAIContext string `json:"workspace_ai_context,omitempty"`
}

// ColumnApproved reports whether this run may execute the column: never one in SkipColumnIDs, and
// in a run with the agent restriction only a column the backend approved.
func (ep *EventPayload) ColumnApproved(columnID string) bool {
	if ep == nil {
		return true
	}
	if slices.Contains(ep.SkipColumnIDs, columnID) {
		return false
	}
	if !ep.AgentRestricted {
		return true
	}
	for _, id := range ep.AgentApprovedColumnIDs {
		if id == columnID {
			return true
		}
	}
	return false
}

// GetRowIDs returns the row IDs to process
func (ep *EventPayload) GetRowIDs() []string {
	return ep.RowIDs
}

// IsTemplateLevelExecution returns true if this is a template-level execution
func (ep *EventPayload) IsTemplateLevelExecution() bool {
	return ep.ColumnID == nil || *ep.ColumnID == ""
}

// IsColumnLevelExecution returns true if this is a column-level execution
func (ep *EventPayload) IsColumnLevelExecution() bool {
	return ep.ColumnID != nil && *ep.ColumnID != ""
}

// IsMultiColumnExecution returns true when the run names several columns.
func (ep *EventPayload) IsMultiColumnExecution() bool {
	return len(ep.ColumnIDs) > 1
}

// IsScheduledExecution returns true if this execution was triggered by a scheduled trigger
// Currently determined by empty row_ids (will be enhanced with explicit flag later)
func (ep *EventPayload) IsScheduledExecution() bool {
	// For now, we consider it scheduled if row_ids are empty
	return len(ep.RowIDs) == 0
}

// IsWorkflowEvent returns true if this is a workflow execution event
func (ep *EventPayload) IsWorkflowEvent() bool {
	return ep.EventType == "" || ep.EventType == "workflow"
}

// EventConfig represents message metadata and processing info
type EventConfig struct {
	// RabbitMQ metadata
	DeliveryTag   uint64 `json:"delivery_tag,omitempty"`
	Redelivered   bool   `json:"redelivered,omitempty"`
	CorrelationID string `json:"correlation_id,omitempty"`
	ExecutionType string `json:"execution_type"` // e.g., "row", "column", ""

	// Processing metadata
	ReceivedAt time.Time `json:"received_at,omitempty"`
}

// ValidationError represents validation errors
type ValidationError struct {
	Field   string      `json:"field"`
	Message string      `json:"message"`
	Value   interface{} `json:"value,omitempty"`
}

// ValidationResult contains validation results
type ValidationResult struct {
	IsValid bool              `json:"is_valid"`
	Errors  []ValidationError `json:"errors"`
}

// Validate validates the WorkflowMessage
func (wm *WorkflowMessage) Validate() ValidationResult {
	var errors []ValidationError

	// Validate EventPayload exists
	if wm.EventPayload == nil {
		errors = append(errors, ValidationError{
			Field:   "event_payload",
			Message: "event_payload is required and cannot be null",
			Value:   nil,
		})
		return ValidationResult{
			IsValid: false,
			Errors:  errors,
		}
	}

	// Workflow event validation
	if wm.EventPayload.TableInstanceID == "" {
		errors = append(errors, ValidationError{
			Field:   "event_payload.table_instance_id",
			Message: "table_instance_id is required and cannot be empty",
			Value:   wm.EventPayload.TableInstanceID,
		})
	}

	if wm.EventPayload.JobId == "" {
		errors = append(errors, ValidationError{
			Field:   "event_payload.execution_id",
			Message: "execution_id is required and cannot be empty",
			Value:   wm.EventPayload.JobId,
		})
	}

	if wm.EventPayload.UserID == "" {
		errors = append(errors, ValidationError{
			Field:   "event_payload.user_id",
			Message: "user_id is required and cannot be empty",
			Value:   wm.EventPayload.UserID,
		})
	}

	if wm.EventPayload.OrganizationID == "" {
		errors = append(errors, ValidationError{
			Field:   "event_payload.organization_id",
			Message: "organization_id is required and cannot be empty",
			Value:   wm.EventPayload.OrganizationID,
		})
	}

	// Validate RowIDs array
	// Note: For non-scheduled executions, row_ids is required
	if !wm.EventPayload.IsScheduledExecution() && len(wm.EventPayload.RowIDs) == 0 {
		errors = append(errors, ValidationError{
			Field:   "event_payload.row_ids",
			Message: "row_ids is required and cannot be empty for non-scheduled executions",
			Value:   wm.EventPayload.RowIDs,
		})
	}

	// Validate max 1000 rows
	if len(wm.EventPayload.RowIDs) > 1000 {
		errors = append(errors, ValidationError{
			Field:   "event_payload.row_ids",
			Message: "row_ids array cannot exceed 1000 rows",
			Value:   len(wm.EventPayload.RowIDs),
		})
	}

	return ValidationResult{
		IsValid: len(errors) == 0,
		Errors:  errors,
	}
}

// String returns a string representation of validation errors
func (vr ValidationResult) String() string {
	if vr.IsValid {
		return "validation passed"
	}

	result := "validation failed: "
	for i, err := range vr.Errors {
		if i > 0 {
			result += ", "
		}
		result += fmt.Sprintf("%s: %s", err.Field, err.Message)
	}
	return result
}

type NotificationPayload struct {
	Type           string   `json:"type"`
	NotificationID string   `json:"notification_id"`
	RecipientIDs   []string `json:"recipient_ids"`
	JobID          string   `json:"job_id"`
	Status         string   `json:"status"`
	Message        string   `json:"message"`
}
