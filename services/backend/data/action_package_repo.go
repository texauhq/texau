package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== PACKAGE OPERATIONS ====================

// GetPackages retrieves packages with filtering, pagination, and sorting
func (m *postgresRepositoryManager) GetPackages(ctx context.Context, filters map[string]interface{}, limit int, skip int, sortBy string, sortOrder string, selectFields ...string) ([]models.ActionPackage, int, error) {
	var packages []models.ActionPackage
	var total int64

	// Build base query
	query := m.db.WithContext(ctx).Model(&models.ActionPackage{})

	// Apply field selection if specified (for minimal responses)
	if len(selectFields) > 0 {
		query = query.Select(selectFields)
	}

	// Apply filters
	if search, ok := filters["search"].(string); ok && search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower == "" {
			// Skip empty search after trimming
		} else {
			searchPattern := "%" + searchLower + "%"
			regexPattern := buildSearchRegexPattern(searchLower)

			// Fuzzy search using PostgreSQL trigram similarity (for queries with 3+ chars)
			// Searches across packageKey, displayName, and description fields
			if len(searchLower) >= 3 {
				// Enable fuzzy search for longer queries
				// word_similarity: finds the search term within the target string
				// similarity: compares entire strings
				query = query.Where(
					"LOWER(\"packageKey\") ILIKE ? OR LOWER(\"displayName\") ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(\"packageKey\") ~* ? OR LOWER(\"displayName\") ~* ? OR LOWER(description) ~* ? OR "+
						"word_similarity(?, LOWER(\"packageKey\")) > 0.3 OR word_similarity(?, LOWER(\"displayName\")) > 0.3 OR word_similarity(?, LOWER(description)) > 0.3 OR "+
						"similarity(LOWER(\"packageKey\"), ?) > 0.3 OR similarity(LOWER(\"displayName\"), ?) > 0.3 OR similarity(LOWER(description), ?) > 0.3",
					searchPattern, searchPattern, searchPattern,
					regexPattern, regexPattern, regexPattern,
					searchLower, searchLower, searchLower,
					searchLower, searchLower, searchLower,
				)
			} else {
				// For short queries (1-2 chars), use only exact and regex matching
				query = query.Where(
					"LOWER(\"packageKey\") ILIKE ? OR LOWER(\"displayName\") ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(\"packageKey\") ~* ? OR LOWER(\"displayName\") ~* ? OR LOWER(description) ~* ?",
					searchPattern, searchPattern, searchPattern,
					regexPattern, regexPattern, regexPattern,
				)
			}
		}
	}

	if categories, ok := filters["categories"].([]string); ok && len(categories) > 0 {
		// Use ANY operator for array overlap - works with GORM parameterization
		query = query.Where("? = ANY(categories)", categories[0])
		for i := 1; i < len(categories); i++ {
			query = query.Or("? = ANY(categories)", categories[i])
		}
	}

	if isActive, ok := filters["isActive"].(bool); ok {
		query = query.Where("\"isActive\" = ?", isActive)
	}

	if isSystemPackage, ok := filters["isSystemPackage"].(bool); ok {
		query = query.Where("\"isSystemPackage\" = ?", isSystemPackage)
	}

	// Count total matching records
	if err := query.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count packages")
		return nil, 0, fmt.Errorf("failed to count packages: %w", err)
	}

	// Apply sorting
	// If search is present (and 3+ chars), prioritize results by relevance across all searchable fields
	if search, ok := filters["search"].(string); ok && search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" && len(searchLower) >= 3 {
			// Sort by relevance: use GREATEST of word_similarity and similarity across packageKey, displayName, and description
			// This ensures best matches appear first regardless of which field matched
			query = query.Order(gorm.Expr(
				"GREATEST("+
					"word_similarity(?, LOWER(\"packageKey\")), word_similarity(?, LOWER(\"displayName\")), word_similarity(?, LOWER(description)), "+
					"similarity(LOWER(\"packageKey\"), ?), similarity(LOWER(\"displayName\"), ?), similarity(LOWER(description), ?)"+
					") DESC",
				searchLower, searchLower, searchLower,
				searchLower, searchLower, searchLower,
			))
		}
	}
	orderClause := fmt.Sprintf("\"%s\" %s", sortBy, sortOrder)
	query = query.Order(orderClause)

	// Apply pagination
	query = query.Limit(limit).Offset(skip)

	// Execute query
	if err := query.Find(&packages).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get packages")
		return nil, 0, fmt.Errorf("failed to get packages: %w", err)
	}

	return packages, int(total), nil
}

