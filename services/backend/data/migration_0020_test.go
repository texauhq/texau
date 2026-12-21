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
	intercomSeedPackageID    = "019c28cb-0032-70d7-9197-062b463e2c04"
	googleSheetsPackageID    = "019e0020-0000-7000-8000-000000000001"
	googleScopeSpreadsheets  = "https://www.googleapis.com/auth/spreadsheets"
	googleScopeDriveFile     = "https://www.googleapis.com/auth/drive.file"
	googleScopeDriveBare     = "https://www.googleapis.com/auth/drive"
	googleScopeDriveReadonly = "https://www.googleapis.com/auth/drive.readonly"
)

func loadMigration0020(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		candidate := filepath.Join(dir, "db", "migrations", "0020_ws2_native_intercom_and_sheets.sql")
		if data, readErr := os.ReadFile(candidate); readErr == nil {
			return string(data)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("db/migrations/0020_ws2_native_intercom_and_sheets.sql not found above test working directory")
		}
		dir = parent
	}
}

func TestMigration0020_StructureAndIdempotency(t *testing.T) {
	raw := loadMigration0020(t)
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
	require.Len(t, stmts, 12, "expected 2 ActionPackage INSERTs + 1 ActionPackage UPDATE + 9 ActionRegistry INSERTs")

	seenIDs := make(map[string]bool)
	pkgInsertCount := 0
	pkgUpdateCount := 0
	actionInsertCount := 0

	for _, stmt := range stmts {
		upper := strings.ToUpper(stmt)
		switch {
		case strings.HasPrefix(upper, "INSERT INTO "):
			require.True(t, strings.HasSuffix(upper, "ON CONFLICT DO NOTHING"), "every INSERT must end with ON CONFLICT DO NOTHING")
			row, table := parseInsertColumnsAndValues0019(t, stmt)
			id := unquoteSQLString0019(t, row["id"])
			require.False(t, seenIDs[id], "duplicate id %s in migration 0020", id)
			seenIDs[id] = true

			switch table {
			case "ActionPackage":
				pkgInsertCount++
				pkgKey := unquoteSQLString0019(t, row["packageKey"])
				if pkgKey == "IntercomPackage" {
					require.Equal(t, intercomSeedPackageID, id, "IntercomPackage must preserve seeded UUID")
				} else {
					require.True(t, strings.HasPrefix(id, "019e0020-"), "new package %s must use 019e0020- UUIDv7 prefix, got %s", pkgKey, id)
				}
			case "ActionRegistry":
				actionInsertCount++
				require.True(t, strings.HasPrefix(id, "019e0020-"), "new action must use 019e0020- UUIDv7 prefix, got %s", id)
			default:
				t.Fatalf("unexpected target table %q", table)
			}
		case strings.HasPrefix(upper, "UPDATE "):
			pkgUpdateCount++
			require.Contains(t, stmt, `public."ActionPackage"`, "UPDATE must target public.\"ActionPackage\"")
			require.Contains(t, stmt, `'IntercomPackage'`, "UPDATE must target IntercomPackage")
			require.Contains(t, upper, "WHERE ", "UPDATE must have a WHERE guard")
			require.Contains(t, upper, "IS DISTINCT FROM", "UPDATE must guard idempotently with IS DISTINCT FROM")
		default:
			t.Fatalf("unexpected SQL statement: %s", stmt[:min(len(stmt), 80)])
		}
	}

	require.Equal(t, 2, pkgInsertCount, "expected 2 ActionPackage INSERTs")
	require.Equal(t, 1, pkgUpdateCount, "expected 1 ActionPackage UPDATE for IntercomPackage")
	require.Equal(t, 9, actionInsertCount, "expected 9 ActionRegistry INSERTs (5 Intercom + 4 Google Sheets)")

	// Validate every JSONB literal in the file is syntactically valid JSON.
	// 2 package INSERTs (2 each) + 1 package UPDATE (2) + 9 action INSERTs (5 each) = 51.
	literals := extractJSONBLiterals(raw)
	require.Equal(t, 2*2+2+9*5, len(literals), "expected 51 JSONB literals across migration 0020")
	for i, lit := range literals {
		require.True(t, json.Valid([]byte(lit)), "JSONB literal #%d is invalid JSON: %s", i, lit)
	}
}

