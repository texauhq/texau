package services

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// runPlan is the one answer to "which columns will this run execute". RunTable and the run
// estimate build it once with planRun, and every check reads it: credit pricing, the personal
// access token guard, the approved-column stamp on the payload, and the account check and
// RichAPI gate (through runCheckScope, which for a signed-in user's run never checks more
// than the release branch did).
//
// It mirrors how the workflow service plans the column sequence of a job
// (services/workflow/processor/executor.go and interface.go):
//   - row and table runs send no column ids and run every column (All);
//   - a run naming several columns runs exactly those, plus the waterfall providers of a
//     chosen waterfall parent (selectColumnSequence);
//   - a column or cell run naming one column runs the waterfall providers of that column if it
//     is a waterfall parent, the column, and, when it runs downstream (runDownstream, or
//     run_settings.auto_trigger on the column), every later column
//     (filterColumnsByDependencies).
//
// A waterfall provider in the plan can make the row loop finish its parent
// (markProviderExecutedAndCheckParent), so the parent of a planned provider is planned too.
// "Later" is by columnOrder, the order the workflow service loads its column sequence in;
// RunTable's table.Columns is loaded in that order, so between two columns with the same
// columnOrder the one after the start in table.Columns is later (as the workflow's sequence
// most likely has it). If the workflow orders a tie the other way, a token's run skips the
// column (it is not approved) and a session's run executes one column more or less than
// priced. planReach, for the runs an auto-trigger may start later, counts every tie as later
// (fail closed).
//
// Exception kept from effectiveRunColumns: a column run on a datasource column sends no row
// ids. When it goes downstream (runDownstream, or auto_trigger on the datasource) the workflow
// does not take its run-the-datasource-once path (that needs a one-column sequence) and finds
// no rows, so it runs nothing at all, not even the datasource. Columns is then the datasource
// column alone and FollowingUnrun lists the later columns. Pricing is as on the release
// branch: with runDownstream, the later columns over zero rows (only flat-priced datasource
// columns cost anything); with only auto_trigger, the datasource call. Both reserve credits
// for a run that does nothing (over-reservation, never less; the web sends runDownstream
// never). A personal access token may not start that shape (agentApproveRun).
type runPlan struct {
	All        bool
	Downstream bool
	// Columns are the planned columns in table order (nil when All).
	Columns []string
	// FollowingUnrun is set only for the datasource exception above.
	FollowingUnrun []string
}

// planRun builds the runPlan of a run. targetColumns are the resolved target columns
// (selectRunRows).
//
// A column or cell run naming several columns that is not a multi-column run (cell runs, and
// column runs with runDownstream) sends only the first as ColumnID (buildPayload), so the
// workflow plans from that one and the plan starts there too.
func (s *service) planRun(req *requests.RunTableRequest, table *models.TableInstance, targetColumns []string) runPlan {
	return planRunColumns(req, table, targetColumns, false)
}

// planRunColumns is planRun; tiesLater counts every column with the start's columnOrder as
// later.
func planRunColumns(req *requests.RunTableRequest, table *models.TableInstance, targetColumns []string, tiesLater bool) runPlan {
	if req.TargetType != requests.JobTargetTypeColumn && req.TargetType != requests.JobTargetTypeCell {
		return runPlan{All: true}
	}
	byID := make(map[string]*models.TableColumn, len(table.Columns))
	for i := range table.Columns {
		byID[table.Columns[i].ID] = &table.Columns[i]
	}
	multi := isMultiColumnRun(req)
	planned := map[string]bool{}
	// selectColumnSequence (several columns) takes every provider that names a chosen column
	// as its parent; filterColumnsByDependencies (one column) takes them only for a waterfall
	// parent, from its own group.
	addProvidersOf := func(parentID string) {
		parent := byID[parentID]
		if parent == nil || (!multi && !isWaterfallParentColumn(parent)) {
			return
		}
		for i := range table.Columns {
			c := &table.Columns[i]
			if !isWaterfallProviderColumn(c) || *c.ParentColumnID != parentID {
				continue
			}
			if multi || *c.WaterfallGroupID == *parent.WaterfallGroupID {
				planned[c.ID] = true
			}
		}
	}
	plan := runPlan{}
	if multi {
		for _, id := range targetColumns {
			if byID[id] != nil {
				planned[id] = true
			}
			addProvidersOf(id)
		}
	} else if len(targetColumns) > 0 {
		start := byID[targetColumns[0]]
		if start != nil {
			planned[start.ID] = true
		}
		addProvidersOf(targetColumns[0])
		plan.Downstream = req.RunDownstream || req.JobType == "auto_trigger" || (start != nil && columnAutoTrigger(start))
		if plan.Downstream && start != nil {
			explicitDownstream := req.RunDownstream && req.JobType != "auto_trigger"
			later := downstreamDescendantIDs(table.Columns, start, planned, explicitDownstream)
			if req.TargetType == requests.JobTargetTypeColumn && start.ColumnType == "datasource" {
				plan.FollowingUnrun = later
			} else {
				for _, id := range later {
					planned[id] = true
				}
			}
		}
	}
	for id := range planned {
		if c := byID[id]; isWaterfallProviderColumn(c) && byID[*c.ParentColumnID] != nil {
			planned[*c.ParentColumnID] = true
		}
	}
	plan.Columns = []string{}
	for i := range table.Columns {
		if planned[table.Columns[i].ID] {
			plan.Columns = append(plan.Columns, table.Columns[i].ID)
		}
	}
	return plan
}

