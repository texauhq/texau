package services

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ====================================================================================
// BLOCKING CHECKS - Prevent column deletion
// ====================================================================================

// checkIfColumnIsTriggerPoint checks if the column being deleted has trigger_columns defined
func (s *service) checkIfColumnIsTriggerPoint(column *models.TableColumn) ([]string, error) {
	// Check all possible config fields
	configs := []interface{}{
		column.ProcessorConfig,
		column.DerivedConfig,
		column.DatasourceConfig,
		column.OutConfig,
	}

	for _, config := range configs {
		if config == nil {
			continue
		}

		configMap, err := s.parseJSONBToMap(config)
		if err != nil {
			continue // Skip if can't parse
		}

		// Check run_settings.trigger_columns
		if runSettings, ok := configMap["run_settings"].(map[string]interface{}); ok {
			if triggerColumns, ok := runSettings["trigger_columns"].([]interface{}); ok {
				if len(triggerColumns) > 0 {
					// Convert to string slice
					triggers := []string{}
					for _, t := range triggerColumns {
						if tStr, ok := t.(string); ok {
							triggers = append(triggers, tStr)
						}
					}
					if len(triggers) > 0 {
						return triggers, nil
					}
				}
			}
		}
	}

	return nil, nil
}

// checkDependsOn checks if any other column has this column in their depends_on
func (s *service) checkDependsOn(ctx context.Context, tableID string, workspaceID string, columnID string) ([]ColumnDependency, error) {
	// Get all columns in the table
	allColumns, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get table columns: %w", err)
	}

	dependencies := []ColumnDependency{}

	// Check each column
	for i := range allColumns {
		col := &allColumns[i]
		if col.ID == columnID {
			continue // Skip self
		}

		// Skip soft-deleted columns
		if col.DeletedAt.Valid {
			continue
		}

		// Check all config types
		configs := []interface{}{
			col.ProcessorConfig,
			col.DerivedConfig,
			col.DatasourceConfig,
			col.OutConfig,
		}

		for _, config := range configs {
			if config == nil {
				continue
			}

			configMap, err := s.parseJSONBToMap(config)
			if err != nil {
				continue
			}

			// Check run_settings.depends_on
			if runSettings, ok := configMap["run_settings"].(map[string]interface{}); ok {
				if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
					for _, dep := range dependsOn {
						if depStr, ok := dep.(string); ok && depStr == columnID {
							// Found dependency
							dependency := ColumnDependency{
								ColumnID:       col.ID,
								ColumnName:     col.ColumnName,
								DisplayName:    col.DisplayName,
								DependencyType: DependencyTypeDependsOn,
							}
							if col.WaterfallGroupID != nil {
								dependency.WaterfallGroup = *col.WaterfallGroupID
							}
							dependencies = append(dependencies, dependency)
							break
						}
					}
				}
			}
		}
	}

	return dependencies, nil
}

// getValidTriggerColumns gets valid (non-deleted) trigger column IDs and names
// Returns parallel arrays of IDs and names that are guaranteed to be aligned
func (s *service) getValidTriggerColumns(ctx context.Context, columnIDs []string) ([]string, []string) {
	validIDs := []string{}
	validNames := []string{}

	for _, colID := range columnIDs {
		col, err := s.repo.GetColumnByID(ctx, colID)
		if err == nil && !col.DeletedAt.Valid {
			validIDs = append(validIDs, colID)
			validNames = append(validNames, col.DisplayName)
		}
	}

	return validIDs, validNames
}

// ====================================================================================
// WATERFALL OPERATIONS - Special handling for waterfall columns
// ====================================================================================

// softDeleteChildColumns soft deletes all child columns of a parent column
func (s *service) softDeleteChildColumns(ctx context.Context, tableID string, parentColumnID string) error {
	childColumns, err := s.repo.GetColumnsByParentColumnID(ctx, tableID, parentColumnID)
	if err != nil {
		return fmt.Errorf("failed to get child columns: %w", err)
	}

	for _, child := range childColumns {
		if err := s.repo.DeleteTableColumn(ctx, tableID, child.ID); err != nil {
			return fmt.Errorf("failed to delete child column %s: %w", child.ID, err)
		}
	}

	return nil
}

