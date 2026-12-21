package data

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ==================== VALIDATION TYPES ====================

// ValidationError represents a validation error with context
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s: %s", e.Field, e.Message)
	}
	return e.Message
}

// ValidationResult holds validation results including errors and warnings
type ValidationResult struct {
	Errors   []*ValidationError
	Warnings []*ValidationError
}

func (v *ValidationResult) HasErrors() bool {
	return len(v.Errors) > 0
}

func (v *ValidationResult) AddError(field, message string) {
	v.Errors = append(v.Errors, &ValidationError{Field: field, Message: message})
}

func (v *ValidationResult) AddWarning(field, message string) {
	v.Warnings = append(v.Warnings, &ValidationError{Field: field, Message: message})
}

func (v *ValidationResult) Error() string {
	if !v.HasErrors() {
		return ""
	}
	var msgs []string
	for _, err := range v.Errors {
		msgs = append(msgs, err.Error())
	}
	return strings.Join(msgs, "; ")
}

// waterfallGroupInfo tracks information about a waterfall group during clone simulation
type waterfallGroupInfo struct {
	waterfallID      string
	parentColumnUUID string
	providerUUIDs    []string
	actionSequence   []string
}

// ==================== VALIDATION PATTERNS ====================

var (
	// UUID pattern for validation
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// ==================== SAVE VALIDATION ====================
// TODO: Move to validation folder
// ValidateTemplateOnSave validates a template's node structure before saving
// This performs basic structural validation without checking external dependencies
func (m *postgresRepositoryManager) ValidateTemplateOnSave(ctx context.Context, nodes []Node) error {
	result := &ValidationResult{}

	// Validate basic structure
	if len(nodes) == 0 {
		result.AddError("template.nodes", "template must have at least one node")
		return result
	}

	// Check if this is a valid formula-only or AI-only pipeline
	// (has input/static nodes + derived/AI nodes, but no processor nodes)
	hasProcessorNode := false
	hasDerivedOrAINode := false
	hasInputNode := false

	for _, node := range nodes {
		switch node.Type {
		case "processor", "out", "datasource", "waterfall":
			hasProcessorNode = true
		case "derived", "ai":
			hasDerivedOrAINode = true
		case "static":
			hasInputNode = true
		}
	}

	// Formula-only/AI-only pipelines are valid: static inputs + derived/AI columns
	// They're useful for combining existing fields without enrichment
	isFormulaOnlyPipeline := !hasProcessorNode && hasDerivedOrAINode && hasInputNode
	if !isFormulaOnlyPipeline && !hasProcessorNode && !hasDerivedOrAINode {
		// No processor nodes AND no derived/AI nodes = invalid (just static inputs)
		result.AddError("template.nodes", "template must have at least one processor, waterfall, AI, or derived node")
		return result
	}

	// Validate template integrity (structure, references, formulas)
	// Whether a prompt id resolves depends on the workspace that clones the template,
	// so prompt references are checked in ValidateCloneRequest, not here.
	m.validateTemplateIntegrity(ctx, "", nodes, result)

	// Return error if any validation failed
	if result.HasErrors() {
		return result
	}

	return nil
}

// ==================== CLONE VALIDATION ====================

// ValidateCloneRequest validates the request for cloning a template instance
func (m *postgresRepositoryManager) ValidateCloneRequest(
	ctx context.Context,
	templateID string,
	tableInstanceID string,
	organizationID string,
	workspaceID string,
	userID string,
) error {
	// TODO optimize action fetching in this function
	result := &ValidationResult{}

	// Log database connection info
	var actionCount int64
	m.db.WithContext(ctx).Model(&models.ActionRegistry{}).Count(&actionCount)
	m.logger.WithFields(ctx, map[string]interface{}{
		"action_registry_count": actionCount,
		"template_id":           templateID,
	}).Info("Starting clone validation")

	// Step 1: Validate required fields and UUID formats
	if templateID == "" {
		result.AddError("template_id", "is required")
	} else if !isValidUUID(templateID) {
		result.AddError("template_id", "must be a valid UUID")
	}

	if tableInstanceID == "" {
		result.AddError("table_instance_id", "is required")
	} else if !isValidUUID(tableInstanceID) {
		result.AddError("table_instance_id", "must be a valid UUID")
	}

	if organizationID == "" {
		result.AddError("organization_id", "is required")
	} else if !isValidUUID(organizationID) {
		result.AddError("organization_id", "must be a valid UUID")
	}

	if workspaceID == "" {
		result.AddError("workspace_id", "is required")
	} else if !isValidUUID(workspaceID) {
		result.AddError("workspace_id", "must be a valid UUID")
	}

	if userID == "" {
		result.AddError("created_by_id", "is required")
	} else if !isValidUUID(userID) {
		result.AddError("created_by_id", "must be a valid UUID")
	}

	// Return early if basic validation failed
	if result.HasErrors() {
		return result
	}

	// Step 2: Fetch and validate template exists
	var tableTemplate models.TableTemplate
	if err := m.db.WithContext(ctx).Where("id = ?", templateID).First(&tableTemplate).Error; err != nil {
		result.AddError("template_id", fmt.Sprintf("template '%s' does not exist or is not accessible", templateID))
		return result
	}

	// Step 3: Validate template is active
	if !tableTemplate.IsActive {
		result.AddError("template_id", fmt.Sprintf("template '%s' is not active", templateID))
		return result
	}

	// Step 3.5: Validate template has creditCostEstimate
	if tableTemplate.CreditCostEstimate == nil {
		result.AddError("template.creditCostEstimate", "template must have a creditCostEstimate before cloning")
		return result
	}

	// Step 4: Parse and validate template nodes
	var nodes []Node
	if err := json.Unmarshal([]byte(tableTemplate.Nodes), &nodes); err != nil {
		result.AddError("template.nodes", fmt.Sprintf("failed to parse template nodes: %v", err))
		return result
	}

	if len(nodes) == 0 {
		result.AddError("template.nodes", "template has no nodes")
		return result
	}

	// Step 4.5: Validate enum-typed node values against the database enums
	validateNodeEnumValuesForClone(nodes, result)
	if result.HasErrors() {
		return result
	}

	// Step 5: Validate actions referenced in template nodes are active and public
	m.validateTemplateActions(ctx, nodes, result)
	if result.HasErrors() {
		return result
	}

	// Step 7: Validate all template node references are valid
	m.validateTemplateIntegrity(ctx, workspaceID, nodes, result)

	// Step 8: Simulate the clone process to validate all IDs will be properly resolved
	m.validateCloneWillSucceed(ctx, nodes, result)

	// Return error if any validation failed
	if result.HasErrors() {
		return result
	}

	return nil
}

// ==================== NODE ENUM VALIDATION ====================

// validateNodeEnumValuesForClone rejects nodes whose enum-typed values are not part of the
// corresponding database enum. These values are written into the clone script as literals,
// so they must come from a closed set rather than from arbitrary template input.
func validateNodeEnumValuesForClone(nodes []Node, result *ValidationResult) {
	for i, node := range nodes {
		prefix := fmt.Sprintf("template.nodes[%d]", i)

		if node.Type != "" && !validColumnTypes[node.Type] {
			result.AddError(prefix+".type", fmt.Sprintf("'%s' is not a supported column type", node.Type))
		}

		if node.DataType != "" && !validDataTypes[node.DataType] && !validDataTypeAliases[node.DataType] {
			result.AddError(prefix+".data_type", fmt.Sprintf("'%s' is not a supported data type", node.DataType))
		}

		if node.DataSemanticType != "" && !validDataSemanticTypes[node.DataSemanticType] {
			result.AddError(prefix+".data_semantic_type", fmt.Sprintf("'%s' is not a supported data semantic type", node.DataSemanticType))
		}

		if node.ColumnConfig == nil {
			continue
		}

		for field, webhook := range map[string]*WebhookConfig{
			".column_config.webhook":            node.ColumnConfig.Webhook,
			".column_config.out_config_webhook": node.ColumnConfig.OutConfigWebhook,
		} {
			if webhook == nil || webhook.Method == "" {
				continue
			}
			if !validWebhookMethods[webhook.Method] {
				result.AddError(prefix+field+".method", fmt.Sprintf("'%s' is not a supported HTTP method", webhook.Method))
			}
		}
	}
}

// ==================== ACTION STATUS VALIDATION ====================

// validateTemplateActions checks that all actions referenced in template nodes exist in the DB
// and are both active (isActive=true) and public (isPublic=true).
func (m *postgresRepositoryManager) validateTemplateActions(ctx context.Context, nodes []Node, result *ValidationResult) {
	// Collect unique action IDs across all nodes
	seen := make(map[string]bool)
	var actionIDs []string
	for _, node := range nodes {
		if node.ColumnConfig != nil && node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != "" {
			id := *node.ColumnConfig.ActionID
			if !seen[id] {
				seen[id] = true
				actionIDs = append(actionIDs, id)
			}
		}
	}

	if len(actionIDs) == 0 {
		return
	}

	actions, err := m.GetActionsByIDs(ctx, actionIDs)
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to fetch actions for clone validation")
		result.AddError("template.actions", "failed to validate action statuses")
		return
	}

	var unavailable []string
	for _, action := range actions {
		if !action.IsActive || !action.IsPublic {
			unavailable = append(unavailable, fmt.Sprintf("'%s'", action.DisplayName))
		}
	}
	if len(unavailable) > 0 {
		result.AddError("",
			fmt.Sprintf("Actions %s are currently unavailable. Please try again later or contact support.", strings.Join(unavailable, ", ")))
	}
}

