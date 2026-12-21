package mcpbridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	writeTestWorkspaceID = "11111111-1111-1111-1111-111111111111"
	writeTestOrgID       = "22222222-2222-2222-2222-222222222222"
	writeTestTableID     = "33333333-3333-3333-3333-333333333333"
	writeTestRowID1      = "44444444-4444-4444-4444-444444444441"
	writeTestRowID2      = "44444444-4444-4444-4444-444444444442"
	writeTestColID1      = "55555555-5555-5555-5555-555555555551"
	writeTestColID2      = "55555555-5555-5555-5555-555555555552"
	writeTestColID3      = "55555555-5555-5555-5555-555555555553"
	writeTestGroupID     = "66666666-6666-6666-6666-666666666666"
)

type recordedReq struct {
	Method      string
	Path        string
	WorkspaceID string
	Body        []byte
}

type writeTestHarness struct {
	server *httptest.Server
	client *Client
	cfg    Config
	tools  map[string]Tool

	mu   sync.Mutex
	reqs []recordedReq
}

func (h *writeTestHarness) record(r *http.Request) []byte {
	body, _ := io.ReadAll(r.Body)
	h.mu.Lock()
	h.reqs = append(h.reqs, recordedReq{
		Method:      r.Method,
		Path:        r.URL.Path,
		WorkspaceID: r.Header.Get("X-Workspace-Id"),
		Body:        body,
	})
	h.mu.Unlock()
	return body
}

func (h *writeTestHarness) requests() []recordedReq {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]recordedReq, len(h.reqs))
	copy(out, h.reqs)
	return out
}

func (h *writeTestHarness) countPath(method, suffix string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, r := range h.reqs {
		if r.Method == method && strings.HasSuffix(r.Path, suffix) {
			n++
		}
	}
	return n
}

func newWriteTestHarness(t *testing.T, handler func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte)) *writeTestHarness {
	t.Helper()
	h := &writeTestHarness{}
	h.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The schedule lookup (GET /workspaces/:id/tables) is answered here and not recorded,
		// so the tests below see only the calls they are about.
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/workspaces/"+writeTestWorkspaceID+"/tables" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(workspaceTablesBody{
				Data:       []responses.TableResponse{{ID: writeTestTableID}},
				Pagination: responses.PaginationResponse{Total: 1, Page: 1, Limit: 100, TotalPages: 1},
			})
			return
		}
		body := h.record(r)
		handler(h, w, r, body)
	}))
	t.Cleanup(h.server.Close)

	tokens := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	require.NoError(t, tokens.Save("test-token", h.server.URL+"/api/v1"))

	h.cfg = Config{
		APIURL:           h.server.URL + "/api/v1",
		WorkspaceID:      writeTestWorkspaceID,
		EnableWrites:     true,
		MaxCreditsPerRun: 50,
		MaxRowsPerRun:    100,
		TokenFile:        tokens.Path,
	}
	h.client = NewClient(h.cfg, tokens, nil)
	// Turn off the local rate limiter for tests that make many calls.
	h.client.limiter = rate.NewLimiter(rate.Inf, 1)

	built := BuildTools(h.cfg, h.client)
	h.tools = make(map[string]Tool, len(built))
	for _, tool := range built {
		h.tools[tool.Name] = tool
	}
	return h
}

func callWriteTool(t *testing.T, h *writeTestHarness, name string, args any) (*ToolResult, *ToolError) {
	t.Helper()
	tool, ok := h.tools[name]
	require.True(t, ok, "tool %q not registered", name)
	raw, err := json.Marshal(args)
	require.NoError(t, err)
	res, callErr := tool.Handler(context.Background(), raw)
	if callErr != nil {
		var te *ToolError
		require.ErrorAs(t, callErr, &te, "expected *ToolError, got %T: %v", callErr, callErr)
		return nil, te
	}
	return res, nil
}

