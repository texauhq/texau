package services

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// agentTableLockWait is how long a token request waits, in all, for the table's lock (and for
// a free lock slot in this process at each attempt), before it is refused with 503.
const agentTableLockWait = 15 * time.Second

// agentTableLockHoldMargin is how far past DB_QUERY_TIMEOUT_SEC a table lock may be held.
const agentTableLockHoldMargin = 5 * time.Second

const (
	defaultDBMaxOpenConns     = 50 // clients/config.go default for DB_MAX_OPEN_CONNS
	defaultDBQueryTimeoutSec  = 30 // clients/config.go default for DB_QUERY_TIMEOUT_SEC
	agentLockWaitersPerHolder = 4
	// agentLockQueuePerTable is how many token requests may be in flight on one table in this
	// process (the one holding the lock and the ones waiting for it). Past that, a request on
	// that table is refused at once; other tables are not affected.
	agentLockQueuePerTable = 8
)

// AgentTableBusyError is the 503 a token gets when another token request held the table for
// the whole wait, or too many token requests are already queued on that table. Details carry
// retryAfterSeconds (Retry-After).
func AgentTableBusyError() error {
	return backendErrors.NewDomainError("agent_table_busy", "Another agent request is changing this table. Try again.",
		http.StatusServiceUnavailable, map[string]interface{}{"retryAfterSeconds": 2})
}

// AgentCapacityBusyError is the 503 a token gets when every table-lock slot of this process
// stayed in use (by requests holding a lock) for the whole wait, or too many requests already
// wait for one.
func AgentCapacityBusyError() error {
	return backendErrors.NewDomainError("agent_busy", "Too many agent requests are being processed. Try again.",
		http.StatusServiceUnavailable, map[string]interface{}{"retryAfterSeconds": 2})
}

// agentLockGate bounds how many table locks token requests hold (or try to take) at once in
// this process, how many requests may wait for a free slot, and how many token requests may
// queue on one table. Each held lock pins one pooled database connection, and the work under
// it needs others; without the bound, token traffic could take every connection in the pool
// and starve session requests (and its own work). A slot is taken per lock attempt and while
// the lock is held, never while a request sleeps between attempts on a busy table
// (data.TableLockSlot), so requests queued on one table do not use capacity other tables need.
type agentLockGate struct {
	slots      chan struct{}
	maxWaiters int32
	waiting    atomic.Int32

	mu     sync.Mutex
	tables map[string]int
}

func newAgentLockGate(holders, waiters int) *agentLockGate {
	return &agentLockGate{slots: make(chan struct{}, holders), maxWaiters: int32(waiters), tables: map[string]int{}}
}

// enterTable counts a token request in flight on a table; over agentLockQueuePerTable it
// refuses. leave ends the count.
func (g *agentLockGate) enterTable(tableID string) (leave func(), ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.tables[tableID] >= agentLockQueuePerTable {
		return nil, false
	}
	g.tables[tableID]++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.tables[tableID]--; g.tables[tableID] <= 0 {
			delete(g.tables, tableID)
		}
	}, true
}

// queued returns how many token requests are in flight on the table.
func (g *agentLockGate) queued(tableID string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.tables[tableID]
}

// agentLockGateSize returns the holder and waiter bounds: holders default to a quarter of
// DB_MAX_OPEN_CONNS (minimum 1), AGENT_TABLE_LOCK_MAX_HOLDERS overrides; waiters are four
// per holder.
func agentLockGateSize(cfg *entities.Config) (holders, waiters int) {
	pool := defaultDBMaxOpenConns
	if cfg != nil && cfg.DBMaxOpenConns > 0 {
		pool = cfg.DBMaxOpenConns
	}
	holders = pool / 4
	if cfg != nil && cfg.AgentTableLockMaxHolders > 0 {
		holders = cfg.AgentTableLockMaxHolders
	}
	if holders < 1 {
		holders = 1
	}
	return holders, holders * agentLockWaitersPerHolder
}

// acquire takes a slot, waiting until deadline. Over the waiter cap it refuses at once.
// Waiters are not served in strict arrival order.
func (g *agentLockGate) acquire(ctx context.Context, deadline time.Time) (func(), error) {
	release := func() { <-g.slots }
	select {
	case g.slots <- struct{}{}:
		return release, nil
	default:
	}
	if g.waiting.Add(1) > g.maxWaiters {
		g.waiting.Add(-1)
		return nil, AgentCapacityBusyError()
	}
	defer g.waiting.Add(-1)
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case g.slots <- struct{}{}:
		return release, nil
	case <-timer.C:
		return nil, AgentCapacityBusyError()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *service) lockGate() *agentLockGate {
	s.agentLockGateOnce.Do(func() {
		s.agentLockGate = newAgentLockGate(agentLockGateSize(s.config))
	})
	return s.agentLockGate
}

// agentTableLockHold is the hard bound on how long one table lock is held: a little above
// DB_QUERY_TIMEOUT_SEC.
func (s *service) agentTableLockHold() time.Duration {
	sec := defaultDBQueryTimeoutSec
	if s.config != nil && s.config.DBQueryTimeoutSec > 0 {
		sec = s.config.DBQueryTimeoutSec
	}
	return time.Duration(sec)*time.Second + agentTableLockHoldMargin
}

// withAgentTableLock runs fn, for a token request, while holding the table's lock, so token
// requests that change columns or start runs on one table run one at a time and each guard
// reads the state the previous one left.
func (s *service) withAgentTableLock(ctx context.Context, tableID, workspaceID string, fn func(ctx context.Context) error) error {
	if !isAgentCaller(ctx) {
		return fn(ctx)
	}
	return s.withTableLock(ctx, tableID, workspaceID, fn)
}

// withTableLock takes a database lock on the caller's table. The process limits the
// queue per table and the number of lock connections across all tables.
func (s *service) withTableLock(ctx context.Context, tableID, workspaceID string, fn func(ctx context.Context) error) error {
	// If the table is absent, delegate to the operation's own access check.
	if _, err := s.repo.GetTableByID(ctx, tableID, workspaceID); err != nil {
		if errors.Is(err, data.ErrTableNotFound) {
			return fn(ctx)
		}
		return ErrAgentAccessUnavailable
	}
	gate := s.lockGate()
	leave, ok := gate.enterTable(tableID)
	if !ok {
		return AgentTableBusyError()
	}
	defer leave()
	deadline := time.Now().Add(agentTableLockWait)
	slot := func(ctx context.Context) (func(), error) { return gate.acquire(ctx, deadline) }
	err := s.repo.WithTableLock(ctx, tableID, agentTableLockWait, s.agentTableLockHold(), slot, fn)
	switch {
	case errors.Is(err, data.ErrTableLockTimeout):
		return AgentTableBusyError()
	case errors.Is(err, data.ErrTableLockUnavailable):
		return ErrAgentAccessUnavailable
	}
	return err
}