// ==================== TEMPLATE INTEGRITY VALIDATION ====================

// validateTemplateIntegrity validates that the template structure is valid and all references exist
func (m *postgresRepositoryManager) validateTemplateIntegrity(ctx context.Context, workspaceID string, nodes []Node, result *ValidationResult) {
	nodeIDMap := make(map[string]bool)

	// Build node ID map
	for _, node := range nodes {
		if node.ID == "" {
			result.AddError("template.nodes", "found node with empty ID")
			continue
		}
		nodeIDMap[node.ID] = true
	}

	// Add webhook body_mapping columns to nodeIDMap as virtual nodes
	// These columns don't exist as explicit nodes but will be created by the webhook
	for _, node := range nodes {
		if node.ColumnConfig != nil && node.ColumnConfig.Type == "webhook" {
			webhookColumns := extractWebhookColumns(&node)
			for _, columnName := range webhookColumns {
				nodeIDMap[columnName] = true
			}
		}
	}

	// Add multi-output processor child columns to nodeIDMap as virtual nodes
	// These columns don't exist as explicit nodes but will be created during clone
	for _, node := range nodes {
		if (node.Type == "processor" || node.Type == "datasource") && node.ColumnConfig != nil && node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != "" {
			// Multi-output action column: Fetch action to check OutputParameterSchema
			action, _, err := m.resolveActionAndAccount(ctx, *node.ColumnConfig.ActionID, "", "")
			if err == nil && len(action.OutputParameterSchema) > 0 {
				var outputFields []map[string]interface{}

				// Unmarshal directly from json.RawMessage
				// Handle both direct array and double-encoded JSON string cases
				if err := json.Unmarshal(action.OutputParameterSchema, &outputFields); err != nil {
					// Try double-encoded JSON string
					var schemaString string
					if err2 := json.Unmarshal(action.OutputParameterSchema, &schemaString); err2 == nil {
						_ = json.Unmarshal([]byte(schemaString), &outputFields)
					}
				}

				// Add child columns if there are multiple outputs OR if selected_output_fields is specified
				// This handles both multi-output processors and single-output processors with explicit field selection
				hasSelectedOutputFields := node.ColumnConfig != nil && len(node.ColumnConfig.SelectedOutputFields) > 0
				if len(outputFields) > 0 && (len(outputFields) > 1 || hasSelectedOutputFields) {
					// Build map of selected fields (if specified)
					selectedFieldsMap := make(map[string]bool)
					if hasSelectedOutputFields {
						for _, fieldName := range node.ColumnConfig.SelectedOutputFields {
							normalizedFieldName := normalizeID(fieldName)
							selectedFieldsMap[normalizedFieldName] = true
						}
					}

					// Add each output field as a virtual node
					for _, outputField := range outputFields {
						if fieldName, ok := outputField["name"].(string); ok && fieldName != "" {
							normalizedFieldName := normalizeID(fieldName)

							// Only add if selected_output_fields is empty (all fields) or field is in selected list
							if len(selectedFieldsMap) == 0 || selectedFieldsMap[normalizedFieldName] {
								// Add just the field name (normalized) as a virtual node
								// so templates can reference selected action output fields directly.
								nodeIDMap[normalizedFieldName] = true
							}
						}
					}
				}
			}
		}
	}

	// Add waterfall output child columns to nodeIDMap as virtual nodes.
	// These columns are represented as output_mapping values on waterfall nodes.
	for _, node := range nodes {
		if node.ColumnConfig == nil || node.ColumnConfig.WaterfallTemplateID == "" || len(node.ColumnConfig.OutputMapping) == 0 {
			continue
		}
		for _, outputTarget := range node.ColumnConfig.OutputMapping {
			if outputTarget == "" {
				continue
			}
			nodeIDMap[outputTarget] = true
		}
	}

	// Validate each node
	for i, node := range nodes {
		prefix := fmt.Sprintf("template.nodes[%d]", i)

		// Validate node type
		if node.Type == "" {
			result.AddError(prefix+".type", "is required")
			continue
		}

		// Skip validation for static nodes
		if node.Type == "static" {
			continue
		}

		// Validate column config exists for non-static nodes
		if node.ColumnConfig == nil {
			result.AddError(prefix+".column_config", "is required for non-static nodes")
			continue
		}

		// Validate based on node type
		switch node.Type {
		case "derived":
			m.validateDerivedNodeForClone(ctx, &node, nodeIDMap, prefix, result)

		case "processor":
			m.validateProcessorNodeForClone(ctx, workspaceID, &node, nodeIDMap, prefix, result)

		case "out":
			m.validateOutNodeForClone(ctx, &node, prefix, result)

		case "datasource":
			m.validateDatasourceNodeForClone(ctx, &node, nodeIDMap, prefix, result)

		default:
			if !validColumnTypes[node.Type] {
				result.AddError(prefix+".type", fmt.Sprintf("'%s' is not a supported column type", node.Type))
				continue
			}
		}

		// Validate run_settings dependencies
		if node.RunSettings != nil {
			for _, depID := range node.RunSettings.DependsOn {
				if !nodeIDMap[depID] {
					result.AddError(prefix+".run_settings.depends_on",
						fmt.Sprintf("references non-existent node: %s", depID))
				}
			}
		}
	}
}

