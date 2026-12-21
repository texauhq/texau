package services

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// R4-3 against Postgres: a database where migration 0037 has not been applied yet (hosted
// deploys do not run migrations) still accepts Clerk user.updated webhooks. The test builds a
// private schema with a "User" table like the real one minus the 0037 columns, and points a
// repository at it through search_path.
func TestClerkUserUpdated_WithoutMigration0037(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	quiet := &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}
	admin, err := gorm.Open(postgres.Open(dsn), quiet)
	require.NoError(t, err)
	schema := "r43_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	require.NoError(t, admin.Exec(`CREATE SCHEMA `+schema).Error)
	t.Cleanup(func() { _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`).Error })
	require.NoError(t, admin.Exec(`CREATE TABLE `+schema+`."User" (LIKE public."User" INCLUDING DEFAULTS)`).Error)
	for _, col := range []string{"suspendedReason", "statusBeforeSuspension", "clerkBanEventAt"} {
		require.NoError(t, admin.Exec(`ALTER TABLE `+schema+`."User" DROP COLUMN IF EXISTS "`+col+`"`).Error)
	}
	userID := uuid.NewString()
	require.NoError(t, admin.Exec(`INSERT INTO `+schema+`."User" (id, email, "clerkUserId", "firstName", "lastName", "updatedAt")
		VALUES (?, ?, 'user_r43', 'Old', 'Name', now())`, userID, userID+"@example.com").Error)

	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	db, err := gorm.Open(postgres.Open(dsn+sep+"search_path="+schema), quiet)
	require.NoError(t, err)
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	repo := data.NewPostgresRepositoryManager(db, clients.NewLogger(&entities.Config{LogLevel: "error"}), nil, nil)
	s := &service{repo: repo, logger: quietLogger()}

	err = s.HandleClerkWebhook(context.Background(), "user.updated", map[string]interface{}{
		"id": "user_r43", "first_name": "New", "last_name": "Name", "banned": true, "updated_at": float64(1764547200000)})
	require.NoError(t, err, "the webhook succeeds without 0037")

	var first, status string
	require.NoError(t, admin.Raw(`SELECT "firstName", status::text FROM `+schema+`."User" WHERE id = ?`, userID).Row().Scan(&first, &status))
	assert.Equal(t, "New", first, "the user sync is stored")
	assert.NotEqual(t, "SUSPENDED", status, "without the columns the mirror does nothing")
}
