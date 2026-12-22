package services

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"
	"github.com/texauhq/texau-v3-workflows/pkg/formula/parser"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	formulaValidator "github.com/texauhq/texau-v3-workflows/services/backend/internal/formula/validator"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

const (
	// ProcessorColumnLimit is the maximum number of processor columns allowed per table
	ProcessorColumnLimit = 20
)

// ErrDAGCycleDetected is returned when creating or updating columns introduces a dependency cycle.
var ErrDAGCycleDetected = backendErrors.NewDomainError(
	backendErrors.CodeDAGCycleDetected,
	"circular dependency detected",
	http.StatusBadRequest,
	nil,
)

func newDAGCycleDetectedError(columnID, depID string) error {
	return &backendErrors.DomainError{
		Code:       backendErrors.CodeDAGCycleDetected,
		Message:    fmt.Sprintf("circular dependency detected: column '%s' cannot depend on '%s' as it would create a cycle", columnID, depID),
		StatusCode: http.StatusBadRequest,
		Cause:      ErrDAGCycleDetected,
	}
}

var (
	// Reused regexes for input_mapping/reference parsing on hot validation paths.
	templateColumnRefRegex = regexp.MustCompile(`\{\{([^{}]+)\}\}`)
	uuidExactRegex         = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// resolveInputMappingReference parses a single input_mapping value.
// Returns the column ID, referenced table ID (if cross-table), and whether it is cross-table.
// A plain string is a same-table column UUID or a static literal.
// An object {"tableInstanceId": "...", "columnId": "..."} is a cross-table ref.
func resolveInputMappingReference(value interface{}) (colID, refTableID string, isCrossTable bool) {
	switch v := value.(type) {
	case string:
		return v, "", false
	case map[string]interface{}:
		tID, _ := v["tableInstanceId"].(string)
		cID, _ := v["columnId"].(string)
		if tID != "" {
			return cID, tID, true
		}
	}
	return "", "", false
}

// extractUUIDColumnReferencesFromString extracts UUID column references from plain
// UUID values and {{uuid}}/{{uuid?}} templated values.
func (s *service) extractUUIDColumnReferencesFromString(value string) []string {
	refs := make([]string, 0)
	seen := make(map[string]struct{})

	// First collect templated references.
	matches := templateColumnRefRegex.FindAllStringSubmatch(value, -1)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		candidate := strings.TrimSuffix(match[1], "?")
		parsed, err := uuid.Parse(candidate)
		if err != nil {
			continue
		}
		normalized := parsed.String()
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		refs = append(refs, normalized)
	}

	// If no templated refs were found, check plain UUID format.
	if len(matches) == 0 {
		parsed, err := uuid.Parse(value)
		if err == nil {
			normalized := parsed.String()
			if _, exists := seen[normalized]; !exists {
				refs = append(refs, normalized)
			}
		}
	}

	return refs
}

// normalizeInputMappingReferenceKeys returns stable identity keys for all column
// references contained in an input_mapping value.
func (s *service) normalizeInputMappingReferenceKeys(value interface{}, currentTableID string) []string {
	keys := make([]string, 0)
	seen := make(map[string]struct{})

	switch v := value.(type) {
	case string:
		for _, colID := range s.extractUUIDColumnReferencesFromString(v) {
			key := "same:" + colID
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	case map[string]interface{}:
		tableInstanceID, _ := v["tableInstanceId"].(string)
		columnIDValue, _ := v["columnId"].(string)
		if tableInstanceID == "" || columnIDValue == "" {
			return keys
		}
		for _, colID := range s.extractUUIDColumnReferencesFromString(columnIDValue) {
			key := "cross:" + tableInstanceID + ":" + colID
			// Normalize same-table cross-table encoding to same-table identity so
			// duplicate detection cannot be bypassed with mixed encodings.
			if currentTableID != "" && tableInstanceID == currentTableID {
				key = "same:" + colID
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}

	return keys
}

func formatInputMappingReferenceForError(refKey string) string {
	if strings.HasPrefix(refKey, "same:") {
		return strings.TrimPrefix(refKey, "same:")
	}
	if strings.HasPrefix(refKey, "cross:") {
		parts := strings.SplitN(strings.TrimPrefix(refKey, "cross:"), ":", 2)
		if len(parts) == 2 {
			return fmt.Sprintf("table %s, column %s", parts[0], parts[1])
		}
	}
	return refKey
}

func parseInputMappingReferenceKey(refKey string) (tableID string, columnID string) {
	if strings.HasPrefix(refKey, "same:") {
		return "", strings.TrimPrefix(refKey, "same:")
	}
	if strings.HasPrefix(refKey, "cross:") {
		parts := strings.SplitN(strings.TrimPrefix(refKey, "cross:"), ":", 2)
		if len(parts) == 2 {
			return parts[0], parts[1]
		}
	}
	return "", ""
}

func (s *service) getInputMappingReferenceLabel(ctx context.Context, defaultTableID, refKey string) string {
	refTableID, refColumnID := parseInputMappingReferenceKey(refKey)
	if refColumnID == "" {
		return formatInputMappingReferenceForError(refKey)
	}

	tableIDForLookup := defaultTableID
	if refTableID != "" {
		tableIDForLookup = refTableID
	}

	if tableIDForLookup != "" && s.repo != nil {
		col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableIDForLookup, refColumnID)
		if err == nil && col != nil {
			label := col.DisplayName
			if label == "" {
				label = col.ColumnName
			}
			if label != "" {
				return label
			}
		}
	}

	return formatInputMappingReferenceForError(refKey)
}

// validateUniqueInputMappingColumnReferences ensures that one source column
// reference is mapped to only one input field key. Fields in skipFields (a processor's direct
// fields, whose {{uuid}} placeholders may repeat) are ignored.
func (s *service) validateUniqueInputMappingColumnReferences(ctx context.Context, tableID string, inputMapping map[string]interface{}, skipFields map[string]bool) error {
	if len(inputMapping) <= 1 {
		return nil
	}

	firstFieldByRef := make(map[string]string)
	for fieldName, value := range inputMapping {
		if skipFields[fieldName] {
			continue
		}
		refKeys := s.normalizeInputMappingReferenceKeys(value, tableID)
		if len(refKeys) == 0 {
			// Static/direct values are not treated as column references.
			continue
		}

		for _, refKey := range refKeys {
			if firstField, exists := firstFieldByRef[refKey]; exists && firstField != fieldName {
				referenceLabel := s.getInputMappingReferenceLabel(ctx, tableID, refKey)
				return backendErrors.NewValidationError(
					fmt.Sprintf(
						"input_mapping fields '%s' and '%s' reference the same column (%s); one column can be mapped to only one field",
						firstField,
						fieldName,
						referenceLabel,
					),
					nil,
				)
			}
			firstFieldByRef[refKey] = fieldName
		}
	}

	return nil
}

// validateCrossTableRef checks that:
//  1. The source table belongs to a workbook.
//  2. The referenced table is in the SAME workspace and the SAME workbook.
//  3. The referenced column exists in the referenced table.
//
// The workbook rule is a product rule of the waterfall template path, the only path that has
// always used this check. The security rule (same workspace, column in the referenced table)
// is validateCrossTableRefInWorkspace, which every other column write uses.
func (s *service) validateCrossTableRef(ctx context.Context, srcTableID, refTableID, refColID string) error {
	srcTable, err := s.repo.GetTableByID(ctx, srcTableID, "")
	if err != nil || srcTable == nil {
		return fmt.Errorf("source table '%s' not found", srcTableID)
	}
	if srcTable.WorkbookID == nil {
		return fmt.Errorf("cross-table references require the source table to belong to a workbook")
	}
	refTable, err := s.crossTableRefTableInWorkspace(ctx, srcTable, refTableID)
	if err != nil {
		return err
	}
	if refTable.WorkbookID == nil || *refTable.WorkbookID != *srcTable.WorkbookID {
		return fmt.Errorf("referenced table '%s' must be in the same workbook", refTableID)
	}
	if err := s.requireWorkbookRoleIfRestricted(ctx, *refTable.WorkbookID, srcTable.WorkspaceID, callerUserIDFromContext(ctx), models.WorkspaceRoleViewer); err != nil {
		return err
	}
	return s.crossTableRefColumnInTable(ctx, refTableID, refColID)
}

// crossTableRefTableInWorkspace loads the referenced table inside the source table's
// workspace. A table of another workspace is reported exactly like a missing one, so the
// check does not reveal other workspaces' ids.
func (s *service) crossTableRefTableInWorkspace(ctx context.Context, srcTable *models.TableInstance, refTableID string) (*models.TableInstance, error) {
	refTable, err := s.repo.GetTableByID(ctx, refTableID, srcTable.WorkspaceID)
	if err != nil || refTable == nil || refTable.WorkspaceID != srcTable.WorkspaceID {
		return nil, fmt.Errorf("referenced table '%s' not found", refTableID)
	}
	return refTable, nil
}

// crossTableRefColumnInTable checks that the referenced column belongs to the referenced table.
func (s *service) crossTableRefColumnInTable(ctx context.Context, refTableID, refColID string) error {
	col, err := s.repo.GetColumnByID(ctx, refColID)
	if err != nil || col == nil || col.TableInstanceID != refTableID {
		return fmt.Errorf("column '%s' does not exist in table '%s'", refColID, refTableID)
	}
	return nil
}

// checkWaterfallTemplateVisibility ensures a waterfall template is either public/system
// or owned by the caller's workspace.
func (s *service) checkWaterfallTemplateVisibility(ctx context.Context, templateID string, isPublic, isSystemTemplate bool, workspaceID string) error {
	if isPublic || isSystemTemplate || workspaceID == "" {
		return nil
	}
	wt, err := s.repo.GetWaterfallTemplateByID(ctx, templateID)
	if err != nil {
		return backendErrors.NewNotFoundError("waterfall template not found")
	}
	if wt == nil {
		return nil
	}
	if !isWaterfallTemplateVisibleToWorkspace(wt, workspaceID) {
		return backendErrors.NewNotFoundError("waterfall template not found")
	}
	return nil
}

// validateWaterfallInputMapping validates that the input_mapping contains all required (non-optional)
// fields from the waterfall template's AggregatedInputMapping
func (s *service) validateWaterfallInputMapping(ctx context.Context, tableID string, req *requests.CreateColumnRequest) error {
	// Get the waterfall template to access AggregatedInputMapping
	template, err := s.repo.GetWaterfallTemplate(ctx, *req.WaterfallTemplateID)
	if err != nil {
		return fmt.Errorf("failed to fetch waterfall template: %w", err)
	}
	if template == nil {
		return fmt.Errorf("waterfall template with ID '%s' not found", *req.WaterfallTemplateID)
	}
	workspaceID, _ := ctx.Value(contextkeys.WorkspaceID).(string)
	if err := s.checkWaterfallTemplateVisibility(ctx, template.ID, template.IsPublic, template.IsSystemTemplate, workspaceID); err != nil {
		return err
	}

	// Parse AggregatedInputMapping - it contains field definitions with optional flags
	var aggregatedInputMapping []interface{}
	if len(template.AggregatedInputMapping) > 0 && string(template.AggregatedInputMapping) != "{}" && string(template.AggregatedInputMapping) != "[]" {
		if err := json.Unmarshal(template.AggregatedInputMapping, &aggregatedInputMapping); err != nil {
			return nil
		}
	}

	if len(aggregatedInputMapping) == 0 {
		return nil
	}

	// Check if input_mapping is provided in processorConfig
	if req.ProcessorConfig == nil {
		return fmt.Errorf("processorConfig is required for waterfall columns")
	}

	inputMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{})
	if !ok || inputMapping == nil {
		return fmt.Errorf("input_mapping is required in processorConfig for waterfall columns")
	}
	if err := s.validateUniqueInputMappingColumnReferences(ctx, tableID, inputMapping, nil); err != nil {
		return err
	}

	// Build a map of field definitions for easy lookup
	fieldDefs := make(map[string]map[string]interface{})
	for _, field := range aggregatedInputMapping {
		if fieldMap, ok := field.(map[string]interface{}); ok {
			if name, ok := fieldMap["name"].(string); ok {
				fieldDefs[name] = fieldMap
			}
		}
	}

	// Validate that all required (non-optional) fields are present in input_mapping
	for _, field := range aggregatedInputMapping {
		fieldMap, ok := field.(map[string]interface{})
		if !ok {
			continue
		}

		fieldName, nameOk := fieldMap["name"].(string)
		if !nameOk {
			continue
		}

		// Check if field is optional
		optional := false
		if optVal, optOk := fieldMap["optional"].(bool); optOk {
			optional = optVal
		}

		// Skip validation for optional fields
		if optional {
			continue
		}

		// Check if required field exists in input_mapping
		value, exists := inputMapping[fieldName]
		if !exists || value == nil {
			// Check for empty string
			if strVal, ok := value.(string); ok && strVal == "" {
				exists = false
			}
		}

		if !exists || value == nil {
			displayName := ""
			if dispName, dispOk := fieldMap["displayName"].(string); dispOk {
				displayName = dispName
			}
			return fmt.Errorf("required field '%s' (%s) is missing from input_mapping", fieldName, displayName)
		}
	}

	// Batch validate all column IDs in a single query
	// First, collect all unique column IDs that need validation
	columnIDsToValidate := make(map[string]string) // colID -> fieldName
	for key, value := range inputMapping {
		fieldMap, ok := fieldDefs[key]
		if !ok {
			continue
		}

		if !models.IsDirectValueInputParam(fieldMap) {
			colID, refTableID, isCrossTable := resolveInputMappingReference(value)
			if isCrossTable {
				// Validate cross-table ref: same workbook + workbook RBAC + column exists in referenced table
				if err := s.validateCrossTableRef(ctx, tableID, refTableID, colID); err != nil {
					if _, isDomain := backendErrors.IsDomainError(err); isDomain {
						return err
					}
					return fmt.Errorf("input_mapping field '%s': %w", key, err)
				}
				continue
			}
			if strVal, ok := value.(string); ok {
				ids := s.extractColumnIDsFromString(strVal)
				for _, colID := range ids {
					columnIDsToValidate[colID] = key
				}
			}
		}
	}

	// Batch fetch all columns in a single query
	if len(columnIDsToValidate) > 0 {
		colIDs := make([]string, 0, len(columnIDsToValidate))
		for colID := range columnIDsToValidate {
			colIDs = append(colIDs, colID)
		}

		columns, err := s.repo.GetColumnsByIDs(ctx, colIDs, tableID)
		if err != nil {
			return fmt.Errorf("failed to validate column references: %w", err)
		}

		// Build a map of fetched column IDs for quick lookup
		fetchedColIDs := make(map[string]bool)
		for _, col := range columns {
			fetchedColIDs[col.ID] = true
		}

		// Check if any referenced column doesn't exist
		for colID, fieldName := range columnIDsToValidate {
			if !fetchedColIDs[colID] {
				return fmt.Errorf("input_mapping for field '%s' references column '%s' that does not exist in this table", fieldName, colID)
			}
		}
	}

	// Also check that all keys in input_mapping exist in AggregatedInputMapping (catch typos)
	for key := range inputMapping {
		if _, exists := fieldDefs[key]; !exists {
			return fmt.Errorf("input_mapping key '%s' does not exist in waterfall template's AggregatedInputMapping", key)
		}
	}
	return nil
}

// createWaterfallColumnsFromTemplate creates a waterfall column structure from a waterfall template.
//
// Returns: parentColumn, providerColumns, staticColumns (for aggregated output mapping), waterfallGroup, creditCostEstimate, error
func (s *service) createWaterfallColumnsFromTemplate(
	ctx context.Context,
	tableID string,
	workspaceID string,
	parentColumnID string,
	req *requests.CreateColumnRequest,
	table *models.TableInstance,
) (*models.TableColumn, []models.TableColumn, []models.TableColumn, *models.WaterfallGroup, int, error) {
	// 1. Fetch and validate the waterfall template
	template, err := s.repo.GetWaterfallTemplate(ctx, *req.WaterfallTemplateID)
	if err != nil {
		return nil, nil, nil, nil, 0, fmt.Errorf("waterfall template not found: %w", err)
	}
	if template == nil {
		return nil, nil, nil, nil, 0, fmt.Errorf("waterfall template with ID '%s' not found", *req.WaterfallTemplateID)
	}
	if err := s.checkWaterfallTemplateVisibility(ctx, template.ID, template.IsPublic, template.IsSystemTemplate, workspaceID); err != nil {
		return nil, nil, nil, nil, 0, err
	}

	// Validate action sequence
	if len(template.ActionSequence) == 0 {
		return nil, nil, nil, nil, 0, fmt.Errorf("waterfall template has empty action sequence")
	}
	if err := s.refusePerRecordProviders(ctx, template.ActionSequence...); err != nil {
		return nil, nil, nil, nil, 0, err
	}

	// Extract credit cost estimate from template
	creditCostEstimate := 0
	if template.CreditCostEstimate != nil {
		creditCostEstimate = *template.CreditCostEstimate
	}

	// Parse ActionOutputFields to map action IDs to their output keys
	// Note: Values can be either a single string or an array of strings
	actionOutputFields := make(map[string]interface{})
	if len(template.ActionOutputFields) > 0 && string(template.ActionOutputFields) != "{}" && string(template.ActionOutputFields) != "null" {
		if err := json.Unmarshal(template.ActionOutputFields, &actionOutputFields); err != nil {
			return nil, nil, nil, nil, 0, fmt.Errorf("failed to parse action output fields: %w", err)
		}
	}

	// 2. Create the WaterfallGroup
	waterfallGroupID := uuid.Must(uuid.NewV7()).String()

	// Parse JSON strings from template into appropriate types
	var additionalSettings, runSettings models.JSONB
	if len(template.AdditionalSettings) > 0 && string(template.AdditionalSettings) != "{}" {
		if err := json.Unmarshal(template.AdditionalSettings, &additionalSettings); err != nil {
			additionalSettings = models.JSONB{}
		}
	}
	if len(template.RunSettings) > 0 && string(template.RunSettings) != "{}" {
		if err := json.Unmarshal(template.RunSettings, &runSettings); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse run settings, using empty object")
			runSettings = models.JSONB{}
		}
	}

	// Parse aggregated input mapping from template for WaterfallGroup
	var aggregatedInputMapping json.RawMessage

	// If template doesn't have aggregated input mapping, check if request provides one
	if req.ProcessorConfig != nil {
		if inputMapping, exists := req.ProcessorConfig["input_mapping"]; exists {
			if mappingBytes, err := json.Marshal(inputMapping); err == nil {
				aggregatedInputMapping = json.RawMessage(mappingBytes)
			}
		}
	}

	// Extract input column IDs and names from input_mapping for WaterfallGroup
	var aggregatedRequiredInputColumnIDs []string
	var aggregatedRequiredInputColumnNames []string
	if req.ProcessorConfig != nil {
		if inputMapping, exists := req.ProcessorConfig["input_mapping"]; exists {
			if inputMappingMap, ok := inputMapping.(map[string]interface{}); ok {
				for key, value := range inputMappingMap {
					// Cross-table refs ({tableInstanceId, columnId}) are tracked separately; skip here
					if _, isCrossTable := value.(map[string]interface{}); isCrossTable {
						_ = key
						continue
					}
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
		}
	}

	waterfallGroup := &models.WaterfallGroup{
		ID:                                 waterfallGroupID,
		TableInstanceID:                    &tableID,
		Name:                               fmt.Sprintf("%s Waterfall", req.DisplayName),
		Description:                        template.Description,
		StopOnFirstSuccess:                 template.StopOnFirstSuccess,
		MaxProvidersToTry:                  template.MaxProvidersToTry,
		AggregatedInputMapping:             aggregatedInputMapping,
		AdditionalSettings:                 additionalSettings,
		CreditCostEstimate:                 creditCostEstimate,
		RunSettings:                        runSettings,
		AggregatedRequiredInputColumnIDs:   aggregatedRequiredInputColumnIDs,
		AggregatedRequiredInputColumnNames: aggregatedRequiredInputColumnNames,
	}

	// 3. Create provider columns (one per action in the template's action sequence)
	providerColumns := make([]models.TableColumn, 0, len(template.ActionSequence))
	providerColumnIDs := make([]string, 0, len(template.ActionSequence))
	runConditions := map[string]interface{}(nil)
	autoTrigger := false
	triggerColumns := []string{}

	for _, actionID := range template.ActionSequence {
		// Validate action exists
		action, err := s.repo.GetActionByID(ctx, actionID)
		if err != nil {
			return nil, nil, nil, nil, 0, fmt.Errorf("failed to fetch action '%s': %w", actionID, err)
		}
		if action == nil {
			return nil, nil, nil, nil, 0, fmt.Errorf("action with ID '%s' not found", actionID)
		}

		// Determine provider display name (prefer package display name if available)
		providerDisplayName := action.DisplayName

		// Get account ID for this action (use req.AccountID if provided, otherwise use Texau-provided)
		accountID := req.AccountID
		var pkg *models.ActionPackage

		// Handle Texau-provided packages (override accountID if package is Texau-provided)
		if action.PackageID != nil {
			if action.Package != nil {
				pkg = action.Package
			} else {
				pkg, err = s.repo.GetPackageByID(ctx, *action.PackageID)
				if err != nil {
					return nil, nil, nil, nil, 0, fmt.Errorf("failed to get package: %w", err)
				}
			}

			if pkg.IsTexauProvided && s.texauProvidersFor(ctx, workspaceID) {
				texauAccountID, err := s.texauAccountFor(ctx, pkg, *action.PackageID)
				if err != nil {
					return nil, nil, nil, nil, 0, err
				}
				accountID = &texauAccountID
			} else if accountID == nil && !s.texauProvidersFor(ctx, workspaceID) && pkg.PackageKey != richAPIPackageKey {
				// Not platform-bound (self-hosted): bind the workspace's own key for this package so
				// provider rows send it. RichAPI is resolved at runtime (ResolveRichAPIAccountOverride).
				// No key (or lookup error) keeps today's behavior: no account.
				if apiKey, keyErr := s.repo.GetOrganizationApiKey(ctx, workspaceID, *action.PackageID); keyErr == nil && apiKey != nil {
					accountID = &apiKey.ID
				}
			}
		}

		// If package is available, prefer package display name for provider
		if pkg != nil && pkg.DisplayName != "" {
			providerDisplayName = pkg.DisplayName
		}

		// Generate provider name and unique column name now that displayName/account handling is done
		providerColumnName := s.generateUniqueColumnName(ctx, tableID, workspaceID, providerDisplayName)

		// Generate provider column ID
		providerColumnID := uuid.Must(uuid.NewV7()).String()
		providerColumnIDs = append(providerColumnIDs, providerColumnID)

		// Build processor config for this provider
		processorConfig := map[string]interface{}{
			"waterfall_template_id": *req.WaterfallTemplateID,
			"action_id":             actionID,
			"action_output_key":     actionOutputFields[actionID],
		}

		// Filter input_mapping to only include keys relevant to this action's input schema
		// Each provider action has its own InputParameterSchema - only map inputs it accepts
		var dependsOnColumnIDs []string
		if req.ProcessorConfig != nil {
			if inputMapping, exists := req.ProcessorConfig["input_mapping"]; exists {
				if fullMapping, ok := inputMapping.(map[string]interface{}); ok && action.InputParameterSchema != nil {
					actionInputParams, parseErr := s.parseParameterSchema(action.InputParameterSchema)
					if parseErr == nil && len(actionInputParams) > 0 {
						filteredMapping := make(map[string]interface{})
						for paramName, value := range fullMapping {
							if _, accepted := actionInputParams[paramName]; accepted {
								filteredMapping[paramName] = value
								if valueStr, ok := value.(string); ok {
									ids := s.extractColumnIDsFromString(valueStr)
									dependsOnColumnIDs = append(dependsOnColumnIDs, ids...)
								}
							}
						}
						// For params the action accepts but the user didn't map,
						// store empty string so the workflow engine can detect
						// unmapped required fields and skip the provider early.
						for paramName := range actionInputParams {
							if _, exists := filteredMapping[paramName]; !exists {
								filteredMapping[paramName] = ""
							}
						}
						processorConfig["input_mapping"] = filteredMapping
					} else {
						return nil, nil, nil, nil, 0, fmt.Errorf("failed to parse input parameter schema for action '%s': %v", actionID, parseErr)
					}
				} else {
					return nil, nil, nil, nil, 0, fmt.Errorf("action '%s' has no input parameter schema", actionID)
				}
			}

			// Extract run_settings fields if provided in request
			if runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{}); ok {
				if rc, ok := runSettings["run_conditions"].(map[string]interface{}); ok {
					runConditions = rc
				}
				if at, ok := runSettings["auto_trigger"].(bool); ok {
					autoTrigger = at
				}
				if tc, ok := runSettings["trigger_columns"].([]string); ok {
					triggerColumns = tc
				} else if tc, ok := runSettings["trigger_columns"].([]interface{}); ok {
					for _, v := range tc {
						if s, ok := v.(string); ok {
							triggerColumns = append(triggerColumns, s)
						}
					}
				}
			}
			// Extract from run_settings.run_conditions
			if runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{}); ok {
				if runConditions, ok := runSettings["run_conditions"].(map[string]interface{}); ok {
					ids := s.extractColumnIDsFromRunConditionsFilter(runConditions)
					dependsOnColumnIDs = append(dependsOnColumnIDs, ids...)
				}
			}
		}

		// Add run_settings with depends_on populated from input_mapping
		processorConfig["run_settings"] = map[string]interface{}{
			"depends_on":      dependsOnColumnIDs,
			"auto_trigger":    autoTrigger,
			"run_conditions":  runConditions,
			"trigger_columns": triggerColumns,
		}

		providerColumn := models.TableColumn{
			ID:                providerColumnID,
			TableInstanceID:   tableID,
			ColumnName:        providerColumnName,
			DisplayName:       providerDisplayName,
			ColumnType:        "processor",
			DataType:          req.DataType,
			ColumnOrder:       0, // Will be set during insertion
			IsVisible:         true,
			IsRequired:        false,
			IsHiddenByDefault: false,
			ParentColumnID:    &parentColumnID,
			WaterfallGroupID:  &waterfallGroupID,
			ActionID:          &actionID,
			ProcessorConfig:   processorConfig,
			AccountID:         accountID,
			AutoUpdate:        false,
		}

		if req.IsVisible != nil {
			providerColumn.IsVisible = *req.IsVisible
		}

		providerColumns = append(providerColumns, providerColumn)
	}

	// 4. Create parent derived column with COALESCE formula
	// Build COALESCE formula referencing all provider columns
	var formulaParts []string
	for _, providerID := range providerColumnIDs {
		formulaParts = append(formulaParts, fmt.Sprintf("{{%s}}", providerID))
	}
	formula := fmt.Sprintf("COALESCE(%s)", strings.Join(formulaParts, ", "))
	derivedAutoTrigger := false
	derivedTriggerColumns := []string{}
	if runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{}); ok {
		if rc, ok := runSettings["run_conditions"].(map[string]interface{}); ok {
			runConditions = rc
			ids := s.extractColumnIDsFromRunConditionsFilter(rc)
			providerColumnIDs = append(providerColumnIDs, ids...)
		}
		if at, ok := runSettings["auto_trigger"].(bool); ok {
			derivedAutoTrigger = at
		}
		if tc, ok := runSettings["trigger_columns"].([]string); ok {
			derivedTriggerColumns = tc
		} else if tc, ok := runSettings["trigger_columns"].([]interface{}); ok {
			for _, v := range tc {
				if s, ok := v.(string); ok {
					derivedTriggerColumns = append(derivedTriggerColumns, s)
				}
			}
		}
	}

	derivedConfig := map[string]interface{}{
		"formula": formula,
		"run_settings": map[string]interface{}{
			"depends_on":      providerColumnIDs,
			"auto_trigger":    derivedAutoTrigger,
			"run_conditions":  runConditions,
			"trigger_columns": derivedTriggerColumns,
		},
	}

	parentColumn := &models.TableColumn{
		ID:                parentColumnID,
		TableInstanceID:   tableID,
		ColumnName:        s.generateUniqueColumnName(ctx, tableID, workspaceID, req.DisplayName),
		DisplayName:       req.DisplayName,
		ColumnType:        "derived",
		DataType:          req.DataType,
		DataSemanticType:  req.DataSemanticType,
		ColumnOrder:       0, // Will be set during insertion
		IsVisible:         true,
		IsRequired:        false,
		IsHiddenByDefault: false,
		WaterfallGroupID:  &waterfallGroupID,
		DerivedConfig:     derivedConfig,
		AutoUpdate:        false,
	}

	if req.IsVisible != nil {
		parentColumn.IsVisible = *req.IsVisible
	}
	if req.IsRequired != nil {
		parentColumn.IsRequired = *req.IsRequired
	}
	if req.IsHiddenByDefault != nil {
		parentColumn.IsHiddenByDefault = *req.IsHiddenByDefault
	}
	if req.AutoUpdate != nil {
		parentColumn.AutoUpdate = *req.AutoUpdate
	}

	// 5. Create static columns for aggregated output mapping
	staticColumns := make([]models.TableColumn, 0)
	staticOutputMapping := make(map[string]interface{})

	// Parse AggregatedOutputMapping from template
	var aggregatedOutputMapping []map[string]interface{}
	if len(template.AggregatedOutputMapping) > 0 && string(template.AggregatedOutputMapping) != "{}" && string(template.AggregatedOutputMapping) != "null" {
		if err := json.Unmarshal(template.AggregatedOutputMapping, &aggregatedOutputMapping); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse aggregated output mapping, skipping static column creation")
		} else {
			// Create static columns for each field in AggregatedOutputMapping
			for _, field := range aggregatedOutputMapping {
				fieldName := ""
				fieldDisplayName := ""
				fieldType := "text"
				fieldOptional := false

				if name, ok := field["name"].(string); ok {
					fieldName = name
				}
				if displayName, ok := field["displayName"].(string); ok {
					fieldDisplayName = displayName
				} else {
					fieldDisplayName = fieldName
				}
				if fieldTypeVal, ok := field["type"].(string); ok {
					fieldType = fieldTypeVal
				}
				if optional, ok := field["optional"].(bool); ok {
					fieldOptional = optional
				}

				if fieldName == "" {
					continue
				}

				// Generate unique column name
				staticColumnName := s.generateUniqueColumnName(ctx, tableID, workspaceID, fieldDisplayName)
				staticColumnID := uuid.Must(uuid.NewV7()).String()

				// Create static column
				staticColumn := models.TableColumn{
					ID:                staticColumnID,
					TableInstanceID:   tableID,
					ColumnName:        staticColumnName,
					DisplayName:       fieldDisplayName,
					ColumnType:        "static",
					DataType:          fieldType,
					ColumnOrder:       0, // Will be set during insertion
					IsVisible:         true,
					IsRequired:        !fieldOptional,
					IsHiddenByDefault: false,
					ParentColumnID:    &parentColumnID,
					WaterfallGroupID:  &waterfallGroupID,
					AutoUpdate:        false,
				}

				staticColumns = append(staticColumns, staticColumn)

				// Add to output mapping
				staticOutputMapping[fieldName] = staticColumnID
			}
		}
	}

	// 6. Update all provider columns' processor config to include the static output mapping
	if len(staticOutputMapping) > 0 {
		for i := range providerColumns {
			if providerColumns[i].ProcessorConfig != nil {
				if procConfig, ok := providerColumns[i].ProcessorConfig.(map[string]interface{}); ok {
					procConfig["output_mapping"] = staticOutputMapping
					providerColumns[i].ProcessorConfig = procConfig
				}
			}
		}
	}

	return parentColumn, providerColumns, staticColumns, waterfallGroup, creditCostEstimate, nil
}

// CreateTableColumn creates a new column in a table with smart dependency management
// This includes:
// - Auto-updating trigger_columns in referenced columns when auto_update is true
// - Adding processorConfig to static columns if they're referenced by processor columns
// - Updating column mapping and graph structure
// - Validating circular dependencies and column references
// - Creating child columns for processor columns based on output_mapping
// CreateTableColumn takes the table lock for a token request (withAgentTableLock) and then runs
// createTableColumn, whose agent guard therefore reads current state.
func (s *service) CreateTableColumn(ctx context.Context, tableID string, workspaceID string, req *requests.CreateColumnRequest) (*models.TableColumn, error) {
	var out *models.TableColumn
	err := s.withAgentTableLock(ctx, tableID, workspaceID, func(ctx context.Context) error {
		var err error
		out, err = s.createTableColumn(ctx, tableID, workspaceID, req)
		return err
	})
	return out, err
}

