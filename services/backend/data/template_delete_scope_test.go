package data

import (
	"context"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TestDeleteTemplate_ScopesUpdateToWorkspace pins the soft delete to the workspace the
// caller was authorised for. The statement is captured from a dry-run session, so the
// update is built but never executed.
func TestDeleteTemplate_ScopesUpdateToWorkspace(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  "host=localhost user=test dbname=test sslmode=disable",
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		DryRun:                 true,
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)

	var sql string
	var vars []interface{}
	require.NoError(t, db.Callback().Update().After("gorm:update").Register("capture_delete_template", func(tx *gorm.DB) {
		sql = tx.Statement.SQL.String()
		vars = tx.Statement.Vars
	}))

	lr := logrus.New()
	lr.SetLevel(logrus.PanicLevel)
	repo := &postgresRepositoryManager{db: db, logger: &clients.Logger{Logger: lr}}

	// The dry-run session reports zero rows affected, so the error is expected here; the
	// assertion below is on the statement the repository built.
	_ = repo.DeleteTemplate(context.Background(), "tmpl-1", "user-attacker", "ws-attacker")

	require.Contains(t, sql, `"workspaceId" = `)
	require.Contains(t, vars, "ws-attacker")
}
