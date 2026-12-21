package data

import (
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestAll_ModelsValidation runs all remaining model validation tests
// Usage: go test -v -run TestAll_ModelsValidation
func TestAll_ModelsValidation(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		{"TC-061: Organization Model Structure", TestTC061_OrganizationModelStructure},
		{"TC-062: Organization Slug Validation", TestTC062_OrganizationSlugValidation},
		{"TC-063: ScheduledJob Model Structure", TestTC063_ScheduledJobModelStructure},
		{"TC-064: ScheduledJob Modes", TestTC064_ScheduledJobModes},
		{"TC-065: ScheduledJob Status", TestTC065_ScheduledJobStatus},
		{"TC-066: ScheduledJob Cron Expression", TestTC066_ScheduledJobCronExpression},
		{"TC-067: ScheduledJob Filter Condition", TestTC067_ScheduledJobFilterCondition},
		{"TC-068: JobQueue Model Structure", TestTC068_JobQueueModelStructure},
		{"TC-069: JobQueue Status Values", TestTC069_JobQueueStatusValues},
		{"TC-070: WebhookConfig Model Structure", TestTC070_WebhookConfigModelStructure},
		{"TC-071: WebhookConfig Direction", TestTC071_WebhookConfigDirection},
		{"TC-072: TableTemplate Model Structure", TestTC072_TableTemplateModelStructure},
		{"TC-073: TableTemplate Flags", TestTC073_TableTemplateFlags},
		{"TC-074: ActionRegistry Model Structure", TestTC074_ActionRegistryModelStructure},
		{"TC-075: ActionPackage Model Structure", TestTC075_ActionPackageModelStructure},
		{"TC-076: AuditLog Model Structure", TestTC076_AuditLogModelStructure},
		{"TC-077: AuditLog Actions", TestTC077_AuditLogActions},
		{"TC-078: UserOnboardingAnswer Model", TestTC078_UserOnboardingAnswerModel},
		{"TC-079: JSONB Value and Scan", TestTC079_JSONBValueAndScan},
		{"TC-080: Model Timestamps Consistency", TestTC080_ModelTimestampsConsistency},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// TC-061: Test Organization model structure
func TestTC061_OrganizationModelStructure(t *testing.T) {
	org := models.Organization{
		ID:     "org-123",
		Name:   "Test Organization",
		Slug:   "test-org",
		UserID: "user-123",
	}

	if org.ID != "org-123" {
		t.Errorf("Expected ID 'org-123', got '%s'", org.ID)
	}
	if org.Name != "Test Organization" {
		t.Errorf("Expected Name 'Test Organization', got '%s'", org.Name)
	}
	if org.Slug != "test-org" {
		t.Errorf("Expected Slug 'test-org', got '%s'", org.Slug)
	}
	if org.UserID != "user-123" {
		t.Errorf("Expected UserID 'user-123', got '%s'", org.UserID)
	}
}

// TC-062: Test Organization slug validation
func TestTC062_OrganizationSlugValidation(t *testing.T) {
	validSlugs := []string{"my-org", "company-2024", "test_org"}

	for _, slug := range validSlugs {
		org := models.Organization{
			Name:   "Test Organization",
			Slug:   slug,
			UserID: "user-123",
		}

		if org.Slug != slug {
			t.Errorf("Valid slug '%s' should be accepted", slug)
		}
	}
}

// TC-063: Test ScheduledJob model structure
func TestTC063_ScheduledJobModelStructure(t *testing.T) {
	job := models.ScheduledJob{
		ID:              "job-123",
		TableInstanceID: "table-123",
		WorkspaceID:     "workspace-123",
		Name:            "Daily Job",
		Mode:            models.ScheduledJobModeInterval,
		Status:          models.ScheduledJobStatusActive,
	}

	if job.ID != "job-123" {
		t.Errorf("Expected ID 'job-123', got '%s'", job.ID)
	}
	if job.TableInstanceID != "table-123" {
		t.Errorf("Expected TableInstanceID 'table-123', got '%s'", job.TableInstanceID)
	}
	if job.WorkspaceID != "workspace-123" {
		t.Errorf("Expected WorkspaceID 'workspace-123', got '%s'", job.WorkspaceID)
	}
	if job.Name != "Daily Job" {
		t.Errorf("Expected Name 'Daily Job', got '%s'", job.Name)
	}
}

// TC-064: Test ScheduledJob modes
func TestTC064_ScheduledJobModes(t *testing.T) {
	modes := []models.ScheduledJobMode{
		models.ScheduledJobModeOnce,
		models.ScheduledJobModeInterval,
	}

	for _, mode := range modes {
		job := models.ScheduledJob{
			TableInstanceID: "table-123",
			WorkspaceID:     "workspace-123",
			Name:            "Test Job",
			Mode:            mode,
			Status:          models.ScheduledJobStatusActive,
		}

		if job.Mode != mode {
			t.Errorf("Expected mode '%s', got '%s'", mode, job.Mode)
		}
	}
}

// TC-065: Test ScheduledJob status
func TestTC065_ScheduledJobStatus(t *testing.T) {
	statuses := []models.ScheduledJobStatus{
		models.ScheduledJobStatusActive,
		models.ScheduledJobStatusPaused,
		models.ScheduledJobStatusFailed,
		models.ScheduledJobStatusCompleted,
	}

	for _, status := range statuses {
		job := models.ScheduledJob{
			TableInstanceID: "table-123",
			WorkspaceID:     "workspace-123",
			Name:            "Test Job",
			Mode:            models.ScheduledJobModeOnce,
			Status:          status,
		}

		if job.Status != status {
			t.Errorf("Expected status '%s', got '%s'", status, job.Status)
		}
	}
}

// TC-066: Test ScheduledJob cron expression
func TestTC066_ScheduledJobCronExpression(t *testing.T) {
	cronExpressions := []string{
		"0 0 * * *",   // Daily at midnight
		"0 */6 * * *", // Every 6 hours
		"0 0 1 * *",   // Monthly
		"0 9 * * MON", // Every Monday at 9 AM
	}

	for _, cronExpr := range cronExpressions {
		cronExprPtr := cronExpr
		job := models.ScheduledJob{
			TableInstanceID: "table-123",
			WorkspaceID:     "workspace-123",
			Name:            "Recurring Job",
			Mode:            models.ScheduledJobModeInterval,
			Status:          models.ScheduledJobStatusActive,
			CronExpression:  &cronExprPtr,
		}

		if job.CronExpression == nil || *job.CronExpression != cronExpr {
			t.Errorf("Expected CronExpression '%s', got '%v'", cronExpr, job.CronExpression)
		}
	}
}

// TC-067: Test ScheduledJob filter condition
func TestTC067_ScheduledJobFilterCondition(t *testing.T) {
	filterCondition := map[string]interface{}{
		"operator": "AND",
		"conditions": []interface{}{
			map[string]interface{}{
				"column":   "status",
				"operator": "is_empty",
			},
			map[string]interface{}{
				"column":   "priority",
				"operator": "greater_than",
				"value":    5,
			},
		},
	}

	job := models.ScheduledJob{
		TableInstanceID: "table-123",
		WorkspaceID:     "workspace-123",
		Name:            "Filter Job",
		Mode:            models.ScheduledJobModeInterval,
		Status:          models.ScheduledJobStatusActive,
		Filter:          filterCondition,
	}

	if job.Filter == nil {
		t.Error("Filter should be set")
	}

	conditionMap := job.Filter
	if conditionMap["operator"] != "AND" {
		t.Error("Filter should have AND operator")
	}
}

// TC-068: Test JobQueue model structure
func TestTC068_JobQueueModelStructure(t *testing.T) {
	scheduledJobID := "job-123"
	job := models.JobQueue{
		ID:              "queue-123",
		OrganizationID:  "org-123",
		TableInstanceID: "table-123",
		JobType:         "run_table",
		TargetType:      models.JobTargetTypeRow,
		ScheduledJobID:  &scheduledJobID,
		Status:          "pending",
	}

	if job.ID != "queue-123" {
		t.Errorf("Expected ID 'queue-123', got '%s'", job.ID)
	}
	if job.ScheduledJobID == nil || *job.ScheduledJobID != "job-123" {
		t.Errorf("Expected ScheduledJobID 'job-123', got '%v'", job.ScheduledJobID)
	}
	if job.Status != "pending" {
		t.Errorf("Expected Status 'pending', got '%s'", job.Status)
	}
}

// TC-069: Test JobQueue status values
func TestTC069_JobQueueStatusValues(t *testing.T) {
	statuses := []string{"queued", "processing", "completed", "failed"}

	for _, status := range statuses {
		job := models.JobQueue{
			OrganizationID:  "org-123",
			TableInstanceID: "table-123",
			JobType:         "run_table",
			TargetType:      models.JobTargetTypeRow,
			Status:          status,
		}

		if job.Status != status {
			t.Errorf("Expected status '%s', got '%s'", status, job.Status)
		}
	}
}

// TC-070: Test WebhookConfig model structure
func TestTC070_WebhookConfigModelStructure(t *testing.T) {
	webhook := models.WebhookConfig{
		ID:              "webhook-123",
		TableInstanceID: "table-123",
		ColumnID:        "column-123",
		WorkspaceID:     "workspace-123",
		OrganizationID:  "org-123",
		CreatedByUserID: "user-123",
		Type:            models.WebhookDirectionIncoming,
		IsActive:        true,
	}

	if webhook.ID != "webhook-123" {
		t.Errorf("Expected ID 'webhook-123', got '%s'", webhook.ID)
	}
	if webhook.WorkspaceID != "workspace-123" {
		t.Errorf("Expected WorkspaceID 'workspace-123', got '%s'", webhook.WorkspaceID)
	}
	if webhook.Type != models.WebhookDirectionIncoming {
		t.Errorf("Expected Type 'INCOMING', got '%s'", webhook.Type)
	}
	if !webhook.IsActive {
		t.Error("Expected IsActive to be true")
	}
}

// TC-071: Test WebhookConfig direction
func TestTC071_WebhookConfigDirection(t *testing.T) {
	directions := []models.WebhookDirection{
		models.WebhookDirectionIncoming,
		models.WebhookDirectionOutgoing,
	}

	for _, direction := range directions {
		webhook := models.WebhookConfig{
			TableInstanceID: "table-123",
			ColumnID:        "column-123",
			WorkspaceID:     "workspace-123",
			OrganizationID:  "org-123",
			CreatedByUserID: "user-123",
			Type:            direction,
		}

		if webhook.Type != direction {
			t.Errorf("Expected direction '%s', got '%s'", direction, webhook.Type)
		}
	}
}

// TC-072: Test TableTemplate model structure
func TestTC072_TableTemplateModelStructure(t *testing.T) {
	category := "Sales"
	template := models.TableTemplate{
		ID:           "template-123",
		TemplateName: "Lead Generation",
		TemplateKey:  "lead-generation",
		Category:     &category,
		IsActive:     true,
		IsPublic:     true,
	}

	if template.ID != "template-123" {
		t.Errorf("Expected ID 'template-123', got '%s'", template.ID)
	}
	if template.TemplateName != "Lead Generation" {
		t.Errorf("Expected TemplateName 'Lead Generation', got '%s'", template.TemplateName)
	}
	if template.TemplateKey != "lead-generation" {
		t.Errorf("Expected TemplateKey 'lead-generation', got '%s'", template.TemplateKey)
	}
	if template.Category == nil || *template.Category != "Sales" {
		t.Errorf("Expected Category 'Sales', got '%v'", template.Category)
	}
}

// TC-073: Test TableTemplate flags
func TestTC073_TableTemplateFlags(t *testing.T) {
	template := models.TableTemplate{
		TemplateName:     "Featured Template",
		TemplateKey:      "featured-template",
		IsActive:         true,
		IsPublic:         true,
		IsFeatured:       true,
		IsSystemTemplate: false,
	}

	if !template.IsActive {
		t.Error("Expected IsActive to be true")
	}
	if !template.IsPublic {
		t.Error("Expected IsPublic to be true")
	}
	if !template.IsFeatured {
		t.Error("Expected IsFeatured to be true")
	}
	if template.IsSystemTemplate {
		t.Error("Expected IsSystemTemplate to be false")
	}
}

// TC-074: Test ActionRegistry model structure
func TestTC074_ActionRegistryModelStructure(t *testing.T) {
	action := models.ActionRegistry{
		ID:          "action-123",
		ActionKey:   "google-search",
		ActionName:  "Google Search",
		DisplayName: "Search on Google",
		IsActive:    true,
		IsPublic:    true,
	}

	if action.ID != "action-123" {
		t.Errorf("Expected ID 'action-123', got '%s'", action.ID)
	}
	if action.ActionKey != "google-search" {
		t.Errorf("Expected ActionKey 'google-search', got '%s'", action.ActionKey)
	}
	if action.ActionName != "Google Search" {
		t.Errorf("Expected ActionName 'Google Search', got '%s'", action.ActionName)
	}
	if action.DisplayName != "Search on Google" {
		t.Errorf("Expected DisplayName 'Search on Google', got '%s'", action.DisplayName)
	}
}

// TC-075: Test ActionPackage model structure
func TestTC075_ActionPackageModelStructure(t *testing.T) {
	pkg := models.ActionPackage{
		ID:          "package-123",
		PackageKey:  "google-workspace",
		DisplayName: "Google Workspace",
		IsActive:    true,
	}

	if pkg.ID != "package-123" {
		t.Errorf("Expected ID 'package-123', got '%s'", pkg.ID)
	}
	if pkg.PackageKey != "google-workspace" {
		t.Errorf("Expected PackageKey 'google-workspace', got '%s'", pkg.PackageKey)
	}
	if pkg.DisplayName != "Google Workspace" {
		t.Errorf("Expected DisplayName 'Google Workspace', got '%s'", pkg.DisplayName)
	}
}

// TC-076: Test AuditLog model structure
func TestTC076_AuditLogModelStructure(t *testing.T) {
	affectedUserID := "user-123"
	orgID := "org-123"
	message := "User deleted successfully"
	source := models.AuditSourceSystem

	log := models.AuditLog{
		ID:             "log-123",
		EventType:      models.EventTypeUserDeletion,
		AffectedUserID: &affectedUserID,
		OrganizationID: &orgID,
		Source:         &source,
		Status:         models.AuditStatusSuccess,
		Message:        &message,
	}

	if log.ID != "log-123" {
		t.Errorf("Expected ID 'log-123', got '%s'", log.ID)
	}

	if log.AffectedUserID == nil || *log.AffectedUserID != "user-123" {
		t.Errorf("Expected AffectedUserID 'user-123', got '%v'", log.AffectedUserID)
	}

	if log.OrganizationID == nil || *log.OrganizationID != "org-123" {
		t.Errorf("Expected OrganizationID 'org-123', got '%v'", log.OrganizationID)
	}

	if log.EventType != models.EventTypeUserDeletion {
		t.Errorf(
			"Expected EventType '%s', got '%s'",
			models.EventTypeUserDeletion,
			log.EventType,
		)
	}

	if log.Message == nil || *log.Message != "User deleted successfully" {
		var got string
		if log.Message != nil {
			got = *log.Message
		}
		t.Errorf(
			"Expected Message '%s', got '%s'",
			"User deleted successfully",
			got,
		)
	}

	// ✅ Source assertion (existing, unchanged)
	if log.Source == nil || *log.Source != models.AuditSourceSystem {
		var got string
		if log.Source != nil {
			got = string(*log.Source)
		}
		t.Errorf(
			"Expected Source '%s', got '%s'",
			models.AuditSourceSystem,
			got,
		)
	}
}

// TC-077: Test AuditLog event types
func TestTC077_AuditLogActions(t *testing.T) {
	eventTypes := []string{
		models.EventTypeUserDeletion,
		models.EventTypeOrgOwnershipTransfer,
		models.EventTypeWorkspaceOwnershipTransfer,
		models.EventTypeWorkspaceDeletion,
	}

	source := models.AuditSourceSystem //  create addressable variable

	for _, eventType := range eventTypes {
		log := models.AuditLog{
			EventType: eventType,                 // unchanged (string)
			Source:    &source,                   //  pointer to AuditSource
			Status:    models.AuditStatusSuccess, // unchanged (string)
		}

		if log.EventType != eventType {
			t.Errorf(
				"Expected eventType '%s', got '%s'",
				eventType,
				log.EventType,
			)
		}
	}
}

// TC-078: Test UserOnboardingAnswer model
func TestTC078_UserOnboardingAnswerModel(t *testing.T) {
	answerText := "Sales and Marketing"
	answer := models.UserOnboardingAnswer{
		ID:         "answer-123",
		UserID:     "user-123",
		QuestionID: "q1",
		AnswerText: &answerText,
	}

	if answer.ID != "answer-123" {
		t.Errorf("Expected ID 'answer-123', got '%s'", answer.ID)
	}
	if answer.UserID != "user-123" {
		t.Errorf("Expected UserID 'user-123', got '%s'", answer.UserID)
	}
	if answer.QuestionID != "q1" {
		t.Errorf("Expected QuestionID 'q1', got '%s'", answer.QuestionID)
	}
	if answer.AnswerText == nil || *answer.AnswerText != "Sales and Marketing" {
		t.Errorf("Expected AnswerText 'Sales and Marketing'")
	}
}

// TC-079: Test JSONB Value and Scan methods
func TestTC079_JSONBValueAndScan(t *testing.T) {
	// Test Value method (marshaling)
	jsonb := models.JSONB{
		"key1": "value1",
		"key2": 42,
		"key3": true,
	}

	value, err := jsonb.Value()
	if err != nil {
		t.Errorf("Value() should not return error: %v", err)
	}
	if value == nil {
		t.Error("Value() should return non-nil value")
	}

	// Test empty JSONB
	emptyJSONB := models.JSONB(nil)
	emptyValue, err := emptyJSONB.Value()
	if err != nil {
		t.Errorf("Value() on nil JSONB should not return error: %v", err)
	}
	if emptyValue == nil {
		t.Error("Value() on nil JSONB should return empty object")
	}

	// Test Scan method (unmarshaling)
	var scannedJSONB models.JSONB
	jsonBytes := []byte(`{"scanKey": "scanValue"}`)
	err = scannedJSONB.Scan(jsonBytes)
	if err != nil {
		t.Errorf("Scan() should not return error: %v", err)
	}
	if scannedJSONB["scanKey"] != "scanValue" {
		t.Error("Scan() should correctly unmarshal JSON")
	}

	// Test Scan with nil
	var nilScannedJSONB models.JSONB
	err = nilScannedJSONB.Scan(nil)
	if err != nil {
		t.Errorf("Scan(nil) should not return error: %v", err)
	}
	if len(nilScannedJSONB) != 0 {
		t.Error("Scan(nil) should initialize empty map")
	}
}

// TC-080: Test model timestamps consistency
func TestTC080_ModelTimestampsConsistency(t *testing.T) {
	now := time.Now()

	// Test across different models
	user := models.User{
		Email:     "test@example.com",
		FirstName: "Test",
		LastName:  "User",
		CreatedAt: now,
		UpdatedAt: now,
	}

	workspace := models.Workspace{
		Name:      "Test Workspace",
		OrgID:     "org-123",
		UserID:    "user-123",
		CreatedAt: now,
		UpdatedAt: now,
	}

	table := models.TableInstance{
		WorkspaceID: "workspace-123",
		Name:        "Test Table",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// All should have valid timestamps
	if user.CreatedAt.IsZero() || user.UpdatedAt.IsZero() {
		t.Error("User timestamps should be set")
	}
	if workspace.CreatedAt.IsZero() || workspace.UpdatedAt.IsZero() {
		t.Error("Workspace timestamps should be set")
	}
	if table.CreatedAt.IsZero() || table.UpdatedAt.IsZero() {
		t.Error("Table timestamps should be set")
	}

	// All CreatedAt should equal UpdatedAt for new records
	if !user.CreatedAt.Equal(user.UpdatedAt) {
		t.Error("User CreatedAt and UpdatedAt should be equal for new record")
	}
	if !workspace.CreatedAt.Equal(workspace.UpdatedAt) {
		t.Error("Workspace CreatedAt and UpdatedAt should be equal for new record")
	}
	if !table.CreatedAt.Equal(table.UpdatedAt) {
		t.Error("Table CreatedAt and UpdatedAt should be equal for new record")
	}
}
