package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/openai"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
)

var sensitiveCurlAuthHeaders = map[string]bool{
	"authorization": true,
	"x-api-key":     true,
	"api-key":       true,
	"x-auth-token":  true,
	"token":         true,
}

// stripAuthHeadersFromCurl returns a copy of parsedCurl with sensitive auth headers
// removed before sending cURL details to an external LLM prompt.
func stripAuthHeadersFromCurl(parsed *ParsedCurl) *ParsedCurl {
	if parsed == nil {
		return nil
	}
	sanitized := *parsed
	if len(parsed.Headers) > 0 {
		cleanHeaders := make(map[string]string, len(parsed.Headers))
		for k, v := range parsed.Headers {
			if sensitiveCurlAuthHeaders[strings.ToLower(strings.TrimSpace(k))] {
				continue
			}
			cleanHeaders[k] = v
		}
		sanitized.Headers = cleanHeaders
	}
	return &sanitized
}

func (s *service) validateActionWithBundleValidator(ctx context.Context, actionData *responses.ActionRegistryData, allowLegacyKeys bool) ([]string, []string) {
	if actionData == nil {
		return nil, nil
	}

	var allowedHosts []string
	var pkgAuthConfig map[string]any
	packageKey := strings.ToLower(strings.TrimSpace(actionData.PackageID))

	if s.repo != nil && actionData.PackageID != "" {
		if pkg, err := s.repo.GetPackageByID(ctx, actionData.PackageID); err == nil && pkg != nil {
			if strings.TrimSpace(pkg.PackageKey) != "" {
				packageKey = pkg.PackageKey
			}
			allowedHosts = extractPackageAllowedHosts(pkg)
			if len(pkg.AuthConfig) > 0 {
				_ = json.Unmarshal(pkg.AuthConfig, &pkgAuthConfig)
			}
		}
	}

	spec := &bundlevalidator.ActionSpec{
		ActionKey:              actionData.ActionKey,
		ActionName:             actionData.ActionName,
		DisplayName:            actionData.DisplayName,
		Description:            actionData.Description,
		RagDescription:         actionData.RagDescription,
		PackageKey:             packageKey,
		Type:                   actionData.Type,
		Version:                actionData.Version,
		IconURL:                actionData.IconURL,
		DocumentationURL:       actionData.DocumentationURL,
		Categories:             actionData.Categories,
		DataSemanticType:       actionData.DataSemanticType,
		OutputsMultipleResults: actionData.OutputsMultipleResults,
		IsAsync:                actionData.IsAsync,
		IsPublic:               actionData.IsPublic,
		IsActive:               actionData.IsActive,
		MaxLatencyMs:           actionData.MaxLatencyMs,
	}

	if len(actionData.InputParameterSchema) > 0 {
		if raw, err := json.Marshal(actionData.InputParameterSchema); err == nil {
			_ = json.Unmarshal(raw, &spec.InputParameterSchema)
		}
	}
	if len(actionData.OutputParameterSchema) > 0 {
		if raw, err := json.Marshal(actionData.OutputParameterSchema); err == nil {
			_ = json.Unmarshal(raw, &spec.OutputParameterSchema)
		}
	}
	if len(actionData.ActionConfig) > 0 {
		_ = json.Unmarshal(actionData.ActionConfig, &spec.ActionConfig)
	}
	if len(actionData.PricingConfig) > 0 {
		_ = json.Unmarshal(actionData.PricingConfig, &spec.PricingConfig)
	}
	if len(actionData.ActionLabels) > 0 {
		_ = json.Unmarshal(actionData.ActionLabels, &spec.ActionLabels)
	}
	if len(actionData.PollingConfig) > 0 {
		_ = json.Unmarshal(actionData.PollingConfig, &spec.PollingConfig)
	}

	res := bundlevalidator.ValidateAction(spec, allowedHosts, bundlevalidator.Options{
		AllowNonAPIActionTypes: true,
		AllowLegacyKeys:        allowLegacyKeys,
		PackageAuthConfig:      pkgAuthConfig,
	})
	return formatBundleDiagnostics(res.Errors), formatBundleDiagnostics(res.Warnings)
}

