package services

import (
	"context"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// PostHog Event Tracking Functions
// This file contains all PostHog event tracking functions in one place
// Each function represents a customer journey event

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

// getEmailMetadata extracts domain, email type, and TexAu team status from email
func (s *service) getEmailMetadata(ctx context.Context, email string) (domain, emailType string, isTexauTeam bool) {
	// Extract domain from email
	domain = ""
	if parts := strings.Split(email, "@"); len(parts) == 2 {
		domain = parts[1]
	}

	// Identify email type using the custom function
	emailType = "Unknown"
	isTexauTeam = false
	emailInfo, err := s.IdentifyEmailType(ctx, &requests.IdentifyEmailTypeRequest{Email: email})
	if err == nil && emailInfo != nil {
		// Determine email type based on classification
		if emailInfo.IsLikelyPersonal {
			emailType = "Personal"
		} else if emailInfo.IsLikelyCompany {
			emailType = "Work"
		} else if emailInfo.IsLikelyEducation {
			emailType = "Education"
		}

	}

	return domain, emailType, isTexauTeam
}

// ============================================================================
// AUTHENTICATION & USER LIFECYCLE EVENTS
// ============================================================================

// TrackSignedUp tracks when a new user creates an account
// This is the first touchpoint in the user journey
func (s *service) TrackSignedUp(ctx context.Context, userID, email, name, firstName, lastName string) error {
	timestamp := time.Now().UTC()

	// Get email metadata
	domain, emailType, isTexauTeam := s.getEmailMetadata(ctx, email)

	return s.postHogClient.TrackWithFlags(ctx, posthog.TrackEvent{
		DistinctID: userID,
		Event:      "Signed Up",
		Properties: map[string]interface{}{
			"email":         email,
			"name":          name,
			"first_name":    firstName,
			"last_name":     lastName,
			"domain":        domain,
			"email_type":    emailType,
			"is_texau_team": isTexauTeam,
		},
		Context: map[string]interface{}{
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
		// Automatically identify the user with their profile
		ShouldIdentify: true,
		IdentifyProperties: map[string]interface{}{
			"email":         email,
			"name":          name,
			"first_name":    firstName,
			"last_name":     lastName,
			"domain":        domain,
			"email_type":    emailType,
			"is_texau_team": isTexauTeam,
			"created_at":    timestamp.Format(time.RFC3339),
		},
	})
}

// TrackSignedIn tracks when an existing user successfully signs in
func (s *service) TrackSignedIn(ctx context.Context, userID, userName, email, groupID string) error {
	timestamp := time.Now().UTC()

	// Get email metadata
	domain, emailType, isTexauTeam := s.getEmailMetadata(ctx, email)

	return s.postHogClient.TrackWithFlags(ctx, posthog.TrackEvent{
		DistinctID: userID,
		Event:      "Signed In",
		Properties: map[string]interface{}{
			"user_name": userName,
		},
		Context: map[string]interface{}{
			"group_id":  groupID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
		// Automatically associate user with their workspace/org
		ShouldGroup: true,
		GroupType:   "workspace",
		GroupKey:    groupID,
		// Identify the user with their profile on sign in
		ShouldIdentify: true,
		IdentifyProperties: map[string]interface{}{
			"email":         email,
			"name":          userName,
			"domain":        domain,
			"email_type":    emailType,
			"is_texau_team": isTexauTeam,
		},
	})
}

// TrackSignedOut tracks when a user logs out
func (s *service) TrackSignedOut(ctx context.Context, userID, userName, groupID string) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Signed Out",
		Properties: map[string]interface{}{
			"user_name": userName,
		},
		Context: map[string]interface{}{
			"group_id":  groupID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// ============================================================================
// WORKSPACE & ORGANIZATION EVENTS
// ============================================================================

// TrackWorkspaceCreated tracks when a workspace/account is created
// This is the activation funnel entry point at account-level
func (s *service) TrackWorkspaceCreated(ctx context.Context, userID, workspaceID, workspaceName, createdVia, planTier string) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.TrackWithFlags(ctx, posthog.TrackEvent{
		DistinctID: userID,
		Event:      "Workspace Created",
		Properties: map[string]interface{}{
			"workspace_name": workspaceName,
			"created_via":    createdVia,
			"plan_tier":      planTier,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
		// Automatically associate user with their workspace
		ShouldGroup: true,
		GroupType:   "workspace",
		GroupKey:    workspaceID,
	})
}

// TrackWorkspaceDeleted tracks when a workspace is permanently deleted
// This indicates account churn
func (s *service) TrackWorkspaceDeleted(ctx context.Context, userID, workspaceID, workspaceName, planTier string) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Workspace Deleted",
		Properties: map[string]interface{}{
			"workspace_name": workspaceName,
			"plan_tier":      planTier,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// ============================================================================
// COLLABORATION & TEAM EVENTS
// ============================================================================

// TrackUserAddedToWorkspace tracks when a user becomes a member of a workspace
// This indicates seat usage and collaboration growth
func (s *service) TrackUserAddedToWorkspace(ctx context.Context, userID, workspaceID, addedVia, role string, seatsUsedAfter int) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.TrackWithFlags(ctx, posthog.TrackEvent{
		DistinctID: userID,
		Event:      "User Added to Workspace",
		Properties: map[string]interface{}{
			"added_via":        addedVia,
			"role":             role,
			"seats_used_after": seatsUsedAfter,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
		// Automatically associate user with their workspace
		ShouldGroup: true,
		GroupType:   "workspace",
		GroupKey:    workspaceID,
	})
}

// TrackUserRemovedFromWorkspace tracks when a user is removed from a workspace
// This indicates seat churn and contraction analysis
func (s *service) TrackUserRemovedFromWorkspace(ctx context.Context, removedUserID, workspaceID, removedByRole string, seatsRemaining int) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: removedUserID,
		Event:      "User Removed from Workspace",
		Properties: map[string]interface{}{
			"removed_by_role": removedByRole,
			"seats_remaining": seatsRemaining,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackInviteSent tracks when a user invites someone to their workspace
func (s *service) TrackInviteSent(ctx context.Context, userID, inviteeEmail, inviteeRole string) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Invite Sent",
		Properties: map[string]interface{}{
			"invitee_email": inviteeEmail,
			"invitee_role":  inviteeRole,
		},
		Context: map[string]interface{}{
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackInviteAccepted tracks when an invitee accepts an invitation and joins a workspace
func (s *service) TrackInviteAccepted(ctx context.Context, userID, groupID, inviteID, inviteeEmail, inviterUserID, assignedRole, signupMethod string, isNewUser bool) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.TrackWithFlags(ctx, posthog.TrackEvent{
		DistinctID: userID,
		Event:      "Invite Accepted",
		Properties: map[string]interface{}{
			"invite_id":       inviteID,
			"invitee_email":   inviteeEmail,
			"inviter_user_id": inviterUserID,
			"assigned_role":   assignedRole,
			"signup_method":   signupMethod,
			"is_new_user":     isNewUser,
		},
		Context: map[string]interface{}{
			"group_id":  groupID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
		// Automatically associate user with the workspace they joined
		ShouldGroup: true,
		GroupType:   "workspace",
		GroupKey:    groupID,
	})
}

// ============================================================================
// TABLE & WORKFLOW CONFIGURATION EVENTS
// ============================================================================

// TrackCSVImportSucceeded tracks successful CSV imports (initial upload to create table)
func (s *service) TrackCSVImportSucceeded(ctx context.Context, userID, workspaceID, tableInstanceID, tableType string, rowsImported, columnsImported int, fileSizeMB float64) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "CSV Import Succeeded",
		Properties: map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"rows_imported":     rowsImported,
			"columns_imported":  columnsImported,
			"file_size_mb":      fileSizeMB,
			"table_type":        tableType,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackTableCreated tracks when a new table instance is created
func (s *service) TrackTableCreated(ctx context.Context, userID, workspaceID, tableInstanceID, tableType string, columnCount int) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Table Created",
		Properties: map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"table_type":        tableType,
			"column_count":      columnCount,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackTableSavedAsTemplate tracks when a table is saved as a template
func (s *service) TrackTableSavedAsTemplate(ctx context.Context, userID, workspaceID, tableInstanceID, templateID, templateName string, columnCount int, isPublic bool) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Table Saved as Template",
		Properties: map[string]interface{}{
			"table_instance_id": tableInstanceID,
			"template_id":       templateID,
			"template_name":     templateName,
			"column_count":      columnCount,
			"is_public":         isPublic,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// ============================================================================
// ONBOARDING EVENTS
// ============================================================================

// TrackOnboardingAnswerSubmitted tracks when a user submits or updates an onboarding answer
func (s *service) TrackOnboardingAnswerSubmitted(ctx context.Context, userID, workspaceID, questionID, answerType string, isUpdate bool) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Onboarding Answer Submitted",
		Properties: map[string]interface{}{
			"question_id": questionID,
			"answer_type": answerType,
			"is_update":   isUpdate,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackOnboardingCompleted tracks when a user completes onboarding and saves their answers
func (s *service) TrackOnboardingCompleted(ctx context.Context, userID string, answers map[string]interface{}) error {
	timestamp := time.Now().UTC()

	properties := map[string]interface{}{
		"answers_count": len(answers),
	}
	for k, v := range answers {
		properties[k] = v
	}

	workspaceID := ""
	if user, err := s.repo.GetUserByIDWithWorkspaces(ctx, userID); err == nil && len(user.Members) > 0 {
		workspaceID = user.Members[0].WorkspaceID
	}

	// Person properties, so the answers can segment every later event.
	person := map[string]interface{}{}
	for answer, property := range map[string]string{
		"role":     "role",
		"teamSize": "team_size",
		"goals":    "goals",
		"skipped":  "onboarding_skipped",
	} {
		if v, ok := answers[answer]; ok {
			person[property] = v
		}
	}

	return s.postHogClient.TrackWithFlags(ctx, posthog.TrackEvent{
		DistinctID: userID,
		Event:      "Onboarding Completed",
		Properties: properties,
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp:          &timestamp,
		ShouldIdentify:     len(person) > 0,
		IdentifyProperties: person,
	})
}

// TrackOnboardingStepFailed tracks a sign-up or repair step that failed. distinctID is the user
// ID, or the Clerk ID when the user row does not exist yet.
func (s *service) TrackOnboardingStepFailed(ctx context.Context, distinctID, step, errorCode string) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: distinctID,
		Event:      "Onboarding Step Failed",
		Properties: map[string]interface{}{
			"step":       step,
			"error_code": errorCode,
		},
		Timestamp: &timestamp,
	})
}

// TrackWorkspaceRepaired tracks a stranded user who got a workspace or a subscription back.
func (s *service) TrackWorkspaceRepaired(ctx context.Context, userID, repair string) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Workspace Repaired",
		Properties: map[string]interface{}{"repair": repair},
		Timestamp:  &timestamp,
	})
}

// TrackSchedulerConfigured tracks when a scheduler is configured for a table
func (s *service) TrackSchedulerConfigured(ctx context.Context, userID, workspaceID, tableInstanceID, schedulerID, scheduleFrequency, timezone string, isActive bool) error {
	timestamp := time.Now().UTC()

	return s.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Scheduler Configured",
		Properties: map[string]interface{}{
			"table_instance_id":  tableInstanceID,
			"scheduler_id":       schedulerID,
			"schedule_frequency": scheduleFrequency,
			"timezone":           timezone,
			"is_active":          isActive,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}
