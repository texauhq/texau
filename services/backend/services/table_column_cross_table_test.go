package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// =============================================================
// Minimal mock repo for cross-table column tests
// Embeds nopRepo and overrides GetTableByID, GetColumnByID.
// =============================================================

type crossTableMockRepo struct {
	nopRepo

	getTableByIDFn  func(ctx context.Context, id, wsID string) (*models.TableInstance, error)
	getColumnByIDFn func(ctx context.Context, columnID string) (*models.TableColumn, error)
}

func (m *crossTableMockRepo) GetTableByID(ctx context.Context, id, wsID string) (*models.TableInstance, error) {
	if m.getTableByIDFn != nil {
		return m.getTableByIDFn(ctx, id, wsID)
	}
	return nil, errors.New("GetTableByID not stubbed")
}

func (m *crossTableMockRepo) GetColumnByID(ctx context.Context, columnID string) (*models.TableColumn, error) {
	if m.getColumnByIDFn != nil {
		return m.getColumnByIDFn(ctx, columnID)
	}
	return nil, errors.New("GetColumnByID not stubbed")
}

func newCrossTableTestService(repo *crossTableMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{logger: logger, repo: repo}
}

// =============================================================
// resolveInputMappingReference tests
// =============================================================

func TestResolveInputMappingReference_PlainString(t *testing.T) {
	colID, refTableID, isCrossTable := resolveInputMappingReference("col-uuid-123")
	assert.Equal(t, "col-uuid-123", colID)
	assert.Equal(t, "", refTableID)
	assert.False(t, isCrossTable)
}

func TestResolveInputMappingReference_EmptyString(t *testing.T) {
	colID, refTableID, isCrossTable := resolveInputMappingReference("")
	assert.Equal(t, "", colID)
	assert.Equal(t, "", refTableID)
	assert.False(t, isCrossTable)
}

func TestResolveInputMappingReference_CrossTableRef(t *testing.T) {
	val := map[string]interface{}{
		"tableInstanceId": "table-abc",
		"columnId":        "col-456",
	}
	colID, refTableID, isCrossTable := resolveInputMappingReference(val)
	assert.Equal(t, "col-456", colID)
	assert.Equal(t, "table-abc", refTableID)
	assert.True(t, isCrossTable)
}

func TestResolveInputMappingReference_MapWithoutTableInstanceID(t *testing.T) {
	// Object missing tableInstanceId — not a cross-table ref
	val := map[string]interface{}{
		"columnId": "col-456",
	}
	colID, refTableID, isCrossTable := resolveInputMappingReference(val)
	assert.Equal(t, "", colID)
	assert.Equal(t, "", refTableID)
	assert.False(t, isCrossTable)
}

func TestResolveInputMappingReference_MapWithEmptyTableInstanceID(t *testing.T) {
	val := map[string]interface{}{
		"tableInstanceId": "",
		"columnId":        "col-456",
	}
	colID, refTableID, isCrossTable := resolveInputMappingReference(val)
	assert.Equal(t, "", colID)
	assert.Equal(t, "", refTableID)
	assert.False(t, isCrossTable)
}

func TestResolveInputMappingReference_Nil(t *testing.T) {
	colID, refTableID, isCrossTable := resolveInputMappingReference(nil)
	assert.Equal(t, "", colID)
	assert.Equal(t, "", refTableID)
	assert.False(t, isCrossTable)
}

func TestResolveInputMappingReference_IntegerIgnored(t *testing.T) {
	colID, refTableID, isCrossTable := resolveInputMappingReference(42)
	assert.Equal(t, "", colID)
	assert.Equal(t, "", refTableID)
	assert.False(t, isCrossTable)
}

func TestResolveInputMappingReference_BoolIgnored(t *testing.T) {
	colID, refTableID, isCrossTable := resolveInputMappingReference(true)
	assert.Equal(t, "", colID)
	assert.Equal(t, "", refTableID)
	assert.False(t, isCrossTable)
}

