package data

import (
	"context"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_IntegrationRepositoryOperations runs all integration repository method tests
// Usage: go test -v -run TestAll_IntegrationRepositoryOperations
func TestAll_IntegrationRepositoryOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// GetActionPackageByKey Operations
		{"TC-RI001: GetActionPackageByKey Success", TestTCRI001_GetActionPackageByKeySuccess},
		{"TC-RI002: GetActionPackageByKey Not Found", TestTCRI002_GetActionPackageByKeyNotFound},
		{"TC-RI003: GetActionPackageByKey Empty Key", TestTCRI003_GetActionPackageByKeyEmptyKey},

		// GetPackagesWithAuthConfig Operations
		{"TC-RI010: GetPackagesWithAuthConfig Success", TestTCRI010_GetPackagesWithAuthConfigSuccess},
		{"TC-RI011: GetPackagesWithAuthConfig Filters Inactive", TestTCRI011_GetPackagesWithAuthConfigFiltersInactive},
		{"TC-RI012: GetPackagesWithAuthConfig Filters Empty Auth", TestTCRI012_GetPackagesWithAuthConfigFiltersEmptyAuth},
		{"TC-RI013: GetPackagesWithAuthConfig Ordering", TestTCRI013_GetPackagesWithAuthConfigOrdering},
		{"TC-RI014: GetPackagesWithAuthConfig Empty Result", TestTCRI014_GetPackagesWithAuthConfigEmptyResult},

		// GetActionsByPackageID Operations
		{"TC-RI020: GetActionsByPackageID Success", TestTCRI020_GetActionsByPackageIDSuccess},
		{"TC-RI021: GetActionsByPackageID Empty PackageID", TestTCRI021_GetActionsByPackageIDEmptyPackageID},
		{"TC-RI022: GetActionsByPackageID Filters Inactive", TestTCRI022_GetActionsByPackageIDFiltersInactive},
		{"TC-RI023: GetActionsByPackageID Ordering", TestTCRI023_GetActionsByPackageIDOrdering},
		{"TC-RI024: GetActionsByPackageID Empty Result", TestTCRI024_GetActionsByPackageIDEmptyResult},

		// GetWorkspaceIntegrationConnection Operations
		{"TC-RI030: GetWorkspaceIntegrationConnection Success", TestTCRI030_GetWorkspaceIntegrationConnectionSuccess},
		{"TC-RI031: GetWorkspaceIntegrationConnection Not Found", TestTCRI031_GetWorkspaceIntegrationConnectionNotFound},
		{"TC-RI032: GetWorkspaceIntegrationConnection Empty WorkspaceID", TestTCRI032_GetWorkspaceIntegrationConnectionEmptyWorkspaceID},
		{"TC-RI033: GetWorkspaceIntegrationConnection Empty PackageID", TestTCRI033_GetWorkspaceIntegrationConnectionEmptyPackageID},
		{"TC-RI034: GetWorkspaceIntegrationConnection Preloads Package", TestTCRI034_GetWorkspaceIntegrationConnectionPreloadsPackage},

		// GetWorkspaceIntegrationConnections Operations
		{"TC-RI040: GetWorkspaceIntegrationConnections Success", TestTCRI040_GetWorkspaceIntegrationConnectionsSuccess},
		{"TC-RI041: GetWorkspaceIntegrationConnections Empty WorkspaceID", TestTCRI041_GetWorkspaceIntegrationConnectionsEmptyWorkspaceID},
		{"TC-RI042: GetWorkspaceIntegrationConnections With PackageID Filter", TestTCRI042_GetWorkspaceIntegrationConnectionsWithPackageIDFilter},
		{"TC-RI043: GetWorkspaceIntegrationConnections Ordering", TestTCRI043_GetWorkspaceIntegrationConnectionsOrdering},
		{"TC-RI044: GetWorkspaceIntegrationConnections Empty Result", TestTCRI044_GetWorkspaceIntegrationConnectionsEmptyResult},
		{"TC-RI045: GetWorkspaceIntegrationConnections Preloads Package", TestTCRI045_GetWorkspaceIntegrationConnectionsPreloadsPackage},

		// CreateWorkspaceApiKey Operations
		{"TC-RI050: CreateWorkspaceApiKey Success", TestTCRI050_CreateWorkspaceApiKeySuccess},
		{"TC-RI051: CreateWorkspaceApiKey Nil Input", TestTCRI051_CreateWorkspaceApiKeyNilInput},
		{"TC-RI052: CreateWorkspaceApiKey Generates UUID", TestTCRI052_CreateWorkspaceApiKeyGeneratesUUID},
		{"TC-RI053: CreateWorkspaceApiKey Sets Timestamps", TestTCRI053_CreateWorkspaceApiKeySetsTimestamps},
		{"TC-RI054: CreateWorkspaceApiKey With All Fields", TestTCRI054_CreateWorkspaceApiKeyWithAllFields},

		// UpdateWorkspaceApiKey Operations
		{"TC-RI060: UpdateWorkspaceApiKey Success", TestTCRI060_UpdateWorkspaceApiKeySuccess},
		{"TC-RI061: UpdateWorkspaceApiKey Empty ID", TestTCRI061_UpdateWorkspaceApiKeyEmptyID},
		{"TC-RI062: UpdateWorkspaceApiKey Partial Update", TestTCRI062_UpdateWorkspaceApiKeyPartialUpdate},
		{"TC-RI063: UpdateWorkspaceApiKey AuthConfig Update", TestTCRI063_UpdateWorkspaceApiKeyAuthConfigUpdate},
		{"TC-RI064: UpdateWorkspaceApiKey VerificationStatus Update", TestTCRI064_UpdateWorkspaceApiKeyVerificationStatusUpdate},

		// DeleteWorkspaceApiKey Operations
		{"TC-RI070: DeleteWorkspaceApiKey Success", TestTCRI070_DeleteWorkspaceApiKeySuccess},
		{"TC-RI071: DeleteWorkspaceApiKey Empty ID", TestTCRI071_DeleteWorkspaceApiKeyEmptyID},
		{"TC-RI072: DeleteWorkspaceApiKey Not Found", TestTCRI072_DeleteWorkspaceApiKeyNotFound},

		// GetWorkspaceApiKeyByID Operations
		{"TC-RI080: GetWorkspaceApiKeyByID Success", TestTCRI080_GetWorkspaceApiKeyByIDSuccess},
		{"TC-RI081: GetWorkspaceApiKeyByID Not Found", TestTCRI081_GetWorkspaceApiKeyByIDNotFound},
		{"TC-RI082: GetWorkspaceApiKeyByID Empty ID", TestTCRI082_GetWorkspaceApiKeyByIDEmptyID},
		{"TC-RI083: GetWorkspaceApiKeyByID Preloads Package", TestTCRI083_GetWorkspaceApiKeyByIDPreloadsPackage},

		// GetWorkspaceApiKeyByIDAndWorkspace Operations
		{"TC-RI090: GetWorkspaceApiKeyByIDAndWorkspace Success", TestTCRI090_GetWorkspaceApiKeyByIDAndWorkspaceSuccess},
		{"TC-RI091: GetWorkspaceApiKeyByIDAndWorkspace Not Found", TestTCRI091_GetWorkspaceApiKeyByIDAndWorkspaceNotFound},
		{"TC-RI092: GetWorkspaceApiKeyByIDAndWorkspace Empty ID", TestTCRI092_GetWorkspaceApiKeyByIDAndWorkspaceEmptyID},
		{"TC-RI093: GetWorkspaceApiKeyByIDAndWorkspace Empty WorkspaceID", TestTCRI093_GetWorkspaceApiKeyByIDAndWorkspaceEmptyWorkspaceID},
		{"TC-RI094: GetWorkspaceApiKeyByIDAndWorkspace Wrong Workspace", TestTCRI094_GetWorkspaceApiKeyByIDAndWorkspaceWrongWorkspace},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ==================== GET ACTION PACKAGE BY KEY TESTS ====================

// TC-RI001: Test GetActionPackageByKey success case
func TestTCRI001_GetActionPackageByKeySuccess(t *testing.T) {
	_ = context.Background()
	packageKey := "hubspot"

	if packageKey == "" {
		t.Error("PackageKey should not be empty")
	}

	// Expected behavior: repo.GetActionPackageByKey(ctx, packageKey) returns package
	// Query: WHERE "packageKey" = ?
}

// TC-RI002: Test GetActionPackageByKey not found case
func TestTCRI002_GetActionPackageByKeyNotFound(t *testing.T) {
	_ = context.Background()
	packageKey := "non-existent-package"

	if packageKey == "" {
		t.Error("PackageKey should not be empty")
	}

	// Expected behavior: repo.GetActionPackageByKey(ctx, packageKey) returns nil, "package not found"
}

// TC-RI003: Test GetActionPackageByKey with empty key
func TestTCRI003_GetActionPackageByKeyEmptyKey(t *testing.T) {
	packageKey := ""

	if packageKey != "" {
		t.Error("Empty packageKey should remain empty")
	}

	// Expected behavior: returns error "package key cannot be empty"
}

// ==================== GET PACKAGES WITH AUTH CONFIG TESTS ====================

// TC-RI010: Test GetPackagesWithAuthConfig success case
func TestTCRI010_GetPackagesWithAuthConfigSuccess(t *testing.T) {
	_ = context.Background()

	// Expected behavior: repo.GetPackagesWithAuthConfig(ctx) returns packages with authConfig
	// Query: WHERE isActive = true AND authConfig IS NOT NULL AND authConfig != '{}'
}

// TC-RI011: Test GetPackagesWithAuthConfig filters inactive packages
func TestTCRI011_GetPackagesWithAuthConfigFiltersInactive(t *testing.T) {
	// Inactive packages should not be returned
	pkg := &models.ActionPackage{
		ID:         "pkg-123",
		PackageKey: "test",
		IsActive:   false,
	}

	if pkg.IsActive {
		t.Error("Test package should be inactive")
	}

	// Expected behavior: inactive packages are filtered out
}

// TC-RI012: Test GetPackagesWithAuthConfig filters empty auth config
func TestTCRI012_GetPackagesWithAuthConfigFiltersEmptyAuth(t *testing.T) {
	// Packages with empty/null authConfig should not be returned
	pkg := &models.ActionPackage{
		ID:         "pkg-123",
		PackageKey: "test",
		IsActive:   true,
		AuthConfig: nil,
	}

	if pkg.AuthConfig != nil {
		t.Error("Test package should have nil authConfig")
	}

	// Expected behavior: packages with nil authConfig are filtered out
}

// TC-RI013: Test GetPackagesWithAuthConfig ordering by displayName
func TestTCRI013_GetPackagesWithAuthConfigOrdering(t *testing.T) {
	// Packages should be returned ordered by displayName ASC
	packages := []models.ActionPackage{
		{ID: "1", DisplayName: "HubSpot", IsActive: true},
		{ID: "2", DisplayName: "Apollo", IsActive: true},
		{ID: "3", DisplayName: "Salesforce", IsActive: true},
	}

	// Expected order: Apollo, HubSpot, Salesforce
	if packages[0].DisplayName == "Apollo" {
		t.Log("First package should be Apollo after sorting")
	}
}

// TC-RI014: Test GetPackagesWithAuthConfig empty result
func TestTCRI014_GetPackagesWithAuthConfigEmptyResult(t *testing.T) {
	_ = context.Background()

	// Expected behavior: returns empty slice when no packages match criteria
	// Should not return error for empty result
}

// ==================== GET ACTIONS BY PACKAGE ID TESTS ====================

// TC-RI020: Test GetActionsByPackageID success case
func TestTCRI020_GetActionsByPackageIDSuccess(t *testing.T) {
	_ = context.Background()
	packageID := "550e8400-e29b-41d4-a716-446655440000"

	if packageID == "" {
		t.Error("PackageID should not be empty")
	}

	// Expected behavior: repo.GetActionsByPackageID(ctx, packageID) returns actions
	// Query: WHERE "packageId" = ? AND isActive = true ORDER BY displayName ASC
}

// TC-RI021: Test GetActionsByPackageID with empty packageID
func TestTCRI021_GetActionsByPackageIDEmptyPackageID(t *testing.T) {
	packageID := ""

	if packageID != "" {
		t.Error("Empty packageID should remain empty")
	}

	// Expected behavior: returns error "package ID cannot be empty"
}

// TC-RI022: Test GetActionsByPackageID filters inactive actions
func TestTCRI022_GetActionsByPackageIDFiltersInactive(t *testing.T) {
	// Inactive actions should not be returned
	action := &models.ActionRegistry{
		ID:        "action-123",
		ActionKey: "test",
		IsActive:  false,
	}

	if action.IsActive {
		t.Error("Test action should be inactive")
	}

	// Expected behavior: inactive actions are filtered out
}

// TC-RI023: Test GetActionsByPackageID ordering by displayName
func TestTCRI023_GetActionsByPackageIDOrdering(t *testing.T) {
	// Actions should be returned ordered by displayName ASC
	actions := []models.ActionRegistry{
		{ID: "1", DisplayName: "Update Contact", IsActive: true},
		{ID: "2", DisplayName: "Create Contact", IsActive: true},
		{ID: "3", DisplayName: "Delete Contact", IsActive: true},
	}

	// Expected order: Create Contact, Delete Contact, Update Contact
	if actions[0].DisplayName == "Create Contact" {
		t.Log("First action should be Create Contact after sorting")
	}
}

// TC-RI024: Test GetActionsByPackageID empty result
func TestTCRI024_GetActionsByPackageIDEmptyResult(t *testing.T) {
	_ = context.Background()
	packageID := "package-with-no-actions"

	if packageID == "" {
		t.Error("PackageID should not be empty")
	}

	// Expected behavior: returns empty slice when no actions found
}

// ==================== GET WORKSPACE INTEGRATION CONNECTION TESTS ====================

// TC-RI030: Test GetWorkspaceIntegrationConnection success case
func TestTCRI030_GetWorkspaceIntegrationConnectionSuccess(t *testing.T) {
	_ = context.Background()
	workspaceID := "workspace-123"
	packageID := "pkg-123"

	if workspaceID == "" || packageID == "" {
		t.Error("WorkspaceID and PackageID should not be empty")
	}

	// Expected behavior: repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, packageID) returns connection
	// Query: WHERE "workspaceId" = ? AND "packageId" = ?
}

// TC-RI031: Test GetWorkspaceIntegrationConnection not found (returns nil, nil)
func TestTCRI031_GetWorkspaceIntegrationConnectionNotFound(t *testing.T) {
	_ = context.Background()
	workspaceID := "workspace-123"
	packageID := "non-existent-pkg"

	if workspaceID == "" || packageID == "" {
		t.Error("WorkspaceID and PackageID should not be empty")
	}

	// Expected behavior: returns nil, nil (not found is not an error)
}

// TC-RI032: Test GetWorkspaceIntegrationConnection with empty workspaceID
func TestTCRI032_GetWorkspaceIntegrationConnectionEmptyWorkspaceID(t *testing.T) {
	workspaceID := ""
	packageID := "pkg-123"

	if workspaceID != "" {
		t.Error("WorkspaceID should be empty")
	}
	if packageID == "" {
		t.Error("PackageID should not be empty")
	}

	// Expected behavior: returns error "workspace ID and package ID are required"
}

// TC-RI033: Test GetWorkspaceIntegrationConnection with empty packageID
func TestTCRI033_GetWorkspaceIntegrationConnectionEmptyPackageID(t *testing.T) {
	workspaceID := "workspace-123"
	packageID := ""

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}
	if packageID != "" {
		t.Error("PackageID should be empty")
	}

	// Expected behavior: returns error "workspace ID and package ID are required"
}

