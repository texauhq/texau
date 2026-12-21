package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// Tests for re-running a list column: rows it created are found again by provider id,
// not added a second time (Jam 8b53d4d6).

func mapsRegistry(actionConfig *string) *entities.ActionRegistry {
	r := listRegistry(actionConfig)
	r.ActionKey = "texau-google-maps-places-scraper-sync"
	return r
}

func placesResult(raw string) func(*utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	return func(*utils.ExecutionRequest) (*utils.ExecutionResult, error) {
		return utils.NewCompletedResult("places", map[string]interface{}{"raw_response": raw}), nil
	}
}

func (h *listRunHarness) placeKey(placeID string) string {
	return h.rowID + ":" + h.listCol.ID + ":google-maps:" + placeID
}

func (h *listRunHarness) nameColID() string { return h.jobCache.ColumnSequence[1] }

func (h *listRunHarness) createdRows() []entities.TableRow {
	var rows []entities.TableRow
	for _, call := range h.dm.mock.Calls {
		if call.Method == "BulkCreateTableRowsWithCells" {
			rows = append(rows, call.Arguments.Get(1).([]entities.TableRow)...)
		}
	}
	return rows
}

// upsertedCells returns the cells written with BulkUpsertCells, by row.
func (h *listRunHarness) upsertedCells() map[string][]entities.CellData {
	out := map[string][]entities.CellData{}
	for _, call := range h.dm.mock.Calls {
		if call.Method == "BulkUpsertCells" {
			for _, c := range call.Arguments.Get(1).([]entities.CellData) {
				out[c.RowID] = append(out[c.RowID], c)
			}
		}
	}
	return out
}

func TestListColumnOf(t *testing.T) {
	require.Equal(t, "col", listColumnOf("child", "src:col:google-maps:abc"))
	require.Equal(t, "col", listColumnOf("child", "src:col:new:child"))
	require.Empty(t, listColumnOf("src", "src:col:google-maps:abc"), "the source row's own key does not name its list column")
	require.Empty(t, listColumnOf("child", ""))
	require.Empty(t, listColumnOf("child", "google-maps:abc"), "a cross-table key has no source row")
}

// First run: result 0 stays on the source row and its provider id is stored there; new
// rows get <sourceRow>:<column>:<provider id>, and a result without an id gets a key that
// only marks which column made the row.
func TestExecuteRow_ListFirstRun_KeysRowsByProviderID(t *testing.T) {
	h := newListRunHarness(t, []*entities.ActionRegistry{mapsRegistry(nil)},
		placesResult(`[{"name":"A","placeId":"A"},{"name":"B","placeId":"B"},{"name":"N"}]`))

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	require.Equal(t, h.placeKey("A"), h.dm.expansionKeys[h.rowID])
	rows := h.createdRows()
	require.Len(t, rows, 2)
	require.NotNil(t, rows[0].ExpansionKey)
	require.Equal(t, h.placeKey("B"), *rows[0].ExpansionKey)
	require.NotNil(t, rows[1].ExpansionKey)
	require.Equal(t, h.rowID+":"+h.listCol.ID+":new:"+rows[1].ID, *rows[1].ExpansionKey)
}

// Re-run with the results reordered: the business stored on the source row stays there,
// the existing child row is refreshed with only its list values, and only the new business
// becomes a new row. Later columns run only on the new row (no second charge).
func TestExecuteRow_ListRerun_ReorderedResultsDoNotDuplicate(t *testing.T) {
	ai := derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{mapsRegistry(nil)},
		placesResult(`[{"name":"B","placeId":"B"},{"name":"A","placeId":"A"},{"name":"C","placeId":"C"}]`), ai)
	childB := uuid.New().String()
	h.dm.expansionKeys = map[string]string{h.rowID: h.placeKey("A"), childB: h.placeKey("B")}
	h.jobCache.ExpansionKeys = map[string]string{h.rowID: h.placeKey("A")}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	rows := h.createdRows()
	require.Len(t, rows, 1, "only C is new")
	require.Equal(t, h.placeKey("C"), *rows[0].ExpansionKey)

	cells := h.upsertedCells()
	require.Len(t, cells[h.rowID], 1)
	require.Equal(t, "A", *cells[h.rowID][0].ValueText, "the source row keeps business A")
	require.Len(t, cells[childB], 1, "a matched row gets only its list values, never copied inputs or the list cell")
	require.Equal(t, h.nameColID(), cells[childB][0].ColumnID)
	require.Equal(t, "B", *cells[childB][0].ValueText)

	require.ElementsMatch(t, []string{h.rowID, rows[0].ID}, h.rowsFor(ai.ID), "the matched row is not run again")
}

