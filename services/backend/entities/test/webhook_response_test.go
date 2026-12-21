package test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// TestAll_WebhookResponseOperations runs all webhook response-related tests
func TestAll_WebhookResponseOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// UUIDToSlug Tests
		{"TC-WHR001: UUIDToSlug Valid UUID", TestTCWHR001_UUIDToSlugValidUUID},
		{"TC-WHR002: UUIDToSlug Returns Prefixed Slug", TestTCWHR002_UUIDToSlugReturnsPrefixed},
		{"TC-WHR003: UUIDToSlug Idempotent (Already Prefixed)", TestTCWHR003_UUIDToSlugIdempotent},
		{"TC-WHR004: UUIDToSlug Invalid UUID Handling", TestTCWHR004_UUIDToSlugInvalidUUID},
		{"TC-WHR005: UUIDToSlug Empty String", TestTCWHR005_UUIDToSlugEmptyString},
		{"TC-WHR006: UUIDToSlug Malformed Input", TestTCWHR006_UUIDToSlugMalformedInput},
		{"TC-WHR007: UUIDToSlug Different UUIDs Generate Different Slugs", TestTCWHR007_DifferentUUIDsDifferentSlugs},
		{"TC-WHR008: UUIDToSlug Same UUID Generates Same Slug", TestTCWHR008_SameUUIDSameSlug},

		// ToWebhookListItemResponse Tests
		{"TC-WHR010: ToWebhookListItemResponse Basic Fields", TestTCWHR010_WebhookListItemResponseBasicFields},
		{"TC-WHR011: ToWebhookListItemResponse With Relations", TestTCWHR011_WebhookListItemResponseWithRelations},
		{"TC-WHR012: ToWebhookListItemResponse Slug Generation", TestTCWHR012_WebhookListItemResponseSlug},

		// ToWebhookResponse Tests
		{"TC-WHR020: ToWebhookResponse All Fields", TestTCWHR020_WebhookResponseAllFields},
		{"TC-WHR021: ToWebhookResponse Sanitizes Auth", TestTCWHR021_WebhookResponseSanitizesAuth},
		{"TC-WHR022: ToWebhookResponse Slug Generation", TestTCWHR022_WebhookResponseSlug},

		// ToWebhookEventResponse Tests
		{"TC-WHR030: ToWebhookEventResponse Basic Fields", TestTCWHR030_WebhookEventResponseBasicFields},
		{"TC-WHR031: ToWebhookEventResponse With Error", TestTCWHR031_WebhookEventResponseWithError},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== UUIDTOSLUG TESTS ====================

// TC-WHR001: Test UUIDToSlug with a valid UUID
func TestTCWHR001_UUIDToSlugValidUUID(t *testing.T) {
	validUUID := "550e8400-e29b-41d4-a716-446655440000"

	slug := utils.UUIDToSlug(validUUID)

	if slug == "" {
		t.Error("Slug should not be empty for valid UUID")
	}

	if !strings.HasPrefix(slug, "wh_") {
		t.Errorf("Slug should start with 'wh_', got: %s", slug)
	}

	// Should not contain the original UUID
	if strings.Contains(slug, validUUID) {
		t.Errorf("Slug should be encoded, not contain raw UUID: %s", slug)
	}

	// Should be base58 encoded (alphanumeric, no special chars except prefix)
	slugWithoutPrefix := strings.TrimPrefix(slug, "wh_")
	for _, char := range slugWithoutPrefix {
		if !isBase58Char(char) {
			t.Errorf("Slug contains non-base58 character: %c in %s", char, slug)
		}
	}
}

