package data

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var actionSearchTestDSN = flag.String(
	"action-search-test-dsn",
	"",
	"PostgreSQL DSN for action-search integration tests",
)

func newActionSearchIntegrationRepo(t *testing.T) *postgresRepositoryManager {
	t.Helper()

	dsn := os.Getenv("ACTION_SEARCH_TEST_DSN")
	if *actionSearchTestDSN != "" {
		dsn = *actionSearchTestDSN
	}
	if dsn == "" {
		t.Skip("ACTION_SEARCH_TEST_DSN is required for PostgreSQL action-search integration tests")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	schemaName := fmt.Sprintf("action_search_%d", time.Now().UnixNano())
	require.NoError(t, db.Exec("CREATE EXTENSION IF NOT EXISTS pg_trgm").Error)
	require.NoError(t, db.Exec(fmt.Sprintf(`CREATE SCHEMA "%s"`, schemaName)).Error)
	require.NoError(t, db.Exec(fmt.Sprintf(`SET search_path TO "%s", public`, schemaName)).Error)

	t.Cleanup(func() {
		require.NoError(t, db.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schemaName)).Error)
		require.NoError(t, sqlDB.Close())
	})

	require.NoError(t, db.Exec(`
		CREATE TYPE "DataSemanticType" AS ENUM ('companyDomain');

		CREATE TABLE "ActionRegistry" (
			"id" uuid PRIMARY KEY,
			"actionKey" text NOT NULL,
			"actionName" text NOT NULL,
			"displayName" text NOT NULL,
			"description" text,
			"ragDescription" text,
			"categories" text[] NOT NULL DEFAULT '{}',
			"dataSemanticType" "DataSemanticType"[] NOT NULL DEFAULT '{}',
			"actionLabels" jsonb NOT NULL DEFAULT '{}'
		)
	`).Error)

	return &postgresRepositoryManager{db: db}
}

func addTestSearchVectorColumn(t *testing.T, repo *postgresRepositoryManager) {
	t.Helper()

	require.NoError(t, repo.db.Exec(`
		ALTER TABLE "ActionRegistry" ADD COLUMN "searchVector" tsvector
	`).Error)
}

func applyActionSearchMigration(t *testing.T, repo *postgresRepositoryManager) {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	migrationPath := filepath.Join(
		filepath.Dir(currentFile),
		"testdata",
		"action_registry_search.sql",
	)
	migration, err := os.ReadFile(migrationPath)
	require.NoError(t, err)
	require.NoError(t, repo.db.Exec(string(migration)).Error)
}

func insertSearchableAction(
	t *testing.T,
	repo *postgresRepositoryManager,
	id string,
	displayName string,
	description string,
) {
	t.Helper()

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description",
			"searchVector"
		)
		VALUES (
			?::uuid,
			?,
			?,
			?,
			?,
			setweight(to_tsvector('english', ?), 'B')
		)
	`, id, displayName, displayName, displayName, description, description).Error)
}

func TestGetActionsList_SearchMatchesActionDescription(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	addTestSearchVectorColumn(t, repo)
	insertSearchableAction(
		t,
		repo,
		"10000000-0000-0000-0000-000000000001",
		"Contact Lookup",
		"Find verified business emails for a company.",
	)
	insertSearchableAction(
		t,
		repo,
		"10000000-0000-0000-0000-000000000002",
		"Profile Export",
		"Export social profile data.",
	)

	actions, total, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "business emails"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)

	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, actions, 1)
	require.Equal(t, "Contact Lookup", actions[0].DisplayName)
}

func TestActionSearchMigration_NewActionIsSearchableWithoutManualIndexing(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description"
		)
		VALUES (
			'10000000-0000-0000-0000-000000000003'::uuid,
			'company-email-finder',
			'company-email-finder',
			'Contact Lookup',
			'Find verified business emails for a company.'
		)
	`).Error)

	actions, total, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "business emails"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)

	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, actions, 1)
	require.Equal(t, "Contact Lookup", actions[0].DisplayName)
}

func TestGetActionsList_SearchRanksFullTextMatchAboveTrigramOnlyMatch(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	addTestSearchVectorColumn(t, repo)
	insertSearchableAction(
		t,
		repo,
		"10000000-0000-0000-0000-000000000004",
		"Contact Lookup",
		"Find verified business emails for a company.",
	)
	insertSearchableAction(
		t,
		repo,
		"10000000-0000-0000-0000-000000000005",
		"Business Emals",
		"Unrelated profile operation.",
	)

	actions, total, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "business emails"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)

	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Len(t, actions, 2)
	require.Equal(t, "Contact Lookup", actions[0].DisplayName)
	require.Equal(t, "Business Emals", actions[1].DisplayName)
}

