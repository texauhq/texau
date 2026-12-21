package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (m *postgresRepositoryManager) CreateTableAlertRule(ctx context.Context, rule *models.TableAlertRule) error {
	if rule == nil {
		return fmt.Errorf("rule is required")
	}
	rule.CreditsCost = 0
	if err := m.getDB(ctx).Create(rule).Error; err != nil {
		return fmt.Errorf("failed to create table alert rule: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) (*models.TableAlertRule, error) {
	var rule models.TableAlertRule
	err := m.getDB(ctx).
		Where("id = ? AND \"workspaceId\" = ? AND \"tableInstanceId\" = ?", ruleID, workspaceID, tableID).
		First(&rule).Error
	if err != nil {
		return nil, err
	}
	return &rule, nil
}

func (m *postgresRepositoryManager) ListTableAlertRules(ctx context.Context, workspaceID string, tableID string) ([]models.TableAlertRule, error) {
	var rules []models.TableAlertRule
	err := m.getDB(ctx).
		Where("\"workspaceId\" = ? AND \"tableInstanceId\" = ?", workspaceID, tableID).
		Order("\"createdAt\" DESC").
		Find(&rules).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list table alert rules: %w", err)
	}
	return rules, nil
}

func (m *postgresRepositoryManager) UpdateTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string, updates map[string]interface{}) (*models.TableAlertRule, error) {
	if updates == nil {
		updates = map[string]interface{}{}
	}
	// Enforce zero-credit invariant on every update.
	updates["creditsCost"] = 0
	updates["updatedAt"] = time.Now().UTC()

	res := m.getDB(ctx).Model(&models.TableAlertRule{}).
		Where("id = ? AND \"workspaceId\" = ? AND \"tableInstanceId\" = ?", ruleID, workspaceID, tableID).
		Updates(updates)
	if res.Error != nil {
		return nil, fmt.Errorf("failed to update table alert rule: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return m.GetTableAlertRule(ctx, workspaceID, tableID, ruleID)
}

func (m *postgresRepositoryManager) DeleteTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) error {
	res := m.getDB(ctx).
		Where("id = ? AND \"workspaceId\" = ? AND \"tableInstanceId\" = ?", ruleID, workspaceID, tableID).
		Delete(&models.TableAlertRule{})
	if res.Error != nil {
		return fmt.Errorf("failed to delete table alert rule: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *postgresRepositoryManager) RecordTableAlertRuleTrigger(ctx context.Context, workspaceID string, ruleID string, triggeredAt time.Time) error {
	return m.getDB(ctx).Model(&models.TableAlertRule{}).
		Where("id = ? AND \"workspaceId\" = ?", ruleID, workspaceID).
		Updates(map[string]interface{}{
			"lastTriggeredAt": triggeredAt.UTC(),
			"triggerCount":    gorm.Expr("\"triggerCount\" + 1"),
			"updatedAt":       triggeredAt.UTC(),
		}).Error
}

func (m *postgresRepositoryManager) CreateTableConfigVersion(ctx context.Context, version *models.TableConfigVersion) error {
	if version == nil {
		return fmt.Errorf("version is required")
	}
	if err := m.getDB(ctx).Create(version).Error; err != nil {
		return fmt.Errorf("failed to create table config version: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) ListTableConfigVersions(ctx context.Context, workspaceID string, tableID string, limit int) ([]models.TableConfigVersion, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	var versions []models.TableConfigVersion
	err := m.getDB(ctx).
		Where("\"workspaceId\" = ? AND \"tableInstanceId\" = ?", workspaceID, tableID).
		Order("\"versionNumber\" DESC").
		Limit(limit).
		Find(&versions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list table config versions: %w", err)
	}
	return versions, nil
}

func (m *postgresRepositoryManager) GetTableConfigVersion(ctx context.Context, workspaceID string, tableID string, versionID string) (*models.TableConfigVersion, error) {
	var version models.TableConfigVersion
	err := m.getDB(ctx).
		Where("id = ? AND \"workspaceId\" = ? AND \"tableInstanceId\" = ?", versionID, workspaceID, tableID).
		First(&version).Error
	if err != nil {
		return nil, err
	}
	return &version, nil
}

func (m *postgresRepositoryManager) GetLatestTableConfigVersionNumber(ctx context.Context, workspaceID string, tableID string) (int, error) {
	// Lock the parent TableInstance row within the active transaction to serialize version numbering.
	var lockID string
	if err := m.getDB(ctx).Raw(`SELECT id FROM "TableInstance" WHERE id = ? AND "workspaceId" = ? FOR UPDATE`, tableID, workspaceID).Scan(&lockID).Error; err != nil {
		return 0, fmt.Errorf("failed to lock table instance for versioning: %w", err)
	}

	var maxVer *int
	err := m.getDB(ctx).Model(&models.TableConfigVersion{}).
		Select("MAX(\"versionNumber\")").
		Where("\"workspaceId\" = ? AND \"tableInstanceId\" = ?", workspaceID, tableID).
		Scan(&maxVer).Error
	if err != nil {
		return 0, fmt.Errorf("failed to get latest table config version number: %w", err)
	}
	if maxVer == nil {
		return 0, nil
	}
	return *maxVer, nil
}

func (m *postgresRepositoryManager) CreateWorkspaceFunction(ctx context.Context, fn *models.WorkspaceFunction) error {
	if fn == nil {
		return fmt.Errorf("workspace function is required")
	}
	fn.Slug = strings.ToLower(strings.TrimSpace(fn.Slug))
	if err := m.getDB(ctx).Create(fn).Error; err != nil {
		return fmt.Errorf("failed to create workspace function: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) (*models.WorkspaceFunction, error) {
	var fn models.WorkspaceFunction
	query := m.getDB(ctx).Where("id = ? AND \"workspaceId\" = ?", fnID, workspaceID)
	// Serialize transactional step updates so masked headers resolve against the latest row.
	if _, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.First(&fn).Error
	if err != nil {
		return nil, err
	}
	return &fn, nil
}

func (m *postgresRepositoryManager) GetWorkspaceFunctionBySlug(ctx context.Context, workspaceID string, slug string) (*models.WorkspaceFunction, error) {
	var fn models.WorkspaceFunction
	err := m.getDB(ctx).
		Where("\"workspaceId\" = ? AND LOWER(slug) = ?", workspaceID, strings.ToLower(strings.TrimSpace(slug))).
		First(&fn).Error
	if err != nil {
		return nil, err
	}
	return &fn, nil
}

func (m *postgresRepositoryManager) ListWorkspaceFunctions(ctx context.Context, workspaceID string) ([]models.WorkspaceFunction, error) {
	var fns []models.WorkspaceFunction
	err := m.getDB(ctx).
		Where("\"workspaceId\" = ?", workspaceID).
		Order("\"createdAt\" DESC").
		Find(&fns).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list workspace functions: %w", err)
	}
	return fns, nil
}

func (m *postgresRepositoryManager) UpdateWorkspaceFunction(ctx context.Context, workspaceID string, fnID string, updates map[string]interface{}) (*models.WorkspaceFunction, error) {
	if updates == nil {
		updates = map[string]interface{}{}
	}
	updates["updatedAt"] = time.Now().UTC()
	res := m.getDB(ctx).Model(&models.WorkspaceFunction{}).
		Where("id = ? AND \"workspaceId\" = ?", fnID, workspaceID).
		Updates(updates)
	if res.Error != nil {
		return nil, fmt.Errorf("failed to update workspace function: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return m.GetWorkspaceFunction(ctx, workspaceID, fnID)
}

func (m *postgresRepositoryManager) DeleteWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) error {
	res := m.getDB(ctx).
		Where("id = ? AND \"workspaceId\" = ?", fnID, workspaceID).
		Delete(&models.WorkspaceFunction{})
	if res.Error != nil {
		return fmt.Errorf("failed to delete workspace function: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