func (s *service) createTableColumn(ctx context.Context, tableID string, workspaceID string, req *requests.CreateColumnRequest) (*models.TableColumn, error) {
	if err := s.agentGuardColumnCreate(ctx, tableID, workspaceID, req); err != nil {
		return nil, err
	}
	if err := s.requireAccountInWorkspace(ctx, workspaceID, req.AccountID); err != nil {
		return nil, err
	}
	if err := s.refusePerRecordProviderColumn(ctx, nil, req.ActionID, req.WaterfallGroupID, req.ParentColumnID); err != nil {
		return nil, err
	}
	if err := s.refuseStandaloneEmailFinder(nil, req.ActionID, req.WaterfallGroupID, req.ParentColumnID); err != nil {
		return nil, err
	}
	// Canonical config keys before anything reads the configs.
	if err := s.canonicalizeCreateColumnConfigs(ctx, workspaceID, req); err != nil {
		return nil, err
	}

	// 0. Extract prompt_config from processorConfig if present (handles nested JSON structure)
	if req.PromptConfig == nil && req.ProcessorConfig != nil {
		if promptConfigRaw, exists := req.ProcessorConfig["promptConfig"]; exists {
			promptConfigMap, err := s.parseJSONBToMap(promptConfigRaw)
			if err == nil && promptConfigMap != nil {
				// Extract fields from map to struct
				promptConfig := &requests.CreatePromptInlineRequest{}

				if v, ok := promptConfigMap["name"].(string); ok {
					promptConfig.Name = v
				}
				if v, ok := promptConfigMap["source"].(string); ok {
					promptConfig.Source = v
				}
				if v, ok := promptConfigMap["description"].(string); ok {
					promptConfig.Description = v
				}
				if v, ok := promptConfigMap["modelId"].(string); ok {
					promptConfig.ModelID = v
				}
				if v, ok := promptConfigMap["userPrompt"].(string); ok {
					promptConfig.UserPrompt = v
				}
				if v, ok := promptConfigMap["systemPrompt"].(string); ok {
					promptConfig.SystemPrompt = v
				}
				if v, ok := promptConfigMap["outputType"].(string); ok {
					promptConfig.OutputType = v
				}
				if v, ok := promptConfigMap["temperature"].(string); ok {
					promptConfig.Temperature = v
				}
				if v, ok := promptConfigMap["maxTokens"].(float64); ok {
					intVal := int(v)
					promptConfig.MaxTokens = &intVal
				}
				if v, ok := promptConfigMap["maxInputCharacter"].(float64); ok {
					promptConfig.MaxInputCharacter = int(v)
				}
				if v, ok := promptConfigMap["maxOutputTokens"].(float64); ok {
					promptConfig.MaxOutputTokens = int(v)
				}
				if v, ok := promptConfigMap["use_web_search"].(bool); ok {
					promptConfig.UseWebSearch = v
				}
				if v, ok := promptConfigMap["isPublic"].(bool); ok {
					promptConfig.IsPublic = &v
				}
				if v, exists := promptConfigMap["outputColumnFormat"]; exists {
					promptConfig.OutputColumnFormat = v
				}
				if v, ok := promptConfigMap["tags"].([]interface{}); ok {
					tags := make([]string, 0, len(v))
					for _, tag := range v {
						if tagStr, ok := tag.(string); ok {
							tags = append(tags, tagStr)
						}
					}
					promptConfig.Tags = tags
				}

				req.PromptConfig = promptConfig

				// If this is a system prompt, populate missing fields (modelId, use_web_search, etc.) from DB
				if req.PromptConfig.Source == string(models.PromptSourceSystem) && req.PromptID != nil {
					if systemPrompt, fetchErr := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, *req.PromptID); fetchErr == nil && systemPrompt != nil {
						req.PromptConfig.ModelID = systemPrompt.ModelID
						req.PromptConfig.UseWebSearch = systemPrompt.UseWebSearch
						req.PromptConfig.MaxInputCharacter = systemPrompt.MaxInputCharacter
						req.PromptConfig.MaxOutputTokens = systemPrompt.MaxOutputTokens
						req.PromptConfig.OutputType = systemPrompt.OutputType
						req.PromptConfig.Temperature = systemPrompt.Temperature
					}
				}
			}
		}
	}

	// 0.1 Validate userPrompt length against maxInputCharacter for AI columns
	if req.PromptConfig != nil && req.ColumnType == "processor" {
		maxInputChars := req.PromptConfig.MaxInputCharacter
		userPromptLen := len(req.PromptConfig.UserPrompt)

		if maxInputChars > 0 && userPromptLen > maxInputChars {

			return nil, fmt.Errorf(
				"AI prompt is too large (%d characters). Maximum allowed: %d characters. "+
					"Please reduce the prompt length or increase 'maxInputCharacter' in the AI column settings",
				userPromptLen,
				maxInputChars,
			)
		}
	}

	// 1. Verify table exists
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("table not found")
	}

	// 1.5 Validate column count and processor column limits against workspace entitlement
	if err := s.validateProcessorColumnLimit(ctx, tableID, workspaceID, req); err != nil {
		return nil, err
	}

	// 2. Generate unique columnName from displayName
	if req.DisplayName == "" {
		return nil, fmt.Errorf("displayName is required")
	}

	// Fetch all columns once — reused for name uniqueness checks and max order calculation
	allExistingColumns, err := s.getTableColumnsForNaming(ctx, tableID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch existing columns: %w", err)
	}
	columnName := s.generateUniqueColumnNameFromColumns(req.DisplayName, allExistingColumns)

	// 3. Generate parent column ID upfront (needed for child column linkage)
	parentColumnID := uuid.Must(uuid.NewV7()).String()

	// 4. For derived columns: validate formula syntax and swap {{columnName}} → {{uuid}}
	// This runs BEFORE validateColumnCreate so that the formula has UUIDs for column reference validation
	if req.ColumnType == "derived" && req.DerivedConfig != nil {
		swappedConfig, err := s.validateAndSwapDerivedConfigColumnNames(ctx, tableID, req.DerivedConfig)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Derived config validation failed")
			return nil, err
		}
		req.DerivedConfig = swappedConfig
	}

	// 4.1 Validate the create request (column references now have UUIDs)
	// validateColumnCreate may auto-increment req.DisplayName and req.ColumnName if displayName already exists
	if err := s.validateColumnCreate(ctx, tableID, workspaceID, &columnName, req, allExistingColumns); err != nil {
		return nil, err
	}

	if req.ProcessorConfig != nil {
		if err := s.validateProcessorFunctionOwnership(ctx, workspaceID, req.ProcessorConfig); err != nil {
			return nil, err
		}
	}
	// 4.2 Auto-assign Texau account for isTexauProvided packages
	if req.ActionID != nil {
		// Only for action-based columns (not webhook-based)
		// Skip if WebhookConfigID is set (webhook-based datasource/out columns)
		if req.WebhookConfigID == nil {
			action, err := s.repo.GetActionByID(ctx, *req.ActionID)
			if err != nil {
				return nil, fmt.Errorf("failed to get action: %w", err)
			}

			// Validate action compatibility with workspace entitlement
			if err := s.validateActionEntitlementCompatibility(ctx, workspaceID, action); err != nil {
				return nil, err
			}

			if action.PackageID != nil {
				// Use preloaded Package if available (from DB), otherwise fetch separately (cache case)
				var pkg *models.ActionPackage
				if action.Package != nil {
					pkg = action.Package
				} else {
					// Package not preloaded (likely from cache), fetch it separately
					pkg, err = s.repo.GetPackageByID(ctx, *action.PackageID)
					if err != nil {
						return nil, fmt.Errorf("failed to get package: %w", err)
					}
				}

				if pkg.IsTexauProvided && s.texauProvidersFor(ctx, workspaceID) {
					// Always override accountId for Texau-provided packages
					texauAccountID, err := s.texauAccountFor(ctx, pkg, *action.PackageID)
					if err != nil {
						return nil, err
					}
					req.AccountID = &texauAccountID
				}
			}
		}
	}

	// Variable to store prompt dependency UUIDs extracted from request (before substitution)
	// Used for building depends_on array in prepareAIColumnFromPrompt
	var promptDependencyUUIDs []string

	// 4.1 Handle inline prompt creation for AI columns
	// If promptConfig is provided, create the prompt first and set promptId
	if req.PromptConfig != nil && req.ColumnType == "processor" {
		// Validate prompt dependencies before creating the prompt
		// Extract UUIDs from the original user prompt (before substitution)
		promptDependencyUUIDs = s.extractUUIDsFromAIPrompt(req.PromptConfig.UserPrompt)
		if len(promptDependencyUUIDs) > 0 {
			if err := s.validateAIPromptDependencies(ctx, tableID, workspaceID, promptDependencyUUIDs, table); err != nil {
				return nil, fmt.Errorf("invalid prompt dependencies: %w", err)
			}
			s.logger.WithFields(ctx, map[string]interface{}{
				"extractedUUIDs": promptDependencyUUIDs,
				"count":          len(promptDependencyUUIDs),
			}).Info("AI column prompt dependencies validated")
		}

		// Get userID from context (set by auth middleware)
		userID, _ := ctx.Value(contextkeys.UserID).(string)
		if userID == "" {
			return nil, fmt.Errorf("user authentication required for AI column creation")
		}

		// Substitute UUIDs with column keys in UserPrompt and SystemPrompt

		columnMapping := make(map[string]interface{})
		if table.ColumnMapping != nil {
			columnMapping = table.ColumnMapping
		}
		userPrompt := req.PromptConfig.UserPrompt
		if userPrompt != "" {
			userPrompt = s.substituteUUIDsWithColumnKeys(ctx, userPrompt, columnMapping)
		}

		systemPrompt := req.PromptConfig.SystemPrompt
		if systemPrompt != "" {
			systemPrompt = s.substituteUUIDsWithColumnKeys(ctx, systemPrompt, columnMapping)
		}

		// Create the prompt using the inline config with substituted prompts
		if req.PromptID == nil {
			promptReq := &requests.CreatePromptRequest{
				Name:               req.PromptConfig.Name,
				Description:        req.PromptConfig.Description,
				Tags:               req.PromptConfig.Tags,
				ModelID:            req.PromptConfig.ModelID,
				Source:             models.PromptSourceUser,
				UserPrompt:         userPrompt,
				SystemPrompt:       systemPrompt,
				OutputType:         req.PromptConfig.OutputType,
				Temperature:        req.PromptConfig.Temperature,
				MaxTokens:          req.PromptConfig.MaxTokens,
				MaxInputCharacter:  req.PromptConfig.MaxInputCharacter,
				MaxOutputTokens:    req.PromptConfig.MaxOutputTokens,
				UseWebSearch:       req.PromptConfig.UseWebSearch,
				IsPublic:           req.PromptConfig.IsPublic,
				OutputColumnFormat: req.PromptConfig.OutputColumnFormat,
			}

			promptResp, createErr := s.CreatePrompt(ctx, table.WorkspaceID, userID, promptReq)
			if createErr != nil {
				return nil, fmt.Errorf("failed to create prompt for AI column: %w", createErr)
			}

			// Set the promptId on the request
			req.PromptID = &promptResp.ID

			s.logger.WithFields(ctx, map[string]interface{}{
				"promptID":    promptResp.ID,
				"promptName":  promptResp.Name,
				"workspaceID": table.WorkspaceID,
			}).Info("Created inline prompt for AI column")
		}
	}

	// 5. Ensure configs have run_settings if they have dependencies
	s.ensureRunSettingsInConfigs(req)

	// 6. Validate and sync input_mapping with depends_on (must be before prepareChildColumns)
	s.syncInputMappingWithDependsOn(ctx, req)

	// 6.1 Reject cycles introduced by the newly created column
	if err := s.checkCircularDependenciesForCreate(ctx, tableID, parentColumnID, req); err != nil {
		return nil, err
	}

	// 7. Handle waterfall column creation from template
	// This creates a waterfall with parent derived column + provider processor columns
	// When this is used, we skip the normal processor column handling
	var childColumnsToCreate []models.TableColumn
	var waterfallGroup *models.WaterfallGroup
	var waterfallParentColumn *models.TableColumn
	var waterfallCreditCost int

	if req.WaterfallTemplateID != nil && req.ColumnType == "processor" {
		// Validate waterfall input_mapping before creating columns
		wfCtx := context.WithValue(ctx, contextkeys.WorkspaceID, workspaceID)
		if err := s.validateWaterfallInputMapping(wfCtx, tableID, req); err != nil {
			return nil, err
		}

		parentColumn, providerColumns, staticColumns, wfGroup, wfCreditCost, wfErr := s.createWaterfallColumnsFromTemplate(
			ctx, tableID, workspaceID, parentColumnID, req, table,
		)
		if wfErr != nil {
			return nil, wfErr
		}

		// Store for later use - the waterfall parent column will be created in the transaction
		// Combine provider columns and static columns
		childColumnsToCreate = append(providerColumns, staticColumns...)
		waterfallGroup = wfGroup
		waterfallParentColumn = parentColumn

		// Update columnName with the waterfall parent's column name
		columnName = parentColumn.ColumnName

		// For waterfall, we skip normal column creation and use the waterfall parent column
		// Set req.ColumnType to "derived" for the waterfall parent
		req.ColumnType = "derived"

		// Store waterfall credit cost for later use in the transaction
		waterfallCreditCost = wfCreditCost
	}

	// 8. Extract child column info from output_mapping for processor, datasource, and out columns
	// Skip if waterfall was already created
	if waterfallGroup == nil && req.ColumnType == "processor" {
		if req.PromptID != nil {
			// AI Column path - use prompt to build processorConfig and child columns
			inputMapping, _ := req.ProcessorConfig["input_mapping"].(map[string]interface{})
			if inputMapping == nil {
				inputMapping = make(map[string]interface{})
			}

			processorConfig, childCols, prepErr := s.prepareAIColumnFromPrompt(
				ctx, workspaceID, *req.PromptID, inputMapping, promptDependencyUUIDs, req.PromptConfig,
			)
			if prepErr != nil {
				return nil, fmt.Errorf("failed to prepare AI column: %w", prepErr)
			}

			// Update request with the built processorConfig
			req.ProcessorConfig = processorConfig
			childColumnsToCreate = childCols

			// Set dataType based on prompt outputType
			prompt, _ := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, *req.PromptID)
			if prompt != nil && prompt.OutputType == "json" {
				req.DataType = "json"
			} else {
				req.DataType = "text"
			}

			// Increment prompt usage count
			_ = s.repo.IncrementPromptUsageCount(ctx, *req.PromptID)

		} else if req.ActionID != nil && req.ProcessorConfig != nil {
			// Traditional action-based processor path
			childColumnsToCreate, err = s.prepareChildColumnsFromOutputMapping(ctx, tableID, workspaceID, parentColumnID, *req.ActionID, req.ProcessorConfig, req.AccountID)
			if err != nil {
				return nil, fmt.Errorf("failed to prepare child columns: %w", err)
			}
		}
	} else if req.ColumnType == "datasource" && req.ActionID != nil && req.DatasourceConfig != nil {
		// Action-based datasource path - extract child columns from output_mapping
		childColumnsToCreate, err = s.prepareChildColumnsFromOutputMapping(ctx, tableID, workspaceID, parentColumnID, *req.ActionID, req.DatasourceConfig, req.AccountID)
		if err != nil {
			return nil, fmt.Errorf("failed to prepare child columns: %w", err)
		}
	} else if req.ColumnType == "out" && req.ActionID != nil && req.ProcessorConfig != nil {
		// Action-based out path - extract child columns from output_mapping
		childColumnsToCreate, err = s.prepareChildColumnsFromOutputMapping(ctx, tableID, workspaceID, parentColumnID, *req.ActionID, req.ProcessorConfig, req.AccountID)
		if err != nil {
			return nil, fmt.Errorf("failed to prepare child columns: %w", err)
		}
	}

	// 8. Determine column order if not provided
	columnOrder := 0
	if req.ColumnOrder != nil {
		columnOrder = *req.ColumnOrder
	} else {
		// Derive max column order from pre-fetched columns (avoids extra DB call)
		for _, col := range allExistingColumns {
			if col.ColumnOrder >= columnOrder {
				columnOrder = col.ColumnOrder + 1
			}
		}
	}

	// 8.1 Validate run_conditions - must reference columns with lower order
	if err := s.validateRunConditionsInCreateConfigs(ctx, tableID, columnOrder, req); err != nil {
		return nil, err
	}

	// 9. Calculate total columns to insert (parent + children)
	totalColumnsToInsert := 1 + len(childColumnsToCreate)

	// 10. Reorder existing columns to make space for all new columns (single DB call)
	if err := s.repo.ReorderColumnsOnInsertByCount(ctx, tableID, columnOrder, totalColumnsToInsert); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to reorder columns")
		return nil, fmt.Errorf("failed to reorder columns: %w", err)
	}

	// 10.5 Encrypt HTTP endpoint headers before storing in DB
	if req.ProcessorConfig != nil {
		if err := s.encryptHTTPEndpointHeaders(req.ProcessorConfig, false); err != nil {
			return nil, fmt.Errorf("failed to encrypt HTTP endpoint headers: %w", err)
		}
	}

	// 11. Create the parent column with the pre-generated ID
	// For waterfall columns, use the pre-configured parent column from createWaterfallColumnsFromTemplate
	var column *models.TableColumn
	if waterfallParentColumn != nil {
		// Use the waterfall parent column (already configured with derived formula)
		column = waterfallParentColumn
		column.ColumnOrder = columnOrder
	} else {
		// Normal column creation path
		column = &models.TableColumn{
			ID:                parentColumnID,
			TableInstanceID:   tableID,
			ColumnName:        columnName,
			DisplayName:       req.DisplayName,
			ColumnType:        req.ColumnType,
			DataType:          req.DataType,
			DataSemanticType:  req.DataSemanticType,
			ColumnOrder:       columnOrder,
			IsVisible:         true,
			IsRequired:        false,
			IsHiddenByDefault: false,
			ParentColumnID:    req.ParentColumnID,
			WaterfallGroupID:  req.WaterfallGroupID,
			ActionID:          req.ActionID,
			WebhookConfigID:   req.WebhookConfigID,
			ProcessorConfig:   req.ProcessorConfig,
			DerivedConfig:     req.DerivedConfig,
			DatasourceConfig:  req.DatasourceConfig,
			OutConfig:         req.OutConfig,
			AccountID:         req.AccountID,
			ValidationRules:   req.ValidationRules,
			AutoUpdate:        false,
		}

		// Override defaults if provided
		if req.IsVisible != nil {
			column.IsVisible = *req.IsVisible
		}
		if req.IsRequired != nil {
			column.IsRequired = *req.IsRequired
		}
		if req.IsHiddenByDefault != nil {
			column.IsHiddenByDefault = *req.IsHiddenByDefault
		}
		if req.AutoUpdate != nil {
			column.AutoUpdate = *req.AutoUpdate
		}
	}

	// Ensure child columns always get unique display names and column names.
	// This prevents collisions when multiple processor columns emit the same output labels
	// (e.g. "First Name" from different actions).
	if len(childColumnsToCreate) > 0 {
		reservedColumns := make([]models.TableColumn, 0, len(allExistingColumns)+1)
		reservedColumns = append(reservedColumns, allExistingColumns...)
		reservedColumns = append(reservedColumns, models.TableColumn{
			DisplayName: column.DisplayName,
			ColumnName:  column.ColumnName,
		})
		s.ensureUniqueNamesForColumns(childColumnsToCreate, reservedColumns)
	}

	// 12. Set column order for child columns (they come after parent)
	for i := range childColumnsToCreate {
		childColumnsToCreate[i].ColumnOrder = columnOrder + 1 + i
		childColumnsToCreate[i].TableInstanceID = tableID
	}

	// 13. Execute column creation and related updates in a transaction
	// This ensures atomicity - if any critical operation fails, the entire column creation is rolled back
	var createdColumn *models.TableColumn
	err = s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		// 13.0. Create waterfall group FIRST (before columns) due to foreign key constraint
		// WaterfallGroup must exist before columns can reference it
		if waterfallGroup != nil {
			if err := s.repo.CreateWaterfallGroup(txCtx, waterfallGroup); err != nil {
				s.logger.WithError(txCtx, err).Error("Failed to create waterfall group")
				return fmt.Errorf("failed to create waterfall group: %w", err)
			}
		}

		// 13.1. Insert the parent column into the database
		if err := s.repo.CreateTableColumn(txCtx, column); err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to create parent column")
			return fmt.Errorf("failed to create parent column: %w", err)
		}

		// 13.2. Bulk insert child columns if any
		if len(childColumnsToCreate) > 0 {
			if err := s.repo.BulkCreateTableColumns(txCtx, childColumnsToCreate); err != nil {
				s.logger.WithError(txCtx, err).Error("Failed to bulk create child columns")
				return fmt.Errorf("failed to bulk create child columns: %w", err)
			}
		}

		// 13.3. Handle post-creation updates (trigger_columns, column mapping, graph structure)
		// These are critical operations that affect data integrity, so failures should rollback the transaction
		autoUpdate := false
		if req.AutoUpdate != nil {
			autoUpdate = *req.AutoUpdate
		}

		if err := s.handlePostColumnCreate(txCtx, tableID, column.ID, req, autoUpdate); err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to handle post-creation updates")
			return fmt.Errorf("failed to update trigger_columns in dependent columns: %w", err)
		}

		// 13.4. Update column mapping for parent and children in a single DB call
		allColumns := make([]*models.TableColumn, 0, 1+len(childColumnsToCreate))
		allColumns = append(allColumns, column)
		for i := range childColumnsToCreate {
			allColumns = append(allColumns, &childColumnsToCreate[i])
		}
		if err := s.addColumnsToColumnMappingBatch(txCtx, table, allColumns); err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to update column mapping")
			return fmt.Errorf("failed to update column mapping: %w", err)
		}

		// 13.5. Update graph structure (critical for dependency tracking)
		if err := s.updateGraphStructureForColumn(txCtx, tableID); err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to update graph structure")
			return fmt.Errorf("failed to update graph structure: %w", err)
		}

		// 13.6. Increment credit cost estimate for processor, datasource, and out columns with actionID
		if (req.ColumnType == "processor" || req.ColumnType == "datasource" || req.ColumnType == "out") && req.ActionID != nil {
			credits, credErr := s.calculateActionColumnCreditEstimate(txCtx, workspaceID, req.ColumnType, *req.ActionID, req.DatasourceConfig)
			if credErr != nil {
				s.logger.WithError(txCtx, credErr).Error("Failed to calculate action credit cost estimate")
				return fmt.Errorf("failed to calculate action credit cost estimate: %w", credErr)
			} else if credits > 0 {
				// Increment the table's CreditCostEstimate
				newCreditCostEstimate := table.CreditCostEstimate + credits
				tableUpdates := map[string]interface{}{
					"creditCostEstimate": newCreditCostEstimate,
				}
				if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, tableUpdates); err != nil {
					s.logger.WithError(txCtx, err).Error("Failed to update table credit cost estimate")
					return fmt.Errorf("failed to update table credit cost estimate: %w", err)
				}
			}
		}

		if req.ColumnType == "processor" && req.PromptConfig != nil {
			model, err := s.repo.GetAIModelByID(txCtx, req.PromptConfig.ModelID)
			if err != nil {
				s.logger.WithError(txCtx, err).Warn("Failed to get AI model for credit cost estimate")
			} else {
				credits := model.CreditCostEstimate
				if req.PromptConfig.UseWebSearch {
					credits += milicreditsPerCredit
				}
				if credits > 0 {
					// Increment the table's CreditCostEstimate
					newCreditCostEstimate := table.CreditCostEstimate + credits
					tableUpdates := map[string]interface{}{
						"creditCostEstimate": newCreditCostEstimate,
					}
					if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, tableUpdates); err != nil {
						s.logger.WithError(txCtx, err).Error("Failed to update table credit cost estimate")
						return fmt.Errorf("failed to update table credit cost estimate: %w", err)
					}
				}
			}
		}
		if req.ProcessorConfig != nil && req.ProcessorConfig["http_endpoint"] != nil {
			if _, ok := req.ProcessorConfig["http_endpoint"].(map[string]interface{}); ok {
				credits := milicreditsPerCredit // Flat credit cost for HTTP endpoint processor columns
				// Increment the table's CreditCostEstimate
				newCreditCostEstimate := table.CreditCostEstimate + credits
				tableUpdates := map[string]interface{}{
					"creditCostEstimate": newCreditCostEstimate,
				}
				if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, tableUpdates); err != nil {
					s.logger.WithError(txCtx, err).Error("Failed to update table credit cost estimate for HTTP endpoint processor column")
					return fmt.Errorf("failed to update table credit cost estimate: %w", err)
				}
			}
		}

		// 13.6.3. Handle outgoing webhook columns: add 1 static credit
		if req.ColumnType == "out" && column.OutConfig != nil {
			outConfigMap, err := s.parseJSONBToMap(column.OutConfig)
			if err == nil {
				if configType, ok := outConfigMap["type"].(string); ok && configType == "OUTGOING" {
					if isActive, ok := outConfigMap["isActive"].(bool); ok && isActive {
						// Increment the table's CreditCostEstimate by 1 credit in milicredits for outgoing webhook
						newCreditCostEstimate := table.CreditCostEstimate + milicreditsPerCredit
						tableUpdates := map[string]interface{}{
							"creditCostEstimate": newCreditCostEstimate,
						}
						if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, tableUpdates); err != nil {
							s.logger.WithError(txCtx, err).Error("Failed to update table credit cost estimate for outgoing webhook")
							return fmt.Errorf("failed to update table credit cost estimate: %w", err)
						}
						s.logger.WithFields(txCtx, map[string]interface{}{
							"columnType":            req.ColumnType,
							"credits":               milicreditsPerCredit,
							"oldCreditCostEstimate": table.CreditCostEstimate,
							"newCreditCostEstimate": newCreditCostEstimate,
						}).Info("Incremented table credit cost estimate for outgoing webhook column")
					}
				}
			}
		}

		// 13.6.4. Handle waterfall columns: add credit cost from template
		if req.WaterfallTemplateID != nil && waterfallCreditCost > 0 {
			// Increment the table's CreditCostEstimate by the waterfall template's credit cost
			newCreditCostEstimate := table.CreditCostEstimate + waterfallCreditCost
			tableUpdates := map[string]interface{}{
				"creditCostEstimate": newCreditCostEstimate,
			}
			if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, tableUpdates); err != nil {
				s.logger.WithError(txCtx, err).Error("Failed to update table credit cost estimate for waterfall column")
				return fmt.Errorf("failed to update table credit cost estimate: %w", err)
			}
			s.logger.WithFields(txCtx, map[string]interface{}{
				"columnType":            req.ColumnType,
				"waterfallTemplateID":   *req.WaterfallTemplateID,
				"credits":               waterfallCreditCost,
				"oldCreditCostEstimate": table.CreditCostEstimate,
				"newCreditCostEstimate": newCreditCostEstimate,
			}).Info("Incremented table credit cost estimate for waterfall column")
		}

		// 13.7. Fetch the created column within the transaction to ensure consistency
		col, err := s.repo.GetColumnByID(txCtx, column.ID)
		if err != nil {
			s.logger.WithError(txCtx, err).Error("Failed to fetch created column")
			return fmt.Errorf("failed to fetch created column: %w", err)
		}
		createdColumn = col

		// 13.8. Update table's updatedByUserId
		userID, _ := ctx.Value(contextkeys.UserID).(string)

		if userID != "" {
			tableUpdates := map[string]interface{}{
				"updatedByUserId": userID,
			}
			if err := s.repo.UpdateTable(txCtx, tableID, workspaceID, tableUpdates); err != nil {
				s.logger.WithError(txCtx, err).Warn("Failed to update table's updatedByUserId")
			}
		}

		return nil
	})

	if err != nil {
		s.logger.WithError(ctx, err).Error("Transaction failed - column creation rolled back")
		return nil, err
	}
	details := map[string]interface{}{"ColumnId": createdColumn.ID, "ColumnName": createdColumn.ColumnName, "tableId": table.ID, "tableName": table.Name, "workspaceId": workspaceID}
	message := fmt.Sprintf("Table column %s in Table %s was created via system ", column.ColumnName, table.Name)
	source := models.AuditSourceSystem
	auditLog := models.AuditLog{
		EventType:   models.EventTypeTableColumnUpdated,
		Details:     &details,
		WorkspaceID: &workspaceID,
		Message:     &message,
		Source:      &source,
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log")
	}

	// Mask encrypted headers before returning to frontend
	s.decryptColumnHTTPHeaders(createdColumn)

	return createdColumn, nil
}

// prepareChildColumnsFromOutputMapping extracts output_mapping keys with true values
// and creates child column definitions based on outputParameterSchema.
// It also updates the processorConfig.output_mapping to map output field names to child column UUIDs.
// TODO: Refactor to use createChildColumnFromSchema helper method.
// The child column creation logic here (lines 476-527) is nearly identical to createChildColumnFromSchema
// (lines 1831-1888), except this function is missing TableInstanceID in the child column struct.
// Refactoring both to use a shared helper will reduce duplication and ensure consistency.
func (s *service) prepareChildColumnsFromOutputMapping(ctx context.Context, tableID string, workspaceID string, parentColumnID string, actionID string, processorConfig map[string]interface{}, accountID *string) ([]models.TableColumn, error) {
	// Get output_mapping from processorConfig
	outputMapping, ok := processorConfig["output_mapping"].(map[string]interface{})
	if !ok {
		return nil, nil // No output_mapping, no child columns
	}

	// Preserve cross-table output refs ({tableInstanceId, columnId, ...}) as-is in the mapping
	crossTableKeys := make(map[string]interface{})
	for key, val := range outputMapping {
		if refMap, isCrossTable := val.(map[string]interface{}); isCrossTable {
			if _, hasCrossTable := refMap["tableInstanceId"]; hasCrossTable {
				crossTableKeys[key] = val
			}
		}
	}

	// Count how many keys have true value (same-table child column creation)
	trueKeys := make([]string, 0)
	for key, val := range outputMapping {
		if boolVal, ok := val.(bool); ok && boolVal {
			trueKeys = append(trueKeys, key)
		}
	}

	// If no keys have true value and no cross-table refs, nothing to do
	if len(trueKeys) == 0 && len(crossTableKeys) == 0 {
		s.logger.WithContext(ctx).Info("No output_mapping keys with true value, skipping child column creation")
		return nil, nil
	}

	// If only cross-table refs (no same-table child columns to create), store them and return
	if len(trueKeys) == 0 {
		for key, val := range crossTableKeys {
			processorConfig["output_mapping"].(map[string]interface{})[key] = val
		}
		return nil, nil
	}

	// Sort keys for deterministic column ordering (Go map iteration is non-deterministic)
	sort.Strings(trueKeys)

	s.logger.WithFields(ctx, map[string]interface{}{
		"trueKeys": trueKeys,
	}).Info("Found output_mapping keys with true value")

	// Fetch action from registry to get outputParameterSchema
	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch action: %w", err)
	}
	if action == nil {
		return nil, fmt.Errorf("action with ID '%s' not found", actionID)
	}

	// Parse outputParameterSchema
	var schemaArray []map[string]interface{}
	if err := json.Unmarshal(action.OutputParameterSchema, &schemaArray); err != nil {
		// Try double-encoded JSON string
		var schemaString string
		if err2 := json.Unmarshal(action.OutputParameterSchema, &schemaString); err2 == nil {
			if err3 := json.Unmarshal([]byte(schemaString), &schemaArray); err3 != nil {
				return nil, fmt.Errorf("failed to parse outputParameterSchema: %w", err3)
			}
		} else {
			return nil, fmt.Errorf("failed to parse outputParameterSchema: %w", err)
		}
	}

	// Create a map for quick lookup by name
	schemaByName := make(map[string]map[string]interface{})
	for _, param := range schemaArray {
		if name, ok := param["name"].(string); ok {
			schemaByName[name] = param
		}
	}

	// Create child columns for each true key and build the new output_mapping
	childColumns := make([]models.TableColumn, 0, len(trueKeys))
	newOutputMapping := make(map[string]interface{})

	for _, key := range trueKeys {
		schema, exists := schemaByName[key]
		if !exists {
			s.logger.WithFields(ctx, map[string]interface{}{
				"key": key,
			}).Warn("output_mapping key not found in outputParameterSchema, skipping")
			continue
		}

		// Get type from schema (default to "text")
		dataType := "text"
		if schemaType, ok := schema["type"].(string); ok {
			dataType = s.mapSchemaTypeToDataType(schemaType)
		}

		// Get displayName from schema (fallback to key)
		displayName := key
		if schemaDisplayName, ok := schema["displayName"].(string); ok {
			displayName = schemaDisplayName
		}

		// Get dataSemanticType from schema if available
		var dataSemanticType *string
		if semanticType, ok := schema["dataSemanticType"].(string); ok && semanticType != "" {
			dataSemanticType = &semanticType
		}

		// Generate unique column name
		childColumnName := s.generateUniqueColumnName(ctx, tableID, workspaceID, displayName)

		// Generate child column ID
		childColumnID := uuid.Must(uuid.NewV7()).String()

		// Child columns are "static" type - they store the output values from the parent action column
		// They have ProcessorConfig with run_settings to track dependency on the parent column
		// Static columns don't have action_id or accountId
		childProcessorConfig := map[string]interface{}{
			"run_settings": map[string]interface{}{
				"depends_on":      []interface{}{parentColumnID},
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			},
		}

		childColumn := models.TableColumn{
			ID:                childColumnID,
			ColumnName:        childColumnName,
			DisplayName:       displayName,
			ColumnType:        "static",
			DataType:          dataType,
			DataSemanticType:  dataSemanticType,
			IsVisible:         true,
			IsRequired:        false,
			IsHiddenByDefault: false,
			ParentColumnID:    &parentColumnID,
			ActionID:          nil,
			ProcessorConfig:   childProcessorConfig,
			AutoUpdate:        false,
			AccountID:         nil,
		}

		childColumns = append(childColumns, childColumn)

		// Map the output field name to the child column UUID for parent's output_mapping
		newOutputMapping[key] = childColumnID

		s.logger.WithFields(ctx, map[string]interface{}{
			"childColumnID":   childColumnID,
			"childColumnName": childColumnName,
			"displayName":     displayName,
			"dataType":        dataType,
			"parentColumnID":  parentColumnID,
			"sourceField":     key,
		}).Info("Prepared child column")
	}

	// Merge cross-table refs back into newOutputMapping (they are preserved as-is)
	for key, val := range crossTableKeys {
		newOutputMapping[key] = val
	}

	// Update the parent's processorConfig.output_mapping to map field names to child column UUIDs
	// This is how the processor knows where to store each output field
	if len(newOutputMapping) > 0 {
		processorConfig["output_mapping"] = newOutputMapping
		s.logger.WithFields(ctx, map[string]interface{}{
			"newOutputMapping": newOutputMapping,
		}).Info("Updated parent processorConfig.output_mapping with child column UUIDs")
	}

	return childColumns, nil
}

// mapSchemaTypeToDataType maps outputParameterSchema type to column dataType
func (s *service) mapSchemaTypeToDataType(schemaType string) string {
	switch schemaType {
	case "text", "string":
		return "text"
	case "number", "integer", "float":
		return "number"
	case "boolean", "bool":
		return "boolean"
	case "date", "datetime":
		return "date"
	case "json", "object", "array":
		return "json"
	default:
		return "text"
	}
}

// UpdateTableColumn updates an existing table column with smart dependency management
// This includes:
// - Auto-updating trigger_columns in other columns when depends_on changes
// - Cascading column name changes to all references
// - Updating graph structure and column mapping
// - Validating circular dependencies and column references
// - Managing waterfall parent/child relationships
// Agent updates and changes to parentColumnId hold the table lock through validation and
// persistence so concurrent edits cannot validate against the same stale hierarchy.
func (s *service) UpdateTableColumn(ctx context.Context, tableID string, workspaceID string, columnID string, req *requests.UpdateColumnRequest) (*models.TableColumn, error) {
	withLock := s.withAgentTableLock
	if req.ParentColumnID != nil {
		withLock = s.withTableLock
	}
	var out *models.TableColumn
	err := withLock(ctx, tableID, workspaceID, func(ctx context.Context) error {
		var err error
		out, err = s.updateTableColumn(ctx, tableID, workspaceID, columnID, req)
		return err
	})
	return out, err
}

