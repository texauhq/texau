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

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func updateCheckRegistered(t *testing.T, cfg *entities.Config) bool {
	t.Helper()
	base := logrus.New()
	base.SetOutput(io.Discard)
	hook := logtest.NewLocal(base)
	ps := &PeriodicScheduler{
		scheduler: asynq.NewScheduler(asynq.RedisClientOpt{Addr: "127.0.0.1:1"}, &asynq.SchedulerOpts{Location: time.UTC}),
		logger:    &clients.Logger{Logger: base},
		config:    cfg,
	}
	ps.registerUpdateCheckCron(context.Background())
	for _, e := range hook.AllEntries() {
		if e.Message == "Update check cron registered" {
			return true
		}
	}
	return false
}

func TestUpdateCheckCron_RegisteredOnlyWhenSelfHostAndEnabled(t *testing.T) {
	oss := edition.Defaults(edition.OSS)
	hosted := edition.Defaults(edition.Hosted)

	assert.True(t, updateCheckRegistered(t, &entities.Config{Features: oss, UpdateCheckEnabled: true, UpdateCheckRepo: "owner/name"}))
	assert.False(t, updateCheckRegistered(t, &entities.Config{Features: oss, UpdateCheckEnabled: true}), "no release repository")
	assert.False(t, updateCheckRegistered(t, &entities.Config{Features: oss, UpdateCheckEnabled: false, UpdateCheckRepo: "owner/name"}), "switched off")
	assert.False(t, updateCheckRegistered(t, &entities.Config{Features: hosted, UpdateCheckEnabled: true, UpdateCheckRepo: "owner/name"}), "billing on")
}