// validateDerivedNodeForClone validates a derived node for clone operation
func (m *postgresRepositoryManager) validateDerivedNodeForClone(ctx context.Context, node *Node, nodeIDMap map[string]bool, prefix string, result *ValidationResult) {
	if node.ColumnConfig.Formula == "" {
		result.AddError(prefix+".column_config.formula", "is required for derived nodes")
		return
	}

	// Extract and validate formula references
	formulaRefs := extractFormulaReferences(node.ColumnConfig.Formula)
	for _, ref := range formulaRefs {
		if !nodeIDMap[ref] {
			result.AddError(prefix+".column_config.formula",
				fmt.Sprintf("references non-existent node: %s", ref))
		}
	}
}

// validateProcessorNodeForClone validates a processor node for clone operation
func (m *postgresRepositoryManager) validateProcessorNodeForClone(ctx context.Context, workspaceID string, node *Node, nodeIDMap map[string]bool, prefix string, result *ValidationResult) {
	hasActionID := node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != ""
	hasWaterfallID := node.ColumnConfig.WaterfallTemplateID != ""
	hasPromptID := node.ColumnConfig.PromptID != ""
	// hasPromptConfig: AI column node configured inline (no saved prompt in DB yet).
	// The Copilot creates these when no matching prompt exists for the workspace.
	// CreateTemplate handles the prompt_config at table-creation time.
	hasPromptConfig := node.ColumnConfig.PromptConfig != nil
	hasHTTPEndpoint := node.ColumnConfig.HTTPEndpoint != nil

	if !hasActionID && !hasWaterfallID && !hasPromptID && !hasPromptConfig && !hasHTTPEndpoint {
		result.AddError(prefix+".column_config", "must have either action_id, waterfall_template_id, prompt_id, prompt_config, or http_endpoint")
		return
	}

	// Validate the prompt is visible to the cloning workspace if prompt_id is present.
	// Without a workspace (validation on save) the check is deferred to clone time.
	if hasPromptID && workspaceID != "" {
		_, err := m.promptVisibleToWorkspace(ctx, workspaceID, node.ColumnConfig.PromptID)
		if err != nil {
			result.AddError(prefix+".column_config.prompt_id",
				fmt.Sprintf("prompt '%s' does not exist or is not accessible", node.ColumnConfig.PromptID))
		} else {
			m.logger.WithFields(ctx, map[string]interface{}{
				"prompt_id": node.ColumnConfig.PromptID,
			}).Debug("Processor node has prompt_id (validated existence)")
		}
	}

	// Inline prompt_config: AI column from Copilot planner — no DB existence check needed.
	// model_id must be non-empty so the workflow executor can run the LLM call.
	if hasPromptConfig && !hasPromptID {
		if node.ColumnConfig.PromptConfig.ModelID == "" {
			result.AddError(prefix+".column_config.prompt_config.model_id", "is required when using inline prompt_config")
		}
		m.logger.WithFields(ctx, map[string]interface{}{
			"model_id":    node.ColumnConfig.PromptConfig.ModelID,
			"output_type": node.ColumnConfig.PromptConfig.OutputType,
		}).Debug("Processor node has inline prompt_config (AI column from Copilot)")
	}

	// NOTE: We DON'T validate that actions exist in the database because:
	// 1. Workflow service uses Redis cache which may have actions not in DB
	// 2. SQL generator handles missing actions gracefully (empty accountId)
	// 3. Actions might be soft-deleted or in a different state
	// The SQL generation will fail properly if action is truly needed
	if hasActionID {
		m.logger.WithFields(ctx, map[string]interface{}{
			"action_id": *node.ColumnConfig.ActionID,
		}).Debug("Processor node has action_id (not validating existence)")
	}

	// Validate waterfall template exists and is valid
	if hasWaterfallID {
		waterfall, err := m.GetWaterfallTemplate(ctx, node.ColumnConfig.WaterfallTemplateID)
		m.logger.WithFields(ctx, map[string]interface{}{
			"waterfall_template_id": node.ColumnConfig.WaterfallTemplateID,
			"error":                 err,
			"found":                 err == nil,
		}).Debug("Validating waterfall template")

		if err == nil && workspaceID != "" && !waterfall.visibleTo(workspaceID) {
			err = fmt.Errorf("waterfall template not visible to workspace")
		}
		if err != nil {
			result.AddError(prefix+".column_config.waterfall_template_id",
				fmt.Sprintf("waterfall template '%s' does not exist or is not accessible", node.ColumnConfig.WaterfallTemplateID))
		} else {
			m.logger.WithFields(ctx, map[string]interface{}{
				"waterfall_template_id": node.ColumnConfig.WaterfallTemplateID,
				"action_sequence":       waterfall.ActionSequence,
				"action_count":          len(waterfall.ActionSequence),
			}).Debug("Waterfall template action sequence")

			// Validate waterfall has action sequence
			if len(waterfall.ActionSequence) == 0 {
				result.AddError(prefix+".column_config.waterfall_template_id",
					fmt.Sprintf("waterfall template '%s' has empty action sequence", node.ColumnConfig.WaterfallTemplateID))
			} else {
				// NOTE: We DON'T validate that individual actions exist in the database
				// because workflow service uses Redis cache. SQL generator will handle
				// missing actions gracefully.
				m.logger.WithFields(ctx, map[string]interface{}{
					"waterfall_template_id": node.ColumnConfig.WaterfallTemplateID,
					"action_count":          len(waterfall.ActionSequence),
				}).Debug("Waterfall has action sequence (not validating individual action existence)")
			}
		}
	}

	// Validate input_mapping references exist (skip select/dynamic_select fields that use direct values)
	if node.ColumnConfig.InputMapping != nil {
		// Identify select/dynamic_select fields that use direct mapping
		var selectDirectFields map[string]bool
		if hasActionID {
			// Fetch ActionRegistry to get InputParameterSchema
			if actionRegistry, err := m.GetActionByID(ctx, *node.ColumnConfig.ActionID); err == nil {
				// Convert JSONBRaw to string
				inputParamSchemaStr := string(actionRegistry.InputParameterSchema)
				selectDirectFields = models.DirectValueInputFields(inputParamSchemaStr)
			}
		}

		for paramName, nodeID := range node.ColumnConfig.InputMapping {
			// Skip nodeIDMap validation for select/dynamic_select fields (they use direct values)
			if selectDirectFields != nil && selectDirectFields[paramName] {
				continue
			}

			if !nodeIDMap[nodeID] {
				result.AddError(prefix+".column_config.input_mapping",
					fmt.Sprintf("parameter '%s' references non-existent node: %s", paramName, nodeID))
			}
		}
	}
	// Validate HTTP endpoint configuration if present
	if hasHTTPEndpoint {
		validateHTTPEndpointConfig(node.ColumnConfig.HTTPEndpoint, nodeIDMap, prefix, result)
		m.logger.WithFields(ctx, map[string]interface{}{
			"url":    node.ColumnConfig.HTTPEndpoint.URL,
			"method": node.ColumnConfig.HTTPEndpoint.Method,
		}).Debug("Processor node has http_endpoint configuration")
	}

	// Validate output_mapping references exist
	if node.ColumnConfig.OutputMapping != nil {
		for fieldName, nodeID := range node.ColumnConfig.OutputMapping {
			if !nodeIDMap[nodeID] {
				result.AddError(prefix+".column_config.output_mapping",
					fmt.Sprintf("field '%s' references non-existent node: %s", fieldName, nodeID))
			}
		}
	}
}

