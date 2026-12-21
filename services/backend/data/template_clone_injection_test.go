package data

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const injectedStatement = "SELECT 1"

// injectionPayload closes a SQL string literal and appends a second statement.
const injectionPayload = "x'); " + injectedStatement + "; --"

func TestGenerateTableColumnsInsertsSQL_DoesNotEmitInjectedDataSemanticType(t *testing.T) {
	columns := []expandedColumn{
		{
			UUID: "11111111-1111-1111-1111-111111111111",
			Node: Node{
				ID:               "c1",
				Name:             "C1",
				Type:             "static",
				DataType:         "text",
				DataSemanticType: injectionPayload,
			},
		},
	}
	columnMapping := map[string]ColumnMappingEntry{
		"11111111-1111-1111-1111-111111111111": {Key: "c1", Sequence: 1},
	}

	sql, err := generateTableColumnsInsertsSQL(columns, columnMapping, tableColumnLookupIndexes{}, "22222222-2222-2222-2222-222222222222", "2026-01-01 00:00:00")
	require.NoError(t, err)

	assert.NotContains(t, sql, injectedStatement, "injected statement must not reach the generated SQL")
	assert.Equal(t, 1, strings.Count(sql, ";"), "generated SQL must contain exactly one statement terminator per INSERT")
}

func TestGenerateTableColumnsInsertsSQL_DoesNotEmitInjectedColumnType(t *testing.T) {
	columns := []expandedColumn{
		{
			UUID: "11111111-1111-1111-1111-111111111111",
			Node: Node{
				ID:       "c1",
				Name:     "C1",
				Type:     injectionPayload,
				DataType: "text",
			},
		},
	}
	columnMapping := map[string]ColumnMappingEntry{
		"11111111-1111-1111-1111-111111111111": {Key: "c1", Sequence: 1},
	}

	sql, err := generateTableColumnsInsertsSQL(columns, columnMapping, tableColumnLookupIndexes{}, "22222222-2222-2222-2222-222222222222", "2026-01-01 00:00:00")
	require.NoError(t, err)

	assert.NotContains(t, sql, injectedStatement, "injected statement must not reach the generated SQL")
	assert.Equal(t, 1, strings.Count(sql, ";"), "generated SQL must contain exactly one statement terminator per INSERT")
}

func TestGenerateTableColumnsInsertsSQL_DoesNotEmitInjectedDataType(t *testing.T) {
	columns := []expandedColumn{
		{
			UUID: "11111111-1111-1111-1111-111111111111",
			Node: Node{
				ID:       "c1",
				Name:     "C1",
				Type:     "static",
				DataType: injectionPayload,
			},
		},
	}
	columnMapping := map[string]ColumnMappingEntry{
		"11111111-1111-1111-1111-111111111111": {Key: "c1", Sequence: 1},
	}

	sql, err := generateTableColumnsInsertsSQL(columns, columnMapping, tableColumnLookupIndexes{}, "22222222-2222-2222-2222-222222222222", "2026-01-01 00:00:00")
	require.NoError(t, err)

	assert.NotContains(t, sql, injectedStatement, "injected statement must not reach the generated SQL")
	assert.Equal(t, 1, strings.Count(sql, ";"), "generated SQL must contain exactly one statement terminator per INSERT")
}

func TestGenerateTableColumnsInsertsSQL_KeepsValidEnumValues(t *testing.T) {
	columns := []expandedColumn{
		{
			UUID: "11111111-1111-1111-1111-111111111111",
			Node: Node{
				ID:               "c1",
				Name:             "C1",
				Type:             "static",
				DataType:         "string",
				DataSemanticType: "companyDomain",
			},
		},
	}
	columnMapping := map[string]ColumnMappingEntry{
		"11111111-1111-1111-1111-111111111111": {Key: "c1", Sequence: 1},
	}

	sql, err := generateTableColumnsInsertsSQL(columns, columnMapping, tableColumnLookupIndexes{}, "22222222-2222-2222-2222-222222222222", "2026-01-01 00:00:00")
	require.NoError(t, err)

	assert.Contains(t, sql, "'companyDomain'")
	assert.Contains(t, sql, "'static'")
	assert.Contains(t, sql, "'text'")
}

