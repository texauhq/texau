package mcpbridge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// Writing a cell can start a run with no run call. services.UpdateCell and
// services.UpdateCellsBulk (services/services.go) call findFirstAutoTriggerTargetColumnID for
// each edited column: the lowest-order processor, derived or out column whose run_settings has
// auto_trigger true and that is the edited column or lists it in depends_on or trigger_columns.
// They then call RunTable for that column with RunDownstream true, and the workflow service
// (processor.filterColumnsByDependencies) runs every later column too, whatever its own
// auto_trigger says. Such a run skips texau-mcp's estimate, credit cap and HTTP refusal, so the
// write tools check it first with autoRunPlan.

// runSettingsOf mirrors services.extractRunSettingsFromColumn: the first config, in the order
// processor, derived, datasource, out, that holds a run_settings object. Like the backend's
// normalizeConfigMap it also reads run_settings sent as a JSON string. A value that cannot be
// read makes the column unreadable (see unreadableConfig), which the column guard refuses.
func runSettingsOf(col responses.ColumnResponse) map[string]any {
	for _, cfg := range []map[string]any{col.ProcessorConfig, col.DerivedConfig, col.DatasourceConfig, col.OutConfig} {
		if cfg == nil {
			continue
		}
		if rs, present, ok := configValue(cfg, "run_settings"); present && ok && rs != nil {
			return rs
		}
	}
	return nil
}

func stringList(v any) []string {
	switch list := v.(type) {
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return list
	}
	return nil
}

func containsFoldString(list []string, s string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), s) {
			return true
		}
	}
	return false
}

// autoTriggerTarget mirrors services.findFirstAutoTriggerTargetColumnID for one edited column.
func autoTriggerTarget(columns []responses.ColumnResponse, editedID string) (responses.ColumnResponse, bool) {
	targets := autoTriggerTargets(columns, editedID)
	if len(targets) == 0 {
		return responses.ColumnResponse{}, false
	}
	return targets[0], true
}

// autoTriggerTargets mirrors services.findAutoTriggerTargetColumnIDs for one edited column,
// returning all matching auto_trigger targets (and pure derived columns feeding them) sorted by ColumnOrder.
func autoTriggerTargets(columns []responses.ColumnResponse, editedID string) []responses.ColumnResponse {
	byID := make(map[string]responses.ColumnResponse, len(columns))
	autoTrig := make(map[string]bool, len(columns))
	pureDerived := make(map[string]bool, len(columns))
	dependents := make(map[string][]string, len(columns))
	directMatches := make([]responses.ColumnResponse, 0)

	for _, col := range columns {
		switch col.ColumnType {
		case "processor", "derived", "out":
		default:
			continue
		}
		key := strings.ToLower(col.ID)
		byID[key] = col
		if rs := runSettingsOf(col); rs != nil {
			on, _ := rs["auto_trigger"].(bool)
			autoTrig[key] = on
		}
		pureDerived[key] = isMCPPureDerived(col)
	}
	for key, col := range byID {
		deps := mcpColumnDeps(col, byID)
		if rs := runSettingsOf(col); rs != nil {
			for _, tc := range stringList(rs["trigger_columns"]) {
				tcKey := strings.ToLower(strings.TrimSpace(tc))
				if tcKey != "" {
					deps = append(deps, tcKey)
				}
			}
		}
		for _, depKey := range deps {
			dependents[depKey] = append(dependents[depKey], key)
		}
		rs := runSettingsOf(col)
		if strings.EqualFold(col.ID, editedID) ||
			containsFoldString(deps, editedID) ||
			(rs != nil && (containsFoldString(stringList(rs["depends_on"]), editedID) ||
				containsFoldString(stringList(rs["trigger_columns"]), editedID))) {
			directMatches = append(directMatches, col)
		}
	}

	feedsAuto := func(startKey string) bool {
		if autoTrig[startKey] {
			return true
		}
		if !pureDerived[startKey] {
			return false
		}
		visited := map[string]bool{startKey: true}
		q := []string{startKey}
		for len(q) > 0 {
			curr := q[0]
			q = q[1:]
			for _, nextKey := range dependents[curr] {
				if autoTrig[nextKey] {
					return true
				}
				if pureDerived[nextKey] && !visited[nextKey] {
					visited[nextKey] = true
					q = append(q, nextKey)
				}
			}
		}
		return false
	}

	seen := make(map[string]bool, len(directMatches))
	out := make([]responses.ColumnResponse, 0, len(directMatches))
	for _, col := range directMatches {
		key := strings.ToLower(col.ID)
		if seen[key] || !feedsAuto(key) {
			continue
		}
		seen[key] = true
		out = append(out, col)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ColumnOrder != out[j].ColumnOrder {
			return out[i].ColumnOrder < out[j].ColumnOrder
		}
		return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID)
	})
	return out
}