// updateParentDerivedColumn updates the parent derived column after an action column is deleted
func (s *service) updateParentDerivedColumn(ctx context.Context, parentColumn *models.TableColumn, deletedColumnID string, deletedColumnName string) error {
	if parentColumn.DerivedConfig == nil {
		return nil
	}

	// Parse the derived config
	configMap, err := s.parseJSONBToMap(parentColumn.DerivedConfig)
	if err != nil {
		return fmt.Errorf("failed to parse parent derived config: %w", err)
	}

	modified := false

	// Update formula (COALESCE)
	if formula, ok := configMap["formula"].(string); ok {
		newFormula, remainingCount, err := s.removeColumnFromDerivedFormula(formula, deletedColumnID)
		if err != nil {
			return fmt.Errorf("failed to update formula: %w", err)
		}

		if remainingCount == 0 {
			return NewLastActionError(deletedColumnID, deletedColumnName)
		}

		if newFormula != formula {
			configMap["formula"] = newFormula
			modified = true
		}
	}

	// Update run_settings.depends_on
	if runSettings, ok := configMap["run_settings"].(map[string]interface{}); ok {
		if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
			newDependsOn := s.removeColumnFromArray(dependsOn, deletedColumnID)
			if len(newDependsOn) != len(dependsOn) {
				runSettings["depends_on"] = newDependsOn
				modified = true
			}
		}
	}

	// Update the parent column if modified
	if modified {
		updates := map[string]interface{}{
			"derivedConfig": configMap,
		}

		if err := s.repo.UpdateTableColumn(ctx, parentColumn.ID, updates); err != nil {
			return fmt.Errorf("failed to update parent column: %w", err)
		}
	}

	return nil
}

// removeColumnFromDerivedFormula removes a column ID from any formula (COALESCE, CONCAT, etc.)
func (s *service) removeColumnFromDerivedFormula(formula string, columnID string) (string, int, error) {
	// Pattern to match {{columnID}} - use precise pattern to avoid partial matches
	pattern := fmt.Sprintf(`\{\{%s\}\}`, regexp.QuoteMeta(columnID))
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", 0, fmt.Errorf("failed to compile regex: %w", err)
	}

	// Remove the column reference
	newFormula := re.ReplaceAllString(formula, "")

	// Clean up extra commas and whitespace in a single pass
	// This handles: ", ," -> "," | "(," -> "(" | ",)" -> ")"
	cleanupRe := regexp.MustCompile(`(,\s*,|\(\s*,|\s*,\s*\))`)
	newFormula = cleanupRe.ReplaceAllStringFunc(newFormula, func(match string) string {
		switch {
		case strings.HasPrefix(match, ",,") || strings.HasPrefix(match, ", ,"):
			return ","
		case strings.HasPrefix(match, "("):
			return "("
		case strings.HasSuffix(match, ")"):
			return ")"
		default:
			return match
		}
	})

	// Count remaining column references - use more precise pattern
	// Matches {{...}} where ... is not empty and doesn't contain { or }
	remainingColumns := len(regexp.MustCompile(`\{\{[^{}]+\}\}`).FindAllString(newFormula, -1))

	return strings.TrimSpace(newFormula), remainingColumns, nil
}

// removeColumnFromArray removes a column ID from an array of strings
func (s *service) removeColumnFromArray(arr []interface{}, columnID string) []interface{} {
	result := []interface{}{}
	for _, item := range arr {
		if str, ok := item.(string); ok && str != columnID {
			result = append(result, str)
		}
	}
	return result
}

// ====================================================================================
// CONFIG CLEANUP - Clean up table instance configs after deletion
// ====================================================================================

