package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// ==================== PROMPT OPERATIONS ====================

// GetPromptsByWorkspace retrieves all prompts for a workspace with pagination and optional filters
func (s *service) GetPromptsByWorkspace(ctx context.Context, workspaceID string, userID string, req *requests.ListPromptsQuery) (*responses.PromptListResponse, error) {
	// Set defaults
	req.SetDefaults()

	// Handle isFavorite filter - get favorite IDs first if needed
	var favoriteIDs []string
	if req.IsFavorite != nil && *req.IsFavorite {
		// Get favorite prompt IDs
		var err error
		favoriteIDs, err = s.repo.GetFavoriteItemIDs(ctx, userID, workspaceID, models.FavoriteItemTypePrompt)
		if err != nil {
			s.logger.WithError(ctx, err).Error("Failed to get favorite prompt IDs")
			return nil, backenderr.NewInternalError("Failed to get favorite prompts", err)
		}
		if len(favoriteIDs) == 0 {
			// No favorites, return empty response
			return &responses.PromptListResponse{
				Data: []responses.PromptListItemResponse{},
				Pagination: responses.PaginationResponse{
					Page:       req.Page,
					Limit:      req.Limit,
					Total:      0,
					TotalPages: 0,
				},
			}, nil
		}
	}

	// Get prompts from repository (including system prompts from TEXAU_WORKSPACE_ID)
	prompts, total, err := s.repo.GetPromptsByWorkspace(
		ctx,
		workspaceID,
		s.config.TexauWorkspaceID,
		req.Page,
		req.Limit,
		req.Search,
		req.Source,
		req.Tags,
		req.IsPublic,
		req.ModelID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get prompts: %w", err)
	}

	// Filter by favorite IDs if needed
	if req.IsFavorite != nil && *req.IsFavorite && len(favoriteIDs) > 0 {
		favoriteIDMap := make(map[string]bool)
		for _, id := range favoriteIDs {
			favoriteIDMap[id] = true
		}
		filteredPrompts := make([]models.Prompt, 0)
		for _, prompt := range prompts {
			if favoriteIDMap[prompt.ID] {
				filteredPrompts = append(filteredPrompts, prompt)
			}
		}
		prompts = filteredPrompts
		total = len(filteredPrompts)
	}

	// Convert to response format
	promptResponses := make([]responses.PromptListItemResponse, len(prompts))
	for i, prompt := range prompts {
		promptResponses[i] = *responses.ToPromptListItemResponse(&prompt)
	}

	// Populate isFavorite field if userID is available
	if userID != "" {
		promptIDs := make([]string, len(prompts))
		for i, prompt := range prompts {
			promptIDs[i] = prompt.ID
		}
		favoriteMap, err := s.repo.GetFavoritesByItemIDs(ctx, userID, workspaceID, models.FavoriteItemTypePrompt, promptIDs)
		if err == nil {
			for i := range promptResponses {
				promptResponses[i].IsFavorite = favoriteMap[promptResponses[i].ID]
			}
		}
	}

	// Calculate total pages
	totalPages := (int(total) + req.Limit - 1) / req.Limit

	return &responses.PromptListResponse{
		Data: promptResponses,
		Pagination: responses.PaginationResponse{
			Page:       req.Page,
			Limit:      req.Limit,
			Total:      int(total),
			TotalPages: totalPages,
		},
	}, nil
}

// GetPromptByID retrieves a single prompt by ID within a workspace
func (s *service) GetPromptByID(ctx context.Context, workspaceID string, promptID string) (*responses.PromptResponse, error) {
	prompt, err := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, promptID)
	if err != nil {
		return nil, err
	}

	response := responses.ToPromptResponse(prompt)

	return response, nil
}

