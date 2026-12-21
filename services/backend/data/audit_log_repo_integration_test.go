package data

// import (
// 	"context"
// 	"database/sql"
// 	"regexp"
// 	"testing"
// 	"time"

// 	"github.com/DATA-DOG/go-sqlmock"
// 	"github.com/stretchr/testify/assert"
// 	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
// )

// func TestCreateAuditLog_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	log := &models.AuditLog{
// 		OrganizationID: StringPtr("org-123"),
// 		WorkspaceID:    StringPtr("workspace-456"),
// 		EventType:      StringPtr("USER_INVITED"),
// 		Status:         StringPtr("success"),
// 	}

// 	// Expect INSERT query (async, so we just expect it to be called)
// 	h.SQLMock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "audit_logs"`)).
// 		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
// 			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
// 			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
// 			sqlmock.AnyArg(), sqlmock.AnyArg()).
// 		WillReturnResult(sqlmock.NewResult(1, 1))

// 	// Call the method
// 	err := h.Repo.CreateAuditLog(ctx, log)

// 	// Should return nil immediately (async)
// 	assert.NoError(t, err)

// 	// Wait a bit for async operation
// 	time.Sleep(100 * time.Millisecond)
// }

// func TestGetAuditLogs_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	filters := map[string]interface{}{
// 		"organizationId": "org-123",
// 		"limit":          10,
// 		"offset":         0,
// 	}

// 	now := time.Now()

// 	// Expect COUNT query
// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM "audit_logs"`)).
// 		WithArgs("org-123").
// 		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

// 	// Expect SELECT query
// 	rows := sqlmock.NewRows([]string{
// 		"id", "organizationId", "workspaceId", "eventType", "status",
// 		"initiatedByUserId", "affectedUserId", "affectedResourceType",
// 		"affectedResourceId", "metadata", "ipAddress", "userAgent",
// 		"createdAt", "updatedAt",
// 	}).
// 		AddRow("log-1", "org-123", "workspace-456", "USER_INVITED", "success",
// 			"user-1", "user-2", "user", "user-2", []byte(`{}`), "127.0.0.1", "Mozilla",
// 			now, now).
// 		AddRow("log-2", "org-123", "workspace-456", "USER_REMOVED", "success",
// 			"user-1", "user-3", "user", "user-3", []byte(`{}`), "127.0.0.1", "Mozilla",
// 			now, now)

// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "audit_logs"`)).
// 		WithArgs("org-123", 10, 0).
// 		WillReturnRows(rows)

// 	// Call the method
// 	logs, total, err := h.Repo.GetAuditLogs(ctx, filters)

// 	// Assertions
// 	assert.NoError(t, err)
// 	assert.Equal(t, int64(2), total)
// 	assert.Len(t, logs, 2)
// 	assert.Equal(t, "log-1", logs[0].ID)
// 	assert.Equal(t, "log-2", logs[1].ID)

// 	// Verify all expectations were met
// 	assert.NoError(t, h.SQLMock.ExpectationsWereMet())
// }

// func TestGetAuditLogsByUserId_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	userID := "user-123"
// 	limit := 5

// 	now := time.Now()

// 	// Expect SELECT query with user ID filter
// 	rows := sqlmock.NewRows([]string{
// 		"id", "organizationId", "workspaceId", "eventType", "status",
// 		"initiatedByUserId", "affectedUserId", "affectedResourceType",
// 		"affectedResourceId", "metadata", "ipAddress", "userAgent",
// 		"createdAt", "updatedAt",
// 	}).
// 		AddRow("log-1", "org-123", "workspace-456", "USER_INVITED", "success",
// 			userID, "user-2", "user", "user-2", []byte(`{}`), "127.0.0.1", "Mozilla",
// 			now, now)

// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "audit_logs"`)).
// 		WithArgs(userID, userID, 5).
// 		WillReturnRows(rows)

// 	// Call the method
// 	logs, err := h.Repo.GetAuditLogsByUserId(ctx, userID, limit)

// 	// Assertions
// 	assert.NoError(t, err)
// 	assert.Len(t, logs, 1)
// 	assert.Equal(t, "log-1", logs[0].ID)

// 	// Verify all expectations were met
// 	assert.NoError(t, h.SQLMock.ExpectationsWereMet())
// }

// func TestGetAuditLogs_WithMultipleFilters_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	filters := map[string]interface{}{
// 		"organizationId":     "org-123",
// 		"workspaceId":        "workspace-456",
// 		"eventType":          "USER_INVITED",
// 		"affectedUserId":     "user-2",
// 		"initiatedByUserId":  "user-1",
// 		"status":             "success",
// 		"limit":              10,
// 		"offset":             0,
// 	}

// 	// Expect COUNT query with all filters
// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM "audit_logs"`)).
// 		WithArgs("user-2", "USER_INVITED", "user-1", "org-123", "success", "workspace-456").
// 		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

// 	now := time.Now()

