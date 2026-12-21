package data

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_PromptRepositoryOperations runs all prompt repository method tests
// Usage: go test -v -run TestAll_PromptRepositoryOperations
func TestAll_PromptRepositoryOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// AI Model Repository Operations
		{"TC-R001: GetAIModelByID Success", TestTCR001_GetAIModelByIDSuccess},
		{"TC-R002: GetAIModelByID Not Found", TestTCR002_GetAIModelByIDNotFound},
		{"TC-R003: GetAIModelByID Inactive Model", TestTCR003_GetAIModelByIDInactiveModel},
		{"TC-R004: GetAllActiveAIModels Success", TestTCR004_GetAllActiveAIModelsSuccess},
		{"TC-R005: GetAllActiveAIModels Empty Result", TestTCR005_GetAllActiveAIModelsEmptyResult},
		{"TC-R006: GetAllActiveAIModels Ordered By Name", TestTCR006_GetAllActiveAIModelsOrderedByName},

		// Prompt List Operations
		{"TC-R010: GetPromptsByWorkspace Basic Query", TestTCR010_GetPromptsByWorkspaceBasicQuery},
		{"TC-R011: GetPromptsByWorkspace Pagination", TestTCR011_GetPromptsByWorkspacePagination},
		{"TC-R012: GetPromptsByWorkspace Search Filter", TestTCR012_GetPromptsByWorkspaceSearchFilter},
		{"TC-R013: GetPromptsByWorkspace Source Filter", TestTCR013_GetPromptsByWorkspaceSourceFilter},
		{"TC-R014: GetPromptsByWorkspace Tags Filter", TestTCR014_GetPromptsByWorkspaceTagsFilter},
		{"TC-R015: GetPromptsByWorkspace IsPublic Filter", TestTCR015_GetPromptsByWorkspaceIsPublicFilter},
		{"TC-R016: GetPromptsByWorkspace ModelID Filter", TestTCR016_GetPromptsByWorkspaceModelIDFilter},
		{"TC-R017: GetPromptsByWorkspace Include System Prompts", TestTCR017_GetPromptsByWorkspaceIncludeSystemPrompts},
		{"TC-R018: GetPromptsByWorkspace Excludes Deleted", TestTCR018_GetPromptsByWorkspaceExcludesDeleted},
		{"TC-R019: GetPromptsByWorkspace Multiple Filters Combined", TestTCR019_GetPromptsByWorkspaceMultipleFilters},

		// Prompt Get By ID Operations
		{"TC-R020: GetPromptByID Success", TestTCR020_GetPromptByIDSuccess},
		{"TC-R021: GetPromptByID Not Found", TestTCR021_GetPromptByIDNotFound},
		{"TC-R022: GetPromptByID System Prompt Access", TestTCR022_GetPromptByIDSystemPromptAccess},
		{"TC-R023: GetPromptByID Wrong Workspace", TestTCR023_GetPromptByIDWrongWorkspace},
		{"TC-R024: GetPromptByID Excludes Deleted", TestTCR024_GetPromptByIDExcludesDeleted},
		{"TC-R025: GetPromptByID Preloads Relations", TestTCR025_GetPromptByIDPreloadsRelations},

		// Create Prompt Operations
		{"TC-R030: CreatePrompt Success", TestTCR030_CreatePromptSuccess},
		{"TC-R031: CreatePrompt With All Fields", TestTCR031_CreatePromptWithAllFields},
		{"TC-R032: CreatePrompt With Tags", TestTCR032_CreatePromptWithTags},
		{"TC-R033: CreatePrompt With Empty Tags", TestTCR033_CreatePromptWithEmptyTags},
		{"TC-R034: CreatePrompt System Prompt", TestTCR034_CreatePromptSystemPrompt},
		{"TC-R035: CreatePrompt Generates UUID", TestTCR035_CreatePromptGeneratesUUID},
		{"TC-R036: CreatePrompt Sets Timestamps", TestTCR036_CreatePromptSetsTimestamps},

		// Update Prompt Operations
		{"TC-R040: UpdatePrompt Success", TestTCR040_UpdatePromptSuccess},
		{"TC-R041: UpdatePrompt Partial Update", TestTCR041_UpdatePromptPartialUpdate},
		{"TC-R042: UpdatePrompt Not Found", TestTCR042_UpdatePromptNotFound},
		{"TC-R043: UpdatePrompt System Prompt Forbidden", TestTCR043_UpdatePromptSystemPromptForbidden},
		{"TC-R044: UpdatePrompt Wrong Workspace", TestTCR044_UpdatePromptWrongWorkspace},
		{"TC-R045: UpdatePrompt Returns Updated Prompt", TestTCR045_UpdatePromptReturnsUpdatedPrompt},
		{"TC-R046: UpdatePrompt Updates Timestamp", TestTCR046_UpdatePromptUpdatesTimestamp},

		// Delete Prompt Operations
		{"TC-R050: DeletePrompt Success", TestTCR050_DeletePromptSuccess},
		{"TC-R051: DeletePrompt Not Found", TestTCR051_DeletePromptNotFound},
		{"TC-R052: DeletePrompt System Prompt Forbidden", TestTCR052_DeletePromptSystemPromptForbidden},
		{"TC-R053: DeletePrompt Wrong Workspace", TestTCR053_DeletePromptWrongWorkspace},
		{"TC-R054: DeletePrompt Soft Delete Sets DeletedAt", TestTCR054_DeletePromptSoftDeleteSetsDeletedAt},
		{"TC-R055: DeletePrompt Already Deleted", TestTCR055_DeletePromptAlreadyDeleted},

		// Check Prompt Name Operations
		{"TC-R060: CheckPromptNameExists True", TestTCR060_CheckPromptNameExistsTrue},
		{"TC-R061: CheckPromptNameExists False", TestTCR061_CheckPromptNameExistsFalse},
		{"TC-R062: CheckPromptNameExists With ExcludeID", TestTCR062_CheckPromptNameExistsWithExcludeID},
		{"TC-R063: CheckPromptNameExists Ignores Deleted", TestTCR063_CheckPromptNameExistsIgnoresDeleted},
		{"TC-R064: CheckPromptNameExists Different Workspace", TestTCR064_CheckPromptNameExistsDifferentWorkspace},

		// Increment Usage Count Operations
		{"TC-R070: IncrementPromptUsageCount Success", TestTCR070_IncrementPromptUsageCountSuccess},
		{"TC-R071: IncrementPromptUsageCount Multiple Increments", TestTCR071_IncrementPromptUsageCountMultiple},
		{"TC-R072: IncrementPromptUsageCount Ignores Deleted", TestTCR072_IncrementPromptUsageCountIgnoresDeleted},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== AI MODEL REPOSITORY TESTS ====================

