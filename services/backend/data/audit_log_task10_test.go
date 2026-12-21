package data

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTask10AuditRepositoryRejectsMissingScope(t *testing.T) {
	repo := &postgresRepositoryManager{}
	for _, filters := range []map[string]interface{}{
		nil, {"workspaceId": ""}, {"workspaceId": " "}, {"workspaceId": 42},
	} {
		rows, total, err := repo.GetAuditLogs(context.Background(), filters, 20, 0)
		require.ErrorContains(t, err, "workspace ID is required")
		require.Empty(t, rows)
		require.Zero(t, total)
	}
}
