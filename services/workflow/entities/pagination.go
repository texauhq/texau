package entities

import "encoding/json"

// PaginationConfig defines configuration for API pagination
// This is embedded inside ActionRegistry.ActionConfig
type PaginationConfig struct {
	AutoFetch       bool   `json:"auto_fetch,omitempty" yaml:"auto_fetch,omitempty"`             // Follow all available pages even without a user-supplied limit.
	Type            string `json:"type,omitempty" yaml:"type,omitempty"`                         // "cursor", "offset", "page"
	PaginationParam string `json:"pagination_param,omitempty" yaml:"pagination_param,omitempty"` // API param name for pagination position (e.g. "after" for cursor, "skip" for offset)
	LimitParam      string `json:"limit_param,omitempty" yaml:"limit_param,omitempty"`           // API param name for limit (e.g. "first", "limit")
	MaxCount        int    `json:"max_count,omitempty" yaml:"max_count,omitempty"`               // Hard limit for total rows to fetch
	PageSize        int    `json:"page_size,omitempty" yaml:"page_size,omitempty"`               // Rows per page (limit)
	ZeroBasedIndex  bool   `json:"zero_based_index,omitempty" yaml:"zero_based_index,omitempty"` // When true, {{page}} starts at 0 instead of 1
	NextValuePath   string `json:"next_value_path,omitempty" yaml:"next_value_path,omitempty"`   // JSONPath to extract next cursor from response
	IdentityPath    string `json:"identity_path,omitempty" yaml:"identity_path,omitempty"`       // Per-record ID path, independent of mapped outputs.
	TotalCountPath  string `json:"total_count_path,omitempty" yaml:"total_count_path,omitempty"` // Optional total for offset APIs.
	DedupKey        string `json:"dedup_key,omitempty" yaml:"dedup_key,omitempty"`               // Output parameter name used as unique key for incremental dedup (e.g. "id", "email")
}

// "pagination":{
//       "type":"cursor",
//       "pagination_param":"after",
//       "max_count": 10000,
//       "page_size": 100,
//       "next_value_path":"$.response.paging.next.after"
//     }

// ParsePaginationConfig extracts a PaginationConfig from an ActionRegistry.ActionConfig JSON string.
// Returns nil, nil if actionConfig is nil/empty or has no "pagination" key.
func ParsePaginationConfig(actionConfig *string) (*PaginationConfig, error) {
	if actionConfig == nil || *actionConfig == "" {
		return nil, nil
	}

	var temp struct {
		Pagination *PaginationConfig `json:"pagination"`
	}
	if err := json.Unmarshal([]byte(*actionConfig), &temp); err != nil {
		return nil, err
	}

	return temp.Pagination, nil
}