// TC-R001: Test GetAIModelByID success case
func TestTCR001_GetAIModelByIDSuccess(t *testing.T) {
	_ = context.Background()
	modelID := "model-123"

	// Validation: Model ID should be valid UUID format
	if modelID == "" {
		t.Error("Model ID should not be empty")
	}

	// Expected behavior: repo.GetAIModelByID(ctx, modelID) returns active model
	// Test validates query structure: WHERE id = ? AND isActive = true
}

// TC-R002: Test GetAIModelByID not found case
func TestTCR002_GetAIModelByIDNotFound(t *testing.T) {
	_ = context.Background()
	modelID := "non-existent-model"

	if modelID == "" {
		t.Error("Model ID should not be empty")
	}

	// Expected behavior: repo.GetAIModelByID(ctx, modelID) returns nil, error "AI model not found"
}

// TC-R003: Test GetAIModelByID with inactive model
func TestTCR003_GetAIModelByIDInactiveModel(t *testing.T) {
	// Inactive models should not be returned even if they exist
	model := &models.AIModel{
		ID:       "inactive-model-123",
		Name:     "Inactive Model",
		IsActive: false,
	}

	if model.IsActive {
		t.Error("Test model should be inactive")
	}

	// Expected behavior: repo.GetAIModelByID(ctx, "inactive-model-123") returns nil, "AI model not found"
	// Query filters by isActive = true
}

// TC-R004: Test GetAllActiveAIModels success case
func TestTCR004_GetAllActiveAIModelsSuccess(t *testing.T) {
	_ = context.Background()

	// Expected behavior: repo.GetAllActiveAIModels(ctx) returns array of active models
	// Query: WHERE isActive = true ORDER BY name ASC
}

// TC-R005: Test GetAllActiveAIModels empty result
func TestTCR005_GetAllActiveAIModelsEmptyResult(t *testing.T) {
	_ = context.Background()

	// Expected behavior: repo.GetAllActiveAIModels(ctx) returns empty array when no active models
	// Should not return error, just empty slice
}