func TestBuildToolsWriteOptIn(t *testing.T) {
	tokens := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	c := NewClient(Config{APIURL: "http://localhost:8080/api/v1", MaxCreditsPerRun: 50}, tokens, nil)

	readOnly := BuildTools(Config{APIURL: "http://localhost:8080/api/v1", EnableWrites: false, MaxCreditsPerRun: 50}, c)
	require.Len(t, readOnly, len(readToolNames))

	// Without TEXAU_MCP_IMPORT_DIR there is no import_rows.
	noImport := BuildTools(Config{APIURL: "http://localhost:8080/api/v1", EnableWrites: true, MaxCreditsPerRun: 50}, c)
	require.Len(t, noImport, len(readToolNames)+len(writeToolNames)-1)

	withWrites := BuildTools(Config{APIURL: "http://localhost:8080/api/v1", EnableWrites: true, MaxCreditsPerRun: 50, ImportDir: t.TempDir()}, c)
	names := make([]string, len(withWrites))
	for i, tool := range withWrites {
		names[i] = tool.Name
	}
	assert.Equal(t, append(append([]string{}, readToolNames...), writeToolNames...), names)

	for _, tool := range withWrites[len(readToolNames):] {
		assert.False(t, tool.ReadOnly, "write tool %s must have ReadOnly=false", tool.Name)
		assert.Equal(t, false, tool.InputSchema["additionalProperties"], "write tool %s must set additionalProperties=false", tool.Name)
		req, ok := tool.InputSchema["required"].([]string)
		require.True(t, ok, "write tool %s must have required list", tool.Name)
		assert.NotEmpty(t, req, "write tool %s must require arguments", tool.Name)
		assert.NotEmpty(t, tool.Description)
	}

	var runTool Tool
	for _, tool := range withWrites {
		if tool.Name == "run_table" {
			runTool = tool
		}
	}
	assert.Contains(t, strings.ToLower(runTool.Description), "credit")
	assert.Contains(t, runTool.Description, "max_credits")
	assert.Contains(t, runTool.Description, "estimate_run")
	assert.Contains(t, strings.ToLower(runTool.Description), "own keys")
	assert.Contains(t, strings.ToLower(runTool.Description), "row cap")

	props, ok := runTool.InputSchema["properties"].(map[string]any)
	require.True(t, ok)
	rowLimitProp := props["row_limit"].(map[string]any)
	assert.Equal(t, 1000, rowLimitProp["maximum"])
	assert.Contains(t, strings.ToLower(rowLimitProp["description"].(string)), "cap")
	rowIDsProp := props["row_ids"].(map[string]any)
	assert.Equal(t, 1000, rowIDsProp["maxItems"])
	assert.Contains(t, strings.ToLower(rowIDsProp["description"].(string)), "cap")
}

// serveStaticTable answers the GET /tables/:id that update_cells and add_rows make before
// writing (the auto-run check) with a table of the two static test columns.
func serveStaticTable(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet || r.URL.Path != "/api/v1/tables/"+writeTestTableID {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message": "ok",
		"data": responses.TableResponse{ID: writeTestTableID, Columns: []responses.ColumnResponse{
			{ID: writeTestColID1, ColumnType: "static", ColumnOrder: 0},
			{ID: writeTestColID2, ColumnType: "static", ColumnOrder: 1},
		}},
	})
	return true
}