// GenerateAction generates an ActionRegistry from a curl command and API response
func (s *service) GenerateAction(ctx context.Context, req *requests.GenerateActionRequest) (*responses.GenerateActionResponse, error) {
	s.logger.Info(ctx, "GenerateAction started", "packageId", req.PackageID)

	// Parse curl command
	s.logger.Debug(ctx, "Parsing curl command")
	parsedCurl, err := ParseCurlCommand(req.CurlCommand)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse curl command")
		return &responses.GenerateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to parse curl command: %s", err.Error())},
		}, nil
	}
	s.logger.Debug(ctx, "Curl command parsed successfully", "method", parsedCurl.Method, "url", parsedCurl.URL)

	// Parse API response
	s.logger.Debug(ctx, "Parsing API response")
	parsedResponse, err := ParseAPIResponse(req.ApiResponse)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse API response")
		return &responses.GenerateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to parse API response: %s", err.Error())},
		}, nil
	}
	s.logger.Debug(ctx, "API response parsed successfully", "isJson", parsedResponse.IsJSON)

	// Build overrides map
	var overrides map[string]interface{}
	if req.Overrides != nil {
		overrides = make(map[string]interface{})
		if req.Overrides.ActionKey != "" {
			overrides["actionKey"] = req.Overrides.ActionKey
		}
		if req.Overrides.DisplayName != "" {
			overrides["displayName"] = req.Overrides.DisplayName
		}
		if req.Overrides.Description != "" {
			overrides["description"] = req.Overrides.Description
		}
		if len(req.Overrides.Categories) > 0 {
			overrides["categories"] = req.Overrides.Categories
		}
	}

	// Build prompt
	s.logger.Debug(ctx, "Building generation prompt")

	// Fetch package info from DB for context
	var packageInfo *models.ActionPackage
	if req.PackageID != "" {
		pkg, err := s.repo.GetPackageByID(ctx, req.PackageID)
		if err == nil {
			packageInfo = pkg
			s.logger.Debug(ctx, "Package fetched for prompt context", "packageKey", pkg.PackageKey)
		} else {
			s.logger.Warn(ctx, "Could not fetch package for prompt context", "packageId", req.PackageID)
		}
	}

	// Fetch one existing action from same package as example
	var exampleAction *models.ActionRegistry
	if req.PackageID != "" {
		actions, err := s.repo.GetActionsByPackageID(ctx, req.PackageID)
		if err == nil && len(actions) > 0 {
			exampleAction = &actions[0]
			s.logger.Debug(ctx, "Using existing action as example", "actionKey", exampleAction.ActionKey)
		}
	}

	prompt := BuildGeneratePrompt(stripAuthHeadersFromCurl(parsedCurl), parsedResponse, req.PackageID, overrides, packageInfo, exampleAction)

	// Call OpenAI API
	openAIClient := clients.NewOpenAIClient(s.config.OpenAIAPIKey, s.config.OpenAIModelAdmin)
	s.logger.Info(ctx, "Calling OpenAI API", "model", s.config.OpenAIModelAdmin)
	openAIResponse, err := openAIClient.GenerateContent(ctx, prompt)
	if err != nil {
		s.logger.WithError(ctx, err).Error("OpenAI API call failed")
		return &responses.GenerateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to generate ActionRegistry: %s", err.Error())},
		}, nil
	}
	s.logger.Debug(ctx, "OpenAI API call successful", "responseLength", len(openAIResponse))

	// Parse JSON response
	var actionData responses.ActionRegistryData
	if err := json.Unmarshal([]byte(openAIResponse), &actionData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse OpenAI response as JSON")
		return &responses.GenerateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to parse OpenAI response as JSON: %s", err.Error())},
		}, nil
	}

	// Ensure packageId is set
	actionData.PackageID = req.PackageID

	// Apply overrides if provided
	if req.Overrides != nil {
		if req.Overrides.ActionKey != "" {
			actionData.ActionKey = req.Overrides.ActionKey
			actionData.ActionName = req.Overrides.ActionKey
		}
		if req.Overrides.DisplayName != "" {
			actionData.DisplayName = req.Overrides.DisplayName
		}
		if req.Overrides.Description != "" {
			actionData.Description = req.Overrides.Description
		}
		if len(req.Overrides.Categories) > 0 {
			actionData.Categories = req.Overrides.Categories
		}
	}

	// Validate generated data
	s.logger.Debug(ctx, "Validating generated ActionRegistry data")
	validation := ValidateActionRegistry(&actionData)

	response := &responses.GenerateActionResponse{
		Success:  validation.IsValid,
		Errors:   validation.Errors,
		Warnings: validation.Warnings,
	}

	if validation.IsValid {
		response.Data = &actionData
		s.logger.Info(ctx, "ActionRegistry generated successfully", "actionKey", actionData.ActionKey)
	} else {
		s.logger.Warn(ctx, "ActionRegistry validation failed", "errors", validation.Errors)
		// Note: Errors are already in response.Errors, will be sent to client
	}

	return response, nil
}

