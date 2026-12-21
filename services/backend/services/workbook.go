package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// ==================== WORKBOOK CRUD ====================

func (s *service) CreateWorkbook(ctx context.Context, req *requests.CreateWorkbookRequest, userID string) (*responses.WorkbookResponse, error) {
	settings := models.JSONB{}
	if req.Settings != nil {
		for k, v := range req.Settings {
			settings[k] = v
		}
	}
	workbook := &models.Workbook{
		WorkspaceID:     req.WorkspaceID,
		Name:            req.Name,
		Description:     req.Description,
		Settings:        settings,
		IsActive:        true,
		CreatedByUserID: &userID,
		UpdatedByUserID: &userID,
	}
	var defaultTableID *string
	var defaultTableName string
	if err := s.withTableQuotaLock(ctx, req.WorkspaceID, func(txCtx context.Context) error {
		// Auto-append a numeric suffix when the name is already taken (e.g. "New Workbook 1"),
		// mirroring table creation. Inside the quota lock, so two concurrent creates with the
		// same name serialize instead of both picking it and one failing as a duplicate.
		req.Name = s.repo.GenerateUniqueWorkbookName(txCtx, req.WorkspaceID, req.Name)
		workbook.Name = req.Name
		if err := s.repo.CreateWorkbook(txCtx, workbook); err != nil {
			if isUniqueViolation(err) {
				conflict := errors.DuplicateWorkbook(req.Name)
				conflict.Cause = err
				return conflict
			}
			return fmt.Errorf("failed to create workbook: %w", err)
		}

		// Skip creating a default table when explicitly disabled by the caller.
		if !req.CreateDefaultTable {
			return nil
		}

		// Create a default table inside the workbook.
		tableName := strings.TrimSpace(req.TableName)
		if tableName == "" {
			tableName = "New Table"
		}
		defaultTable := &models.TableInstance{
			WorkspaceID:     req.WorkspaceID,
			WorkbookID:      &workbook.ID,
			Name:            tableName,
			IsActive:        true,
			CreatedByUserID: &userID,
			UpdatedByUserID: &userID,
		}
		if err := s.createTableRecord(txCtx, defaultTable); err != nil {
			return err
		}
		defaultTableID = &defaultTable.ID
		defaultTableName = defaultTable.Name
		return nil
	}); err != nil {
		return nil, err
	}

	if defaultTableID != nil && req.CreateDefaults {
		// Create a default column on the table (userID passed via context for any inline logic)
		colCtx := context.WithValue(ctx, contextkeys.UserID, userID)
		if _, err := s.CreateTableColumn(colCtx, *defaultTableID, req.WorkspaceID, &requests.CreateColumnRequest{
			DisplayName: "New Column",
			ColumnType:  "static",
			DataType:    "text",
		}); err != nil {
			s.logger.WithError(ctx, err).Warn("failed to create default column for workbook default table")
		}
		// Create a default row
		if _, err := s.AddRowsToTable(ctx, *defaultTableID, req.WorkspaceID, userID, requests.CreateTableRowRequest{Count: 1}, 1000000); err != nil {
			s.logger.WithError(ctx, err).Warn("failed to create default row for workbook default table")
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"workbook_id":  workbook.ID,
		"workspace_id": req.WorkspaceID,
		"user_id":      userID,
	}).Info("workbook created")
	tableCount := 0
	if defaultTableID != nil {
		tableCount = 1
	}
	var tables []responses.TableResponse
	if defaultTableID != nil {
		// The web app opens the new table from tables[0].id.
		tables = []responses.TableResponse{{ID: *defaultTableID, Name: defaultTableName, IsActive: true}}
	}
	resp := s.buildWorkbookResponse(workbook, tableCount, tables)
	resp.TableID = defaultTableID
	return resp, nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}

func (s *service) GetWorkbook(ctx context.Context, workbookID string, workspaceID string, userID string) (*responses.WorkbookResponse, error) {
	wb, err := s.repo.GetWorkbookByID(ctx, workbookID, workspaceID)
	if err != nil {
		return nil, err
	}
	tables, _ := s.repo.GetTablesInWorkbook(ctx, workbookID)
	resp := s.buildWorkbookResponse(wb, len(tables), nil)
	if userID != "" {
		isFavorite, err := s.repo.CheckIsFavorite(ctx, userID, workspaceID, models.FavoriteItemTypeWorkbook, workbookID)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("failed to check workbook favorite status")
		} else {
			resp.IsFavorite = isFavorite
		}
	}
	return resp, nil
}

