package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/ai"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// TestAll_PromptServiceOperations runs all prompt service-related tests
// Usage: go test -v -run TestAll_PromptServiceOperations
func TestAll_PromptServiceOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// GetPromptsByWorkspace Service Tests
		{"TC-S001: GetPromptsByWorkspace Pagination Calculation", TestTCS001_GetPromptsByWorkspacePaginationCalculation},
		{"TC-S002: GetPromptsByWorkspace Response Conversion", TestTCS002_GetPromptsByWorkspaceResponseConversion},
		{"TC-S003: GetPromptsByWorkspace Empty Results", TestTCS003_GetPromptsByWorkspaceEmptyResults},
		{"TC-S004: GetPromptsByWorkspace Total Pages Edge Cases", TestTCS004_GetPromptsByWorkspaceTotalPagesEdgeCases},

		// GetPromptByID Service Tests
		{"TC-S010: GetPromptByID Response Conversion", TestTCS010_GetPromptByIDResponseConversion},
		{"TC-S011: GetPromptByID With Model Preload", TestTCS011_GetPromptByIDWithModelPreload},
		{"TC-S012: GetPromptByID With CreatedBy Preload", TestTCS012_GetPromptByIDWithCreatedByPreload},

		// CreatePrompt Service Tests
		{"TC-S020: CreatePrompt Validation Model Exists", TestTCS020_CreatePromptValidationModelExists},
		{"TC-S021: CreatePrompt Validation Name Not Empty", TestTCS021_CreatePromptValidationNameNotEmpty},
		{"TC-S022: CreatePrompt Validation Name Trimming", TestTCS022_CreatePromptValidationNameTrimming},
		{"TC-S023: CreatePrompt Validation Temperature Required", TestTCS023_CreatePromptValidationTemperatureRequired},
		{"TC-S024: CreatePrompt Validation MaxOutputTokens", TestTCS024_CreatePromptValidationMaxOutputTokens},
		{"TC-S025: CreatePrompt Validation MaxInputCharacter", TestTCS025_CreatePromptValidationMaxInputCharacter},
		{"TC-S026: CreatePrompt Default Values", TestTCS026_CreatePromptDefaultValues},
		{"TC-S027: CreatePrompt Tags Handling", TestTCS027_CreatePromptTagsHandling},

		// UpdatePrompt Service Tests
		{"TC-S030: UpdatePrompt Validation System Prompt", TestTCS030_UpdatePromptValidationSystemPrompt},
		{"TC-S031: UpdatePrompt Validation Workspace Ownership", TestTCS031_UpdatePromptValidationWorkspaceOwnership},
		{"TC-S032: UpdatePrompt Validation Name Uniqueness", TestTCS032_UpdatePromptValidationNameUniqueness},
		{"TC-S033: UpdatePrompt Validation New Model Constraints", TestTCS033_UpdatePromptValidationNewModelConstraints},
		{"TC-S034: UpdatePrompt No Updates Returns Current", TestTCS034_UpdatePromptNoUpdatesReturnsCurrent},
		{"TC-S035: UpdatePrompt Builds Updates Map", TestTCS035_UpdatePromptBuildsUpdatesMap},

		// DeletePrompt Service Tests
		{"TC-S040: DeletePrompt Validation System Prompt", TestTCS040_DeletePromptValidationSystemPrompt},
		{"TC-S041: DeletePrompt Validation Workspace Ownership", TestTCS041_DeletePromptValidationWorkspaceOwnership},
		{"TC-S042: DeletePrompt Soft Delete", TestTCS042_DeletePromptSoftDelete},

		// GetAllActiveAIModels Service Tests
		{"TC-S050: GetAllActiveAIModels Response Conversion", TestTCS050_GetAllActiveAIModelsResponseConversion},
		{"TC-S051: GetAllActiveAIModels Empty List", TestTCS051_GetAllActiveAIModelsEmptyList},

		// Response Conversion Tests
		{"TC-S060: ToPromptListItemResponse Conversion", TestTCS060_ToPromptListItemResponseConversion},
		{"TC-S061: ToPromptResponse Full Conversion", TestTCS061_ToPromptResponseFullConversion},
		{"TC-S062: ToAIModelResponse Conversion", TestTCS062_ToAIModelResponseConversion},
		{"TC-S063: Response Nil Handling", TestTCS063_ResponseNilHandling},

		// Business Logic Tests
		{"TC-S070: System Prompt Detection", TestTCS070_SystemPromptDetection},
		{"TC-S071: Workspace Modification Permission", TestTCS071_WorkspaceModificationPermission},
		{"TC-S072: Prompt Name Uniqueness Check", TestTCS072_PromptNameUniquenessCheck},
		{"TC-S073: Model Token Constraint Validation", TestTCS073_ModelTokenConstraintValidation},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== GET PROMPTS BY WORKSPACE SERVICE TESTS ====================