// storedOutputColumnFormat turns a request value into jsonb.
// present is false when the caller omitted the field.
// A plain string carries no schema and is stored as {}.
// HTTP accepts only a string or a JSON object. A number, boolean, or array is
// VALIDATION_FAILED: workflow unmarshals this field as an object.
// json.RawMessage is the internal copilot input. A decoded array is stored as
// {}. A decoded object is stored unchanged. Any other decoded value follows
// the HTTP rules.
func storedOutputColumnFormat(value interface{}) (raw json.RawMessage, present bool, err error) {
	if value == nil {
		return nil, false, nil
	}
	if encodedRaw, isRaw := value.(json.RawMessage); isRaw {
		if len(encodedRaw) == 0 {
			return nil, false, nil
		}
		var decoded interface{}
		if unmarshalErr := json.Unmarshal(encodedRaw, &decoded); unmarshalErr != nil {
			return nil, false, backenderr.NewValidationError("outputColumnFormat is invalid", nil)
		}
		switch decoded.(type) {
		case []interface{}:
			return json.RawMessage(`{}`), true, nil
		case map[string]interface{}:
			return encodedRaw, true, nil
		default:
			return storedOutputColumnFormat(decoded)
		}
	}
	if _, isString := value.(string); isString {
		return json.RawMessage(`{}`), true, nil
	}
	object, isObject := value.(map[string]interface{})
	if !isObject {
		return nil, false, backenderr.NewValidationError("outputColumnFormat is invalid", nil)
	}
	encoded, marshalErr := json.Marshal(object)
	if marshalErr != nil {
		return nil, false, backenderr.NewValidationError("outputColumnFormat is invalid", nil)
	}
	return encoded, true, nil
}

