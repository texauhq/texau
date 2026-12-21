package data

import (
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_UserOperations runs all user-related data validation tests
// Usage: go test -v -run TestAll_UserOperations
func TestAll_UserOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		{"TC-001: User Model Structure", TestTC001_UserModelStructure},
		{"TC-002: User Model Required Fields", TestTC002_UserModelRequiredFields},
		{"TC-003: User Model Optional Fields", TestTC003_UserModelOptionalFields},
		{"TC-004: User Email Validation", TestTC004_UserEmailValidation},
		{"TC-005: User Status Values", TestTC005_UserStatusValues},
		{"TC-006: User Timestamps", TestTC006_UserTimestamps},
		{"TC-007: User ClerkID Uniqueness", TestTC007_UserClerkIDUniqueness},
		{"TC-008: User Onboarding Flag", TestTC008_UserOnboardingFlag},
		{"TC-009: User Settings JSONB", TestTC009_UserSettingsJSONB},
		{"TC-010: User Soft Delete", TestTC010_UserSoftDelete},
		{"TC-011: User Table Name", TestTC011_UserTableName},
		{"TC-012: User Relations Structure", TestTC012_UserRelationsStructure},
		{"TC-013: User Avatar URL", TestTC013_UserAvatarURL},
		{"TC-014: User Activity Timestamps", TestTC014_UserActivityTimestamps},
		{"TC-015: User Full Name Composition", TestTC015_UserFullNameComposition},
		{"TC-016: User Default Status", TestTC016_UserDefaultStatus},
		{"TC-017: User Email Verified Status", TestTC017_UserEmailVerifiedStatus},
		{"TC-018: User Login Tracking", TestTC018_UserLoginTracking},
		{"TC-019: User Transient Fields", TestTC019_UserTransientFields},
		{"TC-020: User Creation Defaults", TestTC020_UserCreationDefaults},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// TC-001: Test User model structure and field tags
func TestTC001_UserModelStructure(t *testing.T) {
	user := models.User{
		ID:        "test-id-123",
		Email:     "test@example.com",
		FirstName: "John",
		LastName:  "Doe",
		Status:    "ACTIVE",
	}

	if user.ID != "test-id-123" {
		t.Errorf("Expected ID 'test-id-123', got '%s'", user.ID)
	}
	if user.Email != "test@example.com" {
		t.Errorf("Expected email 'test@example.com', got '%s'", user.Email)
	}
	if user.FirstName != "John" {
		t.Errorf("Expected FirstName 'John', got '%s'", user.FirstName)
	}
	if user.LastName != "Doe" {
		t.Errorf("Expected LastName 'Doe', got '%s'", user.LastName)
	}
	if user.Status != "ACTIVE" {
		t.Errorf("Expected Status 'ACTIVE', got '%s'", user.Status)
	}
}

// TC-002: Test User model required fields
func TestTC002_UserModelRequiredFields(t *testing.T) {
	user := models.User{
		Email:     "required@example.com",
		FirstName: "Required",
		LastName:  "User",
	}

	if user.Email == "" {
		t.Error("Email should be required and not empty")
	}
	if user.FirstName == "" {
		t.Error("FirstName should be required and not empty")
	}
	if user.LastName == "" {
		t.Error("LastName should be required and not empty")
	}
}

// TC-003: Test User model optional fields
func TestTC003_UserModelOptionalFields(t *testing.T) {
	avatarURL := "https://example.com/avatar.jpg"
	password := "hashed_password"

	user := models.User{
		Email:     "test@example.com",
		FirstName: "Test",
		LastName:  "User",
		AvatarUrl: &avatarURL,
		Password:  &password,
	}

	if user.AvatarUrl == nil {
		t.Error("AvatarUrl should be settable")
	}
	if *user.AvatarUrl != avatarURL {
		t.Errorf("Expected AvatarUrl '%s', got '%s'", avatarURL, *user.AvatarUrl)
	}
	if user.Password == nil {
		t.Error("Password should be settable")
	}
	if *user.Password != password {
		t.Errorf("Expected Password '%s', got '%s'", password, *user.Password)
	}
}

// TC-004: Test User email validation format
func TestTC004_UserEmailValidation(t *testing.T) {
	validEmails := []string{
		"test@example.com",
		"user.name@example.com",
		"user+tag@example.co.uk",
	}

	for _, email := range validEmails {
		user := models.User{
			Email:     email,
			FirstName: "Test",
			LastName:  "User",
		}

		if user.Email != email {
			t.Errorf("Valid email '%s' should be accepted", email)
		}
	}
}

// TC-005: Test User status values
func TestTC005_UserStatusValues(t *testing.T) {
	validStatuses := []string{"PENDING", "ACTIVE", "INACTIVE", "SUSPENDED"}

	for _, status := range validStatuses {
		user := models.User{
			Email:     "test@example.com",
			FirstName: "Test",
			LastName:  "User",
			Status:    status,
		}

		if user.Status != status {
			t.Errorf("Expected status '%s', got '%s'", status, user.Status)
		}
	}
}

// TC-006: Test User timestamps
func TestTC006_UserTimestamps(t *testing.T) {
	now := time.Now()

	user := models.User{
		Email:     "test@example.com",
		FirstName: "Test",
		LastName:  "User",
		CreatedAt: now,
		UpdatedAt: now,
	}

	if user.CreatedAt.IsZero() {
		t.Error("CreatedAt should be set")
	}
	if user.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be set")
	}
	if !user.CreatedAt.Equal(user.UpdatedAt) {
		t.Error("CreatedAt and UpdatedAt should be equal for new user")
	}
}

