package mcpbridge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// Guards that protect money, data or files, on the branches the third review found untested.

func strp(s string) *string { return &s }

// The estimate prices auto-run downstream columns starting at the target's place in the
// server's column list. A reached column before it is unpriced unless its waterfall group is
// priced at or after the target; the providers of a waterfall parent that is not derived are
// unpriced.
func TestPlanRunColumnsUnpricedBranches(t *testing.T) {
	auto := map[string]any{"run_settings": map[string]any{"auto_trigger": true}}
	const (
		target = "c0000000-0000-4000-8000-000000000001"
		early  = "c0000000-0000-4000-8000-000000000002"
		parent = "c0000000-0000-4000-8000-000000000003"
		provA  = "c0000000-0000-4000-8000-000000000004"
	)
	t.Run("reached column listed before the target is priced in DAG mode", func(t *testing.T) {
		cols := []responses.ColumnResponse{
			// Listed before target, but depends on target with auto_trigger=true.
			{ID: early, ColumnType: "processor", ColumnOrder: 6, ProcessorConfig: map[string]any{"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{target}}}},
			{ID: target, ColumnType: "processor", ColumnOrder: 5, ProcessorConfig: auto},
		}
		plan, err := planRunColumns(cols, []string{target})
		require.NoError(t, err)
		assert.Equal(t, []string{target, early}, plan.columnIDs)
		assert.Empty(t, plan.unpricedIDs)
	})
	t.Run("provider listed before the target, its group priced after it", func(t *testing.T) {
		g := "g1"
		cols := []responses.ColumnResponse{
			{ID: provA, ColumnType: "datasource", ColumnOrder: 8, WaterfallGroupID: &g, ParentColumnID: strp(parent)},
			{ID: target, ColumnType: "processor", ColumnOrder: 5, ProcessorConfig: auto},
			{ID: parent, ColumnType: "derived", ColumnOrder: 7, WaterfallGroupID: &g, DerivedConfig: map[string]any{"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{target}}}},
		}
		plan, err := planRunColumns(cols, []string{target})
		require.NoError(t, err)
		// The provider is a datasource: the estimate skips those, so it stays unpriced on that
		// ground, even when listed before the target.
		assert.Equal(t, []string{provA}, plan.unpricedIDs)
	})
	t.Run("providers of a waterfall parent that is not derived", func(t *testing.T) {
		g := "g2"
		cols := []responses.ColumnResponse{
			{ID: parent, ColumnType: "processor", ColumnOrder: 1, WaterfallGroupID: &g},
			{ID: provA, ColumnType: "processor", ColumnOrder: 2, WaterfallGroupID: &g, ParentColumnID: strp(parent)},
		}
		plan, err := planRunColumns(cols, []string{parent})
		require.NoError(t, err)
		assert.Equal(t, []string{provA}, plan.unpricedIDs)
		cols[0].ColumnType = "derived"
		plan, err = planRunColumns(cols, []string{parent})
		require.NoError(t, err)
		assert.Empty(t, plan.unpricedIDs, "a derived parent is priced with its group")
	})
	t.Run("unknown column", func(t *testing.T) {
		_, err := planRunColumns(nil, []string{target})
		requireErrCode(t, err, "invalid_arguments")
	})
}

// run_settings that cannot be read count as auto-run on.
func TestUnreadableRunSettingsCountAsAutoRun(t *testing.T) {
	for _, rs := range []any{"on", 1.0, []any{true}} {
		col := responses.ColumnResponse{ColumnType: "processor", ProcessorConfig: map[string]any{"run_settings": rs}}
		assert.True(t, columnAutoTriggers(col), "%v", rs)
	}
	off := responses.ColumnResponse{ColumnType: "processor", ProcessorConfig: map[string]any{"run_settings": map[string]any{"auto_trigger": false}}}
	assert.False(t, columnAutoTriggers(off))
}

func requireErrCode(t *testing.T, err error, code string) {
	t.Helper()
	var te *ToolError
	require.ErrorAs(t, err, &te)
	assert.Equal(t, code, te.Code)
}

// run_table starts nothing and keeps the session budget when a read it depends on fails.
func TestRunStopsBeforeSpendingWhenAReadFails(t *testing.T) {
	cases := map[string]func(string, string) int{
		"table read":  failNth(http.MethodGet, "/api/v1/tables/"+fakeapi.TableID, 1, http.StatusInternalServerError),
		"active jobs": failNth(http.MethodGet, "/jobs/active", 1, http.StatusInternalServerError),
		// The first GET /workspaces is the run's own organization lookup (step 5), after the
		// estimate: the estimate must not be followed by a start.
		"organization": func(m, p string) int {
			if m == http.MethodGet && p == "/api/v1/workspaces" {
				return http.StatusInternalServerError
			}
			return 0
		},
	}
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			h := newFakeHarness(t, fakeapi.Options{FailRequest: fail}, true, fakeapi.WorkspaceID)
			h.fails(t, "run_table", map[string]any{"table_id": fakeapi.TableID, "column_ids": []string{fakeapi.ColEnrich},
				"row_limit": 1, "max_credits": 5}, "upstream_error")
			assert.Empty(t, h.fake.Runs())
			assert.Equal(t, 0, h.client.budget.summary()["runsUsed"])
		})
	}
}

// The run arguments are checked before anything is read.
func TestRunArgumentLimits(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	many := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("c0000000-0000-4000-8000-%012d", i)
		}
		return out
	}
	base := func(extra map[string]any) map[string]any {
		args := map[string]any{"table_id": fakeapi.TableID, "column_ids": []string{fakeapi.ColScore}, "max_credits": 5}
		for k, v := range extra {
			args[k] = v
		}
		if _, ok := args["row_ids"]; !ok {
			if _, ok := args["row_limit"]; !ok {
				args["row_limit"] = 1
			}
		}
		return args
	}
	for name, args := range map[string]map[string]any{
		"max_credits zero":     base(map[string]any{"max_credits": 0}),
		"max_credits negative": base(map[string]any{"max_credits": -1}),
		"row_limit too large":  base(map[string]any{"row_limit": maxRunRowLimit + 1}),
		"too many columns":     base(map[string]any{"column_ids": many(maxRunColumnIDs + 1)}),
		"no columns":           base(map[string]any{"column_ids": []string{}}),
		"bad column id":        base(map[string]any{"column_ids": []string{"x"}}),
		"too many row ids":     base(map[string]any{"row_ids": many(maxRunRowIDs + 1)}),
		"bad row id":           base(map[string]any{"row_ids": []string{"x"}}),
	} {
		t.Run(name, func(t *testing.T) { h.fails(t, "run_table", args, "invalid_arguments") })
	}
	assert.Empty(t, h.fake.Runs())
	assert.Empty(t, h.fake.Estimates())
}

func newBareClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	store := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	require.NoError(t, store.Save("tok", srv.URL+"/api/v1"))
	c := NewClient(Config{APIURL: srv.URL + "/api/v1", WorkspaceID: "ws"}, store, nil)
	c.limiter.SetLimit(1e9)
	c.limiter.SetBurst(1000)
	return c
}

// The classifier fails closed on every action lookup it cannot finish, and caches only real
// answers: an invalid id or an unknown action is refused, an error is returned (nothing runs).
func TestGuardActionLookupBranches(t *testing.T) {
	t.Run("invalid action id is refused without a request", func(t *testing.T) {
		var calls atomic.Int32
		c := newBareClient(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
		v, err := newColumnGuard(Config{}, c, "ws").action(t.Context(), "not-a-uuid")
		require.NoError(t, err)
		assert.Equal(t, riskRefused, v.risk)
		assert.Zero(t, calls.Load())
	})
	t.Run("unknown action is refused, not shared", func(t *testing.T) {
		c := newBareClient(t, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		})
		v, err := newColumnGuard(Config{}, c, "ws").action(t.Context(), safeActionID)
		require.NoError(t, err)
		assert.Equal(t, riskRefused, v.risk)
		_, shared := c.cachedActionVerdict("ws/" + strings.ToLower(safeActionID))
		assert.False(t, shared, "a 404 is not put in the shared cache")
	})
	t.Run("the catalog list fails", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{FailRequest: func(m, p string) int {
			if m == http.MethodGet && p == "/api/v1/actions" {
				return http.StatusInternalServerError
			}
			return 0
		}}, false, fakeapi.WorkspaceID)
		g := newColumnGuard(h.cfg, h.client, fakeapi.WorkspaceID)
		_, err := g.action(t.Context(), fakeapi.ActionCompanyProfile)
		require.Error(t, err)
		col := responses.ColumnResponse{ID: "c1", ColumnType: "processor", ActionID: strp(fakeapi.ActionEmailFinder),
			ProcessorConfig: map[string]any{"action_id": fakeapi.ActionEmailFinder}}
		_, err = g.column(t.Context(), col)
		require.Error(t, err, "a processor column whose action cannot be checked is not judged")
	})
}

