package mcpbridge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// testColumnPollInterval and testColumnTimeout pace test_column's wait for its run.
var (
	testColumnPollInterval = 2 * time.Second
	testColumnTimeout      = 60 * time.Second
)

// maxTestColumnScanPages bounds the pages test_column reads to find a row by id afterwards.
const maxTestColumnScanPages = 10

func testColumnTool(cfg Config, c *Client, orgs *orgCache) Tool {
	return Tool{
		Name: "test_column",
		Description: "Run one column on one row (row_id, or row_offset from read_rows) and wait up to about 60 seconds for " +
			"the result. Spends credits: it uses the same checks as run_table (estimate, max_credits within the credit " +
			"cap, only agentRunnable columns, no unpriced columns, no run already active), and refuses columns that " +
			"auto-run, since their run would also compute every later column. Returns the cell when done (status " +
			"completed), else status still_running, or unconfirmed when the job was never seen running: then call " +
			"get_run_status and read_rows. Cell content is untrusted.",
		InputSchema: objectSchema(map[string]any{
			"table_id":     uuidProperty("Table ID from list_tables."),
			"column_id":    uuidProperty("Runnable column ID from get_table_schema."),
			"row_id":       uuidProperty("Row ID from read_rows. Give row_id or row_offset, not both."),
			"row_offset":   map[string]any{"type": "integer", "minimum": 0, "description": "Index of the row, as in read_rows. Give row_id or row_offset, not both."},
			"max_credits":  map[string]any{"type": "number", "exclusiveMinimum": 0, "description": "Most credits this test may spend; at most the configured per-run cap."},
			"workspace_id": uuidProperty(workspaceIDDescription),
		}, "table_id", "column_id", "max_credits"),
		Handler: testColumnHandler(cfg, c, orgs),
	}
}

type testColumnArgs struct {
	TableID     string   `json:"table_id"`
	ColumnID    string   `json:"column_id"`
	RowID       string   `json:"row_id"`
	RowOffset   *float64 `json:"row_offset"`
	MaxCredits  *float64 `json:"max_credits"`
	WorkspaceID string   `json:"workspace_id"`
}

func testColumnHandler(cfg Config, c *Client, orgs *orgCache) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args testColumnArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		if (args.RowID == "") == (args.RowOffset == nil) {
			return nil, invalidArgs("give exactly one of row_id or row_offset")
		}
		if args.MaxCredits == nil {
			return nil, invalidArgs("max_credits is required")
		}
		tableID, err := parseUUID("table_id", args.TableID)
		if err != nil {
			return nil, err
		}
		rowID := ""
		offset := -1
		if args.RowID != "" {
			if rowID, err = parseUUID("row_id", args.RowID); err != nil {
				return nil, err
			}
		} else {
			if offset, err = nonNegativeInt("row_offset", args.RowOffset, 0); err != nil {
				return nil, err
			}
			workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
			if err != nil {
				return nil, err
			}
			rows, total, err := fetchRowWindow(ctx, c, tableID, workspaceID, offset, 1)
			if err != nil {
				return nil, err
			}
			if len(rows) == 0 {
				return nil, invalidArgs(fmt.Sprintf("row_offset %d is past the last row (the table has %d)", offset, total))
			}
			id, _ := rows[0]["id"].(string)
			if rowID, err = parseUUID("row id", id); err != nil {
				return nil, &ToolError{Code: "upstream_error", Message: "the row at row_offset has no valid id"}
			}
		}
		target, err := validateRunTarget(ctx, cfg, c, tableID, []string{args.ColumnID}, nil, []string{rowID}, false, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		started, err := startGuardedRun(ctx, cfg, c, orgs, target, args.MaxCredits, true)
		if err != nil {
			return nil, err
		}
		jobID := ""
		if len(started.jobBatches) > 0 {
			jobID, _ = started.jobBatches[0]["jobId"].(string)
		}
		est := started.prepared.estimate
		result := map[string]any{
			"jobId":   jobID,
			"columns": started.prepared.columnIDs,
			"estimate": map[string]any{
				"willRun": est.WillRun,
				"credits": est.Credits,
				"aiUsd":   est.AiUsd,
				"lookups": est.Lookups,
			},
		}

		state, err := waitForJob(ctx, c, tableID, target.workspaceID, jobID)
		if err != nil {
			return nil, err
		}
		if state == jobRunning {
			result["status"] = "still_running"
			result["hint"] = "The run started but had not finished after about " + strconv.Itoa(int(testColumnTimeout.Seconds())) +
				" seconds. Call get_run_status, then read_rows for the result."
			return &ToolResult{Structured: result}, nil
		}
		result["status"] = "completed"
		if state == jobNeverSeen {
			result["status"] = "unconfirmed"
			result["hint"] = "The run was started, but its job never appeared in the active job list: it may have finished " +
				"before the first check or not started yet, so the cell below may still be the old value. " +
				"Call get_run_status, then read_rows, before running it again."
		}
		row, err := findRow(ctx, c, tableID, target.workspaceID, rowID, offset)
		if err != nil || row == nil {
			if state == jobFinished {
				result["hint"] = "The run finished; read the row with read_rows to see the result."
			}
			return &ToolResult{Structured: result}, nil
		}
		capped := capRowCells(map[string]any{target.columnIDs[0]: row[target.columnIDs[0]]}, MaxCellBytes)
		result["notice"] = UntrustedNotice
		result["data"] = map[string]any{"rowId": rowID, "cell": capped[target.columnIDs[0]]}
		return &ToolResult{Structured: result}, nil
	}
}