// downstreamFrom returns the columns an auto-trigger run of target computes: target,
// auto_trigger descendants (and pure derived columns feeding them), and waterfall providers
// of reached waterfall parents, sorted by ColumnOrder.
func downstreamFrom(columns []responses.ColumnResponse, target responses.ColumnResponse) []responses.ColumnResponse {
	byID := make(map[string]responses.ColumnResponse, len(columns))
	for _, col := range columns {
		byID[strings.ToLower(col.ID)] = col
	}
	reached := map[string]responses.ColumnResponse{
		strings.ToLower(target.ID): target,
	}
	for _, col := range mcpAutoTriggerDescendants(columns, byID, target) {
		if col.ColumnType == "static" || isRegularChildColumn(col) {
			continue
		}
		reached[strings.ToLower(col.ID)] = col
	}
	groups := map[string]bool{}
	for _, col := range reached {
		if isWaterfallParent(col) {
			groups[*col.WaterfallGroupID] = true
		}
	}
	for _, col := range columns {
		if col.WaterfallGroupID != nil && groups[*col.WaterfallGroupID] {
			reached[strings.ToLower(col.ID)] = col
		}
	}
	out := make([]responses.ColumnResponse, 0, len(reached))
	for _, col := range reached {
		out = append(out, col)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ColumnOrder < out[j].ColumnOrder })
	return out
}

// autoRun is what writing to some columns would start on its own.
type autoRun struct {
	// triggers are the auto-trigger columns the writes would start.
	triggers []responses.ColumnResponse
	// runs are every column those runs compute.
	runs []responses.ColumnResponse
}

func (a autoRun) any() bool { return len(a.triggers) > 0 }

// autoRunPlan returns what writing cells in editedIDs would start without a run call.
func autoRunPlan(columns []responses.ColumnResponse, editedIDs []string) autoRun {
	var plan autoRun
	seenTrigger := map[string]bool{}
	seenRun := map[string]bool{}
	for _, edited := range editedIDs {
		for _, target := range autoTriggerTargets(columns, edited) {
			tKey := strings.ToLower(target.ID)
			if seenTrigger[tKey] {
				continue
			}
			seenTrigger[tKey] = true
			plan.triggers = append(plan.triggers, target)
			for _, col := range downstreamFrom(columns, target) {
				key := strings.ToLower(col.ID)
				if seenRun[key] {
					continue
				}
				seenRun[key] = true
				plan.runs = append(plan.runs, col)
			}
		}
	}
	return plan
}

// scheduleNote goes on results for tables with an active schedule.
const scheduleNote = "This table has an active schedule or an incoming webhook: the runs they start on the server " +
	"are outside texau-mcp's credit and row caps and its column checks."

// scheduleState says whether the server can start runs on a table by itself (an active
// schedule, or rows arriving by incoming webhook), outside texau-mcp's caps.
type scheduleState int

const (
	scheduleNone scheduleState = iota
	scheduleOn
	scheduleUnknown
)

// scheduleUnknownNote goes on results when texau-mcp could not read the flags.
const scheduleUnknownNote = "texau-mcp could not tell whether this table has an active schedule or an incoming " +
	"webhook (the workspace table list did not answer or did not list it). If it has, the runs they start on the " +
	"server are outside texau-mcp's credit and row caps and its column checks."

// tableListPages caps how many pages of the table list tableSchedule reads.
const tableListPages = 5

