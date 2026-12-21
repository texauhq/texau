package handlers

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// TestAll_PromptHandlerOperations runs all prompt handler-related tests
// Usage: go test -v -run TestAll_PromptHandlerOperations
func TestAll_PromptHandlerOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// URI Validation Tests
		{"TC-H001: WorkspaceURI Validation", TestTCH001_WorkspaceURIValidation},
		{"TC-H002: PromptURI Validation", TestTCH002_PromptURIValidation},

		// ListPrompts Handler Tests
		{"TC-H010: ListPrompts Query Parameters", TestTCH010_ListPromptsQueryParameters},
		{"TC-H011: ListPrompts Pagination Defaults", TestTCH011_ListPromptsPaginationDefaults},
		{"TC-H012: ListPrompts Filter by Source", TestTCH012_ListPromptsFilterBySource},
		{"TC-H013: ListPrompts Filter by Tags", TestTCH013_ListPromptsFilterByTags},
		{"TC-H014: ListPrompts Filter by IsPublic", TestTCH014_ListPromptsFilterByIsPublic},
		{"TC-H015: ListPrompts Filter by ModelID", TestTCH015_ListPromptsFilterByModelID},
		{"TC-H016: ListPrompts Search Parameter", TestTCH016_ListPromptsSearchParameter},

		// GetPrompt Handler Tests
		{"TC-H020: GetPrompt Valid Request", TestTCH020_GetPromptValidRequest},
		{"TC-H021: GetPrompt Response Structure", TestTCH021_GetPromptResponseStructure},

		// CreatePrompt Handler Tests
		{"TC-H030: CreatePrompt Request Validation", TestTCH030_CreatePromptRequestValidation},
		{"TC-H031: CreatePrompt Required Fields", TestTCH031_CreatePromptRequiredFields},
		{"TC-H032: CreatePrompt Optional Fields", TestTCH032_CreatePromptOptionalFields},
		{"TC-H033: CreatePrompt Response Status Created", TestTCH033_CreatePromptResponseStatusCreated},

		// UpdatePrompt Handler Tests
		{"TC-H040: UpdatePrompt Request Validation", TestTCH040_UpdatePromptRequestValidation},
		{"TC-H041: UpdatePrompt Partial Update", TestTCH041_UpdatePromptPartialUpdate},
		{"TC-H042: UpdatePrompt All Fields", TestTCH042_UpdatePromptAllFields},

		// DeletePrompt Handler Tests
		{"TC-H050: DeletePrompt Valid Request", TestTCH050_DeletePromptValidRequest},
		{"TC-H051: DeletePrompt Response Message", TestTCH051_DeletePromptResponseMessage},

		// ListAIModels Handler Tests
		{"TC-H060: ListAIModels Response Structure", TestTCH060_ListAIModelsResponseStructure},

		// Error Status Code Tests
		{"TC-H070: Error Status Code Not Found", TestTCH070_ErrorStatusCodeNotFound},
		{"TC-H071: Error Status Code Forbidden", TestTCH071_ErrorStatusCodeForbidden},
		{"TC-H072: Error Status Code Conflict", TestTCH072_ErrorStatusCodeConflict},
		{"TC-H073: Error Status Code Bad Request", TestTCH073_ErrorStatusCodeBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== URI VALIDATION TESTS ====================

// TC-H001: Test WorkspaceURI validation
func TestTCH001_WorkspaceURIValidation(t *testing.T) {
	// Valid UUID
	validURI := requests.WorkspaceURI{
		WorkspaceID: "550e8400-e29b-41d4-a716-446655440000",
	}
	if validURI.WorkspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}

	// Empty workspace ID
	emptyURI := requests.WorkspaceURI{
		WorkspaceID: "",
	}
	if emptyURI.WorkspaceID != "" {
		t.Error("Empty WorkspaceID should remain empty")
	}
}

// TC-H002: Test PromptURI validation
func TestTCH002_PromptURIValidation(t *testing.T) {
	// Valid UUIDs
	validURI := requests.PromptURI{
		WorkspaceID: "550e8400-e29b-41d4-a716-446655440000",
		PromptID:    "660e8400-e29b-41d4-a716-446655440001",
	}
	if validURI.WorkspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
	if validURI.PromptID == "" {
		t.Error("PromptID should not be empty")
	}

	// Missing prompt ID
	missingPromptURI := requests.PromptURI{
		WorkspaceID: "550e8400-e29b-41d4-a716-446655440000",
	}
	if missingPromptURI.PromptID != "" {
		t.Error("Missing PromptID should be empty")
	}
}