// pricesDownstream reports whether credit pricing charges the start column and every later
// one (calculateCreditsForColumns over pricedColumns): a column or cell run that is not a
// multi-column run and runs downstream from its (first) column. A datasource column run is priced as the datasource call unless
// runDownstream was requested.
func (p runPlan) pricesDownstream(req *requests.RunTableRequest, targetColumns []string, isDatasourceColumnRun bool) bool {
	return isColumnOrCellTarget(req) && len(targetColumns) > 0 && !isMultiColumnRun(req) && p.Downstream && (!isDatasourceColumnRun || req.RunDownstream)
}

// pricedColumns are the columns a downstream run is priced for: the plan, and for the
// datasource exception also the later columns (priced as on the release branch although the
// workflow runs nothing there; the datasource column itself is priced as nothing).
func (p runPlan) pricedColumns() []string {
	return append(append([]string{}, p.Columns...), p.FollowingUnrun...)
}

// checkedColumns returns the columns a token's account check and RichAPI gate look at
// (runCheckScope): nil (every column) for a run of the whole table or of rows.
func (p runPlan) checkedColumns() []string {
	if p.All {
		return nil
	}
	return p.Columns
}

var runPlanTemplateRefRe = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

func columnPlanDeps(c *models.TableColumn, byID map[string]*models.TableColumn) []string {
	if c == nil {
		return nil
	}
	seen := map[string]bool{}
	var deps []string
	add := func(id string) {
		id = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(id), "?"))
		if id == "" || id == c.ID || seen[id] || byID[id] == nil {
			return
		}
		seen[id] = true
		deps = append(deps, id)
	}
	for _, id := range columnRunSettingsIDs(c, "depends_on") {
		add(id)
	}
	addRefsInString := func(s string) {
		for _, m := range runPlanTemplateRefRe.FindAllStringSubmatch(s, -1) {
			if len(m) > 1 {
				add(m[1])
			}
		}
	}
	addRefsFromMapping := func(m map[string]interface{}) {
		for _, v := range m {
			if s, ok := v.(string); ok {
				matches := runPlanTemplateRefRe.FindAllStringSubmatch(s, -1)
				if len(matches) > 0 {
					for _, match := range matches {
						if len(match) > 1 {
							add(match[1])
						}
					}
				} else if byID[s] != nil {
					add(s)
				}
			}
		}
	}
	for _, rs := range columnRunSettingsReadings(c) {
		if rc, ok := rs["run_conditions"].(map[string]interface{}); ok {
			var extractRC func(m map[string]interface{})
			extractRC = func(m map[string]interface{}) {
				if conds, ok := m["conditions"].([]interface{}); ok {
					for _, cond := range conds {
						if cm, ok := cond.(map[string]interface{}); ok {
							if cid, ok := cm["columnId"].(string); ok {
								add(cid)
							}
						}
					}
				}
				if groups, ok := m["groups"].([]interface{}); ok {
					for _, g := range groups {
						if gm, ok := g.(map[string]interface{}); ok {
							extractRC(gm)
						}
					}
				}
			}
			extractRC(rc)
		}
	}
	for _, cfg := range columnConfigs(c) {
		if formula, ok := cfg["formula"].(string); ok && formula != "" {
			addRefsInString(formula)
		}
		if im, ok := cfg["input_mapping"].(map[string]interface{}); ok {
			addRefsFromMapping(im)
		}
		if wtt, ok := cfg["write_to_table"].(map[string]interface{}); ok {
			if mappings, ok := wtt["columnMappings"].(map[string]interface{}); ok {
				addRefsFromMapping(mappings)
			}
		}
		if httpEndpoint, ok := cfg["http_endpoint"].(map[string]interface{}); ok {
			if u, ok := httpEndpoint["url"].(string); ok && u != "" {
				addRefsInString(u)
			}
			for _, mapKey := range []string{"headers", "query_params", "path_params"} {
				if m, ok := httpEndpoint[mapKey].(map[string]interface{}); ok {
					for _, v := range m {
						if vs, ok := v.(string); ok {
							addRefsInString(vs)
						}
					}
				}
			}
			if body := httpEndpoint["body"]; body != nil {
				switch b := body.(type) {
				case string:
					addRefsInString(b)
				default:
					if raw, err := json.Marshal(b); err == nil {
						addRefsInString(string(raw))
					}
				}
			}
		}
		if promptCfg, ok := cfg["prompt_config"].(map[string]interface{}); ok {
			for _, pk := range []string{"user_prompt", "system_prompt"} {
				if p, ok := promptCfg[pk].(string); ok && p != "" {
					addRefsInString(p)
				}
			}
		}
	}
	return deps
}

