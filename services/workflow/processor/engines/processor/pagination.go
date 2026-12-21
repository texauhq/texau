package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// PaginationStrategy defines how to apply pagination parameters to API requests.
type PaginationStrategy interface {
	ApplyPagination(queryParams map[string]string, offset, limit int)
}

// OffsetPaginationStrategy uses standard offset/limit pagination.
type OffsetPaginationStrategy struct {
	OffsetParam string
	LimitParam  string
}

func (s *OffsetPaginationStrategy) ApplyPagination(queryParams map[string]string, offset, limit int) {
	offsetKey := s.OffsetParam
	if offsetKey == "" {
		offsetKey = "offset"
	}
	limitKey := s.LimitParam
	if limitKey == "" {
		limitKey = "limit"
	}
	if _, has := queryParams[offsetKey]; !has {
		queryParams[offsetKey] = strconv.Itoa(offset)
	}
	if _, has := queryParams[limitKey]; !has {
		queryParams[limitKey] = strconv.Itoa(limit)
	}
}

// CursorPaginationStrategy uses cursor-based pagination.
type CursorPaginationStrategy struct {
	LimitParam string
}

func (s *CursorPaginationStrategy) ApplyPagination(queryParams map[string]string, _, limit int) {
	limitKey := s.LimitParam
	if limitKey == "" {
		limitKey = "limit"
	}
	if _, has := queryParams[limitKey]; !has {
		queryParams[limitKey] = strconv.Itoa(limit)
	}
}

// TemplatePaginationStrategy relies entirely on explicit templates.
type TemplatePaginationStrategy struct{}

func (s *TemplatePaginationStrategy) ApplyPagination(_ map[string]string, _, _ int) {}

type paginationVars struct {
	Limit          int
	Offset         int
	Cursor         string
	PageSize       int
	ZeroBasedIndex bool
}

func paginationPageNumber(vars paginationVars) int {
	pageSize := vars.PageSize
	if pageSize <= 0 {
		pageSize = vars.Limit
	}
	return calculatePage(vars.Offset, pageSize, vars.ZeroBasedIndex)
}

func substitutePaginationVarsInString(s string, vars paginationVars) (result string, skip bool) {
	result = s
	if strings.Contains(result, "{{limit}}") {
		result = strings.ReplaceAll(result, "{{limit}}", strconv.Itoa(vars.Limit))
	}
	if strings.Contains(result, "{{offset}}") {
		result = strings.ReplaceAll(result, "{{offset}}", strconv.Itoa(vars.Offset))
	}
	if strings.Contains(result, "{{page}}") {
		result = strings.ReplaceAll(result, "{{page}}", strconv.Itoa(paginationPageNumber(vars)))
	}

	hasAfter := strings.Contains(result, "{{after}}")
	hasCursor := strings.Contains(result, "{{cursor}}")
	if hasAfter || hasCursor {
		if vars.Cursor != "" && vars.Cursor != "0" {
			cursorValue := vars.Cursor
			if parsed, ok := parseCursorJSONArray(vars.Cursor); ok && len(parsed) == 1 {
				if formatted, ok := formatCursorValue(parsed[0]); ok && formatted != "" {
					cursorValue = formatted
				}
			}
			result = strings.ReplaceAll(result, "{{after}}", cursorValue)
			result = strings.ReplaceAll(result, "{{cursor}}", cursorValue)
		} else {
			skip = true
		}
	}

	return result, skip
}

func substitutePaginationVarsInMap(m map[string]interface{}, vars paginationVars) map[string]interface{} {
	result := make(map[string]interface{}, len(m))
	cursorValue, cursorIsJSON := parseCursorJSON(vars.Cursor)
	for k, v := range m {
		switch val := v.(type) {
		case string:
			if (val == "{{after}}" || val == "{{cursor}}") && cursorIsJSON {
				result[k] = cursorValue
				continue
			}
			substituted, skip := substitutePaginationVarsInString(val, vars)
			if skip {
				continue
			}
			switch val {
			case "{{limit}}":
				result[k] = vars.Limit
			case "{{offset}}":
				result[k] = vars.Offset
			case "{{page}}":
				result[k] = paginationPageNumber(vars)
			default:
				result[k] = substituted
			}
		case map[string]interface{}:
			result[k] = substitutePaginationVarsInMap(val, vars)
		case []interface{}:
			result[k] = substitutePaginationVarsInArray(val, vars)
		default:
			result[k] = v
		}
	}
	return result
}

