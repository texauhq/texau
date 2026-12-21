package services

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// convertTableToNodes converts a TableInstance with its columns into an array of Nodes
func (s *service) convertTableToNodes(ctx context.Context, table *models.TableInstance) ([]data.Node, string, error) {
	if table == nil {
		return nil, "", fmt.Errorf("table instance is nil")
	}

	if len(table.Columns) == 0 {
		return nil, "", fmt.Errorf("table has no columns")
	}

	// Build UUID to key mapping from ColumnMapping (with fallback to table.Columns)
	keyMap, err := buildColumnKeyMap(table.ColumnMapping, table.Columns)
	if err != nil {
		return nil, "", fmt.Errorf("failed to build column key map: %w", err)
	}

	// Build parent-child relationships for multi-output processors, waterfall, and webhook
	parentChildMap, childColumnIDs, waterfallParentMap, webhookParentMap := buildParentChildMap(table.Columns)

	// Build child-to-parent key mapping for reference conversion
	// Also build multi-output child to field name mapping for input_mapping conversion
	childToParentKeyMap, multiOutputChildToFieldMap := buildChildToParentKeyMap(parentChildMap, table.Columns, keyMap, waterfallParentMap, webhookParentMap)

	// Sort columns by columnOrder to maintain sequence (excluding child columns)
	sortedColumns := make([]models.TableColumn, 0, len(table.Columns))
	for _, column := range table.Columns {
		// Skip child columns - they will be recreated by clone flow
		if childColumnIDs[column.ID] {
			continue
		}
		sortedColumns = append(sortedColumns, column)
	}
	sort.Slice(sortedColumns, func(i, j int) bool {
		return sortedColumns[i].ColumnOrder < sortedColumns[j].ColumnOrder
	})

	// Convert each column to a Node
	nodes := make([]data.Node, 0, len(sortedColumns))
	for _, column := range sortedColumns {
		columnKey, ok := keyMap[column.ID]
		if !ok {
			return nil, "", fmt.Errorf("column %s (%s) not found in columnMapping", column.ID, column.ColumnName)
		}

		// Check if this is a waterfall parent (derived type that needs to be converted to processor)
		if providerColumns, isWaterfallParent := waterfallParentMap[column.ID]; isWaterfallParent {
			node, err := convertWaterfallParentToNode(&column, columnKey, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, providerColumns, webhookParentMap, table.Columns)
			if err != nil {
				return nil, "", fmt.Errorf("failed to convert waterfall parent column %s: %w", column.ID, err)
			}
			nodes = append(nodes, node)
		} else if childColumns, isParent := parentChildMap[column.ID]; isParent {
			// Multi-output parent (processor or datasource)
			// Extract output field keys from parent's output_mapping (keys are field names, values are child column UUIDs)
			selectedOutputFields := make([]string, 0)

			// Build a map of child column IDs for verification
			childColumnIDMap := make(map[string]bool)
			for _, childCol := range childColumns {
				childColumnIDMap[childCol.ID] = true
			}

			// Extract from parent's config output_mapping
			var parentConfig map[string]interface{}
			var err error
			if column.ColumnType == "datasource" {
				parentConfig, err = normalizeJSONBConfig(column.DatasourceConfig)
			} else {
				parentConfig, err = normalizeJSONBConfig(column.ProcessorConfig)
			}
			if err == nil {
				if outputMapping, ok := parentConfig["output_mapping"].(map[string]interface{}); ok {
					// Extract field names (keys) where the value (child column UUID) matches a child column
					for fieldName, childColumnID := range outputMapping {
						if childIDStr, ok := childColumnID.(string); ok {
							if childColumnIDMap[childIDStr] {
								selectedOutputFields = append(selectedOutputFields, fieldName)
							}
						}
					}
				}
			}

			// Sort for deterministic output
			sort.Strings(selectedOutputFields)

			node, err := convertColumnToNodeWithSelectedFields(ctx, s.repo, &column, columnKey, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, selectedOutputFields, webhookParentMap, table.Columns)
			if err != nil {
				return nil, "", fmt.Errorf("failed to convert column %s: %w", column.ID, err)
			}
			nodes = append(nodes, node)
		} else if column.ColumnType == "datasource" && column.WebhookConfigID != nil && *column.WebhookConfigID != "" {
			// Webhook datasource column
			node, err := convertWebhookDatasourceToNode(ctx, s.repo, &column, columnKey, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, table.Columns)
			if err != nil {
				return nil, "", fmt.Errorf("failed to convert webhook datasource column %s: %w", column.ID, err)
			}
			nodes = append(nodes, node)
		} else {
			// Regular column (no children or not a multi-output parent)
			node, err := convertColumnToNode(ctx, s.repo, &column, columnKey, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, table.Columns)
			if err != nil {
				return nil, "", fmt.Errorf("failed to convert column %s: %w", column.ID, err)
			}
			nodes = append(nodes, node)
		}
	}

	// Post-process: Update webhook parent nodes' trigger_columns based on dependencies
	updateWebhookTriggerColumns(nodes, keyMap, webhookParentMap, table.Columns)

	// Convert graph structure (replace UUIDs with keys)
	graphStructureJSON, err := convertGraphStructureToKeys(table.GraphStructure, keyMap)
	if err != nil {
		return nil, "", fmt.Errorf("failed to convert graph structure: %w", err)
	}

	return nodes, graphStructureJSON, nil
}

// buildColumnKeyMap builds a UUID to key mapping from the ColumnMapping JSONB and table columns
// ColumnMapping format: { "uuid": {"key": "linkedin_url", "sequence": 1}, ... }
// Also uses table.Columns as a fallback to ensure all columns are mapped
func buildColumnKeyMap(columnMapping models.JSONB, columns []models.TableColumn) (map[string]string, error) {
	keyMap := make(map[string]string)

	// First, build from ColumnMapping (primary source)
	for uuid, value := range columnMapping {
		// Each value should be a map with "key" and "sequence"
		valueMap, ok := value.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("invalid columnMapping entry for %s", uuid)
		}

		key, ok := valueMap["key"].(string)
		if !ok {
			return nil, fmt.Errorf("missing or invalid 'key' in columnMapping for %s", uuid)
		}

		keyMap[uuid] = key
	}

	// Add any columns not in ColumnMapping (fallback to ensure all columns are mapped)
	// Use ColumnName as the key for these columns
	for _, col := range columns {
		if _, exists := keyMap[col.ID]; !exists {
			keyMap[col.ID] = col.ColumnName
		}
	}

	return keyMap, nil
}

