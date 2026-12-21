package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func isFullActionRegistryUpdate(action *models.ActionRegistry) bool {
	if action == nil {
		return false
	}

	// Full admin action updates always carry core identifying fields.
	// We use that to distinguish them from targeted partial updates such as
	// ragDescription-only writes, where zero-value bools must not overwrite DB state.
	return action.ActionKey != "" || action.ActionName != "" || action.DisplayName != ""
}

func buildSearchRegexPattern(searchLower string) string {
	escapedSearch := regexp.QuoteMeta(searchLower)
	if strings.HasSuffix(searchLower, "s") && len(searchLower) > 1 {
		singular := strings.TrimSuffix(searchLower, "s")
		escapedSingular := regexp.QuoteMeta(singular)
		return fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSingular, escapedSingular)
	}
	return fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSearch, escapedSearch)
}

func applyActionCRMDirectionFilter(query *gorm.DB, direction string) (*gorm.DB, error) {
	if direction == "" {
		return query, nil
	}

	return query.Where("\"actionLabels\" ->> 'direction' = ?", direction), nil
}

func buildActionSortExpression(sortBy, sortOrder string) (string, bool) {
	switch sortBy {
	case "credit":
		return fmt.Sprintf("(\"pricingConfig\"->'credits'->>'basic')::numeric %s NULLS LAST", strings.ToUpper(sortOrder)), true
	case "displayName", "createdAt", "usageCount":
		return fmt.Sprintf("\"%s\" %s", sortBy, strings.ToUpper(sortOrder)), true
	default:
		return "", false
	}
}

// ==================== ACTION REGISTRY OPERATIONS ====================