// EditActionJson edits an existing ActionRegistry JSON based on natural language instruction
func (s *service) EditActionJson(ctx context.Context, req *requests.EditActionJsonRequest) (*responses.EditActionJsonResponse, error) {
	s.logger.Info(ctx, "EditActionJson started")

	// Parse current JSON
	var currentJSON map[string]interface{}
	if err := json.Unmarshal(req.CurrentJson, &currentJSON); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse currentJson")
		return &responses.EditActionJsonResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("currentJson must be a valid JSON object: %s", err.Error())},
		}, nil
	}

	// Validate required fields in currentJson
	packageID, hasPackageID := currentJSON["packageId"].(string)
	actionKey, hasActionKey := currentJSON["actionKey"].(string)

	if !hasPackageID || !hasActionKey {
		s.logger.Error(ctx, "Missing required fields in currentJson")
		return &responses.EditActionJsonResponse{
			Success: false,
			Errors:  []string{"currentJson must contain packageId and actionKey"},
		}, nil
	}

	s.logger.Debug(ctx, "Current JSON validated", "packageId", packageID, "actionKey", actionKey)

	// Build edit prompt
	s.logger.Debug(ctx, "Building edit prompt ")
	prompt := BuildEditPrompt(currentJSON, req.Instruction)

	// Call OpenAI API
	openAIClient := clients.NewOpenAIClient(s.config.OpenAIAPIKey, s.config.OpenAIModelAdmin)
	s.logger.Info(ctx, "Calling OpenAI API for edit", "model", s.config.OpenAIModelAdmin)
	openAIResponse, err := openAIClient.GenerateContent(ctx, prompt)
	if err != nil {
		s.logger.WithError(ctx, err).Error("OpenAI API call failed for edit")
		return &responses.EditActionJsonResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to edit ActionRegistry: %s", err.Error())},
		}, nil
	}
	s.logger.Debug(ctx, "OpenAI API call successful for edit")

	// Parse JSON response
	var editedData responses.ActionRegistryData
	if err := json.Unmarshal([]byte(openAIResponse), &editedData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse edited JSON")
		return &responses.EditActionJsonResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to parse OpenAI edit response as JSON: %s", err.Error())},
		}, nil
	}

	// Ensure packageId is preserved
	if editedData.PackageID != packageID {
		s.logger.Warn(ctx, "PackageId was changed in edit, restoring original", "original", packageID, "edited", editedData.PackageID)
		editedData.PackageID = packageID
	}

	// Validate edited data
	s.logger.Debug(ctx, "Validating edited ActionRegistry data")
	validation := ValidateActionRegistry(&editedData)

	response := &responses.EditActionJsonResponse{
		Success:  validation.IsValid,
		Errors:   validation.Errors,
		Warnings: validation.Warnings,
	}

	if validation.IsValid {
		response.Data = &editedData
		s.logger.Info(ctx, "ActionRegistry edited successfully", "actionKey", editedData.ActionKey)
	} else {
		s.logger.Warn(ctx, "Edited ActionRegistry validation failed", "errors", validation.Errors)
	}

	return response, nil
}

