package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func loadMigration0019(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		candidate := filepath.Join(dir, "db", "migrations", "0019_ws2_native_attio_gong_slack.sql")
		if data, readErr := os.ReadFile(candidate); readErr == nil {
			return string(data)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("db/migrations/0019_ws2_native_attio_gong_slack.sql not found above test working directory")
		}
		dir = parent
	}
}

// splitSQLStatements splits comment-stripped SQL on semicolons outside single-quoted literals.
func splitSQLStatements0019(sql string) []string {
	var stmts []string
	var cur strings.Builder
	inString := false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if inString {
			cur.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					cur.WriteByte(sql[i+1])
					i++
					continue
				}
				inString = false
			}
			continue
		}
		if end := sqlDollarQuoteEnd(sql, i); end >= 0 {
			cur.WriteString(sql[i : end+1])
			i = end
			continue
		}
		if ch == '\'' {
			inString = true
			cur.WriteByte(ch)
			continue
		}
		if ch == ';' {
			if trimmed := strings.TrimSpace(cur.String()); trimmed != "" {
				stmts = append(stmts, trimmed)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if trimmed := strings.TrimSpace(cur.String()); trimmed != "" {
		stmts = append(stmts, trimmed)
	}
	return stmts
}

// parseInsertColumnsAndValues extracts column names and raw SQL value expressions from an INSERT statement.
func parseInsertColumnsAndValues0019(t *testing.T, stmt string) (map[string]string, string) {
	t.Helper()

	tableRe := regexp.MustCompile(`(?is)^INSERT\s+INTO\s+public\."([^"]+)"\s*\(`)
	m := tableRe.FindStringSubmatchIndex(stmt)
	require.NotNil(t, m, "statement is not an INSERT INTO public.\"<Table>\": %s", stmt[:min(len(stmt), 80)])
	tableName := stmt[m[2]:m[3]]

	// Extract column list starting at the '(' matched at m[1]-1.
	colStart := m[1]
	colEnd := findMatchingParen0019(t, stmt, colStart-1)
	rawCols := strings.Split(stmt[colStart:colEnd], ",")
	cols := make([]string, 0, len(rawCols))
	for _, c := range rawCols {
		cols = append(cols, strings.Trim(strings.TrimSpace(c), `"`))
	}

	// Find VALUES ( ... )
	rest := stmt[colEnd+1:]
	valIdx := strings.Index(strings.ToUpper(rest), "VALUES")
	require.GreaterOrEqual(t, valIdx, 0, "missing VALUES clause in INSERT")
	afterValues := rest[valIdx+len("VALUES"):]
	openParenRel := strings.IndexByte(afterValues, '(')
	require.GreaterOrEqual(t, openParenRel, 0, "missing '(' after VALUES")
	valStart := colEnd + 1 + valIdx + len("VALUES") + openParenRel + 1
	valEnd := findMatchingParen0019(t, stmt, valStart-1)

	vals := splitTopLevelCSV0019(stmt[valStart:valEnd])
	require.Equal(t, len(cols), len(vals), "column count (%d) != value count (%d) for table %s", len(cols), len(vals), tableName)

	row := make(map[string]string, len(cols))
	for i, col := range cols {
		row[col] = strings.TrimSpace(vals[i])
	}
	return row, tableName
}

func findMatchingParen0019(t *testing.T, s string, openIdx int) int {
	t.Helper()
	depth := 0
	inString := false
	for i := openIdx; i < len(s); i++ {
		ch := s[i]
		if inString {
			if ch == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				inString = false
			}
			continue
		}
		if end := sqlDollarQuoteEnd(s, i); end >= 0 {
			i = end
			continue
		}
		switch ch {
		case '\'':
			inString = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	t.Fatalf("unmatched '(' at offset %d", openIdx)
	return -1
}

func splitTopLevelCSV0019(s string) []string {
	var parts []string
	var cur strings.Builder
	depth := 0
	inString := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inString {
			cur.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					cur.WriteByte(s[i+1])
					i++
					continue
				}
				inString = false
			}
			continue
		}
		if end := sqlDollarQuoteEnd(s, i); end >= 0 {
			cur.WriteString(s[i : end+1])
			i = end
			continue
		}
		switch ch {
		case '\'':
			inString = true
			cur.WriteByte(ch)
		case '(':
			depth++
			cur.WriteByte(ch)
		case ')':
			depth--
			cur.WriteByte(ch)
		case ',':
			if depth == 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			} else {
				cur.WriteByte(ch)
			}
		default:
			cur.WriteByte(ch)
		}
	}
	parts = append(parts, cur.String())
	return parts
}