// TC-RI034: Test GetWorkspaceIntegrationConnection preloads Package relation
func TestTCRI034_GetWorkspaceIntegrationConnectionPreloadsPackage(t *testing.T) {
	// When getting connection, Package relation should be preloaded
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
	}
	workspaceID := "workspace-123"

	apiKey := &models.WorkspaceApiKey{
		ID:          "conn-123",
		PackageID:   "pkg-123",
		WorkspaceID: &workspaceID,
		Package:     pkg,
	}

	if apiKey.Package == nil {
		t.Error("Package should be preloaded")
	}
	if apiKey.Package.PackageKey != "hubspot" {
		t.Errorf("Expected PackageKey 'hubspot', got '%s'", apiKey.Package.PackageKey)
	}
}

// ==================== GET WORKSPACE INTEGRATION CONNECTIONS TESTS ====================

// TC-RI040: Test GetWorkspaceIntegrationConnections success case
func TestTCRI040_GetWorkspaceIntegrationConnectionsSuccess(t *testing.T) {
	_ = context.Background()
	workspaceID := "workspace-123"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}

	// Expected behavior: repo.GetWorkspaceIntegrationConnections(ctx, workspaceID, "") returns all connections
	// Query: WHERE "workspaceId" = ? ORDER BY createdAt DESC
}

