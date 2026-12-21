package data

import (
	"context"
	"fmt"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==================== ORGANIZATION OPERATIONS ====================
func (m *postgresRepositoryManager) CreateOrganization(ctx context.Context, org *models.Organization) error {
	if err := m.getDB(ctx).Create(org).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create organization")
		return fmt.Errorf("failed to create organization: %w", err)
	}
	return nil
}

// GetOrganizationByID retrieves an organization by its ID
func (m *postgresRepositoryManager) GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error) {
	var org models.Organization

	if err := m.getDB(ctx).
		Where("id = ?", id).
		First(&org).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			m.logger.WithFields(ctx, logrus.Fields{
				"organization_id": id,
			}).Warn("Organization not found")
			return nil, fmt.Errorf("organization not found")
		}
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"organization_id": id,
		}).Error("Failed to get organization by ID")
		return nil, fmt.Errorf("failed to get organization: %w", err)
	}

	return &org, nil
}

// GetOrganizationByIDForUpdate loads an organization and locks its row until the surrounding
// transaction ends, serializing concurrent workspace provisioning.
func (m *postgresRepositoryManager) GetOrganizationByIDForUpdate(ctx context.Context, id string) (*models.Organization, error) {
	var org models.Organization
	if err := m.getDB(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&org).Error; err != nil {
		return nil, fmt.Errorf("failed to lock organization: %w", err)
	}
	return &org, nil
}

// GetOrganizationByUserID retrieves an organization by its owner user ID
func (m *postgresRepositoryManager) GetOrganizationByUserID(ctx context.Context, userID string) (*models.Organization, error) {
	var org models.Organization

	if err := m.db.WithContext(ctx).
		Where("\"userId\" = ?", userID).
		First(&org).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			m.logger.WithFields(ctx, logrus.Fields{
				"user_id": userID,
			}).Warn("Organization not found for user")
			return nil, fmt.Errorf("organization not found for user")
		}
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"user_id": userID,
		}).Error("Failed to get organization by user ID")
		return nil, fmt.Errorf("failed to get organization: %w", err)
	}

	return &org, nil
}

// GetOrganizationBySlug retrieves an organization by its slug
func (m *postgresRepositoryManager) GetOrganizationBySlug(ctx context.Context, slug string) (*models.Organization, error) {
	var org models.Organization

	if err := m.getDB(ctx).
		Where("slug = ?", slug).
		First(&org).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// The slug can be an email address, so it is not logged.
			return nil, fmt.Errorf("organization not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get organization by slug")
		return nil, fmt.Errorf("failed to get organization: %w", err)
	}

	return &org, nil
}

// UpdateOrganization updates an organization with the provided fields
func (m *postgresRepositoryManager) UpdateOrganization(ctx context.Context, id string, updates map[string]interface{}) (*models.Organization, error) {
	var org models.Organization

	// First, check if organization exists
	if err := m.getDB(ctx).Where("id = ?", id).First(&org).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			m.logger.WithFields(ctx, logrus.Fields{
				"organization_id": id,
			}).Warn("Organization not found for update")
			return nil, fmt.Errorf("organization not found")
		}
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"organization_id": id,
		}).Error("Failed to find organization for update")
		return nil, fmt.Errorf("failed to find organization: %w", err)
	}

	// Update the organization
	if err := m.getDB(ctx).Model(&org).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"organization_id": id,
			"updates":         updates,
		}).Error("Failed to update organization")
		return nil, fmt.Errorf("failed to update organization: %w", err)
	}

	// Reload the organization to get updated values
	if err := m.getDB(ctx).Where("id = ?", id).First(&org).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"organization_id": id,
		}).Error("Failed to reload organization after update")
		return nil, fmt.Errorf("failed to reload organization: %w", err)
	}

	return &org, nil
}

// AdminListUsers returns a paginated list of non-deleted users with optional search on email/name.
func (m *postgresRepositoryManager) AdminListUsers(ctx context.Context, search string, page int, limit int) ([]models.User, int64, error) {
	var users []models.User
	var total int64

	q := m.db.WithContext(ctx).Model(&models.User{}).Where("\"deletedAt\" IS NULL")

	if search != "" {
		like := "%" + search + "%"
		q = q.Where("email ILIKE ? OR \"firstName\" ILIKE ? OR \"lastName\" ILIKE ?", like, like, like)
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count users: %w", err)
	}

	offset := (page - 1) * limit
	if err := q.Order("\"createdAt\" DESC").Offset(offset).Limit(limit).Find(&users).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list users: %w", err)
	}

	return users, total, nil
}
