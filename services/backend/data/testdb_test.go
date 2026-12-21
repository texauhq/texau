package data

import (
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// openTestPool connects to TEST_DATABASE_URL (a database with db/migrations applied) and skips
// the test when the variable is empty. The returned handle commits; use it only for tests that
// need real concurrency, and delete what the test creates.
func openTestPool(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(40)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

// openTestDB returns a handle bound to one transaction that is rolled back in t.Cleanup, so a
// test leaves nothing behind. It skips without TEST_DATABASE_URL.
func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	tx := openTestPool(t).Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func newTestRepo(db *gorm.DB) *postgresRepositoryManager {
	return &postgresRepositoryManager{
		db:     db,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
}

// testRowFixture is one live row with two columns in a fresh organization and table.
type testRowFixture struct {
	TableID string
	RowID   string
	ColA    string
	ColB    string
}

// seedRowWithTwoColumns inserts organization, workspace, table, two columns and one row (version 1).
// On a committed handle it registers a cleanup that deletes the organization, which cascades
// through workspace, table, columns, rows and cells; on a transaction handle the rollback does it.
func seedRowWithTwoColumns(t *testing.T, db *gorm.DB) testRowFixture {
	t.Helper()
	f := testRowFixture{
		TableID: uuid.NewString(), RowID: uuid.NewString(),
		ColA: uuid.NewString(), ColB: uuid.NewString(),
	}
	orgID, wsID := uuid.NewString(), uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		require.NoError(t, db.Exec(query, args...).Error, query)
	}
	exec(`INSERT INTO "Organization" (id, name, slug, "updatedAt") VALUES (?, 'test', ?, now())`, orgID, "test-"+orgID)
	if _, isTx := db.Statement.ConnPool.(*sql.Tx); !isTx {
		t.Cleanup(func() { _ = db.Exec(`DELETE FROM "Organization" WHERE id = ?`, orgID).Error })
	}
	exec(`INSERT INTO "Workspace" (id, name, "orgId", "updatedAt") VALUES (?, 'test', ?, now())`, wsID, orgID)
	exec(`INSERT INTO "TableInstance" (id, "workspaceId", name, "updatedAt") VALUES (?, ?, 'test', now())`, f.TableID, wsID)
	for i, id := range []string{f.ColA, f.ColB} {
		exec(`INSERT INTO "TableColumn" (id, "tableInstanceId", "columnName", "displayName", "columnType", "columnOrder", "updatedAt")
			VALUES (?, ?, ?, ?, 'static', ?, now())`, id, f.TableID, "c"+id, "c"+id, i)
	}
	exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "updatedAt") VALUES (?, ?, now())`, f.RowID, f.TableID)
	return f
}

// seedRows adds n more rows (version 1) to the fixture's table and returns their ids in ascending order.
func seedRows(t *testing.T, db *gorm.DB, tableID string, n int) []string {
	t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7()).String()
		require.NoError(t, db.Exec(`INSERT INTO "TableRow" (id, "tableInstanceId", "updatedAt") VALUES (?, ?, now())`, ids[i], tableID).Error)
	}
	return ids
}
