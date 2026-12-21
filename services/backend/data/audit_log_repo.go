package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// auditLogCreatedHook is called after each successful AuditLog insert. It is set
// once at startup (main.go via SetAuditLogCreatedHook) and read-only thereafter,
// so no mutex is required. The callback receives a copy of the newly created row.
var auditLogCreatedHook func(ctx context.Context, log *models.AuditLog)

// SetAuditLogCreatedHook stores the callback that fires after every AuditLog write.
// Wired from main.go via fx.Invoke so the data package never imports notifications.
func SetAuditLogCreatedHook(h func(ctx context.Context, log *models.AuditLog)) {
	auditLogCreatedHook = h
}

// CreateAuditLog creates a new audit log entry.
// Data is expected to come pre-validated from the service layer with all necessary
func (m *postgresRepositoryManager) CreateAuditLog(ctx context.Context, log models.AuditLog) error {
	// copy value to avoid pointer races
	l := log

	// Force UTC for CreatedAt. The DB column is `timestamp without time zone`, so
	// Postgres stores the wall-clock part of whatever instant we send and the driver
	// reads it back as UTC. If we let GORM's autoCreateTime use time.Now() in the
	// server's local TZ, the read-back wall-clock is shifted by the local offset
	// (e.g. an IST host writes 12:00:00, which then reads back as 12:00:00 UTC and
	// appears 5.5h in the future to clients), breaking relative timestamps.
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now().UTC()
	} else {
		l.CreatedAt = l.CreatedAt.UTC()
	}

	go func(entry models.AuditLog) {
		// use a background ctx with timeout so this detached write isn't cancelled
		ctx2, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := m.db.WithContext(ctx2).Create(&entry).Error; err != nil {
			m.logger.WithError(ctx2, err).Error("Failed to create audit log (async)")
			return
		}
		if auditLogCreatedHook != nil {
			auditLogCreatedHook(ctx2, &entry)
		}
	}(l)

	// Return immediately (best-effort, caller won't get errors)
	return nil
}

// generateAuditMessage creates a human-readable message from the audit log details.
// All required names and context should already be in the details map from service layer

// applyAuditLogUserAndTimeFilters narrows query by the optional "userId" (the user the event
// affected or the one who caused it), the "createdFrom" and "createdTo" time.Time bounds
// (both inclusive) and "excludeEventTypes", a []string of event types to leave out.
func applyAuditLogUserAndTimeFilters(query *gorm.DB, filters map[string]interface{}) *gorm.DB {
	if excluded, ok := filters["excludeEventTypes"].([]string); ok && len(excluded) > 0 {
		query = query.Where("\"eventType\" NOT IN ?", excluded)
	}
	if userID, ok := filters["userId"].(string); ok && userID != "" {
		query = query.Where("(\"affectedUserId\" = ? OR \"initiatedByUserId\" = ?)", userID, userID)
	}
	if from, ok := filters["createdFrom"].(time.Time); ok {
		query = query.Where("\"createdAt\" >= ?", from)
	}
	if to, ok := filters["createdTo"].(time.Time); ok {
		query = query.Where("\"createdAt\" <= ?", to)
	}
	return query
}

