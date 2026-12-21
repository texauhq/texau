package test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// NOTE: These tests are designed to verify model behavior, validation logic,
// and serialization/deserialization. To make these proper integration tests,
// you should add database setup/teardown and test against a real PostgreSQL database.
//
// Example setup:
// - Create a test database connection in SetupTest
// - Run migrations before tests
// - Use transactions and rollback after each test
// - Clean up test data in TeardownTest

// TestAll_IntegrationOperations runs all integration-related tests
func TestAll_IntegrationOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// ActionPackage Tests
		{"TC-MI001: ActionPackage GORM BeforeCreate Hook", TestTCMI001_ActionPackageBeforeCreateHook},
		{"TC-MI002: ActionPackage UniqueIndex Validation", TestTCMI002_ActionPackageUniqueIndex},
		{"TC-MI003: ActionPackage AuthConfig JSON Marshaling", TestTCMI003_ActionPackageAuthConfigMarshaling},
		{"TC-MI004: ActionPackage TestConfig JSON Marshaling", TestTCMI004_ActionPackageTestConfigMarshaling},
		{"TC-MI005: ActionPackage Categories Array Handling", TestTCMI005_ActionPackageCategoriesArray},

		// WorkspaceApiKey Tests
		{"TC-MI010: WorkspaceApiKey BeforeCreate Generates UUIDv7", TestTCMI010_WorkspaceApiKeyBeforeCreate},
		{"TC-MI011: WorkspaceApiKey Timestamps AutoUpdate", TestTCMI011_WorkspaceApiKeyTimestamps},
		{"TC-MI012: WorkspaceApiKey JSONB AuthConfig Scan", TestTCMI012_WorkspaceApiKeyAuthConfigScan},
		{"TC-MI013: WorkspaceApiKey JSONB AuthConfig Value", TestTCMI013_WorkspaceApiKeyAuthConfigValue},
		{"TC-MI014: WorkspaceApiKey VerificationStatus Enum", TestTCMI014_WorkspaceApiKeyVerificationStatus},
		{"TC-MI015: WorkspaceApiKey Foreign Key Constraints", TestTCMI015_WorkspaceApiKeyForeignKeys},
		{"TC-MI016: WorkspaceApiKey AuthConfigData Extraction", TestTCMI016_AuthConfigDataExtraction},

		// ActionRegistry Tests
		{"TC-MI020: ActionRegistry BeforeCreate Generates UUIDv7", TestTCMI020_ActionRegistryBeforeCreate},
		{"TC-MI021: ActionRegistry UniqueIndex on ActionKey", TestTCMI021_ActionRegistryUniqueIndex},
		{"TC-MI022: ActionRegistry JSONBRaw Schema Handling", TestTCMI022_ActionRegistryJSONBRaw},
		{"TC-MI023: ActionRegistry StringArray Categories", TestTCMI023_ActionRegistryStringArray},

		// JSONB Custom Type Tests
		{"TC-MI030: JSONB Value() Returns Valid JSON", TestTCMI030_JSONBValue},
		{"TC-MI031: JSONB Scan() Handles Nil", TestTCMI031_JSONBScanNil},
		{"TC-MI032: JSONB Scan() Parses Database Bytes", TestTCMI032_JSONBScan},
		{"TC-MI033: JSONB Roundtrip Database", TestTCMI033_JSONBRoundtrip},

		// JSONBRaw Custom Type Tests
		{"TC-MI040: JSONBRaw Value() Handles Empty", TestTCMI040_JSONBRawValue},
		{"TC-MI041: JSONBRaw Scan() Handles Nil", TestTCMI041_JSONBRawScanNil},
		{"TC-MI042: JSONBRaw MarshalJSON Returns Raw", TestTCMI042_JSONBRawMarshalJSON},
		{"TC-MI043: JSONBRaw UnmarshalJSON Preserves Structure", TestTCMI043_JSONBRawUnmarshalJSON},

		// Response Conversion Tests
		{"TC-MI050: ToIntegrationProviderResponse Without Connection", TestTCMI050_ProviderResponseNoConnection},
		{"TC-MI051: ToIntegrationProviderResponse With Connection", TestTCMI051_ProviderResponseWithConnection},
		{"TC-MI052: ToIntegrationConnectionResponse Extracts AuthConfig", TestTCMI052_ConnectionResponseAuthConfig},
		{"TC-MI053: ToIntegrationConnectionResponse Without Package", TestTCMI053_ConnectionResponseNoPackage},
		{"TC-MI054: ToIntegrationActionResponse Schema Conversion", TestTCMI054_ActionResponseSchemaConversion},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== ACTION PACKAGE TESTS ====================

