package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	maxUpdateCellsEdits = 500
	maxAddRowsCount     = 100
	maxAddRowsEdits     = 5000
	maxCellWriteBytes   = 32768
	maxRunColumnIDs     = 20
	maxRunRowLimit      = 1000
	maxRunRowIDs        = 1000
	manualRunJobType    = "table_execution"
)

type orgCache struct {
	mu          sync.Mutex
	byWorkspace map[string]string
}

func newOrgCache() *orgCache {
	return &orgCache{byWorkspace: map[string]string{}}
}

func (o *orgCache) resolve(ctx context.Context, c *Client, workspaceID string) (string, error) {
	if c.apiMode() {
		// A token cannot read its organization; the server bills the one of the token's workspace.
		return nilOrganizationID, nil
	}
	key := strings.ToLower(workspaceID)
	o.mu.Lock()
	if orgID, ok := o.byWorkspace[key]; ok && orgID != "" {
		o.mu.Unlock()
		return orgID, nil
	}
	o.mu.Unlock()

	var workspaces []responses.WorkspaceResponse
	if err := c.DoPaced(ctx, http.MethodGet, "/workspaces", nil, "", nil, &workspaces); err != nil {
		return "", err
	}

	o.mu.Lock()
	for _, ws := range workspaces {
		if ws.ID != "" && ws.OrgID != "" {
			o.byWorkspace[strings.ToLower(ws.ID)] = ws.OrgID
		}
	}
	orgID := o.byWorkspace[key]
	o.mu.Unlock()

	if orgID == "" {
		return "", &ToolError{
			Code:    "not_found",
			Message: "workspace not found in workspace list; call list_workspaces to check access",
		}
	}
	return orgID, nil
}

func writeTools(cfg Config, c *Client, orgs *orgCache) []Tool {
	uncappedCosts := "AI and provider costs billed to your own keys are not included in credits and are limited only by the row cap. "
	if cfg.PlatformProviders {
		uncappedCosts = "Costs in an account you connected for another tool are not included in credits and are limited only by the row cap. "
	}
	tableIDProp := uuidProperty("Table ID from list_tables.")
	workspaceProp := uuidProperty(workspaceIDDescription)
	cellValueProp := map[string]any{
		"type":        []string{"string", "number", "boolean", "null"},
		"description": "Cell value: string (up to 32768 bytes), number, boolean, or null to clear.",
	}
	runColumnIDsProp := map[string]any{
		"type":        "array",
		"minItems":    1,
		"maxItems":    maxRunColumnIDs,
		"description": "Runnable column IDs from get_table_schema (1 to 20).",
		"items":       uuidProperty("Column ID from get_table_schema."),
	}
	runRowLimitProp := map[string]any{
		"type":        "integer",
		"minimum":     1,
		"maximum":     maxRunRowLimit,
		"description": "Maximum number of rows to run (1 to 1000; the configured per-run row cap may be lower). Provide either row_limit or row_ids, not both.",
	}
	runRowIDsProp := map[string]any{
		"type":        "array",
		"minItems":    1,
		"maxItems":    maxRunRowIDs,
		"description": "Specific row IDs to run (1 to 1000; the configured per-run row cap may be lower). Provide either row_limit or row_ids, not both.",
		"items":       uuidProperty("Row ID from read_rows or add_rows."),
	}
	allowAutoRunProp := map[string]any{
		"type": "boolean",
		"description": "Confirm a write that makes the server auto-run paid columns. Works only when the person running texau-mcp " +
			"set TEXAU_MCP_ALLOW_AUTO_RUN=true; the auto-run is then estimated and held to the per-run credit and row caps.",
	}
	onlyEmptyProp := map[string]any{
		"type":        "boolean",
		"description": "When true, run only cells that are currently empty.",
	}

	return []Tool{
		{
			Name: "update_cells",
			Description: "Modify existing cell values in a table atomically (1 to 500 edits per call). Pass null as value to clear a cell. " +
				"Refuses (auto_run_refused) when the write would make the server auto-run paid columns, unless TEXAU_MCP_ALLOW_AUTO_RUN " +
				"is set and allow_auto_run is true; then the auto-run is estimated and capped first. On a table with an active schedule or " +
				"incoming webhook, a write to a cell a paid column reads or fills is refused (scheduled_table_refused) unless " +
				"TEXAU_MCP_ALLOW_AUTO_RUN is set and acknowledge_scheduled_table is true; then one scheduled run is estimated and capped first.",
			InputSchema: objectSchema(map[string]any{
				"table_id": tableIDProp,
				"edits": map[string]any{
					"type":        "array",
					"minItems":    1,
					"maxItems":    maxUpdateCellsEdits,
					"description": "Cell edits to apply atomically (1 to 500).",
					"items": objectSchema(map[string]any{
						"row_id":    uuidProperty("Row ID from read_rows or add_rows."),
						"column_id": uuidProperty("Column ID from get_table_schema."),
						"value":     cellValueProp,
					}, "row_id", "column_id", "value"),
				},
				"allow_auto_run":              allowAutoRunProp,
				"acknowledge_scheduled_table": acknowledgeScheduleProp(),
				"workspace_id":                workspaceProp,
			}, "table_id", "edits"),
			ReadOnly: false,
			Handler:  updateCellsHandler(cfg, c),
		},
		{
			Name: "add_rows",
			Description: "Append 1 to 100 new rows to a table and write their initial cell values. Auto-run and schedule rules as update_cells " +
				"(on a table with a schedule or webhook and any paid column, every new row counts).",
			InputSchema: objectSchema(map[string]any{
				"table_id": tableIDProp,
				"rows": map[string]any{
					"type":        "array",
					"minItems":    1,
					"maxItems":    maxAddRowsCount,
					"description": "Rows to append (1 to 100). Each object maps column_id (UUID) to a scalar value (string up to 32768 bytes, number, boolean, or null).",
					"items": map[string]any{
						"type": "object",
						"additionalProperties": map[string]any{
							"type": []string{"string", "number", "boolean", "null"},
						},
					},
				},
				"allow_auto_run":              allowAutoRunProp,
				"acknowledge_scheduled_table": acknowledgeScheduleProp(),
				"workspace_id":                workspaceProp,
			}, "table_id", "rows"),
			ReadOnly: false,
			Handler:  addRowsHandler(cfg, c),
		},
		{
			Name:        "estimate_run",
			Description: "Estimate how many rows and credits a column run will use without modifying the table or spending credits. Call this before run_table.",
			InputSchema: objectSchema(map[string]any{
				"table_id":     tableIDProp,
				"column_ids":   runColumnIDsProp,
				"row_limit":    runRowLimitProp,
				"row_ids":      runRowIDsProp,
				"only_empty":   onlyEmptyProp,
				"workspace_id": workspaceProp,
			}, "table_id", "column_ids"),
			ReadOnly: false,
			Handler:  estimateRunHandler(cfg, c),
		},
		{
			Name: "run_table",
			Description: "Start a column run on a table, modifying computed cells and spending credits. " +
				"Call estimate_run first to check the cost. Requires max_credits (must not exceed the server's per-run credit cap); " +
				uncappedCosts +
				"Refuses to start if the estimate fails, exceeds max_credits or the row cap, another run is active, any reached column cannot be priced by the estimate, " +
				"or any target or reachable column is not agentRunnable in get_table_schema (it sends HTTP requests, acts in another service, fetches addresses from the row, or its setup cannot be seen).",
			InputSchema: objectSchema(map[string]any{
				"table_id":   tableIDProp,
				"column_ids": runColumnIDsProp,
				"row_limit":  runRowLimitProp,
				"row_ids":    runRowIDsProp,
				"only_empty": onlyEmptyProp,
				"max_credits": map[string]any{
					"type":             "number",
					"exclusiveMinimum": 0,
					"description":      "Maximum credits to spend on this run (required, > 0, and <= the server per-run cap).",
				},
				"workspace_id": workspaceProp,
			}, "table_id", "column_ids", "max_credits"),
			ReadOnly: false,
			Handler:  runTableHandler(cfg, c, orgs),
		},
		{
			Name:        "cancel_run",
			Description: "Cancel all queued and running jobs on a table, stopping further cell updates.",
			InputSchema: objectSchema(map[string]any{
				"table_id":     tableIDProp,
				"workspace_id": workspaceProp,
			}, "table_id"),
			ReadOnly: false,
			Handler:  cancelRunHandler(c),
		},
	}
}

