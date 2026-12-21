package test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// TestAll_PromptOperations runs all prompt-related data validation tests
// Usage: go test -v -run TestAll_PromptOperations
func TestAll_PromptOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// AIModel tests
		{"TC-101: AIModel Model Structure", TestTC101_AIModelModelStructure},
		{"TC-102: AIModel Required Fields", TestTC102_AIModelRequiredFields},
		{"TC-103: AIModel Optional Fields", TestTC103_AIModelOptionalFields},
		{"TC-104: AIModel IsActive Flag", TestTC104_AIModelIsActiveFlag},
		{"TC-105: AIModel Table Name", TestTC105_AIModelTableName},
		{"TC-106: AIModel Timestamps", TestTC106_AIModelTimestamps},
		{"TC-107: AIModel Response Conversion", TestTC107_AIModelResponseConversion},

		// Prompt model tests
		{"TC-110: Prompt Model Structure", TestTC110_PromptModelStructure},
		{"TC-111: Prompt Required Fields", TestTC111_PromptRequiredFields},
		{"TC-112: Prompt Optional Fields", TestTC112_PromptOptionalFields},
		{"TC-113: Prompt Source Enum", TestTC113_PromptSourceEnum},
		{"TC-114: Prompt Tags Array", TestTC114_PromptTagsArray},
		{"TC-115: Prompt Soft Delete", TestTC115_PromptSoftDelete},
		{"TC-116: Prompt Table Name", TestTC116_PromptTableName},
		{"TC-117: Prompt Timestamps", TestTC117_PromptTimestamps},
		{"TC-118: Prompt System Check", TestTC118_PromptSystemCheck},
		{"TC-119: Prompt Workspace Modification Check", TestTC119_PromptWorkspaceModificationCheck},

		// Prompt request tests
		{"TC-120: Create Prompt Request Validation", TestTC120_CreatePromptRequestValidation},
		{"TC-121: Update Prompt Request HasUpdates", TestTC121_UpdatePromptRequestHasUpdates},
		{"TC-122: List Prompts Query Defaults", TestTC122_ListPromptsQueryDefaults},

		// Prompt response tests
		{"TC-130: Prompt Response Conversion", TestTC130_PromptResponseConversion},
		{"TC-131: Prompt List Item Response Conversion", TestTC131_PromptListItemResponseConversion},
		{"TC-132: Prompt Response Nil Handling", TestTC132_PromptResponseNilHandling},

		// StringArray tests
		{"TC-140: StringArray Value Method", TestTC140_StringArrayValueMethod},
		{"TC-141: StringArray Empty Handling", TestTC141_StringArrayEmptyHandling},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== AIModel Tests ====================

// TC-101: Test AIModel model structure
func TestTC101_AIModelModelStructure(t *testing.T) {
	model := models.AIModel{
		ID:                 "model-123",
		Name:               "GPT-4o",
		Provider:           "openai",
		ModelKey:           "gpt-4o",
		CreditCostEstimate: 10,
		MaxInputCharacter:  128000,
		MaxOutputTokens:    4096,
		IsActive:           true,
	}

	if model.ID != "model-123" {
		t.Errorf("Expected ID 'model-123', got '%s'", model.ID)
	}
	if model.Name != "GPT-4o" {
		t.Errorf("Expected Name 'GPT-4o', got '%s'", model.Name)
	}
	if model.Provider != "openai" {
		t.Errorf("Expected Provider 'openai', got '%s'", model.Provider)
	}
	if model.ModelKey != "gpt-4o" {
		t.Errorf("Expected ModelKey 'gpt-4o', got '%s'", model.ModelKey)
	}
	if model.CreditCostEstimate != 10 {
		t.Errorf("Expected CreditCostEstimate 10, got %d", model.CreditCostEstimate)
	}
	if model.MaxInputCharacter != 128000 {
		t.Errorf("Expected MaxInputCharacter 128000, got %d", model.MaxInputCharacter)
	}
	if model.MaxOutputTokens != 4096 {
		t.Errorf("Expected MaxOutputTokens 4096, got %d", model.MaxOutputTokens)
	}
}