// TC-MI001: Test that ActionPackage doesn't have BeforeCreate (relies on DB default)
func TestTCMI001_ActionPackageBeforeCreateHook(t *testing.T) {
	pkg := &models.ActionPackage{
		PackageKey:  "test-package",
		DisplayName: "Test Package",
		AuthConfig:  json.RawMessage(`{"type":"oauth2"}`),
		TestConfig:  json.RawMessage(`{"endpoint":"/test"}`),
	}

	// ActionPackage ID should be empty before database insertion
	// The database will generate it via gen_random_uuid()
	if pkg.ID != "" {
		t.Errorf("Expected empty ID before creation, got '%s'", pkg.ID)
	}

	// TODO: To test properly, insert into database and verify ID is generated
	// db.Create(&pkg)
	// if pkg.ID == "" {
	//     t.Error("Expected database to generate UUID")
	// }
}

// TC-MI002: Test ActionPackage packageKey unique constraint
func TestTCMI002_ActionPackageUniqueIndex(t *testing.T) {
	pkg1 := &models.ActionPackage{
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
		AuthConfig:  json.RawMessage(`{}`),
		TestConfig:  json.RawMessage(`{}`),
	}

	pkg2 := &models.ActionPackage{
		PackageKey:  "hubspot", // Duplicate packageKey
		DisplayName: "HubSpot Clone",
		AuthConfig:  json.RawMessage(`{}`),
		TestConfig:  json.RawMessage(`{}`),
	}

	// TODO: Test with real database
	// err1 := db.Create(&pkg1).Error
	// if err1 != nil {
	//     t.Fatalf("Failed to create first package: %v", err1)
	// }
	//
	// err2 := db.Create(&pkg2).Error
	// if err2 == nil {
	//     t.Error("Expected unique constraint violation, got nil error")
	// }
	// if !strings.Contains(err2.Error(), "duplicate key") {
	//     t.Errorf("Expected duplicate key error, got: %v", err2)
	// }

	_ = pkg1
	_ = pkg2
}

// TC-MI003: Test ActionPackage AuthConfig JSON marshaling/unmarshaling
func TestTCMI003_ActionPackageAuthConfigMarshaling(t *testing.T) {
	authConfigMap := map[string]interface{}{
		"type": "oauth2",
		"endpoints": map[string]string{
			"auth":  "https://oauth.provider.com/authorize",
			"token": "https://oauth.provider.com/token",
		},
		"scopes": []string{"read", "write"},
	}

	authConfigJSON, err := json.Marshal(authConfigMap)
	if err != nil {
		t.Fatalf("Failed to marshal auth config: %v", err)
	}

	pkg := &models.ActionPackage{
		PackageKey:  "test",
		DisplayName: "Test",
		AuthConfig:  authConfigJSON,
		TestConfig:  json.RawMessage(`{}`),
	}

	// Verify we can unmarshal back
	var parsed map[string]interface{}
	if err := json.Unmarshal(pkg.AuthConfig, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal AuthConfig: %v", err)
	}

	if parsed["type"] != "oauth2" {
		t.Errorf("Expected type 'oauth2', got '%v'", parsed["type"])
	}

	endpoints, ok := parsed["endpoints"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected endpoints to be a map")
	}

	if endpoints["auth"] != "https://oauth.provider.com/authorize" {
		t.Errorf("Expected auth endpoint, got '%v'", endpoints["auth"])
	}
}