// 	// Expect SELECT query with all filters
// 	rows := sqlmock.NewRows([]string{
// 		"id", "organizationId", "workspaceId", "eventType", "status",
// 		"initiatedByUserId", "affectedUserId", "affectedResourceType",
// 		"affectedResourceId", "metadata", "ipAddress", "userAgent",
// 		"createdAt", "updatedAt",
// 	}).
// 		AddRow("log-1", "org-123", "workspace-456", "USER_INVITED", "success",
// 			"user-1", "user-2", "user", "user-2", []byte(`{}`), "127.0.0.1", "Mozilla",
// 			now, now)

// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "audit_logs"`)).
// 		WithArgs("user-2", "EVENT", "user-1", "org-123", "success", "workspace-456", 10, 0).
// 		WillReturnRows(rows)

// 	// Call the method
// 	logs, total, err := h.Repo.GetAuditLogs(ctx, filters)

// 	// Assertions
// 	assert.NoError(t, err)
// 	assert.Equal(t, int64(1), total)
// 	assert.Len(t, logs, 1)
// }

// func TestGetAuditLogs_EmptyResult_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	filters := map[string]interface{}{
// 		"organizationId": "org-nonexistent",
// 		"limit":          10,
// 		"offset":         0,
// 	}

// 	// Expect COUNT query returning 0
// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM "audit_logs"`)).
// 		WithArgs("org-nonexistent").
// 		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

// 	// Expect SELECT query returning empty result
// 	rows := sqlmock.NewRows([]string{
// 		"id", "organizationId", "workspaceId", "eventType", "status",
// 		"initiatedByUserId", "affectedUserId", "affectedResourceType",
// 		"affectedResourceId", "metadata", "ipAddress", "userAgent",
// 		"createdAt", "updatedAt",
// 	})

// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "audit_logs"`)).
// 		WithArgs("org-nonexistent", 10, 0).
// 		WillReturnRows(rows)

// 	// Call the method
// 	logs, total, err := h.Repo.GetAuditLogs(ctx, filters)

// 	// Assertions
// 	assert.NoError(t, err)
// 	assert.Equal(t, int64(0), total)
// 	assert.Len(t, logs, 0)

// 	// Verify all expectations were met
// 	assert.NoError(t, h.SQLMock.ExpectationsWereMet())
// }

// func TestGetAuditLogs_WithCreatedAtFilter_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	testTime := time.Now().Add(-24 * time.Hour)

// 	filters := map[string]interface{}{
// 		"organizationId": "org-123",
// 		"createdAt":      testTime,
// 		"limit":          10,
// 		"offset":         0,
// 	}

// 	// Expect COUNT query with createdAt filter
// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM "audit_logs"`)).
// 		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

// 	now := time.Now()

// 	// Expect SELECT query with createdAt filter
// 	rows := sqlmock.NewRows([]string{
// 		"id", "organizationId", "workspaceId", "eventType", "status",
// 		"initiatedByUserId", "affectedUserId", "affectedResourceType",
// 		"affectedResourceId", "metadata", "ipAddress", "userAgent",
// 		"createdAt", "updatedAt",
// 	}).
// 		AddRow("log-1", "org-123", "workspace-456", "USER_INVITED", "success",
// 			"user-1", "user-2", "user", "user-2", []byte(`{}`), "127.0.0.1", "Mozilla",
// 			now, now)

// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "audit_logs"`)).
// 		WillReturnRows(rows)

// 	// Call the method
// 	logs, total, err := h.Repo.GetAuditLogs(ctx, filters)

// 	// Assertions
// 	assert.NoError(t, err)
// 	assert.Equal(t, int64(1), total)
// 	assert.Len(t, logs, 1)
// }

// func TestGetAuditLogs_InvalidCreatedAtString_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	filters := map[string]interface{}{
// 		"organizationId": "org-123",
// 		"createdAt":      "invalid-date-format",
// 		"limit":          10,
// 		"offset":         0,
// 	}

// 	// Call the method
// 	logs, total, err := h.Repo.GetAuditLogs(ctx, filters)

// 	// Assertions - should return error for invalid date format
// 	assert.Error(t, err)
// 	assert.Contains(t, err.Error(), "invalid createdAt format")
// 	assert.Nil(t, logs)
// 	assert.Equal(t, int64(0), total)
// }

// func TestGetAuditLogs_DatabaseError_Integration(t *testing.T) {
// 	h := NewTestHelper(t)
// 	defer h.Close()

// 	ctx := context.Background()
// 	filters := map[string]interface{}{
// 		"organizationId": "org-123",
// 		"limit":          10,
// 		"offset":         0,
// 	}

// 	// Expect COUNT query to return error
// 	h.SQLMock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*) FROM "audit_logs"`)).
// 		WillReturnError(sql.ErrConnDone)

// 	// Call the method
// 	logs, total, err := h.Repo.GetAuditLogs(ctx, filters)

// 	// Assertions
// 	assert.Error(t, err)
// 	assert.Nil(t, logs)
// 	assert.Equal(t, int64(0), total)

// 	// Verify all expectations were met
// 	assert.NoError(t, h.SQLMock.ExpectationsWereMet())
// }
