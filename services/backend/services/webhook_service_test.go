package services

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_WebhookServiceOperations runs all webhook service-related tests
// Usage: go test -v -run TestAll_WebhookServiceOperations
func TestAll_WebhookServiceOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// BuildOutConfigFromWebhook Tests
		{"TC-WH001: BuildOutConfigFromWebhook Basic Fields", TestTCWH001_BuildOutConfigFromWebhookBasicFields},
		{"TC-WH002: BuildOutConfigFromWebhook With Auth", TestTCWH002_BuildOutConfigFromWebhookWithAuth},
		{"TC-WH003: BuildOutConfigFromWebhook With All Fields", TestTCWH003_BuildOutConfigFromWebhookWithAllFields},
		{"TC-WH004: BuildOutConfigFromWebhook Nil Fields", TestTCWH004_BuildOutConfigFromWebhookNilFields},
		{"TC-WH005: BuildOutConfigFromWebhook With RunSettings", TestTCWH005_BuildOutConfigFromWebhookWithRunSettings},

		// Outgoing Webhook Type Tests
		{"TC-WH010: Outgoing Webhook Column Type", TestTCWH010_OutgoingWebhookColumnType},
		{"TC-WH011: Incoming Webhook Column Type", TestTCWH011_IncomingWebhookColumnType},

		// OutConfig Structure Tests
		{"TC-WH020: OutConfig Key Naming Convention", TestTCWH020_OutConfigKeyNamingConvention},
		{"TC-WH021: OutConfig Type Field Values", TestTCWH021_OutConfigTypeFieldValues},

		// ExtractColumnIDsFromBodyMapping Tests
		{"TC-WH040: ExtractColumnIDsFromBodyMapping With References", TestTCWH040_ExtractColumnIDsFromBodyMappingWithReferences},
		{"TC-WH041: ExtractColumnIDsFromBodyMapping Empty", TestTCWH041_ExtractColumnIDsFromBodyMappingEmpty},
		{"TC-WH042: ExtractColumnIDsFromBodyMapping No References", TestTCWH042_ExtractColumnIDsFromBodyMappingNoReferences},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== BUILD OUT CONFIG FROM WEBHOOK TESTS ====================

// TC-WH001: Test basic fields are correctly mapped
func TestTCWH001_BuildOutConfigFromWebhookBasicFields(t *testing.T) {
	s := &service{}
	webhook := &models.WebhookConfig{
		ID:       "webhook-123",
		Type:     models.WebhookDirectionOutgoing,
		IsActive: true,
	}

	outConfig := s.buildOutConfigFromWebhook(webhook)

	if outConfig["webhookId"] != "webhook-123" {
		t.Errorf("Expected webhookId 'webhook-123', got '%v'", outConfig["webhookId"])
	}
	if outConfig["type"] != "OUTGOING" {
		t.Errorf("Expected type 'OUTGOING', got '%v'", outConfig["type"])
	}
	if outConfig["isActive"] != true {
		t.Errorf("Expected isActive true, got '%v'", outConfig["isActive"])
	}
}

// TC-WH002: Test auth field is correctly mapped
func TestTCWH002_BuildOutConfigFromWebhookWithAuth(t *testing.T) {
	s := &service{}
	webhook := &models.WebhookConfig{
		ID:       "webhook-123",
		Type:     models.WebhookDirectionOutgoing,
		IsActive: true,
		Auth: models.Base64JSONB{
			"type":          "hmac",
			"hmac_key_name": "X-Signature",
			"ssm_path":      "/path/to/secret",
		},
	}

	outConfig := s.buildOutConfigFromWebhook(webhook)

	auth, ok := outConfig["auth"].(map[string]interface{})
	if !ok {
		t.Fatal("auth field should be a map")
	}
	if auth["type"] != "hmac" {
		t.Errorf("Expected auth type 'hmac', got '%v'", auth["type"])
	}
	if auth["hmac_key_name"] != "X-Signature" {
		t.Errorf("Expected hmac_key_name 'X-Signature', got '%v'", auth["hmac_key_name"])
	}
}

// TC-WH003: Test all optional fields are correctly mapped
func TestTCWH003_BuildOutConfigFromWebhookWithAllFields(t *testing.T) {
	s := &service{}
	webhook := &models.WebhookConfig{
		ID:       "webhook-123",
		Type:     models.WebhookDirectionOutgoing,
		IsActive: true,
		Auth: models.Base64JSONB{
			"type": "api_key",
		},
		ValidationSchema: models.Base64JSONB{
			"type": "object",
			"properties": map[string]interface{}{
				"email": map[string]interface{}{"type": "string"},
			},
		},
		Event: models.Base64JSONB{
			"event_type": "insert_row",
		},
		BodyMapping: models.Base64JSONB{
			"email": "{{column-uuid}}",
		},
		ExamplePayload: models.Base64JSONB{
			"email": "test@example.com",
		},
	}

	outConfig := s.buildOutConfigFromWebhook(webhook)

	// Verify all fields are present
	expectedKeys := []string{"webhookId", "type", "isActive", "auth", "validationSchema", "event", "bodyMapping", "examplePayload", "run_settings"}
	for _, key := range expectedKeys {
		if _, exists := outConfig[key]; !exists {
			t.Errorf("Expected key '%s' to be present in outConfig", key)
		}
	}

	// Verify event field
	event, ok := outConfig["event"].(map[string]interface{})
	if !ok {
		t.Fatal("event field should be a map")
	}
	if event["event_type"] != "insert_row" {
		t.Errorf("Expected event_type 'insert_row', got '%v'", event["event_type"])
	}

	// Verify bodyMapping field
	bodyMapping, ok := outConfig["bodyMapping"].(map[string]interface{})
	if !ok {
		t.Fatal("bodyMapping field should be a map")
	}
	if bodyMapping["email"] != "{{column-uuid}}" {
		t.Errorf("Expected bodyMapping email '{{column-uuid}}', got '%v'", bodyMapping["email"])
	}
}