// TC-WHR002: Test UUIDToSlug returns properly prefixed slug
func TestTCWHR002_UUIDToSlugReturnsPrefixed(t *testing.T) {
	uuid1 := uuid.New().String()
	uuid2 := uuid.New().String()

	slug1 := utils.UUIDToSlug(uuid1)
	slug2 := utils.UUIDToSlug(uuid2)

	if !strings.HasPrefix(slug1, "wh_") {
		t.Errorf("Expected slug1 to start with 'wh_', got: %s", slug1)
	}
	if !strings.HasPrefix(slug2, "wh_") {
		t.Errorf("Expected slug2 to start with 'wh_', got: %s", slug2)
	}

	// Both should have the prefix only once
	if strings.Count(slug1, "wh_") != 1 {
		t.Errorf("Slug1 should contain 'wh_' exactly once, got: %s", slug1)
	}
	if strings.Count(slug2, "wh_") != 1 {
		t.Errorf("Slug2 should contain 'wh_' exactly once, got: %s", slug2)
	}
}

// TC-WHR003: Test UUIDToSlug is idempotent (calling it twice returns same result)
// BUG: This test will FAIL with the current implementation!
func TestTCWHR003_UUIDToSlugIdempotent(t *testing.T) {
	validUUID := uuid.New().String()

	slug1 := utils.UUIDToSlug(validUUID)
	slug2 := utils.UUIDToSlug(slug1) // Call again with the slug itself

	// BUG: Current implementation would return "wh_wh_..." for slug2
	if slug1 != slug2 {
		t.Errorf("UUIDToSlug should be idempotent.\nFirst call:  %s\nSecond call: %s", slug1, slug2)
	}

	// Should not have double prefix
	if strings.Contains(slug2, "wh_wh_") {
		t.Errorf("Slug should not have double prefix: %s", slug2)
	}

	// Should contain prefix exactly once
	if strings.Count(slug2, "wh_") != 1 {
		t.Errorf("Slug should contain 'wh_' exactly once, got %d occurrences in: %s",
			strings.Count(slug2, "wh_"), slug2)
	}
}

// TC-WHR004: Test UUIDToSlug with invalid UUID
// BUG: This will expose the double-prefix bug!
func TestTCWHR004_UUIDToSlugInvalidUUID(t *testing.T) {
	invalidInputs := []string{
		"not-a-uuid",
		"12345",
		"invalid-uuid-format",
		"wh_alreadyprefixed", // Already prefixed input
	}

	for _, input := range invalidInputs {
		slug := utils.UUIDToSlug(input)

		// Should handle gracefully without double-prefixing
		if strings.Contains(slug, "wh_wh_") {
			t.Errorf("Invalid UUID handling should not create double prefix. Input: %s, Got: %s", input, slug)
		}

		// Should not exceed reasonable length (double-prefixing would make it longer)
		if len(slug) > len(input)+10 {
			t.Errorf("Slug unreasonably long for input '%s': %s", input, slug)
		}

		// For already-prefixed input, should return as-is or handle gracefully
		if strings.HasPrefix(input, "wh_") && slug != input && strings.HasPrefix(slug, "wh_wh_") {
			t.Errorf("Already-prefixed input should not get double-prefixed. Input: %s, Got: %s", input, slug)
		}
	}
}

// TC-WHR005: Test UUIDToSlug with empty string
func TestTCWHR005_UUIDToSlugEmptyString(t *testing.T) {
	slug := utils.UUIDToSlug("")

	// Empty string is invalid, should handle gracefully
	// Should not panic and should not create double prefix
	if strings.Contains(slug, "wh_wh_") {
		t.Errorf("Empty string should not create double prefix: %s", slug)
	}

	// Should either return empty or a safe default
	if slug != "" && slug != "wh_" && !strings.HasPrefix(slug, "wh_") {
		t.Errorf("Empty string should return empty, 'wh_', or properly prefixed value, got: %s", slug)
	}
}