func TestMigration0020_PackagesAndGoogleOAuthScopes(t *testing.T) {
	raw := loadMigration0020(t)

	// Belt-and-suspenders check: prohibited broad Drive scopes must never appear anywhere in migration 0020.
	require.NotContains(t, raw, "drive.readonly", "migration 0020 must NEVER reference drive.readonly")
	require.NotContains(t, raw, `"`+googleScopeDriveBare+`"`, "migration 0020 must NEVER reference bare /auth/drive scope")

	stmts := splitSQLStatements0019(stripSQLComments(raw))

	foundIntercom := false
	foundSheets := false

	for _, stmt := range stmts {
		if !strings.HasPrefix(strings.ToUpper(stmt), "INSERT INTO ") {
			continue
		}
		row, table := parseInsertColumnsAndValues0019(t, stmt)
		if table != "ActionPackage" {
			continue
		}

		pkgKey := unquoteSQLString0019(t, row["packageKey"])
		require.Equal(t, "true", strings.ToLower(row["isActive"]), "package %s must be active", pkgKey)
		require.Equal(t, "true", strings.ToLower(row["isSystemPackage"]), "package %s must be system package", pkgKey)

		var testCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["testConfig"])), &testCfg))

		var authCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["authConfig"])), &authCfg))

		switch pkgKey {
		case "IntercomPackage":
			foundIntercom = true
			require.Equal(t, intercomSeedPackageID, unquoteSQLString0019(t, row["id"]))
			require.Equal(t, "https://api.intercom.io/me", testCfg["endpoint"])
			require.Equal(t, "GET", testCfg["method"])
			headers, ok := testCfg["headers"].(map[string]any)
			require.True(t, ok, "IntercomPackage testConfig.headers must be an object")
			require.NotEmpty(t, headers["Authorization"])
			require.Equal(t, "2.14", headers["Intercom-Version"])

			require.Equal(t, "bearer_token", authCfg["type"], "IntercomPackage should support bearer_token for self-hosted OSS")
			fields, ok := authCfg["fields"].([]any)
			require.True(t, ok && len(fields) > 0, "IntercomPackage authConfig.fields must be non-empty")
			oauth2Meta, ok := authCfg["oauth2"].(map[string]any)
			require.True(t, ok, "IntercomPackage authConfig must preserve OAuth2 metadata")
			require.NotEmpty(t, oauth2Meta["client"])
			require.NotEmpty(t, oauth2Meta["endpoints"])

		case "google-sheets-package":
			foundSheets = true
			require.Equal(t, googleSheetsPackageID, unquoteSQLString0019(t, row["id"]))
			require.Equal(t, "https://oauth2.googleapis.com/tokeninfo?access_token={token}", testCfg["endpoint"])
			require.Equal(t, "GET", testCfg["method"])
			headers, ok := testCfg["headers"].(map[string]any)
			require.True(t, ok, "google-sheets-package testConfig.headers must be an object")
			require.Empty(t, headers, "google-sheets-package testConfig.headers must be empty (token passed via query)")

			require.Equal(t, "oauth2", authCfg["type"], "google-sheets-package must use oauth2")
			require.Equal(t, "authorization_code", authCfg["grantType"])

			endpoints, ok := authCfg["endpoints"].(map[string]any)
			require.True(t, ok, "google-sheets-package authConfig.endpoints must be an object")
			require.Equal(t, "https://accounts.google.com/o/oauth2/v2/auth", endpoints["auth"])
			require.Equal(t, "https://oauth2.googleapis.com/token", endpoints["token"])

			params, ok := authCfg["params"].(map[string]any)
			require.True(t, ok, "google-sheets-package authConfig.params must be an object")
			rawScopes, ok := params["scopes"].([]any)
			require.True(t, ok, "google-sheets-package authConfig.params.scopes must be an array")

			scopes := make([]string, 0, len(rawScopes))
			for _, s := range rawScopes {
				str, isStr := s.(string)
				require.True(t, isStr, "every scope must be a string")
				require.NotEqual(t, googleScopeDriveReadonly, str, "Google Sheets must NEVER request drive.readonly")
				require.NotEqual(t, googleScopeDriveBare, str, "Google Sheets must NEVER request bare /auth/drive")
				require.NotContains(t, str, "drive.readonly", "Google Sheets must NEVER request drive.readonly")
				scopes = append(scopes, str)
			}
			require.Equal(t, []string{googleScopeSpreadsheets, googleScopeDriveFile}, scopes,
				"Google Sheets OAuth scopes must be strictly [spreadsheets, drive.file]")

		default:
			t.Fatalf("unexpected ActionPackage %q", pkgKey)
		}
	}

	require.True(t, foundIntercom, "missing IntercomPackage")
	require.True(t, foundSheets, "missing google-sheets-package")
}