// SaveAction saves an ActionRegistry to the database with comprehensive validation
func (s *service) SaveAction(ctx context.Context, req *requests.SaveActionRequest) (*responses.SaveActionResponse, error) {
	s.logger.Info(ctx, "SaveAction started")

	// Parse action data
	var actionData responses.ActionRegistryData
	if err := json.Unmarshal(req.ActionData, &actionData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse actionData")
		return &responses.SaveActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("actionData must be a valid JSON object: %s", err.Error())},
		}, nil
	}

	// Validate action data with enhanced validation
	s.logger.Debug(ctx, "Validating action data for database save")
	validation := ValidateActionRegistryForSave(&actionData)

	// Run bundlevalidator security & schema checks (AllowNonAPIActionTypes for admin CRUD)
	if bvErrs, bvWarns := s.validateActionWithBundleValidator(ctx, &actionData, false); len(bvErrs) > 0 || len(bvWarns) > 0 {
		validation.Warnings = append(validation.Warnings, bvWarns...)
		if len(bvErrs) > 0 {
			validation.Errors = append(validation.Errors, bvErrs...)
			validation.IsValid = false
		}
	}

	// Validate selectConfig references (actionId, labelPath, valuePath) exist in DB
	if validation.IsValid {
		selectConfigErrors := s.validateSelectConfigReferences(ctx, &actionData)
		if len(selectConfigErrors) > 0 {
			validation.Errors = append(validation.Errors, selectConfigErrors...)
			validation.IsValid = false
		}
	}

	if !validation.IsValid {
		s.logger.Warn(ctx, "Action validation failed", "errors", validation.Errors)
		return &responses.SaveActionResponse{
			Success:  false,
			Errors:   validation.Errors,
			Warnings: validation.Warnings,
		}, nil
	}

	// Convert ActionRegistryData to models.ActionRegistry
	action, err := ConvertToActionRegistryModel(&actionData)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to convert action data to model")
		return &responses.SaveActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to convert action data: %s", err.Error())},
		}, nil
	}

	// Save to database
	s.logger.Info(ctx, "Saving action to database", "actionKey", action.ActionKey)
	if err := s.repo.CreateAction(ctx, action); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to save action to database")

		// Check if it's a duplicate key error
		if err.Error() == fmt.Sprintf("action with actionKey '%s' already exists", action.ActionKey) {
			return &responses.SaveActionResponse{
				Success: false,
				Errors:  []string{fmt.Sprintf("An action with actionKey '%s' already exists in the database", action.ActionKey)},
			}, nil
		}

		return &responses.SaveActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to save action to database: %s", err.Error())},
		}, nil
	}

	// Save action search metadata and sync the action into the correct v2 qdrant collection.
	s.refreshActionSearchIndex(ctx, action.ID, true)

	s.logger.Info(ctx, "Action saved successfully", "actionId", action.ID, "actionKey", action.ActionKey)

	response := &responses.SaveActionResponse{
		Success:  true,
		ActionID: action.ID,
		Warnings: validation.Warnings,
	}

	return response, nil
}

// UpdateAction updates an existing ActionRegistry in the database
func (s *service) UpdateAction(ctx context.Context, actionID string, req *requests.UpdateActionRequest) (*responses.UpdateActionResponse, error) {
	s.logger.Info(ctx, "UpdateAction started", "actionId", actionID)

	// Verify action exists
	existingAction, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		if err.Error() == "action not found" {
			return &responses.UpdateActionResponse{
				Success: false,
				Errors:  []string{"Action not found"},
			}, nil
		}
		s.logger.WithError(ctx, err).Error("Failed to get action by ID")
		return &responses.UpdateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to get action: %s", err.Error())},
		}, nil
	}

	// Parse action data
	var actionData responses.ActionRegistryData
	if err := json.Unmarshal(req.ActionData, &actionData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse actionData")
		return &responses.UpdateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("actionData must be a valid JSON object: %s", err.Error())},
		}, nil
	}

	// Validate action data
	s.logger.Debug(ctx, "Validating action data for update")
	validation := ValidateActionRegistryForSave(&actionData)

	// Run bundlevalidator security & schema checks (AllowNonAPIActionTypes & AllowLegacyKeys for updates)
	if bvErrs, bvWarns := s.validateActionWithBundleValidator(ctx, &actionData, true); len(bvErrs) > 0 || len(bvWarns) > 0 {
		validation.Warnings = append(validation.Warnings, bvWarns...)
		if len(bvErrs) > 0 {
			validation.Errors = append(validation.Errors, bvErrs...)
			validation.IsValid = false
		}
	}

	// Validate selectConfig references (actionId, labelPath, valuePath) exist in DB
	if validation.IsValid {
		selectConfigErrors := s.validateSelectConfigReferences(ctx, &actionData)
		if len(selectConfigErrors) > 0 {
			validation.Errors = append(validation.Errors, selectConfigErrors...)
			validation.IsValid = false
		}
	}

	if !validation.IsValid {
		s.logger.Warn(ctx, "Action validation failed", "errors", validation.Errors)
		return &responses.UpdateActionResponse{
			Success:  false,
			Errors:   validation.Errors,
			Warnings: validation.Warnings,
		}, nil
	}

	// Convert ActionRegistryData to models.ActionRegistry
	action, err := ConvertToActionRegistryModel(&actionData)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to convert action data to model")
		return &responses.UpdateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to convert action data: %s", err.Error())},
		}, nil
	}

	// Preserve the original ID
	action.ID = existingAction.ID

	// Update in database
	s.logger.Info(ctx, "Updating action in database", "actionId", action.ID, "actionKey", action.ActionKey)
	if err := s.repo.UpdateAction(ctx, actionID, action); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update action in database")

		// Check if it's a duplicate key error
		if err.Error() == fmt.Sprintf("action with actionKey '%s' already exists", action.ActionKey) {
			return &responses.UpdateActionResponse{
				Success: false,
				Errors:  []string{fmt.Sprintf("An action with actionKey '%s' already exists in the database", action.ActionKey)},
			}, nil
		}

		return &responses.UpdateActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to update action in database: %s", err.Error())},
		}, nil
	}

	// Always refresh qdrant membership on update so stale bucket placement is removed.
	// ragDescription regeneration is only needed when semantic fields changed.
	regenerateRagDescription := s.shouldRegenerateRagDescription(existingAction, action)
	if regenerateRagDescription {
		s.logger.Info(ctx, "Semantic fields changed, regenerating ragDescription before qdrant v2 sync", "actionId", action.ID)
	} else {
		s.logger.Info(ctx, "No semantic changes detected, reusing existing ragDescription for qdrant v2 sync", "actionId", action.ID)
	}
	s.refreshActionSearchIndex(ctx, action.ID, regenerateRagDescription)

	s.logger.Info(ctx, "Action updated successfully", "actionId", action.ID, "actionKey", action.ActionKey)

	response := &responses.UpdateActionResponse{
		Success:  true,
		ActionID: action.ID,
		Data:     responses.ToActionResponseForAdmin(responses.ToActionResponse(action)),
		Warnings: validation.Warnings,
	}

	return response, nil
}

