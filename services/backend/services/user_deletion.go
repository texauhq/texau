package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// createUserDeletionAuditLog creates an audit log entry for user deletion
func (s *service) createUserDeletionAuditLog(ctx context.Context, user *models.User, clerkUserID string, source models.AuditSource, details map[string]interface{}, status string, errorMsg *string) error {
	// Helper to safely convert string to pointer (nil if empty)
	stringPtr := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	message := fmt.Sprintf("User %s deleted via Clerk webhook", name)
	if source == models.AuditSourceAdminAction {
		message = fmt.Sprintf("User %s deleted by an administrator", name)
	}
	auditLog := models.AuditLog{
		CreatedAt:         time.Now(),
		EventType:         models.EventTypeUserDeletion,
		AffectedUserID:    &user.ID,
		AffectedUserEmail: &user.Email,
		Details:           details,
		Status:            status,
		Message:           &message,
		ErrorMessage:      errorMsg,
		Source:            &source,
		ExternalReference: stringPtr(clerkUserID),
		SourceIP:          stringPtr(clientIPFromContext(ctx)),
	}
	if source == models.AuditSourceAdminAction {
		auditLog.InitiatedByUserID = stringPtr(actorFromContext(ctx))
	}

	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, auditLog)); err != nil {
		return err
	}
	return nil
}

// SoftDeleteUserByClerkID is the entry point for user deletion from the Clerk webhook.
func (s *service) SoftDeleteUserByClerkID(ctx context.Context, clerkUserID string) error {
	return s.softDeleteUser(ctx, clerkUserID, models.AuditSourceClerkWebhook)
}

// softDeleteUser soft-deletes the user and records the deletion in the audit log under source.
func (s *service) softDeleteUser(ctx context.Context, clerkUserID string, source models.AuditSource) error {
	// Get user by Clerk ID
	user, err := s.repo.GetUserByClerkID(ctx, clerkUserID)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"clerk_user_id": clerkUserID,
		}).Error("Failed to get user by Clerk ID")
		return fmt.Errorf("failed to get user: %w", err)
	}

	if user == nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"clerk_user_id": clerkUserID,
		}).Warn("User not found - may already be deleted")
		return nil // Not an error, webhook may be duplicate
	}

	// Check if user is already soft deleted
	if user.DeletedAt != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"clerk_user_id": clerkUserID,
			"user_id":       user.ID,
		}).Info("User already soft deleted")
		return nil // Idempotent
	}

	s.logger.WithFields(ctx, logrus.Fields{
		"clerk_user_id": clerkUserID,
		"user_id":       user.ID,
		"user_email":    user.Email,
	}).Info("Starting user soft deletion")

	// Initialize audit details
	auditDetails := make(map[string]interface{})
	auditDetails["clerk_user_id"] = clerkUserID
	auditDetails["deletion_started_at"] = time.Now().Format(time.RFC3339)

	// Step 1: Handle organization ownership transfer
	orgsTransferred, orgsOrphaned, err := s.handleOrganizationOwnershipWithAudit(ctx, user)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to handle organization ownership")
		errMsg := err.Error()
		auditDetails["error"] = errMsg
		auditDetails["stage"] = "organization_ownership"
		_ = s.createUserDeletionAuditLog(ctx, user, clerkUserID, source, auditDetails, models.AuditStatusFailed, &errMsg)
		return fmt.Errorf("failed to handle organization ownership: %w", err)
	}
	auditDetails["organizations_transferred"] = orgsTransferred
	auditDetails["organizations_orphaned"] = orgsOrphaned

	// Step 2: Handle workspace ownership transfer
	workspacesTransferred, err := s.handleWorkspaceOwnershipWithAudit(ctx, user)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to handle workspace ownership")
		errMsg := err.Error()
		auditDetails["error"] = errMsg
		auditDetails["stage"] = "workspace_ownership"
		_ = s.createUserDeletionAuditLog(ctx, user, clerkUserID, source, auditDetails, models.AuditStatusFailed, &errMsg)
		return fmt.Errorf("failed to handle workspace ownership: %w", err)
	}
	auditDetails["workspaces_transferred"] = workspacesTransferred

	// Step 3: Soft delete all workspace memberships for this user
	if err := s.repo.SoftDeleteWorkspaceMembersByUserID(ctx, user.ID); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to soft delete workspace memberships")
		errMsg := err.Error()
		auditDetails["error"] = errMsg
		auditDetails["stage"] = "workspace_memberships"
		_ = s.createUserDeletionAuditLog(ctx, user, clerkUserID, source, auditDetails, models.AuditStatusFailed, &errMsg)
		return fmt.Errorf("failed to soft delete workspace memberships: %w", err)
	}

	// Step 4: Soft delete all workspace invites created by this user
	if err := s.repo.SoftDeleteWorkspaceInvitesByInviterID(ctx, user.ID); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to soft delete workspace invites")
		errMsg := err.Error()
		auditDetails["error"] = errMsg
		auditDetails["stage"] = "workspace_invites"
		_ = s.createUserDeletionAuditLog(ctx, user, clerkUserID, source, auditDetails, models.AuditStatusFailed, &errMsg)
		return fmt.Errorf("failed to soft delete workspace invites: %w", err)
	}

	// Step 5: Prepare deleted email to avoid uniqueness constraint
	deletedEmail := fmt.Sprintf("deleted_%d_%s", time.Now().Unix(), user.Email)

	// Step 6: Soft delete the user
	if err := s.repo.SoftDeleteUser(ctx, user.ID, deletedEmail); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to soft delete user")
		errMsg := err.Error()
		auditDetails["error"] = errMsg
		auditDetails["stage"] = "user_soft_delete"
		_ = s.createUserDeletionAuditLog(ctx, user, clerkUserID, source, auditDetails, models.AuditStatusFailed, &errMsg)
		return fmt.Errorf("failed to soft delete user: %w", err)
	}

	auditDetails["deletion_completed_at"] = time.Now().Format(time.RFC3339)
	auditDetails["deleted_email"] = deletedEmail

	// Create success audit log
	if err := s.createUserDeletionAuditLog(ctx, user, clerkUserID, source, auditDetails, models.AuditStatusSuccess, nil); err != nil {
		// Log but don't fail the deletion
		s.logger.WithError(ctx, err).Error("Failed to create audit log")
	}

	s.logger.WithFields(ctx, logrus.Fields{
		"clerk_user_id": clerkUserID,
		"user_id":       user.ID,
		"deleted_email": deletedEmail,
	}).Info("Successfully soft deleted user")

	return nil
}

