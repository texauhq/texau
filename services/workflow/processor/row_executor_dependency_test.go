package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestEvaluateConditionWithDependencies_MultiOutputChildInputEmpty(t *testing.T) {
	ctx := context.Background()
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	jobID := uuid.New().String()
	rowID := uuid.New().String()
	parentColID := uuid.New().String()
	childColID := uuid.New().String()
	targetColID := uuid.New().String()
	actionID := "action-enrich-profile"

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID: actionID,
		InputParameterSchema: `[
			{"name": "profile_linkedin_url", "optional": false, "pattern": "^https?://"}
		]`,
	}, nil)

	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			parentColID: {
				ID:          parentColID,
				ColumnName:  "find_profile",
				DisplayName: "Find Profile",
				ColumnType:  "processor",
			},
			childColID: {
				ID:             childColID,
				ColumnName:     "profile_linkedin_url",
				DisplayName:    "Profile LinkedIn URL",
				ColumnType:     "out",
				ParentColumnID: &parentColID,
			},
		},
	})

	// Multi-output parent succeeded with a non-empty summary value
	ex.lruCacheManager.SetColumnCache(rowID, parentColID, &entities.ColumnCacheEntry{
		Value: `{"found":true}`,
		CellData: &entities.CellData{
			RowID:            rowID,
			ColumnID:         parentColID,
			Value:            `{"found":true}`,
			ProcessingStatus: entities.CellStatusCompleted,
		},
	})
	// Mapped child column is empty on this row
	ex.lruCacheManager.SetColumnCache(rowID, childColID, &entities.ColumnCacheEntry{
		Value: "",
		CellData: &entities.CellData{
			RowID:            rowID,
			ColumnID:         childColID,
			Value:            "",
			ProcessingStatus: entities.CellStatusCompleted,
		},
	})

	procCfgBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"profile_linkedin_url": childColID,
		},
	})
	require.NoError(t, err)
	procCfg := string(procCfgBytes)

	targetCol := &entities.TableColumn{
		ID:              targetColID,
		ColumnName:      "enrich_profile",
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &procCfg,
	}
	runSettings := &entities.RunSettings{
		DependsOn: []string{parentColID},
	}

	shouldExecute, blockedStatus, blockedReason := ex.evaluateConditionWithDependencies(ctx, runSettings, jobID, rowID, targetCol)
	assert.False(t, shouldExecute)
	assert.Equal(t, entities.CellStatusConditionNotMet, blockedStatus)
	assert.Equal(t, "dependency_value_empty: empty: Profile LinkedIn URL", blockedReason)
	assert.Equal(
		t,
		`Skipped - "Profile LinkedIn URL" is empty on this row, so this column had no input`,
		data.ConvertErrorToUserFriendly(blockedReason),
	)
}

func TestEvaluateConditionWithDependencies_MultiOutputChildWithoutSchema(t *testing.T) {
	ctx := context.Background()
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	jobID := uuid.New().String()
	rowID := uuid.New().String()
	parentColID := uuid.New().String()
	childColID := uuid.New().String()
	targetColID := uuid.New().String()
	actionID := "action-no-schema"

	// Simulate schema unavailable
	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(nil, errors.New("not found"))

	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			parentColID: {
				ID:          parentColID,
				DisplayName: "Resolve URL",
				ColumnType:  "processor",
			},
			childColID: {
				ID:             childColID,
				DisplayName:    "Resolved URL",
				ColumnType:     "out",
				ParentColumnID: &parentColID,
			},
		},
	})

	ex.lruCacheManager.SetColumnCache(rowID, parentColID, &entities.ColumnCacheEntry{
		Value: "ok",
		CellData: &entities.CellData{
			RowID:            rowID,
			ColumnID:         parentColID,
			Value:            "ok",
			ProcessingStatus: entities.CellStatusCompleted,
		},
	})
	ex.lruCacheManager.SetColumnCache(rowID, childColID, &entities.ColumnCacheEntry{
		Value: "   ",
		CellData: &entities.CellData{
			RowID:            rowID,
			ColumnID:         childColID,
			Value:            "   ",
			ProcessingStatus: entities.CellStatusCompleted,
		},
	})

	procCfgBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"messy_url": "{{" + childColID + "}}",
		},
	})
	require.NoError(t, err)
	procCfg := string(procCfgBytes)

	targetCol := &entities.TableColumn{
		ID:              targetColID,
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &procCfg,
	}
	runSettings := &entities.RunSettings{
		DependsOn: []string{parentColID},
	}

	shouldExecute, blockedStatus, blockedReason := ex.evaluateConditionWithDependencies(ctx, runSettings, jobID, rowID, targetCol)
	assert.False(t, shouldExecute)
	assert.Equal(t, entities.CellStatusConditionNotMet, blockedStatus)
	assert.Equal(t, "dependency_value_empty: empty: Resolved URL", blockedReason)
}