// validateSelectConfigReferences validates that selectConfig.actionId references
// an existing action and that labelPath/valuePath reference valid output fields
func (s *service) validateSelectConfigReferences(ctx context.Context, data *responses.ActionRegistryData) []string {
	var errs []string

	if data.InputParameterSchema == nil {
		return errs
	}

	for i, param := range data.InputParameterSchema {
		if param.Type != "dynamic_select" || param.SelectConfig == nil || param.SelectConfig.ActionID == "" {
			continue
		}

		// Check that the referenced action exists
		referencedAction, err := s.repo.GetActionByID(ctx, param.SelectConfig.ActionID)
		if err != nil {
			errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.actionId: action '%s' not found", i, param.SelectConfig.ActionID))
			continue
		}

		// Parse the referenced action's output parameter schema
		if len(referencedAction.OutputParameterSchema) == 0 {
			errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.actionId: action '%s' has no output parameters", i, param.SelectConfig.ActionID))
			continue
		}

		// Use parseJSONArray to handle various JSON encoding formats
		outputParams, err := s.parseJSONArray(referencedAction.OutputParameterSchema)
		if err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to parse referenced action output schema",
				"actionId", param.SelectConfig.ActionID,
				"rawSchema", string(referencedAction.OutputParameterSchema))
			errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.actionId: failed to parse output schema of action '%s': %v", i, param.SelectConfig.ActionID, err))
			continue
		}

		if len(outputParams) == 0 {
			errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.actionId: action '%s' has no valid output parameters", i, param.SelectConfig.ActionID))
			continue
		}

		// Build set of valid output field names
		validOutputNames := make(map[string]bool)
		validOutputList := []string{}

		for _, op := range outputParams {
			if name, ok := op["name"].(string); ok && name != "" {
				validOutputNames[name] = true
				validOutputList = append(validOutputList, name)
			}
			if outputPath, ok := op["outputPath"].(string); ok && outputPath != "" {
				validOutputNames[outputPath] = true
				validOutputList = append(validOutputList, outputPath)
			}
		}

		// Validate labelPath - skip if it's a JSONPath expression (starts with $.)
		if param.SelectConfig.LabelPath == "" {
			errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.labelPath: cannot be empty", i))
		} else if !strings.HasPrefix(param.SelectConfig.LabelPath, "$.") {
			if !validOutputNames[param.SelectConfig.LabelPath] {
				errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.labelPath: '%s' does not match any output parameter of action '%s'. Valid fields: %v",
					i, param.SelectConfig.LabelPath, param.SelectConfig.ActionID, validOutputList))
			}
		}

		// Validate valuePath - skip if it's a JSONPath expression (starts with $.)
		if param.SelectConfig.ValuePath == "" {
			errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.valuePath: cannot be empty", i))
		} else if !strings.HasPrefix(param.SelectConfig.ValuePath, "$.") {
			if !validOutputNames[param.SelectConfig.ValuePath] {
				errs = append(errs, fmt.Sprintf("inputParameterSchema[%d].selectConfig.valuePath: '%s' does not match any output parameter of action '%s'. Valid fields: %v",
					i, param.SelectConfig.ValuePath, param.SelectConfig.ActionID, validOutputList))
			}
		}
	}

	return errs
}

