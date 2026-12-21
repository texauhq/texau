package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type tableColumnSnapshot struct {
	ID               string      `json:"id"`
	ColumnName       string      `json:"columnName"`
	DisplayName      string      `json:"displayName"`
	ColumnType       string      `json:"columnType"`
	ColumnOrder      int         `json:"columnOrder"`
	DataType         string      `json:"dataType"`
	IsVisible        bool        `json:"isVisible"`
	ProcessorConfig  interface{} `json:"processorConfig,omitempty"`
	DerivedConfig    interface{} `json:"derivedConfig,omitempty"`
	DatasourceConfig interface{} `json:"datasourceConfig,omitempty"`
	OutConfig        interface{} `json:"outConfig,omitempty"`
}

// normalizeSnapshotConfig ensures []byte / json.RawMessage / JSON-string configs are
// decoded into structured Go values so models.JSONB.Value() never base64-encodes or
// double-encodes them.
func normalizeSnapshotConfig(raw interface{}) interface{} {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case json.RawMessage:
		if len(v) == 0 {
			return nil
		}
		var out interface{}
		if err := json.Unmarshal(v, &out); err == nil {
			return out
		}
		return string(v)
	case []byte:
		if len(v) == 0 {
			return nil
		}
		var out interface{}
		if err := json.Unmarshal(v, &out); err == nil {
			return out
		}
		return string(v)
	case string:
		trimmed := strings.TrimSpace(v)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			var out interface{}
			if err := json.Unmarshal([]byte(trimmed), &out); err == nil {
				return out
			}
		}
		return v
	default:
		return raw
	}
}

// SnapshotTableConfig captures the current table & column configuration as an immutable version.
func (s *service) SnapshotTableConfig(ctx context.Context, workspaceID, tableID, userID, reason string) (*models.TableConfigVersion, error) {
	var created *models.TableConfigVersion
	err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		v, err := s.snapshotTableConfigTx(txCtx, workspaceID, tableID, userID, reason)
		if err != nil {
			return err
		}
		created = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *service) snapshotTableConfigTx(txCtx context.Context, workspaceID, tableID, userID, reason string) (*models.TableConfigVersion, error) {
	table, err := s.repo.GetTableByIDWithColumns(txCtx, tableID, workspaceID)
	if err != nil || table == nil {
		return nil, backenderr.NewNotFoundError("Table not found")
	}

	latest, err := s.repo.GetLatestTableConfigVersionNumber(txCtx, workspaceID, tableID)
	if err != nil {
		return nil, fmt.Errorf("failed to determine next version number: %w", err)
	}

	cols := make([]tableColumnSnapshot, 0, len(table.Columns))
	for _, c := range table.Columns {
		cols = append(cols, tableColumnSnapshot{
			ID:               c.ID,
			ColumnName:       c.ColumnName,
			DisplayName:      c.DisplayName,
			ColumnType:       c.ColumnType,
			ColumnOrder:      c.ColumnOrder,
			DataType:         c.DataType,
			IsVisible:        c.IsVisible,
			ProcessorConfig:  normalizeSnapshotConfig(c.ProcessorConfig),
			DerivedConfig:    normalizeSnapshotConfig(c.DerivedConfig),
			DatasourceConfig: normalizeSnapshotConfig(c.DatasourceConfig),
			OutConfig:        normalizeSnapshotConfig(c.OutConfig),
		})
	}

	trimmedReason := strings.TrimSpace(reason)
	if trimmedReason == "" {
		trimmedReason = "auto"
	}

	var createdBy *string
	if strings.TrimSpace(userID) != "" {
		u := strings.TrimSpace(userID)
		createdBy = &u
	}

	version := &models.TableConfigVersion{
		WorkspaceID:     workspaceID,
		TableInstanceID: tableID,
		VersionNumber:   latest + 1,
		Reason:          trimmedReason,
		Snapshot: models.JSONB{
			"tableName": table.Name,
			"settings":  table.Settings,
			"columns":   cols,
		},
		CreatedByUserID: createdBy,
	}

	if err := s.repo.CreateTableConfigVersion(txCtx, version); err != nil {
		return nil, fmt.Errorf("failed to save table config version: %w", err)
	}
	return version, nil
}