// TC-MI004: Test ActionPackage TestConfig JSON marshaling
func TestTCMI004_ActionPackageTestConfigMarshaling(t *testing.T) {
	testConfigMap := map[string]interface{}{
		"endpoint": "https://api.provider.com/me",
		"method":   "GET",
		"headers": map[string]string{
			"Authorization": "Bearer {access_token}",
		},
		"expectedStatus": 200,
	}

	testConfigJSON, err := json.Marshal(testConfigMap)
	if err != nil {
		t.Fatalf("Failed to marshal test config: %v", err)
	}

	pkg := &models.ActionPackage{
		PackageKey:  "test",
		DisplayName: "Test",
		AuthConfig:  json.RawMessage(`{}`),
		TestConfig:  testConfigJSON,
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(pkg.TestConfig, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal TestConfig: %v", err)
	}

	if parsed["endpoint"] != "https://api.provider.com/me" {
		t.Errorf("Expected endpoint URL, got '%v'", parsed["endpoint"])
	}

	if parsed["expectedStatus"].(float64) != 200 {
		t.Errorf("Expected status 200, got '%v'", parsed["expectedStatus"])
	}
}

// TC-MI005: Test ActionPackage categories array handling
func TestTCMI005_ActionPackageCategoriesArray(t *testing.T) {
	// Test empty categories
	pkg1 := &models.ActionPackage{
		Categories: []string{},
	}
	if pkg1.Categories == nil {
		t.Error("Empty slice should not be nil")
	}
	if len(pkg1.Categories) != 0 {
		t.Errorf("Expected 0 categories, got %d", len(pkg1.Categories))
	}

	// Test multiple categories
	pkg2 := &models.ActionPackage{
		Categories: []string{"crm", "marketing", "sales"},
	}
	if len(pkg2.Categories) != 3 {
		t.Errorf("Expected 3 categories, got %d", len(pkg2.Categories))
	}

	// Verify order is preserved
	expectedOrder := []string{"crm", "marketing", "sales"}
	for i, cat := range pkg2.Categories {
		if cat != expectedOrder[i] {
			t.Errorf("Category %d: expected '%s', got '%s'", i, expectedOrder[i], cat)
		}
	}
}

// ==================== WORKSPACE API KEY TESTS ====================

// TC-MI010: Test WorkspaceApiKey BeforeCreate hook generates UUIDv7
func TestTCMI010_WorkspaceApiKeyBeforeCreate(t *testing.T) {
	apiKey := &models.WorkspaceApiKey{
		OrganizationID: "org-123",
		PackageID:      "pkg-123",
		KeyName:        "Test Connection",
	}

	// Simulate BeforeCreate hook
	err := apiKey.BeforeCreate(nil)
	if err != nil {
		t.Fatalf("BeforeCreate returned error: %v", err)
	}

	// Verify ID was generated
	if apiKey.ID == "" {
		t.Error("BeforeCreate should generate UUID")
	}

	// Verify it's a valid UUID
	_, err = uuid.Parse(apiKey.ID)
	if err != nil {
		t.Errorf("Generated ID is not a valid UUID: %v", err)
	}

	// Test that existing ID is not overwritten
	existingID := "existing-id-123"
	apiKey2 := &models.WorkspaceApiKey{
		ID:             existingID,
		OrganizationID: "org-123",
		PackageID:      "pkg-123",
		KeyName:        "Test",
	}

	err = apiKey2.BeforeCreate(nil)
	if err != nil {
		t.Fatalf("BeforeCreate returned error: %v", err)
	}

	if apiKey2.ID != existingID {
		t.Errorf("BeforeCreate should not overwrite existing ID, got '%s'", apiKey2.ID)
	}
}

// TC-MI011: Test WorkspaceApiKey timestamps are auto-managed by GORM
func TestTCMI011_WorkspaceApiKeyTimestamps(t *testing.T) {
	apiKey := &models.WorkspaceApiKey{
		OrganizationID: "org-123",
		PackageID:      "pkg-123",
		KeyName:        "Test",
	}

	// Before database insertion, timestamps should be zero
	if !apiKey.CreatedAt.IsZero() {
		t.Error("CreatedAt should be zero before insertion")
	}
	if !apiKey.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be zero before insertion")
	}

	// TODO: Test with real database
	// db.Create(&apiKey)
	// if apiKey.CreatedAt.IsZero() {
	//     t.Error("CreatedAt should be set after insertion")
	// }
	// if apiKey.UpdatedAt.IsZero() {
	//     t.Error("UpdatedAt should be set after insertion")
	// }
	// if !apiKey.CreatedAt.Equal(apiKey.UpdatedAt) {
	//     t.Error("CreatedAt and UpdatedAt should be equal on creation")
	// }
	//
	// // Test that UpdatedAt changes on update
	// time.Sleep(time.Millisecond * 10)
	// originalUpdatedAt := apiKey.UpdatedAt
	// apiKey.KeyName = "Updated Name"
	// db.Save(&apiKey)
	// if apiKey.UpdatedAt.Equal(originalUpdatedAt) {
	//     t.Error("UpdatedAt should change on update")
	// }
}

// TC-MI012: Test WorkspaceApiKey JSONB AuthConfig Scan from database
func TestTCMI012_WorkspaceApiKeyAuthConfigScan(t *testing.T) {
	// Simulate database bytes
	dbBytes := []byte(`{"auth_type":"oauth2","account_id":"acc-123","expires_at":"2024-12-31T23:59:59Z"}`)

	var authConfig models.JSONB
	err := authConfig.Scan(dbBytes)
	if err != nil {
		t.Fatalf("JSONB Scan failed: %v", err)
	}

	if authConfig["auth_type"] != "oauth2" {
		t.Errorf("Expected auth_type 'oauth2', got '%v'", authConfig["auth_type"])
	}
	if authConfig["account_id"] != "acc-123" {
		t.Errorf("Expected account_id 'acc-123', got '%v'", authConfig["account_id"])
	}
	if authConfig["expires_at"] != "2024-12-31T23:59:59Z" {
		t.Errorf("Expected expires_at timestamp, got '%v'", authConfig["expires_at"])
	}
}

