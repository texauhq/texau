package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// canonicalWaterfallRunSettings puts a waterfall group's runSettings (copied into the
// provider columns' run_settings) in canonical key spelling; colliding keys are rejected.
func canonicalWaterfallRunSettings(rs map[string]interface{}) (map[string]interface{}, error) {
	out, err := columncfg.CanonicalizeRunSettings(rs)
	if err != nil {
		return nil, backenderr.NewValidationError("runSettings: "+err.Error(), nil)
	}
	return out, nil
}

// isWaterfallTemplateVisibleToWorkspace reports whether a waterfall template may be accessed from workspaceID.
func isWaterfallTemplateVisibleToWorkspace(template *models.WaterfallTemplate, workspaceID string) bool {
	if template == nil {
		return false
	}
	if template.IsPublic || template.IsSystemTemplate {
		return true
	}
	return workspaceID != "" && template.WorkspaceID != nil && *template.WorkspaceID == workspaceID
}

// ==================== WATERFALL TEMPLATE OPERATIONS ====================

// GetWaterfallTemplates retrieves all waterfall templates with filtering and pagination
func (s *service) GetWaterfallTemplates(ctx context.Context, userID string, req *requests.GetWaterfallTemplatesRequest) (*responses.GetWaterfallTemplatesResponse, error) {
	// Build filters
	filters := make(map[string]interface{})
	if req.Search != "" {
		filters["search"] = req.Search
	}
	if len(req.Tags) > 0 {
		filters["tags"] = req.Tags
	}
	if req.Category != "" {
		filters["category"] = req.Category
	}
	if req.OrganizationID != "" {
		filters["organizationId"] = req.OrganizationID
	}
	if req.IsSystemTemplate != nil {
		filters["isSystemTemplate"] = *req.IsSystemTemplate
	}
	if req.IsPublic != nil {
		filters["isPublic"] = *req.IsPublic
	}
	if req.IsFeatured != nil {
		filters["isFeatured"] = *req.IsFeatured
	}
	if req.IsActive != nil {
		filters["isActive"] = *req.IsActive
	}
	if req.IsPremium != nil {
		filters["isPremium"] = *req.IsPremium
	}

	// Validate sortBy field
	validSortFields := map[string]bool{
		"name":         true,
		"createdAt":    true,
		"updatedAt":    true,
		"usageCount":   true,
		"templateName": true,
		"category":     true,
	}
	if !validSortFields[req.SortBy] {
		req.SortBy = "createdAt"
	}

	// Validate sortOrder
	req.SortOrder = strings.ToLower(req.SortOrder)
	if req.SortOrder != "asc" && req.SortOrder != "desc" {
		req.SortOrder = "desc"
	}

	// Calculate skip from page
	skip := (req.Page - 1) * req.Limit

	templates, total, err := s.repo.GetWaterfallTemplates(ctx, filters, req.Limit, skip, req.SortBy, req.SortOrder)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get waterfall templates")
		return nil, fmt.Errorf("failed to get waterfall templates: %w", err)
	}

	// Enforce tenant visibility: only return public, system, or caller-workspace templates
	workspaceID, _ := ctx.Value(contextkeys.WorkspaceID).(string)
	visibleTemplates := make([]models.WaterfallTemplate, 0, len(templates))
	filteredOut := 0
	for _, tmpl := range templates {
		if isWaterfallTemplateVisibleToWorkspace(&tmpl, workspaceID) {
			visibleTemplates = append(visibleTemplates, tmpl)
		} else {
			filteredOut++
		}
	}
	templates = visibleTemplates
	if filteredOut > 0 {
		total -= filteredOut
		if total < len(templates) {
			total = len(templates)
		}
	}

	// Collect all action IDs from all templates
	allActionIDs := make([]string, 0)
	actionIDMap := make(map[string]bool)
	for _, tmpl := range templates {
		for _, actionID := range tmpl.ActionSequence {
			if !actionIDMap[actionID] {
				actionIDMap[actionID] = true
				allActionIDs = append(allActionIDs, actionID)
			}
		}
	}

	// Fetch all actions in a single query
	actionsMap := make(map[string]*models.ActionRegistry)
	if len(allActionIDs) > 0 {
		actions, err := s.repo.GetActionsByIDs(ctx, allActionIDs)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get actions by IDs")
			// Continue without action details
		} else {
			for i := range actions {
				actionsMap[actions[i].ID] = &actions[i]
			}
		}
	}

	// Convert to response format with action details
	templateResponses := make([]responses.WaterfallTemplateResponse, len(templates))
	for i, tmpl := range templates {
		// Get actions for this specific template
		templateActions := make([]models.ActionRegistry, 0)
		for _, actionID := range tmpl.ActionSequence {
			if action, exists := actionsMap[actionID]; exists {
				templateActions = append(templateActions, *action)
			}
		}
		templateResponses[i] = *responses.ToWaterfallTemplateResponseWithActions(&tmpl, templateActions)
	}

	// Calculate total pages
	totalPages := total / req.Limit
	if total%req.Limit > 0 {
		totalPages++
	}

	return &responses.GetWaterfallTemplatesResponse{
		Data: templateResponses,
		Pagination: responses.PaginationMeta{
			Total:      total,
			Page:       req.Page,
			Limit:      req.Limit,
			TotalPages: totalPages,
		},
	}, nil
}

// GetWaterfallTemplateByID retrieves a single waterfall template by ID
func (s *service) GetWaterfallTemplateByID(ctx context.Context, userID string, templateID string) (*responses.WaterfallTemplateResponse, error) {
	template, err := s.repo.GetWaterfallTemplateByID(ctx, templateID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get waterfall template by ID")
		return nil, fmt.Errorf("failed to get waterfall template: %w", err)
	}

	workspaceID, _ := ctx.Value(contextkeys.WorkspaceID).(string)
	if !isWaterfallTemplateVisibleToWorkspace(template, workspaceID) {
		return nil, backenderr.NewNotFoundError("waterfall template not found")
	}

	// Fetch action details for the action sequence
	var actions []models.ActionRegistry
	if len(template.ActionSequence) > 0 {
		actions, err = s.repo.GetActionsByIDs(ctx, template.ActionSequence)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get actions by IDs")
			// Continue without action details rather than failing the entire request
		}
	}

	response := responses.ToWaterfallTemplateResponseWithActions(template, actions)
	return response, nil
}