// TC-102: Test AIModel required fields
func TestTC102_AIModelRequiredFields(t *testing.T) {
	model := models.AIModel{
		Name:              "Required Model",
		Provider:          "anthropic",
		ModelKey:          "claude-3",
		MaxInputCharacter: 200000,
		MaxOutputTokens:   8192,
	}

	if model.Name == "" {
		t.Error("Name should be required and not empty")
	}
	if model.Provider == "" {
		t.Error("Provider should be required and not empty")
	}
	if model.ModelKey == "" {
		t.Error("ModelKey should be required and not empty")
	}
	if model.MaxInputCharacter == 0 {
		t.Error("MaxInputCharacter should be required and non-zero")
	}
	if model.MaxOutputTokens == 0 {
		t.Error("MaxOutputTokens should be required and non-zero")
	}
}

// TC-103: Test AIModel optional fields
func TestTC103_AIModelOptionalFields(t *testing.T) {
	description := "Advanced AI model for complex tasks"
	maxTokens := 16000

	model := models.AIModel{
		Name:              "Optional Fields Model",
		Provider:          "openai",
		ModelKey:          "gpt-4o-mini",
		Description:       &description,
		MaxTokens:         &maxTokens,
		MaxInputCharacter: 128000,
		MaxOutputTokens:   4096,
	}

	if model.Description == nil {
		t.Error("Description should be settable")
	}
	if *model.Description != description {
		t.Errorf("Expected Description '%s', got '%s'", description, *model.Description)
	}
	if model.MaxTokens == nil {
		t.Error("MaxTokens should be settable")
	}
	if *model.MaxTokens != maxTokens {
		t.Errorf("Expected MaxTokens %d, got %d", maxTokens, *model.MaxTokens)
	}
}

// TC-104: Test AIModel IsActive flag
func TestTC104_AIModelIsActiveFlag(t *testing.T) {
	// Active model
	activeModel := models.AIModel{
		Name:              "Active Model",
		Provider:          "openai",
		ModelKey:          "active-model",
		MaxInputCharacter: 100000,
		MaxOutputTokens:   4000,
		IsActive:          true,
	}

	if !activeModel.IsActive {
		t.Error("Active model should have IsActive set to true")
	}

	// Inactive model
	inactiveModel := models.AIModel{
		Name:              "Inactive Model",
		Provider:          "openai",
		ModelKey:          "inactive-model",
		MaxInputCharacter: 100000,
		MaxOutputTokens:   4000,
		IsActive:          false,
	}

	if inactiveModel.IsActive {
		t.Error("Inactive model should have IsActive set to false")
	}
}

// TC-105: Test AIModel table name
func TestTC105_AIModelTableName(t *testing.T) {
	model := models.AIModel{}
	tableName := model.TableName()

	if tableName != "AIModel" {
		t.Errorf("Expected table name 'AIModel', got '%s'", tableName)
	}
}

// TC-106: Test AIModel timestamps
func TestTC106_AIModelTimestamps(t *testing.T) {
	now := time.Now()

	model := models.AIModel{
		Name:              "Timestamped Model",
		Provider:          "openai",
		ModelKey:          "ts-model",
		MaxInputCharacter: 100000,
		MaxOutputTokens:   4000,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if model.CreatedAt.IsZero() {
		t.Error("CreatedAt should be set")
	}
	if model.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be set")
	}
}

