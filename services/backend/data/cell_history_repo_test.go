package data

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrationsAddRowVersionAndHistory(t *testing.T) {
	db := openTestDB(t)

	var n int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'CellData' AND column_name = 'rowVersion'`).Scan(&n).Error)
	assert.EqualValues(t, 1, n, `"CellData"."rowVersion" must exist (migration 0010)`)

	// Runs last in this test: a failed statement aborts the transaction.
	err := db.Exec(`INSERT INTO "CellHistory" ("tableInstanceId", "rowId", "columnId", "rowVersion", "actorType", "actorId", "source")
		VALUES (?, ?, ?, 1, 'robot', 'x', 'api')`, uuid.NewString(), uuid.NewString(), uuid.NewString()).Error
	require.Error(t, err)
	assert.Contains(t, err.Error(), "actorType")
}