// ==================== WATERFALL GROUP OPERATIONS ====================

// CreateWaterfallGroup creates a new waterfall group with associated columns
func (s *service) CreateWaterfallGroup(ctx context.Context, tableID string, workspaceID string, req *requests.CreateWaterfallGroupRequest) (*responses.WaterfallGroupResponse, error) {
	// Verify table exists and belongs to workspace
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, fmt.Errorf("table not found")
	}

	if err := s.requireWaterfallAccountsInWorkspace(ctx, workspaceID, req.WaterFallActionSequences); err != nil {
		return nil, err
	}
	if err := s.refusePerRecordProviders(ctx, waterfallActionIDs(req.WaterFallActionSequences)...); err != nil {
		return nil, err
	}
	if err := s.refuseEmailFinderOutsideWorkEmailWaterfall(req.WaterFallActionSequences); err != nil {
		return nil, err
	}

	rs, err := canonicalWaterfallRunSettings(req.RunSettings)
	if err != nil {
		return nil, err
	}
	req.RunSettings = rs

	// The aggregated input mapping is copied into each provider column's input_mapping.
	if err := s.validateCrossTableRefsInMapping(ctx, tableID, "aggregatedInputMapping", req.AggregatedInputMapping); err != nil {
		return nil, err
	}

	// Get total columns for ordering
	totalColumns, err := s.repo.GetMaxColumnOrder(ctx, tableID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get max column order")
		return nil, fmt.Errorf("failed to get column order: %w", err)
	}

	var groupResponse *responses.WaterfallGroupResponse
	// Extract input column IDs and names from input_mapping for WaterfallGroup
	var aggregatedRequiredInputColumnIDs []string
	var aggregatedRequiredInputColumnNames []string
	if req.AggregatedInputMapping != nil {
		for key, value := range req.AggregatedInputMapping {
			if columnID, ok := value.(string); ok {
				aggregatedRequiredInputColumnIDs = append(aggregatedRequiredInputColumnIDs, columnID)
				// Try to get column name from column mapping
				if table.ColumnMapping != nil {
					if entry, exists := table.ColumnMapping[columnID]; exists {
						// Handle both string and map formats for column mapping entries
						var columnName string
						switch v := entry.(type) {
						case string:
							columnName = v
						case map[string]interface{}:
							if name, ok := v["key"].(string); ok {
								columnName = name
							}
						}
						if columnName != "" {
							aggregatedRequiredInputColumnNames = append(aggregatedRequiredInputColumnNames, columnName)
						} else {
							aggregatedRequiredInputColumnNames = append(aggregatedRequiredInputColumnNames, key)
						}
					} else {
						aggregatedRequiredInputColumnNames = append(aggregatedRequiredInputColumnNames, key)
					}
				} else {
					aggregatedRequiredInputColumnNames = append(aggregatedRequiredInputColumnNames, key)
				}
			}
		}
	}

	// Execute transaction
	err = s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		// Calculate maximum credits across all actions in the waterfall
		maxCredits := 0
		for _, actionSeq := range req.WaterFallActionSequences {
			credits, err := s.getActionBasicCredits(txCtx, actionSeq.ActionID)
			if err != nil {
				s.logger.WithError(ctx, err).WithField("actionId", actionSeq.ActionID).
					Warn("Failed to get action credits, using 0")
				credits = 0
			}
			if credits > maxCredits {
				maxCredits = credits
			}
		}

		// Update table's credit cost estimate with the maximum action credits
		if maxCredits > 0 {
			if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, map[string]interface{}{
				"creditCostEstimate": table.CreditCostEstimate + maxCredits,
			}); err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to update table credit cost estimate")
			}
		}

		// Create waterfall group
		group := &models.WaterfallGroup{
			TableInstanceID:                    &tableID,
			Name:                               req.Name,
			Description:                        req.Description,
			AggregatedRequiredInputColumnIDs:   aggregatedRequiredInputColumnIDs,
			AggregatedRequiredInputColumnNames: aggregatedRequiredInputColumnNames,
			AggregatedInputMapping:             mustMarshalJSON(req.AggregatedInputMapping),
			RunSettings:                        models.JSONB(req.RunSettings),
			CreditCostEstimate:                 maxCredits,
		}

		if err := s.repo.CreateWaterfallGroup(txCtx, group); err != nil {
			return fmt.Errorf("failed to create waterfall group: %w", err)
		}

		// Create processor columns for each action in the sequence
		processorColumns := make([]*models.TableColumn, 0, len(req.WaterFallActionSequences))
		derivedConfig := make([]map[string]interface{}, 0, len(req.WaterFallActionSequences))
		parentColumnID := uuid.Must(uuid.NewV7()).String()
		for _, actionSeq := range req.WaterFallActionSequences {
			// Get account ID for this action
			// Use actionSeq.AccountID if provided, otherwise auto-assign based on Texau-provided packages
			accountID := actionSeq.AccountID

			action, err := s.repo.GetActionByID(txCtx, actionSeq.ActionID)
			if err != nil {
				return fmt.Errorf("failed to fetch action '%s': %w", actionSeq.ActionID, err)
			}
			if action == nil {
				return fmt.Errorf("action with ID '%s' not found", actionSeq.ActionID)
			}
			// Auto-assign account ID if not provided
			if accountID == nil {
				// Handle Texau-provided packages (auto-assign accountID)
				if action.PackageID != nil {
					var pkg *models.ActionPackage
					if action.Package != nil {
						pkg = action.Package
					} else {
						pkg, err = s.repo.GetPackageByID(txCtx, *action.PackageID)
						if err != nil {
							return fmt.Errorf("failed to get package: %w", err)
						}
					}

					if pkg.IsTexauProvided && s.texauProvidersFor(ctx, workspaceID) {
						texauAccountID, err := s.texauAccountFor(txCtx, pkg, *action.PackageID)
						if err != nil {
							return err
						}
						accountID = &texauAccountID
					}
				}
			}

			// Build processor config with run_settings
			processorConfig := map[string]interface{}{
				"action_id":         actionSeq.ActionID,
				"action_output_key": actionSeq.ActionOutKey,
			}

			// Add input_mapping if available
			if req.AggregatedInputMapping != nil {
				processorConfig["input_mapping"] = req.AggregatedInputMapping
			}

			// Extract column IDs from AggregatedInputMapping for depends_on
			// The values in AggregatedInputMapping are already column IDs (UUIDs)
			var dependsOnColumnIDs []string
			if req.AggregatedInputMapping != nil {
				for _, value := range req.AggregatedInputMapping {
					if columnID, ok := value.(string); ok {
						dependsOnColumnIDs = append(dependsOnColumnIDs, columnID)
					}
				}
			}

			// Extract run_conditions if provided in request
			runConditions := map[string]interface{}(nil)
			if req.RunSettings != nil {
				if rc, ok := req.RunSettings["run_conditions"].(map[string]interface{}); ok {
					runConditions = rc
				}
			}

			// Add run_settings with depends_on populated from input_mapping
			processorConfig["run_settings"] = map[string]interface{}{
				"depends_on":      dependsOnColumnIDs,
				"auto_trigger":    false,
				"run_conditions":  runConditions,
				"trigger_columns": []string{},
			}

			column := &models.TableColumn{
				TableInstanceID: tableID,
				ColumnName:      fmt.Sprintf("%s_%s", req.Name, action.ActionKey),
				DisplayName:     fmt.Sprintf("%s (%s)", req.Name, action.ActionKey),
				ColumnType:      "processor",
				// ParentColumnID:   &parentColumnID,
				DataType:         actionSeq.AttributeType,
				WaterfallGroupID: &group.ID,
				ColumnOrder:      totalColumns + actionSeq.SequenceOrder,
				ActionID:         &actionSeq.ActionID,
				AccountID:        accountID,
				ProcessorConfig:  processorConfig,
			}

			if err := s.repo.CreateTableColumn(txCtx, column); err != nil {
				return fmt.Errorf("failed to create processor column: %w", err)
			}

			processorColumns = append(processorColumns, column)
		}

		var formulaParts []string
		for _, provider := range processorColumns {
			formulaParts = append(formulaParts, fmt.Sprintf("{{%s}}", provider.ID))
		}
		formula := fmt.Sprintf("COALESCE(%s)", strings.Join(formulaParts, ", "))

		// Build derived config formula
		derivedConfig = append(derivedConfig, map[string]interface{}{
			// "formula": fmt.Sprintf("({{%s}} && {{%s}}?.%s)", column.ID, column.ID, actionSeq.actionOutKey),
			"formula": formula,
		})
		// Create final derived output column
		finalColumn := &models.TableColumn{
			ID:               parentColumnID,
			TableInstanceID:  tableID,
			ColumnName:       fmt.Sprintf("%s_final_output", req.Name),
			DisplayName:      req.Name,
			ColumnType:       "derived",
			DataType:         "text",
			WaterfallGroupID: &group.ID,
			ColumnOrder:      totalColumns + len(req.WaterFallActionSequences) + 1,
			DerivedConfig:    derivedConfig,
		}

		if err := s.repo.CreateTableColumn(txCtx, finalColumn); err != nil {
			return fmt.Errorf("failed to create final derived column: %w", err)
		}

		// Fetch the created group with columns
		createdGroup, err := s.repo.GetWaterfallGroupByID(txCtx, group.ID)
		if err != nil {
			return fmt.Errorf("failed to fetch created waterfall group: %w", err)
		}

		groupResponse = responses.ToWaterfallGroupResponse(createdGroup)
		return nil
	})

	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create waterfall group")
		return nil, err
	}

	// Update table status
	table.IsActive = true
	if err := s.repo.UpdateTable(ctx, tableID, workspaceID, map[string]interface{}{
		"isActive": true,
	}); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to update table active status")
	}

	return groupResponse, nil
}