// GetAuditLogs retrieves audit logs with optional filters
func (m *postgresRepositoryManager) GetAuditLogs(
	ctx context.Context,
	filters map[string]interface{},
	limit int,
	offset int,
) ([]models.AuditLog, int, error) {

	workspaceID, _ := filters["workspaceId"].(string)
	allowAllWorkspaces, _ := filters["allowAllWorkspaces"].(bool)
	if strings.TrimSpace(workspaceID) == "" && (!allowAllWorkspaces || workspaceID != "") {
		return nil, 0, fmt.Errorf("workspace ID is required to list audit logs")
	}

	var logs []models.AuditLog
	var total int64

	query := m.db.WithContext(ctx).Model(&models.AuditLog{})
	//  OPTIONAL STRING FILTERS
	if idValue, ok := filters["id"]; ok {
		if id, ok := idValue.(string); ok && id != "" {
			query = query.Where("\"id\" = ?", id)
		}
	}

	if organizationIDValue, ok := filters["organizationId"]; ok {
		if organizationID, ok := organizationIDValue.(string); ok && organizationID != "" {
			query = query.Where("\"organizationId\" = ?", organizationID)
		}
	}

	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}

	if eventTypeValue, ok := filters["eventType"]; ok {
		if eventType, ok := eventTypeValue.(string); ok && eventType != "" {
			query = query.Where("\"eventType\" = ?", eventType)
		}
	}

	if affectedUserIDValue, ok := filters["affectedUserId"]; ok {
		if affectedUserID, ok := affectedUserIDValue.(string); ok && affectedUserID != "" {
			query = query.Where("\"affectedUserId\" = ?", affectedUserID)
		}
	}

	if initiatedByUserIDValue, ok := filters["initiatedByUserId"]; ok {
		if initiatedByUserID, ok := initiatedByUserIDValue.(string); ok && initiatedByUserID != "" {
			query = query.Where("\"initiatedByUserId\" = ?", initiatedByUserID)
		}
	}
	if affectedUserEmailValue, ok := filters["affectedUserEmail"]; ok {
		if affectedUserEmail, ok := affectedUserEmailValue.(string); ok && affectedUserEmail != "" {
			query = query.Where("\"affectedUserEmail\" = ?", affectedUserEmail)
		}
	}
	if initiatedByUserEmailValue, ok := filters["initiatedByUserEmail"]; ok {
		if initiatedByUserEmail, ok := initiatedByUserEmailValue.(string); ok && initiatedByUserEmail != "" {
			query = query.Where("\"initiatedByUserEmail\" = ?", initiatedByUserEmail)
		}
	}
	if statusValue, ok := filters["status"]; ok {
		if status, ok := statusValue.(string); ok && status != "" {
			query = query.Where("\"status\" = ?", status)
		}
	}
	//  CREATEDAT FILTER: createdAt (string OR time.Time)
	if createdAtValue, ok := filters["createdAt"]; ok {
		var createdAt time.Time

		switch value := createdAtValue.(type) {

		case time.Time:
			createdAt = value

		case string:
			// Common formats expected from JSON / frontend (taken from date.go)
			formats := []string{
				time.RFC3339,
				time.RFC3339Nano,
				"2006-01-02",
				"2006-01-02T15:04:05",
				"2006-01-02T15:04:05Z",
				"2006-01-02T15:04:05Z07:00",
				"2006-01-02 15:04:05",
				"2006/01/02",
				"01/02/2006",
				"02/01/2006", // European format
				"2006-01-02 15:04:05.000000",
				time.RFC822,
				time.RFC822Z,
				time.RFC1123,
				time.RFC1123Z,
			}

			parsed := false
			for _, format := range formats {
				if t, err := time.Parse(format, value); err == nil {
					createdAt = t
					parsed = true
					break
				}
			}

			if !parsed {
				return nil, 0, fmt.Errorf("invalid createdAt format: %s", value)
			}

		default:
			return nil, 0, fmt.Errorf("createdAt must be a string or time")
		}

		query = query.Where("\"createdAt\" >= ?", createdAt)
	}
	query = applyAuditLogUserAndTimeFilters(query, filters)
	// COUNT + FETCH rows
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.
		Order("\"createdAt\" DESC").
		Limit(limit).
		Offset(offset).
		Find(&logs).Error

	return logs, int(total), err
}

// GetAuditLogsByUserId retrieves audit logs for a specific affected user
func (m *postgresRepositoryManager) GetAuditLogsByUserId(ctx context.Context, userID string, limit int) ([]models.AuditLog, error) {
	var logs []models.AuditLog
	err := m.db.WithContext(ctx).
		Where("\"affectedUserId\" = ?", userID).
		Order("\"createdAt\" DESC").
		Limit(limit).
		Find(&logs).Error
	return logs, err
}
