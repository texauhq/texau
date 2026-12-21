package mcpbridge

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// m4-6: a write tool waits for the local rate limit on every call it makes, so the limit can
// never stop it between its writes (add_rows creating rows, then failing to write their
// values). Swept over every number of tokens left when the call starts.
func TestWriteToolsWaitForTheLocalLimitInsteadOfStoppingHalfway(t *testing.T) {
	for left := 0; left <= 3; left++ {
		h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 1}, true, fakeapi.WorkspaceID, allowAutoRun)
		tableID, cols := h.newTable(t)
		addPaidAutoRun(h, tableID, cols["Domain"])
		h.setLimiter(rate.NewLimiter(rate.Every(5*time.Millisecond), 3))
		for i := 0; i < 3-left; i++ {
			_ = h.client.limiter.Allow()
		}
		before := h.fake.TableRowCount(tableID)
		res := h.ok(t, "add_rows", map[string]any{
			"table_id": tableID, "rows": []any{map[string]any{cols["Domain"]: "x.example"}}, "allow_auto_run": true,
		})
		assert.Equal(t, true, res["valuesWritten"], "tokens left: %d", left)
		assert.Equal(t, before+1, h.fake.TableRowCount(tableID))

		rowID := h.fake.TableRowIDs(tableID)[0]
		h.setLimiter(rate.NewLimiter(rate.Every(5*time.Millisecond), 1))
		_ = h.client.limiter.Allow()
		h.ok(t, "update_cells", map[string]any{"table_id": tableID, "allow_auto_run": true, "edits": []any{
			map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "y.example"},
		}})
	}
}