// cleanupTableInstanceConfig removes the deleted column from columnMapping and graphStructure
func (s *service) cleanupTableInstanceConfig(ctx context.Context, tableID string, workspaceID string, columnID string) error {
	// Get the table instance
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get table instance: %w", err)
	}

	modified := false
	var removedMapping interface{}
	var removedNodes []interface{}
	var removedEdges []interface{}

	// Get the column key from columnMapping before removing it
	var columnKey string
	if table.ColumnMapping != nil {
		columnMappingMap, err := s.parseJSONBToMap(table.ColumnMapping)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse columnMapping")
		} else {
			if mapping, ok := columnMappingMap[columnID]; ok {
				removedMapping = mapping
				if mappingMap, ok := mapping.(map[string]interface{}); ok {
					if key, ok := mappingMap["key"].(string); ok {
						columnKey = key
					}
				}
				// Remove from columnMapping
				delete(columnMappingMap, columnID)
				modified = true
				table.ColumnMapping = columnMappingMap
			}
		}
	}

	// Update graphStructure if columnKey was found
	if columnKey != "" && table.GraphStructure != nil {
		graphMap, err := s.parseJSONBToMap(table.GraphStructure)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse graphStructure")
		} else {
			// Remove node with matching id
			if nodes, ok := graphMap["nodes"].([]interface{}); ok {
				newNodes := []interface{}{}
				for _, node := range nodes {
					if nodeMap, ok := node.(map[string]interface{}); ok {
						if nodeID, ok := nodeMap["id"].(string); ok && nodeID != columnKey {
							newNodes = append(newNodes, node)
						} else {
							removedNodes = append(removedNodes, node)
						}
					}
				}
				if len(newNodes) < len(nodes) {
					graphMap["nodes"] = newNodes
					modified = true
				}
			}

			// Remove edges involving the column
			if edges, ok := graphMap["edges"].([]interface{}); ok {
				newEdges := []interface{}{}
				for _, edge := range edges {
					if edgeMap, ok := edge.(map[string]interface{}); ok {
						from, _ := edgeMap["from"].(string)
						to, _ := edgeMap["to"].(string)
						if from != columnKey && to != columnKey {
							newEdges = append(newEdges, edge)
						} else {
							removedEdges = append(removedEdges, edge)
						}
					}
				}
				if len(newEdges) < len(edges) {
					graphMap["edges"] = newEdges
					modified = true
				}
			}

			table.GraphStructure = graphMap
		}
	}

	// Snapshot removed ColumnMapping/GraphStructure onto TableColumn.deletedMetadata for 30-day restore.
	if removedMapping != nil || len(removedNodes) > 0 || len(removedEdges) > 0 {
		snapshot := map[string]interface{}{
			"columnMappingEntry": removedMapping,
			"columnKey":          columnKey,
			"nodes":              removedNodes,
			"edges":              removedEdges,
		}
		if snapBytes, snapErr := json.Marshal(snapshot); snapErr == nil {
			if upErr := s.repo.UpdateTableColumn(ctx, columnID, map[string]interface{}{
				"deletedMetadata": models.JSONBRaw(snapBytes),
			}); upErr != nil {
				s.logger.WithError(ctx, upErr).Warn("Failed to snapshot deletedMetadata on column")
			}
		}
	}

	// Update the table if modified
	if modified {
		updates := map[string]interface{}{}
		if table.ColumnMapping != nil {
			updates["columnMapping"] = table.ColumnMapping
		}
		if table.GraphStructure != nil {
			updates["graphStructure"] = table.GraphStructure
		}

		if err := s.repo.UpdateTable(ctx, tableID, workspaceID, updates); err != nil {
			return fmt.Errorf("failed to update table config: %w", err)
		}
	}

	return nil
}

// ====================================================================================
// HELPER FUNCTIONS - JSON parsing utilities
// ====================================================================================