// CreatePrompt creates a new prompt
func (s *service) CreatePrompt(ctx context.Context, workspaceID string, userID string, req *requests.CreatePromptRequest) (*responses.PromptResponse, error) {
	// Block creation of system prompts via the API
	if req.Source == models.PromptSourceSystem {
		return nil, backenderr.NewForbiddenError("system prompts cannot be created via the API", nil)
	}

	// Validate AI Model exists and is active
	model, err := s.repo.GetAIModelByID(ctx, req.ModelID)
	if err != nil {
		return nil, backenderr.NewNotFoundError("AI model not found or inactive")
	}

	// Validate name is not empty after trimming
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, backenderr.NewValidationError("prompt name cannot be empty", nil)
	}

	// Ensure prompt name is unique in the workspace; auto-increment if it already exists
	exists, err := s.repo.CheckPromptNameExists(ctx, workspaceID, name, "")
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to check prompt name existence")
		// Continue - this is not critical
	} else if exists {
		baseName := name
		for counter := 1; counter <= 1000; counter++ {
			candidate := fmt.Sprintf("%s %d", baseName, counter)
			candidateExists, checkErr := s.repo.CheckPromptNameExists(ctx, workspaceID, candidate, "")
			if checkErr != nil || !candidateExists {
				name = candidate
				break
			}
		}
	}

	// If tableId is provided, substitute {{uuid}} placeholders with {{column_key}} for reusability
	if req.TableID != "" {
		table, tableErr := s.repo.GetTableByID(ctx, req.TableID, workspaceID)
		if tableErr == nil {
			columnMapping := make(map[string]interface{})
			if table.ColumnMapping != nil {
				columnMapping = table.ColumnMapping
			}
			req.UserPrompt = s.substituteUUIDsWithColumnKeys(ctx, req.UserPrompt, columnMapping)
			if req.SystemPrompt != "" {
				req.SystemPrompt = s.substituteUUIDsWithColumnKeys(ctx, req.SystemPrompt, columnMapping)
			}
		} else {
			s.logger.WithError(ctx, tableErr).WithFields(map[string]interface{}{
				"table_id": req.TableID,
			}).Warn("Failed to fetch table for UUID substitution; saving prompt with raw UUIDs")
		}
	}

	// Validate temperature is a valid number string
	if req.Temperature == "" {
		return nil, backenderr.NewValidationError("temperature is required", nil)
	}

	// Validate max tokens constraints
	if req.MaxOutputTokens > model.MaxOutputTokens {
		return nil, backenderr.NewValidationError(fmt.Sprintf("maxOutputTokens exceeds model's maximum of %d", model.MaxOutputTokens), nil)
	}
	if req.MaxInputCharacter > model.MaxInputCharacter {
		return nil, backenderr.NewValidationError(fmt.Sprintf("maxInputCharacter exceeds model's maximum of %d", model.MaxInputCharacter), nil)
	}

	// Set defaults
	source := models.PromptSourceUser
	if req.Source != "" {
		source = req.Source
	}

	isPublic := true
	if req.IsPublic != nil {
		isPublic = *req.IsPublic
	}

	creditCostEstimate := model.CreditCostEstimate

	tags := models.StringArray{}
	if len(req.Tags) > 0 {
		tags = req.Tags
	}

	// A missing outputColumnFormat is {}. Workflow unmarshals the field as an object,
	// and the column is jsonb NOT NULL: a nil value is inserted as SQL NULL.
	outputColumnFormat, present, err := storedOutputColumnFormat(req.OutputColumnFormat)
	if err != nil {
		return nil, err
	}
	if !present {
		outputColumnFormat = json.RawMessage(`{}`)
	}

	// Create the prompt
	prompt := &models.Prompt{
		Name:               name,
		Description:        strings.TrimSpace(req.Description),
		Tags:               tags,
		ModelID:            req.ModelID,
		Source:             source,
		CreditCostEstimate: creditCostEstimate,
		UserPrompt:         req.UserPrompt,
		SystemPrompt:       req.SystemPrompt,
		OutputType:         req.OutputType,
		Temperature:        req.Temperature,
		MaxTokens:          req.MaxTokens,
		MaxInputCharacter:  req.MaxInputCharacter,
		MaxOutputTokens:    req.MaxOutputTokens,
		UseWebSearch:       req.UseWebSearch,
		IsPublic:           isPublic,
		OutputColumnFormat: outputColumnFormat,
		WorkspaceID:        &workspaceID,
		CreatedByUserID:    userID,
	}

	if err := s.repo.CreatePrompt(ctx, prompt); err != nil {
		return nil, fmt.Errorf("failed to create prompt: %w", err)
	}

	// Assign the model to the prompt for response
	prompt.Model = model

	// Fetch complete prompt with relations
	createdPrompt, err := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, prompt.ID)
	if err != nil {
		// If fetch fails, still return a response with what we have
		s.logger.WithError(ctx, err).Warn("Failed to fetch created prompt with relations")
		return responses.ToPromptResponse(prompt), nil
	}

	return responses.ToPromptResponse(createdPrompt), nil
}

