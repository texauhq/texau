package interfaces

import "context"

// QuotaEvent represents the type of quota tracking event
type QuotaEvent string

const (
	QuotaEventInitiate     QuotaEvent = "initiate"
	QuotaEventSuccess      QuotaEvent = "success"
	QuotaEventFail         QuotaEvent = "fail"
	QuotaEventJobCompleted QuotaEvent = "job_completed"
)

// QuotaType represents the enforcement type
type QuotaType string

const (
	QuotaTypeHard   QuotaType = "HARD"
	QuotaTypeSoft   QuotaType = "SOFT"
	QuotaTypePayg   QuotaType = "PAYG"
	QuotaTypeNotify QuotaType = "NOTIFY"
)

// ReserveStatus represents the status of a reservation attempt
type ReserveStatus string

const (
	ReserveStatusPending              ReserveStatus = "pending"
	ReserveStatusDenied               ReserveStatus = "denied"
	ReserveStatusDailyCeilingExceeded ReserveStatus = "daily_ceiling_exceeded"
	ReserveStatusConflict             ReserveStatus = "conflict"
	ReserveStatusDuplicate            ReserveStatus = "duplicate"
	ReserveStatusInvalidTotalCells    ReserveStatus = "invalid_total_cells"
)

// CommitStatus represents the status of a commit attempt
type CommitStatus string

const (
	CommitStatusCommitted          CommitStatus = "committed"
	CommitStatusAlreadyCommitted   CommitStatus = "already_committed"
	CommitStatusAlreadyCanceled    CommitStatus = "already_canceled"
	CommitStatusInvalidState       CommitStatus = "invalid_state"
	CommitStatusOverCommitRejected CommitStatus = "over_commit_rejected"
	CommitStatusDuplicateCell      CommitStatus = "duplicate_cell"
	// CommitStatusCommittedNoReservation: the reservation key was gone (expired), the cell was charged anyway.
	CommitStatusCommittedNoReservation CommitStatus = "committed_no_reservation"
)

// CancelStatus represents the status of a cancel attempt
type CancelStatus string

const (
	CancelStatusCanceled           CancelStatus = "canceled"
	CancelStatusAlreadyCanceled    CancelStatus = "already_canceled"
	CancelStatusAlreadyCommitted   CancelStatus = "already_committed"
	CancelStatusOverCancelRejected CancelStatus = "over_cancel_rejected"
	CancelStatusDuplicateCell      CancelStatus = "duplicate_cell"
)

// QuotaUsage represents current usage statistics
type QuotaUsage struct {
	Used        int `json:"used"`
	Reserved    int `json:"reserved"`
	UsedRec     int `json:"usedRec"`
	UsedAdd     int `json:"usedAdd"`
	ReservedRec int `json:"reservedRec"`
	ReservedAdd int `json:"reservedAdd"`
}

// QuotaCheckResult represents the result of a quota check
type QuotaCheckResult struct {
	Allowed   bool       `json:"allowed"`
	Billable  bool       `json:"billable"`
	QuotaUsed QuotaUsage `json:"quotaUsed"`
	ResetSec  int        `json:"resetSec"`
}

// ReserveDecision represents the result of a reserve operation
type ReserveDecision struct {
	Allowed   bool          `json:"allowed"`
	Remaining int           `json:"remaining"`
	ResetSec  int           `json:"resetSec"`
	Status    ReserveStatus `json:"status"`
	IsNew     bool          `json:"isNew"`
}

// CommitDecision represents the result of a commit operation
type CommitDecision struct {
	Billable  int          `json:"billable"`
	UsedAfter int          `json:"usedAfter"`
	Remaining int          `json:"remaining"`
	ResetSec  int          `json:"resetSec"`
	Status    CommitStatus `json:"status"`
	// Uncharged is the part of the cell cost a HARD quota could not charge (balance used up).
	Uncharged int `json:"uncharged,omitempty"`
}

// CancelDecision represents the result of a cancel operation
type CancelDecision struct {
	OK     int          `json:"ok"`
	Status CancelStatus `json:"status"`
}

