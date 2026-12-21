package mcpbridge

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	// maxImportFileBytes is the largest CSV file import_rows reads.
	maxImportFileBytes = 20 << 20
	// maxImportRows is the most data rows one import_rows call writes.
	maxImportRows = 10000
	// maxImportColumns is the most CSV columns import_rows maps.
	maxImportColumns = 200
	// importBatchRows is the most rows per POST /rows (CreateTableRowRequest allows 1000).
	importBatchRows = 1000
	// importBatchCells is the most cells per PATCH /cells/bulk (BulkUpdateCellsRequest allows 5000).
	importBatchCells = 5000
	// importBatchBytes caps the cell text in one PATCH /cells/bulk body.
	importBatchBytes = 2 << 20
	maxSkippedListed = 20
	maxEmptyRowIDs   = 100
	maxHeaderListed  = 50
	maxHeaderBytes   = 64
)

func importTool(cfg Config, c *Client) Tool {
	return Tool{
		Name: "import_rows",
		Description: "Import rows from a CSV file in the import folder the person chose (TEXAU_MCP_IMPORT_DIR) into a " +
			"table. path is a .csv file in that folder, absolute or relative to it (at most 20 MB); files elsewhere are " +
			"refused, so ask the person to copy the file there. The first line is the header. Headers match plain columns by name, or pass mapping " +
			"(header to column id or name). Up to 10,000 rows per call (max_rows); skip_rows resumes after a failure. " +
			"Rows with the wrong number of fields, no mapped values, invalid UTF-8 or a value over 32 KB are skipped " +
			"and listed. Auto-run rules as update_cells (TEXAU_MCP_ALLOW_AUTO_RUN plus allow_auto_run, then estimated and capped; " +
			"checked again before every batch). On a table with an active schedule or incoming webhook and any paid column, the import is " +
			"refused (scheduled_table_refused) unless TEXAU_MCP_ALLOW_AUTO_RUN is set and acknowledge_scheduled_table is true; then what one " +
			"scheduled run would spend on all the rows is estimated and capped once, before the first batch. Rows are written in " +
			"batches and never retried: on failure the result says how many rows landed (or, after a lost answer, " +
			"that the last batch's outcome is unknown: check with read_rows before resuming). The result has counts and " +
			"header names only, no cell values.",
		InputSchema: objectSchema(map[string]any{
			"table_id": uuidProperty("Table ID from list_tables or create_table."),
			"path":     map[string]any{"type": "string", "description": "The .csv file in the import folder: an absolute path, or a name relative to the folder."},
			"mapping": map[string]any{
				"type":                 "object",
				"additionalProperties": map[string]any{"type": "string"},
				"description":          "CSV header to column id or display name. Omit to match headers to column names.",
			},
			"max_rows":                    map[string]any{"type": "integer", "minimum": 1, "maximum": maxImportRows, "description": "Import at most this many data rows."},
			"skip_rows":                   map[string]any{"type": "integer", "minimum": 0, "description": "Data rows to skip first (resumeSkipRows from a failed import)."},
			"allow_auto_run":              map[string]any{"type": "boolean", "description": "Confirm an import that makes the server auto-run paid columns. Works only when TEXAU_MCP_ALLOW_AUTO_RUN=true; the auto-run is then estimated and capped."},
			"acknowledge_scheduled_table": acknowledgeScheduleProp(),
			"workspace_id":                uuidProperty(workspaceIDDescription),
		}, "table_id", "path"),
		Handler: importRowsHandler(cfg, c),
	}
}

type importRowsArgs struct {
	TableID             string            `json:"table_id"`
	Path                string            `json:"path"`
	Mapping             map[string]string `json:"mapping"`
	MaxRows             *float64          `json:"max_rows"`
	SkipRows            *float64          `json:"skip_rows"`
	AllowAutoRun        bool              `json:"allow_auto_run"`
	AcknowledgeSchedule bool              `json:"acknowledge_scheduled_table"`
	WorkspaceID         string            `json:"workspace_id"`
}

// csvFile is a parsed CSV: the header and the data records with their line numbers.
type csvFile struct {
	header        []string
	records       [][]string
	lines         []int
	more          bool // records exist past the ones read
	skippedBefore int  // records skipped by skip_rows
}