// TC-MI013: Test WorkspaceApiKey JSONB AuthConfig Value for database
func TestTCMI013_WorkspaceApiKeyAuthConfigValue(t *testing.T) {
	authConfig := models.JSONB{
		"auth_type":     "api_key",
		"account_id":    "acc-456",
		"account_name":  "Test Account",
		"account_email": "test@example.com",
	}

	value, err := authConfig.Value()
	if err != nil {
		t.Fatalf("JSONB Value failed: %v", err)
	}

	// Value should return JSON bytes
	jsonBytes, ok := value.([]byte)
	if !ok {
		t.Fatal("JSONB Value should return []byte")
	}

	// Verify it's valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
		t.Fatalf("Value returned invalid JSON: %v", err)
	}

	if parsed["auth_type"] != "api_key" {
		t.Errorf("Expected auth_type 'api_key', got '%v'", parsed["auth_type"])
	}
}

// TC-MI014: Test WorkspaceApiKey VerificationStatus enum values
func TestTCMI014_WorkspaceApiKeyVerificationStatus(t *testing.T) {
	validStatuses := []models.VerificationStatus{
		models.VerificationStatusVerified,
		models.VerificationStatusExpired,
		models.VerificationStatusError,
		models.VerificationStatusPending,
	}

	expectedValues := map[models.VerificationStatus]string{
		models.VerificationStatusVerified: "verified",
		models.VerificationStatusExpired:  "expired",
		models.VerificationStatusError:    "error",
		models.VerificationStatusPending:  "pending",
	}

	for _, status := range validStatuses {
		if string(status) != expectedValues[status] {
			t.Errorf("Expected status '%s', got '%s'", expectedValues[status], string(status))
		}
	}

	// Test that enum values can be assigned
	apiKey := &models.WorkspaceApiKey{
		VerificationStatus: models.VerificationStatusVerified,
	}
	if apiKey.VerificationStatus != models.VerificationStatusVerified {
		t.Error("VerificationStatus assignment failed")
	}
}

// TC-MI015: Test WorkspaceApiKey foreign key constraints
func TestTCMI015_WorkspaceApiKeyForeignKeys(t *testing.T) {
	// Test that we can't create WorkspaceApiKey with non-existent PackageID
	apiKey := &models.WorkspaceApiKey{
		OrganizationID: "org-123",
		PackageID:      "non-existent-pkg",
		KeyName:        "Test",
	}

	// TODO: Test with real database
	// err := db.Create(&apiKey).Error
	// if err == nil {
	//     t.Error("Expected foreign key constraint violation")
	// }
	// if !strings.Contains(err.Error(), "foreign key constraint") {
	//     t.Errorf("Expected foreign key error, got: %v", err)
	// }

	_ = apiKey
}

// TC-MI016: Test AuthConfigData extraction from JSONB
func TestTCMI016_AuthConfigDataExtraction(t *testing.T) {
	// Test OAuth2 auth config
	oauth2Config := models.JSONB{
		"auth_type":     "oauth2",
		"account_id":    "acc-123",
		"account_name":  "John Doe",
		"account_email": "john@example.com",
		"scopes":        []interface{}{"read", "write"},
		"expires_at":    "2024-12-31T23:59:59Z",
		"issued_at":     "2024-01-01T00:00:00Z",
	}

	// Marshal and unmarshal to simulate database roundtrip
	jsonBytes, err := json.Marshal(oauth2Config)
	if err != nil {
		t.Fatalf("Failed to marshal: %v", err)
	}

	var authData models.AuthConfigData
	if err := json.Unmarshal(jsonBytes, &authData); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if authData.AuthType != "oauth2" {
		t.Errorf("Expected AuthType 'oauth2', got '%s'", authData.AuthType)
	}
	if authData.AccountID != "acc-123" {
		t.Errorf("Expected AccountID 'acc-123', got '%s'", authData.AccountID)
	}
	if authData.AccountName != "John Doe" {
		t.Errorf("Expected AccountName 'John Doe', got '%s'", authData.AccountName)
	}
	if len(authData.Scopes) != 2 {
		t.Errorf("Expected 2 scopes, got %d", len(authData.Scopes))
	}

	// Test API key auth config
	apiKeyConfig := models.JSONB{
		"auth_type":  "api_key",
		"account_id": "acc-456",
	}

	jsonBytes, err = json.Marshal(apiKeyConfig)
	if err != nil {
		t.Fatalf("Failed to marshal: %v", err)
	}

	var authData2 models.AuthConfigData
	if err := json.Unmarshal(jsonBytes, &authData2); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if authData2.AuthType != "api_key" {
		t.Errorf("Expected AuthType 'api_key', got '%s'", authData2.AuthType)
	}
	if len(authData2.Scopes) != 0 {
		t.Error("API key auth should not have scopes")
	}
}

// ==================== ACTION REGISTRY TESTS ====================