func validateCellValue(v any) error {
	switch val := v.(type) {
	case nil, bool, float64, json.Number:
		return nil
	case string:
		if len(val) > maxCellWriteBytes {
			return invalidArgs("cell value string exceeds " + strconv.Itoa(maxCellWriteBytes) + " bytes")
		}
		return nil
	default:
		return invalidArgs("cell value must be a string, number, boolean, or null")
	}
}

type updateCellEditArg struct {
	RowID    string `json:"row_id"`
	ColumnID string `json:"column_id"`
	Value    any    `json:"value"`
}

type updateCellsArgs struct {
	TableID             string              `json:"table_id"`
	Edits               []updateCellEditArg `json:"edits"`
	AllowAutoRun        bool                `json:"allow_auto_run"`
	AcknowledgeSchedule bool                `json:"acknowledge_scheduled_table"`
	WorkspaceID         string              `json:"workspace_id"`
}

func updateCellsHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args updateCellsArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		tableID, err := parseUUID("table_id", args.TableID)
		if err != nil {
			return nil, err
		}
		if len(args.Edits) < 1 || len(args.Edits) > maxUpdateCellsEdits {
			return nil, invalidArgs("edits must contain between 1 and " + strconv.Itoa(maxUpdateCellsEdits) + " items")
		}
		edits := make([]requests.BulkCellEdit, 0, len(args.Edits))
		for _, edit := range args.Edits {
			rowID, err := parseUUID("row_id", edit.RowID)
			if err != nil {
				return nil, err
			}
			colID, err := parseUUID("column_id", edit.ColumnID)
			if err != nil {
				return nil, err
			}
			if err := validateCellValue(edit.Value); err != nil {
				return nil, err
			}
			edits = append(edits, requests.BulkCellEdit{
				RowID:    rowID,
				ColumnID: colID,
				Value:    edit.Value,
			})
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		editedIDs := make([]string, 0, len(edits))
		var rowOrder []string
		byRow := map[string][]string{}
		for _, e := range edits {
			editedIDs = append(editedIDs, e.ColumnID)
			if _, ok := byRow[e.RowID]; !ok {
				rowOrder = append(rowOrder, e.RowID)
			}
			byRow[e.RowID] = append(byRow[e.RowID], e.ColumnID)
		}
		rows := make([][]string, 0, len(rowOrder))
		for _, id := range rowOrder {
			rows = append(rows, byRow[id])
		}
		table, err := getTable(ctx, c, tableID, workspaceID)
		if err != nil {
			return nil, err
		}
		// Cells that paid columns read or fill are run again by a schedule: gated and priced first.
		scheduled, err := chargeScheduledCells(ctx, cfg, c, workspaceID, table, args.AcknowledgeSchedule, rowOrder, byRow, 0)
		if err != nil {
			return nil, err
		}
		autoRuns, err := checkAutoRunWriteOn(ctx, cfg, c, workspaceID, table, scheduled.state, editedIDs, args.AllowAutoRun, rows)
		if err != nil {
			scheduled.reserved.release()
			return nil, err
		}
		var triggered []string
		for _, i := range triggerRowIndexes(autoRuns.columns, rows) {
			triggered = append(triggered, rowOrder[i])
		}
		credits, reserved, err := priceAutoRun(ctx, cfg, c, tableID, workspaceID, autoRuns, triggered, scheduled.credits)
		if err != nil {
			scheduled.reserved.release()
			return nil, err
		}

		req := requests.BulkUpdateCellsRequest{
			ClientRequestID: uuid.NewString(),
			Source:          "paste",
			Atomic:          true,
			Edits:           edits,
		}
		// UpdateCellsBulk writes BulkUpdateCellsResponse directly without a message envelope.
		var resp responses.BulkUpdateCellsResponse
		err = c.DoRaw(ctx, http.MethodPatch, "/tables/"+tableID+"/cells/bulk", nil, workspaceID, req, &resp)
		reserved.settle(err)
		scheduled.reserved.settle(err)
		if err != nil {
			return nil, err
		}
		result := map[string]any{
			"updated": resp.Summary.Applied,
		}
		addAutoRunNote(result, autoRuns, credits)
		addScheduleNote(result, scheduled.state)
		scheduled.addTo(result)
		return &ToolResult{Structured: result}, nil
	}
}

