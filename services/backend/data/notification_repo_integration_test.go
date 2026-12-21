package data

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestMarkAllNotificationsRead_ReturnsOnlyInsertedRows needs a scratch PostgreSQL:
// NOTIFICATION_TEST_DSN=postgres://localhost/scratch go test ./data -run MarkAllNotificationsRead
func TestMarkAllNotificationsRead_ReturnsOnlyInsertedRows(t *testing.T) {
	dsn := os.Getenv("NOTIFICATION_TEST_DSN")
	if dsn == "" {
		t.Skip("NOTIFICATION_TEST_DSN is required for this PostgreSQL integration test")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	schema := fmt.Sprintf("notification_read_%d", time.Now().UnixNano())
	require.NoError(t, db.Exec(fmt.Sprintf(`CREATE SCHEMA "%s"`, schema)).Error)
	require.NoError(t, db.Exec(fmt.Sprintf(`SET search_path TO "%s", public`, schema)).Error)
	t.Cleanup(func() {
		require.NoError(t, db.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schema)).Error)
		require.NoError(t, sqlDB.Close())
	})

	const user = "00000000-0000-0000-0000-0000000000aa"
	require.NoError(t, db.Exec(`
		CREATE TABLE "AuditLog" (id uuid PRIMARY KEY, "eventType" text, "affectedUserId" uuid, "initiatedByUserId" uuid);
		CREATE TABLE "NotificationRead" (id uuid PRIMARY KEY, "userId" uuid NOT NULL, "auditLogId" uuid NOT NULL,
			"readAt" timestamptz(6) NOT NULL DEFAULT CURRENT_TIMESTAMP, UNIQUE ("userId", "auditLogId"));
		INSERT INTO "AuditLog" VALUES
			('00000000-0000-0000-0000-000000000001', 'run', '`+user+`', NULL),
			('00000000-0000-0000-0000-000000000002', 'run', NULL, '`+user+`'),
			('00000000-0000-0000-0000-000000000003', 'other', '`+user+`', NULL);
		INSERT INTO "NotificationRead" (id, "userId", "auditLogId")
			VALUES (gen_random_uuid(), '`+user+`', '00000000-0000-0000-0000-000000000001');
	`).Error)

	repo := &postgresRepositoryManager{db: db}
	ids, err := repo.MarkAllNotificationsRead(context.Background(), user, []string{"run"})
	require.NoError(t, err)
	require.Equal(t, []string{"00000000-0000-0000-0000-000000000002"}, ids)

	ids, err = repo.MarkAllNotificationsRead(context.Background(), user, []string{"run"})
	require.NoError(t, err)
	require.Empty(t, ids)
}