// An AI column's camelCase promptConfig and a use_web_search that is not a boolean only add
// risk.
func TestAIVerdictReadsEverySpellingAndFailsClosed(t *testing.T) {
	g := keyGuard()
	check := func(cfg map[string]any, want columnRisk) {
		t.Helper()
		v, err := g.column(t.Context(), responses.ColumnResponse{ID: "c1", ColumnType: "processor", ProcessorConfig: cfg})
		require.NoError(t, err)
		assert.Equal(t, want, v.risk, v.reason)
	}
	safe := map[string]any{"use_web_search": false}
	check(map[string]any{"prompt_id": "p", "source": "user", "prompt_config": safe}, riskSafe)
	check(map[string]any{"prompt_id": "p", "source": "user", "prompt_config": safe,
		"promptConfig": map[string]any{"use_web_search": true}}, riskSideEffect)
	check(map[string]any{"prompt_id": "p", "source": "user", "prompt_config": safe,
		"promptConfig": safe}, riskSafe)
	check(map[string]any{"prompt_id": "p", "source": "user", "prompt_config": map[string]any{"use_web_search": "yes"}}, riskSideEffect)
	check(map[string]any{"prompt_id": "p", "source": "user", "prompt_config": map[string]any{"use_web_search": nil}}, riskSafe)
}

// The schedule flags are read from up to five pages of the workbook's table list; a table not
// found there is "could not tell", which the scheduled-table gate treats as scheduled.
func TestTableScheduleReadsPagesAndGivesUpAsUnknown(t *testing.T) {
	const tableID = "e0000000-0000-4000-8000-000000000001"
	serve := func(found int, scheduled bool) (*Client, *atomic.Int32) {
		var pages atomic.Int32
		c := newBareClient(t, func(w http.ResponseWriter, r *http.Request) {
			page := int(pages.Add(1))
			body := workspaceTablesBody{Pagination: responses.PaginationResponse{Total: 10000}}
			body.Data = []responses.TableResponse{{ID: fmt.Sprintf("e0000000-0000-4000-8000-%012d", 100+page)}}
			if page == found {
				body.Data = append(body.Data, responses.TableResponse{ID: tableID, HasScheduler: scheduled})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(body)
		})
		return c, &pages
	}
	c, pages := serve(2, true)
	assert.Equal(t, scheduleOn, tableSchedule(t.Context(), c, "ws", responses.TableResponse{ID: tableID}))
	assert.EqualValues(t, 2, pages.Load())

	c, _ = serve(3, false)
	assert.Equal(t, scheduleNone, tableSchedule(t.Context(), c, "ws", responses.TableResponse{ID: tableID}))

	c, pages = serve(0, false)
	assert.Equal(t, scheduleUnknown, tableSchedule(t.Context(), c, "ws", responses.TableResponse{ID: tableID}))
	assert.EqualValues(t, tableListPages, pages.Load(), "gives up after the page limit")
}

// import_rows reports what landed when a batch's row create fails, and when pricing the
// batch's auto-run fails after its rows were created.
func TestImportRowsFailuresMidImport(t *testing.T) {
	t.Run("row create fails on the third batch", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{FailRequest: failNth(http.MethodPost, "/rows", 3, http.StatusUnprocessableEntity)}, true, fakeapi.WorkspaceID)
		tableID, _ := h.newTable(t)
		// The new table has no rows, so POST /rows number 3 is batch 3 of 1000+1000+500.
		res := roundTrip(t, h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "mid.csv", csvRows(2500))}, "upstream_error"))
		assert.EqualValues(t, 2000, res["imported"])
		assert.EqualValues(t, 0, res["emptyRowsCreated"])
		assert.EqualValues(t, 2000, res["resumeSkipRows"])
	})
	t.Run("pricing fails after the rows were created", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{FailEstimate: true}, true, fakeapi.WorkspaceID, allowAutoRun)
		tableID, cols := h.newTable(t)
		addPaidAutoRun(h, tableID, cols["Domain"])
		res := roundTrip(t, h.fails(t, "import_rows", map[string]any{"table_id": tableID, "allow_auto_run": true,
			"path": writeCSV(t, "price.csv", "Domain\na.example\n")}, "upstream_error"))
		assert.EqualValues(t, 0, res["imported"])
		assert.EqualValues(t, 1, res["emptyRowsCreated"], "the created rows are named, nothing ran")
		assert.Empty(t, h.fake.Runs())
		assert.Equal(t, 0, h.client.budget.summary()["runsUsed"])
	})
}

