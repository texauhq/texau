package utils

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

type stubDirectDataManager struct {
	cells map[string]*entities.CellData
	err   error
	calls int
}

func (s *stubDirectDataManager) GetCell(_ context.Context, rowID, columnID string) (*entities.CellData, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	if cell, ok := s.cells[rowID+":"+columnID]; ok {
		return cell, nil
	}
	return nil, fmt.Errorf("cell not found: %w", gorm.ErrRecordNotFound)
}

func (s *stubDirectDataManager) GetCellByTableAndColumn(_ context.Context, _, _, _ string, _ int) (*entities.CellData, error) {
	return nil, errors.New("not implemented")
}

func (s *stubDirectDataManager) LookupCellByKey(_ context.Context, _, _, _, _, _ string) (*entities.CellData, error) {
	return nil, errors.New("not implemented")
}

func (s *stubDirectDataManager) LookupCountByKey(_ context.Context, _, _, _, _ string) (int, error) {
	return 0, errors.New("not implemented")
}

func TestResolveValue_DirectModeColumnUUIDLookup(t *testing.T) {
	const (
		presentColUUID = "0195a1b2-c3d4-7000-8000-000000000001"
		missingUUID    = "0195a1b2-c3d4-7000-8000-000000000099"
	)

	tests := []struct {
		name     string
		varName  string
		req      *ExecutionRequest
		opts     SubstitutionOptions
		expected string
		found    bool
	}{
		{
			name:    "direct mode reads cell value when input_mapping holds a column UUID present in CellData",
			varName: "channel",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"channel": presentColUUID,
						},
					},
				},
				CellData: map[string]*entities.CellData{
					presentColUUID: {Value: "C0123456789"},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeColumnID,
				FieldInputMappingMode: map[string]string{
					"channel": InputMappingModeDirect,
				},
			},
			expected: "C0123456789",
			found:    true,
		},
		{
			name:    "global direct mode reads cell value when input_mapping holds a column UUID present in CellData",
			varName: "campaign_id",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"campaign_id": presentColUUID,
						},
					},
				},
				CellData: map[string]*entities.CellData{
					presentColUUID: {Value: "camp_42"},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
			},
			expected: "camp_42",
			found:    true,
		},
		{
			name:    "direct mode returns literal string when value is not a UUID",
			varName: "channel",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"channel": "#general",
						},
					},
				},
				CellData: map[string]*entities.CellData{
					presentColUUID: {Value: "C0123456789"},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeColumnID,
				FieldInputMappingMode: map[string]string{
					"channel": InputMappingModeDirect,
				},
			},
			expected: "#general",
			found:    true,
		},
		{
			name:    "direct mode returns literal UUID when UUID is not present in CellData",
			varName: "campaign_id",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"campaign_id": missingUUID,
						},
					},
				},
				CellData: map[string]*entities.CellData{
					presentColUUID: {Value: "camp_42"},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeDirect,
			},
			expected: missingUUID,
			found:    true,
		},
		{
			name:    "direct mode returns not found when column UUID is present in CellData with nil value",
			varName: "channel",
			req: &ExecutionRequest{
				Node: &entities.Node{
					ColumnConfig: &entities.ColumnConfig{
						InputMapping: map[string]string{
							"channel": presentColUUID,
						},
					},
				},
				CellData: map[string]*entities.CellData{
					presentColUUID: {Value: nil},
				},
			},
			opts: SubstitutionOptions{
				InputMappingMode: InputMappingModeColumnID,
				FieldInputMappingMode: map[string]string{
					"channel": InputMappingModeDirect,
				},
			},
			expected: "",
			found:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val, found := resolveValue(tt.varName, tt.req, tt.opts)
			assert.Equal(t, tt.found, found)
			assert.Equal(t, tt.expected, val)
		})
	}
}

