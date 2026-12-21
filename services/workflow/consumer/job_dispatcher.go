package consumer

import (
	"container/heap"
	"context"
	"sync"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// defaultPlanPriority maps plan tier keys to a scheduling weight.
// Higher weight = lower scheduling score = picked sooner.
var defaultPlanPriority = map[string]int{
	"enterprise_plan": 8, // Private Enterprise — highest priority
	"cloud_plan":      4, // Cloud — priority tier
	"self_host_plan":  4, // Self-hosted — unlimited
	"platform_plan":   2, // Platform — standard tier
	"trial_plan":      1, // Trial — lowest priority
	"teams_plan":      2, // Legacy paid
	"starter_plan":    2, // Legacy paid lite
	"solo_plan":       2, // Legacy solo
	"ltd":             2, // Legacy LTD
}

const (
	// smallJobThreshold: jobs with ≤ this many rows get a +2 bonus to plan score,
	// preventing large jobs from causing head-of-line blocking within the same tier.
	smallJobThreshold = 100
	smallJobBonus     = 2

	// defaultPlanScore is used when the plan tier is unrecognised (treat as free).
	defaultPlanScore = 2

	// dispatchInterval is how often the dispatch loop retries workspaces that were
	// at capacity. Kept short to minimise latency when a slot opens.
	dispatchInterval = 50 * time.Millisecond
)

// workspaceState tracks per-workspace scheduling state.
type workspaceState struct {
	planTier    string  // kept so TryAcquire can look up the concurrency limit
	virtualTime float64 // advances by 1.0 per dispatched job
	pending     []*entities.WorkflowMessage
}

// schedulingEntry is an item in the min-heap used by the dispatcher.
type schedulingEntry struct {
	workspaceID string
	planTier    string
	score       float64 // lower = dispatched first: virtualTime / planScore
	index       int     // heap index (managed by heap.Interface)
}

// dispatchHeap implements heap.Interface for schedulingEntry (min-heap by score).
type dispatchHeap []*schedulingEntry

func (h dispatchHeap) Len() int           { return len(h) }
func (h dispatchHeap) Less(i, j int) bool { return h[i].score < h[j].score }
func (h dispatchHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}
func (h *dispatchHeap) Push(x interface{}) {
	n := len(*h)
	entry := x.(*schedulingEntry)
	entry.index = n
	*h = append(*h, entry)
}
func (h *dispatchHeap) Pop() interface{} {
	old := *h
	n := len(old)
	entry := old[n-1]
	old[n-1] = nil
	entry.index = -1
	*h = old[:n-1]
	return entry
}

// JobDispatcher implements weighted fair queuing across workspaces.
// Each workspace gets turns proportional to its plan score. Within a tier,
// virtual time ensures no workspace starves another.
//
// Architecture:
//
//	Enqueue(msg) → per-workspace pending queue
//	dispatch loop → min-heap by (virtualTime / planScore) → WorkspaceLimiter.TryAcquire
//	→ outChan → workflowWorker
type JobDispatcher struct {
	mu             sync.Mutex
	wg             sync.WaitGroup
	states         map[string]*workspaceState // keyed by workspaceID
	notify         chan struct{}              // signals the dispatch loop that new work arrived
	outChan        chan *entities.WorkflowMessage
	limiter        *WorkspaceLimiter
	stopChan       chan struct{}
	logger         *clients.Logger
	planPriority   map[string]int
	onSlotAcquired func(jobID, workspaceID string)
	onSlotReleased func(jobID string)
}

// NewJobDispatcher creates a JobDispatcher.
// outChan is the channel that workflowWorker reads from — it replaces the old workQueue.
func NewJobDispatcher(
	outChan chan *entities.WorkflowMessage,
	limiter *WorkspaceLimiter,
	logger *clients.Logger,
	planPriority map[string]int,
) *JobDispatcher {
	if len(planPriority) == 0 {
		planPriority = defaultPlanPriority
	}

	return &JobDispatcher{
		states:       make(map[string]*workspaceState),
		notify:       make(chan struct{}, 1),
		outChan:      outChan,
		limiter:      limiter,
		stopChan:     make(chan struct{}),
		logger:       logger,
		planPriority: planPriority,
	}
}

// Enqueue adds a message to the per-workspace pending queue and wakes the dispatch loop.
func (d *JobDispatcher) Enqueue(msg *entities.WorkflowMessage) {
	wsID := ""
	planTier := ""
	if msg.EventPayload != nil {
		wsID = msg.EventPayload.WorkspaceID
		planTier = msg.EventPayload.PlanTier
	}

	d.mu.Lock()
	state, ok := d.states[wsID]
	if !ok {
		state = &workspaceState{planTier: planTier}
		d.states[wsID] = state
	}
	state.pending = append(state.pending, msg)
	d.mu.Unlock()

	// Non-blocking notify — if the channel already has a signal, no need to add another.
	select {
	case d.notify <- struct{}{}:
	default:
	}
}

// Pending returns how many messages wait in the per-workspace queues.
func (d *JobDispatcher) Pending() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, st := range d.states {
		n += len(st.pending)
	}
	return n
}

// NotifySlotAvailable wakes the dispatch loop after a job finishes and a slot opens.
// Called by the consumer after WorkspaceLimiter.ReleaseJob().
func (d *JobDispatcher) NotifySlotAvailable() {
	select {
	case d.notify <- struct{}{}:
	default:
	}
}

// Start runs the dispatch loop in a background goroutine.
func (d *JobDispatcher) Start(ctx context.Context) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.dispatchLoop(ctx)
	}()
}

// Stop signals the dispatch loop to exit and waits for it to finish.
func (d *JobDispatcher) Stop() {
	close(d.stopChan)
	d.wg.Wait()
}