func (s *service) GetWorkbookWithTables(ctx context.Context, workbookID string, workspaceID string, userID string) (*responses.WorkbookResponse, error) {
	wb, err := s.repo.GetWorkbookWithTables(ctx, workbookID, workspaceID)
	if err != nil {
		return nil, err
	}

	tableIDs := make([]string, 0, len(wb.Tables))
	for i := range wb.Tables {
		tableIDs = append(tableIDs, wb.Tables[i].ID)
	}

	// Batch-fetch row/column counts, scheduler status, webhook status, and favorites in parallel.
	// All failures are non-fatal: we warn and fall back to zero/false defaults so the workbook
	// response is always returned even when enrichment queries are slow or unavailable.
	var (
		countData        map[string]map[string]int
		schedulerStatus  map[string]bool
		webhookStatus    map[string]bool
		tableFavoriteMap map[string]bool
		credits          tableCreditTotals
	)

	if len(tableIDs) > 0 {
		var wg sync.WaitGroup
		goroutineCount := 3
		if userID != "" {
			goroutineCount = 4
		}
		wg.Add(goroutineCount)

		go func() {
			defer wg.Done()
			var e error
			countData, e = s.repo.GetTableRowAndColumnCountsByTableIDs(ctx, tableIDs)
			if e != nil {
				s.logger.WithError(ctx, e).Warn("failed to batch get row/column counts for workbook tables")
				countData = make(map[string]map[string]int)
			}
		}()

		go func() {
			defer wg.Done()
			var e error
			schedulerStatus, e = s.repo.GetSchedulerStatusByTableIDs(ctx, tableIDs)
			if e != nil {
				s.logger.WithError(ctx, e).Warn("failed to batch check scheduler status for workbook tables")
				schedulerStatus = make(map[string]bool)
			}
		}()

		go func() {
			defer wg.Done()
			var e error
			webhookStatus, e = s.repo.GetWebhookStatusByTableIDs(ctx, tableIDs)
			if e != nil {
				s.logger.WithError(ctx, e).Warn("failed to batch check webhook status for workbook tables")
				webhookStatus = make(map[string]bool)
			}
		}()

		if userID != "" {
			go func() {
				defer wg.Done()
				var e error
				tableFavoriteMap, e = s.repo.GetFavoritesByItemIDs(ctx, userID, workspaceID, models.FavoriteItemTypeTableInstance, tableIDs)
				if e != nil {
					s.logger.WithError(ctx, e).Warn("failed to batch check favorite status for workbook tables")
					tableFavoriteMap = make(map[string]bool)
				}
			}()
		}

		wg.Wait()
	}

	tableResps := make([]responses.TableResponse, 0, len(wb.Tables))
	for i := range wb.Tables {
		r := responses.ToTableResponse(&wb.Tables[i], "")
		if r == nil {
			continue
		}
		responses.RedactTableHTTPHeaders(r) // listing is open to viewers
		if r.WorkbookName == "" {
			r.WorkbookName = wb.Name
		}
		r.TotalCreditConsumed = credits.credits(r.ID)
		r.HasScheduler = schedulerStatus[r.ID]
		r.HasWebhook = webhookStatus[r.ID]
		if counts, ok := countData[r.ID]; ok {
			r.RowCount = counts["rows"]
			r.ColumnCount = counts["columns"]
		}
		if tableFavoriteMap != nil {
			r.IsFavorite = tableFavoriteMap[r.ID]
		}
		tableResps = append(tableResps, *r)
	}

	resp := s.buildWorkbookResponse(wb, len(wb.Tables), tableResps)

	if userID != "" {
		isFavorite, err := s.repo.CheckIsFavorite(ctx, userID, workspaceID, models.FavoriteItemTypeWorkbook, workbookID)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("failed to check workbook favorite status")
		} else {
			resp.IsFavorite = isFavorite
		}
	}

	return resp, nil
}