func (s *service) updateTableColumn(ctx context.Context, tableID string, workspaceID string, columnID string, req *requests.UpdateColumnRequest) (*models.TableColumn, error) {
	if err := s.agentGuardColumnUpdate(ctx, tableID, workspaceID, columnID, req); err != nil {
		return nil, err
	}
	// Validate that the table belongs to the specified workspace
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to validate table workspace access")
		return nil, fmt.Errorf("table not found or access denied: %w", err)
	}

	if err := s.requireAccountInWorkspace(ctx, workspaceID, req.AccountID); err != nil {
		return nil, err
	}

	// 1. Fetch current column state
	column, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID)
	if err != nil {
		return nil, NewColumnNotFoundError(columnID)
	}
	if err := s.refusePerRecordProviderColumn(ctx, column, req.ActionID, req.WaterfallGroupID, req.ParentColumnID); err != nil {
		return nil, err
	}
	if err := s.refuseStandaloneEmailFinder(column, req.ActionID, req.WaterfallGroupID, req.ParentColumnID); err != nil {
		return nil, err
	}

	// 1.5. Canonical config keys before anything reads the request configs.
	effectiveActionID := ""
	if req.ActionID != nil {
		effectiveActionID = *req.ActionID
	} else if column.ActionID != nil {
		effectiveActionID = *column.ActionID
	}
	refs := columnConfigRefs(&req.ProcessorConfig, &req.DerivedConfig, &req.DatasourceConfig, &req.OutConfig)
	refs[0].stored, refs[1].stored, refs[2].stored, refs[3].stored = column.ProcessorConfig, column.DerivedConfig, column.DatasourceConfig, column.OutConfig
	if err := s.canonicalizeColumnConfigWrite(ctx, workspaceID, column.ColumnType, effectiveActionID, refs); err != nil {
		return nil, err
	}
	if err := requireFullConfigForStoredConflicts(refs); err != nil {
		return nil, err
	}

	// 2.4. Cross-table references (object or JSON-string form) must stay in this workspace and
	// workbook. Checked before the sync steps below, which can update other columns.
	if err := s.validateCrossTableRefsInConfigs(ctx, tableID, req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig, req.OutConfig); err != nil {
		return nil, err
	}
	if err := s.validateProcessorFunctionOwnership(ctx, workspaceID, req.ProcessorConfig); err != nil {
		return nil, err
	}

	// Validate processor mappings before auto-run synchronization can update other columns.
	var emptyActionInputs map[string]interface{}
	var newChildColumns []models.TableColumn
	var finalOutputMapping map[string]interface{}
	rawInputs, changesInputs := req.ProcessorConfig["input_mapping"]
	_, changesOutputs := req.ProcessorConfig["output_mapping"]
	if column.ColumnType == "processor" && effectiveActionID != "" && column.WaterfallGroupID == nil &&
		req.PromptID == nil && !s.isAIColumn(column) &&
		req.ProcessorConfig["http_endpoint"] == nil && req.ProcessorConfig["function_id"] == nil &&
		(changesInputs || changesOutputs) {
		if err := s.validateProcessorActionSchema(ctx, tableID, effectiveActionID, req.ProcessorConfig); err != nil {
			return nil, err
		}
		if inputMapping, ok := rawInputs.(map[string]interface{}); ok && len(inputMapping) == 0 {
			emptyActionInputs = inputMapping
		}
		if changesOutputs {
			newChildColumns, finalOutputMapping, err = s.handleOutputMappingChanges(ctx, tableID, workspaceID, columnID, effectiveActionID, column, req)
			if err != nil {
				return nil, err
			}
			if len(finalOutputMapping) == 0 {
				return nil, backendErrors.NewFieldValidationError("output_mapping", "Select at least one output")
			}
		}
	}

	// 2.5. Handle complex field removal and sync logic BEFORE validation
	s.handleUpdateFieldSync(ctx, column, req)

	// Sync stored run_settings (auto_trigger, trigger_columns, run_conditions) and new dependencies
	// BEFORE handleInputMappingChanges so addToDependsOnInRequest does not overwrite omitted stored
	// run_settings with default auto_trigger: false.
	s.syncInputMappingForUpdate(ctx, column, req)

	if err := s.handleInputMappingChanges(ctx, column, req); err != nil {
		return nil, fmt.Errorf("failed to handle input_mapping changes: %w", err)
	}

	// 2.55. Restore preserved "__ENCRYPTED__" HTTP header values from DB so dependency sync and
	// validation see {{uuid}} references inside preserved headers.
	s.restorePreservedHTTPHeadersForUpdate(column, req)

	// 2.6. Re-sync input_mapping to depends_on after prompt UUID swaps BEFORE cycle validation
	s.syncInputMappingForUpdate(ctx, column, req)

	// 3. Validate the update request (including circular dependency check)
	if err := s.validateColumnUpdate(ctx, tableID, columnID, column, req); err != nil {
		return nil, err
	}

	// 3.5. Handle AI column specific updates (promptId change, updatePrompt flag, splitJsonOutput change)
	if req.PromptID != nil || req.UpdatePrompt != nil || req.SplitJSONOutput != nil {
		if s.isAIColumn(column) || req.PromptID != nil {
			if err := s.handleAIColumnUpdate(ctx, tableID, workspaceID, columnID, column, req); err != nil {
				return nil, fmt.Errorf("failed to handle AI column update: %w", err)
			}
			// Refresh column state after AI updates
			column, err = s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID)
			if err != nil {
				return nil, fmt.Errorf("failed to refresh column after AI update: %w", err)
			}
		}
	}

	// 3.55. Validate HTTP endpoint config if being updated
	if req.ProcessorConfig != nil && req.ProcessorConfig["http_endpoint"] != nil {
		// Check workspace entitlement for HTTP API feature
		entitlement, err := s.getWorkspaceEntitlement(ctx, workspaceID)
		if err != nil {
			return nil, fmt.Errorf("failed to check workspace entitlement: %w", err)
		}
		if entitlement == nil || !entitlement.HTTPAPIEnabled {
			return nil, fmt.Errorf("your workspace plan does not include access to HTTP column feature. Please upgrade your plan")
		}

		if httpEndpoint, ok := req.ProcessorConfig["http_endpoint"].(map[string]interface{}); ok {
			if err := s.validateHTTPEndpointConfig(ctx, tableID, httpEndpoint); err != nil {
				return nil, fmt.Errorf("invalid http_endpoint config: %w", err)
			}
		}
	}

	// Processor edits already planned their output mapping before synchronization.
	if finalOutputMapping == nil && (req.ProcessorConfig != nil || req.DatasourceConfig != nil) {
		newChildColumns, finalOutputMapping, err = s.handleOutputMappingChanges(ctx, tableID, workspaceID, columnID, effectiveActionID, column, req)
		if err != nil {
			return nil, fmt.Errorf("failed to handle output_mapping changes: %w", err)
		}
	}
	if finalOutputMapping != nil {
		if req.DatasourceConfig != nil && column.ColumnType == "datasource" {
			req.DatasourceConfig["output_mapping"] = finalOutputMapping
		} else if req.ProcessorConfig != nil {
			req.ProcessorConfig["output_mapping"] = finalOutputMapping
		}
	}

	// 4. Detect what's changing to determine what updates are needed
	changes := s.detectColumnChanges(column, req)

	// 6. If configs are changing, update graph structure and manage trigger_columns
	if changes.ConfigChanged {
		if err := s.handleConfigChanges(ctx, tableID, columnID, column, req); err != nil {
			return nil, fmt.Errorf("failed to handle config changes: %w", err)
		}
	}

	// 7. If waterfall relationships are changing, update parent/children
	if changes.WaterfallChanged {
		if err := s.handleWaterfallChanges(ctx, tableID, column, req); err != nil {
			return nil, fmt.Errorf("failed to handle waterfall changes: %w", err)
		}
	}

	// 8. Merge configs with existing values to prevent accidental deletion
	if err := s.mergeConfigsWithExisting(column, req); err != nil {
		return nil, fmt.Errorf("failed to merge configs: %w", err)
	}

	// The generic config merge deletes empty maps. A validated empty action input mapping is a value.
	if emptyActionInputs != nil {
		req.ProcessorConfig["input_mapping"] = emptyActionInputs
	}

	// 8.5 Encrypt HTTP endpoint headers on update
	if req.ProcessorConfig != nil && req.ProcessorConfig["http_endpoint"] != nil {
		var existingConfig map[string]interface{}
		if column.ProcessorConfig != nil {
			existingConfig, _ = s.parseJSONBToMap(column.ProcessorConfig)
		}
		if err := s.handleHTTPEndpointHeadersOnUpdate(ctx, existingConfig, req.ProcessorConfig); err != nil {
			return nil, fmt.Errorf("failed to encrypt HTTP endpoint headers: %w", err)
		}
	}
	// Header values stored in clear before (for example under a variant key that skipped
	// encryption) are encrypted when the config is saved again.
	if req.ProcessorConfig != nil {
		if err := s.encryptHTTPEndpointHeaders(req.ProcessorConfig, true); err != nil {
			return nil, fmt.Errorf("failed to encrypt HTTP endpoint headers: %w", err)
		}
	}

	// 8.7 Compute credit delta if AI column prompt_config changed (model_id or use_web_search)
	// Applied in the single UpdateTable call at the end of the function.
	tableCreditDelta := 0
	// A lead search is estimated on its limit, so a new limit moves the estimate.
	if column.ColumnType == "datasource" && column.ActionID != nil && *column.ActionID != "" && req.DatasourceConfig != nil {
		before, beforeErr := s.calculateActionColumnCreditEstimate(ctx, workspaceID, column.ColumnType, *column.ActionID, column.DatasourceConfig)
		after, afterErr := s.calculateActionColumnCreditEstimate(ctx, workspaceID, column.ColumnType, *column.ActionID, req.DatasourceConfig)
		if beforeErr == nil && afterErr == nil {
			tableCreditDelta += after - before
		}
	}
	if column.ColumnType == "processor" && req.ProcessorConfig != nil {
		oldConfig, _ := s.parseJSONBToMap(column.ProcessorConfig)
		oldPromptCfg, _ := oldConfig["prompt_config"].(map[string]interface{})
		newPromptCfg, _ := req.ProcessorConfig["prompt_config"].(map[string]interface{})

		if oldPromptCfg != nil && newPromptCfg != nil {
			oldUseWebSearch, _ := oldPromptCfg["use_web_search"].(bool)
			newUseWebSearch, _ := newPromptCfg["use_web_search"].(bool)
			if oldUseWebSearch != newUseWebSearch {
				if newUseWebSearch {
					tableCreditDelta++
				} else {
					tableCreditDelta--
				}
			}

			oldModelID, _ := oldPromptCfg["model_id"].(string)
			newModelID, _ := newPromptCfg["model_id"].(string)
			if newModelID != "" && newModelID != oldModelID {
				oldModel, oldErr := s.repo.GetAIModelByID(ctx, oldModelID)
				newModel, newErr := s.repo.GetAIModelByID(ctx, newModelID)
				if oldErr == nil && newErr == nil {
					tableCreditDelta += newModel.CreditCostEstimate - oldModel.CreditCostEstimate
				} else {
					s.logger.WithFields(ctx, map[string]interface{}{
						"oldModelID": oldModelID,
						"newModelID": newModelID,
					}).Warn("Failed to fetch AI models for credit delta calculation on column update")
				}
			}
		}
	}

	// 9. Apply the actual column update
	if len(newChildColumns) > 0 {
		// Get table for column mapping update
		table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
		if err != nil {
			return nil, fmt.Errorf("failed to get table: %w", err)
		}

		// Get max column order for new children
		maxOrder, err := s.repo.GetMaxColumnOrder(ctx, tableID)
		if err != nil {
			return nil, fmt.Errorf("failed to get max column order: %w", err)
		}
		for i := range newChildColumns {
			newChildColumns[i].ColumnOrder = maxOrder + 1 + i
		}

		// Wrap in transaction for atomicity
		err = s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
			// 1. Create new child columns
			if err := s.repo.BulkCreateTableColumns(txCtx, newChildColumns); err != nil {
				return fmt.Errorf("failed to create child columns: %w", err)
			}

			// 2. Update parent column
			updates := s.buildColumnUpdateMap(req)
			if len(updates) > 0 {
				if err := s.repo.UpdateTableColumn(txCtx, columnID, updates); err != nil {
					return fmt.Errorf("failed to update column: %w", err)
				}
			}

			// 3. Update column mapping for new children
			childColumnPtrs := make([]*models.TableColumn, len(newChildColumns))
			for i := range newChildColumns {
				childColumnPtrs[i] = &newChildColumns[i]
			}
			if err := s.addColumnsToColumnMappingBatch(txCtx, table, childColumnPtrs); err != nil {
				return fmt.Errorf("failed to update column mapping: %w", err)
			}

			// 4. Update graph structure
			if err := s.updateGraphStructureForColumn(txCtx, tableID); err != nil {
				return fmt.Errorf("failed to update graph structure: %w", err)
			}

			return nil
		})

		if err != nil {
			return nil, err
		}
	} else {
		// Original non-transactional update (no new child columns)
		updates := s.buildColumnUpdateMap(req)
		if len(updates) > 0 {
			if err := s.repo.UpdateTableColumn(ctx, columnID, updates); err != nil {
				s.logger.WithError(ctx, err).Error("Failed to update column")
				return nil, fmt.Errorf("failed to update column: %w", err)
			}
		}
	}

	// 10. Update graph structure if needed (marked for rebuild)
	// TODO: Implement full graph structure rebuild from column dependencies
	// The graph should represent column dependencies from columnMapping
	if changes.NameChanged || changes.ConfigChanged {
		if err := s.updateGraphStructureForColumn(ctx, tableID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to update graph structure")
		}
	}

	// 11. Fetch and return updated column
	updatedColumn, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to fetch updated column")
		return nil, fmt.Errorf("failed to fetch updated column: %w", err)
	}

	// Update table fields in a single call: updatedByUserId + credit cost estimate (if changed)
	userID, _ := ctx.Value(contextkeys.UserID).(string)
	tableUpdates := map[string]interface{}{
		"updatedByUserId": userID,
	}
	if tableCreditDelta != 0 {
		newCreditCostEstimate := table.CreditCostEstimate + tableCreditDelta
		if newCreditCostEstimate < 0 {
			newCreditCostEstimate = 0
		}
		tableUpdates["creditCostEstimate"] = newCreditCostEstimate
	}
	if err := s.repo.UpdateTable(ctx, tableID, workspaceID, tableUpdates); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to update table after column update")
	}
	details := map[string]interface{}{"updatedColumnId": updatedColumn.ID, "updatedColumnName": updatedColumn.ColumnName, "tableId": table.ID, "tableName": table.Name, "workspaceId": workspaceID}
	message := fmt.Sprintf("Table column %s in Table %s was updated via system ", column.ColumnName, table.Name)
	source := models.AuditSourceSystem
	auditLog := models.AuditLog{
		CreatedAt:   time.Now(),
		EventType:   models.EventTypeTableColumnUpdated,
		WorkspaceID: &workspaceID,
		Details:     &details,
		Message:     &message,
		Source:      &source,
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to create audit log")
	}

	s.decryptColumnHTTPHeaders(updatedColumn)
	s.autoSnapshotTableConfig(ctx, workspaceID, tableID, "", "auto_column_update")

	return updatedColumn, nil
}

// GetTableColumnConfig retrieves the configuration for a specific column
func (s *service) GetTableColumnConfig(ctx context.Context, tableID string, workspaceID string, columnID string) (*models.TableColumn, error) {
	// Validate that the table belongs to the specified workspace
	_, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to validate table workspace access")
		return nil, fmt.Errorf("table not found or access denied: %w", err)
	}

	column, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID)
	if err != nil {
		return nil, err
	}

	// Only decrypt HTTP endpoint headers for EDITOR+ callers; VIEWER/unauthenticated contexts get "__ENCRYPTED__".
	role, _ := ctx.Value(contextkeys.WorkspaceRole).(string)
	if role == string(models.WorkspaceRoleEditor) || role == string(models.WorkspaceRoleAdmin) || role == string(models.WorkspaceRoleOwner) {
		s.decryptColumnHTTPHeaders(column)
	} else {
		s.maskColumnHTTPHeaders(column)
	}

	return column, nil
}

// BulkUpdateColumnVisibility hides or unhides columns in bulk for a given table.
// If AllColumns is true, the operation applies to all columns in the table.
// Otherwise, only the columns specified in ColumnIDs are updated.
func (s *service) BulkUpdateColumnVisibility(ctx context.Context, tableID string, workspaceID string, req *requests.BulkUpdateColumnVisibilityRequest) error {
	if _, err := s.repo.GetTableByID(ctx, tableID, workspaceID); err != nil {
		return fmt.Errorf("table not found or access denied: %w", err)
	}

	if !req.AllColumns && len(req.ColumnIDs) == 0 {
		return fmt.Errorf("either allColumns must be true or columnIds must contain at least one ID")
	}

	columnIDs := req.ColumnIDs
	if req.AllColumns {
		columnIDs = nil
	}

	if err := s.repo.BulkUpdateColumnVisibility(ctx, tableID, columnIDs, req.IsVisible); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to bulk update column visibility")
		return err
	}
	return nil
}

// decryptColumnHTTPHeaders decrypts encrypted header values in a column's ProcessorConfig for API responses.
func (s *service) decryptColumnHTTPHeaders(column *models.TableColumn) {
	if column == nil || column.ProcessorConfig == nil {
		return
	}
	if configMap, ok := column.ProcessorConfig.(map[string]interface{}); ok {
		s.decryptHTTPEndpointHeaders(configMap)
	}
}

// maskColumnHTTPHeaders replaces every static HTTP endpoint header value with
// "__ENCRYPTED__" (encrypted values, and values stored in clear such as ones written under a
// variant key before canonicalization). Column references ({{...}}) are kept.
func (s *service) maskColumnHTTPHeaders(column *models.TableColumn) {
	if column == nil || column.ProcessorConfig == nil || columncfg.IsJSONString(column.ProcessorConfig) {
		return // a config stored as a JSON string is inert and not returned as an object
	}
	configMap, err := s.parseJSONBToMap(column.ProcessorConfig)
	if err != nil || configMap == nil {
		return
	}
	column.ProcessorConfig = responses.RedactHTTPHeaderValues(configMap)
}

// Add this new function to handle input_mapping changes with cascade
// This should be called AFTER handleUpdateFieldSync and BEFORE validation

// handleInputMappingChanges detects changes in input_mapping and cascades to depends_on and trigger_columns
// Priority order:
// 1. If autoUpdate changes to false → remove from ALL current dependencies' trigger_columns
// 2. If autoUpdate changes to true → add to ALL current dependencies' trigger_columns
// 3. Handle input_mapping additions/removals normally
func (s *service) handleInputMappingChanges(ctx context.Context, column *models.TableColumn, req *requests.UpdateColumnRequest) error {

	// Get current and new autoUpdate values
	currentAutoUpdate := column.AutoUpdate
	newAutoUpdate := currentAutoUpdate
	autoUpdateChanged := false
	if req.AutoUpdate != nil {
		newAutoUpdate = *req.AutoUpdate
		autoUpdateChanged = (currentAutoUpdate != newAutoUpdate)
	}

	// Extract OLD input_mapping column IDs from existing column
	oldInputMappingIDs := s.extractInputMappingIDsFromColumn(ctx, column)

	// Extract NEW input_mapping column IDs from request
	actionID := ""
	if req.ActionID != nil && *req.ActionID != "" {
		actionID = *req.ActionID
	} else if column != nil && column.ActionID != nil && *column.ActionID != "" {
		actionID = *column.ActionID
	}
	newInputMappingIDs := s.extractColumnIDsFromUpdateRequest(ctx, req, actionID)
	// The old ids also come from a stored formula and from configs the request leaves out, so
	// compare them with the column as it will be after the update; otherwise an update without
	// input_mapping (a formula edit, turning auto-run off) drops every input from depends_on.
	seen := map[string]bool{}
	for _, v := range newInputMappingIDs {
		if id, ok := v.(string); ok {
			seen[id] = true
		}
	}
	for _, id := range s.mappedIDsAfterUpdate(ctx, column, req) {
		if !seen[id] {
			seen[id] = true
			newInputMappingIDs = append(newInputMappingIDs, id)
		}
	}

	// PRIORITY 1: Handle autoUpdate change FIRST
	if autoUpdateChanged {
		if !newAutoUpdate {
			// autoUpdate changed from true to false → remove from ALL current dependencies' trigger_columns
			s.logger.WithFields(ctx, map[string]interface{}{
				"columnId":            column.ID,
				"columnType":          column.ColumnType,
				"currentDependencies": oldInputMappingIDs,
				"dependencyCount":     len(oldInputMappingIDs),
			}).Info("[CASCADE] ⚠️  AutoUpdate changed to FALSE - removing from all dependencies' trigger_columns")

			if len(oldInputMappingIDs) == 0 {
				s.logger.WithFields(ctx, map[string]interface{}{
					"columnId":   column.ID,
					"columnType": column.ColumnType,
				}).Warn("[CASCADE] ⚠️  No dependencies found to remove from! This might indicate extraction issue.")
			}

			for i, depID := range oldInputMappingIDs {
				s.logger.WithFields(ctx, map[string]interface{}{
					"index":          i + 1,
					"totalCount":     len(oldInputMappingIDs),
					"dependencyID":   depID,
					"columnToRemove": column.ID,
				}).Info("[CASCADE] Removing from dependency's trigger_columns")

				if err := s.removeFromTriggerColumns(ctx, column.TableInstanceID, depID, column.ID); err != nil {
					s.logger.WithFields(ctx, map[string]interface{}{
						"dependencyID": depID,
						"columnId":     column.ID,
						"error":        err,
					}).Error("[CASCADE] ❌ Failed to remove from trigger_columns")
				} else {
					s.logger.WithFields(ctx, map[string]interface{}{
						"dependencyID": depID,
						"columnId":     column.ID,
					}).Info("[CASCADE] ✅ Successfully removed from trigger_columns")
				}
			}
			s.logger.WithFields(ctx, map[string]interface{}{
				"columnId":       column.ID,
				"processedCount": len(oldInputMappingIDs),
			}).Info("[CASCADE] Completed cascade removal for autoUpdate=false")
			// No need to process input_mapping changes for trigger_columns since autoUpdate is now false
			return nil
		} else {
			// autoUpdate changed from false to true → add to ALL current dependencies' trigger_columns
			s.logger.WithFields(ctx, map[string]interface{}{
				"columnId":            column.ID,
				"currentDependencies": oldInputMappingIDs,
			}).Info("[INPUT_MAPPING_CHANGE] autoUpdate changed to true - adding to all dependencies' trigger_columns")

			for _, depID := range oldInputMappingIDs {
				// Ensure the referenced column has appropriate config
				if err := s.ensureProcessorConfigOnStaticColumn(ctx, column.TableInstanceID, depID); err != nil {
					s.logger.WithError(ctx, err).Warn("[INPUT_MAPPING_CHANGE] Failed to ensure config on referenced column")
					continue
				}

				if err := s.addToTriggerColumns(ctx, column.TableInstanceID, depID, column.ID); err != nil {
					s.logger.WithError(ctx, err).Warn("[INPUT_MAPPING_CHANGE] Failed to add to trigger_columns")
				}
			}
		}
	}

	// PRIORITY 2: Handle input_mapping changes
	// Find removed and added IDs
	removedIDs := s.findRemovedIDs(oldInputMappingIDs, newInputMappingIDs)
	addedIDs := s.findAddedIDs(oldInputMappingIDs, newInputMappingIDs)

	s.logger.WithFields(ctx, map[string]interface{}{
		"removedIDs": removedIDs,
		"addedIDs":   addedIDs,
	}).Info("[INPUT_MAPPING_CHANGE] Detected input_mapping changes")

	// Handle REMOVED column IDs
	if len(removedIDs) > 0 {
		// Remove from depends_on in the config being updated
		s.removeFromDependsOnInRequest(req, removedIDs)

		// If autoUpdate is currently true (after any change), remove this column from removed IDs' trigger_columns
		if newAutoUpdate {
			for _, removedID := range removedIDs {
				if err := s.removeFromTriggerColumns(ctx, column.TableInstanceID, removedID, column.ID); err != nil {
					s.logger.WithError(ctx, err).Warn("[INPUT_MAPPING_CHANGE] Failed to remove from trigger_columns")
				} else {
					s.logger.WithFields(ctx, map[string]interface{}{
						"removedFrom": removedID,
						"columnId":    column.ID,
					}).Info("[INPUT_MAPPING_CHANGE] Removed from trigger_columns due to input_mapping removal")
				}
			}
		}
	}

	// Handle ADDED column IDs
	if len(addedIDs) > 0 {
		// Add to depends_on in the config being updated
		s.addToDependsOnInRequest(req, addedIDs)

		// If autoUpdate is currently true (after any change), add this column to added IDs' trigger_columns
		if newAutoUpdate {
			for _, addedID := range addedIDs {
				// Ensure the referenced column has appropriate config
				if err := s.ensureProcessorConfigOnStaticColumn(ctx, column.TableInstanceID, addedID); err != nil {
					s.logger.WithError(ctx, err).Warn("[INPUT_MAPPING_CHANGE] Failed to ensure config on referenced column")
					continue
				}

				// Add to trigger_columns
				if err := s.addToTriggerColumns(ctx, column.TableInstanceID, addedID, column.ID); err != nil {
					s.logger.WithError(ctx, err).Warn("[INPUT_MAPPING_CHANGE] Failed to add to trigger_columns")
				} else {
					s.logger.WithFields(ctx, map[string]interface{}{
						"addedTo":  addedID,
						"columnId": column.ID,
					}).Info("[INPUT_MAPPING_CHANGE] Added to trigger_columns due to input_mapping addition")
				}
			}
		}
	}

	// Handle source:system valueMapping changes
	// If input_mapping changed and column is processor, update the prompt accordingly
	if (len(removedIDs) > 0 || len(addedIDs) > 0) && column.ColumnType == "processor" {
		if processorConfig, _ := column.ProcessorConfig.(map[string]interface{}); processorConfig != nil {
			if promptSource, ok := processorConfig["source"].(string); ok {
				switch promptSource {
				case "system":
					// For source:system, swap UUIDs in userprompt when input_mapping values change
					// Prompt already has {{uuid}} format, so we swap old UUID → new UUID
					oldInputMapping, _ := processorConfig["input_mapping"].(map[string]interface{})
					newInputMapping := oldInputMapping
					if req.ProcessorConfig != nil {
						if newMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{}); ok {
							newInputMapping = newMapping
						}
					}

					// Build a map of old UUID → new UUID for values that changed
					uuidSwapMap := make(map[string]string)
					for key, newVal := range newInputMapping {
						if oldVal, exists := oldInputMapping[key]; exists {
							oldUUID, _ := oldVal.(string)
							newUUID, _ := newVal.(string)
							if oldUUID != "" && newUUID != "" && oldUUID != newUUID {
								uuidSwapMap[oldUUID] = newUUID
							}
						}
					}

					// If there are UUID changes, swap them in the prompt_config
					if len(uuidSwapMap) > 0 {
						if req.ProcessorConfig == nil {
							req.ProcessorConfig = make(map[string]interface{})
							for k, v := range processorConfig {
								req.ProcessorConfig[k] = v
							}
						}

						if promptConfig, ok := req.ProcessorConfig["prompt_config"].(map[string]interface{}); ok {
							// Swap UUIDs in user_prompt
							if userPrompt, ok := promptConfig["user_prompt"].(string); ok && userPrompt != "" {
								swappedPrompt := s.swapUUIDsInPrompt(ctx, userPrompt, uuidSwapMap)
								promptConfig["user_prompt"] = swappedPrompt
							}
							// Also swap in system_prompt if present
							if systemPrompt, ok := promptConfig["system_prompt"].(string); ok && systemPrompt != "" {
								swappedPrompt := s.swapUUIDsInPrompt(ctx, systemPrompt, uuidSwapMap)
								promptConfig["system_prompt"] = swappedPrompt
							}

							s.logger.WithFields(ctx, map[string]interface{}{
								"columnId":    column.ID,
								"uuidSwapMap": uuidSwapMap,
								"swapCount":   len(uuidSwapMap),
							}).Info("Updated source:system column prompt due to input_mapping UUID changes")
						}
					}
				}
			}
		}
	}

	return nil
}

// mappedIDsAfterUpdate returns extractInputMappingIDsFromColumn for the column with req's configs
// merged in. A config the request leaves out, or one that cannot be merged, keeps its stored ids.
func (s *service) mappedIDsAfterUpdate(ctx context.Context, column *models.TableColumn, req *requests.UpdateColumnRequest) []string {
	after := *column
	if req.ActionID != nil && *req.ActionID != "" {
		after.ActionID = req.ActionID
	}
	for _, m := range []struct {
		stored *interface{}
		update map[string]interface{}
	}{{&after.ProcessorConfig, req.ProcessorConfig}, {&after.DerivedConfig, req.DerivedConfig},
		{&after.DatasourceConfig, req.DatasourceConfig}, {&after.OutConfig, req.OutConfig}} {
		if m.update == nil {
			continue
		}
		// mergeConfig changes the maps it is given; merge copies.
		stored, err := cloneJSONValue(*m.stored)
		if err != nil {
			continue
		}
		update, err := cloneJSONValue(m.update)
		if err != nil {
			continue
		}
		updateMap, ok := update.(map[string]interface{})
		if !ok {
			continue
		}
		merged, err := s.mergeConfig(stored, updateMap)
		if err != nil {
			continue
		}
		*m.stored = merged
	}
	return s.extractInputMappingIDsFromColumn(ctx, &after)
}

// Helper: Extract input_mapping column IDs from existing column
func (s *service) extractInputMappingIDsFromColumn(ctx context.Context, column *models.TableColumn) []string {
	ids := make(map[string]bool)

	// Processor direct-value fields contribute only their canonical {{uuid}} placeholders.
	var directFields, placeholderFields map[string]bool
	if column.ActionID != nil && *column.ActionID != "" {
		directFields, placeholderFields = s.getDirectInputFieldsForAction(ctx, *column.ActionID)
	}

	// Helper to extract from a config
	extractFromConfig := func(config interface{}, processor bool) {
		if config == nil {
			return
		}
		configMap, err := s.parseJSONBToMap(config)
		if err != nil {
			return
		}
		if inputMapping, ok := configMap["input_mapping"].(map[string]interface{}); ok {
			for key, value := range inputMapping {
				if valueStr, ok := value.(string); ok {
					extractedIDs := s.extractColumnIDsFromString(valueStr)
					if processor && directFields[key] {
						extractedIDs = nil
						if placeholderFields[key] {
							extractedIDs = directPlaceholderColumnIDs(valueStr)
						}
					}
					for _, id := range extractedIDs {
						ids[id] = true
					}
				}
			}
		}
		if wtt, ok := configMap["write_to_table"].(map[string]interface{}); ok {
			if mappings, ok := wtt["columnMappings"].(map[string]interface{}); ok {
				for _, value := range mappings {
					if valueStr, ok := value.(string); ok {
						for _, id := range s.extractColumnIDsFromString(valueStr) {
							ids[id] = true
						}
					}
				}
			}
		}
	}

	// Extract from all configs
	extractFromConfig(column.ProcessorConfig, true)
	extractFromConfig(column.DatasourceConfig, false)
	extractFromConfig(column.OutConfig, false)

	// Special handling for DerivedConfig - extract from formula
	if column.DerivedConfig != nil {
		ctx := context.Background()
		if s.logger != nil {
			s.logger.WithFields(ctx, map[string]interface{}{
				"columnId":   column.ID,
				"columnType": column.ColumnType,
			}).Info("[EXTRACT] Processing DerivedConfig for column")
		}

		configMap, err := s.parseJSONBToMap(column.DerivedConfig)
		if err != nil {
			if s.logger != nil {
				s.logger.WithFields(ctx, map[string]interface{}{
					"columnId": column.ID,
					"error":    err,
				}).Error("[EXTRACT] Failed to parse DerivedConfig")
			}
		} else {
			// First check for input_mapping (if present)
			if inputMapping, ok := configMap["input_mapping"].(map[string]interface{}); ok {
				if s.logger != nil {
					s.logger.WithFields(ctx, map[string]interface{}{
						"columnId":     column.ID,
						"inputMapping": inputMapping,
					}).Info("[EXTRACT] Found input_mapping in DerivedConfig")
				}

				for _, value := range inputMapping {
					if valueStr, ok := value.(string); ok {
						extractedIDs := s.extractColumnIDsFromString(valueStr)
						for _, id := range extractedIDs {
							ids[id] = true
						}
					}
				}
			}

			// Also extract from formula field (primary source for derived columns)
			if formula, ok := configMap["formula"].(string); ok && formula != "" {
				if s.logger != nil {
					s.logger.WithFields(ctx, map[string]interface{}{
						"columnId": column.ID,
						"formula":  formula,
					}).Info("[EXTRACT] Found formula in DerivedConfig")
				}

				extractedIDs := s.extractColumnIDsFromString(formula)
				if s.logger != nil {
					s.logger.WithFields(ctx, map[string]interface{}{
						"columnId":     column.ID,
						"formula":      formula,
						"extractedIDs": extractedIDs,
						"count":        len(extractedIDs),
					}).Info("[EXTRACT] Extracted column IDs from formula")
				}

				for _, id := range extractedIDs {
					ids[id] = true
				}
			} else if s.logger != nil {
				s.logger.WithFields(ctx, map[string]interface{}{
					"columnId": column.ID,
					"hasKey":   configMap["formula"] != nil,
				}).Warn("[EXTRACT] ⚠️  No formula found in DerivedConfig")
			}
		}
	}

	// Convert to slice
	result := make([]string, 0, len(ids))
	for id := range ids {
		result = append(result, id)
	}
	return result
}

// Helper: Find removed IDs (in old but not in new)
func (s *service) findRemovedIDs(oldIDs []string, newIDs []interface{}) []string {
	newIDMap := make(map[string]bool)
	for _, id := range newIDs {
		if idStr, ok := id.(string); ok {
			newIDMap[idStr] = true
		}
	}

	removed := []string{}
	for _, oldID := range oldIDs {
		if !newIDMap[oldID] {
			removed = append(removed, oldID)
		}
	}
	return removed
}

// Helper: Find added IDs (in new but not in old)
func (s *service) findAddedIDs(oldIDs []string, newIDs []interface{}) []string {
	oldIDMap := make(map[string]bool)
	for _, id := range oldIDs {
		oldIDMap[id] = true
	}

	added := []string{}
	for _, newID := range newIDs {
		if idStr, ok := newID.(string); ok {
			if !oldIDMap[idStr] {
				added = append(added, idStr)
			}
		}
	}
	return added
}

// Helper: Remove IDs from depends_on in request
func (s *service) removeFromDependsOnInRequest(req *requests.UpdateColumnRequest, idsToRemove []string) {
	removeIDMap := make(map[string]bool)
	for _, id := range idsToRemove {
		removeIDMap[id] = true
	}

	// Helper to remove from a config
	removeFromConfig := func(config map[string]interface{}) {
		if runSettings, ok := config["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				newDependsOn := []interface{}{}
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						if !removeIDMap[depStr] {
							newDependsOn = append(newDependsOn, dep)
						}
					} else {
						newDependsOn = append(newDependsOn, dep)
					}
				}
				runSettings["depends_on"] = newDependsOn
			}
		}
	}

	// Remove from all configs in request
	if req.ProcessorConfig != nil {
		removeFromConfig(req.ProcessorConfig)
	}
	if req.DerivedConfig != nil {
		removeFromConfig(req.DerivedConfig)
	}
	if req.DatasourceConfig != nil {
		removeFromConfig(req.DatasourceConfig)
	}
	if req.OutConfig != nil {
		removeFromConfig(req.OutConfig)
	}
}

// Helper: Add IDs to depends_on in request
func (s *service) addToDependsOnInRequest(req *requests.UpdateColumnRequest, idsToAdd []string) {
	addIDMap := make(map[string]bool)
	for _, id := range idsToAdd {
		addIDMap[id] = true
	}

	// Helper to add to a config
	addToConfig := func(config map[string]interface{}) {
		// Ensure run_settings exists
		if _, ok := config["run_settings"]; !ok {
			config["run_settings"] = map[string]interface{}{
				"depends_on":      []interface{}{},
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			}
		}

		runSettings := config["run_settings"].(map[string]interface{})

		// Get existing depends_on
		var dependsOn []interface{}
		if existingDeps, ok := runSettings["depends_on"].([]interface{}); ok {
			dependsOn = existingDeps
		} else {
			dependsOn = []interface{}{}
		}

		// Create map of existing for quick lookup
		existingMap := make(map[string]bool)
		for _, dep := range dependsOn {
			if depStr, ok := dep.(string); ok {
				existingMap[depStr] = true
			}
		}

		// Add missing IDs
		for _, id := range idsToAdd {
			if !existingMap[id] {
				dependsOn = append(dependsOn, id)
			}
		}

		runSettings["depends_on"] = dependsOn
	}

	// Add to all configs in request
	if req.ProcessorConfig != nil {
		addToConfig(req.ProcessorConfig)
	}
	if req.DerivedConfig != nil {
		addToConfig(req.DerivedConfig)
	}
	if req.DatasourceConfig != nil {
		addToConfig(req.DatasourceConfig)
	}
	if req.OutConfig != nil {
		addToConfig(req.OutConfig)
	}
}

// ====================================================================================
// COLUMN UPDATE VALIDATION - Prevent invalid updates
// ====================================================================================

// validateColumnUpdate validates the update request
func (s *service) validateColumnUpdate(ctx context.Context, tableID string, columnID string, column *models.TableColumn, req *requests.UpdateColumnRequest) error {
	if err := s.validateColumnLinksBelongToTable(ctx, tableID, req.WaterfallGroupID, req.WebhookConfigID); err != nil {
		return err
	}
	// Check for duplicate displayName
	if req.DisplayName != nil && *req.DisplayName != column.DisplayName {
		existingColumn, err := s.repo.GetColumnByTableIDAndDisplayName(ctx, tableID, *req.DisplayName)
		if err != nil {
			return fmt.Errorf("failed to check displayName uniqueness: %w", err)
		}
		if existingColumn != nil {
			return fmt.Errorf("column with displayName '%s' already exists in this table", *req.DisplayName)
		}
	}

	if req.ParentColumnID != nil && *req.ParentColumnID != "" {
		parentChanged := column.ParentColumnID == nil || canonicalID(*req.ParentColumnID) != canonicalID(*column.ParentColumnID)
		if err := s.validateColumnParent(ctx, tableID, columnID, *req.ParentColumnID, parentChanged); err != nil {
			return err
		}
	}

	// Enforce unique input_mapping references for action columns on update.
	if req.ProcessorConfig != nil {
		if inputMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{}); ok && inputMapping != nil {
			isActionColumn := column.ActionID != nil || (req.ActionID != nil && *req.ActionID != "")
			if isActionColumn {
				updateActionID := ""
				if req.ActionID != nil && *req.ActionID != "" {
					updateActionID = *req.ActionID
				} else if column.ActionID != nil {
					updateActionID = *column.ActionID
				}
				directFields, placeholderFields := s.getDirectInputFieldsForAction(ctx, updateActionID)
				if err := s.validateUniqueInputMappingColumnReferences(ctx, tableID, inputMapping, directFields); err != nil {
					return err
				}
				for key, value := range inputMapping {
					if str, ok := value.(string); ok && placeholderFields[key] {
						if bad, ok := nonCanonicalDirectPlaceholder(str); ok {
							return fmt.Errorf("placeholder \"{{%s}}\" in input \"%s\" must use the column id in lowercase form", bad, key)
						}
					}
				}
			}
		}
	}

	// Enforce unique input_mapping references for waterfall updates.
	if req.DerivedConfig != nil {
		if inputMapping, ok := req.DerivedConfig["input_mapping"].(map[string]interface{}); ok && inputMapping != nil {
			if column.WaterfallGroupID != nil {
				if err := s.validateUniqueInputMappingColumnReferences(ctx, tableID, inputMapping, nil); err != nil {
					return err
				}
			}
		}
	}

	// Validate config references (input_mapping, depends_on, trigger_columns)
	if err := s.validateConfigReferences(ctx, tableID, columnID, column, req); err != nil {
		return err
	}

	// Check for circular dependencies
	if err := s.checkCircularDependenciesForColumn(ctx, tableID, columnID, column, req); err != nil {
		return err
	}

	// Validate run_conditions - must reference columns with lower order
	if err := s.validateRunConditionsInUpdateConfigs(ctx, tableID, column.ColumnOrder, req); err != nil {
		return err
	}

	return nil
}