// TC-WHR006: Test UUIDToSlug with various malformed inputs
func TestTCWHR006_UUIDToSlugMalformedInput(t *testing.T) {
	malformedInputs := []struct {
		input       string
		description string
	}{
		{"550e8400-XXXX-41d4-a716-446655440000", "UUID with invalid characters"},
		{"550e8400", "Partial UUID"},
		{"wh_550e8400-e29b-41d4-a716-446655440000", "Prefixed UUID (shouldn't be passed to this function)"},
		{"WH_test", "Wrong case prefix"},
		{"webhook_test", "Different prefix"},
	}

	for _, tc := range malformedInputs {
		slug := utils.UUIDToSlug(tc.input)

		// Should not panic
		if slug == "" {
			// Empty is acceptable for invalid input
			continue
		}

		// Should not create double prefix
		if strings.Count(slug, "wh_") > 1 {
			t.Errorf("[%s] Should not create multiple prefixes. Input: %s, Got: %s",
				tc.description, tc.input, slug)
		}

		// If input already had wh_ prefix, should handle gracefully
		if strings.HasPrefix(tc.input, "wh_") && strings.HasPrefix(slug, "wh_wh_") {
			t.Errorf("[%s] Should not double-prefix. Input: %s, Got: %s",
				tc.description, tc.input, slug)
		}
	}
}

// TC-WHR007: Test that different UUIDs generate different slugs
func TestTCWHR007_DifferentUUIDsDifferentSlugs(t *testing.T) {
	uuid1 := "550e8400-e29b-41d4-a716-446655440000"
	uuid2 := "660e8400-e29b-41d4-a716-446655440001"

	slug1 := utils.UUIDToSlug(uuid1)
	slug2 := utils.UUIDToSlug(uuid2)

	if slug1 == slug2 {
		t.Errorf("Different UUIDs should generate different slugs. Both generated: %s", slug1)
	}

	// Both should be prefixed
	if !strings.HasPrefix(slug1, "wh_") || !strings.HasPrefix(slug2, "wh_") {
		t.Errorf("Both slugs should be prefixed. Got: %s, %s", slug1, slug2)
	}
}

// TC-WHR008: Test that same UUID always generates same slug (deterministic)
func TestTCWHR008_SameUUIDSameSlug(t *testing.T) {
	sameUUID := "550e8400-e29b-41d4-a716-446655440000"

	slug1 := utils.UUIDToSlug(sameUUID)
	slug2 := utils.UUIDToSlug(sameUUID)
	slug3 := utils.UUIDToSlug(sameUUID)

	if slug1 != slug2 || slug2 != slug3 {
		t.Errorf("Same UUID should always generate same slug. Got: %s, %s, %s", slug1, slug2, slug3)
	}
}

// ==================== TOWEBHOOKLISTITEMRESPONSE TESTS ====================