// GetWaterfallGroupByID retrieves a single waterfall group by ID
func (s *service) GetWaterfallGroupByID(ctx context.Context, tableID string, workspaceID string, groupID string) (*responses.WaterfallGroupResponse, error) {
	// Verify table exists and belongs to workspace
	_, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, fmt.Errorf("table not found")
	}

	group, err := s.repo.GetWaterfallGroupByID(ctx, groupID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get waterfall group")
		return nil, fmt.Errorf("failed to get waterfall group: %w", err)
	}

	// Verify group belongs to the specified table
	if group.TableInstanceID == nil || *group.TableInstanceID != tableID {
		return nil, fmt.Errorf("waterfall group not found in specified table")
	}

	// Extract action IDs from processor columns (already sorted by columnOrder)
	var actionIDs []string
	for _, col := range group.TableColumns {
		if col.ColumnType == "processor" && col.ActionID != nil {
			actionIDs = append(actionIDs, *col.ActionID)
		}
	}

	// Fetch action details for the action sequence
	var actions []models.ActionRegistry
	if len(actionIDs) > 0 {
		actions, err = s.repo.GetActionsByIDs(ctx, actionIDs)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get actions by IDs")
			// Continue without action details rather than failing the entire request
		}
	}

	response := responses.ToWaterfallGroupResponseWithActions(group, actions)
	response.TemplateAggregatedInputMapping = s.getTemplateAggregatedInputMapping(ctx, group.TableColumns)

	return response, nil
}

