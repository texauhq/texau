package processor

import (
	"encoding/json"
	"fmt"
	neturl "net/url"
	"sort"
	"strings"
	"unicode"

	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
)

const (
	// SheetsValueInputRaw inserts values verbatim without formula evaluation.
	SheetsValueInputRaw = "RAW"

	// SheetsValueInputUserEntered parses values as if typed into the Sheets UI (evaluates formulas).
	SheetsValueInputUserEntered = "USER_ENTERED"
)

// SanitizeSheetsCellValue neutralizes spreadsheet formula injection (CSV/Sheets injection)
// when writing untrusted data to Google Sheets.
//
// Fail-closed default: empty or unknown valueInputOption (anything other than "RAW",
// case-insensitive) is treated as "USER_ENTERED" so formula-injection sanitization is applied.
// Any string beginning with '=', '+', '-', '@', '\t', or '\r' is prefixed with a single
// quote (') so Google Sheets treats it as a literal text value rather than an executable
// formula. Non-string scalar values (numbers, booleans) pass through unchanged; nil becomes "".
// Composite values (maps/slices) are JSON-encoded and sanitized as strings.
func SanitizeSheetsCellValue(val any, valueInputOption string) any {
	if val == nil {
		return ""
	}

	userEntered := !strings.EqualFold(strings.TrimSpace(valueInputOption), SheetsValueInputRaw)

	switch v := val.(type) {
	case string:
		if userEntered && isFormulaInjectionPrefix(v) {
			return "'" + v
		}
		return v
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			s := fmt.Sprintf("%v", v)
			if userEntered && isFormulaInjectionPrefix(s) {
				return "'" + s
			}
			return s
		}
		s := string(b)
		if userEntered && isFormulaInjectionPrefix(s) {
			return "'" + s
		}
		return s
	}
}

func isFormulaInjectionPrefix(s string) bool {
	if s == "" {
		return false
	}
	// Spreadsheets ignore leading whitespace, control characters and a BOM, so look past them.
	trimmed := strings.TrimLeftFunc(s, func(r rune) bool {
		return r == '\ufeff' || unicode.IsSpace(r) || unicode.IsControl(r)
	})
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r', '\n', 0:
		return true
	}
	return trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0]))
}

// sanitizeSheetsWriteBody neutralizes formula injection in the "values" grid of a Google
// Sheets values write (append or update). The Sheets API evaluates formulas unless
// valueInputOption=RAW, so every cell is run through SanitizeSheetsCellValue. Bodies for any
// other URL pass through unchanged.
func sanitizeSheetsWriteBody(rawURL string, body interface{}) interface{} {
	if !strings.HasPrefix(rawURL, "https://sheets.googleapis.com/v4/spreadsheets/") || !strings.Contains(rawURL, "/values/") {
		return body
	}
	m, ok := body.(map[string]interface{})
	if !ok {
		return body
	}
	option := ""
	if u, err := neturl.Parse(rawURL); err == nil {
		option = u.Query().Get("valueInputOption")
	}
	switch rows := m["values"].(type) {
	case [][]interface{}:
		for _, row := range rows {
			for i, cell := range row {
				row[i] = SanitizeSheetsCellValue(cell, option)
			}
		}
	case []interface{}:
		for _, r := range rows {
			if row, ok := r.([]interface{}); ok {
				for i, cell := range row {
					row[i] = SanitizeSheetsCellValue(cell, option)
				}
			}
		}
	}
	return m
}

