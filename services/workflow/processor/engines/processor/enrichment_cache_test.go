package processor

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestExtractRequestDataForCache_IncludesDirectMappedInputs(t *testing.T) {
	engine := &Engine{}
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{
					"email":  "col-email",
					"region": "us",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-email": {Value: "user@example.com"},
		},
	}
	actionRegistry := &entities.ActionRegistry{
		InputParameterSchema: `[{"name":"email","type":"text"},{"name":"region","type":"select"}]`,
	}

	result := engine.extractRequestDataForCache(context.TODO(), req, actionRegistry)

	assert.Equal(t, map[string]interface{}{
		"email":  "user@example.com",
		"region": "us",
	}, result)
}

func TestShouldUseEnrichmentCache_DisablesPagination(t *testing.T) {
	engine := &Engine{}

	assert.True(t, engine.shouldUseEnrichmentCache(nil))
	assert.True(t, engine.shouldUseEnrichmentCache(&utils.ExecutionRequest{}))
	assert.False(t, engine.shouldUseEnrichmentCache(&utils.ExecutionRequest{
		PaginationConfig: &entities.PaginationConfig{Type: "page"},
	}))
}

func TestShouldStoreInEnrichmentCache_OnlyCompletedResults(t *testing.T) {
	notFoundErr := errors.New("not found")

	tests := []struct {
		name   string
		result *utils.ExecutionResult
		err    error
		want   bool
	}{
		{"completed result", utils.NewCompletedResult("jane@example.com", nil), nil, true},
		{"not found result", utils.NewNotFoundResult(notFoundErr, nil), nil, false},
		{"failed result", utils.NewFailedResult(notFoundErr), nil, false},
		{"nil result", nil, nil, false},
		{"processing error", utils.NewCompletedResult("jane@example.com", nil), notFoundErr, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, shouldStoreInEnrichmentCache(tt.result, tt.err))
		})
	}
}

// An input the row data does not hold (a cross-table reference) must keep the
// request out of the shared cache, or every such request shares the key of "{}".
func TestExtractRequestDataForCache_UnresolvedInputSkipsCache(t *testing.T) {
	engine := &Engine{}
	req := &utils.ExecutionRequest{
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{
			InputMapping: entities.FlexibleStringMap{"company_linkedin_url": "xt:tbl:col:row"},
		}},
		CellData: map[string]*entities.CellData{},
	}
	got := engine.extractRequestDataForCache(context.TODO(), req, nil)
	assert.Empty(t, got)
	assert.False(t, engine.isEligibleForGlobalEnrichmentCache(context.TODO(), req, nil, false, "", nil, got))
}

func TestExtractRequestDataForCache_TemplateDirectField(t *testing.T) {
	const col = "0195a1b2-c3d4-7000-8000-0000000000a1"
	engine := &Engine{}
	schema := `[{"name":"text","input_type":"direct"}]`
	ar := &entities.ActionRegistry{InputParameterSchema: schema}
	mk := func(cells map[string]*entities.CellData) *utils.ExecutionRequest {
		return &utils.ExecutionRequest{
			Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{"text": "Hi {{" + col + "}}"},
			}},
			CellData: cells,
		}
	}

	a := engine.extractRequestDataForCache(context.TODO(), mk(map[string]*entities.CellData{col: {Value: "Ann"}}), ar)
	b := engine.extractRequestDataForCache(context.TODO(), mk(map[string]*entities.CellData{col: {Value: "Bob"}}), ar)
	assert.Equal(t, "Hi Ann", a["text"])
	assert.Equal(t, "Hi Bob", b["text"])

	// Required cell is empty: expansion fails, row must skip the shared cache.
	failed := engine.extractRequestDataForCache(context.TODO(), mk(map[string]*entities.CellData{}), ar)
	assert.Nil(t, failed)
	assert.False(t, engine.isEligibleForGlobalEnrichmentCache(context.TODO(), mk(nil), ar, false, "", nil, failed))

	// Without {{ the literal is used as before.
	lit := mk(nil)
	lit.Node.ColumnConfig.InputMapping = entities.FlexibleStringMap{"text": "plain"}
	assert.Equal(t, "plain", engine.extractRequestDataForCache(context.TODO(), lit, ar)["text"])
}
