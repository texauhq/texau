package notifsse

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

func TestSSEManager_LastEventIDReplay_EnforcesWorkspaceIsolation(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mgr := sse.NewSSEManager(logger)

	mkEvent := func(tableID string, rowVer int, val string) *sse.TableDataEvent {
		raw, _ := json.Marshal(val)
		return &sse.TableDataEvent{
			EventType: "cell_updated",
			TableID:   tableID,
			RowIDs:    []string{"row-1"},
			Cells: []events.CellChange{
				{RowID: "row-1", ColumnID: "col-1", RowVersion: rowVer, Value: raw},
			},
		}
	}

	mgr.BroadcastWorkspace("table-1", "ws-a", mkEvent("table-1", 50, "v50"))
	mgr.BroadcastWorkspace("table-1", "ws-a", mkEvent("table-1", 2, "v2-rowB"))
	mgr.BroadcastWorkspace("table-1", "ws-b", mkEvent("table-1", 99, "secret-ws-b"))
	mgr.BroadcastWorkspace("table-1", "ws-a", mkEvent("table-1", 3, "v3-rowB"))

	// Replaying ws-a from Last-Event-ID "1" must return only ws-a events 2 and 4
	// (monotonic per-table sequence ensures rowVersion 2 is not dropped after rowVersion 50).
	replayed := mgr.ReplayEvents("table-1", "ws-a", "1")
	require.Len(t, replayed, 2)
	assert.Contains(t, string(replayed[0]), "id: 2\n")
	assert.Contains(t, string(replayed[0]), "v2-rowB")
	assert.NotContains(t, string(replayed[0]), "secret-ws-b")
	assert.Contains(t, string(replayed[1]), "id: 4\n")
	assert.Contains(t, string(replayed[1]), "v3-rowB")

	// Replaying from ws-c or empty workspace must return 0 events (never leak cross-workspace events).
	assert.Empty(t, mgr.ReplayEvents("table-1", "ws-c", "1"))
	assert.Empty(t, mgr.ReplayEvents("table-1", "", "1"))
}