// The paginated path keys rows by provider id too.
func TestExecuteRow_ListFirstRun_PaginatedPathKeysRows(t *testing.T) {
	actionConfig := `{"pagination":{"type":"cursor","max_count":20,"page_size":5}}`
	raw := `[{"name":"A","placeId":"A"},{"name":"B","placeId":"B"},{"name":"C","placeId":"C"}]`
	h := newListRunHarness(t, []*entities.ActionRegistry{mapsRegistry(&actionConfig)}, placesResult(raw))
	h.ex.engineFactory.processorEngine = &paginationMockEngine{responses: []*utils.ExecutionResult{
		utils.NewCompletedResult([]interface{}{
			map[string]interface{}{"name": "A"}, map[string]interface{}{"name": "B"}, map[string]interface{}{"name": "C"},
		}, map[string]interface{}{"raw_response": raw}),
	}, errors: []error{nil}}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	require.Equal(t, h.placeKey("A"), h.dm.expansionKeys[h.rowID])
	var keys []string
	for _, r := range h.createdRows() {
		require.NotNil(t, r.ExpansionKey)
		keys = append(keys, *r.ExpansionKey)
	}
	require.Equal(t, []string{h.placeKey("B"), h.placeKey("C")}, keys)
}

// "Run column" / "Run all" listing a child row never runs the list column that made it.
func TestExecuteRow_ChildRowNeverRunsItsListColumn(t *testing.T) {
	ai := derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil)}, threePeopleResult, ai)
	child := uuid.New().String()
	h.jobCache.ExpansionKeys = map[string]string{child: h.rowID + ":" + h.listCol.ID + ":new:" + child}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, child, 1, map[string]*entities.CellData{}))

	require.Empty(t, h.rowsFor(h.listCol.ID))
	require.Empty(t, h.createdRows())
	require.Equal(t, []string{child}, h.rowsFor(ai.ID))
}

// A re-driven job skips the source row's finished list cell; the rows that cell created
// in this job still get their later columns.
func TestExecuteRow_RedrivenJobResumesCreatedRows(t *testing.T) {
	ai := derivedCol("ai", 4)
	h := newListRunHarness(t, []*entities.ActionRegistry{listRegistry(nil)}, threePeopleResult, ai)
	child1, child2 := uuid.New().String(), uuid.New().String()
	h.dm.expansionChildren = []string{child1, child2}
	cells := map[string]*entities.CellData{h.listCol.ID: {
		RowID: h.rowID, ColumnID: h.listCol.ID, JobID: h.msg.EventPayload.JobId, ProcessingStatus: entities.CellStatusCompleted,
	}}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, cells))

	require.Empty(t, h.rowsFor(h.listCol.ID))
	require.Empty(t, h.createdRows())
	require.ElementsMatch(t, []string{h.rowID, child1, child2}, h.rowsFor(ai.ID))
}

// Fix round 1 tests.

// The resume lookup runs only for list columns, not for every skipped processor cell.
func TestExecuteRow_ResumeSkipsNonListProcessorColumn(t *testing.T) {
	plain := listRegistry(nil)
	plain.ActionLabels = "{}"
	h := newListRunHarness(t, []*entities.ActionRegistry{plain}, threePeopleResult)
	cells := map[string]*entities.CellData{h.listCol.ID: {
		RowID: h.rowID, ColumnID: h.listCol.ID, JobID: h.msg.EventPayload.JobId, ProcessingStatus: entities.CellStatusCompleted,
	}}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, cells))

	require.Zero(t, h.dm.childLookups)
}

