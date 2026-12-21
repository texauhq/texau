package scheduler

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func cellHistoryPruneRegistered(t *testing.T, cfg *entities.Config) bool {
	t.Helper()
	base := logrus.New()
	base.SetOutput(io.Discard)
	hook := logtest.NewLocal(base)
	ps := &PeriodicScheduler{
		scheduler: asynq.NewScheduler(asynq.RedisClientOpt{Addr: "127.0.0.1:1"}, &asynq.SchedulerOpts{Location: time.UTC}),
		logger:    &clients.Logger{Logger: base},
		config:    cfg,
	}
	ps.registerCellHistoryPruneCron(context.Background())
	for _, e := range hook.AllEntries() {
		if e.Message == "Cell history prune cron registered" {
			return true
		}
	}
	return false
}

func TestCellHistoryPruneCron_RegisteredOnlyWithRetention(t *testing.T) {
	assert.True(t, cellHistoryPruneRegistered(t, &entities.Config{CellHistoryRetentionDays: 90}))
	assert.False(t, cellHistoryPruneRegistered(t, &entities.Config{CellHistoryRetentionDays: 0}), "0 keeps everything")
}
