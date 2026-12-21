package services

import (
	"context"
	"fmt"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// ==================== ORGANIZATION OPERATIONS ====================

// callerOrganizationRoles returns the roles userID holds in the workspaces of the
// organization. It is empty when the user belongs to none of them.
func (s *service) callerOrganizationRoles(ctx context.Context, userID, orgID string) ([]models.WorkspaceRole, error) {
	workspaces, err := s.repo.GetAllWorkspacesByUserId(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list user workspaces: %w", err)
	}
	var workspaceIDs []string
	for _, workspace := range workspaces {
		if workspace.OrgID == orgID {
			workspaceIDs = append(workspaceIDs, workspace.ID)
		}
	}
	rolesByWorkspace, err := s.repo.GetWorkspaceMemberRolesByWorkspaceIDs(ctx, userID, workspaceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to load member roles: %w", err)
	}
	roles := make([]models.WorkspaceRole, 0, len(rolesByWorkspace))
	for _, role := range rolesByWorkspace {
		roles = append(roles, role)
	}
	return roles, nil
}

// requireOrganizationAccess lets the caller through only when they belong to a workspace
// of the organization. With adminOnly the role in one of those workspaces must be owner or
// admin. A caller outside the organization gets "not found", the same answer as for an
// organization that does not exist.
func (s *service) requireOrganizationAccess(ctx context.Context, userID, orgID string, adminOnly bool) error {
	roles, err := s.callerOrganizationRoles(ctx, userID, orgID)
	if err != nil {
		return err
	}
	if len(roles) == 0 {
		return fmt.Errorf("organization not found")
	}
	if !adminOnly {
		return nil
	}
	for _, role := range roles {
		if role == models.WorkspaceRoleOwner || role == models.WorkspaceRoleAdmin {
			return nil
		}
	}
	return backenderr.NewForbiddenError("Only an owner or admin can change the organization", nil)
}

// GetOrganizationByID retrieves an organization by its ID for a member of that organization
func (s *service) GetOrganizationByID(ctx context.Context, userID, id string) (*models.Organization, error) {
	if err := s.requireOrganizationAccess(ctx, userID, id, false); err != nil {
		return nil, err
	}

	org, err := s.repo.GetOrganizationByID(ctx, id)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"organization_id": id,
		}).Error("Failed to get organization by ID")
		return nil, err
	}

	return org, nil
}

// UpdateOrganization updates an organization with the provided data. The caller must be an
// owner or admin of a workspace in the organization.
func (s *service) UpdateOrganization(ctx context.Context, userID, id string, req *requests.UpdateOrganizationRequest) (*models.Organization, error) {
	if err := s.requireOrganizationAccess(ctx, userID, id, true); err != nil {
		return nil, err
	}

	// Build updates map based on provided fields
	updates := make(map[string]interface{})

	if req.Name != "" {
		updates["name"] = req.Name
	}

	if req.Slug != "" {
		// Check if slug is already taken by another organization
		existingOrg, err := s.repo.GetOrganizationBySlug(ctx, req.Slug)
		if err == nil && existingOrg != nil && existingOrg.ID != id {
			s.logger.WithFields(ctx, logrus.Fields{
				"organization_id": id,
				"slug":            req.Slug,
				"existing_org_id": existingOrg.ID,
			}).Warn("Slug already taken by another organization")
			return nil, fmt.Errorf("slug '%s' is already taken", req.Slug)
		}
		updates["slug"] = req.Slug
	}

	// Perform the update
	updatedOrg, err := s.repo.UpdateOrganization(ctx, id, updates)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"organization_id": id,
			"updates":         updates,
		}).Error("Failed to update organization")
		return nil, err
	}

	s.logger.WithFields(ctx, logrus.Fields{
		"organization_id": id,
		"updates":         updates,
	}).Info("Organization updated successfully")

	return updatedOrg, nil
}