// TC-MI020: Test ActionRegistry BeforeCreate hook generates UUIDv7
func TestTCMI020_ActionRegistryBeforeCreate(t *testing.T) {
	action := &models.ActionRegistry{
		ActionKey:   "test-action",
		ActionName:  "TestAction",
		DisplayName: "Test Action",
	}

	err := action.BeforeCreate(nil)
	if err != nil {
		t.Fatalf("BeforeCreate returned error: %v", err)
	}

	if action.ID == "" {
		t.Error("BeforeCreate should generate UUID")
	}

	_, err = uuid.Parse(action.ID)
	if err != nil {
		t.Errorf("Generated ID is not a valid UUID: %v", err)
	}

	// Test existing ID is not overwritten
	existingID := "existing-action-id"
	action2 := &models.ActionRegistry{
		ID:          existingID,
		ActionKey:   "test",
		ActionName:  "Test",
		DisplayName: "Test",
	}

	err = action2.BeforeCreate(nil)
	if err != nil {
		t.Fatalf("BeforeCreate returned error: %v", err)
	}

	if action2.ID != existingID {
		t.Errorf("BeforeCreate should not overwrite existing ID")
	}
}

// TC-MI021: Test ActionRegistry actionKey unique index
func TestTCMI021_ActionRegistryUniqueIndex(t *testing.T) {
	action1 := &models.ActionRegistry{
		ActionKey:   "create_contact",
		ActionName:  "CreateContact",
		DisplayName: "Create Contact",
	}

	action2 := &models.ActionRegistry{
		ActionKey:   "create_contact", // Duplicate
		ActionName:  "CreateContactV2",
		DisplayName: "Create Contact V2",
	}

	// TODO: Test with real database
	// err1 := db.Create(&action1).Error
	// if err1 != nil {
	//     t.Fatalf("Failed to create first action: %v", err1)
	// }
	//
	// err2 := db.Create(&action2).Error
	// if err2 == nil {
	//     t.Error("Expected unique constraint violation")
	// }

	_ = action1
	_ = action2
}

// TC-MI022: Test ActionRegistry JSONBRaw schema handling
func TestTCMI022_ActionRegistryJSONBRaw(t *testing.T) {
	inputSchema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"name": map[string]string{
				"type": "string",
			},
			"email": map[string]string{
				"type": "string",
			},
		},
		"required": []string{"name", "email"},
	}

	inputSchemaJSON, err := json.Marshal(inputSchema)
	if err != nil {
		t.Fatalf("Failed to marshal input schema: %v", err)
	}

	action := &models.ActionRegistry{
		ActionKey:            "test",
		ActionName:           "Test",
		DisplayName:          "Test",
		InputParameterSchema: models.JSONBRaw(inputSchemaJSON),
	}

	// Verify JSONBRaw can be unmarshaled
	var parsed map[string]interface{}
	if err := json.Unmarshal(action.InputParameterSchema, &parsed); err != nil {
		t.Fatalf("Failed to unmarshal JSONBRaw: %v", err)
	}

	if parsed["type"] != "object" {
		t.Errorf("Expected type 'object', got '%v'", parsed["type"])
	}

	properties, ok := parsed["properties"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected properties to be a map")
	}

	if _, hasName := properties["name"]; !hasName {
		t.Error("Expected 'name' property in schema")
	}

	// Test JSONBRaw Value() method
	value, err := action.InputParameterSchema.Value()
	if err != nil {
		t.Fatalf("JSONBRaw Value() failed: %v", err)
	}

	valueBytes, ok := value.([]byte)
	if !ok {
		t.Fatal("JSONBRaw Value() should return []byte")
	}

	if len(valueBytes) == 0 {
		t.Error("JSONBRaw Value() should not return empty bytes")
	}

	// Test JSONBRaw Scan() method
	var scannedSchema models.JSONBRaw
	err = scannedSchema.Scan(inputSchemaJSON)
	if err != nil {
		t.Fatalf("JSONBRaw Scan() failed: %v", err)
	}

	if len(scannedSchema) != len(inputSchemaJSON) {
		t.Error("Scanned schema should match original")
	}
}

// TC-MI023: Test ActionRegistry StringArray categories
func TestTCMI023_ActionRegistryStringArray(t *testing.T) {
	action := &models.ActionRegistry{
		ActionKey:   "test",
		ActionName:  "Test",
		DisplayName: "Test",
		Categories:  []string{"data", "enrichment", "api"},
	}

	if len(action.Categories) != 3 {
		t.Errorf("Expected 3 categories, got %d", len(action.Categories))
	}

	// Test empty array
	action2 := &models.ActionRegistry{
		Categories: []string{},
	}

	if action2.Categories == nil {
		t.Error("Empty array should not be nil")
	}
	if len(action2.Categories) != 0 {
		t.Errorf("Expected 0 categories, got %d", len(action2.Categories))
	}
}

// ==================== JSONB CUSTOM TYPE TESTS ====================

