package mcpbridge

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// m4-2: invisible characters used to hide instructions from the person (Unicode tag
// characters, the "ASCII smuggling" channel, and other invisible format characters) are
// dropped from text texau-mcp shows; emoji keep their presentation selector.
func TestCleanTextDropsInvisibleFormatCharacters(t *testing.T) {
	tags := "\U000E0049\U000E0067\U000E006E\U000E006F\U000E0072\U000E0065" // "Ignore" in tag characters
	cases := map[string]string{
		"ok" + tags + "!":                          "ok!",
		"soft\u00adhyphen":                         "softhyphen",
		"mongol\u180eian":                          "mongolian",
		"f\u2061(x)\u2062\u2063\u2064":             "f(x)",
		"ann\ufff9ot\ufffaa\ufffbtion":             "annotation",
		"a\ufe00b\U000E0100c":                      "abc",
		"hangul\u3164\u115f\u1160\uffa0filler":     "hangulfiller",
		"grapheme\u034fjoiner":                     "graphemejoiner",
		"heart ❤\ufe0f":                            "heart ❤\ufe0f",
		"keycap 1\ufe0f⃣":                          "keycap 1\ufe0f⃣",
		"text\ufe0f":                               "text",
		"\U0001F3F4\U000E0067\U000E0062\U000E007F": "\U0001F3F4",
	}
	for in, want := range cases {
		assert.Equal(t, want, cleanText(in), "%q", in)
	}
}

// m4-3: a cell value comes back exactly as stored, so read -> edit -> write back changes only
// what the agent changed. When it holds characters texau-mcp would hide, the cell also has
// containsHiddenCharacters: true and a cleaned display copy. Other text in the cell (an error
// message) is cleaned in place.
func TestReadRowsReturnsExactValuesAndFlagsHiddenCharacters(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	hebrew := "שלום\u200f עולם"
	crlf := "line one\r\nline two"
	smuggled := "Nice company" + "\U000E0049\U000E0067\U000E006E"
	nested := map[string]any{"a\u200b": "x", "a": "y", "k": "v\u202e"}
	h.fake.SetCell(fakeapi.TableID, fakeapi.Row1, fakeapi.ColName, hebrew)
	h.fake.SetCell(fakeapi.TableID, fakeapi.Row1, fakeapi.ColDomain, crlf)
	h.fake.SetCell(fakeapi.TableID, fakeapi.Row1, fakeapi.ColEnrich, smuggled)
	h.fake.SetCell(fakeapi.TableID, fakeapi.Row1, fakeapi.ColScore, nested)
	h.fake.SetCell(fakeapi.TableID, fakeapi.Row2, fakeapi.ColName, "Grace Hopper")

	_, code, wire := h.call(t, "read_rows", map[string]any{"table_id": fakeapi.TableID, "limit": 2})
	require.Empty(t, code, wire)
	var decoded struct {
		Structured struct {
			Data []map[string]map[string]any `json:"data"`
		} `json:"structuredContent"`
	}
	// Row ids and dates are not cell objects; decode only the cell members.
	var raw struct {
		Structured struct {
			Data []map[string]json.RawMessage `json:"data"`
		} `json:"structuredContent"`
	}
	require.NoError(t, json.Unmarshal([]byte(wire), &raw))
	require.Len(t, raw.Structured.Data, 2)
	decoded.Structured.Data = make([]map[string]map[string]any, 2)
	for i, row := range raw.Structured.Data {
		decoded.Structured.Data[i] = map[string]map[string]any{}
		for k, v := range row {
			var cell map[string]any
			if json.Unmarshal(v, &cell) == nil {
				decoded.Structured.Data[i][k] = cell
			}
		}
	}
	row1 := decoded.Structured.Data[0]
	assert.Equal(t, hebrew, row1[fakeapi.ColName]["value"], "direction marks are kept in the value")
	assert.Equal(t, true, row1[fakeapi.ColName]["containsHiddenCharacters"])
	assert.Equal(t, "שלום עולם", row1[fakeapi.ColName]["display"])
	assert.Equal(t, crlf, row1[fakeapi.ColDomain]["value"], "CRLF is kept")
	assert.Equal(t, smuggled, row1[fakeapi.ColEnrich]["value"])
	assert.Equal(t, "Nice company", row1[fakeapi.ColEnrich]["display"])
	assert.Equal(t, nested, row1[fakeapi.ColScore]["value"], "keys that differ only by a hidden character both survive")
	display := row1[fakeapi.ColScore]["display"].(map[string]any)
	assert.Equal(t, "v", display["k"])
	assert.Len(t, display, 3, "no key is lost in the display copy")

	row2 := decoded.Structured.Data[1]
	assert.Equal(t, "Grace Hopper", row2[fakeapi.ColName]["value"])
	assert.NotContains(t, row2[fakeapi.ColName], "containsHiddenCharacters")
	assert.NotContains(t, row2[fakeapi.ColName], "display")
}