// buildParentChildMap builds a map of parent column ID -> child columns for multi-output processors
// Also identifies waterfall provider columns to skip, waterfall parents (derived type), and webhook parents
// Returns:
//   - parentChildMap: map[parentID][]childColumns (only multi-output processors)
//   - childColumnIDs: set of child column IDs to skip (multi-output children + waterfall providers + webhook children)
//   - waterfallParentMap: map[parentID][]providerColumns (derived type waterfall parents)
//   - webhookParentMap: set of webhook parent column IDs (datasource with WebhookConfigID)
func buildParentChildMap(columns []models.TableColumn) (map[string][]models.TableColumn, map[string]bool, map[string][]models.TableColumn, map[string]bool) {
	parentChildMap := make(map[string][]models.TableColumn)
	childColumnIDs := make(map[string]bool)
	waterfallParentMap := make(map[string][]models.TableColumn)
	webhookParentMap := make(map[string]bool)

	// Build a map of all columns by ID for quick lookup
	columnMap := make(map[string]*models.TableColumn)
	for i := range columns {
		columnMap[columns[i].ID] = &columns[i]
	}

	// Identify waterfall parent columns (processor type with waterfall_template_id)
	waterfallParentIDs := make(map[string]bool)
	for i := range columns {
		col := &columns[i]
		if isWaterfallParent(col) {
			waterfallParentIDs[col.ID] = true
		}
	}

	// Identify waterfall parent columns (derived type with WaterfallGroupID)
	waterfallDerivedParentIDs := make(map[string]bool)
	for i := range columns {
		col := &columns[i]
		if col.ColumnType == "derived" && col.WaterfallGroupID != nil && *col.WaterfallGroupID != "" {
			waterfallDerivedParentIDs[col.ID] = true
		}
	}

	// Identify webhook parent columns (datasource type with WebhookConfigID)
	for i := range columns {
		col := &columns[i]
		if col.ColumnType == "datasource" && col.WebhookConfigID != nil && *col.WebhookConfigID != "" {
			webhookParentMap[col.ID] = true
		}
	}

	// Group columns by parent
	childrenByParent := make(map[string][]models.TableColumn)
	for i := range columns {
		col := &columns[i]
		if col.ParentColumnID != nil && *col.ParentColumnID != "" {
			parentID := *col.ParentColumnID
			childrenByParent[parentID] = append(childrenByParent[parentID], *col)

			// Check if this is a waterfall provider column (processor type with waterfall_template_id)
			if waterfallParentIDs[parentID] {
				// This is a waterfall provider - mark it to skip
				childColumnIDs[col.ID] = true
			} else if waterfallDerivedParentIDs[parentID] {
				// This is a waterfall provider for a derived parent - mark it to skip
				childColumnIDs[col.ID] = true
			} else if webhookParentMap[parentID] {
				// This is a webhook child column - mark it to skip
				childColumnIDs[col.ID] = true
			} else {
				// Might be multi-output child - mark it for now, will validate later
				childColumnIDs[col.ID] = true
			}
		}
	}

	// Build waterfall parent map (derived type with provider columns)
	for parentID, children := range childrenByParent {
		if waterfallDerivedParentIDs[parentID] {
			// Filter to only include provider columns (processor type with matching WaterfallGroupID)
			parentCol := columnMap[parentID]
			if parentCol == nil {
				continue
			}
			parentWaterfallGroupID := *parentCol.WaterfallGroupID

			providerColumns := make([]models.TableColumn, 0)
			for _, child := range children {
				// Provider columns should be processor type and have matching WaterfallGroupID
				if child.ColumnType == "processor" && child.WaterfallGroupID != nil && *child.WaterfallGroupID == parentWaterfallGroupID {
					providerColumns = append(providerColumns, child)
				}
			}

			if len(providerColumns) > 0 {
				waterfallParentMap[parentID] = providerColumns
			}
		}
	}

	// Validate parent-child groups and build final map for multi-output processors
	for parentID, children := range childrenByParent {
		parentCol, exists := columnMap[parentID]
		if !exists {
			continue // Parent doesn't exist, skip
		}

		// Skip waterfall parents (both types) and webhook parents - they're handled separately
		if waterfallParentIDs[parentID] || waterfallDerivedParentIDs[parentID] || webhookParentMap[parentID] {
			continue
		}

		if isValidMultiOutputGroup(parentCol, children) {
			// Check if this is a multi-output processor group (not waterfall, not AI)
			parentChildMap[parentID] = children
		} else {
			// Not a valid multi-output group - remove children from skip list
			// (they might be regular columns with parent relationships)
			for _, child := range children {
				delete(childColumnIDs, child.ID)
			}
		}
	}

	return parentChildMap, childColumnIDs, waterfallParentMap, webhookParentMap
}

// isWaterfallParent checks if a column is a waterfall parent column
func isWaterfallParent(column *models.TableColumn) bool {
	// Must be processor type
	if column.ColumnType != "processor" {
		return false
	}

	// Check if it has waterfall_template_id in processor config
	processorConfig, err := normalizeJSONBConfig(column.ProcessorConfig)
	if err != nil {
		return false
	}

	if waterfallID, ok := processorConfig["waterfall_template_id"].(string); ok && waterfallID != "" {
		return true
	}

	return false
}

// buildChildToParentKeyMap builds a map from child column IDs to parent column keys.
// Handles multi-output processor children, waterfall provider columns, and webhook children.
// Also returns multiOutputChildToFieldMap which maps multi-output child column IDs to their action field names
func buildChildToParentKeyMap(parentChildMap map[string][]models.TableColumn, columns []models.TableColumn, keyMap map[string]string, waterfallParentMap map[string][]models.TableColumn, webhookParentMap map[string]bool) (map[string]string, map[string]string) {
	childToParentKeyMap := make(map[string]string)
	multiOutputChildToFieldMap := make(map[string]string)

	// Build a column map for quick lookup
	columnMap := make(map[string]*models.TableColumn)
	for i := range columns {
		columnMap[columns[i].ID] = &columns[i]
	}

	// Map multi-output processor children to parent keys AND build field name mapping
	for parentID, children := range parentChildMap {
		parentKey, exists := keyMap[parentID]
		if !exists {
			continue
		}

		// Get parent's output_mapping to find field name -> child ID mapping
		parentCol := columnMap[parentID]
		if parentCol != nil {
			// Read output_mapping from the correct config based on parent column type
			var parentConfig map[string]interface{}
			var cfgErr error

			if parentCol.ColumnType == "datasource" {
				parentConfig, cfgErr = normalizeJSONBConfig(parentCol.DatasourceConfig)
			} else {
				parentConfig, cfgErr = normalizeJSONBConfig(parentCol.ProcessorConfig)
			}

			if cfgErr == nil {
				if outputMapping, ok := parentConfig["output_mapping"].(map[string]interface{}); ok {
					// Build reverse mapping: child ID -> field name (keep original, don't normalize)
					for fieldName, childIDVal := range outputMapping {
						if childIDStr, ok := childIDVal.(string); ok {
							// Map child column ID to field name (original format, not normalized)
							multiOutputChildToFieldMap[childIDStr] = fieldName
						}
					}
				}
			}
		}

		// Map each child column ID to the parent's key (for depends_on/trigger_columns)
		for _, child := range children {
			childToParentKeyMap[child.ID] = parentKey
		}
	}

	// Map provider columns for processor-type waterfall parents
	for i := range columns {
		col := &columns[i]
		// Check if this is a waterfall provider column
		if col.ParentColumnID != nil && *col.ParentColumnID != "" {
			parentID := *col.ParentColumnID
			parentCol, exists := columnMap[parentID]
			if exists && isWaterfallParent(parentCol) {
				// This is a waterfall provider - map to parent key
				parentKey, exists := keyMap[parentID]
				if exists {
					childToParentKeyMap[col.ID] = parentKey
				}
			}
		}
	}

	// Map provider columns for derived-type waterfall parents
	for parentID, providerColumns := range waterfallParentMap {
		parentKey, exists := keyMap[parentID]
		if !exists {
			continue
		}

		for _, provider := range providerColumns {
			childToParentKeyMap[provider.ID] = parentKey
		}
	}

	// Map webhook children to their parent keys
	for i := range columns {
		col := &columns[i]
		if col.ParentColumnID != nil && *col.ParentColumnID != "" {
			parentID := *col.ParentColumnID
			if webhookParentMap[parentID] {
				// This is a webhook child - map to parent key
				parentKey, exists := keyMap[parentID]
				if exists {
					childToParentKeyMap[col.ID] = parentKey
				}
			}
		}
	}

	return childToParentKeyMap, multiOutputChildToFieldMap
}

