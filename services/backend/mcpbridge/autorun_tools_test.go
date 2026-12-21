package mcpbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

const hookColumnID = "a1000000-0000-4000-8000-0000000000f1"

// Writing Score makes the backend auto-run Score and every later column, so once an HTTP column
// sits after it, update_cells and add_rows must refuse before writing anything.
func TestWritesThatWouldAutoRunUnsafeColumnsAreRefused(t *testing.T) {
	// The seeded system AI column is refused on its own (hidden settings); without it, the HTTP
	// column is what refuses the write.
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowSideEffects)
	h.fake.RemoveColumn(fakeapi.TableID, fakeapi.ColSummary)
	h.fake.AddColumn(fakeapi.TableID, responses.ColumnResponse{
		ID: hookColumnID, DisplayName: "Hook", ColumnType: "processor", DataType: "json", ColumnOrder: 20,
		ProcessorConfig: map[string]any{
			"http_endpoint": map[string]any{"url": "https://hooks.example.com"},
			"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{fakeapi.ColScore}},
		},
	})
	before := h.fake.RowCount()

	res := h.fails(t, "update_cells", map[string]any{
		"table_id": fakeapi.TableID,
		"edits":    []any{map[string]any{"row_id": fakeapi.Row1, "column_id": fakeapi.ColScore, "value": 3}},
	}, "http_column_refused")
	assert.Contains(t, res["message"], hookColumnID)
	assert.Nil(t, h.fake.CellValue(fakeapi.Row1, fakeapi.ColScore))

	h.fails(t, "add_rows", map[string]any{
		"table_id": fakeapi.TableID,
		"rows":     []any{map[string]any{fakeapi.ColScore: 3}},
	}, "http_column_refused")
	assert.Equal(t, before, h.fake.RowCount(), "no row may be created before the refusal")

	h.ok(t, "update_cells", map[string]any{
		"table_id": fakeapi.TableID,
		"edits":    []any{map[string]any{"row_id": fakeapi.Row1, "column_id": fakeapi.ColDomain, "value": "x.example"}},
	})
	h.ok(t, "add_rows", map[string]any{
		"table_id": fakeapi.TableID,
		"rows":     []any{map[string]any{fakeapi.ColName: "New lead"}},
	})
}

// Score's auto-run reaches the Company datasource column, which the estimate cannot price, so
// even with every opt-in the write is refused before anything is written.
func TestCellWritesWhoseAutoRunIsUnpricedAreRefused(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowSideEffects, allowAutoRun)
	h.fake.RemoveColumn(fakeapi.TableID, fakeapi.ColSummary) // refused on its own: hidden settings
	h.fails(t, "update_cells", map[string]any{
		"table_id":       fakeapi.TableID,
		"edits":          []any{map[string]any{"row_id": fakeapi.Row1, "column_id": fakeapi.ColScore, "value": 3}},
		"allow_auto_run": true,
	}, "unpriced_columns")
	assert.Nil(t, h.fake.CellValue(fakeapi.Row1, fakeapi.ColScore))
}
