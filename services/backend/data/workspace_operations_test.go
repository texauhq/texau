package data

import (
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_WorkspaceOperations runs all workspace-related data validation tests
// Usage: go test -v -run TestAll_WorkspaceOperations
func TestAll_WorkspaceOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		{"TC-021: Workspace Model Structure", TestTC021_WorkspaceModelStructure},
		{"TC-022: Workspace Required Fields", TestTC022_WorkspaceRequiredFields},
		{"TC-023: Workspace Optional Fields", TestTC023_WorkspaceOptionalFields},
		{"TC-024: Workspace Settings JSONB", TestTC024_WorkspaceSettingsJSONB},
		{"TC-025: Workspace IsActive Flag", TestTC025_WorkspaceIsActiveFlag},
		{"TC-026: Workspace Soft Delete", TestTC026_WorkspaceSoftDelete},
		{"TC-027: Workspace Table Name", TestTC027_WorkspaceTableName},
		{"TC-028: Workspace Timestamps", TestTC028_WorkspaceTimestamps},
		{"TC-029: Workspace Member Model Structure", TestTC029_WorkspaceMemberModelStructure},
		{"TC-030: Workspace Member Roles", TestTC030_WorkspaceMemberRoles},
		{"TC-031: Workspace Member Timestamps", TestTC031_WorkspaceMemberTimestamps},
		{"TC-032: Workspace Member Soft Delete", TestTC032_WorkspaceMemberSoftDelete},
		{"TC-033: Workspace Invite Model Structure", TestTC033_WorkspaceInviteModelStructure},
		{"TC-034: Workspace Invite Roles", TestTC034_WorkspaceInviteRoles},
		{"TC-035: Workspace Invite Expiry", TestTC035_WorkspaceInviteExpiry},
		{"TC-036: Workspace Invite Acceptance", TestTC036_WorkspaceInviteAcceptance},
		{"TC-037: Workspace Owner Relationship", TestTC037_WorkspaceOwnerRelationship},
		{"TC-038: Workspace Organization Relationship", TestTC038_WorkspaceOrganizationRelationship},
		{"TC-039: Workspace Description", TestTC039_WorkspaceDescription},
		{"TC-040: Workspace Member Table Name", TestTC040_WorkspaceMemberTableName},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// TC-021: Test Workspace model structure
func TestTC021_WorkspaceModelStructure(t *testing.T) {
	workspace := models.Workspace{
		ID:       "workspace-123",
		Name:     "Test Workspace",
		OrgID:    "org-123",
		UserID:   "user-123",
		IsActive: true,
	}

	if workspace.ID != "workspace-123" {
		t.Errorf("Expected ID 'workspace-123', got '%s'", workspace.ID)
	}
	if workspace.Name != "Test Workspace" {
		t.Errorf("Expected Name 'Test Workspace', got '%s'", workspace.Name)
	}
	if workspace.OrgID != "org-123" {
		t.Errorf("Expected OrgID 'org-123', got '%s'", workspace.OrgID)
	}
	if workspace.UserID != "user-123" {
		t.Errorf("Expected UserID 'user-123', got '%s'", workspace.UserID)
	}
	if !workspace.IsActive {
		t.Error("Expected IsActive to be true")
	}
}

// TC-022: Test Workspace required fields
func TestTC022_WorkspaceRequiredFields(t *testing.T) {
	workspace := models.Workspace{
		Name:   "Required Workspace",
		OrgID:  "org-123",
		UserID: "user-123",
	}

	if workspace.Name == "" {
		t.Error("Name should be required and not empty")
	}
	if workspace.OrgID == "" {
		t.Error("OrgID should be required and not empty")
	}
	if workspace.UserID == "" {
		t.Error("UserID should be required and not empty")
	}
}

// TC-023: Test Workspace optional fields
func TestTC023_WorkspaceOptionalFields(t *testing.T) {
	description := "This is a test workspace"

	workspace := models.Workspace{
		Name:        "Test Workspace",
		OrgID:       "org-123",
		UserID:      "user-123",
		Description: &description,
	}

	if workspace.Description == nil {
		t.Error("Description should be settable")
	}
	if *workspace.Description != description {
		t.Errorf("Expected Description '%s', got '%s'", description, *workspace.Description)
	}
}

// TC-024: Test Workspace settings JSONB
func TestTC024_WorkspaceSettingsJSONB(t *testing.T) {
	settings := map[string]interface{}{
		"defaultView":  "table",
		"showArchived": false,
		"timezone":     "UTC",
	}

	workspace := models.Workspace{
		Name:     "Settings Workspace",
		OrgID:    "org-123",
		UserID:   "user-123",
		Settings: settings,
	}

	if workspace.Settings == nil {
		t.Error("Settings should be settable")
	}

	if workspace.Settings["defaultView"] != "table" {
		t.Error("Settings should contain defaultView value")
	}
}

// TC-025: Test Workspace IsActive flag
func TestTC025_WorkspaceIsActiveFlag(t *testing.T) {
	// Active workspace
	activeWorkspace := models.Workspace{
		Name:     "Active Workspace",
		OrgID:    "org-123",
		UserID:   "user-123",
		IsActive: true,
	}

	if !activeWorkspace.IsActive {
		t.Error("Active workspace should have IsActive set to true")
	}

	// Inactive workspace
	inactiveWorkspace := models.Workspace{
		Name:     "Inactive Workspace",
		OrgID:    "org-123",
		UserID:   "user-123",
		IsActive: false,
	}

	if inactiveWorkspace.IsActive {
		t.Error("Inactive workspace should have IsActive set to false")
	}
}

// TC-026: Test Workspace soft delete
func TestTC026_WorkspaceSoftDelete(t *testing.T) {
	now := time.Now()

	workspace := models.Workspace{
		Name:      "Deleted Workspace",
		OrgID:     "org-123",
		UserID:    "user-123",
		DeletedAt: &now,
	}

	if workspace.DeletedAt == nil {
		t.Error("DeletedAt should be settable for soft delete")
	}
	if workspace.DeletedAt.IsZero() {
		t.Error("DeletedAt should have a valid timestamp")
	}
}

// TC-027: Test Workspace table name
func TestTC027_WorkspaceTableName(t *testing.T) {
	workspace := models.Workspace{}
	tableName := workspace.TableName()

	if tableName != "Workspace" {
		t.Errorf("Expected table name 'Workspace', got '%s'", tableName)
	}
}

// TC-028: Test Workspace timestamps
func TestTC028_WorkspaceTimestamps(t *testing.T) {
	now := time.Now()

	workspace := models.Workspace{
		Name:      "Timestamped Workspace",
		OrgID:     "org-123",
		UserID:    "user-123",
		CreatedAt: now,
		UpdatedAt: now,
	}

	if workspace.CreatedAt.IsZero() {
		t.Error("CreatedAt should be set")
	}
	if workspace.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be set")
	}
	if !workspace.CreatedAt.Equal(workspace.UpdatedAt) {
		t.Error("CreatedAt and UpdatedAt should be equal for new workspace")
	}
}