// tableSchedule reads hasScheduler and hasWebhook for the table. Servers with #920 fill them
// on GET /tables/:id, so a true there is trusted. Older servers always send false there
// (responses.ToTableResponse left both false), so a false proves nothing: then the workspace
// table list (services.GetWorkspaceTables), which has the real flags, is read, filtered to the
// table's workbook. Anything that keeps texau-mcp from finding the table there gives
// scheduleUnknown.
func tableSchedule(ctx context.Context, c *Client, workspaceID string, table responses.TableResponse) scheduleState {
	if table.HasScheduler || table.HasWebhook {
		return scheduleOn
	}
	for page := 1; page <= tableListPages; page++ {
		q := url.Values{}
		q.Set("page", strconv.Itoa(page))
		q.Set("limit", strconv.Itoa(listTablesLimit))
		if table.WorkbookID != nil && *table.WorkbookID != "" {
			q.Set("workbookId", *table.WorkbookID)
		}
		var body workspaceTablesBody
		if err := c.DoRawPaced(ctx, http.MethodGet, "/workspaces/"+workspaceID+"/tables", q, workspaceID, nil, &body); err != nil {
			return scheduleUnknown
		}
		for _, t := range body.Data {
			if strings.EqualFold(t.ID, table.ID) {
				if t.HasScheduler || t.HasWebhook {
					return scheduleOn
				}
				return scheduleNone
			}
		}
		if len(body.Data) == 0 || page*listTablesLimit >= body.Pagination.Total {
			break
		}
	}
	return scheduleUnknown
}

// scheduledTableGate refuses a change that would let the server spend on a table that runs by
// itself (an active schedule or an incoming webhook), or whose flags texau-mcp could not read:
// a schedule runs every column of the table, and a webhook runs every column of each row it
// adds, with no estimate and outside texau-mcp's caps. It passes only with
// TEXAU_MCP_ALLOW_AUTO_RUN=true and acknowledge_scheduled_table: true. what names the change,
// for example "add a paid column". It returns the state for the result's note.
func scheduledTableGate(ctx context.Context, cfg Config, c *Client, workspaceID string, table responses.TableResponse, acknowledged bool, what string) (scheduleState, error) {
	state := tableSchedule(ctx, c, workspaceID, table)
	return state, gateSchedule(cfg, state, table.ID, acknowledged, what)
}

// gateSchedule is scheduledTableGate for a state already read.
func gateSchedule(cfg Config, state scheduleState, tableID string, acknowledged bool, what string) error {
	if state == scheduleNone || (cfg.AllowAutoRun && acknowledged) {
		return nil
	}
	lead := "table " + tableID + " has an active schedule or an incoming webhook"
	if state == scheduleUnknown {
		lead = "texau-mcp could not tell whether table " + tableID + " has an active schedule or an incoming webhook " +
			"(the server did not say), so it treats it as if it has"
	}
	spend := "spend credits or your own keys by itself"
	if cfg.PlatformProviders {
		spend = "spend credits by itself"
	}
	return &ToolError{
		Code: "scheduled_table_refused",
		Message: "texau-mcp will not " + what + ": " + lead + ". On such a table every scheduled run runs every column on " +
			"all its rows, and every webhook row runs every column, so the change would make the server " +
			spend + ", outside texau-mcp's caps. A person can make it in the web app. Only if the person " +
			"running texau-mcp set TEXAU_MCP_ALLOW_AUTO_RUN=true may you pass acknowledge_scheduled_table: true; texau-mcp " +
			"then counts what one scheduled run would spend on the change against its caps, and later runs stay outside them.",
	}
}

// note is the result note for the state, or "".
func (s scheduleState) note() string {
	switch s {
	case scheduleOn:
		return scheduleNote
	case scheduleUnknown:
		return scheduleUnknownNote
	}
	return ""
}

// addScheduleNote sets result["scheduleNote"] when the state calls for one.
func addScheduleNote(result map[string]any, s scheduleState) {
	if n := s.note(); n != "" {
		result["scheduleNote"] = n
	}
}

// maxLabelsListed caps column lists in messages and notes.
const maxLabelsListed = 20

// columnIDList lists column ids for a message, at most maxLabelsListed, then "and N more".
// Messages carry ids only: column names are untrusted table text.
func columnIDList(cols []responses.ColumnResponse) string {
	ids := make([]string, 0, len(cols))
	for i, col := range cols {
		if i == maxLabelsListed {
			ids = append(ids, fmt.Sprintf("and %d more", len(cols)-maxLabelsListed))
			break
		}
		ids = append(ids, col.ID)
	}
	return strings.Join(ids, ", ")
}