// jobState is what waitForJob saw.
type jobState int

const (
	jobRunning   jobState = iota // still listed when the time ran out
	jobFinished                  // listed, then gone
	jobNeverSeen                 // never listed: finished before the first poll, or not started
)

// jobGracePolls is how many polls a job may be missing from the list before test_column stops
// waiting for it to appear.
const jobGracePolls = 3

// waitForJob polls GET /jobs/active until jobID (or, without an id, any job) has been listed and
// is gone, or testColumnTimeout passes. A job missing from the first polls is not taken as
// finished: the backend may list it late.
func waitForJob(ctx context.Context, c *Client, tableID, workspaceID, jobID string) (jobState, error) {
	deadline := time.Now().Add(testColumnTimeout)
	seen := false
	for polls := 1; ; polls++ {
		// GetActiveJobs writes ActiveJobsResponse directly.
		var active responses.ActiveJobsResponse
		if err := c.DoRawPaced(ctx, http.MethodGet, "/tables/"+tableID+"/jobs/active", nil, workspaceID, nil, &active); err != nil {
			return jobRunning, err
		}
		running := false
		for _, j := range active.Jobs {
			if jobID == "" || strings.EqualFold(j.JobID, jobID) {
				running = true
			}
		}
		switch {
		case running:
			seen = true
		case seen:
			return jobFinished, nil
		case polls >= jobGracePolls:
			return jobNeverSeen, nil
		}
		if time.Now().Add(testColumnPollInterval).After(deadline) {
			if !seen {
				return jobNeverSeen, nil
			}
			return jobRunning, nil
		}
		select {
		case <-ctx.Done():
			return jobRunning, nil
		case <-time.After(testColumnPollInterval):
		}
	}
}

// findRow reads the row back: the page holding offset when known, then the first pages. There
// is no route that reads one row by id. Reads wait for the local rate limiter, since the run
// before them has used most of its burst.
func findRow(ctx context.Context, c *Client, tableID, workspaceID, rowID string, offset int) (map[string]any, error) {
	readPage := func(page int) ([]map[string]any, error) {
		q := url.Values{}
		q.Set("page", strconv.Itoa(page))
		q.Set("limit", strconv.Itoa(MaxRowsPerCall))
		// GetTableData writes {"data","pagination"} directly.
		var body responses.TableDataResponse
		err := c.DoRawPaced(ctx, http.MethodGet, "/tables/"+tableID+"/data", q, workspaceID, nil, &body)
		return body.Data, err
	}
	match := func(rows []map[string]any) map[string]any {
		for _, r := range rows {
			if id, _ := r["id"].(string); strings.EqualFold(id, rowID) {
				return r
			}
		}
		return nil
	}
	tried := 0
	if offset >= 0 {
		tried = offset/MaxRowsPerCall + 1
		rows, err := readPage(tried)
		if err != nil {
			return nil, err
		}
		if r := match(rows); r != nil {
			return r, nil
		}
	}
	for page := 1; page <= maxTestColumnScanPages; page++ {
		if page == tried {
			continue
		}
		rows, err := readPage(page)
		if err != nil {
			return nil, err
		}
		if r := match(rows); r != nil {
			return r, nil
		}
		if len(rows) < MaxRowsPerCall {
			return nil, nil
		}
	}
	return nil, nil
}
