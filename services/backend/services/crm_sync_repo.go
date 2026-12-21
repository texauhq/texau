package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// crmSyncRowChunkSize bounds the IN (...) list size per cell-data query.
const crmSyncRowChunkSize = 1000

// PostgresCRMSyncRepository persists CRM sync configs and record mappings in PostgreSQL
// tables public.crm_sync_configs and public.crm_sync_record_map.
type PostgresCRMSyncRepository struct {
	db *gorm.DB
}

// NewPostgresCRMSyncRepository creates a Postgres-backed CRMSyncRepository.
// Returns nil if db is nil so callers can fall back to InMemoryCRMSyncRepository.
func NewPostgresCRMSyncRepository(db *gorm.DB) *PostgresCRMSyncRepository {
	if db == nil {
		return nil
	}
	return &PostgresCRMSyncRepository{db: db}
}

type crmSyncConfigRow struct {
	ID             string     `gorm:"column:id;type:uuid;primaryKey"`
	WorkspaceID    string     `gorm:"column:workspace_id;type:uuid;not null"`
	TableID        string     `gorm:"column:table_id;type:uuid;not null"`
	ConnectionID   string     `gorm:"column:connection_id;type:uuid;not null"`
	Provider       string     `gorm:"column:provider;not null"`
	PortalID       string     `gorm:"column:portal_id;not null"`
	ObjectType     string     `gorm:"column:object_type;not null"`
	FieldMappings  []byte     `gorm:"column:field_mappings;type:jsonb;not null"`
	Direction      string     `gorm:"column:direction;not null"`
	ConflictPolicy string     `gorm:"column:conflict_policy;not null"`
	Cursor         *string    `gorm:"column:cursor"`
	LastSyncedAt   *time.Time `gorm:"column:last_synced_at"`
	Status         string     `gorm:"column:status;not null"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
}

func (crmSyncConfigRow) TableName() string {
	return "public.crm_sync_configs"
}

type crmSyncRecordMapRow struct {
	ID               string    `gorm:"column:id;type:uuid;primaryKey"`
	SyncConfigID     string    `gorm:"column:sync_config_id;type:uuid;not null"`
	TableRowID       string    `gorm:"column:table_row_id;type:uuid;not null"`
	ExternalRecordID string    `gorm:"column:external_record_id;not null"`
	LastSyncedHash   string    `gorm:"column:last_synced_hash;not null"`
	LastSyncedFields []byte    `gorm:"column:last_synced_fields;type:jsonb;not null"`
	LastSyncOrigin   string    `gorm:"column:last_sync_origin;not null"`
	LastSyncedAt     time.Time `gorm:"column:last_synced_at;not null"`
}

func (crmSyncRecordMapRow) TableName() string {
	return "public.crm_sync_record_map"
}

func toCRMSyncConfigRow(cfg *CRMSyncConfig) (*crmSyncConfigRow, error) {
	mappings := cfg.FieldMappings
	if mappings == nil {
		mappings = map[string]string{}
	}
	rawMappings, err := json.Marshal(mappings)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal field_mappings: %w", err)
	}
	var cursor *string
	if strings.TrimSpace(cfg.Cursor) != "" {
		c := cfg.Cursor
		cursor = &c
	}
	return &crmSyncConfigRow{
		ID:             cfg.ID,
		WorkspaceID:    cfg.WorkspaceID,
		TableID:        cfg.TableID,
		ConnectionID:   cfg.ConnectionID,
		Provider:       cfg.Provider,
		PortalID:       cfg.PortalID,
		ObjectType:     cfg.ObjectType,
		FieldMappings:  rawMappings,
		Direction:      cfg.Direction,
		ConflictPolicy: cfg.ConflictPolicy,
		Cursor:         cursor,
		LastSyncedAt:   cfg.LastSyncedAt,
		Status:         cfg.Status,
		CreatedAt:      cfg.CreatedAt,
		UpdatedAt:      cfg.UpdatedAt,
	}, nil
}

func fromCRMSyncConfigRow(row *crmSyncConfigRow) (*CRMSyncConfig, error) {
	if row == nil {
		return nil, nil
	}
	mappings := make(map[string]string)
	if len(row.FieldMappings) > 0 {
		if err := json.Unmarshal(row.FieldMappings, &mappings); err != nil {
			return nil, fmt.Errorf("failed to unmarshal field_mappings: %w", err)
		}
	}
	cursor := ""
	if row.Cursor != nil {
		cursor = *row.Cursor
	}
	var lastSyncedAt *time.Time
	if row.LastSyncedAt != nil {
		t := *row.LastSyncedAt
		lastSyncedAt = &t
	}
	return &CRMSyncConfig{
		ID:             row.ID,
		WorkspaceID:    row.WorkspaceID,
		TableID:        row.TableID,
		ConnectionID:   row.ConnectionID,
		Provider:       row.Provider,
		PortalID:       row.PortalID,
		ObjectType:     row.ObjectType,
		FieldMappings:  mappings,
		Direction:      row.Direction,
		ConflictPolicy: row.ConflictPolicy,
		Cursor:         cursor,
		LastSyncedAt:   lastSyncedAt,
		Status:         row.Status,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}, nil
}

func toCRMSyncRecordMapRow(rec *CRMSyncRecordMap) (*crmSyncRecordMapRow, error) {
	fields := rec.LastSyncedFields
	if fields == nil {
		fields = map[string]string{}
	}
	rawFields, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal last_synced_fields: %w", err)
	}
	return &crmSyncRecordMapRow{
		ID:               rec.ID,
		SyncConfigID:     rec.SyncConfigID,
		TableRowID:       rec.TableRowID,
		ExternalRecordID: rec.ExternalRecordID,
		LastSyncedHash:   rec.LastSyncedHash,
		LastSyncedFields: rawFields,
		LastSyncOrigin:   rec.LastSyncOrigin,
		LastSyncedAt:     rec.LastSyncedAt,
	}, nil
}

func fromCRMSyncRecordMapRow(row *crmSyncRecordMapRow) (*CRMSyncRecordMap, error) {
	if row == nil {
		return nil, nil
	}
	fields := make(map[string]string)
	if len(row.LastSyncedFields) > 0 {
		if err := json.Unmarshal(row.LastSyncedFields, &fields); err != nil {
			return nil, fmt.Errorf("failed to unmarshal last_synced_fields: %w", err)
		}
	}
	return &CRMSyncRecordMap{
		ID:               row.ID,
		SyncConfigID:     row.SyncConfigID,
		TableRowID:       row.TableRowID,
		ExternalRecordID: row.ExternalRecordID,
		LastSyncedHash:   row.LastSyncedHash,
		LastSyncedFields: fields,
		LastSyncOrigin:   row.LastSyncOrigin,
		LastSyncedAt:     row.LastSyncedAt,
	}, nil
}

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") ||
		strings.Contains(msg, "duplicate key value") ||
		strings.Contains(msg, "unique constraint")
}

func (r *PostgresCRMSyncRepository) GetSyncConfig(ctx context.Context, workspaceID, tableID string) (*CRMSyncConfig, error) {
	var row crmSyncConfigRow
	err := r.db.WithContext(ctx).
		Where("workspace_id = ? AND table_id = ?", workspaceID, tableID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCRMSyncConfigNotFound
		}
		return nil, err
	}
	return fromCRMSyncConfigRow(&row)
}

func (r *PostgresCRMSyncRepository) CreateSyncConfig(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	cp := cloneCRMSyncConfig(cfg)
	if cp.ID == "" {
		cp.ID = uuid.Must(uuid.NewV7()).String()
	}
	now := time.Now().UTC()
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = now
	}
	cp.UpdatedAt = now

	row, err := toCRMSyncConfigRow(cp)
	if err != nil {
		return nil, err
	}
	if err := r.db.WithContext(ctx).Create(row).Error; err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrCRMSyncConfigConflict
		}
		return nil, err
	}
	return fromCRMSyncConfigRow(row)
}

func (r *PostgresCRMSyncRepository) UpdateSyncConfig(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	var existing crmSyncConfigRow
	err := r.db.WithContext(ctx).
		Where("workspace_id = ? AND table_id = ?", cfg.WorkspaceID, cfg.TableID).
		First(&existing).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCRMSyncConfigNotFound
		}
		return nil, err
	}

	cp := cloneCRMSyncConfig(cfg)
	cp.ID = existing.ID
	cp.CreatedAt = existing.CreatedAt
	cp.UpdatedAt = time.Now().UTC()

	row, err := toCRMSyncConfigRow(cp)
	if err != nil {
		return nil, err
	}
	// cursor and last_synced_at are owned by the sync run (UpdateSyncProgress); a user edit must not
	// overwrite them with a stale copy. A different object type invalidates the cursor.
	updates := map[string]interface{}{
		"connection_id":   row.ConnectionID,
		"provider":        row.Provider,
		"portal_id":       row.PortalID,
		"object_type":     row.ObjectType,
		"field_mappings":  row.FieldMappings,
		"direction":       row.Direction,
		"conflict_policy": row.ConflictPolicy,
		"status":          row.Status,
		"updated_at":      row.UpdatedAt,
	}
	row.Cursor, row.LastSyncedAt = existing.Cursor, existing.LastSyncedAt
	// The cursor and the record maps describe one object type in one portal. HubSpot ids are only
	// unique per object type and portal, so keeping the maps would address unrelated records.
	retargeted := existing.ObjectType != row.ObjectType || existing.PortalID != row.PortalID
	if retargeted {
		updates["cursor"] = nil
		row.Cursor = nil
	}
	if err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if retargeted {
			if err := tx.Where("sync_config_id = ?", existing.ID).Delete(&crmSyncRecordMapRow{}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&crmSyncConfigRow{}).
			Where("id = ?", existing.ID).
			Updates(updates).Error
	}); err != nil {
		return nil, err
	}
	return fromCRMSyncConfigRow(row)
}

// UpdateSyncProgress writes only the run cursor and last_synced_at.
func (r *PostgresCRMSyncRepository) UpdateSyncProgress(ctx context.Context, configID, cursor string, lastSyncedAt time.Time) error {
	updates := map[string]interface{}{"last_synced_at": lastSyncedAt}
	if cursor != "" {
		updates["cursor"] = cursor
	}
	return r.db.WithContext(ctx).
		Model(&crmSyncConfigRow{}).
		Where("id = ?", configID).
		Updates(updates).Error
}

// TryLockSyncConfig takes a session-level Postgres advisory lock for the config on a dedicated
// connection, so two replicas cannot run the same config at once. release must be called to free it.
func (r *PostgresCRMSyncRepository) TryLockSyncConfig(ctx context.Context, configID string) (func(), bool, error) {
	sqlDB, err := r.db.DB()
	if err != nil {
		return nil, false, err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte("crm_sync:" + configID))
	key := int64(h.Sum64())
	var got bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&got); err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if !got {
		_ = conn.Close()
		return nil, false, nil
	}
	return func() {
		// Unlock with a fresh context: the run's ctx may already be cancelled.
		uctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(uctx, "SELECT pg_advisory_unlock($1)", key)
		_ = conn.Close()
	}, true, nil
}

func (r *PostgresCRMSyncRepository) DeleteSyncConfig(ctx context.Context, workspaceID, tableID string) error {
	res := r.db.WithContext(ctx).
		Where("workspace_id = ? AND table_id = ?", workspaceID, tableID).
		Delete(&crmSyncConfigRow{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrCRMSyncConfigNotFound
	}
	return nil
}

// crmSyncLiveTableFilter keeps background runs (the poll and HubSpot webhooks) away from configs
// whose table or workspace is soft-deleted. Their rows stay in the database, so the foreign keys
// do not remove the config.
const crmSyncLiveTableFilter = `EXISTS (
	SELECT 1 FROM public."TableInstance" t
	JOIN public."Workspace" w ON w.id = t."workspaceId"
	WHERE t.id = crm_sync_configs.table_id AND t."deletedAt" IS NULL AND w."deletedAt" IS NULL
)`

func (r *PostgresCRMSyncRepository) ListSyncConfigsByPortalID(ctx context.Context, provider, portalID string) ([]*CRMSyncConfig, error) {
	var rows []crmSyncConfigRow
	if err := r.db.WithContext(ctx).
		Where("LOWER(provider) = LOWER(?) AND portal_id = ? AND status = ?", provider, portalID, CRMSyncStatusActive).
		Where(crmSyncLiveTableFilter).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*CRMSyncConfig, 0, len(rows))
	for i := range rows {
		cfg, err := fromCRMSyncConfigRow(&rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, nil
}

func (r *PostgresCRMSyncRepository) GetRecordMapByRowID(ctx context.Context, syncConfigID, tableRowID string) (*CRMSyncRecordMap, error) {
	var row crmSyncRecordMapRow
	err := r.db.WithContext(ctx).
		Where("sync_config_id = ? AND table_row_id = ?", syncConfigID, tableRowID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return fromCRMSyncRecordMapRow(&row)
}

func (r *PostgresCRMSyncRepository) GetRecordMapByExternalID(ctx context.Context, syncConfigID, externalRecordID string) (*CRMSyncRecordMap, error) {
	var row crmSyncRecordMapRow
	err := r.db.WithContext(ctx).
		Where("sync_config_id = ? AND external_record_id = ?", syncConfigID, externalRecordID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return fromCRMSyncRecordMapRow(&row)
}

func (r *PostgresCRMSyncRepository) UpsertRecordMap(ctx context.Context, rec *CRMSyncRecordMap) error {
	cp := cloneCRMSyncRecordMap(rec)
	if cp.ID == "" {
		cp.ID = uuid.Must(uuid.NewV7()).String()
	}
	if cp.LastSyncedAt.IsZero() {
		cp.LastSyncedAt = time.Now().UTC()
	}
	row, err := toCRMSyncRecordMapRow(cp)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if row.TableRowID != "" {
			if err := tx.Where(
				"sync_config_id = ? AND table_row_id = ? AND external_record_id <> ?",
				row.SyncConfigID, row.TableRowID, row.ExternalRecordID,
			).Delete(&crmSyncRecordMapRow{}).Error; err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "sync_config_id"},
				{Name: "external_record_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"table_row_id",
				"last_synced_hash",
				"last_synced_fields",
				"last_sync_origin",
				"last_synced_at",
			}),
		}).Create(row).Error
	})
}

func (r *PostgresCRMSyncRepository) ListActiveSyncConfigs(ctx context.Context, provider string) ([]*CRMSyncConfig, error) {
	var rows []crmSyncConfigRow
	q := r.db.WithContext(ctx).Where("status = ?", CRMSyncStatusActive).Where(crmSyncLiveTableFilter)
	if strings.TrimSpace(provider) != "" {
		q = q.Where("LOWER(provider) = LOWER(?)", provider)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*CRMSyncConfig, 0, len(rows))
	for i := range rows {
		cfg, err := fromCRMSyncConfigRow(&rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, nil
}

func (r *PostgresCRMSyncRepository) UnlinkRecordMap(ctx context.Context, syncConfigID, externalRecordID string) error {
	return r.db.WithContext(ctx).
		Where("sync_config_id = ? AND external_record_id = ?", syncConfigID, externalRecordID).
		Delete(&crmSyncRecordMapRow{}).Error
}

// PostgresCRMSyncTableAdapter implements CRMSyncTableAdapter against PostgreSQL
// "TableRow" and "CellData" tables using GORM.
type PostgresCRMSyncTableAdapter struct {
	db *gorm.DB
}

// NewPostgresCRMSyncTableAdapter constructs a Postgres-backed CRMSyncTableAdapter.
func NewPostgresCRMSyncTableAdapter(db *gorm.DB) *PostgresCRMSyncTableAdapter {
	if db == nil {
		return nil
	}
	return &PostgresCRMSyncTableAdapter{db: db}
}

// LoadTableRows reads all non-deleted rows for tableID along with their mapped CellData values.
func (a *PostgresCRMSyncTableAdapter) LoadTableRows(ctx context.Context, tableID string, columnIDs []string) ([]CRMSyncTableRow, error) {
	return a.loadTableRows(ctx, tableID, nil, columnIDs)
}

// LoadTableRowsByID is LoadTableRows limited to rowIDs.
func (a *PostgresCRMSyncTableAdapter) LoadTableRowsByID(ctx context.Context, tableID string, rowIDs []string, columnIDs []string) ([]CRMSyncTableRow, error) {
	if len(rowIDs) == 0 {
		return nil, nil
	}
	return a.loadTableRows(ctx, tableID, rowIDs, columnIDs)
}

func (a *PostgresCRMSyncTableAdapter) loadTableRows(ctx context.Context, tableID string, onlyRowIDs []string, columnIDs []string) ([]CRMSyncTableRow, error) {
	if a == nil || a.db == nil {
		return nil, nil
	}
	var tableRows []models.TableRow
	q := a.db.WithContext(ctx).Where(`"tableInstanceId" = ? AND "deletedAt" IS NULL`, tableID)
	if len(onlyRowIDs) > 0 {
		q = q.Where("id IN ?", onlyRowIDs)
	}
	if err := q.Order("id ASC").Find(&tableRows).Error; err != nil {
		return nil, fmt.Errorf("failed to load table rows for crm sync: %w", err)
	}
	if len(tableRows) == 0 {
		return nil, nil
	}

	rowIDs := make([]string, len(tableRows))
	rowMap := make(map[string]*CRMSyncTableRow, len(tableRows))
	out := make([]CRMSyncTableRow, len(tableRows))
	for i, tr := range tableRows {
		rowIDs[i] = tr.ID
		out[i] = CRMSyncTableRow{
			RowID:  tr.ID,
			Values: make(map[string]interface{}),
		}
		rowMap[tr.ID] = &out[i]
	}

	if len(columnIDs) == 0 {
		return out, nil
	}

	for start := 0; start < len(rowIDs); start += crmSyncRowChunkSize {
		end := start + crmSyncRowChunkSize
		if end > len(rowIDs) {
			end = len(rowIDs)
		}
		var cells []models.CellData
		if err := a.db.WithContext(ctx).
			Where(`"rowId" IN ? AND "columnId" IN ?`, rowIDs[start:end], columnIDs).
			Find(&cells).Error; err != nil {
			return nil, fmt.Errorf("failed to load cell data for crm sync: %w", err)
		}
		for _, cell := range cells {
			row, ok := rowMap[cell.RowID]
			if !ok {
				continue
			}
			if val := extractCellDataValue(&cell); val != nil {
				row.Values[cell.ColumnID] = val
			}
			if cell.UpdatedAt.After(row.UpdatedAt) {
				row.UpdatedAt = cell.UpdatedAt
			}
		}
	}

	return out, nil
}

// UpsertRowCells creates a TableRow if rowID is empty and upserts the provided column values
// into CellData, returning the target rowID.
func (a *PostgresCRMSyncTableAdapter) UpsertRowCells(ctx context.Context, tableID string, rowID string, columnValues map[string]interface{}) (string, error) {
	if a == nil || a.db == nil {
		return rowID, nil
	}
	targetRowID := strings.TrimSpace(rowID)
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if targetRowID == "" {
			newRow := models.TableRow{
				ID:              uuid.Must(uuid.NewV7()).String(),
				TableInstanceID: tableID,
				Version:         1,
			}
			if err := tx.Create(&newRow).Error; err != nil {
				return fmt.Errorf("failed to create table row for crm sync: %w", err)
			}
			targetRowID = newRow.ID
		} else {
			if err := tx.Model(&models.TableRow{}).
				Where(`id = ? AND "tableInstanceId" = ?`, targetRowID, tableID).
				Updates(map[string]interface{}{
					"version":   gorm.Expr("version + 1"),
					"updatedAt": time.Now().UTC(),
				}).Error; err != nil {
				return fmt.Errorf("failed to touch table row for crm sync: %w", err)
			}
		}

		now := time.Now().UTC()
		for colID, rawVal := range columnValues {
			colID = strings.TrimSpace(colID)
			if colID == "" {
				continue
			}
			strVal := canonicalizeSyncValue(rawVal)
			var valPtr *string
			if strVal != "" {
				valPtr = &strVal
			}
			cell := models.CellData{
				ID:               uuid.Must(uuid.NewV7()).String(),
				RowID:            targetRowID,
				ColumnID:         colID,
				ValueText:        valPtr,
				ProcessingStatus: "completed",
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "rowId"},
					{Name: "columnId"},
				},
				DoUpdates: clause.Assignments(map[string]interface{}{
					"valueText":        valPtr,
					"processingStatus": "completed",
					"updatedAt":        now,
				}),
			}).Create(&cell).Error; err != nil {
				return fmt.Errorf("failed to upsert cell (%s, %s) for crm sync: %w", targetRowID, colID, err)
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return targetRowID, nil
}

func extractCellDataValue(cell *models.CellData) interface{} {
	if cell == nil {
		return nil
	}
	if cell.ValueText != nil {
		return *cell.ValueText
	}
	if cell.ValueNumber != nil {
		return cell.ValueNumber
	}
	if cell.ValueBoolean != nil {
		return *cell.ValueBoolean
	}
	if cell.ValueDate != nil {
		return cell.ValueDate.UTC().Format(time.RFC3339)
	}
	if cell.ValueJson != nil {
		return cell.ValueJson
	}
	return nil
}