// parseJSONBToMap parses a JSONB field to map[string]interface{}
func (s *service) parseJSONBToMap(jsonbField interface{}) (map[string]interface{}, error) {
	// Dereference pointer if needed
	config := jsonbField
	if ptr, ok := config.(*interface{}); ok && ptr != nil {
		config = *ptr
	}

	// Try direct type assertion first
	if configMap, ok := config.(map[string]interface{}); ok {
		return configMap, nil
	}

	// Handle string/bytes
	var configBytes []byte
	if str, ok := config.(string); ok {
		configBytes = []byte(str)
	} else if bytes, ok := config.([]byte); ok {
		configBytes = bytes
	} else {
		// Try marshaling
		var err error
		configBytes, err = json.Marshal(config)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal config: %w", err)
		}
	}

	// Unmarshal to map
	var configMap map[string]interface{}
	if err := json.Unmarshal(configBytes, &configMap); err != nil {
		// Try double-encoded
		var tempStr string
		if err2 := json.Unmarshal(configBytes, &tempStr); err2 == nil {
			if err3 := json.Unmarshal([]byte(tempStr), &configMap); err3 != nil {
				return nil, fmt.Errorf("failed to unmarshal double-encoded config: %w", err3)
			}
		} else {
			return nil, fmt.Errorf("failed to unmarshal config: %w", err)
		}
	}

	return configMap, nil
}

// ====================================================================================
// REFERENCE CLEANUP - Clean references to deleted columns from other columns
// ====================================================================================

// cleanupColumnReferences removes references to deleted column IDs from all other columns in the table
func (s *service) cleanupColumnReferences(ctx context.Context, tableID string, workspaceID string, deletedColumnIDs []string) error {
	if len(deletedColumnIDs) == 0 {
		return nil
	}

	// Get all columns in the table
	allColumns, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return fmt.Errorf("failed to get table columns for cleanup: %w", err)
	}

	// Build a set of deleted IDs for quick lookup
	deletedSet := make(map[string]bool)
	for _, id := range deletedColumnIDs {
		deletedSet[id] = true
	}

	// Iterate through all columns and clean references
	for i := range allColumns {
		col := &allColumns[i]

		// Skip columns being deleted
		if deletedSet[col.ID] {
			continue
		}

		// Skip soft-deleted columns
		if col.DeletedAt.Valid {
			continue
		}

		updates, modified := s.cleanColumnConfig(col, deletedColumnIDs)
		if modified {
			if err := s.repo.UpdateTableColumn(ctx, col.ID, updates); err != nil {
				s.logger.WithError(ctx, err).Warnf("Failed to clean references in column %s", col.ID)
				// Continue cleaning other columns even if one fails
			}
		}

		// Clean webhook config if this column has one (outConfig/webhook datasource)
		if col.WebhookConfigID != nil {
			if err := s.cleanWebhookConfigBodyMapping(ctx, workspaceID, *col.WebhookConfigID, deletedColumnIDs); err != nil {
				s.logger.WithError(ctx, err).Warnf("Failed to clean webhook config %s", *col.WebhookConfigID)
			}
		}
	}

	return nil
}