// isValidMultiOutputGroup checks if a parent column and its children form a valid multi-output group
func isValidMultiOutputGroup(parent *models.TableColumn, children []models.TableColumn) bool {
	// Parent must be processor or datasource type
	if parent.ColumnType != "processor" && parent.ColumnType != "datasource" {
		return false
	}

	// Parent must have an action_id
	if parent.ActionID == nil || *parent.ActionID == "" {
		return false
	}

	// Check parent doesn't have waterfall_template_id (that's a different pattern)
	if parent.ColumnType == "processor" {
		processorConfig, err := normalizeJSONBConfig(parent.ProcessorConfig)
		if err == nil {
			if waterfallID, ok := processorConfig["waterfall_template_id"].(string); ok && waterfallID != "" {
				return false // This is a waterfall, not multi-output
			}
		}
	}

	// All children must be static type, have NO action_id, and have depends_on pointing to parent
	for _, child := range children {
		// Changed: children are now static type, not processor
		if child.ColumnType != "static" {
			return false
		}

		// Changed: children should NOT have action_id
		if child.ActionID != nil && *child.ActionID != "" {
			return false
		}

		// Verify child has ProcessorConfig with run_settings containing depends_on pointing to parent
		childProcessorConfig, err := normalizeJSONBConfig(child.ProcessorConfig)
		if err != nil {
			return false
		}

		if runSettings, ok := childProcessorConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				hasParentDependency := false
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok && depStr == parent.ID {
						hasParentDependency = true
						break
					}
				}
				if !hasParentDependency {
					return false
				}
			} else {
				return false
			}
		} else {
			return false
		}
	}

	return true
}