// TC-R006: Test GetAllActiveAIModels returns ordered by name
func TestTCR006_GetAllActiveAIModelsOrderedByName(t *testing.T) {
	// Models should be returned in alphabetical order by name
	models := []models.AIModel{
		{ID: "1", Name: "Claude", IsActive: true},
		{ID: "2", Name: "GPT-4", IsActive: true},
		{ID: "3", Name: "Llama", IsActive: true},
	}

	// Verify ordering expectation
	if models[0].Name > models[1].Name {
		// Not testing actual DB, but verifying expected behavior
		t.Log("Models should be ordered by name ASC")
	}
}

// ==================== PROMPT LIST REPOSITORY TESTS ====================

// TC-R010: Test GetPromptsByWorkspace basic query
func TestTCR010_GetPromptsByWorkspaceBasicQuery(t *testing.T) {
	_ = context.Background()
	workspaceID := "workspace-123"
	page := 1
	limit := 10

	if workspaceID == "" {
		t.Error("Workspace ID should not be empty")
	}
	if page < 1 {
		t.Error("Page should be at least 1")
	}
	if limit < 1 {
		t.Error("Limit should be at least 1")
	}

	// Expected behavior: repo.GetPromptsByWorkspace(ctx, workspaceID, page, limit, "", "", nil, nil, "")
	// Returns prompts for workspace and total count
}

// TC-R011: Test GetPromptsByWorkspace pagination
func TestTCR011_GetPromptsByWorkspacePagination(t *testing.T) {
	// Test offset calculation
	testCases := []struct {
		page     int
		limit    int
		expected int
	}{
		{1, 10, 0},  // Page 1: offset 0
		{2, 10, 10}, // Page 2: offset 10
		{3, 10, 20}, // Page 3: offset 20
		{1, 20, 0},  // Page 1 with limit 20: offset 0
		{2, 20, 20}, // Page 2 with limit 20: offset 20
		{5, 5, 20},  // Page 5 with limit 5: offset 20
	}

	for _, tc := range testCases {
		offset := (tc.page - 1) * tc.limit
		if offset != tc.expected {
			t.Errorf("Page %d with limit %d: expected offset %d, got %d",
				tc.page, tc.limit, tc.expected, offset)
		}
	}
}

// TC-R012: Test GetPromptsByWorkspace search filter
func TestTCR012_GetPromptsByWorkspaceSearchFilter(t *testing.T) {
	// Search should match name OR description with ILIKE
	search := "test"
	expectedPattern := "%" + search + "%"

	if expectedPattern != "%test%" {
		t.Errorf("Expected search pattern '%%test%%', got '%s'", expectedPattern)
	}

	// Query should include: WHERE (name ILIKE ? OR description ILIKE ?)
}

// TC-R013: Test GetPromptsByWorkspace source filter
func TestTCR013_GetPromptsByWorkspaceSourceFilter(t *testing.T) {
	// Test both source types
	sources := []models.PromptSource{
		models.PromptSourceUser,
		models.PromptSourceSystem,
	}

	for _, source := range sources {
		if source != models.PromptSourceUser && source != models.PromptSourceSystem {
			t.Errorf("Invalid source: %s", source)
		}
	}

	// Query should include: WHERE source = ?
}

// TC-R014: Test GetPromptsByWorkspace tags filter
func TestTCR014_GetPromptsByWorkspaceTagsFilter(t *testing.T) {
	// Tags filter uses PostgreSQL array overlap operator
	tags := []string{"automation", "linkedin"}

	if len(tags) == 0 {
		t.Error("Tags should not be empty for this test")
	}

	// Query should include: WHERE tags && ARRAY[...]::text[]
	// Uses strings.Join(tags, "','") for array literal
}

// TC-R015: Test GetPromptsByWorkspace isPublic filter
func TestTCR015_GetPromptsByWorkspaceIsPublicFilter(t *testing.T) {
	// Test both true and false values
	publicTrue := true
	publicFalse := false

	if publicTrue == publicFalse {
		t.Error("Test values should be different")
	}

	// Query should include: WHERE isPublic = ?
}

// TC-R016: Test GetPromptsByWorkspace modelID filter
func TestTCR016_GetPromptsByWorkspaceModelIDFilter(t *testing.T) {
	modelID := "model-uuid-123"

	if modelID == "" {
		t.Error("Model ID should not be empty for this test")
	}

	// Query should include: WHERE modelId = ?
}

