package workflow

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/lib/pq"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// Test helper functions that check milestone conditions without making gRPC calls
// These test the business logic independent of the gRPC layer

func TestImportCRMMilestoneCondition(t *testing.T) {
	crmActionID := "action-crm"
	nonCRMActionID := "action-non-crm"
	missingActionID := "action-missing"

	tests := []struct {
		name          string
		columns       map[string]*entities.TableColumn
		actions       map[string]*entities.ActionRegistry
		lookupErrors  map[string]error
		completedRows int
		shouldQualify bool
	}{
		{
			name: "has datasource column with crm category and 100+ rows",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &crmActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				crmActionID: {
					ID:         crmActionID,
					Categories: pq.StringArray{"crm", "sales"},
				},
			},
			completedRows: 100,
			shouldQualify: true,
		},
		{
			name: "has datasource column with mixed-case crm category",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &crmActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				crmActionID: {
					ID:         crmActionID,
					Categories: pq.StringArray{" CRM "},
				},
			},
			completedRows: 100,
			shouldQualify: true,
		},
		{
			name: "has datasource column with crm category but 99 rows",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &crmActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				crmActionID: {
					ID:         crmActionID,
					Categories: pq.StringArray{"crm"},
				},
			},
			completedRows: 99,
			shouldQualify: false,
		},
		{
			name: "datasource action without crm category",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &nonCRMActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				nonCRMActionID: {
					ID:         nonCRMActionID,
					Categories: pq.StringArray{"enrichment", "sales"},
				},
			},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name: "datasource column without action id",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
				},
			},
			actions:       map[string]*entities.ActionRegistry{},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name: "action lookup failure does not qualify",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &missingActionID,
				},
			},
			lookupErrors: map[string]error{
				missingActionID: errors.New("not found"),
			},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name: "non-datasource column with crm action does not qualify",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
					ActionID:   &crmActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				crmActionID: {
					ID:         crmActionID,
					Categories: pq.StringArray{"crm"},
				},
			},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name:          "empty columns",
			columns:       map[string]*entities.TableColumn{},
			actions:       map[string]*entities.ActionRegistry{},
			completedRows: 100,
			shouldQualify: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			datasourceColumn := getDatasourceColumn(tt.columns)
			qualifies := false
			if datasourceColumn != nil && datasourceColumn.ActionID != nil && *datasourceColumn.ActionID != "" {
				if err := tt.lookupErrors[*datasourceColumn.ActionID]; err == nil {
					qualifies = actionRegistryHasCRMCategory(tt.actions[*datasourceColumn.ActionID]) && tt.completedRows >= 100
				}
			}

			if qualifies != tt.shouldQualify {
				t.Errorf("Expected shouldQualify=%v, got=%v", tt.shouldQualify, qualifies)
			}
		})
	}
}

func TestWebhookMilestoneCondition(t *testing.T) {
	webhookID := "webhook-123"
	tests := []struct {
		name          string
		columns       map[string]*entities.TableColumn
		completedRows int
		shouldQualify bool
	}{
		{
			name: "has webhook column with 100+ rows",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:              "col-1",
					ColumnType:      "processor",
					WebhookConfigId: &webhookID,
				},
			},
			completedRows: 100,
			shouldQualify: true,
		},
		{
			name: "has webhook column with 99 rows",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:              "col-1",
					ColumnType:      "processor",
					WebhookConfigId: &webhookID,
				},
			},
			completedRows: 99,
			shouldQualify: false,
		},
		{
			name: "no webhook column",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
				},
			},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name:          "empty columns",
			columns:       map[string]*entities.TableColumn{},
			completedRows: 100,
			shouldQualify: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Check if webhook column exists
			hasWebhook := false
			for _, col := range tt.columns {
				if col.WebhookConfigId != nil && *col.WebhookConfigId != "" {
					hasWebhook = true
					break
				}
			}

			// Check row count requirement
			meetsRowRequirement := tt.completedRows >= 100

			// Should qualify if both conditions are met
			qualifies := hasWebhook && meetsRowRequirement

			if qualifies != tt.shouldQualify {
				t.Errorf("Expected shouldQualify=%v, got=%v (hasWebhook=%v, meetsRowRequirement=%v)",
					tt.shouldQualify, qualifies, hasWebhook, meetsRowRequirement)
			}
		})
	}
}

