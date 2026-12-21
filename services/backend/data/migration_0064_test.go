package data

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration0064_ZohoDataCenter(t *testing.T) {
	dir, err := os.Getwd()
	require.NoError(t, err)
	var body []byte
	for {
		if b, readErr := os.ReadFile(filepath.Join(dir, "db", "migrations", "0064_zoho_data_center.sql")); readErr == nil {
			body = b
			break
		}
		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "0064_zoho_data_center.sql not found")
		dir = parent
	}
	sql := stripSQLComments(string(body))

	require.Contains(t, sql, `"packageKey" = 'zoho-crm-package'`)
	require.Contains(t, sql, `"multiDataCenter": true`)
	require.Contains(t, sql, `https://accounts.zoho.com/oauth/v2/token`)
	require.Contains(t, sql, `replace(ar."actionConfig"::text, 'https://www.zohoapis.in', '{{zoho_api_domain}}')`)
	// Idempotent: only rows still on the India host are rewritten.
	require.Contains(t, sql, `LIKE '%https://www.zohoapis.in%'`)
}