// canonicalID normalizes valid UUID strings (ignoring surrounding whitespace) to their canonical
// lowercase hyphenated form, and trims whitespace from non-UUID identifiers.
func canonicalID(id string) string {
	trimmed := strings.TrimSpace(id)
	if parsed, err := uuid.Parse(trimmed); err == nil {
		return parsed.String()
	}
	return trimmed
}

// validateColumnParent checks the proposed parent and every ancestor within the table.
func (s *service) validateColumnParent(ctx context.Context, tableID, columnID, parentID string, requireDerived bool) error {
	canonicalParentID := canonicalID(parentID)
	visited := make(map[string]bool)
	if canonicalColumnID := canonicalID(columnID); canonicalColumnID != "" {
		visited[canonicalColumnID] = true
	}
	for ancestorID := parentID; ancestorID != ""; {
		canonicalAncestorID := canonicalID(ancestorID)
		if visited[canonicalAncestorID] {
			return backendErrors.NewValidationError("parentColumnId would create or join a column hierarchy cycle", nil)
		}
		if canonicalAncestorID != "" {
			visited[canonicalAncestorID] = true
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		ancestor, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, canonicalAncestorID)
		if err != nil || ancestor == nil {
			return backendErrors.NewValidationError(fmt.Sprintf("parentColumnId '%s' does not exist in this table", ancestorID), nil)
		}
		if canonicalAncestorID == canonicalParentID && requireDerived && ancestor.ColumnType != "derived" {
			return backendErrors.NewValidationError("parentColumnId must reference a derived column", nil)
		}
		if ancestor.ParentColumnID == nil {
			break
		}
		ancestorID = *ancestor.ParentColumnID
	}
	return nil
}

// validateConfigReferences ensures all column references exist
func (s *service) validateConfigReferences(ctx context.Context, tableID string, columnID string, column *models.TableColumn, req *requests.UpdateColumnRequest) error {
	referencedColumns := make(map[string]bool)
	actionID := ""
	if req.ActionID != nil && *req.ActionID != "" {
		actionID = *req.ActionID
	} else if column != nil && column.ActionID != nil && *column.ActionID != "" {
		actionID = *column.ActionID
	}

	// Extract column references from configs
	if req.ProcessorConfig != nil {
		var refs []string
		if actionID != "" {
			refs = s.extractColumnReferencesFromActionConfig(ctx, actionID, req.ProcessorConfig, true)
		} else {
			refs = s.extractColumnReferencesFromConfig(req.ProcessorConfig)
		}
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}
	if req.DerivedConfig != nil {
		refs := s.extractColumnReferencesFromConfig(req.DerivedConfig)
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}
	if req.DatasourceConfig != nil {
		var refs []string
		if actionID != "" {
			refs = s.extractColumnReferencesFromActionConfig(ctx, actionID, req.DatasourceConfig, false)
		} else {
			refs = s.extractColumnReferencesFromConfig(req.DatasourceConfig)
		}
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}
	if req.OutConfig != nil {
		var refs []string
		if actionID != "" {
			refs = s.extractColumnReferencesFromActionConfig(ctx, actionID, req.OutConfig, false)
		} else {
			refs = s.extractColumnReferencesFromConfig(req.OutConfig)
		}
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}

	// Validate each referenced column exists in THIS TABLE and is not soft-deleted
	for colID := range referencedColumns {
		if colID == columnID {
			continue // Self-reference is ok in some cases
		}
		col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID)
		if err != nil || col == nil {
			return fmt.Errorf("referenced column '%s' does not exist in this table", colID)
		}
	}

	return nil
}

// isPlaceholderDirectParam reports whether a schema param is input_type "direct" and not
// select/dynamic_select. Only these accept {{columnUUID}} placeholders (the workflow engine
// expands nothing else), so only these contribute dependencies and validation.
func isPlaceholderDirectParam(param map[string]interface{}) bool {
	inputType, _ := param["input_type"].(string)
	paramType, _ := param["type"].(string)
	return inputType == models.InputTypeDirect && paramType != "select" && paramType != "multi_select" && paramType != "dynamic_select"
}

// directPlaceholderRe mirrors the workflow engine's templateVarRe (services/workflow/utils/substitution.go).
var directPlaceholderRe = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// directPlaceholderColumnIDs returns the deduplicated column IDs the engine expands in a direct
// value: {{uuid}} / {{uuid?}} with surrounding whitespace trimmed as the engine does. Only
// canonical lowercase UUIDs qualify; non-UUID text is ignored, and non-canonical UUID forms are
// rejected at save by nonCanonicalDirectPlaceholder.
func directPlaceholderColumnIDs(value string) []string {
	ids := []string{}
	seen := map[string]struct{}{}
	for _, name := range directPlaceholderNames(value) {
		parsed, err := uuid.Parse(name)
		if err != nil || parsed.String() != name {
			continue
		}
		if _, dup := seen[name]; !dup {
			seen[name] = struct{}{}
			ids = append(ids, name)
		}
	}
	return ids
}

// directPlaceholderNames returns each placeholder name in value, trimmed the way the engine does.
func directPlaceholderNames(value string) []string {
	var names []string
	for _, m := range directPlaceholderRe.FindAllStringSubmatch(value, -1) {
		names = append(names, strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), "?")))
	}
	return names
}

// nonCanonicalDirectPlaceholder returns the first placeholder name that parses as a UUID but is
// not the canonical lowercase hyphenated form. The engine would expand it while the backend
// records no dependency for it, so save rejects it.
func nonCanonicalDirectPlaceholder(value string) (string, bool) {
	for _, name := range directPlaceholderNames(value) {
		if parsed, err := uuid.Parse(name); err == nil && parsed.String() != name {
			return name, true
		}
	}
	return "", false
}

// getDirectInputFieldsForAction returns all direct-value fields plus the subset that accepts placeholders.
func (s *service) getDirectInputFieldsForAction(ctx context.Context, actionID string) (directFields, placeholderFields map[string]bool) {
	directFields = make(map[string]bool)
	placeholderFields = make(map[string]bool)
	if actionID == "" {
		return directFields, placeholderFields
	}

	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil || action == nil || action.InputParameterSchema == nil {
		return directFields, placeholderFields
	}

	inputProperties, err := s.parseParameterSchema(action.InputParameterSchema)
	if err != nil || inputProperties == nil {
		return directFields, placeholderFields
	}

	for schemaKey, schemaValue := range inputProperties {
		schemaMap, ok := schemaValue.(map[string]interface{})
		if !ok {
			continue
		}
		if models.IsDirectValueInputParam(schemaMap) {
			directFields[schemaKey] = true
			if isPlaceholderDirectParam(schemaMap) {
				placeholderFields[schemaKey] = true
			}
		}
	}

	return directFields, placeholderFields
}

// extractColumnReferencesFromActionConfig extracts column references from a config while
// ignoring direct-value input fields defined by action schema. With withPlaceholders (processor
// configs only, the only path where the engine expands them), {{columnUUID}} placeholders in
// free-text direct fields are still returned; plain UUID literals never are.
func (s *service) extractColumnReferencesFromActionConfig(ctx context.Context, actionID string, config map[string]interface{}, withPlaceholders bool) []string {
	directFields, placeholderFields := s.getDirectInputFieldsForAction(ctx, actionID)
	if len(directFields) == 0 {
		return s.extractColumnReferencesFromConfig(config)
	}

	filteredConfig := make(map[string]interface{}, len(config))
	for k, v := range config {
		filteredConfig[k] = v
	}
	var placeholderRefs []string

	if inputMapping, ok := config["input_mapping"].(map[string]interface{}); ok {
		filteredInputMapping := make(map[string]interface{}, len(inputMapping))
		for key, value := range inputMapping {
			if directFields[key] {
				if str, ok := value.(string); ok && withPlaceholders && placeholderFields[key] {
					placeholderRefs = append(placeholderRefs, directPlaceholderColumnIDs(str)...)
				}
				continue
			}
			filteredInputMapping[key] = value
		}
		filteredConfig["input_mapping"] = filteredInputMapping
	}

	return append(s.extractColumnReferencesFromConfig(filteredConfig), placeholderRefs...)
}

// extractColumnReferencesFromConfig extracts column IDs from input_mapping, depends_on, trigger_columns
// Note: input_mapping in processor config uses plain UUIDs, while derived formulas use {{...}} patterns
func (s *service) extractColumnReferencesFromConfig(config map[string]interface{}) []string {
	refs := []string{}

	// Check input_mapping - handles both plain UUIDs and {{...}} patterns
	if inputMapping, ok := config["input_mapping"].(map[string]interface{}); ok {
		for _, value := range inputMapping {
			if valueStr, ok := value.(string); ok {
				// Use extractColumnIDsFromString which handles both formats:
				// - Plain UUID: "019b0c5a-8f17-7b37-873a-972c5ce71834"
				// - Template: "{{019b0c5a-8f17-7b37-873a-972c5ce71834}}"
				ids := s.extractColumnIDsFromString(valueStr)
				refs = append(refs, ids...)
			}
		}
	}

	// Check output_mapping - handles both plain UUIDs and {{...}} patterns
	if outputMapping, ok := config["output_mapping"].(map[string]interface{}); ok {
		for _, value := range outputMapping {
			if valueStr, ok := value.(string); ok && valueStr != "self" {
				// Use extractColumnIDsFromString which handles both formats
				ids := s.extractColumnIDsFromString(valueStr)
				refs = append(refs, ids...)
			}
		}
	}

	// Check run_settings.depends_on (always plain UUIDs)
	if runSettings, ok := config["run_settings"].(map[string]interface{}); ok {
		if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
			for _, dep := range dependsOn {
				if depStr, ok := dep.(string); ok {
					refs = append(refs, depStr)
				}
			}
		}

		// Check run_settings.trigger_columns (always plain UUIDs)
		if triggerColumns, ok := runSettings["trigger_columns"].([]interface{}); ok {
			for _, trigger := range triggerColumns {
				if triggerStr, ok := trigger.(string); ok {
					refs = append(refs, triggerStr)
				}
			}
		}
	}

	// Check formula in derived config (uses {{...}} patterns)
	if formula, ok := config["formula"].(string); ok {
		re := regexp.MustCompile(`\{\{([^{}]+)\}\}`)
		matches := re.FindAllStringSubmatch(formula, -1)
		for _, match := range matches {
			if len(match) > 1 {
				refs = append(refs, match[1])
			}
		}
	}

	// Check http_endpoint config (URL, headers, body may contain {{column_id}} references)
	if httpEndpoint, ok := config["http_endpoint"].(map[string]interface{}); ok {
		refs = append(refs, s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)...)
	}

	// Check write_to_table config (columnMappings values may reference source columns)
	if wtt, ok := config["write_to_table"].(map[string]interface{}); ok {
		if mappings, ok := wtt["columnMappings"].(map[string]interface{}); ok {
			for _, value := range mappings {
				if valueStr, ok := value.(string); ok {
					refs = append(refs, s.extractColumnIDsFromString(valueStr)...)
				}
			}
		}
	}

	return refs
}

func (s *service) checkCircularDependenciesForColumn(ctx context.Context, tableID string, columnID string, column *models.TableColumn, req *requests.UpdateColumnRequest) error {
	if req == nil {
		return nil
	}
	actionID := ""
	if req.ActionID != nil && *req.ActionID != "" {
		actionID = *req.ActionID
	} else if column != nil && column.ActionID != nil && *column.ActionID != "" {
		actionID = *column.ActionID
	}

	depSet := make(map[string]bool)
	newDeps := make([]string, 0)
	addDep := func(id string) {
		if id != "" && !depSet[id] {
			depSet[id] = true
			newDeps = append(newDeps, id)
		}
	}

	for _, dep := range s.extractNewDependencies(req) {
		addDep(dep)
	}
	for _, rawID := range s.extractColumnIDsFromUpdateRequest(ctx, req, actionID) {
		if idStr, ok := rawID.(string); ok {
			addDep(idStr)
		}
	}

	return s.checkDependencyListForCycle(ctx, tableID, columnID, newDeps)
}

func (s *service) checkCircularDependenciesForCreate(ctx context.Context, tableID string, columnID string, req *requests.CreateColumnRequest) error {
	if req == nil {
		return nil
	}
	depSet := make(map[string]bool)
	newDeps := make([]string, 0)
	addDep := func(id string) {
		if id != "" && !depSet[id] {
			depSet[id] = true
			newDeps = append(newDeps, id)
		}
	}
	for _, cfg := range []map[string]interface{}{req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig, req.OutConfig} {
		if cfg == nil {
			continue
		}
		if rs, ok := cfg["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := rs["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						addDep(depStr)
					}
				}
			}
		}
	}
	for _, rawID := range s.extractColumnIDsFromInputMapping(ctx, req) {
		if idStr, ok := rawID.(string); ok {
			addDep(idStr)
		}
	}
	return s.checkDependencyListForCycle(ctx, tableID, columnID, newDeps)
}

func (s *service) checkDependencyListForCycle(ctx context.Context, tableID, columnID string, newDeps []string) error {
	if len(newDeps) == 0 {
		return nil
	}

	colsByID := make(map[string]*models.TableColumn)
	if allCols, err := s.repo.GetAllTableColumns(ctx, tableID, "", nil); err == nil {
		for i := range allCols {
			c := allCols[i]
			colsByID[c.ID] = &c
		}
	}

	// For each new dependency, check if it creates a circular path back to this column
	for _, depID := range newDeps {
		if s.hasPathToColumnWithCache(ctx, tableID, depID, columnID, make(map[string]bool), colsByID) {
			return newDAGCycleDetectedError(columnID, depID)
		}
	}

	return nil
}

func (s *service) hasPathToColumnWithCache(ctx context.Context, tableID string, sourceID string, targetID string, visited map[string]bool, colsByID map[string]*models.TableColumn) bool {
	if sourceID == targetID {
		return true
	}

	if visited[sourceID] {
		return false
	}
	visited[sourceID] = true

	var sourceCol *models.TableColumn
	if colsByID != nil {
		sourceCol = colsByID[sourceID]
	}
	if sourceCol == nil {
		if col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, sourceID); err == nil && col != nil {
			sourceCol = col
		} else if col, err := s.repo.GetColumnByID(ctx, sourceID); err == nil && col != nil {
			sourceCol = col
		}
	}
	if sourceCol == nil {
		return false
	}

	deps := s.getColumnCycleDependencies(ctx, sourceCol)
	for _, depID := range deps {
		if s.hasPathToColumnWithCache(ctx, tableID, depID, targetID, visited, colsByID) {
			return true
		}
	}

	return false
}

// getColumnCycleDependencies returns all dependencies of a column, combining explicit
// run_settings.depends_on with formula/input_mapping/http_endpoint/run_conditions refs so
// legacy columns without run_settings still participate in cycle detection.
func (s *service) getColumnCycleDependencies(ctx context.Context, column *models.TableColumn) []string {
	deps := s.getColumnDependencies(column)
	for _, id := range s.extractInputMappingIDsFromColumn(ctx, column) {
		if !slices.Contains(deps, id) {
			deps = append(deps, id)
		}
	}
	for _, cfgRaw := range []interface{}{column.ProcessorConfig, column.DerivedConfig, column.DatasourceConfig, column.OutConfig} {
		if cfgRaw == nil {
			continue
		}
		cfgMap, err := s.parseJSONBToMap(cfgRaw)
		if err != nil || cfgMap == nil {
			continue
		}
		if httpEndpoint, ok := cfgMap["http_endpoint"].(map[string]interface{}); ok {
			for _, id := range s.extractColumnIDsFromHTTPEndpoint(httpEndpoint) {
				if !slices.Contains(deps, id) {
					deps = append(deps, id)
				}
			}
		}
		if wtt, ok := cfgMap["write_to_table"].(map[string]interface{}); ok {
			if mappings, ok := wtt["columnMappings"].(map[string]interface{}); ok {
				for _, value := range mappings {
					if valueStr, ok := value.(string); ok {
						for _, id := range s.extractColumnIDsFromString(valueStr) {
							if !slices.Contains(deps, id) {
								deps = append(deps, id)
							}
						}
					}
				}
			}
		}
		if rs, ok := cfgMap["run_settings"].(map[string]interface{}); ok {
			if rc, ok := rs["run_conditions"].(map[string]interface{}); ok {
				for _, id := range s.extractColumnIDsFromRunConditionsFilter(rc) {
					if !slices.Contains(deps, id) {
						deps = append(deps, id)
					}
				}
			}
		}
	}
	return deps
}

// hasCycleInColumns checks whether any column in cols participates in a dependency cycle,
// returning ErrDAGCycleDetected for the first cyclic edge found.
func (s *service) hasCycleInColumns(ctx context.Context, cols []models.TableColumn) error {
	adj := make(map[string][]string, len(cols))
	for i := range cols {
		col := &cols[i]
		adj[col.ID] = s.getColumnCycleDependencies(ctx, col)
	}
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	state := make(map[string]int, len(cols))
	var dfs func(id string) error
	dfs = func(id string) error {
		state[id] = visiting
		for _, depID := range adj[id] {
			if _, exists := adj[depID]; !exists {
				continue
			}
			switch state[depID] {
			case visiting:
				return newDAGCycleDetectedError(id, depID)
			case unvisited:
				if err := dfs(depID); err != nil {
					return err
				}
			}
		}
		state[id] = done
		return nil
	}
	for i := range cols {
		if state[cols[i].ID] == unvisited {
			if err := dfs(cols[i].ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// getColumnDependencies extracts all depends_on from a column's configs
func (s *service) getColumnDependencies(column *models.TableColumn) []string {
	deps := []string{}
	// run_settings come from the config of the column's type, as the workflow reads them;
	// for a config with two keys for one field, every reading's dependencies count.
	for _, rs := range columnRunSettingsReadings(column) {
		dependsOn, _ := rs["depends_on"].([]interface{})
		for _, dep := range dependsOn {
			if depStr, ok := dep.(string); ok && !slices.Contains(deps, depStr) {
				deps = append(deps, depStr)
			}
		}
	}
	return deps
}

// ====================================================================================
// CHANGE DETECTION - Determine what updates are needed
// ====================================================================================

type columnChanges struct {
	NameChanged      bool
	ConfigChanged    bool
	WaterfallChanged bool
	TypeChanged      bool
}

// detectColumnChanges determines what aspects of the column are changing
func (s *service) detectColumnChanges(column *models.TableColumn, req *requests.UpdateColumnRequest) columnChanges {
	changes := columnChanges{}

	// Name change (displayName)
	if req.DisplayName != nil && *req.DisplayName != column.DisplayName {
		changes.NameChanged = true
	}

	// Config change (any of the config fields)
	if req.ProcessorConfig != nil || req.DerivedConfig != nil ||
		req.DatasourceConfig != nil || req.OutConfig != nil {
		changes.ConfigChanged = true
	}

	// Waterfall change (parentColumnId or waterfallGroupId)
	if req.ParentColumnID != nil || req.WaterfallGroupID != nil {
		changes.WaterfallChanged = true
	}

	return changes
}

// ====================================================================================
// CASCADE UPDATES - Handle column name changes
// ====================================================================================

// ====================================================================================
// CONFIG CHANGES - Handle dependency and trigger updates
// ====================================================================================

// handleConfigChanges manages graph and trigger_columns updates when configs change
func (s *service) handleConfigChanges(ctx context.Context, tableID string, columnID string, column *models.TableColumn, req *requests.UpdateColumnRequest) error {
	// Extract old and new dependencies
	oldDeps := s.getColumnDependencies(column)
	newDeps := s.extractNewDependencies(req)
	if req.ProcessorConfig != nil && req.ProcessorConfig["http_endpoint"] == nil {
		newDeps = append(newDeps, s.extractStoredHTTPEndpointDeps(column)...)
	}

	// Find added and removed dependencies
	added, removed := s.diffDependencies(oldDeps, newDeps)

	// Determine current and new autoUpdate values
	currentAutoUpdate := column.AutoUpdate
	newAutoUpdate := currentAutoUpdate
	autoUpdateChanged := false

	if req.AutoUpdate != nil {
		newAutoUpdate = *req.AutoUpdate
		autoUpdateChanged = (currentAutoUpdate != newAutoUpdate)
	}

	// Special case: If autoUpdate is being changed to false, remove this column from ALL current dependencies' trigger_columns
	if autoUpdateChanged && !newAutoUpdate {
		s.logger.WithFields(ctx, map[string]interface{}{
			"columnId":            columnID,
			"autoUpdate":          false,
			"currentDependencies": oldDeps,
		}).Info("autoUpdate set to false - removing from all dependencies' trigger_columns")

		// Remove from ALL current dependencies (use newDeps if configs are being updated, otherwise oldDeps)
		depsToCleanup := oldDeps
		if len(newDeps) > 0 {
			// If configs are changing, use the union of old and new deps to ensure cleanup
			allDeps := make(map[string]bool)
			for _, dep := range oldDeps {
				allDeps[dep] = true
			}
			for _, dep := range newDeps {
				allDeps[dep] = true
			}
			depsToCleanup = make([]string, 0, len(allDeps))
			for dep := range allDeps {
				depsToCleanup = append(depsToCleanup, dep)
			}
		}

		for _, depID := range depsToCleanup {
			if err := s.removeFromTriggerColumns(ctx, tableID, depID, columnID); err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to remove from trigger_columns")
			}
		}

		return nil
	}

	// Normal case: Handle added and removed dependencies

	// For each added dependency:
	// 1. Ensure it has appropriate config with run_settings based on its type
	// 2. Add this column to its trigger_columns ONLY if autoUpdate is true
	for _, depID := range added {
		// Ensure the referenced column has appropriate config with run_settings
		if err := s.ensureProcessorConfigOnStaticColumn(ctx, tableID, depID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to ensure config on referenced column")
			continue
		}

		// Add to trigger_columns only if autoUpdate is true
		if newAutoUpdate {
			if err := s.addToTriggerColumns(ctx, tableID, depID, columnID); err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to add to trigger_columns")
			}
		}
	}

	// For each removed dependency, always remove this column from its trigger_columns
	// (Removal happens regardless of autoUpdate setting)
	for _, depID := range removed {
		if err := s.removeFromTriggerColumns(ctx, tableID, depID, columnID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to remove from trigger_columns")
		}
	}

	return nil
}

// shouldProcessOutputMappingChanges validates if output_mapping changes should be processed
// Returns true if processing should continue, along with the extracted output_mapping and the config source
func (s *service) shouldProcessOutputMappingChanges(
	actionID string,
	req *requests.UpdateColumnRequest,
) (shouldProcess bool, newOutputMapping map[string]interface{}) {
	// Check if this is an action column
	if actionID == "" {
		return false, nil
	}

	// Check ProcessorConfig first
	if req.ProcessorConfig != nil {
		if outputMapping, ok := req.ProcessorConfig["output_mapping"].(map[string]interface{}); ok {
			return true, outputMapping
		}
	}

	// Check DatasourceConfig
	if req.DatasourceConfig != nil {
		if outputMapping, ok := req.DatasourceConfig["output_mapping"].(map[string]interface{}); ok {
			return true, outputMapping
		}
	}

	return false, nil
}

// handleOutputMappingChanges processes boolean output_mapping from request
// and returns new child columns to create plus final UUID-based output_mapping
func (s *service) handleOutputMappingChanges(
	ctx context.Context,
	tableID string,
	workspaceID string,
	columnID string,
	actionID string,
	column *models.TableColumn,
	req *requests.UpdateColumnRequest,
) (newChildColumns []models.TableColumn, finalOutputMapping map[string]interface{}, err error) {
	// Validate and extract output_mapping from request
	shouldProcess, newOutputMapping := s.shouldProcessOutputMappingChanges(actionID, req)
	if !shouldProcess {
		// Early exit: not an action column, no processorConfig update, or no output_mapping
		return nil, nil, nil
	}

	// 3. Get current output_mapping from column (contains UUIDs)
	// Use DatasourceConfig for datasource columns, ProcessorConfig otherwise
	var currentConfigSource interface{}
	if column.ColumnType == "datasource" && column.DatasourceConfig != nil {
		currentConfigSource = column.DatasourceConfig
	} else {
		currentConfigSource = column.ProcessorConfig
	}
	currentConfig, err := s.parseJSONBToMap(currentConfigSource)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to parse config for output_mapping")
		currentConfig = make(map[string]interface{})
	}
	currentOutputMapping, _ := currentConfig["output_mapping"].(map[string]interface{})
	if currentOutputMapping == nil {
		currentOutputMapping = make(map[string]interface{})
	}

	// 4. Get existing child columns to verify which ones still exist
	existingChildren, err := s.repo.GetColumnsByParentColumnID(ctx, tableID, columnID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get existing output columns: %w", err)
	}

	// Build set of existing child column IDs
	existingChildIDs := make(map[string]bool)
	for _, child := range existingChildren {
		existingChildIDs[child.ID] = true
	}

	// Build map: fieldName -> childColumnID (only for verified existing children)
	fieldToChildID := make(map[string]string)
	for fieldName, value := range currentOutputMapping {
		if childID, ok := value.(string); ok && childID != "" {
			if existingChildIDs[childID] {
				fieldToChildID[fieldName] = childID
			}
		}
	}

	// 5. Get action schema for field metadata
	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch action: %w", err)
	}
	if action == nil {
		return nil, nil, fmt.Errorf("action with ID '%s' not found", actionID)
	}

	schemaByName, err := s.parseParameterSchema(action.OutputParameterSchema)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse output parameter schema: %w", err)
	}

	// 6. Build final mapping (UUIDs) and identify new columns to create
	finalOutputMapping = make(map[string]interface{})
	newChildColumns = []models.TableColumn{}

	// Omitted or false fields retain their existing destination.
	for fieldName, value := range currentOutputMapping {
		requested, supplied := newOutputMapping[fieldName]
		enabled, isBool := requested.(bool)
		if supplied && (!isBool || enabled) {
			continue
		}
		if childID, exists := fieldToChildID[fieldName]; exists {
			finalOutputMapping[fieldName] = childID
		} else if _, colID, ok := crossTableRefFromValue(value); ok && colID != "" {
			finalOutputMapping[fieldName] = value
		}
	}

	// 6b. Process each field in new request (booleans or cross-table refs)
	for fieldName, value := range newOutputMapping {
		// Cross-table output refs ({tableInstanceId, columnId, ...}) are stored as-is
		if refMap, isCrossTable := value.(map[string]interface{}); isCrossTable {
			if _, hasCrossTable := refMap["tableInstanceId"]; hasCrossTable {
				finalOutputMapping[fieldName] = value
				continue
			}
		}

		if childID, isString := value.(string); isString && (column.ColumnType == "processor" || column.ColumnType == "datasource" || column.ColumnType == "out") {
			if childID == "" || childID != fieldToChildID[fieldName] {
				return nil, nil, backendErrors.NewFieldValidationError("output_mapping."+fieldName, fmt.Sprintf("Output %q must reference its saved child column", fieldName))
			}
			finalOutputMapping[fieldName] = childID
			continue
		}

		if enabled, _ := value.(bool); enabled {
			if existingChildID, exists := fieldToChildID[fieldName]; exists {
				// Child column already exists, use its ID
				finalOutputMapping[fieldName] = existingChildID
			} else {
				// Need to create new child column
				schema, schemaExists := schemaByName[fieldName]
				if !schemaExists {
					s.logger.WithFields(ctx, map[string]interface{}{
						"fieldName": fieldName,
					}).Warn("output_mapping field not found in action schema, skipping")
					continue
				}

				// Verify schema is a map before type assertion
				schemaMap, ok := schema.(map[string]interface{})
				if !ok {
					s.logger.WithFields(ctx, map[string]interface{}{
						"fieldName":  fieldName,
						"schemaType": fmt.Sprintf("%T", schema),
					}).Warn("output_mapping schema is not a map, skipping field")
					continue
				}

				childColumn := s.createChildColumnFromSchema(
					ctx, tableID, workspaceID, columnID, fieldName, schemaMap,
				)
				newChildColumns = append(newChildColumns, childColumn)
				finalOutputMapping[fieldName] = childColumn.ID
			}
		}
	}

	if len(newChildColumns) > 0 {
		existingColumns, fetchErr := s.getTableColumnsForNaming(ctx, tableID, workspaceID)
		if fetchErr != nil {
			s.logger.WithError(ctx, fetchErr).Warn("Failed to fetch columns for child-name deduplication; applying batch-only deduplication")
			s.ensureUniqueNamesForColumns(newChildColumns, nil)
		} else {
			s.ensureUniqueNamesForColumns(newChildColumns, existingColumns)
		}
	}

	return newChildColumns, finalOutputMapping, nil
}

// createChildColumnFromSchema creates a child column from action schema
func (s *service) createChildColumnFromSchema(
	ctx context.Context,
	tableID string,
	workspaceID string,
	parentColumnID string,
	fieldName string,
	schema map[string]interface{},
) models.TableColumn {
	// Get type from schema (default to "text")
	dataType := "text"
	if schemaType, ok := schema["type"].(string); ok {
		dataType = s.mapSchemaTypeToDataType(schemaType)
	}

	// Get displayName from schema (fallback to fieldName)
	displayName := fieldName
	if schemaDisplayName, ok := schema["displayName"].(string); ok {
		displayName = schemaDisplayName
	}

	// Get dataSemanticType from schema if available
	var dataSemanticType *string
	if semanticType, ok := schema["dataSemanticType"].(string); ok && semanticType != "" {
		dataSemanticType = &semanticType
	}

	// Generate unique column name
	childColumnName := s.generateUniqueColumnName(ctx, tableID, workspaceID, displayName)
	childColumnID := uuid.Must(uuid.NewV7()).String()

	childProcessorConfig := map[string]interface{}{
		"run_settings": map[string]interface{}{
			"depends_on":      []interface{}{parentColumnID},
			"trigger_columns": []interface{}{},
			"auto_trigger":    false,
			"run_conditions":  "",
		},
	}

	return models.TableColumn{
		ID:                childColumnID,
		TableInstanceID:   tableID,
		ColumnName:        childColumnName,
		DisplayName:       displayName,
		ColumnType:        "static",
		DataType:          dataType,
		DataSemanticType:  dataSemanticType,
		IsVisible:         true,
		IsRequired:        false,
		IsHiddenByDefault: false,
		ParentColumnID:    &parentColumnID,
		ActionID:          nil,
		ProcessorConfig:   childProcessorConfig,
		AutoUpdate:        false,
		AccountID:         nil,
	}
}

// extractNewDependencies extracts depends_on from the update request
func (s *service) extractNewDependencies(req *requests.UpdateColumnRequest) []string {
	deps := []string{}

	if req.ProcessorConfig != nil {
		if runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}
	}

	if req.DerivedConfig != nil {
		if runSettings, ok := req.DerivedConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}
	}

	if req.DatasourceConfig != nil {
		if runSettings, ok := req.DatasourceConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}
	}

	if req.OutConfig != nil {
		if runSettings, ok := req.OutConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}
	}

	return deps
}

// diffDependencies returns added and removed dependencies
func (s *service) diffDependencies(oldDeps []string, newDeps []string) (added []string, removed []string) {
	oldMap := make(map[string]bool)
	newMap := make(map[string]bool)

	for _, dep := range oldDeps {
		oldMap[dep] = true
	}
	for _, dep := range newDeps {
		newMap[dep] = true
	}

	// Find added
	for dep := range newMap {
		if !oldMap[dep] {
			added = append(added, dep)
		}
	}

	// Find removed
	for dep := range oldMap {
		if !newMap[dep] {
			removed = append(removed, dep)
		}
	}

	return
}

// addToTriggerColumns adds a column to another column's trigger_columns
// The target must be a live column of tableID: column ids come from client-supplied configs,
// and a by-id lookup would let a reference to another table's column modify that column.
func (s *service) addToTriggerColumns(ctx context.Context, tableID string, targetColumnID string, columnToAdd string) error {
	targetColumn, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, targetColumnID)
	if err != nil {
		return fmt.Errorf("failed to get target column: %w", err)
	}

	// Determine which config to update
	var configMap map[string]interface{}
	var configField string

	// run_settings belong in the config of the column's type (the one the workflow reads).
	typeField := columncfg.ConfigFieldForColumnType(targetColumn.ColumnType)
	if typeField == "processorConfig" && targetColumn.ProcessorConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.ProcessorConfig)
		configField = "processorConfig"
	} else if typeField == "derivedConfig" && targetColumn.DerivedConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.DerivedConfig)
		configField = "derivedConfig"
	} else if typeField == "datasourceConfig" && targetColumn.DatasourceConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.DatasourceConfig)
		configField = "datasourceConfig"
	} else if typeField == "outConfig" && targetColumn.OutConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.OutConfig)
		configField = "outConfig"
	} else if targetColumn.ProcessorConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.ProcessorConfig)
		configField = "processorConfig"
	} else if targetColumn.DerivedConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.DerivedConfig)
		configField = "derivedConfig"
	} else if targetColumn.DatasourceConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.DatasourceConfig)
		configField = "datasourceConfig"
	} else if targetColumn.OutConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.OutConfig)
		configField = "outConfig"
	} else {
		// No config to update
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}

	// Initialize configMap if nil
	if configMap == nil {
		configMap = make(map[string]interface{})
	}

	// Ensure run_settings exists
	if configMap["run_settings"] == nil {
		configMap["run_settings"] = make(map[string]interface{})
	}

	runSettings := configMap["run_settings"].(map[string]interface{})

	// Get or create trigger_columns array
	var triggerColumns []interface{}
	if tc, ok := runSettings["trigger_columns"].([]interface{}); ok {
		triggerColumns = tc
	} else {
		triggerColumns = []interface{}{}
	}

	// Check if already exists
	alreadyExists := false
	for _, trigger := range triggerColumns {
		if triggerStr, ok := trigger.(string); ok && triggerStr == columnToAdd {
			alreadyExists = true
			break
		}
	}

	// Add if not exists
	if !alreadyExists {
		triggerColumns = append(triggerColumns, columnToAdd)
		runSettings["trigger_columns"] = triggerColumns

		// Update column
		updates := map[string]interface{}{
			configField: configMap,
		}
		if err := s.repo.UpdateTableColumn(ctx, targetColumnID, updates); err != nil {
			return fmt.Errorf("failed to update column: %w", err)
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"targetColumn": targetColumnID,
			"addedTrigger": columnToAdd,
		}).Info("Added to trigger_columns")
	}

	return nil
}