// guardAutoRunColumns refuses when an auto-run the writes would start reaches a column the
// column guard does not permit (http_column_refused or side_effect_refused).
func guardAutoRunColumns(ctx context.Context, g *columnGuard, plan autoRun) error {
	for _, col := range plan.runs {
		v, err := g.column(ctx, col)
		if err != nil {
			return err
		}
		if g.permits(v) {
			continue
		}
		te := refusal(v, "column "+col.ID, "auto-run").(*ToolError)
		te.Message = "writing these cells would make the server auto-run " + columnIDList(plan.triggers) +
			" and every column after it; " + te.Message + " Turn auto-run off on the trigger column first."
		return te
	}
	return nil
}

// autoRunSummary lists the auto-run columns for a tool result (ids only; at most maxLabelsListed).
func autoRunSummary(cols []responses.ColumnResponse) []string {
	out := make([]string, 0, len(cols))
	for i, col := range cols {
		if i == maxLabelsListed {
			break
		}
		out = append(out, col.ID)
	}
	return out
}

// spends reports whether the auto-run computes a column that spends credits or the user's own
// keys: anything but plain and formula columns (a waterfall parent's providers are processors).
func (a autoRun) spends() bool {
	for _, col := range a.runs {
		if col.ColumnType != "static" && col.ColumnType != "derived" {
			return true
		}
	}
	return false
}

// autoRunWrite is a checked write that may make the server auto-run columns.
type autoRunWrite struct {
	plan      autoRun
	paid      bool
	scheduled scheduleState
	columns   []responses.ColumnResponse
}

// checkAutoRunWrite reads the table (again on every call, so each import batch is checked
// against the table as it is then) and decides whether writing cells in editedIDs may go ahead,
// before anything is written:
//   - every column the auto-run reaches must pass the column guard;
//   - an auto-run that spends (anything but formulas) needs TEXAU_MCP_ALLOW_AUTO_RUN=true and
//     the call's allow_auto_run: true, at most TEXAU_MCP_MAX_ROWS_PER_RUN rows that trigger it,
//     and no reached column the estimate cannot price.
//
// rows lists, per written row, the column ids written. The caller then prices the auto-run with
// priceAutoRun once it knows the row ids.
func checkAutoRunWrite(ctx context.Context, cfg Config, c *Client, tableID, workspaceID string, editedIDs []string, allowArg bool, rows [][]string) (autoRunWrite, error) {
	table, err := getTable(ctx, c, tableID, workspaceID)
	if err != nil {
		return autoRunWrite{}, err
	}
	return checkAutoRunWriteOn(ctx, cfg, c, workspaceID, table, tableSchedule(ctx, c, workspaceID, table), editedIDs, allowArg, rows)
}

// autoRunSpendText says what a write that starts a paid auto-run would do.
func autoRunSpendText(cfg Config, triggers []responses.ColumnResponse) string {
	spend := "spending credits or your own provider keys"
	if cfg.PlatformProviders {
		spend = "spending credits"
	}
	return "writing these cells makes the server auto-run " + columnIDList(triggers) +
		" and every column after it, " + spend + " without run_table"
}