// validateDatasourceNodeForClone validates a datasource node for clone operation
func (m *postgresRepositoryManager) validateDatasourceNodeForClone(ctx context.Context, node *Node, nodeIDMap map[string]bool, prefix string, result *ValidationResult) {
	// Validate webhook configuration if it's a webhook datasource
	if node.ColumnConfig.Type == "webhook" && node.ColumnConfig.Webhook != nil {
		m.validateWebhookConfigForClone(ctx, node, nodeIDMap, prefix, result)
	}

	// NOTE: We don't validate action exists in DB (see processor node comment about Redis cache)

	// Datasource input_mapping can contain direct values, so no reference validation here
}

// validateOutNodeForClone validates an out node for clone operation
func (m *postgresRepositoryManager) validateOutNodeForClone(ctx context.Context, node *Node, prefix string, result *ValidationResult) {
	hasActionID := node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != ""
	hasWebhookConfig := node.ColumnConfig.Type == "webhook" || node.ColumnConfig.OutConfigWebhook != nil
	if !hasActionID && !hasWebhookConfig {
		result.AddError(prefix+".column_config.action_id", "is required for out nodes")
		return
	}

	// NOTE: We don't validate action exists in DB (see processor node comment about Redis cache)
}

// validateWebhookConfigForClone validates webhook configuration for datasource or out columns
func (m *postgresRepositoryManager) validateWebhookConfigForClone(ctx context.Context, node *Node, nodeIDMap map[string]bool, prefix string, result *ValidationResult) {
	if node.ColumnConfig.Webhook == nil {
		result.AddError(prefix+".column_config.webhook", "is required when type is 'webhook'")
		return
	}

	webhook := node.ColumnConfig.Webhook

	// Validate required fields
	if webhook.Auth == nil {
		result.AddError(prefix+".column_config.webhook.auth", "is required")
	} else {
		// Validate auth type
		if webhook.Auth.Type != "hmac" && webhook.Auth.Type != "api_key" && webhook.Auth.Type != "none" {
			result.AddError(prefix+".column_config.webhook.auth.type", "must be 'hmac', 'api_key', or 'none'")
		}

		// Validate type-specific fields
		if webhook.Auth.Type == "hmac" && webhook.Auth.HmacKeyName == "" {
			result.AddError(prefix+".column_config.webhook.auth.hmac_key_name", "is required when type is 'hmac'")
		}
		if webhook.Auth.Type == "api_key" && webhook.Auth.ApiKeyName == "" {
			result.AddError(prefix+".column_config.webhook.auth.api_key_name", "is required when type is 'api_key'")
		}
	}

	// Validate validation_schema is valid JSON if provided
	if webhook.ValidationSchema != "" {
		var validationSchema map[string]interface{}
		if err := json.Unmarshal([]byte(webhook.ValidationSchema), &validationSchema); err != nil {
			result.AddError(prefix+".column_config.webhook.validation_schema", fmt.Sprintf("must be valid JSON: %v", err))
		}
	}

	// Validate event configuration
	if webhook.Event == nil {
		result.AddError(prefix+".column_config.webhook.event", "is required")
	} else {
		// Validate event_type
		if webhook.Event.EventType != "insert_row" && webhook.Event.EventType != "update_row" {
			result.AddError(prefix+".column_config.webhook.event.event_type", "must be 'insert_row' or 'update_row'")
		}

		// Validate upsert_key is present for update_row events
		if webhook.Event.EventType == "update_row" && len(webhook.Event.UpsertKey) == 0 {
			result.AddError(prefix+".column_config.webhook.event.upsert_key", "is required when event_type is 'update_row'")
		}

		// Validate all upsert_key references exist in template
		for i, columnID := range webhook.Event.UpsertKey {
			normalizedID := normalizeID(columnID)
			found := false

			// Check if the column ID exists in the node map
			if nodeIDMap[columnID] {
				found = true
			} else if nodeIDMap[normalizedID] {
				found = true
			} else {
				// Check normalized version
				for nodeID := range nodeIDMap {
					if normalizeID(nodeID) == normalizedID {
						found = true
						break
					}
				}
			}

			if !found {
				result.AddError(prefix+".column_config.webhook.event.upsert_key",
					fmt.Sprintf("upsert_key[%d] references non-existent node: %s", i, columnID))
			}
		}
	}

	// Validate body_example is valid JSON if provided
	if webhook.BodyExample != "" {
		var bodyExample interface{}
		if err := json.Unmarshal([]byte(webhook.BodyExample), &bodyExample); err != nil {
			result.AddError(prefix+".column_config.webhook.body_example", fmt.Sprintf("must be valid JSON: %v", err))
		}
	}
}

