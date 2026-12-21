package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type alertRuleMockRepo struct {
	nopRepo
	tables   map[string]*models.TableInstance
	rules    map[string]*models.TableAlertRule
	triggers []string
}

func newAlertRuleMockRepo() *alertRuleMockRepo {
	return &alertRuleMockRepo{
		tables: make(map[string]*models.TableInstance),
		rules:  make(map[string]*models.TableAlertRule),
	}
}

func (r *alertRuleMockRepo) GetTableByID(_ context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	t, ok := r.tables[id]
	if !ok || t.WorkspaceID != workspaceID {
		return nil, errors.New("table not found")
	}
	return t, nil
}

func (r *alertRuleMockRepo) CreateTableAlertRule(_ context.Context, rule *models.TableAlertRule) error {
	if rule.ID == "" {
		rule.ID = "rule-" + rule.Name
	}
	rule.CreditsCost = 0
	cp := *rule
	r.rules[rule.ID] = &cp
	return nil
}

func (r *alertRuleMockRepo) GetTableAlertRule(_ context.Context, workspaceID string, tableID string, ruleID string) (*models.TableAlertRule, error) {
	rule, ok := r.rules[ruleID]
	if !ok || rule.WorkspaceID != workspaceID || rule.TableInstanceID != tableID {
		return nil, errors.New("rule not found")
	}
	cp := *rule
	return &cp, nil
}

func (r *alertRuleMockRepo) ListTableAlertRules(_ context.Context, workspaceID string, tableID string) ([]models.TableAlertRule, error) {
	var out []models.TableAlertRule
	for _, rule := range r.rules {
		if rule.WorkspaceID == workspaceID && rule.TableInstanceID == tableID {
			out = append(out, *rule)
		}
	}
	return out, nil
}

func (r *alertRuleMockRepo) UpdateTableAlertRule(_ context.Context, workspaceID string, tableID string, ruleID string, updates map[string]interface{}) (*models.TableAlertRule, error) {
	rule, ok := r.rules[ruleID]
	if !ok || rule.WorkspaceID != workspaceID || rule.TableInstanceID != tableID {
		return nil, errors.New("rule not found")
	}
	if name, ok := updates["name"].(string); ok {
		rule.Name = name
	}
	if enabled, ok := updates["enabled"].(bool); ok {
		rule.Enabled = enabled
	}
	rule.CreditsCost = 0
	cp := *rule
	return &cp, nil
}

func (r *alertRuleMockRepo) DeleteTableAlertRule(_ context.Context, workspaceID string, tableID string, ruleID string) error {
	rule, ok := r.rules[ruleID]
	if !ok || rule.WorkspaceID != workspaceID || rule.TableInstanceID != tableID {
		return errors.New("rule not found")
	}
	delete(r.rules, ruleID)
	return nil
}

func (r *alertRuleMockRepo) RecordTableAlertRuleTrigger(_ context.Context, workspaceID string, ruleID string, triggeredAt time.Time) error {
	rule, ok := r.rules[ruleID]
	if !ok || rule.WorkspaceID != workspaceID {
		return errors.New("rule not found")
	}
	rule.TriggerCount++
	rule.LastTriggeredAt = &triggeredAt
	r.triggers = append(r.triggers, ruleID)
	return nil
}

func newAlertTestService(repo *alertRuleMockRepo) *service {
	return &service{
		repo: repo,
	}
}

func TestTableAlertRule_CreateEnforcesZeroCreditAndWorkspaceIsolation(t *testing.T) {
	repo := newAlertRuleMockRepo()
	repo.tables["tbl-1"] = &models.TableInstance{ID: "tbl-1", WorkspaceID: "ws-1", Name: "Leads"}
	svc := newAlertTestService(repo)
	ctx := context.Background()

	// Cross-workspace creation must fail
	_, err := svc.CreateTableAlertRule(ctx, "ws-other", "tbl-1", "user-1", &CreateTableAlertRuleRequest{
		Name:          "High value lead",
		ConditionType: models.AlertConditionValueEquals,
		Channel:       models.AlertChannelInApp,
	})
	require.Error(t, err)

	// SSRF webhook URL must be rejected
	_, err = svc.CreateTableAlertRule(ctx, "ws-1", "tbl-1", "user-1", &CreateTableAlertRuleRequest{
		Name:          "SSRF attempt",
		ConditionType: models.AlertConditionRowAdded,
		Channel:       models.AlertChannelWebhook,
		Destination:   models.JSONB{"url": "http://127.0.0.1:8080/internal"},
	})
	require.Error(t, err)

	// Valid rule is created with zero credits and monitors category
	created, err := svc.CreateTableAlertRule(ctx, "ws-1", "tbl-1", "user-1", &CreateTableAlertRuleRequest{
		Name:            "Lead Qualified",
		ConditionType:   models.AlertConditionValueEquals,
		ConditionConfig: models.JSONB{"value": "qualified"},
		Channel:         models.AlertChannelInApp,
	})
	require.NoError(t, err)
	assert.Equal(t, 0, created.CreditsCost)
	assert.Equal(t, models.ActionCategoryMonitors, created.Category)
	assert.True(t, created.Enabled)
}