// handleOrganizationOwnershipWithAudit transfers ownership and returns counts for audit
func (s *service) handleOrganizationOwnershipWithAudit(ctx context.Context, user *models.User) (int, int, error) {
	userID := user.ID
	// Get all organizations owned by the user
	orgs, err := s.repo.GetOrganizationsByUserID(ctx, userID)
	if err != nil {
		return 0, 0, err
	}

	if len(orgs) == 0 {
		s.logger.WithFields(ctx, logrus.Fields{
			"user_id": userID,
		}).Info("User owns no organizations")
		return 0, 0, nil
	}

	s.logger.WithFields(ctx, logrus.Fields{
		"user_id":   userID,
		"org_count": len(orgs),
	}).Info("Handling organization ownership transfer")

	orgsTransferred := 0
	orgsOrphaned := 0

	// For each organization, transfer ownership
	for _, org := range orgs {
		newOwnerID, err := s.transferOrganizationOwnership(ctx, org.ID, user)
		if err != nil {
			s.logger.WithError(ctx, err).WithFields(logrus.Fields{
				"org_id": org.ID,
			}).Error("Failed to transfer organization ownership")
			return orgsTransferred, orgsOrphaned, err
		}

		if newOwnerID != "" {
			orgsTransferred++
			s.logger.WithFields(ctx, logrus.Fields{
				"org_id":       org.ID,
				"new_owner_id": newOwnerID,
			}).Info("Transferred organization ownership")
		} else {
			orgsOrphaned++
			s.logger.WithFields(ctx, logrus.Fields{
				"org_id": org.ID,
			}).Info("Organization kept orphaned - domain-based join still works")
		}
	}

	return orgsTransferred, orgsOrphaned, nil
}