// ==================== CLONE SIMULATION VALIDATION ====================

// validateCloneWillSucceed simulates the clone process to ensure all transformations will succeed
func (m *postgresRepositoryManager) validateCloneWillSucceed(ctx context.Context, nodes []Node, result *ValidationResult) {
	// Simulate UUID generation and mapping
	columnMapping := make(map[string]string) // Maps node ID to generated UUID

	// Track waterfall groups that will be created
	waterfallGroups := make([]waterfallGroupInfo, 0)

	// First pass: Generate UUIDs for all nodes (including waterfall expansion)
	for i, node := range nodes {
		prefix := fmt.Sprintf("clone.nodes[%d]", i)

		if node.ColumnConfig != nil && node.ColumnConfig.WaterfallTemplateID != "" {
			// Waterfall expansion validation
			waterfall, err := m.GetWaterfallTemplate(ctx, node.ColumnConfig.WaterfallTemplateID)
			if err != nil {
				continue // Already validated in previous step
			}

			// Validate action sequence is not empty
			if len(waterfall.ActionSequence) == 0 {
				result.AddError(prefix+".waterfall_expansion", "waterfall template has empty action sequence")
				continue
			}

			// Simulate parent column UUID generation (aggregated/COALESCE column)
			parentUUID := generateMockUUID()
			columnMapping[node.ID] = parentUUID

			// Simulate provider column UUID generation (one per action in sequence)
			providerUUIDs := make([]string, 0, len(waterfall.ActionSequence))
			for range waterfall.ActionSequence {
				providerUUID := generateMockUUID()
				providerUUIDs = append(providerUUIDs, providerUUID)
			}

			// Simulate waterfall output child UUID generation for multi-output mappings.
			for _, outputTarget := range node.ColumnConfig.OutputMapping {
				if outputTarget == "" {
					continue
				}
				if _, exists := columnMapping[outputTarget]; !exists {
					columnMapping[outputTarget] = generateMockUUID()
				}
			}

			// Track waterfall group info
			waterfallGroups = append(waterfallGroups, waterfallGroupInfo{
				waterfallID:      node.ColumnConfig.WaterfallTemplateID,
				parentColumnUUID: parentUUID,
				providerUUIDs:    providerUUIDs,
				actionSequence:   waterfall.ActionSequence,
			})

			// Validate parent COALESCE formula can be built from provider UUIDs
			if len(providerUUIDs) == 0 {
				result.AddError(prefix+".waterfall_expansion", "waterfall expansion would create zero provider columns")
			} else {
				m.validateWaterfallParentFormula(providerUUIDs, prefix, result)
			}

			// Validate aggregated input mapping
			if len(waterfall.AggregatedInputMapping) > 0 && string(waterfall.AggregatedInputMapping) != "{}" && string(waterfall.AggregatedInputMapping) != "[]" {
				var aggInputMapping []map[string]interface{}
				if err := json.Unmarshal(waterfall.AggregatedInputMapping, &aggInputMapping); err != nil {
					result.AddError(prefix+".waterfall_expansion.aggregated_input_mapping",
						fmt.Sprintf("failed to parse aggregated input mapping: %v", err))
				} else {
					// Validate each input parameter definition has required fields
					for idx, inputParam := range aggInputMapping {
						paramName, hasName := inputParam["name"].(string)
						if !hasName || paramName == "" {
							result.AddError(prefix+".waterfall_expansion.aggregated_input_mapping",
								fmt.Sprintf("parameter at index %d is missing required 'name' field", idx))
						}
					}
				}
			}
		} else if (node.Type == "processor" || node.Type == "datasource") && node.ColumnConfig != nil && node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != "" {
			// Check if this is a multi-output action column
			action, _, err := m.resolveActionAndAccount(ctx, *node.ColumnConfig.ActionID, "", "")
			if err != nil {
				// If action cannot be resolved, treat as regular column
				columnMapping[node.ID] = generateMockUUID()
				continue
			}

			var outputFields []map[string]interface{}
			hasMultipleOutputs := false
			hasSelectedOutputFields := node.ColumnConfig != nil && len(node.ColumnConfig.SelectedOutputFields) > 0

			if len(action.OutputParameterSchema) > 0 {
				// Unmarshal directly from json.RawMessage
				// Handle both direct array and double-encoded JSON string cases
				if err := json.Unmarshal(action.OutputParameterSchema, &outputFields); err != nil {
					// Try double-encoded JSON string
					var schemaString string
					if err2 := json.Unmarshal(action.OutputParameterSchema, &schemaString); err2 == nil {
						if err3 := json.Unmarshal([]byte(schemaString), &outputFields); err3 == nil {
							hasMultipleOutputs = len(outputFields) > 1
						}
					}
				} else {
					hasMultipleOutputs = len(outputFields) > 1
				}
			}

			// Also treat as multi-output if selected_output_fields is specified (for single-output processors)
			if len(outputFields) > 0 && (hasMultipleOutputs || hasSelectedOutputFields) {
				// Multi-output processor expansion validation
				// Simulate parent column UUID generation (processor with boolean status)
				parentUUID := generateMockUUID()
				columnMapping[node.ID] = parentUUID

				// Build map of selected fields (if specified)
				selectedFieldsMap := make(map[string]bool)
				if node.ColumnConfig != nil && len(node.ColumnConfig.SelectedOutputFields) > 0 {
					for _, fieldName := range node.ColumnConfig.SelectedOutputFields {
						normalizedFieldName := normalizeID(fieldName)
						selectedFieldsMap[normalizedFieldName] = true
					}
				}

				// Simulate child column UUID generation and add to columnMapping.
				// Use just the field name as the key, not parent_id_field_name.
				// This allows direct references like "crm" in formulas/depends_on
				for j, outputField := range outputFields {
					fieldName, ok := outputField["name"].(string)
					if !ok || fieldName == "" {
						result.AddWarning(prefix+".multi_output_expansion",
							fmt.Sprintf("output field at index %d is missing required 'name' field", j))
						continue
					}

					// Filter: if selected_output_fields is specified, only add those fields
					normalizedFieldName := normalizeID(fieldName)
					if len(selectedFieldsMap) > 0 && !selectedFieldsMap[normalizedFieldName] {
						continue
					}

					childUUID := generateMockUUID()

					// Add child column with just the field name as key
					// This allows direct references like "crm" in formulas/depends_on
					if _, exists := columnMapping[normalizedFieldName]; !exists {
						columnMapping[normalizedFieldName] = childUUID
					}
				}
			} else {
				// Regular processor with single output
				columnMapping[node.ID] = generateMockUUID()
			}
		} else if node.ColumnConfig != nil && node.ColumnConfig.PromptID != "" {
			// AI columns are cloned as single columns.
			// Prompt existence/permissions are already validated earlier.
			columnMapping[node.ID] = generateMockUUID()
		} else {
			// Regular node UUID generation
			columnMapping[node.ID] = generateMockUUID()

			// If this is a webhook node, also add its body_mapping columns to columnMapping
			if node.ColumnConfig != nil && node.ColumnConfig.Type == "webhook" {
				webhookColumns := extractWebhookColumns(&node)
				for _, columnName := range webhookColumns {
					// Generate UUIDs for webhook-mapped columns
					if _, exists := columnMapping[columnName]; !exists {
						columnMapping[columnName] = generateMockUUID()
					}
				}
			}
		}
	}

	// Validate waterfall groups
	m.validateWaterfallGroups(ctx, waterfallGroups, result)

	// Second pass: Validate all references can be resolved
	for i, node := range nodes {
		prefix := fmt.Sprintf("clone.nodes[%d]", i)

		// Validate derived formulas can be converted
		if node.Type == "derived" && node.ColumnConfig != nil && node.ColumnConfig.Formula != "" {
			formulaRefs := extractFormulaReferences(node.ColumnConfig.Formula)
			for _, ref := range formulaRefs {
				if _, exists := columnMapping[ref]; !exists {
					result.AddError(prefix+".column_config.formula",
						fmt.Sprintf("formula reference '%s' cannot be resolved to UUID", ref))
				}
			}
		}

		// Validate input_mapping can be converted (skip datasource direct values and select/dynamic_select fields)
		if node.Type != "datasource" && node.ColumnConfig != nil && node.ColumnConfig.InputMapping != nil {
			// Identify select/dynamic_select fields that use direct mapping
			var selectDirectFields map[string]bool
			if node.ColumnConfig.ActionID != nil && *node.ColumnConfig.ActionID != "" {
				// Fetch ActionRegistry to get InputParameterSchema
				if actionRegistry, err := m.GetActionByID(ctx, *node.ColumnConfig.ActionID); err == nil {
					// Convert JSONBRaw to string
					inputParamSchemaStr := string(actionRegistry.InputParameterSchema)
					selectDirectFields = models.DirectValueInputFields(inputParamSchemaStr)
				}
			}

			for paramName, nodeID := range node.ColumnConfig.InputMapping {
				// Skip UUID validation for select/dynamic_select fields (they use direct values)
				if selectDirectFields != nil && selectDirectFields[paramName] {
					continue
				}

				if _, exists := columnMapping[nodeID]; !exists {
					result.AddError(prefix+".column_config.input_mapping",
						fmt.Sprintf("parameter '%s' references node '%s' which cannot be resolved to UUID", paramName, nodeID))
				}
			}
		}

		// Validate output_mapping can be converted
		if node.ColumnConfig != nil && node.ColumnConfig.OutputMapping != nil {
			for fieldName, nodeID := range node.ColumnConfig.OutputMapping {
				if _, exists := columnMapping[nodeID]; !exists {
					result.AddError(prefix+".column_config.output_mapping",
						fmt.Sprintf("field '%s' references node '%s' which cannot be resolved to UUID", fieldName, nodeID))
				}
			}
		}

		// Validate run_settings.depends_on can be converted
		if node.RunSettings != nil && len(node.RunSettings.DependsOn) > 0 {
			for _, depID := range node.RunSettings.DependsOn {
				if _, exists := columnMapping[depID]; !exists {
					result.AddError(prefix+".run_settings.depends_on",
						fmt.Sprintf("dependency '%s' cannot be resolved to UUID", depID))
				}
			}
		}
	}

	// Validate column mapping is complete
	if len(columnMapping) == 0 {
		result.AddError("clone.column_mapping", "no columns would be created during clone")
	}
}

