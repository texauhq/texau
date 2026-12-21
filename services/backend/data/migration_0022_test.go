package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	salesforcePackageID = "019e0022-0000-7000-8000-000000000001"
	googleDocsPackageID = "019e0022-0000-7000-8000-000000000002"
)

func loadMigration0022(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		candidate := filepath.Join(dir, "db", "migrations", "0022_ws1_composio_salesforce_google_docs.sql")
		if data, readErr := os.ReadFile(candidate); readErr == nil {
			return string(data)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("db/migrations/0022_ws1_composio_salesforce_google_docs.sql not found above test working directory")
		}
		dir = parent
	}
}

func TestMigration0022_StructureAndIdempotency(t *testing.T) {
	raw := loadMigration0022(t)
	require.NotEmpty(t, strings.TrimSpace(raw))

	body := stripSQLComments(raw)

	// Verify balanced parentheses outside single-quoted string literals.
	parenDepth := 0
	inString := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		if inString {
			if ch == '\'' {
				if i+1 < len(body) && body[i+1] == '\'' {
					i++
					continue
				}
				inString = false
			}
			continue
		}
		switch ch {
		case '\'':
			inString = true
		case '(':
			parenDepth++
		case ')':
			parenDepth--
			require.GreaterOrEqual(t, parenDepth, 0, "unbalanced closing parenthesis in SQL")
		}
	}
	require.False(t, inString, "unterminated SQL string literal")
	require.Equal(t, 0, parenDepth, "unbalanced parentheses in SQL")

	stmts := splitSQLStatements0019(body)
	require.Len(t, stmts, 12, "expected 2 ActionPackage INSERTs + 10 ActionRegistry INSERTs")

	seenIDs := make(map[string]bool)
	pkgInsertCount := 0
	actionInsertCount := 0

	for _, stmt := range stmts {
		upper := strings.ToUpper(strings.TrimSpace(stmt))
		require.NotEqual(t, "BEGIN", upper, "migration must not contain explicit BEGIN")
		require.NotEqual(t, "COMMIT", upper, "migration must not contain explicit COMMIT")
		require.True(t, strings.HasPrefix(upper, "INSERT INTO "), "unexpected SQL statement: %s", stmt[:min(len(stmt), 80)])
		require.True(t, strings.HasSuffix(upper, "ON CONFLICT DO NOTHING"), "every INSERT must end with ON CONFLICT DO NOTHING")

		row, table := parseInsertColumnsAndValues0019(t, stmt)
		id := unquoteSQLString0019(t, row["id"])
		require.False(t, seenIDs[id], "duplicate id %s in migration 0022", id)
		seenIDs[id] = true
		require.True(t, strings.HasPrefix(id, "019e0022-"), "every row must use 019e0022- UUIDv7 prefix, got %s", id)

		switch table {
		case "ActionPackage":
			pkgInsertCount++
		case "ActionRegistry":
			actionInsertCount++
		default:
			t.Fatalf("unexpected target table %q", table)
		}
	}

	require.Equal(t, 2, pkgInsertCount, "expected 2 ActionPackage INSERTs (Salesforce + Google Docs)")
	require.Equal(t, 10, actionInsertCount, "expected 10 ActionRegistry INSERTs (6 Salesforce + 4 Google Docs)")

	// Validate every JSONB literal in the file is syntactically valid JSON.
	// 2 package INSERTs (2 JSONB cols each) + 10 action INSERTs (5 JSONB cols each) = 54.
	literals := extractJSONBLiterals(raw)
	require.Equal(t, 2*2+10*5, len(literals), "expected 54 JSONB literals across migration 0022")
	for i, lit := range literals {
		require.True(t, json.Valid([]byte(lit)), "JSONB literal #%d is invalid JSON: %s", i, lit)
	}
}