// parseJSONArray parses a JSON array which can be encoded in various formats
// Handles: json.RawMessage, []byte, string, double-encoded strings
func (s *service) parseJSONArray(data interface{}) ([]map[string]interface{}, error) {
	if data == nil {
		return nil, nil
	}

	// If it's already an array of maps, return it
	if arr, ok := data.([]map[string]interface{}); ok {
		return arr, nil
	}

	// Extract string representation
	var dataStr string
	switch v := data.(type) {
	case []byte:
		dataStr = string(v)
	case string:
		dataStr = v
	case json.RawMessage:
		dataStr = string(v)
	case models.JSONBRaw:
		// Handle models.JSONBRaw which is an alias for json.RawMessage
		dataStr = string(v)
	default:
		return nil, fmt.Errorf("unsupported type for array: %T", data)
	}

	if dataStr == "" {
		return nil, nil
	}

	// Try to parse as array first
	var result []map[string]interface{}
	if err := json.Unmarshal([]byte(dataStr), &result); err == nil {
		return result, nil
	}

	// Handle potentially multiple levels of JSON string encoding
	currentStr := dataStr
	for range 3 { // Try up to 3 levels of unwrapping
		var jsonStr string
		if err := json.Unmarshal([]byte(currentStr), &jsonStr); err == nil {
			if err := json.Unmarshal([]byte(jsonStr), &result); err == nil {
				return result, nil
			}
			currentStr = jsonStr
		} else {
			break
		}
	}

	return nil, fmt.Errorf("failed to parse data as JSON array: %s", dataStr)
}

// GenerateRagDescription generates a search-optimized RAG description using GPT-4o-mini.
// When OPENAI_API_KEY is not configured, it falls back to the action description so saves never fail.
func (s *service) GenerateRagDescription(ctx context.Context, actionData *responses.ActionRegistryData) (string, error) {
	if s.config == nil || strings.TrimSpace(s.config.OpenAIAPIKey) == "" || s.pkgOpenAIClient == nil {
		fallback := strings.TrimSpace(actionData.Description)
		if fallback == "" {
			fallback = strings.TrimSpace(actionData.DisplayName)
		}
		return fallback, nil
	}

	// Build the prompt with action metadata
	prompt := fmt.Sprintf(`Generate a search-optimized RAG description for this action:

Action Name: %s
Display Name: %s
Description: %s
Categories: %s
Data Semantic Types: %s

Input Parameters:
%s

Output Fields:
%s

Generate a comprehensive, search-optimized description (5-6 lines) that includes:
- What the action does (purpose and functionality)
- Key input parameters and their purpose
- Output data and semantic types
- Use cases and categories

Write in clear, professional language optimized for semantic search.`,
		actionData.ActionName,
		actionData.DisplayName,
		actionData.Description,
		strings.Join(actionData.Categories, ", "),
		strings.Join(actionData.DataSemanticType, ", "),
		s.formatInputParameters(actionData.InputParameterSchema),
		s.formatOutputFields(actionData.OutputParameterSchema),
	)

	// Call OpenAI with GPT-4o-mini via pkgOpenAIClient (no json_object response format)
	systemPrompt := `You are a technical writer creating search-optimized descriptions for API actions.
Generate a concise, comprehensive description that includes the action's purpose, inputs, outputs, and use cases.
Keep the description between 200-500 words.
Write in clear, professional language optimized for semantic search.
Return only the description text, no extra formatting or markdown.`

	resp, err := s.pkgOpenAIClient.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: "gpt-4o-mini",
		Messages: []openai.ChatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.3,
		MaxTokens:   800,
	})
	if err != nil {
		return "", fmt.Errorf("failed to generate RAG description: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("OpenAI returned no choices for RAG description")
	}

	return strings.TrimSpace(resp.Choices[0].Message.Content), nil
}

// formatInputParameters formats input parameter schema for the prompt
func (s *service) formatInputParameters(inputParams []responses.InputParameter) string {
	if len(inputParams) == 0 {
		return "No input parameters"
	}

	var result strings.Builder
	for _, param := range inputParams {
		optional := ""
		if param.Optional {
			optional = " (optional)"
		}
		fmt.Fprintf(&result, "- %s (%s%s): %s\n", param.Name, param.Type, optional, param.Description)
	}

	return result.String()
}

// formatOutputFields formats output parameter schema for the prompt
func (s *service) formatOutputFields(outputParams []responses.OutputParameter) string {
	if len(outputParams) == 0 {
		return "No output fields"
	}

	var result strings.Builder
	for _, param := range outputParams {
		displayName := param.DisplayName
		if displayName == "" {
			displayName = param.Name
		}
		semanticType := param.DataSemanticType
		if semanticType == "" {
			semanticType = "unknown"
		}
		fmt.Fprintf(&result, "- %s (%s): %s\n", param.Name, semanticType, displayName)
	}

	return result.String()
}