// removeFromTriggerColumns removes a column from another column's trigger_columns
// The target must be a live column of tableID (see addToTriggerColumns).
func (s *service) removeFromTriggerColumns(ctx context.Context, tableID string, targetColumnID string, columnToRemove string) error {
	targetColumn, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, targetColumnID)
	if err != nil {
		return fmt.Errorf("failed to get target column: %w", err)
	}

	// Determine which config to update
	var configMap map[string]interface{}
	var configField string

	if targetColumn.ProcessorConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.ProcessorConfig)
		configField = "processorConfig"
		s.logger.Info(ctx, "[REMOVE_TRIGGER] Using ProcessorConfig")
	} else if targetColumn.DerivedConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.DerivedConfig)
		configField = "derivedConfig"
		s.logger.Info(ctx, "[REMOVE_TRIGGER] Using DerivedConfig")
	} else if targetColumn.DatasourceConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.DatasourceConfig)
		configField = "datasourceConfig"
		s.logger.Info(ctx, "[REMOVE_TRIGGER] Using DatasourceConfig")
	} else if targetColumn.OutConfig != nil {
		configMap, err = s.parseJSONBToMap(targetColumn.OutConfig)
		configField = "outConfig"
		s.logger.Info(ctx, "[REMOVE_TRIGGER] Using OutConfig")
	} else {
		s.logger.WithFields(ctx, map[string]interface{}{
			"targetColumnID":   targetColumnID,
			"targetColumnType": targetColumn.ColumnType,
		}).Warn("[REMOVE_TRIGGER] No config found on target column - skipping")
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}

	// Initialize configMap if nil
	if configMap == nil {
		configMap = make(map[string]interface{})
	}

	if runSettings, ok := configMap["run_settings"].(map[string]interface{}); ok {
		s.logger.WithFields(ctx, map[string]interface{}{
			"runSettings": runSettings,
		}).Info("[REMOVE_TRIGGER] Found run_settings")

		if triggerColumns, ok := runSettings["trigger_columns"].([]interface{}); ok {
			s.logger.WithFields(ctx, map[string]interface{}{
				"currentTriggers": triggerColumns,
				"triggerCount":    len(triggerColumns),
			}).Info("[REMOVE_TRIGGER] Current trigger_columns")

			// Remove the column
			newTriggers := []interface{}{}
			removed := false
			for _, trigger := range triggerColumns {
				if triggerStr, ok := trigger.(string); ok && triggerStr == columnToRemove {
					removed = true
					s.logger.WithFields(ctx, map[string]interface{}{
						"removedColumn": columnToRemove,
					}).Info("[REMOVE_TRIGGER] Found column to remove")
					continue
				}
				newTriggers = append(newTriggers, trigger)
			}

			if removed {
				runSettings["trigger_columns"] = newTriggers

				// Update column
				updates := map[string]interface{}{
					configField: configMap,
				}
				if err := s.repo.UpdateTableColumn(ctx, targetColumnID, updates); err != nil {
					return fmt.Errorf("failed to update column: %w", err)
				}

				s.logger.WithFields(ctx, map[string]interface{}{
					"targetColumn":   targetColumnID,
					"removedTrigger": columnToRemove,
				}).Info("Removed from trigger_columns")
			}
		}
	}

	return nil
}

// ====================================================================================
// WATERFALL CHANGES - Handle parent/child relationship updates
// ====================================================================================

// handleWaterfallChanges manages updates to waterfall relationships
func (s *service) handleWaterfallChanges(ctx context.Context, tableID string, column *models.TableColumn, req *requests.UpdateColumnRequest) error {
	// If parentColumnId is changing
	if req.ParentColumnID != nil {
		oldParentID := column.ParentColumnID
		newParentID := req.ParentColumnID

		// If changing from one parent to another (or removing parent)
		if oldParentID != nil && (newParentID == nil || *newParentID != *oldParentID) {
			// Remove from old parent's formula and depends_on
			oldParent, err := s.repo.GetColumnByID(ctx, *oldParentID)
			if err == nil {
				if err := s.updateParentDerivedColumn(ctx, oldParent, column.ID, column.DisplayName); err != nil {
					s.logger.WithError(ctx, err).Warn("Failed to update old parent")
				}
			}
		}

		// If adding new parent, column needs to be added to new parent's formula and depends_on
		// TODO: This is complex and depends on your formula structure
		_ = newParentID
	}

	// Handle waterfall input_mapping and run_settings updates
	// These changes need to cascade to all provider (child) columns in the waterfall group
	if column.WaterfallGroupID != nil && req.DerivedConfig != nil {
		_, hasInputMapping := req.DerivedConfig["input_mapping"]
		runSettings, hasRunSettings := req.DerivedConfig["run_settings"]

		// Check if run_settings contains run_conditions that need to be propagated
		hasRunConditions := false
		if hasRunSettings {
			if rs, ok := runSettings.(map[string]interface{}); ok {
				_, hasRunConditions = rs["run_conditions"]
			}
		}

		// Call handler if either input_mapping or run_conditions are being updated
		if hasInputMapping || hasRunConditions {
			if err := s.handleWaterfallInputMappingUpdate(ctx, tableID, column, req); err != nil {
				s.logger.WithError(ctx, err).Error("Failed to handle waterfall config update")
				return fmt.Errorf("failed to handle waterfall config update: %w", err)
			}
		}
	}

	return nil
}

// handleWaterfallInputMappingUpdate handles updates to waterfall input_mapping and run_settings
// This cascades the input_mapping and run_conditions changes to all provider columns in the waterfall group
// and updates the derived column formula with field access ({{uuid}}.field)
func (s *service) handleWaterfallInputMappingUpdate(ctx context.Context, tableID string, column *models.TableColumn, req *requests.UpdateColumnRequest) error {
	waterfallGroupID := column.WaterfallGroupID
	if waterfallGroupID == nil {
		return nil
	}

	// Get all columns for the table to find waterfall group columns
	allColumns, err := s.repo.GetAllTableColumns(ctx, tableID, "", nil)
	if err != nil {
		return fmt.Errorf("failed to get table columns: %w", err)
	}

	// Separate provider columns (processor type) from parent derived column
	var providerColumns []models.TableColumn
	var parentColumn *models.TableColumn

	for i := range allColumns {
		if allColumns[i].WaterfallGroupID != nil && *allColumns[i].WaterfallGroupID == *waterfallGroupID {
			if allColumns[i].ColumnType == "processor" && allColumns[i].ParentColumnID != nil {
				providerColumns = append(providerColumns, allColumns[i])
			} else if allColumns[i].ColumnType == "derived" {
				parentColumn = &allColumns[i]
			}
		}
	}

	if parentColumn == nil {
		return fmt.Errorf("parent derived column not found for waterfall group")
	}

	// Extract the new input_mapping from the request
	var newInputMapping map[string]interface{}
	if inputMapping, exists := req.DerivedConfig["input_mapping"]; exists {
		if mapping, ok := inputMapping.(map[string]interface{}); ok {
			newInputMapping = mapping
		}
	}

	// Update the waterfall group's AggregatedInputMapping
	if len(newInputMapping) > 0 {
		// Marshal the input_mapping to JSON for storage
		aggregatedInputMappingJSON, err := json.Marshal(newInputMapping)
		if err != nil {
			return fmt.Errorf("failed to marshal input_mapping: %w", err)
		}

		// Update the waterfall group
		if err := s.repo.UpdateWaterfallGroup(ctx, *waterfallGroupID, map[string]interface{}{
			"aggregatedInputMapping": aggregatedInputMappingJSON,
		}); err != nil {
			return fmt.Errorf("failed to update waterfall group %s: %w", *waterfallGroupID, err)
		}
	}

	// Cascade input_mapping update to all provider columns
	for i := range providerColumns {
		providerCol := &providerColumns[i]

		// Get existing processor config
		var existingProcessorConfig map[string]interface{}
		if providerCol.ProcessorConfig != nil {
			var err error
			existingProcessorConfig, err = s.parseJSONBToMap(providerCol.ProcessorConfig)
			if err != nil {
				existingProcessorConfig = make(map[string]interface{})
			}
		} else {
			existingProcessorConfig = make(map[string]interface{})
		}

		// Filter input_mapping to only include keys relevant to this provider's action schema
		// and add empty strings for required params the user didn't map
		var dependsOnColumnIDs []string
		runConditions := map[string]interface{}(nil)
		filteredMapping := make(map[string]interface{})

		// Process input_mapping only if provided in the request
		if len(newInputMapping) > 0 {
			if providerCol.ActionID != nil && *providerCol.ActionID != "" {
				action, err := s.repo.GetActionByID(ctx, *providerCol.ActionID)
				if err == nil && action != nil && action.InputParameterSchema != nil {
					actionInputParams, parseErr := s.parseParameterSchema(action.InputParameterSchema)
					if parseErr == nil && len(actionInputParams) > 0 {
						for paramName, value := range newInputMapping {
							if _, accepted := actionInputParams[paramName]; accepted {
								filteredMapping[paramName] = value
								if valueStr, ok := value.(string); ok {
									ids := s.extractColumnIDsFromString(valueStr)
									dependsOnColumnIDs = append(dependsOnColumnIDs, ids...)
								}
							}
						}
						// For params the action accepts but the user didn't map,
						// store empty string so the workflow engine can detect
						// unmapped required fields and skip the provider early.
						for paramName := range actionInputParams {
							if _, exists := filteredMapping[paramName]; !exists {
								filteredMapping[paramName] = ""
							}
						}
					}
				}
			}

			// Fallback: if no filtering was possible, use the full mapping
			if len(filteredMapping) == 0 && len(newInputMapping) > 0 {
				filteredMapping = newInputMapping
				for _, value := range newInputMapping {
					if valueStr, ok := value.(string); ok {
						ids := s.extractColumnIDsFromString(valueStr)
						dependsOnColumnIDs = append(dependsOnColumnIDs, ids...)
					}
				}
			}
		} else {
			// No new input_mapping provided, extract column IDs from existing input_mapping
			// to preserve dependencies when updating run_conditions
			if existingInputMapping, ok := existingProcessorConfig["input_mapping"].(map[string]interface{}); ok {
				for _, value := range existingInputMapping {
					if valueStr, ok := value.(string); ok && valueStr != "" {
						ids := s.extractColumnIDsFromString(valueStr)
						dependsOnColumnIDs = append(dependsOnColumnIDs, ids...)
					}
				}
			}
		}

		// Only update input_mapping if it was provided in the request
		// If the request only contains run_settings updates, preserve existing input_mapping
		// We check len(newInputMapping) > 0 to avoid overwriting with empty filteredMapping
		// that gets populated with empty strings from the action schema
		if len(newInputMapping) > 0 {
			existingProcessorConfig["input_mapping"] = filteredMapping
		}

		// Extract run_settings fields if provided in request
		var reqAutoTrigger *bool
		var reqTriggerColumns []string
		if runSettings, ok := req.DerivedConfig["run_settings"].(map[string]interface{}); ok {
			if rc, ok := runSettings["run_conditions"].(map[string]interface{}); ok {
				runConditions = rc
				ids := s.extractColumnIDsFromRunConditionsFilter(rc)
				dependsOnColumnIDs = append(dependsOnColumnIDs, ids...)
			}
			if at, ok := runSettings["auto_trigger"].(bool); ok {
				reqAutoTrigger = &at
			}
			if tc, ok := runSettings["trigger_columns"].([]string); ok {
				reqTriggerColumns = tc
			} else if tc, ok := runSettings["trigger_columns"].([]interface{}); ok {
				for _, v := range tc {
					if sv, ok := v.(string); ok {
						reqTriggerColumns = append(reqTriggerColumns, sv)
					}
				}
			}
		}

		// Extract existing run_settings to preserve other fields
		existingRunSettings := make(map[string]interface{})
		if existingRS, ok := existingProcessorConfig["run_settings"].(map[string]interface{}); ok {
			existingRunSettings = existingRS
		}

		// Update run_settings with new values, preserving existing if not provided
		if runConditions != nil {
			existingRunSettings["run_conditions"] = runConditions
		}
		if reqAutoTrigger != nil {
			existingRunSettings["auto_trigger"] = *reqAutoTrigger
		}
		if reqTriggerColumns != nil {
			existingRunSettings["trigger_columns"] = reqTriggerColumns
		}
		// Always update depends_on based on input_mapping and run_conditions
		existingRunSettings["depends_on"] = dependsOnColumnIDs

		existingProcessorConfig["run_settings"] = existingRunSettings

		// Update the provider column
		updates := map[string]interface{}{
			"processorConfig": existingProcessorConfig,
		}

		if err := s.repo.UpdateTableColumn(ctx, providerCol.ID, updates); err != nil {
			return fmt.Errorf("failed to update provider column %s: %w", providerCol.ID, err)
		}
	}

	return nil
}

// ====================================================================================
// GRAPH STRUCTURE UPDATE
// ====================================================================================

// updateGraphStructureForColumn updates the graph structure after column changes
// TODO: Implement full graph structure rebuild based on column dependencies
//
// The graph structure should be built from:
// 1. ColumnMapping - maps column IDs to their columnName keys
// 2. Column dependencies (depends_on arrays in run_settings)
//
// Graph structure format:
//
//	{
//	  "nodes": [
//	    {"id": "columnName", "type": "static|processor|derived|...", "label": "displayName"}
//	  ],
//	  "edges": [
//	    {"from": "sourceColumnName", "to": "targetColumnName", "type": "depends_on"}
//	  ]
//	}
//
// Implementation steps:
// 1. Get all columns for the table
// 2. Build nodes array from columns (using columnName from columnMapping)
// 3. Build edges array from depends_on relationships
// 4. Update table's graphStructure field
func (s *service) updateGraphStructureForColumn(ctx context.Context, tableID string) error {
	s.logger.WithFields(ctx, map[string]interface{}{
		"tableId": tableID,
	}).Info("Graph structure update needed - TODO: Implement full rebuild")

	// TODO: Implement full graph structure rebuild
	// For now, we just log that this needs to be done
	// The graph should be rebuilt from columnMapping and column dependencies

	return nil
}

// ====================================================================================
// HELPER FUNCTIONS
// ====================================================================================

// buildColumnUpdateMap creates the updates map from the request
func (s *service) buildColumnUpdateMap(req *requests.UpdateColumnRequest) map[string]interface{} {
	updates := make(map[string]interface{})
	if req.DisplayName != nil {
		updates["displayName"] = *req.DisplayName
	}
	if req.DataType != nil {
		updates["dataType"] = *req.DataType
	}
	if req.DataSemanticType != nil {
		updates["dataSemanticType"] = *req.DataSemanticType
	}
	if req.ColumnOrder != nil {
		updates["columnOrder"] = *req.ColumnOrder
	}
	if req.IsVisible != nil {
		updates["isVisible"] = *req.IsVisible
	}
	if req.IsRequired != nil {
		updates["isRequired"] = *req.IsRequired
	}
	if req.IsHiddenByDefault != nil {
		updates["isHiddenByDefault"] = *req.IsHiddenByDefault
	}
	if req.ParentColumnID != nil {
		updates["parentColumnId"] = *req.ParentColumnID
	}
	if req.WaterfallGroupID != nil {
		updates["waterfallGroupId"] = *req.WaterfallGroupID
	}
	if req.ActionID != nil {
		updates["actionId"] = *req.ActionID
	}
	if req.WebhookConfigID != nil {
		updates["webhookConfigId"] = *req.WebhookConfigID
	}
	if req.AutoUpdate != nil {
		updates["autoUpdate"] = *req.AutoUpdate
	}
	if req.ProcessorConfig != nil {
		updates["processorConfig"] = req.ProcessorConfig
	}
	if req.DerivedConfig != nil {
		updates["derivedConfig"] = req.DerivedConfig
	}
	if req.DatasourceConfig != nil {
		updates["datasourceConfig"] = req.DatasourceConfig
	}
	if req.OutConfig != nil {
		updates["outConfig"] = req.OutConfig
	}
	if req.AccountID != nil {
		updates["accountId"] = *req.AccountID
	}
	if req.ValidationRules != nil {
		updates["validationRules"] = req.ValidationRules
	}

	return updates
}

// mergeConfigsWithExisting merges request configs with existing column configs
// to prevent accidental deletion of fields when only partial updates are sent
func (s *service) mergeConfigsWithExisting(column *models.TableColumn, req *requests.UpdateColumnRequest) error {
	// Merge ProcessorConfig
	if req.ProcessorConfig != nil {
		merged, err := s.mergeConfig(column.ProcessorConfig, req.ProcessorConfig)
		if err != nil {
			return fmt.Errorf("failed to merge processorConfig: %w", err)
		}
		req.ProcessorConfig = merged
	}

	// Merge DerivedConfig
	if req.DerivedConfig != nil {
		merged, err := s.mergeConfig(column.DerivedConfig, req.DerivedConfig)
		if err != nil {
			return fmt.Errorf("failed to merge derivedConfig: %w", err)
		}
		req.DerivedConfig = merged
	}

	// Merge DatasourceConfig
	if req.DatasourceConfig != nil {
		merged, err := s.mergeConfig(column.DatasourceConfig, req.DatasourceConfig)
		if err != nil {
			return fmt.Errorf("failed to merge datasourceConfig: %w", err)
		}
		req.DatasourceConfig = merged
	}

	// Merge OutConfig
	if req.OutConfig != nil {
		merged, err := s.mergeConfig(column.OutConfig, req.OutConfig)
		if err != nil {
			return fmt.Errorf("failed to merge outConfig: %w", err)
		}
		req.OutConfig = merged
	}

	// Merge ValidationRules
	if req.ValidationRules != nil {
		merged, err := s.mergeConfig(column.ValidationRules, req.ValidationRules)
		if err != nil {
			return fmt.Errorf("failed to merge validationRules: %w", err)
		}
		req.ValidationRules = merged
	}

	return nil
}

// canonicalizeCreateColumnConfigs applies canonicalizeColumnConfigWrite to a create request.
func (s *service) canonicalizeCreateColumnConfigs(ctx context.Context, workspaceID string, req *requests.CreateColumnRequest) error {
	actionID := ""
	if req.ActionID != nil {
		actionID = *req.ActionID
	}
	return s.canonicalizeColumnConfigWrite(ctx, workspaceID, req.ColumnType, actionID,
		columnConfigRefs(&req.ProcessorConfig, &req.DerivedConfig, &req.DatasourceConfig, &req.OutConfig))
}

// mergeConfig merges request config into existing config
// Only deletes fields that are explicitly empty {}
func (s *service) mergeConfig(existingConfig interface{}, requestConfig map[string]interface{}) (map[string]interface{}, error) {
	// Parse existing config to map using parseJSONBToMap which handles double-encoded JSON
	var existingMap map[string]interface{}

	// A stored config with two keys for one field, or stored as a JSON string (which the
	// workflow ignores), is replaced by the request whole: merging would pick one of the two
	// keys, or turn the inert string into a config that runs.
	if existingConfig != nil && (columncfg.StoredConflict(existingConfig) != nil || columncfg.IsJSONString(existingConfig)) {
		existingConfig = nil
	}
	if existingConfig != nil {
		var err error
		existingMap, err = s.parseJSONBToMap(existingConfig)
		if err != nil {
			return nil, fmt.Errorf("failed to parse existing config: %w", err)
		}
		if existingMap == nil {
			existingMap = make(map[string]interface{})
		}
	} else {
		existingMap = make(map[string]interface{})
	}

	// Merge canonical into canonical, so a request cannot add a twin of a stored key.
	existingMap, _ = columncfg.CanonicalizeStored(existingMap)
	requestConfig, err := columncfg.Canonicalize(requestConfig)
	if err != nil {
		return nil, backendErrors.NewValidationError(err.Error(), nil)
	}

	// Merge request fields into existing map
	for key, value := range requestConfig {
		// Special handling for explicitly empty maps/objects
		if mapValue, ok := value.(map[string]interface{}); ok {
			if len(mapValue) == 0 {
				// Explicitly empty {} - delete the field
				delete(existingMap, key)
				continue
			}
		}

		// Set or update the field
		existingMap[key] = value
	}

	return existingMap, nil
}

// ====================================================================================
// COLUMN CREATE VALIDATION AND HELPERS
// ====================================================================================

// validateProcessorColumnLimit checks total column count and processor column limits against workspace entitlement.
func (s *service) validateProcessorColumnLimit(ctx context.Context, tableID string, workspaceID string, req *requests.CreateColumnRequest) error {
	maxTotalCols := 0
	maxProcCols := ProcessorColumnLimit
	if ent, err := s.getWorkspaceEntitlement(ctx, workspaceID); err == nil && ent != nil {
		if ent.IsSelfHost() {
			return nil
		}
		if ent.MaxColumnsPerTable != nil && *ent.MaxColumnsPerTable > 0 {
			maxTotalCols = *ent.MaxColumnsPerTable
		}
		if ent.MaxProcessorColumnsPerTable != nil && *ent.MaxProcessorColumnsPerTable > 0 {
			maxProcCols = *ent.MaxProcessorColumnsPerTable
		}
	}

	if maxTotalCols > 0 {
		existingCols, err := s.getTableColumnsForNaming(ctx, tableID, workspaceID)
		if err == nil && len(existingCols) >= maxTotalCols {
			return backendErrors.NewPlanLimitError(
				backendErrors.CodeLimitColumns,
				fmt.Sprintf("you can only have %d columns per table on your current plan", maxTotalCols),
				int64(maxTotalCols),
				int64(len(existingCols)),
			)
		}
	}

	// Only validate processor cap if the column type is processor
	if req.ColumnType != "processor" {
		return nil
	}

	// Query the database for the current count of processor columns
	processorCount, err := s.repo.CountColumnsByType(ctx, tableID, "processor")
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to count processor columns")
		return fmt.Errorf("failed to validate processor column limit: %w", err)
	}

	// Check if adding a new processor column would exceed the limit
	if processorCount >= maxProcCols {
		return backendErrors.NewPlanLimitError(
			backendErrors.CodeLimitColumns,
			fmt.Sprintf("you can only have %d processor columns per table on your current plan", maxProcCols),
			int64(maxProcCols),
			int64(processorCount),
		)
	}

	return nil
}

// validateColumnCreate validates the create request
func (s *service) validateColumnCreate(ctx context.Context, tableID string, workspaceID string, columnName *string, req *requests.CreateColumnRequest, allColumns []models.TableColumn) error {
	// Idempotent; CreateTableColumn has already done it, other callers may not have.
	if err := s.canonicalizeCreateColumnConfigs(ctx, workspaceID, req); err != nil {
		return err
	}
	// Cross-table references (object or JSON-string form) must stay in this workspace and workbook.
	if err := s.validateCrossTableRefsInConfigs(ctx, tableID, req.ProcessorConfig, req.DerivedConfig, req.DatasourceConfig, req.OutConfig); err != nil {
		return err
	}
	if err := s.validateColumnLinksBelongToTable(ctx, tableID, req.WaterfallGroupID, req.WebhookConfigID); err != nil {
		return err
	}

	// Validate displayName uniqueness using pre-fetched columns
	var existingDisplayName bool
	for _, col := range allColumns {
		if col.DisplayName == req.DisplayName {
			existingDisplayName = true
			break
		}
	}
	if existingDisplayName {
		// Auto-increment the displayName for all column types (static, action, AI, derived, etc.)
		req.DisplayName = s.generateUniqueDisplayNameFromColumns(req.DisplayName, allColumns)
		*columnName = s.generateUniqueColumnNameFromColumns(req.DisplayName, allColumns)
	}

	// Validate column type specific requirements
	switch req.ColumnType {
	case "static":
		// Static columns should NOT have an actionId
		if req.ActionID != nil && *req.ActionID != "" {
			return fmt.Errorf("static columns should not have an actionId")
		}
		// Static columns should not have complex configs initially
		if req.ProcessorConfig != nil {
			if inputMapping, ok := req.ProcessorConfig["input_mapping"]; ok && inputMapping != nil {
				s.logger.WithFields(ctx, map[string]interface{}{
					"columnType": "static",
				}).Warn("Static column has input_mapping, which is unusual")
			}
		}

	case "processor":
		// Check if this is a waterfall column creation
		if req.WaterfallTemplateID != nil {
			// Waterfall columns use a waterfall template instead of action/prompt
			// Validate the waterfall template exists
			template, err := s.repo.GetWaterfallTemplate(ctx, *req.WaterfallTemplateID)
			if err != nil {
				return fmt.Errorf("failed to fetch waterfall template: %w", err)
			}
			if template == nil {
				return fmt.Errorf("waterfall template with ID '%s' not found", *req.WaterfallTemplateID)
			}
			if err := s.checkWaterfallTemplateVisibility(ctx, template.ID, template.IsPublic, template.IsSystemTemplate, workspaceID); err != nil {
				return err
			}
			// Validate action sequence is not empty
			if len(template.ActionSequence) == 0 {
				return fmt.Errorf("waterfall template has empty action sequence")
			}
			// Waterfall validation complete - skip other processor validations
			break
		}

		// Processor columns MUST have either an actionId, promptId, promptConfig, http_endpoint, or function_id
		hasActionID := req.ActionID != nil && *req.ActionID != ""
		hasPromptID := req.PromptID != nil && *req.PromptID != ""
		hasPromptConfig := req.PromptConfig != nil
		hasHTTPEndpoint := req.ProcessorConfig != nil && req.ProcessorConfig["http_endpoint"] != nil
		hasFunctionID := false
		if req.ProcessorConfig != nil {
			if fnID, ok := req.ProcessorConfig["function_id"].(string); ok && strings.TrimSpace(fnID) != "" {
				hasFunctionID = true
			}
		}

		if !hasActionID && !hasPromptID && !hasPromptConfig && !hasHTTPEndpoint && !hasFunctionID {
			return fmt.Errorf("processor columns must have either an actionId, promptId, promptConfig, http_endpoint, or function_id")
		}

		if hasFunctionID {
			if err := s.validateProcessorFunctionOwnership(ctx, workspaceID, req.ProcessorConfig); err != nil {
				return err
			}
		} else if hasHTTPEndpoint {
			// HTTP endpoint processor validation
			if err := s.validateHTTPEndpointCreate(ctx, tableID, workspaceID, req); err != nil {
				return err
			}
		} else if hasPromptID || hasPromptConfig {
			// AI Column validation
			if err := s.validateAIColumnCreate(ctx, tableID, workspaceID, req); err != nil {
				return err
			}
		} else {
			// Traditional action-based processor validation
			if inputMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{}); !ok || inputMapping == nil {
				return backendErrors.NewFieldValidationError("input_mapping", "input_mapping must be an object")
			}
			outputMappingMap, ok := req.ProcessorConfig["output_mapping"].(map[string]interface{})
			if !ok || len(outputMappingMap) == 0 {
				return backendErrors.NewFieldValidationError("output_mapping", "Select at least one output")
			}

			// Validate that all values are booleans or well-formed cross-table references.
			// A cross-table reference must have both "tableInstanceId" and "columnId" as
			// non-empty strings; missing either would cause a silent write to the wrong row
			// or a lookup failure at execution time.
			hasSelectedOutput := false
			for key, val := range outputMappingMap {
				if selected, isBool := val.(bool); isBool {
					hasSelectedOutput = hasSelectedOutput || selected
					continue
				}
				if refMap, isMap := val.(map[string]interface{}); isMap {
					tableInstID, _ := refMap["tableInstanceId"].(string)
					colID, _ := refMap["columnId"].(string)
					if tableInstID == "" {
						return backendErrors.NewFieldValidationError("output_mapping."+key, fmt.Sprintf("output_mapping cross-table reference for key '%s' is missing 'tableInstanceId'", key))
					}
					if colID == "" {
						return backendErrors.NewFieldValidationError("output_mapping."+key, fmt.Sprintf("output_mapping cross-table reference for key '%s' is missing 'columnId'", key))
					}
					hasSelectedOutput = true
					continue
				}
				return backendErrors.NewFieldValidationError("output_mapping."+key, fmt.Sprintf("output_mapping value for key '%s' must be a boolean or cross-table reference {tableInstanceId, columnId}", key))
			}
			if !hasSelectedOutput {
				return backendErrors.NewFieldValidationError("output_mapping", "Select at least one output")
			}

			// Validate processor config against action schema
			if err := s.validateProcessorActionSchema(ctx, tableID, *req.ActionID, req.ProcessorConfig); err != nil {
				return err
			}
		}

	case "datasource":
		existingDatasourceCols, err := s.repo.GetAllTableColumns(ctx, tableID, "", &data.ColumnFilters{ColumnType: "datasource"})
		if err != nil {
			return fmt.Errorf("failed to check existing datasource columns: %w", err)
		}
		if len(existingDatasourceCols) > 0 {
			return fmt.Errorf("table already has a datasource column; only one datasource column is allowed per table")
		}

		// Datasource columns should have either actionId or webhook configuration
		// (We allow datasource without actionId if it's a webhook)
		if (req.ActionID == nil || *req.ActionID == "") && (req.WebhookConfigID == nil || *req.WebhookConfigID == "") {
			return fmt.Errorf("datasource columns must have either actionId or webhookConfigId")
		}

	case "derived":
		// Derived columns MUST have derivedConfig
		if req.DerivedConfig == nil {
			return fmt.Errorf("derived columns must have derivedConfig")
		}
		// Derived columns MUST have a non-empty formula in derivedConfig
		if formula, ok := req.DerivedConfig["formula"].(string); !ok || formula == "" {
			return fmt.Errorf("derived columns must have a non-empty formula in derivedConfig")
		}

	case "out":
		// Out columns should have outConfig (optional but recommended)
		if req.OutConfig == nil {
			s.logger.WithFields(ctx, map[string]interface{}{
				"columnType": "out",
			}).Info("Out column created without outConfig")
		}
	}

	// The new column ID is generated by the service and has no persisted links yet.
	if req.ParentColumnID != nil && *req.ParentColumnID != "" {
		if err := s.validateColumnParent(ctx, tableID, "", *req.ParentColumnID, false); err != nil {
			return err
		}
	}

	// Extract and validate all column references
	referencedColumns := make(map[string]bool)
	actionID := ""
	if req.ActionID != nil && *req.ActionID != "" {
		actionID = *req.ActionID
	}

	// Extract from all config types
	if req.ProcessorConfig != nil {
		var refs []string
		if actionID != "" {
			refs = s.extractColumnReferencesFromActionConfig(ctx, actionID, req.ProcessorConfig, true)
		} else {
			refs = s.extractColumnReferencesFromConfig(req.ProcessorConfig)
		}
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}
	if req.DerivedConfig != nil {
		refs := s.extractColumnReferencesFromConfig(req.DerivedConfig)
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}
	if req.DatasourceConfig != nil {
		var refs []string
		if actionID != "" {
			refs = s.extractColumnReferencesFromActionConfig(ctx, actionID, req.DatasourceConfig, false)
		} else {
			refs = s.extractColumnReferencesFromConfig(req.DatasourceConfig)
		}
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}
	if req.OutConfig != nil {
		var refs []string
		if actionID != "" {
			refs = s.extractColumnReferencesFromActionConfig(ctx, actionID, req.OutConfig, false)
		} else {
			refs = s.extractColumnReferencesFromConfig(req.OutConfig)
		}
		for _, ref := range refs {
			referencedColumns[ref] = true
		}
	}

	// Validate each referenced column exists in THIS TABLE and is not soft-deleted
	for colID := range referencedColumns {
		col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID)
		if err != nil || col == nil {
			return fmt.Errorf("referenced column '%s' does not exist in this table", colID)
		}
	}

	return nil
}