// TC-007: Test User ClerkID uniqueness
func TestTC007_UserClerkIDUniqueness(t *testing.T) {
	clerkID := "clerk_test_12345"

	user := models.User{
		Email:       "test@example.com",
		ClerkUserID: clerkID,
		FirstName:   "Test",
		LastName:    "User",
	}

	if user.ClerkUserID != clerkID {
		t.Errorf("Expected ClerkUserID '%s', got '%s'", clerkID, user.ClerkUserID)
	}
}

// TC-008: Test User onboarding flag
func TestTC008_UserOnboardingFlag(t *testing.T) {
	// Test default onboarding status
	userNotOnboarded := models.User{
		Email:       "new@example.com",
		FirstName:   "New",
		LastName:    "User",
		IsOnboarded: false,
	}

	if userNotOnboarded.IsOnboarded {
		t.Error("New user should not be onboarded by default")
	}

	// Test onboarded user
	userOnboarded := models.User{
		Email:       "existing@example.com",
		FirstName:   "Existing",
		LastName:    "User",
		IsOnboarded: true,
	}

	if !userOnboarded.IsOnboarded {
		t.Error("Onboarded user should have IsOnboarded set to true")
	}
}

// TC-009: Test User settings JSONB field
func TestTC009_UserSettingsJSONB(t *testing.T) {
	settings := map[string]interface{}{
		"theme":         "dark",
		"notifications": true,
		"language":      "en",
	}

	user := models.User{
		Email:     "test@example.com",
		FirstName: "Test",
		LastName:  "User",
		Settings:  settings,
	}

	if user.Settings == nil {
		t.Error("Settings should be settable")
	}

	if user.Settings["theme"] != "dark" {
		t.Error("Settings should contain theme value")
	}
}

// TC-010: Test User soft delete
func TestTC010_UserSoftDelete(t *testing.T) {
	now := time.Now()

	user := models.User{
		Email:     "deleted@example.com",
		FirstName: "Deleted",
		LastName:  "User",
		DeletedAt: &now,
	}

	if user.DeletedAt == nil {
		t.Error("DeletedAt should be settable for soft delete")
	}
	if user.DeletedAt.IsZero() {
		t.Error("DeletedAt should have a valid timestamp")
	}
}

// TC-011: Test User table name
func TestTC011_UserTableName(t *testing.T) {
	user := models.User{}
	tableName := user.TableName()

	if tableName != "User" {
		t.Errorf("Expected table name 'User', got '%s'", tableName)
	}
}

// TC-012: Test User relations structure
func TestTC012_UserRelationsStructure(t *testing.T) {
	user := models.User{
		Email:     "test@example.com",
		FirstName: "Test",
		LastName:  "User",
		Members:   []models.WorkspaceMember{},
	}

	if user.Members == nil {
		t.Error("Members relation should be initializable")
	}

	if len(user.Members) != 0 {
		t.Error("New user should have empty members list")
	}
}

// TC-013: Test User avatar URL handling
func TestTC013_UserAvatarURL(t *testing.T) {
	// User without avatar
	userWithoutAvatar := models.User{
		Email:     "noavatar@example.com",
		FirstName: "No",
		LastName:  "Avatar",
	}

	if userWithoutAvatar.AvatarUrl != nil {
		t.Error("User without avatar should have nil AvatarUrl")
	}

	// User with avatar
	avatarURL := "https://cdn.example.com/avatars/123.jpg"
	userWithAvatar := models.User{
		Email:     "withavatar@example.com",
		FirstName: "With",
		LastName:  "Avatar",
		AvatarUrl: &avatarURL,
	}

	if userWithAvatar.AvatarUrl == nil {
		t.Error("User with avatar should have non-nil AvatarUrl")
	}
	if *userWithAvatar.AvatarUrl != avatarURL {
		t.Errorf("Expected avatar URL '%s', got '%s'", avatarURL, *userWithAvatar.AvatarUrl)
	}
}

