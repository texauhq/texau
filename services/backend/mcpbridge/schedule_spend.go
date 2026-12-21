package mcpbridge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// A table with an active schedule or an incoming webhook runs by itself: a schedule with no
// row filter runs every column on every row (scheduler/worker.go), and a webhook runs every
// column of each row it adds. So a write that gives such a run more to do spends on the next
// run, with no run_table call. Every write tool that can do that goes through the functions
// here before it writes:
//   - add_rows and import_rows (new rows): chargeScheduledRows;
//   - update_cells writing a cell a paid column reads or fills: chargeScheduledCells;
//   - update_column changing what a paid column reads or how it runs: chargeScheduledColumns;
//   - add_column of a paid kind: scheduledTableGate, then reserveScheduled with the new
//     column's catalog price.
//
// Each refuses with scheduled_table_refused unless TEXAU_MCP_ALLOW_AUTO_RUN=true and the call
// passes acknowledge_scheduled_table: true. With both, it estimates what one scheduled run would
// spend on what the call added or changed, checks it against the per-call credit cap and
// reserves it from the session budget, once. Later scheduled runs and webhook rows are outside
// every texau-mcp cap; the result says so.

// scheduledRunNote goes on results that were charged for a scheduled run.
const scheduledRunNote = "This table has an active schedule or an incoming webhook (or texau-mcp could not tell). As " +
	"you acknowledged, texau-mcp estimated what one scheduled run would spend on what this call added or changed, and " +
	"counted it once against its per-call credit cap and session budget. Every later scheduled run, and every row a " +
	"webhook adds, spends again on the server, outside every texau-mcp cap."

// acknowledgeScheduleProp is the acknowledge_scheduled_table argument of every write tool that
// can give a scheduled run more to do.
func acknowledgeScheduleProp() map[string]any {
	return map[string]any{
		"type": "boolean",
		"description": "Only for a table with an active schedule or incoming webhook (or one whose flags cannot be read), " +
			"and only if the person running texau-mcp set TEXAU_MCP_ALLOW_AUTO_RUN=true: true states that you accept the " +
			"server running this change by itself on every scheduled run and webhook row. texau-mcp counts one scheduled run " +
			"against its caps; later runs are outside them. It is your statement, not the person's approval: never pass it " +
			"unless the person asked for this.",
	}
}

// spendsOnRun reports whether a run computing the column spends credits or the user's own
// keys: anything but plain and formula columns. A waterfall parent is a formula column whose
// providers are processor or datasource columns, so they count.
func spendsOnRun(col responses.ColumnResponse) bool {
	return col.ColumnType != "static" && col.ColumnType != "derived"
}

// tableRunSpends reports whether a run of the whole table spends anything.
func tableRunSpends(cols []responses.ColumnResponse) bool {
	for _, col := range cols {
		if spendsOnRun(col) {
			return true
		}
	}
	return false
}

// settingsHidden reports whether the server sent none of the column's configs, so texau-mcp
// cannot see which columns it reads.
func settingsHidden(col responses.ColumnResponse) bool {
	return col.ProcessorConfig == nil && col.DerivedConfig == nil && col.DatasourceConfig == nil && col.OutConfig == nil
}

// affectedPaidColumns returns the paid columns whose next run reads or refills a cell of the
// columns ids: those columns themselves, and every column whose settings name one of them,
// followed through formula columns. Names are matched anywhere in the settings, case folded,
// which can only find more. A paid column whose settings the server did not send counts as
// affected.
func affectedPaidColumns(cols []responses.ColumnResponse, ids []string) []responses.ColumnResponse {
	affected := map[string]bool{}
	for _, id := range ids {
		affected[strings.ToLower(id)] = true
	}
	settings := make(map[string]string, len(cols))
	for _, col := range cols {
		raw, err := json.Marshal(columnConfigs(col))
		if err != nil {
			raw = nil
		}
		settings[strings.ToLower(col.ID)] = strings.ToLower(string(raw))
	}
	for changed := true; changed; {
		changed = false
		for _, col := range cols {
			key := strings.ToLower(col.ID)
			if affected[key] {
				continue
			}
			hit := spendsOnRun(col) && settingsHidden(col)
			for id := range affected {
				if hit {
					break
				}
				hit = strings.Contains(settings[key], id)
			}
			if hit {
				affected[key] = true
				changed = true
			}
		}
	}
	var out []responses.ColumnResponse
	for _, col := range cols {
		if affected[strings.ToLower(col.ID)] && spendsOnRun(col) {
			out = append(out, col)
		}
	}
	return out
}