func TestMigration0022_PackagesAndComposioAuthConfig(t *testing.T) {
	raw := loadMigration0022(t)
	stmts := splitSQLStatements0019(stripSQLComments(raw))

	expectedPackages := map[string]struct {
		id              string
		toolkit         string
		authConfigIDEnv string
	}{
		"salesforce-package": {
			id:              salesforcePackageID,
			toolkit:         "salesforce",
			authConfigIDEnv: "COMPOSIO_SALESFORCE_AUTH_CONFIG_ID",
		},
		"google-docs-package": {
			id:              googleDocsPackageID,
			toolkit:         "googledocs",
			authConfigIDEnv: "COMPOSIO_GOOGLE_DOCS_AUTH_CONFIG_ID",
		},
	}

	foundPackages := make(map[string]bool)

	for _, stmt := range stmts {
		row, table := parseInsertColumnsAndValues0019(t, stmt)
		if table != "ActionPackage" {
			continue
		}

		pkgKey := unquoteSQLString0019(t, row["packageKey"])
		spec, ok := expectedPackages[pkgKey]
		require.True(t, ok, "unexpected ActionPackage %q", pkgKey)
		foundPackages[pkgKey] = true

		require.Equal(t, spec.id, unquoteSQLString0019(t, row["id"]), "package %s id mismatch", pkgKey)
		require.Equal(t, "true", strings.ToLower(row["isActive"]), "package %s must be active", pkgKey)
		require.Equal(t, "true", strings.ToLower(row["isSystemPackage"]), "package %s must be system package", pkgKey)

		var testCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["testConfig"])), &testCfg))
		require.Equal(t, "composio", testCfg["type"], "package %s testConfig.type must be composio", pkgKey)
		require.Equal(t, spec.toolkit, testCfg["toolkit"], "package %s testConfig.toolkit mismatch", pkgKey)

		var authCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["authConfig"])), &authCfg))
		require.Equal(t, "composio", authCfg["type"], "package %s authConfig.type must be composio", pkgKey)
		require.Equal(t, spec.toolkit, authCfg["toolkit"], "package %s authConfig.toolkit mismatch", pkgKey)
		require.Equal(t, spec.authConfigIDEnv, authCfg["authConfigIdEnv"], "package %s authConfig.authConfigIdEnv mismatch", pkgKey)
	}

	for pkgKey := range expectedPackages {
		require.True(t, foundPackages[pkgKey], "missing expected ActionPackage %q", pkgKey)
	}
}