// getTemplateAggregatedInputMapping returns the template's aggregatedInputMapping for
// a waterfall group when provider columns contain a waterfall_template_id reference.
func (s *service) getTemplateAggregatedInputMapping(ctx context.Context, columns []models.TableColumn) interface{} {
	for _, col := range columns {
		if col.ColumnType != "processor" || col.ProcessorConfig == nil {
			continue
		}

		processorConfig, err := s.parseJSONBToMap(col.ProcessorConfig)
		if err != nil {
			s.logger.WithError(ctx, err).WithField("columnId", col.ID).
				Warn("Failed to parse processorConfig while finding waterfall template")
			continue
		}

		templateID, ok := processorConfig["waterfall_template_id"].(string)
		if !ok || templateID == "" {
			continue
		}

		template, templateErr := s.repo.GetWaterfallTemplate(ctx, templateID)
		if templateErr != nil {
			s.logger.WithError(ctx, templateErr).WithField("templateId", templateID).
				Warn("Failed to fetch waterfall template for aggregatedInputMapping")
			return nil
		}
		if template == nil || len(template.AggregatedInputMapping) == 0 {
			return nil
		}

		var templateMapping interface{}
		if err := json.Unmarshal(template.AggregatedInputMapping, &templateMapping); err != nil {
			s.logger.WithError(ctx, err).WithField("templateId", templateID).
				Warn("Failed to parse template aggregatedInputMapping")
			return nil
		}

		return templateMapping
	}

	return nil
}