// validateWaterfallParentFormula validates that the parent waterfall column formula can be properly built
func (m *postgresRepositoryManager) validateWaterfallParentFormula(providerUUIDs []string, prefix string, result *ValidationResult) {
	if len(providerUUIDs) == 0 {
		result.AddError(prefix+".waterfall_parent_formula", "no provider columns to build COALESCE formula")
		return
	}

	// Validate each provider UUID is valid
	for i, uuid := range providerUUIDs {
		if uuid == "" {
			result.AddError(prefix+".waterfall_parent_formula",
				fmt.Sprintf("provider %d has empty UUID", i))
		}
	}
}

// validateWaterfallGroups validates that waterfall groups will be properly created
func (m *postgresRepositoryManager) validateWaterfallGroups(ctx context.Context, groups []waterfallGroupInfo, result *ValidationResult) {
	for i, group := range groups {
		prefix := fmt.Sprintf("clone.waterfall_group[%d]", i)

		// Validate waterfall group will have proper structure
		if group.parentColumnUUID == "" {
			result.AddError(prefix, "parent column UUID is empty")
		}

		if len(group.providerUUIDs) == 0 {
			result.AddError(prefix, "no provider columns")
			continue
		}

		// Validate action sequence matches provider count
		if len(group.actionSequence) != len(group.providerUUIDs) {
			result.AddError(prefix,
				fmt.Sprintf("action sequence length (%d) does not match provider count (%d)",
					len(group.actionSequence), len(group.providerUUIDs)))
		}

		// Validate each provider column structure
		for j, actionID := range group.actionSequence {
			if actionID == "" {
				result.AddError(prefix+".action_sequence",
					fmt.Sprintf("action at position %d is empty", j))
				continue
			}

			// NOTE: We don't validate action exists in DB (see comment above about Redis cache)

			// Validate provider UUID exists
			if j >= len(group.providerUUIDs) || group.providerUUIDs[j] == "" {
				result.AddError(prefix+".provider_columns",
					fmt.Sprintf("provider column %d has invalid UUID", j))
			}
		}

		// Validate parent column references all providers
		if len(group.providerUUIDs) > 0 {
			expectedDependencies := len(group.providerUUIDs)
			if expectedDependencies == 0 {
				result.AddError(prefix+".parent_column",
					"parent column would have no dependencies on provider columns")
			}
		}
	}
}