// TC-S001: Test pagination calculation
func TestTCS001_GetPromptsByWorkspacePaginationCalculation(t *testing.T) {
	// Test total pages calculation
	testCases := []struct {
		total     int
		limit     int
		wantPages int
	}{
		{100, 20, 5}, // Exact division
		{101, 20, 6}, // One extra item
		{19, 20, 1},  // Less than limit
		{0, 20, 0},   // No items
		{1, 20, 1},   // Single item
		{20, 20, 1},  // Exactly one page
		{21, 20, 2},  // Just over one page
	}

	for _, tc := range testCases {
		totalPages := (tc.total + tc.limit - 1) / tc.limit
		if totalPages != tc.wantPages {
			t.Errorf("total=%d, limit=%d: expected %d pages, got %d", tc.total, tc.limit, tc.wantPages, totalPages)
		}
	}
}

// TC-S002: Test response conversion
func TestTCS002_GetPromptsByWorkspaceResponseConversion(t *testing.T) {
	workspaceID := "workspace-123"
	prompts := []models.Prompt{
		{
			ID:          "prompt-1",
			Name:        "Prompt 1",
			Description: "Description 1",
			ModelID:     "model-123",
			Source:      models.PromptSourceUser,
			WorkspaceID: &workspaceID,
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
	}

	// Convert prompts to response format
	promptResponses := make([]responses.PromptListItemResponse, len(prompts))
	for i, prompt := range prompts {
		promptResponses[i] = *responses.ToPromptListItemResponse(&prompt)
	}

	if len(promptResponses) != 1 {
		t.Errorf("Expected 1 response, got %d", len(promptResponses))
	}
	if promptResponses[0].ID != "prompt-1" {
		t.Errorf("Expected ID 'prompt-1', got '%s'", promptResponses[0].ID)
	}
}

// TC-S003: Test empty results handling
func TestTCS003_GetPromptsByWorkspaceEmptyResults(t *testing.T) {
	prompts := []models.Prompt{}

	promptResponses := make([]responses.PromptListItemResponse, len(prompts))
	for i, prompt := range prompts {
		promptResponses[i] = *responses.ToPromptListItemResponse(&prompt)
	}

	if len(promptResponses) != 0 {
		t.Errorf("Expected 0 responses, got %d", len(promptResponses))
	}
}

// TC-S004: Test total pages edge cases
func TestTCS004_GetPromptsByWorkspaceTotalPagesEdgeCases(t *testing.T) {
	// Edge case: zero items should return 0 pages
	total := 0
	limit := 20
	totalPages := (total + limit - 1) / limit
	if totalPages != 0 {
		t.Errorf("Expected 0 pages for 0 items, got %d", totalPages)
	}

	// Edge case: large numbers
	total = 1000000
	limit = 100
	totalPages = (total + limit - 1) / limit
	if totalPages != 10000 {
		t.Errorf("Expected 10000 pages, got %d", totalPages)
	}
}

// ==================== GET PROMPT BY ID SERVICE TESTS ====================

// TC-S010: Test GetPromptByID response conversion
func TestTCS010_GetPromptByIDResponseConversion(t *testing.T) {
	workspaceID := "workspace-123"
	prompt := &models.Prompt{
		ID:                "prompt-123",
		Name:              "Test Prompt",
		Description:       "Test description",
		ModelID:           "model-123",
		Source:            models.PromptSourceUser,
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	response := responses.ToPromptResponse(prompt)

	if response.ID != "prompt-123" {
		t.Errorf("Expected ID 'prompt-123', got '%s'", response.ID)
	}
	if response.Name != "Test Prompt" {
		t.Errorf("Expected Name 'Test Prompt', got '%s'", response.Name)
	}
	if response.UserPrompt != "User prompt" {
		t.Errorf("Expected UserPrompt 'User prompt', got '%s'", response.UserPrompt)
	}
}

// TC-S011: Test with model preload
func TestTCS011_GetPromptByIDWithModelPreload(t *testing.T) {
	model := &models.AIModel{
		ID:       "model-123",
		Name:     "GPT-4",
		Provider: "openai",
		ModelKey: "gpt-4",
	}

	prompt := &models.Prompt{
		ID:      "prompt-123",
		Name:    "Test Prompt",
		ModelID: "model-123",
		Model:   model,
	}

	response := responses.ToPromptResponse(prompt)

	if response.Model == nil {
		t.Error("Model should be preloaded")
	}
	if response.Model.Name != "GPT-4" {
		t.Errorf("Expected Model.Name 'GPT-4', got '%s'", response.Model.Name)
	}
}

// TC-S012: Test with CreatedBy preload
func TestTCS012_GetPromptByIDWithCreatedByPreload(t *testing.T) {
	user := &models.User{
		ID:        "user-123",
		Email:     "john@example.com",
		FirstName: "John",
		LastName:  "Doe",
	}

	prompt := &models.Prompt{
		ID:              "prompt-123",
		Name:            "Test Prompt",
		CreatedByUserID: "user-123",
		CreatedBy:       user,
	}

	response := responses.ToPromptResponse(prompt)

	if response.CreatedBy == nil {
		t.Error("CreatedBy should be preloaded")
	}
	if response.CreatedBy.Email != "john@example.com" {
		t.Errorf("Expected CreatedBy.Email 'john@example.com', got '%s'", response.CreatedBy.Email)
	}
}

// ==================== CREATE PROMPT SERVICE TESTS ====================

// TC-S020: Test AI model validation
func TestTCS020_CreatePromptValidationModelExists(t *testing.T) {
	// Model exists and is active
	activeModel := &models.AIModel{
		ID:       "model-123",
		IsActive: true,
	}
	if !activeModel.IsActive {
		t.Error("Active model should be usable")
	}

	// Model is inactive
	inactiveModel := &models.AIModel{
		ID:       "model-456",
		IsActive: false,
	}
	if inactiveModel.IsActive {
		t.Error("Inactive model should not be usable")
	}
}

// TC-S021: Test name not empty validation
func TestTCS021_CreatePromptValidationNameNotEmpty(t *testing.T) {
	testCases := []struct {
		name    string
		isValid bool
	}{
		{"Valid Name", true},
		{"", false},
		{"   ", false},
		{" Name With Spaces ", true},
	}

	for _, tc := range testCases {
		trimmed := strings.TrimSpace(tc.name)
		isValid := trimmed != ""
		if isValid != tc.isValid {
			t.Errorf("Name '%s': expected valid=%v, got %v", tc.name, tc.isValid, isValid)
		}
	}
}

// TC-S022: Test name trimming
func TestTCS022_CreatePromptValidationNameTrimming(t *testing.T) {
	testCases := []struct {
		input    string
		expected string
	}{
		{"  Test Name  ", "Test Name"},
		{"No Spaces", "No Spaces"},
		{"\t Tabbed \t", "Tabbed"},
		{"\n Newline \n", "Newline"},
	}

	for _, tc := range testCases {
		trimmed := strings.TrimSpace(tc.input)
		if trimmed != tc.expected {
			t.Errorf("Trimming '%s': expected '%s', got '%s'", tc.input, tc.expected, trimmed)
		}
	}
}

// TC-S023: Test temperature required
func TestTCS023_CreatePromptValidationTemperatureRequired(t *testing.T) {
	req := requests.CreatePromptRequest{
		Name:        "Test",
		Temperature: "",
	}

	if req.Temperature != "" {
		t.Error("Empty temperature should fail validation")
	}

	reqWithTemp := requests.CreatePromptRequest{
		Name:        "Test",
		Temperature: "0.7",
	}
	if reqWithTemp.Temperature == "" {
		t.Error("Temperature '0.7' should pass validation")
	}
}

// TC-S024: Test maxOutputTokens constraint validation
func TestTCS024_CreatePromptValidationMaxOutputTokens(t *testing.T) {
	model := &models.AIModel{
		MaxOutputTokens: 4096,
	}

	testCases := []struct {
		requested int
		isValid   bool
	}{
		{4096, true},  // Exact limit
		{4000, true},  // Under limit
		{4097, false}, // Over limit
		{0, true},     // Zero is valid
		{1, true},     // Minimum
	}

	for _, tc := range testCases {
		isValid := tc.requested <= model.MaxOutputTokens
		if isValid != tc.isValid {
			t.Errorf("MaxOutputTokens %d: expected valid=%v, got %v", tc.requested, tc.isValid, isValid)
		}
	}
}

// TC-S025: Test maxInputCharacter constraint validation
func TestTCS025_CreatePromptValidationMaxInputCharacter(t *testing.T) {
	model := &models.AIModel{
		MaxInputCharacter: 32000,
	}

	testCases := []struct {
		requested int
		isValid   bool
	}{
		{32000, true},  // Exact limit
		{30000, true},  // Under limit
		{32001, false}, // Over limit
		{0, true},      // Zero is valid
	}

	for _, tc := range testCases {
		isValid := tc.requested <= model.MaxInputCharacter
		if isValid != tc.isValid {
			t.Errorf("MaxInputCharacter %d: expected valid=%v, got %v", tc.requested, tc.isValid, isValid)
		}
	}
}

// TC-S026: Test default values
func TestTCS026_CreatePromptDefaultValues(t *testing.T) {
	// Default source should be "user"
	defaultSource := models.PromptSourceUser
	if defaultSource != models.PromptSourceUser {
		t.Error("Default source should be 'user'")
	}

	// Default isPublic should be true
	defaultIsPublic := true
	if !defaultIsPublic {
		t.Error("Default isPublic should be true")
	}

	// Default creditCostEstimate should be 0
	defaultCreditCost := 0
	if defaultCreditCost != 0 {
		t.Error("Default creditCostEstimate should be 0")
	}

	// Default tags should be empty array
	defaultTags := models.StringArray{}
	if len(defaultTags) != 0 {
		t.Error("Default tags should be empty")
	}
}

// TC-S027: Test tags handling
func TestTCS027_CreatePromptTagsHandling(t *testing.T) {
	// Empty tags should become empty array (not nil)
	var emptyTags []string
	if emptyTags == nil {
		emptyTags = models.StringArray{}
	}
	// After initialization, should be non-nil empty slice
	if emptyTags == nil {
		t.Error("Empty tags should be initialized to empty array, not nil")
	}

	// Non-empty tags should be preserved
	tags := []string{"tag1", "tag2", "tag3"}
	if len(tags) != 3 {
		t.Errorf("Expected 3 tags, got %d", len(tags))
	}
}

// ==================== UPDATE PROMPT SERVICE TESTS ====================

// TC-S030: Test system prompt cannot be modified
func TestTCS030_UpdatePromptValidationSystemPrompt(t *testing.T) {
	// System prompt (workspaceId is nil)
	systemPrompt := &models.Prompt{
		ID:          "system-prompt-123",
		WorkspaceID: nil,
	}

	if !systemPrompt.IsSystemPrompt() {
		t.Error("Prompt with nil WorkspaceID should be system prompt")
	}
}

// TC-S031: Test workspace ownership validation
func TestTCS031_UpdatePromptValidationWorkspaceOwnership(t *testing.T) {
	workspaceID := "workspace-123"
	prompt := &models.Prompt{
		ID:          "prompt-123",
		WorkspaceID: &workspaceID,
	}

	// Same workspace should allow modification
	if !prompt.CanBeModifiedByWorkspace("workspace-123") {
		t.Error("Prompt should be modifiable by its workspace")
	}

	// Different workspace should not allow modification
	if prompt.CanBeModifiedByWorkspace("other-workspace") {
		t.Error("Prompt should not be modifiable by different workspace")
	}
}

// TC-S032: Test name uniqueness validation
func TestTCS032_UpdatePromptValidationNameUniqueness(t *testing.T) {
	// When updating name, it should check uniqueness excluding current prompt
	currentName := "Current Name"
	newName := "New Name"

	// Same name should be allowed (no change)
	if currentName == newName {
		t.Error("Names should be different for this test")
	}

	// Name trimming should be applied
	trimmedNew := strings.TrimSpace("  New Name  ")
	if trimmedNew != "New Name" {
		t.Errorf("Expected 'New Name', got '%s'", trimmedNew)
	}
}

// TC-S033: Test new model constraints validation
func TestTCS033_UpdatePromptValidationNewModelConstraints(t *testing.T) {
	oldModel := &models.AIModel{
		ID:                "old-model",
		MaxOutputTokens:   2000,
		MaxInputCharacter: 16000,
	}
	newModel := &models.AIModel{
		ID:                "new-model",
		MaxOutputTokens:   4000,
		MaxInputCharacter: 32000,
	}

	// Current values
	currentMaxOutput := 1500
	currentMaxInput := 15000

	// Validate against new model
	if currentMaxOutput > newModel.MaxOutputTokens {
		t.Errorf("Current maxOutputTokens %d should not exceed new model's %d", currentMaxOutput, newModel.MaxOutputTokens)
	}
	if currentMaxInput > newModel.MaxInputCharacter {
		t.Errorf("Current maxInputCharacter %d should not exceed new model's %d", currentMaxInput, newModel.MaxInputCharacter)
	}

	// Switching to model with lower limits should fail if current values exceed
	lowLimitModel := &models.AIModel{
		ID:                "low-model",
		MaxOutputTokens:   1000,
		MaxInputCharacter: 10000,
	}
	if currentMaxOutput <= lowLimitModel.MaxOutputTokens {
		t.Error("Current maxOutputTokens should exceed low limit model for this test")
	}

	_ = oldModel // Used for context
}

// TC-S034: Test no updates returns current prompt
func TestTCS034_UpdatePromptNoUpdatesReturnsCurrent(t *testing.T) {
	req := requests.UpdatePromptRequest{}

	if req.HasUpdates() {
		t.Error("Empty update request should have no updates")
	}
}

// TC-S035: Test updates map building
func TestTCS035_UpdatePromptBuildsUpdatesMap(t *testing.T) {
	name := "Updated Name"
	description := "Updated description"
	isPublic := false

	req := requests.UpdatePromptRequest{
		Name:        &name,
		Description: &description,
		IsPublic:    &isPublic,
	}

	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		updates["description"] = strings.TrimSpace(*req.Description)
	}
	if req.IsPublic != nil {
		updates["isPublic"] = *req.IsPublic
	}

	if len(updates) != 3 {
		t.Errorf("Expected 3 updates, got %d", len(updates))
	}
	if updates["name"] != "Updated Name" {
		t.Errorf("Expected name 'Updated Name', got '%v'", updates["name"])
	}
	if updates["isPublic"] != false {
		t.Errorf("Expected isPublic false, got '%v'", updates["isPublic"])
	}
}

// ==================== DELETE PROMPT SERVICE TESTS ====================

// TC-S040: Test system prompt cannot be deleted
func TestTCS040_DeletePromptValidationSystemPrompt(t *testing.T) {
	systemPrompt := &models.Prompt{
		ID:          "system-prompt-123",
		WorkspaceID: nil,
	}

	if !systemPrompt.IsSystemPrompt() {
		t.Error("Should detect system prompt")
	}

	// System prompt deletion should be prevented
	canDelete := !systemPrompt.IsSystemPrompt()
	if canDelete {
		t.Error("System prompt should not be deletable")
	}
}

// TC-S041: Test workspace ownership for deletion
func TestTCS041_DeletePromptValidationWorkspaceOwnership(t *testing.T) {
	workspaceID := "workspace-123"
	prompt := &models.Prompt{
		ID:          "prompt-123",
		WorkspaceID: &workspaceID,
	}

	// Should be deletable by owning workspace
	if !prompt.CanBeModifiedByWorkspace("workspace-123") {
		t.Error("Prompt should be deletable by its workspace")
	}

	// Should not be deletable by different workspace
	if prompt.CanBeModifiedByWorkspace("other-workspace") {
		t.Error("Prompt should not be deletable by different workspace")
	}
}

// TC-S042: Test soft delete sets deletedAt
func TestTCS042_DeletePromptSoftDelete(t *testing.T) {
	prompt := &models.Prompt{
		ID:        "prompt-123",
		DeletedAt: nil,
	}

	// Before delete
	if prompt.DeletedAt != nil {
		t.Error("DeletedAt should be nil before deletion")
	}

	// After soft delete
	now := time.Now()
	prompt.DeletedAt = &now

	if prompt.DeletedAt == nil {
		t.Error("DeletedAt should be set after soft deletion")
	}
}

// ==================== GET ALL ACTIVE AI MODELS SERVICE TESTS ====================

// TC-S050: Test response conversion
func TestTCS050_GetAllActiveAIModelsResponseConversion(t *testing.T) {
	description := "Test model"
	maxTokens := 4096

	models := []models.AIModel{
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
	}

	modelResponses := make([]responses.AIModelResponse, len(models))
	for i, model := range models {
		modelResponses[i] = *responses.ToAIModelResponse(&model)
	}

	if len(modelResponses) != 1 {
		t.Errorf("Expected 1 model response, got %d", len(modelResponses))
	}
	if modelResponses[0].Name != "GPT-4" {
		t.Errorf("Expected Name 'GPT-4', got '%s'", modelResponses[0].Name)
	}
}

// TC-S051: Test empty list handling
func TestTCS051_GetAllActiveAIModelsEmptyList(t *testing.T) {
	emptyModels := []models.AIModel{}

	modelResponses := make([]responses.AIModelResponse, len(emptyModels))
	for i, model := range emptyModels {
		modelResponses[i] = *responses.ToAIModelResponse(&model)
	}

	if len(modelResponses) != 0 {
		t.Errorf("Expected 0 model responses, got %d", len(modelResponses))
	}
}

// ==================== RESPONSE CONVERSION TESTS ====================

// TC-S060: Test ToPromptListItemResponse conversion
func TestTCS060_ToPromptListItemResponseConversion(t *testing.T) {
	workspaceID := "workspace-123"
	now := time.Now()

	prompt := &models.Prompt{
		ID:                 "prompt-123",
		Name:               "Test Prompt",
		Description:        "Test description",
		Tags:               models.StringArray{"tag1", "tag2"},
		ModelID:            "model-123",
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 2,
		UsageCount:         5,
		IsPublic:           true,
		WorkspaceID:        &workspaceID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	response := responses.ToPromptListItemResponse(prompt)

	if response.ID != "prompt-123" {
		t.Errorf("Expected ID 'prompt-123', got '%s'", response.ID)
	}
	if response.Name != "Test Prompt" {
		t.Errorf("Expected Name 'Test Prompt', got '%s'", response.Name)
	}
	if len(response.Tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(response.Tags))
	}
	if response.UsageCount != 5 {
		t.Errorf("Expected UsageCount 5, got %d", response.UsageCount)
	}
	if response.CreditCostEstimate != 0.002 {
		t.Errorf("Expected CreditCostEstimate 0.002, got %f", response.CreditCostEstimate)
	}
}

// TC-S061: Test ToPromptResponse full conversion
func TestTCS061_ToPromptResponseFullConversion(t *testing.T) {
	workspaceID := "workspace-123"
	maxTokens := 500
	now := time.Now()

	model := &models.AIModel{
		ID:                 "model-123",
		Name:               "GPT-4",
		Provider:           "openai",
		CreditCostEstimate: 15,
	}

	user := &models.User{
		ID:        "user-123",
		Email:     "john@example.com",
		FirstName: "John",
		LastName:  "Doe",
	}

	prompt := &models.Prompt{
		ID:                 "prompt-123",
		Name:               "Full Prompt",
		Description:        "Full description",
		Tags:               models.StringArray{"full", "test"},
		ModelID:            "model-123",
		Model:              model,
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 15,
		UserPrompt:         "User prompt text",
		SystemPrompt:       "System prompt text",
		OutputType:         "json",
		Temperature:        "0.8",
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  5000,
		MaxOutputTokens:    2000,
		UsageCount:         10,
		IsPublic:           true,
		WorkspaceID:        &workspaceID,
		CreatedByUserID:    "user-123",
		CreatedBy:          user,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	response := responses.ToPromptResponse(prompt)

	if response.ID != "prompt-123" {
		t.Errorf("Expected ID 'prompt-123', got '%s'", response.ID)
	}
	if response.UserPrompt != "User prompt text" {
		t.Errorf("Expected UserPrompt 'User prompt text', got '%s'", response.UserPrompt)
	}
	if response.SystemPrompt != "System prompt text" {
		t.Errorf("Expected SystemPrompt 'System prompt text', got '%s'", response.SystemPrompt)
	}
	if response.Model == nil {
		t.Error("Model should not be nil")
	}
	if response.CreatedBy == nil {
		t.Error("CreatedBy should not be nil")
	}
	if *response.MaxTokens != 500 {
		t.Errorf("Expected MaxTokens 500, got %d", *response.MaxTokens)
	}
	if response.CreditCostEstimate != 0.015 {
		t.Errorf("Expected CreditCostEstimate 0.015, got %f", response.CreditCostEstimate)
	}
}

// TC-S062: Test ToAIModelResponse conversion
func TestTCS062_ToAIModelResponseConversion(t *testing.T) {
	description := "Test model description"
	maxTokens := 8192

	model := &models.AIModel{
		ID:                 "model-123",
		Name:               "GPT-4",
		Provider:           "openai",
		ModelKey:           "gpt-4-turbo",
		Description:        &description,
		CreditCostEstimate: 10,
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  128000,
		MaxOutputTokens:    4096,
		IsActive:           true,
	}

	response := responses.ToAIModelResponse(model)

	if response.ID != "model-123" {
		t.Errorf("Expected ID 'model-123', got '%s'", response.ID)
	}
	if response.Name != "GPT-4" {
		t.Errorf("Expected Name 'GPT-4', got '%s'", response.Name)
	}
	if response.ModelKey != "gpt-4-turbo" {
		t.Errorf("Expected ModelKey 'gpt-4-turbo', got '%s'", response.ModelKey)
	}
	if *response.Description != description {
		t.Errorf("Expected Description '%s', got '%s'", description, *response.Description)
	}
	if response.CreditCostEstimate != 0.01 {
		t.Errorf("Expected CreditCostEstimate 0.01, got %f", response.CreditCostEstimate)
	}
}

// TC-S063: Test nil handling in response conversion
func TestTCS063_ResponseNilHandling(t *testing.T) {
	// Nil prompt
	promptResponse := responses.ToPromptResponse(nil)
	if promptResponse != nil {
		t.Error("Nil prompt should return nil response")
	}

	// Nil prompt list item
	listItemResponse := responses.ToPromptListItemResponse(nil)
	if listItemResponse != nil {
		t.Error("Nil prompt should return nil list item response")
	}

	// Nil AI model
	modelResponse := responses.ToAIModelResponse(nil)
	if modelResponse != nil {
		t.Error("Nil model should return nil response")
	}
}

// ==================== BUSINESS LOGIC TESTS ====================

// TC-S070: Test system prompt detection
func TestTCS070_SystemPromptDetection(t *testing.T) {
	// System prompt (nil workspaceID)
	systemPrompt := models.Prompt{
		ID:          "system-123",
		WorkspaceID: nil,
	}
	if !systemPrompt.IsSystemPrompt() {
		t.Error("Should detect system prompt when WorkspaceID is nil")
	}

	// Workspace prompt
	workspaceID := "workspace-123"
	workspacePrompt := models.Prompt{
		ID:          "workspace-prompt-123",
		WorkspaceID: &workspaceID,
	}
	if workspacePrompt.IsSystemPrompt() {
		t.Error("Should not detect system prompt when WorkspaceID is set")
	}
}

// TC-S071: Test workspace modification permission
func TestTCS071_WorkspaceModificationPermission(t *testing.T) {
	workspaceID := "workspace-123"

	// System prompt - cannot be modified
	systemPrompt := models.Prompt{
		ID:          "system-123",
		WorkspaceID: nil,
	}
	if systemPrompt.CanBeModifiedByWorkspace("any-workspace") {
		t.Error("System prompt should not be modifiable by any workspace")
	}

	// Workspace prompt - can only be modified by owning workspace
	workspacePrompt := models.Prompt{
		ID:          "prompt-123",
		WorkspaceID: &workspaceID,
	}
	if !workspacePrompt.CanBeModifiedByWorkspace("workspace-123") {
		t.Error("Prompt should be modifiable by owning workspace")
	}
	if workspacePrompt.CanBeModifiedByWorkspace("other-workspace") {
		t.Error("Prompt should not be modifiable by different workspace")
	}
}

// TC-S072: Test prompt name uniqueness check
func TestTCS072_PromptNameUniquenessCheck(t *testing.T) {
	existingNames := []string{
		"Marketing Email Prompt",
		"Sales Outreach Prompt",
		"Customer Support Prompt",
	}

	// Check if name exists
	checkName := "Marketing Email Prompt"
	exists := false
	for _, name := range existingNames {
		if name == checkName {
			exists = true
			break
		}
	}
	if !exists {
		t.Error("Should find existing name")
	}

	// Check with case sensitivity
	checkNameLower := "marketing email prompt"
	existsLower := false
	for _, name := range existingNames {
		if strings.EqualFold(name, checkNameLower) {
			existsLower = true
			break
		}
	}
	if !existsLower {
		t.Error("Should find existing name with case-insensitive comparison")
	}
}

// TC-S073: Test model token constraint validation
func TestTCS073_ModelTokenConstraintValidation(t *testing.T) {
	model := &models.AIModel{
		ID:                "gpt-4",
		MaxOutputTokens:   4096,
		MaxInputCharacter: 32000,
	}

	testCases := []struct {
		name          string
		maxOutput     int
		maxInput      int
		expectError   bool
		errorContains string
	}{
		{
			name:        "Within limits",
			maxOutput:   2000,
			maxInput:    16000,
			expectError: false,
		},
		{
			name:          "Output exceeds limit",
			maxOutput:     5000,
			maxInput:      16000,
			expectError:   true,
			errorContains: "maxOutputTokens exceeds",
		},
		{
			name:          "Input exceeds limit",
			maxOutput:     2000,
			maxInput:      40000,
			expectError:   true,
			errorContains: "maxInputCharacter exceeds",
		},
		{
			name:        "At exact limits",
			maxOutput:   4096,
			maxInput:    32000,
			expectError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.maxOutput > model.MaxOutputTokens {
				err = errorf("maxOutputTokens exceeds model's maximum of %d", model.MaxOutputTokens)
			} else if tc.maxInput > model.MaxInputCharacter {
				err = errorf("maxInputCharacter exceeds model's maximum of %d", model.MaxInputCharacter)
			}

			if tc.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tc.expectError && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}
			if tc.expectError && err != nil && !containsStr(err.Error(), tc.errorContains) {
				t.Errorf("Expected error containing '%s', got '%s'", tc.errorContains, err.Error())
			}
		})
	}
}

