package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"gorm.io/gorm"
)

// workspaceDbBytesRedisKey caches metered Postgres bytes per workspace (set by storage:meter_workspace_bytes).
func workspaceDbBytesRedisKey(workspaceID string) string {
	return fmt.Sprintf("quota:ws:%s:db_bytes", workspaceID)
}

// workspaceS3BytesRedisKey caches metered S3 file/webhook bytes per workspace (set by storage:meter_workspace_bytes).
func workspaceS3BytesRedisKey(workspaceID string) string {
	return fmt.Sprintf("quota:ws:%s:s3_bytes", workspaceID)
}

// RowLimitError reports a per-table, workspace-wide row, or DB-storage limit refusal (HTTP 402).
type RowLimitError struct {
	Code    backendErrors.ErrorCode
	Scope   string
	Limit   int64
	Current int64
	Message string
}

func (e *RowLimitError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("%s limit exceeded (%d/%d)", e.Scope, e.Current, e.Limit)
}

// Unwrap exposes a *backendErrors.DomainError so error handlers return HTTP 402 with limit/current details.
func (e *RowLimitError) Unwrap() error {
	return &backendErrors.DomainError{
		Code:       e.Code,
		Message:    e.Error(),
		StatusCode: http.StatusPaymentRequired,
		Details: map[string]interface{}{
			"limit":   e.Limit,
			"current": e.Current,
			"scope":   e.Scope,
		},
	}
}

// CheckRowLimit verifies that adding `adding` rows to `tableID` (or workspace) does not exceed:
// 1. cached workspace DB byte quota (`maxWorkspaceDbBytes`),
// 2. per-table row cap (`rowsPerTable`, overridden by tableMaxRowsOverride if > 0), or
// 3. workspace-wide row cap (`maxWorkspaceRows`).
// Always returns nil for self_host_plan or when an entitlement record is absent in unit tests without billing setup.
func (s *service) CheckRowLimit(ctx context.Context, workspaceID, tableID string, adding int, tableMaxRowsOverride int) error {
	if workspaceID == "" {
		return nil
	}
	ent, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("failed to verify workspace entitlement: %w", err)
	}
	if ent == nil {
		// If no entitlement exists, fall back only to explicit positive override.
		if tableMaxRowsOverride > 0 && tableID != "" && adding > 0 {
			current, cErr := s.repo.CountTableRows(ctx, tableID)
			if cErr != nil {
				return fmt.Errorf("failed to count table rows: %w", cErr)
			}
			if current+adding > tableMaxRowsOverride {
				return &RowLimitError{
					Code:    backendErrors.CodeLimitRows,
					Scope:   "table",
					Limit:   int64(tableMaxRowsOverride),
					Current: int64(current),
					Message: fmt.Sprintf("adding %d rows would exceed your plan's limit of %d rows per table (current: %d)", adding, tableMaxRowsOverride, current),
				}
			}
		}
		return nil
	}
	if ent.IsSelfHost() {
		return nil
	}

	// 1. Workspace DB byte quota check (from Redis cache populated by hourly meter)
	if ent.MaxWorkspaceDbBytes != nil && *ent.MaxWorkspaceDbBytes > 0 && s.redisClient != nil {
		if raw, rErr := s.redisClient.Get(ctx, workspaceDbBytesRedisKey(workspaceID)); rErr == nil && raw != "" {
			if usedBytes, pErr := strconv.ParseInt(raw, 10, 64); pErr == nil && usedBytes >= *ent.MaxWorkspaceDbBytes {
				return &RowLimitError{
					Code:    backendErrors.CodeLimitStorageBytes,
					Scope:   "workspace_db_bytes",
					Limit:   *ent.MaxWorkspaceDbBytes,
					Current: usedBytes,
					Message: fmt.Sprintf("workspace database storage limit reached (%d / %d bytes). Delete unused tables or upgrade your plan.", usedBytes, *ent.MaxWorkspaceDbBytes),
				}
			}
		}
	}

	if adding <= 0 {
		return nil
	}

	// 2. Per-table row cap
	perTableLimit := ent.RowsPerTable
	if tableMaxRowsOverride > 0 && (perTableLimit <= 0 || tableMaxRowsOverride < perTableLimit) {
		perTableLimit = tableMaxRowsOverride
	}
	if perTableLimit > 0 && tableID != "" {
		currentTableRows, cErr := s.repo.CountTableRows(ctx, tableID)
		if cErr != nil {
			return fmt.Errorf("failed to count table rows: %w", cErr)
		}
		if currentTableRows+adding > perTableLimit {
			return &RowLimitError{
				Code:    backendErrors.CodeLimitRows,
				Scope:   "table",
				Limit:   int64(perTableLimit),
				Current: int64(currentTableRows),
				Message: fmt.Sprintf("adding %d rows would exceed your plan's limit of %d rows per table (current: %d)", adding, perTableLimit, currentTableRows),
			}
		}
	}

	// 3. Workspace-wide row cap
	if ent.MaxWorkspaceRows != nil && *ent.MaxWorkspaceRows > 0 {
		currentWorkspaceRows, wErr := s.repo.GetWorkspaceRowCount(ctx, workspaceID)
		if wErr != nil {
			return fmt.Errorf("failed to count workspace rows: %w", wErr)
		}
		if currentWorkspaceRows+int64(adding) > int64(*ent.MaxWorkspaceRows) {
			return &RowLimitError{
				Code:    backendErrors.CodeLimitRows,
				Scope:   "workspace",
				Limit:   int64(*ent.MaxWorkspaceRows),
				Current: currentWorkspaceRows,
				Message: fmt.Sprintf("adding %d rows would exceed your plan's workspace limit of %d total rows (current: %d)", adding, *ent.MaxWorkspaceRows, currentWorkspaceRows),
			}
		}
	}

	return nil
}

// isUnlimitedWorkbookPlan returns true for plans that explicitly allow unlimited workbooks when MaxWorkbooks is nil.
func isUnlimitedWorkbookPlan(ent *models.WorkspaceEntitlement) bool {
	if ent == nil {
		return false
	}
	if ent.IsSelfHost() {
		return true
	}
	switch ent.PlanKey {
	case "platform_plan", "cloud_plan", "enterprise_plan":
		return ent.MaxWorkbooks == nil
	default:
		return false
	}
}