// UpdateWaterfallGroup updates an existing waterfall group
func (s *service) UpdateWaterfallGroup(ctx context.Context, tableID string, workspaceID string, groupID string, req *requests.UpdateWaterfallGroupRequest) (*responses.WaterfallGroupResponse, error) {
	// Verify table exists and belongs to workspace
	_, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, fmt.Errorf("table not found")
	}

	if err := s.requireWaterfallAccountsInWorkspace(ctx, workspaceID, req.WaterFallActionSequences); err != nil {
		return nil, err
	}
	if err := s.refusePerRecordProviders(ctx, waterfallActionIDs(req.WaterFallActionSequences)...); err != nil {
		return nil, err
	}
	if err := s.refuseEmailFinderOutsideWorkEmailWaterfall(req.WaterFallActionSequences); err != nil {
		return nil, err
	}

	rs, err := canonicalWaterfallRunSettings(req.RunSettings)
	if err != nil {
		return nil, err
	}
	req.RunSettings = rs

	// The aggregated input mapping is copied into each provider column's input_mapping.
	if err := s.validateCrossTableRefsInMapping(ctx, tableID, "aggregatedInputMapping", req.AggregatedInputMapping); err != nil {
		return nil, err
	}

	// Verify group exists and belongs to table
	group, err := s.repo.GetWaterfallGroupByID(ctx, groupID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get waterfall group")
		return nil, fmt.Errorf("failed to get waterfall group: %w", err)
	}

	if group.TableInstanceID == nil || *group.TableInstanceID != tableID {
		return nil, fmt.Errorf("waterfall group not found in specified table")
	}

	// Check if action sequences are being updated
	actionSequencesUpdated := len(req.WaterFallActionSequences) > 0

	var updatedGroup *models.WaterfallGroup

	// Execute transaction if action sequences are being updated
	if actionSequencesUpdated {
		err = s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
			// Build updates map for basic fields
			updates := make(map[string]interface{})

			if req.Name != nil {
				updates["name"] = *req.Name
			}
			if req.Description != nil {
				updates["description"] = *req.Description
			}
			if req.StopOnFirstSuccess != nil {
				updates["stopOnFirstSuccess"] = *req.StopOnFirstSuccess
			}
			if req.MaxProvidersToTry != nil {
				updates["maxProvidersToTry"] = *req.MaxProvidersToTry
			}
			if req.AggregatedRequiredInputColumnIDs != nil {
				updates["aggregatedRequiredInputColumnIds"] = req.AggregatedRequiredInputColumnIDs
			}
			if req.AggregatedRequiredInputColumnNames != nil {
				updates["aggregatedRequiredInputColumnNames"] = req.AggregatedRequiredInputColumnNames
			}
			if req.ValidationConfig != nil {
				updates["validationConfig"] = req.ValidationConfig
			}
			if req.AdditionalSettings != nil {
				updates["additionalSettings"] = models.JSONB(req.AdditionalSettings)
			}
			if req.RunSettings != nil {
				updates["runSettings"] = models.JSONB(req.RunSettings)
			}
			if req.ConditionConfig != nil {
				updates["conditionConfig"] = req.ConditionConfig
			}
			if req.AggregatedInputMapping != nil {
				updates["aggregatedInputMapping"] = mustMarshalJSON(req.AggregatedInputMapping)
			}

			// Update the group basic fields
			if err := s.repo.UpdateWaterfallGroup(txCtx, groupID, updates); err != nil {
				return fmt.Errorf("failed to update waterfall group: %w", err)
			}

			// Get existing columns for this waterfall group
			existingColumns, err := s.repo.GetColumnsByWaterfallGroupID(txCtx, tableID, groupID)
			if err != nil {
				return fmt.Errorf("failed to get existing columns: %w", err)
			}

			// Compute changes
			changes := computeActionSequenceChanges(existingColumns, req.WaterFallActionSequences)

			// Get total columns for ordering
			totalColumns, err := s.repo.GetMaxColumnOrder(txCtx, tableID)
			if err != nil {
				return fmt.Errorf("failed to get max column order: %w", err)
			}

			// Determine aggregated input mapping
			aggregatedInputMapping := req.AggregatedInputMapping
			if aggregatedInputMapping == nil {
				// Parse existing mapping
				var existingMapping map[string]interface{}
				if err := json.Unmarshal(group.AggregatedInputMapping, &existingMapping); err == nil {
					aggregatedInputMapping = existingMapping
				}
			}

			// Determine run settings
			runSettings := req.RunSettings
			if runSettings == nil {
				// Use existing run settings
				if len(group.RunSettings) > 0 {
					runSettings = map[string]interface{}(group.RunSettings)
				}
			}

			// Delete removed actions
			for _, actionID := range changes.toDelete {
				// Find and delete the processor column for this action
				for _, col := range existingColumns {
					if col.ColumnType == "processor" && col.ActionID != nil && *col.ActionID == actionID {
						if err := s.repo.DeleteTableColumn(txCtx, tableID, col.ID); err != nil {
							return fmt.Errorf("failed to delete column for removed action %s: %w", actionID, err)
						}
						break
					}
				}
			}

			// Update existing action sequences
			for actionID, updateInfo := range changes.toUpdate {
				colUpdates := make(map[string]interface{})
				colUpdates["columnOrder"] = updateInfo.sequence.SequenceOrder
				colUpdates["dataType"] = updateInfo.sequence.AttributeType

				// Update processor config with new attribute path
				if updateInfo.existingColumn.ProcessorConfig != nil {
					if processorConfigMap, ok := updateInfo.existingColumn.ProcessorConfig.(map[string]interface{}); ok {
						processorConfigMap["action_output_key"] = updateInfo.sequence.ActionOutKey

						// Update input_mapping if provided
						if aggregatedInputMapping != nil {
							processorConfigMap["input_mapping"] = aggregatedInputMapping
						}

						// Update run_settings
						if processorConfigMap["run_settings"] != nil {
							if runSettingsMap, ok := processorConfigMap["run_settings"].(map[string]interface{}); ok {
								// Update depends_on from input_mapping
								var dependsOnColumnIDs []string
								for _, value := range aggregatedInputMapping {
									if columnID, ok := value.(string); ok {
										dependsOnColumnIDs = append(dependsOnColumnIDs, columnID)
									}
								}
								runSettingsMap["depends_on"] = dependsOnColumnIDs
							}
						}

						colUpdates["processorConfig"] = processorConfigMap
					}
				}

				// Update account ID if provided
				if updateInfo.sequence.AccountID != nil {
					colUpdates["accountId"] = *updateInfo.sequence.AccountID
				}

				// Update column display name if group name changed
				if req.Name != nil {
					action, err := s.repo.GetActionByID(txCtx, actionID)
					if err != nil {
						return fmt.Errorf("failed to fetch action '%s': %w", actionID, err)
					}
					if action != nil {
						colUpdates["columnName"] = fmt.Sprintf("%s_%s", *req.Name, action.ActionKey)
						colUpdates["displayName"] = fmt.Sprintf("%s (%s)", *req.Name, action.ActionKey)
					}
				}

				if err := s.repo.UpdateTableColumn(txCtx, updateInfo.existingColumn.ID, colUpdates); err != nil {
					return fmt.Errorf("failed to update column for action %s: %w", actionID, err)
				}
			}

			// Add new action sequences
			for _, actionSeq := range changes.toAdd {
				// Get account ID for this action
				accountID := actionSeq.AccountID

				action, err := s.repo.GetActionByID(txCtx, actionSeq.ActionID)
				if err != nil {
					return fmt.Errorf("failed to fetch action '%s': %w", actionSeq.ActionID, err)
				}
				if action == nil {
					return fmt.Errorf("action with ID '%s' not found", actionSeq.ActionID)
				}

				// Auto-assign account ID if not provided
				if accountID == nil {
					if action.PackageID != nil {
						var pkg *models.ActionPackage
						if action.Package != nil {
							pkg = action.Package
						} else {
							pkg, err = s.repo.GetPackageByID(txCtx, *action.PackageID)
							if err != nil {
								return fmt.Errorf("failed to get package: %w", err)
							}
						}

						if pkg.IsTexauProvided && s.texauProvidersFor(ctx, workspaceID) {
							texauAccountID, err := s.texauAccountFor(txCtx, pkg, *action.PackageID)
							if err != nil {
								return err
							}
							accountID = &texauAccountID
						}
					}
				}

				// Build processor config
				processorConfig := map[string]interface{}{
					"action_id":         actionSeq.ActionID,
					"action_output_key": actionSeq.ActionOutKey,
				}

				// Add input_mapping if available
				if aggregatedInputMapping != nil {
					processorConfig["input_mapping"] = aggregatedInputMapping
				}

				// Extract column IDs from AggregatedInputMapping for depends_on
				var dependsOnColumnIDs []string
				for _, value := range aggregatedInputMapping {
					if columnID, ok := value.(string); ok {
						dependsOnColumnIDs = append(dependsOnColumnIDs, columnID)
					}
				}

				// Extract run_conditions
				runConditions := map[string]interface{}(nil)
				if runSettings != nil {
					if rc, ok := runSettings["run_conditions"].(map[string]interface{}); ok {
						runConditions = rc
					}
				}

				// Add run_settings
				processorConfig["run_settings"] = map[string]interface{}{
					"depends_on":      dependsOnColumnIDs,
					"auto_trigger":    false,
					"run_conditions":  runConditions,
					"trigger_columns": []string{},
				}

				// Use the name from request or existing group name
				groupName := group.Name
				if req.Name != nil {
					groupName = *req.Name
				}

				column := &models.TableColumn{
					TableInstanceID:  tableID,
					ColumnName:       fmt.Sprintf("%s_%s", groupName, action.ActionKey),
					DisplayName:      fmt.Sprintf("%s (%s)", groupName, action.ActionKey),
					ColumnType:       "processor",
					DataType:         actionSeq.AttributeType,
					WaterfallGroupID: &groupID,
					ColumnOrder:      totalColumns + actionSeq.SequenceOrder,
					ActionID:         &actionSeq.ActionID,
					AccountID:        accountID,
					ProcessorConfig:  processorConfig,
				}

				if err := s.repo.CreateTableColumn(txCtx, column); err != nil {
					return fmt.Errorf("failed to create processor column: %w", err)
				}
			}

			// Update the derived column formula
			if len(changes.toAdd) > 0 || len(changes.toDelete) > 0 {
				// Get the updated columns
				updatedColumns, err := s.repo.GetColumnsByWaterfallGroupID(txCtx, tableID, groupID)
				if err != nil {
					return fmt.Errorf("failed to get updated columns: %w", err)
				}

				// Find the derived column and update it
				var derivedColumn *models.TableColumn
				processorColumns := make([]*models.TableColumn, 0)

				for i := range updatedColumns {
					switch updatedColumns[i].ColumnType {
					case "derived":
						derivedColumn = &updatedColumns[i]
					case "processor":
						processorColumns = append(processorColumns, &updatedColumns[i])
					}
				}

				if derivedColumn != nil && len(processorColumns) > 0 {
					// Build new formula
					var formulaParts []string
					for _, provider := range processorColumns {
						formulaParts = append(formulaParts, fmt.Sprintf("{{%s}}", provider.ID))
					}
					formula := fmt.Sprintf("COALESCE(%s)", strings.Join(formulaParts, ", "))

					// Update derived column
					derivedConfig := []map[string]interface{}{
						{"formula": formula},
					}

					// Update display name if group name changed
					groupName := group.Name
					if req.Name != nil {
						groupName = *req.Name
					}

					derivedUpdates := make(map[string]interface{})
					derivedUpdates["derivedConfig"] = derivedConfig
					derivedUpdates["displayName"] = groupName
					derivedUpdates["columnName"] = fmt.Sprintf("%s_final_output", groupName)

					if err := s.repo.UpdateTableColumn(txCtx, derivedColumn.ID, derivedUpdates); err != nil {
						return fmt.Errorf("failed to update derived column: %w", err)
					}
				}
			}

			// Fetch the updated group with columns
			updatedGroup, err = s.repo.GetWaterfallGroupByID(txCtx, groupID)
			if err != nil {
				return fmt.Errorf("failed to fetch updated waterfall group: %w", err)
			}

			// Calculate credit changes for the table
			// Subtract credits from removed actions, add credits from new actions
			creditDelta := 0

			// Calculate credits for removed actions
			for _, actionID := range changes.toDelete {
				credits, err := s.getActionBasicCredits(txCtx, actionID)
				if err != nil {
					s.logger.WithError(ctx, err).WithField("actionId", actionID).
						Warn("Failed to get removed action credits, using 0")
					credits = 0
				}
				creditDelta -= credits
			}

			// Calculate credits for added actions
			for _, actionSeq := range changes.toAdd {
				credits, err := s.getActionBasicCredits(txCtx, actionSeq.ActionID)
				if err != nil {
					s.logger.WithError(ctx, err).WithField("actionId", actionSeq.ActionID).
						Warn("Failed to get added action credits, using 0")
					credits = 0
				}
				creditDelta += credits
			}

			// Update table's credit cost estimate if there are changes
			if creditDelta != 0 {
				table, err := s.repo.GetTableByID(txCtx, tableID, workspaceID)
				if err != nil {
					s.logger.WithError(ctx, err).Warn("Failed to get table for credit update")
				} else {
					newCreditEstimate := table.CreditCostEstimate + creditDelta
					if newCreditEstimate < 0 {
						newCreditEstimate = 0
					}
					if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, map[string]interface{}{
						"creditCostEstimate": newCreditEstimate,
					}); err != nil {
						s.logger.WithError(ctx, err).Warn("Failed to update table credit cost estimate")
					}
				}
			}

			// Update the waterfall group's credit cost estimate
			newGroupCreditEstimate := updatedGroup.CreditCostEstimate + creditDelta
			if newGroupCreditEstimate < 0 {
				newGroupCreditEstimate = 0
			}
			if err := s.repo.UpdateWaterfallGroup(txCtx, groupID, map[string]interface{}{
				"creditCostEstimate": newGroupCreditEstimate,
			}); err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to update waterfall group credit cost estimate")
			}

			return nil
		})

		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to update waterfall group")
			return nil, err
		}
	} else {
		// No action sequence updates, perform simple update
		updates := make(map[string]interface{})

		if req.Name != nil {
			updates["name"] = *req.Name
		}
		if req.Description != nil {
			updates["description"] = *req.Description
		}
		if req.StopOnFirstSuccess != nil {
			updates["stopOnFirstSuccess"] = *req.StopOnFirstSuccess
		}
		if req.MaxProvidersToTry != nil {
			updates["maxProvidersToTry"] = *req.MaxProvidersToTry
		}
		if req.AggregatedRequiredInputColumnIDs != nil {
			updates["aggregatedRequiredInputColumnIds"] = req.AggregatedRequiredInputColumnIDs
		}
		if req.AggregatedRequiredInputColumnNames != nil {
			updates["aggregatedRequiredInputColumnNames"] = req.AggregatedRequiredInputColumnNames
		}
		if req.ValidationConfig != nil {
			updates["validationConfig"] = req.ValidationConfig
		}
		if req.AdditionalSettings != nil {
			updates["additionalSettings"] = models.JSONB(req.AdditionalSettings)
		}
		if req.RunSettings != nil {
			updates["runSettings"] = models.JSONB(req.RunSettings)
		}
		if req.ConditionConfig != nil {
			updates["conditionConfig"] = req.ConditionConfig
		}
		if req.AggregatedInputMapping != nil {
			updates["aggregatedInputMapping"] = mustMarshalJSON(req.AggregatedInputMapping)
		}

		// Update the group
		err = s.repo.UpdateWaterfallGroup(ctx, groupID, updates)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to update waterfall group")
			return nil, fmt.Errorf("failed to update waterfall group: %w", err)
		}

		// Fetch updated group
		updatedGroup, err = s.repo.GetWaterfallGroupByID(ctx, groupID)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to fetch updated waterfall group")
			return nil, fmt.Errorf("failed to fetch updated waterfall group: %w", err)
		}
	}

	return responses.ToWaterfallGroupResponse(updatedGroup), nil
}

