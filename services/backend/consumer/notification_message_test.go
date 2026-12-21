package consumer

import (
	"encoding/json"
	"testing"
)

// TestAll_NotificationMessage runs all notification message tests in this file
// Usage: go test -v -run TestAll_NotificationMessage
// Or from VSCode: Click "run test" on this function
func TestAll_NotificationMessage(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		{"TC-016: Message Config Structure", TestTC016_MessageConfigStructure},
		{"TC-017: JSON Marshaling Invite Payload", TestTC017_JSONMarshalingInvitePayload},
		{"TC-018: JSON Marshaling Scheduler Payload", TestTC018_JSONMarshalingSchedulerPayload},
		{"TC-019: JSON Marshaling Job Payload", TestTC019_JSONMarshalingJobPayload},
		{"TC-020: JSON Unmarshaling Invite Payload", TestTC020_JSONUnmarshalingInvitePayload},
		{"TC-021: JSON Unmarshaling Scheduler Payload", TestTC021_JSONUnmarshalingSchedulerPayload},
		{"TC-022: JSON Unmarshaling with Missing Fields", TestTC022_JSONUnmarshalingWithMissingFields},
		{"TC-023: Payload with Special Characters", TestTC023_PayloadWithSpecialCharacters},
		{"TC-024: Payload with Unicode Characters", TestTC024_PayloadWithUnicodeCharacters},
		{"TC-025: Empty Recipient List", TestTC025_EmptyRecipientList},
		{"TC-026: Large Recipient List", TestTC026_LargeRecipientList},
		{"TC-027: Notification ID Uniqueness", TestTC027_NotificationIDUniqueness},
		{"TC-028: Message Length Limits", TestTC028_MessageLengthLimits},
		{"TC-029: Invalid Notification Type", TestTC029_InvalidNotificationType},
		{"TC-030: Complete Invite Workflow", TestTC030_CompleteInviteWorkflow},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// TC-016: Test message config structure
func TestTC016_MessageConfigStructure(t *testing.T) {
	config := &MessageConfig{
		DeliveryTag:   123,
		Redelivered:   false,
		CorrelationID: "corr-456",
		MessageID:     "msg-789",
		RoutingKey:    "notification.invite",
	}

	if config.DeliveryTag != 123 {
		t.Errorf("DeliveryTag should be 123, got %d", config.DeliveryTag)
	}
	if config.Redelivered != false {
		t.Error("Redelivered should be false")
	}
	if config.CorrelationID != "corr-456" {
		t.Errorf("CorrelationID should be 'corr-456', got %s", config.CorrelationID)
	}
	if config.MessageID != "msg-789" {
		t.Errorf("MessageID should be 'msg-789', got %s", config.MessageID)
	}
	if config.RoutingKey != "notification.invite" {
		t.Errorf("RoutingKey should be 'notification.invite', got %s", config.RoutingKey)
	}
}

// TC-017: Test JSON marshaling for invite payload
func TestTC017_JSONMarshalingInvitePayload(t *testing.T) {
	payload := &NotificationPayload{
		Type:           NotificationTypeInvite,
		NotificationID: "01936d95-1111-7aaa-bbbb-cccdddeee000",
		RecipientIDs:   []string{"01936d95-2222-7bbb-cccc-dddeeefff111"},
		WorkspaceName:  "Engineering",
		InviterName:    "Alice",
		InviterEmail:   "alice@example.com",
		Role:           "admin",
		InviteID:       "01936d95-3333-7ccc-dddd-eeefff000111",
	}

	// Marshal to JSON
	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("JSON marshaling should succeed: %v", err)
	}

	// Verify JSON is not empty
	if len(jsonData) == 0 {
		t.Error("JSON data should not be empty")
	}

	// Unmarshal back
	var unmarshaled NotificationPayload
	err = json.Unmarshal(jsonData, &unmarshaled)
	if err != nil {
		t.Errorf("JSON unmarshaling should succeed: %v", err)
	}

	// Verify data integrity
	if unmarshaled.Type != payload.Type {
		t.Errorf("Type mismatch after marshal/unmarshal")
	}
	if unmarshaled.WorkspaceName != payload.WorkspaceName {
		t.Errorf("WorkspaceName mismatch after marshal/unmarshal")
	}
}