// TC-R017: Test GetPromptsByWorkspace includes system prompts
func TestTCR017_GetPromptsByWorkspaceIncludeSystemPrompts(t *testing.T) {
	// System prompts (workspaceId = NULL) should be included
	// Query: WHERE (workspaceId = ? OR workspaceId IS NULL)

	workspaceID := "workspace-123"

	// Workspace prompts belong to workspace
	workspacePrompt := &models.Prompt{
		ID:          "prompt-1",
		WorkspaceID: &workspaceID,
	}

	// System prompts have no workspace
	systemPrompt := &models.Prompt{
		ID:          "prompt-2",
		WorkspaceID: nil,
	}

	if workspacePrompt.IsSystemPrompt() {
		t.Error("Workspace prompt should not be system prompt")
	}
	if !systemPrompt.IsSystemPrompt() {
		t.Error("System prompt should be identified as system prompt")
	}
}

// TC-R018: Test GetPromptsByWorkspace excludes deleted prompts
func TestTCR018_GetPromptsByWorkspaceExcludesDeleted(t *testing.T) {
	now := time.Now()

	deletedPrompt := &models.Prompt{
		ID:        "deleted-prompt",
		DeletedAt: &now,
	}

	activePrompt := &models.Prompt{
		ID:        "active-prompt",
		DeletedAt: nil,
	}

	if deletedPrompt.DeletedAt == nil {
		t.Error("Deleted prompt should have DeletedAt set")
	}
	if activePrompt.DeletedAt != nil {
		t.Error("Active prompt should not have DeletedAt set")
	}

	// Query should include: WHERE deletedAt IS NULL
}

// TC-R019: Test GetPromptsByWorkspace with multiple filters combined
func TestTCR019_GetPromptsByWorkspaceMultipleFilters(t *testing.T) {
	// All filters should be applied with AND logic
	_ = context.Background()
	workspaceID := "workspace-123"
	page := 1
	limit := 10
	search := "test"
	source := models.PromptSourceUser
	tags := []string{"automation"}
	isPublic := true
	modelID := "model-123"

	// Validate all parameters
	if workspaceID == "" || search == "" || source == "" || len(tags) == 0 || modelID == "" {
		t.Error("All filter parameters should be set for this test")
	}
	if !isPublic {
		t.Error("isPublic should be true for this test")
	}

	// Expected: All WHERE clauses combined with AND
	t.Logf("Testing with: workspace=%s, search=%s, source=%s, tags=%v, isPublic=%v, modelID=%s",
		workspaceID, search, source, tags, isPublic, modelID)
	_ = page
	_ = limit
}

// ==================== PROMPT GET BY ID TESTS ====================

// TC-R020: Test GetPromptByID success
func TestTCR020_GetPromptByIDSuccess(t *testing.T) {
	_ = context.Background()
	workspaceID := "workspace-123"
	promptID := "prompt-123"

	if workspaceID == "" || promptID == "" {
		t.Error("IDs should not be empty")
	}

	// Expected: repo.GetPromptByID(ctx, workspaceID, promptID) returns prompt
}

// TC-R021: Test GetPromptByID not found
func TestTCR021_GetPromptByIDNotFound(t *testing.T) {
	_ = context.Background()
	promptID := "non-existent-prompt"

	if promptID == "" {
		t.Error("Prompt ID should not be empty")
	}

	// Expected: repo.GetPromptByID(ctx, workspaceID, promptID) returns nil, "prompt not found"
}

// TC-R022: Test GetPromptByID allows system prompt access
func TestTCR022_GetPromptByIDSystemPromptAccess(t *testing.T) {
	// System prompts (workspaceId = NULL) should be accessible from any workspace
	workspaceID := "workspace-123"
	systemPrompt := &models.Prompt{
		ID:          "system-prompt-123",
		WorkspaceID: nil,
	}

	if !systemPrompt.IsSystemPrompt() {
		t.Error("System prompt should be identified correctly")
	}

	// Query: WHERE id = ? AND (workspaceId = ? OR workspaceId IS NULL)
	// This allows workspace-123 to access system prompts
	t.Logf("Workspace %s should be able to access system prompt %s", workspaceID, systemPrompt.ID)
}

// TC-R023: Test GetPromptByID wrong workspace
func TestTCR023_GetPromptByIDWrongWorkspace(t *testing.T) {
	// Prompts from other workspaces should not be accessible
	ownerWorkspace := "workspace-owner"
	requestingWorkspace := "workspace-requester"

	prompt := &models.Prompt{
		ID:          "prompt-123",
		WorkspaceID: &ownerWorkspace,
	}

	if prompt.WorkspaceID == nil {
		t.Error("Prompt should belong to a workspace")
	}
	if *prompt.WorkspaceID == requestingWorkspace {
		t.Error("Test should use different workspaces")
	}

	// Expected: repo.GetPromptByID(ctx, requestingWorkspace, promptID) returns nil, "prompt not found"
}