// cleanColumnConfig cleans a single column's config of references to deleted column IDs
func (s *service) cleanColumnConfig(col *models.TableColumn, deletedColumnIDs []string) (map[string]interface{}, bool) {
	updates := make(map[string]interface{})
	modified := false

	// Check all config types
	configs := []struct {
		config    interface{}
		fieldName string
	}{
		{col.ProcessorConfig, "processorConfig"},
		{col.DerivedConfig, "derivedConfig"},
		{col.DatasourceConfig, "datasourceConfig"},
		{col.OutConfig, "outConfig"},
	}

	for _, cfg := range configs {
		if cfg.config == nil {
			continue
		}

		// Safely handle cases where the interface holds a nil pointer/slice/map/etc.
		cfgVal := reflect.ValueOf(cfg.config)
		switch cfgVal.Kind() {
		case reflect.Ptr, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
			if cfgVal.IsNil() {
				continue
			}
		}
		configMap, err := s.parseJSONBToMap(cfg.config)
		if err != nil {
			continue
		}

		configModified := false

		// 1. Clean run_settings.depends_on
		if runSettings, ok := configMap["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				newDependsOn := s.removeColumnIDsFromArray(dependsOn, deletedColumnIDs)
				if len(newDependsOn) != len(dependsOn) {
					runSettings["depends_on"] = newDependsOn
					configModified = true
				}
			}

			// 2. Clean run_settings.trigger_columns
			if triggerColumns, ok := runSettings["trigger_columns"].([]interface{}); ok {
				newTriggers := s.removeColumnIDsFromArray(triggerColumns, deletedColumnIDs)
				if len(newTriggers) != len(triggerColumns) {
					runSettings["trigger_columns"] = newTriggers
					configModified = true
				}
			}
		}

		// 3. Clean input_mapping (template format: {{columnId}})
		if inputMapping, ok := configMap["input_mapping"].(map[string]interface{}); ok {
			cleanedMapping, mappingModified := s.cleanInputMappingTemplates(inputMapping, deletedColumnIDs)
			if mappingModified {
				configMap["input_mapping"] = cleanedMapping
				configModified = true
			}
		}

		// 4. Clean formula expressions (derived config)
		if formula, ok := configMap["formula"].(string); ok {
			newFormula := s.removeColumnIDsFromFormula(formula, deletedColumnIDs)
			if newFormula != formula {
				configMap["formula"] = newFormula
				configModified = true
			}
		}

		// 5. Clean output_mapping (direct UUID mapping: {"field": "childColumnId"})
		if outputMapping, ok := configMap["output_mapping"].(map[string]interface{}); ok {
			cleanedOutput, outputModified := s.cleanOutputMapping(outputMapping, deletedColumnIDs)
			if outputModified {
				configMap["output_mapping"] = cleanedOutput
				configModified = true
			}
		}

		// 6. Clean body_mapping (direct UUID or template: {"field": "childColumnId"} or {"field": "{{childColumnId}}"})
		if bodyMapping, ok := configMap["bodyMapping"].(map[string]interface{}); ok {
			cleanedBody, bodyModified := s.cleanBodyMapping(bodyMapping, deletedColumnIDs)
			if bodyModified {
				configMap["bodyMapping"] = cleanedBody
				configModified = true
			}
		}

		if configModified {
			updates[cfg.fieldName] = configMap
			modified = true
		}
	}

	return updates, modified
}

// removeColumnIDsFromArray removes multiple column IDs from an interface array
func (s *service) removeColumnIDsFromArray(arr []interface{}, deletedColumnIDs []string) []interface{} {
	deletedSet := make(map[string]bool)
	for _, id := range deletedColumnIDs {
		deletedSet[id] = true
	}

	result := []interface{}{}
	for _, item := range arr {
		if str, ok := item.(string); ok && !deletedSet[str] {
			result = append(result, str)
		}
	}
	return result
}

// cleanInputMappingTemplates removes {{deletedId}} patterns from input_mapping values
func (s *service) cleanInputMappingTemplates(inputMapping map[string]interface{}, deletedColumnIDs []string) (map[string]interface{}, bool) {
	modified := false
	result := make(map[string]interface{})

	for key, val := range inputMapping {
		if strVal, ok := val.(string); ok {
			newVal := strVal
			for _, deletedID := range deletedColumnIDs {
				pattern := fmt.Sprintf("{{%s}}", deletedID)
				if strings.Contains(newVal, pattern) {
					newVal = strings.ReplaceAll(newVal, pattern, "")
					modified = true
				}
			}
			// Only keep non-empty values
			if strings.TrimSpace(newVal) != "" {
				result[key] = newVal
			} else {
				modified = true // Removing the key counts as modification
			}
		} else {
			result[key] = val
		}
	}

	return result, modified
}