// ==================== HELPER FUNCTIONS ====================

// isValidUUID validates UUID format
func isValidUUID(uuid string) bool {
	return uuidPattern.MatchString(uuid)
}

// generateMockUUID generates a mock UUID for validation purposes
func generateMockUUID() string {
	return "00000000-0000-0000-0000-000000000000"
}

// extractFormulaReferences extracts all {{node_id}} references from a formula
func extractFormulaReferences(formula string) []string {
	re := regexp.MustCompile(`\{\{([a-zA-Z0-9_.\[\]-]+)\}\}`)
	matches := re.FindAllStringSubmatch(formula, -1)

	refs := make([]string, 0, len(matches))
	seen := make(map[string]bool)

	for _, match := range matches {
		if len(match) > 1 {
			ref := match[1]
			if !seen[ref] {
				refs = append(refs, ref)
				seen[ref] = true
			}
		}
	}

	return refs
}

// extractWebhookColumns extracts column names from webhook body_mapping
func extractWebhookColumns(node *Node) []string {
	if node == nil || node.ColumnConfig == nil || node.ColumnConfig.Webhook == nil {
		return nil
	}

	webhook := node.ColumnConfig.Webhook
	if len(webhook.BodyMapping) == 0 {
		return nil
	}

	columns := make([]string, 0, len(webhook.BodyMapping))
	for columnName := range webhook.BodyMapping {
		columns = append(columns, columnName)
	}

	return columns
}