// validateProcessorActionSchema validates input/output mapping keys against action schema
// and ensures all referenced columns belong to the same table
func (s *service) validateProcessorActionSchema(ctx context.Context, tableID string, actionID string, processorConfig map[string]interface{}) error {
	s.logger.WithFields(ctx, map[string]interface{}{
		"actionID":        actionID,
		"tableID":         tableID,
		"processorConfig": processorConfig,
	}).Info("[SCHEMA_VALIDATION] Starting validateProcessorActionSchema")

	if processorConfig == nil {
		s.logger.WithContext(ctx).Info("[SCHEMA_VALIDATION] processorConfig is nil, skipping validation")
		return nil
	}

	// Fetch action from registry
	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("[SCHEMA_VALIDATION] Failed to fetch action from registry")
		return fmt.Errorf("failed to fetch action: %w", err)
	}
	if action == nil {
		s.logger.WithFields(ctx, map[string]interface{}{
			"actionID": actionID,
		}).Error("[SCHEMA_VALIDATION] Action not found in registry")
		return backendErrors.NewNotFoundError(fmt.Sprintf("Action %q was not found", actionID))
	}

	// Parse input parameter schema - handle array format
	var inputProperties map[string]interface{}
	if action.InputParameterSchema != nil {

		inputProperties, err = s.parseParameterSchema(action.InputParameterSchema)
		if err != nil {
			s.logger.WithError(ctx, err).Error("[SCHEMA_VALIDATION] Failed to parse action input parameter schema")
			return backendErrors.NewInternalError("The selected action has an invalid input schema. Contact support.", err)
		}

	} else {
		s.logger.WithContext(ctx).Warn("[SCHEMA_VALIDATION] Action has no InputParameterSchema")
	}

	// Parse output parameter schema - handle array format
	var outputProperties map[string]interface{}
	if action.OutputParameterSchema != nil {
		outputProperties, err = s.parseParameterSchema(action.OutputParameterSchema)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse action output parameter schema")
			return backendErrors.NewInternalError("The selected action has an invalid output schema. Contact support.", err)
		}
	}

	// Validate input_mapping keys
	if raw, supplied := processorConfig["input_mapping"]; supplied {
		inputMapping, ok := raw.(map[string]interface{})
		if !ok || inputMapping == nil {
			return backendErrors.NewFieldValidationError("input_mapping", "input_mapping must be an object")
		}
		directFields, _ := s.getDirectInputFieldsForAction(ctx, actionID)
		if err := s.validateUniqueInputMappingColumnReferences(ctx, tableID, inputMapping, directFields); err != nil {
			return err
		}
		// Extract keys for logging
		mappingKeys := make([]string, 0, len(inputMapping))
		for key := range inputMapping {
			mappingKeys = append(mappingKeys, key)
		}

		s.logger.WithFields(ctx, map[string]interface{}{
			"inputMapping": inputMapping,
			"mappingKeys":  mappingKeys,
		}).Info("[SCHEMA_VALIDATION] Found input_mapping in processorConfig")

		if inputProperties != nil {
			// Extract schema keys for logging
			schemaKeys := make([]string, 0, len(inputProperties))
			for key := range inputProperties {
				schemaKeys = append(schemaKeys, key)
			}

			// 1. Validate that all keys in input_mapping exist in schema (catches typos)
			s.logger.WithFields(ctx, map[string]interface{}{
				"providedKeys": mappingKeys,
				"schemaKeys":   schemaKeys,
			}).Info("[SCHEMA_VALIDATION] Validating input_mapping keys against schema")

			for key := range inputMapping {
				s.logger.WithFields(ctx, map[string]interface{}{
					"checkingKey": key,
					"schemaKeys":  schemaKeys,
				}).Info("[SCHEMA_VALIDATION] Checking if key exists in schema")

				if _, exists := inputProperties[key]; !exists {
					s.logger.WithFields(ctx, map[string]interface{}{
						"invalidKey": key,
						"schemaKeys": schemaKeys,
					}).Error("[SCHEMA_VALIDATION] Key does NOT exist in schema")
					return backendErrors.NewFieldValidationError("input_mapping."+key, fmt.Sprintf("input_mapping key '%s' does not exist in action's input parameter schema (possible typo?)", key))
				}

				s.logger.WithFields(ctx, map[string]interface{}{
					"validKey": key,
				}).Info("[SCHEMA_VALIDATION] Key exists in schema ✓")
			}

			// 2. Validate that ALL required (non-optional) parameters from schema are present in input_mapping
			s.logger.WithFields(ctx, map[string]interface{}{
				"schemaKeys":   schemaKeys,
				"providedKeys": mappingKeys,
			}).Info("[SCHEMA_VALIDATION] Validating all required parameters are present")

			// Build optional fields map during validation for efficient cleanup
			optionalFields := make(map[string]bool)

			// Build map of fields that carry direct values (input_type: "direct",
			// select and dynamic_select) rather than column references
			selectDirectFields := make(map[string]bool)
			placeholderDirectFields := make(map[string]bool)
			for schemaKey, schemaValue := range inputProperties {
				if schemaMap, ok := schemaValue.(map[string]interface{}); ok {
					if models.IsDirectValueInputParam(schemaMap) {
						selectDirectFields[schemaKey] = true
						if isPlaceholderDirectParam(schemaMap) {
							placeholderDirectFields[schemaKey] = true
						}
					}
				}
			}

			for schemaKey, schemaValue := range inputProperties {
				// Track optional fields
				if schemaMap, ok := schemaValue.(map[string]interface{}); ok {
					if optional, ok := schemaMap["optional"].(bool); ok && optional {
						optionalFields[schemaKey] = true
					}
				}

				// Check if key exists and has a non-empty value
				value, exists := inputMapping[schemaKey]
				isEmpty := !exists || value == nil
				if strValue, ok := value.(string); ok && strings.TrimSpace(strValue) == "" {
					isEmpty = true
				}

				if isEmpty {
					// Parameter is missing or empty from input_mapping - check if it's optional
					if optionalFields[schemaKey] {
						// Optional parameter, it's OK to be missing or empty
						// Set to nil if key exists (for cleanup)
						if exists {
							inputMapping[schemaKey] = nil
						}
						s.logger.WithFields(ctx, map[string]interface{}{
							"schemaKey": schemaKey,
							"optional":  true,
						}).Debug("[SCHEMA_VALIDATION] Optional parameter missing/empty from input_mapping (allowed)")
						continue
					}
					// Required parameter is missing or empty
					s.logger.WithFields(ctx, map[string]interface{}{
						"missingKey": schemaKey,
						"schemaKeys": schemaKeys,
					}).Error("[SCHEMA_VALIDATION] Required parameter is missing or empty in input_mapping")
					return backendErrors.NewFieldValidationError("input_mapping."+schemaKey, fmt.Sprintf("required input parameter '%s' is missing or empty in input_mapping", schemaKey))
				}

				schemaMap, _ := schemaValue.(map[string]interface{})
				if !validActionInputMappingValue(schemaMap, value) {
					return backendErrors.NewFieldValidationError("input_mapping."+schemaKey, fmt.Sprintf("Input %q has an invalid value for the selected action", schemaKey))
				}

				// 3. Validate that the value (column ID) is not empty (double-check for safety)
				if strValue, ok := value.(string); ok {
					if strValue == "" {
						s.logger.WithFields(ctx, map[string]interface{}{
							"schemaKey": schemaKey,
						}).Error("[SCHEMA_VALIDATION] input_mapping value is empty")
						return backendErrors.NewFieldValidationError("input_mapping."+schemaKey, fmt.Sprintf("input_mapping value for '%s' cannot be empty", schemaKey))
					}

					// 4. Validate that the column ID exists and belongs to the same table
					// Skip column ID validation for select/dynamic_select fields (they use direct values)
					if selectDirectFields[schemaKey] {
						s.logger.WithFields(ctx, map[string]interface{}{
							"schemaKey": schemaKey,
							"value":     strValue,
						}).Debug("[SCHEMA_VALIDATION] Skipping column ID validation for direct-value field")
						// Free-text direct values may embed {{columnUUID}} placeholders; those columns must exist.
						if placeholderDirectFields[schemaKey] && strings.Contains(strValue, "{{") {
							if bad, ok := nonCanonicalDirectPlaceholder(strValue); ok {
								return backendErrors.NewFieldValidationError("input_mapping."+schemaKey, fmt.Sprintf("placeholder \"{{%s}}\" in input \"%s\" must use the column id in lowercase form", bad, schemaKey))
							}
							for _, colID := range directPlaceholderColumnIDs(strValue) {
								col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID)
								if err != nil && backendErrors.Transform(err).StatusCode != http.StatusNotFound {
									return fmt.Errorf("failed to check mapped input column: %w", err)
								}
								if col == nil {
									return backendErrors.NewFieldValidationError("input_mapping."+schemaKey, fmt.Sprintf("input_mapping value for '%s' references column '%s' that does not exist in this table", schemaKey, colID))
								}
							}
						}
					} else {
						ids := s.extractColumnIDsFromString(strValue)
						s.logger.WithFields(ctx, map[string]interface{}{
							"schemaKey":    schemaKey,
							"value":        strValue,
							"extractedIDs": ids,
							"tableID":      tableID,
						}).Debug("[SCHEMA_VALIDATION] Validating column IDs exist in table")

						for _, colID := range ids {
							col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID)
							if err != nil && backendErrors.Transform(err).StatusCode != http.StatusNotFound {
								return fmt.Errorf("failed to check mapped input column: %w", err)
							}
							if col == nil {
								s.logger.WithFields(ctx, map[string]interface{}{
									"schemaKey": schemaKey,
									"columnID":  colID,
									"tableID":   tableID,
									"error":     err,
								}).Error("[SCHEMA_VALIDATION] Column ID does not exist in this table")
								return backendErrors.NewFieldValidationError("input_mapping."+schemaKey, fmt.Sprintf("input_mapping value for '%s' references column '%s' that does not exist in this table", schemaKey, colID))
							}
							s.logger.WithFields(ctx, map[string]interface{}{
								"schemaKey": schemaKey,
								"columnID":  colID,
								"tableID":   tableID,
							}).Debug("[SCHEMA_VALIDATION] Column ID exists in table ✓")
						}
					}
				}

				// Log for debugging
				s.logger.WithFields(ctx, map[string]interface{}{
					"schemaKey":   schemaKey,
					"schemaValue": schemaValue,
					"mappedValue": inputMapping[schemaKey],
				}).Debug("[SCHEMA_VALIDATION] Validated input_mapping parameter ✓")
			}

			// Update processorConfig with cleaned input_mapping
			processorConfig["input_mapping"] = inputMapping
		} else {
			s.logger.Warn(ctx, "[SCHEMA_VALIDATION] inputProperties is nil, skipping validation")
		}
	} else {
		s.logger.Warn(ctx, "[SCHEMA_VALIDATION] No input_mapping found in processorConfig")
	}

	// Validate output_mapping keys
	if raw, supplied := processorConfig["output_mapping"]; supplied {
		outputMapping, ok := raw.(map[string]interface{})
		if !ok || len(outputMapping) == 0 {
			return backendErrors.NewFieldValidationError("output_mapping", "Select at least one output")
		}
		for key, value := range outputMapping {
			switch v := value.(type) {
			case bool, string:
				// Update planning verifies any submitted child column IDs.
			case map[string]interface{}:
				tableID, _ := v["tableInstanceId"].(string)
				columnID, _ := v["columnId"].(string)
				if tableID == "" || columnID == "" {
					return backendErrors.NewFieldValidationError("output_mapping."+key, fmt.Sprintf("Output %q requires a target table and column", key))
				}
			default:
				return backendErrors.NewFieldValidationError("output_mapping."+key, fmt.Sprintf("Output %q has an invalid mapping", key))
			}
		}
		if outputProperties != nil {
			for key := range outputMapping {
				if _, exists := outputProperties[key]; !exists {
					return backendErrors.NewFieldValidationError("output_mapping."+key, fmt.Sprintf("output_mapping key '%s' does not exist in action's output parameter schema", key))
				}
			}
		}
	}

	return nil
}

// Strings may carry a literal, a column ID or a template, depending on the schema.
func validActionInputMappingValue(schema map[string]interface{}, value interface{}) bool {
	kind, _ := schema["type"].(string)
	switch v := value.(type) {
	case string:
		return true
	case map[string]interface{}:
		col, _, crossTable := resolveInputMappingReference(v)
		return (crossTable && col != "") || kind == "object" || kind == "filter" || kind == "json"
	case []interface{}:
		return kind == "array" || kind == "filter" || kind == "json"
	case bool:
		return kind == "boolean" || kind == "select" || kind == "dynamic_select"
	case float64, int, int64, json.Number:
		return kind == "number" || kind == "integer" || kind == "select" || kind == "dynamic_select"
	default:
		return false
	}
}

// parseParameterSchema parses action parameter schema from array format to map
// Schema format: [{"name": "linkedin_url", "type": "text", "optional": false}]
// Handles both direct JSON and double-encoded JSON strings
func (s *service) parseParameterSchema(schemaBytes []byte) (map[string]interface{}, error) {
	// Try to unmarshal as array first (expected format)
	var schemaArray []map[string]interface{}
	if err := json.Unmarshal(schemaBytes, &schemaArray); err == nil {
		// Later definitions for a name take precedence in existing catalog schemas.
		result := make(map[string]interface{})
		for _, item := range schemaArray {
			name, _ := item["name"].(string)
			if name == "" {
				return nil, fmt.Errorf("invalid parameter name %q", name)
			}
			result[name] = item
		}
		return result, nil
	}

	// Try double-encoded JSON string (common with JSONB storage)
	var schemaString string
	if err := json.Unmarshal(schemaBytes, &schemaString); err == nil {
		// Now try to unmarshal the string as an array
		if err2 := json.Unmarshal([]byte(schemaString), &schemaArray); err2 == nil {
			// Later definitions for a name take precedence in existing catalog schemas.
			result := make(map[string]interface{})
			for _, item := range schemaArray {
				name, _ := item["name"].(string)
				if name == "" {
					return nil, fmt.Errorf("invalid parameter name %q", name)
				}
				result[name] = item
			}
			return result, nil
		}
	}

	// Fallback: try JSON Schema format with "properties"
	var schemaObj map[string]interface{}
	if err := json.Unmarshal(schemaBytes, &schemaObj); err != nil {
		return nil, fmt.Errorf("failed to unmarshal schema: %w", err)
	}

	if props, ok := schemaObj["properties"].(map[string]interface{}); ok {
		return props, nil
	}

	return schemaObj, nil
}

// defaultRunSettings returns the default run_settings map with the given auto_trigger value.
func defaultRunSettings(autoTrigger bool) map[string]interface{} {
	return map[string]interface{}{
		"depends_on":      []interface{}{},
		"trigger_columns": []interface{}{},
		"auto_trigger":    autoTrigger,
		"run_conditions":  nil,
	}
}

// ensureRunSettingsInConfigs ensures run_settings exists in configs
func (s *service) ensureRunSettingsInConfigs(req *requests.CreateColumnRequest) {
	ensureInConfig := func(config map[string]interface{}) {
		if _, exists := config["run_settings"]; !exists {
			config["run_settings"] = defaultRunSettings(false)
		}
	}

	// Only the config of the column's type carries run_settings (the one the workflow
	// reads); an unknown type keeps the old behavior.
	typeField := columncfg.ConfigFieldForColumnType(req.ColumnType)
	if req.ProcessorConfig != nil && (typeField == "" || typeField == "processorConfig") {
		ensureInConfig(req.ProcessorConfig)
	}
	if req.DerivedConfig != nil && (typeField == "" || typeField == "derivedConfig") {
		ensureInConfig(req.DerivedConfig)
	}
	if req.DatasourceConfig != nil && (typeField == "" || typeField == "datasourceConfig") {
		ensureInConfig(req.DatasourceConfig)
	}
	if req.OutConfig != nil && (typeField == "" || typeField == "outConfig") {
		ensureInConfig(req.OutConfig)
	}
}

// handlePostColumnCreate handles post-creation updates (trigger_columns management)
func (s *service) handlePostColumnCreate(ctx context.Context, tableID string, newColumnID string, req *requests.CreateColumnRequest, autoUpdate bool) error {
	// If autoUpdate is false, don't traverse or modify referenced columns at all
	if !autoUpdate {
		s.logger.WithFields(ctx, map[string]interface{}{
			"newColumnId": newColumnID,
			"autoUpdate":  false,
		}).Info("Skipping post-column create updates (autoUpdate is false)")
		return nil
	}

	// Extract dependencies from the new column's configs
	dependencies := s.extractDependenciesFromCreateRequest(req)

	s.logger.WithFields(ctx, map[string]interface{}{
		"newColumnId":  newColumnID,
		"dependencies": dependencies,
		"autoUpdate":   autoUpdate,
	}).Info("Handling post-column create updates")

	// For each dependency:
	// 1. Ensure the dependency has the appropriate config with run_settings based on its type
	// 2. Add this new column to its trigger_columns
	for _, depID := range dependencies {
		// Ensure the referenced column has appropriate config with run_settings
		if err := s.ensureProcessorConfigOnStaticColumn(ctx, tableID, depID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to ensure config on referenced column")
			continue
		}

		// Add to trigger_columns (autoUpdate is true at this point)
		if err := s.addToTriggerColumns(ctx, tableID, depID, newColumnID); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to add to trigger_columns")
		}
	}

	return nil
}

// extractColumnIDsFromString extracts column IDs from a string value
// Handles both formats:
// 1. Plain UUID: "019b0c5a-8f17-7b37-873a-972c5ce71834"
// 2. Template format: "{{019b0c5a-8f17-7b37-873a-972c5ce71834}}"
func (s *service) extractColumnIDsFromString(valueStr string) []string {
	ids := []string{}

	// First try to extract from {{columnId}} or {{columnId?}} patterns
	matches := templateColumnRefRegex.FindAllStringSubmatch(valueStr, -1)
	for _, match := range matches {
		if len(match) > 1 {
			ids = append(ids, strings.TrimSuffix(match[1], "?"))
		}
	}

	// If no template patterns found, check if the entire value is a plain UUID
	if len(matches) == 0 && uuidExactRegex.MatchString(valueStr) {
		ids = append(ids, valueStr)
	}

	return ids
}

// extractUUIDsFromAIPrompt extracts all UUIDs from AI column user prompt
// Supports format: {{uuid}} where uuid is a standard UUID v4 format
// Returns deduplicated list of UUIDs in order of first appearance
func (s *service) extractUUIDsFromAIPrompt(userPrompt string) []string {
	if userPrompt == "" {
		return []string{}
	}

	// Pattern: {{uuid}} or {{uuid?}} — matches the standard 8-4-4-4-12 hex shape.
	// Does not validate v4 version/variant bits; any UUID version passes.
	uuidPattern := regexp.MustCompile(
		`\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\??\}\}`,
	)

	matches := uuidPattern.FindAllStringSubmatch(userPrompt, -1)
	ids := []string{}
	idSet := make(map[string]bool)

	// Deduplicate UUIDs while preserving order
	for _, match := range matches {
		if len(match) > 1 {
			uuid := match[1]
			if !idSet[uuid] {
				ids = append(ids, uuid)
				idSet[uuid] = true
			}
		}
	}

	return ids
}

// substituteUUIDsWithColumnKeys replaces UUIDs in the prompt with their corresponding column keys
// Handles both direct string values and ColumnMappingEntry structs in the columnMapping
// Returns the prompt with all {{uuid}} patterns replaced with {{column_key}}
func (s *service) substituteUUIDsWithColumnKeys(
	ctx context.Context,
	prompt string,
	columnMapping map[string]interface{},
) string {
	if prompt == "" {
		return prompt
	}

	// Extract all UUIDs from the prompt
	uuids := s.extractUUIDsFromAIPrompt(prompt)
	if len(uuids) == 0 {
		return prompt
	}

	result := prompt
	for _, uuid := range uuids {
		// Look up the column key in columnMapping
		if mappingValue, exists := columnMapping[uuid]; exists {
			var columnKey string

			// Handle both string and ColumnMappingEntry formats
			switch v := mappingValue.(type) {
			case string:
				columnKey = v
			case map[string]interface{}:
				// ColumnMappingEntry struct as map
				if key, ok := v["key"].(string); ok {
					columnKey = key
				}
			}

			// Replace {{uuid}} and {{uuid?}} with {{columnKey}} and {{columnKey?}} in the prompt
			if columnKey != "" {
				result = strings.ReplaceAll(result, "{{"+uuid+"}}", "{{"+columnKey+"}}")
				result = strings.ReplaceAll(result, "{{"+uuid+"?}}", "{{"+columnKey+"?}}")

				s.logger.WithFields(ctx, map[string]interface{}{
					"uuid":      uuid,
					"columnKey": columnKey,
				}).Debug("Substituted UUID with column key in prompt")
			}
		}
	}

	return result
}

// validateAIPromptDependencies validates that all extracted prompt UUIDs exist in the table's column mapping
// Returns error if any UUID is not found, preventing creation of invalid dependencies
func (s *service) validateAIPromptDependencies(
	ctx context.Context,
	tableID string,
	workspaceID string,
	extractedUUIDs []string,
	table *models.TableInstance,
) error {
	// If no dependencies extracted, validation passes
	if len(extractedUUIDs) == 0 {
		return nil
	}

	// Find any missing UUIDs (ColumnMapping is already map[string]interface{})
	var missingUUIDs []string
	for _, uuid := range extractedUUIDs {
		if _, exists := table.ColumnMapping[uuid]; !exists {
			missingUUIDs = append(missingUUIDs, uuid)
		}
	}

	// Return error if any UUIDs missing
	if len(missingUUIDs) > 0 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"missingUUIDs":    missingUUIDs,
			"totalReferenced": len(extractedUUIDs),
			"tableID":         tableID,
			"workspaceID":     workspaceID,
		}).Error("AI column prompt references non-existent columns")

		return fmt.Errorf(
			"prompt references non-existent columns: %v",
			missingUUIDs,
		)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"validatedUUIDs": extractedUUIDs,
		"count":          len(extractedUUIDs),
		"tableID":        tableID,
	}).Info("AI column prompt dependencies validated successfully")

	return nil
}

// swapValueMappingInPrompt replaces {{placeholder}} with column UUIDs from valueMapping
// Used for source:system prompts where {{variable_name}} → column UUID
// Example: {{company_name}} → 019cdb97-6380-7b9a-8d62-7ab2ce96b5c6
func (s *service) swapValueMappingInPrompt(
	ctx context.Context,
	prompt string,
	valueMapping map[string]interface{},
) string {
	if prompt == "" || len(valueMapping) == 0 {
		return prompt
	}

	result := prompt
	for varName, val := range valueMapping {
		columnUUID := ""
		// Handle both string and other types (though should be string)
		if str, ok := val.(string); ok {
			columnUUID = str
		}

		if columnUUID == "" {
			continue
		}

		// Replace {{varName}} and {{varName?}} with column UUID, preserving the optional marker
		result = strings.ReplaceAll(result, "{{"+varName+"}}", "{{"+columnUUID+"}}")
		result = strings.ReplaceAll(result, "{{"+varName+"?}}", "{{"+columnUUID+"?}}")

		s.logger.WithFields(ctx, map[string]interface{}{
			"variable": varName,
			"columnID": columnUUID,
		}).Debug("Swapped placeholder with column UUID in source:system prompt")
	}

	return result
}

// swapUUIDsInPrompt swaps old UUIDs with new UUIDs in the prompt text
// Used when input_mapping values change from one column to another
// Example: {{019cdb97-old-uuid}} → {{019cdb97-new-uuid}}
func (s *service) swapUUIDsInPrompt(
	ctx context.Context,
	prompt string,
	oldToNewUUIDMap map[string]string,
) string {
	if prompt == "" || len(oldToNewUUIDMap) == 0 {
		return prompt
	}

	result := prompt
	for oldUUID, newUUID := range oldToNewUUIDMap {
		if oldUUID == "" || newUUID == "" {
			continue
		}

		// Replace {{oldUUID}} with {{newUUID}}
		oldPattern := "{{" + oldUUID + "}}"
		newPattern := "{{" + newUUID + "}}"
		result = strings.ReplaceAll(result, oldPattern, newPattern)

		s.logger.WithFields(ctx, map[string]interface{}{
			"oldUUID": oldUUID,
			"newUUID": newUUID,
		}).Debug("Swapped UUID in prompt during input_mapping update")
	}

	return result
}

// extractDependenciesFromCreateRequest extracts all dependencies from create request
func (s *service) extractDependenciesFromCreateRequest(req *requests.CreateColumnRequest) []string {
	deps := []string{}

	// Extract from ProcessorConfig
	if req.ProcessorConfig != nil {
		if runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}

		// Also extract from input_mapping
		if inputMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{}); ok {
			for _, value := range inputMapping {
				if valueStr, ok := value.(string); ok {
					ids := s.extractColumnIDsFromString(valueStr)
					deps = append(deps, ids...)
				}
			}
		}

		// Also extract from http_endpoint config
		if httpEndpoint, ok := req.ProcessorConfig["http_endpoint"].(map[string]interface{}); ok {
			httpColumnIDs := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)
			deps = append(deps, httpColumnIDs...)
		}
	}

	// Extract from DerivedConfig
	if req.DerivedConfig != nil {
		if runSettings, ok := req.DerivedConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}

		// Extract from formula
		if formula, ok := req.DerivedConfig["formula"].(string); ok {
			re := regexp.MustCompile(`\{\{([^{}]+)\}\}`)
			matches := re.FindAllStringSubmatch(formula, -1)
			for _, match := range matches {
				if len(match) > 1 {
					deps = append(deps, match[1])
				}
			}
		}
	}

	// Extract from DatasourceConfig
	if req.DatasourceConfig != nil {
		if runSettings, ok := req.DatasourceConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}
	}

	// Extract from OutConfig
	if req.OutConfig != nil {
		if runSettings, ok := req.OutConfig["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}
	}

	// Deduplicate
	seen := make(map[string]bool)
	uniqueDeps := []string{}
	for _, dep := range deps {
		if !seen[dep] {
			seen[dep] = true
			uniqueDeps = append(uniqueDeps, dep)
		}
	}

	return uniqueDeps
}

// ensureProcessorConfigOnStaticColumn ensures a column has the appropriate config with run_settings based on its type
// The column must be a live column of tableID (see addToTriggerColumns).
func (s *service) ensureProcessorConfigOnStaticColumn(ctx context.Context, tableID string, columnID string) error {
	column, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, columnID)
	if err != nil {
		return fmt.Errorf("failed to get column: %w", err)
	}

	// Determine which config field to use based on column type
	var configField string
	var hasConfig bool

	switch column.ColumnType {
	case "static", "processor":
		configField = "processorConfig"
		hasConfig = column.ProcessorConfig != nil
	case "derived":
		configField = "derivedConfig"
		hasConfig = column.DerivedConfig != nil
	case "datasource":
		configField = "datasourceConfig"
		hasConfig = column.DatasourceConfig != nil
	case "out":
		configField = "outConfig"
		hasConfig = column.OutConfig != nil
	default:
		// Unknown column type, skip
		return nil
	}

	// If column already has the appropriate config, check if it has run_settings
	if hasConfig {
		// Parse the config to check for run_settings
		var existingConfig map[string]interface{}
		switch configField {
		case "processorConfig":
			existingConfig, _ = s.parseJSONBToMap(column.ProcessorConfig)
		case "derivedConfig":
			existingConfig, _ = s.parseJSONBToMap(column.DerivedConfig)
		case "datasourceConfig":
			existingConfig, _ = s.parseJSONBToMap(column.DatasourceConfig)
		case "outConfig":
			existingConfig, _ = s.parseJSONBToMap(column.OutConfig)
		}

		// If run_settings doesn't exist, add it
		if existingConfig != nil {
			if _, hasRunSettings := existingConfig["run_settings"]; !hasRunSettings {
				existingConfig["run_settings"] = map[string]interface{}{
					"depends_on":      []interface{}{},
					"trigger_columns": []interface{}{},
					"auto_trigger":    false,
					"run_conditions":  nil,
				}

				updates := map[string]interface{}{
					configField: existingConfig,
				}

				if err := s.repo.UpdateTableColumn(ctx, columnID, updates); err != nil {
					return fmt.Errorf("failed to update column with run_settings: %w", err)
				}

				s.logger.WithFields(ctx, map[string]interface{}{
					"columnId":    columnID,
					"columnType":  column.ColumnType,
					"configField": configField,
				}).Info("Added run_settings to existing config")
			}
		}
		return nil
	}

	// Column doesn't have config yet, create it with run_settings
	newConfig := map[string]interface{}{
		"run_settings": map[string]interface{}{
			"depends_on":      []interface{}{},
			"trigger_columns": []interface{}{},
			"auto_trigger":    false,
			"run_conditions":  nil,
		},
	}

	updates := map[string]interface{}{
		configField: newConfig,
	}

	if err := s.repo.UpdateTableColumn(ctx, columnID, updates); err != nil {
		return fmt.Errorf("failed to update column with config: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"columnId":    columnID,
		"columnType":  column.ColumnType,
		"configField": configField,
	}).Info("Added config with run_settings to column")

	return nil
}

// syncInputMappingWithDependsOn ensures all columns in input_mapping are also in depends_on
func (s *service) syncInputMappingWithDependsOn(ctx context.Context, req *requests.CreateColumnRequest) {

	// Extract column IDs from input_mapping
	inputMappingColumnIDs := s.extractColumnIDsFromInputMapping(ctx, req)

	s.logger.WithFields(ctx, map[string]interface{}{
		"extractedColumnIDs": inputMappingColumnIDs,
		"displayName":        req.DisplayName,
	}).Info("[SYNC] Extracted column IDs from input_mapping")

	// For derived columns, also extract column IDs from formula
	var formulaColumnIDs []interface{}
	if req.DerivedConfig != nil {
		if formula, ok := req.DerivedConfig["formula"].(string); ok && formula != "" {
			ids := s.extractColumnIDsFromString(formula)
			for _, id := range ids {
				formulaColumnIDs = append(formulaColumnIDs, id)
			}
			s.logger.WithFields(ctx, map[string]interface{}{
				"formula":            formula,
				"extractedColumnIDs": formulaColumnIDs,
			}).Info("[SYNC] Extracted column IDs from derived formula")
		}
	}

	// Combine all extracted column IDs
	allColumnIDs := inputMappingColumnIDs
	if len(formulaColumnIDs) > 0 {
		// Merge formula IDs with input_mapping IDs (avoiding duplicates)
		idSet := make(map[string]bool)
		for _, id := range inputMappingColumnIDs {
			if idStr, ok := id.(string); ok {
				idSet[idStr] = true
			}
		}
		for _, id := range formulaColumnIDs {
			if idStr, ok := id.(string); ok {
				if !idSet[idStr] {
					allColumnIDs = append(allColumnIDs, id)
					idSet[idStr] = true
				}
			}
		}
	}

	// Check ProcessorConfig.
	// Important: do NOT short-circuit when allColumnIDs is empty — HTTP endpoint columns
	// may have column refs only in headers/query_params/path_params with no input_mapping.
	if req.ProcessorConfig != nil {
		s.logger.WithFields(ctx, map[string]interface{}{}).Info("[SYNC] ProcessorConfig exists")
		if runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{}); ok {
			s.logger.WithFields(ctx, map[string]interface{}{
				"runSettings": runSettings,
			}).Info("[SYNC] RunSettings found - adding missing dependencies")
			s.addMissingDependencies(runSettings, allColumnIDs)
			s.logger.WithFields(ctx, map[string]interface{}{
				"updatedDependsOn": runSettings["depends_on"],
			}).Info("[SYNC] After addMissingDependencies")
		} else if len(allColumnIDs) > 0 {
			// Only create run_settings when there are actual dependencies to record
			s.logger.WithFields(ctx, map[string]interface{}{}).Info("[SYNC] RunSettings not found - creating new")
			req.ProcessorConfig["run_settings"] = map[string]interface{}{
				"depends_on":      allColumnIDs,
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			}
		}
	}

	// Check DerivedConfig - use formula IDs if available, otherwise use input_mapping IDs
	if req.DerivedConfig != nil {
		columnsToUse := allColumnIDs
		if len(formulaColumnIDs) > 0 {
			columnsToUse = formulaColumnIDs // For derived columns, prioritize formula IDs
		}

		if runSettings, ok := req.DerivedConfig["run_settings"].(map[string]interface{}); ok {
			s.logger.WithFields(ctx, map[string]interface{}{
				"runSettings":  runSettings,
				"columnsToAdd": columnsToUse,
			}).Info("[SYNC] DerivedConfig: Adding missing dependencies")
			s.addMissingDependencies(runSettings, columnsToUse)
		} else if len(columnsToUse) > 0 {
			// Create run_settings if it doesn't exist and we have column IDs
			s.logger.WithFields(ctx, map[string]interface{}{
				"columnsToAdd": columnsToUse,
			}).Info("[SYNC] DerivedConfig: Creating new run_settings")
			req.DerivedConfig["run_settings"] = map[string]interface{}{
				"depends_on":      columnsToUse,
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			}
		}
	}

	// Check DatasourceConfig
	if req.DatasourceConfig != nil {
		if runSettings, ok := req.DatasourceConfig["run_settings"].(map[string]interface{}); ok {
			s.addMissingDependencies(runSettings, allColumnIDs)
		} else if len(allColumnIDs) > 0 {
			req.DatasourceConfig["run_settings"] = map[string]interface{}{
				"depends_on":      allColumnIDs,
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			}
		}
	}

	// Check OutConfig
	if req.OutConfig != nil {
		if runSettings, ok := req.OutConfig["run_settings"].(map[string]interface{}); ok {
			s.addMissingDependencies(runSettings, allColumnIDs)
		} else if len(allColumnIDs) > 0 {
			req.OutConfig["run_settings"] = map[string]interface{}{
				"depends_on":      allColumnIDs,
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			}
		}
	}
}

// extractColumnIDsFromInputMapping extracts column IDs from input_mapping in all configs
// Handles both formats:
// 1. Plain UUID: "019b0c5a-8f17-7b37-873a-972c5ce71834"
// 2. Template format: "{{019b0c5a-8f17-7b37-873a-972c5ce71834}}"
func (s *service) extractColumnIDsFromInputMapping(ctx context.Context, req *requests.CreateColumnRequest) []interface{} {
	columnIDs := make(map[string]bool)
	var processorDirectFields map[string]bool
	var datasourceDirectFields map[string]bool
	var outDirectFields map[string]bool
	var processorPlaceholderFields map[string]bool
	if req.ActionID != nil && *req.ActionID != "" {
		directFields, placeholderFields := s.getDirectInputFieldsForAction(ctx, *req.ActionID)
		switch req.ColumnType {
		case "processor":
			processorDirectFields = directFields
			processorPlaceholderFields = placeholderFields
		case "datasource":
			datasourceDirectFields = directFields
		case "out":
			outDirectFields = directFields
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"hasProcessorConfig":  req.ProcessorConfig != nil,
		"hasDerivedConfig":    req.DerivedConfig != nil,
		"hasDatasourceConfig": req.DatasourceConfig != nil,
		"hasOutConfig":        req.OutConfig != nil,
	}).Info("[EXTRACT] Starting extraction from input_mapping")

	// Extract from ProcessorConfig input_mapping
	if req.ProcessorConfig != nil {
		if inputMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{}); ok {
			s.logger.WithFields(ctx, map[string]interface{}{
				"inputMapping": inputMapping,
			}).Info("[EXTRACT] Found ProcessorConfig input_mapping")
			for key, value := range inputMapping {
				if processorDirectFields[key] {
					if valueStr, ok := value.(string); ok && processorPlaceholderFields[key] {
						for _, id := range directPlaceholderColumnIDs(valueStr) {
							columnIDs[id] = true
						}
					}
					continue
				}
				if valueStr, ok := value.(string); ok {
					s.logger.WithFields(ctx, map[string]interface{}{
						"key":      key,
						"valueStr": valueStr,
					}).Info("[EXTRACT] Processing input_mapping value")
					ids := s.extractColumnIDsFromString(valueStr)
					s.logger.WithFields(ctx, map[string]interface{}{
						"extractedIds": ids,
					}).Info("[EXTRACT] Extracted IDs from string")
					for _, id := range ids {
						columnIDs[id] = true
					}
				}
			}
		} else {
			s.logger.WithFields(ctx, map[string]interface{}{}).Info("[EXTRACT] ProcessorConfig has no input_mapping")
		}

		// Extract from http_endpoint config (URL, headers, body may contain {{column_id}} references)
		if httpEndpoint, ok := req.ProcessorConfig["http_endpoint"].(map[string]interface{}); ok {
			httpColumnIDs := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)
			for _, id := range httpColumnIDs {
				columnIDs[id] = true
			}
		}
	}

	// Extract from DerivedConfig input_mapping (if any)
	if req.DerivedConfig != nil {
		if inputMapping, ok := req.DerivedConfig["input_mapping"].(map[string]interface{}); ok {
			for _, value := range inputMapping {
				if valueStr, ok := value.(string); ok {
					ids := s.extractColumnIDsFromString(valueStr)
					for _, id := range ids {
						columnIDs[id] = true
					}
				}
			}
		}
	}

	// Extract from DatasourceConfig input_mapping
	if req.DatasourceConfig != nil {
		if inputMapping, ok := req.DatasourceConfig["input_mapping"].(map[string]interface{}); ok {
			for key, value := range inputMapping {
				if datasourceDirectFields != nil && datasourceDirectFields[key] {
					continue
				}
				if valueStr, ok := value.(string); ok {
					ids := s.extractColumnIDsFromString(valueStr)
					for _, id := range ids {
						columnIDs[id] = true
					}
				}
			}
		}
	}

	// Extract from OutConfig input_mapping and write_to_table.columnMappings
	if req.OutConfig != nil {
		if inputMapping, ok := req.OutConfig["input_mapping"].(map[string]interface{}); ok {
			for key, value := range inputMapping {
				if outDirectFields != nil && outDirectFields[key] {
					continue
				}
				if valueStr, ok := value.(string); ok {
					ids := s.extractColumnIDsFromString(valueStr)
					for _, id := range ids {
						columnIDs[id] = true
					}
				}
			}
		}
		if wtt, ok := req.OutConfig["write_to_table"].(map[string]interface{}); ok {
			if mappings, ok := wtt["columnMappings"].(map[string]interface{}); ok {
				for _, value := range mappings {
					if valueStr, ok := value.(string); ok {
						for _, id := range s.extractColumnIDsFromString(valueStr) {
							columnIDs[id] = true
						}
					}
				}
			}
		}
	}

	// Extract from run_settings.run_conditions
	if runSettings, ok := req.ProcessorConfig["run_settings"].(map[string]interface{}); ok {
		if runConditions, ok := runSettings["run_conditions"].(map[string]interface{}); ok {
			ids := s.extractColumnIDsFromRunConditionsFilter(runConditions)
			for _, id := range ids {
				columnIDs[id] = true
			}
		}
	}

	// Convert to array
	result := make([]interface{}, 0, len(columnIDs))
	for colID := range columnIDs {
		result = append(result, colID)
	}

	return result
}

// addMissingDependencies adds input_mapping column IDs to depends_on if they're missing
func (s *service) addMissingDependencies(runSettings map[string]interface{}, inputMappingColumnIDs []interface{}) {
	ctx := context.Background()

	s.logger.WithFields(ctx, map[string]interface{}{
		"inputMappingColumnIDs": inputMappingColumnIDs,
		"runSettings":           runSettings,
	}).Info("[ADD_DEPS] Starting addMissingDependencies")

	// Get existing depends_on
	var existingDependsOn []interface{}
	if deps, ok := (runSettings)["depends_on"].([]interface{}); ok {
		existingDependsOn = deps
		s.logger.WithFields(ctx, map[string]interface{}{
			"existingDependsOn": existingDependsOn,
		}).Info("[ADD_DEPS] Found existing depends_on")
	} else {
		existingDependsOn = []interface{}{}
		s.logger.WithFields(ctx, map[string]interface{}{}).Info("[ADD_DEPS] No existing depends_on - initializing empty")
	}

	// Create a set of existing dependencies for quick lookup
	existingSet := make(map[string]bool)
	for _, dep := range existingDependsOn {
		if depStr, ok := dep.(string); ok {
			existingSet[depStr] = true
		}
	}

	// Add missing dependencies
	added := []string{}
	for _, colID := range inputMappingColumnIDs {
		if colIDStr, ok := colID.(string); ok {
			if !existingSet[colIDStr] {
				existingDependsOn = append(existingDependsOn, colID)
				added = append(added, colIDStr)
				s.logger.WithFields(ctx, map[string]interface{}{
					"addedColumnId": colIDStr,
				}).Info("[ADD_DEPS] Adding missing dependency")
			}
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"addedDependencies": added,
		"finalDependsOn":    existingDependsOn,
	}).Info("[ADD_DEPS] Finished adding dependencies")

	// Update depends_on in run_settings
	(runSettings)["depends_on"] = existingDependsOn

	s.logger.WithFields(ctx, map[string]interface{}{
		"runSettingsAfterUpdate": runSettings,
	}).Info("[ADD_DEPS] Updated runSettings map")
}