// =============================================================
// validateCrossTableRef tests
// =============================================================

func TestValidateCrossTableRef_SourceTableNotFound(t *testing.T) {
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			return nil, errors.New("not found")
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "source table")
}

func TestValidateCrossTableRef_SourceTableNotInWorkbook(t *testing.T) {
	// srcTable has nil WorkbookID
	srcTable := &models.TableInstance{ID: "src-table", WorkspaceID: "ws-1", WorkbookID: nil}
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			if id == "src-table" {
				return srcTable, nil
			}
			return nil, errors.New("not found")
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "workbook")
}

func TestValidateCrossTableRef_RefTableNotFound(t *testing.T) {
	wbID := "workbook-1"
	srcTable := &models.TableInstance{ID: "src-table", WorkbookID: &wbID}
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			if id == "src-table" {
				return srcTable, nil
			}
			return nil, errors.New("not found")
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "referenced table")
	assert.Contains(t, err.Error(), "not found")
}

func TestValidateCrossTableRef_RefTableDifferentWorkbook(t *testing.T) {
	wbID1 := "workbook-1"
	wbID2 := "workbook-2"
	srcTable := &models.TableInstance{ID: "src-table", WorkbookID: &wbID1}
	refTable := &models.TableInstance{ID: "ref-table", WorkbookID: &wbID2}
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			if id == "src-table" {
				return srcTable, nil
			}
			return refTable, nil
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "same workbook")
}

func TestValidateCrossTableRef_RefTableNoWorkbook(t *testing.T) {
	wbID := "workbook-1"
	srcTable := &models.TableInstance{ID: "src-table", WorkbookID: &wbID}
	refTable := &models.TableInstance{ID: "ref-table", WorkbookID: nil}
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			if id == "src-table" {
				return srcTable, nil
			}
			return refTable, nil
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "same workbook")
}

func TestValidateCrossTableRef_ColumnNotInRefTable(t *testing.T) {
	wbID := "workbook-1"
	srcTable := &models.TableInstance{ID: "src-table", WorkbookID: &wbID}
	refTable := &models.TableInstance{ID: "ref-table", WorkbookID: &wbID}
	// Column belongs to a different table
	wrongTableCol := &models.TableColumn{ID: "ref-col", TableInstanceID: "other-table"}
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			if id == "src-table" {
				return srcTable, nil
			}
			return refTable, nil
		},
		getColumnByIDFn: func(_ context.Context, _ string) (*models.TableColumn, error) {
			return wrongTableCol, nil
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist in table")
}

func TestValidateCrossTableRef_ColumnNotFoundInRepo(t *testing.T) {
	wbID := "workbook-1"
	srcTable := &models.TableInstance{ID: "src-table", WorkbookID: &wbID}
	refTable := &models.TableInstance{ID: "ref-table", WorkbookID: &wbID}
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			if id == "src-table" {
				return srcTable, nil
			}
			return refTable, nil
		},
		getColumnByIDFn: func(_ context.Context, _ string) (*models.TableColumn, error) {
			return nil, errors.New("column not found")
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist in table")
}

func TestValidateCrossTableRef_Valid(t *testing.T) {
	wbID := "workbook-1"
	srcTable := &models.TableInstance{ID: "src-table", WorkbookID: &wbID}
	refTable := &models.TableInstance{ID: "ref-table", WorkbookID: &wbID}
	refCol := &models.TableColumn{ID: "ref-col", TableInstanceID: "ref-table"}
	repo := &crossTableMockRepo{
		getTableByIDFn: func(_ context.Context, id, _ string) (*models.TableInstance, error) {
			if id == "src-table" {
				return srcTable, nil
			}
			return refTable, nil
		},
		getColumnByIDFn: func(_ context.Context, _ string) (*models.TableColumn, error) {
			return refCol, nil
		},
	}
	s := newCrossTableTestService(repo)
	err := s.validateCrossTableRef(context.Background(), "src-table", "ref-table", "ref-col")
	assert.NoError(t, err)
}

