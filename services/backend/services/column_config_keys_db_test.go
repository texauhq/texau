package services

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// openCfgKeysTestDB connects to TEST_DATABASE_URL (a database with db/migrations applied, as
// in data/testdb_test.go) and returns a handle bound to one transaction rolled back in
// t.Cleanup. It skips without TEST_DATABASE_URL.
func openCfgKeysTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

type cfgKeysDBFixture struct {
	workspaceID, tableID string
	col                  map[string]string // name -> column id
}

// seedCfgKeysColumns inserts one table whose columns hold configs written before
// canonicalization existed, straight by SQL (jsonb stores and orders the keys).
func seedCfgKeysColumns(t *testing.T, db *gorm.DB) cfgKeysDBFixture {
	t.Helper()
	f := cfgKeysDBFixture{workspaceID: uuid.NewString(), tableID: uuid.NewString(), col: map[string]string{}}
	orgID := uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		require.NoError(t, db.Exec(q, args...).Error, q)
	}
	exec(`INSERT INTO "Organization" (id, name, slug, "updatedAt") VALUES (?, 'test', ?, now())`, orgID, "test-"+orgID)
	exec(`INSERT INTO "Workspace" (id, name, "orgId", "updatedAt") VALUES (?, 'test', ?, now())`, f.workspaceID, orgID)
	exec(`INSERT INTO "TableInstance" (id, "workspaceId", name, "updatedAt") VALUES (?, ?, 'test', now())`, f.tableID, f.workspaceID)
	cols := []struct {
		name, cfg string
		deleted   bool
	}{
		{"canonical", `{"prompt_id":"p","http_endpoint":{"url":"https://c.example","headers":{"A":"enc:x"}},"n":9007199254740993}`, false},
		{"variant_http", `{"Http_Endpoint":{"URL":"https://a.example","headers":{"Authorization":"plain-secret","X-Ref":"{{col}}"}}}`, false},
		{"variant_ai", `{"Prompt_Config":{"Model_ID":"m-exp","Use_Web_Search":true},"prompt_id":"p","n":9007199254740993,"d":0.1000000000000000055511151231257827}`, false},
		{"collision", `{"http_endpoint":{"url":"https://first.example"},"Http_Endpoint":{"url":"https://second.example"}}`, false},
		{"nested_collision", `{"prompt_config":{"model_id":"m-a","MODEL_ID":"m-b"}}`, false},
		{"deep_variant", `{"prompt_config":{"output_column_format":{"Response_Format":{"type":"json_object"}},"tools":[{"Type":"web_search"}]}}`, false},
		{"run_settings_variant", `{"prompt_id":"p","Run_Settings":{"auto_trigger":true}}`, false},
		{"unknown_case", `{"promptId":"a","PromptId":"b","input_mapping":{"Email":"{{e}}","email":"{{f}}"}}`, false},
		{"deleted_variant", `{"Http_Endpoint":{"url":"https://d.example"}}`, true},
		{"multi_tool", `{"prompt_config":{"model_id":"m","tools":[{"type":"web_search"},{"type":"code"},{"type":"x"}]}}`, false},
		{"header_merge", `{"Http_Endpoint":{"headers":{"A":"plain-a"}},"http_endpoint":{"url":"https://m.example"}}`, false},
		{"fold_variants", "{\"prompt_config\":{\"max_output_to\u212Aens\":5},\"http_endpoint\":{\"header\u017F\":{}}}", false},
	}
	for i, c := range cols {
		id := uuid.NewString()
		f.col[c.name] = id
		exec(`INSERT INTO "TableColumn" (id, "tableInstanceId", "columnName", "displayName", "columnType", "columnOrder", "processorConfig", "updatedAt", "deletedAt")
			VALUES (?, ?, ?, ?, 'processor', ?, ?::jsonb, now(), CASE WHEN ? THEN now() END)`,
			id, f.tableID, c.name, c.name, i, c.cfg, c.deleted)
	}
	return f
}

func cfgOf(t *testing.T, s *service, v interface{}) map[string]interface{} {
	t.Helper()
	m, err := s.parseJSONBToMap(v)
	require.NoError(t, err)
	return m
}