// GetActionsList retrieves actions optimized for list view - excludes large/unnecessary fields
func (m *postgresRepositoryManager) GetActionsList(ctx context.Context, filters map[string]interface{}, limit int, skip int, sortBy string, sortOrder string, selectFields ...string) ([]models.ActionRegistry, int, error) {
	var actions []models.ActionRegistry
	var total int64

	query := m.db.WithContext(ctx).Model(&models.ActionRegistry{})

	searchLower := ""
	searchPattern := ""
	if search, ok := filters["search"].(string); ok {
		searchLower = strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" {
			searchPattern = "%" + searchLower + "%"
		}
	}

	// Apply field selection if specified (for minimal responses)
	if len(selectFields) > 0 {
		query = query.Select(selectFields)
	} else {
		// Default behavior: omit large fields
		query = query.Omit("inputParameterSchema", "outputParameterSchema", "actionConfig", "actionKey", "actionName", "type", "version")
	}

	// Apply filters (same logic as GetActions)
	if searchLower != "" {
		// Full-text search handles normalized multi-field matches. ILIKE catches
		// direct substrings, % catches whole-display-name typos, and <% catches
		// typoed words inside longer display names such as "linkdin" -> "LinkedIn
		// Profile Scraper".
		if len(searchLower) >= 3 {
			query = query.Where(
				"\"searchVector\" @@ websearch_to_tsquery('english', ?) OR LOWER(\"displayName\") ILIKE ? OR LOWER(\"displayName\") % ? OR ? <% LOWER(\"displayName\")",
				searchLower, searchPattern, searchLower, searchLower,
			)
		} else {
			// Trigrams are not selective for one- and two-character queries.
			query = query.Where(
				"LOWER(\"displayName\") ILIKE ?",
				searchPattern,
			)
		}
	}

	if packageID, ok := filters["packageId"].(string); ok && packageID != "" {
		query = query.Where("\"packageId\" = ?", packageID)
	}

	if excluded, ok := filters["excludePackageIds"].([]string); ok && len(excluded) > 0 {
		query = query.Where("\"packageId\" NOT IN ?", excluded)
	}

	if categories, ok := filters["categories"].([]string); ok && len(categories) > 0 {
		// Group category OR conditions so they remain scoped with all other filters.
		categoriesQuery := m.db.Where("? = ANY(categories)", categories[0])
		for i := 1; i < len(categories); i++ {
			categoriesQuery = categoriesQuery.Or("? = ANY(categories)", categories[i])
		}
		query = query.Where(categoriesQuery)
	}

	if tags, ok := filters["tags"].([]string); ok && len(tags) > 0 {
		// Case-insensitive tag matching: extract each element from the "tags" array in "actionLabels"
		// and compare using LOWER() so that "gohighlevel" matches "goHighLevel" stored in the DB.
		tagsQuery := m.db.Where(
			`EXISTS (SELECT 1 FROM jsonb_array_elements_text("actionLabels" -> 'tags') t WHERE LOWER(t) = LOWER(?))`,
			tags[0],
		)
		for i := 1; i < len(tags); i++ {
			tagsQuery = tagsQuery.Or(
				`EXISTS (SELECT 1 FROM jsonb_array_elements_text("actionLabels" -> 'tags') t WHERE LOWER(t) = LOWER(?))`,
				tags[i],
			)
		}
		query = query.Where(tagsQuery)
	}

	if dataSemanticTypes, ok := filters["dataSemanticTypes"].([]string); ok && len(dataSemanticTypes) > 0 {
		query = query.Where("\"dataSemanticType\" && ?", dataSemanticTypes)
	}

	if isPublic, ok := filters["isPublic"].(*bool); ok && isPublic != nil {
		query = query.Where("\"isPublic\" = ?", *isPublic)
	}

	if isActive, ok := filters["isActive"].(*bool); ok && isActive != nil {
		query = query.Where("\"isActive\" = ?", *isActive)
	}

	if outputsMultipleResults, ok := filters["outputsMultipleResults"].(*bool); ok && outputsMultipleResults != nil {
		query = query.Where("\"outputsMultipleResults\" = ?", *outputsMultipleResults)
	}

	direction, _ := filters["crmDirection"].(string)
	query, err := applyActionCRMDirectionFilter(query, direction)
	if err != nil {
		return nil, 0, err
	}

	if isFeatured, ok := filters["isFeatured"].(bool); ok && isFeatured {
		// Only featured=true is supported by service semantics.
		// Actions missing actionLabels.isFeatured are treated as non-featured.
		query = query.Where("\"actionLabels\" @> ?", `{"isFeatured": true}`)
	}

	// Count total
	if err := query.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count actions")
		return nil, 0, fmt.Errorf("failed to count actions: %w", err)
	}

	// Apply sorting
	// Build one ORDER BY expression list to preserve ranking precedence.
	orderParts := make([]string, 0)
	orderVars := make([]interface{}, 0)
	addOrderExpr := func(sql string, vars ...interface{}) {
		orderParts = append(orderParts, sql)
		orderVars = append(orderVars, vars...)
	}

	if searchLower != "" {
		addOrderExpr("CASE WHEN LOWER(\"displayName\") = LOWER(?) THEN 1 ELSE 0 END DESC", searchLower)
		addOrderExpr("CASE WHEN LOWER(\"displayName\") LIKE LOWER(? || '%') THEN 1 ELSE 0 END DESC", searchLower)

		if len(searchLower) >= 3 {
			addOrderExpr("ts_rank_cd(\"searchVector\", websearch_to_tsquery('english', ?)) DESC", searchLower)
			addOrderExpr("GREATEST(word_similarity(?, LOWER(\"displayName\")), similarity(LOWER(\"displayName\"), ?)) DESC", searchLower, searchLower)
		}
	}

	sortOrderLower := strings.ToLower(strings.TrimSpace(sortOrder))
	if sortOrderLower != "asc" && sortOrderLower != "desc" {
		sortOrderLower = "asc"
	}

	if sortExpression, ok := buildActionSortExpression(sortBy, sortOrderLower); ok {
		addOrderExpr(sortExpression)
	}

	// Deterministic final tie-breaker
	addOrderExpr("\"id\" ASC")

	if len(orderParts) > 0 {
		query = query.Clauses(clause.OrderBy{
			Expression: clause.Expr{
				SQL:                strings.Join(orderParts, ", "),
				Vars:               orderVars,
				WithoutParentheses: true,
			},
		})
	}

	// Apply pagination and fetch results
	if err := query.Offset(skip).Limit(limit).Find(&actions).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get actions list")
		return nil, 0, fmt.Errorf("failed to get actions list: %w", err)
	}

	return actions, int(total), nil
}