// TC-107: Test AIModel response conversion
func TestTC107_AIModelResponseConversion(t *testing.T) {
	description := "Test model description"
	maxTokens := 8000

	model := &models.AIModel{
		ID:                 "model-123",
		Name:               "Test Model",
		Provider:           "openai",
		ModelKey:           "test-model",
		Description:        &description,
		CreditCostEstimate: 5,
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  100000,
		MaxOutputTokens:    4000,
		IsActive:           true,
	}

	response := responses.ToAIModelResponse(model)

	if response == nil {
		t.Fatal("Response should not be nil")
	}
	if response.ID != model.ID {
		t.Errorf("Expected ID '%s', got '%s'", model.ID, response.ID)
	}
	if response.Name != model.Name {
		t.Errorf("Expected Name '%s', got '%s'", model.Name, response.Name)
	}
	if response.ModelKey != model.ModelKey {
		t.Errorf("Expected ModelKey '%s', got '%s'", model.ModelKey, response.ModelKey)
	}

	// Test nil model
	nilResponse := responses.ToAIModelResponse(nil)
	if nilResponse != nil {
		t.Error("Nil model should return nil response")
	}
}

// ==================== Prompt Tests ====================

// TC-110: Test Prompt model structure
func TestTC110_PromptModelStructure(t *testing.T) {
	workspaceID := "workspace-123"
	prompt := models.Prompt{
		ID:                 "prompt-123",
		Name:               "Email Extraction",
		Description:        "Extracts emails from text",
		Tags:               models.StringArray{"extraction", "email"},
		ModelID:            "model-123",
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 5,
		UserPrompt:         "Extract emails from: {{input}}",
		SystemPrompt:       "You are an extraction expert.",
		OutputType:         "array",
		Temperature:        "0.3",
		MaxInputCharacter:  10000,
		MaxOutputTokens:    1000,
		UsageCount:         42,
		IsPublic:           true,
		WorkspaceID:        &workspaceID,
		CreatedByUserID:    "user-123",
	}

	if prompt.ID != "prompt-123" {
		t.Errorf("Expected ID 'prompt-123', got '%s'", prompt.ID)
	}
	if prompt.Name != "Email Extraction" {
		t.Errorf("Expected Name 'Email Extraction', got '%s'", prompt.Name)
	}
	if prompt.Source != models.PromptSourceUser {
		t.Errorf("Expected Source 'user', got '%s'", prompt.Source)
	}
	if prompt.UsageCount != 42 {
		t.Errorf("Expected UsageCount 42, got %d", prompt.UsageCount)
	}
}

// TC-111: Test Prompt required fields
func TestTC111_PromptRequiredFields(t *testing.T) {
	workspaceID := "workspace-123"
	prompt := models.Prompt{
		Name:              "Required Prompt",
		Description:       "Description is required",
		ModelID:           "model-123",
		UserPrompt:        "User prompt text",
		SystemPrompt:      "System prompt text",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
	}

	if prompt.Name == "" {
		t.Error("Name should be required and not empty")
	}
	if prompt.Description == "" {
		t.Error("Description should be required and not empty")
	}
	if prompt.ModelID == "" {
		t.Error("ModelID should be required and not empty")
	}
	if prompt.UserPrompt == "" {
		t.Error("UserPrompt should be required and not empty")
	}
	if prompt.SystemPrompt == "" {
		t.Error("SystemPrompt should be required and not empty")
	}
	if prompt.OutputType == "" {
		t.Error("OutputType should be required and not empty")
	}
	if prompt.Temperature == "" {
		t.Error("Temperature should be required and not empty")
	}
	if prompt.CreatedByUserID == "" {
		t.Error("CreatedByUserID should be required and not empty")
	}
}