func TestEvaluateConditionWithDependencies_ChildFailedAndSkippedStates(t *testing.T) {
	tests := []struct {
		name           string
		childStatus    string
		childValue     any
		expectedStatus string
		expectedReason string
	}{
		{
			name:           "child failed",
			childStatus:    entities.CellStatusFailed,
			childValue:     nil,
			expectedStatus: entities.CellStatusConditionNotMet,
			expectedReason: "dependency_value_empty: failed: Profile LinkedIn URL",
		},
		{
			name:           "child validation_failed",
			childStatus:    entities.CellStatusValidationFailed,
			childValue:     nil,
			expectedStatus: entities.CellStatusConditionNotMet,
			expectedReason: "dependency_value_empty: failed: Profile LinkedIn URL",
		},
		{
			name:           "child skipped",
			childStatus:    entities.CellStatusSkipped,
			childValue:     nil,
			expectedStatus: entities.CellStatusSkipped,
			expectedReason: "skipped because parent column was skipped",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			dm := new(MockDataManager)
			ex := createTestExecutor(dm)

			jobID := uuid.New().String()
			rowID := uuid.New().String()
			parentColID := uuid.New().String()
			childColID := uuid.New().String()
			targetColID := uuid.New().String()
			actionID := "action-child-states"

			dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{
				ID:                   actionID,
				InputParameterSchema: `[{"name": "profile_linkedin_url", "optional": false}]`,
			}, nil)

			ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
				Columns: map[string]*entities.TableColumn{
					parentColID: {ID: parentColID, DisplayName: "Parent", ColumnType: "processor"},
					childColID:  {ID: childColID, DisplayName: "Profile LinkedIn URL", ColumnType: "out", ParentColumnID: &parentColID},
				},
			})

			ex.lruCacheManager.SetColumnCache(rowID, parentColID, &entities.ColumnCacheEntry{
				Value: "ok",
				CellData: &entities.CellData{
					RowID:            rowID,
					ColumnID:         parentColID,
					Value:            "ok",
					ProcessingStatus: entities.CellStatusCompleted,
				},
			})
			ex.lruCacheManager.SetColumnCache(rowID, childColID, &entities.ColumnCacheEntry{
				Value: tt.childValue,
				CellData: &entities.CellData{
					RowID:            rowID,
					ColumnID:         childColID,
					Value:            tt.childValue,
					ProcessingStatus: tt.childStatus,
				},
			})

			procCfgBytes, err := json.Marshal(map[string]interface{}{
				"input_mapping": map[string]string{
					"profile_linkedin_url": childColID,
				},
			})
			require.NoError(t, err)
			procCfg := string(procCfgBytes)

			targetCol := &entities.TableColumn{
				ID:              targetColID,
				ColumnType:      "processor",
				ActionID:        &actionID,
				ProcessorConfig: &procCfg,
			}

			shouldExecute, blockedStatus, blockedReason := ex.evaluateConditionWithDependencies(
				ctx,
				&entities.RunSettings{DependsOn: []string{parentColID}},
				jobID,
				rowID,
				targetCol,
			)
			assert.False(t, shouldExecute)
			assert.Equal(t, tt.expectedStatus, blockedStatus)
			assert.Equal(t, tt.expectedReason, blockedReason)
		})
	}
}