// An import folder that has gone away is reported, not followed.
func TestImportFolderThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	gone := filepath.Join(dir, "imports")
	require.NoError(t, os.Mkdir(gone, 0o700))
	require.NoError(t, os.Remove(gone))
	_, _, err := resolveImportPathRoot(gone, "a.csv")
	requireErrCode(t, err, "invalid_arguments")
	assert.Contains(t, err.Error(), "cannot be read")
}

// A write whose answer is cut off by the size limit was taken by the server: its outcome is
// unknown, not a failure that invites a repeat. A read with the same answer is a plain error.
func TestOversizedAnswerToAWriteIsOutcomeUnknown(t *testing.T) {
	orig := maxResponseBytes
	maxResponseBytes = 8
	t.Cleanup(func() { maxResponseBytes = orig })
	c := newBareClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"message":"ok","data":"well over eight bytes"}`)
	})
	var out any
	err := c.Do(context.Background(), http.MethodPost, "/tables/x/rows", nil, "ws", map[string]any{}, &out)
	assert.True(t, isOutcomeUnknown(err))
	err = c.Do(context.Background(), http.MethodGet, "/tables/x", nil, "ws", nil, &out)
	require.Error(t, err)
	assert.False(t, isOutcomeUnknown(err))
}

// A cell write whose auto-run cannot be checked does not write: the table read, the guard's
// action lookup and the auto-run plan all fail closed.
func TestCellWriteAutoRunChecksFailClosed(t *testing.T) {
	t.Run("table read fails", func(t *testing.T) {
		var failing atomic.Bool
		var tableID string
		h := newFakeHarness(t, fakeapi.Options{FailRequest: func(m, p string) int {
			if failing.Load() && m == http.MethodGet && p == "/api/v1/tables/"+tableID {
				return http.StatusInternalServerError
			}
			return 0
		}}, true, fakeapi.WorkspaceID, allowAutoRun)
		var cols map[string]string
		tableID, cols = h.newTable(t)
		rowID := addPlainRow(t, h, tableID, cols)
		failing.Store(true)
		h.fails(t, "update_cells", map[string]any{"table_id": tableID, "allow_auto_run": true,
			"edits": []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "x.example"}}}, "upstream_error")
		assert.Nil(t, h.fake.TableCellValue(tableID, rowID, cols["Domain"]))
	})
	t.Run("an auto-run column's action cannot be looked up", func(t *testing.T) {
		h := newFakeHarness(t, fakeapi.Options{FailRequest: func(m, p string) int {
			if m == http.MethodGet && strings.HasPrefix(p, "/api/v1/actions/") {
				return http.StatusInternalServerError
			}
			return 0
		}}, true, fakeapi.WorkspaceID, allowAutoRun)
		tableID, cols := h.newTable(t)
		rowID := addPlainRow(t, h, tableID, cols)
		addPaidAutoRun(h, tableID, cols["Domain"])
		h.fails(t, "update_cells", map[string]any{"table_id": tableID, "allow_auto_run": true,
			"edits": []any{map[string]any{"row_id": rowID, "column_id": cols["Domain"], "value": "x.example"}}}, "upstream_error")
		assert.Nil(t, h.fake.TableCellValue(tableID, rowID, cols["Domain"]))
		assert.Empty(t, h.fake.Estimates())
	})
}

// Turning auto-run on checks every later column; a later column whose action cannot be looked
// up stops the change (nothing is written).
func TestUpdateColumnAutoRunOnFailsClosedOnALaterColumn(t *testing.T) {
	var failing atomic.Bool
	h := newFakeHarness(t, fakeapi.Options{FailRequest: func(m, p string) int {
		if failing.Load() && m == http.MethodGet && strings.HasPrefix(p, "/api/v1/actions/") {
			return http.StatusInternalServerError
		}
		return 0
	}}, true, fakeapi.WorkspaceID, allowAutoRun)
	tableID, cols := h.newTable(t)
	formula := roundTrip(t, h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "Full", "kind": "formula",
		"formula": `CONCAT({{First name}}, " ", {{Last name}})`}))["column"].(map[string]any)["id"].(string)
	h.fake.AddColumn(tableID, responses.ColumnResponse{
		ID: "a1000000-0000-4000-8000-0000000000e9", DisplayName: "Later", ColumnType: "processor", ColumnOrder: 99,
		ActionID: strp(fakeapi.ActionCompanyProfile),
		ProcessorConfig: map[string]any{
			"action_id":     fakeapi.ActionCompanyProfile,
			"input_mapping": map[string]any{"company_domain": cols["Domain"]},
			"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{formula}},
		},
	})
	failing.Store(true)
	h.fails(t, "update_column", map[string]any{"table_id": tableID, "column_id": formula, "auto_run": true}, "upstream_error")
	failing.Store(false)
	schema := roundTrip(t, h.ok(t, "get_table_schema", map[string]any{"table_id": tableID}))
	for _, c := range schema["data"].(map[string]any)["columns"].([]any) {
		if m := c.(map[string]any); m["id"] == formula {
			assert.Equal(t, false, m["autoRun"], "auto-run must stay off")
		}
	}
}

// auto_run: false alone turns auto-run off in every config that holds run_settings, the
// datasource and out configs included. A datasource-typed column is not something a run
// computes, so auto_run does not apply to it.
func TestAutoRunOffClearsDatasourceAndOutConfigs(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	tableID, _ := h.newTable(t)
	on := map[string]any{"run_settings": map[string]any{"auto_trigger": true}}
	for i, c := range []responses.ColumnResponse{
		// A computed column with run_settings left in its datasource config: the backend reads the
		// first config that holds run_settings.
		{ID: "a1000000-0000-4000-8000-0000000000ea", DisplayName: "DS", ColumnType: "processor", ColumnOrder: 50, DatasourceConfig: on},
		{ID: "a1000000-0000-4000-8000-0000000000eb", DisplayName: "Out", ColumnType: "out", ColumnOrder: 51, OutConfig: on},
	} {
		h.fake.AddColumn(tableID, c)
		require.True(t, columnAutoTriggers(c), i)
		h.ok(t, "update_column", map[string]any{"table_id": tableID, "column_id": c.ID, "auto_run": false})
		after, err := getTable(t.Context(), h.client, tableID, fakeapi.WorkspaceID)
		require.NoError(t, err)
		for _, got := range after.Columns {
			if got.ID == c.ID {
				assert.False(t, columnAutoTriggers(got), "%s still auto-runs", c.DisplayName)
			}
		}
	}
	h.fake.AddColumn(tableID, responses.ColumnResponse{ID: "a1000000-0000-4000-8000-0000000000ec", DisplayName: "Src",
		ColumnType: "datasource", ColumnOrder: 52, DatasourceConfig: on})
	h.fails(t, "update_column", map[string]any{"table_id": tableID, "column_id": "a1000000-0000-4000-8000-0000000000ec", "auto_run": false}, "invalid_arguments")
}

// A write result over the size cap is shortened, never turned into an error that invites a
// repeat: lists of every kind are cut, large values dropped, and a result still too large after
// that keeps only its plain top-level values. An error result keeps saying what happened.
func TestShrinkWriteResultBranches(t *testing.T) {
	big := strings.Repeat("x", 5000)
	many := make([]string, 200)
	for i := range many {
		many[i] = big
	}
	maps := make([]map[string]any, 50)
	for i := range maps {
		maps[i] = map[string]any{"id": i, "text": big}
	}
	res := shrinkWriteResult(&ToolResult{Structured: map[string]any{
		"imported": 7, "ids": many, "rows": maps, "huge": json.RawMessage(`"` + big + `"`),
		"nested": map[string]any{"a": map[string]any{"b": map[string]any{"c": []any{big}}}},
	}})
	assert.False(t, res.IsError)
	assert.LessOrEqual(t, ToolResultWireSize(res.Structured, false), MaxResultBytes)
	assert.Equal(t, 7, res.Structured["imported"])
	assert.Len(t, res.Structured["ids"], 20)
	assert.Len(t, res.Structured["rows"], 20)
	assert.Nil(t, res.Structured["huge"], "a large typed value is dropped")
	assert.Contains(t, res.Structured["note"], "Do not repeat the call")

	// 20 items of 300 bytes per list still overflow with enough lists: only plain values stay.
	wide := map[string]any{"imported": 3}
	for i := 0; i < 40; i++ {
		wide[fmt.Sprintf("list%d", i)] = many
	}
	res = shrinkWriteResult(&ToolResult{IsError: true, Structured: wide})
	assert.True(t, res.IsError)
	assert.LessOrEqual(t, ToolResultWireSize(res.Structured, true), MaxResultBytes)
	assert.Equal(t, 3, res.Structured["imported"])
	assert.Nil(t, res.Structured["list0"])
	assert.Contains(t, res.Structured["note"], "did happen")
}
