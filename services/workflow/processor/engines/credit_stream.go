package engines

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
)

// creditStreamEnabled gates Redis stream writes from SendCreditMessage.
// Default true so hosted behaviour is unchanged until main sets it from BillingEnabled.
var creditStreamEnabled atomic.Bool

func init() {
}

// SetCreditStreamEnabled turns Redis credit-stream writes on or off.
// Billing off skips the stream; in-process credit totals still update.
func SetCreditStreamEnabled(enabled bool) {
}

// CreditStreamEnabled reports whether SendCreditMessage writes to the Redis stream.
func CreditStreamEnabled() bool {
	return creditStreamEnabled.Load()
}

// CreditMessageParams holds all parameters needed to send a credit message
type CreditMessageParams struct {
	Action             string // "success" or "fail"
	Credits            int
	JobID              string
	RowID              string
	ColumnID           string
	ActionID           string
	OrganizationID     string
	CellID             string
	WorkspaceID        string
	UserID             string
	TableID            string
	ScheduledJobID     string
	CreditAccumulator  *int64           // Optional: atomically incremented on "success" to track total credits per job
	CreditsPerAction   map[string]int64 // Optional: per-action credit map (shared across goroutines)
	CreditsPerActionMu *sync.Mutex      // Mutex protecting CreditsPerAction
}

// SendCreditMessage records in-process credit totals and publishes them when billing is enabled.
func SendCreditMessage(ctx context.Context, redisClient clients.RedisClient, logger *clients.Logger, params CreditMessageParams) error {
	// Skip if no credits involved
	if params.Credits <= 0 {
		return nil
	}

	// Accumulate credits consumed for job-level usage tracking
	if params.Action == "success" && params.CreditAccumulator != nil {
		atomic.AddInt64(params.CreditAccumulator, int64(params.Credits))
	}

	// Track credits by action for usage reporting
	if params.Action == "success" && params.CreditsPerAction != nil && params.CreditsPerActionMu != nil && params.ActionID != "" {
		params.CreditsPerActionMu.Lock()
		params.CreditsPerAction[params.ActionID] += int64(params.Credits)
		params.CreditsPerActionMu.Unlock()
	}

	return nil
}