// Known limit, pinned: a source row that already holds a key (it is a child of another
// list column, or it ran a different list column first) cannot store its result-0 key.
// A reordered re-run then adds the business it shows as one new row.
func TestExecuteRow_ListRerun_SourceWithOtherKeyDuplicatesOnce(t *testing.T) {
	for name, ownKey := range map[string]string{
		"child of another list column": "other-row:other-col:new:",
		"ran another list column":      "",
	} {
		t.Run(name, func(t *testing.T) {
			h := newListRunHarness(t, []*entities.ActionRegistry{mapsRegistry(nil)},
				placesResult(`[{"name":"B","placeId":"B"},{"name":"A","placeId":"A"}]`))
			if ownKey == "" {
				ownKey = h.rowID + ":other-list-col:google-maps:X"
			} else {
				ownKey += h.rowID
			}
			childB := uuid.New().String()
			h.dm.expansionKeys = map[string]string{h.rowID: ownKey, childB: h.placeKey("B")}
			h.jobCache.ExpansionKeys = map[string]string{h.rowID: ownKey}

			require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

			require.Equal(t, ownKey, h.dm.expansionKeys[h.rowID], "the source row keeps its own key")
			rows := h.createdRows()
			require.Len(t, rows, 1, "A, shown on the source row from the first run, is added again")
			require.Equal(t, h.placeKey("A"), *rows[0].ExpansionKey)
			require.Empty(t, h.upsertedCells()[h.rowID], "the source row keeps its values")
		})
	}
}

func TestProviderItemKeys(t *testing.T) {
	schema := func(param, path string) string {
		return outputParamSchemaJSON([]struct{ name, path string }{{"title", "$..title"}, {param, path}})
	}
	cases := []struct {
		action, param, path, response string
		want                          []string
	}{
		{"texau-linkedin-job-search", "job_id", "$.elements[*].id", `{"elements":[{"id":"1"},{"id":2}]}`, []string{"1", "2"}},
		{"texau-lead-search", "linkedin_url", "$.content[*].link.linkedin", `{"content":[{"link":{"linkedin":"https://l/a"}},{"link":{}}]}`, []string{"https://l/a", ""}},
		{"texau-linkedin-company-employees-search", "profile_id", "$.elements[*].id", `{"elements":[{"id":"p1"},{"id":"p2"}]}`, []string{"p1", "p2"}},
		{"texau-post-comments", "comment_id", "$.content[*].id", `{"content":[{"id":"c1"},{"id":"c2"}]}`, []string{"c1", "c2"}},
		{"texau-post-keyword-search", "post_urn", "$.content[*].urn", `{"content":[{"urn":"u1"},{"urn":"u2"}]}`, []string{"u1", "u2"}},
		{"texau-profile-posts", "post_id", "$.content[*].id", `{"content":[{"id":"7"},{"id":"8"}]}`, []string{"7", "8"}},
		{"texau-youtube-search", "video_id", "$.data.results[*].video_id", `{"data":{"results":[{"video_id":"v1"},{"video_id":"v2"}]}}`, []string{"v1", "v2"}},
		{"texau-youtube-channel-videos", "video_id", "$.data.videos[*].video_id", `{"data":{"videos":[{"video_id":"v1"},{"video_id":"v2"}]}}`, []string{"v1", "v2"}},
		{"texau-search-bing", "result_url", "$.data.results[*].url", `{"data":{"results":[{"url":"https://a"},{"url":" "}]}}`, []string{"https://a", ""}},
		{"lemlist-get-many-campaigns", "campaign_id", "$.._id", `[{"_id":"cam_1"},{"_id":"cam_2"}]`, []string{"cam_1", "cam_2"}},
	}
	for _, c := range cases {
		t.Run(c.action, func(t *testing.T) {
			action := &entities.ActionRegistry{ActionKey: c.action, OutputParameterSchema: schema(c.param, c.path)}
			var response any
			require.NoError(t, json.Unmarshal([]byte(c.response), &response))
			want := make([]string, len(c.want))
			for i, id := range c.want {
				if id != "" {
					want[i] = c.action + ":" + id
				}
			}
			require.Equal(t, want, providerItemKeys(action, response, 2))

			require.Nil(t, providerItemKeys(action, response, 3), "ids that do not line up with the results give no keys")
			org := "org-1"
			action.OrganizationID = &org
			require.Nil(t, providerItemKeys(action, response, 2), "custom actions get no keys")
		})
	}
	require.Nil(t, providerItemKeys(&entities.ActionRegistry{ActionKey: "texau-web-tech-stack"}, []any{}, 0))
}

