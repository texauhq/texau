package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// One classification decides what texau-mcp may create, change, run or let a write auto-run.
// It is about what a column does, not only its type:
//
//   - riskSafe: plain and formula columns, and catalog actions whose type is on the enrichment
//     allow-list and that are not CRM, outreach, integration or web-fetch actions. AI columns
//     whose prompt settings are visible and have web search and tools off.
//   - riskSideEffect: anything that sends row data to a third party as an action on the user's
//     behalf or fetches an address taken from the row: CRM create/update/delete, outreach,
//     web scrape / meta tags / tech stack style actions, AI columns with web search or tools,
//     and any action whose type is missing or not on the allow-list (default deny).
//     TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS=true permits these.
//   - riskHidden: columns whose settings the server hides from texau-mcp (system-prompt AI
//     columns: responses.sanitizeProcessorConfig keeps only their prompt id, name, source,
//     input mapping and run settings). The engine runs an http_endpoint before the prompt, so
//     such a column may send data anywhere. Never permitted (hidden_settings_refused).
//   - riskRefused: http_endpoint and outgoing-webhook columns, configs the bridge cannot
//     parse, actions missing from the catalog, and column kinds it does not know. Never permitted.
type columnRisk int

const (
	riskSafe columnRisk = iota
	riskSideEffect
	riskHidden
	riskRefused
	// riskTokenRefused: with an API token, a column the server says a token may not use (or
	// did not judge). Never permitted.
	riskTokenRefused
)

// hiddenVerdict is the verdict for a column whose settings the server hides.
var hiddenVerdict = verdict{riskHidden, "its settings are hidden from texau-mcp, so texau-mcp cannot tell whether it sends " +
	"data out (an HTTP request or web search); run it in the app"}

// verdict is a classification with a fixed, bridge-written reason (no catalog or table text).
type verdict struct {
	risk   columnRisk
	reason string
}

var (
	safeVerdict = verdict{risk: riskSafe}

	// enrichmentActionTypes is the allow-list of actionLabels.type values (db/seeds/0005_action_registry.sql)
	// for actions that look data up and return it. Everything else, including a missing type, is denied.
	enrichmentActionTypes = map[string]bool{
		"enrich data":  true,
		"extract data": true,
		"format data":  true,
		"utility":      true,
	}
	// sideEffectCategories are ActionRegistry.categories (or actionLabels.categories) values for
	// actions that act in another service: CRM records, outreach campaigns, integrations.
	sideEffectCategories = map[string]bool{
		"crm":         true,
		"integration": true,
		"outreach":    true,
		"campaigns":   true,
	}
	// webFetchLabels are actionLabels.categories values of actions whose provider fetches an address.
	webFetchLabels = map[string]bool{
		"scraping":     true,
		"web scraping": true,
		"website":      true,
		"seo":          true,
		"metadata":     true,
		"url":          true,
	}
)

type actionLabels struct {
	Type       string   `json:"type"`
	Categories []string `json:"categories"`
}

// parseActionLabels reads actionLabels, also when the backend sends it as a JSON string.
func parseActionLabels(raw json.RawMessage) (actionLabels, bool) {
	var labels actionLabels
	if len(raw) == 0 || string(raw) == "null" {
		return labels, true
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return labels, false
		}
		raw = json.RawMessage(s)
	}
	if json.Unmarshal(raw, &labels) != nil {
		return labels, false
	}
	return labels, true
}

// urlInputName reports whether an action input carries a web address the provider fetches:
// url, link, website, start_url, or any *_url except LinkedIn profile and company URLs, which
// enrichment providers look up rather than fetch as given.
func urlInputName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "url", "link", "website", "start_url", "uri", "href":
		return true
	}
	if strings.Contains(n, "linkedin") {
		return false
	}
	return strings.HasSuffix(n, "_url") || strings.HasSuffix(n, "_link") || strings.HasSuffix(n, "_uri")
}