// ErrActionNotFound is the error of GetActionByID for an id with no action. Callers also compare
// its text, so keep it.
var ErrActionNotFound = errors.New("action not found")

func (m *postgresRepositoryManager) GetActionByID(ctx context.Context, id string) (*models.ActionRegistry, error) {
	startTime := time.Now()
	cacheKey := fmt.Sprintf("actionid:%s", id)

	// Try to get from Redis cache first
	var cached string
	cached, err := m.redisClient.Get(ctx, cacheKey)
	if err == nil && cached != "" {
		var action models.ActionRegistry
		if err := json.Unmarshal([]byte(cached), &action); err == nil {
			// A cache entry with PackageID set but no Package attached is internally
			// inconsistent (Preload("Package") on the DB path below always populates
			// both together, or neither) — trust neither: treat it as invalid and
			// fall through to a fresh DB fetch + re-cache rather than silently
			// serving package-dependent callers (e.g. the RichAPI zero-credit gate)
			// a nil Package indefinitely for the rest of this cache entry's TTL.
			if action.PackageID == nil || action.Package != nil {
				m.logger.WithFields(ctx, map[string]interface{}{
					"action_id":   id,
					"source":      "redis_cache",
					"duration_ms": time.Since(startTime).Milliseconds(),
				}).Debug("Retrieved ActionRegistry from Redis cache")
				return &action, nil
			}
			m.logger.WithFields(ctx, map[string]interface{}{
				"action_id":  id,
				"package_id": *action.PackageID,
			}).Warn("Cached ActionRegistry has packageId but no Package - treating cache as stale, refetching from DB")
		}
	}

	// Not in cache or unmarshal failed, get from DB
	m.logger.WithFields(ctx, map[string]interface{}{
		"action_id": id,
	}).Debug("Cache miss, fetching ActionRegistry from DB")

	var action models.ActionRegistry
	dbStartTime := time.Now()
	if err := m.db.WithContext(ctx).Preload("Package").Where("id = ?", id).First(&action).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, ErrActionNotFound
		}
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_id":   id,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to get action by ID from DB")
		return nil, fmt.Errorf("failed to get action by ID: %w", err)
	}

	// Store in Redis for future use
	if data, err := json.Marshal(action); err == nil {
		if err := m.redisClient.Set(ctx, cacheKey, string(data), defaultCacheTTL); err != nil {
			m.logger.WithError(ctx, err).Warn("Failed to cache ActionRegistry in Redis")
		} else {
			m.logger.WithFields(ctx, map[string]interface{}{
				"action_id":         id,
				"source":            "db",
				"db_duration_ms":    time.Since(dbStartTime).Milliseconds(),
				"total_duration_ms": time.Since(startTime).Milliseconds(),
			}).Debug("Retrieved ActionRegistry from DB and cached in Redis")
		}
	}

	return &action, nil
}

// GetActionsByIDs retrieves multiple actions by their IDs
func (m *postgresRepositoryManager) GetActionsByIDs(ctx context.Context, ids []string) ([]models.ActionRegistry, error) {
	if len(ids) == 0 {
		return []models.ActionRegistry{}, nil
	}

	var actions []models.ActionRegistry
	if err := m.db.WithContext(ctx).Preload("Package").Where("id IN ?", ids).Find(&actions).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get actions by IDs")
		return nil, fmt.Errorf("failed to get actions by IDs: %w", err)
	}

	return actions, nil
}

// GetActionsByKeys retrieves multiple actions by their actionKey values
func (m *postgresRepositoryManager) GetActionsByKeys(ctx context.Context, keys []string) ([]models.ActionRegistry, error) {
	if len(keys) == 0 {
		return []models.ActionRegistry{}, nil
	}

	var actions []models.ActionRegistry
	if err := m.getDB(ctx).Preload("Package").Where("\"actionKey\" IN ?", keys).Find(&actions).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get actions by keys")
		return nil, fmt.Errorf("failed to get actions by keys: %w", err)
	}

	return actions, nil
}

