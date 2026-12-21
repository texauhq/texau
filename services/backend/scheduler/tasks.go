package scheduler

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"reflect"
	"strings"

	"github.com/hibiken/asynq"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Task type constants
const (
	TypeScheduledJobRun   = "scheduled_job:run"
	TypeProviderUsageSync = "provider_usage:sync"
	TypeInviteReminder    = "invite:reminder"
	// TypeUpdateCheck asks the GitHub Releases API which versions exist (self-host only, daily)
	TypeUpdateCheck = "system:update_check"
	// TypePruneCellHistory deletes cell history older than CELL_HISTORY_RETENTION_DAYS (daily)
	TypePruneCellHistory = "history:prune_cells"
	// TypeCRMSyncPoll runs all active HubSpot sync configs (every 15 minutes)
	TypeCRMSyncPoll = "crm_sync:poll"
	// TypePruneRawLogs prunes expired CellData raw payloads and WebhookEvent rows (daily)
	TypePruneRawLogs = "storage:prune_raw_logs"
	// TypeMeterWorkspaceBytes caches approximate workspace DB storage bytes in Redis (hourly)
	TypeMeterWorkspaceBytes = "storage:meter_workspace_bytes"
	// TypeWorkflowDripResume resumes a rate-limited row/column execution without blocking worker goroutines.
	TypeWorkflowDripResume = "workflow:drip_resume"
)

// InviteReminderPayload contains data needed to send an invite reminder email
type InviteReminderPayload struct {
	InviteID    string `json:"inviteId"`
	WorkspaceID string `json:"workspaceId"`
	IsFinal     bool   `json:"isFinal"` // true = 5-day final reminder; false = 48h reminder
}

// NewInviteReminderTask creates a new Asynq task for an invite reminder email
func NewInviteReminderTask(payload *InviteReminderPayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal invite reminder payload: %w", err)
	}

	return asynq.NewTask(
		TypeInviteReminder,
		data,
		asynq.MaxRetry(2),
		asynq.Queue("default"),
	), nil
}

// ParseInviteReminderPayload extracts the payload from an Asynq invite reminder task
func ParseInviteReminderPayload(task *asynq.Task) (*InviteReminderPayload, error) {
	var payload InviteReminderPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal invite reminder payload: %w", err)
	}
	return &payload, nil
}

// ScheduledJobPayload identifies a scheduled job registration. Every backend replica
// registers every schedule, so the payload must be identical across replicas for
// asynq.Unique to dedupe a tick: settings that can change without a re-register
// (filter, priority) are read from the database when the task runs.
type ScheduledJobPayload struct {
	ScheduledJobID  string `json:"scheduledJobId"`
	TableInstanceID string `json:"tableInstanceId"`
	WorkspaceID     string `json:"workspaceId"`
	OrganizationID  string `json:"organizationId"`
	UserID          string `json:"userId"`
	// CronExpression is the cron this registration fires on; the worker skips ticks
	// whose cron no longer matches the schedule (a stale registration on another replica).
	CronExpression string `json:"cronExpression,omitempty"`
}

func newScheduledJobPayload(job *models.ScheduledJob, organizationID string) *ScheduledJobPayload {
	p := &ScheduledJobPayload{
		ScheduledJobID:  job.ID,
		TableInstanceID: job.TableInstanceID,
		WorkspaceID:     job.WorkspaceID,
		OrganizationID:  organizationID,
	}
	if job.CreatedByUserID != nil {
		p.UserID = *job.CreatedByUserID
	}
	if job.Mode == models.ScheduledJobModeInterval && job.CronExpression != nil {
		p.CronExpression = *job.CronExpression
	}
	return p
}

// ScheduledJobFilter defines the structure for the Filter JSON field
// Maps to RunTableRequest parameters
type ScheduledJobFilter struct {
	TargetType  string   `json:"targetType"`            // "table" | "column" | "row" | "cell"
	RowIDs      []string `json:"rowIds,omitempty"`      // specific rows to process
	ColumnIDs   []string `json:"columnIds,omitempty"`   // specific columns to process
	RowLimit    *int     `json:"rowLimit,omitempty"`    // limit number of rows
	StartingRow *int     `json:"startingRow,omitempty"` // offset
	JobType     string   `json:"jobType"`               // job type identifier

	// Advanced filter with AND/OR conditions for row filtering
	// When set, rows are filtered first based on these conditions
	AdvancedFilter *AdvancedFilter `json:"advancedFilter,omitempty"`
}

// NewScheduledJobTask creates a new Asynq task for scheduled job execution
func NewScheduledJobTask(payload *ScheduledJobPayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal scheduled job payload: %w", err)
	}

	return asynq.NewTask(
		TypeScheduledJobRun,
		data,
		asynq.MaxRetry(3),
		asynq.Queue("scheduled"),
	), nil
}

// ParseScheduledJobPayload extracts the payload from an Asynq task
func ParseScheduledJobPayload(task *asynq.Task) (*ScheduledJobPayload, error) {
	var payload ScheduledJobPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal scheduled job payload: %w", err)
	}
	return &payload, nil
}