// readCSVFile checks and parses the file at path, which must resolve inside importDir (see
// resolveImportPath). It reads skip+limit records and notes whether more follow.
func readCSVFile(importDir, path string, skip, limit int) (*csvFile, error) {
	f, info, err := openImportFile(importDir, path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if info.Size() > maxImportFileBytes {
		return nil, invalidArgs(fmt.Sprintf("the file is over %d MB, the most import_rows reads", maxImportFileBytes>>20))
	}
	data, err := io.ReadAll(io.LimitReader(f, maxImportFileBytes+1))
	if err != nil {
		return nil, invalidArgs("cannot read path")
	}
	if len(data) > maxImportFileBytes {
		return nil, invalidArgs(fmt.Sprintf("the file is over %d MB, the most import_rows reads", maxImportFileBytes>>20))
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, invalidArgs("file is empty")
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	parseErr := func(err error) error {
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			return invalidArgs(fmt.Sprintf("CSV error on line %d, column %d: %s", pe.Line, pe.Column, pe.Err.Error()))
		}
		return invalidArgs("file is not valid CSV")
	}
	header, err := r.Read()
	if err != nil {
		return nil, parseErr(err)
	}
	if len(header) > maxImportColumns {
		return nil, invalidArgs(fmt.Sprintf("header has %d columns; at most %d", len(header), maxImportColumns))
	}
	seen := map[string]bool{}
	for i, h := range header {
		h = strings.TrimSpace(h)
		if h == "" {
			return nil, invalidArgs(fmt.Sprintf("header column %d is empty; the first line must name every column", i+1))
		}
		if !utf8.ValidString(h) {
			return nil, invalidArgs(fmt.Sprintf("header column %d is not valid UTF-8", i+1))
		}
		key := strings.ToLower(h)
		if seen[key] {
			return nil, invalidArgs(fmt.Sprintf("header column %d repeats an earlier header name", i+1))
		}
		seen[key] = true
		header[i] = h
	}
	out := &csvFile{header: header}
	for index := 0; ; index++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, parseErr(err)
		}
		if index < skip {
			out.skippedBefore++
			continue
		}
		if len(out.records) == limit {
			out.more = true
			break
		}
		line, _ := r.FieldPos(0)
		out.records = append(out.records, rec)
		out.lines = append(out.lines, line)
	}
	if len(out.records) == 0 {
		if out.skippedBefore > 0 {
			return nil, invalidArgs("no data rows after skip_rows")
		}
		return nil, invalidArgs("file has a header but no data rows")
	}
	return out, nil
}

type importTarget struct {
	header int
	column responses.ColumnResponse
}

// importMapping pairs CSV headers with plain (static) columns.
func importMapping(file *csvFile, columns []responses.ColumnResponse, mapping map[string]string) ([]importTarget, []string, error) {
	ix := columnIndex{cols: columns}
	headerIdx := map[string]int{}
	for i, h := range file.header {
		headerIdx[strings.ToLower(h)] = i
	}
	usable := func(col responses.ColumnResponse) error {
		if col.ColumnType != "static" || (col.ParentColumnID != nil && *col.ParentColumnID != "") {
			return invalidArgs("column " + strconv.Quote(validPrefix(col.DisplayName, 100)) + " is not a plain input column; import_rows writes only plain (text) columns")
		}
		return nil
	}
	var targets []importTarget
	used := map[string]string{}
	mapped := map[int]bool{}
	if mapping != nil {
		if len(mapping) == 0 {
			return nil, nil, invalidArgs("mapping is empty")
		}
		for header, ref := range mapping {
			i, ok := headerIdx[strings.ToLower(strings.TrimSpace(header))]
			if !ok {
				return nil, nil, invalidArgs("mapping names header " + strconv.Quote(validPrefix(header, 100)) + ", which the file does not have")
			}
			col, err := ix.resolve(ref)
			if err != nil {
				return nil, nil, invalidArgs("mapping." + validPrefix(header, 100) + ": " + err.(*ToolError).Message)
			}
			if err := usable(col); err != nil {
				return nil, nil, err
			}
			if other, dup := used[col.ID]; dup {
				return nil, nil, invalidArgs("headers " + strconv.Quote(other) + " and " + strconv.Quote(validPrefix(header, 100)) + " both map to column " + col.ID)
			}
			used[col.ID] = validPrefix(header, 100)
			targets = append(targets, importTarget{header: i, column: col})
			mapped[i] = true
		}
	} else {
		for i, h := range file.header {
			col, err := ix.resolve(h)
			if err != nil {
				continue
			}
			if usable(col) != nil {
				continue
			}
			if _, dup := used[col.ID]; dup {
				continue
			}
			used[col.ID] = h
			targets = append(targets, importTarget{header: i, column: col})
			mapped[i] = true
		}
		if len(targets) == 0 {
			return nil, nil, invalidArgs("no CSV header matches a plain column name in this table; pass mapping (call get_table_schema for the columns)")
		}
	}
	// Keep the file's column order so batches are stable.
	sortTargets(targets)
	var unmapped []string
	for i, h := range file.header {
		if !mapped[i] {
			unmapped = append(unmapped, h)
		}
	}
	return targets, unmapped, nil
}