// scheduledCharge is what the schedule check decided for one write.
type scheduledCharge struct {
	state    scheduleState
	charged  bool
	credits  float64
	reserved *reservation
}

// addTo puts the charge on the result, when there was one.
func (s scheduledCharge) addTo(result map[string]any) {
	if s.charged {
		result["scheduledRun"] = map[string]any{"credits": s.credits, "note": scheduledRunNote}
	}
}

// gateScheduledSpend reads the table's schedule state and, when it can run by itself, refuses
// unless both yeses were given, and refuses when a run of the table would reach a column the
// column guard does not permit (the run sends what the write adds to every column). gated
// reports whether the caller must price the write.
func gateScheduledSpend(ctx context.Context, cfg Config, c *Client, workspaceID string, table responses.TableResponse, acknowledged bool, what string) (scheduleState, bool, error) {
	state := tableSchedule(ctx, c, workspaceID, table)
	if state == scheduleNone {
		return state, false, nil
	}
	if err := gateSchedule(cfg, state, table.ID, acknowledged, what); err != nil {
		return state, false, err
	}
	if err := newColumnGuard(cfg, c, workspaceID).require(ctx, table.Columns, "let a scheduled run reach"); err != nil {
		return state, false, err
	}
	return state, true, nil
}

// reserveScheduled checks credits (what one scheduled run would spend on the write) plus
// spentBefore (what the call already counted) against the per-call credit cap, then reserves
// credits from the session budget.
func reserveScheduled(cfg Config, c *Client, state scheduleState, credits, spentBefore float64, what string) (scheduledCharge, error) {
	if spentBefore+credits > cfg.MaxCreditsPerRun {
		return scheduledCharge{state: state}, &ToolError{
			Code: "over_credit_cap",
			Message: fmt.Sprintf("one scheduled run of this table would spend about %.4g credits on %s (%.4g in this call), "+
				"over the per-call cap TEXAU_MCP_MAX_CREDITS_PER_RUN (%.4g). Write less in one call, or ask a person to do it.",
				credits, what, spentBefore+credits, cfg.MaxCreditsPerRun),
		}
	}
	r, err := c.budget.reserve(credits)
	if err != nil {
		return scheduledCharge{state: state}, err
	}
	return scheduledCharge{state: state, charged: true, credits: credits, reserved: r}, nil
}

// estimateScheduled asks the server what a run with req would spend.
func estimateScheduled(ctx context.Context, c *Client, tableID, workspaceID string, req requests.RunEstimateRequest) (responses.RunEstimateResponse, error) {
	// RunEstimate writes RunEstimateResponse directly without a message envelope.
	var est responses.RunEstimateResponse
	err := c.DoRawPaced(ctx, http.MethodPost, "/tables/"+tableID+"/run-estimate", nil, workspaceID, req, &est)
	return est, err
}

// perRowScheduledPrice is what a run of the whole table spends on one row, from the estimate
// of a table run on its first row with data. The estimate prices every column the same way for
// every row, so new rows cost the same.
func perRowScheduledPrice(ctx context.Context, c *Client, tableID, workspaceID string) (float64, error) {
	one := 1
	est, err := estimateScheduled(ctx, c, tableID, workspaceID, requests.RunEstimateRequest{TargetType: requests.JobTargetTypeTable, RowLimit: &one})
	if err != nil {
		return 0, err
	}
	if est.WillRun < 1 {
		return 0, &ToolError{
			Code: "unpriced_columns",
			Message: "texau-mcp prices what this table's schedule or webhook would spend on new rows from a row already in it, " +
				"and the table has no row with data yet. A person can add the first rows in the web app.",
		}
	}
	return est.Credits / float64(est.WillRun), nil
}