// handleUpdateFieldSync handles complex field sync logic for updates
// Rules:
// 1. If input_mapping is EXPLICITLY empty {} → mark for deletion during merge, empty depends_on [], and cascade removal from trigger_columns
// 2. If output_mapping is EXPLICITLY empty {} → mark for deletion during merge
// 3. If input_mapping changes → sync to depends_on
// 4. If depends_on changes → track for trigger_columns update (handled in handleConfigChanges)
func (s *service) handleUpdateFieldSync(ctx context.Context, column *models.TableColumn, req *requests.UpdateColumnRequest) {
	// Get current autoUpdate value for cascade logic
	currentAutoUpdate := column.AutoUpdate

	// Helper to handle a specific config
	handleConfig := func(
		configMap map[string]interface{},
		existingConfig interface{},
		configName string,
	) {
		// Check if input_mapping is EXPLICITLY empty {}
		if inputMapping, ok := configMap["input_mapping"].(map[string]interface{}); ok {
			if len(inputMapping) == 0 {
				// Rule 1: input_mapping is explicitly empty {}.
				// Keep empty map in request so mergeConfig can delete persisted field explicitly.
				configMap["input_mapping"] = map[string]interface{}{}

				s.logger.WithFields(ctx, map[string]interface{}{
					"configName":        configName,
					"columnId":          column.ID,
					"currentAutoUpdate": currentAutoUpdate,
				}).Info("[FIELD_SYNC] input_mapping is explicitly empty - removing, emptying depends_on, and cascading removal")

				// Get old dependencies before clearing
				var oldDependsOn []string
				if existingConfig != nil {
					existingConfigMap, err := s.parseJSONBToMap(existingConfig)
					if err == nil {
						if runSettings, ok := existingConfigMap["run_settings"].(map[string]interface{}); ok {
							if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
								for _, dep := range dependsOn {
									if depStr, ok := dep.(string); ok {
										oldDependsOn = append(oldDependsOn, depStr)
									}
								}
							}
						}
					}
				}

				// Ensure run_settings exists and empty depends_on
				if runSettings, ok := configMap["run_settings"].(map[string]interface{}); ok {
					runSettings["depends_on"] = []interface{}{}
				} else {
					configMap["run_settings"] = map[string]interface{}{
						"depends_on":      []interface{}{},
						"trigger_columns": []interface{}{},
						"auto_trigger":    false,
						"run_conditions":  nil,
					}
				}

				// Cascade removal from trigger_columns if autoUpdate was true
				if currentAutoUpdate && len(oldDependsOn) > 0 {
					s.logger.WithFields(ctx, map[string]interface{}{
						"oldDependsOn": oldDependsOn,
						"columnId":     column.ID,
					}).Info("[FIELD_SYNC] Cascading removal from trigger_columns due to empty input_mapping")

					for _, depID := range oldDependsOn {
						if err := s.removeFromTriggerColumns(ctx, column.TableInstanceID, depID, column.ID); err != nil {
							s.logger.WithError(ctx, err).Warn("[FIELD_SYNC] Failed to remove from trigger_columns during empty input_mapping cascade")
						}
					}
				}
			}
		}

		// Check if output_mapping is EXPLICITLY empty {}
		if outputMapping, ok := configMap["output_mapping"].(map[string]interface{}); ok {
			if len(outputMapping) == 0 {
				// Rule 2: output_mapping is explicitly empty {}.
				// Keep empty map in request so mergeConfig can delete persisted field explicitly.
				configMap["output_mapping"] = map[string]interface{}{}

				s.logger.WithFields(ctx, map[string]interface{}{
					"configName": configName,
				}).Info("[FIELD_SYNC] output_mapping is explicitly empty - removing")
			}
		}
	}

	// Handle ProcessorConfig
	if req.ProcessorConfig != nil {
		handleConfig(req.ProcessorConfig, column.ProcessorConfig, "ProcessorConfig")
	}

	// Handle DerivedConfig
	if req.DerivedConfig != nil {
		handleConfig(req.DerivedConfig, column.DerivedConfig, "DerivedConfig")
	}

	// Handle DatasourceConfig
	if req.DatasourceConfig != nil {
		handleConfig(req.DatasourceConfig, column.DatasourceConfig, "DatasourceConfig")
	}

	// Handle OutConfig
	if req.OutConfig != nil {
		handleConfig(req.OutConfig, column.OutConfig, "OutConfig")
	}
}

// syncInputMappingForUpdate syncs input_mapping to depends_on for UpdateColumnRequest
// This must be called BEFORE validation to ensure circular dependency detection sees the new dependencies
func (s *service) syncInputMappingForUpdate(ctx context.Context, column *models.TableColumn, req *requests.UpdateColumnRequest) {
	actionID := ""
	if req.ActionID != nil && *req.ActionID != "" {
		actionID = *req.ActionID
	} else if column != nil && column.ActionID != nil && *column.ActionID != "" {
		actionID = *column.ActionID
	}

	// Extract column IDs from input_mapping, run_conditions, http_endpoint, and prompt_config
	// across all configs. Do NOT return early when the set is empty — HTTP endpoint columns
	// may have refs only in headers/query_params/path_params with no input_mapping.
	inputMappingColumnIDs := s.extractColumnIDsFromUpdateRequest(ctx, req, actionID)
	if req.ProcessorConfig != nil && req.ProcessorConfig["http_endpoint"] == nil {
		existingHTTPDeps := s.extractStoredHTTPEndpointDeps(column)
		if len(existingHTTPDeps) > 0 {
			seen := make(map[string]bool, len(inputMappingColumnIDs))
			for _, id := range inputMappingColumnIDs {
				if idStr, ok := id.(string); ok {
					seen[idStr] = true
				}
			}
			for _, id := range existingHTTPDeps {
				if !seen[id] {
					seen[id] = true
					inputMappingColumnIDs = append(inputMappingColumnIDs, id)
				}
			}
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"extractedColumnIDs": inputMappingColumnIDs,
	}).Info("[SYNC_UPDATE] Extracted column IDs from all config fields")

	var storedProc, storedDerived, storedDS, storedOut interface{}
	if column != nil {
		storedProc = column.ProcessorConfig
		storedDerived = column.DerivedConfig
		storedDS = column.DatasourceConfig
		storedOut = column.OutConfig
	}

	for _, pair := range []struct {
		cfg    map[string]interface{}
		stored interface{}
	}{
		{req.ProcessorConfig, storedProc},
		{req.DerivedConfig, storedDerived},
		{req.DatasourceConfig, storedDS},
		{req.OutConfig, storedOut},
	} {
		if pair.cfg == nil {
			continue
		}
		if runSettings, ok := pair.cfg["run_settings"].(map[string]interface{}); ok {
			s.addMissingDependencies(runSettings, inputMappingColumnIDs)
			continue
		}
		if pair.stored != nil {
			if storedMap, err := s.parseJSONBToMap(pair.stored); err == nil && storedMap != nil {
				if storedRS, ok := storedMap["run_settings"].(map[string]interface{}); ok {
					if cloned, cErr := cloneJSONValue(storedRS); cErr == nil {
						if clonedRS, ok := cloned.(map[string]interface{}); ok {
							s.addMissingDependencies(clonedRS, inputMappingColumnIDs)
							pair.cfg["run_settings"] = clonedRS
							continue
						}
					}
				}
			}
		}
		if len(inputMappingColumnIDs) > 0 {
			// Only create run_settings when there are actual dependencies to record
			pair.cfg["run_settings"] = map[string]interface{}{
				"depends_on":      inputMappingColumnIDs,
				"trigger_columns": []interface{}{},
				"auto_trigger":    false,
				"run_conditions":  nil,
			}
		}
	}
}

// extractColumnIDsFromUpdateRequest extracts column IDs from input_mapping in UpdateColumnRequest
func (s *service) extractColumnIDsFromUpdateRequest(ctx context.Context, req *requests.UpdateColumnRequest, actionID string) []interface{} {
	columnIDs := make(map[string]bool)

	// Helper to extract from a config map (input_mapping and run_conditions)
	extractFromConfig := func(config map[string]interface{}, skipInputKeys, placeholderKeys map[string]bool) {
		// Extract from input_mapping
		if inputMapping, ok := config["input_mapping"].(map[string]interface{}); ok {
			for key, value := range inputMapping {
				if skipInputKeys != nil && skipInputKeys[key] {
					if valueStr, ok := value.(string); ok && placeholderKeys[key] {
						for _, id := range directPlaceholderColumnIDs(valueStr) {
							columnIDs[id] = true
						}
					}
					continue
				}
				if valueStr, ok := value.(string); ok {
					ids := s.extractColumnIDsFromString(valueStr)
					for _, id := range ids {
						columnIDs[id] = true
					}
				}
			}
		}

		// Extract from run_settings.run_conditions
		if runSettings, ok := config["run_settings"].(map[string]interface{}); ok {
			if runConditions, ok := runSettings["run_conditions"].(map[string]interface{}); ok {
				ids := s.extractColumnIDsFromRunConditionsFilter(runConditions)
				for _, id := range ids {
					columnIDs[id] = true
				}
			}
		}

		// Extract from http_endpoint config
		if httpEndpoint, ok := config["http_endpoint"].(map[string]interface{}); ok {
			httpColumnIDs := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)
			for _, id := range httpColumnIDs {
				columnIDs[id] = true
			}
		}

		// Extract from prompt_config (AI columns)
		if promptConfig, ok := config["prompt_config"].(map[string]interface{}); ok {
			if userPrompt, ok := promptConfig["user_prompt"].(string); ok {
				ids := s.extractColumnIDsFromString(userPrompt)
				for _, id := range ids {
					columnIDs[id] = true
				}
			}
			if systemPrompt, ok := promptConfig["system_prompt"].(string); ok {
				ids := s.extractColumnIDsFromString(systemPrompt)
				for _, id := range ids {
					columnIDs[id] = true
				}
			}
		}

		// Extract from write_to_table.columnMappings (out columns)
		if wtt, ok := config["write_to_table"].(map[string]interface{}); ok {
			if mappings, ok := wtt["columnMappings"].(map[string]interface{}); ok {
				for _, value := range mappings {
					if valueStr, ok := value.(string); ok {
						for _, id := range s.extractColumnIDsFromString(valueStr) {
							columnIDs[id] = true
						}
					}
				}
			}
		}
	}

	// Extract from all configs
	var actionDirectFields, actionPlaceholderFields map[string]bool
	if actionID != "" {
		actionDirectFields, actionPlaceholderFields = s.getDirectInputFieldsForAction(ctx, actionID)
	}

	// Placeholders in direct values are expanded by the engine for processor configs only.
	if req.ProcessorConfig != nil {
		extractFromConfig(req.ProcessorConfig, actionDirectFields, actionPlaceholderFields)
	}
	if req.DatasourceConfig != nil {
		extractFromConfig(req.DatasourceConfig, actionDirectFields, nil)
	}
	if req.OutConfig != nil {
		extractFromConfig(req.OutConfig, actionDirectFields, nil)
	}

	// Special handling for DerivedConfig - extract from both input_mapping and formula
	if req.DerivedConfig != nil {
		// First check input_mapping (if present)
		extractFromConfig(req.DerivedConfig, nil, nil)

		// Also extract from formula field (primary source for derived columns)
		if formula, ok := req.DerivedConfig["formula"].(string); ok && formula != "" {
			ids := s.extractColumnIDsFromString(formula)
			for _, id := range ids {
				columnIDs[id] = true
			}
		}
	}

	// Convert to array
	result := make([]interface{}, 0, len(columnIDs))
	for colID := range columnIDs {
		result = append(result, colID)
	}

	return result
}

// addColumnToColumnMapping adds a newly created column to the table's columnMapping
func (s *service) addColumnToColumnMapping(ctx context.Context, table *models.TableInstance, column *models.TableColumn) error {
	if table.ColumnMapping == nil {
		// Initialize column mapping
		columnMapping := map[string]interface{}{
			column.ID: map[string]interface{}{
				"key":      column.ColumnName,
				"sequence": column.ColumnOrder,
			},
		}
		updates := map[string]interface{}{
			"columnMapping": columnMapping,
		}
		return s.repo.UpdateTable(ctx, table.ID, table.WorkspaceID, updates)
	}

	// Parse existing column mapping
	columnMappingMap, err := s.parseJSONBToMap(table.ColumnMapping)
	if err != nil {
		return fmt.Errorf("failed to parse column mapping: %w", err)
	}

	// Add new column
	columnMappingMap[column.ID] = map[string]interface{}{
		"key":      column.ColumnName,
		"sequence": column.ColumnOrder,
	}

	// Update table
	updates := map[string]interface{}{
		"columnMapping": columnMappingMap,
	}

	if err := s.repo.UpdateTable(ctx, table.ID, table.WorkspaceID, updates); err != nil {
		return fmt.Errorf("failed to update table with new column mapping: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"columnId":   column.ID,
		"columnName": column.ColumnName,
	}).Info("Added column to columnMapping")

	return nil
}

// addColumnsToColumnMappingBatch adds multiple columns to the table's columnMapping in a single DB call
func (s *service) addColumnsToColumnMappingBatch(ctx context.Context, table *models.TableInstance, columns []*models.TableColumn) error {
	if len(columns) == 0 {
		return nil
	}

	var columnMappingMap map[string]interface{}

	if table.ColumnMapping == nil {
		columnMappingMap = make(map[string]interface{})
	} else {
		var err error
		columnMappingMap, err = s.parseJSONBToMap(table.ColumnMapping)
		if err != nil {
			return fmt.Errorf("failed to parse column mapping: %w", err)
		}
	}

	// Add all columns to the mapping
	for _, column := range columns {
		columnMappingMap[column.ID] = map[string]interface{}{
			"key":      column.ColumnName,
			"sequence": column.ColumnOrder,
		}
	}

	// Single DB update for all columns
	updates := map[string]interface{}{
		"columnMapping": columnMappingMap,
	}

	if err := s.repo.UpdateTable(ctx, table.ID, table.WorkspaceID, updates); err != nil {
		return fmt.Errorf("failed to update table with new column mapping: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"columnsAdded": len(columns),
	}).Info("Added columns to columnMapping in batch")

	return nil
}

// generateUniqueColumnName generates a unique snake_case column name from displayName.
// Fetches all columns itself — use generateUniqueColumnNameFromColumns when columns are already loaded.
func (s *service) generateUniqueColumnName(ctx context.Context, tableID string, workspaceID string, displayName string) string {
	allColumns, err := s.getTableColumnsForNaming(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to fetch all columns, falling back to base name")
		return s.toSnakeCase(displayName)
	}
	return s.generateUniqueColumnNameFromColumns(displayName, allColumns)
}

// getTableColumnsForNaming returns a lightweight projection of columns used for naming/order operations.
func (s *service) getTableColumnsForNaming(ctx context.Context, tableID string, workspaceID string) ([]models.TableColumn, error) {
	return s.repo.GetTableColumnNameMetadata(ctx, tableID, workspaceID)
}

// generateUniqueColumnNameFromColumns generates a unique snake_case column name using pre-fetched columns.
func (s *service) generateUniqueColumnNameFromColumns(displayName string, allColumns []models.TableColumn) string {
	baseName := s.toSnakeCase(displayName)

	existingNames := make(map[string]bool, len(allColumns))
	for _, col := range allColumns {
		existingNames[col.ColumnName] = true
	}

	if !existingNames[baseName] {
		return baseName
	}

	for counter := 1; counter <= 1000; counter++ {
		candidateName := fmt.Sprintf("%s%d", baseName, counter)
		if !existingNames[candidateName] {
			return candidateName
		}
	}

	return fmt.Sprintf("%s_%s", baseName, generateRandomString(6))
}

// generateUniqueDisplayNameFromColumns generates a unique displayName using pre-fetched columns.
func (s *service) generateUniqueDisplayNameFromColumns(displayName string, allColumns []models.TableColumn) string {
	existingNames := make(map[string]bool, len(allColumns))
	for _, col := range allColumns {
		existingNames[col.DisplayName] = true
	}

	if !existingNames[displayName] {
		return displayName
	}

	for counter := 1; counter <= 1000; counter++ {
		candidateName := fmt.Sprintf("%s %d", displayName, counter)
		if !existingNames[candidateName] {
			return candidateName
		}
	}

	return fmt.Sprintf("%s %s", displayName, generateRandomString(6))
}

// ensureUniqueNamesForColumns mutates the provided columns to guarantee both
// displayName and columnName uniqueness against existing columns and within the same batch.
func (s *service) ensureUniqueNamesForColumns(columns []models.TableColumn, existingColumns []models.TableColumn) {
	if len(columns) == 0 {
		return
	}

	namePool := make([]models.TableColumn, len(existingColumns))
	copy(namePool, existingColumns)

	for i := range columns {
		baseDisplayName := columns[i].DisplayName
		if baseDisplayName == "" {
			baseDisplayName = columns[i].ColumnName
		}

		uniqueDisplayName := s.generateUniqueDisplayNameFromColumns(baseDisplayName, namePool)
		uniqueColumnName := s.generateUniqueColumnNameFromColumns(uniqueDisplayName, namePool)

		columns[i].DisplayName = uniqueDisplayName
		columns[i].ColumnName = uniqueColumnName

		namePool = append(namePool, models.TableColumn{
			DisplayName: uniqueDisplayName,
			ColumnName:  uniqueColumnName,
		})
	}
}

// toSnakeCase converts a string to snake_case using an efficient single-pass algorithm
// Examples:
//
//	"User Name" -> "user_name"
//	"Email Address" -> "email_address"
//	"API Key" -> "api_key"
//	"Divakar" -> "divakar"
func (s *service) toSnakeCase(str string) string {
	if str == "" {
		return ""
	}

	var result []rune
	var lastWasUnderscore bool

	for i, r := range str {
		switch {
		case r >= 'A' && r <= 'Z':
			// Insert underscore before uppercase if previous char was lowercase
			if i > 0 && result[len(result)-1] >= 'a' && result[len(result)-1] <= 'z' && !lastWasUnderscore {
				result = append(result, '_')
			}
			result = append(result, r+32) // Convert to lowercase
			lastWasUnderscore = false
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			result = append(result, r)
			lastWasUnderscore = false
		case r == ' ' || r == '-' || r == '_':
			// Convert spaces and hyphens to underscores, avoid consecutive underscores
			if !lastWasUnderscore && len(result) > 0 {
				result = append(result, '_')
				lastWasUnderscore = true
			}
		// Skip all other characters (non-alphanumeric)
		default:
			continue
		}
	}

	// Remove trailing underscore if present
	if len(result) > 0 && result[len(result)-1] == '_' {
		result = result[:len(result)-1]
	}

	return string(result)
}

// generateRandomString generates a random alphanumeric string of given length
func generateRandomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, length)
	randomBytes := make([]byte, length)
	if _, err := rand.Read(randomBytes); err != nil {
		// Fallback should still avoid deterministic repeats.
		fallback := strings.ReplaceAll(uuid.NewString(), "-", "")
		for i := range result {
			result[i] = fallback[i%len(fallback)]
		}
		return string(result)
	}

	for i, b := range randomBytes {
		result[i] = charset[int(b)%len(charset)]
	}
	return string(result)
}

// ==================== AI COLUMN OPERATIONS ====================

// prepareAIColumnFromPrompt builds processorConfig from a prompt.
// AI columns are always single-output; child columns are not generated.
// promptDependencyUUIDs contains UUIDs extracted from request prompt (before substitution with column keys)
func (s *service) prepareAIColumnFromPrompt(
	ctx context.Context,
	workspaceID string,
	promptID string,
	inputMapping map[string]interface{},
	promptDependencyUUIDs []string,
	requestPromptConfig *requests.CreatePromptInlineRequest,
) (map[string]interface{}, []models.TableColumn, error) {
	// 1. Fetch prompt by ID, limited to the workspace's own and system prompts
	prompt, err := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, promptID)
	if err != nil {
		return nil, nil, fmt.Errorf("prompt not found: %w", err)
	}

	// 2. Determine user_prompt and system_prompt to use
	userPromptToUse := prompt.UserPrompt
	systemPromptToUse := prompt.SystemPrompt

	// 2a. For system prompts, swap {{variable_name}} with column UUIDs from input_mapping
	// Store the valueMapping for retrieval so frontend can see which columns are mapped
	if prompt.Source == models.PromptSourceSystem {
		// Swap {{placeholder}} with column UUIDs from input_mapping
		if len(inputMapping) > 0 {
			userPromptToUse = s.swapValueMappingInPrompt(ctx, userPromptToUse, inputMapping)
			if systemPromptToUse != "" {
				systemPromptToUse = s.swapValueMappingInPrompt(ctx, systemPromptToUse, inputMapping)
			}
		}
		s.logger.WithFields(ctx, map[string]interface{}{
			"prompt_id":     promptID,
			"input_mapping": inputMapping,
			"mappingCount":  len(inputMapping),
		}).Info("System prompt: swapped variable placeholders with column UUIDs")
	} else if requestPromptConfig != nil {
		// 2b. For user prompts, use the original request prompts (which have UUIDs).
		// The Prompt entity stores column keys for reusability, but processorConfig needs UUIDs.
		if requestPromptConfig.UserPrompt != "" {
			userPromptToUse = requestPromptConfig.UserPrompt
		}
		if requestPromptConfig.SystemPrompt != "" {
			systemPromptToUse = requestPromptConfig.SystemPrompt
		}
		s.logger.WithFields(ctx, map[string]interface{}{
			"userPrompt":   userPromptToUse,
			"systemPrompt": systemPromptToUse,
		}).Info("Using original request prompts with UUIDs for user prompt in processorConfig")
	}

	// 3. Build prompt_config snapshot (copy of prompt configuration)
	promptConfig := map[string]interface{}{
		"model_id":             prompt.ModelID,
		"description":          prompt.Description,
		"user_prompt":          userPromptToUse,
		"system_prompt":        systemPromptToUse,
		"output_type":          prompt.OutputType,
		"temperature":          prompt.Temperature,
		"max_input_character":  prompt.MaxInputCharacter,
		"max_output_tokens":    prompt.MaxOutputTokens,
		"output_column_format": prompt.OutputColumnFormat,
		"use_web_search":       prompt.UseWebSearch,
	}
	if prompt.MaxTokens != nil {
		promptConfig["max_tokens"] = *prompt.MaxTokens
	}

	// 4. Extract depends_on from BOTH prompt UUIDs and input_mapping
	dependsOn := make([]interface{}, 0)
	idSet := make(map[string]bool)

	// 4a. Use promptDependencyUUIDs passed from caller (extracted from request before substitution)
	for _, uuid := range promptDependencyUUIDs {
		if !idSet[uuid] {
			dependsOn = append(dependsOn, uuid)
			idSet[uuid] = true

			s.logger.WithFields(ctx, map[string]interface{}{
				"uuid": uuid,
			}).Debug("Added prompt UUID to AI column depends_on")
		}
	}

	// 4b. Also include input_mapping values for completeness
	// (in case input_mapping contains dependencies not mentioned in prompt)
	for key, val := range inputMapping {
		if colID, ok := val.(string); ok && colID != "" && !idSet[colID] {
			dependsOn = append(dependsOn, colID)
			idSet[colID] = true

			s.logger.WithFields(ctx, map[string]interface{}{
				"mappingKey": key,
				"columnID":   colID,
			}).Debug("Added input_mapping column to AI column depends_on")
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"dependsOn":    dependsOn,
		"count":        len(dependsOn),
		"promptUUIDs":  len(promptDependencyUUIDs),
		"inputMapping": len(inputMapping),
	}).Info("Extracted and merged dependencies for AI column")

	// 5. Build processorConfig
	processorConfig := map[string]interface{}{
		"prompt_id":     promptID,
		"prompt_name":   prompt.Name,
		"source":        string(prompt.Source),
		"prompt_config": promptConfig,
		"input_mapping": inputMapping,
		"run_settings": map[string]interface{}{
			"depends_on":      dependsOn,
			"trigger_columns": []interface{}{},
			"auto_trigger":    false,
			"run_conditions":  nil,
		},
	}

	// AI columns are always single-output now.
	processorConfig["output_mapping"] = map[string]interface{}{}

	s.logger.WithFields(ctx, map[string]interface{}{
		"promptID":     promptID,
		"childColumns": 0,
	}).Info("Prepared AI column from prompt")

	return processorConfig, nil, nil
}

// validateHTTPEndpointCreate validates HTTP endpoint processor column requirements
func (s *service) validateHTTPEndpointCreate(ctx context.Context, tableID string, workspaceID string, req *requests.CreateColumnRequest) error {
	// Check workspace entitlement for HTTP API feature
	entitlement, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to check workspace entitlement: %w", err)
	}
	if entitlement == nil || !entitlement.HTTPAPIEnabled {
		return fmt.Errorf("your workspace plan does not include access to HTTP column feature. Please upgrade your plan")
	}

	httpEndpoint, ok := req.ProcessorConfig["http_endpoint"].(map[string]interface{})
	if !ok || httpEndpoint == nil {
		return fmt.Errorf("http_endpoint configuration is required")
	}
	return s.validateHTTPEndpointConfig(ctx, tableID, httpEndpoint)
}

// validateHTTPEndpointConfig validates an HTTP endpoint configuration map (used by both create and update)
func (s *service) validateHTTPEndpointConfig(ctx context.Context, tableID string, httpEndpoint map[string]interface{}) error {
	// Validate URL
	urlStr, _ := httpEndpoint["url"].(string)
	if urlStr == "" {
		return fmt.Errorf("http_endpoint.url is required")
	}
	if !strings.HasPrefix(urlStr, "http://") && !strings.HasPrefix(urlStr, "https://") {
		return fmt.Errorf("http_endpoint.url must start with http:// or https://")
	}

	// Validate method
	method, _ := httpEndpoint["method"].(string)
	if method == "" {
		return fmt.Errorf("http_endpoint.method is required")
	}
	validMethods := map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}
	if !validMethods[strings.ToUpper(method)] {
		return fmt.Errorf("http_endpoint.method must be one of GET, POST, PUT, PATCH, DELETE")
	}

	// Validate timeout if provided
	if timeout, ok := httpEndpoint["timeout"].(float64); ok {
		if timeout < 1 || timeout > 60 {
			return fmt.Errorf("http_endpoint.timeout must be between 1 and 60 seconds")
		}
	}

	// Validate path_params: each key must have a corresponding :key segment in the URL
	if pathParams, ok := httpEndpoint["path_params"].(map[string]interface{}); ok {
		for paramName := range pathParams {
			if !strings.Contains(urlStr, ":"+paramName) {
				return fmt.Errorf("http_endpoint.path_params key '%s' has no corresponding ':%s' segment in the URL", paramName, paramName)
			}
		}
	}

	// Extract column references from http_endpoint and validate they exist in this table
	columnRefs := s.extractColumnIDsFromHTTPEndpoint(httpEndpoint)
	if len(columnRefs) > 0 {
		existingColumns, err := s.repo.GetAllTableColumns(ctx, tableID, "", nil)
		if err != nil {
			return fmt.Errorf("failed to validate column references: %w", err)
		}
		existingColumnMap := make(map[string]bool)
		for _, col := range existingColumns {
			existingColumnMap[col.ID] = true
		}
		for _, ref := range columnRefs {
			if !existingColumnMap[ref] {
				return fmt.Errorf("http_endpoint references column '%s' which does not exist in this table", ref)
			}
		}
	}

	return nil
}

// extractColumnIDsFromHTTPEndpoint extracts {{column_id}} references from HTTP endpoint config
func (s *service) extractColumnIDsFromHTTPEndpoint(httpEndpoint map[string]interface{}) []string {
	seen := make(map[string]bool)
	var ids []string

	extractFromString := func(str string) {
		for _, id := range s.extractColumnIDsFromString(str) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}

	// Body can arrive as a string or a JSON object — handle both
	switch b := httpEndpoint["body"].(type) {
	case string:
		extractFromString(b)
	case map[string]interface{}:
		// Marshal to JSON string so we can scan for {{uuid}} patterns
		if bodyBytes, err := json.Marshal(b); err == nil {
			extractFromString(string(bodyBytes))
		}
	}
	if headers, ok := httpEndpoint["headers"].(map[string]interface{}); ok {
		for _, v := range headers {
			if vStr, ok := v.(string); ok {
				if strings.HasPrefix(vStr, "enc:") && s.config != nil && s.config.EncryptionKey != "" {
					if decrypted, err := utils.DecryptStrictWithKeys(vStr, s.config.EncryptionKey, s.config.EncryptionKeyPrevious); err == nil {
						vStr = decrypted
					}
				}
				extractFromString(vStr)
			}
		}
	}

	// Extract from query_params values (may contain {{column_id}} references)
	if queryParams, ok := httpEndpoint["query_params"].(map[string]interface{}); ok {
		for _, v := range queryParams {
			if vStr, ok := v.(string); ok {
				extractFromString(vStr)
			}
		}
	}

	// Extract from path_params values (may contain {{column_id}} references)
	if pathParams, ok := httpEndpoint["path_params"].(map[string]interface{}); ok {
		for _, v := range pathParams {
			if vStr, ok := v.(string); ok {
				extractFromString(vStr)
			}
		}
	}

	return ids
}

// encryptHTTPEndpointHeaders encrypts all non-empty header values (including {{column_id}}
// template references) in the http_endpoint config within processorConfig using enc:v1:.
// keepEncrypted keeps "enc:" values as they are; pass it only for values the server itself
// stored. A client-sent "enc:" value is encrypted like any text, so a request cannot make the
// server decrypt another column's secret into its own outbound request.
func (s *service) encryptHTTPEndpointHeaders(processorConfig map[string]interface{}, keepEncrypted bool) error {
	httpEndpoint, ok := processorConfig["http_endpoint"].(map[string]interface{})
	if !ok || httpEndpoint == nil {
		return nil
	}
	headers, ok := httpEndpoint["headers"].(map[string]interface{})
	if !ok || headers == nil {
		return nil
	}
	encKey := ""
	if s.config != nil {
		encKey = s.config.EncryptionKey
	}
	for k, v := range headers {
		vStr, ok := v.(string)
		if !ok || vStr == "" {
			continue
		}
		if keepEncrypted && strings.HasPrefix(vStr, "enc:") {
			continue
		}
		if encKey == "" {
			return fmt.Errorf("ENCRYPTION_KEY is not configured; cannot store unencrypted header '%s'", k)
		}
		encrypted, err := utils.Encrypt(vStr, encKey)
		if err != nil {
			return fmt.Errorf("failed to encrypt header '%s': %w", k, err)
		}
		headers[k] = encrypted
	}
	httpEndpoint["headers"] = headers
	processorConfig["http_endpoint"] = httpEndpoint
	return nil
}

// restorePreservedHTTPHeadersForUpdate replaces "__ENCRYPTED__" sentinel values in
// req.ProcessorConfig["http_endpoint"]["headers"] with the stored ciphertext from column
// before dependency sync and validation run, so {{uuid}} references in preserved headers
// remain visible to extractColumnIDsFromHTTPEndpoint.
func (s *service) restorePreservedHTTPHeadersForUpdate(column *models.TableColumn, req *requests.UpdateColumnRequest) {
	if req == nil || req.ProcessorConfig == nil || column == nil || column.ProcessorConfig == nil {
		return
	}
	reqHTTP, ok := req.ProcessorConfig["http_endpoint"].(map[string]interface{})
	if !ok || reqHTTP == nil {
		return
	}
	reqHeaders, ok := reqHTTP["headers"].(map[string]interface{})
	if !ok || reqHeaders == nil {
		return
	}
	existingConfig, err := s.parseJSONBToMap(column.ProcessorConfig)
	if err != nil || existingConfig == nil {
		return
	}
	existingHTTP, ok := existingConfig["http_endpoint"].(map[string]interface{})
	if !ok || existingHTTP == nil {
		return
	}
	existingHeaders, ok := existingHTTP["headers"].(map[string]interface{})
	if !ok || existingHeaders == nil {
		return
	}
	for k, v := range reqHeaders {
		if vStr, ok := v.(string); ok && vStr == "__ENCRYPTED__" {
			if stored, exists := existingHeaders[k]; exists {
				reqHeaders[k] = stored
			}
		}
	}
}

// extractStoredHTTPEndpointDeps extracts {{column_id}} references from the stored
// http_endpoint config on column (used when a partial ProcessorConfig update omits http_endpoint).
func (s *service) extractStoredHTTPEndpointDeps(column *models.TableColumn) []string {
	if column == nil || column.ProcessorConfig == nil {
		return nil
	}
	existingConfig, err := s.parseJSONBToMap(column.ProcessorConfig)
	if err != nil || existingConfig == nil {
		return nil
	}
	existingHTTP, ok := existingConfig["http_endpoint"].(map[string]interface{})
	if !ok || existingHTTP == nil {
		return nil
	}
	return s.extractColumnIDsFromHTTPEndpoint(existingHTTP)
}

// handleHTTPEndpointHeadersOnUpdate handles header encryption during column update.
// If a header value is "__ENCRYPTED__", it means the user didn't change it — restore the original encrypted value from DB.
// All new/updated non-empty header values (including {{column_id}} references) are encrypted with enc:v1:.
func (s *service) handleHTTPEndpointHeadersOnUpdate(ctx context.Context, existingConfig map[string]interface{}, newConfig map[string]interface{}) error {
	newHTTP, ok := newConfig["http_endpoint"].(map[string]interface{})
	if !ok || newHTTP == nil {
		return nil
	}
	newHeaders, ok := newHTTP["headers"].(map[string]interface{})
	if !ok || newHeaders == nil {
		return nil
	}
	encKey := ""
	if s.config != nil {
		encKey = s.config.EncryptionKey
	}

	// Get existing encrypted headers from DB
	var existingHeaders map[string]interface{}
	if existingConfig != nil {
		if existingHTTP, ok := existingConfig["http_endpoint"].(map[string]interface{}); ok {
			existingHeaders, _ = existingHTTP["headers"].(map[string]interface{})
		}
	}

	for k, v := range newHeaders {
		vStr, ok := v.(string)
		if !ok || vStr == "" {
			continue
		}
		if vStr == "__ENCRYPTED__" {
			// Restore original encrypted value from DB
			if existingHeaders != nil {
				if origVal, exists := existingHeaders[k]; exists {
					newHeaders[k] = origVal
				}
			}
			continue
		}
		// Keep an encrypted value only when it is this column's own stored value for this header.
		if strings.HasPrefix(vStr, "enc:") && existingHeaders != nil && existingHeaders[k] == vStr {
			continue
		}
		if encKey == "" {
			return fmt.Errorf("ENCRYPTION_KEY is not configured; cannot store unencrypted header '%s'", k)
		}
		// Encrypt new plaintext value (including {{column_id}} template values)
		encrypted, err := utils.Encrypt(vStr, encKey)
		if err != nil {
			return fmt.Errorf("failed to encrypt header '%s': %w", k, err)
		}
		newHeaders[k] = encrypted
	}
	newHTTP["headers"] = newHeaders
	newConfig["http_endpoint"] = newHTTP
	return nil
}

// decryptHTTPEndpointHeaders decrypts encrypted header values in processorConfig for API responses.
// Encryption is at-rest only — the frontend always sees the real values.
func (s *service) decryptHTTPEndpointHeaders(processorConfig map[string]interface{}) {
	if s.config == nil {
		return
	}
	encKey := s.config.EncryptionKey
	if encKey == "" {
		return
	}
	httpEndpoint, ok := processorConfig["http_endpoint"].(map[string]interface{})
	if !ok || httpEndpoint == nil {
		return
	}
	headers, ok := httpEndpoint["headers"].(map[string]interface{})
	if !ok || headers == nil {
		return
	}
	for k, v := range headers {
		if vStr, ok := v.(string); ok && strings.HasPrefix(vStr, "enc:") {
			decrypted, err := utils.DecryptStrictWithKeys(vStr, encKey, s.config.EncryptionKeyPrevious)
			if err == nil {
				headers[k] = decrypted
			}
		}
	}
}