// shouldRegenerateRagDescription determines if an update requires new ragDescription
// Only regenerate if semantically meaningful fields changed
func (s *service) shouldRegenerateRagDescription(old, new *models.ActionRegistry) bool {
	// Fields that SHOULD trigger regeneration (semantically meaningful):
	if old.ActionName != new.ActionName ||
		old.DisplayName != new.DisplayName ||
		!stringPtrEqual(old.Description, new.Description) ||
		!stringPtrEqual(old.Type, new.Type) ||
		!stringArrayEqual(old.DataSemanticType, new.DataSemanticType) ||
		!stringArrayEqual(old.Categories, new.Categories) ||
		!jsonEqual(old.InputParameterSchema, new.InputParameterSchema) ||
		!jsonEqual(old.OutputParameterSchema, new.OutputParameterSchema) ||
		!jsonEqual(old.ActionLabels, new.ActionLabels) ||
		!jsonEqual(old.ActionConfig, new.ActionConfig) ||
		old.OutputsMultipleResults != new.OutputsMultipleResults {
		return true
	}

	// Fields that should NOT trigger regeneration (metadata/config only):
	// - actionKey, packageId, organizationId, version
	// - iconUrl, documentationUrl, lambdaArn
	// - executionTimeoutSeconds, pricingConfig
	// - isAsync, isPublic, isActive, maxLatencyMs
	// - createdAt, updatedAt

	return false
}

// convertActionToData converts models.ActionRegistry to responses.ActionRegistryData.
// Returns an error if any JSON schema field cannot be unmarshalled.
func (s *service) convertActionToData(action *models.ActionRegistry) (*responses.ActionRegistryData, error) {
	data := &responses.ActionRegistryData{
		ActionKey:              action.ActionKey,
		ActionName:             action.ActionName,
		DisplayName:            action.DisplayName,
		Categories:             action.Categories,
		DataSemanticType:       action.DataSemanticType,
		Version:                action.Version,
		ID:                     action.ID,
		MaxLatencyMs:           action.MaxLatencyMs,
		UsageCount:             action.UsageCount,
		IsPublic:               &action.IsPublic,
		IsActive:               &action.IsActive,
		OutputsMultipleResults: action.OutputsMultipleResults,
		IsAsync:                action.IsAsync,
	}

	if !action.CreatedAt.IsZero() {
		data.CreatedAt = action.CreatedAt.UTC().Format(time.RFC3339)
	}

	if !action.UpdatedAt.IsZero() {
		data.UpdatedAt = action.UpdatedAt.UTC().Format(time.RFC3339)
	}

	if action.DocumentationURL != nil {
		data.DocumentationURL = *action.DocumentationURL
	}

	if action.OrganizationID != nil {
		data.OrganizationID = *action.OrganizationID
	}

	if action.Description != nil {
		data.Description = *action.Description
	}

	if action.RagDescription != nil {
		data.RagDescription = *action.RagDescription
	}

	if action.Type != nil {
		data.Type = *action.Type
	}

	if action.PackageID != nil {
		data.PackageID = *action.PackageID
	}

	if action.IconURL != nil {
		data.IconURL = *action.IconURL
	}

	// Unmarshal JSON fields
	if len(action.InputParameterSchema) > 0 {
		var inputParams []responses.InputParameter
		if err := json.Unmarshal(action.InputParameterSchema, &inputParams); err != nil {
			return nil, fmt.Errorf("failed to unmarshal InputParameterSchema: %w", err)
		}
		data.InputParameterSchema = inputParams
	}

	if len(action.OutputParameterSchema) > 0 {
		var outputParams []responses.OutputParameter
		if err := json.Unmarshal(action.OutputParameterSchema, &outputParams); err != nil {
			return nil, fmt.Errorf("failed to unmarshal OutputParameterSchema: %w", err)
		}
		data.OutputParameterSchema = outputParams
	}

	if len(action.ActionConfig) > 0 {
		data.ActionConfig = json.RawMessage(action.ActionConfig)
	}

	if len(action.ActionLabels) > 0 {
		data.ActionLabels = json.RawMessage(action.ActionLabels)
	}

	if len(action.PricingConfig) > 0 {
		data.PricingConfig = json.RawMessage(action.PricingConfig)
	}

	if len(action.PollingConfig) > 0 {
		data.PollingConfig = json.RawMessage(action.PollingConfig)
	}

	return data, nil
}

