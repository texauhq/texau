package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// Column policy for personal access tokens.
//
// A token may only create, change, run, or reach through a run or a cell write, columns that
// are "agent-runnable". The rule is default-deny: plain (static) and formula (derived)
// columns, waterfall parents, and action columns whose action is on the allow-list below.
// Everything else (HTTP API columns, output and webhook columns, AI columns, actions with
// side effects or with a destination the caller can influence, unknown kinds) is refused
// with 403 agent_column_not_allowed. Sessions (people) are not affected.

// AgentColumnRefusedCode is the error code when a token request would create, change or run
// a column a token may not use.
const AgentColumnRefusedCode = "agent_column_not_allowed"

// agentAllowedActionCategories are the action registry categories a token may run. An
// action must have at least one category and every category must be listed here.
var agentAllowedActionCategories = map[string]bool{"enrichment": true, "tools": true}

// agentDestinationParam matches action input names that pick where a request goes or carry a
// credential: such actions send data to a destination the caller controls.
var agentDestinationParam = regexp.MustCompile(`(?i)(url|uri|link|domain|website|endpoint|webhook|host|cookie|token|password|secret|api_?key)`)

// agentIdentifierParam matches input names that are lookup keys the provider resolves, not
// pages it fetches: a LinkedIn profile or company URL, or a company domain. The action's
// host is still fixed (see destinationFromInput), so these only pick whom to look up.
var agentIdentifierParam = regexp.MustCompile(`(?i)^(([a-z]+_)?linkedin_url|(company_)?domain)$`)

// agentMixedReference reports whether v is a string that puts other text around a
// {{reference}}, or holds more than one, which could build a URL out of table data.
func agentMixedReference(v interface{}) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	s = strings.TrimSpace(s)
	locs := agentColumnRefKey.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return false
	}
	return len(locs) > 1 || locs[0][0] != 0 || locs[0][1] != len(s)
}

// agentTakesDestination reports whether an action input name picks where data goes.
func agentTakesDestination(name string) bool {
	return agentDestinationParam.MatchString(name) && !agentIdentifierParam.MatchString(strings.TrimSpace(name))
}

// agentColumnRefKey matches a {{reference}} in a string, including one whose id is written
// in braces ({{{id}}}).
var agentColumnRefKey = regexp.MustCompile(`\{\{(\s*\{[^{}]*\}\s*\??\s*|[^{}]*)\}\}`)

// agentRefColumnID reads s (a bare value or the inside of {{ }}, optionally ending in "?") as
// a column id. Every textual form the uuid parser accepts (hyphenated in any case, braces,
// urn:uuid:, 32 hex digits) counts and is returned in canonical form, so all forms are
// treated alike: a token may use only literals that cannot name a column.
func agentRefColumnID(s string) (string, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "?"))
	u, err := uuid.Parse(s)
	if err != nil {
		return "", false
	}
	return u.String(), true
}

func isAgentCaller(ctx context.Context) bool {
	a, ok := models.ActorFromContext(ctx)
	return ok && a.Type == models.ActorAgent
}

func agentColumnRefused(col, reason string) error {
	return agentError(AgentColumnRefusedCode, http.StatusForbidden,
		fmt.Sprintf("Personal access tokens cannot use column %s (%s).", col, reason))
}

// agentActionVerdict decides whether a token may run an action.
func agentActionVerdict(a *models.ActionRegistry) (bool, string) {
	return agentActionVerdictAs(a, false)
}

// agentActionVerdictAs is agentActionVerdict. workEmailProvider is true for a provider of the
// Work Email Finder waterfall: its first provider is kept out of the enrichment menu by its
// category (db/migrations/0058), so the category rule is skipped for that one action there.
// Every other rule still applies to it.
func agentActionVerdictAs(a *models.ActionRegistry, workEmailProvider bool) (bool, string) {
	if a == nil || !a.IsActive {
		return false, "action_unknown"
	}
	if !workEmailProvider || a.ID != workEmailLinkedinActionID {
		if len(a.Categories) == 0 {
			return false, "action_category"
		}
		for _, c := range a.Categories {
			if !agentAllowedActionCategories[strings.ToLower(strings.TrimSpace(c))] {
				return false, "action_category"
			}
		}
	}
	cfg := normalizeConfigMap([]byte(a.ActionConfig))
	if provider, _ := cfg["provider"].(string); strings.EqualFold(strings.TrimSpace(provider), "composio") {
		return false, "action_side_effects"
	}
	for _, key := range []string{"url", "endpoint"} {
		for _, v := range configValues(cfg, key) {
			if raw, _ := v.(string); destinationFromInput(raw) {
				return false, "action_destination_from_input"
			}
		}
	}
	for _, name := range actionInputNames(a.InputParameterSchema) {
		if agentTakesDestination(name) {
			return false, "action_takes_destination"
		}
	}
	return true, ""
}

// actionInputNames returns the parameter names of an action input schema, which is either a
// list of {name|key} objects, a JSON schema with "properties", or a map of name to definition.
func actionInputNames(raw models.JSONBRaw) []string {
	if len(raw) == 0 {
		return nil
	}
	var list []map[string]interface{}
	if err := json.Unmarshal(raw, &list); err == nil {
		names := make([]string, 0, len(list))
		for _, p := range list {
			for _, k := range []string{"name", "key"} {
				if n, ok := p[k].(string); ok && n != "" {
					names = append(names, n)
				}
			}
		}
		return names
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return []string{"unparseable_schema_url"} // unknown shape: treat as a destination
	}
	if props, ok := obj["properties"].(map[string]interface{}); ok {
		obj = props
	}
	names := make([]string, 0, len(obj))
	for n := range obj {
		names = append(names, n)
	}
	return names
}