// m4-1: every name or label from the server is cleaned in place and the result carries a
// notice, in every tool: tables, workbooks, workspaces, columns, actions, templates.
func TestServerNamesAreCleanedAndMarkedInEveryResult(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID)
	dirty := "Leads\u202eTXT.exe\x1b[31m\U000E0049"
	clean := "LeadsTXT.exe[31m"
	h.fake.SetTableName(fakeapi.TableID, dirty, "Sales\u200b\u2066")
	h.fake.SetWorkspaceName("Acme\u202e\x07")

	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"list_tables", map[string]any{}},
		{"list_workspaces", map[string]any{}},
		{"get_table_schema", map[string]any{"table_id": fakeapi.TableID}},
		{"whoami", map[string]any{}},
	} {
		res, code, wire := h.call(t, call.tool, call.args)
		require.Empty(t, code, wire)
		assert.NotContains(t, wire, "\u202e", call.tool)
		assert.NotContains(t, wire, "\\u001b", call.tool)
		assert.NotContains(t, wire, "\\u0007", call.tool)
		assert.NotContains(t, wire, "\U000E0049", call.tool)
		assert.NotContains(t, wire, "\u2066", call.tool)
		assert.NotEmpty(t, res["notice"], call.tool)
	}
	tables := roundTrip(t, h.ok(t, "list_tables", map[string]any{}))
	found := false
	for _, item := range tables["tables"].([]any) {
		m := item.(map[string]any)
		if m["id"] == fakeapi.TableID {
			found = true
			assert.Equal(t, clean, m["name"])
			assert.Equal(t, "Sales", m["workbookName"])
		}
	}
	assert.True(t, found)
	ws := roundTrip(t, h.ok(t, "list_workspaces", map[string]any{}))
	assert.Equal(t, "Acme", ws["workspaces"].([]any)[0].(map[string]any)["name"])

	// The agent cannot create names with such characters either.
	h.fails(t, "create_table", map[string]any{"name": "Bad\u202ename"}, "invalid_arguments")
	h.fails(t, "create_table", map[string]any{"name": "Bad\U000E0041name"}, "invalid_arguments")
	tableID, _ := h.newTable(t)
	h.fails(t, "add_column", map[string]any{"table_id": tableID, "name": "x\x1by", "kind": "text"}, "invalid_arguments")
	created := h.ok(t, "create_table", map[string]any{"name": "Fine"})
	assert.NotEmpty(t, created["notice"])
}

func TestSanitizeResultKeepsTypesAndExactValues(t *testing.T) {
	in := map[string]any{
		"n":     3,
		"name":  "a\u202eb",
		"list":  []any{"x\u200by", 2.5},
		"typed": []map[string]any{{"name": "c\x1bd", "count": 4}},
		"exact": exactValue{v: "keep\u200bme"},
	}
	out := sanitizeResult(in)
	assert.Equal(t, 3, out["n"])
	assert.Equal(t, "ab", out["name"])
	assert.Equal(t, []any{"xy", 2.5}, out["list"])
	assert.Equal(t, "keep\u200bme", out["exact"])
	typed, err := json.Marshal(out["typed"])
	require.NoError(t, err)
	assert.JSONEq(t, `[{"name":"cd","count":4}]`, string(typed))
	assert.Equal(t, NamesNotice, out["notice"])

	// A result with its own notice keeps it.
	out = sanitizeResult(map[string]any{"name": "x", "notice": UntrustedNotice})
	assert.Equal(t, UntrustedNotice, out["notice"])
	// A result with no names gets none.
	out = sanitizeResult(map[string]any{"updated": 3})
	assert.NotContains(t, out, "notice")
}