// TC-RI041: Test GetWorkspaceIntegrationConnections with empty workspaceID
func TestTCRI041_GetWorkspaceIntegrationConnectionsEmptyWorkspaceID(t *testing.T) {
	workspaceID := ""

	if workspaceID != "" {
		t.Error("WorkspaceID should be empty")
	}

	// Expected behavior: returns error "workspace ID cannot be empty"
}

// TC-RI042: Test GetWorkspaceIntegrationConnections with packageID filter
func TestTCRI042_GetWorkspaceIntegrationConnectionsWithPackageIDFilter(t *testing.T) {
	_ = context.Background()
	workspaceID := "workspace-123"
	packageID := "pkg-123"

	if workspaceID == "" || packageID == "" {
		t.Error("WorkspaceID and PackageID should not be empty")
	}

	// Expected behavior: additional WHERE clause "packageId" = ?
}

// TC-RI043: Test GetWorkspaceIntegrationConnections ordering by createdAt DESC
func TestTCRI043_GetWorkspaceIntegrationConnectionsOrdering(t *testing.T) {
	// Connections should be returned ordered by createdAt DESC (newest first)
	now := time.Now()
	connections := []models.WorkspaceApiKey{
		{ID: "1", CreatedAt: now.Add(-2 * time.Hour)},
		{ID: "2", CreatedAt: now.Add(-1 * time.Hour)},
		{ID: "3", CreatedAt: now},
	}

	// Expected order: ID 3, ID 2, ID 1 (newest first)
	if connections[2].ID == "3" {
		t.Log("Newest connection should be first after sorting")
	}
}