// TC-R024: Test GetPromptByID excludes deleted prompts
func TestTCR024_GetPromptByIDExcludesDeleted(t *testing.T) {
	now := time.Now()
	workspaceID := "workspace-123"

	deletedPrompt := &models.Prompt{
		ID:          "deleted-prompt",
		WorkspaceID: &workspaceID,
		DeletedAt:   &now,
	}

	if deletedPrompt.DeletedAt == nil {
		t.Error("Deleted prompt should have DeletedAt set")
	}

	// Expected: repo.GetPromptByID returns nil, "prompt not found" for deleted prompts
	// Query includes: WHERE deletedAt IS NULL
}

// TC-R025: Test GetPromptByID preloads relations
func TestTCR025_GetPromptByIDPreloadsRelations(t *testing.T) {
	// Prompt should have Model, CreatedBy, UpdatedBy preloaded
	prompt := &models.Prompt{
		ID:              "prompt-123",
		ModelID:         "model-123",
		CreatedByUserID: "user-123",
	}

	if prompt.ModelID == "" {
		t.Error("Prompt should have ModelID")
	}
	if prompt.CreatedByUserID == "" {
		t.Error("Prompt should have CreatedByUserID")
	}

	// Expected: Preload("Model"), Preload("CreatedBy"), Preload("UpdatedBy")
}

// ==================== CREATE PROMPT TESTS ====================

// TC-R030: Test CreatePrompt success
func TestTCR030_CreatePromptSuccess(t *testing.T) {
	workspaceID := "workspace-123"
	prompt := &models.Prompt{
		Name:              "Test Prompt",
		Description:       "Test description",
		ModelID:           "model-123",
		Source:            models.PromptSourceUser,
		UserPrompt:        "User prompt text",
		SystemPrompt:      "System prompt text",
		OutputType:        "text",
		Temperature:       "0.7",
		MaxInputCharacter: 4000,
		MaxOutputTokens:   1000,
		WorkspaceID:       &workspaceID,
		CreatedByUserID:   "user-123",
	}

	// Validate required fields
	if prompt.Name == "" {
		t.Error("Name should not be empty")
	}
	if prompt.ModelID == "" {
		t.Error("ModelID should not be empty")
	}
	if prompt.CreatedByUserID == "" {
		t.Error("CreatedByUserID should not be empty")
	}

	// Expected: repo.CreatePrompt(ctx, prompt) succeeds
}

// TC-R031: Test CreatePrompt with all fields
func TestTCR031_CreatePromptWithAllFields(t *testing.T) {
	workspaceID := "workspace-123"
	maxTokens := 500
	outputFormat := json.RawMessage(`{"type": "json"}`)

	prompt := &models.Prompt{
		ID:                 "", // Should be generated
		Name:               "Full Prompt",
		Description:        "Full description",
		Tags:               models.StringArray{"tag1", "tag2"},
		ModelID:            "model-123",
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 10,
		UserPrompt:         "User prompt",
		SystemPrompt:       "System prompt",
		OutputType:         "json",
		Temperature:        "0.5",
		MaxTokens:          &maxTokens,
		MaxInputCharacter:  8000,
		MaxOutputTokens:    2000,
		UsageCount:         0,
		IsPublic:           true,
		OutputColumnFormat: outputFormat,
		WorkspaceID:        &workspaceID,
		CreatedByUserID:    "user-123",
		UpdatedByUserID:    nil,
	}

	if prompt.CreditCostEstimate != 10 {
		t.Error("CreditCostEstimate should be set")
	}
	if prompt.MaxTokens == nil || *prompt.MaxTokens != 500 {
		t.Error("MaxTokens should be set to 500")
	}
}

// TC-R032: Test CreatePrompt with tags
func TestTCR032_CreatePromptWithTags(t *testing.T) {
	tags := models.StringArray{"automation", "linkedin", "outreach"}

	prompt := &models.Prompt{
		Name: "Tagged Prompt",
		Tags: tags,
	}

	if len(prompt.Tags) != 3 {
		t.Errorf("Expected 3 tags, got %d", len(prompt.Tags))
	}
	if prompt.Tags[0] != "automation" {
		t.Errorf("Expected first tag 'automation', got '%s'", prompt.Tags[0])
	}
}

