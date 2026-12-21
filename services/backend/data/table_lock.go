package data

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrTableLockTimeout is returned by WithTableLock when another caller held the table's lock
// for the whole wait.
var ErrTableLockTimeout = errors.New("table is busy")

// ErrTableLockUnavailable is returned by WithTableLock when the lock could not be taken
// because the database failed.
var ErrTableLockUnavailable = errors.New("table lock unavailable")

const (
	tableLockFirstBackoff = 20 * time.Millisecond
	tableLockMaxBackoff   = 250 * time.Millisecond
)

// TableLockSlot takes one unit of the caller's capacity for one lock attempt (and for as long
// as the lock is then held) and returns the function that gives it back. WithTableLock never
// holds a slot while it sleeps between attempts. A slot error is returned as is.
type TableLockSlot func(ctx context.Context) (release func(), err error)

// tableLockFnMargin is how much earlier than the lock's hold deadline fn's context ends, so
// fn's queries stop before the lock is released.
const tableLockFnMargin = 2 * time.Second

// WithTableLock runs fn while holding a Postgres advisory transaction lock keyed on the table
// id, so callers on any backend instance run one at a time per table. It polls with
// pg_try_advisory_xact_lock rather than blocking, so a waiter holds no connection between
// tries (nor the caller's slot, see TableLockSlot), and returns ErrTableLockTimeout after wait (or the request context's error if the
// caller goes away while waiting).
//
// The lock's lifetime follows the work, not the request: its transaction is begun on a
// context detached from the request's cancellation and bounded by hold, so a client
// disconnect does not release the lock while fn still runs. fn gets the request context with
// a deadline tableLockFnMargin before hold ends; the lock is released when fn returns.
//
// The lock transaction holds one pooled connection while fn runs, and fn's own queries use
// other pooled connections: the repository mixes transaction-aware and plain handles, so fn
// cannot run on the lock's connection without changing how the session path reads and writes
// (a plain write could wait on a row the transaction holds; a plain read would miss the
// transaction's writes). Callers bound how many locks one process holds at once (see
// services.withAgentTableLock). Everything fn writes is committed before fn returns.
func (m *postgresRepositoryManager) WithTableLock(ctx context.Context, tableID string, wait, hold time.Duration, slot TableLockSlot, fn func(ctx context.Context) error) error {
	deadline := time.Now().Add(wait)
	backoff := tableLockFirstBackoff
	for {
		locked, err := m.tableLockAttempt(ctx, tableID, hold, slot, fn)
		if locked || err != nil {
			return err
		}
		if time.Now().Add(backoff).After(deadline) {
			return ErrTableLockTimeout
		}
		// No slot and no connection are held while sleeping.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > tableLockMaxBackoff {
			backoff = tableLockMaxBackoff
		}
	}
}

// tableLockAttempt takes a slot, tries the lock once and, if it got it, runs fn. The slot and
// the lock's connection are given back before it returns. locked reports whether fn ran.
func (m *postgresRepositoryManager) tableLockAttempt(ctx context.Context, tableID string, hold time.Duration, slot TableLockSlot, fn func(ctx context.Context) error) (bool, error) {
	if slot != nil {
		release, err := slot(ctx)
		if err != nil {
			return false, err
		}
		defer release()
	}
	lockCtx, cancelLock := context.WithTimeout(context.WithoutCancel(ctx), hold)
	defer cancelLock()
	tx := m.db.WithContext(lockCtx).Begin()
	if tx.Error != nil {
		return false, fmt.Errorf("%w: %v", ErrTableLockUnavailable, tx.Error)
	}
	// The transaction writes nothing; ending it releases the lock.
	defer func() { _ = tx.Rollback() }()
	var locked bool
	if err := tx.Raw(`SELECT pg_try_advisory_xact_lock(hashtextextended(?, 0))`, "texau:table-lock:"+tableID).Scan(&locked).Error; err != nil {
		return false, fmt.Errorf("%w: %v", ErrTableLockUnavailable, err)
	}
	if !locked {
		return false, nil
	}
	lockDeadline, _ := lockCtx.Deadline()
	fnCtx, cancelFn := context.WithDeadline(ctx, lockDeadline.Add(-tableLockFnMargin))
	defer cancelFn()
	return true, fn(fnCtx)
}