func TestResolveValue_DirectModeDataManagerFallback(t *testing.T) {
	const (
		rowID        = "row-1"
		limitColUUID = "0195a1b2-c3d4-7000-8000-000000000010"
		emptyColUUID = "0195a1b2-c3d4-7000-8000-000000000011"
		externalUUID = "0195a1b2-c3d4-7000-8000-000000000099"
	)

	t.Run("resolves direct-mode column UUID via DataManager when CellData is nil", func(t *testing.T) {
		dm := &stubDirectDataManager{
			cells: map[string]*entities.CellData{
				rowID + ":" + limitColUUID: {Value: 50},
			},
		}
		req := &ExecutionRequest{
			Ctx:         context.Background(),
			RowId:       rowID,
			DataManager: dm,
			Node: &entities.Node{
				ColumnConfig: &entities.ColumnConfig{
					InputMapping: map[string]string{
						"limit": limitColUUID,
					},
				},
			},
		}
		opts := SubstitutionOptions{
			InputMappingMode: InputMappingModeColumnID,
			FieldInputMappingMode: map[string]string{
				"limit": InputMappingModeDirect,
			},
		}

		val, found := resolveValue("limit", req, opts)
		assert.True(t, found)
		assert.Equal(t, "50", val)
		assert.Equal(t, 1, dm.calls)
		assert.NotNil(t, req.CellData[limitColUUID], "fetched cell should be cached in req.CellData")

		// Second lookup uses cached CellData without another DataManager call.
		val2, found2 := resolveValue("limit", req, opts)
		assert.True(t, found2)
		assert.Equal(t, "50", val2)
		assert.Equal(t, 1, dm.calls)
	})

	t.Run("returns not found when DataManager returns cell with nil value", func(t *testing.T) {
		dm := &stubDirectDataManager{
			cells: map[string]*entities.CellData{
				rowID + ":" + emptyColUUID: {Value: nil},
			},
		}
		req := &ExecutionRequest{
			Ctx:         context.Background(),
			RowId:       rowID,
			DataManager: dm,
			Node: &entities.Node{
				ColumnConfig: &entities.ColumnConfig{
					InputMapping: map[string]string{
						"limit": emptyColUUID,
					},
				},
			},
		}
		opts := SubstitutionOptions{
			InputMappingMode: InputMappingModeColumnID,
			FieldInputMappingMode: map[string]string{
				"limit": InputMappingModeDirect,
			},
		}

		val, found := resolveValue("limit", req, opts)
		assert.False(t, found)
		assert.Equal(t, "", val)
	})

	t.Run("preserves external UUID literal when DataManager has no cell for it", func(t *testing.T) {
		dm := &stubDirectDataManager{
			cells: map[string]*entities.CellData{},
		}
		req := &ExecutionRequest{
			Ctx:         context.Background(),
			RowId:       rowID,
			DataManager: dm,
			Node: &entities.Node{
				ColumnConfig: &entities.ColumnConfig{
					InputMapping: map[string]string{
						"campaign_id": externalUUID,
					},
				},
			},
		}
		opts := SubstitutionOptions{
			InputMappingMode: InputMappingModeDirect,
		}

		val, found := resolveValue("campaign_id", req, opts)
		assert.True(t, found)
		assert.Equal(t, externalUUID, val)
		assert.Equal(t, 1, dm.calls)
	})

	t.Run("database error leaves the field unresolved instead of sending the raw UUID", func(t *testing.T) {
		dm := &stubDirectDataManager{err: errors.New("connection refused")}
		req := &ExecutionRequest{
			Ctx:         context.Background(),
			RowId:       rowID,
			DataManager: dm,
			Node: &entities.Node{
				ColumnConfig: &entities.ColumnConfig{
					InputMapping: map[string]string{
						"limit": limitColUUID,
					},
				},
			},
		}
		opts := SubstitutionOptions{
			InputMappingMode: InputMappingModeColumnID,
			FieldInputMappingMode: map[string]string{
				"limit": InputMappingModeDirect,
			},
		}

		val, found := resolveValue("limit", req, opts)
		assert.False(t, found)
		assert.Equal(t, "", val)
		assert.Equal(t, 1, dm.calls)
	})
}