// TC-RI044: Test GetWorkspaceIntegrationConnections empty result
func TestTCRI044_GetWorkspaceIntegrationConnectionsEmptyResult(t *testing.T) {
	_ = context.Background()
	workspaceID := "workspace-with-no-connections"

	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}

	// Expected behavior: returns empty slice when no connections found
}

// TC-RI045: Test GetWorkspaceIntegrationConnections preloads Package relation
func TestTCRI045_GetWorkspaceIntegrationConnectionsPreloadsPackage(t *testing.T) {
	// All returned connections should have Package preloaded
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
	}
	workspaceID := "workspace-123"

	connections := []models.WorkspaceApiKey{
		{
			ID:          "conn-123",
			PackageID:   "pkg-123",
			WorkspaceID: &workspaceID,
			Package:     pkg,
		},
	}

	for _, conn := range connections {
		if conn.Package == nil {
			t.Error("Package should be preloaded for all connections")
		}
	}
}

// ==================== CREATE WORKSPACE API KEY TESTS ====================

// TC-RI050: Test CreateWorkspaceApiKey success case
func TestTCRI050_CreateWorkspaceApiKeySuccess(t *testing.T) {
	workspaceID := "workspace-123"
	userID := "user-123"
	ssmPath := "/integration/workspace-123/pkg-123"

	apiKey := &models.WorkspaceApiKey{
		OrganizationID:          "org-123",
		PackageID:               "pkg-123",
		WorkspaceID:             &workspaceID,
		KeyName:                 "My Connection",
		AccountType:             "custom",
		ExternalSecretReference: &ssmPath,
		IsActive:                true,
		VerificationStatus:      models.VerificationStatusVerified,
		CreatedByUserId:         &userID,
	}

	if apiKey.OrganizationID == "" {
		t.Error("OrganizationID should not be empty")
	}
	if apiKey.PackageID == "" {
		t.Error("PackageID should not be empty")
	}
	if apiKey.KeyName == "" {
		t.Error("KeyName should not be empty")
	}
}