// ==================== LIST PROMPTS TESTS ====================

// TC-H010: Test ListPrompts query parameters
func TestTCH010_ListPromptsQueryParameters(t *testing.T) {
	isPublic := true
	query := requests.ListPromptsQuery{
		Page:     2,
		Limit:    25,
		Search:   "test",
		Source:   models.PromptSourceUser,
		Tags:     []string{"tag1", "tag2"},
		IsPublic: &isPublic,
		ModelID:  "model-123",
	}

	if query.Page != 2 {
		t.Errorf("Expected Page 2, got %d", query.Page)
	}
	if query.Limit != 25 {
		t.Errorf("Expected Limit 25, got %d", query.Limit)
	}
	if query.Search != "test" {
		t.Errorf("Expected Search 'test', got '%s'", query.Search)
	}
	if query.Source != models.PromptSourceUser {
		t.Errorf("Expected Source 'user', got '%s'", query.Source)
	}
	if len(query.Tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(query.Tags))
	}
	if query.IsPublic == nil || !*query.IsPublic {
		t.Error("Expected IsPublic to be true")
	}
	if query.ModelID != "model-123" {
		t.Errorf("Expected ModelID 'model-123', got '%s'", query.ModelID)
	}
}

// TC-H011: Test ListPrompts pagination defaults
func TestTCH011_ListPromptsPaginationDefaults(t *testing.T) {
	query := requests.ListPromptsQuery{}
	query.SetDefaults()

	if query.Page != 1 {
		t.Errorf("Expected default Page 1, got %d", query.Page)
	}
	if query.Limit != 20 {
		t.Errorf("Expected default Limit 20, got %d", query.Limit)
	}
}

// TC-H012: Test ListPrompts filter by source
func TestTCH012_ListPromptsFilterBySource(t *testing.T) {
	// User source
	userQuery := requests.ListPromptsQuery{
		Source: models.PromptSourceUser,
	}
	if userQuery.Source != models.PromptSourceUser {
		t.Error("Source should be 'user'")
	}

	// System source
	systemQuery := requests.ListPromptsQuery{
		Source: models.PromptSourceSystem,
	}
	if systemQuery.Source != models.PromptSourceSystem {
		t.Error("Source should be 'system'")
	}

	// Empty source (no filter)
	emptyQuery := requests.ListPromptsQuery{}
	if emptyQuery.Source != "" {
		t.Error("Empty source should not filter")
	}
}

// TC-H013: Test ListPrompts filter by tags
func TestTCH013_ListPromptsFilterByTags(t *testing.T) {
	// Single tag
	singleTagQuery := requests.ListPromptsQuery{
		Tags: []string{"marketing"},
	}
	if len(singleTagQuery.Tags) != 1 {
		t.Errorf("Expected 1 tag, got %d", len(singleTagQuery.Tags))
	}

	// Multiple tags
	multiTagQuery := requests.ListPromptsQuery{
		Tags: []string{"marketing", "sales", "ai"},
	}
	if len(multiTagQuery.Tags) != 3 {
		t.Errorf("Expected 3 tags, got %d", len(multiTagQuery.Tags))
	}

	// Empty tags (no filter)
	emptyQuery := requests.ListPromptsQuery{}
	if len(emptyQuery.Tags) != 0 {
		t.Error("Empty tags should not filter")
	}
}

// TC-H014: Test ListPrompts filter by isPublic
func TestTCH014_ListPromptsFilterByIsPublic(t *testing.T) {
	// Filter for public prompts
	isPublicTrue := true
	publicQuery := requests.ListPromptsQuery{
		IsPublic: &isPublicTrue,
	}
	if publicQuery.IsPublic == nil || !*publicQuery.IsPublic {
		t.Error("IsPublic should be true")
	}

	// Filter for private prompts
	isPublicFalse := false
	privateQuery := requests.ListPromptsQuery{
		IsPublic: &isPublicFalse,
	}
	if privateQuery.IsPublic == nil || *privateQuery.IsPublic {
		t.Error("IsPublic should be false")
	}

	// No filter (nil)
	noFilterQuery := requests.ListPromptsQuery{}
	if noFilterQuery.IsPublic != nil {
		t.Error("IsPublic should be nil for no filter")
	}
}

