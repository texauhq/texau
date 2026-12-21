package services

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// DedupeStrategy controls how duplicate rows (matching on KeyColumnID) are resolved.
type DedupeStrategy string

const (
	DedupeKeepFirst     DedupeStrategy = "keep_first"
	DedupeKeepNewest    DedupeStrategy = "keep_newest"
	DedupeMergeNonEmpty DedupeStrategy = "merge_non_empty"
)

// DedupeTableRequest configures an in-table deduplication pass.
type DedupeTableRequest struct {
	WorkspaceID string         `json:"workspaceId"`
	TableID     string         `json:"tableId"`
	KeyColumnID string         `json:"keyColumnId"`
	Strategy    DedupeStrategy `json:"strategy"`
}

// DedupeTableResult summarizes the outcome of a DedupeTable run.
type DedupeTableResult struct {
	TotalRows       int      `json:"totalRows"`
	DuplicateGroups int      `json:"duplicateGroups"`
	MergedRows      int      `json:"mergedRows"`
	DeletedRowIDs   []string `json:"deletedRowIds"`
}

// SuppressionEntryInput represents one entry to add to a workspace SuppressionList.
type SuppressionEntryInput struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Reason string `json:"reason,omitempty"`
}

// DedupeTable groups rows in a table by the normalized value of KeyColumnID and applies
// keep_first, keep_newest, or merge_non_empty.
func (s *service) DedupeTable(ctx context.Context, req DedupeTableRequest) (*DedupeTableResult, error) {
	if req.TableID == "" || req.KeyColumnID == "" {
		return nil, backendErrors.NewValidationError("tableId and keyColumnId are required", nil)
	}
	if req.Strategy == "" {
		req.Strategy = DedupeKeepFirst
	}
	if req.Strategy != DedupeKeepFirst && req.Strategy != DedupeKeepNewest && req.Strategy != DedupeMergeNonEmpty {
		return nil, backendErrors.NewValidationError(fmt.Sprintf("unsupported dedupe strategy %q", req.Strategy), nil)
	}

	table, err := s.repo.GetTableByID(ctx, req.TableID, req.WorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to load table: %w", err)
	}
	if table == nil {
		return nil, backendErrors.NewNotFoundError("table not found")
	}

	keyCol, err := s.repo.GetColumnByTableIDAndColumnID(ctx, req.TableID, req.KeyColumnID)
	if err != nil || keyCol == nil {
		return nil, backendErrors.NewValidationError("keyColumnId does not belong to this table", nil)
	}

	rows, err := s.repo.GetAllTableRows(ctx, req.TableID, req.WorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to load table rows: %w", err)
	}
	res := &DedupeTableResult{TotalRows: len(rows)}
	if len(rows) < 2 {
		return res, nil
	}

	var allCells []models.CellData
	if req.Strategy == DedupeMergeNonEmpty {
		cols, colErr := s.repo.GetAllTableColumns(ctx, req.TableID, req.WorkspaceID, nil)
		if colErr != nil {
			return nil, fmt.Errorf("failed to load table columns: %w", colErr)
		}
		colIDs := make([]string, 0, len(cols))
		for _, c := range cols {
			if !c.DeletedAt.Valid {
				colIDs = append(colIDs, c.ID)
			}
		}
		if len(colIDs) > 0 {
			allCells, err = s.repo.GetCellsByColumnIDs(ctx, req.TableID, req.WorkspaceID, colIDs)
			if err != nil {
				return nil, fmt.Errorf("failed to batch load cell data: %w", err)
			}
		}
	} else {
		allCells, err = s.repo.GetCellsByColumnID(ctx, req.TableID, req.KeyColumnID)
		if err != nil {
			return nil, fmt.Errorf("failed to load key column cells: %w", err)
		}
	}

	cellsByRow := make(map[string]map[string]models.CellData, len(rows))
	for _, c := range allCells {
		if cellsByRow[c.RowID] == nil {
			cellsByRow[c.RowID] = make(map[string]models.CellData)
		}
		cellsByRow[c.RowID][c.ColumnID] = c
	}

	groups := make(map[string][]models.TableRow)
	var groupOrder []string
	for _, row := range rows {
		keyCell, ok := cellsByRow[row.ID][req.KeyColumnID]
		if !ok {
			continue
		}
		keyVal := strings.ToLower(strings.TrimSpace(cellDisplayString(&keyCell)))
		if keyVal == "" {
			continue
		}
		if _, seen := groups[keyVal]; !seen {
			groupOrder = append(groupOrder, keyVal)
		}
		groups[keyVal] = append(groups[keyVal], row)
	}

	var toMerge []models.CellData
	var toDelete []string
	for _, key := range groupOrder {
		grp := groups[key]
		if len(grp) < 2 {
			continue
		}
		res.DuplicateGroups++
		sort.SliceStable(grp, func(i, j int) bool {
			if grp[i].CreatedAt.Equal(grp[j].CreatedAt) {
				return grp[i].ID < grp[j].ID
			}
			return grp[i].CreatedAt.Before(grp[j].CreatedAt)
		})

		survivorIdx := 0
		if req.Strategy == DedupeKeepNewest {
			survivorIdx = len(grp) - 1
		}
		survivor := grp[survivorIdx]

		if req.Strategy == DedupeMergeNonEmpty {
			survivorCells := cellsByRow[survivor.ID]
			mergedAny := false
			// Iterate from newest to oldest so the newest non-empty value fills any gap on survivor.
			for i := len(grp) - 1; i >= 0; i-- {
				if i == survivorIdx {
					continue
				}
				for colID, srcCell := range cellsByRow[grp[i].ID] {
					if isCellEmpty(&srcCell) {
						continue
					}
					if existing, ok := survivorCells[colID]; ok && !isCellEmpty(&existing) {
						continue
					}
					cp := srcCell
					cp.ID = "" // Clear primary key so UpsertCellVersioned inserts/updates by (rowId, columnId)
					cp.RowID = survivor.ID
					toMerge = append(toMerge, cp)
					if survivorCells == nil {
						survivorCells = make(map[string]models.CellData)
						cellsByRow[survivor.ID] = survivorCells
					}
					survivorCells[colID] = cp
					mergedAny = true
				}
			}
			if mergedAny {
				res.MergedRows++
			}
		}

		for i, row := range grp {
			if i == survivorIdx {
				continue
			}
			toDelete = append(toDelete, row.ID)
		}
	}

	if len(toMerge) > 0 || len(toDelete) > 0 {
		if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
			for i := range toMerge {
				if _, _, err := s.repo.UpsertCellVersioned(txCtx, &toMerge[i]); err != nil {
					return fmt.Errorf("failed to merge cell %s into survivor row %s: %w", toMerge[i].ColumnID, toMerge[i].RowID, err)
				}
			}
			if len(toDelete) > 0 {
				if _, err := s.repo.DeleteTableRows(txCtx, toDelete); err != nil {
					return fmt.Errorf("failed to delete duplicate rows: %w", err)
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
		res.DeletedRowIDs = toDelete
	}

	return res, nil
}

func cellDisplayString(c *models.CellData) string {
	if c == nil {
		return ""
	}
	if c.ValueText != nil {
		return *c.ValueText
	}
	if num, ok := isValueNumberSet(c.ValueNumber); ok {
		return fmt.Sprintf("%v", num)
	}
	if c.ValueBoolean != nil {
		return fmt.Sprintf("%v", *c.ValueBoolean)
	}
	if c.ValueDate != nil {
		return c.ValueDate.UTC().Format("2006-01-02T15:04:05Z")
	}
	return ""
}

func isCellEmpty(c *models.CellData) bool {
	if c == nil {
		return true
	}
	if c.ValueText != nil && strings.TrimSpace(*c.ValueText) != "" {
		return false
	}
	if _, ok := isValueNumberSet(c.ValueNumber); ok {
		return false
	}
	if c.ValueBoolean != nil || c.ValueDate != nil {
		return false
	}
	return !isValueJsonSet(c.ValueJson)
}

func isValueNumberSet(v interface{}) (float64, bool) {
	if v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case *float64:
		if n == nil {
			return 0, false
		}
		return *n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	case *string:
		if n == nil {
			return 0, false
		}
		s := strings.TrimSpace(*n)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	case []byte:
		s := strings.TrimSpace(string(n))
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func isValueJsonSet(v interface{}) bool {
	if v == nil {
		return false
	}
	switch j := v.(type) {
	case []byte:
		s := strings.TrimSpace(string(j))
		return s != "" && s != "null"
	case string:
		s := strings.TrimSpace(j)
		return s != "" && s != "null"
	case map[string]interface{}:
		return len(j) > 0
	case []interface{}:
		return len(j) > 0
	default:
		return true
	}
}

// AddSuppressionEntries normalizes and inserts entries into the workspace SuppressionList.
func (s *service) AddSuppressionEntries(ctx context.Context, workspaceID, userID string, inputs []SuppressionEntryInput) error {
	if workspaceID == "" {
		return backendErrors.NewValidationError("workspaceId is required", nil)
	}
	entries := make([]models.SuppressionList, 0, len(inputs))
	for _, in := range inputs {
		val := strings.ToLower(strings.TrimSpace(in.Value))
		if val == "" {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(in.Kind))
		if kind == "" {
			kind = models.SuppressionKindEmail
		}
		var reason *string
		if r := strings.TrimSpace(in.Reason); r != "" {
			reason = &r
		}
		var uid *string
		if userID != "" {
			uid = &userID
		}
		entries = append(entries, models.SuppressionList{
			WorkspaceID:     workspaceID,
			Kind:            kind,
			Value:           val,
			Reason:          reason,
			CreatedByUserID: uid,
		})
	}
	return s.repo.AddSuppressionEntries(ctx, entries)
}

func (s *service) ListSuppressionEntries(ctx context.Context, workspaceID, kind string) ([]models.SuppressionList, error) {
	return s.repo.ListSuppressionEntries(ctx, workspaceID, kind)
}

func (s *service) RemoveSuppressionEntry(ctx context.Context, workspaceID, entryID string) error {
	return s.repo.RemoveSuppressionEntry(ctx, workspaceID, entryID)
}

func (s *service) IsSuppressedValue(ctx context.Context, workspaceID, kind, value string) (bool, error) {
	if workspaceID == "" || strings.TrimSpace(value) == "" {
		return false, nil
	}
	return s.repo.IsSuppressed(ctx, workspaceID, kind, value)
}