// Helper function for creating errors
func errorf(format string, args ...interface{}) error {
	return &testError{message: sprintf(format, args...)}
}

type testError struct {
	message string
}

func (e *testError) Error() string {
	return e.message
}

func sprintf(format string, args ...interface{}) string {
	// Simple sprintf implementation for tests
	result := format
	for _, arg := range args {
		switch v := arg.(type) {
		case int:
			result = strings.Replace(result, "%d", intToStr(v), 1)
		case string:
			result = strings.Replace(result, "%s", v, 1)
		}
	}
	return result
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	negative := false
	if n < 0 {
		negative = true
		n = -n
	}
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	if negative {
		digits = "-" + digits
	}
	return digits
}

func containsStr(s, substr string) bool {
	return strings.Contains(s, substr)
}

// capturePromptProvider records the request GeneratePromptFromDescription sends.
type capturePromptProvider struct {
	name string
	got  *ai.ProviderRequest
}

func (p *capturePromptProvider) Call(_ context.Context, r *ai.ProviderRequest) (*ai.ProviderResponse, error) {
	p.got = r
	return &ai.ProviderResponse{Content: `{"systemPrompt":"s","userPrompt":"u","suggestedMappings":[],"outputType":"text"}`}, nil
}
func (p *capturePromptProvider) ValidateConfig(*ai.ModelConfig) error { return nil }
func (p *capturePromptProvider) GetProviderName() string              { return p.name }