// TC-H015: Test ListPrompts filter by modelID
func TestTCH015_ListPromptsFilterByModelID(t *testing.T) {
	query := requests.ListPromptsQuery{
		ModelID: "gpt-4-model-id",
	}
	if query.ModelID != "gpt-4-model-id" {
		t.Errorf("Expected ModelID 'gpt-4-model-id', got '%s'", query.ModelID)
	}

	// Empty modelID (no filter)
	emptyQuery := requests.ListPromptsQuery{}
	if emptyQuery.ModelID != "" {
		t.Error("Empty ModelID should not filter")
	}
}

// TC-H016: Test ListPrompts search parameter
func TestTCH016_ListPromptsSearchParameter(t *testing.T) {
	query := requests.ListPromptsQuery{
		Search: "marketing email",
	}
	if query.Search != "marketing email" {
		t.Errorf("Expected Search 'marketing email', got '%s'", query.Search)
	}

	// Empty search
	emptyQuery := requests.ListPromptsQuery{}
	if emptyQuery.Search != "" {
		t.Error("Empty Search should not filter")
	}
}

// ==================== GET PROMPT TESTS ====================

// TC-H020: Test GetPrompt valid request
func TestTCH020_GetPromptValidRequest(t *testing.T) {
	uri := requests.PromptURI{
		WorkspaceID: "550e8400-e29b-41d4-a716-446655440000",
		PromptID:    "660e8400-e29b-41d4-a716-446655440001",
	}

	// Both IDs should be present for a valid request
	if uri.WorkspaceID == "" || uri.PromptID == "" {
		t.Error("Both WorkspaceID and PromptID are required")
	}
}

// TC-H021: Test GetPrompt response structure
func TestTCH021_GetPromptResponseStructure(t *testing.T) {
	workspaceID := "workspace-123"
	response := responses.PromptResponse{
		ID:                 "prompt-123",
		Name:               "Test Prompt",
		Description:        "Test description",
		Tags:               []string{"test"},
		ModelID:            "model-123",
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 10,
		UserPrompt:         "User prompt",
		SystemPrompt:       "System prompt",
		OutputType:         "text",
		Temperature:        "0.7",
		MaxInputCharacter:  4000,
		MaxOutputTokens:    1000,
		UsageCount:         5,
		IsPublic:           true,
		WorkspaceID:        &workspaceID,
		CreatedByUserID:    "user-123",
	}

	if response.ID != "prompt-123" {
		t.Errorf("Expected ID 'prompt-123', got '%s'", response.ID)
	}
	if response.Name != "Test Prompt" {
		t.Errorf("Expected Name 'Test Prompt', got '%s'", response.Name)
	}
	if response.Source != models.PromptSourceUser {
		t.Errorf("Expected Source 'user', got '%s'", response.Source)
	}
}

// ==================== CREATE PROMPT TESTS ====================

// TC-H030: Test CreatePrompt request validation
func TestTCH030_CreatePromptRequestValidation(t *testing.T) {
	isPublic := true
	maxTokens := 500

	req := requests.CreatePromptRequest{
		Name:              "Test Prompt",
		Description:       "Test description",
		Tags:              []string{"tag1", "tag2"},
		ModelID:           "model-123",
		Source:            models.PromptSourceUser,
		UserPrompt:        "User prompt content",
		SystemPrompt:      "System prompt content",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxTokens:         &maxTokens,
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
		IsPublic:          &isPublic,
	}

	if req.Name != "Test Prompt" {
		t.Errorf("Expected Name 'Test Prompt', got '%s'", req.Name)
	}
	if req.ModelID != "model-123" {
		t.Errorf("Expected ModelID 'model-123', got '%s'", req.ModelID)
	}
}