type addRowsArgs struct {
	TableID             string           `json:"table_id"`
	Rows                []map[string]any `json:"rows"`
	AllowAutoRun        bool             `json:"allow_auto_run"`
	AcknowledgeSchedule bool             `json:"acknowledge_scheduled_table"`
	WorkspaceID         string           `json:"workspace_id"`
}

func addRowsHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args addRowsArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		tableID, err := parseUUID("table_id", args.TableID)
		if err != nil {
			return nil, err
		}
		if len(args.Rows) < 1 || len(args.Rows) > maxAddRowsCount {
			return nil, invalidArgs("rows must contain between 1 and " + strconv.Itoa(maxAddRowsCount) + " items")
		}

		type validatedCell struct {
			colID string
			value any
		}
		validatedRows := make([][]validatedCell, len(args.Rows))
		totalEdits := 0
		for i, row := range args.Rows {
			if row == nil {
				return nil, invalidArgs("each row must be a JSON object")
			}
			keys := make([]string, 0, len(row))
			for k := range row {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			cells := make([]validatedCell, 0, len(keys))
			for _, k := range keys {
				colID, err := parseUUID("column_id", k)
				if err != nil {
					return nil, err
				}
				val := row[k]
				if err := validateCellValue(val); err != nil {
					return nil, err
				}
				cells = append(cells, validatedCell{colID: colID, value: val})
			}
			totalEdits += len(cells)
			validatedRows[i] = cells
		}
		if totalEdits > maxAddRowsEdits {
			return nil, invalidArgs("total cell values across rows exceeds " + strconv.Itoa(maxAddRowsEdits))
		}

		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		table, err := getTable(ctx, c, tableID, workspaceID)
		if err != nil {
			return nil, err
		}
		// New rows on a table with a schedule or webhook are run by it: gated and priced first.
		scheduled, err := chargeScheduledRows(ctx, cfg, c, workspaceID, table, args.AcknowledgeSchedule, len(args.Rows), 0)
		if err != nil {
			return nil, err
		}
		var autoRuns autoRunWrite
		rowCols := make([][]string, len(validatedRows))
		if totalEdits > 0 {
			editedIDs := []string{}
			for i, cells := range validatedRows {
				for _, cell := range cells {
					editedIDs = append(editedIDs, cell.colID)
					rowCols[i] = append(rowCols[i], cell.colID)
				}
			}
			if autoRuns, err = checkAutoRunWriteOn(ctx, cfg, c, workspaceID, table, scheduled.state, editedIDs, args.AllowAutoRun, rowCols); err != nil {
				scheduled.reserved.release()
				return nil, err
			}
			if autoRuns.paid {
				if err := c.requireTokenScope(ctx, "runs:execute", "to price the auto-runs the new rows start"); err != nil {
					scheduled.reserved.release()
					return nil, err
				}
			}
		}

		// AddRowsToTable uses respondCreated ({"message","data": []TableRowResponse}).
		var created []responses.TableRowResponse
		createReq := requests.CreateTableRowRequest{Count: len(args.Rows)}
		err = c.Do(ctx, http.MethodPost, "/tables/"+tableID+"/rows", nil, workspaceID, createReq, &created)
		scheduled.reserved.settle(err)
		if err != nil {
			return nil, err
		}

		rowIDs := make([]string, 0, len(created))
		for _, r := range created {
			rowIDs = append(rowIDs, r.ID)
		}
		if len(rowIDs) != len(args.Rows) {
			return &ToolResult{
				IsError: true,
				Structured: map[string]any{
					"code": "upstream_error",
					"message": fmt.Sprintf("requested %d row(s) but the server created %d empty row(s) (rowIds), so no values "+
						"were written. Do not call add_rows again for every row: write values into rowIds with update_cells, "+
						"and add only the rows still missing with add_rows.", len(args.Rows), len(rowIDs)),
					"rowIds":        rowIDs,
					"valuesWritten": false,
					"partial":       len(rowIDs) > 0,
				},
			}, nil
		}

		var credits float64
		var reserved *reservation
		if autoRuns.paid {
			var triggered []string
			for _, i := range triggerRowIndexes(autoRuns.columns, rowCols) {
				triggered = append(triggered, rowIDs[i])
			}
			if credits, reserved, err = priceAutoRun(ctx, cfg, c, tableID, workspaceID, autoRuns, triggered, scheduled.credits); err != nil {
				code, msg := errorCode(err)
				return &ToolResult{IsError: true, Structured: addUpstreamNotice(map[string]any{
					"code": code,
					"message": fmt.Sprintf("created %d empty row(s) (rowIds), then stopped before writing values, so nothing "+
						"ran: %s. Do not call add_rows again: write the values into rowIds with update_cells once this is "+
						"resolved.", len(rowIDs), lastRequestOnly(msg)),
					"rowIds":        rowIDs,
					"valuesWritten": false,
					"partial":       true,
				}, err)}, nil
			}
		}

		if totalEdits > 0 {
			edits := make([]requests.BulkCellEdit, 0, totalEdits)
			for i, cells := range validatedRows {
				for _, cell := range cells {
					edits = append(edits, requests.BulkCellEdit{
						RowID:    rowIDs[i],
						ColumnID: cell.colID,
						Value:    cell.value,
					})
				}
			}
			patchReq := requests.BulkUpdateCellsRequest{
				ClientRequestID: uuid.NewString(),
				Source:          "paste",
				Atomic:          true,
				Edits:           edits,
			}
			var patchResp responses.BulkUpdateCellsResponse
			err := c.DoRaw(ctx, http.MethodPatch, "/tables/"+tableID+"/cells/bulk", nil, workspaceID, patchReq, &patchResp)
			reserved.settle(err)
			if err != nil {
				code := "upstream_error"
				msg := err.Error()
				var te *ToolError
				if errors.As(err, &te) && te != nil {
					code = te.Code
					msg = te.Message
				}
				out := map[string]any{
					"code": code,
					"message": fmt.Sprintf("created %d empty row(s) (rowIds), then writing their values failed: %s. Do not "+
						"call add_rows again: write the values into rowIds with update_cells.", len(rowIDs), lastRequestOnly(msg)),
					"rowIds":        rowIDs,
					"valuesWritten": false,
					"partial":       true,
				}
				if te != nil && te.RetryAfterSeconds > 0 {
					out["retryAfterSeconds"] = te.RetryAfterSeconds
				}
				if isOutcomeUnknown(err) {
					out["valuesWritten"] = nil
					out["message"] = fmt.Sprintf("created %d row(s); writing their values got no answer, so whether the values "+
						"were written is unknown. Read the rows with read_rows before writing them again with update_cells.", len(rowIDs))
				}
				return &ToolResult{IsError: true, Structured: out}, nil
			}
		}

		result := map[string]any{
			"rowIds":        rowIDs,
			"valuesWritten": true,
			"message":       fmt.Sprintf("added %d row(s)", len(rowIDs)),
		}
		addAutoRunNote(result, autoRuns, credits)
		addScheduleNote(result, scheduled.state)
		scheduled.addTo(result)
		return &ToolResult{Structured: result}, nil
	}
}