// TC-MI030: Test JSONB Value() returns valid JSON
func TestTCMI030_JSONBValue(t *testing.T) {
	jsonb := models.JSONB{
		"key1": "value1",
		"key2": 123,
		"key3": true,
		"key4": []string{"a", "b", "c"},
	}

	value, err := jsonb.Value()
	if err != nil {
		t.Fatalf("JSONB Value() failed: %v", err)
	}

	jsonBytes, ok := value.([]byte)
	if !ok {
		t.Fatal("JSONB Value() should return []byte")
	}

	// Verify it's valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
		t.Fatalf("JSONB Value() returned invalid JSON: %v", err)
	}

	if parsed["key1"] != "value1" {
		t.Errorf("Expected key1 'value1', got '%v'", parsed["key1"])
	}
}

// TC-MI031: Test JSONB Scan() handles nil
func TestTCMI031_JSONBScanNil(t *testing.T) {
	var jsonb models.JSONB

	err := jsonb.Scan(nil)
	if err != nil {
		t.Fatalf("JSONB Scan(nil) should not error: %v", err)
	}

	if jsonb == nil {
		t.Error("JSONB Scan(nil) should initialize empty map")
	}

	if len(jsonb) != 0 {
		t.Errorf("JSONB Scan(nil) should create empty map, got %d items", len(jsonb))
	}
}

// TC-MI032: Test JSONB Scan() parses database bytes
func TestTCMI032_JSONBScan(t *testing.T) {
	dbBytes := []byte(`{"name":"John","age":30,"active":true}`)

	var jsonb models.JSONB
	err := jsonb.Scan(dbBytes)
	if err != nil {
		t.Fatalf("JSONB Scan() failed: %v", err)
	}

	if jsonb["name"] != "John" {
		t.Errorf("Expected name 'John', got '%v'", jsonb["name"])
	}
	if jsonb["age"].(float64) != 30 {
		t.Errorf("Expected age 30, got '%v'", jsonb["age"])
	}
	if jsonb["active"] != true {
		t.Errorf("Expected active true, got '%v'", jsonb["active"])
	}
}

// TC-MI033: Test JSONB roundtrip through Value() and Scan()
func TestTCMI033_JSONBRoundtrip(t *testing.T) {
	original := models.JSONB{
		"string":  "test",
		"number":  42,
		"boolean": true,
		"array":   []interface{}{"a", "b", "c"},
		"nested": map[string]interface{}{
			"key": "value",
		},
	}

	// Convert to database value
	value, err := original.Value()
	if err != nil {
		t.Fatalf("Value() failed: %v", err)
	}

	// Scan back from database
	var scanned models.JSONB
	err = scanned.Scan(value)
	if err != nil {
		t.Fatalf("Scan() failed: %v", err)
	}

	// Verify all values are preserved
	if scanned["string"] != "test" {
		t.Errorf("String value not preserved")
	}
	if scanned["number"].(float64) != 42 {
		t.Errorf("Number value not preserved")
	}
	if scanned["boolean"] != true {
		t.Errorf("Boolean value not preserved")
	}

	nested, ok := scanned["nested"].(map[string]interface{})
	if !ok {
		t.Fatal("Nested object not preserved")
	}
	if nested["key"] != "value" {
		t.Error("Nested value not preserved")
	}
}

// ==================== JSONBRAW CUSTOM TYPE TESTS ====================

// TC-MI040: Test JSONBRaw Value() handles empty
func TestTCMI040_JSONBRawValue(t *testing.T) {
	// Test empty JSONBRaw
	var empty models.JSONBRaw
	value, err := empty.Value()
	if err != nil {
		t.Fatalf("JSONBRaw Value() failed: %v", err)
	}
	if value != nil {
		t.Error("Empty JSONBRaw should return nil value")
	}

	// Test non-empty JSONBRaw
	raw := models.JSONBRaw(`{"key":"value"}`)
	value, err = raw.Value()
	if err != nil {
		t.Fatalf("JSONBRaw Value() failed: %v", err)
	}

	bytes, ok := value.([]byte)
	if !ok {
		t.Fatal("JSONBRaw Value() should return []byte")
	}

	if string(bytes) != `{"key":"value"}` {
		t.Errorf("JSONBRaw Value() returned unexpected bytes: %s", string(bytes))
	}
}

// TC-MI041: Test JSONBRaw Scan() handles nil
func TestTCMI041_JSONBRawScanNil(t *testing.T) {
	var raw models.JSONBRaw

	err := raw.Scan(nil)
	if err != nil {
		t.Fatalf("JSONBRaw Scan(nil) should not error: %v", err)
	}

	if raw != nil {
		t.Error("JSONBRaw Scan(nil) should result in nil")
	}
}

