package entities

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func strPtr(s string) *string { return &s }

func TestParsePaginationConfig(t *testing.T) {
	tests := []struct {
		name       string
		input      *string
		wantConfig *PaginationConfig
		wantErr    bool
	}{
		{
			name:       "nil input",
			input:      nil,
			wantConfig: nil,
			wantErr:    false,
		},
		{
			name:       "empty string input",
			input:      strPtr(""),
			wantConfig: nil,
			wantErr:    false,
		},
		{
			name:       "invalid json",
			input:      strPtr("{bad json"),
			wantConfig: nil,
			wantErr:    true,
		},
		{
			name:       "no pagination key",
			input:      strPtr(`{"url": "https://api.com", "method": "GET"}`),
			wantConfig: nil,
			wantErr:    false,
		},
		{
			name:  "valid cursor config with all fields",
			input: strPtr(`{"pagination":{"type":"cursor","pagination_param":"after","limit_param":"first","max_count":10000,"page_size":100,"next_value_path":"$.paging.next.after"}}`),
			wantConfig: &PaginationConfig{
				Type:            "cursor",
				PaginationParam: "after",
				LimitParam:      "first",
				MaxCount:        10000,
				PageSize:        100,
				NextValuePath:   "$.paging.next.after",
			},
			wantErr: false,
		},
		{
			name:  "valid offset config with custom params",
			input: strPtr(`{"pagination":{"type":"offset","pagination_param":"skip","limit_param":"top","max_count":500,"page_size":50}}`),
			wantConfig: &PaginationConfig{
				Type:            "offset",
				PaginationParam: "skip",
				LimitParam:      "top",
				MaxCount:        500,
				PageSize:        50,
			},
			wantErr: false,
		},
		{
			name:  "page config parses zero based index flag",
			input: strPtr(`{"pagination":{"type":"page","page_size":25,"zero_based_index":true}}`),
			wantConfig: &PaginationConfig{
				Type:           "page",
				PageSize:       25,
				ZeroBasedIndex: true,
			},
			wantErr: false,
		},
		{
			name:  "minimal config with only type",
			input: strPtr(`{"pagination":{"type":"cursor"}}`),
			wantConfig: &PaginationConfig{
				Type: "cursor",
			},
			wantErr: false,
		},
		{
			name:       "pagination null value",
			input:      strPtr(`{"pagination":null}`),
			wantConfig: nil,
			wantErr:    false,
		},
		{
			name:  "extra fields ignored",
			input: strPtr(`{"pagination":{"type":"cursor","unknown_field":"foo"},"other_top_level":"bar"}`),
			wantConfig: &PaginationConfig{
				Type: "cursor",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePaginationConfig(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantConfig, got)
			}
		})
	}
}