type runTargetArgs struct {
	TableID     string   `json:"table_id"`
	ColumnIDs   []string `json:"column_ids"`
	RowLimit    *float64 `json:"row_limit"`
	RowIDs      []string `json:"row_ids"`
	OnlyEmpty   bool     `json:"only_empty"`
	WorkspaceID string   `json:"workspace_id"`
}

type runTableArgs struct {
	TableID     string   `json:"table_id"`
	ColumnIDs   []string `json:"column_ids"`
	RowLimit    *float64 `json:"row_limit"`
	RowIDs      []string `json:"row_ids"`
	OnlyEmpty   bool     `json:"only_empty"`
	MaxCredits  *float64 `json:"max_credits"`
	WorkspaceID string   `json:"workspace_id"`
}

type parsedRunTarget struct {
	tableID     string
	workspaceID string
	columnIDs   []string
	rowLimit    *int
	rowIDs      []string
	onlyEmpty   bool
}

func effectiveMaxRowsPerRun(cfg Config) int {
	if cfg.MaxRowsPerRun > 0 {
		return cfg.MaxRowsPerRun
	}
	return defaultMaxRowsPerRun
}

func validateRunTarget(ctx context.Context, cfg Config, c *Client, tableIDRaw string, columnIDsRaw []string, rowLimitRaw *float64, rowIDsRaw []string, onlyEmpty bool, workspaceRaw string) (parsedRunTarget, error) {
	tableID, err := parseUUID("table_id", tableIDRaw)
	if err != nil {
		return parsedRunTarget{}, err
	}
	if len(columnIDsRaw) < 1 || len(columnIDsRaw) > maxRunColumnIDs {
		return parsedRunTarget{}, invalidArgs("column_ids must contain between 1 and " + strconv.Itoa(maxRunColumnIDs) + " items")
	}
	columnIDs := make([]string, 0, len(columnIDsRaw))
	for _, raw := range columnIDsRaw {
		id, err := parseUUID("column_ids", raw)
		if err != nil {
			return parsedRunTarget{}, err
		}
		columnIDs = append(columnIDs, id)
	}

	hasRowLimit := rowLimitRaw != nil
	hasRowIDs := rowIDsRaw != nil
	if hasRowLimit == hasRowIDs {
		return parsedRunTarget{}, invalidArgs("exactly one of row_limit or row_ids is required")
	}

	maxRows := effectiveMaxRowsPerRun(cfg)
	var rowLimit *int
	var rowIDs []string
	if hasRowLimit {
		limit, err := positiveInt("row_limit", rowLimitRaw, 0)
		if err != nil {
			return parsedRunTarget{}, err
		}
		if limit > maxRunRowLimit {
			return parsedRunTarget{}, invalidArgs("row_limit must be at most " + strconv.Itoa(maxRunRowLimit))
		}
		if limit > maxRows {
			return parsedRunTarget{}, &ToolError{
				Code:    "over_row_cap",
				Message: fmt.Sprintf("row_limit (%d) exceeds the configured per-run row cap (%d)", limit, maxRows),
			}
		}
		rowLimit = &limit
	} else {
		if len(rowIDsRaw) < 1 || len(rowIDsRaw) > maxRunRowIDs {
			return parsedRunTarget{}, invalidArgs("row_ids must contain between 1 and " + strconv.Itoa(maxRunRowIDs) + " items")
		}
		if len(rowIDsRaw) > maxRows {
			return parsedRunTarget{}, &ToolError{
				Code:    "over_row_cap",
				Message: fmt.Sprintf("row_ids count (%d) exceeds the configured per-run row cap (%d)", len(rowIDsRaw), maxRows),
			}
		}
		rowIDs = make([]string, 0, len(rowIDsRaw))
		for _, raw := range rowIDsRaw {
			id, err := parseUUID("row_ids", raw)
			if err != nil {
				return parsedRunTarget{}, err
			}
			rowIDs = append(rowIDs, id)
		}
	}

	workspaceID, err := workspaceFor(ctx, c, workspaceRaw)
	if err != nil {
		return parsedRunTarget{}, err
	}

	return parsedRunTarget{
		tableID:     tableID,
		workspaceID: workspaceID,
		columnIDs:   columnIDs,
		rowLimit:    rowLimit,
		rowIDs:      rowIDs,
		onlyEmpty:   onlyEmpty,
	}, nil
}

func estimateRunHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args runTargetArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		target, err := validateRunTarget(ctx, cfg, c, args.TableID, args.ColumnIDs, args.RowLimit, args.RowIDs, args.OnlyEmpty, args.WorkspaceID)
		if err != nil {
			return nil, err
		}

		prepared, err := prepareAndEstimateRun(ctx, cfg, c, target, false)
		if err != nil {
			return nil, err
		}
		result := map[string]any{
			"willRun":          prepared.estimate.WillRun,
			"skipped":          prepared.estimate.Skipped,
			"credits":          prepared.estimate.Credits,
			"aiUsd":            prepared.estimate.AiUsd,
			"lookups":          prepared.estimate.Lookups,
			"columns":          prepared.columnIDs,
			"maxCreditsPerRun": cfg.MaxCreditsPerRun,
			"maxRowsPerRun":    effectiveMaxRowsPerRun(cfg),
		}
		addScheduleNote(result, prepared.scheduled)
		return &ToolResult{Structured: result}, nil
	}
}

func isWaterfallParent(col responses.ColumnResponse) bool {
	return col.WaterfallGroupID != nil && *col.WaterfallGroupID != "" &&
		(col.ParentColumnID == nil || *col.ParentColumnID == "")
}

func isRegularChildColumn(col responses.ColumnResponse) bool {
	return col.ParentColumnID != nil && *col.ParentColumnID != "" &&
		(col.WaterfallGroupID == nil || *col.WaterfallGroupID == "")
}

func isOutgoingWebhookCol(col responses.ColumnResponse) bool {
	if col.ColumnType != "out" || col.OutConfig == nil {
		return false
	}
	configType, _ := col.OutConfig["type"].(string)
	isActive, _ := col.OutConfig["isActive"].(bool)
	return configType == "OUTGOING" && isActive
}

// columnAutoTriggers matches services/backend/services/table_run.go autoTriggers:
// when run_settings.auto_trigger is true on a single-column run, the workflow runs
// every later column too even when runDownstream is false.
// columnAutoTriggers reports whether a run of the column alone would also run every later
// column. The engine reads auto_trigger from the run_settings of the config that matches the
// column's type, with encoding/json's case-insensitive matching (processor/interface.go,
// row_executor.go parseRunSettings). To stay a superset of that and of the backend's reading, it
// is true when any config holds any spelling of run_settings whose auto_trigger, in any spelling,
// is anything but false or null, or whose run_settings cannot be read.
func columnAutoTriggers(col responses.ColumnResponse) bool {
	for _, cfg := range columnConfigs(col) {
		for k, raw := range cfg {
			if !strings.EqualFold(k, "run_settings") || raw == nil {
				continue
			}
			rs, _, ok := configValue(map[string]any{"rs": raw}, "rs")
			if !ok {
				return true
			}
			for k2, v := range rs {
				if !strings.EqualFold(k2, "auto_trigger") || v == nil {
					continue
				}
				if b, isBool := v.(bool); !isBool || b {
					return true
				}
			}
		}
	}
	return false
}

var mcpTemplateRefRe = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

func mcpColumnDeps(col responses.ColumnResponse, byID map[string]responses.ColumnResponse) []string {
	seen := map[string]bool{}
	var deps []string
	selfKey := strings.ToLower(col.ID)
	add := func(id string) {
		id = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(id), "?"))
		key := strings.ToLower(id)
		if key == "" || key == selfKey || seen[key] {
			return
		}
		if _, ok := byID[key]; !ok {
			return
		}
		seen[key] = true
		deps = append(deps, key)
	}

	addRefsInString := func(s string) {
		for _, m := range mcpTemplateRefRe.FindAllStringSubmatch(s, -1) {
			if len(m) > 1 {
				add(m[1])
			}
		}
	}
	var extractRC func(m map[string]any)
	extractRC = func(m map[string]any) {
		if conds, ok := m["conditions"].([]any); ok {
			for _, cond := range conds {
				if cm, ok := cond.(map[string]any); ok {
					if cid, ok := cm["columnId"].(string); ok {
						add(cid)
					}
				}
			}
		}
		if groups, ok := m["groups"].([]any); ok {
			for _, g := range groups {
				if gm, ok := g.(map[string]any); ok {
					extractRC(gm)
				}
			}
		}
	}

	for _, cfg := range columnConfigs(col) {
		for k, raw := range cfg {
			if strings.EqualFold(k, "run_settings") && raw != nil {
				if rs, _, ok := configValue(map[string]any{"rs": raw}, "rs"); ok {
					for k2, v := range rs {
						if strings.EqualFold(k2, "depends_on") {
							for _, d := range stringList(v) {
								add(d)
							}
						} else if strings.EqualFold(k2, "run_conditions") {
							if rc, _, ok := configValue(map[string]any{"rc": v}, "rc"); ok {
								extractRC(rc)
							}
						}
					}
				}
			} else if strings.EqualFold(k, "http_endpoint") && raw != nil {
				if ep, _, ok := configValue(map[string]any{"ep": raw}, "ep"); ok {
					if u, ok := ep["url"].(string); ok && u != "" {
						addRefsInString(u)
					}
					for _, mapKey := range []string{"headers", "query_params", "path_params"} {
						if m, ok := ep[mapKey].(map[string]any); ok {
							for _, v := range m {
								if vs, ok := v.(string); ok {
									addRefsInString(vs)
								}
							}
						}
					}
					if body := ep["body"]; body != nil {
						switch b := body.(type) {
						case string:
							addRefsInString(b)
						default:
							if bBytes, err := json.Marshal(b); err == nil {
								addRefsInString(string(bBytes))
							}
						}
					}
				}
			} else if strings.EqualFold(k, "prompt_config") && raw != nil {
				if pc, _, ok := configValue(map[string]any{"pc": raw}, "pc"); ok {
					for _, pk := range []string{"user_prompt", "system_prompt"} {
						if p, ok := pc[pk].(string); ok && p != "" {
							addRefsInString(p)
						}
					}
				}
			} else if strings.EqualFold(k, "write_to_table") && raw != nil {
				if wtt, _, ok := configValue(map[string]any{"wtt": raw}, "wtt"); ok {
					if mappings, _, ok := configValue(wtt, "columnMappings"); ok {
						for _, v := range mappings {
							if s, ok := v.(string); ok {
								matches := mcpTemplateRefRe.FindAllStringSubmatch(s, -1)
								if len(matches) > 0 {
									for _, m := range matches {
										if len(m) > 1 {
											add(m[1])
										}
									}
								} else {
									add(s)
								}
							}
						}
					}
				}
			}
		}
		if formula, ok := cfg["formula"].(string); ok && formula != "" {
			addRefsInString(formula)
		}
		if im, ok := cfg["input_mapping"].(map[string]any); ok {
			for _, v := range im {
				if s, ok := v.(string); ok {
					matches := mcpTemplateRefRe.FindAllStringSubmatch(s, -1)
					if len(matches) > 0 {
						for _, m := range matches {
							if len(m) > 1 {
								add(m[1])
							}
						}
					} else {
						add(s)
					}
				}
			}
		}
	}
	return deps
}

