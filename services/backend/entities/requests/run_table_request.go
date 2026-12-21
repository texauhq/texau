package requests

import "slices"

// JobTargetType represents the type of target for a job execution
type JobTargetType string

const (
	JobTargetTypeCell   JobTargetType = "cell"
	JobTargetTypeRow    JobTargetType = "row"
	JobTargetTypeColumn JobTargetType = "column"
	JobTargetTypeTable  JobTargetType = "table"
)

// RunTableRequest represents the request to run a table execution
type RunTableRequest struct {
	OrganizationID string        `json:"organizationId" binding:"required,uuid"`
	TargetType     JobTargetType `json:"targetType" binding:"required,oneof=cell row column table"`
	RowIDs         []string      `json:"rowIds,omitempty"`
	ColumnIDs      []string      `json:"columnIds,omitempty"`
	RowLimit       *int          `json:"rowLimit,omitempty" binding:"omitempty,min=1"`
	StartingRow    *int          `json:"startingRow,omitempty" binding:"omitempty,min=1"`
	JobType        string        `json:"jobType" binding:"required"`
	Priority       *int          `json:"priority,omitempty" binding:"omitempty,min=1,max=10"`
	// ScheduledJobID is set by the scheduler worker only; it is never read from a request body
	// (the completion consumer loads that schedule by id with no workspace check).
	ScheduledJobID *string `json:"-"`
	// AgentRestricted and AgentApprovedColumnIDs are set by RunTable for a run a personal
	// access token causes: the columns the token column policy approved, which the payload
	// carries so the workflow service runs no other column. Never read from a request body.
	AgentRestricted        bool     `json:"-"`
	AgentApprovedColumnIDs []string `json:"-"`
	// SkipColumnIDs is set by RunTable: columns the workflow service must leave out of this run.
	SkipColumnIDs []string `json:"-"`
	// AgentGrantID is the grant of the token that caused the run, for completion audit rows.
	AgentGrantID  string `json:"-"`
	DripAttempt   int    `json:"drip_attempt,omitempty"`
	RunDownstream bool   `json:"runDownstream,omitempty"`
	ForceRerun    bool   `json:"forceRerun,omitempty"`
	// RecomputeFormulas bypasses only the derived-column memo; manual edits are kept.
	RecomputeFormulas bool `json:"recomputeFormulas,omitempty"`
	PartialRun        bool `json:"partialRun,omitempty"`
	// OnlyEmpty runs only cells that have no value yet.
	OnlyEmpty bool `json:"onlyEmpty,omitempty"`
	// StatusIn re-runs only cells in these statuses. Only "failed" is supported.
	StatusIn []string `json:"statusIn,omitempty" binding:"omitempty,dive,oneof=failed"`
	// Selection resolves the row list for a row, column, or table run. It replaces rowIds.
	Selection *RowSelection `json:"selection,omitempty"`
	// IsWebhookTrigger marks runs initiated by an incoming webhook event so they route to priority dispatch.
	IsWebhookTrigger bool `json:"-"`
	// IdempotencyKey is read from the Idempotency-Key HTTP header to deduplicate concurrent or retried runs.
	IdempotencyKey string `json:"-"`
	// SkipInFlightCells is set for runs a user starts over HTTP: cells that are already queued
	// or processing are left out, so a double click or a second tab does not run and charge
	// them twice. Auto-trigger, webhook, drip and scheduled runs leave it unset: they are not
	// user repeats, and dropping one would leave a cell with a result for old input.
	SkipInFlightCells bool `json:"-"`
}

// HasCellFilter reports whether the run is limited to cells by value or status.
func (r *RunTableRequest) HasCellFilter() bool {
	return r.OnlyEmpty || r.FailedOnly()
}

// FailedOnly reports whether the run re-runs failed cells.
func (r *RunTableRequest) FailedOnly() bool {
	return slices.Contains(r.StatusIn, "failed")
}

// RunEstimateRequest is the body of POST /tables/:tableId/run-estimate.
// It takes the run fields that pick rows; targetType defaults the way the app's run does:
// "column" for one column, else "table".
type RunEstimateRequest struct {
	TargetType    JobTargetType `json:"targetType,omitempty" binding:"omitempty,oneof=cell row column table"`
	RowIDs        []string      `json:"rowIds,omitempty"`
	ColumnIDs     []string      `json:"columnIds,omitempty"`
	RowLimit      *int          `json:"rowLimit,omitempty" binding:"omitempty,min=1"`
	StartingRow   *int          `json:"startingRow,omitempty" binding:"omitempty,min=1"`
	RunDownstream bool          `json:"runDownstream,omitempty"`
	OnlyEmpty     bool          `json:"onlyEmpty,omitempty"`
	StatusIn      []string      `json:"statusIn,omitempty" binding:"omitempty,dive,oneof=failed"`
	Selection     *RowSelection `json:"selection,omitempty"`
}

// RunRequest returns the run request this estimate stands for.
func (r *RunEstimateRequest) RunRequest() *RunTableRequest {
	targetType := r.TargetType
	if targetType == "" {
		targetType = JobTargetTypeTable
		if len(r.ColumnIDs) == 1 {
			targetType = JobTargetTypeColumn
		}
	}
	return &RunTableRequest{
		TargetType:    targetType,
		RowIDs:        r.RowIDs,
		ColumnIDs:     r.ColumnIDs,
		RowLimit:      r.RowLimit,
		StartingRow:   r.StartingRow,
		RunDownstream: r.RunDownstream,
		OnlyEmpty:     r.OnlyEmpty,
		StatusIn:      r.StatusIn,
		Selection:     r.Selection,
	}
}