func TestTableAlertRule_EvaluateZeroCreditAndConditions(t *testing.T) {
	repo := newAlertRuleMockRepo()
	repo.tables["tbl-1"] = &models.TableInstance{ID: "tbl-1", WorkspaceID: "ws-1", Name: "Leads"}
	colA := "col-a"
	repo.rules["r-eq"] = &models.TableAlertRule{
		ID:              "r-eq",
		WorkspaceID:     "ws-1",
		TableInstanceID: "tbl-1",
		Name:            "Equals Qualified",
		Category:        models.ActionCategoryMonitors,
		ConditionType:   models.AlertConditionValueEquals,
		ColumnID:        &colA,
		ConditionConfig: models.JSONB{"value": "qualified"},
		Channel:         models.AlertChannelInApp,
		Enabled:         true,
		CreditsCost:     0,
	}
	repo.rules["r-gt"] = &models.TableAlertRule{
		ID:              "r-gt",
		WorkspaceID:     "ws-1",
		TableInstanceID: "tbl-1",
		Name:            "Score > 80",
		Category:        models.ActionCategoryMonitors,
		ConditionType:   models.AlertConditionValueGT,
		ConditionConfig: models.JSONB{"threshold": 80.0},
		Channel:         models.AlertChannelInApp,
		Enabled:         true,
		CreditsCost:     0,
	}
	repo.rules["r-disabled"] = &models.TableAlertRule{
		ID:              "r-disabled",
		WorkspaceID:     "ws-1",
		TableInstanceID: "tbl-1",
		Name:            "Disabled Rule",
		Category:        models.ActionCategoryMonitors,
		ConditionType:   models.AlertConditionNonEmpty,
		Channel:         models.AlertChannelInApp,
		Enabled:         false,
		CreditsCost:     0,
	}

	svc := newAlertTestService(repo)
	ctx := context.Background()

	// Matching equals rule on col-a
	results, err := svc.EvaluateTableAlertRules(ctx, "ws-1", "tbl-1", TableAlertEvent{
		EventType: "cell_updated",
		ColumnID:  colA,
		RowID:     "row-1",
		OldValue:  "new",
		NewValue:  "qualified",
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "r-eq", results[0].RuleID)
	assert.True(t, results[0].Triggered)
	assert.Equal(t, 0, results[0].CreditsCharged)

	// Matching numeric threshold rule
	results, err = svc.EvaluateTableAlertRules(ctx, "ws-1", "tbl-1", TableAlertEvent{
		EventType: "cell_updated",
		ColumnID:  "col-score",
		RowID:     "row-2",
		NewValue:  92,
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "r-gt", results[0].RuleID)
	assert.Equal(t, 0, results[0].CreditsCharged)
	assert.Len(t, repo.triggers, 2)
}

func TestTableAlertRule_ValidatesAndCapsEmailRecipients(t *testing.T) {
	repo := newAlertRuleMockRepo()
	repo.tables["tbl-1"] = &models.TableInstance{ID: "tbl-1", WorkspaceID: "ws-1", Name: "Leads"}
	svc := newAlertTestService(repo)
	ctx := context.Background()

	// Invalid email address must be rejected
	_, err := svc.CreateTableAlertRule(ctx, "ws-1", "tbl-1", "user-1", &CreateTableAlertRuleRequest{
		Name:          "Bad email",
		ConditionType: models.AlertConditionRowAdded,
		Channel:       models.AlertChannelEmail,
		Destination:   models.JSONB{"emails": []interface{}{"not-an-email"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid email address")

	// More than 10 recipients must be rejected
	tooMany := make([]interface{}, 11)
	for i := range tooMany {
		tooMany[i] = "user" + string(rune('a'+i)) + "@example.com"
	}
	_, err = svc.CreateTableAlertRule(ctx, "ws-1", "tbl-1", "user-1", &CreateTableAlertRuleRequest{
		Name:          "Too many emails",
		ConditionType: models.AlertConditionRowAdded,
		Channel:       models.AlertChannelEmail,
		Destination:   models.JSONB{"emails": tooMany},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot exceed 10 recipients")

	// Valid 10 recipients must succeed
	validTen := tooMany[:10]
	rule, err := svc.CreateTableAlertRule(ctx, "ws-1", "tbl-1", "user-1", &CreateTableAlertRuleRequest{
		Name:          "Valid emails",
		ConditionType: models.AlertConditionRowAdded,
		Channel:       models.AlertChannelEmail,
		Destination:   models.JSONB{"emails": validTen},
	})
	require.NoError(t, err)
	require.NotNil(t, rule)
}