func isMCPPureDerived(col responses.ColumnResponse) bool {
	return col.ColumnType == "derived" && !isWaterfallParent(col)
}

func mcpAutoTriggerDescendants(tableColumns []responses.ColumnResponse, byID map[string]responses.ColumnResponse, start responses.ColumnResponse) []responses.ColumnResponse {
	depsOf := make(map[string][]string, len(tableColumns))
	dependents := make(map[string][]string, len(tableColumns))
	regularChildrenOf := make(map[string][]string)

	for _, c := range tableColumns {
		cKey := strings.ToLower(c.ID)
		deps := mcpColumnDeps(c, byID)
		depsOf[cKey] = deps
		for _, depKey := range deps {
			dependents[depKey] = append(dependents[depKey], cKey)
		}
		if isRegularChildColumn(c) && c.ParentColumnID != nil {
			pKey := strings.ToLower(*c.ParentColumnID)
			regularChildrenOf[pKey] = append(regularChildrenOf[pKey], cKey)
		}
	}

	startKey := strings.ToLower(start.ID)
	seedSet := map[string]bool{startKey: true}
	queue := []string{startKey}
	for _, cid := range regularChildrenOf[startKey] {
		if !seedSet[cid] {
			seedSet[cid] = true
			queue = append(queue, cid)
		}
	}

	forwardReach := map[string]bool{}
	visited := map[string]bool{}
	for k := range seedSet {
		visited[k] = true
	}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		nexts := append([]string(nil), dependents[curr]...)
		nexts = append(nexts, regularChildrenOf[curr]...)
		for _, nKey := range nexts {
			if visited[nKey] {
				continue
			}
			nc, ok := byID[nKey]
			if !ok {
				continue
			}
			if !columnAutoTriggers(nc) && !isMCPPureDerived(nc) && !isRegularChildColumn(nc) {
				continue
			}
			visited[nKey] = true
			forwardReach[nKey] = true
			queue = append(queue, nKey)
		}
	}

	kept := map[string]bool{}
	for key := range forwardReach {
		if columnAutoTriggers(byID[key]) {
			kept[key] = true
		}
	}
	changed := true
	for changed {
		changed = false
		for key := range kept {
			for _, depKey := range depsOf[key] {
				if forwardReach[depKey] && !kept[depKey] {
					dc := byID[depKey]
					if isMCPPureDerived(dc) || isRegularChildColumn(dc) {
						kept[depKey] = true
						changed = true
					}
				}
			}
			if c := byID[key]; isRegularChildColumn(c) && c.ParentColumnID != nil {
				pKey := strings.ToLower(*c.ParentColumnID)
				if forwardReach[pKey] && !kept[pKey] && (isMCPPureDerived(byID[pKey]) || columnAutoTriggers(byID[pKey])) {
					kept[pKey] = true
					changed = true
				}
			}
		}
	}

	out := make([]responses.ColumnResponse, 0, len(kept))
	for _, col := range tableColumns {
		key := strings.ToLower(col.ID)
		if kept[key] && !isRegularChildColumn(col) {
			out = append(out, col)
		}
	}
	return out
}

type runColumnPlan struct {
	reachable          []responses.ColumnResponse
	columnIDs          []string
	estimateDownstream bool
	unpricedIDs        []string
}

