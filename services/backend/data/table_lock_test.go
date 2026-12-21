package data

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// N1a: WithTableLock serializes callers per table with a Postgres advisory transaction lock,
// across connections (as two backend pods would be), and gives up after the wait.
func TestWithTableLock_SerializesPerTable(t *testing.T) {
	repo := newTestRepo(openTestPool(t))
	ctx := context.Background()
	table, other := uuid.NewString(), uuid.NewString()

	entered := make(chan struct{})
	release := make(chan struct{})
	var holderDone atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		assert.NoError(t, repo.WithTableLock(ctx, table, time.Second, time.Minute, nil, func(context.Context) error {
			close(entered)
			<-release
			holderDone.Store(true)
			return nil
		}))
	}()
	<-entered

	// Another table is not blocked.
	require.NoError(t, repo.WithTableLock(ctx, other, time.Second, time.Minute, nil, func(context.Context) error { return nil }))

	// The same table times out while held.
	err := repo.WithTableLock(ctx, table, 150*time.Millisecond, time.Minute, nil, func(context.Context) error {
		t.Error("entered a held lock")
		return nil
	})
	require.ErrorIs(t, err, ErrTableLockTimeout)

	// A waiter enters only after the holder returned.
	waiterErr := make(chan error, 1)
	tried := make(chan struct{})
	var once sync.Once
	firstTry := func(context.Context) (func(), error) {
		once.Do(func() { close(tried) })
		return func() {}, nil
	}
	go func() {
		waiterErr <- repo.WithTableLock(ctx, table, 30*time.Second, time.Minute, firstTry, func(context.Context) error {
			if !holderDone.Load() {
				return errors.New("entered before the holder finished")
			}
			return nil
		})
	}()
	<-tried // the waiter is trying while the lock is held
	close(release)
	wg.Wait()
	require.NoError(t, <-waiterErr)

	// fn's error is returned as is, and the lock is released after it.
	sentinel := errors.New("fn failed")
	require.ErrorIs(t, repo.WithTableLock(ctx, table, time.Second, time.Minute, nil, func(context.Context) error { return sentinel }), sentinel)
	require.NoError(t, repo.WithTableLock(ctx, table, 200*time.Millisecond, time.Minute, nil, func(context.Context) error { return nil }))
}

// R4-2: the lock follows the work, not the request. A client disconnect (the request context
// cancelled) while fn runs does not release the lock: a second caller waits until fn returns.
func TestWithTableLock_HeldUntilFnReturnsWhenRequestCancelled(t *testing.T) {
	repo := newTestRepo(openTestPool(t))
	table := uuid.NewString()
	reqCtx, cancel := context.WithCancel(context.Background())

	inFn := make(chan struct{})
	release := make(chan struct{})
	var firstDone atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = repo.WithTableLock(reqCtx, table, time.Second, time.Minute, nil, func(ctx context.Context) error {
			close(inFn)
			<-release
			firstDone.Store(true)
			return nil
		})
	}()
	<-inFn
	cancel()
	time.Sleep(300 * time.Millisecond) // database/sql would roll back a tx begun on reqCtx by now

	err := repo.WithTableLock(context.Background(), table, 200*time.Millisecond, time.Minute, nil, func(context.Context) error {
		t.Error("entered while the first holder was still inside fn")
		return nil
	})
	require.ErrorIs(t, err, ErrTableLockTimeout)

	close(release)
	wg.Wait()
	require.True(t, firstDone.Load())
	require.NoError(t, repo.WithTableLock(context.Background(), table, time.Second, time.Minute, nil, func(context.Context) error { return nil }),
		"released once fn returned")
}

// R4-2: the hold is bounded: fn runs with a deadline inside the lock's own, so the lock cannot
// be held forever by work that never returns, and fn's queries stop before the lock ends.
func TestWithTableLock_FnDeadlineInsideHold(t *testing.T) {
	repo := newTestRepo(openTestPool(t))
	var fnDeadline time.Time
	start := time.Now()
	require.NoError(t, repo.WithTableLock(context.Background(), uuid.NewString(), time.Second, 3*time.Second, nil, func(ctx context.Context) error {
		d, ok := ctx.Deadline()
		require.True(t, ok)
		fnDeadline = d
		return nil
	}))
	require.True(t, fnDeadline.Before(start.Add(3*time.Second)))
}

// R5-1: the caller's capacity slot is taken around each lock attempt and while the lock is
// held, and given back before sleeping between attempts, so a request waiting on a busy table
// holds no capacity. A slot refusal is returned as is.
func TestWithTableLock_SlotOnlyPerAttemptAndWhileHeld(t *testing.T) {
	repo := newTestRepo(openTestPool(t))
	table := uuid.NewString()

	entered := make(chan struct{})
	release := make(chan struct{})
	holderDone := make(chan error, 1)
	go func() {
		holderDone <- repo.WithTableLock(context.Background(), table, time.Second, time.Minute, nil, func(context.Context) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered

	var mu sync.Mutex
	held, takes := 0, 0
	secondTry := make(chan struct{})
	slot := func(context.Context) (func(), error) {
		mu.Lock()
		defer mu.Unlock()
		assert.Zero(t, held, "a slot is never kept between attempts")
		held++
		takes++
		if takes == 2 {
			close(secondTry)
		}
		return func() { mu.Lock(); held--; mu.Unlock() }, nil
	}
	waiterDone := make(chan error, 1)
	go func() {
		waiterDone <- repo.WithTableLock(context.Background(), table, 10*time.Second, time.Minute, slot, func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			assert.Equal(t, 1, held, "the slot is held while the lock is")
			return nil
		})
	}()
	<-secondTry // the waiter tried once, gave its slot back, slept and is trying again
	close(release)
	require.NoError(t, <-holderDone)
	require.NoError(t, <-waiterDone)
	mu.Lock()
	assert.Zero(t, held, "released at the end")
	mu.Unlock()

	busy := errors.New("no capacity")
	err := repo.WithTableLock(context.Background(), uuid.NewString(), time.Second, time.Minute,
		func(context.Context) (func(), error) { return nil, busy }, func(context.Context) error {
			t.Fatal("fn ran without a slot")
			return nil
		})
	require.ErrorIs(t, err, busy)
}
