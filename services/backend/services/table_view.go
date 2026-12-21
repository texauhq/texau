package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// maxViewsPerTable caps how many saved views a single table may hold.
const maxViewsPerTable = 20

// mutateViews locks the table row, applies fn to its saved views, and persists the result.
// The row lock is required: view mutations are read-modify-write of the views array, so
// without it two concurrent writers can both read the same array and one update is lost.
func (s *service) mutateViews(
	ctx context.Context,
	tableID string,
	workspaceID string,
	fn func(views models.TableViewList) (models.TableViewList, error),
) error {
	return s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		table, err := s.repo.LockTableForUpdate(txCtx, tableID, workspaceID)
		if err != nil {
			if errors.Is(err, data.ErrTableNotFound) {
				return tableNotFoundError()
			}
			return fmt.Errorf("failed to lock table: %w", err)
		}

		updated, err := fn(table.Views)
		if err != nil {
			return err
		}

		return s.repo.UpdateTableViews(txCtx, tableID, workspaceID, updated)
	})
}

// validateViewFilter parses the filter with the shared AdvancedFilter engine to reject
// malformed input at save time. The filter is never evaluated here — only shape-checked.
func validateViewFilter(filter map[string]interface{}) error {
	if _, err := utils.ParseAdvancedFilter(filter); err != nil {
		return backendErrors.NewDomainError(
			backendErrors.CodeValidationFailed,
			fmt.Sprintf("invalid filter: %s", err.Error()),
			http.StatusBadRequest,
			nil,
		)
	}
	return nil
}

// normalizeSortOrder mirrors GetTableData: sortOrder only applies when sortBy is set,
// and defaults to ascending.
func normalizeSortOrder(sortBy, sortOrder *string) *string {
	if sortBy == nil {
		return nil
	}
	if sortOrder == nil {
		asc := "asc"
		return &asc
	}
	return sortOrder
}

// nameTaken reports whether any view other than exceptID already uses name.
// Comparison is case-insensitive: "Hot leads" and "hot leads" collide.
func nameTaken(views models.TableViewList, name string, exceptID string) bool {
	for _, v := range views {
		if v.ID != exceptID && strings.EqualFold(v.Name, name) {
			return true
		}
	}
	return false
}

func tableNotFoundError() error {
	return backendErrors.NewDomainError(backendErrors.CodeNotFound, "table not found", http.StatusNotFound, nil)
}

func viewNotFoundError() error {
	return backendErrors.NewDomainError(backendErrors.CodeNotFound, "view not found", http.StatusNotFound, nil)
}

func duplicateNameError(name string) error {
	return backendErrors.NewDomainError(
		backendErrors.CodeAlreadyExists,
		fmt.Sprintf("a view named %q already exists on this table", name),
		http.StatusConflict,
		nil,
	)
}

// ListTableViews returns the saved views on a table.
func (s *service) ListTableViews(ctx context.Context, tableID string, workspaceID string) ([]responses.TableViewResponse, error) {
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return nil, tableNotFoundError()
	}
	return responses.ToTableViewResponses(table.Views), nil
}

// CreateTableView saves a new named filter+sort configuration on a table, up to
// maxViewsPerTable. Views are stored on the table row itself, not as separate tables.
func (s *service) CreateTableView(ctx context.Context, tableID string, req *requests.CreateTableViewRequest, userID string) (*responses.TableViewResponse, error) {
	if err := validateViewFilter(req.AdvancedFilter); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	view := models.TableView{
		ID:              uuid.Must(uuid.NewV7()).String(),
		Name:            req.Name,
		AdvancedFilter:  models.JSONB(req.AdvancedFilter),
		SortBy:          req.SortBy,
		SortOrder:       normalizeSortOrder(req.SortBy, req.SortOrder),
		CreatedByUserID: &userID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err := s.mutateViews(ctx, tableID, req.WorkspaceID, func(views models.TableViewList) (models.TableViewList, error) {
		if len(views) >= maxViewsPerTable {
			return nil, backendErrors.NewDomainError(
				backendErrors.CodeQuotaExceeded,
				fmt.Sprintf("Table has reached the maximum limit of %d views.", maxViewsPerTable),
				http.StatusForbidden,
				nil,
			)
		}
		if nameTaken(views, req.Name, "") {
			return nil, duplicateNameError(req.Name)
		}
		return append(views, view), nil
	})
	if err != nil {
		return nil, err
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_id": tableID,
		"view_id":  view.ID,
		"user_id":  userID,
	}).Info("table view created")

	response := responses.ToTableViewResponse(view)
	return &response, nil
}