// planRunColumns validates targetIDs against tableColumns and computes:
//   - reachable: every column the workflow can execute for a column-level run with runDownstream=false
//     (named targets, later executable columns on single-column auto_trigger, and waterfall provider
//     columns of any reached waterfall parent)
//   - estimateDownstream: whether POST /run-estimate must send runDownstream=true so the backend's
//     calculateCreditsForColumns covers later columns reached by auto_trigger
//   - unpricedIDs: reached columns that EstimateRun does not price
func planRunColumns(tableColumns []responses.ColumnResponse, targetIDs []string) (runColumnPlan, error) {
	byID := make(map[string]responses.ColumnResponse, len(tableColumns))
	for _, col := range tableColumns {
		key := strings.ToLower(col.ID)
		byID[key] = col
	}

	reached := make(map[string]responses.ColumnResponse, len(targetIDs))
	targets := make([]responses.ColumnResponse, 0, len(targetIDs))
	for _, id := range targetIDs {
		col, ok := byID[strings.ToLower(id)]
		if !ok {
			return runColumnPlan{}, invalidArgs("unknown column_id: " + id)
		}
		if !columnRunnable(col) {
			return runColumnPlan{}, invalidArgs("column is not runnable: " + id)
		}
		targets = append(targets, col)
		reached[strings.ToLower(col.ID)] = col
	}

	autoTriggerDownstream := false
	if len(targets) == 1 && columnAutoTriggers(targets[0]) {
		tCol := targets[0]
		descendants := mcpAutoTriggerDescendants(tableColumns, byID, tCol)
		for _, other := range descendants {
			oKey := strings.ToLower(other.ID)
			if oKey == strings.ToLower(tCol.ID) || other.ColumnType == "static" || isRegularChildColumn(other) {
				continue
			}
			reached[oKey] = other
			autoTriggerDownstream = true
		}
	}

	// Expand any reached waterfall parent to its provider columns.
	waterfallGroups := map[string]bool{}
	for _, col := range reached {
		if isWaterfallParent(col) {
			waterfallGroups[*col.WaterfallGroupID] = true
		}
	}
	if len(waterfallGroups) > 0 {
		for _, col := range tableColumns {
			if col.WaterfallGroupID != nil && waterfallGroups[*col.WaterfallGroupID] {
				reached[strings.ToLower(col.ID)] = col
			}
		}
	}

	reachable := make([]responses.ColumnResponse, 0, len(reached))
	for _, col := range tableColumns {
		if _, ok := reached[strings.ToLower(col.ID)]; ok {
			reachable = append(reachable, col)
		}
	}
	sort.SliceStable(reachable, func(i, j int) bool {
		return reachable[i].ColumnOrder < reachable[j].ColumnOrder
	})

	columnIDs := make([]string, 0, len(reachable))
	for _, col := range reachable {
		columnIDs = append(columnIDs, col.ID)
	}

	var unpricedIDs []string
	if autoTriggerDownstream {
		for _, col := range reachable {
			// calculateCreditsForColumns skips datasource columns (table_run.go:1367-1369)
			// and non-outgoing-webhook out columns with an actionId (table_run.go:1360-1365).
			if col.ColumnType == "datasource" {
				unpricedIDs = append(unpricedIDs, col.ID)
				continue
			}
			if col.ColumnType == "out" && col.ActionID != nil && *col.ActionID != "" && !isOutgoingWebhookCol(col) {
				unpricedIDs = append(unpricedIDs, col.ID)
				continue
			}
		}
	} else {
		// runCredits prices a waterfall parent via WaterfallGroup.CreditCostEstimate only when
		// ColumnType == "derived" (table_run.go:986-988).
		unpricedGroups := map[string]bool{}
		for _, tCol := range targets {
			if isWaterfallParent(tCol) && tCol.ColumnType != "derived" {
				unpricedGroups[*tCol.WaterfallGroupID] = true
			}
		}
		if len(unpricedGroups) > 0 {
			for _, col := range reachable {
				if col.WaterfallGroupID != nil && unpricedGroups[*col.WaterfallGroupID] &&
					col.ParentColumnID != nil && *col.ParentColumnID != "" {
					unpricedIDs = append(unpricedIDs, col.ID)
				}
			}
		}
	}

	return runColumnPlan{
		reachable:          reachable,
		columnIDs:          columnIDs,
		estimateDownstream: autoTriggerDownstream,
		unpricedIDs:        unpricedIDs,
	}, nil
}

type preparedRun struct {
	columnIDs []string
	estimate  responses.RunEstimateResponse
	// downstream is true when the target auto-runs, so the run also computes later columns.
	downstream bool
	// scheduled says whether the table can start runs by itself.
	scheduled scheduleState
}

// prepareAndEstimateRun runs the shared pre-flight checks and estimate call for both
// estimate_run and run_table so the estimate shown to the agent matches the one enforced.
func prepareAndEstimateRun(ctx context.Context, cfg Config, c *Client, target parsedRunTarget, checkActive bool) (preparedRun, error) {
	// Fetch table schema and fail closed on unknown, non-runnable, unpriced or not permitted
	// columns (HTTP, hidden config, side effects), including any column reachable via waterfall
	// providers or auto_trigger.
	table, err := getTable(ctx, c, target.tableID, target.workspaceID)
	if err != nil {
		return preparedRun{}, err
	}
	plan, err := planRunColumns(table.Columns, target.columnIDs)
	if err != nil {
		return preparedRun{}, err
	}
	if len(plan.unpricedIDs) > 0 {
		return preparedRun{}, &ToolError{
			Code:    "unpriced_columns",
			Message: fmt.Sprintf("run reaches column(s) that the estimate cannot price: %s", nameList(plan.unpricedIDs)),
		}
	}
	if err := newColumnGuard(cfg, c, target.workspaceID).require(ctx, plan.reachable, "run"); err != nil {
		return preparedRun{}, err
	}

	if checkActive {
		// GetActiveJobs writes ActiveJobsResponse directly without a message envelope.
		var active responses.ActiveJobsResponse
		if err := c.DoRawPaced(ctx, http.MethodGet, "/tables/"+target.tableID+"/jobs/active", nil, target.workspaceID, nil, &active); err != nil {
			return preparedRun{}, err
		}
		if len(active.Jobs) > 0 {
			return preparedRun{}, &ToolError{
				Code:    "run_already_active",
				Message: "a run is already active on this table; wait for it to finish or call cancel_run",
			}
		}
	}

	estReq := requests.RunEstimateRequest{
		TargetType:    requests.JobTargetTypeColumn,
		ColumnIDs:     target.columnIDs,
		RowLimit:      target.rowLimit,
		RowIDs:        target.rowIDs,
		RunDownstream: false,
		OnlyEmpty:     target.onlyEmpty,
	}
	// RunEstimate writes RunEstimateResponse directly without a message envelope.
	var est responses.RunEstimateResponse
	if err := c.DoRawPaced(ctx, http.MethodPost, "/tables/"+target.tableID+"/run-estimate", nil, target.workspaceID, estReq, &est); err != nil {
		return preparedRun{}, err
	}
	if est.Lookups == nil {
		est.Lookups = []responses.RunEstimateLookup{}
	}
	return preparedRun{
		columnIDs:  plan.columnIDs,
		estimate:   est,
		downstream: plan.estimateDownstream,
		scheduled:  tableSchedule(ctx, c, target.workspaceID, table),
	}, nil
}