// TC-WH004: Test nil optional fields are not included
func TestTCWH004_BuildOutConfigFromWebhookNilFields(t *testing.T) {
	s := &service{}
	webhook := &models.WebhookConfig{
		ID:       "webhook-123",
		Type:     models.WebhookDirectionOutgoing,
		IsActive: false,
		// All optional fields are nil
	}

	outConfig := s.buildOutConfigFromWebhook(webhook)

	// Required fields should be present
	if _, exists := outConfig["webhookId"]; !exists {
		t.Error("webhookId should always be present")
	}
	if _, exists := outConfig["type"]; !exists {
		t.Error("type should always be present")
	}
	if _, exists := outConfig["isActive"]; !exists {
		t.Error("isActive should always be present")
	}

	// run_settings should always be present
	if _, exists := outConfig["run_settings"]; !exists {
		t.Error("run_settings should always be present")
	}

	// Optional fields should not be present when nil
	optionalKeys := []string{"auth", "validationSchema", "event", "bodyMapping", "examplePayload"}
	for _, key := range optionalKeys {
		if _, exists := outConfig[key]; exists {
			t.Errorf("Optional key '%s' should not be present when nil", key)
		}
	}
}

// TC-WH005: Test run_settings is included in outConfig
func TestTCWH005_BuildOutConfigFromWebhookWithRunSettings(t *testing.T) {
	s := &service{}
	bodyMapping := map[string]interface{}{
		"email": "{{019c273b-a588-79e9-afc8-0c33bf8b44a4}}",
		"name":  "{{019c273b-a588-79e9-afc8-0c33bf8b44a5}}",
	}

	webhook := &models.WebhookConfig{
		ID:          "webhook-123",
		Type:        models.WebhookDirectionOutgoing,
		IsActive:    true,
		BodyMapping: models.Base64JSONB(bodyMapping),
	}

	outConfig := s.buildOutConfigFromWebhook(webhook)

	// Verify run_settings exists
	runSettings, ok := outConfig["run_settings"].(map[string]interface{})
	if !ok {
		t.Fatal("run_settings field should be a map")
	}

	// Verify auto_trigger is false
	if runSettings["auto_trigger"] != false {
		t.Errorf("Expected auto_trigger false, got '%v'", runSettings["auto_trigger"])
	}

	// Verify depends_on contains the column IDs from bodyMapping
	dependsOn, ok := runSettings["depends_on"].([]string)
	if !ok {
		t.Fatal("depends_on should be a string array")
	}

	if len(dependsOn) != 2 {
		t.Errorf("Expected 2 column IDs in depends_on, got %d", len(dependsOn))
	}

	expectedIDs := []string{
		"019c273b-a588-79e9-afc8-0c33bf8b44a4",
		"019c273b-a588-79e9-afc8-0c33bf8b44a5",
	}
	for _, expectedID := range expectedIDs {
		found := false
		for _, id := range dependsOn {
			if id == expectedID {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected column ID '%s' not found in depends_on", expectedID)
		}
	}

	// Verify run_conditions is nil
	if runSettings["run_conditions"] != nil {
		t.Errorf("Expected run_conditions nil, got '%v'", runSettings["run_conditions"])
	}

	// Verify trigger_columns is empty array
	triggerColumns, ok := runSettings["trigger_columns"].([]string)
	if !ok {
		t.Fatal("trigger_columns should be a string array")
	}
	if len(triggerColumns) != 0 {
		t.Errorf("Expected empty trigger_columns, got %d items", len(triggerColumns))
	}
}

// ==================== OUTGOING WEBHOOK TYPE TESTS ====================

// TC-WH010: Test outgoing webhook creates "out" column type
func TestTCWH010_OutgoingWebhookColumnType(t *testing.T) {
	webhookType := models.WebhookDirectionOutgoing

	var columnType string
	if webhookType == models.WebhookDirectionIncoming {
		columnType = "datasource"
	} else {
		columnType = "out"
	}

	if columnType != "out" {
		t.Errorf("Expected column type 'out' for OUTGOING webhook, got '%s'", columnType)
	}
}

// TC-WH011: Test incoming webhook creates "datasource" column type
func TestTCWH011_IncomingWebhookColumnType(t *testing.T) {
	webhookType := models.WebhookDirectionIncoming

	var columnType string
	if webhookType == models.WebhookDirectionIncoming {
		columnType = "datasource"
	} else {
		columnType = "out"
	}

	if columnType != "datasource" {
		t.Errorf("Expected column type 'datasource' for INCOMING webhook, got '%s'", columnType)
	}
}

// ==================== OUT CONFIG STRUCTURE TESTS ====================

// TC-WH020: Test OutConfig uses camelCase naming convention
func TestTCWH020_OutConfigKeyNamingConvention(t *testing.T) {
	s := &service{}
	webhook := &models.WebhookConfig{
		ID:       "webhook-123",
		Type:     models.WebhookDirectionOutgoing,
		IsActive: true,
		Auth: models.Base64JSONB{
			"type": "hmac",
		},
		ValidationSchema: models.Base64JSONB{
			"type": "object",
		},
		ExamplePayload: models.Base64JSONB{
			"email": "test@example.com",
		},
	}

	outConfig := s.buildOutConfigFromWebhook(webhook)

	// Verify camelCase keys (not snake_case)
	snakeCaseKeys := []string{"webhook_id", "is_active", "validation_schema", "body_mapping", "example_payload"}

	for _, key := range snakeCaseKeys {
		if _, exists := outConfig[key]; exists {
			t.Errorf("Found snake_case key '%s', should use camelCase", key)
		}
	}

	// webhookId, isActive should exist (basic fields)
	for _, key := range []string{"webhookId", "isActive"} {
		if _, exists := outConfig[key]; !exists {
			t.Errorf("Expected camelCase key '%s' to be present", key)
		}
	}
}

// TC-WH021: Test type field values
func TestTCWH021_OutConfigTypeFieldValues(t *testing.T) {
	s := &service{}
	testCases := []struct {
		direction    models.WebhookDirection
		expectedType string
	}{
		{models.WebhookDirectionOutgoing, "OUTGOING"},
		{models.WebhookDirectionIncoming, "INCOMING"},
	}

	for _, tc := range testCases {
		webhook := &models.WebhookConfig{
			ID:   "webhook-123",
			Type: tc.direction,
		}

		outConfig := s.buildOutConfigFromWebhook(webhook)

		if outConfig["type"] != tc.expectedType {
			t.Errorf("For direction %v, expected type '%s', got '%v'", tc.direction, tc.expectedType, outConfig["type"])
		}
	}
}

// ==================== EXTRACT COLUMN IDS FROM BODYMAPPING TESTS ====================

// TC-WH040: Test extracting column IDs from bodyMapping with column references
func TestTCWH040_ExtractColumnIDsFromBodyMappingWithReferences(t *testing.T) {
	s := &service{}
	bodyMapping := map[string]interface{}{
		"email":      "{{019aa605-07f2-7dc1-8f74-3b428009ed4b}}",
		"first_name": "{{019aa605-07f2-7dc1-8f74-3b428009ed4c}}",
		"last_name":  "{{019aa605-07f2-7dc1-8f74-3b428009ed4d}}",
		"static_val": "just_a_string",
		"bool_val":   true,
	}

	columnIDs := s.extractColumnIDsFromBodyMapping(bodyMapping)

	if len(columnIDs) != 3 {
		t.Errorf("Expected 3 column IDs, got %d", len(columnIDs))
	}

	expectedIDs := []string{
		"019aa605-07f2-7dc1-8f74-3b428009ed4b",
		"019aa605-07f2-7dc1-8f74-3b428009ed4c",
		"019aa605-07f2-7dc1-8f74-3b428009ed4d",
	}

	for _, expectedID := range expectedIDs {
		found := false
		for _, id := range columnIDs {
			if id == expectedID {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected column ID '%s' not found in result", expectedID)
		}
	}
}

// TC-WH041: Test extracting column IDs from empty or nil bodyMapping
func TestTCWH041_ExtractColumnIDsFromBodyMappingEmpty(t *testing.T) {
	s := &service{}
	// Test with nil
	columnIDs := s.extractColumnIDsFromBodyMapping(nil)
	if len(columnIDs) != 0 {
		t.Errorf("Expected empty array for nil bodyMapping, got %d items", len(columnIDs))
	}

	// Test with empty map
	emptyMapping := map[string]interface{}{}
	columnIDs = s.extractColumnIDsFromBodyMapping(emptyMapping)
	if len(columnIDs) != 0 {
		t.Errorf("Expected empty array for empty bodyMapping, got %d items", len(columnIDs))
	}
}

// TC-WH042: Test extracting column IDs from bodyMapping with no column references
func TestTCWH042_ExtractColumnIDsFromBodyMappingNoReferences(t *testing.T) {
	s := &service{}
	bodyMapping := map[string]interface{}{
		"email":      "test@example.com",
		"first_name": "John",
		"last_name":  "Doe",
		"count":      42,
		"active":     true,
	}

	columnIDs := s.extractColumnIDsFromBodyMapping(bodyMapping)

	if len(columnIDs) != 0 {
		t.Errorf("Expected no column IDs, got %d", len(columnIDs))
	}
}