func TestMigration0020_ActionsSchemasAndInvariants(t *testing.T) {
	raw := loadMigration0020(t)
	stmts := splitSQLStatements0019(stripSQLComments(raw))

	expectedActions := map[string]struct {
		pkgID  string
		method string
		url    string
	}{
		"intercom-search-contacts": {
			pkgID:  intercomSeedPackageID,
			method: "POST",
			url:    "https://api.intercom.io/contacts/search",
		},
		"intercom-update-contact": {
			pkgID:  intercomSeedPackageID,
			method: "PUT",
			url:    "https://api.intercom.io/contacts/{{contact_id}}",
		},
		"intercom-add-contact-note": {
			pkgID:  intercomSeedPackageID,
			method: "POST",
			url:    "https://api.intercom.io/contacts/{{contact_id}}/notes",
		},
		"intercom-get-conversation": {
			pkgID:  intercomSeedPackageID,
			method: "GET",
			url:    "https://api.intercom.io/conversations/{{conversation_id}}",
		},
		"intercom-tag-contact": {
			pkgID:  intercomSeedPackageID,
			method: "POST",
			url:    "https://api.intercom.io/contacts/{{contact_id}}/tags",
		},
		"google-sheets-read-range": {
			pkgID:  googleSheetsPackageID,
			method: "GET",
			url:    "https://sheets.googleapis.com/v4/spreadsheets/{{spreadsheet_id}}/values/{{range}}",
		},
		"google-sheets-append-rows": {
			pkgID:  googleSheetsPackageID,
			method: "POST",
			url:    "https://sheets.googleapis.com/v4/spreadsheets/{{spreadsheet_id}}/values/{{range}}:append?valueInputOption={{value_input_option}}",
		},
		"google-sheets-update-range": {
			pkgID:  googleSheetsPackageID,
			method: "PUT",
			url:    "https://sheets.googleapis.com/v4/spreadsheets/{{spreadsheet_id}}/values/{{range}}?valueInputOption={{value_input_option}}",
		},
		"google-sheets-get-metadata": {
			pkgID:  googleSheetsPackageID,
			method: "GET",
			url:    "https://sheets.googleapis.com/v4/spreadsheets/{{spreadsheet_id}}?fields=properties.title,sheets.properties",
		},
	}

	foundActions := make(map[string]bool)

	for _, stmt := range stmts {
		if !strings.HasPrefix(strings.ToUpper(stmt), "INSERT INTO ") {
			continue
		}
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

		// Verify packageId links to the expected package.
		require.Equal(t, spec.pkgID, unquoteSQLString0019(t, row["packageId"]), "action %s packageId mismatch", actionKey)

		// Validate actionConfig.
		var actionCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["actionConfig"])), &actionCfg))
		require.Equal(t, spec.url, actionCfg["url"], "action %s url mismatch", actionKey)
		require.Equal(t, spec.method, actionCfg["method"], "action %s method mismatch", actionKey)

		headers, ok := actionCfg["headers"].(map[string]any)
		require.True(t, ok, "action %s missing headers", actionKey)
		if spec.pkgID == intercomSeedPackageID {
			require.Equal(t, "Bearer {{api_key}}", headers["Authorization"], "Intercom action %s must send Bearer {{api_key}}", actionKey)
			require.Equal(t, "2.14", headers["Intercom-Version"], "Intercom action %s must set Intercom-Version 2.14", actionKey)
		} else {
			require.Equal(t, "Bearer {{access_token}}", headers["Authorization"], "Google Sheets action %s must send Bearer {{access_token}}", actionKey)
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

		// Intercom-specific invariant: intercom-add-contact-note MUST require admin_id and body.
		if actionKey == "intercom-add-contact-note" {
			for _, reqField := range []string{"contact_id", "admin_id", "body"} {
				param, exists := inputByName[reqField]
				require.True(t, exists, "intercom-add-contact-note must define input parameter %q", reqField)
				require.Equal(t, false, param["optional"], "intercom-add-contact-note parameter %q must be required (optional=false)", reqField)
			}
			bodyMap, ok := actionCfg["body"].(map[string]any)
			require.True(t, ok, "intercom-add-contact-note actionConfig.body must be an object")
			require.Equal(t, "{{admin_id}}", bodyMap["admin_id"], "intercom-add-contact-note body must pass {{admin_id}}")
			require.Equal(t, "{{body}}", bodyMap["body"], "intercom-add-contact-note body must pass {{body}}")
		}

		// Intercom-specific invariant: intercom-tag-contact uses v2.14 POST /contacts/{{contact_id}}/tags with {"id": "{{tag_id}}"}.
		if actionKey == "intercom-tag-contact" {
			for _, reqField := range []string{"contact_id", "tag_id"} {
				param, exists := inputByName[reqField]
				require.True(t, exists, "intercom-tag-contact must define input parameter %q", reqField)
				require.Equal(t, false, param["optional"], "intercom-tag-contact parameter %q must be required (optional=false)", reqField)
			}
			bodyMap, ok := actionCfg["body"].(map[string]any)
			require.True(t, ok, "intercom-tag-contact actionConfig.body must be an object")
			require.Equal(t, "{{tag_id}}", bodyMap["id"], "intercom-tag-contact body must pass id={{tag_id}}")
		}
	}

	for actionKey := range expectedActions {
		require.True(t, foundActions[actionKey], "missing expected ActionRegistry row %q", actionKey)
	}
}