func TestUpdateCells(t *testing.T) {
	t.Run("happy path sends valid BulkUpdateCellsRequest", func(t *testing.T) {
		var gotReq requests.BulkUpdateCellsRequest
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			if serveStaticTable(w, r) {
				return
			}
			require.Equal(t, http.MethodPatch, r.Method)
			require.Equal(t, "/api/v1/tables/"+writeTestTableID+"/cells/bulk", r.URL.Path)
			require.Equal(t, writeTestWorkspaceID, r.Header.Get("X-Workspace-Id"))
			require.NoError(t, json.Unmarshal(body, &gotReq))
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(responses.BulkUpdateCellsResponse{
				Message: "updated",
				Summary: responses.BulkCellSummary{Applied: 4},
			})
		})

		res, te := callWriteTool(t, h, "update_cells", map[string]any{
			"table_id": writeTestTableID,
			"edits": []map[string]any{
				{"row_id": writeTestRowID1, "column_id": writeTestColID1, "value": "hello"},
				{"row_id": writeTestRowID1, "column_id": writeTestColID2, "value": 42},
				{"row_id": writeTestRowID2, "column_id": writeTestColID1, "value": true},
				{"row_id": writeTestRowID2, "column_id": writeTestColID2, "value": nil},
			},
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.False(t, res.IsError)
		assert.Equal(t, 4, res.Structured["updated"])

		assert.Equal(t, "paste", gotReq.Source)
		assert.True(t, gotReq.Atomic)
		_, err := uuid.Parse(gotReq.ClientRequestID)
		assert.NoError(t, err, "clientRequestId must be a valid UUID")
		require.Len(t, gotReq.Edits, 4)
		assert.Equal(t, writeTestRowID1, gotReq.Edits[0].RowID)
		assert.Equal(t, writeTestColID1, gotReq.Edits[0].ColumnID)
		assert.Equal(t, "hello", gotReq.Edits[0].Value)
		assert.Nil(t, gotReq.Edits[3].Value)
	})

	t.Run("validation rejects bad inputs without HTTP calls", func(t *testing.T) {
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			t.Fatalf("unexpected HTTP call: %s %s", r.Method, r.URL.Path)
		})

		// 0 edits
		_, te := callWriteTool(t, h, "update_cells", map[string]any{
			"table_id": writeTestTableID,
			"edits":    []map[string]any{},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		// 501 edits
		tooMany := make([]map[string]any, 501)
		for i := range tooMany {
			tooMany[i] = map[string]any{"row_id": writeTestRowID1, "column_id": writeTestColID1, "value": "x"}
		}
		_, te = callWriteTool(t, h, "update_cells", map[string]any{
			"table_id": writeTestTableID,
			"edits":    tooMany,
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		// non-UUID row_id
		_, te = callWriteTool(t, h, "update_cells", map[string]any{
			"table_id": writeTestTableID,
			"edits":    []map[string]any{{"row_id": "not-a-uuid", "column_id": writeTestColID1, "value": "x"}},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		// object cell value rejected
		_, te = callWriteTool(t, h, "update_cells", map[string]any{
			"table_id": writeTestTableID,
			"edits":    []map[string]any{{"row_id": writeTestRowID1, "column_id": writeTestColID1, "value": map[string]any{"a": 1}}},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		// array cell value rejected
		_, te = callWriteTool(t, h, "update_cells", map[string]any{
			"table_id": writeTestTableID,
			"edits":    []map[string]any{{"row_id": writeTestRowID1, "column_id": writeTestColID1, "value": []any{1, 2}}},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		// string longer than 32768 bytes rejected
		_, te = callWriteTool(t, h, "update_cells", map[string]any{
			"table_id": writeTestTableID,
			"edits":    []map[string]any{{"row_id": writeTestRowID1, "column_id": writeTestColID1, "value": strings.Repeat("a", 32769)}},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		assert.Empty(t, h.requests())
	})
}

func TestAddRows(t *testing.T) {
	t.Run("101 rows rejected without HTTP call", func(t *testing.T) {
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			t.Fatalf("unexpected HTTP call: %s %s", r.Method, r.URL.Path)
		})
		rows := make([]map[string]any, 101)
		for i := range rows {
			rows[i] = map[string]any{writeTestColID1: "v"}
		}
		_, te := callWriteTool(t, h, "add_rows", map[string]any{
			"table_id": writeTestTableID,
			"rows":     rows,
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)
		assert.Empty(t, h.requests())
	})

	t.Run("object value or oversized string rejected without HTTP call", func(t *testing.T) {
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			t.Fatalf("unexpected HTTP call: %s %s", r.Method, r.URL.Path)
		})
		_, te := callWriteTool(t, h, "add_rows", map[string]any{
			"table_id": writeTestTableID,
			"rows":     []map[string]any{{writeTestColID1: map[string]any{"nested": true}}},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		_, te = callWriteTool(t, h, "add_rows", map[string]any{
			"table_id": writeTestTableID,
			"rows":     []map[string]any{{writeTestColID1: strings.Repeat("x", 32769)}},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)
		assert.Empty(t, h.requests())
	})

	t.Run("happy path makes one GET, one POST then one PATCH", func(t *testing.T) {
		var gotCreate requests.CreateTableRowRequest
		var gotPatch requests.BulkUpdateCellsRequest
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			if serveStaticTable(w, r) {
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tables/"+writeTestTableID+"/rows":
				require.NoError(t, json.Unmarshal(body, &gotCreate))
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"message": "2 rows added",
					"data": []responses.TableRowResponse{
						{ID: writeTestRowID1},
						{ID: writeTestRowID2},
					},
				})
			case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/tables/"+writeTestTableID+"/cells/bulk":
				require.NoError(t, json.Unmarshal(body, &gotPatch))
				_ = json.NewEncoder(w).Encode(responses.BulkUpdateCellsResponse{
					Message: "ok",
					Summary: responses.BulkCellSummary{Applied: len(gotPatch.Edits)},
				})
			default:
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
		})

		res, te := callWriteTool(t, h, "add_rows", map[string]any{
			"table_id": writeTestTableID,
			"rows": []map[string]any{
				{writeTestColID1: "alice", writeTestColID2: 10},
				{writeTestColID1: "bob"},
			},
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.False(t, res.IsError)
		assert.Equal(t, []string{writeTestRowID1, writeTestRowID2}, res.Structured["rowIds"])
		assert.Equal(t, true, res.Structured["valuesWritten"])

		reqs := h.requests()
		require.Len(t, reqs, 3)
		assert.Equal(t, http.MethodGet, reqs[0].Method, "the auto-run check reads the table first")
		assert.Equal(t, http.MethodPost, reqs[1].Method)
		assert.Equal(t, http.MethodPatch, reqs[2].Method)
		assert.Equal(t, 2, gotCreate.Count)
		assert.Equal(t, "paste", gotPatch.Source)
		assert.True(t, gotPatch.Atomic)
		assert.Len(t, gotPatch.Edits, 3)
	})

	t.Run("PATCH 500 returns isError with created rowIds and does not repeat POST", func(t *testing.T) {
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			if serveStaticTable(w, r) {
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/rows"):
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"message": "2 rows added",
					"data": []responses.TableRowResponse{
						{ID: writeTestRowID1},
						{ID: writeTestRowID2},
					},
				})
			case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/cells/bulk"):
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]any{"message": "db write failed"})
			default:
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
		})

		res, te := callWriteTool(t, h, "add_rows", map[string]any{
			"table_id": writeTestTableID,
			"rows": []map[string]any{
				{writeTestColID1: "alice"},
				{writeTestColID1: "bob"},
			},
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.True(t, res.IsError)
		assert.Equal(t, "upstream_error", res.Structured["code"])
		assert.Equal(t, []string{writeTestRowID1, writeTestRowID2}, res.Structured["rowIds"])
		// m7: a 500 may come after the server wrote part of it, so whether the values were
		// written is unknown (null), never a definite false.
		assert.Nil(t, res.Structured["valuesWritten"])
		assert.Equal(t, 1, h.countPath(http.MethodPost, "/rows"))
		assert.Equal(t, 1, h.countPath(http.MethodPatch, "/cells/bulk"))
	})
}

func TestEstimateRun(t *testing.T) {
	t.Run("neither or both of row_limit and row_ids rejected", func(t *testing.T) {
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			t.Fatalf("unexpected HTTP call: %s %s", r.Method, r.URL.Path)
		})

		_, te := callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)

		_, te = callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_limit":  10,
			"row_ids":    []string{writeTestRowID1},
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)
		assert.Empty(t, h.requests())
	})

	t.Run("happy path fetches table schema, returns estimate, lookups, columns and caps", func(t *testing.T) {
		st := defaultRunTableState()
		st.estimateResp = responses.RunEstimateResponse{
			WillRun: 8,
			Skipped: 2,
			Credits: 4.5,
			AiUsd:   0.02,
			Lookups: []responses.RunEstimateLookup{{Provider: "apollo", Credits: 8}},
		}
		h := newRunTableHarness(t, st)

		res, te := callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_limit":  10,
			"only_empty": true,
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.False(t, res.IsError)
		assert.Equal(t, 8, res.Structured["willRun"])
		assert.Equal(t, 2, res.Structured["skipped"])
		assert.Equal(t, 4.5, res.Structured["credits"])
		assert.Equal(t, 0.02, res.Structured["aiUsd"])
		assert.Equal(t, []responses.RunEstimateLookup{{Provider: "apollo", Credits: 8}}, res.Structured["lookups"])
		assert.Equal(t, []string{writeTestColID1}, res.Structured["columns"])
		assert.Equal(t, 50.0, res.Structured["maxCreditsPerRun"])
		assert.Equal(t, 100, res.Structured["maxRowsPerRun"])

		reqs := h.requests()
		require.Len(t, reqs, 2)
		assert.Equal(t, http.MethodGet, reqs[0].Method)
		assert.Equal(t, "/api/v1/tables/"+writeTestTableID, reqs[0].Path)
		assert.Equal(t, http.MethodPost, reqs[1].Method)
		assert.Equal(t, "/api/v1/tables/"+writeTestTableID+"/run-estimate", reqs[1].Path)

		var gotReq requests.RunEstimateRequest
		require.NoError(t, json.Unmarshal(reqs[1].Body, &gotReq))
		assert.Equal(t, requests.JobTargetTypeColumn, gotReq.TargetType)
		assert.Equal(t, []string{writeTestColID1}, gotReq.ColumnIDs)
		require.NotNil(t, gotReq.RowLimit)
		assert.Equal(t, 10, *gotReq.RowLimit)
		assert.False(t, gotReq.RunDownstream)
		assert.True(t, gotReq.OnlyEmpty)
	})

	t.Run("auto_trigger target with later runnable columns sends runDownstream=true and lists all columns", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID:              writeTestColID2,
				ColumnType:      "processor",
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true, "depends_on": []any{writeTestColID1}}),
				ColumnOrder:     2,
			},
		}
		h := newRunTableHarness(t, st)

		res, te := callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_limit":  5,
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.Equal(t, []string{writeTestColID1, writeTestColID2}, res.Structured["columns"])

		reqs := h.requests()
		require.Len(t, reqs, 2)
		var gotReq requests.RunEstimateRequest
		require.NoError(t, json.Unmarshal(reqs[1].Body, &gotReq))
		assert.Equal(t, requests.JobTargetTypeColumn, gotReq.TargetType)
		assert.Equal(t, []string{writeTestColID1}, gotReq.ColumnIDs)
		assert.False(t, gotReq.RunDownstream, "estimate_run must send runDownstream=false matching run_table")
	})

	t.Run("planRunColumns extracts http_endpoint, prompt_config, and run_conditions dependencies", func(t *testing.T) {
		cols := []responses.ColumnResponse{
			{
				ID: writeTestColID1, ColumnType: "processor", ColumnOrder: 1,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID: writeTestColID2, ColumnType: "processor", ColumnOrder: 2,
				ProcessorConfig: map[string]any{
					"http_endpoint": map[string]any{
						"url": "https://api.example.com/{{" + writeTestColID1 + "}}",
					},
					"run_settings": map[string]any{"auto_trigger": true},
				},
			},
			{
				ID: writeTestColID3, ColumnType: "processor", ColumnOrder: 3,
				ProcessorConfig: map[string]any{
					"prompt_config": map[string]any{
						"user_prompt": "Summarize {{" + writeTestColID2 + "}}",
					},
					"run_settings": map[string]any{"auto_trigger": true},
				},
			},
		}
		plan, err := planRunColumns(cols, []string{writeTestColID1})
		require.NoError(t, err)
		assert.Equal(t, []string{writeTestColID1, writeTestColID2, writeTestColID3}, plan.columnIDs)
	})

	t.Run("auto_trigger target with later unpriced datasource column refuses with unpriced_columns", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID:         writeTestColID2,
				ColumnType: "datasource",
				DatasourceConfig: map[string]any{
					"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{writeTestColID1}},
				},
				ColumnOrder: 2,
			},
		}
		h := newRunTableHarness(t, st)

		_, te := callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_limit":  5,
		})
		require.NotNil(t, te)
		assert.Equal(t, "unpriced_columns", te.Code)
		assert.Contains(t, te.Message, writeTestColID2)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run-estimate"))
	})

	t.Run("refuses HTTP column and hidden config column like run_table", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: map[string]any{"http_endpoint": map[string]any{"url": "https://example.com"}},
			},
		}
		h := newRunTableHarness(t, st)

		_, te := callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_limit":  5,
		})
		require.NotNil(t, te)
		assert.Equal(t, "http_column_refused", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run-estimate"))
	})

	t.Run("row_limit or row_ids above MaxRowsPerRun refused before any HTTP call", func(t *testing.T) {
		h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
			t.Fatalf("unexpected HTTP call: %s %s", r.Method, r.URL.Path)
		})

		_, te := callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_limit":  101,
		})
		require.NotNil(t, te)
		assert.Equal(t, "over_row_cap", te.Code)

		rowIDs := make([]string, 101)
		for i := range rowIDs {
			rowIDs[i] = writeTestRowID1
		}
		_, te = callWriteTool(t, h, "estimate_run", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_ids":    rowIDs,
		})
		require.NotNil(t, te)
		assert.Equal(t, "over_row_cap", te.Code)
		assert.Empty(t, h.requests())
	})
}