func TestEvaluateConditionWithDependencies_OptionalMappedChildAllowedAndPopulatedChildRuns(t *testing.T) {
	ctx := context.Background()
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	jobID := uuid.New().String()
	rowID := uuid.New().String()
	parentColID := uuid.New().String()
	requiredChildID := uuid.New().String()
	optionalChildID := uuid.New().String()
	externalListUUID := uuid.New().String()
	actionID := "action-optional-and-required"

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID: actionID,
		InputParameterSchema: `[
			{"name": "profile_linkedin_url", "optional": false},
			{"name": "notes", "optional": true},
			{"name": "list_id", "optional": false}
		]`,
	}, nil)

	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			parentColID:     {ID: parentColID, DisplayName: "Parent", ColumnType: "processor"},
			requiredChildID: {ID: requiredChildID, DisplayName: "Profile LinkedIn URL", ColumnType: "out", ParentColumnID: &parentColID},
			optionalChildID: {ID: optionalChildID, DisplayName: "Notes", ColumnType: "out", ParentColumnID: &parentColID},
		},
	})

	ex.lruCacheManager.SetColumnCache(rowID, parentColID, &entities.ColumnCacheEntry{
		Value:    "ok",
		CellData: &entities.CellData{RowID: rowID, ColumnID: parentColID, Value: "ok", ProcessingStatus: entities.CellStatusCompleted},
	})
	ex.lruCacheManager.SetColumnCache(rowID, requiredChildID, &entities.ColumnCacheEntry{
		Value:    "https://linkedin.com/in/janedoe",
		CellData: &entities.CellData{RowID: rowID, ColumnID: requiredChildID, Value: "https://linkedin.com/in/janedoe", ProcessingStatus: entities.CellStatusCompleted},
	})
	// Optional child is empty — must NOT block execution.
	ex.lruCacheManager.SetColumnCache(rowID, optionalChildID, &entities.ColumnCacheEntry{
		Value:    "",
		CellData: &entities.CellData{RowID: rowID, ColumnID: optionalChildID, Value: "", ProcessingStatus: entities.CellStatusCompleted},
	})

	procCfgBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"profile_linkedin_url": requiredChildID,
			"notes":                optionalChildID,
			"list_id":              externalListUUID, // External UUID not in jobCache.Columns — must be ignored
		},
	})
	require.NoError(t, err)
	procCfg := string(procCfgBytes)

	targetCol := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &procCfg,
	}

	shouldExecute, blockedStatus, blockedReason := ex.evaluateConditionWithDependencies(
		ctx,
		&entities.RunSettings{DependsOn: []string{parentColID}},
		jobID,
		rowID,
		targetCol,
	)
	assert.True(t, shouldExecute)
	assert.Empty(t, blockedStatus)
	assert.Empty(t, blockedReason)
}

func TestEvaluateConditionWithDependencies_RequiredInputMappingWithoutDependsOn(t *testing.T) {
	ctx := context.Background()
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	jobID := uuid.New().String()
	rowID := uuid.New().String()
	inputColID := uuid.New().String()
	actionID := "action-required-static-input"

	dm.mock.On("GetActionRegistryFromDB", mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID:                   actionID,
		InputParameterSchema: `[{"name": "messy_url", "optional": false, "pattern": "^https?://"}]`,
	}, nil)

	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			inputColID: {ID: inputColID, DisplayName: "Messy URL", ColumnType: "static"},
		},
	})

	ex.lruCacheManager.SetColumnCache(rowID, inputColID, &entities.ColumnCacheEntry{
		Value:    "",
		CellData: &entities.CellData{RowID: rowID, ColumnID: inputColID, Value: "", ProcessingStatus: entities.CellStatusCompleted},
	})

	procCfgBytes, err := json.Marshal(map[string]interface{}{
		"input_mapping": map[string]string{
			"messy_url": inputColID,
		},
	})
	require.NoError(t, err)
	procCfg := string(procCfgBytes)

	targetCol := &entities.TableColumn{
		ID:              uuid.New().String(),
		ColumnType:      "processor",
		ActionID:        &actionID,
		ProcessorConfig: &procCfg,
	}

	shouldExecute, blockedStatus, blockedReason := ex.evaluateConditionWithDependencies(ctx, nil, jobID, rowID, targetCol)
	assert.False(t, shouldExecute)
	assert.Equal(t, entities.CellStatusConditionNotMet, blockedStatus)
	assert.Equal(t, "dependency_value_empty: empty: Messy URL", blockedReason)
}