// classifyAction classifies a catalog action. It reads only actionLabels, categories and the
// input names. GET /actions (the list) omits the input schema, so a list verdict can be safe
// where the add_column verdict, made from GET /actions/:id, is not.
func classifyAction(a responses.ActionResponse) verdict {
	if !a.IsActive {
		return verdict{riskRefused, "the action is inactive"}
	}
	for _, cat := range a.Categories {
		if sideEffectCategories[strings.ToLower(strings.TrimSpace(cat))] {
			return verdict{riskSideEffect, "a CRM, outreach or integration action: it creates, changes, deletes or sends records in another service on your behalf"}
		}
	}
	labels, ok := parseActionLabels(a.ActionLabels)
	if !ok {
		return verdict{riskSideEffect, "the catalog labels cannot be read, so texau-mcp cannot tell what the action does"}
	}
	t := strings.ToLower(strings.TrimSpace(labels.Type))
	if t == "" {
		return verdict{riskSideEffect, "the catalog gives no action type, so texau-mcp cannot tell what the action does"}
	}
	if !enrichmentActionTypes[t] {
		return verdict{riskSideEffect, "not an enrichment action: it may create, change, delete or send data in another service"}
	}
	for _, cat := range labels.Categories {
		c := strings.ToLower(strings.TrimSpace(cat))
		if sideEffectCategories[c] {
			return verdict{riskSideEffect, "a CRM, outreach or integration action: it creates, changes, deletes or sends records in another service on your behalf"}
		}
		if webFetchLabels[c] {
			return verdict{riskSideEffect, "a web fetch action: its provider fetches a web address taken from the row, so row data can reach any server"}
		}
	}
	for _, p := range actionInputs(a) {
		if urlInputName(p.name) {
			return verdict{riskSideEffect, "takes a web address input, so its provider fetches whatever URL the row holds"}
		}
	}
	return safeVerdict
}

// configValue returns cfg[key] as a map, parsing a JSON-string value as the backend's
// normalizeConfigMap does. ok is false when the value is present but neither.
func configValue(cfg map[string]any, keys ...string) (value map[string]any, present, ok bool) {
	for _, key := range keys {
		v, has := cfg[key]
		if !has || v == nil {
			continue
		}
		switch t := v.(type) {
		case map[string]any:
			return t, true, true
		case string:
			if strings.TrimSpace(t) == "" {
				return nil, true, true
			}
			var m map[string]any
			if json.Unmarshal([]byte(t), &m) != nil {
				return nil, true, false
			}
			return m, true, true
		default:
			return nil, true, false
		}
	}
	return nil, false, true
}

// unreadableConfig reports whether a column carries a run_settings value the bridge cannot
// parse, in any of its configs.
func unreadableConfig(col responses.ColumnResponse) bool {
	for _, cfg := range []map[string]any{col.ProcessorConfig, col.DerivedConfig, col.DatasourceConfig, col.OutConfig} {
		if cfg == nil {
			continue
		}
		if _, _, ok := configValue(cfg, "run_settings"); !ok {
			return true
		}
	}
	return false
}