func unquoteSQLString0019(t *testing.T, expr string) string {
	t.Helper()
	trimmed := strings.TrimSpace(expr)
	trimmed = strings.TrimSuffix(trimmed, "::jsonb")
	require.True(t, strings.HasPrefix(trimmed, "'") && strings.HasSuffix(trimmed, "'"), "expected SQL string literal, got: %s", expr)
	inner := trimmed[1 : len(trimmed)-1]
	return strings.ReplaceAll(inner, "''", "'")
}

func TestMigration0019_StructureAndIdempotency(t *testing.T) {
	raw := loadMigration0019(t)
	require.NotEmpty(t, strings.TrimSpace(raw))

	body := stripSQLComments(raw)

	// Verify balanced parentheses outside string literals.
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
	require.Len(t, stmts, 15, "expected 3 ActionPackage + 12 ActionRegistry INSERT statements")

	seenIDs := make(map[string]bool)
	pkgCount := 0
	actionCount := 0
	for _, stmt := range stmts {
		upper := strings.ToUpper(stmt)
		require.True(t, strings.HasPrefix(upper, "INSERT INTO "), "expected INSERT statement")
		require.True(t, strings.HasSuffix(upper, "ON CONFLICT DO NOTHING"), "every INSERT must end with ON CONFLICT DO NOTHING")

		row, table := parseInsertColumnsAndValues0019(t, stmt)
		id := unquoteSQLString0019(t, row["id"])
		require.True(t, strings.HasPrefix(id, "019e0019-"), "expected deterministic UUIDv7 id with prefix 019e0019-, got %s", id)
		require.False(t, seenIDs[id], "duplicate id %s in migration 0019", id)
		seenIDs[id] = true

		switch table {
		case "ActionPackage":
			pkgCount++
		case "ActionRegistry":
			actionCount++
		default:
			t.Fatalf("unexpected target table %q", table)
		}
	}
	require.Equal(t, 3, pkgCount, "expected 3 ActionPackage inserts")
	require.Equal(t, 12, actionCount, "expected 12 ActionRegistry inserts")

	// Validate every JSONB literal in the file is syntactically valid JSON.
	literals := extractJSONBLiterals(raw)
	require.Equal(t, 3*2+12*5, len(literals), "expected 2 JSONB literals per package + 5 per action")
	for i, lit := range literals {
		require.True(t, json.Valid([]byte(lit)), "JSONB literal #%d is invalid JSON: %s", i, lit)
	}
}