// TC-029: Test WorkspaceMember model structure
func TestTC029_WorkspaceMemberModelStructure(t *testing.T) {
	member := models.WorkspaceMember{
		WorkspaceID: "workspace-123",
		UserID:      "user-456",
		Role:        models.WorkspaceRoleEditor,
	}

	if member.WorkspaceID != "workspace-123" {
		t.Errorf("Expected WorkspaceID 'workspace-123', got '%s'", member.WorkspaceID)
	}
	if member.UserID != "user-456" {
		t.Errorf("Expected UserID 'user-456', got '%s'", member.UserID)
	}
	if member.Role != models.WorkspaceRoleEditor {
		t.Errorf("Expected Role 'editor', got '%s'", member.Role)
	}
}

// TC-030: Test WorkspaceMember roles
func TestTC030_WorkspaceMemberRoles(t *testing.T) {
	roles := []models.WorkspaceRole{
		models.WorkspaceRoleOwner,
		models.WorkspaceRoleAdmin,
		models.WorkspaceRoleEditor,
		models.WorkspaceRoleViewer,
	}

	for _, role := range roles {
		member := models.WorkspaceMember{
			WorkspaceID: "workspace-123",
			UserID:      "user-456",
			Role:        role,
		}

		if member.Role != role {
			t.Errorf("Expected role '%s', got '%s'", role, member.Role)
		}
	}
}

