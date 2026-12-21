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

// registeredCrons runs registerSystemCrons and reports which crons it registered, read from
// the registration log lines. Register only adds the entry in memory, so no Redis is needed.
func registeredCrons(t *testing.T, features edition.Features) map[string]bool {
	t.Helper()
	base := logrus.New()
	base.SetOutput(io.Discard)
	hook := logtest.NewLocal(base)
	ps := &PeriodicScheduler{
		scheduler: asynq.NewScheduler(asynq.RedisClientOpt{Addr: "127.0.0.1:1"}, &asynq.SchedulerOpts{Location: time.UTC}),
		logger:    &clients.Logger{Logger: base},
		config:    &entities.Config{Features: features},
	}

	ps.registerSystemCrons(context.Background())

	got := map[string]bool{}
	for _, entry := range hook.AllEntries() {
		switch entry.Message {
		case "Seat sync cron registered":
			got["billing:seat_sync"] = true
		case "CRM sync poll cron registered":
			got[TypeCRMSyncPoll] = true
		case "Billing enforcement cron registered":
			got[entry.Data["task_type"].(string)] = true
		}
	}
	return got
}

func TestRegisterSystemCrons_CRMSyncPollInEveryEdition(t *testing.T) {
	assert.True(t, registeredCrons(t, edition.Defaults(edition.Hosted))[TypeCRMSyncPoll])
	assert.True(t, registeredCrons(t, edition.Defaults(edition.OSS))[TypeCRMSyncPoll])
}