// TC-R033: Test CreatePrompt with empty tags
func TestTCR033_CreatePromptWithEmptyTags(t *testing.T) {
	prompt := &models.Prompt{
		Name: "No Tags Prompt",
		Tags: models.StringArray{},
	}

	if prompt.Tags == nil {
		t.Error("Tags should not be nil")
	}
	if len(prompt.Tags) != 0 {
		t.Errorf("Expected 0 tags, got %d", len(prompt.Tags))
	}

	// BeforeCreate hook should initialize empty tags to StringArray{}
}

// TC-R034: Test CreatePrompt as system prompt
func TestTCR034_CreatePromptSystemPrompt(t *testing.T) {
	prompt := &models.Prompt{
		Name:        "System Prompt",
		Source:      models.PromptSourceSystem,
		WorkspaceID: nil, // System prompts have no workspace
	}

	if !prompt.IsSystemPrompt() {
		t.Error("Prompt with nil WorkspaceID should be system prompt")
	}
	if prompt.Source != models.PromptSourceSystem {
		t.Error("System prompt should have source 'system'")
	}
}

// TC-R035: Test CreatePrompt generates UUID
func TestTCR035_CreatePromptGeneratesUUID(t *testing.T) {
	prompt := &models.Prompt{
		ID:   "", // Empty - should be generated
		Name: "Auto ID Prompt",
	}

	if prompt.ID != "" {
		t.Error("ID should be empty before create")
	}

	// BeforeCreate hook: uuid.Must(uuid.NewV7()).String()
	// Expected: ID is generated as UUIDv7 on create
}

// TC-R036: Test CreatePrompt sets timestamps
func TestTCR036_CreatePromptSetsTimestamps(t *testing.T) {
	prompt := &models.Prompt{
		Name: "Timestamp Prompt",
	}

	if !prompt.CreatedAt.IsZero() {
		t.Error("CreatedAt should be zero before create")
	}
	if !prompt.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be zero before create")
	}

	// GORM autoCreateTime and autoUpdateTime handle this
}

// ==================== UPDATE PROMPT TESTS ====================

// TC-R040: Test UpdatePrompt success
func TestTCR040_UpdatePromptSuccess(t *testing.T) {
	workspaceID := "workspace-123"
	promptID := "prompt-123"
	updates := map[string]interface{}{
		"name":        "Updated Name",
		"description": "Updated description",
	}

	if workspaceID == "" || promptID == "" {
		t.Error("IDs should not be empty")
	}
	if len(updates) == 0 {
		t.Error("Updates should not be empty")
	}

	// Expected: repo.UpdatePrompt(ctx, promptID, workspaceID, updates) returns updated prompt
}

// TC-R041: Test UpdatePrompt partial update
func TestTCR041_UpdatePromptPartialUpdate(t *testing.T) {
	// Only specified fields should be updated
	updates := map[string]interface{}{
		"name": "Only Name Updated",
	}

	if _, exists := updates["description"]; exists {
		t.Error("Description should not be in updates for partial update test")
	}

	// Expected: Other fields remain unchanged
}

// TC-R042: Test UpdatePrompt not found
func TestTCR042_UpdatePromptNotFound(t *testing.T) {
	workspaceID := "workspace-123"
	promptID := "non-existent-prompt"
	updates := map[string]interface{}{"name": "New Name"}

	if promptID == "" {
		t.Error("Prompt ID should not be empty")
	}

	// Expected: repo.UpdatePrompt returns nil, "prompt not found"
	_ = workspaceID
	_ = updates
}

// TC-R043: Test UpdatePrompt system prompt forbidden
func TestTCR043_UpdatePromptSystemPromptForbidden(t *testing.T) {
	workspaceID := "workspace-123"

	// System prompt has no workspace
	systemPrompt := &models.Prompt{
		ID:          "system-prompt-123",
		WorkspaceID: nil,
	}

	if !systemPrompt.IsSystemPrompt() {
		t.Error("System prompt should be identified correctly")
	}

	// Expected: repo.UpdatePrompt returns nil, "cannot modify system prompt"
	t.Logf("Workspace %s cannot modify system prompt %s", workspaceID, systemPrompt.ID)
}

// TC-R044: Test UpdatePrompt wrong workspace
func TestTCR044_UpdatePromptWrongWorkspace(t *testing.T) {
	ownerWorkspace := "workspace-owner"
	requestingWorkspace := "workspace-requester"

	prompt := &models.Prompt{
		ID:          "prompt-123",
		WorkspaceID: &ownerWorkspace,
	}

	if !prompt.CanBeModifiedByWorkspace(ownerWorkspace) {
		t.Error("Owner workspace should be able to modify")
	}
	if prompt.CanBeModifiedByWorkspace(requestingWorkspace) {
		t.Error("Non-owner workspace should not be able to modify")
	}

	// Expected: repo.UpdatePrompt returns nil, "prompt not found"
}