func TestEvaluateConditionWithDependencies_AIColumnWithoutPromptIDOptionalEmpty(t *testing.T) {
	ctx := context.Background()
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)

	jobID := uuid.New().String()
	rowID := uuid.New().String()
	depColID := uuid.New().String()
	aiColID := uuid.New().String()

	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			depColID: {ID: depColID, ColumnName: "dep", DisplayName: "Dep", ColumnType: "processor"},
		},
	})
	ex.lruCacheManager.SetColumnCache(rowID, depColID, &entities.ColumnCacheEntry{
		Value: "",
		CellData: &entities.CellData{
			RowID:            rowID,
			ColumnID:         depColID,
			Value:            "",
			ProcessingStatus: entities.CellStatusCompleted,
		},
	})

	cfgBytes, err := json.Marshal(map[string]interface{}{
		"prompt_config": map[string]interface{}{"user_prompt": "Context: {{" + depColID + "?}}"},
	})
	require.NoError(t, err)
	cfg := string(cfgBytes)
	aiCol := &entities.TableColumn{ID: aiColID, ColumnName: "ai", ColumnType: "processor", ProcessorConfig: &cfg}

	shouldExecute, status, reason := ex.evaluateConditionWithDependencies(ctx, &entities.RunSettings{DependsOn: []string{depColID}}, jobID, rowID, aiCol)
	assert.True(t, shouldExecute, "status=%s reason=%s", status, reason)
}

// multiOutputGateFixture builds a job with a multi-output parent (children listed in its
// output_mapping), a reader column, and the parent/child cells for one row.
func multiOutputGateFixture(t *testing.T, parentStatus, parentValue, childValue, readerPrompt string) (*WorkflowExecutor, *entities.TableColumn, string, string, string, string) {
	t.Helper()
	dm := new(MockDataManager)
	ex := createTestExecutor(dm)
	jobID, rowID := uuid.New().String(), uuid.New().String()
	parentID, childID := uuid.New().String(), uuid.New().String()

	parentCfgBytes, err := json.Marshal(map[string]interface{}{"output_mapping": map[string]string{"name": childID}})
	require.NoError(t, err)
	parentCfg := string(parentCfgBytes)
	actionID := uuid.New().String()
	ex.lruCacheManager.SetJobCache(jobID, &entities.JobCache{
		Columns: map[string]*entities.TableColumn{
			parentID: {ID: parentID, DisplayName: "Parent", ColumnType: "processor", ActionID: &actionID, ProcessorConfig: &parentCfg},
			childID:  {ID: childID, DisplayName: "Child", ColumnType: "out"},
		},
	})
	set := func(colID, val, status string) {
		ex.lruCacheManager.SetColumnCache(rowID, colID, &entities.ColumnCacheEntry{
			Value:    val,
			CellData: &entities.CellData{RowID: rowID, ColumnID: colID, Value: val, ProcessingStatus: status},
		})
	}
	set(parentID, parentValue, parentStatus)
	set(childID, childValue, entities.CellStatusCompleted)

	prompt := readerPrompt
	prompt = strings.ReplaceAll(prompt, "CHILD", childID)
	cfgBytes, err := json.Marshal(map[string]interface{}{"prompt_config": map[string]interface{}{"user_prompt": prompt}})
	require.NoError(t, err)
	cfg := string(cfgBytes)
	reader := &entities.TableColumn{ID: uuid.New().String(), ColumnName: "ai", ColumnType: "processor", ProcessorConfig: &cfg}
	return ex, reader, jobID, rowID, parentID, childID
}