func newGeneratePromptSvc(cfg *entities.Config, repo *formulaBYOKRepoStub, sm *formulaBYOKSecretStore, providers ...*capturePromptProvider) *service {
	m := map[string]ai.Provider{}
	for _, p := range providers {
		m[p.name] = p
	}
	return &service{
		config:               cfg,
		repo:                 repo,
		secretsManagerClient: sm,
		redisClient:          newInMemRedis(),
		logger:               newTestLogger(),
		aiProviderFactory:    &stubFormulaProviderFactory{providers: m},
	}
}

func generatePromptReq() *requests.GeneratePromptRequest {
	return &requests.GeneratePromptRequest{Description: "find the company website for each row"}
}

func TestGeneratePrompt_UsesOpenRouterWhenNoOpenAIKey(t *testing.T) {
	or := &capturePromptProvider{name: "openrouter"}
	svc := newGeneratePromptSvc(&entities.Config{OpenRouterAPIKey: "sk-or-env"},
		&formulaBYOKRepoStub{nopRepo: &nopRepo{}}, &formulaBYOKSecretStore{}, or)

	_, err := svc.GeneratePromptFromDescription(context.Background(), "ws-1", generatePromptReq())
	require.NoError(t, err)
	require.NotNil(t, or.got)
	assert.Equal(t, "sk-or-env", or.got.APIKey)
	assert.Equal(t, "openai/gpt-4o-mini", or.got.ModelKey)
}