// RowsToSheetsValues translates TexAu typed row maps into a Google Sheets 2D values grid
// aligned to headers. When headers is empty, deterministic sorted keys across all rows are used.
// Every cell is passed through SanitizeSheetsCellValue with valueInputOption.
func RowsToSheetsValues(
	headers []string,
	rows []map[string]any,
	valueInputOption string,
	includeHeaderRow bool,
) [][]any {
	resolvedHeaders := headers
	if len(resolvedHeaders) == 0 && len(rows) > 0 {
		keySet := make(map[string]struct{})
		for _, row := range rows {
			for k := range row {
				keySet[k] = struct{}{}
			}
		}
		resolvedHeaders = make([]string, 0, len(keySet))
		for k := range keySet {
			resolvedHeaders = append(resolvedHeaders, k)
		}
		sort.Strings(resolvedHeaders)
	}

	capacity := len(rows)
	if includeHeaderRow && len(resolvedHeaders) > 0 {
		capacity++
	}
	grid := make([][]any, 0, capacity)

	if includeHeaderRow && len(resolvedHeaders) > 0 {
		headerRow := make([]any, len(resolvedHeaders))
		for i, h := range resolvedHeaders {
			headerRow[i] = SanitizeSheetsCellValue(h, valueInputOption)
		}
		grid = append(grid, headerRow)
	}

	for _, row := range rows {
		outRow := make([]any, len(resolvedHeaders))
		for i, h := range resolvedHeaders {
			if row == nil {
				outRow[i] = ""
				continue
			}
			v, exists := row[h]
			if !exists {
				outRow[i] = ""
				continue
			}
			outRow[i] = SanitizeSheetsCellValue(v, valueInputOption)
		}
		grid = append(grid, outRow)
	}

	return grid
}

// SheetsValuesToRows translates a Google Sheets 2D values grid (where row 0 is the header row)
// into a slice of TexAu typed row maps. Ragged trailing columns (trimmed by Sheets API) are
// filled with "" so every row has consistent keys for all non-empty headers.
func SheetsValuesToRows(values [][]any) []map[string]any {
	if len(values) < 2 {
		return []map[string]any{}
	}

	rawHeaders := values[0]
	headers := make([]string, len(rawHeaders))
	for i, h := range rawHeaders {
		if h == nil {
			continue
		}
		headers[i] = strings.TrimSpace(fmt.Sprintf("%v", h))
	}

	rows := make([]map[string]any, 0, len(values)-1)
	for _, rawRow := range values[1:] {
		rowMap := make(map[string]any, len(headers))
		for colIdx, header := range headers {
			if header == "" {
				continue
			}
			if colIdx < len(rawRow) && rawRow[colIdx] != nil {
				rowMap[header] = rawRow[colIdx]
			} else {
				rowMap[header] = ""
			}
		}
		rows = append(rows, rowMap)
	}

	return rows
}

// ColumnIndexToA1 converts a 1-based column index to its A1 spreadsheet column label
// (e.g., 1 -> "A", 26 -> "Z", 27 -> "AA", 702 -> "ZZ", 703 -> "AAA").
func ColumnIndexToA1(colIndex int) (string, error) {
	if colIndex <= 0 {
		return "", fmt.Errorf("sheets column index must be >= 1, got %d", colIndex)
	}
	var buf []byte
	n := colIndex
	for n > 0 {
		n--
		buf = append(buf, byte('A'+(n%26)))
		n /= 26
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf), nil
}

// FormatA1Range formats 1-based inclusive coordinates into a Google Sheets A1 range string
// (e.g., "Sheet1!A1:D100" or "'Q4 Leads'!B2:E50"). Single-cell ranges omit the colon suffix.
func FormatA1Range(sheetName string, startCol, startRow, endCol, endRow int) (string, error) {
	if startRow <= 0 || endRow <= 0 {
		return "", fmt.Errorf("sheets row indices must be >= 1 (got startRow=%d, endRow=%d)", startRow, endRow)
	}
	if endCol < startCol {
		return "", fmt.Errorf("sheets endCol (%d) must be >= startCol (%d)", endCol, startCol)
	}
	if endRow < startRow {
		return "", fmt.Errorf("sheets endRow (%d) must be >= startRow (%d)", endRow, startRow)
	}

	startColA1, err := ColumnIndexToA1(startCol)
	if err != nil {
		return "", err
	}
	endColA1, err := ColumnIndexToA1(endCol)
	if err != nil {
		return "", err
	}

	cellRange := fmt.Sprintf("%s%d", startColA1, startRow)
	if startCol != endCol || startRow != endRow {
		cellRange = fmt.Sprintf("%s%d:%s%d", startColA1, startRow, endColA1, endRow)
	}

	trimmedSheet := strings.TrimSpace(sheetName)
	if trimmedSheet == "" {
		return cellRange, nil
	}
	return formatSheetPrefix(trimmedSheet) + "!" + cellRange, nil
}

func formatSheetPrefix(sheetName string) string {
	needsQuoting := false
	for _, r := range sheetName {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			needsQuoting = true
			break
		}
	}
	if !needsQuoting {
		return sheetName
	}
	escaped := strings.ReplaceAll(sheetName, "'", "''")
	return "'" + escaped + "'"
}