// Real Postgres, real repository loads (Preload, First, Find): stored variants are read as
// the workflow reads them.
func TestCfgKeysDB_RealLoadsCanonicalize(t *testing.T) {
	db := openCfgKeysTestDB(t)
	f := seedCfgKeysColumns(t, db)
	repo := data.NewPostgresRepositoryManager(db, clients.NewLogger(&entities.Config{LogLevel: "error"}), nil, nil)
	s, fake := newCfgKeysService(t, true)
	ctx := context.Background()

	// Preload (GetTableByIDWithColumns: every run and table GET)
	table, err := repo.GetTableByIDWithColumns(ctx, f.tableID, f.workspaceID)
	require.NoError(t, err)
	byName := map[string]*models.TableColumn{}
	for i := range table.Columns {
		byName[table.Columns[i].ColumnName] = &table.Columns[i]
	}
	require.NotContains(t, byName, "deleted_variant")

	ep := cfgOf(t, s, byName["variant_http"].ProcessorConfig)["http_endpoint"].(map[string]interface{})
	assert.Equal(t, "https://a.example", ep["url"])

	// Viewer response (what toTableResponseForCaller builds for a VIEWER) has no plaintext header.
	resp := responses.ToTableResponse(table, "")
	responses.RedactTableHTTPHeaders(resp)
	for _, c := range resp.Columns {
		b, _ := json.Marshal(c.ProcessorConfig)
		assert.NotContains(t, string(b), "plain-secret", c.ColumnName)
	}
	// maskColumnHTTPHeaders (GetTableColumnConfig for viewers)
	masked := *byName["variant_http"]
	s.maskColumnHTTPHeaders(&masked)
	headers := cfgOf(t, s, masked.ProcessorConfig)["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", headers["Authorization"])
	assert.Equal(t, "{{col}}", headers["X-Ref"])

	// Pricing sees Prompt_Config.
	s.redisClient = &memRedisClient{data: map[string]string{}}
	fake.aiModels = map[string]*models.AIModel{"m-exp": {ID: "m-exp", CreditCostEstimate: 5000}}
	credits, err := s.getAIOrHttpColumnCredits(ctx, "", byName["variant_ai"])
	require.NoError(t, err)
	assert.Equal(t, 5000+milicreditsPerCredit, credits)

	// A stored run_settings variant was never used by the workflow; run planning ignores it.
	assert.False(t, columnAutoTrigger(byName["run_settings_variant"]))

	// First (GetColumnByTableIDAndColumnID: column update and config reads)
	one, err := repo.GetColumnByTableIDAndColumnID(ctx, f.tableID, f.col["variant_http"])
	require.NoError(t, err)
	assert.Contains(t, cfgOf(t, s, one.ProcessorConfig), "http_endpoint")

	// Find into a slice (GetAllTableColumns)
	all, err := repo.GetAllTableColumns(ctx, f.tableID, f.workspaceID, nil)
	require.NoError(t, err)
	for _, c := range all {
		if c.ColumnName == "variant_ai" {
			assert.Contains(t, cfgOf(t, s, c.ProcessorConfig), "prompt_config")
		}
	}

	// Numbers keep their stored digits; a canonical row is returned untouched.
	raw := func(v interface{}) string {
		for {
			p, ok := v.(*interface{})
			if !ok {
				break
			}
			v = *p
		}
		switch x := v.(type) {
		case []byte:
			return string(x)
		case string:
			return x
		}
		t.Fatalf("unexpected shape %T", v)
		return ""
	}
	aiRaw := raw(byName["variant_ai"].ProcessorConfig)
	assert.Contains(t, aiRaw, "9007199254740993")
	assert.Contains(t, aiRaw, "0.1000000000000000055511151231257827")
	assert.Contains(t, raw(byName["canonical"].ProcessorConfig), "9007199254740993")
}

// releaseEngineDecode decodes a stored config the way the release workflow did
// (extractColumnConfigAndRunSettings): into a map, run_settings removed by its exact key,
// marshalled again (keys in byte order), then decoded case-insensitively into the config
// struct, where two object-valued twins merge.
func releaseEngineDecode(t *testing.T, stored string, into any) {
	t.Helper()
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(stored), &m))
	delete(m, "run_settings")
	b, err := json.Marshal(m)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, into))
}