func sortTargets(t []importTarget) {
	for i := 1; i < len(t); i++ {
		for j := i; j > 0 && t[j].header < t[j-1].header; j-- {
			t[j], t[j-1] = t[j-1], t[j]
		}
	}
}

type importRow struct {
	record int // index among data records, counting skip_rows
	cells  []string
	size   int
}

type skippedRow struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

func importRowsHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args importRowsArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		tableID, err := parseUUID("table_id", args.TableID)
		if err != nil {
			return nil, err
		}
		skip, err := nonNegativeInt("skip_rows", args.SkipRows, 0)
		if err != nil {
			return nil, err
		}
		limit, err := positiveInt("max_rows", args.MaxRows, maxImportRows)
		if err != nil {
			return nil, err
		}
		if limit > maxImportRows {
			return nil, invalidArgs("max_rows must be at most " + strconv.Itoa(maxImportRows))
		}
		file, err := readCSVFile(cfg.ImportDir, args.Path, skip, limit)
		if err != nil {
			return nil, err
		}
		if file.more && args.MaxRows == nil {
			return nil, invalidArgs(fmt.Sprintf("file has more than %d data rows; pass max_rows (and skip_rows for the next part)", maxImportRows))
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		table, err := getTable(ctx, c, tableID, workspaceID)
		if err != nil {
			return nil, err
		}
		targets, unmapped, err := importMapping(file, table.Columns, args.Mapping)
		if err != nil {
			return nil, err
		}
		columnIDs := make([]string, 0, len(targets))
		for _, t := range targets {
			columnIDs = append(columnIDs, t.column.ID)
		}

		// Check every row before writing any.
		var rows []importRow
		var skipped []skippedRow
		skippedCount := 0
		skipRow := func(line int, reason string) {
			skippedCount++
			if len(skipped) < maxSkippedListed {
				skipped = append(skipped, skippedRow{Line: line, Reason: reason})
			}
		}
		for n, rec := range file.records {
			line := file.lines[n]
			if len(rec) != len(file.header) {
				skipRow(line, fmt.Sprintf("has %d fields; the header has %d", len(rec), len(file.header)))
				continue
			}
			cells := make([]string, len(targets))
			empty, bad := true, ""
			size := 0
			for i, t := range targets {
				v := rec[t.header]
				switch {
				case !utf8.ValidString(v):
					bad = "a value is not valid UTF-8"
				case len(v) > maxCellWriteBytes:
					bad = fmt.Sprintf("a value is over %d bytes", maxCellWriteBytes)
				}
				if strings.TrimSpace(v) != "" {
					empty = false
				}
				cells[i] = v
				size += len(v)
			}
			if bad != "" {
				skipRow(line, bad)
				continue
			}
			if empty {
				skipRow(line, "every mapped value is empty")
				continue
			}
			rows = append(rows, importRow{record: skip + n, cells: cells, size: size})
		}
		if skipped == nil {
			skipped = []skippedRow{}
		}
		// rowCols lists, per row, the columns it writes (empty values are not written).
		rowCols := make([][]string, len(rows))
		for i, r := range rows {
			for j, t := range targets {
				if r.cells[j] != "" {
					rowCols[i] = append(rowCols[i], t.column.ID)
				}
			}
		}
		// Every imported row on a table with a schedule or webhook is run by it: gated and priced
		// once, for all rows, before the first batch.
		scheduled, err := chargeScheduledRows(ctx, cfg, c, workspaceID, table, args.AcknowledgeSchedule, len(rows), 0)
		if err != nil {
			return nil, err
		}
		autoRuns, err := checkAutoRunWriteOn(ctx, cfg, c, workspaceID, table, scheduled.state, columnIDs, args.AllowAutoRun, rowCols)
		if err == nil && autoRuns.paid {
			err = c.requireTokenScope(ctx, "runs:execute", "to price the auto-runs the imported rows start")
		}
		if err != nil {
			scheduled.reserved.release()
			return nil, err
		}

		// The result carries counts and header and column names only, never cell values. Names
		// are untrusted file and table text: capped in count and length, under data.
		mappingOut := make([]map[string]any, 0, min(len(targets), maxHeaderListed))
		for i, t := range targets {
			if i == maxHeaderListed {
				break
			}
			mappingOut = append(mappingOut, map[string]any{
				"header":     validPrefix(file.header[t.header], maxHeaderBytes),
				"columnId":   t.column.ID,
				"columnName": validPrefix(t.column.DisplayName, maxHeaderBytes),
			})
		}
		unmappedOut := make([]string, 0, min(len(unmapped), maxHeaderListed))
		for _, h := range unmapped[:min(len(unmapped), maxHeaderListed)] {
			unmappedOut = append(unmappedOut, validPrefix(h, maxHeaderBytes))
		}
		data := map[string]any{"unmappedHeaders": unmappedOut}
		result := map[string]any{
			"skipped":          skippedCount,
			"skippedRows":      skipped,
			"stoppedAtMaxRows": file.more,
			"mappedColumns":    len(targets),
			"unmappedColumns":  len(unmapped),
			"notice":           UntrustedNotice,
			"data":             data,
		}
		fitListIn(result, data, "mapping", mappingOut)

		imported, batches := 0, 0
		credits := 0.0
		for start := 0; start < len(rows); {
			end, cells, bytesInBatch := start, 0, 0
			for end < len(rows) && end-start < importBatchRows &&
				cells+len(targets) <= importBatchCells &&
				(end == start || bytesInBatch+rows[end].size <= importBatchBytes) {
				cells += len(targets)
				bytesInBatch += rows[end].size
				end++
			}
			batch := rows[start:end]
			fail := func(err error, emptyRowIDs []string) *ToolResult {
				code, msg := errorCode(err)
				ids := emptyRowIDs
				if len(ids) > maxEmptyRowIDs {
					ids = ids[:maxEmptyRowIDs]
				}
				if ids == nil {
					ids = []string{}
				}
				msg = lastRequestOnly(msg)
				resume := fmt.Sprintf("Do not start the import over: rows already imported stay. To continue, call "+
					"import_rows again with skip_rows %d.", batch[0].record)
				if len(emptyRowIDs) > 0 {
					resume = fmt.Sprintf("Do not start the import over: rows already imported stay. Batch %d left %d empty "+
						"row(s) (emptyRowIds): write that batch's values into them with update_cells, then call import_rows "+
						"again with skip_rows %d.", batches+1, len(emptyRowIDs), batch[len(batch)-1].record+1)
				}
				out := map[string]any{
					"code": code,
					"message": fmt.Sprintf("imported %d of %d rows, then batch %d failed: %s. %s", imported, len(rows),
						batches+1, msg, resume),
					"imported":         imported,
					"emptyRowsCreated": len(emptyRowIDs),
					"emptyRowIds":      ids,
					"resumeSkipRows":   batch[0].record,
				}
				if isOutcomeUnknown(err) {
					// The batch's rows or values may have landed. Resuming from its start could
					// write it twice, so there is no single resume point: the agent checks first.
					next := batch[len(batch)-1].record + 1
					out["message"] = fmt.Sprintf("imported %d of %d rows; batch %d (%d rows) got no answer, so whether it was "+
						"written is unknown. Check with read_rows (the table's row count and its last rows) before resuming: "+
						"if the batch's values are there, resume with skip_rows %d; if not, resume with skip_rows %d "+
						"(empty rows the batch created may remain).", imported, len(rows), batches+1, len(batch), next, batch[0].record)
					out["resumeSkipRows"] = nil
					out["resumeSkipRowsIfWritten"] = next
					out["resumeSkipRowsIfNotWritten"] = batch[0].record
					out["outcomeUnknown"] = true
					if emptyRowIDs == nil {
						out["emptyRowsCreated"] = nil
					}
				}
				for k, v := range result {
					out[k] = v
				}
				if imported > 0 || len(emptyRowIDs) > 0 {
					out["partial"] = true
				}
				if len(emptyRowIDs) > 0 && !isOutcomeUnknown(err) {
					out["resumeSkipRowsAfterFillingEmptyRows"] = batch[len(batch)-1].record + 1
				}
				if imported == 0 && emptyRowIDs == nil && !isOutcomeUnknown(err) {
					// Nothing reached the table: the scheduled run has nothing new to spend on.
					scheduled.reserved.release()
				}
				scheduled.addTo(out)
				return &ToolResult{IsError: true, Structured: addUpstreamNotice(out, err)}
			}

			// The table can change between batches (a person turns auto-run on, or a schedule):
			// check it again.
			if batches > 0 {
				if autoRuns, err = checkAutoRunWrite(ctx, cfg, c, tableID, workspaceID, columnIDs, args.AllowAutoRun, rowCols[:end]); err != nil {
					return fail(err, nil), nil
				}
				if autoRuns.paid {
					if err := c.requireTokenScope(ctx, "runs:execute", "to price the auto-runs the imported rows start"); err != nil {
						return fail(err, nil), nil
					}
				}
				if !scheduled.charged {
					now, err := getTable(ctx, c, tableID, workspaceID)
					if err != nil {
						return fail(err, nil), nil
					}
					if scheduled, err = chargeScheduledRows(ctx, cfg, c, workspaceID, now, args.AcknowledgeSchedule, len(rows)-start, credits); err != nil {
						return fail(err, nil), nil
					}
				}
			}
			// AddRowsToTable writes 201 {"message","data": []TableRowResponse}. Never retried.
			var created []responses.TableRowResponse
			if err := c.DoPaced(ctx, http.MethodPost, "/tables/"+tableID+"/rows", nil, workspaceID, requests.CreateTableRowRequest{Count: len(batch)}, &created); err != nil {
				return fail(err, nil), nil
			}
			rowIDs := make([]string, 0, len(created))
			for _, r := range created {
				rowIDs = append(rowIDs, r.ID)
			}
			if len(rowIDs) != len(batch) {
				return fail(fmt.Errorf("asked for %d rows, the server created %d", len(batch), len(rowIDs)), rowIDs), nil
			}
			var reserved *reservation
			if autoRuns.paid {
				var triggered []string
				for _, i := range triggerRowIndexes(autoRuns.columns, rowCols[start:end]) {
					triggered = append(triggered, rowIDs[i])
				}
				spent, r, err := priceAutoRun(ctx, cfg, c, tableID, workspaceID, autoRuns, triggered, credits+scheduled.credits)
				if err != nil {
					return fail(err, rowIDs), nil
				}
				reserved = r
				credits += spent
			}
			edits := make([]requests.BulkCellEdit, 0, cells)
			for i, r := range batch {
				for j, t := range targets {
					if r.cells[j] == "" {
						continue
					}
					edits = append(edits, requests.BulkCellEdit{RowID: rowIDs[i], ColumnID: t.column.ID, Value: r.cells[j]})
				}
			}
			patch := requests.BulkUpdateCellsRequest{ClientRequestID: uuid.NewString(), Source: "paste", Atomic: true, Edits: edits}
			// UpdateCellsBulk writes BulkUpdateCellsResponse directly. Atomic: all cells or none.
			var resp responses.BulkUpdateCellsResponse
			err = c.DoRawPaced(ctx, http.MethodPatch, "/tables/"+tableID+"/cells/bulk", nil, workspaceID, patch, &resp)
			reserved.settle(err)
			if err != nil {
				return fail(err, rowIDs), nil
			}
			imported += len(batch)
			batches++
			start = end
		}
		result["imported"] = imported
		result["batches"] = batches
		addAutoRunNote(result, autoRuns, credits)
		addScheduleNote(result, scheduled.state)
		scheduled.addTo(result)
		return &ToolResult{Structured: result}, nil
	}
}
