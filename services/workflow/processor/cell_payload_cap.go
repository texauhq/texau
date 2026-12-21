package workflow

import (
	"encoding/json"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

var defaultMaxCellPayloadBytes = map[string]int{
	"trial_plan":      32 * 1024,
	"platform_plan":   64 * 1024,
	"cloud_plan":      128 * 1024,
	"enterprise_plan": 512 * 1024,
}

// MaxCellPayloadBytesForPlan returns the per-cell stored byte limit for planTier,
// preferring explicitLimit when > 0 and returning 0 (unlimited) for self_host_plan and unknown tiers.
func MaxCellPayloadBytesForPlan(planTier string, explicitLimit int) int {
	if planTier == "self_host_plan" {
		return 0
	}
	if explicitLimit > 0 {
		return explicitLimit
	}
	if limit, ok := defaultMaxCellPayloadBytes[planTier]; ok {
		return limit
	}
	// Legacy or unset planTier: no cap, as before plan-based caps existed.
	return 0
}

// CapCellPayload enforces maxBytes on a serialized JSON payload. When oversized, it returns
// a compact valid JSON sentinel containing a safe prefix preview and original byte count.
func CapCellPayload(raw string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(raw) <= maxBytes {
		return raw, false
	}

	previewCap := maxBytes / 2
	if previewCap > 1024 {
		previewCap = 1024
	}
	if previewCap < 0 {
		previewCap = 0
	}
	preview := raw
	if len(preview) > previewCap {
		preview = strings.ToValidUTF8(preview[:previewCap], "")
	}

	b, err := json.Marshal(map[string]interface{}{
		"_truncated":      true,
		"_original_bytes": len(raw),
		"_max_bytes":      maxBytes,
		"_preview":        preview,
	})
	if err != nil || len(b) > maxBytes {
		fallback, _ := json.Marshal(map[string]interface{}{
			"_truncated":      true,
			"_original_bytes": len(raw),
		})
		if len(fallback) <= maxBytes {
			return string(fallback), true
		}
		if maxBytes >= len("null") {
			return "null", true
		}
		return "0", true // valid JSON even with a one-byte limit
	}
	return string(b), true
}

// CapTextPayload truncates a plain string to maxBytes while preserving valid UTF-8.
func CapTextPayload(raw string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(raw) <= maxBytes {
		return raw, false
	}
	const suffix = "...[truncated]"
	limit := maxBytes - len(suffix)
	if limit <= 0 {
		return strings.ToValidUTF8(raw[:maxBytes], ""), true
	}
	return strings.ToValidUTF8(raw[:limit], "") + suffix, true
}

// capExpansionCell also keeps the in-memory value consistent with the capped
// fields when the source row's child cells are added to the row cache.
func capExpansionCell(cell *entities.CellData, maxBytes int) {
	if maxBytes <= 0 {
		return
	}
	if cell.RowResponse != nil {
		if capped, changed := CapCellPayload(*cell.RowResponse, maxBytes); changed {
			cell.RowResponse = &capped
		}
	}

	valueChanged := false
	if cell.ValueJson != nil {
		if capped, changed := CapCellPayload(*cell.ValueJson, maxBytes); changed {
			cell.ValueJson = &capped
			valueChanged = true
		}
	}
	if cell.ValueText != nil {
		if capped, changed := CapTextPayload(*cell.ValueText, maxBytes); changed {
			cell.ValueText = &capped
			valueChanged = true
		}
	}
	if valueChanged {
		data.ExtractValueFromCell(cell)
	}
}

func (we *WorkflowExecutor) expansionCellPayloadLimit(payload *entities.EventPayload) int {
	if we.lruCacheManager != nil {
		if job, found := we.lruCacheManager.GetJobCache(payload.JobId); found && job != nil && job.MaxCellPayloadBytes > 0 {
			return job.MaxCellPayloadBytes
		}
	}
	// The message still carries the entitlement if the LRU evicted the job entry.
	return MaxCellPayloadBytesForPlan(payload.PlanTier, payload.MaxCellPayloadBytes)
}