func TestGenerateWebhookConfigsSQL_DoesNotEmitInjectedMethod(t *testing.T) {
	columns := []expandedColumn{
		{
			UUID:            "11111111-1111-1111-1111-111111111111",
			WebhookConfigID: "33333333-3333-3333-3333-333333333333",
			Node: Node{
				ID:   "c1",
				Name: "C1",
				Type: "out",
				ColumnConfig: &ColumnConfig{
					OutConfigWebhook: &WebhookConfig{
						URL:    "https://example.com/hook",
						Method: injectionPayload,
					},
				},
			},
		},
	}

	sql := generateWebhookConfigsSQL(
		columns,
		map[string]ColumnMappingEntry{},
		tableColumnLookupIndexes{},
		"22222222-2222-2222-2222-222222222222",
		"44444444-4444-4444-4444-444444444444",
		"55555555-5555-5555-5555-555555555555",
		"66666666-6666-6666-6666-666666666666",
		"2026-01-01 00:00:00",
	)

	require.NotEmpty(t, sql)
	assert.NotContains(t, sql, injectedStatement, "injected statement must not reach the generated SQL")
	assert.Equal(t, 1, strings.Count(sql, ";"), "generated SQL must contain exactly one statement terminator per INSERT")
}

func TestValidateNodeEnumValuesForClone(t *testing.T) {
	tests := []struct {
		name      string
		nodes     []Node
		wantError bool
	}{
		{
			name: "Valid node",
			nodes: []Node{{
				ID:               "c1",
				Type:             "static",
				DataType:         "text",
				DataSemanticType: "companyDomain",
			}},
			wantError: false,
		},
		{
			name: "Valid node with aliased data type",
			nodes: []Node{{
				ID:       "c1",
				Type:     "processor",
				DataType: "string",
			}},
			wantError: false,
		},
		{
			name: "Injected data semantic type",
			nodes: []Node{{
				ID:               "c1",
				Type:             "static",
				DataSemanticType: injectionPayload,
			}},
			wantError: true,
		},
		{
			name: "Injected column type",
			nodes: []Node{{
				ID:   "c1",
				Type: injectionPayload,
			}},
			wantError: true,
		},
		{
			name: "Injected data type",
			nodes: []Node{{
				ID:       "c1",
				Type:     "static",
				DataType: injectionPayload,
			}},
			wantError: true,
		},
		{
			name: "Injected webhook method",
			nodes: []Node{{
				ID:   "c1",
				Type: "out",
				ColumnConfig: &ColumnConfig{
					OutConfigWebhook: &WebhookConfig{Method: injectionPayload},
				},
			}},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &ValidationResult{}
			validateNodeEnumValuesForClone(tt.nodes, result)
			assert.Equal(t, tt.wantError, result.HasErrors(), result.Error())
		})
	}
}

func TestGenerateWebhookConfigsSQL_PreservesJSONBodyMapping(t *testing.T) {
	bodyMapping := map[string]interface{}{"note": "revenue > 1M"}
	expected, err := json.Marshal(map[string]string{"note": "revenue > 1M"})
	require.NoError(t, err)

	columns := []expandedColumn{
		{
			UUID:            "11111111-1111-1111-1111-111111111111",
			WebhookConfigID: "33333333-3333-3333-3333-333333333333",
			Node: Node{
				ID:   "c1",
				Name: "C1",
				Type: "out",
				ColumnConfig: &ColumnConfig{
					OutConfigWebhook: &WebhookConfig{
						URL:         "https://example.com/hook",
						Method:      "POST",
						BodyMapping: bodyMapping,
					},
				},
			},
		},
	}

	sql := generateWebhookConfigsSQL(
		columns,
		map[string]ColumnMappingEntry{},
		tableColumnLookupIndexes{},
		"22222222-2222-2222-2222-222222222222",
		"44444444-4444-4444-4444-444444444444",
		"55555555-5555-5555-5555-555555555555",
		"66666666-6666-6666-6666-666666666666",
		"2026-01-01 00:00:00",
	)

	assert.Contains(t, sql, string(expected), "the JSON body mapping must be stored exactly as marshalled")
}