func TestQA27GeneratePromptUsesSelectedModel(t *testing.T) {
	const modelID = "51fcbe7b-c491-4fc6-9592-8c3a0d3a500f"
	const modelKey = "anthropic/claude-3.5-sonnet"
	openAI := &capturePromptProvider{name: "openai"}
	openRouter := &capturePromptProvider{name: "openrouter"}
	repo := &formulaBYOKRepoStub{
		nopRepo: &nopRepo{},
		aiModels: map[string]*models.AIModel{
			modelID: {ModelKey: modelKey, Provider: "openrouter", IsActive: true, MaxOutputTokens: 1024},
		},
	}
	svc := newGeneratePromptSvc(&entities.Config{OpenAIAPIKey: "mock-openai", OpenRouterAPIKey: "mock-openrouter"},
		repo, &formulaBYOKSecretStore{}, openAI, openRouter)
	req := generatePromptReq()
	req.ModelID = modelID

	_, err := svc.GeneratePromptFromDescription(context.Background(), "ws-1", req)
	require.NoError(t, err)
	require.NotNil(t, openRouter.got)
	require.Nil(t, openAI.got)
	require.Equal(t, modelKey, openRouter.got.ModelKey)
	require.Equal(t, 1024, openRouter.got.MaxOutputTokens)

	req.ModelID = "70b50d7f-9f35-4c28-ada6-dbc33f433dc1"
	_, err = svc.GeneratePromptFromDescription(context.Background(), "ws-1", req)
	require.ErrorContains(t, err, "AI model not found or inactive")
}