// ParseFilter extracts ScheduledJobFilter from the raw filter interface
func ParseFilter(filterData interface{}) (*ScheduledJobFilter, error) {
	if filterData == nil {
		// Default filter: run entire table
		return &ScheduledJobFilter{
			TargetType: "table",
			JobType:    "scheduled",
		}, nil
	}

	// Dereference pointer if needed
	val := reflect.ValueOf(filterData)
	for val.Kind() == reflect.Ptr && !val.IsNil() {
		val = val.Elem()
		filterData = val.Interface()
	}

	// Handle different types of filter data
	var filterBytes []byte
	switch v := filterData.(type) {
	case []byte:
		filterBytes = v
	case string:
		// Direct string - use as JSON bytes
		filterBytes = []byte(v)
	case map[string]interface{}:
		var err error
		filterBytes, err = json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal filter: %w", err)
		}
	default:
		// For unknown types, get string representation using fmt.Sprintf
		str := fmt.Sprintf("%v", v)
		str = strings.TrimSpace(str)
		// Check if it looks like JSON (starts with { or [)
		if strings.HasPrefix(str, "{") || strings.HasPrefix(str, "[") {
			filterBytes = []byte(str)
		} else {
			// Try json.Marshal as last resort
			var err error
			filterBytes, err = json.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("unsupported filter type %T: %w", filterData, err)
			}
		}
	}

	// Try to unmarshal into ScheduledJobFilter
	var filter ScheduledJobFilter
	if err := json.Unmarshal(filterBytes, &filter); err != nil {
		// Check if it's a base64-encoded string
		var str string
		if json.Unmarshal(filterBytes, &str) == nil && str != "" {
			// Try to decode as base64
			decoded, decodeErr := base64.StdEncoding.DecodeString(str)
			if decodeErr == nil {
				if err2 := json.Unmarshal(decoded, &filter); err2 == nil {
					goto success
				}
			}
			// Not base64, try as regular JSON string
			if err2 := json.Unmarshal([]byte(str), &filter); err2 == nil {
				goto success
			}
		}
		return nil, fmt.Errorf("failed to parse filter (type=%T): %w", filterData, err)
	}

success:
	if err := utils.ValidateAdvancedFilter(filter.AdvancedFilter); err != nil {
		return nil, err
	}
	// Set defaults
	if filter.TargetType == "" {
		filter.TargetType = "table"
	}
	if filter.JobType == "" {
		filter.JobType = "scheduled"
	}

	return &filter, nil
}

// NewProviderUsageSyncTask creates a new Asynq task for provider usage sync
func NewProviderUsageSyncTask() (*asynq.Task, error) {
	return asynq.NewTask(
		TypeProviderUsageSync,
		nil,
		asynq.MaxRetry(2),
		asynq.Queue("default"),
	), nil
}

// NewUpdateCheckTask creates a payload-less Asynq task for the daily update check.
// It is not retried: a failed check is simply repeated at the next daily run.
func NewUpdateCheckTask() *asynq.Task {
	return asynq.NewTask(
		TypeUpdateCheck,
		nil,
		asynq.MaxRetry(0),
		asynq.Queue("default"),
	)
}

// NewCRMSyncPollTask creates a payload-less Asynq task for the 15-minute HubSpot sync poll.
// It is not retried: the next 15-minute run picks up where the cursor left off.
func NewCRMSyncPollTask() *asynq.Task {
	return asynq.NewTask(
		TypeCRMSyncPoll,
		nil,
		asynq.MaxRetry(0),
		asynq.Queue("default"),
	)
}

// NewPruneCellHistoryTask creates a payload-less Asynq task for the daily cell history prune.
// It is not retried: the next daily run deletes whatever this one left.
func NewPruneCellHistoryTask() *asynq.Task {
	return asynq.NewTask(
		TypePruneCellHistory,
		nil,
		asynq.MaxRetry(0),
		asynq.Queue("default"),
	)
}

// WorkflowDripResumePayload identifies a single row/column deferred by the non-blocking rate limiter.
type WorkflowDripResumePayload struct {
	JobID                  string   `json:"jobId"`
	TableInstanceID        string   `json:"tableInstanceId"`
	WorkspaceID            string   `json:"workspaceId"`
	OrganizationID         string   `json:"organizationId,omitempty"`
	UserID                 string   `json:"userId,omitempty"`
	RowID                  string   `json:"rowId"`
	ColumnID               string   `json:"columnId"`
	ActionID               string   `json:"actionId,omitempty"`
	Provider               string   `json:"provider,omitempty"`
	Attempt                int      `json:"attempt"`
	ScheduledAt            int64    `json:"scheduledAt"`
	ResumeAt               int64    `json:"resumeAt"`
	AgentRestricted        bool     `json:"agentRestricted,omitempty"`
	AgentApprovedColumnIDs []string `json:"agentApprovedColumnIds,omitempty"`
	AgentGrantID           string   `json:"agentGrantId,omitempty"`
	// DownstreamColumnIDs are later columns of the parked job that read ColumnID; the resume runs them too.
	DownstreamColumnIDs []string `json:"downstreamColumnIds,omitempty"`
}

// NewWorkflowDripResumeTask creates an Asynq task for resuming a rate-limited workflow cell.
func NewWorkflowDripResumeTask(payload *WorkflowDripResumePayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal workflow drip resume payload: %w", err)
	}
	return asynq.NewTask(
		TypeWorkflowDripResume,
		data,
		asynq.MaxRetry(3),
		asynq.Queue("scheduled"),
	), nil
}

// ParseWorkflowDripResumePayload extracts WorkflowDripResumePayload from an Asynq task.
func ParseWorkflowDripResumePayload(task *asynq.Task) (*WorkflowDripResumePayload, error) {
	var payload WorkflowDripResumePayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal workflow drip resume payload: %w", err)
	}
	return &payload, nil
}