func nonEmptyString(cfg map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, _ := cfg[k].(string); strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// columnActionID is the action the engine runs: the column's own actionId (which
// applyColumnConfigOverrides puts over the config), else action_id in the config of the
// column's type. actionId inside a config is not read by the engine.
func columnActionID(col responses.ColumnResponse) string {
	if col.ActionID != nil && strings.TrimSpace(*col.ActionID) != "" {
		return strings.TrimSpace(*col.ActionID)
	}
	if v, _ := configKey(engineConfig(col), "action_id"); v != nil {
		if s, _ := v.(string); strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// worse returns the riskier verdict.
func worse(a, b verdict) verdict {
	if b.risk > a.risk {
		return b
	}
	return a
}

// aiColumnVerdict classifies a processor column with a prompt id.
func aiColumnVerdict(cfg map[string]any) verdict {
	source, _ := cfg["source"].(string)
	pc, present, ok := configValue(cfg, "prompt_config", "promptConfig")
	if ok && present {
		// promptConfig (not read by the engine) only adds to what prompt_config says.
		if alt, altPresent, altOK := configValue(cfg, "promptConfig"); altPresent && altOK && alt != nil {
			if v := aiColumnVerdict(map[string]any{"source": cfg["source"], "prompt_config": alt}); v.risk != riskSafe {
				return v
			}
		}
	}
	if !ok {
		return verdict{riskRefused, "its AI prompt settings cannot be read"}
	}
	if source == "system" {
		return hiddenVerdict
	}
	if !present {
		return verdict{riskSideEffect, "an AI column without prompt settings, so texau-mcp cannot tell whether web search or tools are on"}
	}
	webSearch := false
	for k, raw := range pc {
		if !strings.EqualFold(k, "use_web_search") && !strings.EqualFold(k, "useWebSearch") {
			continue
		}
		switch v := raw.(type) {
		case bool:
			webSearch = webSearch || v
		case nil:
		default:
			return verdict{riskSideEffect, "an AI column whose web search setting cannot be read"}
		}
	}
	tools := false
	if list, ok := pc["tools"].([]any); ok && len(list) > 0 {
		tools = true
	} else if pc["tools"] != nil && !ok {
		tools = true
	}
	if ocf, _ := pc["outputColumnFormat"].(map[string]any); ocf != nil {
		if list, ok := ocf["tools"].([]any); ok && len(list) > 0 {
			tools = true
		}
	}
	if webSearch || tools {
		return verdict{riskSideEffect, "an AI column with web search or tools on: the model can visit addresses found in the row"}
	}
	return safeVerdict
}

// columnGuard classifies columns, looking up each action once.
type columnGuard struct {
	cfg         Config
	c           *Client
	workspaceID string
	actions     map[string]verdict
}

func newColumnGuard(cfg Config, c *Client, workspaceID string) *columnGuard {
	return &columnGuard{cfg: cfg, c: c, workspaceID: workspaceID, actions: map[string]verdict{}}
}

// action classifies an action by id with GET /actions/:id (paced: a table may hold many).
func (g *columnGuard) action(ctx context.Context, actionID string) (verdict, error) {
	key := strings.ToLower(actionID)
	if v, ok := g.actions[key]; ok {
		return v, nil
	}
	shared := strings.ToLower(g.workspaceID) + "/" + key
	if v, ok := g.c.cachedActionVerdict(shared); ok {
		g.actions[key] = v
		return v, nil
	}
	if _, err := parseUUID("action_id", actionID); err != nil {
		v := verdict{riskRefused, "its action id is not valid"}
		g.actions[key] = v
		return v, nil
	}
	// GetActionByID writes {"message","data": ActionResponse}.
	var action responses.ActionResponse
	if err := g.c.DoPaced(ctx, http.MethodGet, "/actions/"+actionID, nil, g.workspaceID, nil, &action); err != nil {
		var te *ToolError
		if errors.As(err, &te) && te.Code == "not_found" {
			v := verdict{riskRefused, "its action is not in the catalog, so texau-mcp cannot tell what it does"}
			g.actions[key] = v
			return v, nil
		}
		return verdict{}, err
	}
	v := classifyAction(action)
	if v.risk == riskSafe || v.risk == riskSideEffect {
		// Judge an existing column's action as add_column judges a new one: it must be one
		// list_actions offers (active, public, one result per row). GET /actions/:id also
		// returns multi-result actions, which fill many rows from one call. Side-effect actions
		// too, so the side-effect opt-in does not let such a column run.
		listed, err := actionListed(ctx, g.c, g.workspaceID, action)
		if err != nil {
			return verdict{}, err
		}
		if !listed {
			v = verdict{riskRefused, "its action returns many results per row or is not one list_actions offers, so texau-mcp " +
				"cannot price or check it"}
		}
	}
	g.actions[key] = v
	g.c.storeActionVerdict(shared, v)
	return v, nil
}

// column classifies one table column.
func (g *columnGuard) column(ctx context.Context, col responses.ColumnResponse) (verdict, error) {
	if g.c.apiMode() {
		return g.tokenColumn(col), nil
	}
	if bad := nonCanonicalConfig(col); bad != "" {
		return verdict{riskRefused, "its settings could be read differently by the workflow engine, which matches keys " +
			"case-insensitively (" + bad + ")"}, nil
	}
	if ColumnSendsHTTP(col) {
		return verdict{riskRefused, "it sends HTTP requests to a user-supplied URL or webhook"}, nil
	}
	if unreadableConfig(col) {
		return verdict{riskRefused, "its run settings cannot be read"}, nil
	}
	// ColumnSendsHTTP has checked every config for any spelling of http_endpoint.
	switch col.ColumnType {
	case "static":
		return safeVerdict, nil
	case "derived":
		return safeVerdict, nil
	case "processor":
		if ColumnConfigHidden(col) {
			return hiddenVerdict, nil
		}
		source, _ := col.ProcessorConfig["source"].(string)
		if source == "system" && nonEmptyString(col.ProcessorConfig, "promptId") != "" {
			return aiColumnVerdict(col.ProcessorConfig), nil
		}
		// The engine runs a prompt when prompt_id is set (before any action); judge a column
		// that names both by the worse of the two.
		var v verdict
		known := false
		if nonEmptyString(col.ProcessorConfig, "prompt_id") != "" {
			v, known = aiColumnVerdict(col.ProcessorConfig), true
		}
		if id := columnActionID(col); id != "" {
			av, err := g.action(ctx, id)
			if err != nil {
				return verdict{}, err
			}
			if known {
				v = worse(v, av)
			} else {
				v, known = av, true
			}
		}
		if !known {
			return verdict{riskRefused, "texau-mcp cannot tell what this column does"}, nil
		}
		return v, nil
	case "datasource", "out":
		if id := columnActionID(col); id != "" {
			return g.action(ctx, id)
		}
		return verdict{riskRefused, "texau-mcp cannot tell what this column does"}, nil
	default:
		return verdict{riskRefused, "texau-mcp does not know this column type"}, nil
	}
}

// tokenColumn judges a column for an API token by the server's own verdict (agentRunnable),
// because the server does not send a token the column settings texau-mcp would read. Plain
// and formula columns are always allowed (the server allows them too). Any other column needs
// the server's yes; without one it is refused. The server's rule is narrower than texau-mcp's
// default allow-list (no AI columns, no inputs that name an address), and
// TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS does not widen it.
func (g *columnGuard) tokenColumn(col responses.ColumnResponse) verdict {
	if col.ColumnType == "static" || col.ColumnType == "derived" {
		return safeVerdict
	}
	tv, ok := g.c.tokenVerdictFor(col.ID)
	if !ok {
		return verdict{risk: riskTokenRefused, reason: "the server did not say whether an API token may use it"}
	}
	if tv.runnable {
		return safeVerdict
	}
	reason := tv.reason
	if reason == "" {
		reason = "unknown"
	}
	return verdict{risk: riskTokenRefused, reason: "the server does not let an API token use it (" + reason + ")"}
}

// permits reports whether texau-mcp may create, change or run a column with this verdict.
func (g *columnGuard) permits(v verdict) bool {
	switch v.risk {
	case riskSafe:
		return true
	case riskSideEffect:
		return g.cfg.AllowSideEffectActions
	default:
		return false
	}
}

// refusal is the error for a column the guard does not permit. what says what was asked
// ("run", "auto-run", "change"...), subject names the column ("column <id>"). Messages carry
// ids only: names are untrusted table text.
func refusal(v verdict, subject, what string) error {
	if v.risk == riskTokenRefused {
		return &ToolError{
			Code:       "column_not_allowed",
			NotStarted: true,
			Message: fmt.Sprintf("texau-mcp will not %s %s: %s. Nothing was done. Do not retry; a person can do it in the "+
				"web app.", what, subject, v.reason),
		}
	}
	if v.risk == riskHidden {
		return &ToolError{
			Code:    "hidden_settings_refused",
			Message: fmt.Sprintf("texau-mcp will not %s %s: %s. No setting allows it.", what, subject, v.reason),
		}
	}
	if v.risk == riskSideEffect {
		return &ToolError{
			Code: "side_effect_refused",
			Message: fmt.Sprintf("texau-mcp will not %s %s: %s. A person can do it in the web app, or set "+
				"TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS=true to allow such columns.", what, subject, v.reason),
		}
	}
	return &ToolError{
		Code:    "http_column_refused",
		Message: fmt.Sprintf("texau-mcp will not %s %s: %s. A person must review it in the web app.", what, subject, v.reason),
	}
}

// require fails with refusal when any column is not permitted.
func (g *columnGuard) require(ctx context.Context, cols []responses.ColumnResponse, what string) error {
	for _, col := range cols {
		v, err := g.column(ctx, col)
		if err != nil {
			return err
		}
		if !g.permits(v) {
			return refusal(v, "column "+col.ID, what)
		}
	}
	return nil
}

// actionFlags returns agentRunnable and, when it is false or the action has side effects,
// the reason, for list_actions and get_table_schema.
func (g *columnGuard) flags(v verdict) map[string]any {
	out := map[string]any{"agentRunnable": g.permits(v)}
	if v.risk != riskSafe {
		out["agentRunnableReason"] = v.reason
	}
	return out
}