func TestMigration0019_PackagesAndTestEndpoints(t *testing.T) {
	raw := loadMigration0019(t)
	stmts := splitSQLStatements0019(stripSQLComments(raw))

	expectedPkgs := map[string]struct {
		authType string
		endpoint string
		method   string
	}{
		"attio-package": {
			authType: "bearer_token",
			endpoint: "https://api.attio.com/v2/self",
			method:   "GET",
		},
		"gong-package": {
			authType: "api_key",
			endpoint: "https://api.gong.io/v2/users",
			method:   "GET",
		},
		"slack-package": {
			authType: "bearer_token",
			endpoint: "https://slack.com/api/auth.test",
			method:   "POST",
		},
	}

	foundPkgs := make(map[string]bool)
	for _, stmt := range stmts {
		row, table := parseInsertColumnsAndValues0019(t, stmt)
		if table != "ActionPackage" {
			continue
		}
		pkgKey := unquoteSQLString0019(t, row["packageKey"])
		spec, ok := expectedPkgs[pkgKey]
		require.True(t, ok, "unexpected packageKey %q", pkgKey)
		foundPkgs[pkgKey] = true

		require.Equal(t, "true", strings.ToLower(row["isActive"]), "package %s must be active", pkgKey)
		require.Equal(t, "true", strings.ToLower(row["isSystemPackage"]), "package %s must be system package", pkgKey)

		var testCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["testConfig"])), &testCfg))
		require.Equal(t, spec.endpoint, testCfg["endpoint"], "package %s testConfig.endpoint mismatch", pkgKey)
		require.Equal(t, spec.method, testCfg["method"], "package %s testConfig.method mismatch", pkgKey)
		headers, ok := testCfg["headers"].(map[string]any)
		require.True(t, ok, "package %s testConfig.headers must be an object", pkgKey)
		require.NotEmpty(t, headers["Authorization"], "package %s testConfig must include Authorization header", pkgKey)
		if pkgKey == "gong-package" {
			require.Equal(t, "019e0019-0000-7000-8000-000000000002", unquoteSQLString0019(t, row["id"]), "gong-package ID must match gongPackageID in integration_service.go")
			require.Equal(t, "{api_key}", headers["Authorization"], "gong-package testConfig.headers.Authorization must be {api_key} (storedAPIKey prepends Basic)")
		}

		var authCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["authConfig"])), &authCfg))
		require.Equal(t, spec.authType, authCfg["type"], "package %s authConfig.type mismatch", pkgKey)
		fields, ok := authCfg["fields"].([]any)
		require.True(t, ok && len(fields) > 0, "package %s authConfig.fields must be non-empty", pkgKey)

		if pkgKey == "slack-package" {
			oauth2Meta, ok := authCfg["oauth2"].(map[string]any)
			require.True(t, ok, "slack-package authConfig must include Cloud oauth2 metadata")
			require.NotEmpty(t, oauth2Meta["endpoints"])
			require.NotEmpty(t, oauth2Meta["scopes"])
		}
	}

	for pkgKey := range expectedPkgs {
		require.True(t, foundPkgs[pkgKey], "missing expected ActionPackage %q", pkgKey)
	}
}