// chargeScheduledRows gates and prices rows added to the table. spentBefore is what the call
// already counted against the per-call cap.
func chargeScheduledRows(ctx context.Context, cfg Config, c *Client, workspaceID string, table responses.TableResponse, acknowledged bool, rows int, spentBefore float64) (scheduledCharge, error) {
	if !tableRunSpends(table.Columns) {
		return scheduledCharge{state: tableSchedule(ctx, c, workspaceID, table)}, nil
	}
	state, gated, err := gateScheduledSpend(ctx, cfg, c, workspaceID, table, acknowledged, fmt.Sprintf("add %d row(s)", rows))
	if err != nil || !gated {
		return scheduledCharge{state: state}, err
	}
	perRow, err := perRowScheduledPrice(ctx, c, table.ID, workspaceID)
	if err != nil {
		return scheduledCharge{state: state}, err
	}
	return reserveScheduled(cfg, c, state, perRow*float64(rows), spentBefore, fmt.Sprintf("%d new row(s)", rows))
}

// chargeScheduledCells gates and prices cell writes: edits maps each written row id to the
// column ids it writes. Only rows with a write that a paid column reads or fills count.
func chargeScheduledCells(ctx context.Context, cfg Config, c *Client, workspaceID string, table responses.TableResponse, acknowledged bool, rowOrder []string, edits map[string][]string, spentBefore float64) (scheduledCharge, error) {
	var rows []string
	for _, rowID := range rowOrder {
		if len(affectedPaidColumns(table.Columns, edits[rowID])) > 0 {
			rows = append(rows, rowID)
		}
	}
	if len(rows) == 0 {
		return scheduledCharge{state: tableSchedule(ctx, c, workspaceID, table)}, nil
	}
	state, gated, err := gateScheduledSpend(ctx, cfg, c, workspaceID, table, acknowledged,
		"change cells that paid columns read or fill (the next scheduled run would run them again)")
	if err != nil || !gated {
		return scheduledCharge{state: state}, err
	}
	est, err := estimateScheduled(ctx, c, table.ID, workspaceID, requests.RunEstimateRequest{TargetType: requests.JobTargetTypeRow, RowIDs: rows})
	if err != nil {
		return scheduledCharge{state: state}, err
	}
	return reserveScheduled(cfg, c, state, est.Credits, spentBefore, fmt.Sprintf("%d changed row(s)", len(rows)))
}

// chargeScheduledColumns gates and prices a change to what paid columns read or how they run:
// the next scheduled run computes them on every row.
func chargeScheduledColumns(ctx context.Context, cfg Config, c *Client, workspaceID string, table responses.TableResponse, acknowledged bool, paid []responses.ColumnResponse) (scheduledCharge, error) {
	if len(paid) == 0 {
		return scheduledCharge{state: tableSchedule(ctx, c, workspaceID, table)}, nil
	}
	state, gated, err := gateScheduledSpend(ctx, cfg, c, workspaceID, table, acknowledged,
		"change what paid columns read (the next scheduled run would compute them again on every row)")
	if err != nil || !gated {
		return scheduledCharge{state: state}, err
	}
	ids := make([]string, 0, len(paid))
	for _, col := range paid {
		ids = append(ids, col.ID)
	}
	est, err := estimateScheduled(ctx, c, table.ID, workspaceID, requests.RunEstimateRequest{TargetType: requests.JobTargetTypeColumn, ColumnIDs: ids})
	if err != nil {
		return scheduledCharge{state: state}, err
	}
	return reserveScheduled(cfg, c, state, est.Credits, 0, "column(s) "+columnIDList(paid))
}