func (s *service) GetWorkspaceWorkbooks(ctx context.Context, workspaceID string, userID string, page int, limit int, search string, sortBy string, sortOrder string, isFavorite *bool) (*responses.WorkbookListResponse, error) {
	// Handle isFavorite filter: pre-fetch favorite IDs and pass as allow-list to repo
	var favoriteIDs []string
	if isFavorite != nil && *isFavorite {
		if userID == "" {
			return nil, fmt.Errorf("userID is required when filtering by favorites")
		}
		var err error
		favoriteIDs, err = s.repo.GetFavoriteItemIDs(ctx, userID, workspaceID, models.FavoriteItemTypeWorkbook)
		if err != nil {
			return nil, fmt.Errorf("failed to get favorite workbook IDs: %w", err)
		}
		if len(favoriteIDs) == 0 {
			return &responses.WorkbookListResponse{
				Workbooks: []responses.WorkbookResponse{},
				Total:     0,
				Page:      page,
				Limit:     limit,
			}, nil
		}
	}

	workbooks, total, err := s.repo.GetWorkspaceWorkbooks(ctx, workspaceID, page, limit, search, sortBy, sortOrder, favoriteIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to list workbooks: %w", err)
	}

	if userID != "" && len(workbooks) > 0 {
		filtered := make([]models.Workbook, 0, len(workbooks))
		accessCache := make(map[string]bool, len(workbooks))
		for i := range workbooks {
			if s.canAccessWorkbookInList(ctx, workbooks[i].ID, workspaceID, userID, accessCache) {
				filtered = append(filtered, workbooks[i])
			}
		}
		if removed := int64(len(workbooks) - len(filtered)); removed > 0 {
			total -= removed
			if total < 0 {
				total = 0
			}
		}
		workbooks = filtered
	}

	// Batch-fetch favorite status and table counts for all workbooks
	var (
		favoriteMap   map[string]bool
		tableCountMap map[string]int
	)
	if len(workbooks) > 0 {
		workbookIDs := make([]string, 0, len(workbooks))
		for i := range workbooks {
			workbookIDs = append(workbookIDs, workbooks[i].ID)
		}

		tableCountMap, err = s.repo.GetTableCountsByWorkbookIDs(ctx, workbookIDs)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("failed to batch count tables for workbooks")
			tableCountMap = make(map[string]int)
		}

		if userID != "" {
			favoriteMap, err = s.repo.GetFavoritesByItemIDs(ctx, userID, workspaceID, models.FavoriteItemTypeWorkbook, workbookIDs)
			if err != nil {
				s.logger.WithError(ctx, err).Warn("failed to batch check favorite status for workbooks")
				favoriteMap = make(map[string]bool)
			}
		}
	}

	items := make([]responses.WorkbookResponse, 0, len(workbooks))
	for i := range workbooks {
		resp := s.buildWorkbookResponse(&workbooks[i], tableCountMap[workbooks[i].ID], nil)
		if favoriteMap != nil {
			resp.IsFavorite = favoriteMap[workbooks[i].ID]
		}
		items = append(items, *resp)
	}
	return &responses.WorkbookListResponse{
		Workbooks: items,
		Total:     int(total),
		Page:      page,
		Limit:     limit,
	}, nil
}