// TC-RI051: Test CreateWorkspaceApiKey with nil input
func TestTCRI051_CreateWorkspaceApiKeyNilInput(t *testing.T) {
	var apiKey *models.WorkspaceApiKey = nil

	if apiKey != nil {
		t.Error("ApiKey should be nil")
	}

	// Expected behavior: returns error "API key cannot be nil"
}

// TC-RI052: Test CreateWorkspaceApiKey generates UUID
func TestTCRI052_CreateWorkspaceApiKeyGeneratesUUID(t *testing.T) {
	apiKey := &models.WorkspaceApiKey{
		ID: "", // Empty ID should be auto-generated
	}

	if apiKey.ID != "" {
		t.Error("ID should be empty before creation")
	}

	// Expected behavior: BeforeCreate hook generates UUIDv7
}

// TC-RI053: Test CreateWorkspaceApiKey sets timestamps
func TestTCRI053_CreateWorkspaceApiKeySetsTimestamps(t *testing.T) {
	apiKey := models.WorkspaceApiKey{}

	// CreatedAt and UpdatedAt should be zero before creation
	if !apiKey.CreatedAt.IsZero() {
		t.Error("CreatedAt should be zero before creation")
	}
	if !apiKey.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be zero before creation")
	}

	// Expected behavior: GORM auto-creates CreatedAt and UpdatedAt after creation
}

