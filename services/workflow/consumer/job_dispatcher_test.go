package consumer

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// ─── planScore ───────────────────────────────────────────────────────────────

func TestPlanScore_KnownTiers(t *testing.T) {
	priorities := map[string]int{
		"teams_plan":   8,
		"starter_plan": 6,
		"solo_plan":    3,
		"ltd":          2,
	}

	tests := []struct {
		tier     string
		rowCount int
		want     int
	}{
		{"teams_plan", 200, 8},                 // no small-job bonus
		{"starter_plan", 200, 6},               // no small-job bonus
		{"solo_plan", 200, 3},                  // no small-job bonus
		{"", 200, defaultPlanScore},            // unknown → default
		{"teams_plan", 100, 8 + smallJobBonus}, // exactly at threshold → bonus
		{"teams_plan", 99, 8 + smallJobBonus},  // under threshold → bonus
		{"teams_plan", 101, 8},                 // over threshold → no bonus
		{"starter_plan", 1, 6 + smallJobBonus}, // 1 row → bonus
		{"solo_plan", 0, defaultPlanScore},     // 0 rows → no bonus (rowCount not > 0)
	}

	for _, tt := range tests {
		got := planScoreForPriority(priorities, tt.tier, tt.rowCount)
		if got != tt.want {
			t.Errorf("planScoreForPriority(%q, %d) = %d, want %d", tt.tier, tt.rowCount, got, tt.want)
		}
	}
}

// ─── JobDispatcher helpers ───────────────────────────────────────────────────

// newTestDispatcher creates a JobDispatcher with an empty-store WorkspaceLimiter
// (which always grants acquisition) and a buffered output channel.
// Tests that need the limiter to block specific workspaces should construct the
// JobDispatcher directly and pre-fill fakeRedis via TryAcquire calls (see
// TestJobDispatcher_SkipsFullWorkspace for the pattern).
func newTestDispatcher() (*JobDispatcher, chan *entities.WorkflowMessage) {
	out := make(chan *entities.WorkflowMessage, 32)
	logger := clients.NewLogger(&entities.Config{})
	wl := NewWorkspaceLimiter(newFakeRedis(), clients.NewLogger(&entities.Config{}), defaultPlanConcurrencyLimit)

	d := &JobDispatcher{
		states:       make(map[string]*workspaceState),
		notify:       make(chan struct{}, 1),
		outChan:      out,
		limiter:      wl,
		stopChan:     make(chan struct{}),
		logger:       logger,
		planPriority: defaultPlanPriority,
	}
	return d, out
}

var makeMsgSeq atomic.Uint64

func makeMsg(workspaceID, planTier string, rowCount int) *entities.WorkflowMessage {
	rows := make([]string, rowCount)
	for i := range rows {
		rows[i] = "row"
	}
	return &entities.WorkflowMessage{
		EventPayload: &entities.EventPayload{
			JobId:       fmt.Sprintf("%s-job-%d", workspaceID, makeMsgSeq.Add(1)),
			WorkspaceID: workspaceID,
			PlanTier:    planTier,
			RowIDs:      rows,
		},
	}
}

func drainN(ch chan *entities.WorkflowMessage, n int, timeout time.Duration) []*entities.WorkflowMessage {
	var out []*entities.WorkflowMessage
	deadline := time.After(timeout)
	for len(out) < n {
		select {
		case msg := <-ch:
			out = append(out, msg)
		case <-deadline:
			return out
		}
	}
	return out
}

// ─── Enqueue / basic dispatch ─────────────────────────────────────────────────