// TC-112: Test Prompt optional fields
func TestTC112_PromptOptionalFields(t *testing.T) {
	maxTokens := 2000
	updatedByUserID := "user-456"
	outputColumnFormat := json.RawMessage(`{"type": "object", "properties": {"email": {"type": "string"}}}`)

	workspaceID := "workspace-123"
	prompt := models.Prompt{
		Name:               "Optional Fields Prompt",
		Description:        "Test optional fields",
		ModelID:            "model-123",
		UserPrompt:         "User prompt",
		SystemPrompt:       "System prompt",
		OutputType:         "object",
		Temperature:        "0.5",
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  5000,
		MaxOutputTokens:    1000,
		OutputColumnFormat: outputColumnFormat,
		WorkspaceID:        &workspaceID,
		CreatedByUserID:    "user-123",
		UpdatedByUserID:    &updatedByUserID,
	}

	if prompt.MaxTokens == nil {
		t.Error("MaxTokens should be settable")
	}
	if *prompt.MaxTokens != maxTokens {
		t.Errorf("Expected MaxTokens %d, got %d", maxTokens, *prompt.MaxTokens)
	}
	if prompt.UpdatedByUserID == nil {
		t.Error("UpdatedByUserID should be settable")
	}
	if *prompt.UpdatedByUserID != updatedByUserID {
		t.Errorf("Expected UpdatedByUserID '%s', got '%s'", updatedByUserID, *prompt.UpdatedByUserID)
	}
	if len(prompt.OutputColumnFormat) == 0 {
		t.Error("OutputColumnFormat should be settable")
	}
}

// TC-113: Test Prompt source enum
func TestTC113_PromptSourceEnum(t *testing.T) {
	sources := []models.PromptSource{
		models.PromptSourceUser,
		models.PromptSourceSystem,
	}

	expectedValues := []string{"user", "system"}

	for i, source := range sources {
		if string(source) != expectedValues[i] {
			t.Errorf("Expected source value '%s', got '%s'", expectedValues[i], source)
		}

		workspaceID := "workspace-123"
		prompt := models.Prompt{
			Name:              "Source Test",
			Description:       "Test source",
			ModelID:           "model-123",
			Source:            source,
			UserPrompt:        "User prompt",
			SystemPrompt:      "System prompt",
			OutputType:        "text",
			Temperature:       "0.5",
			MaxInputCharacter: 5000,
			MaxOutputTokens:   500,
			WorkspaceID:       &workspaceID,
			CreatedByUserID:   "user-123",
		}

		if prompt.Source != source {
			t.Errorf("Expected source '%s', got '%s'", source, prompt.Source)
		}
	}
}

// TC-114: Test Prompt tags array
func TestTC114_PromptTagsArray(t *testing.T) {
	tags := models.StringArray{"ai", "extraction", "email", "automation"}

	workspaceID := "workspace-123"
	prompt := models.Prompt{
		Name:              "Tags Test",
		Description:       "Test tags",
		Tags:              tags,
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.5",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
	}

	if len(prompt.Tags) != 4 {
		t.Errorf("Expected 4 tags, got %d", len(prompt.Tags))
	}
	if prompt.Tags[0] != "ai" {
		t.Errorf("Expected first tag 'ai', got '%s'", prompt.Tags[0])
	}
	if prompt.Tags[2] != "email" {
		t.Errorf("Expected third tag 'email', got '%s'", prompt.Tags[2])
	}
}

// TC-115: Test Prompt soft delete
func TestTC115_PromptSoftDelete(t *testing.T) {
	now := time.Now()
	workspaceID := "workspace-123"

	prompt := models.Prompt{
		Name:              "Deleted Prompt",
		Description:       "Test soft delete",
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.5",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
		DeletedAt:         &now,
	}

	if prompt.DeletedAt == nil {
		t.Error("DeletedAt should be settable for soft delete")
	}
	if prompt.DeletedAt.IsZero() {
		t.Error("DeletedAt should have a valid timestamp")
	}
}

// TC-116: Test Prompt table name
func TestTC116_PromptTableName(t *testing.T) {
	prompt := models.Prompt{}
	tableName := prompt.TableName()

	if tableName != "Prompt" {
		t.Errorf("Expected table name 'Prompt', got '%s'", tableName)
	}
}

// TC-117: Test Prompt timestamps
func TestTC117_PromptTimestamps(t *testing.T) {
	now := time.Now()
	workspaceID := "workspace-123"

	prompt := models.Prompt{
		Name:              "Timestamped Prompt",
		Description:       "Test timestamps",
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.5",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if prompt.CreatedAt.IsZero() {
		t.Error("CreatedAt should be set")
	}
	if prompt.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be set")
	}
	if !prompt.CreatedAt.Equal(prompt.UpdatedAt) {
		t.Error("CreatedAt and UpdatedAt should be equal for new prompt")
	}
}