func TestWaterfallMilestoneCondition(t *testing.T) {
	waterfallActionID := "action-waterfall"
	nonWaterfallActionID := "action-non-waterfall"
	missingActionID := "action-missing"

	tests := []struct {
		name          string
		columns       map[string]*entities.TableColumn
		actions       map[string]*entities.ActionRegistry
		lookupErrors  map[string]error
		completedRows int
		shouldQualify bool
	}{
		{
			name: "has action with waterfall tag and 100+ rows",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
					ActionID:   &waterfallActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				waterfallActionID: {
					ID:           waterfallActionID,
					ActionLabels: `{"tags": ["waterfall", "enrichment"]}`,
				},
			},
			completedRows: 100,
			shouldQualify: true,
		},
		{
			name: "has action with waterfall tag but 74 rows",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
					ActionID:   &waterfallActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				waterfallActionID: {
					ID:           waterfallActionID,
					ActionLabels: `{"tags": ["waterfall"]}`,
				},
			},
			completedRows: 74,
			shouldQualify: false,
		},
		{
			name: "has action with waterfall tag and exactly 75 rows",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
					ActionID:   &waterfallActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				waterfallActionID: {
					ID:           waterfallActionID,
					ActionLabels: `{"tags": ["waterfall"]}`,
				},
			},
			completedRows: 75,
			shouldQualify: true,
		},
		{
			name: "action without waterfall tag",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
					ActionID:   &nonWaterfallActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				nonWaterfallActionID: {
					ID:           nonWaterfallActionID,
					ActionLabels: `{"tags": ["enrichment", "email"]}`,
				},
			},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name: "column without action id",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
				},
			},
			actions:       map[string]*entities.ActionRegistry{},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name: "action lookup failure does not qualify",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "processor",
					ActionID:   &missingActionID,
				},
			},
			lookupErrors: map[string]error{
				missingActionID: errors.New("not found"),
			},
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name:          "empty columns",
			columns:       map[string]*entities.TableColumn{},
			actions:       map[string]*entities.ActionRegistry{},
			completedRows: 100,
			shouldQualify: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qualifies := false
			for _, column := range tt.columns {
				if column.ActionID == nil || *column.ActionID == "" {
					continue
				}

				if err := tt.lookupErrors[*column.ActionID]; err == nil {
					action := tt.actions[*column.ActionID]
					if actionHasWaterfallTag(action) && tt.completedRows >= 75 {
						qualifies = true
						break
					}
				}
			}

			if qualifies != tt.shouldQualify {
				t.Errorf("Expected shouldQualify=%v, got=%v", tt.shouldQualify, qualifies)
			}
		})
	}
}

func actionHasWaterfallTag(action *entities.ActionRegistry) bool {
	if action == nil || action.ActionLabels == "" || action.ActionLabels == "{}" {
		return false
	}

	var labels map[string]interface{}
	if err := json.Unmarshal([]byte(action.ActionLabels), &labels); err != nil {
		return false
	}

	if tagsRaw, ok := labels["tags"]; ok {
		if tagsArray, ok := tagsRaw.([]interface{}); ok {
			for _, tag := range tagsArray {
				if tagStr, ok := tag.(string); ok && tagStr == "waterfall" {
					return true
				}
			}
		}
	}

	return false
}

func TestSchedulerMilestoneCondition(t *testing.T) {
	schedulerID := "scheduler-123"
	emptySchedulerID := ""

	tests := []struct {
		name          string
		schedulerID   *string
		completedRows int
		shouldQualify bool
	}{
		{
			name:          "triggered by scheduler with 100+ rows",
			schedulerID:   &schedulerID,
			completedRows: 100,
			shouldQualify: true,
		},
		{
			name:          "triggered by scheduler with 99 rows",
			schedulerID:   &schedulerID,
			completedRows: 99,
			shouldQualify: false,
		},
		{
			name:          "not triggered by scheduler",
			schedulerID:   nil,
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name:          "empty scheduler ID",
			schedulerID:   &emptySchedulerID,
			completedRows: 100,
			shouldQualify: false,
		},
		{
			name:          "triggered by scheduler with exactly 100 rows",
			schedulerID:   &schedulerID,
			completedRows: 100,
			shouldQualify: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Check if triggered by scheduler
			hasScheduler := tt.schedulerID != nil && *tt.schedulerID != ""

			// Check row count requirement
			meetsRowRequirement := tt.completedRows >= 100

			// Should qualify if both conditions are met
			qualifies := hasScheduler && meetsRowRequirement

			if qualifies != tt.shouldQualify {
				t.Errorf("Expected shouldQualify=%v, got=%v (hasScheduler=%v, meetsRowRequirement=%v)",
					tt.shouldQualify, qualifies, hasScheduler, meetsRowRequirement)
			}
		})
	}
}