// DeleteWaterfallGroup deletes a waterfall group and all its related columns.
// When force is false and any column in the group is referenced by columns outside the group,
// the call returns a WaterfallGroupDependencyError describing those dependencies.
// When force is true those references are cleaned up automatically before deletion.
func (s *service) DeleteWaterfallGroup(ctx context.Context, tableID string, workspaceID string, groupID string, force bool) error {
	// Verify table exists and belongs to workspace
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return fmt.Errorf("table not found")
	}

	// Verify group exists and belongs to table
	group, err := s.repo.GetWaterfallGroupByID(ctx, groupID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get waterfall group")
		return fmt.Errorf("failed to get waterfall group: %w", err)
	}

	if group.TableInstanceID == nil || *group.TableInstanceID != tableID {
		return fmt.Errorf("waterfall group not found in specified table")
	}

	// Get all columns related to this waterfall group
	columns, err := s.repo.GetColumnsByWaterfallGroupID(ctx, tableID, groupID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get columns for waterfall group")
		return fmt.Errorf("failed to get columns for waterfall group: %w", err)
	}

	// Build a set of column IDs that belong to this group for fast lookup
	groupColumnIDs := make(map[string]bool, len(columns))
	for _, col := range columns {
		groupColumnIDs[col.ID] = true
	}

	// Check whether any column outside the group depends on a column inside the group.
	// Deduplicate by dependent column ID so each external column appears once.
	seenDep := make(map[string]bool)
	var externalDependencies []ColumnDependency
	for _, col := range columns {
		deps, err := s.checkDependsOn(ctx, tableID, workspaceID, col.ID)
		if err != nil {
			s.logger.WithError(ctx, err).WithField("columnId", col.ID).Error("Failed to check column dependencies")
			return fmt.Errorf("failed to check dependencies for column %s: %w", col.ID, err)
		}
		for _, dep := range deps {
			if !groupColumnIDs[dep.ColumnID] && !seenDep[dep.ColumnID] {
				seenDep[dep.ColumnID] = true
				externalDependencies = append(externalDependencies, dep)
			}
		}
	}

	if len(externalDependencies) > 0 && !force {
		return &WaterfallGroupDependencyError{
			GroupID:      groupID,
			GroupName:    group.Name,
			Dependencies: externalDependencies,
		}
	}

	// Collect all column IDs for cleanup
	columnIDs := make([]string, 0, len(columns))
	for _, col := range columns {
		columnIDs = append(columnIDs, col.ID)
	}

	// When forcing, clean up references from columns outside the group first
	if force && len(externalDependencies) > 0 {
		if err := s.cleanupColumnReferences(ctx, tableID, workspaceID, columnIDs); err != nil {
			s.logger.WithError(ctx, err).Error("Failed to clean up column references")
			return fmt.Errorf("failed to clean up column references: %w", err)
		}
	}

	// Remove columns from table instance config (columnMapping, graphStructure)
	if len(columnIDs) > 0 {
		if err := s.cleanupTableInstanceConfigForMultipleColumns(ctx, tableID, workspaceID, columnIDs); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to clean up table instance config")
		}
	}

	// Delete all related columns
	for _, column := range columns {
		if err := s.repo.DeleteTableColumn(ctx, tableID, column.ID); err != nil {
			s.logger.WithError(ctx, err).WithField("columnId", column.ID).Error("Failed to delete column")
			return fmt.Errorf("failed to delete column %s: %w", column.ID, err)
		}
	}

	// Delete the waterfall group
	if err := s.repo.DeleteWaterfallGroup(ctx, groupID); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to delete waterfall group")
		return fmt.Errorf("failed to delete waterfall group: %w", err)
	}

	// Update table's credit cost estimate by subtracting the waterfall group's credit cost
	if group.CreditCostEstimate > 0 {
		newCreditEstimate := table.CreditCostEstimate - group.CreditCostEstimate
		if newCreditEstimate < 0 {
			newCreditEstimate = 0
		}
		if err := s.repo.UpdateTable(ctx, tableID, workspaceID, map[string]interface{}{
			"creditCostEstimate": newCreditEstimate,
		}); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to update table credit cost estimate")
		}
	}

	return nil
}