func TestMigration0022_ActionsSchemasAndBatchConfig(t *testing.T) {
	raw := loadMigration0022(t)
	stmts := splitSQLStatements0019(stripSQLComments(raw))

	expectedActions := map[string]struct {
		pkgID         string
		toolkit       string
		executionMode string
		toolSlug      string
		isBatchProxy  bool
	}{
		"salesforce-soql-query": {
			pkgID:         salesforcePackageID,
			toolkit:       "salesforce",
			executionMode: "composio_tool",
			toolSlug:      "SALESFORCE_RUN_SOQL_QUERY",
		},
		"salesforce-get-record": {
			pkgID:         salesforcePackageID,
			toolkit:       "salesforce",
			executionMode: "composio_tool",
			toolSlug:      "SALESFORCE_GET_RECORD",
		},
		"salesforce-create-lead": {
			pkgID:         salesforcePackageID,
			toolkit:       "salesforce",
			executionMode: "composio_tool",
			toolSlug:      "SALESFORCE_CREATE_LEAD",
		},
		"salesforce-update-record": {
			pkgID:         salesforcePackageID,
			toolkit:       "salesforce",
			executionMode: "composio_tool",
			toolSlug:      "SALESFORCE_UPDATE_RECORD",
		},
		"salesforce-upsert-contact": {
			pkgID:         salesforcePackageID,
			toolkit:       "salesforce",
			executionMode: "composio_tool",
			toolSlug:      "SALESFORCE_UPSERT_CONTACT",
		},
		"salesforce-batch-upsert": {
			pkgID:         salesforcePackageID,
			toolkit:       "salesforce",
			executionMode: "composio_proxy",
			isBatchProxy:  true,
		},
		"google-docs-create-document": {
			pkgID:         googleDocsPackageID,
			toolkit:       "googledocs",
			executionMode: "composio_tool",
			toolSlug:      "GOOGLEDOCS_CREATE_DOCUMENT",
		},
		"google-docs-append-text": {
			pkgID:         googleDocsPackageID,
			toolkit:       "googledocs",
			executionMode: "composio_tool",
			toolSlug:      "GOOGLEDOCS_APPEND_TEXT",
		},
		"google-docs-get-document": {
			pkgID:         googleDocsPackageID,
			toolkit:       "googledocs",
			executionMode: "composio_tool",
			toolSlug:      "GOOGLEDOCS_GET_DOCUMENT_BY_ID",
		},
		"google-docs-replace-placeholders": {
			pkgID:         googleDocsPackageID,
			toolkit:       "googledocs",
			executionMode: "composio_tool",
			toolSlug:      "GOOGLEDOCS_REPLACE_ALL_TEXT",
		},
	}

	foundActions := make(map[string]bool)

	for _, stmt := range stmts {
		row, table := parseInsertColumnsAndValues0019(t, stmt)
		if table != "ActionRegistry" {
			continue
		}

		actionKey := unquoteSQLString0019(t, row["actionKey"])
		spec, ok := expectedActions[actionKey]
		require.True(t, ok, "unexpected actionKey %q", actionKey)
		foundActions[actionKey] = true

		// Critical invariant: both isActive and isPublic must be true.
		require.Equal(t, "true", strings.ToLower(row["isActive"]), "action %s must have isActive=true", actionKey)
		require.Equal(t, "true", strings.ToLower(row["isPublic"]), "action %s must have isPublic=true", actionKey)
		require.Equal(t, "api", unquoteSQLString0019(t, row["type"]), "action %s must have type='api'", actionKey)
		require.Equal(t, spec.pkgID, unquoteSQLString0019(t, row["packageId"]), "action %s packageId mismatch", actionKey)

		// Validate actionConfig.
		var actionCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["actionConfig"])), &actionCfg))
		require.Equal(t, "composio", actionCfg["provider"], "action %s provider must be composio", actionKey)
		require.Equal(t, spec.toolkit, actionCfg["toolkit"], "action %s toolkit mismatch", actionKey)
		require.Equal(t, spec.executionMode, actionCfg["executionMode"], "action %s executionMode mismatch", actionKey)

		if spec.isBatchProxy {
			proxyCfg, ok := actionCfg["proxy"].(map[string]any)
			require.True(t, ok, "action %s must define proxy object", actionKey)
			require.Equal(t, "PATCH", proxyCfg["method"], "salesforce-batch-upsert proxy method must be PATCH")
			endpoint, _ := proxyCfg["endpoint"].(string)
			require.Contains(t, endpoint, "/composite/sobjects/", "salesforce-batch-upsert must target SObject Collections endpoint")

			batchCfg, ok := actionCfg["batch_config"].(map[string]any)
			require.True(t, ok, "salesforce-batch-upsert must define batch_config")
			require.Equal(t, true, batchCfg["enabled"], "salesforce-batch-upsert batch_config.enabled must be true")
			require.Equal(t, float64(100), batchCfg["max_batch_size"], "salesforce-batch-upsert batch_config.max_batch_size must be 100")
		} else {
			require.Equal(t, spec.toolSlug, actionCfg["toolSlug"], "action %s toolSlug mismatch", actionKey)
			args, ok := actionCfg["arguments"].(map[string]any)
			require.True(t, ok && len(args) > 0, "action %s must define non-empty arguments map", actionKey)
		}

		retryCfg, ok := actionCfg["retryConfig"].(map[string]any)
		require.True(t, ok, "action %s missing retryConfig", actionKey)
		require.Equal(t, float64(3), retryCfg["maxRetries"], "action %s retryConfig.maxRetries must be 3", actionKey)
		require.Equal(t, "exponential", retryCfg["retryBackoff"], "action %s retryConfig.retryBackoff must be exponential", actionKey)
		codes, ok := retryCfg["retryableStatusCodes"].([]any)
		require.True(t, ok && len(codes) >= 5, "action %s retryConfig.retryableStatusCodes incomplete", actionKey)

		rateCfg, ok := actionCfg["rateLimitConfig"].(map[string]any)
		require.True(t, ok, "action %s missing rateLimitConfig", actionKey)
		require.Greater(t, rateCfg["requestsPerSecond"].(float64), float64(0))

		// Validate inputParameterSchema.
		var inputs []map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["inputParameterSchema"])), &inputs))
		require.NotEmpty(t, inputs, "action %s inputParameterSchema must not be empty", actionKey)
		inputByName := make(map[string]map[string]any, len(inputs))
		for _, p := range inputs {
			name, _ := p["name"].(string)
			require.NotEmpty(t, name, "action %s input param missing name", actionKey)
			require.NotEmpty(t, p["type"], "action %s input param %s missing type", actionKey, name)
			require.NotEmpty(t, p["displayName"], "action %s input param %s missing displayName", actionKey, name)
			inputByName[name] = p
		}

		if spec.isBatchProxy {
			for _, reqField := range []string{"sobject_type", "external_id_field", "records"} {
				param, exists := inputByName[reqField]
				require.True(t, exists, "salesforce-batch-upsert must define input parameter %q", reqField)
				require.Equal(t, false, param["optional"], "salesforce-batch-upsert parameter %q must be required", reqField)
			}
		}

		// Validate outputParameterSchema.
		var outputs []map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["outputParameterSchema"])), &outputs))
		require.NotEmpty(t, outputs, "action %s outputParameterSchema must not be empty", actionKey)
		for _, p := range outputs {
			require.NotEmpty(t, p["name"], "action %s output param missing name", actionKey)
			require.NotEmpty(t, p["type"], "action %s output param missing type", actionKey)
			require.NotEmpty(t, p["outputPath"], "action %s output param missing outputPath", actionKey)
			require.NotEmpty(t, p["displayName"], "action %s output param missing displayName", actionKey)
		}
	}

	for actionKey := range expectedActions {
		require.True(t, foundActions[actionKey], "missing expected ActionRegistry row %q", actionKey)
	}
}
