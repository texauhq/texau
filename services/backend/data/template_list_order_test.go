package data

import (
	"context"
	"database/sql"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// templateListRepo returns a repo backed by the SQL-capturing fake driver.
func templateListRepo(t *testing.T) (*postgresRepositoryManager, *rawSQLCapture) {
	t.Helper()
	cap := &rawSQLCapture{}
	sqlDB := sql.OpenDB(&rawCaptureConnector{cap: cap})
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB, PreferSimpleProtocol: true}),
		&gorm.Config{SkipDefaultTransaction: true})
	require.NoError(t, err)
	lr := logrus.New()
	lr.SetLevel(logrus.PanicLevel)
	return &postgresRepositoryManager{db: db, logger: &clients.Logger{Logger: lr}}, cap
}

func TestGetTemplates_StableTieBreakOrder(t *testing.T) {
	repo, cap := templateListRepo(t)
	_, _, _ = repo.GetTemplates(context.Background(), map[string]interface{}{}, 10, 0, "createdAt", "DESC")
	require.NotEmpty(t, cap.queries)
	require.Contains(t, cap.queries[len(cap.queries)-1].query, `ORDER BY "createdAt" DESC,"templateKey" ASC`)
}

func TestGetWaterfallTemplates_StableTieBreakOrder(t *testing.T) {
	repo, cap := templateListRepo(t)
	_, _, _ = repo.GetWaterfallTemplates(context.Background(), map[string]interface{}{}, 10, 0, "usageCount", "desc")
	require.NotEmpty(t, cap.queries)
	require.Contains(t, cap.queries[len(cap.queries)-1].query, `ORDER BY "usageCount" DESC,"templateKey" ASC`)
}
