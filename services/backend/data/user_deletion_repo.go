package data

import (
	"context"
	"fmt"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ==================== USER DELETION OPERATIONS ====================

// GetOrganizationsByUserID retrieves all organizations owned by a user
func (m *postgresRepositoryManager) GetOrganizationsByUserID(ctx context.Context, userID string) ([]models.Organization, error) {
	var orgs []models.Organization

	if err := m.db.WithContext(ctx).
		Where("\"userId\" = ? AND \"deletedAt\" IS NULL", userID).
		Find(&orgs).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"user_id": userID,
		}).Error("Failed to get organizations by user ID")
		return nil, fmt.Errorf("failed to get organizations: %w", err)
	}

	return orgs, nil
}

// GetOrganizationAdminMembers finds ADMIN/OWNER members across all workspaces in an organization
func (m *postgresRepositoryManager) GetOrganizationAdminMembers(ctx context.Context, orgID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	var members []models.WorkspaceMember

	// Query to find ADMIN/OWNER members via workspaces
	err := m.db.WithContext(ctx).
		Preload("User", "\"deletedAt\" IS NULL").
		Joins("JOIN \"Workspace\" ON \"WorkspaceMember\".\"workspaceId\" = \"Workspace\".id").
		Where("\"Workspace\".\"orgId\" = ?", orgID).
		Where("\"Workspace\".\"deletedAt\" IS NULL").
		Where("\"WorkspaceMember\".\"userId\" != ?", excludeUserID).
		Where("\"WorkspaceMember\".\"deletedAt\" IS NULL").
		Where("\"WorkspaceMember\".role IN ?", []models.WorkspaceRole{
			models.WorkspaceRoleAdmin,
			models.WorkspaceRoleOwner,
		}).
		Group("\"WorkspaceMember\".id").
		Order("CASE WHEN \"WorkspaceMember\".role = 'OWNER' THEN 0 WHEN \"WorkspaceMember\".role = 'ADMIN' THEN 1 ELSE 2 END").
		Order("\"WorkspaceMember\".\"createdAt\" ASC").
		Find(&members).Error

	if err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"org_id":          orgID,
			"exclude_user_id": excludeUserID,
		}).Error("Failed to get organization admin members")
		return nil, fmt.Errorf("failed to get admin members: %w", err)
	}

	// Filter out members with deleted users and deduplicate
	var validMembers []models.WorkspaceMember
	seenUserIDs := make(map[string]bool)

	for _, member := range members {
		if member.User != nil && member.User.DeletedAt == nil {
			if !seenUserIDs[member.UserID] {
				validMembers = append(validMembers, member)
				seenUserIDs[member.UserID] = true
			}
		}
	}

	return validMembers, nil
}

// GetOrganizationAnyMembers finds any active members in organization workspaces as fallback
// Orders by role hierarchy (OWNER > ADMIN > EDITOR > VIEWER) then by earliest created
func (m *postgresRepositoryManager) GetOrganizationAnyMembers(ctx context.Context, orgID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	var members []models.WorkspaceMember

	err := m.db.WithContext(ctx).
		Preload("User", "\"deletedAt\" IS NULL").
		Joins("JOIN \"Workspace\" ON \"WorkspaceMember\".\"workspaceId\" = \"Workspace\".id").
		Where("\"Workspace\".\"orgId\" = ?", orgID).
		Where("\"Workspace\".\"deletedAt\" IS NULL").
		Where("\"WorkspaceMember\".\"userId\" != ?", excludeUserID).
		Where("\"WorkspaceMember\".\"deletedAt\" IS NULL").
		Group("\"WorkspaceMember\".id").
		Order("CASE WHEN \"WorkspaceMember\".role = 'OWNER' THEN 0 WHEN \"WorkspaceMember\".role = 'ADMIN' THEN 1 WHEN \"WorkspaceMember\".role = 'EDITOR' THEN 2 WHEN \"WorkspaceMember\".role = 'VIEWER' THEN 3 ELSE 4 END").
		Order("\"WorkspaceMember\".\"createdAt\" ASC").
		Find(&members).Error

	if err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"org_id":          orgID,
			"exclude_user_id": excludeUserID,
		}).Error("Failed to get organization members")
		return nil, fmt.Errorf("failed to get members: %w", err)
	}

	// Filter out members where User wasn't loaded (e.g., deleted users or orphaned foreign keys) and deduplicate
	// The Preload condition already filters deleted users at DB level
	var validMembers []models.WorkspaceMember
	seenUserIDs := make(map[string]bool)

	for _, member := range members {
		if member.User != nil {
			if !seenUserIDs[member.UserID] {
				validMembers = append(validMembers, member)
				seenUserIDs[member.UserID] = true
			}
		}
	}

	return validMembers, nil
}