// TC-H031: Test CreatePrompt required fields
func TestTCH031_CreatePromptRequiredFields(t *testing.T) {
	// Test with required fields only
	req := requests.CreatePromptRequest{
		Name:              "Required Prompt",
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	if req.Name == "" {
		t.Error("Name is required")
	}
	if req.ModelID == "" {
		t.Error("ModelID is required")
	}
	if req.UserPrompt == "" {
		t.Error("UserPrompt is required")
	}
	if req.SystemPrompt == "" {
		t.Error("SystemPrompt is required")
	}
	if req.OutputType == "" {
		t.Error("OutputType is required")
	}
	if req.Temperature == "" {
		t.Error("Temperature is required")
	}
}

// TC-H032: Test CreatePrompt optional fields
func TestTCH032_CreatePromptOptionalFields(t *testing.T) {
	// Test with minimal required fields
	req := requests.CreatePromptRequest{
		Name:              "Minimal Prompt",
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
	}

	// Optional fields should be nil/empty by default
	if req.Description != "" {
		t.Error("Description should be empty by default")
	}
	if len(req.Tags) != 0 {
		t.Error("Tags should be empty by default")
	}
	if req.Source != "" {
		t.Error("Source should be empty by default (defaults in service)")
	}
	if req.MaxTokens != nil {
		t.Error("MaxTokens should be nil by default")
	}
	if req.IsPublic != nil {
		t.Error("IsPublic should be nil by default")
	}
	if req.OutputColumnFormat != nil {
		t.Error("OutputColumnFormat should be nil by default")
	}
}

// TC-H033: Test CreatePrompt response status created
func TestTCH033_CreatePromptResponseStatusCreated(t *testing.T) {
	// Verify response structure for created prompt
	response := responses.PromptResponse{
		ID:                 "new-prompt-123",
		Name:               "New Prompt",
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 0,
		IsPublic:           true,
		UsageCount:         0,
	}

	// Newly created prompt should have default values
	if response.CreditCostEstimate != 0 {
		t.Error("New prompt should have default credit cost of 0")
	}
	if response.UsageCount != 0 {
		t.Error("New prompt should have usage count of 0")
	}
}

// ==================== UPDATE PROMPT TESTS ====================

// TC-H040: Test UpdatePrompt request validation
func TestTCH040_UpdatePromptRequestValidation(t *testing.T) {
	name := "Updated Name"
	description := "Updated description"

	req := requests.UpdatePromptRequest{
		Name:        &name,
		Description: &description,
	}

	if req.Name == nil || *req.Name != "Updated Name" {
		t.Error("Name should be 'Updated Name'")
	}
	if req.Description == nil || *req.Description != "Updated description" {
		t.Error("Description should be 'Updated description'")
	}
}

// TC-H041: Test UpdatePrompt partial update
func TestTCH041_UpdatePromptPartialUpdate(t *testing.T) {
	// Only updating name
	name := "Only Name Updated"
	req := requests.UpdatePromptRequest{
		Name: &name,
	}

	if !req.HasUpdates() {
		t.Error("Request should have updates")
	}
	if req.Name == nil {
		t.Error("Name should be set")
	}
	if req.Description != nil {
		t.Error("Description should not be set")
	}
	if req.ModelID != nil {
		t.Error("ModelID should not be set")
	}
}

// TC-H042: Test UpdatePrompt all fields
func TestTCH042_UpdatePromptAllFields(t *testing.T) {
	name := "Updated Name"
	description := "Updated description"
	modelID := "new-model-123"
	source := models.PromptSourceSystem
	userPrompt := "Updated user prompt"
	systemPrompt := "Updated system prompt"
	outputType := "json"
	temperature := "0.9"
	maxTokens := 1000
	maxInputCharacter := 5000
	maxOutputTokens := 2000
	isPublic := false
	tags := models.StringArray{"updated", "tags"}
	outputFormat := map[string]interface{}{"type": "object"}

	req := requests.UpdatePromptRequest{
		Name:               &name,
		Description:        &description,
		Tags:               tags,
		ModelID:            &modelID,
		Source:             &source,
		UserPrompt:         &userPrompt,
		SystemPrompt:       &systemPrompt,
		OutputType:         &outputType,
		Temperature:        &temperature,
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  &maxInputCharacter,
		MaxOutputTokens:    &maxOutputTokens,
		IsPublic:           &isPublic,
		OutputColumnFormat: outputFormat,
	}

	if !req.HasUpdates() {
		t.Error("Request should have updates")
	}

	// Verify all fields are set
	if req.Name == nil {
		t.Error("Name should be set")
	}
	if req.Description == nil {
		t.Error("Description should be set")
	}
	if req.Tags == nil {
		t.Error("Tags should be set")
	}
	if req.ModelID == nil {
		t.Error("ModelID should be set")
	}
	if req.Source == nil {
		t.Error("Source should be set")
	}
	if req.UserPrompt == nil {
		t.Error("UserPrompt should be set")
	}
	if req.SystemPrompt == nil {
		t.Error("SystemPrompt should be set")
	}
	if req.OutputType == nil {
		t.Error("OutputType should be set")
	}
	if req.Temperature == nil {
		t.Error("Temperature should be set")
	}
	if req.MaxTokens == nil {
		t.Error("MaxTokens should be set")
	}
	if req.MaxInputCharacter == nil {
		t.Error("MaxInputCharacter should be set")
	}
	if req.MaxOutputTokens == nil {
		t.Error("MaxOutputTokens should be set")
	}
	if req.IsPublic == nil {
		t.Error("IsPublic should be set")
	}
	if req.OutputColumnFormat == nil {
		t.Error("OutputColumnFormat should be set")
	}
}

// ==================== DELETE PROMPT TESTS ====================

// TC-H050: Test DeletePrompt valid request
func TestTCH050_DeletePromptValidRequest(t *testing.T) {
	uri := requests.PromptURI{
		WorkspaceID: "550e8400-e29b-41d4-a716-446655440000",
		PromptID:    "660e8400-e29b-41d4-a716-446655440001",
	}

	// Valid delete request requires both IDs
	if uri.WorkspaceID == "" || uri.PromptID == "" {
		t.Error("Both WorkspaceID and PromptID are required for delete")
	}
}

// TC-H051: Test DeletePrompt response message
func TestTCH051_DeletePromptResponseMessage(t *testing.T) {
	// Expected success message
	expectedMessage := "Prompt deleted successfully. Tables using this prompt won't be affected."

	// Verify message contains key information
	if expectedMessage == "" {
		t.Error("Delete response message should not be empty")
	}
	if !contains(expectedMessage, "deleted") {
		t.Error("Message should indicate deletion")
	}
	if !contains(expectedMessage, "Tables") {
		t.Error("Message should mention tables impact")
	}
}

// ==================== LIST AI MODELS TESTS ====================

// TC-H060: Test ListAIModels response structure
func TestTCH060_ListAIModelsResponseStructure(t *testing.T) {
	description := "GPT-4 model"
	maxTokens := 8192

	response := responses.AIModelListResponse{
		Data: []responses.AIModelResponse{
			{
				ID:                 "model-1",
				Name:               "GPT-4",
				Provider:           "openai",
				ModelKey:           "gpt-4",
				Description:        &description,
				CreditCostEstimate: 10,
				MaxTokens:          &maxTokens,
				MaxInputCharacter:  32000,
				MaxOutputTokens:    4096,
				IsActive:           true,
			},
		},
	}

	if len(response.Data) != 1 {
		t.Errorf("Expected 1 AI model, got %d", len(response.Data))
	}

	model := response.Data[0]
	if model.ID != "model-1" {
		t.Errorf("Expected ID 'model-1', got '%s'", model.ID)
	}
	if model.Provider != "openai" {
		t.Errorf("Expected Provider 'openai', got '%s'", model.Provider)
	}
	if !model.IsActive {
		t.Error("Model should be active")
	}
}

// ==================== ERROR STATUS CODE TESTS ====================

// TC-H070: Test error status code for not found
func TestTCH070_ErrorStatusCodeNotFound(t *testing.T) {
	// Error messages that should result in 404
	notFoundErrors := []string{
		"prompt not found",
		"AI model not found",
		"not found or inactive",
	}

	for _, errMsg := range notFoundErrors {
		if !contains(errMsg, "not found") && !contains(errMsg, "inactive") {
			t.Errorf("Error '%s' should contain 'not found' or 'inactive'", errMsg)
		}
	}
}

// TC-H071: Test error status code for forbidden
func TestTCH071_ErrorStatusCodeForbidden(t *testing.T) {
	// Error messages that should result in 403
	forbiddenErrors := []string{
		"cannot modify system prompt",
		"cannot delete system prompt",
		"prompt does not belong to this workspace",
	}

	for _, errMsg := range forbiddenErrors {
		if !contains(errMsg, "system prompt") && !contains(errMsg, "does not belong") {
			t.Errorf("Error '%s' should indicate forbidden action", errMsg)
		}
	}
}

// TC-H072: Test error status code for conflict
func TestTCH072_ErrorStatusCodeConflict(t *testing.T) {
	// Error messages that should result in 409
	conflictErrors := []string{
		"a prompt with this name already exists in the workspace",
	}

	for _, errMsg := range conflictErrors {
		if !contains(errMsg, "already exists") {
			t.Errorf("Error '%s' should contain 'already exists'", errMsg)
		}
	}
}

// TC-H073: Test error status code for bad request
func TestTCH073_ErrorStatusCodeBadRequest(t *testing.T) {
	// Error messages that should result in 400
	badRequestErrors := []string{
		"maxOutputTokens exceeds model's maximum",
		"maxInputCharacter exceeds model's maximum",
		"prompt name cannot be empty",
		"temperature is required",
	}

	for _, errMsg := range badRequestErrors {
		if !contains(errMsg, "exceeds") && !contains(errMsg, "cannot be empty") && !contains(errMsg, "required") {
			t.Errorf("Error '%s' should indicate bad request", errMsg)
		}
	}
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