// validateAIColumnCreate validates AI column specific requirements
func (s *service) validateAIColumnCreate(ctx context.Context, tableID string, workspaceID string, req *requests.CreateColumnRequest) error {
	if req.PromptID == nil {
		return nil // Not an AI column
	}

	// Verify the prompt exists and is visible to this workspace
	if _, err := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, *req.PromptID); err != nil {
		return fmt.Errorf("invalid promptId: prompt not found")
	}

	// PromptID and ActionID are mutually exclusive
	if req.ActionID != nil && *req.ActionID != "" {
		return fmt.Errorf("cannot specify both promptId and actionId")
	}

	// Split mode is deprecated: AI columns are always single output.
	if req.SplitJSONOutput != nil && *req.SplitJSONOutput {
		return fmt.Errorf("splitJsonOutput is no longer supported for AI columns")
	}

	// Validate input_mapping is provided
	if req.ProcessorConfig == nil {
		return fmt.Errorf("processorConfig with input_mapping is required for AI columns")
	}
	// inputMapping, ok := req.ProcessorConfig["input_mapping"]
	// if !ok || inputMapping == nil {
	// 	return fmt.Errorf("input_mapping is required in processorConfig for AI columns")
	// }
	// inputMappingMap, ok := inputMapping.(map[string]interface{})
	// if !ok || len(inputMappingMap) == 0 {
	// 	return fmt.Errorf("input_mapping must not be empty for AI columns")
	// }

	return nil
}

// handleAIColumnUpdate handles updates to AI columns
func (s *service) handleAIColumnUpdate(
	ctx context.Context,
	tableID string,
	workspaceID string,
	columnID string,
	column *models.TableColumn,
	req *requests.UpdateColumnRequest,
) error {
	// Get current processorConfig
	currentConfig, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		currentConfig = make(map[string]interface{})
	}
	currentPromptID, _ := currentConfig["prompt_id"].(string)

	// Case 1: Changing to a different prompt
	if req.PromptID != nil && *req.PromptID != currentPromptID {
		return s.handlePromptChange(ctx, tableID, workspaceID, columnID, column, *req.PromptID, req)
	}

	// Case 2: Updating the prompt configuration (and optionally the Prompt entity)
	if req.UpdatePrompt != nil && *req.UpdatePrompt && req.ProcessorConfig != nil {
		return s.handlePromptConfigUpdate(ctx, tableID, workspaceID, columnID, column, req.ProcessorConfig)
	}

	// Case 3: Split mode is deprecated.
	if req.SplitJSONOutput != nil && *req.SplitJSONOutput {
		return fmt.Errorf("splitJsonOutput is no longer supported for AI columns")
	}

	return nil
}

// handlePromptChange handles changing to a different prompt
func (s *service) handlePromptChange(
	ctx context.Context,
	tableID string,
	workspaceID string,
	columnID string,
	column *models.TableColumn,
	newPromptID string,
	req *requests.UpdateColumnRequest,
) error {
	// 1. Delete existing child columns
	existingChildren, err := s.repo.GetColumnsByParentColumnID(ctx, tableID, columnID)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to get existing child columns")
	} else {
		for _, child := range existingChildren {
			if err := s.repo.DeleteTableColumn(ctx, tableID, child.ID); err != nil {
				s.logger.WithError(ctx, err).Warn("Failed to delete child column")
			}
		}
	}

	// 2. Get current input_mapping
	currentConfig, _ := column.ProcessorConfig.(map[string]interface{})
	inputMapping, _ := currentConfig["input_mapping"].(map[string]interface{})
	if inputMapping == nil {
		inputMapping = make(map[string]interface{})
	}

	// Use new input_mapping from request if provided
	if req.ProcessorConfig != nil {
		if newInputMapping, ok := req.ProcessorConfig["input_mapping"].(map[string]interface{}); ok {
			inputMapping = newInputMapping
		}
	}

	// 3. Build new config from new prompt
	// Note: For prompt change, we pass nil for requestPromptConfig as we use the new prompt directly
	processorConfig, childColumns, err := s.prepareAIColumnFromPrompt(
		ctx, workspaceID, newPromptID, inputMapping, []string{}, nil,
	)
	if err != nil {
		return fmt.Errorf("failed to prepare AI column from new prompt: %w", err)
	}

	// 4. Create new child columns if needed
	if len(childColumns) > 0 {
		// Get max column order
		maxOrder, _ := s.repo.GetMaxColumnOrder(ctx, tableID)
		for i := range childColumns {
			childColumns[i].ColumnOrder = maxOrder + 1 + i
			childColumns[i].TableInstanceID = tableID
		}
		if err := s.repo.BulkCreateTableColumns(ctx, childColumns); err != nil {
			return fmt.Errorf("failed to create child columns: %w", err)
		}
	}

	// 5. Determine new dataType based on prompt
	prompt, _ := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, newPromptID)
	dataType := "text"
	if prompt != nil && prompt.OutputType == "json" {
		dataType = "json"
	}

	// 6. Update column's processorConfig and dataType
	updates := map[string]interface{}{
		"processorConfig": processorConfig,
		"dataType":        dataType,
	}
	if err = s.repo.UpdateTableColumn(ctx, columnID, updates); err != nil {
		return fmt.Errorf("failed to update column: %w", err)
	}

	// 7. Increment new prompt usage count
	_ = s.repo.IncrementPromptUsageCount(ctx, newPromptID)

	s.logger.WithFields(ctx, map[string]interface{}{
		"columnID":    columnID,
		"newPromptID": newPromptID,
	}).Info("Changed AI column to different prompt")

	return nil
}

// handlePromptConfigUpdate updates the Prompt entity with changes from processorConfig
func (s *service) handlePromptConfigUpdate(
	ctx context.Context,
	tableID string,
	workspaceID string,
	columnID string,
	column *models.TableColumn,
	newProcessorConfig map[string]interface{},
) error {
	currentConfig, _ := column.ProcessorConfig.(map[string]interface{})
	promptID, _ := currentConfig["prompt_id"].(string)

	if promptID == "" {
		return fmt.Errorf("column is not an AI column (no prompt_id found)")
	}

	// Extract prompt_config from processorConfig
	newPromptConfig, ok := newProcessorConfig["prompt_config"].(map[string]interface{})
	if !ok {
		return fmt.Errorf("prompt_config is required when updatePrompt is true")
	}

	// Validate userPrompt length against maxInputCharacter if both are provided
	if userPromptRaw, hasUserPrompt := newPromptConfig["user_prompt"]; hasUserPrompt {
		if userPromptStr, ok := userPromptRaw.(string); ok {
			userPromptLen := len(userPromptStr)

			// Check max_input_character from the update request
			var maxInputChars int
			if maxInputRaw, hasMaxInput := newPromptConfig["max_input_character"]; hasMaxInput {
				if maxInputFloat, ok := maxInputRaw.(float64); ok {
					maxInputChars = int(maxInputFloat)
				} else if maxInputInt, ok := maxInputRaw.(int); ok {
					maxInputChars = maxInputInt
				}
			} else {
				// If max_input_character is not in the update, fetch from current prompt
				currentPromptConfig, _ := currentConfig["prompt_config"].(map[string]interface{})
				if currentMaxInput, ok := currentPromptConfig["max_input_character"].(float64); ok {
					maxInputChars = int(currentMaxInput)
				} else if currentMaxInput, ok := currentPromptConfig["max_input_character"].(int); ok {
					maxInputChars = currentMaxInput
				}
			}

			if maxInputChars > 0 && userPromptLen > maxInputChars {
				s.logger.WithFields(ctx, map[string]interface{}{
					"userPromptLength": userPromptLen,
					"maxInputChars":    maxInputChars,
					"columnID":         columnID,
				}).Error("User prompt exceeds max input character limit during column update")

				return fmt.Errorf(
					"AI prompt is too large (%d characters). Maximum allowed: %d characters. "+
						"Please reduce the prompt length or increase 'maxInputCharacter' in the AI column settings",
					userPromptLen,
					maxInputChars,
				)
			}
		}
	}

	// Get table to find workspace (with workspace validation for security)
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get table: %w", err)
	}

	// Build updates for Prompt entity
	promptUpdates := make(map[string]interface{})
	if v, ok := newPromptConfig["user_prompt"]; ok {
		promptUpdates["userPrompt"] = v
	}
	if v, ok := newPromptConfig["system_prompt"]; ok {
		promptUpdates["systemPrompt"] = v
	}
	if v, ok := newPromptConfig["temperature"]; ok {
		promptUpdates["temperature"] = v
	}
	if v, ok := newPromptConfig["max_tokens"]; ok {
		promptUpdates["maxTokens"] = v
	}
	if v, ok := newPromptConfig["max_input_character"]; ok {
		promptUpdates["maxInputCharacter"] = v
	}
	if v, ok := newPromptConfig["max_output_tokens"]; ok {
		promptUpdates["maxOutputTokens"] = v
	}
	if v, ok := newPromptConfig["output_column_format"]; ok {
		format, present, formatErr := storedOutputColumnFormat(v)
		if formatErr != nil {
			return formatErr
		}
		if present {
			promptUpdates["outPutColumnFormat"] = format
		}
	}
	if v, ok := newPromptConfig["use_web_search"]; ok {
		promptUpdates["useWebSearch"] = v
	}
	if v, ok := newPromptConfig["model_id"]; ok {
		promptUpdates["modelId"] = v
	}

	if len(promptUpdates) == 0 {
		return nil // Nothing to update
	}

	// Update Prompt entity
	_, err = s.repo.UpdatePrompt(ctx, promptID, table.WorkspaceID, promptUpdates)
	if err != nil {
		return fmt.Errorf("failed to update prompt: %w", err)
	}

	// Also update the column's processorConfig with the new prompt_config
	currentConfig["prompt_config"] = newPromptConfig
	updates := map[string]interface{}{
		"processorConfig": currentConfig,
	}
	if err = s.repo.UpdateTableColumn(ctx, columnID, updates); err != nil {
		return fmt.Errorf("failed to update column processorConfig: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"columnID": columnID,
		"promptID": promptID,
	}).Info("Updated Prompt entity from AI column")

	return nil
}

// isAIColumn checks if a column is an AI column by looking for prompt_id in processorConfig
func (s *service) isAIColumn(column *models.TableColumn) bool {
	if column.ProcessorConfig == nil {
		return false
	}
	config, ok := column.ProcessorConfig.(map[string]interface{})
	if !ok {
		return false
	}
	_, hasPromptID := config["prompt_id"]
	return hasPromptID
}

// ActionPricing holds the complete pricing information extracted from an action's registry fields.
// Datasource reservations use PerRecord when present. Processor reservations use PerRecord
// when present for actionLabels.isProcessorMultiOutput actions.
type ActionPricing struct {
	ActionKey              string
	Basic                  int  // Flat credits charged once per execution (credits.basic), in milicredits.
	PerRecord              int  // Credits charged per result row (credits.per_record), in milicredits.
	MaxCount               int  // Maximum records this action can return (from ActionConfig pagination.max_count)
	IsProcessorMultiOutput bool // Whether actionLabels.isProcessorMultiOutput is true.
}

// getActionPricing retrieves full pricing details for an action including per_record rate and max_count.
// Used for datasource column credit reservation where per-row pricing may apply.
// Unlike getActionBasicCredits, this also extracts credits.per_record and pagination.max_count.
func (s *service) getActionPricing(ctx context.Context, actionID string) (ActionPricing, error) {
	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		return ActionPricing{}, fmt.Errorf("failed to fetch action: %w", err)
	}
	if action == nil {
		return ActionPricing{}, fmt.Errorf("action with ID '%s' not found", actionID)
	}
	return s.pricingOfAction(ctx, action), nil
}

// pricingOfAction reads the pricing of a loaded action; a config it cannot parse counts as 0.
func (s *service) pricingOfAction(ctx context.Context, action *models.ActionRegistry) ActionPricing {
	pricing := ActionPricing{ActionKey: action.ActionKey}

	// Parse PricingConfig for basic + per_record
	if action.PricingConfig != nil {
		var pricingConfig map[string]interface{}
		if err := json.Unmarshal(action.PricingConfig, &pricingConfig); err != nil {
			// Try double-encoded JSON (common with JSONB storage)
			var tempStr string
			if err2 := json.Unmarshal(action.PricingConfig, &tempStr); err2 == nil {
				if err3 := json.Unmarshal([]byte(tempStr), &pricingConfig); err3 != nil {
					s.logger.WithError(ctx, err3).Warn("Failed to parse PricingConfig (double-encoded)")
				}
			} else {
				s.logger.WithError(ctx, err).Warn("Failed to parse PricingConfig")
			}
		}
		if pricingConfig != nil {
			if creditsMap, ok := pricingConfig["credits"].(map[string]interface{}); ok {
				if basic, ok := parsePricingCreditsValue(creditsMap["basic"]); ok {
					pricing.Basic = basic
				}
				if pr, ok := parsePricingCreditsValue(creditsMap["per_record"]); ok {
					pricing.PerRecord = pr
				}
			}
		}
	}

	// Parse ActionConfig for pagination.max_count
	if action.ActionConfig != nil {
		var actionConfig map[string]interface{}
		if err := json.Unmarshal(action.ActionConfig, &actionConfig); err != nil {
			// Try double-encoded JSON
			var tempStr string
			if err2 := json.Unmarshal(action.ActionConfig, &tempStr); err2 == nil {
				if err3 := json.Unmarshal([]byte(tempStr), &actionConfig); err3 != nil {
					s.logger.WithError(ctx, err3).Warn("Failed to parse ActionConfig (double-encoded)")
				}
			} else {
				s.logger.WithError(ctx, err).Warn("Failed to parse ActionConfig")
			}
		}
		if actionConfig != nil {
			if pagination, ok := actionConfig["pagination"].(map[string]interface{}); ok {
				if mc, ok := pagination["max_count"].(float64); ok {
					pricing.MaxCount = int(mc)
				}
			}
		}
	}

	// Parse ActionLabels for processor multi-output reservation.
	if action.ActionLabels != nil {
		var actionLabels map[string]interface{}
		if err := json.Unmarshal(action.ActionLabels, &actionLabels); err != nil {
			var tempStr string
			if err2 := json.Unmarshal(action.ActionLabels, &tempStr); err2 == nil {
				if err3 := json.Unmarshal([]byte(tempStr), &actionLabels); err3 != nil {
					s.logger.WithError(ctx, err3).Warn("Failed to parse ActionLabels (double-encoded)")
				}
			} else {
				s.logger.WithError(ctx, err).Warn("Failed to parse ActionLabels")
			}
		}
		if actionLabels != nil {
			if isProcessorMultiOutput, ok := actionLabels["isProcessorMultiOutput"].(bool); ok {
				pricing.IsProcessorMultiOutput = isProcessorMultiOutput
			}
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"actionID":               action.ID,
		"basic":                  pricing.Basic,
		"perRecord":              pricing.PerRecord,
		"maxCount":               pricing.MaxCount,
		"isProcessorMultiOutput": pricing.IsProcessorMultiOutput,
	}).Debug("Retrieved action pricing")

	return pricing
}

// A lead search is estimated on the number of leads its datasourceConfig asks for, as the run
// holds it (perRecordCount).
func (s *service) calculateActionColumnCreditEstimate(ctx context.Context, workspaceID string, columnType string, actionID string, datasourceConfig interface{}) (int, error) {
	pricing, err := s.getActionPricing(ctx, actionID)
	if err != nil {
		return 0, err
	}

	usesPerRecord := pricing.PerRecord > 0 && (columnType == "datasource" || (columnType == "processor" && pricing.IsProcessorMultiOutput))
	if usesPerRecord {
		if pricing.MaxCount <= 0 {
			return 0, fmt.Errorf("action %s has per_record pricing (%d milicredits) but no max_count configured in pagination config", actionID, pricing.PerRecord)
		}
		count := pricing.MaxCount
		if columnType == "datasource" {
			count = s.perRecordCount(ctx, workspaceID, pricing, datasourceConfig)
		}
		credits := pricing.PerRecord * count
		s.logger.WithFields(ctx, map[string]interface{}{
			"actionID":     actionID,
			"columnType":   columnType,
			"pricingType":  "per_record",
			"perRecord":    pricing.PerRecord,
			"maxCount":     count,
			"creditUpdate": credits,
		}).Info("Calculated action column credit estimate from per_record pricing")
		return credits, nil
	}

	if pricing.Basic > 0 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"actionID":     actionID,
			"columnType":   columnType,
			"pricingType":  "basic",
			"creditUpdate": pricing.Basic,
		}).Info("Calculated action column credit estimate from basic pricing")
		return pricing.Basic, nil
	}

	return 0, nil
}

// getActionBasicCredits retrieves the basic credits for an action
// It first checks Redis cache, if not found, fetches from action registry and extracts from PricingConfig
func (s *service) getActionBasicCredits(ctx context.Context, actionID string) (int, error) {
	// Check Redis first
	redisKey := fmt.Sprintf("action:%s:credits", actionID)
	cachedCredits, err := s.redisClient.Get(ctx, redisKey)
	if err == nil && cachedCredits != "" {
		// Parse cached value
		var credits int
		if _, scanErr := fmt.Sscanf(cachedCredits, "%d", &credits); scanErr == nil {
			s.logger.WithFields(ctx, map[string]interface{}{
				"actionID": actionID,
				"credits":  credits,
				"source":   "redis",
			}).Debug("Retrieved action credits from Redis cache")
			return credits, nil
		}
	}

	// Not in Redis or parse error, fetch from action registry
	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch action: %w", err)
	}
	if action == nil {
		return 0, fmt.Errorf("action with ID '%s' not found", actionID)
	}

	// Extract credits from PricingConfig
	credits := 0
	if action.PricingConfig != nil {
		var pricingConfig map[string]interface{}

		// Try to unmarshal directly first (handles single-encoded JSON)
		if err := json.Unmarshal(action.PricingConfig, &pricingConfig); err != nil {
			// If direct unmarshal fails, try double-encoded JSON (common with JSONB storage)
			var tempStr string
			if err2 := json.Unmarshal(action.PricingConfig, &tempStr); err2 == nil {
				// Now unmarshal the string to get the actual JSON object
				if err3 := json.Unmarshal([]byte(tempStr), &pricingConfig); err3 != nil {
					s.logger.WithError(ctx, err3).Warn("Failed to parse PricingConfig (double-encoded)")
				}
			} else {
				s.logger.WithError(ctx, err).Warn("Failed to parse PricingConfig")
			}
		}

		// Extract credits if we successfully parsed the config
		if pricingConfig != nil {
			if creditsMap, ok := pricingConfig["credits"].(map[string]interface{}); ok {
				if basic, ok := parsePricingCreditsValue(creditsMap["basic"]); ok {
					credits = basic
				}
			}
		}
	}

	// Cache in Redis for 1 hour
	if credits > 0 {
		_ = s.redisClient.Set(ctx, redisKey, fmt.Sprintf("%d", credits), time.Hour)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"actionID": actionID,
		"credits":  credits,
		"source":   "database",
	}).Debug("Retrieved action credits from database")

	return credits, nil
}

// ====================================================================================
// RUN CONDITIONS VALIDATION
// ====================================================================================

// maxLegacyRunConditionLength matches prerequisites.MaxConditionLength in services/workflow.
const maxLegacyRunConditionLength = 4096

// validateRunConditions validates run_conditions in a config
// - Parses as AdvancedFilter-like structure
// - Validates all referenced columnIds exist
// - Validates referenced columnIds have lower column order than current column
func (s *service) validateRunConditions(ctx context.Context, tableID string, currentColumnOrder int, runConditions interface{}) error {
	if runConditions == nil {
		return nil
	}

	// Handle empty string (legacy format - no condition)
	if strVal, ok := runConditions.(string); ok {
		if strVal == "" {
			return nil
		}
		// Legacy string format - no column order validation needed
		// as it uses a different condition syntax. The workflow evaluator refuses longer strings.
		if len(strVal) > maxLegacyRunConditionLength {
			return backendErrors.NewValidationError(fmt.Sprintf("run condition is longer than %d characters", maxLegacyRunConditionLength), nil)
		}
		l := lexer.New(strVal)
		p := parser.New(l)
		p.ParseProgram()
		if errs := p.Errors(); len(errs) > 0 {
			return backendErrors.NewValidationError(fmt.Sprintf("invalid run condition syntax: %s", strings.Join(errs, "; ")), nil)
		}
		return nil
	}

	// Parse as AdvancedFilter-like structure (map)
	var filterMap map[string]interface{}
	switch v := runConditions.(type) {
	case map[string]interface{}:
		filterMap = v
	default:
		// Try to marshal and unmarshal to convert to map
		bytes, err := json.Marshal(runConditions)
		if err != nil {
			return fmt.Errorf("invalid run_conditions format: %w", err)
		}
		if err := json.Unmarshal(bytes, &filterMap); err != nil {
			return fmt.Errorf("invalid run_conditions format: %w", err)
		}
	}

	// Empty filter map is valid (no conditions)
	if len(filterMap) == 0 {
		return nil
	}

	// Extract all column IDs from the filter
	columnIDs := s.extractColumnIDsFromRunConditionsFilter(filterMap)

	if len(columnIDs) == 0 {
		return nil
	}

	// Validate each referenced column
	for _, colID := range columnIDs {
		// Check column exists
		col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID)
		if err != nil || col == nil {
			return fmt.Errorf("run_conditions references non-existent column '%s'", colID)
		}

		// Check column order - referenced column must have lower order
		if col.ColumnOrder >= currentColumnOrder {
			return fmt.Errorf("run_conditions cannot reference column '%s' (order %d) - must reference columns with order < %d", colID, col.ColumnOrder, currentColumnOrder)
		}
	}

	return nil
}

// extractColumnIDsFromRunConditionsFilter extracts all columnIds from an AdvancedFilter-like map
func (s *service) extractColumnIDsFromRunConditionsFilter(filterMap map[string]interface{}) []string {
	columnIDSet := make(map[string]bool)

	// Extract from root conditions
	if conditions, ok := filterMap["conditions"].([]interface{}); ok {
		for _, cond := range conditions {
			if condMap, ok := cond.(map[string]interface{}); ok {
				if colID, ok := condMap["columnId"].(string); ok && colID != "" {
					columnIDSet[colID] = true
				}
			}
		}
	}

	// Extract from groups recursively
	if groups, ok := filterMap["groups"].([]interface{}); ok {
		s.extractColumnIDsFromRunConditionsGroups(groups, columnIDSet)
	}

	// Convert to slice
	columnIDs := make([]string, 0, len(columnIDSet))
	for id := range columnIDSet {
		columnIDs = append(columnIDs, id)
	}
	return columnIDs
}

// extractColumnIDsFromRunConditionsGroups recursively extracts column IDs from filter groups
func (s *service) extractColumnIDsFromRunConditionsGroups(groups []interface{}, columnIDSet map[string]bool) {
	for _, group := range groups {
		groupMap, ok := group.(map[string]interface{})
		if !ok {
			continue
		}

		// Extract from conditions in this group
		if conditions, ok := groupMap["conditions"].([]interface{}); ok {
			for _, cond := range conditions {
				if condMap, ok := cond.(map[string]interface{}); ok {
					if colID, ok := condMap["columnId"].(string); ok && colID != "" {
						columnIDSet[colID] = true
					}
				}
			}
		}

		// Recurse into nested groups
		if nestedGroups, ok := groupMap["groups"].([]interface{}); ok {
			s.extractColumnIDsFromRunConditionsGroups(nestedGroups, columnIDSet)
		}
	}
}

// validateRunConditionsInCreateConfigs validates run_conditions in all config types for column creation
func (s *service) validateRunConditionsInCreateConfigs(ctx context.Context, tableID string, columnOrder int, req *requests.CreateColumnRequest) error {
	configs := []map[string]interface{}{
		req.ProcessorConfig,
		req.DerivedConfig,
		req.DatasourceConfig,
		req.OutConfig,
	}

	for _, config := range configs {
		if config == nil {
			continue
		}
		runSettings, ok := config["run_settings"].(map[string]interface{})
		if !ok {
			continue
		}
		runConditions, exists := runSettings["run_conditions"]
		if !exists || runConditions == nil {
			continue
		}
		// Skip empty string
		if strVal, ok := runConditions.(string); ok && strVal == "" {
			continue
		}
		if err := s.validateRunConditions(ctx, tableID, columnOrder, runConditions); err != nil {
			return err
		}
	}
	return nil
}

// validateRunConditionsInUpdateConfigs validates run_conditions in all config types for column update
func (s *service) validateRunConditionsInUpdateConfigs(ctx context.Context, tableID string, columnOrder int, req *requests.UpdateColumnRequest) error {
	configs := []map[string]interface{}{
		req.ProcessorConfig,
		req.DerivedConfig,
		req.DatasourceConfig,
		req.OutConfig,
	}

	for _, config := range configs {
		if config == nil {
			continue
		}
		runSettings, ok := config["run_settings"].(map[string]interface{})
		if !ok {
			continue
		}
		runConditions, exists := runSettings["run_conditions"]
		if !exists || runConditions == nil {
			continue
		}
		// Skip empty string
		if strVal, ok := runConditions.(string); ok && strVal == "" {
			continue
		}
		if err := s.validateRunConditions(ctx, tableID, columnOrder, runConditions); err != nil {
			return err
		}
	}
	return nil
}

// ====================================================================================
// DERIVED CONFIG VALIDATION AND COLUMN NAME TO UUID SWAP
// ====================================================================================

// validateAndSwapDerivedConfigColumnNames validates formula syntax/types.
// Formula is expected to contain {{UUID}} references which are converted to {{columnName}} for validation.
// The original formula with UUIDs is kept as-is for storage.
func (s *service) validateAndSwapDerivedConfigColumnNames(ctx context.Context, tableID string, derivedConfig map[string]interface{}) (map[string]interface{}, error) {
	formula, ok := derivedConfig["formula"].(string)
	if !ok || formula == "" {
		return nil, fmt.Errorf("derived columns must have a non-empty formula in derivedConfig")
	}

	// Extract UUIDs from {{UUID}} patterns in the formula (reuse existing helper)
	columnUUIDs := s.extractColumnNamesFromFormula(formula)
	if len(columnUUIDs) == 0 {
		// No column references - still validate syntax
		validator := formulaValidator.New([]string{})
		validationResult := validator.Validate(formula)
		if !validationResult.Valid {
			var errMsgs []string
			for _, err := range validationResult.Errors {
				errMsgs = append(errMsgs, err.Message)
			}
			return nil, fmt.Errorf("formula validation failed: %s", strings.Join(errMsgs, "; "))
		}
		return derivedConfig, nil
	}

	// Fetch all columns for the table to build UUID → columnName map and type metadata
	columns, err := s.repo.GetAllTableColumns(ctx, tableID, "", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch table columns: %w", err)
	}

	columnUUIDToName := make(map[string]string)
	columnMetadata := make(map[string]string) // columnName → dataType for validator

	for i := range columns {
		col := &columns[i]
		columnUUIDToName[col.ID] = col.ColumnName
		dataType := col.DataType
		if dataType == "" {
			dataType = "text"
		}
		columnMetadata[col.ColumnName] = dataType
	}

	// Validate that all UUIDs in formula exist in the table
	var missingUUIDs []string
	for _, uuid := range columnUUIDs {
		if _, exists := columnUUIDToName[uuid]; !exists {
			missingUUIDs = append(missingUUIDs, uuid)
		}
	}
	if len(missingUUIDs) > 0 {
		return nil, fmt.Errorf("formula validation failed: Column UUIDs not found in table: %v", missingUUIDs)
	}

	// Convert formula from {{UUID}} to {{columnName}} for validation (reuse swap function with reversed map)
	formulaWithNames := s.swapColumnNamesToUUIDs(formula, columnUUIDToName)

	// Validate formula syntax and types using internal validator (with column names)
	validator := formulaValidator.NewWithMetadata(columnMetadata)
	validationResult := validator.Validate(formulaWithNames)
	if !validationResult.Valid {
		var errMsgs []string
		for _, err := range validationResult.Errors {
			errMsgs = append(errMsgs, err.Message)
		}
		return nil, fmt.Errorf("formula validation failed: %s", strings.Join(errMsgs, "; "))
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"original_formula":       formula,
		"formula_for_validation": formulaWithNames,
		"column_uuid_count":      len(columnUUIDs),
	}).Info("Validated derived formula with UUID references")

	// Return original config - formula already has UUIDs
	return derivedConfig, nil
}

// extractColumnNamesFromFormula extracts column names from {{columnName}} patterns
func (s *service) extractColumnNamesFromFormula(formula string) []string {
	re := regexp.MustCompile(`\{\{([^{}]+)\}\}`)
	matches := re.FindAllStringSubmatch(formula, -1)

	seen := make(map[string]bool)
	var names []string

	for _, match := range matches {
		if len(match) > 1 {
			name := strings.TrimSpace(match[1])
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}

	return names
}

// swapColumnNamesToUUIDs replaces {{columnName}} with {{uuid}} in the formula
func (s *service) swapColumnNamesToUUIDs(formula string, columnNameToUUID map[string]string) string {
	re := regexp.MustCompile(`\{\{([^{}]+)\}\}`)

	result := re.ReplaceAllStringFunc(formula, func(match string) string {
		// Extract column name from {{columnName}}
		inner := match[2 : len(match)-2]
		colName := strings.TrimSpace(inner)

		if uuid, exists := columnNameToUUID[colName]; exists {
			return fmt.Sprintf("{{%s}}", uuid)
		}
		return match // Keep original if not found (shouldn't happen after validation)
	})

	return result
}

// validateColumnLinksBelongToTable refuses a waterfall group or webhook config from another
// table: linking one would let this column read or change another workspace's setup.
func (s *service) validateColumnLinksBelongToTable(ctx context.Context, tableID string, waterfallGroupID, webhookConfigID *string) error {
	if waterfallGroupID != nil && *waterfallGroupID != "" {
		group, err := s.repo.GetWaterfallGroupByID(ctx, *waterfallGroupID)
		if err != nil || group == nil || group.TableInstanceID == nil || *group.TableInstanceID != tableID {
			return fmt.Errorf("waterfall group %s not found in this table", *waterfallGroupID)
		}
	}
	if webhookConfigID != nil && *webhookConfigID != "" {
		cfg, err := s.repo.GetWebhookConfigByIDUnscoped(ctx, *webhookConfigID)
		if err != nil || cfg == nil || cfg.TableInstanceID != tableID {
			return fmt.Errorf("webhook config %s not found in this table", *webhookConfigID)
		}
	}
	return nil
}

const columnSoftDeleteRetentionDays = 30

// ListDeletedTableColumns returns columns soft-deleted within the last 30 days for a table.
func (s *service) ListDeletedTableColumns(ctx context.Context, workspaceID, tableID string) ([]models.TableColumn, error) {
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get table: %w", err)
	}
	if table == nil {
		return nil, backendErrors.NewNotFoundError("table not found")
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -columnSoftDeleteRetentionDays)
	return s.repo.GetDeletedColumnsByTableID(ctx, tableID, cutoff)
}

// RestoreTableColumn restores a soft-deleted column within the 30-day retention window.
func (s *service) RestoreTableColumn(ctx context.Context, workspaceID, tableID, columnID string) (*models.TableColumn, error) {
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get table: %w", err)
	}
	if table == nil {
		return nil, backendErrors.NewNotFoundError("table not found")
	}

	col, err := s.repo.GetColumnByIDUnscoped(ctx, tableID, columnID)
	if err != nil {
		return nil, fmt.Errorf("failed to look up column: %w", err)
	}
	if col == nil {
		return nil, backendErrors.NewNotFoundError("column not found")
	}
	if !col.DeletedAt.Valid {
		return col, nil
	}

	cutoff := time.Now().UTC().AddDate(0, 0, -columnSoftDeleteRetentionDays)
	if col.DeletedAt.Time.Before(cutoff) {
		return nil, backendErrors.NewValidationError(
			fmt.Sprintf("column cannot be restored past the %d-day soft-delete retention window", columnSoftDeleteRetentionDays),
			nil,
		)
	}

	if err := s.validateRestoreNoCycle(ctx, tableID, workspaceID, col); err != nil {
		return nil, err
	}

	if err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := s.repo.RestoreTableColumn(txCtx, tableID, columnID); err != nil {
			return fmt.Errorf("failed to restore column: %w", err)
		}
		if len(col.DeletedMetadata) > 0 {
			if err := s.restoreColumnMetadataToTable(txCtx, table, columnID, col.DeletedMetadata); err != nil {
				return fmt.Errorf("failed to restore column metadata: %w", err)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	col.DeletedAt.Valid = false
	col.DeletedAt.Time = time.Time{}
	col.DeletedMetadata = nil
	return col, nil
}

func (s *service) validateRestoreNoCycle(ctx context.Context, tableID, workspaceID string, restored *models.TableColumn) error {
	existingCols, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return nil
	}
	adj := make(map[string][]string, len(existingCols)+1)
	addDeps := func(c *models.TableColumn) {
		for _, cfg := range []interface{}{c.ProcessorConfig, c.DerivedConfig, c.DatasourceConfig, c.OutConfig} {
			if cfg == nil {
				continue
			}
			m, pErr := s.parseJSONBToMap(cfg)
			if pErr != nil {
				continue
			}
			if rs, ok := m["run_settings"].(map[string]interface{}); ok {
				if deps, ok := rs["depends_on"].([]interface{}); ok {
					for _, d := range deps {
						if ds, ok := d.(string); ok && ds != "" {
							adj[c.ID] = append(adj[c.ID], ds)
						}
					}
				}
			}
		}
	}
	for i := range existingCols {
		if !existingCols[i].DeletedAt.Valid && existingCols[i].ID != restored.ID {
			addDeps(&existingCols[i])
		}
	}
	addDeps(restored)

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(adj))
	var hasCycle func(node string) bool
	hasCycle = func(node string) bool {
		if state[node] == visiting {
			return true
		}
		if state[node] == visited {
			return false
		}
		state[node] = visiting
		for _, dep := range adj[node] {
			if hasCycle(dep) {
				return true
			}
		}
		state[node] = visited
		return false
	}
	if hasCycle(restored.ID) {
		return backendErrors.NewDomainError("dag_cycle_detected", "restoring column would create a dependency cycle", 400, nil)
	}
	return nil
}

func (s *service) restoreColumnMetadataToTable(ctx context.Context, table *models.TableInstance, columnID string, rawMeta models.JSONBRaw) error {
	var snap struct {
		ColumnMappingEntry interface{}   `json:"columnMappingEntry"`
		ColumnKey          string        `json:"columnKey"`
		Nodes              []interface{} `json:"nodes"`
		Edges              []interface{} `json:"edges"`
	}
	if err := json.Unmarshal(rawMeta, &snap); err != nil {
		return err
	}
	updates := map[string]interface{}{}
	if snap.ColumnMappingEntry != nil {
		cmMap, err := s.parseJSONBToMap(table.ColumnMapping)
		if err != nil || cmMap == nil {
			cmMap = map[string]interface{}{}
		}
		if _, exists := cmMap[columnID]; !exists {
			cmMap[columnID] = snap.ColumnMappingEntry
			updates["columnMapping"] = cmMap
		}
	}
	if len(snap.Nodes) > 0 || len(snap.Edges) > 0 {
		gm, err := s.parseJSONBToMap(table.GraphStructure)
		if err != nil || gm == nil {
			gm = map[string]interface{}{}
		}
		if len(snap.Nodes) > 0 {
			nodes, _ := gm["nodes"].([]interface{})
			nodes = append(nodes, snap.Nodes...)
			gm["nodes"] = nodes
		}
		if len(snap.Edges) > 0 {
			edges, _ := gm["edges"].([]interface{})
			edges = append(edges, snap.Edges...)
			gm["edges"] = edges
		}
		updates["graphStructure"] = gm
	}
	if len(updates) > 0 {
		return s.repo.UpdateTable(ctx, table.ID, table.WorkspaceID, updates)
	}
	return nil
}