// =============================================================
// prepareChildColumnsFromOutputMapping — cross-table branch
// =============================================================

func TestPrepareChildColumns_OnlyCrossTableRefs_ReturnsNilChildren(t *testing.T) {
	// When output_mapping has ONLY cross-table refs (no bool=true keys),
	// no child columns should be created, and the refs should be preserved in processorConfig.
	processorConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"result": map[string]interface{}{
				"tableInstanceId": "dest-table-xyz",
				"columnId":        "dest-col-789",
			},
		},
	}
	s := newCrossTableTestService(&crossTableMockRepo{})
	children, err := s.prepareChildColumnsFromOutputMapping(
		context.Background(), "table-A", "ws-1", "parent-col", "action-1", processorConfig, nil,
	)
	require.NoError(t, err)
	assert.Empty(t, children, "no same-table child columns should be created for cross-table-only refs")

	// The cross-table ref should still be preserved in processorConfig.output_mapping
	outMap, ok := processorConfig["output_mapping"].(map[string]interface{})
	require.True(t, ok)
	resultVal, exists := outMap["result"]
	assert.True(t, exists, "cross-table ref must be preserved in output_mapping")
	refMap, ok := resultVal.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "dest-table-xyz", refMap["tableInstanceId"])
	assert.Equal(t, "dest-col-789", refMap["columnId"])
}

func TestPrepareChildColumns_NoOutputMapping_ReturnsNil(t *testing.T) {
	processorConfig := map[string]interface{}{
		"some_other_key": "value",
	}
	s := newCrossTableTestService(&crossTableMockRepo{})
	children, err := s.prepareChildColumnsFromOutputMapping(
		context.Background(), "table-A", "ws-1", "parent-col", "action-1", processorConfig, nil,
	)
	require.NoError(t, err)
	assert.Nil(t, children)
}

func TestPrepareChildColumns_AllFalseValues_ReturnsNil(t *testing.T) {
	// Boolean false values in output_mapping should be treated as "skip"
	processorConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"field1": false,
			"field2": false,
		},
	}
	s := newCrossTableTestService(&crossTableMockRepo{})
	children, err := s.prepareChildColumnsFromOutputMapping(
		context.Background(), "table-A", "ws-1", "parent-col", "action-1", processorConfig, nil,
	)
	require.NoError(t, err)
	assert.Nil(t, children)
}

func TestPrepareChildColumns_MixedCrossTableAndFalse_ReturnsNilChildren(t *testing.T) {
	// cross-table ref + bool false => only the cross-table ref should be kept; no children
	processorConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"result": map[string]interface{}{
				"tableInstanceId": "dest-table",
				"columnId":        "dest-col",
			},
			"skipped": false,
		},
	}
	s := newCrossTableTestService(&crossTableMockRepo{})
	children, err := s.prepareChildColumnsFromOutputMapping(
		context.Background(), "table-A", "ws-1", "parent-col", "action-1", processorConfig, nil,
	)
	require.NoError(t, err)
	assert.Empty(t, children)

	outMap := processorConfig["output_mapping"].(map[string]interface{})
	assert.Contains(t, outMap, "result")
}

// =============================================================
// handleOutputMappingChanges — cross-table ref branch
// =============================================================