// ChunkSheetsRows translates rows into sanitized Google Sheets 2D grids split into bounded chunks.
// When includeHeaderRow is true, the header row is prepended to the first chunk only and counted
// against chunk 0's row and byte limits.
func ChunkSheetsRows(
	headers []string,
	rows []map[string]any,
	valueInputOption string,
	includeHeaderRow bool,
	maxRowsPerChunk int,
	maxBytesPerChunk int,
) ([][][]any, error) {
	resolvedHeaders := headers
	if len(resolvedHeaders) == 0 && len(rows) > 0 {
		keySet := make(map[string]struct{})
		for _, row := range rows {
			for k := range row {
				keySet[k] = struct{}{}
			}
		}
		resolvedHeaders = make([]string, 0, len(keySet))
		for k := range keySet {
			resolvedHeaders = append(resolvedHeaders, k)
		}
		sort.Strings(resolvedHeaders)
	}

	if len(rows) == 0 {
		if includeHeaderRow && len(resolvedHeaders) > 0 {
			return [][][]any{RowsToSheetsValues(resolvedHeaders, nil, valueInputOption, true)}, nil
		}
		return nil, nil
	}

	cfg := (engines.ChunkConfig{
		MaxItemsPerChunk: maxRowsPerChunk,
		MaxBytesPerChunk: maxBytesPerChunk,
	}).Normalized()

	fullGrid := RowsToSheetsValues(resolvedHeaders, rows, valueInputOption, false)
	if !includeHeaderRow || len(resolvedHeaders) == 0 {
		return engines.SplitItemsIntoChunks(fullGrid, cfg)
	}

	headerGrid := RowsToSheetsValues(resolvedHeaders, nil, valueInputOption, true)
	headerRow := headerGrid[0]
	headerBytes, err := json.Marshal(headerRow)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal sheets header row: %w", err)
	}
	if len(headerBytes)+2 > cfg.MaxBytesPerChunk {
		return nil, fmt.Errorf("%w: header row exceeds max chunk bytes (%d > %d)", engines.ErrBatchItemExceedsMaxBytes, len(headerBytes)+2, cfg.MaxBytesPerChunk)
	}

	// Build chunk 0 with headerRow accounted for inside MaxItemsPerChunk and MaxBytesPerChunk.
	chunk0 := [][]any{headerRow}
	chunk0Bytes := 2 + len(headerBytes)
	dataStart := 0
	for dataStart < len(fullGrid) && len(chunk0) < cfg.MaxItemsPerChunk {
		rowBytes, mErr := json.Marshal(fullGrid[dataStart])
		if mErr != nil {
			return nil, fmt.Errorf("failed to marshal sheets row %d: %w", dataStart, mErr)
		}
		if chunk0Bytes+1+len(rowBytes) > cfg.MaxBytesPerChunk {
			break
		}
		chunk0 = append(chunk0, fullGrid[dataStart])
		chunk0Bytes += 1 + len(rowBytes)
		dataStart++
	}

	chunks := [][][]any{chunk0}
	if dataStart < len(fullGrid) {
		rest, rErr := engines.SplitItemsIntoChunks(fullGrid[dataStart:], cfg)
		if rErr != nil {
			return nil, rErr
		}
		chunks = append(chunks, rest...)
	}
	return chunks, nil
}

// ChunkSheetsA1Ranges splits a large inclusive row range into bounded A1 range strings.
func ChunkSheetsA1Ranges(sheetName string, startCol, endCol, startRow, endRow, chunkRows int) ([]string, error) {
	if chunkRows <= 0 {
		chunkRows = engines.DefaultBatchMaxItems
	}
	if startRow <= 0 || endRow < startRow {
		return nil, fmt.Errorf("invalid sheets row range %d..%d", startRow, endRow)
	}
	var ranges []string
	for cur := startRow; cur <= endRow; cur += chunkRows {
		end := cur + chunkRows - 1
		if end > endRow {
			end = endRow
		}
		r, err := FormatA1Range(sheetName, startCol, cur, endCol, end)
		if err != nil {
			return nil, err
		}
		ranges = append(ranges, r)
	}
	return ranges, nil
}