// UpdateTableView fully replaces a view (PUT semantics), preserving its id, createdAt
// and createdByUserId.
func (s *service) UpdateTableView(ctx context.Context, tableID string, viewID string, req *requests.UpdateTableViewRequest, userID string) (*responses.TableViewResponse, error) {
	if err := validateViewFilter(req.AdvancedFilter); err != nil {
		return nil, err
	}

	var updated models.TableView
	err := s.mutateViews(ctx, tableID, req.WorkspaceID, func(views models.TableViewList) (models.TableViewList, error) {
		index := -1
		for i, v := range views {
			if v.ID == viewID {
				index = i
				break
			}
		}
		if index == -1 {
			return nil, viewNotFoundError()
		}
		if nameTaken(views, req.Name, viewID) {
			return nil, duplicateNameError(req.Name)
		}

		existing := views[index]
		updated = models.TableView{
			ID:              existing.ID,
			Name:            req.Name,
			AdvancedFilter:  models.JSONB(req.AdvancedFilter),
			SortBy:          req.SortBy,
			SortOrder:       normalizeSortOrder(req.SortBy, req.SortOrder),
			CreatedByUserID: existing.CreatedByUserID,
			CreatedAt:       existing.CreatedAt,
			UpdatedAt:       time.Now().UTC(),
		}
		views[index] = updated
		return views, nil
	})
	if err != nil {
		return nil, err
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_id": tableID,
		"view_id":  viewID,
		"user_id":  userID,
	}).Info("table view updated")

	response := responses.ToTableViewResponse(updated)
	return &response, nil
}

// DeleteTableView removes a saved view, freeing a slot against maxViewsPerTable.
func (s *service) DeleteTableView(ctx context.Context, tableID string, viewID string, workspaceID string) error {
	err := s.mutateViews(ctx, tableID, workspaceID, func(views models.TableViewList) (models.TableViewList, error) {
		remaining := make(models.TableViewList, 0, len(views))
		for _, v := range views {
			if v.ID != viewID {
				remaining = append(remaining, v)
			}
		}
		if len(remaining) == len(views) {
			return nil, viewNotFoundError()
		}
		return remaining, nil
	})
	if err != nil {
		return err
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"table_id": tableID,
		"view_id":  viewID,
	}).Info("table view deleted")
	return nil
}

// cloneColumnsIntoTable clones the given source columns into targetTableID with fresh IDs,
// returning an old→new column ID map. Parent/waterfall linkage is reset so the cloned
// columns stand alone in the destination table.
func (s *service) cloneColumnsIntoTable(ctx context.Context, targetTableID string, sourceColumns []models.TableColumn) (map[string]string, error) {
	columnIDMap := make(map[string]string, len(sourceColumns))
	for i := range sourceColumns {
		srcCol := &sourceColumns[i]
		newColID := uuid.Must(uuid.NewV7()).String()
		columnIDMap[srcCol.ID] = newColID

		newCol := *srcCol
		newCol.ID = newColID
		newCol.TableInstanceID = targetTableID
		newCol.ParentColumnID = nil
		newCol.WaterfallGroupID = nil
		newCol.CreatedAt = time.Time{}
		newCol.UpdatedAt = time.Time{}

		if err := s.repo.CreateTableColumn(ctx, &newCol); err != nil {
			return nil, fmt.Errorf("failed to clone column '%s': %w", srcCol.DisplayName, err)
		}
	}
	return columnIDMap, nil
}

// copyColumnsFromSource resolves columnIDs against sourceTable, clones the matching columns
// into targetTableID, and (when copyData is true) copies the source row data for those
// columns. It returns the number of columns cloned and rows copied. No columns are
// pre-selected, so an unknown column ID is treated as an error.
func (s *service) copyColumnsFromSource(ctx context.Context, sourceTable *models.TableInstance, targetTableID, workspaceID string, columnIDs []string, copyData bool) (int, int, error) {
	colIDSet := make(map[string]bool, len(columnIDs))
	for _, id := range columnIDs {
		colIDSet[id] = true
	}
	selected := make([]models.TableColumn, 0, len(colIDSet))
	for _, col := range sourceTable.Columns {
		if colIDSet[col.ID] {
			selected = append(selected, col)
		}
	}
	if len(selected) != len(colIDSet) {
		return 0, 0, fmt.Errorf("one or more requested columns do not exist in the source table")
	}

	columnIDMap, err := s.cloneColumnsIntoTable(ctx, targetTableID, selected)
	if err != nil {
		return 0, 0, err
	}

	copiedRows := 0
	if copyData {
		rowIDs, _, err := s.repo.GetTableRowIDs(ctx, sourceTable.ID, workspaceID, -1)
		if err != nil {
			return 0, 0, fmt.Errorf("failed to load source rows: %w", err)
		}
		if len(rowIDs) > 0 {
			copiedRows, err = s.repo.CopyRowsAndCells(ctx, sourceTable.ID, targetTableID, rowIDs, columnIDMap)
			if err != nil {
				return 0, 0, fmt.Errorf("failed to copy rows and cells: %w", err)
			}
		}
	}
	return len(columnIDMap), copiedRows, nil
}