func (s *service) UpdateWorkbook(ctx context.Context, workbookID string, workspaceID string, req *requests.UpdateWorkbookRequest, userID string) (*responses.WorkbookResponse, error) {
	updates := map[string]interface{}{"updatedByUserId": userID}
	if req.Name != nil {
		exists, err := s.repo.WorkbookNameExists(ctx, workspaceID, *req.Name, workbookID)
		if err != nil {
			return nil, fmt.Errorf("failed to check workbook name: %w", err)
		}
		if exists {
			return nil, errors.DuplicateWorkbook(*req.Name)
		}
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Settings != nil {
		updates["settings"] = req.Settings
	}
	if req.IsActive != nil {
		updates["isActive"] = *req.IsActive
	}
	wb, err := s.repo.UpdateWorkbook(ctx, workbookID, workspaceID, updates)
	if err != nil {
		return nil, err
	}
	tables, _ := s.repo.GetTablesInWorkbook(ctx, workbookID)
	return s.buildWorkbookResponse(wb, len(tables), nil), nil
}

func (s *service) BulkDeleteWorkbooks(ctx context.Context, workbookIDs []string, workspaceID string) error {
	if len(workbookIDs) == 0 {
		return nil
	}

	// Deduplicate IDs so a repeat doesn't skew the ownership count check below.
	seen := make(map[string]struct{}, len(workbookIDs))
	uniqueIDs := make([]string, 0, len(workbookIDs))
	for _, id := range workbookIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}

	// Validate every workbook exists in the workspace with a single batched query.
	workbooks, err := s.repo.GetWorkbooksByIDs(ctx, uniqueIDs, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to fetch workbooks: %w", err)
	}
	if len(workbooks) != len(uniqueIDs) {
		found := make(map[string]struct{}, len(workbooks))
		for _, wb := range workbooks {
			found[wb.ID] = struct{}{}
		}
		missing := make([]string, 0, len(uniqueIDs)-len(workbooks))
		for _, id := range uniqueIDs {
			if _, ok := found[id]; !ok {
				missing = append(missing, id)
			}
		}
		return errors.NewNotFoundError(fmt.Sprintf("workbooks not found in workspace: %s", strings.Join(missing, ", ")))
	}

	// List the tables now: once the workbooks are deleted their tables are no longer returned.
	tableIDs := make([]string, 0)
	for _, id := range uniqueIDs {
		tables, err := s.repo.GetTablesInWorkbook(ctx, id)
		if err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"workbook_id": id}).Error("Failed to list tables for webhook cleanup")
			continue
		}
		for _, t := range tables {
			tableIDs = append(tableIDs, t.ID)
		}
	}

	// Delete all workbooks and their tables with set-based statements in one transaction.
	cancelled, err := s.repo.BulkDeleteWorkbooks(ctx, uniqueIDs, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to bulk delete workbooks: %w", err)
	}
	s.publishJobCancellations(ctx, cancelled)
	// Only after the delete succeeds, or a failed delete would leave live tables with no webhooks.
	for _, tableID := range tableIDs {
		if err := s.deleteTableWebhooks(ctx, workspaceID, tableID); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"table_id": tableID}).Error("Failed to delete table webhooks")
		}
	}
	return nil
}

func (s *service) ReorderWorkbookTables(ctx context.Context, workbookID string, workspaceID string, req *requests.ReorderWorkbookTablesRequest) error {
	if _, err := s.repo.GetWorkbookByID(ctx, workbookID, workspaceID); err != nil {
		return err
	}
	return s.repo.ReorderWorkbookTables(ctx, workbookID, req.TableOrders)
}

// ==================== WORKBOOK GRAPH ====================

func (s *service) GetWorkbookGraph(ctx context.Context, workbookID string, workspaceID string) (*responses.WorkbookGraphResponse, error) {
	if _, err := s.repo.GetWorkbookByID(ctx, workbookID, workspaceID); err != nil {
		return nil, err
	}

	tables, err := s.repo.GetTablesInWorkbook(ctx, workbookID)
	if err != nil {
		return nil, fmt.Errorf("failed to load workbook tables: %w", err)
	}

	// Build colID → displayName lookup across all tables for edge naming
	colNames := make(map[string]string)

	nodes := make([]responses.GraphNode, 0, len(tables))
	for _, t := range tables {
		rowCount, _ := s.repo.CountTableRows(ctx, t.ID)
		cols, _ := s.repo.GetAllTableColumns(ctx, t.ID, workspaceID, nil)
		for _, c := range cols {
			colNames[c.ID] = c.DisplayName
		}
		nodes = append(nodes, responses.GraphNode{
			ID:          t.ID,
			Name:        t.Name,
			ColumnCount: len(cols),
			RowCount:    rowCount,
		})
	}

	var edges []responses.GraphEdge
	for _, table := range tables {
		cols, _ := s.repo.GetAllTableColumns(ctx, table.ID, workspaceID, nil)

		for _, col := range cols {
			// Cross-table INPUT edges from all config types
			for _, cfg := range []interface{}{col.ProcessorConfig, col.DatasourceConfig, col.DerivedConfig} {
				edges = append(edges, extractInputEdges(table.ID, col.ID, col.DisplayName, cfg, colNames)...)
			}
			// Cross-table OUTPUT edges
			for _, cfg := range []interface{}{col.ProcessorConfig, col.DatasourceConfig} {
				edges = append(edges, extractOutputEdges(table.ID, col.ID, col.DisplayName, cfg, colNames)...)
			}
		}
	}

	return &responses.WorkbookGraphResponse{
		WorkbookID: workbookID,
		Nodes:      nodes,
		Edges:      edges,
	}, nil
}