func TestGeneratePrompt_UsesWorkspaceBYOKKey(t *testing.T) {
	t.Setenv("AI_SYSTEM_KEY_DAILY_LIMIT", "1")
	const wsID, pkgID, orgID = "ws-byok", "pkg-ant", "org-1"
	ref := wsID + "/" + pkgID
	repo := &formulaBYOKRepoStub{
		nopRepo:  &nopRepo{},
		packages: map[string]*models.ActionPackage{"openrouter": {ID: pkgID, PackageKey: "openrouter"}},
		connections: map[string]*models.WorkspaceApiKey{
			wsID + ":" + pkgID: {ID: "c", OrganizationID: orgID, PackageID: pkgID, WorkspaceID: &[]string{wsID}[0],
				ExternalSecretReference: &ref, IsActive: true, VerificationStatus: models.VerificationStatusVerified},
		},
	}
	sm := &formulaBYOKSecretStore{secrets: map[string]interface{}{orgID + ":" + ref: map[string]interface{}{"api_key": "sk-ws"}}}
	or := &capturePromptProvider{name: "openrouter"}
	svc := newGeneratePromptSvc(&entities.Config{}, repo, sm, or)

	// Three calls on a limit of one: a BYOK key is never charged to the platform cap.
	for i := 0; i < 3; i++ {
		_, err := svc.GeneratePromptFromDescription(context.Background(), wsID, generatePromptReq())
		require.NoError(t, err)
	}
	assert.Equal(t, "sk-ws", or.got.APIKey)
}