func bingRegistry() *entities.ActionRegistry {
	cfg := `{"pagination":{"type":"page","max_count":200,"page_size":50}}`
	r := listRegistry(&cfg)
	r.ActionKey = "texau-search-bing"
	r.OutputParameterSchema = outputParamSchemaJSON([]struct{ name, path string }{
		{"full_name", "$.data.results[*].title"}, {"result_url", "$.data.results[*].url"},
	})
	return r
}

func bingPage(raw string) *paginationMockEngine {
	return &paginationMockEngine{responses: []*utils.ExecutionResult{
		utils.NewCompletedResult("bing", map[string]interface{}{"raw_response": raw}),
	}, errors: []error{nil}}
}

// Bing re-run with reordered results adds no rows: every result already has a row.
func TestExecuteRow_BingRerun_ReorderedResultsCreateNoRows(t *testing.T) {
	raw := `{"data":{"results":[{"title":"B","url":"https://b"},{"title":"A","url":"https://a"},{"title":"C","url":"https://c"}]}}`
	h := newListRunHarness(t, []*entities.ActionRegistry{bingRegistry()}, placesResult(raw))
	h.ex.engineFactory.processorEngine = bingPage(raw)
	key := func(url string) string { return h.rowID + ":" + h.listCol.ID + ":texau-search-bing:" + url }
	childB, childC := uuid.New().String(), uuid.New().String()
	h.dm.expansionKeys = map[string]string{h.rowID: key("https://a"), childB: key("https://b"), childC: key("https://c")}
	h.jobCache.ExpansionKeys = map[string]string{h.rowID: key("https://a")}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	require.Empty(t, h.createdRows())
	cells := h.upsertedCells()
	require.Equal(t, "A", *cells[h.rowID][0].ValueText)
	require.Equal(t, "B", *cells[childB][0].ValueText)
	require.Equal(t, "C", *cells[childC][0].ValueText)
}

// Paged actions with pagination.identity_path or dedup_key key their rows by that id.
func TestExecuteRow_ListFirstRun_IdentityAndDedupKeysRows(t *testing.T) {
	for name, pagination := range map[string]string{
		"identity_path": `"identity_path":"$[*].id"`,
		"dedup_key":     `"dedup_key":"record_id"`,
	} {
		t.Run(name, func(t *testing.T) {
			cfg := `{"pagination":{"type":"cursor","max_count":20,"page_size":5,` + pagination + `}}`
			r := listRegistry(&cfg)
			r.ActionKey = "test-list"
			r.OutputParameterSchema = outputParamSchemaJSON([]struct{ name, path string }{
				{"full_name", "$[*].name"}, {"record_id", "$[*].id"},
			})
			raw := `[{"name":"A","id":"1"},{"name":"B","id":"2"},{"name":"C","id":3}]`
			h := newListRunHarness(t, []*entities.ActionRegistry{r}, placesResult(raw))
			idCol := uuid.New().String()
			pc := buildSameTableProcessorConfig(map[string]string{"full_name": h.nameColID(), "record_id": idCol})
			h.listCol.ProcessorConfig = &pc
			h.ex.engineFactory.processorEngine = bingPage(raw)

			require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

			prefix := h.rowID + ":" + h.listCol.ID + ":test-list:"
			require.Equal(t, prefix+"1", h.dm.expansionKeys[h.rowID])
			var keys []string
			for _, row := range h.createdRows() {
				keys = append(keys, *row.ExpansionKey)
			}
			require.Equal(t, []string{prefix + "2", prefix + "3"}, keys)
		})
	}
}

