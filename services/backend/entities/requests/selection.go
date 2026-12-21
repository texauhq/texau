package requests

import (
	"fmt"

	"github.com/google/uuid"
)

const (
	maxSelectionRowIDs = 5000
	maxSelectionSearch = 200
)

// RowSelection is the shared row selection for table actions.
// mode "ids" names rows directly. mode "all" names every row that matches
// filter and search, minus excludedRowIds.
type RowSelection struct {
	Mode           string                 `json:"mode" binding:"required,oneof=ids all"`
	RowIDs         []string               `json:"rowIds" binding:"omitempty,max=5000,dive,uuid"`
	Filter         map[string]interface{} `json:"filter"`
	Search         string                 `json:"search" binding:"max=200"`
	ExcludedRowIDs []string               `json:"excludedRowIds" binding:"omitempty,max=5000,dive,uuid"`
	FirstN         *int                   `json:"firstN,omitempty" binding:"omitempty,min=1"`
}

// Validate checks that the selection matches one of the two shapes.
// ids carries 1 to 5,000 row ids and nothing else. all omits row ids,
// and may carry a filter, a search, and up to 5,000 excluded ids.
func (r *RowSelection) Validate() error {
	if r == nil {
		return fmt.Errorf("selection is required")
	}
	if r.FirstN != nil && *r.FirstN < 1 {
		return fmt.Errorf("firstN must be at least 1")
	}

	switch r.Mode {
	case "ids":
		if r.Filter != nil {
			return fmt.Errorf("filter must be absent when mode is ids")
		}
		if r.Search != "" {
			return fmt.Errorf("search must be absent when mode is ids")
		}
		if len(r.ExcludedRowIDs) > 0 {
			return fmt.Errorf("excludedRowIds must be absent when mode is ids")
		}
		if len(r.RowIDs) < 1 || len(r.RowIDs) > maxSelectionRowIDs {
			return fmt.Errorf("rowIds must contain between 1 and %d entries", maxSelectionRowIDs)
		}
		return validateSelectionUUIDs("rowIds", r.RowIDs)
	case "all":
		if len(r.RowIDs) > 0 {
			return fmt.Errorf("rowIds must be absent when mode is all")
		}
		if len(r.Search) > maxSelectionSearch {
			return fmt.Errorf("search must be at most %d characters", maxSelectionSearch)
		}
		if len(r.ExcludedRowIDs) > maxSelectionRowIDs {
			return fmt.Errorf("excludedRowIds must contain at most %d entries", maxSelectionRowIDs)
		}
		return validateSelectionUUIDs("excludedRowIds", r.ExcludedRowIDs)
	default:
		return fmt.Errorf("mode must be ids or all")
	}
}

func validateSelectionUUIDs(field string, ids []string) error {
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			return fmt.Errorf("%s must be uuids: %w", field, err)
		}
	}
	return nil
}
