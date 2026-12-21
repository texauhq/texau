package utils

import (
	"context"
	"strings"
	"sync"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
)

// DataManagerInterface defines minimal interface for fetching cell data
// This avoids circular dependency with data package
type DataManagerInterface interface {
	GetCell(ctx context.Context, rowID string, columnID string) (*entities.CellData, error)
	// GetCellByTableAndColumn fetches a cell from a foreign table by column ID and row index (0-based).
	// Used for cross-table input_mapping resolution at execution time. sourceTableID is the table
	// being run: the foreign table must be in its workspace and the column must belong to the
	// foreign table, otherwise nothing is returned.
	GetCellByTableAndColumn(ctx context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error)
	// LookupCellByKey fetches the earliest (createdAt ASC) non-deleted cell matching searchValue
	// in matchColumnID of targetTableID, returning the cell for returnColumnID (or just RowID if
	// returnColumnID is empty). Scoped to the workspace of sourceTableID.
	LookupCellByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error)
	// LookupCountByKey counts non-deleted rows in targetTableID whose matchColumnID matches searchValue.
	// Scoped to the workspace of sourceTableID.
	LookupCountByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error)
}

// ExecutionRequest contains all data needed to execute a column for one row
type ExecutionRequest struct {
	UsesOwnRichAPIAccount  bool                             `json:"-"` // Set by the executing engine after binding the verified workspace key.
	Ctx                    context.Context                  // Request context for cancellation & tracing (nil-safe: falls back to context.Background)
	JobID                  string                           // Unique job execution ID
	RowId                  string                           // RowId being processed
	RowIndex               int                              // RowIndex being processed
	TotalRows              int                              // Total number of rows in this job
	OrganizationID         string                           // Organization ID for credit tracking
	WorkspaceID            string                           // Workspace ID for context
	UserID                 string                           // User who triggered the job
	TableID                string                           // Table instance ID
	ScheduledJobID         string                           // Scheduled job ID (empty if manual execution)
	Node                   *entities.Node                   // Column configuration from YAML
	InputData              map[string]any                   // Input for this row from event.Inputs
	CellData               map[string]*entities.CellData    // Dependencies data from cell_data table
	ColumnMapping          map[string]string                // Maps normalized column keys to UUIDs (e.g., "messy_url" -> "uuid")
	JobColumns             map[string]*entities.TableColumn // All table columns by ID (read-only); used to word errors with display names
	WorkflowCtx            *entities.WorkflowContext        // Workflow-level context (credits, logger, etc.)
	LRUCacheManager        lru.CacheManager                 // LRU cache manager for cross-row caching
	DataManager            DataManagerInterface             // Data manager for lazy-loading missing cell data
	IsColumnLevel          bool                             // True if this is a column-level execution (not row-level)
	CurrentCursor          string                           // Current cursor/offset for pagination
	PageSize               int                              // Number of items to fetch (limit)
	PaginationConfig       *entities.PaginationConfig       // Parsed pagination config from ActionRegistry (nil if none)
	DeferDatasourceOffset  bool                             // The column executor advances the cursor after committing page rows.
	DisableDripRetry       bool                             // A later page cannot be resumed as an independent cell.
	SkipCreditDeduction    bool                             // Defaults to false; when false, credits are deducted normally. Set to true for datasource pagination loops where credits are deducted once after the loop instead.
	CreditAccumulator      *int64                           // Pointer to atomic counter for accumulating credits consumed during a job. Nil-safe; engines increment via atomic.AddInt64 on successful credit events.
	CreditsPerAction       map[string]int64                 // Per-action credit map for usage-by-provider tracking (shared across goroutines)
	CreditsPerActionMu     *sync.Mutex                      // Mutex protecting CreditsPerAction
	HopDepth               int                              // Cross-table Write-to-Table hop depth (0 for initial run)
	PlanTier               string                           // Plan tier for quota/routing propagation
	MaxConcurrentJobs      int                              // Entitlement override for concurrent workspace jobs
	MonthlyCellRunsLimit   int                              // Entitlement cap on monthly cell executions
	MaxCellPayloadBytes    int                              // Entitlement cap on stored cell JSON bytes
	PriorityQueue          bool                             // Enterprise priority queue marker
	AgentRestricted        bool                             // Marks a run caused by a personal access token
	AgentApprovedColumnIDs []string                         // Approved column IDs for PAT runs
	AgentGrantID           string                           // Grant ID of the PAT that caused the run
	DripAttempt            int                              // Current drip_resume retry attempt (0 on initial run)
	WorkspaceAIContext     string                           // Workspace.settings.aiContext injected into AI system prompts
}