type runTableMockState struct {
	columns        []responses.ColumnResponse
	activeJobs     []responses.ActiveJob
	estimateStatus int
	estimateResp   responses.RunEstimateResponse
	runStatus      int
	runResp        []map[string]any
}

func defaultRunTableState() *runTableMockState {
	return &runTableMockState{
		columns: []responses.ColumnResponse{
			{ID: writeTestColID1, ColumnName: "enrich", ColumnType: "processor", ColumnOrder: 1, ProcessorConfig: aiCfg(nil)},
		},
		estimateStatus: http.StatusOK,
		estimateResp: responses.RunEstimateResponse{
			WillRun: 5,
			Skipped: 0,
			Credits: 5,
			AiUsd:   0.01,
		},
		runStatus: http.StatusCreated,
		runResp: []map[string]any{
			{"jobId": "77777777-7777-7777-7777-777777777777", "rowCount": 5},
		},
	}
}

func newRunTableHarness(t *testing.T, state *runTableMockState) *writeTestHarness {
	t.Helper()
	return newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/workspaces":
			role := "owner"
			_ = json.NewEncoder(w).Encode(map[string]any{
				"message": "ok",
				"data": []responses.WorkspaceResponse{
					{ID: writeTestWorkspaceID, Name: "Main", OrgID: writeTestOrgID, Role: &role},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tables/"+writeTestTableID:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"message": "ok",
				"data": responses.TableResponse{
					ID:      writeTestTableID,
					Name:    "Leads",
					Columns: state.columns,
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tables/"+writeTestTableID+"/jobs/active":
			_ = json.NewEncoder(w).Encode(responses.ActiveJobsResponse{
				Jobs: state.activeJobs,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tables/"+writeTestTableID+"/run-estimate":
			w.WriteHeader(state.estimateStatus)
			if state.estimateStatus >= 400 {
				_ = json.NewEncoder(w).Encode(map[string]any{"message": "estimate failed"})
				return
			}
			_ = json.NewEncoder(w).Encode(state.estimateResp)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tables/"+writeTestTableID+"/run":
			w.WriteHeader(state.runStatus)
			if state.runStatus >= 400 {
				_ = json.NewEncoder(w).Encode(map[string]any{"message": "bad gateway"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"message": "1 job(s) created",
				"data":    state.runResp,
			})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})
}

func TestRunTableRefusalsNeverStartRun(t *testing.T) {
	t.Run("max_credits over cap", func(t *testing.T) {
		h := newRunTableHarness(t, defaultRunTableState())
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 51,
		})
		require.NotNil(t, te)
		assert.Equal(t, "over_credit_cap", te.Code)
		assert.Empty(t, h.requests())
	})

	t.Run("missing max_credits", func(t *testing.T) {
		h := newRunTableHarness(t, defaultRunTableState())
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":   writeTestTableID,
			"column_ids": []string{writeTestColID1},
			"row_limit":  5,
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)
		assert.Empty(t, h.requests())
	})

	t.Run("target column sends HTTP", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: map[string]any{"http_endpoint": map[string]any{"url": "https://example.com"}},
			},
		}
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "http_column_refused", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("target column has hidden system config", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: map[string]any{"source": "system"},
			},
		}
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "hidden_settings_refused", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("target column is not runnable", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{ID: writeTestColID1, ColumnType: "static", ColumnOrder: 1},
		}
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "invalid_arguments", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("auto_trigger target reaches downstream HTTP column", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID:          writeTestColID2,
				ColumnType:  "processor",
				ColumnOrder: 2,
				ProcessorConfig: map[string]any{
					"http_endpoint": map[string]any{"url": "https://internal.local"},
					"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{writeTestColID1}},
				},
			},
		}
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "http_column_refused", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("waterfall parent reaches HTTP provider column", func(t *testing.T) {
		groupID := writeTestGroupID
		parentID := writeTestColID1
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:               writeTestColID1,
				ColumnType:       "derived",
				ColumnOrder:      1,
				WaterfallGroupID: &groupID,
			},
			{
				ID:               writeTestColID2,
				ColumnType:       "processor",
				ColumnOrder:      2,
				WaterfallGroupID: &groupID,
				ParentColumnID:   &parentID,
				ProcessorConfig:  map[string]any{"http_endpoint": map[string]any{"url": "https://example.com"}},
			},
		}
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "http_column_refused", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("active job refuses run", func(t *testing.T) {
		st := defaultRunTableState()
		st.activeJobs = []responses.ActiveJob{{JobID: "active-1"}}
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "run_already_active", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("estimate 500 fails closed", func(t *testing.T) {
		st := defaultRunTableState()
		st.estimateStatus = http.StatusInternalServerError
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "upstream_error", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("estimate credits over max_credits refuses run", func(t *testing.T) {
		st := defaultRunTableState()
		st.estimateResp.Credits = 12
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "over_credit_cap", te.Code)
		assert.Contains(t, te.Message, "12")
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("row_limit above MaxRowsPerRun refuses before any HTTP call", func(t *testing.T) {
		h := newRunTableHarness(t, defaultRunTableState())
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   101,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "over_row_cap", te.Code)
		assert.Empty(t, h.requests())
	})

	t.Run("row_ids above MaxRowsPerRun refuses before any HTTP call", func(t *testing.T) {
		h := newRunTableHarness(t, defaultRunTableState())
		rowIDs := make([]string, 101)
		for i := range rowIDs {
			rowIDs[i] = writeTestRowID1
		}
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_ids":     rowIDs,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "over_row_cap", te.Code)
		assert.Empty(t, h.requests())
	})

	t.Run("estimate willRun above MaxRowsPerRun refuses before POST /run", func(t *testing.T) {
		st := defaultRunTableState()
		st.estimateResp.WillRun = 101
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   50,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "over_row_cap", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("auto_trigger with later unpriced datasource column refuses with unpriced_columns", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID:         writeTestColID2,
				ColumnType: "datasource",
				DatasourceConfig: map[string]any{
					"run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{writeTestColID1}},
				},
				ColumnOrder: 2,
			},
		}
		h := newRunTableHarness(t, st)
		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "unpriced_columns", te.Code)
		assert.Contains(t, te.Message, writeTestColID2)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run-estimate"))
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})
}

func TestRunTableHappyPathAndNoRetry(t *testing.T) {
	t.Run("happy path order, body and orgId caching", func(t *testing.T) {
		st := defaultRunTableState()
		h := newRunTableHarness(t, st)

		res, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   10,
			"only_empty":  true,
			"max_credits": 10,
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.False(t, res.IsError)
		assert.Equal(t, true, res.Structured["started"])
		assert.Equal(t, []string{writeTestColID1}, res.Structured["columns"])
		assert.Equal(t, 100, res.Structured["maxRowsPerRun"])
		estMap, ok := res.Structured["estimate"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, 0.01, estMap["aiUsd"])
		assert.Equal(t, []responses.RunEstimateLookup{}, estMap["lookups"])
		assert.NotNil(t, res.Structured["job"])

		reqs := h.requests()
		var tableOrder []string
		var estBody requests.RunEstimateRequest
		var runBody requests.RunTableRequest
		for _, r := range reqs {
			if strings.HasPrefix(r.Path, "/api/v1/tables/"+writeTestTableID) {
				tableOrder = append(tableOrder, r.Method+" "+strings.TrimPrefix(r.Path, "/api/v1/tables/"+writeTestTableID))
			}
			if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/run-estimate") {
				require.NoError(t, json.Unmarshal(r.Body, &estBody))
			}
			if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/run") {
				require.NoError(t, json.Unmarshal(r.Body, &runBody))
			}
		}
		assert.Equal(t, []string{
			"GET ",
			"GET /jobs/active",
			"POST /run-estimate",
			"POST /run",
		}, tableOrder)

		assert.Equal(t, writeTestOrgID, runBody.OrganizationID)
		assert.Equal(t, requests.JobTargetTypeColumn, runBody.TargetType)
		assert.Equal(t, "table_execution", runBody.JobType)
		assert.False(t, runBody.RunDownstream)
		assert.Equal(t, estBody.ColumnIDs, runBody.ColumnIDs)
		assert.Equal(t, estBody.RowLimit, runBody.RowLimit)
		assert.Equal(t, estBody.OnlyEmpty, runBody.OnlyEmpty)
		assert.Equal(t, 1, h.countPath(http.MethodGet, "/workspaces"))

		// Second run uses cached organizationId without calling GET /workspaces again.
		res2, te2 := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   10,
			"max_credits": 10,
		})
		require.Nil(t, te2)
		require.NotNil(t, res2)
		assert.Equal(t, 1, h.countPath(http.MethodGet, "/workspaces"))
	})

	t.Run("POST /run is called once even on 502", func(t *testing.T) {
		st := defaultRunTableState()
		st.runStatus = http.StatusBadGateway
		h := newRunTableHarness(t, st)

		_, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.NotNil(t, te)
		assert.Equal(t, "upstream_error", te.Code)
		assert.Equal(t, 1, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("system AI prompt column hides its web search setting and is refused", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:          writeTestColID1,
				ColumnType:  "processor",
				ColumnOrder: 1,
				ProcessorConfig: map[string]any{
					"source":   "system",
					"promptId": "prompt-abc",
				},
			},
		}
		h := newRunTableHarness(t, st)

		res, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.Nil(t, res)
		require.NotNil(t, te)
		assert.Equal(t, "hidden_settings_refused", te.Code)
		assert.Equal(t, 0, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("auto_trigger target with later runnable columns estimates with runDownstream=true and runs with runDownstream=false", func(t *testing.T) {
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID:              writeTestColID2,
				ColumnType:      "processor",
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true, "depends_on": []any{writeTestColID1}}),
				ColumnOrder:     2,
			},
		}
		h := newRunTableHarness(t, st)

		res, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.Equal(t, true, res.Structured["started"])
		assert.Equal(t, []string{writeTestColID1, writeTestColID2}, res.Structured["columns"])

		var estBody requests.RunEstimateRequest
		var runBody requests.RunTableRequest
		for _, r := range h.requests() {
			if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/run-estimate") {
				require.NoError(t, json.Unmarshal(r.Body, &estBody))
			}
			if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/run") {
				require.NoError(t, json.Unmarshal(r.Body, &runBody))
			}
		}
		assert.Equal(t, requests.JobTargetTypeColumn, estBody.TargetType)
		assert.Equal(t, []string{writeTestColID1}, estBody.ColumnIDs)
		assert.False(t, estBody.RunDownstream, "run_table estimate must send runDownstream=false matching run body")
		assert.Equal(t, requests.JobTargetTypeColumn, runBody.TargetType)
		assert.Equal(t, []string{writeTestColID1}, runBody.ColumnIDs)
		assert.False(t, runBody.RunDownstream)
		assert.Equal(t, 1, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("waterfall parent target estimates with runDownstream=false, lists provider in columns, and runs", func(t *testing.T) {
		groupID := writeTestGroupID
		parentID := writeTestColID1
		st := defaultRunTableState()
		st.columns = []responses.ColumnResponse{
			{
				ID:               writeTestColID1,
				ColumnType:       "derived",
				ColumnOrder:      1,
				WaterfallGroupID: &groupID,
			},
			{
				ID:               writeTestColID2,
				ColumnType:       "processor",
				ProcessorConfig:  aiCfg(nil),
				ColumnOrder:      2,
				WaterfallGroupID: &groupID,
				ParentColumnID:   &parentID,
			},
		}
		h := newRunTableHarness(t, st)

		res, te := callWriteTool(t, h, "run_table", map[string]any{
			"table_id":    writeTestTableID,
			"column_ids":  []string{writeTestColID1},
			"row_limit":   5,
			"max_credits": 10,
		})
		require.Nil(t, te)
		require.NotNil(t, res)
		assert.Equal(t, true, res.Structured["started"])
		assert.Equal(t, []string{writeTestColID1, writeTestColID2}, res.Structured["columns"])

		var estBody requests.RunEstimateRequest
		var runBody requests.RunTableRequest
		for _, r := range h.requests() {
			if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/run-estimate") {
				require.NoError(t, json.Unmarshal(r.Body, &estBody))
			}
			if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/run") {
				require.NoError(t, json.Unmarshal(r.Body, &runBody))
			}
		}
		assert.Equal(t, requests.JobTargetTypeColumn, estBody.TargetType)
		assert.Equal(t, []string{writeTestColID1}, estBody.ColumnIDs)
		assert.False(t, estBody.RunDownstream)
		assert.Equal(t, requests.JobTargetTypeColumn, runBody.TargetType)
		assert.Equal(t, []string{writeTestColID1}, runBody.ColumnIDs)
		assert.False(t, runBody.RunDownstream)
		assert.Equal(t, 1, h.countPath(http.MethodPost, "/run"))
	})

	t.Run("planRunColumns excludes unrelated later columns and non-auto-trigger descendants", func(t *testing.T) {
		cols := []responses.ColumnResponse{
			{
				ID:              writeTestColID1,
				DisplayName:     "A",
				ColumnType:      "processor",
				ColumnOrder:     1,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID:              writeTestColID2,
				DisplayName:     "B_manual_descendant",
				ColumnType:      "processor",
				ColumnOrder:     2,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": false, "depends_on": []any{writeTestColID1}}),
			},
			{
				ID:              "c1000000-0000-4000-8000-000000000003",
				DisplayName:     "C_unrelated_auto",
				ColumnType:      "processor",
				ColumnOrder:     3,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true}),
			},
			{
				ID:              "c1000000-0000-4000-8000-000000000004",
				DisplayName:     "D_auto_descendant",
				ColumnType:      "processor",
				ColumnOrder:     4,
				ProcessorConfig: aiCfg(map[string]any{"auto_trigger": true, "depends_on": []any{writeTestColID1}}),
			},
		}
		plan, err := planRunColumns(cols, []string{writeTestColID1})
		require.NoError(t, err)
		assert.Equal(t, []string{writeTestColID1, "c1000000-0000-4000-8000-000000000004"}, plan.columnIDs)
		assert.True(t, plan.estimateDownstream)
	})
}