// ValidateActionData validates an ActionRegistry without saving it to the database
func (s *service) ValidateActionData(ctx context.Context, req *requests.ValidateActionRequest) (*responses.ValidateActionResponse, error) {
	s.logger.Info(ctx, "ValidateActionData started")

	// Parse action data
	var actionData responses.ActionRegistryData
	if err := json.Unmarshal(req.ActionData, &actionData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse actionData for validation")
		return &responses.ValidateActionResponse{
			IsValid: false,
			Errors:  []string{fmt.Sprintf("actionData must be a valid JSON object: %s", err.Error())},
		}, nil
	}

	// Run save-level validation
	validation := ValidateActionRegistryForSave(&actionData)

	// Run bundlevalidator security & schema checks
	if bvErrs, bvWarns := s.validateActionWithBundleValidator(ctx, &actionData, false); len(bvErrs) > 0 || len(bvWarns) > 0 {
		validation.Warnings = append(validation.Warnings, bvWarns...)
		if len(bvErrs) > 0 {
			validation.Errors = append(validation.Errors, bvErrs...)
			validation.IsValid = false
		}
	}

	// Validate selectConfig references
	if validation.IsValid {
		selectConfigErrors := s.validateSelectConfigReferences(ctx, &actionData)
		if len(selectConfigErrors) > 0 {
			validation.Errors = append(validation.Errors, selectConfigErrors...)
			validation.IsValid = false
		}
	}

	s.logger.Info(ctx, "ValidateActionData completed", "isValid", validation.IsValid, "errorCount", len(validation.Errors))

	return &responses.ValidateActionResponse{
		IsValid:  validation.IsValid,
		Errors:   validation.Errors,
		Warnings: validation.Warnings,
	}, nil
}

// CloneAction clones an existing action by ID and returns the cloned data
func (s *service) CloneAction(ctx context.Context, actionID string) (*responses.CloneActionResponse, error) {
	s.logger.Info(ctx, "CloneAction started", "actionId", actionID)

	// Fetch existing action
	action, err := s.GetActionByID(ctx, actionID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get action by ID for clone")
		return &responses.CloneActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to get action: %s", err.Error())},
		}, nil
	}

	// Convert to data format
	data, err := s.convertActionToData(action)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to convert action to data for clone")
		return &responses.CloneActionResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to convert action data: %s", err.Error())},
		}, nil
	}

	// Modify cloned data
	data.ActionKey += "-copy"
	data.ActionName += "-copy"
	data.DisplayName += " (Copy)"
	data.RagDescription = ""

	s.logger.Info(ctx, "Action cloned successfully", "originalActionId", actionID, "clonedActionKey", data.ActionKey)

	return &responses.CloneActionResponse{
		Success: true,
		Data:    data,
	}, nil
}

// BatchGenerateActions generates multiple actions concurrently with a concurrency limit
func (s *service) BatchGenerateActions(ctx context.Context, req *requests.BatchGenerateActionsRequest) (*responses.BatchGenerateResponse, error) {
	s.logger.Info(ctx, "BatchGenerateActions started", "count", len(req.Actions))

	results := make([]responses.BatchResult, len(req.Actions))
	var wg sync.WaitGroup
	sem := semaphore.NewWeighted(5)

	for i, action := range req.Actions {
		wg.Add(1)
		go func(idx int, act requests.GenerateActionRequest) {
			defer wg.Done()

			if err := sem.Acquire(ctx, 1); err != nil {
				results[idx] = responses.BatchResult{
					Index:   idx,
					Success: false,
					Errors:  []string{fmt.Sprintf("Failed to acquire semaphore: %s", err.Error())},
				}
				return
			}
			defer sem.Release(1)

			resp, err := s.GenerateAction(ctx, &act)
			if err != nil {
				results[idx] = responses.BatchResult{
					Index:   idx,
					Success: false,
					Errors:  []string{err.Error()},
				}
				return
			}

			results[idx] = responses.BatchResult{
				Index:   idx,
				Success: resp.Success,
				Data:    resp.Data,
				Errors:  resp.Errors,
			}
		}(i, action)
	}

	wg.Wait()

	succeeded := 0
	failed := 0
	for _, r := range results {
		if r.Success {
			succeeded++
		} else {
			failed++
		}
	}

	s.logger.Info(ctx, "BatchGenerateActions completed", "total", len(req.Actions), "succeeded", succeeded, "failed", failed)

	return &responses.BatchGenerateResponse{
		TotalRequested: len(req.Actions),
		Succeeded:      succeeded,
		Failed:         failed,
		Results:        results,
	}, nil
}
