package mocks

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func (_m *RepositoryManager) GetDeletedColumnsByTableID(ctx context.Context, tableID string, since time.Time) ([]models.TableColumn, error) {
	ret := _m.Called(ctx, tableID, since)
	var r0 []models.TableColumn
	if rf, ok := ret.Get(0).(func(context.Context, string, time.Time) []models.TableColumn); ok {
		r0 = rf(ctx, tableID, since)
	} else if ret.Get(0) != nil {
		r0 = ret.Get(0).([]models.TableColumn)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) GetColumnByIDUnscoped(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	ret := _m.Called(ctx, tableID, columnID)
	var r0 *models.TableColumn
	if rf, ok := ret.Get(0).(func(context.Context, string, string) *models.TableColumn); ok {
		r0 = rf(ctx, tableID, columnID)
	} else if ret.Get(0) != nil {
		r0 = ret.Get(0).(*models.TableColumn)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) RestoreTableColumn(ctx context.Context, tableID string, columnID string) error {
	return _m.Called(ctx, tableID, columnID).Error(0)
}

func (_m *RepositoryManager) DeleteAllTableRows(ctx context.Context, tableID string) (int64, error) {
	ret := _m.Called(ctx, tableID)
	return ret.Get(0).(int64), ret.Error(1)
}

func (_m *RepositoryManager) FindRowIDByCellValueNormalized(ctx context.Context, tableID string, columnID string, value interface{}) (string, error) {
	ret := _m.Called(ctx, tableID, columnID, value)
	return ret.String(0), ret.Error(1)
}

func (_m *RepositoryManager) AddSuppressionEntries(ctx context.Context, entries []models.SuppressionList) error {
	return _m.Called(ctx, entries).Error(0)
}

func (_m *RepositoryManager) RemoveSuppressionEntry(ctx context.Context, workspaceID string, entryID string) error {
	return _m.Called(ctx, workspaceID, entryID).Error(0)
}

func (_m *RepositoryManager) ListSuppressionEntries(ctx context.Context, workspaceID string, kind string) ([]models.SuppressionList, error) {
	ret := _m.Called(ctx, workspaceID, kind)
	var r0 []models.SuppressionList
	if ret.Get(0) != nil {
		r0 = ret.Get(0).([]models.SuppressionList)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) IsSuppressed(ctx context.Context, workspaceID string, kind string, value string) (bool, error) {
	ret := _m.Called(ctx, workspaceID, kind, value)
	return ret.Bool(0), ret.Error(1)
}

func (_m *RepositoryManager) CreateTableAlertRule(ctx context.Context, rule *models.TableAlertRule) error {
	return _m.Called(ctx, rule).Error(0)
}

func (_m *RepositoryManager) GetTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) (*models.TableAlertRule, error) {
	ret := _m.Called(ctx, workspaceID, tableID, ruleID)
	var r0 *models.TableAlertRule
	if ret.Get(0) != nil {
		r0 = ret.Get(0).(*models.TableAlertRule)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) ListTableAlertRules(ctx context.Context, workspaceID string, tableID string) ([]models.TableAlertRule, error) {
	ret := _m.Called(ctx, workspaceID, tableID)
	var r0 []models.TableAlertRule
	if ret.Get(0) != nil {
		r0 = ret.Get(0).([]models.TableAlertRule)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) UpdateTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string, updates map[string]interface{}) (*models.TableAlertRule, error) {
	ret := _m.Called(ctx, workspaceID, tableID, ruleID, updates)
	var r0 *models.TableAlertRule
	if ret.Get(0) != nil {
		r0 = ret.Get(0).(*models.TableAlertRule)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) DeleteTableAlertRule(ctx context.Context, workspaceID string, tableID string, ruleID string) error {
	return _m.Called(ctx, workspaceID, tableID, ruleID).Error(0)
}

func (_m *RepositoryManager) RecordTableAlertRuleTrigger(ctx context.Context, workspaceID string, ruleID string, triggeredAt time.Time) error {
	return _m.Called(ctx, workspaceID, ruleID, triggeredAt).Error(0)
}

func (_m *RepositoryManager) CreateTableConfigVersion(ctx context.Context, version *models.TableConfigVersion) error {
	return _m.Called(ctx, version).Error(0)
}

func (_m *RepositoryManager) ListTableConfigVersions(ctx context.Context, workspaceID string, tableID string, limit int) ([]models.TableConfigVersion, error) {
	ret := _m.Called(ctx, workspaceID, tableID, limit)
	var r0 []models.TableConfigVersion
	if ret.Get(0) != nil {
		r0 = ret.Get(0).([]models.TableConfigVersion)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) GetTableConfigVersion(ctx context.Context, workspaceID string, tableID string, versionID string) (*models.TableConfigVersion, error) {
	ret := _m.Called(ctx, workspaceID, tableID, versionID)
	var r0 *models.TableConfigVersion
	if ret.Get(0) != nil {
		r0 = ret.Get(0).(*models.TableConfigVersion)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) GetLatestTableConfigVersionNumber(ctx context.Context, workspaceID string, tableID string) (int, error) {
	ret := _m.Called(ctx, workspaceID, tableID)
	return ret.Int(0), ret.Error(1)
}

func (_m *RepositoryManager) CreateWorkspaceFunction(ctx context.Context, fn *models.WorkspaceFunction) error {
	return _m.Called(ctx, fn).Error(0)
}

func (_m *RepositoryManager) GetWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) (*models.WorkspaceFunction, error) {
	ret := _m.Called(ctx, workspaceID, fnID)
	var r0 *models.WorkspaceFunction
	if ret.Get(0) != nil {
		r0 = ret.Get(0).(*models.WorkspaceFunction)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) GetWorkspaceFunctionBySlug(ctx context.Context, workspaceID string, slug string) (*models.WorkspaceFunction, error) {
	ret := _m.Called(ctx, workspaceID, slug)
	var r0 *models.WorkspaceFunction
	if ret.Get(0) != nil {
		r0 = ret.Get(0).(*models.WorkspaceFunction)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) ListWorkspaceFunctions(ctx context.Context, workspaceID string) ([]models.WorkspaceFunction, error) {
	ret := _m.Called(ctx, workspaceID)
	var r0 []models.WorkspaceFunction
	if ret.Get(0) != nil {
		r0 = ret.Get(0).([]models.WorkspaceFunction)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) UpdateWorkspaceFunction(ctx context.Context, workspaceID string, fnID string, updates map[string]interface{}) (*models.WorkspaceFunction, error) {
	ret := _m.Called(ctx, workspaceID, fnID, updates)
	var r0 *models.WorkspaceFunction
	if ret.Get(0) != nil {
		r0 = ret.Get(0).(*models.WorkspaceFunction)
	}
	return r0, ret.Error(1)
}

func (_m *RepositoryManager) DeleteWorkspaceFunction(ctx context.Context, workspaceID string, fnID string) error {
	return _m.Called(ctx, workspaceID, fnID).Error(0)
}