// ExecutionResult contains the output of column execution
type ExecutionResult struct {
	Value           any            // Computed value for this cell
	Status          string         // completed, failed, condition_not_met
	Error           error          // Error if failed
	Metadata        map[string]any // Provider used, credits consumed, confidence, etc.
	ConfidenceScore float64        // Data quality confidence score
	SkipReason      string         // Reason if skipped
}

// NewCompletedResult creates a successful ExecutionResult
func NewCompletedResult(value any, metadata map[string]any) *ExecutionResult {
	return &ExecutionResult{
		Value:           value,
		Status:          entities.CellStatusCompleted,
		Metadata:        metadata,
		ConfidenceScore: 1.0, // Default full confidence
	}
}

// NewFailedResult creates a failed ExecutionResult
func NewFailedResult(err error) *ExecutionResult {
	return &ExecutionResult{
		Status: entities.CellStatusFailed,
		Error:  err,
	}
}

// NewConditionNotMetResult creates a result for when trigger condition is not met
func NewConditionNotMetResult(condition string) *ExecutionResult {
	trimmedCondition := strings.TrimSpace(condition)
	skipReason := "Trigger condition not met."
	if trimmedCondition != "" {
		skipReason = "Trigger condition not met: " + trimmedCondition
	}

	return &ExecutionResult{
		Status:     entities.CellStatusConditionNotMet,
		SkipReason: skipReason,
	}
}

// NewConditionNotMetBecauseResult creates a result for non-trigger condition checks
func NewConditionNotMetBecauseResult(condition string) *ExecutionResult {
	trimmedCondition := strings.TrimSpace(condition)
	skipReason := "Condition not met."
	if trimmedCondition != "" {
		skipReason = "Condition not met because dependent input condition evaluated to false: " + trimmedCondition
	}

	return &ExecutionResult{
		Status:     entities.CellStatusConditionNotMet,
		SkipReason: skipReason,
	}
}

// NewSkippedResult creates a result for skipped execution
func NewSkippedResult(reason string) *ExecutionResult {
	return &ExecutionResult{
		Status:     entities.CellStatusSkipped,
		SkipReason: reason,
	}
}

// NewNotFoundResult creates a result for when data/value is not found
// Use cases:
// - API returned 404 Not Found
// - Extracted value is null/empty/invalid
// - Static column has no value in cell data
// The metadata should contain raw_response if available for debugging
func NewNotFoundResult(err error, metadata map[string]any) *ExecutionResult {
	return &ExecutionResult{
		Status:   entities.CellStatusNotFound,
		Error:    err,
		Metadata: metadata,
	}
}

// NewValidationFailedResult creates a result for when input parameter validation fails
// Use cases:
// - Input parameters don't match their defined patterns
// - Required parameters are missing or invalid
func NewValidationFailedResult(err error) *ExecutionResult {
	return &ExecutionResult{
		Status: entities.CellStatusValidationFailed,
		Error:  err,
	}
}

// CredentialAccountID returns the workspace-owned credential (OAuth/BYOK/Composio connection) the
// node is configured with, or "" when the call uses a shared platform key.
func (r *ExecutionRequest) CredentialAccountID() string {
	if r == nil || r.Node.ColumnConfig == nil {
		return ""
	}
	return r.Node.ColumnConfig.AccountID
}

// CrossTableTargetChecker checks that a cross-table output target is in scope: the target
// column belongs to the target table and the target table is in the workspace of the table
// being run. data.Manager implements it.
type CrossTableTargetChecker interface {
	CheckCrossTableTarget(ctx context.Context, sourceTableID, targetTableID, columnID string) error
}