func isRegularChildCol(c *models.TableColumn) bool {
	return c != nil && c.ParentColumnID != nil && *c.ParentColumnID != "" &&
		(c.WaterfallGroupID == nil || *c.WaterfallGroupID == "")
}

func isPureDerivedCol(c *models.TableColumn) bool {
	return c != nil && c.ColumnType == "derived" && !isWaterfallParentColumn(c)
}

func downstreamDescendantIDs(cols []models.TableColumn, start *models.TableColumn, seed map[string]bool, explicitDownstream bool) []string {
	byID := make(map[string]*models.TableColumn, len(cols))
	for i := range cols {
		byID[cols[i].ID] = &cols[i]
	}
	depsOf := make(map[string][]string, len(cols))
	dependents := make(map[string][]string, len(cols))
	regularChildrenOf := make(map[string][]string)
	for i := range cols {
		c := &cols[i]
		deps := columnPlanDeps(c, byID)
		depsOf[c.ID] = deps
		for _, depID := range deps {
			dependents[depID] = append(dependents[depID], c.ID)
		}
		if isRegularChildCol(c) {
			regularChildrenOf[*c.ParentColumnID] = append(regularChildrenOf[*c.ParentColumnID], c.ID)
		}
	}

	seedSet := make(map[string]bool, len(seed)+1)
	queue := make([]string, 0, len(seed)+1)
	addSeed := func(id string) {
		if id != "" && !seedSet[id] {
			seedSet[id] = true
			queue = append(queue, id)
		}
	}
	addSeed(start.ID)
	for id := range seed {
		addSeed(id)
	}
	for _, cid := range regularChildrenOf[start.ID] {
		addSeed(cid)
	}

	fired := map[string]bool{}
	if explicitDownstream {
		visited := make(map[string]bool, len(seedSet))
		for id := range seedSet {
			visited[id] = true
		}
		q := append([]string(nil), queue...)
		for len(q) > 0 {
			curr := q[0]
			q = q[1:]
			nexts := append([]string(nil), dependents[curr]...)
			nexts = append(nexts, regularChildrenOf[curr]...)
			for _, nid := range nexts {
				if visited[nid] {
					continue
				}
				nc := byID[nid]
				if nc == nil {
					continue
				}
				visited[nid] = true
				q = append(q, nid)
				if !isRegularChildCol(nc) {
					fired[nid] = true
				}
			}
		}
	} else {
		forwardReach := map[string]bool{}
		visited := make(map[string]bool, len(seedSet))
		for id := range seedSet {
			visited[id] = true
		}
		q := append([]string(nil), queue...)
		for len(q) > 0 {
			curr := q[0]
			q = q[1:]
			nexts := append([]string(nil), dependents[curr]...)
			nexts = append(nexts, regularChildrenOf[curr]...)
			for _, nid := range nexts {
				if visited[nid] {
					continue
				}
				nc := byID[nid]
				if nc == nil {
					continue
				}
				if !columnAutoTrigger(nc) && !isPureDerivedCol(nc) && !isRegularChildCol(nc) {
					continue
				}
				visited[nid] = true
				forwardReach[nid] = true
				q = append(q, nid)
			}
		}
		kept := map[string]bool{}
		for id := range forwardReach {
			if columnAutoTrigger(byID[id]) {
				kept[id] = true
			}
		}
		changed := true
		for changed {
			changed = false
			for id := range kept {
				for _, depID := range depsOf[id] {
					if forwardReach[depID] && !kept[depID] {
						dc := byID[depID]
						if isPureDerivedCol(dc) || isRegularChildCol(dc) {
							kept[depID] = true
							changed = true
						}
					}
				}
				if c := byID[id]; isRegularChildCol(c) && c.ParentColumnID != nil {
					pid := *c.ParentColumnID
					if forwardReach[pid] && !kept[pid] && (isPureDerivedCol(byID[pid]) || columnAutoTrigger(byID[pid])) {
						kept[pid] = true
						changed = true
					}
				}
			}
		}
		for id := range kept {
			if !isRegularChildCol(byID[id]) {
				fired[id] = true
			}
		}
	}

	// Any fired waterfall parent brings its waterfall providers.
	for id := range fired {
		c := byID[id]
		if isWaterfallParentColumn(c) {
			for i := range cols {
				p := &cols[i]
				if isWaterfallProviderColumn(p) && *p.WaterfallGroupID == *c.WaterfallGroupID && *p.ParentColumnID == c.ID {
					fired[p.ID] = true
				}
			}
		}
	}

	later := []string{}
	for i := range cols {
		id := cols[i].ID
		if id != start.ID && !seed[id] && fired[id] {
			later = append(later, id)
		}
	}
	return later
}