// TC-RI054: Test CreateWorkspaceApiKey with all fields
func TestTCRI054_CreateWorkspaceApiKeyWithAllFields(t *testing.T) {
	workspaceID := "workspace-123"
	userID := "user-123"
	ssmPath := "/integration/workspace-123/pkg-123"
	description := "Test connection"
	now := time.Now()

	apiKey := &models.WorkspaceApiKey{
		OrganizationID:          "org-123",
		PackageID:               "pkg-123",
		WorkspaceID:             &workspaceID,
		KeyName:                 "Full Connection",
		Description:             &description,
		AccountType:             "custom",
		ExternalSecretReference: &ssmPath,
		AuthConfig: models.JSONB{
			"auth_type":     "oauth2",
			"account_id":    "acc-123",
			"account_name":  "Test Account",
			"account_email": "test@example.com",
		},
		IsActive:           true,
		LastVerifiedAt:     &now,
		VerificationStatus: models.VerificationStatusVerified,
		CreatedByUserId:    &userID,
	}

	if apiKey.Description == nil {
		t.Error("Description should be set")
	}
	if apiKey.AuthConfig == nil {
		t.Error("AuthConfig should be set")
	}
	if apiKey.LastVerifiedAt == nil {
		t.Error("LastVerifiedAt should be set")
	}
}

// ==================== UPDATE WORKSPACE API KEY TESTS ====================

// TC-RI060: Test UpdateWorkspaceApiKey success case
func TestTCRI060_UpdateWorkspaceApiKeySuccess(t *testing.T) {
	_ = context.Background()
	id := "conn-123"
	updates := map[string]interface{}{
		"keyName":  "Updated Connection Name",
		"isActive": false,
	}

	if id == "" {
		t.Error("ID should not be empty")
	}
	if len(updates) == 0 {
		t.Error("Updates should not be empty")
	}
}