// CreatePackage creates a new package in the ActionPackage table
func (m *postgresRepositoryManager) CreatePackage(ctx context.Context, pkg *models.ActionPackage) error {
	startTime := time.Now()

	// Check for duplicate packageKey
	var existingPkg models.ActionPackage
	err := m.getDB(ctx).Where("\"packageKey\" = ?", pkg.PackageKey).First(&existingPkg).Error
	if err == nil {
		// Package with this packageKey already exists
		m.logger.WithFields(ctx, map[string]interface{}{
			"package_key": pkg.PackageKey,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Warn("Attempted to create package with duplicate packageKey")
		return fmt.Errorf("package with packageKey '%s' already exists", pkg.PackageKey)
	}
	if err != gorm.ErrRecordNotFound {
		// Some other database error occurred
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_key": pkg.PackageKey,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to check for duplicate packageKey")
		return fmt.Errorf("failed to check for duplicate packageKey: %w", err)
	}

	// Create the package
	if err := m.getDB(ctx).Create(pkg).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_key": pkg.PackageKey,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to create package")
		return fmt.Errorf("failed to create package: %w", err)
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"package_id":  pkg.ID,
		"package_key": pkg.PackageKey,
		"duration_ms": time.Since(startTime).Milliseconds(),
	}).Info("Successfully created package in ActionPackage")

	return nil
}

// UpdatePackage updates an existing package in the ActionPackage table
func (m *postgresRepositoryManager) UpdatePackage(ctx context.Context, id string, updates map[string]interface{}) error {
	startTime := time.Now()

	// Check if package exists
	var existingPkg models.ActionPackage
	if err := m.getDB(ctx).Where("id = ?", id).First(&existingPkg).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("package not found")
		}
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_id":  id,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to check if package exists")
		return fmt.Errorf("failed to check if package exists: %w", err)
	}

	// Check for duplicate packageKey if it's being changed
	if newPackageKey, ok := updates["packageKey"].(string); ok && newPackageKey != existingPkg.PackageKey {
		var duplicatePkg models.ActionPackage
		err := m.getDB(ctx).Where("\"packageKey\" = ? AND id != ?", newPackageKey, id).First(&duplicatePkg).Error
		if err == nil {
			// Package with this packageKey already exists
			m.logger.WithFields(ctx, map[string]interface{}{
				"package_key": newPackageKey,
				"duration_ms": time.Since(startTime).Milliseconds(),
			}).Warn("Attempted to update package with duplicate packageKey")
			return fmt.Errorf("package with packageKey '%s' already exists", newPackageKey)
		}
		if err != gorm.ErrRecordNotFound {
			// Some other database error occurred
			m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"package_key": newPackageKey,
				"duration_ms": time.Since(startTime).Milliseconds(),
			}).Error("Failed to check for duplicate packageKey")
			return fmt.Errorf("failed to check for duplicate packageKey: %w", err)
		}
	}

	// Update the package
	if err := m.getDB(ctx).Model(&models.ActionPackage{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"package_id":  id,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to update package")
		return fmt.Errorf("failed to update package: %w", err)
	}

	// Invalidate cache (skip inside an uncommitted transaction; caller invalidates post-commit)
	if !m.hasActiveTx(ctx) && m.redisClient != nil {
		cacheKey := fmt.Sprintf("packageid:%s", id)
		if err := m.redisClient.Del(ctx, cacheKey); err != nil {
			m.logger.WithError(ctx, err).Warn("Failed to delete package cache from Redis")
		}
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"package_id":  id,
		"duration_ms": time.Since(startTime).Milliseconds(),
	}).Info("Successfully updated package in ActionPackage")

	return nil
}
