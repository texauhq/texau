package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

func rowID(i int) string { return fmt.Sprintf("row-%03d", i) }

// makeRows builds n rows with one cell each whose value is cellSize bytes.
func makeRows(n, cellSize int) []map[string]interface{} {
	rows := make([]map[string]interface{}, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, map[string]interface{}{
			"id":      rowID(i),
			"tableId": testTableID,
			testColumnID: map[string]interface{}{
				"value":  strings.Repeat("v", cellSize),
				"status": "success",
			},
		})
	}
	return rows
}

// pagedRows serves rows the way GetTableData does: page/limit (default 1/20) and a pagination object.
func pagedRows(t *testing.T, rows []map[string]interface{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, limit := 1, 20
		if v := r.URL.Query().Get("page"); v != "" {
			page, _ = strconv.Atoi(v)
		}
		if v := r.URL.Query().Get("limit"); v != "" {
			limit, _ = strconv.Atoi(v)
		}
		start := (page - 1) * limit
		end := start + limit
		if start > len(rows) {
			start = len(rows)
		}
		if end > len(rows) {
			end = len(rows)
		}
		writeJSON(t, w, http.StatusOK, responses.TableDataResponse{
			Data: rows[start:end],
			Pagination: responses.PaginationResponse{
				Total: len(rows), Page: page, Limit: limit, TotalPages: (len(rows) + limit - 1) / limit,
			},
		})
	}
}

func dataIDs(t *testing.T, out map[string]any) []string {
	t.Helper()
	rows, ok := out["data"].([]any)
	require.True(t, ok, "data must be a list")
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.(map[string]any)["id"].(string))
	}
	return ids
}

func idRange(from, to int) []string {
	ids := []string{}
	for i := from; i < to; i++ {
		ids = append(ids, rowID(i))
	}
	return ids
}

func readRowsArgsJSON(offset, limit int) string {
	return fmt.Sprintf(`{"table_id":%q,"offset":%d,"limit":%d}`, testTableID, offset, limit)
}

func TestReadRowsOffsetZeroOnePage(t *testing.T) {
	tools, api := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, makeRows(300, 10)))
	res := callTool(t, tools, "read_rows", readRowsArgsJSON(0, 50))
	require.False(t, res.IsError, res.Structured)
	out := roundTripStructured(t, res)

	assert.Equal(t, idRange(0, 50), dataIDs(t, out))
	assert.Equal(t, float64(50), out["returned"])
	assert.Equal(t, float64(300), out["total"])
	assert.Equal(t, float64(50), out["nextOffset"])
	assert.Equal(t, false, out["truncated"])
	assert.Equal(t, UntrustedNotice, out["notice"])
	_, hasPagination := out["pagination"]
	assert.False(t, hasPagination)

	seen := api.seen()
	require.Len(t, seen, 1)
	assert.Equal(t, "/api/v1/tables/"+testTableID+"/data", seen[0].Path)
	assert.Equal(t, "1", seen[0].Query.Get("page"))
	assert.Equal(t, "100", seen[0].Query.Get("limit"))
	assert.Equal(t, testWorkspaceID, seen[0].Workspace)
}

func TestReadRowsRangeSpansTwoPages(t *testing.T) {
	tools, api := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, makeRows(300, 10)))
	res := callTool(t, tools, "read_rows", readRowsArgsJSON(80, 50))
	require.False(t, res.IsError, res.Structured)
	out := roundTripStructured(t, res)

	assert.Equal(t, idRange(80, 130), dataIDs(t, out))
	assert.Equal(t, float64(50), out["returned"])
	assert.Equal(t, float64(130), out["nextOffset"])

	seen := api.seen()
	require.Len(t, seen, 2)
	assert.Equal(t, "1", seen[0].Query.Get("page"))
	assert.Equal(t, "2", seen[1].Query.Get("page"))
	for _, s := range seen {
		assert.Equal(t, "100", s.Query.Get("limit"))
	}
}

func TestReadRowsDefaultAndClampedLimit(t *testing.T) {
	tools, api := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, makeRows(300, 10)))

	out := roundTripStructured(t, callTool(t, tools, "read_rows", `{"table_id":"`+testTableID+`"}`))
	assert.Equal(t, idRange(0, 50), dataIDs(t, out))

	out = roundTripStructured(t, callTool(t, tools, "read_rows", readRowsArgsJSON(100, 500)))
	assert.Equal(t, idRange(100, 200), dataIDs(t, out))
	assert.Equal(t, float64(200), out["nextOffset"])

	seen := api.seen()
	require.Len(t, seen, 2)
	assert.Equal(t, "1", seen[0].Query.Get("page"))
	assert.Equal(t, "2", seen[1].Query.Get("page"))
}