// removeColumnIDsFromFormula removes multiple column ID references from a formula
func (s *service) removeColumnIDsFromFormula(formula string, deletedColumnIDs []string) string {
	result := formula
	for _, deletedID := range deletedColumnIDs {
		result, _, _ = s.removeColumnFromDerivedFormula(result, deletedID)
	}
	return result
}

// cleanOutputMapping removes entries where value matches a deleted column ID
func (s *service) cleanOutputMapping(outputMapping map[string]interface{}, deletedColumnIDs []string) (map[string]interface{}, bool) {
	deletedSet := make(map[string]bool)
	for _, id := range deletedColumnIDs {
		deletedSet[id] = true
	}

	modified := false
	result := make(map[string]interface{})

	for key, val := range outputMapping {
		if strVal, ok := val.(string); ok && deletedSet[strVal] {
			modified = true
			continue // Skip this entry
		}
		result[key] = val
	}

	return result, modified
}

// cleanBodyMapping removes entries where value matches a deleted column ID or {{columnId}} template
func (s *service) cleanBodyMapping(bodyMapping map[string]interface{}, deletedColumnIDs []string) (map[string]interface{}, bool) {
	deletedSet := make(map[string]bool)
	for _, id := range deletedColumnIDs {
		deletedSet[id] = true
	}

	modified := false
	result := make(map[string]interface{})

	for key, val := range bodyMapping {
		if strVal, ok := val.(string); ok {
			// Check template format first: {"field": "{{childColumnId}}"}
			hasTemplate := false
			for _, deletedID := range deletedColumnIDs {
				pattern := fmt.Sprintf("{{%s}}", deletedID)
				if strings.Contains(strVal, pattern) {
					hasTemplate = true
					newVal := strings.ReplaceAll(strVal, pattern, "")
					modified = true
					// Only keep non-empty values
					if strings.TrimSpace(newVal) != "" {
						result[key] = newVal
					}
					break
				}
			}

			// If no template, check direct UUID match: {"field": "childColumnId"}
			if !hasTemplate {
				if !deletedSet[strVal] {
					result[key] = val
				} else {
					modified = true // Skip this entry
				}
			}
		} else {
			result[key] = val
		}
	}

	return result, modified
}

// cleanWebhookConfigBodyMapping cleans deleted column IDs from a webhook config's BodyMapping
func (s *service) cleanWebhookConfigBodyMapping(ctx context.Context, workspaceID string, webhookConfigID string, deletedColumnIDs []string) error {
	webhook, err := s.repo.GetWebhookByID(ctx, workspaceID, webhookConfigID)
	if err != nil {
		return fmt.Errorf("failed to get webhook config: %w", err)
	}
	if webhook == nil {
		return nil // No webhook config found
	}

	// Parse bodyMapping
	bodyMappingMap, err := s.parseJSONBToMap(webhook.BodyMapping)
	if err != nil {
		return fmt.Errorf("failed to parse bodyMapping: %w", err)
	}

	// Clean the body mapping
	cleanedBody, bodyModified := s.cleanBodyMapping(bodyMappingMap, deletedColumnIDs)
	if bodyModified {
		updates := map[string]interface{}{
			"bodyMapping": cleanedBody,
		}
		_, err = s.repo.UpdateWebhookConfig(ctx, webhook.ID, webhook.WorkspaceID, updates)
		if err != nil {
			return fmt.Errorf("failed to update webhook config: %w", err)
		}
		s.invalidateWebhookMetaCache(ctx, webhook.ID)
	}

	return nil
}