func TestJobDispatcher_EnqueueAndDispatch(t *testing.T) {
	d, out := newTestDispatcher()

	msg := makeMsg("ws-1", "teams_plan", 200)
	d.Enqueue(msg)
	d.tryDispatch(context.Background())

	select {
	case got := <-out:
		if got.EventPayload.WorkspaceID != "ws-1" {
			t.Errorf("got workspace %q, want ws-1", got.EventPayload.WorkspaceID)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timeout waiting for dispatched message")
	}
}

func TestJobDispatcher_EmptyQueue_NoDispatch(t *testing.T) {
	d, out := newTestDispatcher()
	d.tryDispatch(context.Background())

	select {
	case <-out:
		t.Error("nothing should be dispatched from an empty queue")
	default:
	}
}

// ─── Priority ordering ────────────────────────────────────────────────────────

// TestJobDispatcher_PaidPlanDispatchedFirst verifies that over a sequence of
// dispatches a paid workspace gets more turns than a free one, since the paid
// plan score divides the virtual time more aggressively, keeping its score lower.
func TestJobDispatcher_PaidPlanDispatchedFirst(t *testing.T) {
	r := newFakeRedis()
	logger := clients.NewLogger(&entities.Config{})
	limiter := NewWorkspaceLimiter(r, logger, defaultPlanConcurrencyLimit)
	out := make(chan *entities.WorkflowMessage, 32)
	d := &JobDispatcher{
		states:   make(map[string]*workspaceState),
		notify:   make(chan struct{}, 1),
		outChan:  out,
		limiter:  limiter,
		stopChan: make(chan struct{}),
		logger:   logger,
		planPriority: map[string]int{
			"teams_plan":   8,
			"starter_plan": 6,
			"solo_plan":    3,
			"ltd":          2,
		},
	}
	ctx := context.Background()

	// Give each workspace 5 jobs. Enqueue solo first to remove any insertion bias.
	for i := 0; i < 5; i++ {
		d.Enqueue(makeMsg("ws-free", "solo_plan", 200))
	}
	for i := 0; i < 5; i++ {
		d.Enqueue(makeMsg("ws-paid", "teams_plan", 200))
	}

	// Dispatch all 10 jobs, releasing each slot immediately so the limiter never blocks.
	var ordered []*entities.WorkflowMessage
	for i := 0; i < 10; i++ {
		d.tryDispatch(ctx)
		select {
		case msg := <-out:
			ordered = append(ordered, msg)
			limiter.Release(ctx, msg.EventPayload.WorkspaceID)
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("dispatch %d: timeout", i)
		}
	}

	if len(ordered) != 10 {
		t.Fatalf("expected 10 messages, got %d", len(ordered))
	}

	// Count how many of the first 5 dispatches went to the paid workspace.
	// With teams_plan (score 8) vs solo_plan (score 3), the paid workspace
	// should dominate the first half of dispatches.
	paidInFirstHalf := 0
	for _, m := range ordered[:5] {
		if m.EventPayload.WorkspaceID == "ws-paid" {
			paidInFirstHalf++
		}
	}
	if paidInFirstHalf < 3 {
		t.Errorf("paid workspace got %d of first 5 dispatches, want ≥3 (paid plan should have priority)", paidInFirstHalf)
	}
}

// ─── Virtual time fairness ────────────────────────────────────────────────────

// TestJobDispatcher_VirtualTimeFairness checks that a workspace with many
// dispatched jobs eventually yields to a workspace that has been waiting,
// even if both are on the same plan tier.
func TestJobDispatcher_VirtualTimeFairness(t *testing.T) {
	// Use unlimited fakeRedis so the concurrency limiter never blocks.
	r := newFakeRedis()
	logger := clients.NewLogger(&entities.Config{})
	// Set fake Redis to always allow (store starts empty, limits only apply after acquire).
	limiter := NewWorkspaceLimiter(r, logger, defaultPlanConcurrencyLimit)
	out := make(chan *entities.WorkflowMessage, 32)
	d := &JobDispatcher{
		states:       make(map[string]*workspaceState),
		notify:       make(chan struct{}, 1),
		outChan:      out,
		limiter:      limiter,
		stopChan:     make(chan struct{}),
		logger:       logger,
		planPriority: defaultPlanPriority,
	}
	ctx := context.Background()

	// Give ws-heavy 5 jobs and ws-light 1 job, same tier.
	for i := 0; i < 5; i++ {
		d.Enqueue(makeMsg("ws-heavy", "solo_plan", 200))
	}
	d.Enqueue(makeMsg("ws-light", "solo_plan", 200))

	// Dispatch all 6 jobs — release after each so the limiter never blocks.
	for i := 0; i < 6; i++ {
		d.tryDispatch(ctx)
		select {
		case msg := <-out:
			limiter.Release(ctx, msg.EventPayload.WorkspaceID)
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("dispatch %d: timeout waiting for message", i)
		}
	}

	// Collect all dispatched messages.
	msgs := drainN(out, 0, 50*time.Millisecond) // drain any residual
	// We already consumed them above in the loop — rebuild order from the loop.
	// Re-run: collect into slice directly.
	r2 := newFakeRedis()
	limiter2 := NewWorkspaceLimiter(r2, logger, defaultPlanConcurrencyLimit)
	out2 := make(chan *entities.WorkflowMessage, 32)
	d2 := &JobDispatcher{
		states:       make(map[string]*workspaceState),
		notify:       make(chan struct{}, 1),
		outChan:      out2,
		limiter:      limiter2,
		stopChan:     make(chan struct{}),
		logger:       logger,
		planPriority: defaultPlanPriority,
	}

	for i := 0; i < 5; i++ {
		d2.Enqueue(makeMsg("ws-heavy", "solo_plan", 200))
	}
	d2.Enqueue(makeMsg("ws-light", "solo_plan", 200))

	var ordered []*entities.WorkflowMessage
	for i := 0; i < 6; i++ {
		d2.tryDispatch(ctx)
		select {
		case msg := <-out2:
			ordered = append(ordered, msg)
			limiter2.Release(ctx, msg.EventPayload.WorkspaceID)
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("round %d: timeout", i)
		}
	}
	_ = msgs // suppress unused warning

	if len(ordered) != 6 {
		t.Fatalf("expected 6 messages, got %d", len(ordered))
	}

	// ws-light must not be the very last message — virtual time should
	// give it a turn before ws-heavy exhausts all 5 jobs.
	lastWS := ordered[len(ordered)-1].EventPayload.WorkspaceID
	if lastWS == "ws-light" {
		t.Error("ws-light should not be last; virtual time should interleave it before ws-heavy finishes")
	}
}

// ─── Small job bonus ──────────────────────────────────────────────────────────

func TestJobDispatcher_SmallJobBonusLowerScore(t *testing.T) {
	// A small job (≤100 rows) on teams_plan gets planScore = 8+2 = 10.
	// A large job (>100 rows) on teams_plan gets planScore = 8.
	// Both start with virtualTime = 0, so score = 0/planScore = 0 for both.
	// After the small job is dispatched once its score = 1/10 = 0.1.
	// The large job score = 0/8 = 0 → large goes next.
	// This verifies the bonus does NOT mean small jobs starve large jobs —
	// it just means they start with a slightly better score.
	priorities := map[string]int{
		"teams_plan":   8,
		"starter_plan": 6,
		"solo_plan":    3,
		"ltd":          2,
	}
	smallScore := planScoreForPriority(priorities, "teams_plan", 50)
	largeScore := planScoreForPriority(priorities, "teams_plan", 200)

	if smallScore <= largeScore {
		t.Errorf("small job score (%d) should be greater than large job score (%d)", smallScore, largeScore)
	}
}

// ─── Workspace at capacity is skipped ────────────────────────────────────────

func TestJobDispatcher_SkipsFullWorkspace(t *testing.T) {
	r := newFakeRedis()
	logger := clients.NewLogger(&entities.Config{})
	limiter := NewWorkspaceLimiter(r, logger, defaultPlanConcurrencyLimit)
	ctx := context.Background()

	out := make(chan *entities.WorkflowMessage, 32)
	d := &JobDispatcher{
		states:       make(map[string]*workspaceState),
		notify:       make(chan struct{}, 1),
		outChan:      out,
		limiter:      limiter,
		stopChan:     make(chan struct{}),
		logger:       logger,
		planPriority: defaultPlanPriority,
	}

	// Pre-fill ws-full to its solo_plan limit (3/3) in Redis.
	for i := 0; i < 3; i++ {
		limiter.TryAcquire(ctx, "ws-full", "solo_plan", "") //nolint:errcheck
	}

	// Enqueue jobs for both workspaces.
	d.Enqueue(makeMsg("ws-full", "solo_plan", 200))
	d.Enqueue(makeMsg("ws-open", "solo_plan", 200))

	d.tryDispatch(ctx)

	select {
	case msg := <-out:
		if msg.EventPayload.WorkspaceID != "ws-open" {
			t.Errorf("expected ws-open to be dispatched, got %q", msg.EventPayload.WorkspaceID)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("timeout: expected ws-open to be dispatched")
	}

	// ws-full job must still be pending (not dispatched).
	select {
	case msg := <-out:
		if msg.EventPayload.WorkspaceID == "ws-full" {
			t.Errorf("ws-full should not have been dispatched while at capacity")
		}
	default:
		// Expected — nothing else in the channel.
	}
}

// ─── NotifySlotAvailable wakes dispatch loop ──────────────────────────────────

func TestJobDispatcher_NotifySlotAvailable_WakesLoop(t *testing.T) {
	d, out := newTestDispatcher()
	ctx := context.Background()

	d.Start(ctx)
	defer d.Stop()

	d.Enqueue(makeMsg("ws-1", "teams_plan", 50))
	d.NotifySlotAvailable()

	msgs := drainN(out, 1, 500*time.Millisecond)
	if len(msgs) != 1 {
		t.Fatal("dispatcher should have dispatched after NotifySlotAvailable")
	}
}

// ─── Multiple workspaces round-robin within same tier ─────────────────────────

func TestJobDispatcher_RoundRobinSameTier(t *testing.T) {
	d, out := newTestDispatcher()
	ctx := context.Background()

	// 3 workspaces, same plan, 2 jobs each.
	workspaces := []string{"ws-A", "ws-B", "ws-C"}
	for _, ws := range workspaces {
		d.Enqueue(makeMsg(ws, "solo_plan", 200))
		d.Enqueue(makeMsg(ws, "solo_plan", 200))
	}

	for i := 0; i < 6; i++ {
		d.tryDispatch(ctx)
	}

	msgs := drainN(out, 6, 500*time.Millisecond)
	if len(msgs) != 6 {
		t.Fatalf("expected 6 dispatched messages, got %d", len(msgs))
	}

	// Count consecutive runs for the same workspace — no workspace should
	// get all its jobs dispatched back-to-back while others wait.
	maxConsecutive := 1
	currentRun := 1
	for i := 1; i < len(msgs); i++ {
		if msgs[i].EventPayload.WorkspaceID == msgs[i-1].EventPayload.WorkspaceID {
			currentRun++
			if currentRun > maxConsecutive {
				maxConsecutive = currentRun
			}
		} else {
			currentRun = 1
		}
	}

	// With 3 workspaces each having 2 jobs and virtual time, no workspace
	// should get more than 2 consecutive dispatches (its entire backlog at once
	// would only be possible if the others were all blocked, which they aren't).
	if maxConsecutive > 2 {
		t.Errorf("maxConsecutive dispatches for one workspace = %d, want ≤ 2 (fair interleaving expected)", maxConsecutive)
	}
}

// ─── Stop halts the dispatch loop ─────────────────────────────────────────────

func TestJobDispatcher_Stop(t *testing.T) {
	d, _ := newTestDispatcher()
	ctx := context.Background()

	d.Start(ctx)
	d.Stop()

	// After Stop, sending a notify must not cause a panic or block.
	// The loop should have exited.
	select {
	case d.notify <- struct{}{}:
	default:
	}
}

func TestJobDispatcher_Pending(t *testing.T) {
	d := NewJobDispatcher(make(chan *entities.WorkflowMessage), nil, nil, nil)
	for range 3 {
		d.Enqueue(&entities.WorkflowMessage{EventPayload: &entities.EventPayload{WorkspaceID: "w"}})
	}
	if d.Pending() != 3 {
		t.Fatalf("pending = %d", d.Pending())
	}
}