// UpdatePrompt updates an existing prompt
func (s *service) UpdatePrompt(ctx context.Context, workspaceID string, promptID string, userID string, req *requests.UpdatePromptRequest) (*responses.PromptResponse, error) {
	// Verify prompt exists and get current state
	currentPrompt, err := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, promptID)
	if err != nil {
		return nil, err
	}

	// Check if this is a system prompt (cannot be modified)
	if currentPrompt.IsSystemPrompt() {
		return nil, backenderr.NewForbiddenError("cannot modify system prompt", nil)
	}

	// Check if prompt can be modified by this workspace
	if !currentPrompt.CanBeModifiedByWorkspace(workspaceID) {
		return nil, backenderr.NewForbiddenError("prompt does not belong to this workspace", nil)
	}
	// Workspace callers can never mint system prompts (CreatePrompt enforces the same).
	if req.Source != nil && *req.Source == models.PromptSourceSystem {
		return nil, backenderr.NewForbiddenError("prompt source cannot be changed to system via the API", nil)
	}
	creditscostEstimate := currentPrompt.CreditCostEstimate
	// Verify the effective model and its token limits whenever the model or a limit changes.
	modelChanged := req.ModelID != nil && *req.ModelID != currentPrompt.ModelID
	if modelChanged || req.MaxOutputTokens != nil || req.MaxInputCharacter != nil {
		effectiveModelID := currentPrompt.ModelID
		if modelChanged {
			effectiveModelID = *req.ModelID
		}
		model, err := s.repo.GetAIModelByID(ctx, effectiveModelID)
		if err != nil {
			return nil, backenderr.NewNotFoundError("AI model not found or inactive")
		}
		if modelChanged {
			creditscostEstimate = model.CreditCostEstimate
		}
		maxOutputTokens := currentPrompt.MaxOutputTokens
		if req.MaxOutputTokens != nil {
			maxOutputTokens = *req.MaxOutputTokens
		}
		if maxOutputTokens > model.MaxOutputTokens {
			return nil, backenderr.NewValidationError(fmt.Sprintf("maxOutputTokens exceeds model's maximum of %d", model.MaxOutputTokens), nil)
		}

		maxInputCharacter := currentPrompt.MaxInputCharacter
		if req.MaxInputCharacter != nil {
			maxInputCharacter = *req.MaxInputCharacter
		}
		if maxInputCharacter > model.MaxInputCharacter {
			return nil, backenderr.NewValidationError(fmt.Sprintf("maxInputCharacter exceeds model's maximum of %d", model.MaxInputCharacter), nil)
		}
	}

	// Check if updating name to a name that already exists
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, backenderr.NewValidationError("prompt name cannot be empty", nil)
		}
		if name != currentPrompt.Name {
			exists, err := s.repo.CheckPromptNameExists(ctx, workspaceID, name, promptID)
			if err != nil {
				s.logger.WithError(ctx, err).Error("Failed to check prompt name existence")
			} else if exists {
				return nil, backenderr.NewConflictError("a prompt with this name already exists in the workspace", nil)
			}
		}
	}

	// If tableId is provided, substitute {{uuid}} placeholders with {{column_key}} for reusability
	if req.TableID != nil && *req.TableID != "" {
		table, tableErr := s.repo.GetTableByID(ctx, *req.TableID, workspaceID)
		if tableErr == nil {
			columnMapping := make(map[string]interface{})
			if table.ColumnMapping != nil {
				columnMapping = table.ColumnMapping
			}
			if req.UserPrompt != nil {
				substituted := s.substituteUUIDsWithColumnKeys(ctx, *req.UserPrompt, columnMapping)
				req.UserPrompt = &substituted
			}
			if req.SystemPrompt != nil {
				substituted := s.substituteUUIDsWithColumnKeys(ctx, *req.SystemPrompt, columnMapping)
				req.SystemPrompt = &substituted
			}
		} else {
			s.logger.WithError(ctx, tableErr).WithFields(map[string]interface{}{
				"table_id": *req.TableID,
			}).Warn("Failed to fetch table for UUID substitution in update; saving prompt with raw UUIDs")
		}
	}

	// Check if there are any actual updates
	if !req.HasUpdates() {
		// No updates provided, just return current prompt
		return responses.ToPromptResponse(currentPrompt), nil
	}

	// Build updates map
	updates := make(map[string]interface{})

	if req.Name != nil {
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		updates["description"] = strings.TrimSpace(*req.Description)
	}
	if req.Tags != nil {
		updates["tags"] = req.Tags
	}
	if req.ModelID != nil {
		updates["modelId"] = *req.ModelID
	}
	if req.Source != nil {
		updates["source"] = *req.Source
	}
	if currentPrompt.CreditCostEstimate != creditscostEstimate {
		updates["creditCostEstimate"] = creditscostEstimate
	}
	if req.UserPrompt != nil {
		updates["userPrompt"] = *req.UserPrompt
	}
	if req.SystemPrompt != nil {
		updates["systemPrompt"] = *req.SystemPrompt
	}
	if req.OutputType != nil {
		updates["outputType"] = *req.OutputType
	}
	if req.Temperature != nil {
		updates["temperature"] = *req.Temperature
	}
	if req.MaxTokens != nil {
		updates["maxTokens"] = *req.MaxTokens
	}
	if req.MaxInputCharacter != nil {
		updates["maxInputCharacter"] = *req.MaxInputCharacter
	}
	if req.MaxOutputTokens != nil {
		updates["maxOutputTokens"] = *req.MaxOutputTokens
	}
	if req.UseWebSearch != nil {
		updates["useWebSearch"] = *req.UseWebSearch
	}
	if req.IsPublic != nil {
		updates["isPublic"] = *req.IsPublic
	}
	// An omitted field must not be written; the stored value stays as it is.
	format, present, err := storedOutputColumnFormat(req.OutputColumnFormat)
	if err != nil {
		return nil, err
	}
	if present {
		updates["outPutColumnFormat"] = format
	}

	// Always update the updatedByUserId
	updates["updatedByUserId"] = userID

	prompt, err := s.repo.UpdatePrompt(ctx, promptID, workspaceID, updates)
	if err != nil {
		return nil, err
	}

	return responses.ToPromptResponse(prompt), nil
}