func TestEvaluateConditionWithDependencies_MultiOutputParentEmptyChildHasValueRuns(t *testing.T) {
	ex, reader, jobID, rowID, parentID, _ := multiOutputGateFixture(t, entities.CellStatusCompleted, "", "Cafe Roma", "Name: {{CHILD}}")
	ok, status, reason := ex.evaluateConditionWithDependencies(context.Background(), &entities.RunSettings{DependsOn: []string{parentID}}, jobID, rowID, reader)
	assert.True(t, ok, "status=%s reason=%s", status, reason)
}

func TestEvaluateConditionWithDependencies_MultiOutputParentNotFoundOptionalChildRuns(t *testing.T) {
	for _, st := range []string{entities.CellStatusNotFound, entities.CellStatusFailed, entities.CellStatusSkipped} {
		ex, reader, jobID, rowID, parentID, _ := multiOutputGateFixture(t, st, "", "", "Name: {{CHILD?}}")
		ok, status, reason := ex.evaluateConditionWithDependencies(context.Background(), &entities.RunSettings{DependsOn: []string{parentID}}, jobID, rowID, reader)
		assert.True(t, ok, "parent %s: status=%s reason=%s", st, status, reason)
	}
}

func TestEvaluateConditionWithDependencies_MultiOutputParentFailedRequiredChildBlocks(t *testing.T) {
	ex, reader, jobID, rowID, parentID, _ := multiOutputGateFixture(t, entities.CellStatusFailed, "", "", "Name: {{CHILD}}")
	ok, _, _ := ex.evaluateConditionWithDependencies(context.Background(), &entities.RunSettings{DependsOn: []string{parentID}}, jobID, rowID, reader)
	assert.False(t, ok)
}

func TestEvaluateConditionWithDependencies_PlainDepStillBlocksWhenEmpty(t *testing.T) {
	ex, reader, jobID, rowID, _, childID := multiOutputGateFixture(t, entities.CellStatusCompleted, "", "", "Name: {{CHILD}}")
	// childID has no output_mapping children of its own, so it is a plain dependency.
	ok, _, _ := ex.evaluateConditionWithDependencies(context.Background(), &entities.RunSettings{DependsOn: []string{childID}}, jobID, rowID, reader)
	assert.False(t, ok)
}

func TestEvaluateConditionWithDependencies_MultiOutputParentPendingOptionalChildWaits(t *testing.T) {
	for _, st := range []string{entities.CellStatusScheduledRetry, entities.CellStatusProcessing} {
		ex, reader, jobID, rowID, parentID, _ := multiOutputGateFixture(t, st, "", "", "Name: {{CHILD?}}")
		ok, _, _ := ex.evaluateConditionWithDependencies(context.Background(), &entities.RunSettings{DependsOn: []string{parentID}}, jobID, rowID, reader)
		assert.False(t, ok, "parent %s must finish before the reader runs", st)
	}
}

func TestEvaluateConditionWithDependencies_MultiOutputParentPendingStaleChildWaits(t *testing.T) {
	for _, st := range []string{entities.CellStatusScheduledRetry, entities.CellStatusProcessing} {
		ex, reader, jobID, rowID, parentID, _ := multiOutputGateFixture(t, st, "", "old value", "Name: {{CHILD}}")
		ok, _, _ := ex.evaluateConditionWithDependencies(context.Background(), &entities.RunSettings{DependsOn: []string{parentID}}, jobID, rowID, reader)
		assert.False(t, ok, "parent %s: stale child value must not let the reader run", st)
	}
}