func TestReadRowsLastPage(t *testing.T) {
	tools, _ := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, makeRows(120, 10)))
	out := roundTripStructured(t, callTool(t, tools, "read_rows", readRowsArgsJSON(100, 50)))
	assert.Equal(t, idRange(100, 120), dataIDs(t, out))
	assert.Equal(t, float64(20), out["returned"])
	next, has := out["nextOffset"]
	assert.True(t, has)
	assert.Nil(t, next)
	assert.Equal(t, false, out["truncated"])
}

func TestReadRowsOffsetBeyondTotal(t *testing.T) {
	tools, _ := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, makeRows(120, 10)))
	res := callTool(t, tools, "read_rows", readRowsArgsJSON(500, 50))
	require.False(t, res.IsError, res.Structured)
	out := roundTripStructured(t, res)
	assert.Equal(t, []any{}, out["data"])
	assert.Equal(t, float64(0), out["returned"])
	assert.Equal(t, float64(120), out["total"])
	next, has := out["nextOffset"]
	assert.True(t, has)
	assert.Nil(t, next)
}

func TestReadRowsWalkLargeCellsLosesNothing(t *testing.T) {
	tools, _ := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, makeRows(100, 100*1024)))

	var seenIDs []string
	offset := 0
	sawTruncated := false
	for calls := 0; ; calls++ {
		require.Less(t, calls, 200, "walk did not finish")
		res := callTool(t, tools, "read_rows", readRowsArgsJSON(offset, 100))
		require.False(t, res.IsError, res.Structured)
		assert.LessOrEqual(t, ToolResultWireSize(res.Structured, false), MaxResultBytes)

		out := roundTripStructured(t, res)
		ids := dataIDs(t, out)
		returned := int(out["returned"].(float64))
		require.Equal(t, len(ids), returned)
		require.GreaterOrEqual(t, returned, 1, "total > offset must return at least one row")
		if out["truncated"] == true {
			sawTruncated = true
		}
		cell := out["data"].([]any)[0].(map[string]any)[testColumnID].(map[string]any)
		assert.Equal(t, "success", cell["status"])

		seenIDs = append(seenIDs, ids...)
		if out["nextOffset"] == nil {
			assert.Equal(t, 100, offset+returned)
			break
		}
		require.Equal(t, float64(offset+returned), out["nextOffset"])
		offset += returned
	}
	assert.True(t, sawTruncated, "large cells must force the size cap")
	assert.Equal(t, idRange(0, 100), seenIDs, "every row exactly once, in order")
}

func wideRow(id string, columns, cellSize int) map[string]interface{} {
	row := map[string]interface{}{"id": id, "tableId": testTableID}
	for c := 0; c < columns; c++ {
		row[fmt.Sprintf("%08d-0000-4000-8000-000000000000", c)] = map[string]interface{}{
			"value":  strings.Repeat("w", cellSize),
			"status": "success",
		}
	}
	return row
}

func TestReadRowsSingleWideRowStillReturned(t *testing.T) {
	rows := []map[string]interface{}{wideRow(rowID(0), 200, 4096), wideRow(rowID(1), 200, 4096)}
	tools, _ := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, rows))

	res := callTool(t, tools, "read_rows", readRowsArgsJSON(0, 50))
	require.False(t, res.IsError, res.Structured)
	assert.LessOrEqual(t, ToolResultWireSize(res.Structured, false), MaxResultBytes)
	out := roundTripStructured(t, res)
	assert.Equal(t, []string{rowID(0)}, dataIDs(t, out))
	assert.Equal(t, float64(1), out["returned"])
	assert.Equal(t, true, out["truncated"])
	assert.Equal(t, float64(1), out["nextOffset"])

	row := out["data"].([]any)[0].(map[string]any)
	cell := row["00000000-0000-4000-8000-000000000000"].(map[string]any)
	assert.Equal(t, "success", cell["status"])
	value := cell["value"].(map[string]any)
	assert.Equal(t, true, value["truncated"])

	// The second wide row is reachable from nextOffset.
	out = roundTripStructured(t, callTool(t, tools, "read_rows", readRowsArgsJSON(1, 50)))
	assert.Equal(t, []string{rowID(1)}, dataIDs(t, out))
	assert.Nil(t, out["nextOffset"])
}

func TestReadRowsExtremelyWideRowStillReturned(t *testing.T) {
	// Even stubbed cells do not fit: the row still comes back.
	rows := []map[string]interface{}{wideRow(rowID(0), 3000, 100)}
	tools, _ := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, rows))
	res := callTool(t, tools, "read_rows", readRowsArgsJSON(0, 50))
	require.False(t, res.IsError, res.Structured)
	assert.LessOrEqual(t, ToolResultWireSize(res.Structured, false), MaxResultBytes)
	out := roundTripStructured(t, res)
	assert.Equal(t, []string{rowID(0)}, dataIDs(t, out))
	assert.Equal(t, true, out["truncated"])
}