// TC-031: Test WorkspaceMember timestamps
func TestTC031_WorkspaceMemberTimestamps(t *testing.T) {
	now := time.Now()
	member := models.WorkspaceMember{
		WorkspaceID: "workspace-123",
		UserID:      "user-456",
		Role:        models.WorkspaceRoleEditor,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if member.CreatedAt.IsZero() {
		t.Error("CreatedAt should be set")
	}

	if member.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be set")
	}

	if !member.CreatedAt.Equal(member.UpdatedAt) {
		t.Error("CreatedAt and UpdatedAt should be equal for new member")
	}
}

// TC-032: Test WorkspaceMember soft delete
func TestTC032_WorkspaceMemberSoftDelete(t *testing.T) {
	member := models.WorkspaceMember{
		WorkspaceID: "workspace-123",
		UserID:      "user-456",
		Role:        models.WorkspaceRoleEditor,
	}

	// Test that DeletedAt field exists and can be used for soft delete
	if member.DeletedAt.Valid {
		t.Error("New member should not have DeletedAt set")
	}

	// Verify the field type is gorm.DeletedAt
	// This test just ensures the field exists and is of the correct type
}

// TC-033: Test WorkspaceInvite model structure
func TestTC033_WorkspaceInviteModelStructure(t *testing.T) {
	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	invite := models.WorkspaceInvite{
		ID:            "invite-123",
		WorkspaceID:   "workspace-123",
		Email:         "invitee@example.com",
		InviterUserID: "user-123",
		Role:          models.WorkspaceRoleEditor,
		ExpiresAt:     expiresAt,
	}

	if invite.ID != "invite-123" {
		t.Errorf("Expected ID 'invite-123', got '%s'", invite.ID)
	}
	if invite.WorkspaceID != "workspace-123" {
		t.Errorf("Expected WorkspaceID 'workspace-123', got '%s'", invite.WorkspaceID)
	}
	if invite.Email != "invitee@example.com" {
		t.Errorf("Expected Email 'invitee@example.com', got '%s'", invite.Email)
	}
	if invite.InviterUserID != "user-123" {
		t.Errorf("Expected InviterUserID 'user-123', got '%s'", invite.InviterUserID)
	}
	if invite.Role != models.WorkspaceRoleEditor {
		t.Errorf("Expected Role 'editor', got '%s'", invite.Role)
	}
}

// TC-034: Test WorkspaceInvite roles
func TestTC034_WorkspaceInviteRoles(t *testing.T) {
	roles := []models.WorkspaceRole{
		models.WorkspaceRoleOwner,
		models.WorkspaceRoleAdmin,
		models.WorkspaceRoleEditor,
		models.WorkspaceRoleViewer,
	}

	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	for _, role := range roles {
		invite := models.WorkspaceInvite{
			WorkspaceID:   "workspace-123",
			Email:         "invitee@example.com",
			InviterUserID: "user-123",
			Role:          role,
			ExpiresAt:     expiresAt,
		}

		if invite.Role != role {
			t.Errorf("Expected role '%s', got '%s'", role, invite.Role)
		}
	}
}