func substitutePaginationVarsInArray(arr []interface{}, vars paginationVars) []interface{} {
	result := make([]interface{}, 0, len(arr))
	cursorValue, cursorIsJSON := parseCursorJSON(vars.Cursor)
	for _, v := range arr {
		switch val := v.(type) {
		case string:
			if (val == "{{after}}" || val == "{{cursor}}") && cursorIsJSON {
				switch typed := cursorValue.(type) {
				case []interface{}:
					result = append(result, typed...)
				default:
					result = append(result, typed)
				}
				continue
			}
			substituted, skip := substitutePaginationVarsInString(val, vars)
			if skip {
				continue
			}
			switch val {
			case "{{limit}}":
				result = append(result, vars.Limit)
			case "{{offset}}":
				result = append(result, vars.Offset)
			case "{{page}}":
				result = append(result, paginationPageNumber(vars))
			default:
				result = append(result, substituted)
			}
		case map[string]interface{}:
			result = append(result, substitutePaginationVarsInMap(val, vars))
		case []interface{}:
			result = append(result, substitutePaginationVarsInArray(val, vars))
		default:
			result = append(result, v)
		}
	}
	return result
}

func parseCursorJSON(cursor string) (interface{}, bool) {
	trimmed := strings.TrimSpace(cursor)
	if trimmed == "" {
		return nil, false
	}
	if !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "{") {
		return nil, false
	}
	var decoded interface{}
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return nil, false
	}
	return decoded, true
}

func parseCursorJSONArray(cursor string) ([]interface{}, bool) {
	decoded, ok := parseCursorJSON(cursor)
	if !ok {
		return nil, false
	}
	arr, ok := decoded.([]interface{})
	if !ok {
		return nil, false
	}
	return arr, true
}

func unwrapSingleElementJSONArray(cursor string) (string, bool) {
	arr, ok := parseCursorJSONArray(cursor)
	if !ok || len(arr) != 1 {
		return "", false
	}
	formatted, ok := formatCursorValue(arr[0])
	if !ok || formatted == "" {
		return "", false
	}
	return formatted, true
}

func calculatePage(offset, limit int, zeroBased bool) int {
	if limit <= 0 {
		if zeroBased {
			return 0
		}
		return 1
	}
	page := offset / limit
	if !zeroBased {
		page++
		if page < 1 {
			return 1
		}
		return page
	}
	if page < 0 {
		return 0
	}
	return page
}

func (e *Engine) determinePaginationStrategy(ctx context.Context, actionConfig map[string]interface{}, pagConfig *entities.PaginationConfig) (PaginationStrategy, error) {
	var paginationParam, limitParam string
	if pagConfig != nil {
		paginationParam = pagConfig.PaginationParam
		limitParam = pagConfig.LimitParam
	}

	paginationStrategy, ok := actionConfig["paginationStrategy"].(string)
	if !ok || paginationStrategy == "" {
		e.logger.Debug(ctx, "No pagination strategy specified in action config - pagination params must be defined via templates")
		return nil, nil
	}

	switch paginationStrategy {
	case "cursor":
		return &CursorPaginationStrategy{LimitParam: limitParam}, nil
	case "offset", "page":
		return &OffsetPaginationStrategy{OffsetParam: paginationParam, LimitParam: limitParam}, nil
	case "template":
		return &TemplatePaginationStrategy{}, nil
	default:
		err := fmt.Errorf("unknown pagination strategy '%s' specified in action config. Valid values are: 'cursor', 'offset', 'template'", paginationStrategy)
		e.logger.WithError(ctx, err).WithFields(map[string]any{
			"pagination_strategy": paginationStrategy,
		}).Error("Invalid pagination strategy specified in action config")
		return nil, err
	}
}