// CopyColumnsFromTable copies selected columns (and, by default, their row data) from a
// source table into a target table in the same workbook. It backs the guided table setup
// "Get data from existing table" option and supports two modes:
//
//   - Existing target: pass a non-empty targetTableID to copy into a table that already
//     exists (e.g. the empty table 2 created by the guided setup).
//   - New target: pass an empty targetTableID together with req.NewTableName to create a
//     brand-new table populated from the source in a single call.
func (s *service) CopyColumnsFromTable(ctx context.Context, targetTableID string, req *requests.CopyColumnsFromTableRequest, userID string) (*responses.TableResponse, error) {
	// 1. Load source table (validates workspace ownership)
	sourceTable, err := s.repo.GetTableByIDWithColumns(ctx, req.SourceTableID, req.WorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("source table not found: %w", err)
	}
	if sourceTable.WorkbookID != nil && *sourceTable.WorkbookID != "" && userID != "" {
		if err := s.requireWorkbookRoleIfRestricted(ctx, *sourceTable.WorkbookID, req.WorkspaceID, userID, models.WorkspaceRoleEditor); err != nil {
			return nil, err
		}
	}

	// 2. Resolve the target table — either an existing one or a freshly created one
	var targetTable *models.TableInstance
	createdNew := false
	if targetTableID != "" {
		// Existing-target mode
		targetTable, err = s.repo.GetTableByIDWithColumns(ctx, targetTableID, req.WorkspaceID)
		if err != nil {
			return nil, fmt.Errorf("target table not found: %w", err)
		}
		if req.SourceTableID == targetTableID {
			return nil, fmt.Errorf("source and target tables must be different")
		}
		if targetTable.WorkbookID == nil || sourceTable.WorkbookID == nil || *targetTable.WorkbookID != *sourceTable.WorkbookID {
			return nil, fmt.Errorf("source and target tables must belong to the same workbook")
		}
	} else {
		// New-target mode: create the table, then copy into it
		if req.NewTableName == nil || strings.TrimSpace(*req.NewTableName) == "" {
			return nil, fmt.Errorf("newTableName is required when creating a new table")
		}
		workbookID := req.WorkbookID
		if workbookID == nil {
			workbookID = sourceTable.WorkbookID
		}
		if workbookID != nil && (sourceTable.WorkbookID == nil || *workbookID != *sourceTable.WorkbookID) {
			return nil, fmt.Errorf("new table must belong to the same workbook as the source table")
		}
		targetTable = &models.TableInstance{
			WorkspaceID:     req.WorkspaceID,
			WorkbookID:      workbookID,
			Name:            strings.TrimSpace(*req.NewTableName),
			Description:     req.Description,
			IsActive:        true,
			CreatedByUserID: &userID,
			UpdatedByUserID: &userID,
		}
		if err := s.createTableWithQuota(ctx, targetTable); err != nil {
			return nil, fmt.Errorf("failed to create table: %w", err)
		}
		targetTableID = targetTable.ID
		createdNew = true
	}

	// 3. Resolve, clone the selected columns and (optionally) copy their row data
	copyData := req.CopyData == nil || *req.CopyData
	columnsCopied, copiedRows, err := s.copyColumnsFromSource(ctx, sourceTable, targetTableID, req.WorkspaceID, req.ColumnIDs, copyData)
	if err != nil {
		if createdNew {
			_, _ = s.repo.DeleteTable(ctx, targetTableID, req.WorkspaceID, true)
		}
		return nil, err
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"source_table_id": req.SourceTableID,
		"target_table_id": targetTableID,
		"created_new":     createdNew,
		"columns_copied":  columnsCopied,
		"rows_copied":     copiedRows,
		"workbook_id":     targetTable.WorkbookID,
		"user_id":         userID,
	}).Info("columns copied from existing table")

	// 4. Return the refreshed target table
	updated, err := s.repo.GetTableByIDWithColumns(ctx, targetTableID, req.WorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to load target table: %w", err)
	}
	if !createdNew {
		s.populateTableFlags(ctx, updated)
	}
	return responses.ToTableResponse(updated, ""), nil
}