// ListTableConfigVersions returns config versions for a table newest-first.
func (s *service) ListTableConfigVersions(ctx context.Context, workspaceID, tableID string, limit int) ([]models.TableConfigVersion, error) {
	if tbl, err := s.repo.GetTableByID(ctx, tableID, workspaceID); err != nil || tbl == nil {
		return nil, backenderr.NewNotFoundError("Table not found")
	}
	return s.repo.ListTableConfigVersions(ctx, workspaceID, tableID, limit)
}

// RollbackTableConfig restores column configurations from a saved TableConfigVersion
// inside a transaction. It takes a pre-rollback snapshot first and records a "rollback" version.
func (s *service) RollbackTableConfig(ctx context.Context, workspaceID, tableID, versionID, userID string) (*models.TableConfigVersion, error) {
	var rolledBack *models.TableConfigVersion
	err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		table, err := s.repo.GetTableByIDWithColumns(txCtx, tableID, workspaceID)
		if err != nil || table == nil {
			return backenderr.NewNotFoundError("Table not found")
		}

		target, err := s.repo.GetTableConfigVersion(txCtx, workspaceID, tableID, versionID)
		if err != nil || target == nil {
			return backenderr.NewNotFoundError("Table config version not found")
		}

		if _, err := s.snapshotTableConfigTx(txCtx, workspaceID, tableID, userID, "pre_rollback"); err != nil {
			return fmt.Errorf("failed to take pre-rollback snapshot: %w", err)
		}

		rawCols, err := json.Marshal(target.Snapshot["columns"])
		if err != nil {
			return fmt.Errorf("invalid snapshot columns: %w", err)
		}
		var cols []tableColumnSnapshot
		if err := json.Unmarshal(rawCols, &cols); err != nil {
			return fmt.Errorf("failed to decode snapshot columns: %w", err)
		}

		liveCols := make(map[string]struct{}, len(table.Columns))
		for _, c := range table.Columns {
			liveCols[c.ID] = struct{}{}
		}

		for _, c := range cols {
			if _, isLive := liveCols[c.ID]; !isLive {
				// Column may have been soft-deleted after the snapshot; restore if present on this table.
				delCol, gErr := s.repo.GetColumnByIDUnscoped(txCtx, tableID, c.ID)
				if gErr != nil || delCol == nil {
					continue
				}
				if rErr := s.repo.RestoreTableColumn(txCtx, tableID, c.ID); rErr != nil {
					return fmt.Errorf("failed to restore deleted column %s: %w", c.ID, rErr)
				}
			}
			updates := map[string]interface{}{
				"columnName":       c.ColumnName,
				"displayName":      c.DisplayName,
				"columnOrder":      c.ColumnOrder,
				"isVisible":        c.IsVisible,
				"processorConfig":  c.ProcessorConfig,
				"derivedConfig":    c.DerivedConfig,
				"datasourceConfig": c.DatasourceConfig,
				"outConfig":        c.OutConfig,
			}
			if err := s.repo.UpdateTableColumn(txCtx, c.ID, updates); err != nil {
				return fmt.Errorf("failed to restore column %s: %w", c.ID, err)
			}
		}

		rb, err := s.snapshotTableConfigTx(txCtx, workspaceID, tableID, userID, "rollback")
		if err != nil {
			return err
		}
		rolledBack = rb
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rolledBack, nil
}

// autoSnapshotTableConfig best-effort records a config snapshot after schema/column mutations.
func (s *service) autoSnapshotTableConfig(ctx context.Context, workspaceID, tableID, userID, reason string) {
	if tbl, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID); err != nil || tbl == nil {
		return
	}
	if _, err := s.SnapshotTableConfig(ctx, workspaceID, tableID, userID, reason); err != nil && s.logger != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"workspace_id": workspaceID,
			"table_id":     tableID,
			"reason":       reason,
		}).Warn("Failed to record auto TableConfigVersion snapshot")
	}
}