func (e *Engine) extractNextCursor(ctx context.Context, responseJSON interface{}, paginationConfig *entities.PaginationConfig) (string, error) {
	if paginationConfig == nil || paginationConfig.NextValuePath == "" {
		return "", nil
	}

	results, err := utils.ExtractWithPositionPreservation(responseJSON, paginationConfig.NextValuePath)
	if err != nil {
		e.logger.WithError(ctx, err).WithField("path", paginationConfig.NextValuePath).Warn("Failed to extract next cursor using path, pagination will stop")
		return "", nil
	}
	if len(results) == 1 {
		if cursor, ok := results[0].(string); ok && (cursor == "" || paginationConfig.AutoFetch) {
			return cursor, nil
		}
	}
	if len(results) > 0 && results[0] != nil {
		if cursor, ok := formatCursorValue(results); ok {
			if paginationConfig.PaginationParam == "" {
				if singleValue, ok := unwrapSingleElementJSONArray(cursor); ok {
					return singleValue, nil
				}
			}
			if arrayCursor := extractArrayCursor(responseJSON, paginationConfig, cursor); arrayCursor != "" {
				return arrayCursor, nil
			}
			return cursor, nil
		}
	}

	return "", nil
}

func extractArrayCursor(responseJSON interface{}, paginationConfig *entities.PaginationConfig, cursor string) string {
	if paginationConfig == nil || paginationConfig.PaginationParam == "" {
		return ""
	}

	var responseMap map[string]interface{}
	switch v := responseJSON.(type) {
	case map[string]interface{}:
		responseMap = v
	default:
		return ""
	}

	value, ok := responseMap[paginationConfig.PaginationParam]
	if !ok {
		return ""
	}

	arrayValue, ok := value.([]interface{})
	if !ok || len(arrayValue) == 0 {
		return ""
	}

	if cursor == "" {
		marshaled, err := json.Marshal(arrayValue)
		if err != nil {
			return ""
		}
		return string(marshaled)
	}

	firstValue, ok := formatCursorValue(arrayValue[0])
	if !ok || firstValue != cursor {
		return ""
	}

	marshaled, err := json.Marshal(arrayValue)
	if err != nil {
		return ""
	}
	return string(marshaled)
}

func formatCursorValue(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, v != ""
	case json.Number:
		return v.String(), v.String() != ""
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false
		}
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10), true
		}
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case float32:
		fv := float64(v)
		if math.IsNaN(fv) || math.IsInf(fv, 0) {
			return "", false
		}
		if fv == math.Trunc(fv) {
			return strconv.FormatInt(int64(fv), 10), true
		}
		return strconv.FormatFloat(fv, 'f', -1, 64), true
	case int:
		return strconv.FormatInt(int64(v), 10), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int32:
		return strconv.FormatInt(int64(v), 10), true
	case int16:
		return strconv.FormatInt(int64(v), 10), true
	case int8:
		return strconv.FormatInt(int64(v), 10), true
	case uint:
		return strconv.FormatUint(uint64(v), 10), true
	case uint64:
		return strconv.FormatUint(v, 10), true
	case uint32:
		return strconv.FormatUint(uint64(v), 10), true
	case uint16:
		return strconv.FormatUint(uint64(v), 10), true
	case uint8:
		return strconv.FormatUint(uint64(v), 10), true
	case []interface{}:
		marshaled, err := json.Marshal(v)
		if err != nil {
			return "", false
		}
		return string(marshaled), true
	default:
		return fmt.Sprintf("%v", v), true
	}
}

func processorPaginationState(req *utils.ExecutionRequest) (offset int, cursor string, limit int) {
	if req == nil {
		return 0, "", 1
	}

	cursor = req.CurrentCursor
	if cursor != "" {
		if parsed, err := strconv.Atoi(cursor); err == nil {
			offset = parsed
		}
	}

	limit = req.PageSize
	if limit <= 0 {
		limit = req.TotalRows
	}
	if limit <= 0 {
		limit = 1
	}

	return offset, cursor, limit
}

func processorRowAPICacheKey(actionID string, req *utils.ExecutionRequest) string {
	if req == nil {
		return actionID
	}
	// Copies of the same action can map separate inputs on one row.
	if req.Node != nil && req.Node.ID != "" {
		actionID = fmt.Sprintf("%s::column=%s", actionID, req.Node.ID)
	}
	if req.JobID != "" {
		actionID = fmt.Sprintf("%s::job=%s", actionID, req.JobID)
	}
	if accountID := req.CredentialAccountID(); accountID != "" {
		actionID = fmt.Sprintf("%s::account=%s", actionID, accountID)
	}
	if req.PaginationConfig == nil {
		return actionID
	}
	return fmt.Sprintf("%s::cursor=%s::limit=%d", actionID, req.CurrentCursor, req.PageSize)
}

func shouldApplyPaginationVars(req *utils.ExecutionRequest) bool {
	return req != nil && req.PaginationConfig != nil
}