// convertColumnToNode converts a single TableColumn to a Node
func convertColumnToNode(ctx context.Context, repo data.RepositoryManager, column *models.TableColumn, columnKey string, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (data.Node, error) {
	node := data.Node{
		ID:               columnKey,
		Name:             column.DisplayName,
		Type:             column.ColumnType,
		IsInput:          column.ColumnType == "static",
		DataType:         column.DataType,
		DataSemanticType: getStringValue(column.DataSemanticType),
	}

	// Build ColumnConfig and RunSettings based on column type
	columnConfig, runSettings, err := extractColumnConfigAndRunSettings(ctx, repo, column, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, allColumns)
	if err != nil {
		return node, fmt.Errorf("failed to extract config for column %s: %w", column.ID, err)
	}

	node.ColumnConfig = columnConfig
	node.RunSettings = runSettings

	return node, nil
}

// convertWaterfallParentToNode converts a derived waterfall parent column to processor type
func convertWaterfallParentToNode(column *models.TableColumn, columnKey string, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, providerColumns []models.TableColumn, webhookParentMap map[string]bool, allColumns []models.TableColumn) (data.Node, error) {
	if len(providerColumns) == 0 {
		return data.Node{}, fmt.Errorf("waterfall parent must have at least one provider column")
	}

	// Use first provider column as source for config (they should all match)
	providerCol := &providerColumns[0]

	// Extract waterfall_template_id from provider column
	providerProcessorConfig, err := normalizeJSONBConfig(providerCol.ProcessorConfig)
	if err != nil {
		return data.Node{}, fmt.Errorf("failed to normalize provider processor config: %w", err)
	}

	waterfallTemplateID, ok := providerProcessorConfig["waterfall_template_id"].(string)
	if !ok || waterfallTemplateID == "" {
		return data.Node{}, fmt.Errorf("provider column missing waterfall_template_id")
	}

	// Extract cumulative input_mapping across all provider columns.
	// Waterfall doesn't use action schema, so pass empty map for selectDirectFields.
	// First provider wins on key conflicts to keep output deterministic.
	inputMapping := make(map[string]string)
	for i := range providerColumns {
		providerConfig, cfgErr := normalizeJSONBConfig(providerColumns[i].ProcessorConfig)
		if cfgErr != nil {
			continue
		}

		inputMappingRaw, ok := providerConfig["input_mapping"].(map[string]interface{})
		if !ok || len(inputMappingRaw) == 0 {
			continue
		}

		converted := convertMappingUUIDsToKeys(inputMappingRaw, keyMap, multiOutputChildToFieldMap, nil)
		for paramName, sourceKey := range converted {
			if sourceKey == "" {
				continue
			}
			if _, exists := inputMapping[paramName]; !exists {
				inputMapping[paramName] = sourceKey
			}
		}
	}

	// Extract output_mapping from all provider columns.
	// Multi-output waterfalls map action output fields to dedicated child columns.
	// Single-output waterfalls may map directly to the parent.
	outputMapping := make(map[string]string)
	for i := range providerColumns {
		providerConfig, cfgErr := normalizeJSONBConfig(providerColumns[i].ProcessorConfig)
		if cfgErr != nil {
			continue
		}
		outputMappingRaw, ok := providerConfig["output_mapping"].(map[string]interface{})
		if !ok || len(outputMappingRaw) == 0 {
			continue
		}

		converted := convertMappingUUIDsToKeys(outputMappingRaw, keyMap, multiOutputChildToFieldMap, nil)
		for fieldName, targetKey := range converted {
			if targetKey == "" {
				continue
			}
			if _, exists := outputMapping[fieldName]; !exists {
				outputMapping[fieldName] = targetKey
			}
		}
	}
	if len(outputMapping) == 0 {
		// Backward-compatible fallback if provider mapping is missing/invalid.
		// Keep existing single-output behavior.
		if outputMappingRaw, ok := providerProcessorConfig["output_mapping"].(map[string]interface{}); ok {
			for fieldName := range outputMappingRaw {
				outputMapping[fieldName] = columnKey
				break
			}
		}
	}

	// Extract run_settings from provider column
	var runSettings *data.RunSettings
	if providerRSData, ok := providerProcessorConfig["run_settings"]; ok {
		rs, err := extractRunSettings(providerRSData, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
		if err != nil {
			return data.Node{}, fmt.Errorf("failed to extract run settings from provider: %w", err)
		}
		runSettings = rs
	}

	// Create node as processor type (not derived)
	node := data.Node{
		ID:               columnKey,
		Name:             column.DisplayName,
		Type:             "processor", // Convert from derived to processor
		IsInput:          false,
		DataType:         column.DataType,
		DataSemanticType: getStringValue(column.DataSemanticType),
		ColumnConfig: &data.ColumnConfig{
			ActionID:            nil, // null for waterfall parents
			WaterfallTemplateID: waterfallTemplateID,
			InputMapping:        inputMapping,
			OutputMapping:       outputMapping,
			SelectedOutputFields: func() []string {
				fields := make([]string, 0, len(outputMapping))
				for fieldName := range outputMapping {
					fields = append(fields, fieldName)
				}
				sort.Strings(fields)
				return fields
			}(),
		},
		RunSettings: runSettings,
	}

	// Ensure run_conditions is null (not empty string) if not set
	if runSettings != nil && runSettings.RunConditions != nil {
		if strVal, ok := runSettings.RunConditions.(string); ok && strVal == "" {
			runSettings.RunConditions = nil
		}
	}

	return node, nil
}

// convertColumnToNodeWithSelectedFields converts a parent column with selected output fields
func convertColumnToNodeWithSelectedFields(ctx context.Context, repo data.RepositoryManager, column *models.TableColumn, columnKey string, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, selectedOutputFields []string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (data.Node, error) {
	node, err := convertColumnToNode(ctx, repo, column, columnKey, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, allColumns)
	if err != nil {
		return node, err
	}

	// Set selected_output_fields in ColumnConfig
	if node.ColumnConfig == nil {
		node.ColumnConfig = &data.ColumnConfig{}
	}
	node.ColumnConfig.SelectedOutputFields = selectedOutputFields

	// Clear output_mapping - clone flow will automatically add "success" mapping for action-based columns
	node.ColumnConfig.OutputMapping = nil

	return node, nil
}

// convertWebhookDatasourceToNode converts a webhook datasource column to a Node
func convertWebhookDatasourceToNode(ctx context.Context, repo data.RepositoryManager, column *models.TableColumn, columnKey string, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (data.Node, error) {
	// Fetch webhook config
	webhookConfig, err := repo.GetWebhookByColumnID(ctx, column.ID)
	if err != nil {
		return data.Node{}, fmt.Errorf("failed to get webhook config: %w", err)
	}
	if webhookConfig == nil {
		return data.Node{}, fmt.Errorf("webhook config not found for column %s", column.ID)
	}

	// Find child columns for this webhook parent
	childColumns := make([]models.TableColumn, 0)
	for i := range allColumns {
		col := &allColumns[i]
		if col.ParentColumnID != nil && *col.ParentColumnID == column.ID {
			childColumns = append(childColumns, *col)
		}
	}

	// Convert webhook config to template format
	webhookTemplateConfig, err := convertWebhookConfigToTemplate(webhookConfig, keyMap, childColumns)
	if err != nil {
		return data.Node{}, fmt.Errorf("failed to convert webhook config: %w", err)
	}

	// Extract run_settings from DatasourceConfig (if present)
	var runSettings *data.RunSettings
	if column.DatasourceConfig != nil {
		configMap, err := normalizeJSONBConfig(column.DatasourceConfig)
		if err == nil {
			if rsData, ok := configMap["run_settings"]; ok {
				rs, err := extractRunSettings(rsData, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
				if err == nil {
					runSettings = rs
				}
			}
		}
	}

	// Create node with is_input = true
	node := data.Node{
		ID:               columnKey,
		Name:             column.DisplayName,
		Type:             "datasource",
		IsInput:          true, // Webhook columns are inputs
		DataType:         column.DataType,
		DataSemanticType: getStringValue(column.DataSemanticType),
		ColumnConfig: &data.ColumnConfig{
			Type:    "webhook",
			Webhook: webhookTemplateConfig,
		},
		RunSettings: runSettings,
	}

	return node, nil
}

// convertWebhookConfigToTemplate converts models.WebhookConfig to data.WebhookConfig for template
func convertWebhookConfigToTemplate(webhookConfig *models.WebhookConfig, keyMap map[string]string, childColumns []models.TableColumn) (*data.WebhookConfig, error) {
	// Convert auth
	var auth *data.WebhookAuth
	if len(webhookConfig.Auth) > 0 {
		authType, _ := webhookConfig.Auth["type"].(string)
		auth = &data.WebhookAuth{
			Type: authType,
		}
		if hmacKeyName, ok := webhookConfig.Auth["hmac_key_name"].(string); ok {
			auth.HmacKeyName = hmacKeyName
		}
		if apiKeyName, ok := webhookConfig.Auth["api_key_name"].(string); ok {
			auth.ApiKeyName = apiKeyName
		}
	}

	// Convert event
	var event *data.WebhookEvent
	if len(webhookConfig.Event) > 0 {
		eventType, _ := webhookConfig.Event["event_type"].(string)
		event = &data.WebhookEvent{
			EventType: eventType,
		}
		if upsertKeyRaw, ok := webhookConfig.Event["upsert_key"].([]interface{}); ok {
			upsertKey := make([]string, 0, len(upsertKeyRaw))
			for _, key := range upsertKeyRaw {
				if keyStr, ok := key.(string); ok {
					upsertKey = append(upsertKey, keyStr)
				}
			}
			event.UpsertKey = upsertKey
		}
	}

	// Convert body_mapping: from {"messy_url": "{{uuid}}"} to {"messy_url": {"name": "...", "data_type": "...", "data_semantic_type": "..."}}
	bodyMapping := make(map[string]interface{})
	if len(webhookConfig.BodyMapping) > 0 {
		// Create a map of child columns by UUID for quick lookup
		childColumnMap := make(map[string]*models.TableColumn)
		for i := range childColumns {
			childColumnMap[childColumns[i].ID] = &childColumns[i]
		}

		// Extract UUIDs from body_mapping and find child columns
		uuidRegex := regexp.MustCompile(`\{\{([^}]+)\}\}`)

		for fieldKey, value := range webhookConfig.BodyMapping {
			valueStr, ok := value.(string)
			if !ok {
				continue
			}

			// Extract UUID from {{uuid}} format
			matches := uuidRegex.FindStringSubmatch(valueStr)
			if len(matches) < 2 {
				continue
			}
			columnUUID := matches[1]

			// Find child column with this UUID
			childCol, exists := childColumnMap[columnUUID]
			if !exists {
				continue
			}

			// Build body_mapping structure with child column metadata
			bodyMappingField := map[string]interface{}{
				"name":      childCol.DisplayName,
				"data_type": childCol.DataType,
			}
			if childCol.DataSemanticType != nil && *childCol.DataSemanticType != "" {
				bodyMappingField["data_semantic_type"] = *childCol.DataSemanticType
			}
			bodyMapping[fieldKey] = bodyMappingField
		}
	}

	// Convert validation_schema to string
	validationSchemaStr := ""
	if schema := effectiveWebhookSchema(webhookConfig); len(schema) > 0 {
		schemaBytes, err := json.Marshal(schema)
		if err == nil {
			validationSchemaStr = string(schemaBytes)
		}
	}

	// Convert examplePayload to body_example string
	bodyExampleStr := ""
	if len(webhookConfig.ExamplePayload) > 0 {
		exampleBytes, err := json.Marshal(webhookConfig.ExamplePayload)
		if err == nil {
			bodyExampleStr = string(exampleBytes)
		}
	}

	config := &data.WebhookConfig{
		IsActive:         webhookConfig.IsActive,
		Auth:             auth,
		Event:            event,
		BodyExample:      bodyExampleStr,
		BodyMapping:      bodyMapping,
		ValidationSchema: validationSchemaStr,
	}
	return sanitizeTemplateConfig("webhook", config)
}

func sanitizeTemplateConfig[T any](key string, config T) (T, error) {
	raw := responses.RedactStoredConfig(map[string]T{key: config})
	var sanitized map[string]T
	if err := json.Unmarshal(raw, &sanitized); err != nil {
		var zero T
		return zero, fmt.Errorf("failed to sanitize template %s: %w", key, err)
	}
	return sanitized[key], nil
}

// extractColumnConfigAndRunSettings extracts ColumnConfig and RunSettings from a TableColumn
func extractColumnConfigAndRunSettings(ctx context.Context, repo data.RepositoryManager, column *models.TableColumn, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (*data.ColumnConfig, *data.RunSettings, error) {
	var columnConfig *data.ColumnConfig
	var runSettings *data.RunSettings

	switch column.ColumnType {
	case "processor":
		if column.ProcessorConfig != nil {
			config, rs, err := extractProcessorConfig(ctx, repo, column.ProcessorConfig, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, allColumns)
			if err != nil {
				return nil, nil, err
			}
			columnConfig = config
			runSettings = rs
		}

	case "derived":
		if column.DerivedConfig != nil {
			config, rs, err := extractDerivedConfig(column.DerivedConfig, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, allColumns)
			if err != nil {
				return nil, nil, err
			}
			columnConfig = config
			runSettings = rs
		}

	case "datasource":
		if column.DatasourceConfig != nil {
			config, rs, err := extractDatasourceConfig(column.DatasourceConfig, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, allColumns)
			if err != nil {
				return nil, nil, err
			}
			columnConfig = config
			runSettings = rs
		}

	case "out":
		if column.OutConfig != nil {
			config, rs, err := extractOutConfig(column.OutConfig, keyMap, childToParentKeyMap, multiOutputChildToFieldMap, webhookParentMap, allColumns)
			if err != nil {
				return nil, nil, err
			}
			columnConfig = config
			runSettings = rs
		}

	case "static":
		// Static columns may have run_settings in ProcessorConfig
		if column.ProcessorConfig != nil {
			configMap, err := normalizeJSONBConfig(column.ProcessorConfig)
			if err == nil {
				if rsData, exists := configMap["run_settings"]; exists {
					rs, err := extractRunSettings(rsData, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
					if err != nil {
						return nil, nil, err
					}
					runSettings = rs
				}
			}
			// If normalization fails, just skip run_settings (not critical for static columns)
		}
	}

	// Clear accountId if present in columnConfig
	if columnConfig != nil {
		columnConfig.AccountID = ""
	}

	return columnConfig, runSettings, nil
}

// normalizeJSONBConfig normalizes various JSONB formats (map, []byte, string, json.RawMessage) to map[string]interface{}
func normalizeJSONBConfig(config interface{}) (map[string]interface{}, error) {
	// Handle pointer to interface{} (common with GORM JSONB fields)
	if ptr, ok := config.(*interface{}); ok {
		if ptr == nil {
			return nil, fmt.Errorf("config is nil pointer")
		}
		// Dereference and recursively process
		return normalizeJSONBConfig(*ptr)
	}

	switch v := config.(type) {
	case map[string]interface{}:
		// Already parsed
		return v, nil
	case []byte:
		// Raw JSON bytes - unmarshal
		var configMap map[string]interface{}
		if err := json.Unmarshal(v, &configMap); err != nil {
			return nil, fmt.Errorf("failed to unmarshal config: %w", err)
		}
		return configMap, nil
	case string:
		// JSON string - unmarshal
		var configMap map[string]interface{}
		if err := json.Unmarshal([]byte(v), &configMap); err != nil {
			return nil, fmt.Errorf("failed to unmarshal config: %w", err)
		}
		return configMap, nil
	case json.RawMessage:
		// json.RawMessage (which is []byte) - unmarshal
		var configMap map[string]interface{}
		if err := json.Unmarshal(v, &configMap); err != nil {
			return nil, fmt.Errorf("failed to unmarshal config: %w", err)
		}
		return configMap, nil
	default:
		return nil, fmt.Errorf("invalid config format: expected map, []byte, string, or json.RawMessage, got %T", config)
	}
}

// extractProcessorConfig extracts ColumnConfig and RunSettings from ProcessorConfig
func extractProcessorConfig(ctx context.Context, repo data.RepositoryManager, processorConfig interface{}, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (*data.ColumnConfig, *data.RunSettings, error) {
	configMap, err := normalizeJSONBConfig(processorConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid processor config format: %w", err)
	}

	config := &data.ColumnConfig{}

	// Extract action_id and identify select/dynamic_select fields
	var selectDirectFields map[string]bool
	if actionID, ok := configMap["action_id"].(string); ok && actionID != "" {
		config.ActionID = &actionID

		// Fetch ActionRegistry to get InputParameterSchema
		if repo != nil {
			if actionRegistry, err := repo.GetActionByID(ctx, actionID); err == nil {
				// Convert JSONBRaw ([]byte) to string
				inputParamSchemaStr := string(actionRegistry.InputParameterSchema)
				selectDirectFields = models.DirectValueInputFields(inputParamSchemaStr)
			}
		}
	}

	// Extract waterfall_template_id
	if waterfallID, ok := configMap["waterfall_template_id"].(string); ok {
		config.WaterfallTemplateID = waterfallID
	}

	// Extract prompt_id (required for AI columns)
	// Note: prompt_config is NOT stored in template - clone flow will build it from prompt_id
	isAIColumn := false
	if promptID, ok := configMap["prompt_id"].(string); ok && promptID != "" {
		config.PromptID = promptID
		isAIColumn = true
		// Don't extract prompt_config - clone flow will fetch prompt and build prompt_config
		// This ensures cloned columns always use current prompt data, not a snapshot
	}

	// Extract input_mapping and convert UUIDs to keys
	// For multi-output children, uses field names to match what clone flow generates
	if inputMapping, ok := configMap["input_mapping"].(map[string]interface{}); ok {
		config.InputMapping = convertMappingUUIDsToKeys(inputMapping, keyMap, multiOutputChildToFieldMap, selectDirectFields)
	}

	// Skip output_mapping for AI columns - clone flow will generate a self-mapping.
	// Only extract output_mapping for non-AI processor columns (multi-output, etc.)
	if !isAIColumn {
		// Extract output_mapping and convert UUIDs to keys (only for non-AI columns)
		// Output mapping doesn't use select fields, so pass empty map
		if outputMapping, ok := configMap["output_mapping"].(map[string]interface{}); ok {
			config.OutputMapping = convertMappingUUIDsToKeys(outputMapping, keyMap, multiOutputChildToFieldMap, nil)
		}
	}
	// For AI columns, output_mapping is not stored in template.
	// Clone flow will build a single-column self mapping.

	// Extract http_endpoint config (HTTP processor columns).
	// Work directly on the map to avoid body type issues (body can be a string or a JSON object).
	if httpEndpointRaw, ok := configMap["http_endpoint"]; ok && httpEndpointRaw != nil {
		ep, ok := httpEndpointRaw.(map[string]interface{})
		if !ok {
			return nil, nil, fmt.Errorf("failed to extract http_endpoint: unexpected type %T", httpEndpointRaw)
		}

		headers, _ := ep["headers"].(map[string]interface{})
		// Keep the original headers for placeholder recovery. Scrub all other
		// endpoint fields before converting the config into a shareable template.
		ep, err = sanitizeTemplateConfig("http_endpoint", ep)
		if err != nil {
			return nil, nil, err
		}
		httpEndpointCfg := data.HTTPEndpointConfig{}

		if v, ok := ep["url"].(string); ok {
			httpEndpointCfg.URL = convertFormulaUUIDsToKeys(v, keyMap, multiOutputChildToFieldMap)
		}
		if v, ok := ep["method"].(string); ok {
			httpEndpointCfg.Method = v
		}
		if v, ok := ep["timeout"].(float64); ok {
			httpEndpointCfg.Timeout = int(v)
		}
		if v, ok := ep["rate_limit_per_minute"].(float64); ok {
			httpEndpointCfg.RateLimitPerMinute = int(v)
		}

		// Headers: map[string]interface{} → map[string]string with UUID→key conversion.
		// Encrypted headers are decrypted first so {{uuid}} references are converted to {{key}};
		// static secrets (values without {{...}} references) and undecryptable ciphertexts are
		// cleared so raw enc:v1: ciphertexts or secrets are never exported into TableTemplate.
		if len(headers) > 0 {
			httpEndpointCfg.Headers = make(map[string]string, len(headers))
			for k, v := range headers {
				s, ok := v.(string)
				if !ok {
					continue
				}
				if strings.HasPrefix(s, "enc:") {
					decrypted, err := utils.DecryptStrict(s)
					if err != nil {
						httpEndpointCfg.Headers[k] = ""
						continue
					}
					s = decrypted
				}
				if responses.IsPureHeaderPlaceholder(s) {
					httpEndpointCfg.Headers[k] = convertFormulaUUIDsToKeys(s, keyMap, multiOutputChildToFieldMap)
				} else {
					httpEndpointCfg.Headers[k] = ""
				}
			}
		}

		// Body: may be a string or a JSON object — preserve as-is after UUID→key conversion
		if bodyRaw, exists := ep["body"]; exists && bodyRaw != nil {
			switch b := bodyRaw.(type) {
			case string:
				httpEndpointCfg.Body, _ = json.Marshal(convertFormulaUUIDsToKeys(b, keyMap, multiOutputChildToFieldMap))
			default:
				// JSON object or array — re-marshal to RawMessage, then do string substitution
				bodyBytes, err := json.Marshal(b)
				if err != nil {
					return nil, nil, fmt.Errorf("failed to marshal http_endpoint body: %w", err)
				}
				httpEndpointCfg.Body = json.RawMessage(
					convertFormulaUUIDsToKeys(string(bodyBytes), keyMap, multiOutputChildToFieldMap),
				)
			}
		}

		// QueryParams
		if qp, ok := ep["query_params"].(map[string]interface{}); ok {
			httpEndpointCfg.QueryParams = make(map[string]string, len(qp))
			for k, v := range qp {
				if s, ok := v.(string); ok {
					httpEndpointCfg.QueryParams[k] = convertFormulaUUIDsToKeys(s, keyMap, multiOutputChildToFieldMap)
				}
			}
		}

		// PathParams
		if pp, ok := ep["path_params"].(map[string]interface{}); ok {
			httpEndpointCfg.PathParams = make(map[string]string, len(pp))
			for k, v := range pp {
				if s, ok := v.(string); ok {
					httpEndpointCfg.PathParams[k] = convertFormulaUUIDsToKeys(s, keyMap, multiOutputChildToFieldMap)
				}
			}
		}

		config.HTTPEndpoint = &httpEndpointCfg
	}

	// Extract run_settings
	var runSettings *data.RunSettings
	if rsData, ok := configMap["run_settings"]; ok {
		rs, err := extractRunSettings(rsData, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
		if err != nil {
			return nil, nil, err
		}
		runSettings = rs
	}

	return config, runSettings, nil
}

// extractDerivedConfig extracts ColumnConfig and RunSettings from DerivedConfig
func extractDerivedConfig(derivedConfig interface{}, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (*data.ColumnConfig, *data.RunSettings, error) {
	configMap, err := normalizeJSONBConfig(derivedConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid derived config format: %w", err)
	}

	config := &data.ColumnConfig{}

	// Extract formula and convert UUID references to keys
	if formula, ok := configMap["formula"].(string); ok {
		config.Formula = convertFormulaUUIDsToKeys(formula, keyMap, multiOutputChildToFieldMap)
	}

	// Extract run_settings
	var runSettings *data.RunSettings
	if rsData, ok := configMap["run_settings"]; ok {
		rs, err := extractRunSettings(rsData, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
		if err != nil {
			return nil, nil, err
		}
		runSettings = rs
	}

	return config, runSettings, nil
}

// extractDatasourceConfig extracts ColumnConfig and RunSettings from DatasourceConfig
func extractDatasourceConfig(datasourceConfig interface{}, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (*data.ColumnConfig, *data.RunSettings, error) {
	configMap, err := normalizeJSONBConfig(datasourceConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid datasource config format: %w", err)
	}

	config := &data.ColumnConfig{}

	// Extract action_id
	if actionID, ok := configMap["action_id"].(string); ok && actionID != "" {
		config.ActionID = &actionID
	}

	// Extract input_mapping
	if inputMapping, ok := configMap["input_mapping"].(map[string]interface{}); ok {
		// Datasource input_mapping stores direct values, not column references
		directValues := make(map[string]string, len(inputMapping))
		for key, value := range inputMapping {
			if valueStr, ok := value.(string); ok {
				directValues[key] = valueStr
				continue
			}
			directValues[key] = fmt.Sprintf("%v", value)
		}
		config.InputMapping = directValues
	}

	// Extract output_mapping
	// Datasource output_mapping doesn't use select fields, so pass empty map
	if outputMapping, ok := configMap["output_mapping"].(map[string]interface{}); ok {
		config.OutputMapping = convertMappingUUIDsToKeys(outputMapping, keyMap, multiOutputChildToFieldMap, nil)
	}

	// Extract run_settings
	var runSettings *data.RunSettings
	if rsData, ok := configMap["run_settings"]; ok {
		rs, err := extractRunSettings(rsData, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
		if err != nil {
			return nil, nil, err
		}
		runSettings = rs
	}

	return config, runSettings, nil
}

// extractOutConfig extracts ColumnConfig and RunSettings from OutConfig
func extractOutConfig(outConfig interface{}, keyMap map[string]string, childToParentKeyMap map[string]string, multiOutputChildToFieldMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (*data.ColumnConfig, *data.RunSettings, error) {
	configMap, err := normalizeJSONBConfig(outConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid out config format: %w", err)
	}

	config := &data.ColumnConfig{}

	// Check if this is an outgoing webhook config (type == "OUTGOING")
	if webhookType, ok := configMap["type"].(string); ok && webhookType == "OUTGOING" {
		configMap, err = sanitizeTemplateConfig("outConfig", configMap)
		if err != nil {
			return nil, nil, err
		}

		// Extract outgoing webhook config fields
		webhookConfig := &data.WebhookConfig{}

		// Extract enabled from isActive
		if isActive, ok := configMap["isActive"].(bool); ok {
			webhookConfig.IsActive = isActive
		}

		// Extract URL
		if url, ok := configMap["url"].(string); ok {
			webhookConfig.URL = url
		}

		// Extract method
		if method, ok := configMap["method"].(string); ok {
			webhookConfig.Method = method
		}

		// Extract auth
		if authData, ok := configMap["auth"].(map[string]interface{}); ok {
			auth := &data.WebhookAuth{}
			if authType, ok := authData["type"].(string); ok {
				auth.Type = authType
			}
			if hmacKeyName, ok := authData["hmac_key_name"].(string); ok {
				auth.HmacKeyName = hmacKeyName
			}
			if apiKeyName, ok := authData["api_key_name"].(string); ok {
				auth.ApiKeyName = apiKeyName
			}
			webhookConfig.Auth = auth
		}

		// Extract validation schema
		if validationSchema, ok := configMap["validationSchema"].(map[string]interface{}); ok {
			if schemaBytes, err := json.Marshal(validationSchema); err == nil {
				webhookConfig.ValidationSchema = string(schemaBytes)
			}
		}

		// Extract event if present
		if eventData, ok := configMap["event"].(map[string]interface{}); ok {
			event := &data.WebhookEvent{}
			if eventType, ok := eventData["event_type"].(string); ok {
				event.EventType = eventType
			}
			if upsertKeyRaw, ok := eventData["upsert_key"].([]interface{}); ok {
				upsertKey := make([]string, 0, len(upsertKeyRaw))
				for _, key := range upsertKeyRaw {
					if keyStr, ok := key.(string); ok {
						upsertKey = append(upsertKey, keyStr)
					}
				}
				event.UpsertKey = upsertKey
			}
			webhookConfig.Event = event
		}

		// Extract and convert body mapping (convert UUIDs to keys)
		if bodyMapping, ok := configMap["bodyMapping"].(map[string]interface{}); ok {
			// Convert body mapping values from {{uuid}} to {{key}} format
			convertedBodyMapping := make(map[string]interface{})
			for key, value := range bodyMapping {
				if valueStr, ok := value.(string); ok {
					// Use convertFormulaUUIDsToKeys to convert {{uuid}} patterns to {{key}}
					convertedValue := convertFormulaUUIDsToKeys(valueStr, keyMap, multiOutputChildToFieldMap)
					convertedBodyMapping[key] = convertedValue
				} else {
					// Keep non-string values as-is
					convertedBodyMapping[key] = value
				}
			}
			webhookConfig.BodyMapping = convertedBodyMapping
		}

		// Extract example payload
		if examplePayload, ok := configMap["examplePayload"].(map[string]interface{}); ok {
			if payloadBytes, err := json.Marshal(examplePayload); err == nil {
				webhookConfig.BodyExample = string(payloadBytes)
			}
		}

		// Store in OutConfigWebhook field for use during clone
		config.OutConfigWebhook = webhookConfig
	}

	// Extract action_id
	if actionID, ok := configMap["action_id"].(string); ok && actionID != "" {
		config.ActionID = &actionID
	}

	// Extract input_mapping
	// Out config doesn't have action_id context, so pass empty map for selectDirectFields
	if inputMapping, ok := configMap["input_mapping"].(map[string]interface{}); ok {
		config.InputMapping = convertMappingUUIDsToKeys(inputMapping, keyMap, multiOutputChildToFieldMap, nil)
	}

	// Extract output_mapping
	// Out config output_mapping doesn't use select fields, so pass empty map
	if outputMapping, ok := configMap["output_mapping"].(map[string]interface{}); ok {
		config.OutputMapping = convertMappingUUIDsToKeys(outputMapping, keyMap, multiOutputChildToFieldMap, nil)
	}

	// Extract run_settings
	var runSettings *data.RunSettings
	if rsData, ok := configMap["run_settings"]; ok {
		rs, err := extractRunSettings(rsData, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
		if err != nil {
			return nil, nil, err
		}
		runSettings = rs
	}

	return config, runSettings, nil
}

// extractRunSettings extracts RunSettings from run_settings data
func extractRunSettings(rsData interface{}, keyMap map[string]string, childToParentKeyMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) (*data.RunSettings, error) {
	rsMap, ok := rsData.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid run_settings format")
	}

	runSettings := &data.RunSettings{}

	switch rc := rsMap["run_conditions"].(type) {
	case string:
		if rc != "" {
			runSettings.RunConditions = rc
		}
		// empty string → nil (zero value)
	case map[string]interface{}:
		// JSON object (AdvancedFilter): translate columnId UUIDs → template keys
		runSettings.RunConditions = translateRunConditionsColumnIDsToKeys(rc, keyMap)
		// nil / missing → RunConditions stays nil
	}

	if autoTrigger, ok := rsMap["auto_trigger"].(bool); ok {
		runSettings.AutoTrigger = autoTrigger
	}

	// Extract depends_on and convert UUIDs to keys (keep webhook child keys, use parent key for other children)
	if dependsOn, ok := rsMap["depends_on"].([]interface{}); ok {
		runSettings.DependsOn = convertArrayUUIDsToKeysWithParentMapping(dependsOn, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
	}

	// Extract trigger_columns and convert UUIDs to keys (keep webhook child keys, use parent key for other children)
	if triggerColumns, ok := rsMap["trigger_columns"].([]interface{}); ok {
		runSettings.TriggerColumns = convertArrayUUIDsToKeysWithParentMapping(triggerColumns, keyMap, childToParentKeyMap, webhookParentMap, allColumns)
	}

	return runSettings, nil
}

// translateRunConditionsColumnIDsToKeys recursively walks a run_conditions structure
// and replaces every "columnId" UUID with its template key from keyMap.
func translateRunConditionsColumnIDsToKeys(v interface{}, keyMap map[string]string) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{}, len(val))
		for k, child := range val {
			if k == "columnId" {
				if uuid, ok := child.(string); ok {
					if key, found := keyMap[uuid]; found {
						result[k] = key
						continue
					}
				}
			}
			result[k] = translateRunConditionsColumnIDsToKeys(child, keyMap)
		}
		return result
	case []interface{}:
		result := make([]interface{}, len(val))
		for i, item := range val {
			result[i] = translateRunConditionsColumnIDsToKeys(item, keyMap)
		}
		return result
	default:
		return v
	}
}

// convertMappingUUIDsToKeys converts a map[string]interface{} where values are UUIDs to use column keys
// For multi-output children, uses the action field name (from multiOutputChildToFieldMap) instead of column key
// This ensures template input_mapping references match what clone flow generates
// selectDirectFields: map of field names that use direct mapping (select/dynamic_select types) - preserves direct values
func convertMappingUUIDsToKeys(mapping map[string]interface{}, keyMap map[string]string, multiOutputChildToFieldMap map[string]string, selectDirectFields map[string]bool) map[string]string {
	result := make(map[string]string)
	for key, value := range mapping {
		if strValue, ok := value.(string); ok {
			// Check if this field uses direct mapping (select/dynamic_select)
			if selectDirectFields != nil && selectDirectFields[key] {
				// Preserve direct string value for select/dynamic_select fields
				result[key] = strValue
				continue
			}

			// First check if this is a multi-output child - use field name
			// This ensures the template uses action field names that clone flow will generate
			if fieldName, isMultiOutputChild := multiOutputChildToFieldMap[strValue]; isMultiOutputChild {
				result[key] = fieldName
			} else if columnKey, exists := keyMap[strValue]; exists {
				// Regular column - use its key from keyMap
				result[key] = columnKey
			} else {
				result[key] = strValue
			}
		}
	}
	return result
}

// convertArrayUUIDsToKeysWithParentMapping converts array of UUIDs to keys, using parent key if child.
// For webhook children, keeps the child key instead of replacing with parent key.
func convertArrayUUIDsToKeysWithParentMapping(arr []interface{}, keyMap map[string]string, childToParentKeyMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) []string {
	result := make([]string, 0, len(arr))

	// Build a map of webhook child IDs for quick lookup
	webhookChildIDs := make(map[string]bool)
	for i := range allColumns {
		col := &allColumns[i]
		if col.ParentColumnID != nil && *col.ParentColumnID != "" {
			parentID := *col.ParentColumnID
			if webhookParentMap[parentID] {
				webhookChildIDs[col.ID] = true
			}
		}
	}

	for _, item := range arr {
		if strValue, ok := item.(string); ok {
			// Check if it's a webhook child - keep child key
			if webhookChildIDs[strValue] {
				if columnKey, exists := keyMap[strValue]; exists {
					result = append(result, columnKey)
				} else {
					result = append(result, strValue)
				}
			} else if parentKey, isChild := childToParentKeyMap[strValue]; isChild {
				// Other child columns (multi-output, waterfall) - use parent key
				result = append(result, parentKey)
			} else if columnKey, exists := keyMap[strValue]; exists {
				// Regular column - use its key
				result = append(result, columnKey)
			} else {
				// Not found, keep as is
				result = append(result, strValue)
			}
		}
	}
	return result
}

// updateWebhookTriggerColumns updates webhook parent nodes' trigger_columns based on dependencies
func updateWebhookTriggerColumns(nodes []data.Node, keyMap map[string]string, webhookParentMap map[string]bool, allColumns []models.TableColumn) {
	// Build map: webhook child key → webhook parent key
	webhookChildToParentKey := make(map[string]string)
	for i := range allColumns {
		col := &allColumns[i]
		if col.ParentColumnID != nil && *col.ParentColumnID != "" {
			parentID := *col.ParentColumnID
			if webhookParentMap[parentID] {
				// This is a webhook child
				childKey, childExists := keyMap[col.ID]
				parentKey, parentExists := keyMap[parentID]
				if childExists && parentExists {
					webhookChildToParentKey[childKey] = parentKey
				}
			}
		}
	}

	// Build map: webhook parent key → set of dependent node keys
	webhookParentDependents := make(map[string]map[string]bool)
	for parentID := range webhookParentMap {
		parentKey, exists := keyMap[parentID]
		if exists {
			webhookParentDependents[parentKey] = make(map[string]bool)
		}
	}

	// Build a map of all node IDs for quick lookup
	nodeIDMap := make(map[string]*data.Node)
	for i := range nodes {
		nodeIDMap[nodes[i].ID] = &nodes[i]
	}

	// Iterate through all nodes to find dependencies on webhook parents/children
	for i := range nodes {
		node := &nodes[i]
		if node.RunSettings == nil || len(node.RunSettings.DependsOn) == 0 {
			continue
		}

		// Check each dependency
		for _, depKey := range node.RunSettings.DependsOn {
			// Check if dependency is a webhook parent
			if _, isWebhookParent := webhookParentDependents[depKey]; isWebhookParent {
				// This node depends on a webhook parent
				webhookParentDependents[depKey][node.ID] = true
			} else if parentKey, isWebhookChild := webhookChildToParentKey[depKey]; isWebhookChild {
				// This node depends on a webhook child - add to parent's trigger_columns
				// Initialize the nested map if it doesn't exist (prevents nil map assignment panic)
				if webhookParentDependents[parentKey] == nil {
					fmt.Printf("[WEBHOOK_FIX] Initializing nil map for parentKey=%s, depKey=%s, nodeID=%s\n", parentKey, depKey, node.ID)
					webhookParentDependents[parentKey] = make(map[string]bool)
				}
				webhookParentDependents[parentKey][node.ID] = true
			}
		}
	}

	// Update webhook parent nodes' trigger_columns
	for i := range nodes {
		node := &nodes[i]
		// Check if this is a webhook parent node
		if node.Type == "datasource" && node.ColumnConfig != nil && node.ColumnConfig.Type == "webhook" {
			dependentKeys, hasDependents := webhookParentDependents[node.ID]
			if !hasDependents {
				continue
			}

			// Ensure run_settings exists
			if node.RunSettings == nil {
				node.RunSettings = &data.RunSettings{
					DependsOn:      []string{},
					TriggerColumns: []string{},
					AutoTrigger:    false,
					RunConditions:  nil,
				}
			}

			// Build set of existing trigger_columns to avoid duplicates
			existingTriggers := make(map[string]bool)
			for _, trigger := range node.RunSettings.TriggerColumns {
				existingTriggers[trigger] = true
			}

			// Add new dependent columns (avoiding duplicates)
			for depKey := range dependentKeys {
				if !existingTriggers[depKey] {
					node.RunSettings.TriggerColumns = append(node.RunSettings.TriggerColumns, depKey)
					existingTriggers[depKey] = true
				}
			}
		}
	}
}

// convertFormulaUUIDsToKeys converts formula string replacing {{uuid}} with {{key}}
// For multi-output children, uses the action field name (from multiOutputChildToFieldMap) instead of column key
// This ensures template formula references match what clone flow generates
func convertFormulaUUIDsToKeys(formula string, keyMap map[string]string, multiOutputChildToFieldMap map[string]string) string {
	// Pattern matches {{uuid}} or {{uuid.field}}
	re := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	result := re.ReplaceAllStringFunc(formula, func(match string) string {
		// Extract the content between {{ and }}
		content := strings.TrimSpace(match[2 : len(match)-2])

		// Check if it contains a dot (e.g., uuid.field)
		parts := strings.Split(content, ".")
		uuid := parts[0]

		// First check if this is a multi-output child - use field name (schema field name)
		// This ensures the template uses action field names that clone flow will generate
		if fieldName, isMultiOutputChild := multiOutputChildToFieldMap[uuid]; isMultiOutputChild {
			if len(parts) > 1 {
				// Reconstruct with field accessor
				return fmt.Sprintf("{{%s.%s}}", fieldName, parts[1])
			}
			return fmt.Sprintf("{{%s}}", fieldName)
		}

		// Regular column - use its key from keyMap
		if columnKey, exists := keyMap[uuid]; exists {
			if len(parts) > 1 {
				// Reconstruct with field accessor
				return fmt.Sprintf("{{%s.%s}}", columnKey, parts[1])
			}
			return fmt.Sprintf("{{%s}}", columnKey)
		}

		// If not found in either map, return as is
		return match
	})

	return result
}

// convertGraphStructureToKeys converts graph structure JSONB replacing UUIDs with keys
func convertGraphStructureToKeys(graphStructure models.JSONB, keyMap map[string]string) (string, error) {
	if len(graphStructure) == 0 {
		return "{}", nil
	}

	// Convert the graph structure
	converted := make(map[string]interface{})

	for key, value := range graphStructure {
		// Check if the key is a UUID that needs to be converted
		newKey := key
		if columnKey, exists := keyMap[key]; exists {
			newKey = columnKey
		}

		// Convert the value recursively if it's a map or array
		converted[newKey] = convertGraphValue(value, keyMap)
	}

	// Marshal back to JSON string
	jsonBytes, err := json.Marshal(converted)
	if err != nil {
		return "", fmt.Errorf("failed to marshal graph structure: %w", err)
	}

	return string(jsonBytes), nil
}

// convertGraphValue recursively converts values in graph structure
func convertGraphValue(value interface{}, keyMap map[string]string) interface{} {
	switch v := value.(type) {
	case string:
		// Check if this is a UUID
		if columnKey, exists := keyMap[v]; exists {
			return columnKey
		}
		return v

	case []interface{}:
		// Convert array elements
		result := make([]interface{}, len(v))
		for i, item := range v {
			result[i] = convertGraphValue(item, keyMap)
		}
		return result

	case map[string]interface{}:
		// Convert map values
		result := make(map[string]interface{})
		for key, val := range v {
			newKey := key
			if columnKey, exists := keyMap[key]; exists {
				newKey = columnKey
			}
			result[newKey] = convertGraphValue(val, keyMap)
		}
		return result

	default:
		return v
	}
}

// getStringValue safely extracts string value from pointer
func getStringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