// collectAllChildColumnIDs returns descendants in depth-first order.
func (s *service) collectAllChildColumnIDs(ctx context.Context, tableID string, parentColumnID string) ([]string, error) {
	canonicalRootID := canonicalID(parentColumnID)
	visited := make(map[string]bool)
	result := []string{}
	pending := []string{canonicalRootID}
	for len(pending) > 0 {
		parentID := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		canonicalParentID := canonicalID(parentID)
		if visited[canonicalParentID] {
			continue
		}
		visited[canonicalParentID] = true
		if canonicalParentID != canonicalRootID {
			result = append(result, parentID)
		}

		children, err := s.repo.GetColumnsByParentColumnID(ctx, tableID, canonicalParentID)
		if err != nil {
			return nil, fmt.Errorf("failed to get child columns: %w", err)
		}
		for i := len(children) - 1; i >= 0; i-- {
			pending = append(pending, children[i].ID)
		}
	}

	return result, nil
}

// convertChildrenToStatic converts all direct children of a parent column to static columns.
// Note: This function does NOT recursively convert grandchildren or deeper descendants.
// If a child column has its own children, those grandchildren will still reference their parent (now static),
// which may create an inconsistent state. Consider using a recursive approach if full hierarchy flattening is required.
func (s *service) convertChildrenToStatic(ctx context.Context, tableID string, parentColumnID string, parentColumnIDsToRemove []string) error {
	children, err := s.repo.GetColumnsByParentColumnID(ctx, tableID, parentColumnID)
	if err != nil {
		return fmt.Errorf("failed to get child columns: %w", err)
	}

	for _, child := range children {
		updates := map[string]interface{}{
			"parentColumnId":   nil,      // Clear parent reference
			"columnType":       "static", // Convert to static
			"waterfallGroupId": nil,      // Clear waterfall group
		}

		// Clean the child's config to remove references to the deleted parent
		cleanedUpdates, _ := s.cleanColumnConfig(&child, parentColumnIDsToRemove)
		for k, v := range cleanedUpdates {
			updates[k] = v
		}

		if err := s.repo.UpdateTableColumn(ctx, child.ID, updates); err != nil {
			return fmt.Errorf("failed to convert child column %s to static: %w", child.ID, err)
		}
	}

	return nil
}