// An output mapped onto the list column itself must not stamp a matched row's list cell
// with this job, or the resume step would treat that row as created by this job.
func TestExecuteRow_ListRerun_MatchedRowGetsNoListCell(t *testing.T) {
	r := mapsRegistry(nil)
	r.OutputParameterSchema = outputParamSchemaJSON([]struct{ name, path string }{
		{"full_name", "$[*].name"}, {"place", "$[*].placeId"},
	})
	h := newListRunHarness(t, []*entities.ActionRegistry{r},
		placesResult(`[{"name":"A","placeId":"A"},{"name":"B","placeId":"B"}]`))
	pc := buildSameTableProcessorConfig(map[string]string{"full_name": h.nameColID(), "place": h.listCol.ID})
	h.listCol.ProcessorConfig = &pc
	childB := uuid.New().String()
	h.dm.expansionKeys = map[string]string{h.rowID: h.placeKey("A"), childB: h.placeKey("B")}
	h.jobCache.ExpansionKeys = map[string]string{h.rowID: h.placeKey("A")}

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	require.NotEmpty(t, h.upsertedCells()[childB])
	for _, c := range h.upsertedCells()[childB] {
		require.NotEqual(t, h.listCol.ID, c.ColumnID)
	}
}

type uniqueViolation struct{}

func (uniqueViolation) Error() string    { return "duplicate key value violates unique constraint" }
func (uniqueViolation) SQLState() string { return "23505" }

// failNextCreate makes the next BulkCreateTableRowsWithCells return err, running before() first.
func (h *listRunHarness) failNextCreate(err error, before func()) {
	c := h.dm.mock.On("BulkCreateTableRowsWithCells", mock.Anything, mock.Anything, mock.Anything).
		Run(func(mock.Arguments) { before() }).Return(err).Once()
	calls := h.dm.mock.ExpectedCalls
	h.dm.mock.ExpectedCalls = append([]*mock.Call{c}, calls[:len(calls)-1]...)
}

// Another run inserted the same business first: match again and retry once.
func TestExecuteRow_ListInsertUniqueViolation_MatchesAgain(t *testing.T) {
	h := newListRunHarness(t, []*entities.ActionRegistry{mapsRegistry(nil)},
		placesResult(`[{"name":"A","placeId":"A"},{"name":"B","placeId":"B"}]`))
	other := uuid.New().String()
	h.failNextCreate(uniqueViolation{}, func() {
		h.dm.keysMu.Lock()
		defer h.dm.keysMu.Unlock()
		h.dm.expansionKeys[other] = h.placeKey("B")
	})

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	require.Len(t, h.createdRows(), 1, "only the failed insert; the retry matched B")
	require.Equal(t, "B", *h.upsertedCells()[other][0].ValueText)
	require.Equal(t, entities.CellStatusCompleted, h.lastListCell(t).ProcessingStatus)
}

// Any other insert error fails the list cell instead of showing it completed with no rows.
func TestExecuteRow_ListInsertError_FailsListCell(t *testing.T) {
	h := newListRunHarness(t, []*entities.ActionRegistry{mapsRegistry(nil)},
		placesResult(`[{"name":"A","placeId":"A"},{"name":"B","placeId":"B"}]`))
	h.failNextCreate(errors.New("connection reset"), func() {})

	require.NoError(t, h.ex.executeRow(context.Background(), h.msg, h.jobCache, h.rowID, 0, map[string]*entities.CellData{}))

	require.Equal(t, entities.CellStatusFailed, h.lastListCell(t).ProcessingStatus)
}

func (h *listRunHarness) lastListCell(t *testing.T) entities.CellData {
	t.Helper()
	var last *entities.CellData
	for _, call := range h.dm.mock.Calls {
		if call.Method == "SaveCellResultVersioned" {
			if c := call.Arguments.Get(1).(entities.CellData); c.ColumnID == h.listCol.ID {
				last = &c
			}
		}
	}
	require.NotNil(t, last)
	return *last
}

func TestLoadExpansionKeys_RetriesOnceThenFails(t *testing.T) {
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	dm.expansionKeys = map[string]string{"r1": "s:c:x"}
	dm.rowKeysErrs = []error{errors.New("timeout")}
	keys, err := ex.loadExpansionKeys(context.Background(), []string{"r1"})
	require.NoError(t, err)
	require.Equal(t, "s:c:x", keys["r1"])

	dm.rowKeysErrs = []error{errors.New("timeout"), errors.New("timeout")}
	_, err = ex.loadExpansionKeys(context.Background(), []string{"r1"})
	require.Error(t, err)
}