// CreateAction creates a new action in the ActionRegistry table
func (m *postgresRepositoryManager) CreateAction(ctx context.Context, action *models.ActionRegistry) error {
	startTime := time.Now()

	// Check for duplicate actionKey
	var existingAction models.ActionRegistry
	err := m.getDB(ctx).Where("\"actionKey\" = ?", action.ActionKey).First(&existingAction).Error
	if err == nil {
		// Action with this actionKey already exists
		m.logger.WithFields(ctx, map[string]interface{}{
			"action_key":  action.ActionKey,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Warn("Attempted to create action with duplicate actionKey")
		return fmt.Errorf("action with actionKey '%s' already exists", action.ActionKey)
	}
	if err != gorm.ErrRecordNotFound {
		// Some other database error occurred
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_key":  action.ActionKey,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to check for duplicate actionKey")
		return fmt.Errorf("failed to check for duplicate actionKey: %w", err)
	}

	// Create the action
	if err := m.getDB(ctx).Create(action).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_key":  action.ActionKey,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to create action")
		return fmt.Errorf("failed to create action: %w", err)
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"action_id":   action.ID,
		"action_key":  action.ActionKey,
		"duration_ms": time.Since(startTime).Milliseconds(),
	}).Info("Successfully created action in ActionRegistry")

	return nil
}

// UpdateAction updates an existing action in the ActionRegistry table
func (m *postgresRepositoryManager) UpdateAction(ctx context.Context, id string, action *models.ActionRegistry) error {
	startTime := time.Now()

	// Check if action exists
	var existingAction models.ActionRegistry
	if err := m.getDB(ctx).Where("id = ?", id).First(&existingAction).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("action not found")
		}
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_id":   id,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to check if action exists")
		return fmt.Errorf("failed to check if action exists: %w", err)
	}

	// Check for duplicate actionKey if it's being changed
	if action.ActionKey != existingAction.ActionKey {
		var duplicateAction models.ActionRegistry
		err := m.getDB(ctx).Where("\"actionKey\" = ? AND id != ?", action.ActionKey, id).First(&duplicateAction).Error
		if err == nil {
			// Action with this actionKey already exists
			m.logger.WithFields(ctx, map[string]interface{}{
				"action_key":  action.ActionKey,
				"duration_ms": time.Since(startTime).Milliseconds(),
			}).Warn("Attempted to update action with duplicate actionKey")
			return fmt.Errorf("action with actionKey '%s' already exists", action.ActionKey)
		}
		if err != gorm.ErrRecordNotFound {
			// Some other database error occurred
			m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"action_key":  action.ActionKey,
				"duration_ms": time.Since(startTime).Milliseconds(),
			}).Error("Failed to check for duplicate actionKey")
			return fmt.Errorf("failed to check for duplicate actionKey: %w", err)
		}
	}

	// Update the action. Full admin updates should persist zero-value booleans like
	// isPublic=false and isActive=false, while targeted partial updates should keep
	// GORM's default "non-zero fields only" behavior.
	query := m.getDB(ctx).Model(&models.ActionRegistry{}).Where("id = ?", id)
	if isFullActionRegistryUpdate(action) {
		query = query.Select("*").Omit("ID", "CreatedAt", "Package")
	}

	if err := query.Updates(action).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"action_id":   id,
			"action_key":  action.ActionKey,
			"duration_ms": time.Since(startTime).Milliseconds(),
		}).Error("Failed to update action")
		return fmt.Errorf("failed to update action: %w", err)
	}

	// Invalidate cache (skip inside an uncommitted transaction; caller invalidates post-commit)
	if !m.hasActiveTx(ctx) && m.redisClient != nil {
		cacheKey := fmt.Sprintf("actionid:%s", id)
		if err := m.redisClient.Del(ctx, cacheKey); err != nil {
			m.logger.WithError(ctx, err).Warn("Failed to delete action cache from Redis")
		}
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"action_id":   id,
		"action_key":  action.ActionKey,
		"duration_ms": time.Since(startTime).Milliseconds(),
	}).Info("Successfully updated action in ActionRegistry")

	return nil
}
