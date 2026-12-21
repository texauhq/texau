package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

// getWorkspaceMemberEmails returns all member email addresses for a workspace.
// Requires members to have the User relation preloaded.
func (s *service) getWorkspaceMemberEmails(ctx context.Context, workspaceID string) []string {
	members, err := s.repo.GetWorkspaceMembers(ctx, workspaceID, 1, 0, "")
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"workspace_id": workspaceID,
		}).Warn("Failed to get workspace members for email alert")
		return nil
	}

	emails := make([]string, 0, len(members))
	for _, m := range members {
		if m.User != nil && m.User.Email != "" {
			emails = append(emails, m.User.Email)
		}
	}
	return emails
}

// SendIntegrationDisconnectedEmail sends an email when an integration connection is detected as failed.
// Callers should frequency-cap to avoid spamming on repeated health checks.
func (s *service) SendIntegrationDisconnectedEmail(ctx context.Context, workspaceID, providerName string, affectedTableNames []string, notificationType string) error {
	workspace, err := s.repo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("failed to get workspace: %w", err)
	}

	recipients := s.getWorkspaceMemberEmails(ctx, workspaceID)
	if len(recipients) == 0 {
		s.logger.WithFields(ctx, map[string]interface{}{
			"workspace_id": workspaceID,
		}).Warn("No recipients found for integration disconnected email")
		return nil
	}

	if notificationType == "" {
		notificationType = events.NotificationTypeIntegrationDisconnect
	}

	// Cap affected tables list for display (full list passed, handler trims to 3)
	trimmedTables := affectedTableNames
	totalAffected := len(affectedTableNames)

	payload := &events.NotificationPayload{
		Type:           notificationType,
		NotificationID: uuid.New().String(),
		RecipientIDs:   recipients,
		WorkspaceID:    workspaceID,
		WorkspaceName:  workspace.Name,
		ProviderName:   providerName,
		AffectedTables: trimmedTables,
		TotalAffected:  totalAffected,
	}

	if err := s.eventProducer.PublishNotification(ctx, payload); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"workspace_id":  workspaceID,
			"provider_name": providerName,
		}).Error("Failed to publish integration disconnected notification")
		return fmt.Errorf("failed to publish integration disconnected notification: %w", err)
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"workspace_id":      workspaceID,
		"provider_name":     providerName,
		"affected_tables":   strings.Join(affectedTableNames, ", "),
		"total_affected":    totalAffected,
		"recipient_count":   len(recipients),
		"notification_type": notificationType,
	}).Info("Integration disconnected email notification sent")
	return nil
}