// DeletePrompt soft deletes a prompt
func (s *service) DeletePrompt(ctx context.Context, workspaceID string, promptID string) error {
	// Verify prompt exists
	prompt, err := s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, promptID)
	if err != nil {
		return err
	}

	// Check if this is a system prompt (cannot be deleted)
	if prompt.IsSystemPrompt() {
		return backenderr.NewForbiddenError("cannot delete system prompt", nil)
	}

	// Check if prompt can be modified by this workspace
	if !prompt.CanBeModifiedByWorkspace(workspaceID) {
		return backenderr.NewForbiddenError("prompt does not belong to this workspace", nil)
	}

	// Perform soft delete
	if err := s.repo.DeletePrompt(ctx, promptID, workspaceID); err != nil {
		return backenderr.NewInternalError("Failed to delete prompt", err)
	}

	return nil
}

// GetAllActiveAIModels retrieves all active AI models
func (s *service) GetAllActiveAIModels(ctx context.Context) (*responses.AIModelListResponse, error) {
	models, err := s.repo.GetAllActiveAIModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get AI models: %w", err)
	}

	modelResponses := make([]responses.AIModelResponse, len(models))
	for i, model := range models {
		modelResponses[i] = *responses.ToAIModelResponse(&model)
	}

	return &responses.AIModelListResponse{
		Data: modelResponses,
	}, nil
}

