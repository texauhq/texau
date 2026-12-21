package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCellData_TableName(t *testing.T) {
	cd := CellData{}
	assert.Equal(t, "public.\"CellData\"", cd.TableName())
}

func TestTableTemplate_TableName(t *testing.T) {
	tt := TableTemplate{}
	assert.Equal(t, "public.\"TableTemplate\"", tt.TableName())
}

func TestWaterfallTemplate_TableName(t *testing.T) {
	wt := WaterfallTemplate{}
	assert.Equal(t, "public.\"WaterfallTemplate\"", wt.TableName())
}

func TestActionPackage_TableName(t *testing.T) {
	ap := ActionPackage{}
	assert.Equal(t, "public.\"ActionPackage\"", ap.TableName())
}

func TestActionRegistry_TableName(t *testing.T) {
	ar := ActionRegistry{}
	assert.Equal(t, "public.\"ActionRegistry\"", ar.TableName())
}

func TestOrganizationApiKey_TableName(t *testing.T) {
	oak := OrganizationApiKey{}
	assert.Equal(t, "public.\"OrganizationApiKey\"", oak.TableName())
}

func TestWaterfallGroup_TableName(t *testing.T) {
	wg := WaterfallGroup{}
	assert.Equal(t, "public.\"WaterfallGroup\"", wg.TableName())
}

func TestTableColumn_TableName(t *testing.T) {
	tc := TableColumn{}
	assert.Equal(t, "public.\"TableColumn\"", tc.TableName())
}

func TestJobQueue_TableName(t *testing.T) {
	jq := JobQueue{}
	assert.Equal(t, "public.\"JobQueue\"", jq.TableName())
}

func TestAIModel_TableName(t *testing.T) {
	am := AIModel{}
	assert.Equal(t, "public.\"AIModel\"", am.TableName())
}

func TestPrompt_TableName(t *testing.T) {
	p := Prompt{}
	assert.Equal(t, "public.\"Prompt\"", p.TableName())
}

// Test that all table name constants are defined
func TestTableNameConstants(t *testing.T) {
	tests := []struct {
		name     string
		constant string
	}{
		{"TableWorkflows", TableWorkflows},
		{"TableWorkflowRuns", TableWorkflowRuns},
		{"TableWorkflowSteps", TableWorkflowSteps},
		{"TableWorkflowStepRuns", TableWorkflowStepRuns},
		{"TableStepExecutionLogs", TableStepExecutionLogs},
		{"TableWorkflowExecutionLogs", TableWorkflowExecutionLogs},
		{"TableProviderExecutionLogs", TableProviderExecutionLogs},
		{"TableWorkflowResults", TableWorkflowResults},
		{"TableCellData", TableCellData},
		{"TableWorkflowTemplate", TableWorkflowTemplate},
		{"TableTableTemplate", TableTableTemplate},
		{"TableAIModel", TableAIModel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEmpty(t, tt.constant)
			assert.Contains(t, tt.constant, "public.")
		})
	}
}

// Test cell status constants
func TestCellStatusConstants(t *testing.T) {
	tests := []struct {
		name     string
		constant string
	}{
		{"CellStatusIdle", CellStatusIdle},
		{"CellStatusProcessing", CellStatusProcessing},
		{"CellStatusCompleted", CellStatusCompleted},
		{"CellStatusFailed", CellStatusFailed},
		{"CellStatusConditionNotMet", CellStatusConditionNotMet},
		{"CellStatusSkipped", CellStatusSkipped},
		{"CellStatusNotFound", CellStatusNotFound},
		{"CellStatusValidationFailed", CellStatusValidationFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEmpty(t, tt.constant)
		})
	}
}

// Test job status constants
func TestJobStatusConstants(t *testing.T) {
	tests := []struct {
		name     string
		constant string
	}{
		{"JobStatusQueued", JobStatusQueued},
		{"JobStatusRunning", JobStatusRunning},
		{"JobStatusCompleted", JobStatusCompleted},
		{"JobStatusFailed", JobStatusFailed},
		{"JobStatusCancelled", JobStatusCancelled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEmpty(t, tt.constant)
		})
	}
}

// Test table instance status constants
func TestTableInstanceStatusConstants(t *testing.T) {
	tests := []struct {
		name     string
		constant string
	}{
		{"TableInstanceStatusDraft", TableInstanceStatusDraft},
		{"TableInstanceStatusRunning", TableInstanceStatusRunning},
		{"TableInstanceStatusCompleted", TableInstanceStatusCompleted},
		{"TableInstanceStatusError", TableInstanceStatusError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEmpty(t, tt.constant)
		})
	}
}

// Test that status values are unique
func TestStatusValuesUnique(t *testing.T) {
	cellStatuses := []string{
		CellStatusIdle,
		CellStatusProcessing,
		CellStatusCompleted,
		CellStatusFailed,
		CellStatusConditionNotMet,
		CellStatusSkipped,
		CellStatusNotFound,
		CellStatusValidationFailed,
	}

	seen := make(map[string]bool)
	for _, status := range cellStatuses {
		assert.False(t, seen[status], "Duplicate cell status: %s", status)
		seen[status] = true
	}
}
