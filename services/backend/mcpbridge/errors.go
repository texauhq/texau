package mcpbridge

import "errors"

// ToolError is a business failure with a stable code returned in a tool result's
// structuredContent.
//
// Stable codes used in this package:
//   - not_logged_in: token file missing, unreadable, or has unsafe permissions
//   - token_expired: upstream returned HTTP 401
//   - forbidden: upstream returned HTTP 403
//   - not_found: upstream returned HTTP 404 or workspace not in workspace list
//   - rate_limited: upstream returned HTTP 429 or local client limiter exhausted
//   - insufficient_credits: upstream returned HTTP 402
//   - invalid_arguments: malformed or out-of-range tool arguments
//   - over_credit_cap: max_credits or estimated credits exceed the configured cap
//   - over_row_cap: row_limit, len(row_ids), or estimated willRun exceeds MaxRowsPerRun
//   - unpriced_columns: run reaches columns that the backend estimate cannot price
//   - run_already_active: another job is already active on the table
//   - http_column_refused: target or reachable column sends HTTP to a user-supplied URL or
//     webhook, or has a config texau-mcp cannot see or parse, or a cell write, column change or
//     auto-run would reach one. No setting allows these.
//   - side_effect_refused: the column acts in another service or fetches an address from the
//     row (CRM, outreach, web fetch, AI with web search or tools, any action outside the
//     enrichment allow-list), and TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS is not true
//   - auto_run_refused: a write would make the server auto-run columns and allow_auto_run is
//     not true; test_column's run would also run later columns
//   - auto_run_refused also covers a write (update_cells, add_rows, import_rows) or auto_run: true
//     whose auto-run would spend credits or the user's keys without TEXAU_MCP_ALLOW_AUTO_RUN=true
//   - hidden_settings_refused: the column, or a run or auto-run the call would cause, reaches a
//     column whose settings the server hides (system-prompt AI columns). No setting allows it.
//   - scheduled_table_refused: on a table with an active schedule or incoming webhook (or whose
//     flags cannot be read), a write that gives a scheduled run more to spend on (add_rows or
//     import_rows into a table with a paid column, update_cells on a cell a paid column reads or
//     fills, update_column of a paid column's inputs or integration or of a formula a paid column
//     reads, add_column of a paid kind, update_column auto_run: true), without
//     TEXAU_MCP_ALLOW_AUTO_RUN=true and acknowledge_scheduled_table: true. With both, one
//     scheduled run is estimated, capped per call and reserved from the session budget
//   - unpriced_columns also covers rows for a scheduled table that has no row to price from, and a
//     new paid column the catalog cannot price
//   - session_budget_exceeded: the start would go over this process's
//     TEXAU_MCP_MAX_CREDITS_PER_SESSION or TEXAU_MCP_MAX_RUNS_PER_SESSION (a budget of 0 credits
//     starts no paid runs)
//   - result_too_large: a read tool's result would be over MaxResultBytes even after the tool's
//     own trimming; the agent should ask for less. A write tool's oversized result is instead
//     shortened (truncated: true) and keeps its success or error state.
//   - api_token_invalid: a personal access token was refused (expired, revoked, its owner lost
//     access, the workspace is read-only, or tokens are off on the server)
//   - insecure_transport, route_not_allowed, insufficient_scope, insufficient_role,
//     workspace_mismatch, column_not_allowed, payload_too_large, run_limit, table_busy,
//     agent_access_unavailable: the server's personal access token refusals (apitoken.go);
//     column_not_allowed is also texau-mcp refusing a column the server says a token may not use
//   - upstream_error: any other upstream HTTP or transport failure. On POST or PATCH (except the
//     read-only run estimate), a transport failure, a timeout, a 500, 502, 503 or 504, or a 2xx
//     that cannot be read means the outcome is unknown (outcomeUnknown: true; the message says so)
type ToolError struct {
	Code    string
	Message string
	// Upstream is true when Message quotes the API's error text; the result then has
	// UpstreamNotice.
	Upstream bool
	// OutcomeUnknown is true when a POST or PATCH got no clear answer (network error, timeout,
	// a 5xx, or an unreadable body): the server may or may not have applied it.
	OutcomeUnknown bool
	// NotStarted is true when the server refused the request before doing anything (the
	// personal access token refusals): nothing was written or started.
	NotStarted bool
	// RetryAfterSeconds is the server's Retry-After, when it sent one: wait that long first.
	RetryAfterSeconds int
}

// outcomeUnknownMessage is the message of a write that got no answer.
const outcomeUnknownMessage = "the request got no clear answer (network error, timeout or server error), so its outcome " +
	"is unknown: the server may or may not have applied it. Verify with read_rows (or get_table_schema for column changes, " +
	"get_run_status for runs) before retrying"

// runOutcomeUnknownMessage is the message of a run start that got no clear answer.
const runOutcomeUnknownMessage = "starting the run got no clear answer (network error, timeout or server error), so " +
	"whether it started is unknown. A run does not show in the rows: call get_run_status (and get_credit_balance if metered) before " +
	"starting it again, or it may run and charge twice. Its estimate stays counted against the session budget"

// isOutcomeUnknown reports whether err is a write whose outcome is unknown.
func isOutcomeUnknown(err error) bool {
	var te *ToolError
	return errors.As(err, &te) && te != nil && te.OutcomeUnknown
}

func (e *ToolError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}