// GeneratePromptFromDescription uses AI to generate optimized prompts based on user description
func (s *service) GeneratePromptFromDescription(
	ctx context.Context,
	workspaceID string,
	req *requests.GeneratePromptRequest,
) (*responses.GeneratePromptResponse, error) {
	// Check subscription plan — starter/solo plans skip system prompt generation
	skipSystemPrompt := false
	subscription, err := s.repo.GetSubscriptionByWorkspaceID(ctx, workspaceID)
	if err == nil && subscription != nil && subscription.PlanId != nil {
		plan, err := s.repo.GetPlanByID(ctx, *subscription.PlanId)
		if err == nil && plan != nil && (plan.Key == "starter_plan" || plan.Key == "solo_plan") {
			skipSystemPrompt = true
		}
	}

	var target *formulaLLMTarget
	maxOutputTokens := 4000
	if req.ModelID != "" {
		model, err := s.repo.GetAIModelByID(ctx, req.ModelID)
		if err != nil || model == nil || !model.IsActive {
			return nil, backenderr.NewNotFoundError("AI model not found or inactive")
		}
		apiKey, err := s.resolveAIProviderAPIKey(ctx, workspaceID, model.Provider)
		if err != nil {
			return nil, err
		}
		target = &formulaLLMTarget{
			providerName: strings.ToLower(strings.TrimSpace(model.Provider)),
			modelKey:     model.ModelKey,
			apiKey:       apiKey,
		}
		if model.MaxOutputTokens > 0 {
			maxOutputTokens = min(maxOutputTokens, model.MaxOutputTokens)
		}
	} else {
		// Requests without a model use the same instance default as formula generation.
		model := "gpt-4o-mini"
		if s.config != nil && strings.TrimSpace(s.config.OpenAIModel) != "" {
			model = s.config.OpenAIModel
		}
		var systemKey bool
		target, systemKey, err = pickLLMTarget(ctx, s.config, s.repo, s.secretsManagerClient, false, workspaceID, model)
		if err != nil {
			s.logger.WithError(ctx, err).WithField("workspace_id", workspaceID).Warn("No AI key for prompt generation")
			if onlyPlatformAIKeys(s.config) {
				return nil, err
			}
			return nil, backenderr.MissingAPIToken("AI provider")
		}
		if systemKey {
			if err := chargeSystemAIKey(ctx, s.config, s.redisClient, workspaceID); err != nil {
				return nil, err
			}
		}
	}
	generationModelKey, apiKey := target.modelKey, target.apiKey

	// Build the meta-prompt for AI generation
	metaPrompt := s.buildMetaPrompt(req, skipSystemPrompt)

	// Call AI provider to generate the prompt
	provider, err := target.provider(s.getAIProvider)
	if err != nil {
		return nil, backenderr.NewInternalError("Failed to create AI provider", err)
	}

	providerReq := &ai.ProviderRequest{
		SystemPrompt: `You are an expert prompt engineer specializing in data enrichment and automation workflows. Your role is to:

1. Analyze user descriptions and understand their data processing needs
2. Design effective AI prompts that will extract, transform, or enrich data
3. Map user requirements to available data columns intelligently
4. Create clear, actionable prompts that produce consistent, high-quality results

CRITICAL REQUIREMENTS:
- You MUST respond with valid JSON only - no markdown, no code blocks, no explanations outside the JSON structure
- Follow the exact JSON schema provided in the user message
- Use snake_case for all variable names (e.g., company_name, linkedin_url, person_email)
- Only reference columns that exist in the provided available columns list
- Create prompts that are specific, measurable, and produce deterministic outputs when possible
- Consider the data types and semantic types of columns when creating mappings
- Provide confidence scores based on how well the column matches the intended use

Your output will be directly parsed as JSON, so formatting is critical.`,
		UserPrompt:      metaPrompt,
		Temperature:     0.7,
		MaxOutputTokens: maxOutputTokens,
		// Keep text mode here; prompt itself already enforces JSON output.
		OutputType: "text",
		APIKey:     apiKey,
		ModelKey:   generationModelKey,
		ResponseFormat: &ai.ResponseFormatConfig{
			Type: "json_schema",
			JSONSchema: &ai.JSONSchemaConfig{
				Name: "generate_prompt_response",
				Schema: map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required": []string{
						"systemPrompt",
						"userPrompt",
						"suggestedMappings",
						"outputType",
					},
					"properties": map[string]any{
						"systemPrompt": map[string]any{"type": "string"},
						"userPrompt":   map[string]any{"type": "string"},
						"suggestedMappings": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type":                 "object",
								"additionalProperties": false,
								"required":             []string{"variableName", "columnId", "columnName", "confidence"},
								"properties": map[string]any{
									"variableName": map[string]any{"type": "string"},
									"columnId":     map[string]any{"type": "string"},
									"columnName":   map[string]any{"type": "string"},
									"confidence": map[string]any{
										"type": "string",
										"enum": []string{"high", "medium", "low"},
									},
								},
							},
						},
						"outputType": map[string]any{
							"type": "string",
							"enum": []string{"json", "text"},
						},
					},
				},
			},
		},
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"description":      req.Description,
		"columns_count":    len(req.AvailableColumns),
		"generation_model": generationModelKey,
	}).Info("Generating prompt from description")

	resp, err := provider.Call(ctx, providerReq)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to generate prompt")
		return nil, fmt.Errorf("failed to generate prompt: %w", err)
	}

	// Parse the AI response
	var aiResponse struct {
		SystemPrompt      string `json:"systemPrompt"`
		UserPrompt        string `json:"userPrompt"`
		OutputType        string `json:"outputType"`
		SuggestedMappings []struct {
			VariableName string `json:"variableName"`
			ColumnID     string `json:"columnId"`
			ColumnName   string `json:"columnName"`
			Confidence   string `json:"confidence"`
		} `json:"suggestedMappings"`
	}

	// Clean the response content - remove markdown code blocks if present
	cleanedContent := strings.TrimSpace(resp.Content)

	// Remove markdown code block markers (```json ... ``` or ``` ... ```)
	if strings.HasPrefix(cleanedContent, "```") {
		// Find the first newline after opening ``` (handles both ``` and ```json)
		firstNewline := strings.Index(cleanedContent, "\n")
		if firstNewline != -1 {
			// Skip past the opening marker and newline
			cleanedContent = cleanedContent[firstNewline+1:]
		} else {
			// No newline found - remove just the opening marker
			// Handle ```json, ```JSON, or just ```
			cleanedContent = strings.TrimPrefix(cleanedContent, "```json")
			cleanedContent = strings.TrimPrefix(cleanedContent, "```JSON")
			cleanedContent = strings.TrimPrefix(cleanedContent, "```")
		}
		// Remove closing ```
		cleanedContent = strings.TrimSuffix(cleanedContent, "```")
		cleanedContent = strings.TrimSpace(cleanedContent)
	}

	if err := json.Unmarshal([]byte(cleanedContent), &aiResponse); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"raw_response":     resp.Content,
			"cleaned_response": cleanedContent,
		}).Error("Failed to parse AI generation response")
		return nil, fmt.Errorf("failed to parse AI response: %w", err)
	}

	// Convert to response format
	suggestedMappings := make([]responses.SuggestedColumnMapping, len(aiResponse.SuggestedMappings))
	for i, mapping := range aiResponse.SuggestedMappings {
		suggestedMappings[i] = responses.SuggestedColumnMapping{
			VariableName: mapping.VariableName,
			ColumnID:     mapping.ColumnID,
			ColumnName:   mapping.ColumnName,
			Confidence:   mapping.Confidence,
		}
	}

	outputType := aiResponse.OutputType
	if outputType == "" {
		outputType = req.OutputFormat
		if outputType == "" {
			outputType = "json"
		}
	}

	systemPrompt := aiResponse.SystemPrompt
	if skipSystemPrompt {
		systemPrompt = ""
	}

	return &responses.GeneratePromptResponse{
		SystemPrompt:      systemPrompt,
		UserPrompt:        aiResponse.UserPrompt,
		SuggestedMappings: suggestedMappings,
		OutputType:        outputType,
	}, nil
}