// GetWorkspaceAdminMembers finds ADMIN/OWNER members in a specific workspace
func (m *postgresRepositoryManager) GetWorkspaceAdminMembers(ctx context.Context, workspaceID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	var members []models.WorkspaceMember

	if err := m.db.WithContext(ctx).
		Preload("User").
		Where("\"workspaceId\" = ?", workspaceID).
		Where("\"userId\" != ?", excludeUserID).
		Where("\"deletedAt\" IS NULL").
		Where("role IN ?", []models.WorkspaceRole{
			models.WorkspaceRoleAdmin,
			models.WorkspaceRoleOwner,
		}).
		Order("CASE WHEN role = 'OWNER' THEN 0 WHEN role = 'ADMIN' THEN 1 ELSE 2 END").
		Order("\"createdAt\" ASC").
		Find(&members).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"workspace_id":    workspaceID,
			"exclude_user_id": excludeUserID,
		}).Error("Failed to get workspace admin members")
		return nil, fmt.Errorf("failed to get workspace admin members: %w", err)
	}

	// Filter out members with deleted users
	var validMembers []models.WorkspaceMember
	for _, member := range members {
		if member.User != nil && member.User.DeletedAt == nil {
			validMembers = append(validMembers, member)
		}
	}

	return validMembers, nil
}

// GetWorkspaceAnyMembers finds any active members in a specific workspace
// Orders by role hierarchy (OWNER > ADMIN > EDITOR > VIEWER) then by earliest created
func (m *postgresRepositoryManager) GetWorkspaceAnyMembers(ctx context.Context, workspaceID string, excludeUserID string) ([]models.WorkspaceMember, error) {
	var members []models.WorkspaceMember

	if err := m.db.WithContext(ctx).
		Preload("User", "\"deletedAt\" IS NULL").
		Where("\"workspaceId\" = ?", workspaceID).
		Where("\"userId\" != ?", excludeUserID).
		Where("\"deletedAt\" IS NULL").
		Order("CASE WHEN role = 'OWNER' THEN 0 WHEN role = 'ADMIN' THEN 1 WHEN role = 'EDITOR' THEN 2 WHEN role = 'VIEWER' THEN 3 ELSE 4 END").
		Order("\"createdAt\" ASC").
		Find(&members).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"workspace_id":    workspaceID,
			"exclude_user_id": excludeUserID,
		}).Error("Failed to get workspace members")
		return nil, fmt.Errorf("failed to get workspace members: %w", err)
	}

	// Filter out members where User wasn't loaded (e.g., deleted users or orphaned foreign keys)
	// The Preload condition already filters deleted users at DB level
	var validMembers []models.WorkspaceMember
	for _, member := range members {
		if member.User != nil {
			validMembers = append(validMembers, member)
		}
	}

	return validMembers, nil
}

// SoftDeleteWorkspaceMembersByUserID soft deletes all workspace memberships for a user
func (m *postgresRepositoryManager) SoftDeleteWorkspaceMembersByUserID(ctx context.Context, userID string) error {
	now := time.Now()

	result := m.db.WithContext(ctx).
		Model(&models.WorkspaceMember{}).
		Where("\"userId\" = ?", userID).
		Where("\"deletedAt\" IS NULL").
		Update("deletedAt", now)

	if result.Error != nil {
		m.logger.WithError(ctx, result.Error).WithFields(logrus.Fields{
			"user_id": userID,
		}).Error("Failed to soft delete workspace members")
		return fmt.Errorf("failed to soft delete workspace members: %w", result.Error)
	}

	m.logger.WithFields(ctx, logrus.Fields{
		"user_id":       userID,
		"deleted_count": result.RowsAffected,
	}).Info("Soft deleted workspace memberships")

	return nil
}

// SoftDeleteWorkspaceInvitesByInviterID soft deletes all workspace invites created by a user
func (m *postgresRepositoryManager) SoftDeleteWorkspaceInvitesByInviterID(ctx context.Context, userID string) error {
	now := time.Now()

	result := m.db.WithContext(ctx).
		Model(&models.WorkspaceInvite{}).
		Where("\"inviterUserId\" = ?", userID).
		Where("\"deletedAt\" IS NULL").
		Update("deletedAt", now)

	if result.Error != nil {
		m.logger.WithError(ctx, result.Error).WithFields(logrus.Fields{
			"user_id": userID,
		}).Error("Failed to soft delete workspace invites")
		return fmt.Errorf("failed to soft delete workspace invites: %w", result.Error)
	}

	m.logger.WithFields(ctx, logrus.Fields{
		"user_id":       userID,
		"deleted_count": result.RowsAffected,
	}).Info("Soft deleted workspace invites")

	return nil
}

// SoftDeleteUser soft deletes a user by setting deletedAt, updating email for uniqueness, and setting status
func (m *postgresRepositoryManager) SoftDeleteUser(ctx context.Context, userID string, deletedEmail string) error {
	now := time.Now()

	updates := map[string]interface{}{
		"deletedAt": &now,
		"email":     deletedEmail,
		"status":    "SUSPENDED", // Using SUSPENDED as it matches the UserStatus enum
	}

	if err := m.db.WithContext(ctx).
		Model(&models.User{}).
		Where("id = ?", userID).
		Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"user_id": userID,
		}).Error("Failed to soft delete user")
		return fmt.Errorf("failed to soft delete user: %w", err)
	}

	m.logger.WithFields(ctx, logrus.Fields{
		"user_id":       userID,
		"deleted_email": deletedEmail,
	}).Info("Soft deleted user")

	return nil
}