func TestGetActionsList_SearchMatchesMisspelledDisplayName(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description"
		)
		VALUES (
			'10000000-0000-0000-0000-000000000006'::uuid,
			'linkedin-profile-scraper',
			'linkedin-profile-scraper',
			'LinkedIn Profile Scraper',
			'Extract a LinkedIn profile.'
		)
	`).Error)

	for _, search := range []string{"linkdin", "linkdin scraper"} {
		t.Run(search, func(t *testing.T) {
			actions, total, err := repo.GetActionsList(
				context.Background(),
				map[string]interface{}{"search": search},
				20,
				0,
				"",
				"",
				"id",
				"displayName",
			)

			require.NoError(t, err)
			require.Equal(t, 1, total)
			require.Len(t, actions, 1)
			require.Equal(t, "LinkedIn Profile Scraper", actions[0].DisplayName)
		})
	}
}

func TestGetActionsList_SearchMatchesCamelCasedDataSemanticType(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description",
			"dataSemanticType"
		)
		VALUES (
			'10000000-0000-0000-0000-000000000007'::uuid,
			'provider-lookup',
			'provider-lookup',
			'Provider Lookup',
			'Retrieve provider metadata.',
			ARRAY['companyDomain']::"DataSemanticType"[]
		)
	`).Error)

	actions, total, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "company domain"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)

	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, actions, 1)
	require.Equal(t, "Provider Lookup", actions[0].DisplayName)
}

func TestGetActionsList_SearchUsesDeterministicRelevancePrecedence(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description"
		)
		VALUES
			(
				'10000000-0000-0000-0000-000000000008'::uuid,
				'exact-name',
				'exact-name',
				'Business Emails',
				'Unrelated operation.'
			),
			(
				'10000000-0000-0000-0000-000000000009'::uuid,
				'prefix-name',
				'prefix-name',
				'Business Emails Finder',
				'Unrelated operation.'
			),
			(
				'10000000-0000-0000-0000-000000000010'::uuid,
				'description-match',
				'description-match',
				'Contact Lookup',
				'Find verified business emails.'
			),
			(
				'10000000-0000-0000-0000-000000000011'::uuid,
				'typo-match',
				'typo-match',
				'Business Emals',
				'Unrelated operation.'
			)
	`).Error)

	actions, total, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "business emails"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)

	require.NoError(t, err)
	require.Equal(t, 4, total)
	require.Len(t, actions, 4)
	require.Equal(t, "Business Emails", actions[0].DisplayName)
	require.Equal(t, "Business Emails Finder", actions[1].DisplayName)
	require.Equal(t, "Contact Lookup", actions[2].DisplayName)
	require.Equal(t, "Business Emals", actions[3].DisplayName)
}

func TestActionSearchMigration_UpdatedActionRefreshesSearchableText(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description"
		)
		VALUES (
			'10000000-0000-0000-0000-000000000012'::uuid,
			'contact-discovery',
			'contact-discovery',
			'Contact Discovery',
			'Find verified business emails.'
		)
	`).Error)

	require.NoError(t, repo.db.Exec(`
		UPDATE "ActionRegistry"
		SET "description" = 'Find verified business phone numbers.'
		WHERE "id" = '10000000-0000-0000-0000-000000000012'::uuid
	`).Error)

	oldMatches, oldTotal, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "business emails"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)
	require.NoError(t, err)
	require.Zero(t, oldTotal)
	require.Empty(t, oldMatches)

	newMatches, newTotal, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "business phone numbers"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)
	require.NoError(t, err)
	require.Equal(t, 1, newTotal)
	require.Len(t, newMatches, 1)
	require.Equal(t, "Contact Discovery", newMatches[0].DisplayName)
}

func TestGetActionsList_SearchMatchesConfiguredActionMetadata(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description",
			"ragDescription",
			"categories",
			"actionLabels",
			"dataSemanticType"
		)
		VALUES (
			'10000000-0000-0000-0000-000000000013'::uuid,
			'hunter-email-finder',
			'hunter-email-finder',
			'Provider Lookup',
			'Retrieve provider metadata.',
			'Discover corporate phone numbers.',
			ARRAY['CRM']::text[],
			'{"tags":["Lead Generation"]}'::jsonb,
			ARRAY['companyDomain']::"DataSemanticType"[]
		)
	`).Error)

	for _, search := range []string{
		"hunter email finder",
		"corporate phone numbers",
		"crm",
		"lead generation",
		"company domain",
	} {
		t.Run(search, func(t *testing.T) {
			actions, total, err := repo.GetActionsList(
				context.Background(),
				map[string]interface{}{"search": search},
				20,
				0,
				"",
				"",
				"id",
				"displayName",
			)

			require.NoError(t, err)
			require.Equal(t, 1, total)
			require.Len(t, actions, 1)
			require.Equal(t, "Provider Lookup", actions[0].DisplayName)
		})
	}
}

func TestGetActionsList_SearchFiltersRowsAndCountTogether(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description",
			"categories"
		)
		VALUES
			(
				'10000000-0000-0000-0000-000000000014'::uuid,
				'crm-email-finder',
				'crm-email-finder',
				'CRM Contact Lookup',
				'Find verified business emails.',
				ARRAY['crm']::text[]
			),
			(
				'10000000-0000-0000-0000-000000000015'::uuid,
				'enrichment-email-finder',
				'enrichment-email-finder',
				'Company Contact Lookup',
				'Find verified business emails.',
				ARRAY['enrichment']::text[]
			)
	`).Error)

	actions, total, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{
			"search":     "business emails",
			"categories": []string{"crm"},
		},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)

	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, actions, 1)
	require.Equal(t, "CRM Contact Lookup", actions[0].DisplayName)
}