// destinationFromInput reports whether a URL template's scheme or host is built from input.
func destinationFromInput(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	rest := raw
	if i := strings.Index(rest, "://"); i >= 0 {
		if strings.Contains(rest[:i], "{{") {
			return true
		}
		rest = rest[i+3:]
	} else {
		return strings.Contains(raw, "{{")
	}
	host := rest
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	return strings.Contains(host, "{{")
}

// agentHostAllowed reports whether host matches any entry in allowed (exact or *.domain wildcard).
func agentHostAllowed(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, entry := range allowed {
		pat := strings.ToLower(strings.TrimSpace(entry))
		if pat == "" {
			continue
		}
		if strings.HasPrefix(pat, "*.") && len(pat) > 2 {
			suffix := pat[1:] // ".example.com"
			if len(host) > len(suffix) && strings.HasSuffix(host, suffix) {
				return true
			}
			continue
		}
		if host == pat {
			return true
		}
	}
	return false
}

// httpEndpointAllowed validates an http_endpoint config against destinationFromInput and allowed egress hosts.
func httpEndpointAllowed(cfg map[string]interface{}, allowed []string) (bool, string) {
	for _, key := range []string{"http_endpoint", "httpEndpoint"} {
		for _, v := range configValues(cfg, key) {
			ep, ok := v.(map[string]interface{})
			if !ok {
				return false, "http_host_not_allowed"
			}
			var rawURL string
			for _, u := range configValues(ep, "url") {
				if s, ok := u.(string); ok {
					rawURL = s
					break
				}
			}
			if destinationFromInput(rawURL) {
				return false, "http_destination_from_input"
			}
			parsed, err := url.Parse(strings.TrimSpace(rawURL))
			scheme := ""
			if parsed != nil {
				scheme = strings.ToLower(parsed.Scheme)
			}
			if err != nil || (scheme != "http" && scheme != "https") || parsed.Hostname() == "" || !agentHostAllowed(parsed.Hostname(), allowed) {
				return false, "http_host_not_allowed"
			}
		}
	}
	return true, ""
}

// columnConfigs returns all four configs of the column, whatever its type, so a key in any of
// them is seen (some workflow code reads processorConfig whatever the type).
func columnConfigs(col *models.TableColumn) []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, raw := range []interface{}{col.ProcessorConfig, col.DerivedConfig, col.DatasourceConfig, col.OutConfig} {
		if m := normalizeConfigMap(raw); m != nil {
			out = append(out, m)
		}
	}
	return out
}

// columnActionIDs returns every action id a column may run: the column field and any
// action_id inside its configs (the workflow engine reads the config one).
func columnActionIDs(col *models.TableColumn) []string {
	seen := map[string]bool{}
	ids := []string{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if col.ActionID != nil {
		add(*col.ActionID)
	}
	for _, cfg := range columnConfigs(col) {
		for _, v := range configValues(cfg, "action_id") {
			if id, ok := v.(string); ok {
				add(id)
			}
		}
	}
	return ids
}

func nonEmpty(v interface{}) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(x) != ""
	case map[string]interface{}:
		return len(x) > 0
	case []interface{}:
		return len(x) > 0
	case bool:
		return x
	}
	return true
}

// agentWorkEmailProvider reports whether col is a provider column of a Work Email Finder
// waterfall. Only createWaterfallColumnsFromTemplate makes one: a token can send neither a
// parent, a group nor waterfall_template_id.
func agentWorkEmailProvider(col *models.TableColumn) bool {
	if !isWaterfallProviderColumn(col) {
		return false
	}
	for _, cfg := range columnConfigs(col) {
		for _, v := range configValues(cfg, "waterfall_template_id") {
			if id, _ := v.(string); strings.EqualFold(id, workEmailWaterfallTemplateID) {
				return true
			}
		}
	}
	return false
}

// agentColumnVerdict decides whether a token may use a column without grant-level column scopes.
func agentColumnVerdict(col *models.TableColumn, actions map[string]*models.ActionRegistry) (bool, string) {
	return agentColumnVerdictForPolicy(col, actions, nil)
}

// agentColumnVerdictForPolicy decides whether a token with policy may use a column.
func agentColumnVerdictForPolicy(col *models.TableColumn, actions map[string]*models.ActionRegistry, policy *models.AgentPolicy) (bool, string) {
	if col.WebhookConfigID != nil && *col.WebhookConfigID != "" {
		return false, "webhook"
	}
	// A config with two keys for one field (marked on load, or found here for a column that
	// was not loaded through GORM) is read differently by different readers: never for tokens.
	if len(col.ConfigKeyConflicts) > 0 {
		return false, "config_key_conflict"
	}
	for _, raw := range []interface{}{col.ProcessorConfig, col.DerivedConfig, col.DatasourceConfig, col.OutConfig} {
		if columncfg.StoredConflict(raw) != nil {
			return false, "config_key_conflict"
		}
	}
	cfgs := columnConfigs(col)
	hasAllowedHTTP := false
	hasAllowedAI := false
	for _, cfg := range cfgs {
		if configHas(cfg, "http_endpoint", "httpEndpoint") {
			if !policy.HasScope(models.AgentScopeColumnsHTTP) {
				return false, "http_endpoint"
			}
			if ok, reason := httpEndpointAllowed(cfg, policy.AllowedEgressHosts); !ok {
				return false, reason
			}
			hasAllowedHTTP = true
		}
		if configHas(cfg, "prompt_id", "prompt_config", "promptId", "promptConfig") {
			if !policy.HasScope(models.AgentScopeColumnsAI) {
				return false, "ai_column"
			}
			hasAllowedAI = true
		}
	}
	switch col.ColumnType {
	case "static", "derived":
		return true, ""
	case "out":
		return false, "output_column"
	case "processor", "datasource":
	default:
		return false, "unknown_kind"
	}
	for _, cfg := range cfgs {
		if configHas(cfg, "url", "webhook_url", "webhookUrl", "type") {
			return false, "custom_destination"
		}
	}
	ids := columnActionIDs(col)
	if len(ids) == 0 {
		if hasAllowedHTTP || hasAllowedAI {
			return true, ""
		}
		for _, cfg := range cfgs {
			if configHas(cfg, "waterfall_template_id") && col.WaterfallGroupID != nil {
				return true, "" // waterfall parent: picks the first provider value, sends nothing
			}
		}
		return false, "unknown_kind"
	}
	workEmail := agentWorkEmailProvider(col)
	for _, id := range ids {
		if ok, reason := agentActionVerdictAs(actions[id], workEmail); !ok {
			return false, reason
		}
	}
	return true, ""
}