func TestResolveValue_DirectTemplatePlaceholders(t *testing.T) {
	const (
		c1 = "0195a1b2-c3d4-7000-8000-0000000000a1"
		c2 = "0195a1b2-c3d4-7000-8000-0000000000a2"
		c3 = "0195a1b2-c3d4-7000-8000-0000000000a3"
	)
	mk := func(text string, cells map[string]*entities.CellData, dm DataManagerInterface) *ExecutionRequest {
		return &ExecutionRequest{
			RowId: "row1", CellData: cells, DataManager: dm,
			Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{InputMapping: map[string]string{"text": text}}},
		}
	}
	opts := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID, FieldInputMappingMode: map[string]string{"text": InputMappingModeDirect}, TemplateDirectFields: map[string]bool{"text": true}}

	t.Run("literal unchanged", func(t *testing.T) {
		v, ok := resolveValue("text", mk("hello world", nil, nil), opts)
		assert.True(t, ok)
		assert.Equal(t, "hello world", v)
	})
	t.Run("plain UUID reads cell", func(t *testing.T) {
		v, ok := resolveValue("text", mk(c1, map[string]*entities.CellData{c1: {Value: "Ann"}}, nil), opts)
		assert.True(t, ok)
		assert.Equal(t, "Ann", v)
	})
	tpl := "Hi {{" + c1 + "}}, from {{" + c2 + "}}"
	t.Run("preloaded cells", func(t *testing.T) {
		cells := map[string]*entities.CellData{c1: {Value: "Ann"}, c2: {Value: "Acme"}}
		v, ok := resolveValue("text", mk(tpl, cells, nil), opts)
		assert.True(t, ok)
		assert.Equal(t, "Hi Ann, from Acme", v)
	})
	t.Run("cells via DataManager are fetched and cached", func(t *testing.T) {
		dm := &stubDirectDataManager{cells: map[string]*entities.CellData{
			"row1:" + c1: {Value: "Ann"}, "row1:" + c2: {Value: "Acme"},
		}}
		req := mk(tpl, nil, dm)
		v, ok := resolveValue("text", req, opts)
		assert.True(t, ok)
		assert.Equal(t, "Hi Ann, from Acme", v)
		assert.Contains(t, req.CellData, c1)
	})
	t.Run("optional empty placeholder becomes empty", func(t *testing.T) {
		dm := &stubDirectDataManager{}
		v, ok := resolveValue("text", mk("Hi{{"+c3+"?}}!", nil, dm), opts)
		assert.True(t, ok)
		assert.Equal(t, "Hi!", v)
	})
	t.Run("required missing placeholder is unresolved", func(t *testing.T) {
		dm := &stubDirectDataManager{}
		_, ok := resolveValue("text", mk("Hi {{"+c3+"}}", nil, dm), opts)
		assert.False(t, ok)
	})
	t.Run("self-referencing field name does not loop", func(t *testing.T) {
		dm := &stubDirectDataManager{}
		v, ok := resolveValue("text", mk("{{text}}", nil, dm), opts)
		assert.True(t, ok)
		assert.Equal(t, "{{text}}", v)
		assert.Zero(t, dm.calls)
	})
	t.Run("non-UUID placeholder stays literal", func(t *testing.T) {
		v, ok := resolveValue("text", mk("Hi {{first_name}}", nil, &stubDirectDataManager{}), opts)
		assert.True(t, ok)
		assert.Equal(t, "Hi {{first_name}}", v)
	})
	t.Run("literal placeholder mixed with column placeholder", func(t *testing.T) {
		cells := map[string]*entities.CellData{c1: {Value: "Ann"}}
		v, ok := resolveValue("text", mk("{{first_name}} {{"+c1+"}}", cells, nil), opts)
		assert.True(t, ok)
		assert.Equal(t, "{{first_name}} Ann", v)
	})
	t.Run("select field is not expanded", func(t *testing.T) {
		cells := map[string]*entities.CellData{c1: {Value: "Ann"}}
		o := SubstitutionOptions{InputMappingMode: InputMappingModeColumnID, FieldInputMappingMode: map[string]string{"text": InputMappingModeDirect}}
		v, ok := resolveValue("text", mk("Hi {{"+c1+"}}", cells, nil), o)
		assert.True(t, ok)
		assert.Equal(t, "Hi {{"+c1+"}}", v)
	})
	t.Run("real read error fails field even for optional placeholder", func(t *testing.T) {
		dm := &stubDirectDataManager{err: errors.New("db down")}
		_, ok := resolveValue("text", mk("Hi{{"+c3+"?}}", nil, dm), opts)
		assert.False(t, ok)
	})
	t.Run("TemplateDirectInputFields excludes select", func(t *testing.T) {
		f := TemplateDirectInputFields(`[{"name":"a","input_type":"direct"},{"name":"b","type":"select"},{"name":"c","type":"select","input_type":"direct"},{"name":"d"}]`)
		assert.Equal(t, map[string]bool{"a": true}, f)
	})
	t.Run("global direct mode does not expand", func(t *testing.T) {
		cells := map[string]*entities.CellData{c1: {Value: "Ann"}}
		g := SubstitutionOptions{InputMappingMode: InputMappingModeDirect}
		v, ok := resolveValue("text", mk("Hi {{"+c1+"}}", cells, nil), g)
		assert.True(t, ok)
		assert.Equal(t, "Hi {{"+c1+"}}", v)
	})
	t.Run("nil cell value is cached", func(t *testing.T) {
		dm := &stubDirectDataManager{cells: map[string]*entities.CellData{"row1:" + c1: {Value: nil}}}
		req := mk("A{{"+c1+"?}}B", nil, dm)
		v, ok := resolveValue("text", req, opts)
		assert.True(t, ok)
		assert.Equal(t, "AB", v)
		assert.Contains(t, req.CellData, c1)
	})
}
