package events

// TableExecutionPayload represents the payload for table execution events
type TableExecutionPayload struct {
	EventType         string   `json:"event_type"`
	TableInstanceID   string   `json:"table_instance_id"`
	JobID             string   `json:"job_id"`
	OrganizationID    string   `json:"organization_id"`
	UserID            string   `json:"user_id"`
	WorkspaceID       string   `json:"workspace_id"`
	PlanTier          string   `json:"plan_tier"`
	ColumnID          *string  `json:"column_id"`
	RowIDs            []string `json:"row_ids"`
	SchedulerID       *string  `json:"scheduler_id,omitempty"`
	RunDownstream     bool     `json:"run_downstream,omitempty"`
	AutoTriggerOnly   bool     `json:"auto_trigger_only,omitempty"`
	ForceRerun        bool     `json:"force_rerun,omitempty"`
	RecomputeFormulas bool     `json:"recompute_formulas,omitempty"`
	// ColumnIDs is set on a run of several columns: the workflow runs them in table order in each row.
	ColumnIDs []string `json:"column_ids,omitempty"`
	// OnlyEmpty and FailedOnly tell a multi-column run which cells to compute.
	OnlyEmpty            bool   `json:"only_empty,omitempty"`
	FailedOnly           bool   `json:"failed_only,omitempty"`
	MaxConcurrentJobs    int    `json:"max_concurrent_jobs,omitempty"`
	MonthlyCellRunsLimit int    `json:"monthly_cell_runs_limit,omitempty"`
	MaxCellPayloadBytes  int    `json:"max_cell_payload_bytes,omitempty"`
	PriorityQueue        bool   `json:"priority_queue,omitempty"`
	HopDepth             int    `json:"hop_depth,omitempty"`
	Timestamp            string `json:"timestamp"`
	// AgentRestricted marks a run a personal access token caused; the workflow service then
	// executes only the columns in AgentApprovedColumnIDs (services/workflow/entities/event.go
	// ColumnApproved). Absent on every other run, which is not restricted.
	AgentRestricted        bool     `json:"agent_restricted,omitempty"`
	AgentApprovedColumnIDs []string `json:"agent_approved_column_ids,omitempty"`
	// SkipColumnIDs are columns the workflow service must not execute in this run. The run is not
	// charged for them.
	SkipColumnIDs []string `json:"skip_column_ids,omitempty"`
	// AgentGrantID is the grant of the token that caused the run. The workflow service echoes
	// it in the completion event so completion audit rows carry it.
	AgentGrantID       string `json:"agent_grant_id,omitempty"`
	DripAttempt        int    `json:"drip_attempt,omitempty"`
	WorkspaceAIContext string `json:"workspace_ai_context,omitempty"`
}

// RabbitMQ Exchange and Queue constants
const (
	ExchangeTexauEvents = "texau.events"
	ExchangeDLX         = "dlx"

	// Routing keys
	RoutingTableExecution         = "table.run"          // To workflow service (standard)
	RoutingTableExecutionPriority = "table.run.priority" // To workflow service (Enterprise / priority)
	RoutingUserSignup             = "user.signup"
	RoutingSendEmail              = "send.email"
	RoutingNotification           = "notifications"
	RoutingTableCompletion        = "table.completion" // workflow service → backend after job ends

	// Queues
	QueueUserSignup      = "user.signup.queue"
	QueueSendEmail       = "send.email.queue"
	QueueNotification    = "notifications"
	QueueTableCompletion = "texau.backend.table.completion"
)

// TableRunCompletionPayload is published by the workflow service to the
// "texau.events" exchange with routing key "table.completion" once a job
// finishes (success, failure, or cancellation). The backend consumes it to
// create the audit-log row that drives in-app notifications. This decouples
// notification creation from the queue path so we know the actual outcome
// before deciding whether to notify.
type TableRunCompletionPayload struct {
	JobID           string  `json:"job_id"`
	TableInstanceID string  `json:"table_instance_id"`
	TableName       string  `json:"table_name"`
	OrganizationID  string  `json:"organization_id"`
	WorkspaceID     string  `json:"workspace_id"`
	UserID          string  `json:"user_id"`
	ScheduledJobID  *string `json:"scheduled_job_id,omitempty"`

	// Status: one of "completed", "failed", "cancelled". A "completed" run
	// can still have a non-zero failed_rows count (partial failure).
	Status        string `json:"status"`
	TotalRows     int    `json:"total_rows"`
	CompletedRows int    `json:"completed_rows"`
	FailedRows    int    `json:"failed_rows"`
	ErrorMessage  string `json:"error_message,omitempty"`
	Timestamp     string `json:"timestamp"`
	// AgentGrantID is set when a personal access token caused the run.
	AgentGrantID       string `json:"agent_grant_id,omitempty"`
	DripAttempt        int    `json:"drip_attempt,omitempty"`
	WorkspaceAIContext string `json:"workspace_ai_context,omitempty"`
}