// transferOrganizationOwnership handles transferring organization ownership
func (s *service) transferOrganizationOwnership(ctx context.Context, orgID string, departingUser *models.User) (string, error) {
	// Try to find admin members first
	adminMembers, err := s.repo.GetOrganizationAdminMembers(ctx, orgID, departingUser.ID)
	if err != nil {
		return "", err
	}

	successor := findBestAdminCandidate(adminMembers)
	if successor == nil {
		// No admin candidate found - find any active member.
		anyMembers, err := s.repo.GetOrganizationAnyMembers(ctx, orgID, departingUser.ID)
		if err != nil {
			return "", err
		}
		if len(anyMembers) > 0 {
			successor = &anyMembers[0]
		}
	}

	org, err := s.repo.GetOrganizationByID(ctx, orgID)
	if err != nil {
		return "", fmt.Errorf("failed to get organization: %w", err)
	}

	if successor != nil {
		updates := map[string]interface{}{"userId": successor.UserID}
		if strings.Contains(org.Slug, "@") || strings.EqualFold(strings.TrimSpace(org.Slug), strings.TrimSpace(departingUser.Email)) {
			// Release the email slug so future signups can create their own organization.
			updates["slug"] = fmt.Sprintf("transferred_%s_%d", org.ID, time.Now().UnixNano())
		}
		_, err := s.repo.UpdateOrganization(ctx, orgID, updates)
		if err != nil {
			return "", fmt.Errorf("failed to transfer ownership: %w", err)
		}
		return successor.UserID, nil
	}

	// No members found - set organization userId to null
	// Domain-based join will still work for new users

	// Create deleted slug with timestamp
	deletedSlug := fmt.Sprintf("deleted_%d_%s", time.Now().Unix(), org.Slug)

	_, err = s.repo.UpdateOrganization(ctx, orgID, map[string]interface{}{
		"userId": nil,
		"slug":   deletedSlug,
	})
	if err != nil {
		return "", fmt.Errorf("failed to set organization userId to null and update slug: %w", err)
	}

	s.logger.WithFields(ctx, logrus.Fields{
		"org_id": orgID,
	}).Info("Set organization userId to null - no members remaining")

	return "", nil
}

// handleWorkspaceOwnershipWithAudit handles workspace ownership and returns counts for audit
func (s *service) handleWorkspaceOwnershipWithAudit(ctx context.Context, user *models.User) (int, error) {
	userID := user.ID
	// Get all workspaces created by the user
	workspaces, err := s.repo.GetWorkspacesByUserId(ctx, userID)
	if err != nil {
		return 0, err
	}

	if len(workspaces) == 0 {
		s.logger.WithFields(ctx, logrus.Fields{
			"user_id": userID,
		}).Info("User created no workspaces")
		return 0, nil
	}

	s.logger.WithFields(ctx, logrus.Fields{
		"user_id":         userID,
		"workspace_count": len(workspaces),
	}).Info("Handling workspace ownership")

	workspacesTransferred := 0

	for _, workspace := range workspaces {
		// Find admin members to transfer ownership
		adminMembers, err := s.repo.GetWorkspaceAdminMembers(ctx, workspace.ID, userID)
		if err != nil {
			return workspacesTransferred, err
		}

		if len(adminMembers) > 0 {
			// Transfer to best admin candidate
			bestCandidate := findBestAdminCandidate(adminMembers)
			if bestCandidate != nil {
				err := s.repo.UpdateWorkspace(ctx, workspace.ID, map[string]interface{}{
					"userId": bestCandidate.UserID,
				})
				if err != nil {
					return workspacesTransferred, fmt.Errorf("failed to transfer workspace ownership: %w", err)
				}

				// Update member role to OWNER if not already
				if bestCandidate.Role != models.WorkspaceRoleOwner {
					err := s.repo.UpdateWorkspaceMemberRole(ctx, workspace.ID, bestCandidate.UserID, models.WorkspaceRoleOwner)
					if err != nil {
						return workspacesTransferred, fmt.Errorf("failed to update workspace member role to OWNER: %w", err)
					}
				}

				workspacesTransferred++
				s.logger.WithFields(ctx, logrus.Fields{
					"workspace_id": workspace.ID,
					"new_owner_id": bestCandidate.UserID,
				}).Info("Transferred workspace ownership to admin")
				ws := workspace
				s.sendOwnershipTransferredEmail(ctx, bestCandidate, &ws, user)
				continue
			}
		}

		// No admin members - try any workspace members (EDITOR/VIEWER)
		anyMembers, err := s.repo.GetWorkspaceAnyMembers(ctx, workspace.ID, userID)
		if err != nil {
			return workspacesTransferred, err
		}

		if len(anyMembers) > 0 {
			// Transfer to best member candidate (EDITOR > VIEWER, then earliest)
			bestCandidate := findBestAdminCandidate(anyMembers) // Reuse same logic for role priority
			if bestCandidate != nil {
				err := s.repo.UpdateWorkspace(ctx, workspace.ID, map[string]interface{}{
					"userId": bestCandidate.UserID,
				})
				if err != nil {
					return workspacesTransferred, fmt.Errorf("failed to transfer workspace ownership: %w", err)
				}

				// Update member role to OWNER if not already
				if bestCandidate.Role != models.WorkspaceRoleOwner {
					err := s.repo.UpdateWorkspaceMemberRole(ctx, workspace.ID, bestCandidate.UserID, models.WorkspaceRoleOwner)
					if err != nil {
						return workspacesTransferred, fmt.Errorf("failed to update workspace member role to OWNER: %w", err)
					}
				}

				workspacesTransferred++
				s.logger.WithFields(ctx, logrus.Fields{
					"workspace_id": workspace.ID,
					"new_owner_id": bestCandidate.UserID,
				}).Info("Transferred workspace ownership to member")
				ws := workspace
				s.sendOwnershipTransferredEmail(ctx, bestCandidate, &ws, user)
				continue
			}
		}

		// No members found - set workspace userId to null
		err = s.repo.UpdateWorkspace(ctx, workspace.ID, map[string]interface{}{
			"userId": nil,
		})
		if err != nil {
			return workspacesTransferred, fmt.Errorf("failed to set workspace userId to null: %w", err)
		}

		s.logger.WithFields(ctx, logrus.Fields{
			"workspace_id": workspace.ID,
		}).Info("Set workspace userId to null - no members remaining")
	}

	return workspacesTransferred, nil
}