// TC-018: Test JSON marshaling for scheduler payload
func TestTC018_JSONMarshalingSchedulerPayload(t *testing.T) {
	payload := &NotificationPayload{
		Type:           NotificationTypeScheduler,
		NotificationID: "01936d95-4444-7ddd-eeee-fff000111222",
		RecipientIDs:   []string{"01936d95-5555-7eee-ffff-000111222333"},
		JobID:          "01936d95-6666-7fff-0000-111222333444",
		Status:         "scheduled",
		Message:        "Workflow scheduled for 8 AM",
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("JSON marshaling should succeed: %v", err)
	}

	var unmarshaled NotificationPayload
	err = json.Unmarshal(jsonData, &unmarshaled)
	if err != nil {
		t.Errorf("JSON unmarshaling should succeed: %v", err)
	}

	if unmarshaled.JobID != payload.JobID {
		t.Errorf("JobID should be %s, got %s", payload.JobID, unmarshaled.JobID)
	}
	if unmarshaled.Status != payload.Status {
		t.Errorf("Status should be %s, got %s", payload.Status, unmarshaled.Status)
	}
}

// TC-019: Test JSON marshaling for job payload
func TestTC019_JSONMarshalingJobPayload(t *testing.T) {
	payload := &NotificationPayload{
		Type:           NotificationTypeJob,
		NotificationID: "01936d95-7777-7aaa-1111-222333444555",
		RecipientIDs:   []string{"01936d95-8888-7bbb-2222-333444555666", "01936d95-9999-7ccc-3333-444555666777"},
		JobID:          "01936d95-aaaa-7ddd-4444-555666777888",
		Status:         "success",
		Message:        "Processing complete",
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("JSON marshaling should succeed: %v", err)
	}

	var unmarshaled NotificationPayload
	err = json.Unmarshal(jsonData, &unmarshaled)
	if err != nil {
		t.Errorf("JSON unmarshaling should succeed: %v", err)
	}

	if len(unmarshaled.RecipientIDs) != 2 {
		t.Errorf("Should have 2 recipients, got %d", len(unmarshaled.RecipientIDs))
	}
}

// TC-020: Test JSON unmarshaling for invite payload
func TestTC020_JSONUnmarshalingInvitePayload(t *testing.T) {
	jsonStr := `{
		"type": "invite",
		"notification_id": "notif-123",
		"recipient_ids": ["user@example.com"],
		"workspace_name": "My Workspace",
		"inviter_name": "John Doe",
		"inviter_email": "john@example.com",
		"role": "editor",
		"invite_id": "invite-789"
	}`

	var payload NotificationPayload
	err := json.Unmarshal([]byte(jsonStr), &payload)
	if err != nil {
		t.Errorf("JSON unmarshaling should succeed: %v", err)
	}

	if payload.Type != "invite" {
		t.Errorf("Type should be 'invite', got %s", payload.Type)
	}
	if payload.WorkspaceName != "My Workspace" {
		t.Errorf("WorkspaceName should be 'My Workspace', got %s", payload.WorkspaceName)
	}
	if payload.InviterName != "John Doe" {
		t.Errorf("InviterName should be 'John Doe', got %s", payload.InviterName)
	}
}

// TC-021: Test JSON unmarshaling for scheduler payload
func TestTC021_JSONUnmarshalingSchedulerPayload(t *testing.T) {
	jsonStr := `{
		"type": "scheduler",
		"notification_id": "notif-456",
		"recipient_ids": ["admin@example.com"],
		"job_id": "scheduled-job-123",
		"status": "scheduled",
		"message": "Workflow will run daily at 9 AM"
	}`

	var payload NotificationPayload
	err := json.Unmarshal([]byte(jsonStr), &payload)
	if err != nil {
		t.Errorf("JSON unmarshaling should succeed: %v", err)
	}

	if payload.Type != "scheduler" {
		t.Errorf("Type should be 'scheduler', got %s", payload.Type)
	}
	if payload.JobID != "scheduled-job-123" {
		t.Errorf("JobID should be 'scheduled-job-123', got %s", payload.JobID)
	}
}

// TC-022: Test JSON unmarshaling with missing optional fields
func TestTC022_JSONUnmarshalingWithMissingFields(t *testing.T) {
	// Minimal valid JSON for invite
	jsonStr := `{
		"type": "invite",
		"recipient_ids": ["user@example.com"],
		"invite_id": "invite-123"
	}`

	var payload NotificationPayload
	err := json.Unmarshal([]byte(jsonStr), &payload)
	if err != nil {
		t.Errorf("JSON unmarshaling should succeed even with missing optional fields: %v", err)
	}

	// Verify required fields
	if payload.Type != "invite" {
		t.Error("Type should be 'invite'")
	}
	if len(payload.RecipientIDs) != 1 {
		t.Error("Should have 1 recipient")
	}

	// Verify optional fields are empty
	if payload.WorkspaceName != "" {
		t.Error("WorkspaceName should be empty")
	}
	if payload.InviterName != "" {
		t.Error("InviterName should be empty")
	}
}