// TC-118: Test Prompt system check
func TestTC118_PromptSystemCheck(t *testing.T) {
	// System prompt (no workspace)
	systemPrompt := models.Prompt{
		Name:              "System Prompt",
		Description:       "A system-level prompt",
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.5",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
		WorkspaceID:       nil,
		CreatedByUserID:   "user-123",
	}

	if !systemPrompt.IsSystemPrompt() {
		t.Error("Prompt with nil WorkspaceID should be identified as system prompt")
	}

	// Workspace prompt
	workspaceID := "workspace-123"
	workspacePrompt := models.Prompt{
		Name:              "Workspace Prompt",
		Description:       "A workspace prompt",
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.5",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
	}

	if workspacePrompt.IsSystemPrompt() {
		t.Error("Prompt with WorkspaceID should not be identified as system prompt")
	}
}

// TC-119: Test Prompt workspace modification check
func TestTC119_PromptWorkspaceModificationCheck(t *testing.T) {
	workspaceID := "workspace-123"
	otherWorkspaceID := "workspace-456"

	prompt := models.Prompt{
		Name:              "Workspace Prompt",
		Description:       "Test modification check",
		ModelID:           "model-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.5",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
	}

	// Same workspace should be allowed
	if !prompt.CanBeModifiedByWorkspace(workspaceID) {
		t.Error("Prompt should be modifiable by its own workspace")
	}

	// Different workspace should not be allowed
	if prompt.CanBeModifiedByWorkspace(otherWorkspaceID) {
		t.Error("Prompt should not be modifiable by different workspace")
	}

	// System prompt (nil workspace) should not be modifiable
	systemPrompt := models.Prompt{
		Name:              "System Prompt",
		Description:       "System prompt",
		ModelID:           "model-123",
		WorkspaceID:       nil,
		CreatedByUserID:   "user-123",
		UserPrompt:        "User prompt",
		SystemPrompt:      "System prompt",
		OutputType:        "text",
		Temperature:       "0.5",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   500,
	}

	if systemPrompt.CanBeModifiedByWorkspace(workspaceID) {
		t.Error("System prompt should not be modifiable by any workspace")
	}
}

// ==================== Request Tests ====================

// TC-120: Test CreatePromptRequest validation
func TestTC120_CreatePromptRequestValidation(t *testing.T) {
	isPublic := true

	req := requests.CreatePromptRequest{
		Name:              "Valid Prompt",
		Description:       "Valid description",
		Tags:              []string{"tag1", "tag2"},
		ModelID:           "550e8400-e29b-41d4-a716-446655440000",
		Source:            models.PromptSourceUser,
		UserPrompt:        "User prompt text",
		SystemPrompt:      "System prompt text",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 5000,
		MaxOutputTokens:   1000,
		IsPublic:          &isPublic,
	}

	if req.Name == "" {
		t.Error("Name should be set")
	}
	if req.Description == "" {
		t.Error("Description should be set")
	}
	if len(req.Tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(req.Tags))
	}
	if req.ModelID == "" {
		t.Error("ModelID should be set")
	}
	if req.UserPrompt == "" {
		t.Error("UserPrompt should be set")
	}
	if req.SystemPrompt == "" {
		t.Error("SystemPrompt should be set")
	}
}