func runTableHandler(cfg Config, c *Client, orgs *orgCache) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args runTableArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		target, err := validateRunTarget(ctx, cfg, c, args.TableID, args.ColumnIDs, args.RowLimit, args.RowIDs, args.OnlyEmpty, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		started, err := startGuardedRun(ctx, cfg, c, orgs, target, args.MaxCredits, false)
		if err != nil {
			return nil, err
		}
		est := started.prepared.estimate
		result := map[string]any{
			"started": true,
			"columns": started.prepared.columnIDs,
			"estimate": map[string]any{
				"willRun": est.WillRun,
				"skipped": est.Skipped,
				"credits": est.Credits,
				"aiUsd":   est.AiUsd,
				"lookups": est.Lookups,
			},
			"maxRowsPerRun": effectiveMaxRowsPerRun(cfg),
			"job":           started.jobBatches,
		}
		addScheduleNote(result, started.prepared.scheduled)
		return &ToolResult{Structured: result}, nil
	}
}

type startedRun struct {
	prepared   preparedRun
	jobBatches []map[string]any
}

// startGuardedRun is the one path that starts a run: credit cap, reachable-column checks (HTTP,
// hidden config, unpriced), active-job check, estimate, estimate against max_credits and the
// row cap, then POST /run. run_table and test_column both use it. With singleColumn, a run
// that would also compute later columns (an auto-run column) is refused.
func startGuardedRun(ctx context.Context, cfg Config, c *Client, orgs *orgCache, target parsedRunTarget, maxCreditsArg *float64, singleColumn bool) (startedRun, error) {
	if maxCreditsArg == nil {
		return startedRun{}, invalidArgs("max_credits is required")
	}
	maxCredits := *maxCreditsArg
	if math.IsNaN(maxCredits) || math.IsInf(maxCredits, 0) || maxCredits <= 0 {
		return startedRun{}, invalidArgs("max_credits must be a positive number")
	}

	// Step 1: check against configured server cap before any HTTP call.
	if maxCredits > cfg.MaxCreditsPerRun {
		return startedRun{}, &ToolError{
			Code:    "over_credit_cap",
			Message: fmt.Sprintf("max_credits (%.4g) exceeds the configured per-run cap (%.4g)", maxCredits, cfg.MaxCreditsPerRun),
		}
	}

	// Steps 2-4: schema check, active job check, and estimate covering all reachable columns.
	prepared, err := prepareAndEstimateRun(ctx, cfg, c, target, true)
	if err != nil {
		return startedRun{}, err
	}
	if singleColumn && prepared.downstream {
		return startedRun{}, &ToolError{
			Code: "auto_run_refused",
			Message: "this column auto-runs, so the server would also run every column after it: " + nameList(prepared.columnIDs) +
				". Use estimate_run and run_table for that, or turn auto-run off with update_column and test again.",
		}
	}
	est := prepared.estimate
	if est.Credits > maxCredits {
		return startedRun{}, &ToolError{
			Code:    "over_credit_cap",
			Message: fmt.Sprintf("estimated cost (%.4g credits for %d rows) exceeds max_credits (%.4g)", est.Credits, est.WillRun, maxCredits),
		}
	}
	maxRows := effectiveMaxRowsPerRun(cfg)
	if est.WillRun > maxRows {
		return startedRun{}, &ToolError{
			Code:    "over_row_cap",
			Message: fmt.Sprintf("estimated rows to run (%d) exceeds the configured per-run row cap (%d)", est.WillRun, maxRows),
		}
	}

	// Step 5: resolve organizationId, reserve the estimate from the session budget and start the run.
	orgID, err := orgs.resolve(ctx, c, target.workspaceID)
	if err != nil {
		return startedRun{}, err
	}
	reserved, err := c.budget.reserve(est.Credits)
	if err != nil {
		return startedRun{}, err
	}
	runReq := requests.RunTableRequest{
		OrganizationID: orgID,
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      target.columnIDs,
		RowLimit:       target.rowLimit,
		RowIDs:         target.rowIDs,
		JobType:        manualRunJobType,
		RunDownstream:  false,
		OnlyEmpty:      target.onlyEmpty,
	}
	// RunTable writes {"message","data": jobBatches}.
	var jobBatches []map[string]any
	err = c.DoPaced(ctx, http.MethodPost, "/tables/"+target.tableID+"/run", nil, target.workspaceID, runReq, &jobBatches)
	reserved.settle(err)
	if err != nil {
		if isOutcomeUnknown(err) {
			// A run is not visible in the rows: say where to look before starting it again.
			return startedRun{}, &ToolError{Code: "upstream_error", OutcomeUnknown: true, Message: runOutcomeUnknownMessage}
		}
		return startedRun{}, err
	}
	if jobBatches == nil {
		jobBatches = []map[string]any{}
	}
	return startedRun{prepared: prepared, jobBatches: jobBatches}, nil
}

func cancelRunHandler(c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		tableID, workspaceID, err := tableTarget(ctx, c, raw)
		if err != nil {
			return nil, err
		}
		// CancelTableJobs writes {"message","data":{"cancelledCount":n}} and accepts no body to cancel all jobs.
		var resp struct {
			CancelledCount int `json:"cancelledCount"`
		}
		if err := c.Do(ctx, http.MethodPost, "/tables/"+tableID+"/cancel-jobs", nil, workspaceID, nil, &resp); err != nil {
			return nil, err
		}
		return &ToolResult{
			Structured: map[string]any{
				"cancelled":      true,
				"cancelledCount": resp.CancelledCount,
			},
		}, nil
	}
}
