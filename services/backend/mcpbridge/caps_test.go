package mcpbridge

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requireTruncated(t *testing.T, v any) string {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok, "expected truncated map, got %T", v)
	assert.Equal(t, true, m["truncated"])
	preview, ok := m["preview"].(string)
	require.True(t, ok, "preview must be a string")
	assert.LessOrEqual(t, len(preview), MaxCellBytes)
	assert.True(t, utf8.ValidString(preview), "preview must be valid UTF-8")
	encoded, err := json.Marshal(v)
	require.NoError(t, err)
	assert.True(t, json.Valid(encoded))
	return preview
}

func TestCapCellShortStringUnchanged(t *testing.T) {
	assert.Equal(t, "hello", CapCell("hello"))
	assert.Equal(t, float64(42), CapCell(float64(42)))
	assert.Nil(t, CapCell(nil))
	small := map[string]any{"a": "b"}
	assert.Equal(t, small, CapCell(small))
}

func TestCapCellLargeString(t *testing.T) {
	big := strings.Repeat("x", 1<<20)
	preview := requireTruncated(t, CapCell(big))
	assert.Equal(t, strings.Repeat("x", MaxCellBytes), preview)
}

func TestCapCellCutsOnRuneBoundary(t *testing.T) {
	// "é" is two bytes; one leading byte shifts every rune boundary to an odd offset,
	// so a naive cut at MaxCellBytes would split a rune.
	big := "a" + strings.Repeat("é", 4000)
	preview := requireTruncated(t, CapCell(big))
	assert.True(t, strings.HasPrefix(big, preview))
	assert.GreaterOrEqual(t, len(preview), MaxCellBytes-utf8.UTFMax)
}

func TestCapCellInvalidUTF8(t *testing.T) {
	big := strings.Repeat("\xff\xfe", 5000)
	out := CapCell(big)
	requireTruncated(t, out)

	short := "ok\xffok"
	encoded, err := json.Marshal(CapCell(short))
	require.NoError(t, err)
	assert.True(t, json.Valid(encoded))
}

func TestCapCellNestedObjectOverCap(t *testing.T) {
	nested := map[string]any{
		"value": map[string]any{
			"html": strings.Repeat("<p>page</p>", 1000),
		},
		"status": "success",
	}
	preview := requireTruncated(t, CapCell(nested))
	assert.True(t, strings.HasPrefix(preview, "{"))
}

// I3: name lists in messages are capped in count and in item length.
func TestNameListIsCapped(t *testing.T) {
	var names []string
	for i := 0; i < 500; i++ {
		names = append(names, strings.Repeat("n", 300))
	}
	got := nameList(names)
	assert.Less(t, len(got), 2500)
	assert.Contains(t, got, "and 480 more")
	assert.Equal(t, "a, b", nameList([]string{"a", "b"}))
}

// M9: an item too large to show on its own is reported, and nextOffset moves past it, so the
// next page does not silently skip or repeat items.
func TestPagedResultReportsOversizedItem(t *testing.T) {
	huge := map[string]any{"name": strings.Repeat("x", MaxResultBytes)}
	small := map[string]any{"name": "ok"}

	got := pagedResult([]map[string]any{huge, small}, 10, 20)
	assert.Empty(t, got["data"])
	assert.Equal(t, 11, got["nextOffset"])
	assert.Equal(t, 10, got["oversizedOffset"])
	assert.Equal(t, true, got["truncated"])

	got = pagedResult([]map[string]any{small, huge}, 10, 20)
	assert.Len(t, got["data"], 1)
	assert.Equal(t, 11, got["nextOffset"])
	assert.Nil(t, got["oversizedOffset"])
}

// m4: control characters (C0 except tab and newline, DEL, C1), bidi controls and invisible
// zero-width characters are stripped from text texau-mcp returns, so a cell cannot hide text
// or drive a terminal that shows tool output.
func TestReturnedTextIsStrippedOfControlCharacters(t *testing.T) {
	dirty := "a\x1b[31mb\u202ec\u200bd\te\nf\u0085g\x7fh\u2066i\u2069j\ufeffk\u200dl\r"
	want := "a[31mbcd\te\nfghijk\u200dl"
	assert.Equal(t, want, cleanText(dirty))
	assert.Equal(t, map[string]any{"x": want, "y": []any{want, 3.0}}, cleanValue(map[string]any{"x": dirty, "y": []any{dirty, 3.0}}))
	assert.Equal(t, want, validPrefix(dirty, 1000))
	// m4-3: CapCell keeps a value exact; a too-large one keeps its raw prefix. The display copy
	// is added by capRowCells.
	assert.Equal(t, dirty, CapCell(dirty))
	long := CapCell(strings.Repeat("\x1b", 10) + strings.Repeat("z", MaxCellBytes+10)).(map[string]any)
	assert.Contains(t, long["preview"], "\x1b")
}