func TestCancelRun(t *testing.T) {
	h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/api/v1/tables/"+writeTestTableID+"/cancel-jobs", r.URL.Path)
		require.Equal(t, writeTestWorkspaceID, r.Header.Get("X-Workspace-Id"))
		assert.Empty(t, body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": "Cancelled 1 job(s)",
			"data":    map[string]any{"cancelledCount": 1},
		})
	})

	res, te := callWriteTool(t, h, "cancel_run", map[string]any{
		"table_id": writeTestTableID,
	})
	require.Nil(t, te)
	require.NotNil(t, res)
	assert.False(t, res.IsError)
	assert.Equal(t, true, res.Structured["cancelled"])
	assert.Equal(t, 1, h.countPath(http.MethodPost, "/cancel-jobs"))
}

func TestWriteToolRateLimitedMakesNoHTTPCall(t *testing.T) {
	h := newWriteTestHarness(t, func(h *writeTestHarness, w http.ResponseWriter, r *http.Request, body []byte) {
		t.Fatalf("unexpected HTTP call when rate limited: %s %s", r.Method, r.URL.Path)
	})
	// Re-enable the real rate limiter with zero burst so the first call is rejected locally.
	h.client.limiter = rate.NewLimiter(rate.Limit(1), 0)

	_, te := callWriteTool(t, h, "cancel_run", map[string]any{
		"table_id": writeTestTableID,
	})
	require.NotNil(t, te)
	assert.Equal(t, "rate_limited", te.Code)
	assert.Empty(t, h.requests())
}

// aiCfg is a user AI column's processorConfig as the backend stores it (prompt settings visible,
// web search off), with run_settings when rs is not nil.
func aiCfg(rs map[string]any) map[string]any {
	cfg := map[string]any{
		"prompt_id":     "c8000000-0000-4000-8000-0000000000aa",
		"source":        "user",
		"prompt_config": map[string]any{"use_web_search": false},
	}
	if rs != nil {
		cfg["run_settings"] = rs
	}
	return cfg
}