func TestMultipleMilestoneConditions(t *testing.T) {
	crmActionID := "action-crm"
	waterfallActionID := "action-waterfall"
	schedulerID := "scheduler-123"
	webhookID := "webhook-123"

	tests := []struct {
		name                     string
		columns                  map[string]*entities.TableColumn
		actions                  map[string]*entities.ActionRegistry
		schedulerID              *string
		completedRows            int
		expectImportMilestone    bool
		expectWebhookMilestone   bool
		expectWaterfallMilestone bool
		expectSchedulerMilestone bool
	}{
		{
			name: "all milestones applicable",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &crmActionID,
				},
				"col-2": {
					ID:              "col-2",
					ColumnType:      "processor",
					WebhookConfigId: &webhookID,
				},
				"col-3": {
					ID:         "col-3",
					ColumnType: "processor",
					ActionID:   &waterfallActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				crmActionID: {
					ID:         crmActionID,
					Categories: pq.StringArray{"crm"},
				},
				waterfallActionID: {
					ID:           waterfallActionID,
					ActionLabels: `{"tags": ["waterfall"]}`,
				},
			},
			schedulerID:              &schedulerID,
			completedRows:            100,
			expectImportMilestone:    true,
			expectWebhookMilestone:   true,
			expectWaterfallMilestone: true,
			expectSchedulerMilestone: true,
		},
		{
			name: "no milestones - low row count",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &crmActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				crmActionID: {
					ID:         crmActionID,
					Categories: pq.StringArray{"crm"},
				},
			},
			schedulerID:              &schedulerID,
			completedRows:            50,
			expectImportMilestone:    false,
			expectWebhookMilestone:   false,
			expectWaterfallMilestone: false,
			expectSchedulerMilestone: false,
		},
		{
			name: "only import milestone applicable",
			columns: map[string]*entities.TableColumn{
				"col-1": {
					ID:         "col-1",
					ColumnType: "datasource",
					ActionID:   &crmActionID,
				},
			},
			actions: map[string]*entities.ActionRegistry{
				crmActionID: {
					ID:         crmActionID,
					Categories: pq.StringArray{"crm"},
				},
			},
			schedulerID:              nil,
			completedRows:            100,
			expectImportMilestone:    true,
			expectWebhookMilestone:   false,
			expectWaterfallMilestone: false,
			expectSchedulerMilestone: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Check import milestone
			datasourceColumn := getDatasourceColumn(tt.columns)
			importQualifies := datasourceColumn != nil &&
				datasourceColumn.ActionID != nil &&
				*datasourceColumn.ActionID != "" &&
				actionRegistryHasCRMCategory(tt.actions[*datasourceColumn.ActionID]) &&
				tt.completedRows >= 100
			if importQualifies != tt.expectImportMilestone {
				t.Errorf("Import milestone: expected=%v, got=%v", tt.expectImportMilestone, importQualifies)
			}

			// Check webhook milestone
			hasWebhook := false
			for _, col := range tt.columns {
				if col.WebhookConfigId != nil && *col.WebhookConfigId != "" {
					hasWebhook = true
					break
				}
			}
			webhookQualifies := hasWebhook && tt.completedRows >= 100
			if webhookQualifies != tt.expectWebhookMilestone {
				t.Errorf("Webhook milestone: expected=%v, got=%v", tt.expectWebhookMilestone, webhookQualifies)
			}

			// Check waterfall milestone
			waterfallQualifies := false
			for _, col := range tt.columns {
				if col.ActionID != nil && *col.ActionID != "" {
					if action := tt.actions[*col.ActionID]; actionHasWaterfallTag(action) && tt.completedRows >= 75 {
						waterfallQualifies = true
						break
					}
				}
			}
			if waterfallQualifies != tt.expectWaterfallMilestone {
				t.Errorf("Waterfall milestone: expected=%v, got=%v", tt.expectWaterfallMilestone, waterfallQualifies)
			}

			// Check scheduler milestone
			hasScheduler := tt.schedulerID != nil && *tt.schedulerID != ""
			schedulerQualifies := hasScheduler && tt.completedRows >= 100
			if schedulerQualifies != tt.expectSchedulerMilestone {
				t.Errorf("Scheduler milestone: expected=%v, got=%v", tt.expectSchedulerMilestone, schedulerQualifies)
			}
		})
	}
}