// TC-121: Test UpdatePromptRequest HasUpdates
func TestTC121_UpdatePromptRequestHasUpdates(t *testing.T) {
	// Empty request should have no updates
	emptyReq := requests.UpdatePromptRequest{}
	if emptyReq.HasUpdates() {
		t.Error("Empty request should have no updates")
	}

	// Request with name should have updates
	name := "New Name"
	nameReq := requests.UpdatePromptRequest{Name: &name}
	if !nameReq.HasUpdates() {
		t.Error("Request with name should have updates")
	}

	// Request with description should have updates
	desc := "New Description"
	descReq := requests.UpdatePromptRequest{Description: &desc}
	if !descReq.HasUpdates() {
		t.Error("Request with description should have updates")
	}

	// Request with tags should have updates
	tagsReq := requests.UpdatePromptRequest{Tags: []string{"new-tag"}}
	if !tagsReq.HasUpdates() {
		t.Error("Request with tags should have updates")
	}

	// Request with isPublic should have updates
	isPublic := false
	publicReq := requests.UpdatePromptRequest{IsPublic: &isPublic}
	if !publicReq.HasUpdates() {
		t.Error("Request with isPublic should have updates")
	}
}

// TC-122: Test ListPromptsQuery defaults
func TestTC122_ListPromptsQueryDefaults(t *testing.T) {
	query := requests.ListPromptsQuery{}

	// Before setting defaults
	if query.Page != 0 {
		t.Errorf("Expected initial Page 0, got %d", query.Page)
	}
	if query.Limit != 0 {
		t.Errorf("Expected initial Limit 0, got %d", query.Limit)
	}

	// Set defaults
	query.SetDefaults()

	// After setting defaults
	if query.Page != 1 {
		t.Errorf("Expected default Page 1, got %d", query.Page)
	}
	if query.Limit != 20 {
		t.Errorf("Expected default Limit 20, got %d", query.Limit)
	}

	// Non-zero values should not be overwritten
	query2 := requests.ListPromptsQuery{Page: 5, Limit: 50}
	query2.SetDefaults()

	if query2.Page != 5 {
		t.Errorf("Expected Page 5, got %d", query2.Page)
	}
	if query2.Limit != 50 {
		t.Errorf("Expected Limit 50, got %d", query2.Limit)
	}
}

// ==================== Response Tests ====================

// TC-130: Test Prompt response conversion
func TestTC130_PromptResponseConversion(t *testing.T) {
	workspaceID := "workspace-123"
	maxTokens := 2000
	now := time.Now()

	prompt := &models.Prompt{
		ID:                 "prompt-123",
		Name:               "Test Prompt",
		Description:        "Test description",
		Tags:               models.StringArray{"tag1", "tag2"},
		ModelID:            "model-123",
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 5,
		UserPrompt:         "User prompt",
		SystemPrompt:       "System prompt",
		OutputType:         "text",
		Temperature:        "0.7",
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  5000,
		MaxOutputTokens:    1000,
		UsageCount:         10,
		IsPublic:           true,
		WorkspaceID:        &workspaceID,
		CreatedByUserID:    "user-123",
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	response := responses.ToPromptResponse(prompt)

	if response == nil {
		t.Fatal("Response should not be nil")
	}
	if response.ID != prompt.ID {
		t.Errorf("Expected ID '%s', got '%s'", prompt.ID, response.ID)
	}
	if response.Name != prompt.Name {
		t.Errorf("Expected Name '%s', got '%s'", prompt.Name, response.Name)
	}
	if len(response.Tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(response.Tags))
	}
	if response.Source != prompt.Source {
		t.Errorf("Expected Source '%s', got '%s'", prompt.Source, response.Source)
	}
	if response.UsageCount != prompt.UsageCount {
		t.Errorf("Expected UsageCount %d, got %d", prompt.UsageCount, response.UsageCount)
	}
}