// tableRowTotal is the table's row count, from the first page of its data.
func tableRowTotal(ctx context.Context, c *Client, tableID, workspaceID string) (int, error) {
	q := url.Values{}
	q.Set("page", "1")
	q.Set("limit", strconv.Itoa(MaxRowsPerCall))
	// GetTableData writes {"data","pagination"} directly, not in a message envelope.
	var body responses.TableDataResponse
	if err := c.DoRawPaced(ctx, http.MethodGet, "/tables/"+tableID+"/data", q, workspaceID, nil, &body); err != nil {
		return 0, err
	}
	return max(body.Pagination.Total, len(body.Data)), nil
}

// newColumnPerRow is what a new paid column will spend per row, from the catalog: the
// action's basic credits, the AI model's estimate, or the waterfall template's estimate.
func newColumnPerRow(ctx context.Context, c *Client, workspaceID string, args addColumnArgs, req requests.CreateColumnRequest) (float64, error) {
	unpriced := &ToolError{Code: "unpriced_columns", Message: "texau-mcp cannot price this column from the catalog, so it " +
		"cannot count what the table's schedule or webhook would spend on it; a person can add it in the web app"}
	switch args.Kind {
	case "enrichment":
		if req.ActionID == nil {
			return 0, unpriced
		}
		action, err := getAction(ctx, c, workspaceID, *req.ActionID)
		if err != nil {
			return 0, err
		}
		var pricing struct {
			Credits struct {
				Basic     *float64 `json:"basic"`
				PerRecord *float64 `json:"per_record"`
			} `json:"credits"`
		}
		if json.Unmarshal(action.PricingConfig, &pricing) != nil || pricing.Credits.Basic == nil ||
			(pricing.Credits.PerRecord != nil && *pricing.Credits.PerRecord > 0) {
			return 0, unpriced
		}
		return *pricing.Credits.Basic, nil
	case "ai":
		pc, _ := req.ProcessorConfig["promptConfig"].(map[string]any)
		modelID, _ := pc["modelId"].(string)
		// ListAIModels writes {"message","data": []AIModelResponse}.
		var models []responses.AIModelResponse
		if err := c.DoPaced(ctx, http.MethodGet, "/ai-models", nil, workspaceID, nil, &models); err != nil {
			return 0, err
		}
		for _, m := range models {
			if modelID != "" && strings.EqualFold(m.ID, modelID) {
				return m.CreditCostEstimate, nil
			}
		}
		return 0, unpriced
	case "waterfall":
		if req.WaterfallTemplateID == nil {
			return 0, unpriced
		}
		tmpl, err := getWaterfallTemplate(ctx, c, workspaceID, *req.WaterfallTemplateID)
		if err != nil {
			return 0, err
		}
		if tmpl.CreditCostEstimate == nil {
			return 0, unpriced
		}
		return *tmpl.CreditCostEstimate, nil
	}
	// Any other kind cannot be priced here: refused, never counted as free.
	return 0, unpriced
}

// chargeScheduledNewColumn prices a new paid column on a table the gate let through: the
// column's catalog price on every row the table has.
func chargeScheduledNewColumn(ctx context.Context, cfg Config, c *Client, workspaceID, tableID string, state scheduleState, args addColumnArgs, req requests.CreateColumnRequest) (scheduledCharge, error) {
	if state == scheduleNone {
		return scheduledCharge{state: state}, nil
	}
	perRow, err := newColumnPerRow(ctx, c, workspaceID, args, req)
	if err != nil {
		return scheduledCharge{state: state}, err
	}
	rows, err := tableRowTotal(ctx, c, tableID, workspaceID)
	if err != nil {
		return scheduledCharge{state: state}, err
	}
	return reserveScheduled(cfg, c, state, perRow*float64(rows), 0, fmt.Sprintf("the new column on %d row(s)", rows))
}