// checkAutoRunWriteOn is checkAutoRunWrite for a table and schedule state the caller just read.
func checkAutoRunWriteOn(ctx context.Context, cfg Config, c *Client, workspaceID string, table responses.TableResponse, scheduled scheduleState, editedIDs []string, allowArg bool, rows [][]string) (autoRunWrite, error) {
	w := autoRunWrite{plan: autoRunPlan(table.Columns, editedIDs), scheduled: scheduled, columns: table.Columns}
	if !w.plan.any() {
		return w, nil
	}
	if err := guardAutoRunColumns(ctx, newColumnGuard(cfg, c, workspaceID), w.plan); err != nil {
		return autoRunWrite{}, err
	}
	if !w.plan.spends() {
		return w, nil
	}
	w.paid = true
	what := autoRunSpendText(cfg, w.plan.triggers)
	if !cfg.AllowAutoRun {
		return autoRunWrite{}, &ToolError{
			Code: "auto_run_refused",
			Message: what + ". texau-mcp refuses such writes unless the person running it sets TEXAU_MCP_ALLOW_AUTO_RUN=true. " +
				"Turn auto-run off on the trigger column (update_column auto_run false), write, then use estimate_run and run_table.",
		}
	}
	if !allowArg {
		return autoRunWrite{}, &ToolError{
			Code:    "auto_run_refused",
			Message: what + ". Pass allow_auto_run: true to confirm; it is priced and capped like run_table.",
		}
	}
	if triggerRows, maxRows := len(triggerRowIndexes(table.Columns, rows)), effectiveMaxRowsPerRun(cfg); triggerRows > maxRows {
		return autoRunWrite{}, &ToolError{
			Code:    "over_row_cap",
			Message: fmt.Sprintf("%d written row(s) would auto-run; the per-run row cap (TEXAU_MCP_MAX_ROWS_PER_RUN) is %d", triggerRows, maxRows),
		}
	}
	for _, trigger := range w.plan.triggers {
		runPlan, err := planRunColumns(table.Columns, []string{trigger.ID})
		if err != nil {
			return autoRunWrite{}, &ToolError{Code: "unpriced_columns", Message: "the auto-run of column " + trigger.ID + " cannot be priced"}
		}
		if len(runPlan.unpricedIDs) > 0 {
			return autoRunWrite{}, &ToolError{
				Code:    "unpriced_columns",
				Message: "the auto-run reaches column(s) that the estimate cannot price: " + nameList(runPlan.unpricedIDs),
			}
		}
	}
	return w, nil
}

// triggerRowIndexes returns the indexes of rows (each the column ids it writes) that have at
// least one write in a column that starts an auto-run.
func triggerRowIndexes(columns []responses.ColumnResponse, rows [][]string) []int {
	var out []int
	for i, edited := range rows {
		for _, id := range edited {
			if len(autoTriggerTargets(columns, id)) > 0 {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

// priceAutoRun estimates the auto-runs on rowIDs (one POST /run-estimate per trigger with
// runDownstream true, as the backend's runAutoTriggerAsync runs them), refuses when the total
// is over TEXAU_MCP_MAX_CREDITS_PER_RUN, and reserves it from the session budget. Summing per
// trigger can only overcount. The caller settles the reservation with the write's error.
func priceAutoRun(ctx context.Context, cfg Config, c *Client, tableID, workspaceID string, w autoRunWrite, rowIDs []string, spentBefore float64) (float64, *reservation, error) {
	if !w.paid || len(rowIDs) == 0 {
		return 0, nil, nil
	}
	total := 0.0
	for _, trigger := range w.plan.triggers {
		req := requests.RunEstimateRequest{
			TargetType:    requests.JobTargetTypeColumn,
			ColumnIDs:     []string{trigger.ID},
			RowIDs:        rowIDs,
			RunDownstream: true,
		}
		// RunEstimate writes RunEstimateResponse directly without a message envelope.
		var est responses.RunEstimateResponse
		if err := c.DoRawPaced(ctx, http.MethodPost, "/tables/"+tableID+"/run-estimate", nil, workspaceID, req, &est); err != nil {
			return 0, nil, err
		}
		total += est.Credits
	}
	if spentBefore+total > cfg.MaxCreditsPerRun {
		return total, nil, &ToolError{
			Code: "over_credit_cap",
			Message: fmt.Sprintf("the auto-run these writes start is estimated at %.4g credits (%.4g in this call so far), over the per-run cap TEXAU_MCP_MAX_CREDITS_PER_RUN (%.4g)",
				total, spentBefore+total, cfg.MaxCreditsPerRun),
		}
	}
	r, err := c.budget.reserve(total)
	if err != nil {
		return total, nil, err
	}
	return total, r, nil
}

// addAutoRunNote tells the agent which runs its cell writes started on the server.
func addAutoRunNote(result map[string]any, w autoRunWrite, credits float64) {
	addScheduleNote(result, w.scheduled)
	if !w.plan.any() {
		return
	}
	result["autoRunStarted"] = autoRunSummary(w.plan.triggers)
	if w.paid {
		result["autoRunEstimate"] = map[string]any{"credits": credits}
		result["autoRunNote"] = "The server started these auto-run columns (and every column after them) for the written rows, " +
			"as you confirmed with allow_auto_run; the estimate above was checked against the per-run caps. Check progress with get_run_status."
		return
	}
	result["autoRunNote"] = "The server started these formula columns (and every column after them) for the written rows; they spend no credits."
}