// TC-MI042: Test JSONBRaw MarshalJSON returns raw bytes
func TestTCMI042_JSONBRawMarshalJSON(t *testing.T) {
	raw := models.JSONBRaw(`{"name":"test","count":5}`)

	marshaled, err := raw.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON failed: %v", err)
	}

	expected := `{"name":"test","count":5}`
	if string(marshaled) != expected {
		t.Errorf("Expected '%s', got '%s'", expected, string(marshaled))
	}

	// Test empty JSONBRaw returns "null"
	var empty models.JSONBRaw
	marshaled, err = empty.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON failed: %v", err)
	}

	if string(marshaled) != "null" {
		t.Errorf("Empty JSONBRaw should marshal to 'null', got '%s'", string(marshaled))
	}
}

// TC-MI043: Test JSONBRaw UnmarshalJSON preserves structure
func TestTCMI043_JSONBRawUnmarshalJSON(t *testing.T) {
	jsonData := []byte(`{"type":"object","properties":{"name":{"type":"string"}}}`)

	var raw models.JSONBRaw
	err := raw.UnmarshalJSON(jsonData)
	if err != nil {
		t.Fatalf("UnmarshalJSON failed: %v", err)
	}

	if string(raw) != string(jsonData) {
		t.Error("UnmarshalJSON should preserve exact JSON structure")
	}

	// Verify the JSON is still valid and parseable
	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("Unmarshaled JSONBRaw is not valid JSON: %v", err)
	}

	if parsed["type"] != "object" {
		t.Errorf("Expected type 'object', got '%v'", parsed["type"])
	}
}

// ==================== RESPONSE CONVERSION TESTS ====================

// TC-MI050: Test ToIntegrationProviderResponse without connection
func TestTCMI050_ProviderResponseNoConnection(t *testing.T) {
	description := "CRM integration"
	iconURL := "https://example.com/icon.png"

	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
		Description: &description,
		IconURL:     &iconURL,
		Categories:  []string{"crm", "sales"},
		IsActive:    true,
		AuthConfig:  json.RawMessage(`{"type":"oauth2"}`),
	}

	response := responses.ToIntegrationProviderResponse(pkg, nil)

	if response.ID != "pkg-123" {
		t.Errorf("Expected ID 'pkg-123', got '%s'", response.ID)
	}
	if response.PackageKey != "hubspot" {
		t.Errorf("Expected PackageKey 'hubspot', got '%s'", response.PackageKey)
	}
	if response.DisplayName != "HubSpot" {
		t.Errorf("Expected DisplayName 'HubSpot', got '%s'", response.DisplayName)
	}
	if response.IsConnected {
		t.Error("IsConnected should be false without connection")
	}
	if response.ConnectionID != nil {
		t.Error("ConnectionID should be nil without connection")
	}
	if response.ConnectionStatus != nil {
		t.Error("ConnectionStatus should be nil without connection")
	}
	if len(response.AuthConfig) == 0 {
		t.Error("AuthConfig should be populated")
	}
}

// TC-MI051: Test ToIntegrationProviderResponse with connection
func TestTCMI051_ProviderResponseWithConnection(t *testing.T) {
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "salesforce",
		DisplayName: "Salesforce",
		Categories:  []string{"crm"},
		IsActive:    true,
		AuthConfig:  json.RawMessage(`{}`),
	}

	workspaceID := "workspace-123"
	connection := &models.WorkspaceApiKey{
		ID:                 "conn-456",
		WorkspaceID:        &workspaceID,
		PackageID:          "pkg-123",
		KeyName:            "My Salesforce",
		VerificationStatus: models.VerificationStatusVerified,
	}

	response := responses.ToIntegrationProviderResponse(pkg, connection)

	if !response.IsConnected {
		t.Error("IsConnected should be true with connection")
	}
	if response.ConnectionID == nil {
		t.Fatal("ConnectionID should not be nil with connection")
	}
	if *response.ConnectionID != "conn-456" {
		t.Errorf("Expected ConnectionID 'conn-456', got '%s'", *response.ConnectionID)
	}
	if response.ConnectionStatus == nil {
		t.Fatal("ConnectionStatus should not be nil with connection")
	}
	if *response.ConnectionStatus != "verified" {
		t.Errorf("Expected status 'verified', got '%s'", *response.ConnectionStatus)
	}
}