// extractInputEdges scans a column config's input_mapping for cross-table references
func extractInputEdges(tableID, colID, colName string, config interface{}, colNames map[string]string) []responses.GraphEdge {
	cfgMap := toConfigMap(config)
	if cfgMap == nil {
		return nil
	}
	inputMapping, _ := cfgMap["input_mapping"].(map[string]interface{})
	if len(inputMapping) == 0 {
		return nil
	}
	var edges []responses.GraphEdge
	for fieldName, val := range inputMapping {
		refMap, ok := val.(map[string]interface{})
		if !ok {
			continue
		}
		refTableID, _ := refMap["tableInstanceId"].(string)
		refColID, _ := refMap["columnId"].(string)
		if refTableID == "" {
			continue
		}
		edges = append(edges, responses.GraphEdge{
			Type:           "cross_table_input",
			FromTableID:    tableID,
			ToTableID:      refTableID,
			FromColumnID:   colID,
			FromColumnName: colName,
			ToColumnID:     refColID,
			ToColumnName:   colNames[refColID],
			FieldName:      fieldName,
		})
	}
	return edges
}

// extractOutputEdges scans a column config's output_mapping for cross-table write references
func extractOutputEdges(tableID, colID, colName string, config interface{}, colNames map[string]string) []responses.GraphEdge {
	cfgMap := toConfigMap(config)
	if cfgMap == nil {
		return nil
	}
	outputMapping, _ := cfgMap["output_mapping"].(map[string]interface{})
	if len(outputMapping) == 0 {
		return nil
	}
	var edges []responses.GraphEdge
	for fieldName, val := range outputMapping {
		refMap, ok := val.(map[string]interface{})
		if !ok {
			continue
		}
		refTableID, _ := refMap["tableInstanceId"].(string)
		refColID, _ := refMap["columnId"].(string)
		if refTableID == "" {
			continue
		}
		edges = append(edges, responses.GraphEdge{
			Type:           "cross_table_output",
			FromTableID:    tableID,
			ToTableID:      refTableID,
			FromColumnID:   colID,
			FromColumnName: colName,
			ToColumnID:     refColID,
			ToColumnName:   colNames[refColID],
			FieldName:      fieldName,
		})
	}
	return edges
}

// toConfigMap converts a JSONB config field (interface{} or []byte) to a plain map
func toConfigMap(v interface{}) map[string]interface{} {
	if v == nil {
		return nil
	}
	switch m := v.(type) {
	case map[string]interface{}:
		return m
	case []byte:
		var out map[string]interface{}
		if err := json.Unmarshal(m, &out); err == nil {
			return out
		}
	}
	return nil
}

// buildWorkbookResponse constructs a WorkbookResponse from a Workbook model
func (s *service) buildWorkbookResponse(wb *models.Workbook, tableCount int, tables []responses.TableResponse) *responses.WorkbookResponse {
	resp := &responses.WorkbookResponse{
		ID:          wb.ID,
		WorkspaceID: wb.WorkspaceID,
		Name:        wb.Name,
		Description: wb.Description,
		Settings:    wb.Settings,
		IsActive:    wb.IsActive,
		TableCount:  tableCount,
		CreatedAt:   wb.CreatedAt,
		UpdatedAt:   wb.UpdatedAt,
	}
	if len(tables) > 0 {
		resp.Tables = tables
	}
	if wb.CreatedBy != nil {
		resp.CreatedBy = &responses.UserResponse{
			ID:        wb.CreatedBy.ID,
			FirstName: wb.CreatedBy.FirstName,
			LastName:  wb.CreatedBy.LastName,
			Email:     wb.CreatedBy.Email,
			AvatarUrl: wb.CreatedBy.AvatarUrl,
		}
	}
	if wb.UpdatedBy != nil {
		resp.UpdatedBy = &responses.UserResponse{
			ID:        wb.UpdatedBy.ID,
			FirstName: wb.UpdatedBy.FirstName,
			LastName:  wb.UpdatedBy.LastName,
			Email:     wb.UpdatedBy.Email,
			AvatarUrl: wb.UpdatedBy.AvatarUrl,
		}
	}
	return resp
}