// TC-WHR010: Test ToWebhookListItemResponse basic fields
func TestTCWHR010_WebhookListItemResponseBasicFields(t *testing.T) {
	webhookID := uuid.New().String()
	now := time.Now()

	webhook := &models.WebhookConfig{
		ID:              webhookID,
		TableInstanceID: "table-123",
		ColumnID:        "column-456",
		Type:            models.WebhookDirectionOutgoing,
		IsActive:        true,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	response := responses.ToWebhookListItemResponse(webhook)

	if response.ID != webhookID {
		t.Errorf("Expected ID %s, got %s", webhookID, response.ID)
	}
	if response.TableInstanceID != "table-123" {
		t.Errorf("Expected TableInstanceID 'table-123', got %s", response.TableInstanceID)
	}
	if response.ColumnID != "column-456" {
		t.Errorf("Expected ColumnID 'column-456', got %s", response.ColumnID)
	}
	if response.Type != models.WebhookDirectionOutgoing {
		t.Errorf("Expected Type 'outgoing', got %s", response.Type)
	}
	if !response.IsActive {
		t.Error("Expected IsActive to be true")
	}
	if !response.CreatedAt.Equal(now) {
		t.Errorf("Expected CreatedAt %v, got %v", now, response.CreatedAt)
	}
}

// TC-WHR011: Test ToWebhookListItemResponse with relations
func TestTCWHR011_WebhookListItemResponseWithRelations(t *testing.T) {
	webhook := &models.WebhookConfig{
		ID:              uuid.New().String(),
		TableInstanceID: "table-123",
		ColumnID:        "column-456",
		Type:            models.WebhookDirectionIncoming,
		IsActive:        true,
		TableInstance: &models.TableInstance{
			Name: "My Table",
		},
		Column: &models.TableColumn{
			ColumnName: "webhook_column",
		},
	}

	response := responses.ToWebhookListItemResponse(webhook)

	if response.TableName != "My Table" {
		t.Errorf("Expected TableName 'My Table', got %s", response.TableName)
	}
	if response.ColumnName != "webhook_column" {
		t.Errorf("Expected ColumnName 'webhook_column', got %s", response.ColumnName)
	}
}

// TC-WHR012: Test ToWebhookListItemResponse generates valid slug
func TestTCWHR012_WebhookListItemResponseSlug(t *testing.T) {
	webhookID := uuid.New().String()

	webhook := &models.WebhookConfig{
		ID:              webhookID,
		TableInstanceID: "table-123",
		ColumnID:        "column-456",
		Type:            models.WebhookDirectionOutgoing,
	}

	response := responses.ToWebhookListItemResponse(webhook)

	if response.Slug == "" {
		t.Error("Slug should not be empty")
	}
	if !strings.HasPrefix(response.Slug, "wh_") {
		t.Errorf("Slug should start with 'wh_', got: %s", response.Slug)
	}
	if strings.Contains(response.Slug, "wh_wh_") {
		t.Errorf("Slug should not have double prefix: %s", response.Slug)
	}
	if strings.Count(response.Slug, "wh_") != 1 {
		t.Errorf("Slug should contain 'wh_' exactly once, got: %s", response.Slug)
	}
}

// ==================== TOWEBHOOKRESPONSE TESTS ====================

// TC-WHR020: Test ToWebhookResponse with all fields
func TestTCWHR020_WebhookResponseAllFields(t *testing.T) {
	webhookID := uuid.New().String()
	now := time.Now()

	webhook := &models.WebhookConfig{
		ID:              webhookID,
		TableInstanceID: "table-123",
		ColumnID:        "column-456",
		WorkspaceID:     "workspace-789",
		Type:            models.WebhookDirectionOutgoing,
		Auth: models.Base64JSONB{
			"type":     "bearer",
			"ssm_path": "/secrets/webhook/token", // Should be sanitized
		},
		Event: models.Base64JSONB{
			"trigger": "on_create",
		},
		BodyMapping: models.Base64JSONB{
			"field1": "{{data.column1}}",
		},
		ExamplePayload: models.Base64JSONB{
			"sample": "data",
		},
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}

	response := responses.ToWebhookResponse(webhook)

	if response.ID != webhookID {
		t.Errorf("Expected ID %s, got %s", webhookID, response.ID)
	}
	if response.WorkspaceID != "workspace-789" {
		t.Errorf("Expected WorkspaceID 'workspace-789', got %s", response.WorkspaceID)
	}

	// Check that Auth, Event, BodyMapping, ExamplePayload are present
	if response.Auth == nil {
		t.Error("Auth should not be nil")
	}
	if response.Event == nil {
		t.Error("Event should not be nil")
	}
	if response.BodyMapping == nil {
		t.Error("BodyMapping should not be nil")
	}
	if response.ExamplePayload == nil {
		t.Error("ExamplePayload should not be nil")
	}
}

// TC-WHR021: Test ToWebhookResponse sanitizes auth (removes ssm_path)
func TestTCWHR021_WebhookResponseSanitizesAuth(t *testing.T) {
	webhook := &models.WebhookConfig{
		ID:              uuid.New().String(),
		TableInstanceID: "table-123",
		ColumnID:        "column-456",
		Type:            models.WebhookDirectionOutgoing,
		Auth: models.Base64JSONB{
			"type":     "bearer",
			"ssm_path": "/secrets/webhook/token", // Should be removed
			"header":   "Authorization",
		},
	}

	response := responses.ToWebhookResponse(webhook)

	authMap, ok := response.Auth.(map[string]interface{})
	if !ok {
		t.Fatal("Auth should be a map")
	}

	if _, hasSSMPath := authMap["ssm_path"]; hasSSMPath {
		t.Error("Auth should not contain ssm_path (should be sanitized)")
	}

	if authMap["type"] != "bearer" {
		t.Error("Auth should still contain 'type' field")
	}
	if authMap["header"] != "Authorization" {
		t.Error("Auth should still contain 'header' field")
	}
}

// TC-WHR022: Test ToWebhookResponse generates valid slug
func TestTCWHR022_WebhookResponseSlug(t *testing.T) {
	webhookID := uuid.New().String()

	webhook := &models.WebhookConfig{
		ID:              webhookID,
		TableInstanceID: "table-123",
		ColumnID:        "column-456",
		WorkspaceID:     "workspace-789",
		Type:            models.WebhookDirectionIncoming,
	}

	response := responses.ToWebhookResponse(webhook)

	if response.Slug == "" {
		t.Error("Slug should not be empty")
	}
	if !strings.HasPrefix(response.Slug, "wh_") {
		t.Errorf("Slug should start with 'wh_', got: %s", response.Slug)
	}
	if strings.Contains(response.Slug, "wh_wh_") {
		t.Errorf("Slug should not have double prefix: %s", response.Slug)
	}
}

// ==================== TOWEBHOOKEVENTRESPONSE TESTS ====================

// TC-WHR030: Test ToWebhookEventResponse basic fields
func TestTCWHR030_WebhookEventResponseBasicFields(t *testing.T) {
	eventID := uuid.New().String()
	webhookConfigID := uuid.New().String()
	now := time.Now()

	event := &models.WebhookEvent{
		ID:              eventID,
		WebhookConfigID: webhookConfigID,
		Payload: models.Base64JSONB{
			"data": "test",
		},
		Status:    models.WebhookEventStatusSuccess,
		CreatedAt: now,
		UpdatedAt: now,
	}

	response := responses.ToWebhookEventResponse(event)

	if response.ID != eventID {
		t.Errorf("Expected ID %s, got %s", eventID, response.ID)
	}
	if response.WebhookConfigID != webhookConfigID {
		t.Errorf("Expected WebhookConfigID %s, got %s", webhookConfigID, response.WebhookConfigID)
	}
	if response.Status != models.WebhookEventStatusSuccess {
		t.Errorf("Expected Status 'success', got %s", response.Status)
	}
	if response.Payload == nil {
		t.Error("Payload should not be nil")
	}
	if response.ErrorMessage != nil {
		t.Error("ErrorMessage should be nil when not set")
	}
}

// TC-WHR031: Test ToWebhookEventResponse with error
func TestTCWHR031_WebhookEventResponseWithError(t *testing.T) {
	errorMsg := "Connection timeout"

	event := &models.WebhookEvent{
		ID:              uuid.New().String(),
		WebhookConfigID: uuid.New().String(),
		Payload:         models.Base64JSONB{},
		Status:          models.WebhookEventStatusFailed,
		ErrorMessage:    &errorMsg,
	}

	response := responses.ToWebhookEventResponse(event)

	if response.Status != models.WebhookEventStatusFailed {
		t.Errorf("Expected Status 'failed', got %s", response.Status)
	}
	if response.ErrorMessage == nil {
		t.Fatal("ErrorMessage should not be nil")
	}
	if *response.ErrorMessage != errorMsg {
		t.Errorf("Expected ErrorMessage '%s', got '%s'", errorMsg, *response.ErrorMessage)
	}
}

// ==================== HELPER FUNCTIONS ====================

// isBase58Char checks if a character is valid in base58 encoding
// Base58 uses: 123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz
// (excludes 0, O, I, l to avoid confusion)
func isBase58Char(c rune) bool {
	return (c >= '1' && c <= '9') ||
		(c >= 'A' && c <= 'H') ||
		(c >= 'J' && c <= 'N') ||
		(c >= 'P' && c <= 'Z') ||
		(c >= 'a' && c <= 'k') ||
		(c >= 'm' && c <= 'z')
}
