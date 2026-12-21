package workflow

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type actionSchemaFields struct {
	optional map[string]bool
	required map[string]bool
}

// optionalUUIDRe matches {{uuid?}} placeholders and captures the UUID without the ?.
// processorConfig.prompt_config.user_prompt always stores UUIDs directly (not column keys),
// so match[1] is the column UUID and can be used as an optional column ID directly.
var optionalUUIDRe = regexp.MustCompile(`\{\{([^}?]+)\?\}\}`)

func (we *WorkflowExecutor) getOptionalInputMappingColumnIDs(ctx context.Context, column *entities.TableColumn) map[string]bool {
	optionalColumnIDs := make(map[string]bool)
	if column == nil {
		return optionalColumnIDs
	}

	columnConfig := we.parseColumnConfig(ctx, column)
	if columnConfig == nil {
		return optionalColumnIDs
	}

	actionID := ""
	if column.ActionID != nil && *column.ActionID != "" {
		actionID = *column.ActionID
	} else if columnConfig.ActionID != "" {
		actionID = columnConfig.ActionID
	}

	// AI column: no actionID, but has a promptID or an inline user prompt (template
	// clones have no prompt_id). Derive optional column IDs from
	// {{uuid?}} placeholders in the stored user_prompt.
	// Note: input_mapping may be empty for AI columns — do not gate on it.
	if actionID == "" && (columnConfig.PromptID != "" ||
		(columnConfig.PromptConfig != nil && columnConfig.PromptConfig.UserPrompt != "")) {
		if columnConfig.PromptConfig != nil && columnConfig.PromptConfig.UserPrompt != "" {
			matches := optionalUUIDRe.FindAllStringSubmatch(columnConfig.PromptConfig.UserPrompt, -1)
			for _, m := range matches {
				if len(m) >= 2 && m[1] != "" {
					optionalColumnIDs[m[1]] = true
				}
			}
		}
		return optionalColumnIDs
	}

	if actionID == "" || len(columnConfig.InputMapping) == 0 {
		return optionalColumnIDs
	}

	// {{uuid?}} anywhere inside an input value (plain, template or JSON string) is optional.
	for _, mappedValue := range columnConfig.InputMapping {
		for _, m := range optionalUUIDRe.FindAllStringSubmatch(mappedValue, -1) {
			if len(m) >= 2 && m[1] != "" {
				optionalColumnIDs[m[1]] = true
			}
		}
	}

	optionalFields := we.getOptionalFieldsForAction(ctx, actionID)
	if len(optionalFields) == 0 {
		return optionalColumnIDs
	}

	for paramName, mappedValue := range columnConfig.InputMapping {
		if !optionalFields[paramName] {
			continue
		}
		columnID := normalizeInputMappingValue(mappedValue)
		if columnID != "" {
			optionalColumnIDs[columnID] = true
		}
	}

	return optionalColumnIDs
}

func (we *WorkflowExecutor) getOptionalFieldsForAction(ctx context.Context, actionID string) map[string]bool {
	fields := we.getActionSchemaFields(ctx, actionID)
	if fields == nil {
		return nil
	}
	return fields.optional
}

func (we *WorkflowExecutor) getActionSchemaFields(ctx context.Context, actionID string) *actionSchemaFields {
	if actionID == "" || we == nil || we.dataManager == nil {
		return nil
	}

	if cached, ok := we.optionalActionFieldCache.Load(actionID); ok {
		if fields, ok := cached.(*actionSchemaFields); ok {
			return fields
		}
	}

	actionRegistry, err := we.dataManager.GetActionRegistryFromDB(ctx, actionID)
	if err != nil || actionRegistry == nil || actionRegistry.InputParameterSchema == "" {
		if we.logger != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"action_id": actionID,
			}).Debug("Failed to load action schema for input fields")
		}
		return nil
	}

	fields := we.parseActionSchemaFields(ctx, actionRegistry.InputParameterSchema, actionID)
	if fields != nil {
		we.optionalActionFieldCache.Store(actionID, fields)
	}
	return fields
}

func (we *WorkflowExecutor) parseActionSchemaFields(ctx context.Context, schema string, actionID string) *actionSchemaFields {
	if strings.TrimSpace(schema) == "" {
		return nil
	}

	var schemaArray []map[string]interface{}
	if err := json.Unmarshal([]byte(schema), &schemaArray); err != nil {
		// Log at debug level to aid troubleshooting when action schemas are malformed
		if we != nil && we.logger != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"action_id": actionID,
				"schema_preview": func() string {
					preview := schema
					if len(preview) > 200 {
						return preview[:200] + "..."
					}
					return preview
				}(),
			}).Debug("Failed to parse input parameter schema - malformed JSON")
		}
		return nil
	}

	fields := &actionSchemaFields{
		optional: make(map[string]bool),
		required: make(map[string]bool),
	}
	for _, param := range schemaArray {
		name, ok := param["name"].(string)
		if !ok || name == "" {
			continue
		}
		if optional, ok := param["optional"].(bool); ok && optional {
			fields.optional[name] = true
		} else {
			fields.required[name] = true
		}
	}

	return fields
}