// columnAutoTrigger reports whether run_settings.auto_trigger is on in any reading of the
// config the workflow service reads for the column's type (columnRunSettingsReadings: one
// reading, or three for a config with two keys for one field). Run planning (planRun) and the
// token guards both use it.
func columnAutoTrigger(col *models.TableColumn) bool {
	for _, rs := range columnRunSettingsReadings(col) {
		if on, _ := rs["auto_trigger"].(bool); on {
			return true
		}
	}
	return false
}

// columnRunSettingsIDs returns the ids listed under key (depends_on, trigger_columns) in any
// reading of the column's run_settings.
func columnRunSettingsIDs(col *models.TableColumn, key string) []string {
	out := []string{}
	for _, rs := range columnRunSettingsReadings(col) {
		out = append(out, toStringSlice(rs[key])...)
	}
	return out
}

func sortColumns(cols []models.TableColumn) []models.TableColumn {
	out := append([]models.TableColumn(nil), cols...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ColumnOrder != out[j].ColumnOrder {
			return out[i].ColumnOrder < out[j].ColumnOrder
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// planReach returns the columns an auto-triggered cascade started from each of starts can
// execute (start plus auto_trigger descendants and pure derived columns feeding them, and
// waterfall providers for reached waterfall parents). The token guards use it for the runs an
// auto-trigger or cell write can start.
func (s *service) planReach(cols []models.TableColumn, starts []string) map[string]bool {
	table := &models.TableInstance{Columns: cols}
	reach := map[string]bool{}
	for _, id := range starts {
		req := &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell, RunDownstream: true, JobType: "auto_trigger"}
		for _, c := range planRunColumns(req, table, []string{id}, true).Columns {
			reach[c] = true
		}
	}
	return reach
}

func (s *service) loadAgentActions(ctx context.Context, cols []models.TableColumn) (map[string]*models.ActionRegistry, error) {
	ids := []string{}
	for i := range cols {
		ids = append(ids, columnActionIDs(&cols[i])...)
	}
	out := map[string]*models.ActionRegistry{}
	if len(ids) == 0 {
		return out, nil
	}
	actions, err := s.repo.GetActionsByIDs(ctx, ids)
	if err != nil {
		return nil, ErrAgentAccessUnavailable
	}
	for i := range actions {
		out[actions[i].ID] = &actions[i]
	}
	return out, nil
}

// agentCheckColumns refuses when any of the given columns is not agent-runnable.
func (s *service) agentCheckColumns(ctx context.Context, cols []models.TableColumn, ids map[string]bool) error {
	picked := []models.TableColumn{}
	for _, c := range sortColumns(cols) {
		if ids == nil || ids[c.ID] {
			picked = append(picked, c)
		}
	}
	actions, err := s.loadAgentActions(ctx, picked)
	if err != nil {
		return err
	}
	var policyPtr *models.AgentPolicy
	if pol, ok := models.AgentPolicyFromContext(ctx); ok {
		policyPtr = &pol
	}
	for i := range picked {
		if ok, reason := agentColumnVerdictForPolicy(&picked[i], actions, policyPtr); !ok {
			return agentColumnRefused(picked[i].ID, reason)
		}
	}
	return nil
}

// agentGuardRun refuses a token's run when it can reach a column a token may not use. It
// checks the run plan (planRun), the same columns RunTable prices, gates and stamps.
func (s *service) agentGuardRun(ctx context.Context, table *models.TableInstance, req *requests.RunTableRequest, targetColumns []string) error {
	_, err := s.agentApproveRun(ctx, table, s.planRun(req, table, targetColumns))
	return err
}

// agentApproveRun is agentGuardRun returning, for a token's run, the sorted ids of the columns
// it checked: the run plan's columns, or the whole table. RunTable stamps them on the payload
// (withAgentApproval) and the workflow service runs no other column, so a column added or
// changed after this check does not run. nil for a session.
//
// A column run on a datasource column that would run downstream is refused: the workflow then
// runs nothing for a session, but with the approved list narrowed to the datasource column it
// would run that column alone, which is not what was planned or priced.
func (s *service) agentApproveRun(ctx context.Context, table *models.TableInstance, plan runPlan) ([]string, error) {
	if !isAgentCaller(ctx) {
		return nil, nil
	}
	if len(plan.FollowingUnrun) > 0 {
		return nil, agentColumnRefused(plan.Columns[0], "datasource_downstream")
	}
	approved := plan.approvedColumns(table)
	reach := make(map[string]bool, len(approved))
	for _, id := range approved {
		reach[id] = true
	}
	if err := s.agentCheckColumns(ctx, table.Columns, reach); err != nil {
		return nil, err
	}
	return approved, nil
}

// withAgentApproval returns a copy of req stamped with the approved columns of a token's run.
func withAgentApproval(ctx context.Context, req *requests.RunTableRequest, approved []string) *requests.RunTableRequest {
	cp := *req
	cp.AgentRestricted = true
	cp.AgentApprovedColumnIDs = approved
	if a, ok := models.ActorFromContext(ctx); ok && a.Type == models.ActorAgent {
		cp.AgentGrantID = a.ID
	}
	return &cp
}

// autoTriggerTargets returns the columns a write to editedColumnID starts, the same match as
// findFirstAutoTriggerTargetColumnID (including pure derived columns feeding an auto_trigger
// descendant) but every match rather than only the first.
func autoTriggerTargets(cols []models.TableColumn, editedColumnID string) []string {
	byID := make(map[string]*models.TableColumn, len(cols))
	autoTrig := make(map[string]bool, len(cols))
	pureDerived := make(map[string]bool, len(cols))
	dependents := make(map[string][]string, len(cols))
	directMatches := []string{}

	for i := range cols {
		c := &cols[i]
		byID[c.ID] = c
		if c.ColumnType != "processor" && c.ColumnType != "derived" && c.ColumnType != "out" {
			continue
		}
		autoTrig[c.ID] = columnAutoTrigger(c)
		pureDerived[c.ID] = isPureDerivedCol(c)
	}
	for id, c := range byID {
		deps := columnPlanDeps(c, byID)
		for _, tc := range columnRunSettingsIDs(c, "trigger_columns") {
			if !containsString(deps, tc) {
				deps = append(deps, tc)
			}
		}
		for _, depID := range deps {
			dependents[depID] = append(dependents[depID], id)
		}
		if id == editedColumnID || containsString(deps, editedColumnID) || containsString(columnRunSettingsIDs(c, "depends_on"), editedColumnID) || containsString(columnRunSettingsIDs(c, "trigger_columns"), editedColumnID) {
			directMatches = append(directMatches, id)
		}
	}
	feedsAuto := func(startID string) bool {
		if autoTrig[startID] {
			return true
		}
		if !pureDerived[startID] {
			return false
		}
		visited := map[string]bool{startID: true}
		q := []string{startID}
		for len(q) > 0 {
			curr := q[0]
			q = q[1:]
			for _, nextID := range dependents[curr] {
				if autoTrig[nextID] {
					return true
				}
				if pureDerived[nextID] && !visited[nextID] {
					visited[nextID] = true
					q = append(q, nextID)
				}
			}
		}
		return false
	}

	out := []string{}
	for _, id := range directMatches {
		if feedsAuto(id) {
			out = append(out, id)
		}
	}
	return out
}

// agentCellEdit is one cell a token writes.
type agentCellEdit struct {
	RowID    string
	ColumnID string
}

// agentGuardCellWrites refuses a token's cell writes when the auto-triggered run they start
// (RunDownstream from the target column) could reach a column a token may not use, then
// charges every run the writes can start to the token's run brake, before anything is
// written. A run is counted per row and written column that has an auto-trigger target; the
// backend starts at most that many (services.go BulkUpdateCells). It is checked whatever the
// written value; an empty value starts no run, so this is stricter than the run itself.
func (s *service) agentGuardCellWrites(ctx context.Context, tableID, workspaceID string, edits []agentCellEdit) error {
	if !isAgentCaller(ctx) {
		return nil
	}
	cols, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	starts := []string{}
	targets := map[string][]string{}
	for _, e := range edits {
		if _, done := targets[e.ColumnID]; !done {
			targets[e.ColumnID] = autoTriggerTargets(cols, e.ColumnID)
			starts = append(starts, targets[e.ColumnID]...)
		}
	}
	if len(starts) == 0 {
		return nil
	}
	if err := s.agentCheckColumns(ctx, cols, s.planReach(cols, starts)); err != nil {
		return err
	}
	type cellRunKey struct {
		RowID          string
		TargetColumnID string
	}
	runs := map[cellRunKey]bool{}
	for _, e := range edits {
		for _, targetID := range targets[e.ColumnID] {
			runs[cellRunKey{RowID: e.RowID, TargetColumnID: targetID}] = true
		}
	}
	return chargeAgentRuns(ctx, len(runs))
}

const agentNewColumnID = "agent-new-column"

// agentGuardColumnCreate refuses a token's column creation unless the new column is
// agent-runnable, its config uses only the allowed keys in the config its type runs, its
// input references are safe, and, if it auto-triggers, nothing it can reach is refused. It
// replaces the request's config with the canonical form, which is what gets stored.
func (s *service) agentGuardColumnCreate(ctx context.Context, tableID, workspaceID string, req *requests.CreateColumnRequest) error {
	if !isAgentCaller(ctx) {
		return nil
	}
	// Hosted only: off hosted, createWaterfallColumnsFromTemplate binds the workspace's own
	// provider key to the new columns, which a token may not do (connected_account).
	workEmail := req.WaterfallTemplateID != nil && strings.EqualFold(*req.WaterfallTemplateID, workEmailWaterfallTemplateID) &&
		s.config != nil && s.config.Features.PlatformProvidersEnabled
	switch {
	case req.WaterfallTemplateID != nil && !workEmail:
		return agentColumnRefused("new", "waterfall_template")
	case req.PromptID != nil || req.SplitJSONOutput != nil:
		return agentColumnRefused("new", "ai_column")
	case req.AccountID != nil:
		return agentColumnRefused("new", "connected_account")
	case req.WebhookConfigID != nil:
		return agentColumnRefused("new", "webhook")
	case len(req.OutConfig) > 0:
		return agentColumnRefused("new", "output_column")
	case req.ParentColumnID != nil || req.WaterfallGroupID != nil:
		return agentColumnRefused("new", "waterfall_change")
	}
	cfgs, err := canonicalAgentConfigs(req.ColumnType, req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig)
	if err != nil {
		return err
	}
	req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig, req.OutConfig = cfgs[0], cfgs[1], cfgs[2], nil
	order := 0 // unknown position: assume the column runs before every other one
	if req.ColumnOrder != nil {
		order = *req.ColumnOrder
	}
	col := models.TableColumn{
		ID: agentNewColumnID, TableInstanceID: tableID, ColumnType: req.ColumnType, ColumnOrder: order,
		ActionID: req.ActionID, ParentColumnID: req.ParentColumnID, WaterfallGroupID: req.WaterfallGroupID,
		ProcessorConfig: mapOrNil(req.ProcessorConfig), DerivedConfig: mapOrNil(req.DerivedConfig),
		DatasourceConfig: mapOrNil(req.DatasourceConfig),
	}
	if workEmail {
		// The Work Email Finder is the one waterfall a token may add. Its providers must pass the
		// same action check as a column made by hand; the parent is checked as a waterfall parent.
		if err := s.agentCheckWorkEmailWaterfall(ctx); err != nil {
			return err
		}
		cfg := map[string]interface{}{}
		for k, v := range req.ProcessorConfig {
			cfg[k] = v
		}
		cfg["waterfall_template_id"] = *req.WaterfallTemplateID
		group := agentNewColumnID
		col.ProcessorConfig, col.WaterfallGroupID = cfg, &group
	}
	if err := s.agentCheckColumns(ctx, []models.TableColumn{col}, nil); err != nil {
		return err
	}
	for _, cfg := range cfgs {
		if err := s.agentCheckReferences(ctx, tableID, workspaceID, cfg); err != nil {
			return err
		}
	}
	autoUpdate := req.AutoUpdate != nil && *req.AutoUpdate
	if !autoUpdate && !columnAutoTrigger(&col) {
		return nil
	}
	cols, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	if autoUpdate {
		// handlePostColumnCreate writes into every column the new column depends on.
		if err := s.agentCheckSideWrites(ctx, cols, agentNewColumnID, s.extractDependenciesFromCreateRequest(req)); err != nil {
			return err
		}
	}
	if !columnAutoTrigger(&col) {
		return nil
	}
	cols = append(cols, col)
	return s.agentCheckColumns(ctx, cols, s.planReach(cols, []string{agentNewColumnID}))
}

// agentCheckWorkEmailWaterfall refuses the Work Email Finder waterfall unless every provider
// action in its sequence is one a token may run.
func (s *service) agentCheckWorkEmailWaterfall(ctx context.Context) error {
	tmpl, err := s.repo.GetWaterfallTemplate(ctx, workEmailWaterfallTemplateID)
	if err != nil || tmpl == nil {
		return ErrAgentAccessUnavailable
	}
	found, err := s.repo.GetActionsByIDs(ctx, tmpl.ActionSequence)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	actions := map[string]*models.ActionRegistry{}
	for i := range found {
		actions[found[i].ID] = &found[i]
	}
	for _, id := range tmpl.ActionSequence {
		if ok, reason := agentActionVerdictAs(actions[id], true); !ok {
			return agentColumnRefused(id, reason)
		}
	}
	return nil
}

// canonicalAgentConfigs checks the processor, derived and datasource configs a token sends
// for a column type and returns their canonical forms in that order. Only the config the
// type runs may be set; an empty map counts as not set.
func canonicalAgentConfigs(columnType string, processor, derived, datasource map[string]interface{}) ([3]map[string]interface{}, error) {
	var out [3]map[string]interface{}
	// The config the workflow service reads for the type (outConfig for out, which no token
	// may write: agentConfigKeys has no entry for it).
	want := columncfg.ConfigFieldForColumnType(columnType)
	for i, c := range []struct {
		field string
		cfg   map[string]interface{}
	}{{"processorConfig", processor}, {"derivedConfig", derived}, {"datasourceConfig", datasource}} {
		if c.cfg == nil {
			continue
		}
		if c.field != want {
			if len(c.cfg) > 0 {
				return out, agentColumnRefused("new", "config_type_mismatch:"+c.field)
			}
			continue
		}
		canon, err := canonicalAgentConfig(columnType, c.cfg)
		if err != nil {
			return out, err
		}
		out[i] = canon
	}
	return out, nil
}

func mapOrNil(m map[string]interface{}) interface{} {
	if len(m) == 0 {
		return nil
	}
	return m
}

// agentGuardColumnUpdate refuses a token's column change unless the column is agent-runnable
// now and after the change, the new config uses only the allowed keys in the config its type
// runs, the new references are safe, and the change makes no refused column reachable by
// auto-trigger. The service merges a config update into the stored config (mergeConfig: each
// top-level key replaces, an empty object deletes); the guard evaluates that merged result,
// the config that will be stored. The request's config is replaced by its canonical form.
func (s *service) agentGuardColumnUpdate(ctx context.Context, tableID, workspaceID, columnID string, req *requests.UpdateColumnRequest) error {
	if !isAgentCaller(ctx) {
		return nil
	}
	cols, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	idx := -1
	for i := range cols {
		if cols[i].ID == columnID {
			idx = i
		}
	}
	if idx < 0 {
		return agentColumnRefused(columnID, "not_found")
	}
	current := cols[idx]
	// Turning auto-run off, and nothing else, can only stop runs: allowed on any column.
	offOnly := agentAutoRunOffOnly(req)
	if !offOnly {
		if err := s.agentCheckColumns(ctx, []models.TableColumn{current}, nil); err != nil {
			return err
		}
	}
	changesConfig := req.ProcessorConfig != nil || req.DerivedConfig != nil || req.DatasourceConfig != nil
	inWaterfall := (current.WaterfallGroupID != nil && *current.WaterfallGroupID != "") || (current.ParentColumnID != nil && *current.ParentColumnID != "")
	switch {
	case req.WebhookConfigID != nil:
		return agentColumnRefused(columnID, "webhook")
	case len(req.OutConfig) > 0:
		return agentColumnRefused(columnID, "output_column")
	case req.AccountID != nil:
		return agentColumnRefused(columnID, "connected_account")
	case req.PromptID != nil || req.UpdatePrompt != nil || req.SplitJSONOutput != nil:
		return agentColumnRefused(columnID, "ai_column")
	case req.ParentColumnID != nil || req.WaterfallGroupID != nil:
		return agentColumnRefused(columnID, "waterfall_change")
	case changesConfig && inWaterfall:
		// A waterfall parent's config is copied to its providers (handleWaterfallInputMappingUpdate).
		return agentColumnRefused(columnID, "waterfall_change")
	case inWaterfall && req.ActionID != nil && (current.ActionID == nil || !strings.EqualFold(*req.ActionID, *current.ActionID)):
		// The column's action wins over its config when it runs: a new one swaps the provider.
		return agentColumnRefused(columnID, "waterfall_change")
	}
	cfgs, err := canonicalAgentConfigs(current.ColumnType, req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig)
	if err != nil {
		return err
	}
	req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig, req.OutConfig = cfgs[0], cfgs[1], cfgs[2], nil
	s.keepStoredRunSettings(current.ProcessorConfig, req.ProcessorConfig)
	s.keepStoredRunSettings(current.DerivedConfig, req.DerivedConfig)
	s.keepStoredRunSettings(current.DatasourceConfig, req.DatasourceConfig)
	if offOnly {
		return nil
	}

	next := current
	if req.ActionID != nil {
		next.ActionID = req.ActionID
	}
	if req.ColumnOrder != nil {
		next.ColumnOrder = *req.ColumnOrder
	}
	for _, m := range []struct {
		update map[string]interface{}
		field  *interface{}
	}{{req.ProcessorConfig, &next.ProcessorConfig}, {req.DerivedConfig, &next.DerivedConfig}, {req.DatasourceConfig, &next.DatasourceConfig}} {
		if m.update == nil {
			continue
		}
		// mergeConfig changes the map it is given; merge into a copy, not the loaded column.
		stored, err := cloneJSONValue(*m.field)
		if err != nil {
			return agentColumnRefused(columnID, "unreadable_config")
		}
		merged, err := s.mergeConfig(stored, m.update)
		if err != nil {
			return agentColumnRefused(columnID, "unreadable_config")
		}
		*m.field = merged
	}
	if err := s.agentCheckColumns(ctx, []models.TableColumn{next}, nil); err != nil {
		return err
	}
	for _, cfg := range cfgs {
		if err := s.agentCheckReferences(ctx, tableID, workspaceID, cfg); err != nil {
			return err
		}
	}
	if err := s.agentCheckSideWrites(ctx, cols, columnID, s.agentUpdateSideWriteTargets(ctx, &current, req)); err != nil {
		return err
	}
	after := append([]models.TableColumn(nil), cols...)
	after[idx] = next
	if columnAutoTrigger(&next) {
		if err := s.agentCheckColumns(ctx, after, s.planReach(after, []string{columnID})); err != nil {
			return err
		}
	}
	// Reordering or updating config/dependencies can put a refused column downstream of an
	// existing auto-trigger column whose reach touches columnID.
	if changesConfig || (req.ColumnOrder != nil && *req.ColumnOrder != current.ColumnOrder) {
		starts := []string{}
		for i := range after {
			if after[i].ID != columnID && columnAutoTrigger(&after[i]) && s.planReach(after, []string{after[i].ID})[columnID] {
				starts = append(starts, after[i].ID)
			}
		}
		if len(starts) > 0 {
			if err := s.agentCheckColumns(ctx, after, s.planReach(after, starts)); err != nil {
				return err
			}
		}
	}
	return nil
}

// agentUpdateSideWriteTargets returns every column a column update can write into besides the
// column itself: UpdateTableColumn's handleInputMappingChanges and handleConfigChanges add or
// remove the column in the trigger_columns of the columns it reads, old and new, and give
// them a default config. A superset: whatever the autoUpdate value, all of them are listed.
func (s *service) agentUpdateSideWriteTargets(ctx context.Context, current *models.TableColumn, req *requests.UpdateColumnRequest) []string {
	actionID := ""
	if req.ActionID != nil && *req.ActionID != "" {
		actionID = *req.ActionID
	} else if current.ActionID != nil {
		actionID = *current.ActionID
	}
	out := append([]string(nil), s.extractInputMappingIDsFromColumn(ctx, current)...)
	out = append(out, s.getColumnDependencies(current)...)
	out = append(out, s.extractNewDependencies(req)...)
	for _, v := range s.extractColumnIDsFromUpdateRequest(ctx, req, actionID) {
		if id, ok := v.(string); ok {
			out = append(out, id)
		}
	}
	return out
}

// agentCheckSideWrites refuses a token's column change when the service would write into a
// column (targets) that is not a live column of this table or that a token may not use.
// cols are the table's live columns; selfID is the column being created or changed.
func (s *service) agentCheckSideWrites(ctx context.Context, cols []models.TableColumn, selfID string, targets []string) error {
	inTable := map[string]bool{}
	for i := range cols {
		inTable[cols[i].ID] = true
	}
	picked := map[string]bool{}
	for _, raw := range targets {
		id := strings.TrimSuffix(strings.TrimSpace(raw), "?")
		if id == "" || id == selfID {
			continue
		}
		if !inTable[id] {
			return agentColumnRefused(id, "side_write_outside_table")
		}
		picked[id] = true
	}
	if len(picked) == 0 {
		return nil
	}
	return s.agentCheckColumns(ctx, cols, picked)
}

// agentAutoRunOffOnly reports whether req only sets run_settings.auto_trigger to false, in
// one or more of the processor, derived and datasource configs.
func agentAutoRunOffOnly(req *requests.UpdateColumnRequest) bool {
	if req.DisplayName != nil || req.DataType != nil || req.DataSemanticType != nil || req.ColumnOrder != nil ||
		req.IsVisible != nil || req.IsRequired != nil || req.IsHiddenByDefault != nil || req.ParentColumnID != nil ||
		req.WaterfallGroupID != nil || req.ActionID != nil || req.WebhookConfigID != nil || req.OutConfig != nil ||
		req.AccountID != nil || req.ValidationRules != nil || req.AutoUpdate != nil || req.PromptID != nil ||
		req.SplitJSONOutput != nil || req.UpdatePrompt != nil {
		return false
	}
	seen := false
	for _, cfg := range []map[string]interface{}{req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig} {
		if cfg == nil {
			continue
		}
		if len(cfg) != 1 {
			return false
		}
		rs, ok := cfg["run_settings"].(map[string]interface{})
		if !ok || len(rs) != 1 || rs["auto_trigger"] != false {
			return false
		}
		seen = true
	}
	return seen
}

// keepStoredRunSettings adds to a token's run_settings update the stored keys it leaves out.
// mergeConfig replaces run_settings whole, and a token never sees run_conditions or the stored
// trigger_columns, so an update that names only what it changes must not erase the rest.
func (s *service) keepStoredRunSettings(stored interface{}, update map[string]interface{}) {
	rs, ok := update["run_settings"].(map[string]interface{})
	if !ok || len(rs) == 0 {
		return // {} deletes run_settings in mergeConfig
	}
	stored = unwrapPointerAndInterface(stored)
	if stored == nil || columncfg.StoredConflict(stored) != nil || columncfg.IsJSONString(stored) {
		return // mergeConfig replaces such a config whole
	}
	copied, err := cloneJSONValue(stored)
	if err != nil {
		return
	}
	m, err := s.parseJSONBToMap(copied)
	if err != nil || m == nil {
		return
	}
	m, _ = columncfg.CanonicalizeStored(m)
	old, ok := m["run_settings"].(map[string]interface{})
	if !ok {
		return
	}
	for k, v := range old {
		if _, set := rs[k]; !set {
			rs[k] = v
		}
	}
}

// cloneJSONValue returns a copy of a config, as loaded or sent, that the caller may change.
func cloneJSONValue(v interface{}) (interface{}, error) {
	// GORM loads jsonb into an interface{} field as *interface{} holding []byte. Raw JSON is
	// returned as is: mergeConfig parses it into a new map (and sees a stored JSON string as
	// the inert value it is), while json.Marshal would turn []byte into base64.
	v = unwrapPointerAndInterface(v)
	switch v.(type) {
	case nil:
		return nil, nil
	case []byte, json.RawMessage, string:
		return v, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// agentCheckReferences refuses input/output mapping values a token sends that the workflow
// service could read as a reference the backend did not validate. A string value may not
// start with "{" or "[" (the workflow reads a "{" string as a cross-table reference, see
// services/workflow/utils/substitution.go ParseCrossTableRef), and may contain "{{" or "}}"
// only as {{<column id>}} of a column in this table. An object value must be a cross-table
// reference to a column of a table in the same workspace and workbook.
func (s *service) agentCheckReferences(ctx context.Context, tableID, workspaceID string, cfg map[string]interface{}) error {
	for _, key := range []string{"input_mapping", "output_mapping"} {
		for _, raw := range configValues(cfg, key) {
			if raw == nil {
				continue
			}
			mapping, ok := raw.(map[string]interface{})
			if !ok {
				return agentColumnRefused("new", "invalid_"+key)
			}
			for field, v := range mapping {
				if key == "input_mapping" && agentDestinationParam.MatchString(field) &&
					(agentTakesDestination(field) || agentMixedReference(v)) {
					return agentColumnRefused(key+"."+field, "input_takes_destination")
				}
				if err := s.agentCheckReferenceValue(ctx, tableID, workspaceID, key+"."+field, v); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *service) agentCheckReferenceValue(ctx context.Context, tableID, workspaceID, field string, v interface{}) error {
	switch val := v.(type) {
	case nil, bool, float64, int, int64:
		return nil
	case map[string]interface{}:
		refCol, refTable, isCross := resolveInputMappingReference(val)
		if !isCross || refCol == "" {
			return agentColumnRefused(field, "invalid_reference")
		}
		if t, err := s.repo.GetTableByID(ctx, refTable, workspaceID); err != nil || t == nil {
			return agentColumnRefused(field, "reference_outside_workspace")
		}
		if err := s.validateCrossTableRef(ctx, tableID, refTable, refCol); err != nil {
			return agentColumnRefused(field, "invalid_reference")
		}
		return nil
	case string:
		trimmed := strings.TrimSpace(val)
		ids := []string{}
		// A value that is a column id on its own, in any form, is a reference too (the
		// service reads it as one and writes into that column), so it is checked as one.
		if id, ok := agentRefColumnID(trimmed); ok {
			ids = append(ids, id)
		} else {
			if strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "{{") || strings.HasPrefix(trimmed, "[") {
				return agentColumnRefused(field, "literal_looks_like_reference")
			}
			rest := agentColumnRefKey.ReplaceAllStringFunc(val, func(m string) string {
				if id, ok := agentRefColumnID(agentColumnRefKey.FindStringSubmatch(m)[1]); ok {
					ids = append(ids, id)
				} else {
					ids = append(ids, "") // not a column id: refused below
				}
				return ""
			})
			if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
				return agentColumnRefused(field, "literal_looks_like_reference")
			}
			if strings.HasPrefix(strings.TrimSpace(rest), "{") {
				return agentColumnRefused(field, "literal_looks_like_reference")
			}
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			if id == "" {
				return agentColumnRefused(field, "reference_not_a_column")
			}
		}
		found, err := s.repo.GetColumnsByIDs(ctx, ids, tableID)
		if err != nil {
			return ErrAgentAccessUnavailable
		}
		have := map[string]bool{}
		for _, c := range found {
			have[c.ID] = true
		}
		for _, id := range ids {
			if !have[id] {
				return agentColumnRefused(field, "reference_not_in_table")
			}
		}
		return nil
	default:
		return agentColumnRefused(field, "invalid_reference")
	}
}

// ComputeAgentColumnInsights derives, for each column, the facts a token sees about it.
// actions maps action id to registry entry; columns whose action is missing are reported as
// not agent-runnable.
func ComputeAgentColumnInsights(cols []models.TableColumn, actions map[string]*models.ActionRegistry) map[string]responses.AgentColumnInfo {
	return ComputeAgentColumnInsightsWithPolicy(cols, actions, nil)
}

// ComputeAgentColumnInsightsWithPolicy derives agent column insights under an optional grant policy.
func ComputeAgentColumnInsightsWithPolicy(cols []models.TableColumn, actions map[string]*models.ActionRegistry, policy *models.AgentPolicy) map[string]responses.AgentColumnInfo {
	inTable := map[string]bool{}
	for _, c := range cols {
		inTable[c.ID] = true
	}
	out := make(map[string]responses.AgentColumnInfo, len(cols))
	for i := range cols {
		c := &cols[i]
		ok, reason := agentColumnVerdictForPolicy(c, actions, policy)
		out[c.ID] = responses.AgentColumnInfo{
			AgentRunnable: ok,
			BlockedReason: reason,
			AutoRun:       columnAutoTrigger(c),
			Runnable:      c.ColumnType != "static",
			DependsOn:     columnDependencies(c, inTable),
		}
	}
	return out
}

// columnDependencies lists same-table column ids a column reads: run_settings.depends_on,
// {{id}} and plain-id references in input/output mappings, and {{id}} in a formula.
func columnDependencies(c *models.TableColumn, inTable map[string]bool) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(raw string) {
		id, ok := agentRefColumnID(raw)
		if ok && id != c.ID && inTable[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	addFromString := func(v string) {
		for _, m := range agentColumnRefKey.FindAllStringSubmatch(v, -1) {
			add(m[1])
		}
		add(v)
	}
	for _, id := range columnRunSettingsIDs(c, "depends_on") {
		add(id)
	}
	for _, cfg := range columnConfigs(c) {
		for _, key := range []string{"input_mapping", "output_mapping"} {
			for _, raw := range configValues(cfg, key) {
				if m, ok := raw.(map[string]interface{}); ok {
					for _, v := range m {
						if s, ok := v.(string); ok {
							addFromString(s)
						}
					}
				}
			}
		}
		for _, raw := range configValues(cfg, "formula") {
			if f, ok := raw.(string); ok {
				addFromString(f)
			}
		}
	}
	return out
}

// AgentColumnInsights loads the actions the columns use and derives what a token sees about
// each column. When the actions cannot be read, every action column is reported as not
// agent-runnable.
func (s *service) AgentColumnInsights(ctx context.Context, cols []models.TableColumn) map[string]responses.AgentColumnInfo {
	actions, err := s.loadAgentActions(ctx, cols)
	if err != nil {
		actions = map[string]*models.ActionRegistry{}
	}
	var policyPtr *models.AgentPolicy
	if pol, ok := models.AgentPolicyFromContext(ctx); ok {
		policyPtr = &pol
	}
	return ComputeAgentColumnInsightsWithPolicy(cols, actions, policyPtr)
}

// agentGuardTemplateClone refuses a token's template clone unless every column the template
// would create passes the same rules as a column created by hand. Fails closed on nodes it
// cannot parse.
func (s *service) agentGuardTemplateClone(ctx context.Context, template *models.TableTemplate) error {
	if !isAgentCaller(ctx) {
		return nil
	}
	var nodes []data.Node
	if err := json.Unmarshal([]byte(template.Nodes), &nodes); err != nil {
		return agentColumnRefused("template", "unparseable_nodes")
	}
	ids := []string{}
	for _, n := range nodes {
		c := n.ColumnConfig
		switch {
		case n.Type == "out":
			return agentColumnRefused(n.ID, "output_column")
		case c == nil:
			continue
		case c.WaterfallTemplateID != "":
			return agentColumnRefused(n.ID, "waterfall_template")
		case c.PromptID != "" || c.PromptConfig != nil:
			return agentColumnRefused(n.ID, "ai_column")
		case c.HTTPEndpoint != nil:
			return agentColumnRefused(n.ID, "http_endpoint")
		case c.Webhook != nil || c.OutConfigWebhook != nil:
			return agentColumnRefused(n.ID, "webhook")
		case c.AccountID != "":
			return agentColumnRefused(n.ID, "connected_account")
		case c.Type != "":
			return agentColumnRefused(n.ID, "custom_destination")
		}
		if c.ActionID != nil && *c.ActionID != "" {
			ids = append(ids, *c.ActionID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := s.repo.GetActionsByIDs(ctx, ids)
	if err != nil {
		return ErrAgentAccessUnavailable
	}
	actions := map[string]*models.ActionRegistry{}
	for i := range found {
		actions[found[i].ID] = &found[i]
	}
	for _, id := range ids {
		if ok, reason := agentActionVerdict(actions[id]); !ok {
			return agentColumnRefused(id, reason)
		}
	}
	return nil
}
