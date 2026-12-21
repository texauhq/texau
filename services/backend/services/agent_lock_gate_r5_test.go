package services

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// R5-1, ported from the reviewer's TestR5_GateSlotsHeldByWaitersOnOneTable: token requests
// queued on one busy table do not take the capacity of the process, so a token request on
// another, idle table (another tenant's) still runs. The requests over the busy table's own
// queue are refused for that table only.
func TestAgentTableLock_BusyTableDoesNotBlockIdleTable(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	repo := anyTableRepo{data.NewPostgresRepositoryManager(db, clients.NewLogger(&entities.Config{LogLevel: "error"}), nil, nil)}
	// pool 8: 2 holders, 8 slot waiters, agentLockQueuePerTable per table
	s := &service{repo: repo, logger: quietLogger(), config: &entities.Config{DBMaxOpenConns: 8}}
	gate := s.lockGate()

	hot := uuid.NewString()
	release := make(chan struct{})
	entered := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // holder of the hot table, doing slow work
		defer wg.Done()
		_ = s.withAgentTableLock(agentCtx(), hot, "", func(context.Context) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	refused := make(chan error, 2*agentLockQueuePerTable)
	for i := 0; i < 2*agentLockQueuePerTable; i++ { // fill the hot table's queue, and more
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.withAgentTableLock(agentCtx(), hot, "", func(context.Context) error { return nil }); err != nil {
				refused <- err
			}
		}()
	}
	// Deterministic: wait until the requests over the queue (the holder counts in it) were
	// refused and the queue is full.
	for i := 0; i < agentLockQueuePerTable+1; i++ {
		assertBusy(t, <-refused)
	}
	require.Equal(t, agentLockQueuePerTable, gate.queued(hot))

	err = s.withAgentTableLock(agentCtx(), uuid.NewString(), "", func(context.Context) error { return nil })
	close(release)
	wg.Wait()
	assert.NoError(t, err, "an idle table is served while another table is saturated")
	close(refused)
	for err := range refused {
		assert.NoError(t, err, "queued requests on the hot table finish once it is free")
	}
}