// getRequiredInputMappingColumnIDs collects mapped column UUIDs from a processor column's
// input_mapping that should be treated as required dependencies in addition to depends_on.
// This covers two cases:
//  1. When the action's input schema is available: any non-optional input mapped to a table column UUID.
//  2. Regardless of schema availability: any mapped UUID that is a child column whose parent is in depends_on
//     (unless the schema explicitly marks that parameter optional).
func (we *WorkflowExecutor) getRequiredInputMappingColumnIDs(
	ctx context.Context,
	jobID string,
	column *entities.TableColumn,
	dependsOn []string,
	optionalColumnIDs map[string]bool,
) []string {
	if column == nil || column.ColumnType != "processor" {
		return nil
	}

	columnConfig := we.parseColumnConfig(ctx, column)
	if columnConfig == nil || len(columnConfig.InputMapping) == 0 {
		return nil
	}

	dependsOnSet := make(map[string]bool, len(dependsOn))
	for _, id := range dependsOn {
		dependsOnSet[id] = true
	}

	var jobCache *entities.JobCache
	if we.lruCacheManager != nil && jobID != "" {
		if jc, ok := we.lruCacheManager.GetJobCache(jobID); ok {
			jobCache = jc
		}
	}

	actionID := ""
	if column.ActionID != nil && *column.ActionID != "" {
		actionID = *column.ActionID
	} else if columnConfig.ActionID != "" {
		actionID = columnConfig.ActionID
	}

	var schemaFields *actionSchemaFields
	if actionID != "" {
		schemaFields = we.getActionSchemaFields(ctx, actionID)
	}

	paramNames := make([]string, 0, len(columnConfig.InputMapping))
	for paramName := range columnConfig.InputMapping {
		paramNames = append(paramNames, paramName)
	}
	sort.Strings(paramNames)

	seen := make(map[string]bool, len(dependsOn))
	for _, id := range dependsOn {
		seen[id] = true
	}

	var extraDeps []string
	for _, paramName := range paramNames {
		colID := normalizeInputMappingValue(columnConfig.InputMapping[paramName])
		if colID == "" || seen[colID] {
			continue
		}
		if _, err := uuid.Parse(colID); err != nil {
			continue
		}

		// When jobCache has columns, verify colID is an actual column in this table
		// so external UUID literals (e.g. CRM list IDs) are not treated as column refs.
		var mappedCol *entities.TableColumn
		if jobCache != nil && len(jobCache.Columns) > 0 {
			var exists bool
			mappedCol, exists = jobCache.Columns[colID]
			if !exists {
				continue
			}
		}

		isChildOfDependsOn := mappedCol != nil &&
			mappedCol.ParentColumnID != nil &&
			*mappedCol.ParentColumnID != "" &&
			dependsOnSet[*mappedCol.ParentColumnID]

		include := false
		if schemaFields != nil {
			if schemaFields.optional[paramName] {
				include = false
			} else if schemaFields.required[paramName] {
				include = true
			} else {
				include = isChildOfDependsOn
			}
		} else if !optionalColumnIDs[colID] {
			include = isChildOfDependsOn
		}

		if include {
			seen[colID] = true
			extraDeps = append(extraDeps, colID)
		}
	}

	return extraDeps
}

func parseColumnConfigRaw(column *entities.TableColumn) (*entities.ColumnConfig, string, *string, error) {
	if column == nil {
		return nil, "", nil, nil
	}

	var rawConfig *string
	configType := ""
	if column.ColumnConfig != nil && *column.ColumnConfig != "" {
		rawConfig = column.ColumnConfig
		configType = "column_config"
	} else {
		switch column.ColumnType {
		case "processor":
			rawConfig = column.ProcessorConfig
			configType = "processor"
		case "datasource":
			rawConfig = column.DatasourceConfig
			configType = "datasource"
		case "out":
			rawConfig = column.OutConfig
			configType = "out"
		case "derived":
			rawConfig = column.DerivedConfig
			configType = "derived"
		}
	}

	if rawConfig == nil || *rawConfig == "" {
		return nil, configType, rawConfig, nil
	}

	var config entities.ColumnConfig
	if err := json.Unmarshal([]byte(*rawConfig), &config); err != nil {
		return nil, configType, rawConfig, err
	}

	return &config, configType, rawConfig, nil
}

func applyColumnConfigOverrides(cfg *entities.ColumnConfig, column *entities.TableColumn) *entities.ColumnConfig {
	if column == nil {
		return cfg
	}
	hasActionOverride := column.ActionID != nil && *column.ActionID != ""
	hasAccountOverride := column.AccountID != nil && *column.AccountID != ""
	if cfg == nil {
		if !hasActionOverride && !hasAccountOverride {
			return nil
		}
		cfg = &entities.ColumnConfig{}
	}
	if hasActionOverride {
		cfg.ActionID = *column.ActionID
	}
	if hasAccountOverride {
		cfg.AccountID = *column.AccountID
	}
	return cfg
}

func (we *WorkflowExecutor) parseColumnConfig(ctx context.Context, column *entities.TableColumn) *entities.ColumnConfig {
	config, configType, rawConfig, err := parseColumnConfigRaw(column)
	if err != nil {
		if we != nil && we.logger != nil {
			// Log at debug level to aid troubleshooting when column configs are malformed
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"column_id":   column.ID,
				"column_name": column.ColumnName,
				"column_type": column.ColumnType,
				"config_type": configType,
				"config_preview": func() string {
					if rawConfig == nil {
						return ""
					}
					preview := *rawConfig
					if len(preview) > 200 {
						return preview[:200] + "..."
					}
					return preview
				}(),
			}).Debug("Failed to parse column config JSON - malformed JSON")
		}
		return nil
	}

	return config
}

func normalizeInputMappingValue(value string) string {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "{{") && strings.HasSuffix(trimmed, "}}") {
		trimmed = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "{{"), "}}"))
	}
	return trimmed
}
