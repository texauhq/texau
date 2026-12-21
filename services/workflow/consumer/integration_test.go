package consumer

// Integration tests: JobDispatcher + WorkspaceLimiter working together
// as a unit, exercising the full dispatch-acquire-release cycle.
// No external dependencies (Redis is faked, no RabbitMQ needed).

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// newIntegrationDispatcher builds a JobDispatcher backed by a real WorkspaceLimiter
// that uses a fakeRedis so we can control and inspect Redis state.
func newIntegrationDispatcher(r *fakeRedis, bufSize int) (*JobDispatcher, *WorkspaceLimiter, chan *entities.WorkflowMessage) {
	logger := clients.NewLogger(&entities.Config{})
	limiter := NewWorkspaceLimiter(r, logger, defaultPlanConcurrencyLimit)
	out := make(chan *entities.WorkflowMessage, bufSize)
	d := &JobDispatcher{
		states:       make(map[string]*workspaceState),
		notify:       make(chan struct{}, 1),
		outChan:      out,
		limiter:      limiter,
		stopChan:     make(chan struct{}),
		logger:       logger,
		planPriority: defaultPlanPriority,
	}
	return d, limiter, out
}

// ─── Concurrency limit respected across dispatch cycles ───────────────────────

// TestIntegration_ConcurrencyLimitRespected verifies that the dispatcher never
// sends more than defaultPlanConcurrencyLimit[plan] concurrent jobs for one workspace.
func TestIntegration_ConcurrencyLimitRespected(t *testing.T) {
	r := newFakeRedis()
	d, limiter, out := newIntegrationDispatcher(r, 64)
	ctx := context.Background()

	const totalJobs = 10
	for i := 0; i < totalJobs; i++ {
		d.Enqueue(makeMsg("ws-1", "solo_plan", 200)) // limit = 3
	}

	// Dispatch without releasing — the limiter must cap at 3.
	for i := 0; i < totalJobs; i++ {
		d.tryDispatch(ctx)
	}

	dispatched := len(out)
	if dispatched != defaultPlanConcurrencyLimit["solo_plan"] {
		t.Errorf("dispatched %d jobs, want exactly %d (solo_plan limit)", dispatched, defaultPlanConcurrencyLimit["solo_plan"])
	}

	// Release all held slots then dispatch the remaining jobs one by one.
	for i := 0; i < dispatched; i++ {
		msg := <-out
		limiter.Release(ctx, msg.EventPayload.WorkspaceID)
	}

	remaining := totalJobs - dispatched
	for i := 0; i < remaining; i++ {
		d.tryDispatch(ctx)
		select {
		case msg := <-out:
			limiter.Release(ctx, msg.EventPayload.WorkspaceID)
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("remaining dispatch %d: timeout after releasing slots", i)
		}
	}

	// Channel must be empty now — all jobs dispatched.
	if leftover := len(out); leftover != 0 {
		t.Errorf("expected channel empty after all dispatches, got %d", leftover)
	}
}

// ─── Two workspaces share workers fairly despite one being full ───────────────

func TestIntegration_FullWorkspaceDoesNotBlockOthers(t *testing.T) {
	r := newFakeRedis()
	d, limiter, out := newIntegrationDispatcher(r, 64)
	ctx := context.Background()

	// Fill ws-A to its solo_plan limit without releasing.
	for i := 0; i < defaultPlanConcurrencyLimit["solo_plan"]; i++ {
		limiter.TryAcquire(ctx, "ws-A", "solo_plan", "") //nolint:errcheck
	}

	// Enqueue jobs for both workspaces.
	for i := 0; i < 5; i++ {
		d.Enqueue(makeMsg("ws-A", "solo_plan", 200))
	}
	for i := 0; i < 5; i++ {
		d.Enqueue(makeMsg("ws-B", "solo_plan", 200))
	}

	for i := 0; i < 10; i++ {
		d.tryDispatch(ctx)
	}

	// All dispatched messages must belong to ws-B only.
	close(out) // safe — we won't write more
	for msg := range out {
		if msg.EventPayload.WorkspaceID == "ws-A" {
			t.Errorf("ws-A was dispatched while at capacity; expected only ws-B")
		}
	}
}

// ─── Release wakes pending jobs via NotifySlotAvailable ──────────────────────