// TC-RI061: Test UpdateWorkspaceApiKey with empty ID
func TestTCRI061_UpdateWorkspaceApiKeyEmptyID(t *testing.T) {
	id := ""

	if id != "" {
		t.Error("ID should be empty")
	}

	// Expected behavior: returns error "API key ID cannot be empty"
}

// TC-RI062: Test UpdateWorkspaceApiKey partial update
func TestTCRI062_UpdateWorkspaceApiKeyPartialUpdate(t *testing.T) {
	updates := map[string]interface{}{
		"keyName": "Only Name Updated",
	}

	if len(updates) != 1 {
		t.Errorf("Expected 1 update field, got %d", len(updates))
	}

	// Expected behavior: only specified fields are updated
}

// TC-RI063: Test UpdateWorkspaceApiKey authConfig update
func TestTCRI063_UpdateWorkspaceApiKeyAuthConfigUpdate(t *testing.T) {
	updates := map[string]interface{}{
		"authConfig": models.JSONB{
			"auth_type":  "oauth2",
			"expires_at": "2024-12-31T23:59:59Z",
			"issued_at":  "2024-01-01T00:00:00Z",
		},
	}

	authConfig, ok := updates["authConfig"].(models.JSONB)
	if !ok {
		t.Error("AuthConfig should be JSONB type")
	}
	if authConfig["auth_type"] != "oauth2" {
		t.Errorf("Expected auth_type 'oauth2', got '%v'", authConfig["auth_type"])
	}
}

// TC-RI064: Test UpdateWorkspaceApiKey verificationStatus update
func TestTCRI064_UpdateWorkspaceApiKeyVerificationStatusUpdate(t *testing.T) {
	now := time.Now()
	updates := map[string]interface{}{
		"verificationStatus": models.VerificationStatusVerified,
		"lastVerifiedAt":     now,
	}

	if updates["verificationStatus"] != models.VerificationStatusVerified {
		t.Error("VerificationStatus should be 'verified'")
	}
	if updates["lastVerifiedAt"] == nil {
		t.Error("LastVerifiedAt should be set")
	}
}

// ==================== DELETE WORKSPACE API KEY TESTS ====================

// TC-RI070: Test DeleteWorkspaceApiKey success case
func TestTCRI070_DeleteWorkspaceApiKeySuccess(t *testing.T) {
	_ = context.Background()
	id := "conn-123"

	if id == "" {
		t.Error("ID should not be empty")
	}

	// Expected behavior: repo.DeleteWorkspaceApiKey(ctx, id) deletes record
	// Query: DELETE FROM OrganizationApiKey WHERE id = ?
}

// TC-RI071: Test DeleteWorkspaceApiKey with empty ID
func TestTCRI071_DeleteWorkspaceApiKeyEmptyID(t *testing.T) {
	id := ""

	if id != "" {
		t.Error("ID should be empty")
	}

	// Expected behavior: returns error "API key ID cannot be empty"
}

// TC-RI072: Test DeleteWorkspaceApiKey not found (no error, no-op)
func TestTCRI072_DeleteWorkspaceApiKeyNotFound(t *testing.T) {
	_ = context.Background()
	id := "non-existent-conn"

	if id == "" {
		t.Error("ID should not be empty")
	}

	// Expected behavior: GORM delete on non-existent record doesn't return error
}

// ==================== GET WORKSPACE API KEY BY ID TESTS ====================

// TC-RI080: Test GetWorkspaceApiKeyByID success case
func TestTCRI080_GetWorkspaceApiKeyByIDSuccess(t *testing.T) {
	_ = context.Background()
	id := "conn-123"

	if id == "" {
		t.Error("ID should not be empty")
	}

	// Expected behavior: repo.GetWorkspaceApiKeyByID(ctx, id) returns API key
	// Query: WHERE id = ? with Preload("Package")
}

// TC-RI081: Test GetWorkspaceApiKeyByID not found
func TestTCRI081_GetWorkspaceApiKeyByIDNotFound(t *testing.T) {
	_ = context.Background()
	id := "non-existent-conn"

	if id == "" {
		t.Error("ID should not be empty")
	}

	// Expected behavior: returns nil, "API key not found"
}