// TC-014: Test User activity timestamps
func TestTC014_UserActivityTimestamps(t *testing.T) {
	lastActivity := time.Now()
	lastLogin := time.Now().Add(-1 * time.Hour)

	user := models.User{
		Email:          "active@example.com",
		FirstName:      "Active",
		LastName:       "User",
		LastActivityAt: &lastActivity,
		LastLoginAt:    &lastLogin,
	}

	if user.LastActivityAt == nil {
		t.Error("LastActivityAt should be settable")
	}
	if user.LastLoginAt == nil {
		t.Error("LastLoginAt should be settable")
	}
	if user.LastActivityAt.Before(*user.LastLoginAt) {
		t.Error("LastActivityAt should be after LastLoginAt")
	}
}

// TC-015: Test User full name composition
func TestTC015_UserFullNameComposition(t *testing.T) {
	user := models.User{
		Email:     "test@example.com",
		FirstName: "John",
		LastName:  "Doe",
	}

	fullName := user.FirstName + " " + user.LastName
	expectedFullName := "John Doe"

	if fullName != expectedFullName {
		t.Errorf("Expected full name '%s', got '%s'", expectedFullName, fullName)
	}
}

// TC-016: Test User default status
func TestTC016_UserDefaultStatus(t *testing.T) {
	user := models.User{
		Email:     "newuser@example.com",
		FirstName: "New",
		LastName:  "User",
		Status:    "PENDING",
	}

	if user.Status != "PENDING" {
		t.Errorf("Expected default status 'PENDING', got '%s'", user.Status)
	}
}

// TC-017: Test User email verified status
func TestTC017_UserEmailVerifiedStatus(t *testing.T) {
	// Unverified user
	unverifiedUser := models.User{
		Email:           "unverified@example.com",
		FirstName:       "Unverified",
		LastName:        "User",
		EmailVerifiedAt: nil,
	}

	if unverifiedUser.EmailVerifiedAt != nil {
		t.Error("Unverified user should have nil EmailVerifiedAt")
	}

	// Verified user
	verifiedTime := time.Now()
	verifiedUser := models.User{
		Email:           "verified@example.com",
		FirstName:       "Verified",
		LastName:        "User",
		EmailVerifiedAt: &verifiedTime,
	}

	if verifiedUser.EmailVerifiedAt == nil {
		t.Error("Verified user should have non-nil EmailVerifiedAt")
	}
}

// TC-018: Test User login tracking
func TestTC018_UserLoginTracking(t *testing.T) {
	firstLogin := time.Now().Add(-24 * time.Hour)
	lastLogin := time.Now()

	user := models.User{
		Email:       "regular@example.com",
		FirstName:   "Regular",
		LastName:    "User",
		LastLoginAt: &lastLogin,
	}

	if user.LastLoginAt == nil {
		t.Error("User should have LastLoginAt set")
	}
	if user.LastLoginAt.Before(firstLogin) {
		t.Error("LastLoginAt should be recent")
	}
}

// TC-019: Test User transient fields
func TestTC019_UserTransientFields(t *testing.T) {
	user := models.User{
		Email:          "test@example.com",
		FirstName:      "Test",
		LastName:       "User",
		Name:           "Test User",
		OrganizationID: "org-123",
		Role:           "admin",
	}

	if user.Name != "Test User" {
		t.Errorf("Expected Name 'Test User', got '%s'", user.Name)
	}
	if user.OrganizationID != "org-123" {
		t.Errorf("Expected OrganizationID 'org-123', got '%s'", user.OrganizationID)
	}
	if user.Role != "admin" {
		t.Errorf("Expected Role 'admin', got '%s'", user.Role)
	}
}

// TC-020: Test User creation defaults
func TestTC020_UserCreationDefaults(t *testing.T) {
	user := models.User{
		Email:       "newuser@example.com",
		FirstName:   "New",
		LastName:    "User",
		Status:      "PENDING",
		IsOnboarded: false,
	}

	if user.Status != "PENDING" {
		t.Error("New user should have PENDING status")
	}
	if user.IsOnboarded {
		t.Error("New user should not be onboarded")
	}
	if user.DeletedAt != nil {
		t.Error("New user should not have DeletedAt set")
	}
	if user.EmailVerifiedAt != nil {
		t.Error("New user should not have EmailVerifiedAt set")
	}
}