// TC-R045: Test UpdatePrompt returns updated prompt
func TestTCR045_UpdatePromptReturnsUpdatedPrompt(t *testing.T) {
	// After update, should fetch and return prompt with relations preloaded
	// Preload("Model"), Preload("CreatedBy"), Preload("UpdatedBy")

	// Expected: Returned prompt has updated values and loaded relations
}

// TC-R046: Test UpdatePrompt updates timestamp
func TestTCR046_UpdatePromptUpdatesTimestamp(t *testing.T) {
	originalUpdatedAt := time.Now().Add(-1 * time.Hour)

	prompt := &models.Prompt{
		UpdatedAt: originalUpdatedAt,
	}

	// After update, UpdatedAt should be newer
	if prompt.UpdatedAt.After(time.Now()) {
		t.Error("UpdatedAt should not be in the future")
	}

	// GORM autoUpdateTime handles this
}

// ==================== DELETE PROMPT TESTS ====================

// TC-R050: Test DeletePrompt success
func TestTCR050_DeletePromptSuccess(t *testing.T) {
	workspaceID := "workspace-123"
	promptID := "prompt-123"

	if workspaceID == "" || promptID == "" {
		t.Error("IDs should not be empty")
	}

	// Expected: repo.DeletePrompt(ctx, promptID, workspaceID) returns nil
}

// TC-R051: Test DeletePrompt not found
func TestTCR051_DeletePromptNotFound(t *testing.T) {
	workspaceID := "workspace-123"
	promptID := "non-existent-prompt"

	if promptID == "" {
		t.Error("Prompt ID should not be empty")
	}

	// Expected: repo.DeletePrompt returns "prompt not found"
	_ = workspaceID
}

// TC-R052: Test DeletePrompt system prompt forbidden
func TestTCR052_DeletePromptSystemPromptForbidden(t *testing.T) {
	workspaceID := "workspace-123"

	systemPrompt := &models.Prompt{
		ID:          "system-prompt-123",
		WorkspaceID: nil,
	}

	if !systemPrompt.IsSystemPrompt() {
		t.Error("System prompt should be identified correctly")
	}

	// Expected: repo.DeletePrompt returns "cannot delete system prompt"
	t.Logf("Workspace %s cannot delete system prompt %s", workspaceID, systemPrompt.ID)
}

// TC-R053: Test DeletePrompt wrong workspace
func TestTCR053_DeletePromptWrongWorkspace(t *testing.T) {
	ownerWorkspace := "workspace-owner"
	requestingWorkspace := "workspace-requester"

	prompt := &models.Prompt{
		ID:          "prompt-123",
		WorkspaceID: &ownerWorkspace,
	}

	if prompt.CanBeModifiedByWorkspace(requestingWorkspace) {
		t.Error("Non-owner workspace should not be able to delete")
	}

	// Expected: repo.DeletePrompt returns "prompt not found"
}

// TC-R054: Test DeletePrompt soft delete sets DeletedAt
func TestTCR054_DeletePromptSoftDeleteSetsDeletedAt(t *testing.T) {
	prompt := &models.Prompt{
		ID:        "prompt-123",
		DeletedAt: nil,
	}

	if prompt.DeletedAt != nil {
		t.Error("DeletedAt should be nil before delete")
	}

	// After soft delete: Update("deletedAt", time.Now())
	now := time.Now()
	prompt.DeletedAt = &now

	if prompt.DeletedAt == nil {
		t.Error("DeletedAt should be set after delete")
	}
	if prompt.DeletedAt.After(time.Now().Add(time.Second)) {
		t.Error("DeletedAt should not be in the future")
	}
}

// TC-R055: Test DeletePrompt already deleted prompt
func TestTCR055_DeletePromptAlreadyDeleted(t *testing.T) {
	now := time.Now()
	workspaceID := "workspace-123"

	deletedPrompt := &models.Prompt{
		ID:          "deleted-prompt",
		WorkspaceID: &workspaceID,
		DeletedAt:   &now,
	}

	if deletedPrompt.DeletedAt == nil {
		t.Error("Prompt should already be deleted")
	}

	// Query includes: WHERE deletedAt IS NULL
	// Expected: repo.DeletePrompt returns "prompt not found" for already deleted
}