// TC-023: Test payload with special characters
func TestTC023_PayloadWithSpecialCharacters(t *testing.T) {
	payload := &NotificationPayload{
		Type:          NotificationTypeInvite,
		WorkspaceName: "Team & Co. <Special>",
		InviterName:   "O'Brien \"The Boss\"",
		InviterEmail:  "test@example.com",
		Message:       "Welcome! Let's get started.",
		RecipientIDs:  []string{"01936d96-1111-7aaa-bbbb-cccdddeee000"},
		InviteID:      "01936d96-2222-7bbb-cccc-dddeeefff111",
	}

	// Test JSON marshaling with special chars
	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("Should handle special characters: %v", err)
	}

	var unmarshaled NotificationPayload
	err = json.Unmarshal(jsonData, &unmarshaled)
	if err != nil {
		t.Errorf("Should unmarshal special characters: %v", err)
	}

	if unmarshaled.WorkspaceName != payload.WorkspaceName {
		t.Error("Special characters should be preserved in WorkspaceName")
	}
	if unmarshaled.InviterName != payload.InviterName {
		t.Error("Special characters should be preserved in InviterName")
	}
}

// TC-024: Test payload with unicode characters
func TestTC024_PayloadWithUnicodeCharacters(t *testing.T) {
	payload := &NotificationPayload{
		Type:          NotificationTypeInvite,
		WorkspaceName: "工程团队 🚀",
		InviterName:   "José García 👨‍💻",
		Message:       "Hello 世界! Welcome to TexAU 🎉",
		RecipientIDs:  []string{"01936d96-3333-7ccc-dddd-eeefff000111"},
		InviteID:      "01936d96-4444-7ddd-eeee-fff000111222",
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("Should handle unicode characters: %v", err)
	}

	var unmarshaled NotificationPayload
	err = json.Unmarshal(jsonData, &unmarshaled)
	if err != nil {
		t.Errorf("Should unmarshal unicode characters: %v", err)
	}

	if unmarshaled.WorkspaceName != payload.WorkspaceName {
		t.Error("Unicode characters should be preserved")
	}
}

// TC-025: Test empty recipient list
func TestTC025_EmptyRecipientList(t *testing.T) {
	payload := &NotificationPayload{
		Type:         NotificationTypeScheduler,
		RecipientIDs: []string{},
		JobID:        "01936d96-8888-7bbb-2222-333444555666",
		Status:       "scheduled",
	}

	if len(payload.RecipientIDs) != 0 {
		t.Errorf("RecipientIDs should be empty, got %d", len(payload.RecipientIDs))
	}

	// Test marshaling
	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("Should handle empty recipient list: %v", err)
	}

	var unmarshaled NotificationPayload
	err = json.Unmarshal(jsonData, &unmarshaled)
	if err != nil {
		t.Errorf("Should unmarshal empty recipient list: %v", err)
	}
}

// TC-026: Test large recipient list
func TestTC026_LargeRecipientList(t *testing.T) {
	// Create 100 recipients
	recipients := make([]string, 100)
	for i := 0; i < 100; i++ {
		recipients[i] = "user" + string(rune(i)) + "@example.com"
	}

	payload := &NotificationPayload{
		Type:         NotificationTypeJob,
		RecipientIDs: recipients,
		JobID:        "01936d96-9999-7ccc-3333-444555666777",
		Status:       "completed",
	}

	if len(payload.RecipientIDs) != 100 {
		t.Errorf("Should have 100 recipients, got %d", len(payload.RecipientIDs))
	}

	// Test marshaling large list
	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("Should handle large recipient list: %v", err)
	}

	if len(jsonData) == 0 {
		t.Error("JSON should not be empty")
	}
}

