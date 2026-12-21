package services

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestAgentLockGateSize(t *testing.T) {
	for _, c := range []struct {
		pool, override, holders, waiters int
	}{
		{50, 0, 12, 48}, {8, 0, 2, 8}, {3, 0, 1, 4}, {0, 0, 12, 48}, {50, 5, 5, 20},
	} {
		h, w := agentLockGateSize(&entities.Config{DBMaxOpenConns: c.pool, AgentTableLockMaxHolders: c.override})
		assert.Equal(t, c.holders, h, "%+v", c)
		assert.Equal(t, c.waiters, w, "%+v", c)
	}
	h, _ := agentLockGateSize(nil)
	assert.Equal(t, 12, h, "no config: the default pool of 50")
}

// R4-1 (a): at most `holders` table locks are held per process; at most `waiters` requests
// wait for a slot; beyond that a request is refused at once; a waiter whose budget runs out is
// refused. Refusals are 503 agent_busy with Retry-After.
func TestAgentLockGate_BoundsHoldersAndWaiters(t *testing.T) {
	g := newAgentLockGate(1, 2)
	release, err := g.acquire(context.Background(), time.Now().Add(time.Second))
	require.NoError(t, err)

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := g.acquire(context.Background(), time.Now().Add(5*time.Second))
			if err == nil {
				r()
			}
			results <- err
		}()
	}
	require.Eventually(t, func() bool { return g.waiting.Load() == 2 }, 10*time.Second, time.Millisecond)

	start := time.Now()
	_, err = g.acquire(context.Background(), time.Now().Add(5*time.Second))
	assertCapacityBusy(t, err)
	assert.Less(t, time.Since(start), 100*time.Millisecond, "over the waiter cap: refused at once")

	release()
	wg.Wait()
	close(results)
	for err := range results {
		assert.NoError(t, err, "queued waiters get the slot in turn")
	}

	hold, err := g.acquire(context.Background(), time.Now().Add(time.Second))
	require.NoError(t, err)
	_, err = g.acquire(context.Background(), time.Now().Add(50*time.Millisecond))
	assertCapacityBusy(t, err)
	hold()
}

// assertCapacityBusy checks the 503 for this process's lock capacity (not one table).
func assertCapacityBusy(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Equal(t, "agent_busy", code)
}

func assertBusy(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	status, code := agentDomainErr(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Equal(t, "agent_table_busy", code)
}

// anyTableRepo treats every table id as a table of the caller's workspace.
type anyTableRepo struct{ data.RepositoryManager }

func (anyTableRepo) GetTableByID(_ context.Context, id, ws string) (*models.TableInstance, error) {
	return &models.TableInstance{ID: id, WorkspaceID: ws}, nil
}

// R4-1 against Postgres, ported from the reviewer's pool-exhaustion test: as many token
// writers as the pool has connections, each on its own table and each needing a query inside
// the lock. Before the gate every holder pinned a connection and starved its own query (and
// every session). Now the writers finish, and session queries keep getting connections while
// the token writers are saturated.
func TestAgentTableLock_DoesNotStarveThePool(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	const pool = 4
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	repo := anyTableRepo{data.NewPostgresRepositoryManager(db, clients.NewLogger(&entities.Config{LogLevel: "error"}), nil, nil)}
	s := &service{repo: repo, logger: quietLogger(), config: &entities.Config{DBMaxOpenConns: pool}}

	stop := make(chan struct{})
	var sessionOK, sessionFail atomic.Int32
	var sessions sync.WaitGroup
	for i := 0; i < 2; i++ {
		sessions.Add(1)
		go func() {
			defer sessions.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				var n int
				if err := db.WithContext(ctx).Raw("SELECT 1").Scan(&n).Error; err != nil {
					sessionFail.Add(1)
				} else {
					sessionOK.Add(1)
				}
				cancel()
				time.Sleep(10 * time.Millisecond)
			}
		}()
	}

	var writers sync.WaitGroup
	errs := make(chan error, 2*pool)
	for i := 0; i < 2*pool; i++ {
		writers.Add(1)
		go func() {
			defer writers.Done()
			ctx, cancel := context.WithTimeout(agentCtx(), 10*time.Second)
			defer cancel()
			errs <- s.withAgentTableLock(ctx, uuid.NewString(), "", func(ctx context.Context) error {
				var n int
				if err := db.WithContext(ctx).Raw("SELECT pg_sleep(0.1), 1").Row().Scan(new(interface{}), &n); err != nil {
					return err
				}
				return nil
			})
		}()
	}
	writers.Wait()
	close(stop)
	sessions.Wait()
	close(errs)
	var done int
	for err := range errs {
		if err == nil {
			done++
		}
		var busy bool
		if err != nil {
			status, code := agentDomainErr(t, err)
			busy = status == http.StatusServiceUnavailable && (code == "agent_table_busy" || code == "agent_busy")
		}
		assert.True(t, err == nil || busy, "a token writer failed with %v", err)
		assert.False(t, errors.Is(err, context.DeadlineExceeded))
	}
	assert.Positive(t, done, "token writers finish instead of starving")
	assert.Zero(t, sessionFail.Load(), "sessions always got a connection")
	assert.Positive(t, sessionOK.Load())
}