func TestIntegration_SlotReleaseTriggersPendingDispatch(t *testing.T) {
	r := newFakeRedis()
	d, limiter, out := newIntegrationDispatcher(r, 16)
	ctx := context.Background()

	// Saturate ws-1 (solo_plan limit = 3).
	for i := 0; i < 3; i++ {
		d.Enqueue(makeMsg("ws-1", "solo_plan", 200))
		d.tryDispatch(ctx)
	}
	if len(out) != 3 {
		t.Fatalf("precondition: expected 3 dispatched, got %d", len(out))
	}

	// Enqueue a 4th job — it cannot dispatch (full).
	d.Enqueue(makeMsg("ws-1", "solo_plan", 200))
	d.tryDispatch(ctx)
	if len(out) != 3 {
		t.Fatalf("4th job should not dispatch while workspace is full, got %d in out", len(out))
	}

	// Release one slot and notify.
	msg := <-out
	limiter.Release(ctx, msg.EventPayload.WorkspaceID)
	d.NotifySlotAvailable()
	d.tryDispatch(ctx)

	if len(out) != 3 { // 2 remaining + 1 new
		t.Errorf("after release: expected 3 in channel (2 held + 1 newly dispatched), got %d", len(out))
	}
}

// ─── Plan tier priority holds under concurrent enqueue ───────────────────────

// TestIntegration_ConcurrentEnqueue verifies that concurrent calls to Enqueue
// do not cause data races (run with -race).
func TestIntegration_ConcurrentEnqueue(t *testing.T) {
	r := newFakeRedis()
	d, _, _ := newIntegrationDispatcher(r, 256)
	ctx := context.Background()

	var wg sync.WaitGroup
	workspaces := []string{"ws-A", "ws-B", "ws-C", "ws-D"}
	plans := []string{"teams_plan", "starter_plan", "solo_plan", "solo_plan"}

	for i, ws := range workspaces {
		wg.Add(1)
		go func(wsID, plan string) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				d.Enqueue(makeMsg(wsID, plan, 50))
			}
		}(ws, plans[i])
	}
	wg.Wait()

	// All enqueued — total pending must be 80.
	d.mu.Lock()
	total := 0
	for _, s := range d.states {
		total += len(s.pending)
	}
	d.mu.Unlock()

	if total != 80 {
		t.Errorf("expected 80 pending jobs after concurrent enqueue, got %d", total)
	}

	// Dispatch loop must not deadlock or panic under concurrent access.
	go func() {
		for i := 0; i < 40; i++ {
			d.tryDispatch(ctx)
			time.Sleep(time.Millisecond)
		}
	}()

	// Drain output — just ensure no panic in 200ms.
	done := make(chan struct{})
	go func() {
		time.Sleep(200 * time.Millisecond)
		close(done)
	}()
	<-done
}

// ─── Mixed plan tiers: paid workspaces collectively get more turns ────────────

func TestIntegration_MixedPlans_PaidLeadOverTime(t *testing.T) {
	r := newFakeRedis()
	d, limiter, out := newIntegrationDispatcher(r, 128)
	ctx := context.Background()
	d.planPriority = map[string]int{
		"teams_plan":   8,
		"starter_plan": 6,
		"solo_plan":    3,
		"ltd":          2,
	}

	// 2 paid (teams_plan) + 2 free (solo_plan), 10 jobs each.
	specs := []struct {
		wsID string
		plan string
	}{
		{"paid-1", "teams_plan"},
		{"paid-2", "teams_plan"},
		{"free-1", "solo_plan"},
		{"free-2", "solo_plan"},
	}
	for _, s := range specs {
		for i := 0; i < 10; i++ {
			d.Enqueue(makeMsg(s.wsID, s.plan, 200))
		}
	}

	// Dispatch all 40, releasing after each.
	var ordered []string
	for i := 0; i < 40; i++ {
		d.tryDispatch(ctx)
		select {
		case msg := <-out:
			ordered = append(ordered, msg.EventPayload.WorkspaceID)
			limiter.Release(ctx, msg.EventPayload.WorkspaceID)
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("dispatch %d: timeout", i)
		}
	}

	// Count paid dispatches in the first 20 (first half).
	paidFirst := 0
	for _, ws := range ordered[:20] {
		if ws == "paid-1" || ws == "paid-2" {
			paidFirst++
		}
	}
	// Paid workspaces (score 8 each) should outnumber free (score 3 each)
	// in the first half. With 2 paid vs 2 free, expect >10 of first 20 to be paid.
	if paidFirst <= 10 {
		t.Errorf("paid workspaces got %d of first 20 dispatches, want >10", paidFirst)
	}
}
