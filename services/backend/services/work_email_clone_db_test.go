package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// missRedis is a cache that never holds anything, so the repository reads the database.
type missRedis struct{ clients.RedisClient }

func (missRedis) Get(context.Context, string) (string, error) { return "", errors.New("miss") }

func (missRedis) Set(context.Context, string, string, time.Duration) error { return nil }

// Every seeded template with a standalone email finder must clone on hosted with the finder
// replaced by the Work Email Finder waterfall, and nothing else changed: the providers read
// the columns the finder read, and each column that read the finder's email reads the
// waterfall. Needs TEST_DATABASE_URL.
func TestWorkEmailWaterfallRewrite_SeededTemplatesClone(t *testing.T) {
	db := openCfgKeysTestDB(t)
	repo := data.NewPostgresRepositoryManager(db, clients.NewLogger(&entities.Config{LogLevel: "error"}), missRedis{}, nil)
	ctx := context.Background()
	orgID, wsID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, db.Exec(`INSERT INTO "Organization" (id, name, slug, "updatedAt") VALUES (?, 'test', ?, now())`, orgID, "test-"+orgID).Error)
	require.NoError(t, db.Exec(`INSERT INTO "Workspace" (id, name, "orgId", "updatedAt") VALUES (?, 'test', ?, now())`, wsID, orgID).Error)

	var templateIDs []string
	require.NoError(t, db.Raw(`SELECT id FROM "TableTemplate" WHERE nodes::text LIKE ? ORDER BY id`, "%"+richAPIEmailFinderLinkedinActionID+"%").Scan(&templateIDs).Error)
	require.NotEmpty(t, templateIDs, "no seeded template uses the email finder")

	type edge struct{ Reader, Key, Target string }
	// inputs lists every input mapping of a cloned table by column name. A column that reads a
	// child column is reported as reading the child's parent, so the finder's email child and
	// the waterfall parent compare equal. Readers that are waterfall providers are named by
	// their parent for the same reason.
	inputs := func(tableID string) []edge {
		var edges []edge
		require.NoError(t, db.Raw(`
			SELECT DISTINCT COALESCE(rp."columnName", r."columnName") AS reader, k.key, COALESCE(tp."columnName", c."columnName", '(missing)') AS target
			FROM "TableColumn" r
			LEFT JOIN "TableColumn" rp ON rp.id = r."parentColumnId" AND r."waterfallGroupId" IS NOT NULL
			CROSS JOIN LATERAL jsonb_each_text(r."processorConfig"->'input_mapping') k
			LEFT JOIN "TableColumn" c ON c.id::text = k.value
			LEFT JOIN "TableColumn" tp ON tp.id = c."parentColumnId"
			WHERE r."tableInstanceId" = ? AND jsonb_typeof(r."processorConfig"->'input_mapping') = 'object'
			ORDER BY 1, 2, 3`, tableID).Scan(&edges).Error)
		return edges
	}
	clone := func(tpl string, nodes string) string {
		template, err := repo.GetTemplateByID(ctx, tpl)
		require.NoError(t, err)
		template.Nodes = nodes
		tableID := uuid.NewString()
		sql, _, err := repo.GenerateCloneSQL(ctx, template, tableID, orgID, wsID, userID, "")
		require.NoError(t, err, "template %s", tpl)
		require.NoError(t, db.Exec(sql).Error, "template %s", tpl)
		return tableID
	}

	for _, id := range templateIDs {
		template, err := repo.GetTemplateByID(ctx, id)
		require.NoError(t, err)
		before := clone(id, template.Nodes)
		after := clone(id, useWorkEmailWaterfallInTemplate(template.Nodes))

		var standalone, providers int64
		require.NoError(t, db.Raw(`SELECT count(*) FROM "TableColumn" WHERE "tableInstanceId" = ? AND "actionId" = ? AND "waterfallGroupId" IS NULL`, after, richAPIEmailFinderLinkedinActionID).Scan(&standalone).Error)
		require.NoError(t, db.Raw(`SELECT count(*) FROM "TableColumn" WHERE "tableInstanceId" = ? AND "actionId" = ? AND "waterfallGroupId" IS NOT NULL`, after, richAPIEmailFinderLinkedinActionID).Scan(&providers).Error)
		assert.Zero(t, standalone, "template %s still has a standalone finder", id)
		assert.NotZero(t, providers, "template %s has no waterfall finder provider", id)

		want, got := inputs(before), inputs(after)
		assert.NotEmpty(t, want, "template %s", id)
		assert.Equal(t, want, got, "template %s: inputs changed", id)
		for _, e := range got {
			assert.NotEqual(t, "(missing)", e.Target, "template %s: %s.%s reads a column that does not exist", id, e.Reader, e.Key)
		}
	}
}
