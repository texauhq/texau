package clients

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// M13: a workflow deployed before migration 0013 would stall every run (StartJob and the
// heartbeat write "heartbeatAt"). Startup must refuse with an error that names the migration.
func TestRequireSchema_FailsWithoutHeartbeatColumn(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	tx := db.Begin() // DDL is transactional in Postgres: the rollback restores the column.
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback() })
	log := NewLogger(&entities.Config{LogLevel: "error"})

	require.NoError(t, tx.Exec(`ALTER TABLE "JobQueue" DROP COLUMN IF EXISTS "heartbeatAt"`).Error)
	err = RequireSchema(tx, log)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "db/migrations/0013_job_queue_heartbeat.sql")

	require.NoError(t, tx.Exec(`ALTER TABLE "JobQueue" ADD COLUMN "heartbeatAt" timestamptz`).Error)
	assert.NoError(t, RequireSchema(tx, log))
}