// isWaterfallParentColumn and isWaterfallProviderColumn match the workflow service's
// TableColumn.IsWaterfallParent and IsWaterfallProvider.
func isWaterfallParentColumn(c *models.TableColumn) bool {
	return c != nil && c.WaterfallGroupID != nil && *c.WaterfallGroupID != "" && (c.ParentColumnID == nil || *c.ParentColumnID == "")
}

func isWaterfallProviderColumn(c *models.TableColumn) bool {
	return c != nil && c.WaterfallGroupID != nil && *c.WaterfallGroupID != "" && c.ParentColumnID != nil && *c.ParentColumnID != ""
}

// approvedColumns are the sorted ids a token's run is approved for and stamped with: the
// plan's columns, or every column of the table for a run of rows or of the whole table.
func (p runPlan) approvedColumns(table *models.TableInstance) []string {
	ids := append([]string{}, p.Columns...)
	if p.All {
		ids = ids[:0]
		for i := range table.Columns {
			ids = append(ids, table.Columns[i].ID)
		}
	}
	sort.Strings(ids)
	return ids
}

// runCheckScope returns what RunTable's account check and RichAPI gate look at: accounts (nil:
// every column), the columns among them whose missing account is skipped rather than refused
// (tolerate), and the gate's columns (nil: every column).
//
// A personal access token's run checks every column it executes, providers included
// (stricter than a session).
//
// A signed-in user's run checks the columns that run (as the column config key fix made it),
// except the waterfall providers the run pulls in without the user naming them: a waterfall
// falls through to its next provider at run time, so a provider without an account must not
// refuse the run of its parent. Such a provider is
//   - left alone by a column run without runDownstream (the release branch checked only the
//     named columns there, so it gets no account assigned and cannot refuse);
//   - checked by a cell run or a runDownstream run (the release branch checked every column
//     there): a connection is assigned as before, and a missing one is skipped.
//
// Row and table runs check every column. The RichAPI gate looks at the checked columns less
// the skipped providers.
func runCheckScope(agent bool, req *requests.RunTableRequest, table *models.TableInstance, plan runPlan, targetColumns []string) (accounts []string, tolerate map[string]bool, gate []string) {
	if agent || plan.All {
		return plan.checkedColumns(), nil, plan.checkedColumns()
	}
	releaseCheckedAll := req.TargetType != requests.JobTargetTypeColumn || req.RunDownstream
	byID := make(map[string]*models.TableColumn, len(table.Columns))
	for i := range table.Columns {
		byID[table.Columns[i].ID] = &table.Columns[i]
	}
	accounts = []string{}
	tolerate = map[string]bool{}
	for _, id := range plan.Columns {
		if isWaterfallProviderColumn(byID[id]) && !slices.Contains(targetColumns, id) {
			if !releaseCheckedAll {
				continue
			}
			tolerate[id] = true
		}
		accounts = append(accounts, id)
	}
	for _, id := range accounts {
		if !tolerate[id] {
			gate = append(gate, id)
		}
	}
	return accounts, tolerate, gate
}