// TC-MI052: Test ToIntegrationConnectionResponse extracts AuthConfig properly
func TestTCMI052_ConnectionResponseAuthConfig(t *testing.T) {
	workspaceID := "workspace-123"
	now := time.Now()
	expiresAt := "2024-12-31T23:59:59Z"

	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
	}

	apiKey := &models.WorkspaceApiKey{
		ID:          "conn-123",
		PackageID:   "pkg-123",
		WorkspaceID: &workspaceID,
		KeyName:     "My Connection",
		AuthConfig: models.JSONB{
			"auth_type":     "oauth2",
			"account_id":    "acc-789",
			"account_name":  "Acme Corp",
			"account_email": "admin@acme.com",
			"expires_at":    expiresAt,
		},
		IsActive:           true,
		VerificationStatus: models.VerificationStatusVerified,
		LastVerifiedAt:     &now,
		CreatedAt:          now,
		UpdatedAt:          now,
		Package:            pkg,
	}

	response := responses.ToIntegrationConnectionResponse(apiKey)

	if response.ID != "conn-123" {
		t.Errorf("Expected ID 'conn-123', got '%s'", response.ID)
	}
	if response.PackageKey != "hubspot" {
		t.Errorf("Expected PackageKey 'hubspot', got '%s'", response.PackageKey)
	}
	if response.ProviderName != "HubSpot" {
		t.Errorf("Expected ProviderName 'HubSpot', got '%s'", response.ProviderName)
	}
	if response.AuthType != "oauth2" {
		t.Errorf("Expected AuthType 'oauth2', got '%s'", response.AuthType)
	}
	if response.AccountID != "acc-789" {
		t.Errorf("Expected AccountID 'acc-789', got '%s'", response.AccountID)
	}
	if response.AccountName != "Acme Corp" {
		t.Errorf("Expected AccountName 'Acme Corp', got '%s'", response.AccountName)
	}
	if response.AccountEmail != "admin@acme.com" {
		t.Errorf("Expected AccountEmail 'admin@acme.com', got '%s'", response.AccountEmail)
	}
	if response.ExpiresAt == nil {
		t.Fatal("ExpiresAt should not be nil")
	}
	if *response.ExpiresAt != expiresAt {
		t.Errorf("Expected ExpiresAt '%s', got '%s'", expiresAt, *response.ExpiresAt)
	}
	if response.VerificationStatus != models.VerificationStatusVerified {
		t.Errorf("Expected status 'verified', got '%s'", response.VerificationStatus)
	}
}

// TC-MI053: Test ToIntegrationConnectionResponse without Package relation
func TestTCMI053_ConnectionResponseNoPackage(t *testing.T) {
	workspaceID := "workspace-123"

	apiKey := &models.WorkspaceApiKey{
		ID:          "conn-123",
		PackageID:   "pkg-123",
		WorkspaceID: &workspaceID,
		KeyName:     "Test",
		AuthConfig: models.JSONB{
			"auth_type": "api_key",
		},
		IsActive:           true,
		VerificationStatus: models.VerificationStatusPending,
		Package:            nil, // No package preloaded
	}

	response := responses.ToIntegrationConnectionResponse(apiKey)

	// Should not panic with nil Package
	if response.PackageKey != "" {
		t.Error("PackageKey should be empty without Package relation")
	}
	if response.ProviderName != "" {
		t.Error("ProviderName should be empty without Package relation")
	}
	if response.AuthType != "api_key" {
		t.Errorf("Expected AuthType 'api_key', got '%s'", response.AuthType)
	}
}

// TC-MI054: Test ToIntegrationActionResponse schema conversion
func TestTCMI054_ActionResponseSchemaConversion(t *testing.T) {
	description := "Creates a new contact in CRM"
	inputSchema := json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}}}`)
	outputSchema := json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}}}`)

	action := &models.ActionRegistry{
		ID:                    "action-123",
		ActionKey:             "create_contact",
		ActionName:            "CreateContact",
		DisplayName:           "Create Contact",
		Description:           &description,
		InputParameterSchema:  models.JSONBRaw(inputSchema),
		OutputParameterSchema: models.JSONBRaw(outputSchema),
		IsActive:              true,
	}

	response := responses.ToIntegrationActionResponse(action)

	if response.ID != "action-123" {
		t.Errorf("Expected ID 'action-123', got '%s'", response.ID)
	}
	if response.ActionKey != "create_contact" {
		t.Errorf("Expected ActionKey 'create_contact', got '%s'", response.ActionKey)
	}
	if response.Description == nil {
		t.Fatal("Description should not be nil")
	}
	if *response.Description != description {
		t.Errorf("Expected description '%s', got '%s'", description, *response.Description)
	}

	if len(response.InputParameterSchema) == 0 {
		t.Error("InputParameterSchema should not be empty")
	}
	if len(response.OutputParameterSchema) == 0 {
		t.Error("OutputParameterSchema should not be empty")
	}

	// Verify schemas are valid JSON
	var inputParsed map[string]interface{}
	if err := json.Unmarshal(response.InputParameterSchema, &inputParsed); err != nil {
		t.Errorf("InputParameterSchema is not valid JSON: %v", err)
	}
	if inputParsed["type"] != "object" {
		t.Error("InputParameterSchema type should be 'object'")
	}

	var outputParsed map[string]interface{}
	if err := json.Unmarshal(response.OutputParameterSchema, &outputParsed); err != nil {
		t.Errorf("OutputParameterSchema is not valid JSON: %v", err)
	}
	if outputParsed["type"] != "object" {
		t.Error("OutputParameterSchema type should be 'object'")
	}
}