// extractHTTPEndpointColumns extracts column references from HTTP endpoint URL, headers, and body
func extractHTTPEndpointColumns(httpConfig *HTTPEndpointConfig) []string {
	if httpConfig == nil {
		return nil
	}

	columnRefs := make(map[string]bool)

	// Extract from URL: {{column_id}}
	urlRefs := extractFormulaReferences(httpConfig.URL)
	for _, ref := range urlRefs {
		columnRefs[ref] = true
	}

	// Extract from headers: {{column_id}}
	for _, headerValue := range httpConfig.Headers {
		headerRefs := extractFormulaReferences(headerValue)
		for _, ref := range headerRefs {
			columnRefs[ref] = true
		}
	}

	// Extract from body: {{column_id}}
	if len(httpConfig.Body) > 0 {
		bodyRefs := extractFormulaReferences(string(httpConfig.Body))
		for _, ref := range bodyRefs {
			columnRefs[ref] = true
		}
	}

	// Extract from query_params values: {{column_id}}
	for _, paramValue := range httpConfig.QueryParams {
		for _, ref := range extractFormulaReferences(paramValue) {
			columnRefs[ref] = true
		}
	}

	// Extract from path_params values: {{column_id}}
	for _, paramValue := range httpConfig.PathParams {
		for _, ref := range extractFormulaReferences(paramValue) {
			columnRefs[ref] = true
		}
	}

	// Convert map to slice
	columns := make([]string, 0, len(columnRefs))
	for col := range columnRefs {
		columns = append(columns, col)
	}

	return columns
}

// validateHTTPEndpointConfig validates HTTP endpoint configuration
func validateHTTPEndpointConfig(httpConfig *HTTPEndpointConfig, nodeIDMap map[string]bool, prefix string, result *ValidationResult) {
	if httpConfig == nil {
		return
	}

	// Validate URL
	if httpConfig.URL == "" {
		result.AddError(prefix+".http_endpoint.url", "URL is required")
		return
	}

	// Validate URL format (basic check)
	if !strings.HasPrefix(httpConfig.URL, "http://") && !strings.HasPrefix(httpConfig.URL, "https://") {
		result.AddError(prefix+".http_endpoint.url", "URL must start with http:// or https://")
	}

	// Validate method
	validMethods := map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}
	if httpConfig.Method == "" {
		result.AddError(prefix+".http_endpoint.method", "HTTP method is required")
	} else if !validMethods[httpConfig.Method] {
		result.AddError(prefix+".http_endpoint.method", fmt.Sprintf("Invalid HTTP method '%s'. Must be one of: GET, POST, PUT, PATCH, DELETE", httpConfig.Method))
	}

	// Validate timeout
	if httpConfig.Timeout < 0 {
		result.AddError(prefix+".http_endpoint.timeout", "Timeout must be non-negative")
	}
	if httpConfig.Timeout > 60 {
		result.AddWarning(prefix+".http_endpoint.timeout", "Timeout exceeds 60 seconds and will be capped")
	}

	// Validate path_params: each key must have a corresponding :key placeholder in the URL.
	// Use a boundary-aware regex so that :id does not falsely match inside :id2.
	for paramName := range httpConfig.PathParams {
		placeholderRe := regexp.MustCompile(`/:` + regexp.QuoteMeta(paramName) + `(?:[/?#]|$)`)
		if !placeholderRe.MatchString(httpConfig.URL) {
			result.AddError(prefix+".http_endpoint.path_params",
				fmt.Sprintf("path_param key '%s' has no corresponding ':%s' placeholder in the URL", paramName, paramName))
		}
	}

	// Extract and validate column references
	columnRefs := extractHTTPEndpointColumns(httpConfig)
	for _, ref := range columnRefs {
		if !nodeIDMap[ref] {
			result.AddError(prefix+".http_endpoint", fmt.Sprintf("Referenced column '%s' does not exist", ref))
		}
	}
}