// TC-131: Test Prompt list item response conversion
func TestTC131_PromptListItemResponseConversion(t *testing.T) {
	workspaceID := "workspace-123"
	now := time.Now()

	prompt := &models.Prompt{
		ID:          "prompt-123",
		Name:        "List Item Prompt",
		Description: "List item description",
		Tags:        models.StringArray{"tag1"},
		ModelID:     "model-123",
		Source:      models.PromptSourceSystem,
		UsageCount:  100,
		IsPublic:    false,
		WorkspaceID: &workspaceID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	response := responses.ToPromptListItemResponse(prompt)

	if response == nil {
		t.Fatal("Response should not be nil")
	}
	if response.ID != prompt.ID {
		t.Errorf("Expected ID '%s', got '%s'", prompt.ID, response.ID)
	}
	if response.Name != prompt.Name {
		t.Errorf("Expected Name '%s', got '%s'", prompt.Name, response.Name)
	}
	if response.Source != prompt.Source {
		t.Errorf("Expected Source '%s', got '%s'", prompt.Source, response.Source)
	}
	if response.IsPublic != prompt.IsPublic {
		t.Errorf("Expected IsPublic %v, got %v", prompt.IsPublic, response.IsPublic)
	}
}

// TC-132: Test Prompt response nil handling
func TestTC132_PromptResponseNilHandling(t *testing.T) {
	// Nil prompt should return nil
	nilResponse := responses.ToPromptResponse(nil)
	if nilResponse != nil {
		t.Error("Nil prompt should return nil response")
	}

	nilListResponse := responses.ToPromptListItemResponse(nil)
	if nilListResponse != nil {
		t.Error("Nil prompt should return nil list item response")
	}

	// Prompt with nil tags should return empty array in response
	prompt := &models.Prompt{
		ID:              "prompt-123",
		Name:            "No Tags Prompt",
		Description:     "Description",
		Tags:            nil,
		ModelID:         "model-123",
		UserPrompt:      "User prompt",
		SystemPrompt:    "System prompt",
		OutputType:      "text",
		Temperature:     "0.5",
		CreatedByUserID: "user-123",
	}

	response := responses.ToPromptResponse(prompt)
	if response.Tags == nil {
		t.Error("Tags should be empty array, not nil")
	}
	if len(response.Tags) != 0 {
		t.Errorf("Expected 0 tags, got %d", len(response.Tags))
	}
}

// ==================== StringArray Tests ====================

// TC-140: Test StringArray Value method
func TestTC140_StringArrayValueMethod(t *testing.T) {
	tags := models.StringArray{"tag1", "tag2", "tag3"}

	value, err := tags.Value()
	if err != nil {
		t.Errorf("Value() should not return error: %v", err)
	}
	if value == nil {
		t.Error("Value() should return non-nil value")
	}

	// Value should be a PostgreSQL array format string
	valueStr, ok := value.(string)
	if !ok {
		t.Errorf("Value should be string, got %T", value)
	}
	// Expected PostgreSQL array format: {"tag1","tag2","tag3"}
	expected := `{"tag1","tag2","tag3"}`
	if valueStr != expected {
		t.Errorf("Expected '%s', got '%s'", expected, valueStr)
	}
}

// TC-141: Test StringArray empty handling
func TestTC141_StringArrayEmptyHandling(t *testing.T) {
	// Nil StringArray
	var nilArray models.StringArray
	value, err := nilArray.Value()
	if err != nil {
		t.Errorf("Value() on nil should not return error: %v", err)
	}
	if value != "{}" {
		t.Errorf("Value() on nil should return '{}', got '%v'", value)
	}

	// Empty StringArray
	emptyArray := models.StringArray{}
	emptyValue, err := emptyArray.Value()
	if err != nil {
		t.Errorf("Value() on empty should not return error: %v", err)
	}
	if emptyValue == nil {
		t.Error("Value() on empty should return non-nil")
	}

	// Scan nil
	var scannedArray models.StringArray
	err = scannedArray.Scan(nil)
	if err != nil {
		t.Errorf("Scan(nil) should not return error: %v", err)
	}
	if len(scannedArray) != 0 {
		t.Errorf("Scan(nil) should result in empty array, got %d elements", len(scannedArray))
	}

	// Scan empty PostgreSQL array
	var emptyScanned models.StringArray
	err = emptyScanned.Scan([]byte("{}"))
	if err != nil {
		t.Errorf("Scan('{}') should not return error: %v", err)
	}
	if len(emptyScanned) != 0 {
		t.Errorf("Scan('{}') should result in empty array, got %d elements", len(emptyScanned))
	}
}