// TC-035: Test WorkspaceInvite expiry
func TestTC035_WorkspaceInviteExpiry(t *testing.T) {
	expiryTime := time.Now().Add(7 * 24 * time.Hour) // 7 days

	invite := models.WorkspaceInvite{
		WorkspaceID:   "workspace-123",
		Email:         "invitee@example.com",
		InviterUserID: "user-123",
		Role:          models.WorkspaceRoleEditor,
		ExpiresAt:     expiryTime,
	}

	if invite.ExpiresAt.IsZero() {
		t.Error("ExpiresAt should be set")
	}
	if invite.ExpiresAt.Before(time.Now()) {
		t.Error("ExpiresAt should be in the future for new invite")
	}
}

// TC-036: Test WorkspaceInvite acceptance
func TestTC036_WorkspaceInviteAcceptance(t *testing.T) {
	expiresAt := time.Now().Add(7 * 24 * time.Hour)

	// Pending invite
	pendingInvite := models.WorkspaceInvite{
		WorkspaceID:   "workspace-123",
		Email:         "pending@example.com",
		InviterUserID: "user-123",
		Role:          models.WorkspaceRoleEditor,
		ExpiresAt:     expiresAt,
		AcceptedAt:    nil,
	}

	if pendingInvite.AcceptedAt != nil {
		t.Error("Pending invite should have nil AcceptedAt")
	}

	// Accepted invite
	acceptedTime := time.Now()
	acceptedInvite := models.WorkspaceInvite{
		WorkspaceID:   "workspace-123",
		Email:         "accepted@example.com",
		InviterUserID: "user-123",
		Role:          models.WorkspaceRoleEditor,
		ExpiresAt:     expiresAt,
		AcceptedAt:    &acceptedTime,
	}

	if acceptedInvite.AcceptedAt == nil {
		t.Error("Accepted invite should have non-nil AcceptedAt")
	}
}

// TC-037: Test Workspace owner relationship
func TestTC037_WorkspaceOwnerRelationship(t *testing.T) {
	userID := "user-123"

	workspace := models.Workspace{
		Name:   "Owner's Workspace",
		OrgID:  "org-123",
		UserID: userID,
	}

	if workspace.UserID != userID {
		t.Errorf("Expected workspace owner UserID '%s', got '%s'", userID, workspace.UserID)
	}
}

// TC-038: Test Workspace organization relationship
func TestTC038_WorkspaceOrganizationRelationship(t *testing.T) {
	orgID := "org-123"

	workspace := models.Workspace{
		Name:   "Org Workspace",
		OrgID:  orgID,
		UserID: "user-123",
	}

	if workspace.OrgID != orgID {
		t.Errorf("Expected workspace OrgID '%s', got '%s'", orgID, workspace.OrgID)
	}
}

// TC-039: Test Workspace description handling
func TestTC039_WorkspaceDescription(t *testing.T) {
	// Workspace without description
	workspaceNoDesc := models.Workspace{
		Name:   "No Description Workspace",
		OrgID:  "org-123",
		UserID: "user-123",
	}

	if workspaceNoDesc.Description != nil {
		t.Error("Workspace without description should have nil Description")
	}

	// Workspace with description
	desc := "A detailed description of this workspace"
	workspaceWithDesc := models.Workspace{
		Name:        "With Description Workspace",
		OrgID:       "org-123",
		UserID:      "user-123",
		Description: &desc,
	}

	if workspaceWithDesc.Description == nil {
		t.Error("Workspace with description should have non-nil Description")
	}
	if *workspaceWithDesc.Description != desc {
		t.Errorf("Expected description '%s', got '%s'", desc, *workspaceWithDesc.Description)
	}
}

// TC-040: Test WorkspaceMember table name
func TestTC040_WorkspaceMemberTableName(t *testing.T) {
	member := models.WorkspaceMember{}
	tableName := member.TableName()

	if tableName != "WorkspaceMember" {
		t.Errorf("Expected table name 'WorkspaceMember', got '%s'", tableName)
	}
}