// FinalizeStatus represents the status of a finalize (one-shot partial commit) operation
type FinalizeStatus string

const (
	FinalizeStatusCommitted        FinalizeStatus = "committed"
	FinalizeStatusAlreadyCommitted FinalizeStatus = "already_committed"
	FinalizeStatusAlreadyCanceled  FinalizeStatus = "already_canceled"
	FinalizeStatusNoReservation    FinalizeStatus = "no_reservation"
	FinalizeStatusInvalidState     FinalizeStatus = "invalid_state"
)

// FinalizeDecision represents the result of a one-shot partial commit.
// Committed = credits actually moved reserved → used.
// Released  = credits returned from reserved → available (reservation - actualUsed).
type FinalizeDecision struct {
	Committed int            `json:"committed"`
	Released  int            `json:"released"`
	UsedAfter int            `json:"usedAfter"`
	Remaining int            `json:"remaining"`
	ResetSec  int            `json:"resetSec"`
	Billable  int            `json:"billable"`
	Status    FinalizeStatus `json:"status"`
}

// QuotaContext represents the quota configuration for a workspace
type QuotaContext struct {
	OrgID          string    `json:"orgId"`       // Organization ID (parent)
	WorkspaceID    string    `json:"workspaceId"` // Workspace ID (where quota is enforced)
	MetricKey      string    `json:"metricKey"`
	Enforcement    QuotaType `json:"enforcement"`
	TTLSec         int       `json:"ttlSec"`
	Limit          int       `json:"limit"`
	LimitRecurring int       `json:"limitRecurring"`
	Anchor         int       `json:"anchor"`
}

// QuotaService defines the interface for quota management
type QuotaService interface {
	// GetUsage returns current usage snapshot for the provided key
	GetUsage(ctx context.Context, key string) (*QuotaUsage, error)

	// TrackQuotaInitiate reserves quota for a new operation
	TrackQuotaInitiate(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, delta int, fingerprint string, totalCells int) (*ReserveDecision, error)

	// TrackQuotaSuccess commits a reservation after successful operation
	TrackQuotaSuccess(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, delta int, cellID string) (*CommitDecision, error)

	// TrackQuotaFail cancels a reservation after failed operation
	TrackQuotaFail(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, delta int, cellID string) (*CancelDecision, error)

	// TrackQuotaJobFailed handles job failure
	TrackQuotaJobFailed(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string) (*CancelDecision, error)

	// TrackQuotaJobCompleted handles job completion
	TrackQuotaJobCompleted(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string) (*CommitDecision, error)

	// TrackQuotaJobCompletedForce handles job completion bypassing the cell-completion guard.
	// Used for stale stream messages (older than 5 minutes) to prevent credit reservations leaking.
	TrackQuotaJobCompletedForce(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string) (*CommitDecision, error)

	// TrackQuotaFinalize is a one-shot partial commit for synchronous callers (e.g. the
	// copilot agent) that know the total actual credits consumed at the end of a job.
	// Commits actualUsed and releases the unused portion of the reservation in a single
	// atomic Lua call, then publishes a credit.sync event to RabbitMQ for DB write-through.
	TrackQuotaFinalize(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, actualUsed int) (*FinalizeDecision, error)

	// CheckQuota checks if the given key is allowed to proceed under the configured limit
	CheckQuota(ctx context.Context, key string, limit, windowSec int, quotaType QuotaType) (*QuotaCheckResult, error)

	// GetRemainingCredits returns the number of credits currently available for a workspace.
	// It accounts for both committed usage and pending reservations.
	GetRemainingCredits(ctx context.Context, orgID, workspaceID, metricKey string) (int, error)
}

// RateLimitResult represents the result of a rate limit check
type RateLimitResult struct {
	Allowed   bool `json:"allowed"`
	Remaining int  `json:"remaining"`
	ResetSec  int  `json:"resetSec"`
}

// RateLimitService defines the interface for rate limiting
type RateLimitService interface {
	CheckLimit(ctx context.Context, key string, limit, windowSec int) (*RateLimitResult, error)
	TrackLimit(ctx context.Context, key string) error
}
