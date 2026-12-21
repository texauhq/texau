package services

import (
	"context"
	"fmt"
	"sort"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

const selectedRowBatchSize = 5000

// forEachSelectedRowIDBatch resolves a selection to row IDs of this table and
// calls fn with batches of at most 5000 IDs in ascending id order.
func (s *service) forEachSelectedRowIDBatch(ctx context.Context, tableID, workspaceID string,
	sel *requests.RowSelection, fn func(ids []string) error) (total int, err error) {
	if sel == nil {
		return 0, fmt.Errorf("selection is required")
	}
	if err = sel.Validate(); err != nil {
		return 0, fmt.Errorf("invalid selection: %w", err)
	}
	if fn == nil {
		return 0, fmt.Errorf("selection batch function is required")
	}

	var ids []string
	switch sel.Mode {
	case "ids":
		ids, err = s.rowIDsForIDSelection(ctx, tableID, workspaceID, sel.RowIDs)
	case "all":
		ids, err = s.rowIDsForAllSelection(ctx, tableID, workspaceID, sel)
	default:
		return 0, fmt.Errorf("invalid selection: mode must be ids or all")
	}
	if err != nil {
		return 0, err
	}

	ids = withoutExcludedRowIDs(ids, sel.ExcludedRowIDs)
	sort.Strings(ids)
	if sel.FirstN != nil && *sel.FirstN > 0 && len(ids) > *sel.FirstN {
		ids = ids[:*sel.FirstN]
	}
	return deliverSelectedRowIDBatches(ids, fn)
}

func (s *service) rowIDsForIDSelection(ctx context.Context, tableID, workspaceID string, rowIDs []string) ([]string, error) {
	ids := make([]string, 0, len(rowIDs))
	for start := 0; start < len(rowIDs); start += selectedRowBatchSize {
		end := start + selectedRowBatchSize
		if end > len(rowIDs) {
			end = len(rowIDs)
		}
		rows, err := s.repo.GetRowMetadataByIDs(ctx, tableID, workspaceID, rowIDs[start:end])
		if err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"table_id":     tableID,
				"workspace_id": workspaceID,
			}).Error("Failed to scope selected row ids")
			return nil, fmt.Errorf("get row metadata: %w", err)
		}
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
	}
	return ids, nil
}

func (s *service) rowIDsForAllSelection(ctx context.Context, tableID, workspaceID string, sel *requests.RowSelection) ([]string, error) {
	if len(sel.Filter) == 0 && sel.Search == "" {
		return s.allTableRowIDs(ctx, tableID, workspaceID)
	}

	ids, limited, err := s.resolveFilteredRowIDs(ctx, tableID, workspaceID, sel.Filter, sel.Search)
	if err != nil {
		return nil, err
	}
	if !limited {
		return s.allTableRowIDs(ctx, tableID, workspaceID)
	}
	return ids, nil
}

func (s *service) allTableRowIDs(ctx context.Context, tableID, workspaceID string) ([]string, error) {
	// A negative limit is not emitted as SQL LIMIT, so this returns every row id.
	ids, _, err := s.repo.GetTableRowIDs(ctx, tableID, workspaceID, -1)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":     tableID,
			"workspace_id": workspaceID,
		}).Error("Failed to list selected row ids")
		return nil, fmt.Errorf("get table row ids: %w", err)
	}
	return ids, nil
}

// resolveFilteredRowIDs applies the same filter and search as GetTableData.
// limited is false when neither one narrowed the table, so the caller loads
// every row. limited with an empty ids slice means nothing matched.
func (s *service) resolveFilteredRowIDs(ctx context.Context, tableID, workspaceID string, filter map[string]interface{}, search string) ([]string, bool, error) {
	var filteredRowIDs []string
	limited := false

	if len(filter) > 0 {
		var advancedFilter interface{}
		if af, ok := filter["advancedFilter"]; ok {
			advancedFilter = af
		}

		if advancedFilter != nil {
			parsedFilter, err := utils.ParseAdvancedFilter(advancedFilter)
			if err != nil {
				s.logger.WithError(ctx, err).Error("Failed to parse advanced filter")
				return nil, false, backendErrors.NewValidationError("invalid table filter: "+err.Error(), nil)
			}

			if parsedFilter != nil && (len(parsedFilter.Conditions) > 0 || len(parsedFilter.Groups) > 0) {
				filteredIDs, err := utils.EvaluateFilter(ctx, tableID, workspaceID, parsedFilter, s.repo, s.logger)
				if err != nil {
					s.logger.WithError(ctx, err).Error("Failed to evaluate filter")
					return nil, false, fmt.Errorf("failed to evaluate filter: %w", err)
				}

				filteredRowIDs = filteredIDs
				s.logger.WithFields(ctx, map[string]interface{}{
					"table_id":      tableID,
					"filtered_rows": len(filteredRowIDs),
				}).Info("Advanced filter applied to table data")

				if len(filteredRowIDs) == 0 {
					return nil, true, nil
				}
				limited = true
			}
		}
	}

	if search != "" {
		searchRowIDs, err := s.searchTableData(ctx, tableID, workspaceID, search)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to search table data")
			return nil, false, fmt.Errorf("failed to search table data: %w", err)
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"table_id":     tableID,
			"search_query": search,
			"search_rows":  len(searchRowIDs),
		}).Info("Search applied to table data")

		if len(filteredRowIDs) > 0 {
			filteredRowIDs = s.intersectRowIDs(filteredRowIDs, searchRowIDs)
		} else {
			filteredRowIDs = searchRowIDs
		}

		if len(filteredRowIDs) == 0 {
			return nil, true, nil
		}
		limited = true
	}

	return filteredRowIDs, limited, nil
}

func withoutExcludedRowIDs(ids, excluded []string) []string {
	if len(excluded) == 0 || len(ids) == 0 {
		return ids
	}
	drop := make(map[string]struct{}, len(excluded))
	for _, id := range excluded {
		drop[id] = struct{}{}
	}
	kept := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := drop[id]; !ok {
			kept = append(kept, id)
		}
	}
	return kept
}

func deliverSelectedRowIDBatches(ids []string, fn func(ids []string) error) (int, error) {
	for start := 0; start < len(ids); start += selectedRowBatchSize {
		end := start + selectedRowBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := append([]string(nil), ids[start:end]...)
		if err := fn(batch); err != nil {
			return start, fmt.Errorf("selected row batch: %w", err)
		}
	}
	return len(ids), nil
}