func TestToolResultWireSizeMatchesFormattedResult(t *testing.T) {
	structured := map[string]any{
		"data":   []map[string]any{{"q": `he said "<hi>" & left` + "\n\x01"}},
		"notice": UntrustedNotice,
	}
	for _, isError := range []bool{false, true} {
		encoded, err := json.Marshal(formatToolResult(&ToolResult{Structured: structured, IsError: isError}))
		require.NoError(t, err)
		assert.Equal(t, len(encoded), ToolResultWireSize(structured, isError))
	}
}

// serveOneCall drives a single tools/call through Server.Serve and returns the response line.
func serveOneCall(t *testing.T, tools map[string]Tool, name, args string) []byte {
	t.Helper()
	list := make([]Tool, 0, len(tools))
	for _, tool := range tools {
		list = append(list, tool)
	}
	req := fmt.Sprintf(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args)
	var out bytes.Buffer
	require.NoError(t, NewServer(nil, list).Serve(context.Background(), strings.NewReader(req+"\n"), &out))
	line := out.Bytes()
	require.Equal(t, 1, bytes.Count(line, []byte("\n")), "exactly one response line")
	line = bytes.TrimSuffix(line, []byte("\n"))
	require.True(t, json.Valid(line))
	var resp struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(line, &resp))
	require.False(t, resp.Result.IsError, string(line[:min(len(line), 500)]))
	return line
}

const wireSlack = 200

func TestWireLineCappedReadRows(t *testing.T) {
	tools, _ := newReadToolsFixture(t, testWorkspaceID, pagedRows(t, makeRows(100, 100*1024)))
	line := serveOneCall(t, tools, "read_rows", readRowsArgsJSON(0, 100))
	assert.LessOrEqual(t, len(line), MaxResultBytes+wireSlack)
}

// longName is user content that needs JSON escaping, so the mirrored text grows the most.
func longName(i int) string {
	return fmt.Sprintf("%d ", i) + strings.Repeat(`"<&>\`, 200)
}

func TestWireLineCappedListTables(t *testing.T) {
	tools, _ := newReadToolsFixture(t, "", func(w http.ResponseWriter, r *http.Request) {
		tables := make([]responses.TableResponse, 0, 100)
		for i := 0; i < 100; i++ {
			tables = append(tables, responses.TableResponse{ID: testTableID, Name: longName(i), WorkbookName: longName(i)})
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"data":       tables,
			"pagination": responses.PaginationResponse{Total: 100, Page: 1, Limit: 100, TotalPages: 1},
		})
	})
	line := serveOneCall(t, tools, "list_tables", `{"workspace_id":"`+testWorkspaceID+`"}`)
	assert.LessOrEqual(t, len(line), MaxResultBytes+wireSlack)
	assert.Contains(t, string(line), `"truncated":true`)
}

func TestWireLineCappedListWorkspacesAndSchema(t *testing.T) {
	tools, _ := newReadToolsFixture(t, testWorkspaceID, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/workspaces" {
			ws := make([]responses.WorkspaceResponse, 0, 500)
			for i := 0; i < 500; i++ {
				ws = append(ws, responses.WorkspaceResponse{ID: testWorkspaceID, Name: longName(i), OrgID: "org"})
			}
			writeJSON(t, w, http.StatusOK, map[string]any{"data": ws})
			return
		}
		cols := make([]responses.ColumnResponse, 0, 500)
		for i := 0; i < 500; i++ {
			cols = append(cols, responses.ColumnResponse{ID: testColumnID, ColumnName: longName(i), DisplayName: longName(i), ColumnType: "static"})
		}
		writeJSON(t, w, http.StatusOK, map[string]any{"data": responses.TableResponse{ID: testTableID, Name: "t", Columns: cols}})
	})
	line := serveOneCall(t, tools, "list_workspaces", `{}`)
	assert.LessOrEqual(t, len(line), MaxResultBytes+wireSlack)
	line = serveOneCall(t, tools, "get_table_schema", `{"table_id":"`+testTableID+`"}`)
	assert.LessOrEqual(t, len(line), MaxResultBytes+wireSlack)
}

func TestColumnConfigHidden(t *testing.T) {
	assert.False(t, ColumnConfigHidden(responses.ColumnResponse{ColumnType: "processor"}))
	assert.False(t, ColumnConfigHidden(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"source": "user", "http_endpoint": map[string]interface{}{}}}))
	assert.False(t, ColumnConfigHidden(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"source": "system", "promptId": "p"}}))
	assert.True(t, ColumnConfigHidden(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"source": "system"}}))
	assert.True(t, ColumnConfigHidden(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"source": "system", "promptId": ""}}))
	assert.True(t, ColumnConfigHidden(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"source": "system", "promptId": "   "}}))
	assert.True(t, ColumnConfigHidden(responses.ColumnResponse{ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{"source": "system", "promptId": 42}}))
}
