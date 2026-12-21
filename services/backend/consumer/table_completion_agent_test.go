package consumer

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// R4-m8: completion audit rows for a run a personal access token caused carry the grant id
// (from the payload) and source agent; other runs' rows are unchanged.
func TestTableCompletionAudit_CarriesAgentGrant(t *testing.T) {
	for _, tc := range []struct {
		name, grant string
		write       func(c *TableCompletionConsumer, ctx context.Context, p events.TableRunCompletionPayload) error
		wantSource  models.AuditSource
	}{
		{"table ran, token", "grant-1", (*TableCompletionConsumer).createTableRanAuditLog, models.AuditSourceAgent},
		{"table ran, session", "", (*TableCompletionConsumer).createTableRanAuditLog, models.AuditSourceSystem},
		{"scheduled failed, token", "grant-1", (*TableCompletionConsumer).createScheduledJobFailedAuditLog, models.AuditSourceScheduledJob},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := datamocks.NewRepositoryManager(t)
			var got models.AuditLog
			repo.On("CreateAuditLog", mock.Anything, mock.Anything).Run(func(a mock.Arguments) { got = a.Get(1).(models.AuditLog) }).Return(nil).Once()
			c := NewTableCompletionConsumer(nil, repo, clients.NewLogger(&entities.Config{LogLevel: "error"}))
			p := events.TableRunCompletionPayload{JobID: "j1", TableInstanceID: "t1", Status: "failed", AgentGrantID: tc.grant}
			require.NoError(t, tc.write(c, context.Background(), p))
			require.NotNil(t, got.Source)
			assert.Equal(t, tc.wantSource, *got.Source)
			details := detailsMap(t, got.Details)
			if tc.grant == "" {
				assert.NotContains(t, details, "agentGrantId")
			} else {
				assert.Equal(t, tc.grant, details["agentGrantId"])
			}
		})
	}
}

func detailsMap(t *testing.T, d interface{}) map[string]interface{} {
	t.Helper()
	switch v := d.(type) {
	case map[string]interface{}:
		return v
	case *map[string]interface{}:
		return *v
	}
	t.Fatalf("unexpected details type %T", d)
	return nil
}

// R4-m8: every audit row the completion consumer writes goes through withAgentGrant. The other
// consumers' audit rows (credit thresholds, CSV exports) are never caused by a token: tokens
// cannot start exports, and thresholds are workspace events.
func TestTableCompletionAudit_AllWritesStamped(t *testing.T) {
	src, err := os.ReadFile("table_completion_consumer.go")
	require.NoError(t, err)
	n := 0
	for i, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, ".CreateAuditLog(") {
			n++
			assert.Contains(t, line, "withAgentGrant(", "table_completion_consumer.go:%d", i+1)
		}
	}
	assert.Positive(t, n)
}