// dispatchLoop continuously tries to dispatch pending jobs to outChan.
// It uses a min-heap over workspaces ordered by scheduling score to achieve fairness.
func (d *JobDispatcher) dispatchLoop(ctx context.Context) {
	ticker := time.NewTicker(dispatchInterval)
	defer ticker.Stop()

	for {
		select {
		case <-d.stopChan:
			return
		case <-ctx.Done():
			return
		case <-d.notify:
			d.tryDispatch(ctx)
		case <-ticker.C:
			// Periodic retry: handles the case where all workspaces were at capacity
			// when we last tried. When a Release() fires NotifySlotAvailable it also
			// wakes us, but the ticker is a safety net.
			d.tryDispatch(ctx)
		}
	}
}

// tryDispatch attempts to dispatch as many pending jobs as possible in one pass.
// It builds a min-heap of workspaces that have pending work, then dispatches
// in priority order, skipping workspaces that are at their concurrency limit.
func (d *JobDispatcher) tryDispatch(ctx context.Context) {
	d.mu.Lock()

	// Build heap from workspaces that have pending jobs.
	h := make(dispatchHeap, 0, len(d.states))
	for wsID, state := range d.states {
		if len(state.pending) == 0 {
			continue
		}
		nextMsg := state.pending[0]
		nextRowCount := 0
		if nextMsg.EventPayload != nil {
			nextRowCount = len(nextMsg.EventPayload.RowIDs)
		}
		effectiveScore := planScoreForPriority(d.planPriority, state.planTier, nextRowCount)
		score := state.virtualTime / float64(effectiveScore)
		h = append(h, &schedulingEntry{workspaceID: wsID, score: score, planTier: state.planTier})
	}
	heap.Init(&h)

	d.mu.Unlock()

	// Drain the heap: dispatch highest-priority (lowest score) workspace first.
	for h.Len() > 0 {
		entry := heap.Pop(&h).(*schedulingEntry)
		wsID := entry.workspaceID

		// The job this slot is for. Only this loop pops pending jobs, so it is still the head below.
		d.mu.Lock()
		nextJobID := ""
		explicitLimit := 0
		if s := d.states[wsID]; s != nil && len(s.pending) > 0 && s.pending[0].EventPayload != nil {
			nextJobID = s.pending[0].EventPayload.JobId
			explicitLimit = s.pending[0].EventPayload.MaxConcurrentJobs
		}
		d.mu.Unlock()

		// Check concurrency limit — non-blocking, limit derived from entitlement override or plan tier.
		acquired, _ := d.limiter.TryAcquireWithLimit(ctx, wsID, entry.planTier, nextJobID, explicitLimit)
		if !acquired {
			d.logger.WithFields(ctx, map[string]interface{}{
				"workspace_id": wsID,
			}).Debug("FairDispatcher: workspace at concurrency limit, skipping")
			continue
		}

		// Pull the next pending message for this workspace.
		d.mu.Lock()
		state, ok := d.states[wsID]
		if !ok || len(state.pending) == 0 {
			d.mu.Unlock()
			// Slot acquired but nothing to run — release immediately.
			d.limiter.ReleaseJob(ctx, wsID, nextJobID)
			if d.onSlotReleased != nil && nextJobID != "" {
				d.onSlotReleased(nextJobID)
			}
			continue
		}
		msg := state.pending[0]
		state.pending = state.pending[1:]
		prevVirtualTime := state.virtualTime
		state.virtualTime += 1.0
		// Preserve planTier for the rollback path before releasing the lock.
		planTier := state.planTier
		// Do NOT delete state here — deletion is deferred to the success path so
		// the rollback branch always has a valid state to restore into.
		d.mu.Unlock()

		// Track active slot BEFORE sending to outChan so a fast-finishing worker cannot
		// untrack before tracking runs.
		if d.onSlotAcquired != nil && msg.EventPayload != nil {
			d.onSlotAcquired(msg.EventPayload.JobId, wsID)
		}

		// Send to worker pool — non-blocking: if outChan is full, release the slot
		// and re-enqueue the message to try again.
		select {
		case d.outChan <- msg:
			d.logger.WithFields(ctx, map[string]interface{}{
				"workspace_id": wsID,
				"job_id":       msg.EventPayload.JobId,
				"plan_tier":    msg.EventPayload.PlanTier,
			}).Debug("FairDispatcher: dispatched job to worker")
			// Clean up state map entry only after the message is successfully sent.
			d.mu.Lock()
			if s := d.states[wsID]; s != nil && len(s.pending) == 0 {
				delete(d.states, wsID)
			}
			d.mu.Unlock()
		default:
			// Worker pool is full — restore the full prior state (including planTier
			// and the pre-increment virtualTime) and release the slot.
			d.mu.Lock()
			s := d.states[wsID]
			if s == nil {
				// State was deleted by a concurrent path; recreate it with full context.
				s = &workspaceState{
					planTier:    planTier,
					virtualTime: prevVirtualTime,
				}
				d.states[wsID] = s
			} else {
				// Roll back to the virtualTime value before the increment.
				s.virtualTime = prevVirtualTime
			}
			s.pending = append([]*entities.WorkflowMessage{msg}, s.pending...)
			d.mu.Unlock()
			d.limiter.ReleaseJob(ctx, wsID, msg.EventPayload.JobId)
			if d.onSlotReleased != nil && msg.EventPayload != nil {
				d.onSlotReleased(msg.EventPayload.JobId)
			}
		}
	}
}

func planScoreForPriority(priority map[string]int, tier string, rowCount int) int {
	if rowCount == 0 {
		return defaultPlanScore
	}
	score, ok := priority[tier]
	if !ok {
		score = defaultPlanScore
	}
	if rowCount <= smallJobThreshold {
		score += smallJobBonus
	}
	return score
}