// cleanupTableInstanceConfigForMultipleColumns removes multiple deleted columns from columnMapping and graphStructure
func (s *service) cleanupTableInstanceConfigForMultipleColumns(ctx context.Context, tableID string, workspaceID string, columnIDs []string) error {
	if len(columnIDs) == 0 {
		return nil
	}

	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get table instance: %w", err)
	}

	columnIDSet := make(map[string]bool)
	for _, id := range columnIDs {
		columnIDSet[id] = true
	}

	modified := false
	columnKeys := make(map[string]bool) // Track column keys for graph cleanup
	keyToColumnID := make(map[string]string)
	snapshots := make(map[string]map[string]interface{})
	ensureSnap := func(colID string) map[string]interface{} {
		if s, ok := snapshots[colID]; ok {
			return s
		}
		s := map[string]interface{}{
			"nodes": []interface{}{},
			"edges": []interface{}{},
		}
		snapshots[colID] = s
		return s
	}

	// Clean columnMapping
	if table.ColumnMapping != nil {
		columnMappingMap, err := s.parseJSONBToMap(table.ColumnMapping)
		if err != nil {
			s.logger.WithError(ctx, err).Warnf("Failed to parse columnMapping for table %s", table.ID)
		} else {
			for columnID := range columnIDSet {
				if mapping, ok := columnMappingMap[columnID]; ok {
					snap := ensureSnap(columnID)
					snap["columnMappingEntry"] = mapping
					if mappingMap, ok := mapping.(map[string]interface{}); ok {
						if key, ok := mappingMap["key"].(string); ok {
							columnKeys[key] = true
							keyToColumnID[key] = columnID
							snap["columnKey"] = key
						}
					}
					delete(columnMappingMap, columnID)
					modified = true
				}
			}
			table.ColumnMapping = columnMappingMap
		}
	}

	// Clean graphStructure
	if len(columnKeys) > 0 && table.GraphStructure != nil {
		graphMap, err := s.parseJSONBToMap(table.GraphStructure)
		if err != nil {
			s.logger.WithError(ctx, err).Warnf("Failed to parse graphStructure for table %s", table.ID)
		} else {
			// Remove nodes
			if nodes, ok := graphMap["nodes"].([]interface{}); ok {
				newNodes := []interface{}{}
				for _, node := range nodes {
					if nodeMap, ok := node.(map[string]interface{}); ok {
						if nodeID, ok := nodeMap["id"].(string); ok && !columnKeys[nodeID] {
							newNodes = append(newNodes, node)
						} else if colID, ok := keyToColumnID[nodeID]; ok {
							snap := ensureSnap(colID)
							snap["nodes"] = append(snap["nodes"].([]interface{}), node)
						}
					}
				}
				if len(newNodes) < len(nodes) {
					graphMap["nodes"] = newNodes
					modified = true
				}
			}

			// Remove edges
			if edges, ok := graphMap["edges"].([]interface{}); ok {
				newEdges := []interface{}{}
				for _, edge := range edges {
					if edgeMap, ok := edge.(map[string]interface{}); ok {
						from, _ := edgeMap["from"].(string)
						to, _ := edgeMap["to"].(string)
						if !columnKeys[from] && !columnKeys[to] {
							newEdges = append(newEdges, edge)
						} else {
							if colID, ok := keyToColumnID[from]; ok {
								snap := ensureSnap(colID)
								snap["edges"] = append(snap["edges"].([]interface{}), edge)
							}
							if colID, ok := keyToColumnID[to]; ok && to != from {
								snap := ensureSnap(colID)
								snap["edges"] = append(snap["edges"].([]interface{}), edge)
							}
						}
					}
				}
				if len(newEdges) < len(edges) {
					graphMap["edges"] = newEdges
					modified = true
				}
			}

			table.GraphStructure = graphMap
		}
	}

	for colID, snap := range snapshots {
		if snapBytes, snapErr := json.Marshal(snap); snapErr == nil {
			if upErr := s.repo.UpdateTableColumn(ctx, colID, map[string]interface{}{
				"deletedMetadata": models.JSONBRaw(snapBytes),
			}); upErr != nil {
				s.logger.WithError(ctx, upErr).Warnf("Failed to snapshot deletedMetadata on column %s", colID)
			}
		}
	}

	// Update table if modified
	if modified {
		updates := map[string]interface{}{}
		if table.ColumnMapping != nil {
			updates["columnMapping"] = table.ColumnMapping
		}
		if table.GraphStructure != nil {
			updates["graphStructure"] = table.GraphStructure
		}

		if err := s.repo.UpdateTable(ctx, tableID, workspaceID, updates); err != nil {
			return fmt.Errorf("failed to update table config: %w", err)
		}
	}

	return nil
}

// ====================================================================================
// ERROR CONSTRUCTORS - Create structured errors
// ====================================================================================

// NewTriggerPointError creates error for columns with trigger_columns
func NewTriggerPointError(columnID, columnName string, triggerColumnIDs []string, triggerColumnNames []string) *ColumnDeletionError {
	message := fmt.Sprintf("Cannot delete column '%s' because it triggers %d other column(s)",
		columnName, len(triggerColumnNames))

	// Build dependent columns array - IDs and names are guaranteed to be aligned
	dependentColumns := []ColumnDependency{}
	for i := range triggerColumnIDs {
		dependentColumns = append(dependentColumns, ColumnDependency{
			ColumnID:       triggerColumnIDs[i],
			ColumnName:     triggerColumnNames[i],
			DisplayName:    triggerColumnNames[i],
			DependencyType: DependencyTypeTriggeredBy,
		})
	}

	return &ColumnDeletionError{
		Code:             ErrorCodeColumnHasTriggers,
		Message:          message,
		ColumnID:         columnID,
		ColumnName:       columnName,
		DependentColumns: dependentColumns,
	}
}