// findBestAdminCandidate selects the best candidate for ownership transfer
// Priority: OWNER > ADMIN > EDITOR > VIEWER, then earliest member
func findBestAdminCandidate(members []models.WorkspaceMember) *models.WorkspaceMember {
	if len(members) == 0 {
		return nil
	}

	// Role priority map
	rolePriority := map[models.WorkspaceRole]int{
		models.WorkspaceRoleOwner:  0,
		models.WorkspaceRoleAdmin:  1,
		models.WorkspaceRoleEditor: 2,
		models.WorkspaceRoleViewer: 3,
	}

	var bestCandidate *models.WorkspaceMember

	for i := range members {
		member := &members[i]

		if bestCandidate == nil {
			bestCandidate = member
			continue
		}

		memberPriority := rolePriority[member.Role]
		bestPriority := rolePriority[bestCandidate.Role]

		// Select member with higher priority role
		if memberPriority < bestPriority {
			bestCandidate = member
			continue
		}

		// If same role, prefer earlier member (more established)
		if memberPriority == bestPriority && member.CreatedAt.Before(bestCandidate.CreatedAt) {
			bestCandidate = member
		}
	}

	return bestCandidate
}

// sendOwnershipTransferredEmail notifies the new workspace owner via email.
// It is non-blocking: failures are logged but do not interrupt the deletion flow.
func (s *service) sendOwnershipTransferredEmail(ctx context.Context, newOwner *models.WorkspaceMember, workspace *models.Workspace, deletedUser *models.User) {
	if newOwner == nil || newOwner.User == nil || workspace == nil {
		return
	}

	previousOwnerName := strings.TrimSpace(deletedUser.FirstName + " " + deletedUser.LastName)

	payload := &events.NotificationPayload{
		Type:              events.NotificationTypeOwnershipTransferred,
		NotificationID:    uuid.New().String(),
		RecipientIDs:      []string{newOwner.User.Email},
		WorkspaceID:       workspace.ID,
		WorkspaceName:     workspace.Name,
		NewRole:           string(models.WorkspaceRoleOwner),
		PreviousOwnerName: previousOwnerName,
	}

	if err := s.eventProducer.PublishNotification(ctx, payload); err != nil {
		s.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"workspace_id":    workspace.ID,
			"new_owner_id":    newOwner.UserID,
			"new_owner_email": newOwner.User.Email,
		}).Warn("Failed to send ownership transferred email")
	}
}