// A stored config with two keys for one field is loaded exactly as stored and marked; the
// backend picks no winner. One of the backend's readings (columncfg.StoredReadings) is the
// release workflow's, including merged object twins, so the stricter reading covers it.
func TestCfgKeysDB_TwinsLeftAsStoredAndEngineReadingCovered(t *testing.T) {
	db := openCfgKeysTestDB(t)
	f := seedCfgKeysColumns(t, db)
	repo := data.NewPostgresRepositoryManager(db, clients.NewLogger(&entities.Config{LogLevel: "error"}), nil, nil)
	s, _ := newCfgKeysService(t, true)

	type engineCfg struct {
		HTTPEndpoint struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"http_endpoint"`
		PromptConfig struct {
			ModelID string `json:"model_id"`
		} `json:"prompt_config"`
	}
	for _, name := range []string{"collision", "nested_collision", "header_merge"} {
		var stored string
		require.NoError(t, db.Raw(`SELECT "processorConfig"::text FROM "TableColumn" WHERE id = ?`, f.col[name]).Scan(&stored).Error)
		var engine engineCfg
		releaseEngineDecode(t, stored, &engine)
		t.Logf("%s stored as %s; release engine read %+v", name, stored, engine)

		col, err := repo.GetColumnByTableIDAndColumnID(context.Background(), f.tableID, f.col[name])
		require.NoError(t, err)
		assert.Equal(t, []string{"processorConfig"}, col.ConfigKeyConflicts, name)
		assert.JSONEq(t, stored, string(rawBytes(t, col.ProcessorConfig)), "left as stored: "+name)

		covered := false
		for _, reading := range columncfg.StoredReadings(cfgOf(t, s, col.ProcessorConfig)) {
			b, _ := json.Marshal(reading)
			var backend engineCfg
			require.NoError(t, json.Unmarshal(b, &backend))
			if reflect.DeepEqual(backend, engine) {
				covered = true
			}
		}
		assert.True(t, covered, "a backend reading equals the release engine's: "+name)
	}
}

func rawBytes(t *testing.T, v interface{}) []byte {
	t.Helper()
	for {
		p, ok := v.(*interface{})
		if !ok {
			break
		}
		v = *p
	}
	b, ok := v.([]byte)
	require.True(t, ok, "%T", v)
	return b
}

// auditSQLTemplate lists live columns whose configs hold a variant spelling of a known key
// (non_canonical) or two keys for one known field in one object (collision), at every level
// of the key table. Keys are compared as the workflow's encoding/json compares them: ASCII
// case folded, plus U+017F (long s) as s and U+212A (Kelvin sign) as k. Array elements are
// walked one by one ([n] in the parent path), so keys in different elements never collide.
// {{CANON}} is replaced by the (parent path, key) pairs of column_config_keys.golden.
const auditSQLTemplate = `WITH RECURSIVE canon(path, key, fkey) AS (
  SELECT path, key, FOLD(key) FROM (VALUES
{{CANON}}
  ) AS v(path, key)
),
cfg AS (
  SELECT tc.id, tc."tableInstanceId" AS table_id, f.field, f.c
  FROM "TableColumn" tc
  CROSS JOIN LATERAL (VALUES
    ('processorConfig', tc."processorConfig"), ('derivedConfig', tc."derivedConfig"),
    ('datasourceConfig', tc."datasourceConfig"), ('outConfig', tc."outConfig")) AS f(field, c)
  WHERE tc."deletedAt" IS NULL
),
walk(id, table_id, field, cpath, rawpath, obj) AS (
  SELECT id, table_id, field, ''::text, ''::text, c
  FROM cfg WHERE jsonb_typeof(c) = 'object'
  UNION ALL
  SELECT w.id, w.table_id, w.field,
         CASE WHEN w.cpath = '' THEN cn.key ELSE w.cpath || '.' || cn.key END,
         w.rawpath || '/' || e.k || x.suffix, x.elem
  FROM walk w
  CROSS JOIN LATERAL jsonb_each(CASE WHEN jsonb_typeof(w.obj) = 'object' THEN w.obj ELSE '{}'::jsonb END) AS e(k, v)
  JOIN canon cn ON cn.path = w.cpath AND cn.fkey = FOLD(e.k)
  CROSS JOIN LATERAL (
    SELECT e.v AS elem, ''::text AS suffix WHERE jsonb_typeof(e.v) = 'object'
    UNION ALL
    SELECT a.elem, '/[' || (a.n - 1) || ']'
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(e.v) = 'array' THEN e.v ELSE '[]'::jsonb END) WITH ORDINALITY AS a(elem, n)
    WHERE jsonb_typeof(a.elem) = 'object'
  ) x
  WHERE EXISTS (SELECT 1 FROM canon c2
                WHERE c2.path = CASE WHEN w.cpath = '' THEN cn.key ELSE w.cpath || '.' || cn.key END)
),
keys AS (
  SELECT w.id, w.table_id, w.field, w.rawpath, k.key AS stored_key, cn.key AS canonical_key
  FROM walk w
  CROSS JOIN LATERAL jsonb_object_keys(CASE WHEN jsonb_typeof(w.obj) = 'object' THEN w.obj ELSE '{}'::jsonb END) AS k(key)
  JOIN canon cn ON cn.path = w.cpath AND cn.fkey = FOLD(k.key)
)
SELECT id AS column_id, table_id, field, rawpath AS parent, stored_key, canonical_key, 'non_canonical' AS issue
FROM keys WHERE stored_key <> canonical_key
UNION ALL
SELECT id, table_id, field, rawpath, string_agg(stored_key, ', ' ORDER BY stored_key COLLATE "C"), canonical_key, 'collision'
FROM keys GROUP BY id, table_id, field, rawpath, canonical_key HAVING count(*) > 1
ORDER BY 2, 1, 3, 4, 7`

// auditFold expands FOLD(x) in auditSQLTemplate.
var auditFold = regexp.MustCompile(`FOLD\(([a-z.]+)\)`)

// renderAuditSQL fills auditSQLTemplate from the key table.
func renderAuditSQL() string {
	var rows []string
	for _, p := range columncfg.KeyPaths() {
		p = strings.ReplaceAll(p, "[]", "")
		parent, key := "", p
		if i := strings.LastIndexByte(p, '.'); i >= 0 {
			parent, key = p[:i], p[i+1:]
		}
		rows = append(rows, "  ('"+parent+"', '"+key+"')")
	}
	q := strings.Replace(auditSQLTemplate, "{{CANON}}", strings.Join(rows, ",\n"), 1)
	return auditFold.ReplaceAllString(q, "translate($1, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ' || chr(383) || chr(8490), 'abcdefghijklmnopqrstuvwxyzsk')")
}

// The audit query finds exactly the seeded bad rows. AUDIT_SQL_OUT=<file> writes the
// rendered query (for the report).
func TestCfgKeysDB_AuditSQLFindsExactlyTheBadRows(t *testing.T) {
	sqlText := renderAuditSQL()
	if out := os.Getenv("AUDIT_SQL_OUT"); out != "" {
		require.NoError(t, os.WriteFile(out, []byte(sqlText+";\n"), 0o600))
	}
	// The owner's copy (docs/internal, not in the open-source tree) must hold this query.
	if doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "internal", "security", "column-config-key-audit.sql")); err == nil {
		assert.Contains(t, string(doc), sqlText+";", "docs/internal/security/column-config-key-audit.sql is out of date; AUDIT_SQL_OUT writes the query")
	}
	db := openCfgKeysTestDB(t)
	f := seedCfgKeysColumns(t, db)
	names := map[string]string{}
	for n, id := range f.col {
		names[id] = n
	}
	var rows []struct {
		ColumnID, TableID, Field, Parent, StoredKey, CanonicalKey, Issue string
	}
	require.NoError(t, db.Raw(sqlText).Scan(&rows).Error)
	var got []string
	for _, r := range rows {
		if r.TableID != f.tableID {
			continue // other data in the database
		}
		got = append(got, names[r.ColumnID]+" "+r.Parent+" "+r.StoredKey+" "+r.Issue)
	}
	sort.Strings(got)
	want := []string{
		"collision  Http_Endpoint, http_endpoint collision",
		"collision  Http_Endpoint non_canonical",
		"deep_variant /prompt_config/output_column_format Response_Format non_canonical",
		"deep_variant /prompt_config/tools/[0] Type non_canonical",
		"fold_variants /http_endpoint header\u017f non_canonical",
		"fold_variants /prompt_config max_output_to\u212aens non_canonical",
		"header_merge  Http_Endpoint non_canonical",
		"header_merge  Http_Endpoint, http_endpoint collision",
		"nested_collision /prompt_config MODEL_ID non_canonical",
		"nested_collision /prompt_config MODEL_ID, model_id collision",
		"run_settings_variant  Run_Settings non_canonical",
		"variant_ai  Prompt_Config non_canonical",
		"variant_ai /Prompt_Config Model_ID non_canonical",
		"variant_ai /Prompt_Config Use_Web_Search non_canonical",
		"variant_http  Http_Endpoint non_canonical",
		"variant_http /Http_Endpoint URL non_canonical",
	}
	sort.Strings(want)
	assert.Equal(t, want, got)
}