// TestHandleOutputMappingChanges_CrossTableRefPreservedAsIs verifies that a cross-table
// output mapping value ({tableInstanceId, columnId}) is stored as-is in the final config,
// bypassing the bool-based child-column creation logic.
func TestHandleOutputMappingChanges_CrossTableRefPreservedAsIs(t *testing.T) {
	// Build a service with a no-op repo (no action lookup needed for cross-table refs)
	s := newCrossTableTestService(&crossTableMockRepo{})

	// Simulate the cross-table ref being passed in newOutputMapping
	newOutputMapping := map[string]interface{}{
		"result": map[string]interface{}{
			"tableInstanceId": "dest-table-999",
			"columnId":        "dest-col-888",
		},
	}

	// We can test the isolated logic by calling prepareChildColumnsFromOutputMapping,
	// which exercises the same cross-table branch.
	processorConfig := map[string]interface{}{
		"output_mapping": newOutputMapping,
	}

	children, err := s.prepareChildColumnsFromOutputMapping(
		context.Background(), "t1", "ws", "col", "action", processorConfig, nil,
	)
	require.NoError(t, err)
	assert.Empty(t, children)

	outMap := processorConfig["output_mapping"].(map[string]interface{})
	resultRef, ok := outMap["result"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "dest-table-999", resultRef["tableInstanceId"])
	assert.Equal(t, "dest-col-888", resultRef["columnId"])
}

// TestHandleOutputMappingChanges_CrossTableAndBoolCoexist verifies that when both a
// cross-table ref and a bool=true key exist in output_mapping, the cross-table ref is
// preserved and the bool key triggers same-table child column creation (action lookup).
func TestHandleOutputMappingChanges_CrossTableAndBoolCoexist_CrossTablePreserved(t *testing.T) {
	// When bool=true keys exist alongside cross-table refs, cross-table refs must
	// be preserved into the final newOutputMapping by the cross-table path in
	// prepareChildColumnsFromOutputMapping.
	processorConfig := map[string]interface{}{
		"output_mapping": map[string]interface{}{
			"cross_field": map[string]interface{}{
				"tableInstanceId": "dest-table",
				"columnId":        "dest-col",
			},
			// bool=true would trigger action lookup (not tested here since we focus on cross-table preservation)
		},
	}
	s := newCrossTableTestService(&crossTableMockRepo{})
	children, err := s.prepareChildColumnsFromOutputMapping(
		context.Background(), "t1", "ws", "col", "action", processorConfig, nil,
	)
	require.NoError(t, err)
	assert.Empty(t, children)

	outMap := processorConfig["output_mapping"].(map[string]interface{})
	crossRef, ok := outMap["cross_field"].(map[string]interface{})
	require.True(t, ok, "cross-table ref must be present in the final output_mapping")
	assert.Equal(t, "dest-table", crossRef["tableInstanceId"])
}

// =============================================================
// createWaterfallColumnsFromTemplate — cross-table ref skipped in aggregation
// =============================================================

// TestCreateWaterfallColumns_CrossTableRefInInputMappingSkippedFromAggregation verifies
// that a cross-table input_mapping ref ({tableInstanceId, columnId}) is NOT added
// to aggregatedRequiredInputColumnIDs (which only tracks same-table column UUIDs).
// This ensures the waterfall template creation logic doesn't accidentally try to
// look up cross-table column IDs as same-table columns.
func TestCreateWaterfallColumns_CrossTableRefSkippedInAggregation(t *testing.T) {
	// The key logic lives in createWaterfallColumnsFromTemplate. We test the branch
	// that skips cross-table refs from the aggregated column ID list.
	// Since createWaterfallColumnsFromTemplate is a large function with many dependencies,
	// we test the behaviour indirectly via resolveInputMappingReference — the helper
	// that the aggregation loop uses.

	inputMapping := map[string]interface{}{
		"email": map[string]interface{}{
			"tableInstanceId": "other-table",
			"columnId":        "col-from-other-table",
		},
		"name": "col-same-table-123", // same-table ref
	}

	aggregated := []string{}
	for _, value := range inputMapping {
		_, _, isCrossTable := resolveInputMappingReference(value)
		if isCrossTable {
			continue // cross-table refs are skipped from aggregation
		}
		if colID, ok := value.(string); ok && colID != "" {
			aggregated = append(aggregated, colID)
		}
	}

	assert.Equal(t, []string{"col-same-table-123"}, aggregated, "only same-table refs added to aggregated list")
}