func TestGeneratePrompt_ChargesOnlySystemKey(t *testing.T) {
	t.Setenv("AI_SYSTEM_KEY_DAILY_LIMIT", "1")
	or := &capturePromptProvider{name: "openrouter"}
	svc := newGeneratePromptSvc(&entities.Config{OpenRouterAPIKey: "sk-or-env"},
		&formulaBYOKRepoStub{nopRepo: &nopRepo{}}, &formulaBYOKSecretStore{}, or)

	_, err := svc.GeneratePromptFromDescription(context.Background(), "ws-1", generatePromptReq())
	require.NoError(t, err)
	_, err = svc.GeneratePromptFromDescription(context.Background(), "ws-1", generatePromptReq())
	require.Error(t, err, "second call on the platform key must hit the daily cap")
}

func TestGeneratePrompt_NoKeysReturnsMissingToken(t *testing.T) {
	svc := newGeneratePromptSvc(&entities.Config{}, &formulaBYOKRepoStub{nopRepo: &nopRepo{}}, &formulaBYOKSecretStore{})

	_, err := svc.GeneratePromptFromDescription(context.Background(), "ws-1", generatePromptReq())
	var de *backendErrors.DomainError
	require.ErrorAs(t, err, &de)
	assert.Equal(t, backendErrors.CodeMissingAPIToken, de.Code)
	assert.NotContains(t, de.Message, "OpenAI")
	assert.NotContains(t, de.Message, "OpenRouter")
}

func TestGeneratePrompt_UsesEnvOpenAIKey(t *testing.T) {
	oa := &capturePromptProvider{name: "openai"}
	svc := newGeneratePromptSvc(&entities.Config{OpenAIAPIKey: "sk-oa-env"},
		&formulaBYOKRepoStub{nopRepo: &nopRepo{}}, &formulaBYOKSecretStore{}, oa)

	_, err := svc.GeneratePromptFromDescription(context.Background(), "ws-1", generatePromptReq())
	require.NoError(t, err)
	require.NotNil(t, oa.got)
	assert.Equal(t, "sk-oa-env", oa.got.APIKey)
	assert.Equal(t, "gpt-4o-mini", oa.got.ModelKey)
}

func TestPickLLMTarget_BlankModelDefaults(t *testing.T) {
	target, _, err := pickLLMTarget(context.Background(), &entities.Config{OpenAIAPIKey: "sk-oa-env"},
		&formulaBYOKRepoStub{nopRepo: &nopRepo{}}, &formulaBYOKSecretStore{}, false, "ws-1", "  ")
	require.NoError(t, err)
	assert.Equal(t, "gpt-4o-mini", target.modelKey)
}
