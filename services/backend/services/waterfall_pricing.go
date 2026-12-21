package services

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// refusePerRecordProviders refuses actions that have a per-record price as waterfall providers.
// A waterfall is charged a flat amount per row, from the basic price of its providers, and the
// workflow service charges nothing for the records such a provider returns. The rule applies
// only where credits are charged.
func (s *service) refusePerRecordProviders(ctx context.Context, actionIDs ...string) error {
	if s.config == nil || !s.config.Features.BillingEnabled {
		return nil
	}
	for _, id := range actionIDs {
		action, err := s.repo.GetActionByID(ctx, id)
		if errors.Is(err, data.ErrActionNotFound) {
			continue // Nothing to price; creation reports it, and a run passes the provider over.
		}
		if err != nil {
			return fmt.Errorf("failed to fetch action '%s': %w", id, err)
		}
		if action == nil || s.pricingOfAction(ctx, action).PerRecord <= 0 {
			continue
		}
		name := action.DisplayName
		if name == "" {
			name = action.ActionName
		}
		return backenderr.NewValidationError(
			fmt.Sprintf("%s is priced per record and cannot be used in a waterfall. Add it as its own column.", name),
			map[string]interface{}{"actionId": id},
		)
	}
	return nil
}

// refusePerRecordProviderColumn applies refusePerRecordProviders to a column write that makes
// column (nil when it is new) a waterfall provider or changes the action of one.
func (s *service) refusePerRecordProviderColumn(ctx context.Context, column *models.TableColumn, actionID, groupID, parentID *string) error {
	if actionID == nil && groupID == nil && parentID == nil {
		return nil
	}
	var after models.TableColumn
	if column != nil {
		after = *column
	}
	if actionID != nil {
		after.ActionID = actionID
	}
	if groupID != nil {
		after.WaterfallGroupID = groupID
	}
	if parentID != nil {
		after.ParentColumnID = parentID
	}
	if !isWaterfallProviderColumn(&after) || after.ActionID == nil || *after.ActionID == "" {
		return nil
	}
	return s.refusePerRecordProviders(ctx, *after.ActionID)
}

// leaveOutPerRecordWaterfalls keeps waterfalls with such a provider out of a run (made before the
// rule, duplicated, or cloned from a template). A run that targets one is refused. Any other run
// goes on without it: the returned table and plan do not have its columns, so nothing checks or
// prices them, and skipped names every column the workflow service must leave out.
//
// skipped also has the columns that the run reaches only through such a waterfall. The workflow
// service would run them, but the returned plan does not charge for them.
func (s *service) leaveOutPerRecordWaterfalls(ctx context.Context, req *requests.RunTableRequest, table *models.TableInstance, plan runPlan, targetColumns []string) (rest *models.TableInstance, restPlan runPlan, skipped []string, err error) {
	var refusal error
	left := map[string]bool{} // parents of the waterfalls that are left out
	for i := range table.Columns {
		col := &table.Columns[i]
		if !isWaterfallProviderColumn(col) || left[*col.ParentColumnID] || (!plan.All && !slices.Contains(plan.Columns, col.ID)) {
			continue
		}
		id := s.providerActionID(ctx, col)
		if id == "" {
			continue
		}
		err := s.refusePerRecordProviders(ctx, id)
		if err == nil {
			continue
		}
		if _, refused := backenderr.IsDomainError(err); !refused {
			return nil, runPlan{}, nil, err
		}
		left[*col.ParentColumnID] = true
		if refusal == nil {
			refusal = err
		}
	}
	if len(left) == 0 {
		return table, plan, nil, nil
	}

	out := func(col *models.TableColumn) bool {
		return left[col.ID] || (col.ParentColumnID != nil && left[*col.ParentColumnID]) // the parent, its providers and output columns
	}
	cp := *table
	cp.Columns = make([]models.TableColumn, 0, len(table.Columns))
	for i := range table.Columns {
		if !out(&table.Columns[i]) {
			cp.Columns = append(cp.Columns, table.Columns[i])
		} else if !plan.All && slices.Contains(targetColumns, table.Columns[i].ID) {
			return nil, runPlan{}, nil, refusal
		}
	}
	restPlan = s.planRun(req, &cp, targetColumns)

	runs := false
	for i := range table.Columns {
		col := &table.Columns[i]
		planned := plan.All || slices.Contains(plan.Columns, col.ID)
		switch {
		case !planned:
		case out(col) || (!restPlan.All && !slices.Contains(restPlan.Columns, col.ID)):
			skipped = append(skipped, col.ID)
		case isRunnableColumnType(col.ColumnType) || (!plan.All && col.ColumnType == "datasource"):
			runs = true
		}
	}
	if !runs {
		return nil, runPlan{}, nil, refusal
	}
	s.logger.WithFields(ctx, map[string]interface{}{"table_id": table.ID, "column_ids": skipped}).
		Warn("Leaving a waterfall with a provider priced per record out of the run")
	return &cp, restPlan, skipped, nil
}

// actionCellsPerRow is GetAllActionColumnsCount for the columns left in table, less the skipped
// ones (columns downstream of a left-out waterfall stay in table). A count with the skipped
// columns would keep the job's reservation open: its last cells never come.
func actionCellsPerRow(table *models.TableInstance, skipped []string) int64 {
	cells := map[string]bool{}
	for i := range table.Columns {
		col := &table.Columns[i]
		if col.ColumnType != "processor" || col.ActionID == nil || slices.Contains(skipped, col.ID) ||
			(col.ParentColumnID != nil && slices.Contains(skipped, *col.ParentColumnID)) {
			continue
		}
		if col.ParentColumnID != nil {
			cells[*col.ParentColumnID] = true // a waterfall fills one cell
		} else {
			cells[col.ID] = true
		}
	}
	return int64(len(cells))
}

// providerActionID is the action the workflow service runs for a provider column: the column's,
// else the one in its processor config.
func (s *service) providerActionID(ctx context.Context, col *models.TableColumn) string {
	if col.ActionID != nil && *col.ActionID != "" {
		return *col.ActionID
	}
	config, err := s.parseJSONBToMap(col.ProcessorConfig)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"column_id": col.ID}).
			Warn("Could not read the processor config of a waterfall provider")
		return ""
	}
	id, _ := config["action_id"].(string)
	return id
}

func waterfallActionIDs(sequences []requests.WaterfallActionSequence) []string {
	ids := make([]string, len(sequences))
	for i := range sequences {
		ids[i] = sequences[i].ActionID
	}
	return ids
}