// mustMarshalJSON converts a map to json.RawMessage, panics on error
func mustMarshalJSON(data map[string]interface{}) json.RawMessage {
	if data == nil {
		return []byte("{}")
	}
	bytes, err := json.Marshal(data)
	if err != nil {
		panic(fmt.Sprintf("failed to marshal JSON: %v", err))
	}
	return bytes
}

// actionSequenceChange represents the difference between existing and new action sequences
type actionSequenceChange struct {
	toAdd    []requests.WaterfallActionSequence // actions to add
	toUpdate map[string]updateActionSequence    // key: actionID, value: updated sequence with columnID
	toDelete []string                           // actionIDs to delete
}

type updateActionSequence struct {
	sequence       requests.WaterfallActionSequence
	existingColumn *models.TableColumn
}

// computeActionSequenceChanges compares existing and new action sequences
func computeActionSequenceChanges(existingColumns []models.TableColumn, newSequences []requests.WaterfallActionSequence) *actionSequenceChange {
	change := &actionSequenceChange{
		toAdd:    make([]requests.WaterfallActionSequence, 0),
		toUpdate: make(map[string]updateActionSequence),
		toDelete: make([]string, 0),
	}

	// Build map of existing processor columns by actionID
	existingActions := make(map[string]*models.TableColumn)
	for _, col := range existingColumns {
		if col.ColumnType == "processor" && col.ActionID != nil {
			existingActions[*col.ActionID] = &col
		}
	}

	// Find actions to add and actions to update
	newActionMap := make(map[string]bool)
	for _, newSeq := range newSequences {
		newActionMap[newSeq.ActionID] = true
		if existingCol, exists := existingActions[newSeq.ActionID]; exists {
			// Action exists, check if update is needed
			needsUpdate := false

			// Check if sequence order changed
			if existingCol.ColumnOrder != newSeq.SequenceOrder {
				needsUpdate = true
			}

			// Check if attribute path changed
			if existingCol.ProcessorConfig != nil {
				if processorConfigMap, ok := existingCol.ProcessorConfig.(map[string]interface{}); ok {
					if attrPath, ok := processorConfigMap["action_output_key"].(string); ok {
						if attrPath != newSeq.ActionOutKey {
							needsUpdate = true
						}
					}
				}
			}

			// Check if data type changed
			if existingCol.DataType != newSeq.AttributeType {
				needsUpdate = true
			}

			// Check if account ID changed
			if newSeq.AccountID != nil {
				if existingCol.AccountID == nil || *existingCol.AccountID != *newSeq.AccountID {
					needsUpdate = true
				}
			}

			if needsUpdate {
				change.toUpdate[newSeq.ActionID] = updateActionSequence{
					sequence:       newSeq,
					existingColumn: existingCol,
				}
			}
		} else {
			// New action to add
			change.toAdd = append(change.toAdd, newSeq)
		}
	}

	// Find actions to delete (exist in old but not in new)
	for actionID := range existingActions {
		if !newActionMap[actionID] {
			change.toDelete = append(change.toDelete, actionID)
		}
	}

	return change
}