func TestActionSearchMigration_BackfillsExistingActions(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description"
		)
		VALUES (
			'10000000-0000-0000-0000-000000000016'::uuid,
			'legacy-email-finder',
			'legacy-email-finder',
			'Legacy Contact Lookup',
			'Find verified legacy business emails.'
		)
	`).Error)

	applyActionSearchMigration(t, repo)

	actions, total, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "legacy business emails"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)

	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, actions, 1)
	require.Equal(t, "Legacy Contact Lookup", actions[0].DisplayName)
}

func TestActionSearchMigration_CreatesRequiredDatabaseObjects(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	var extensionCount int64
	require.NoError(t, repo.db.Raw(`
		SELECT count(*)
		FROM pg_extension
		WHERE extname = 'pg_trgm'
	`).Scan(&extensionCount).Error)
	require.Equal(t, int64(1), extensionCount)

	var columnCount int64
	require.NoError(t, repo.db.Raw(`
		SELECT count(*)
		FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND table_name = 'ActionRegistry'
		  AND column_name = 'searchVector'
		  AND udt_name = 'tsvector'
		  AND is_nullable = 'NO'
	`).Scan(&columnCount).Error)
	require.Equal(t, int64(1), columnCount)

	var triggerCount int64
	require.NoError(t, repo.db.Raw(`
		SELECT count(*)
		FROM pg_trigger
		WHERE tgrelid = '"ActionRegistry"'::regclass
		  AND tgname = 'action_registry_search_vector_trigger'
		  AND NOT tgisinternal
	`).Scan(&triggerCount).Error)
	require.Equal(t, int64(1), triggerCount)

	var indexCount int64
	require.NoError(t, repo.db.Raw(`
		SELECT count(*)
		FROM pg_indexes
		WHERE schemaname = current_schema()
		  AND tablename = 'ActionRegistry'
		  AND indexname IN (
			  'idx_action_registry_search_vector',
			  'idx_action_registry_display_name_trgm'
		  )
	`).Scan(&indexCount).Error)
	require.Equal(t, int64(2), indexCount)
}

func TestActionSearchQueryPlan_UsesFullTextAndTrigramIndexes(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description"
		)
		SELECT
			md5(value::text)::uuid,
			'action-' || value,
			'action-' || value,
			'Unrelated Action ' || value,
			'Generic provider operation.'
		FROM generate_series(1, 500) AS value
	`).Error)
	require.NoError(t, repo.db.Exec(`ANALYZE "ActionRegistry"`).Error)
	// The fixture is intentionally small. Disabling sequential scans verifies
	// that every candidate predicate is eligible for the intended indexes;
	// production cost selection is validated separately with production-like data.
	require.NoError(t, repo.db.Exec(`SET enable_seqscan = off`).Error)

	rows, err := repo.db.Raw(`
		EXPLAIN (COSTS OFF)
		SELECT "id"
		FROM "ActionRegistry"
		WHERE "searchVector" @@ websearch_to_tsquery('english', 'linkdin scraper')
		   OR LOWER("displayName") ILIKE '%linkdin scraper%'
		   OR LOWER("displayName") % 'linkdin scraper'
		   OR 'linkdin scraper' <% LOWER("displayName")
	`).Rows()
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	var planLines []string
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		planLines = append(planLines, line)
	}
	require.NoError(t, rows.Err())

	plan := strings.Join(planLines, "\n")
	require.Contains(t, plan, "idx_action_registry_search_vector")
	require.Contains(t, plan, "idx_action_registry_display_name_trgm")
}

func TestGetActionsList_SearchHandlesShortWhitespaceAndMalformedInput(t *testing.T) {
	repo := newActionSearchIntegrationRepo(t)
	applyActionSearchMigration(t, repo)

	require.NoError(t, repo.db.Exec(`
		INSERT INTO "ActionRegistry" (
			"id",
			"actionKey",
			"actionName",
			"displayName",
			"description"
		)
		VALUES (
			'10000000-0000-0000-0000-000000000017'::uuid,
			'ai-lead-generator',
			'ai-lead-generator',
			'AI Lead Generator',
			'Generate qualified leads.'
		)
	`).Error)

	shortMatches, shortTotal, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "ai"},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)
	require.NoError(t, err)
	require.Equal(t, 1, shortTotal)
	require.Len(t, shortMatches, 1)

	whitespaceMatches, whitespaceTotal, err := repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": "   "},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)
	require.NoError(t, err)
	require.Equal(t, 1, whitespaceTotal)
	require.Len(t, whitespaceMatches, 1)

	_, _, err = repo.GetActionsList(
		context.Background(),
		map[string]interface{}{"search": `"unterminated phrase`},
		20,
		0,
		"",
		"",
		"id",
		"displayName",
	)
	require.NoError(t, err)
}
