package output

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
)

// withoutPerRecordWaterfalls returns cols without the waterfalls (parent, providers and output
// columns) that have a provider priced per record. It is the backend's rule for the runs it
// starts (services/backend/services/waterfall_pricing.go): a waterfall is charged a flat amount,
// so the records of such a provider would be free. It applies only where credits are charged.
// A waterfall whose price cannot be looked up is left out too.
func (e *Engine) withoutPerRecordWaterfalls(ctx context.Context, cols []*entities.TableColumn) []*entities.TableColumn {
	if e.config == nil || !e.config.Features.BillingEnabled {
		return cols
	}
	left := map[string]bool{} // parents
	for _, col := range cols {
		if col == nil || !col.IsWaterfallProvider() || *col.ParentColumnID == "" || left[*col.ParentColumnID] {
			continue
		}
		actionID := providerActionID(col)
		if actionID == "" {
			continue
		}
		action, err := e.cacheManager.GetActionRegistry(ctx, actionID)
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			// Nothing to price, and the run passes the provider over.
		case err != nil:
			e.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"table_id": col.TableInstanceID, "column_id": col.ID, "action_id": actionID,
			}).Error("Could not look up the price of a waterfall provider, not running the waterfall")
			left[*col.ParentColumnID] = true
		case action != nil && engines.HasPerRecordPrice(action.PricingConfig):
			left[*col.ParentColumnID] = true
		}
	}
	if len(left) == 0 {
		return cols
	}
	rest := make([]*entities.TableColumn, 0, len(cols))
	for _, col := range cols {
		if col != nil && !left[col.ID] && (col.ParentColumnID == nil || !left[*col.ParentColumnID]) {
			rest = append(rest, col)
		}
	}
	return rest
}

// skippedDestinationColumns returns, for each target, the columns its run must leave out: those
// missing from rest, and those it would reach only through them. It logs the missing columns that
// the runs planned before would have started.
func (e *Engine) skippedDestinationColumns(ctx context.Context, tableID string, cols, rest []*entities.TableColumn, planned, targets []string) map[string][]string {
	full, reduced := newDestGraph(cols, true), newDestGraph(rest, true)
	inRest := make(map[string]*entities.TableColumn, len(rest))
	for _, col := range rest {
		inRest[col.ID] = col
	}

	missed := map[string]bool{}
	for _, target := range planned {
		reached := full.runFrom(cols, target)
		for _, col := range cols {
			if col != nil && inRest[col.ID] == nil && (reached[col.ID] || (col.ParentColumnID != nil && reached[*col.ParentColumnID])) {
				missed[col.ID] = true
			}
		}
	}
	if len(missed) > 0 {
		e.logger.WithFields(ctx, map[string]interface{}{"table_id": tableID, "column_ids": sortedKeys(missed)}).
			Warn("Leaving a waterfall with a provider priced per record out of a write-to-table run")
	}

	skip := make(map[string][]string, len(targets))
	for _, target := range targets {
		runs := reduced.runFrom(rest, target)
		out := map[string]bool{}
		for id := range full.runFrom(cols, target) {
			col := inRest[id]
			// The executor runs the providers of every waterfall it reaches.
			if col == nil || (!runs[id] && (!col.IsWaterfallProvider() || !runs[*col.ParentColumnID])) {
				out[id] = true
			}
		}
		for _, col := range cols {
			if col != nil && inRest[col.ID] == nil {
				out[col.ID] = true
			}
		}
		skip[target] = sortedKeys(out)
	}
	return skip
}

// runFrom returns the columns a run of target starts from (target and, if it is a waterfall, its
// providers) and those it goes on to.
func (g *destGraph) runFrom(cols []*entities.TableColumn, target string) map[string]bool {
	starts := []string{target}
	for _, col := range cols {
		if col != nil && col.IsWaterfallProvider() && *col.ParentColumnID == target {
			starts = append(starts, col.ID)
		}
	}
	run := map[string]bool{}
	for _, start := range starts {
		run[start] = true
		for id := range g.reachFrom(start) {
			run[id] = true
		}
	}
	return run
}

// providerActionID is the action the executor runs for a provider column: the column's, else the
// one in its processor config.
func providerActionID(col *entities.TableColumn) string {
	if col.ActionID != nil && *col.ActionID != "" {
		return *col.ActionID
	}
	if col.ProcessorConfig == nil {
		return ""
	}
	var cfg struct {
		ActionID string `json:"action_id"`
	}
	if json.Unmarshal([]byte(*col.ProcessorConfig), &cfg) != nil {
		return ""
	}
	return cfg.ActionID
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
