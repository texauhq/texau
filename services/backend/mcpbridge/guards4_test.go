package mcpbridge

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// m4-11: guards on money, data and files on branches the fourth review found untested.

// A person turns a paid auto-run on during an import: the next batch is checked again and
// refused before it writes.
func TestImportRecheckRefusesAutoRunTurnedOnMidImport(t *testing.T) {
	var tableID, domain string
	h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 1, AfterCellsBulk: func(f *fakeapi.Fake, n int) {
		if n == 1 {
			f.AddColumn(tableID, responses.ColumnResponse{
				ID: paidTriggerID, DisplayName: "Company", ColumnType: "processor", DataType: "json",
				ActionID: strPtr(fakeapi.ActionCompanyProfile),
				ProcessorConfig: map[string]any{
					"action_id":      fakeapi.ActionCompanyProfile,
					"input_mapping":  map[string]any{"company_domain": domain},
					"output_mapping": map[string]any{"company_name": true},
					"run_settings":   map[string]any{"auto_trigger": true, "depends_on": []any{domain}},
				},
			})
		}
	}}, true, fakeapi.WorkspaceID)
	var cols map[string]string
	tableID, cols = h.newTable(t)
	domain = cols["Domain"]
	path := writeCSV(t, "recheck.csv", csvRows(importBatchRows+3))
	res := roundTrip(t, h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "auto_run_refused"))
	assert.Equal(t, float64(importBatchRows), res["imported"])
	assert.Equal(t, importBatchRows, h.fake.TableRowCount(tableID), "the second batch wrote nothing")
}

// update_cells: a PATCH refused after the auto-run was reserved gives the reservation back.
func TestUpdateCellsRefusedPatchReleasesTheReservation(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{EstimateCredits: 2, FailRequest: failNth(http.MethodPatch, "/cells/bulk", 2, http.StatusUnprocessableEntity)},
		true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, cols := h.newTable(t)
	rowID := addPlainRow(t, h, tableID, cols)
	addPaidAutoRun(h, tableID, cols["Domain"])
	h.fails(t, "update_cells", map[string]any{"table_id": tableID, "allow_auto_run": true, "edits": []any{
		map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "x.example"},
	}}, "upstream_error")
	credits, runs := budgetUsed(t, h)
	assert.Zero(t, credits)
	assert.Zero(t, runs)
}

// add_column reads the table before the schedule gate; when it cannot, nothing is created.
func TestAddColumnTableReadFailureCreatesNothing(t *testing.T) {
	h2 := newFakeHarness(t, fakeapi.Options{FailRequest: func(m, p string) int {
		if m == http.MethodGet && strings.HasSuffix(p, "/tables/"+fakeapi.TableID) {
			return http.StatusInternalServerError
		}
		return 0
	}}, true, fakeapi.WorkspaceID)
	before := len(h2.fake.ColumnCreates())
	h2.fails(t, "add_column", map[string]any{"table_id": fakeapi.TableID, "name": "X", "kind": "text"}, "upstream_error")
	assert.Len(t, h2.fake.ColumnCreates(), before)
}

// add_rows: POST /rows refused creates nothing and leaves the budget alone; a server that
// creates fewer rows than asked is reported with the ids it did create and no values written.
func TestAddRowsCreateFailuresAreReportedExactly(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{FailRequest: failNth(http.MethodPost, "/rows", 1, http.StatusUnprocessableEntity)}, true, fakeapi.WorkspaceID)
	h.fails(t, "add_rows", map[string]any{"table_id": fakeapi.TableID, "rows": []any{map[string]any{fakeapi.ColName: "Eve"}}}, "upstream_error")

	short := newFakeHarness(t, fakeapi.Options{ShortRows: 1}, true, fakeapi.WorkspaceID)
	tableID, cols := short.newTable(t)
	res := roundTrip(t, short.fails(t, "add_rows", map[string]any{"table_id": tableID, "rows": []any{
		map[string]any{cols["Domain"]: "a.example"}, map[string]any{cols["Domain"]: "b.example"},
	}}, "upstream_error"))
	assert.Equal(t, false, res["valuesWritten"])
	assert.Len(t, res["rowIds"], 1)
	assert.Contains(t, res["message"], "requested 2 row(s) but the server created 1 empty row(s)")
}

// import_rows: a server that creates fewer rows than asked stops the import with the ids it
// did create, so the agent can clean them up.
func TestImportShortRowCountStops(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{ShortRows: 1}, true, fakeapi.WorkspaceID)
	tableID, _ := h.newTable(t)
	path := writeCSV(t, "short.csv", csvRows(3))
	res := roundTrip(t, h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "upstream_error"))
	assert.Equal(t, float64(0), res["imported"])
	assert.Equal(t, float64(2), res["emptyRowsCreated"])
	assert.Len(t, res["emptyRowIds"], 2)
	assert.Contains(t, res["message"], "asked for 3 rows, the server created 2")
}

// auto_run on an output column puts run_settings in its output config and checks the column
// as it will be; turning auto-run off on a column with no run_settings writes one.
func TestUpdateColumnAutoRunEdgeCases(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, _ := h.newTable(t)
	h.fake.AddColumn(tableID, responses.ColumnResponse{ID: "e0000000-0000-4000-8000-000000000001", DisplayName: "Out", ColumnType: "out",
		ActionID: strPtr(fakeapi.ActionCompanyProfile), OutConfig: map[string]any{"type": "CRM"}})
	h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": "e0000000-0000-4000-8000-000000000001", "auto_run": true})
	last := h.fake.ColumnUpdates()[len(h.fake.ColumnUpdates())-1]
	assert.Equal(t, true, last.OutConfig["run_settings"].(map[string]any)["auto_trigger"])

	h.fake.AddColumn(tableID, responses.ColumnResponse{ID: "e0000000-0000-4000-8000-000000000002", DisplayName: "F", ColumnType: "derived",
		DerivedConfig: map[string]any{"formula": "1"}})
	res := roundTrip(t, h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": "e0000000-0000-4000-8000-000000000002", "auto_run": false}))
	assert.Equal(t, false, res["column"].(map[string]any)["autoRun"])
	upd := h.fake.ColumnUpdates()
	require.NotEmpty(t, upd)
	rs := upd[len(upd)-1].DerivedConfig["run_settings"].(map[string]any)
	assert.Equal(t, false, rs["auto_trigger"])

	// A leftover run settings key in another letter case is reported.
	h.fake.AddColumn(tableID, responses.ColumnResponse{ID: "e0000000-0000-4000-8000-000000000003", DisplayName: "G", ColumnType: "derived",
		DerivedConfig: map[string]any{"formula": "1", "run_settings": map[string]any{"auto_trigger": true}, "Run_Settings": map[string]any{"auto_trigger": true}}})
	res = roundTrip(t, h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": "e0000000-0000-4000-8000-000000000003", "auto_run": false}))
	assert.Contains(t, strings.Join(toStrings(res["notes"]), " "), "another letter case")
}

func toStrings(v any) []string {
	var out []string
	for _, item := range v.([]any) {
		out = append(out, item.(string))
	}
	return out
}