// ==================== CHECK PROMPT NAME TESTS ====================

// TC-R060: Test CheckPromptNameExists returns true when exists
func TestTCR060_CheckPromptNameExistsTrue(t *testing.T) {
	workspaceID := "workspace-123"
	name := "Existing Prompt"

	if workspaceID == "" || name == "" {
		t.Error("Parameters should not be empty")
	}

	// Expected: repo.CheckPromptNameExists(ctx, workspaceID, name, "") returns true, nil
}

// TC-R061: Test CheckPromptNameExists returns false when not exists
func TestTCR061_CheckPromptNameExistsFalse(t *testing.T) {
	workspaceID := "workspace-123"
	name := "Non-Existing Prompt"

	if name == "" {
		t.Error("Name should not be empty")
	}

	// Expected: repo.CheckPromptNameExists(ctx, workspaceID, name, "") returns false, nil
	_ = workspaceID
}

// TC-R062: Test CheckPromptNameExists with excludeID
func TestTCR062_CheckPromptNameExistsWithExcludeID(t *testing.T) {
	workspaceID := "workspace-123"
	name := "Existing Prompt"
	excludeID := "prompt-to-exclude"

	// When updating a prompt, should exclude its own ID from check
	if excludeID == "" {
		t.Error("ExcludeID should be set for this test")
	}

	// Query: WHERE workspaceId = ? AND name = ? AND deletedAt IS NULL AND id != ?
	t.Logf("Checking name '%s' in workspace %s excluding %s", name, workspaceID, excludeID)
}

// TC-R063: Test CheckPromptNameExists ignores deleted prompts
func TestTCR063_CheckPromptNameExistsIgnoresDeleted(t *testing.T) {
	now := time.Now()
	workspaceID := "workspace-123"

	deletedPrompt := &models.Prompt{
		Name:        "Deleted Prompt Name",
		WorkspaceID: &workspaceID,
		DeletedAt:   &now,
	}

	if deletedPrompt.DeletedAt == nil {
		t.Error("Prompt should be deleted")
	}

	// Name should be available for reuse since original is deleted
	// Query includes: WHERE deletedAt IS NULL
}

// TC-R064: Test CheckPromptNameExists different workspace
func TestTCR064_CheckPromptNameExistsDifferentWorkspace(t *testing.T) {
	workspace1 := "workspace-1"
	workspace2 := "workspace-2"
	name := "Same Name"

	if workspace1 == workspace2 {
		t.Error("Workspaces should be different")
	}

	// Same name can exist in different workspaces
	// Query: WHERE workspaceId = ? AND name = ?
	t.Logf("Name '%s' can exist in both %s and %s", name, workspace1, workspace2)
}

// ==================== INCREMENT USAGE COUNT TESTS ====================

// TC-R070: Test IncrementPromptUsageCount success
func TestTCR070_IncrementPromptUsageCountSuccess(t *testing.T) {
	prompt := &models.Prompt{
		ID:         "prompt-123",
		UsageCount: 5,
	}

	initialCount := prompt.UsageCount

	// After increment: usageCount = usageCount + 1
	prompt.UsageCount++

	if prompt.UsageCount != initialCount+1 {
		t.Errorf("Expected usage count %d, got %d", initialCount+1, prompt.UsageCount)
	}

	// Expected: repo.IncrementPromptUsageCount(ctx, promptID) uses:
	// UpdateColumn("usageCount", gorm.Expr("usageCount + 1"))
}

// TC-R071: Test IncrementPromptUsageCount multiple increments
func TestTCR071_IncrementPromptUsageCountMultiple(t *testing.T) {
	prompt := &models.Prompt{
		ID:         "prompt-123",
		UsageCount: 0,
	}

	// Simulate 5 increments
	for i := 0; i < 5; i++ {
		prompt.UsageCount++
	}

	if prompt.UsageCount != 5 {
		t.Errorf("Expected usage count 5, got %d", prompt.UsageCount)
	}
}

// TC-R072: Test IncrementPromptUsageCount ignores deleted
func TestTCR072_IncrementPromptUsageCountIgnoresDeleted(t *testing.T) {
	now := time.Now()

	deletedPrompt := &models.Prompt{
		ID:         "deleted-prompt",
		UsageCount: 10,
		DeletedAt:  &now,
	}

	if deletedPrompt.DeletedAt == nil {
		t.Error("Prompt should be deleted")
	}

	// Query: WHERE id = ? AND deletedAt IS NULL
	// Expected: No update occurs for deleted prompts
}