func TestMigration0019_ActionsSchemasAndGongInvariants(t *testing.T) {
	raw := loadMigration0019(t)
	stmts := splitSQLStatements0019(stripSQLComments(raw))

	pkgIDToKey := make(map[string]string)
	for _, stmt := range stmts {
		row, table := parseInsertColumnsAndValues0019(t, stmt)
		if table == "ActionPackage" {
			pkgIDToKey[unquoteSQLString0019(t, row["id"])] = unquoteSQLString0019(t, row["packageKey"])
		}
	}

	expectedActions := map[string]struct {
		pkgKey string
		method string
		url    string
	}{
		"attio-assert-record": {
			pkgKey: "attio-package",
			method: "PUT",
			url:    "https://api.attio.com/v2/objects/{{object}}/records?matching_attribute={{matching_attribute}}",
		},
		"attio-get-record": {
			pkgKey: "attio-package",
			method: "GET",
			url:    "https://api.attio.com/v2/objects/{{object}}/records/{{record_id}}",
		},
		"attio-query-records": {
			pkgKey: "attio-package",
			method: "POST",
			url:    "https://api.attio.com/v2/objects/{{object}}/records/query",
		},
		"attio-add-list-entry": {
			pkgKey: "attio-package",
			method: "POST",
			url:    "https://api.attio.com/v2/lists/{{list}}/entries",
		},
		"attio-create-note": {
			pkgKey: "attio-package",
			method: "POST",
			url:    "https://api.attio.com/v2/notes",
		},
		"gong-list-calls": {
			pkgKey: "gong-package",
			method: "GET",
			url:    "https://api.gong.io/v2/calls",
		},
		"gong-get-calls-extensive": {
			pkgKey: "gong-package",
			method: "POST",
			url:    "https://api.gong.io/v2/calls/extensive",
		},
		"gong-get-call-transcript": {
			pkgKey: "gong-package",
			method: "POST",
			url:    "https://api.gong.io/v2/calls/transcript",
		},
		"slack-send-channel-message": {
			pkgKey: "slack-package",
			method: "POST",
			url:    "https://slack.com/api/chat.postMessage",
		},
		"slack-reply-in-thread": {
			pkgKey: "slack-package",
			method: "POST",
			url:    "https://slack.com/api/chat.postMessage",
		},
		"slack-lookup-user-by-email": {
			pkgKey: "slack-package",
			method: "GET",
			url:    "https://slack.com/api/users.lookupByEmail",
		},
		"slack-list-channels": {
			pkgKey: "slack-package",
			method: "GET",
			url:    "https://slack.com/api/conversations.list",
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

		// Verify packageId maps to expected packageKey.
		pkgID := unquoteSQLString0019(t, row["packageId"])
		require.Equal(t, spec.pkgKey, pkgIDToKey[pkgID], "action %s packageId does not match %s", actionKey, spec.pkgKey)

		// Validate actionConfig.
		var actionCfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["actionConfig"])), &actionCfg))
		require.Equal(t, spec.url, actionCfg["url"], "action %s url mismatch", actionKey)
		require.Equal(t, spec.method, actionCfg["method"], "action %s method mismatch", actionKey)

		retryCfg, ok := actionCfg["retryConfig"].(map[string]any)
		require.True(t, ok, "action %s missing retryConfig", actionKey)
		require.Equal(t, float64(3), retryCfg["maxRetries"], "action %s retryConfig.maxRetries must be 3", actionKey)
		require.Equal(t, "exponential", retryCfg["retryBackoff"], "action %s retryConfig.retryBackoff must be exponential", actionKey)
		codes, ok := retryCfg["retryableStatusCodes"].([]any)
		require.True(t, ok && len(codes) >= 5, "action %s retryConfig.retryableStatusCodes incomplete", actionKey)

		rateCfg, ok := actionCfg["rateLimitConfig"].(map[string]any)
		require.True(t, ok, "action %s missing rateLimitConfig", actionKey)
		require.Greater(t, rateCfg["requestsPerSecond"].(float64), float64(0))

		if actionKey == "slack-reply-in-thread" {
			body, ok := actionCfg["body"].(map[string]any)
			require.True(t, ok, "slack-reply-in-thread must have body")
			require.Equal(t, "{{thread_ts}}", body["thread_ts"], "slack-reply-in-thread body must include thread_ts")
		}

		// Validate inputParameterSchema.
		var inputs []map[string]any
		require.NoError(t, json.Unmarshal([]byte(unquoteSQLString0019(t, row["inputParameterSchema"])), &inputs))
		require.NotEmpty(t, inputs, "action %s inputParameterSchema must not be empty", actionKey)
		for _, p := range inputs {
			require.NotEmpty(t, p["name"], "action %s input param missing name", actionKey)
			require.NotEmpty(t, p["type"], "action %s input param missing type", actionKey)
			require.NotEmpty(t, p["displayName"], "action %s input param missing displayName", actionKey)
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

		// Validate Gong-specific invariants: 3 req/s rate limit, string-typed call IDs, and no duplicate Basic prefix.
		if spec.pkgKey == "gong-package" {
			require.Equal(t, float64(3), rateCfg["requestsPerSecond"], "Gong action %s must have 3 req/s rate limit", actionKey)
			actionHeaders, ok := actionCfg["headers"].(map[string]any)
			require.True(t, ok, "Gong action %s must have headers", actionKey)
			require.Equal(t, "{{api_key}}", actionHeaders["Authorization"], "Gong action %s Authorization header must be {{api_key}} (storedAPIKey prepends Basic)", actionKey)

			foundCallIDOutput := false
			for _, p := range outputs {
				name, _ := p["name"].(string)
				if strings.Contains(strings.ToLower(name), "call_id") || strings.Contains(strings.ToLower(name), "callid") {
					foundCallIDOutput = true
					require.Equal(t, "string", p["type"], "Gong action %s output %s must be typed as string to avoid 20-digit float precision loss", actionKey, name)
				}
			}
			require.True(t, foundCallIDOutput, "Gong action %s must expose a string-typed call_id output", actionKey)

			for _, p := range inputs {
				name, _ := p["name"].(string)
				if strings.Contains(strings.ToLower(name), "call_id") || strings.Contains(strings.ToLower(name), "callid") {
					require.Equal(t, "string", p["type"], "Gong action %s input %s must be typed as string to avoid 20-digit float precision loss", actionKey, name)
				}
			}
		}
	}

	for actionKey := range expectedActions {
		require.True(t, foundActions[actionKey], "missing expected ActionRegistry row %q", actionKey)
	}
}