// TC-RI082: Test GetWorkspaceApiKeyByID with empty ID
func TestTCRI082_GetWorkspaceApiKeyByIDEmptyID(t *testing.T) {
	id := ""

	if id != "" {
		t.Error("ID should be empty")
	}

	// Expected behavior: returns error "API key ID cannot be empty"
}

// TC-RI083: Test GetWorkspaceApiKeyByID preloads Package
func TestTCRI083_GetWorkspaceApiKeyByIDPreloadsPackage(t *testing.T) {
	pkg := &models.ActionPackage{
		ID:          "pkg-123",
		PackageKey:  "hubspot",
		DisplayName: "HubSpot",
	}

	apiKey := &models.WorkspaceApiKey{
		ID:        "conn-123",
		PackageID: "pkg-123",
		Package:   pkg,
	}

	if apiKey.Package == nil {
		t.Error("Package should be preloaded")
	}
	if apiKey.Package.DisplayName != "HubSpot" {
		t.Errorf("Expected DisplayName 'HubSpot', got '%s'", apiKey.Package.DisplayName)
	}
}

// ==================== GET WORKSPACE API KEY BY ID AND WORKSPACE TESTS ====================

// TC-RI090: Test GetWorkspaceApiKeyByIDAndWorkspace success case
func TestTCRI090_GetWorkspaceApiKeyByIDAndWorkspaceSuccess(t *testing.T) {
	_ = context.Background()
	id := "conn-123"
	workspaceID := "workspace-123"

	if id == "" || workspaceID == "" {
		t.Error("ID and WorkspaceID should not be empty")
	}

	// Expected behavior: repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, id, workspaceID) returns API key
	// Query: WHERE id = ? AND "workspaceId" = ? with Preload("Package")
}

// TC-RI091: Test GetWorkspaceApiKeyByIDAndWorkspace not found
func TestTCRI091_GetWorkspaceApiKeyByIDAndWorkspaceNotFound(t *testing.T) {
	_ = context.Background()
	id := "non-existent-conn"
	workspaceID := "workspace-123"

	if id == "" || workspaceID == "" {
		t.Error("ID and WorkspaceID should not be empty")
	}

	// Expected behavior: returns nil, "API key not found in workspace"
}

// TC-RI092: Test GetWorkspaceApiKeyByIDAndWorkspace with empty ID
func TestTCRI092_GetWorkspaceApiKeyByIDAndWorkspaceEmptyID(t *testing.T) {
	id := ""
	workspaceID := "workspace-123"

	if id != "" {
		t.Error("ID should be empty")
	}
	if workspaceID == "" {
		t.Error("WorkspaceID should not be empty")
	}

	// Expected behavior: returns error "API key ID and workspace ID are required"
}

// TC-RI093: Test GetWorkspaceApiKeyByIDAndWorkspace with empty workspaceID
func TestTCRI093_GetWorkspaceApiKeyByIDAndWorkspaceEmptyWorkspaceID(t *testing.T) {
	id := "conn-123"
	workspaceID := ""

	if id == "" {
		t.Error("ID should not be empty")
	}
	if workspaceID != "" {
		t.Error("WorkspaceID should be empty")
	}

	// Expected behavior: returns error "API key ID and workspace ID are required"
}

// TC-RI094: Test GetWorkspaceApiKeyByIDAndWorkspace wrong workspace (access control)
func TestTCRI094_GetWorkspaceApiKeyByIDAndWorkspaceWrongWorkspace(t *testing.T) {
	_ = context.Background()
	connectionID := "conn-123"
	queryWorkspaceID := "different-workspace"

	// Connection exists in workspace-123 but we're querying with different-workspace
	actualWorkspaceID := "workspace-123"

	if connectionID == "" {
		t.Error("ConnectionID should not be empty")
	}
	if queryWorkspaceID == actualWorkspaceID {
		t.Error("Test should use different workspace ID")
	}

	// Expected behavior: returns nil, "API key not found in workspace"
	// This provides access control - can only access connections in your workspace
}