// SaveWaterfallAsTemplate saves a waterfall group as a template
func (s *service) SaveWaterfallAsTemplate(ctx context.Context, tableID string, workspaceID string, groupID string, userID string, organizationID string, req *requests.SaveWaterfallAsTemplateRequest) (*responses.WaterfallTemplateResponse, error) {
	// Verify table exists and belongs to workspace
	_, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, fmt.Errorf("table not found")
	}

	// Verify group exists and belongs to table
	group, err := s.repo.GetWaterfallGroupByID(ctx, groupID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get waterfall group")
		return nil, fmt.Errorf("failed to get waterfall group: %w", err)
	}

	if group.TableInstanceID == nil || *group.TableInstanceID != tableID {
		return nil, fmt.Errorf("waterfall group not found in specified table")
	}

	// Get columns related to this waterfall group to extract action sequence and output fields
	columns, err := s.repo.GetColumnsByWaterfallGroupID(ctx, tableID, groupID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get columns for waterfall group")
		return nil, fmt.Errorf("failed to get columns for waterfall group: %w", err)
	}

	// Extract processor columns to build action sequence
	var actionSequence []string
	actionOutputFields := make(map[string]interface{})

	for _, column := range columns {
		if column.ColumnType == "processor" && column.ActionID != nil {
			actionSequence = append(actionSequence, *column.ActionID)

			// Extract output field path from processor config
			if column.ProcessorConfig != nil {
				if processorConfigMap, ok := column.ProcessorConfig.(map[string]interface{}); ok {
					if actionOutKey, ok := processorConfigMap["action_output_key"].(string); ok {
						actionOutputFields[*column.ActionID] = actionOutKey
					}
				}
			}
		}
	}

	if len(actionSequence) == 0 {
		return nil, fmt.Errorf("no valid actions found in waterfall group")
	}

	// Generate template key from template name
	templateKey := strings.ToLower(strings.TrimSpace(*req.TemplateName))
	templateKey = strings.ReplaceAll(templateKey, " ", "_")
	templateKey = strings.ReplaceAll(templateKey, "-", "_")

	// Remove any non-alphanumeric characters (except underscores)
	var cleanKey strings.Builder
	for _, r := range templateKey {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			cleanKey.WriteRune(r)
		}
	}
	templateKey = cleanKey.String()

	if templateKey == "" {
		templateKey = fmt.Sprintf("waterfall_%s", uuid.New().String()[:8])
	}

	// Transform AggregatedInputMapping from column ID map to field metadata array
	// The group.AggregatedInputMapping is like: {"linkedin_url": "column-id", "domain": "column-id"}
	// We need to convert it to: [{"name": "linkedin_url", "type": "text", ...}, ...]
	aggregatedInputMapping := make([]interface{}, 0)
	if len(group.AggregatedInputMapping) > 0 {
		// Parse the existing mapping
		var existingMapping map[string]interface{}
		if err := json.Unmarshal(group.AggregatedInputMapping, &existingMapping); err == nil {
			// Get all columns from the table to find column details
			tableWithColumns, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
			if err == nil && tableWithColumns != nil && tableWithColumns.ColumnMapping != nil {
				for fieldName, columnID := range existingMapping {
					if columnIDStr, ok := columnID.(string); ok {
						// Convert field_name to "Field Name" format
						displayName := strings.ReplaceAll(fieldName, "_", " ")
						fieldMeta := map[string]interface{}{
							"name":        fieldName,
							"optional":    false,
							"description": fieldName,
							"displayName": displayName,
							"type":        "text",
						}

						// Try to get column details from ColumnMapping
						if columnEntry, exists := tableWithColumns.ColumnMapping[columnIDStr]; exists {
							// Handle both string and map formats for column mapping entries
							switch v := columnEntry.(type) {
							case string:
								fieldMeta["displayName"] = v
							case map[string]interface{}:
								if name, ok := v["key"].(string); ok && name != "" {
									fieldMeta["displayName"] = name
								}
								if dataType, ok := v["type"].(string); ok {
									fieldMeta["type"] = dataType
								}
							}
						}

						aggregatedInputMapping = append(aggregatedInputMapping, fieldMeta)
					}
				}
			}
		}
	}

	// Marshal the aggregated input mapping to JSON
	aggregatedInputMappingJSON := json.RawMessage("[]")
	if len(aggregatedInputMapping) > 0 {
		marshaled, err := json.Marshal(aggregatedInputMapping)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to marshal aggregated input mapping")
		} else {
			aggregatedInputMappingJSON = marshaled
		}
	}

	now := time.Now()

	template := &models.WaterfallTemplate{
		TemplateKey:             templateKey,
		TemplateName:            *req.TemplateName,
		Description:             req.Description,
		OrganizationID:          &organizationID,
		WorkspaceID:             &workspaceID,
		Category:                req.Category,
		Tags:                    req.Tags,
		UseCase:                 req.UseCase,
		Version:                 1,
		StopOnFirstSuccess:      group.StopOnFirstSuccess,
		MaxProvidersToTry:       group.MaxProvidersToTry,
		AggregatedInputMapping:  aggregatedInputMappingJSON,
		AggregatedOutputMapping: json.RawMessage("{}"),
		ActionOutputFields:      mustMarshalJSON(actionOutputFields),
		ValidationConfig:        group.ValidationConfig,
		ActionSequence:          actionSequence,
		AdditionalSettings:      mustMarshalJSON(group.AdditionalSettings),
		RunSettings:             mustMarshalJSON(group.RunSettings),
		ConditionConfig:         group.ConditionConfig,
		CreatedByUserID:         &userID,
		IsActive:                true,
		IsFeatured:              false,
		IsPremium:               false,
		CreatedAt:               now,
		UpdatedAt:               now,
	}

	// Create the template
	if err := s.repo.CreateWaterfallTemplate(ctx, template); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create waterfall template")
		return nil, fmt.Errorf("failed to create waterfall template: %w", err)
	}

	// Fetch action details for the action sequence
	var actions []models.ActionRegistry
	if len(template.ActionSequence) > 0 {
		actions, err = s.repo.GetActionsByIDs(ctx, template.ActionSequence)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get actions by IDs")
			// Continue without action details
		}
	}

	response := responses.ToWaterfallTemplateResponseWithActions(template, actions)
	return response, nil
}
