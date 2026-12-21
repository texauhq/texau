package data

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestQA04OffsetPreservesEdits(t *testing.T) {
	db := openTestPool(t)
	fixture := seedRowWithTwoColumns(t, db)
	ctx := context.Background()

	require.NoError(t, db.Connection(func(worker *gorm.DB) error {
		return db.Connection(func(editor *gorm.DB) error {
			manager := newTestManager(worker)
			save := func(config string) {
				t.Helper()
				require.NoError(t, editor.Exec(`
					UPDATE "TableColumn"
					SET "columnType" = 'datasource', "datasourceConfig" = ?::jsonb
					WHERE id = ?
				`, config, fixture.ColA).Error)
			}
			read := func() (settings, offset string) {
				t.Helper()
				row := editor.Raw(`
					SELECT ("datasourceConfig" - 'current_offset')::text,
					       COALESCE("datasourceConfig"->>'current_offset', '')
					FROM "TableColumn" WHERE id = ?
				`, fixture.ColA).Row()
				require.NoError(t, row.Scan(&settings, &offset))
				return
			}
			advance := func(expected, next string, wantUpdated bool) {
				t.Helper()
				updated, err := manager.UpdateDatasourceOffset(ctx, fixture.ColA, expected, next)
				require.NoError(t, err)
				require.Equal(t, wantUpdated, updated)
			}

			save(`{"run_settings":{"auto_trigger":true},"custom":{"value":"original"},"condition":"original"}`)
			before, offset := read()
			require.Empty(t, offset)
			advance("", "3", true)
			after, offset := read()
			require.Equal(t, "3", offset)
			require.JSONEq(t, before, after)

			save(`{"current_offset":"3","run_settings":{"auto_trigger":true},"custom":{"value":"edited"},"condition":"edited"}`)
			before, _ = read()
			advance("3", "5", true)
			advance("3", "4", false)
			after, offset = read()
			require.Equal(t, "5", offset)
			require.JSONEq(t, before, after)

			save(`{"current_offset":"5","run_settings":{"auto_trigger":false},"custom":{"value":"newer"},"condition":"newer"}`)
			before, _ = read()
			advance("5", "7", true)
			after, offset = read()
			require.Equal(t, "7", offset)
			require.JSONEq(t, before, after)

			require.NoError(t, editor.Exec(`UPDATE "TableColumn" SET "deletedAt" = now() WHERE id = ?`, fixture.ColA).Error)
			advance("7", "9", false)
			after, offset = read()
			require.Equal(t, "7", offset)
			require.JSONEq(t, before, after)
			return nil
		})
	}))
}
