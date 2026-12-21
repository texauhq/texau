package processor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSanitizeSheetsCellValue_FormulaInjectionGuard(t *testing.T) {
	dangerousInputs := []struct {
		name  string
		input string
		want  string
	}{
		{name: "equals formula", input: "=IMPORTXML(\"http://evil.com\",\"//a\")", want: "'=IMPORTXML(\"http://evil.com\",\"//a\")"},
		{name: "plus formula", input: "+1+1", want: "'+1+1"},
		{name: "minus formula", input: "-2+3", want: "'-2+3"},
		{name: "at formula", input: "@SUM(A1:A10)", want: "'@SUM(A1:A10)"},
		{name: "leading tab", input: "\t=cmd|' /C calc'!A0", want: "'\t=cmd|' /C calc'!A0"},
		{name: "leading carriage return", input: "\r=HYPERLINK(\"http://evil.com\")", want: "'\r=HYPERLINK(\"http://evil.com\")"},
	}

	for _, tc := range dangerousInputs {
		t.Run("USER_ENTERED prefixes "+tc.name, func(t *testing.T) {
			got := SanitizeSheetsCellValue(tc.input, SheetsValueInputUserEntered)
			assert.Equal(t, tc.want, got)
		})

		t.Run("USER_ENTERED case-insensitive "+tc.name, func(t *testing.T) {
			got := SanitizeSheetsCellValue(tc.input, " user_entered ")
			assert.Equal(t, tc.want, got)
		})

		t.Run("RAW leaves "+tc.name+" untouched", func(t *testing.T) {
			got := SanitizeSheetsCellValue(tc.input, SheetsValueInputRaw)
			assert.Equal(t, tc.input, got)
		})

		t.Run("RAW case-insensitive leaves "+tc.name+" untouched", func(t *testing.T) {
			got := SanitizeSheetsCellValue(tc.input, " raw ")
			assert.Equal(t, tc.input, got)
		})

		t.Run("empty valueInputOption fails closed and prefixes "+tc.name, func(t *testing.T) {
			got := SanitizeSheetsCellValue(tc.input, "")
			assert.Equal(t, tc.want, got)
		})

		t.Run("unknown valueInputOption fails closed and prefixes "+tc.name, func(t *testing.T) {
			got := SanitizeSheetsCellValue(tc.input, "UNKNOWN_MODE")
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("safe strings and primitives pass through unchanged", func(t *testing.T) {
		assert.Equal(t, "ada@example.com", SanitizeSheetsCellValue("ada@example.com", SheetsValueInputUserEntered))
		assert.Equal(t, "Acme Corp", SanitizeSheetsCellValue("Acme Corp", SheetsValueInputUserEntered))
		assert.Equal(t, "", SanitizeSheetsCellValue("", SheetsValueInputUserEntered))
		assert.Equal(t, "", SanitizeSheetsCellValue(nil, SheetsValueInputUserEntered))
		assert.Equal(t, 42, SanitizeSheetsCellValue(42, SheetsValueInputUserEntered))
		assert.Equal(t, -12.5, SanitizeSheetsCellValue(-12.5, SheetsValueInputUserEntered))
		assert.Equal(t, true, SanitizeSheetsCellValue(true, SheetsValueInputUserEntered))
	})

	t.Run("composite maps and slices are JSON-encoded", func(t *testing.T) {
		got := SanitizeSheetsCellValue(map[string]any{"k": "v"}, SheetsValueInputUserEntered)
		assert.Equal(t, `{"k":"v"}`, got)
	})
}

func TestRowsToSheetsValues_AndRoundTrip(t *testing.T) {
	headers := []string{"Email", "Company", "Notes", "Score"}
	rows := []map[string]any{
		{
			"Email":   "ada@example.com",
			"Company": "Analytical Engines",
			"Notes":   "=CMD|' /C calc'!A0",
			"Score":   95,
		},
		{
			"Email":   "grace@example.com",
			"Company": "+Compilers Inc",
			// Notes intentionally omitted to verify empty-string fill
			"Score": 100,
		},
	}

	grid := RowsToSheetsValues(headers, rows, SheetsValueInputUserEntered, true)
	require.Len(t, grid, 3)
	assert.Equal(t, []any{"Email", "Company", "Notes", "Score"}, grid[0])
	assert.Equal(t, []any{"ada@example.com", "Analytical Engines", "'=CMD|' /C calc'!A0", 95}, grid[1])
	assert.Equal(t, []any{"grace@example.com", "'+Compilers Inc", "", 100}, grid[2])

	// Round-trip back to row maps
	decoded := SheetsValuesToRows(grid)
	require.Len(t, decoded, 2)
	assert.Equal(t, "ada@example.com", decoded[0]["Email"])
	assert.Equal(t, "Analytical Engines", decoded[0]["Company"])
	assert.Equal(t, "'=CMD|' /C calc'!A0", decoded[0]["Notes"])
	assert.Equal(t, 95, decoded[0]["Score"])
	assert.Equal(t, "", decoded[1]["Notes"])
}

func TestRowsToSheetsValues_InfersSortedHeadersWhenEmpty(t *testing.T) {
	rows := []map[string]any{
		{"b": "2", "a": "1"},
		{"c": "3", "a": "4"},
	}

	grid := RowsToSheetsValues(nil, rows, SheetsValueInputRaw, true)
	require.Len(t, grid, 3)
	assert.Equal(t, []any{"a", "b", "c"}, grid[0])
	assert.Equal(t, []any{"1", "2", ""}, grid[1])
	assert.Equal(t, []any{"4", "", "3"}, grid[2])
}

func TestSheetsValuesToRows_HandlesRaggedRowsAndBlankHeaders(t *testing.T) {
	values := [][]any{
		{"Email", "", "Company", "Status"},
		{"ada@example.com", "ignored", "Acme"}, // missing trailing "Status"
		{"grace@example.com"},                  // ragged short row
	}

	rows := SheetsValuesToRows(values)
	require.Len(t, rows, 2)
	assert.Equal(t, map[string]any{
		"Email":   "ada@example.com",
		"Company": "Acme",
		"Status":  "",
	}, rows[0])
	assert.Equal(t, map[string]any{
		"Email":   "grace@example.com",
		"Company": "",
		"Status":  "",
	}, rows[1])

	// Empty or header-only grids return empty slice
	assert.Empty(t, SheetsValuesToRows(nil))
	assert.Empty(t, SheetsValuesToRows([][]any{{"Email", "Company"}}))
}

func TestColumnIndexToA1_AndFormatA1Range(t *testing.T) {
	colCases := []struct {
		idx  int
		want string
	}{
		{1, "A"},
		{2, "B"},
		{26, "Z"},
		{27, "AA"},
		{52, "AZ"},
		{53, "BA"},
		{702, "ZZ"},
		{703, "AAA"},
	}
	for _, tc := range colCases {
		got, err := ColumnIndexToA1(tc.idx)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}

	_, err := ColumnIndexToA1(0)
	require.Error(t, err)
	_, err = ColumnIndexToA1(-5)
	require.Error(t, err)

	r, err := FormatA1Range("Sheet1", 1, 1, 4, 100)
	require.NoError(t, err)
	assert.Equal(t, "Sheet1!A1:D100", r)

	r, err = FormatA1Range("Q4 Leads", 2, 2, 27, 50)
	require.NoError(t, err)
	assert.Equal(t, "'Q4 Leads'!B2:AA50", r)

	r, err = FormatA1Range("Bob's Sheet", 1, 1, 1, 1)
	require.NoError(t, err)
	assert.Equal(t, "'Bob''s Sheet'!A1", r)

	r, err = FormatA1Range("", 1, 2, 3, 4)
	require.NoError(t, err)
	assert.Equal(t, "A2:C4", r)

	// Invalid coordinates rejected
	_, err = FormatA1Range("Sheet1", 3, 1, 2, 5)
	require.Error(t, err)
	_, err = FormatA1Range("Sheet1", 1, 5, 2, 3)
	require.Error(t, err)
	_, err = FormatA1Range("Sheet1", 1, 0, 2, 3)
	require.Error(t, err)
}

func TestChunkSheetsRows_AndChunkSheetsA1Ranges(t *testing.T) {
	rows := []map[string]any{
		{"Email": "a@example.com", "Note": "=1+1"},
		{"Email": "b@example.com", "Note": "ok"},
		{"Email": "c@example.com", "Note": "+cmd"},
		{"Email": "d@example.com", "Note": "fine"},
		{"Email": "e@example.com", "Note": "last"},
	}

	chunks, err := ChunkSheetsRows([]string{"Email", "Note"}, rows, SheetsValueInputUserEntered, true, 2, 1024*1024)
	require.NoError(t, err)
	require.Len(t, chunks, 3)
	// Chunk 0 includes header + 1 data row (total 2 <= maxRowsPerChunk); formulas sanitized
	assert.Len(t, chunks[0], 2)
	assert.Equal(t, []any{"Email", "Note"}, chunks[0][0])
	assert.Equal(t, "'=1+1", chunks[0][1][1])
	// Chunk 1 has 2 data rows and formula sanitized
	assert.Len(t, chunks[1], 2)
	assert.Equal(t, "'+cmd", chunks[1][1][1])
	// Chunk 2 has 2 data rows
	assert.Len(t, chunks[2], 2)

	ranges, err := ChunkSheetsA1Ranges("Q4 Leads", 1, 5, 2, 11, 4)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"'Q4 Leads'!A2:E5",
		"'Q4 Leads'!A6:E9",
		"'Q4 Leads'!A10:E11",
	}, ranges)
}