// buildMetaPrompt creates the meta-prompt for AI generation.
// When skipSystemPrompt is true (starter/solo plans), systemPrompt is omitted from the instructions.
func (s *service) buildMetaPrompt(req *requests.GeneratePromptRequest, skipSystemPrompt bool) string {
	// Format available columns using json.Marshal for safety
	type columnInfo struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		DataType     string  `json:"dataType"`
		SemanticType *string `json:"semanticType"`
	}

	columns := make([]columnInfo, len(req.AvailableColumns))
	for i, col := range req.AvailableColumns {
		columns[i] = columnInfo{
			ID:           col.ID,
			Name:         col.Name,
			DataType:     col.DataType,
			SemanticType: col.SemanticType,
		}
	}

	columnsBytes, _ := json.MarshalIndent(columns, "", "  ")
	columnsJSON := string(columnsBytes)

	outputFormat := req.OutputFormat
	if outputFormat == "" {
		outputFormat = "json"
	}

	var prompt string
	if skipSystemPrompt {
		prompt = fmt.Sprintf(`Generate an AI prompt configuration for a data enrichment workflow.

USER DESCRIPTION:
%s

AVAILABLE COLUMNS:
%s

OUTPUT FORMAT: %s

Do NOT generate a systemPrompt — set it to an empty string. Only generate a userPrompt.

YOUR RESPONSE REQUIREMENTS:
1. **userPrompt**: Create a template using {{variable_name}} syntax for dynamic values. The template should:
   - Provide all necessary context to the AI to complete the task
   - Use placeholders that match the available columns
   - Be specific and clear enough for consistent results
   - This is the ONLY place where {{variable_name}} placeholders are allowed

2. **suggestedMappings**: Map each {{variable_name}} to the most appropriate column:
   - Only use columns from the available columns list above
   - Assign confidence: "high" (perfect match), "medium" (good match), "low" (uncertain match)

3. **outputType**: Set to "%s"

Respond with ONLY valid JSON — no markdown, no code blocks.

{
  "systemPrompt": "",
  "userPrompt": "string - template with {{variable}} placeholders",
  "suggestedMappings": [{"variableName": "snake_case_name", "columnId": "uuid", "columnName": "Human readable name", "confidence": "high|medium|low"}],
  "outputType": "%s"
}`, req.Description, columnsJSON, outputFormat, outputFormat, outputFormat)
	} else {
		prompt = fmt.Sprintf(`Generate an AI prompt configuration for a data enrichment workflow.

USER DESCRIPTION:
%s

AVAILABLE COLUMNS:
%s

OUTPUT FORMAT: %s

TASK:
Create a prompt configuration that instructs an AI what to do with the user's data. The systemPrompt sets the AI's role and task instructions. The userPrompt is the per-row template with dynamic placeholders.

YOUR RESPONSE REQUIREMENTS:
1. **systemPrompt**: Write clear instructions that define the AI's role and task. Include:
   - What the AI should do and how to approach the task
   - The tone, style, and quality expectations
   - Any constraints or rules for processing the data
   - IMPORTANT: Do NOT include JSON formatting instructions or tell the AI to "respond with only JSON" — output formatting is handled separately
   - ABSOLUTE RULE: The systemPrompt MUST NOT contain any {{variable_name}} placeholders. It contains ONLY static instructions.

2. **userPrompt**: Create a template using {{variable_name}} syntax for dynamic values. The template should:
   - Provide all necessary context for the AI to complete the task for each row
   - Use placeholders that match the available columns
   - Be specific and clear enough for consistent results
   - This is the ONLY place where {{variable_name}} placeholders are allowed

3. **suggestedMappings**: Map each {{variable_name}} to the most appropriate column:
   - Only use columns from the available columns list above
   - Match variables to columns based on data type and semantic meaning
   - Assign confidence: "high" (perfect match), "medium" (good match), "low" (uncertain match)

4. **outputType**: Set to "%s"

Respond with ONLY valid JSON — no markdown, no code blocks, no additional text.

{
  "systemPrompt": "string - AI role and task instructions only, no {{variable}} placeholders, no JSON formatting instructions",
  "userPrompt": "string - template with {{variable}} placeholders (the ONLY place for dynamic variables)",
  "suggestedMappings": [
    {
      "variableName": "snake_case_name",
      "columnId": "uuid-from-available-columns",
      "columnName": "Human readable name",
      "confidence": "high|medium|low"
    }
  ],
  "outputType": "%s"
}`, req.Description, columnsJSON, outputFormat, outputFormat, outputFormat)
	}

	return prompt
}