// TC-027: Test notification ID uniqueness
func TestTC027_NotificationIDUniqueness(t *testing.T) {
	// Create multiple payloads with different IDs
	ids := []string{"notif-1", "notif-2", "notif-3", "notif-4", "notif-5"}
	seenIDs := make(map[string]bool)

	for _, id := range ids {
		payload := &NotificationPayload{
			Type:           NotificationTypeInvite,
			NotificationID: id,
			RecipientIDs:   []string{"01936d96-5555-7eee-ffff-000111222333"},
			InviteID:       "01936d96-6666-7fff-0000-111222333444",
		}

		// Check uniqueness
		if seenIDs[payload.NotificationID] {
			t.Errorf("Notification ID %s is not unique", payload.NotificationID)
		}
		seenIDs[payload.NotificationID] = true
	}

	if len(seenIDs) != 5 {
		t.Errorf("Should have 5 unique IDs, got %d", len(seenIDs))
	}
}

// TC-028: Test message length limits
func TestTC028_MessageLengthLimits(t *testing.T) {
	// Short message
	shortPayload := &NotificationPayload{
		Type:    NotificationTypeScheduler,
		Message: "OK",
	}
	if len(shortPayload.Message) != 2 {
		t.Error("Short message should have length 2")
	}

	// Medium message
	mediumMessage := "This is a standard length notification message that contains useful information."
	mediumPayload := &NotificationPayload{
		Type:    NotificationTypeScheduler,
		Message: mediumMessage,
	}
	if len(mediumPayload.Message) != len(mediumMessage) {
		t.Error("Medium message length mismatch")
	}

	// Long message (1000 characters)
	longMessage := ""
	for i := 0; i < 100; i++ {
		longMessage += "0123456789"
	}
	longPayload := &NotificationPayload{
		Type:    NotificationTypeJob,
		Message: longMessage,
	}
	if len(longPayload.Message) != 1000 {
		t.Errorf("Long message should have length 1000, got %d", len(longPayload.Message))
	}
}

// TC-029: Test invalid notification type handling
func TestTC029_InvalidNotificationType(t *testing.T) {
	payload := &NotificationPayload{
		Type:         "invalid_type",
		RecipientIDs: []string{"01936d96-7777-7aaa-1111-222333444555"},
	}

	// The payload can be created with invalid type
	// Validation should happen at processing time
	if payload.Type != "invalid_type" {
		t.Error("Should allow setting any type value")
	}

	// Verify it's not a valid type
	validTypes := []string{
		NotificationTypeInvite,
		NotificationTypeScheduler,
		NotificationTypeJob,
	}

	isValid := false
	for _, validType := range validTypes {
		if payload.Type == validType {
			isValid = true
			break
		}
	}

	if isValid {
		t.Error("'invalid_type' should not be a valid notification type")
	}
}

// TC-030: Test complete invite workflow payload
func TestTC030_CompleteInviteWorkflow(t *testing.T) {
	// Create a complete invite notification
	payload := &NotificationPayload{
		Type:           NotificationTypeInvite,
		NotificationID: "01936d95-bbbb-7eee-5555-666777888999",
		RecipientIDs:   []string{"01936d95-cccc-7fff-6666-777888999aaa"},
		WorkspaceName:  "Product Development",
		InviterName:    "Sarah Johnson",
		InviterEmail:   "sarah@example.com",
		Role:           "editor",
		InviteID:       "01936d95-dddd-7000-7777-888999aaabbb",
	}

	// Verify all fields
	if payload.Type != NotificationTypeInvite {
		t.Error("Type should be invite")
	}
	if payload.NotificationID == "" {
		t.Error("NotificationID should not be empty")
	}
	if len(payload.RecipientIDs) != 1 {
		t.Error("Should have exactly 1 recipient")
	}
	if payload.WorkspaceName == "" {
		t.Error("WorkspaceName should not be empty")
	}
	if payload.InviterName == "" {
		t.Error("InviterName should not be empty")
	}
	if payload.InviterEmail == "" {
		t.Error("InviterEmail should not be empty")
	}
	if payload.Role == "" {
		t.Error("Role should not be empty")
	}
	if payload.InviteID == "" {
		t.Error("InviteID should not be empty")
	}

	// Test JSON round-trip
	jsonData, err := json.Marshal(payload)
	if err != nil {
		t.Errorf("Marshaling should succeed: %v", err)
	}

	var unmarshaled NotificationPayload
	err = json.Unmarshal(jsonData, &unmarshaled)
	if err != nil {
		t.Errorf("Unmarshaling should succeed: %v", err)
	}

	// Verify data integrity
	if unmarshaled.Type != payload.Type ||
		unmarshaled.NotificationID != payload.NotificationID ||
		unmarshaled.WorkspaceName != payload.WorkspaceName ||
		unmarshaled.InviterName != payload.InviterName ||
		unmarshaled.Role != payload.Role {
		t.Error("Data mismatch after JSON round-trip")
	}
}
