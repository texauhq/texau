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

func loadMigration0018(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		candidate := filepath.Join(dir, "db", "migrations", "0018_ws3_lemlist_and_seed_hygiene.sql")
		if data, readErr := os.ReadFile(candidate); readErr == nil {
			return string(data)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("db/migrations/0018_ws3_lemlist_and_seed_hygiene.sql not found above test working directory")
		}
		dir = parent
	}
}

func stripSQLComments(sql string) string {
	lines := strings.Split(sql, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		cleaned = append(cleaned, line)
	}
	return strings.Join(cleaned, "\n")
}

func extractJSONBLiterals(sql string) []string {
	re := regexp.MustCompile(`'((?:[^']|'')*)'::jsonb`)
	matches := re.FindAllStringSubmatch(sql, -1)
	literals := make([]string, 0, len(matches))
	for _, m := range matches {
		literals = append(literals, strings.ReplaceAll(m[1], "''", "'"))
	}
	return literals
}

func TestMigration0018_StructureAndIdempotency(t *testing.T) {
	raw := loadMigration0018(t)
	require.NotEmpty(t, strings.TrimSpace(raw))

	// Ensure the Lemlist misspelled key typo does not appear anywhere in the migration.
	require.NotContains(t, raw, `"endpoin"`, "migration must not contain the misspelled endpoin key")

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

	// Split into statements and verify every statement is an idempotent UPDATE with WHERE guard.
	parts := strings.Split(body, ";")
	stmtCount := 0
	for _, part := range parts {
		stmt := strings.TrimSpace(part)
		if stmt == "" {
			continue
		}
		stmtCount++
		upper := strings.ToUpper(stmt)
		require.True(t, strings.HasPrefix(upper, "UPDATE "), "expected UPDATE statement, got: %s", stmt)
		require.Contains(t, upper, "WHERE ", "UPDATE statement must include a WHERE guard for idempotency: %s", stmt)
	}
	require.Equal(t, 6, stmtCount, "expected 6 idempotent UPDATE statements in migration 0018")
}

func TestMigration0018_RequiredTargets(t *testing.T) {
	raw := loadMigration0018(t)

	requiredTokens := []string{
		"'lemlist-package'",
		"https://api.lemlist.com/api/team",
		"'lemlist-get-many-campaigns'",
		"'lemlist-create-lead-in-campaign'",
		"'lemlist-get-lead-by-email-or-id'",
		"'lemlist-update-lead-in-campaign'",
		"'lemlist-delete-or-unsubscribe-lead'",
		"'ApifyPackage'",
		"'CustomFunctionsPackage'",
		"'hey-reach-package'",
		"https://api.heyreach.io/api/public/auth/CheckApiKey",
		"'SmartleadPackage'",
		"'InstantlyPackage'",
		"retryConfig",
	}
	for _, tok := range requiredTokens {
		require.Contains(t, raw, tok, "migration 0018 missing required token %q", tok)
	}

	// Verify the Lemlist ActionRegistry statement sets both isActive and isPublic
	// to true (catalog listing and template validation require both).
	body := stripSQLComments(raw)
	var lemlistActionStmt string
	for _, part := range strings.Split(body, ";") {
		stmt := strings.TrimSpace(part)
		if strings.Contains(stmt, "'lemlist-get-many-campaigns'") {
			lemlistActionStmt = stmt
			break
		}
	}
	require.NotEmpty(t, lemlistActionStmt, "Lemlist ActionRegistry UPDATE statement not found")
	require.Contains(t, lemlistActionStmt, `"isActive" = true`)
	require.Contains(t, lemlistActionStmt, `"isPublic" = true`)
	require.Contains(t, lemlistActionStmt, `"isActive" IS DISTINCT FROM true`)
	require.Contains(t, lemlistActionStmt, `"isPublic" IS DISTINCT FROM true`)
}

func TestMigration0018_JSONBLiteralsValid(t *testing.T) {
	raw := loadMigration0018(t)
	literals := extractJSONBLiterals(raw)
	require.GreaterOrEqual(t, len(literals), 4, "expected at least 4 embedded JSONB literals")

	var foundLemlistTestConfig bool
	var foundHeyReachTestConfig bool
	var foundRetryConfig bool

	for i, lit := range literals {
		require.True(t, json.Valid([]byte(lit)), "JSONB literal #%d is not valid JSON: %s", i, lit)

		var obj map[string]any
		if err := json.Unmarshal([]byte(lit), &obj); err != nil {
			// Array literals such as [429, 500, 502, 503, 504] are valid JSON too.
			continue
		}

		if ep, ok := obj["endpoint"].(string); ok {
			switch ep {
			case "https://api.lemlist.com/api/team":
				foundLemlistTestConfig = true
				require.Equal(t, "GET", obj["method"])
				headers, ok := obj["headers"].(map[string]any)
				require.True(t, ok, "Lemlist testConfig must preserve headers object")
				require.Equal(t, "{api_key}", headers["Authorization"])
				_, hasTypo := obj["endpoin"]
				require.False(t, hasTypo)
			case "https://api.heyreach.io/api/public/auth/CheckApiKey":
				foundHeyReachTestConfig = true
				require.Equal(t, "GET", obj["method"])
				headers, ok := obj["headers"].(map[string]any)
				require.True(t, ok, "HeyReach testConfig must include headers object")
				require.Equal(t, "{api_key}", headers["X-API-KEY"])
			}
		}

		if codes, ok := obj["retryableStatusCodes"].([]any); ok {
			foundRetryConfig = true
			require.Equal(t, float64(3), obj["maxRetries"])
			require.Equal(t, "exponential", obj["retryBackoff"])
			require.Equal(t, true, obj["retryOnNetworkError"])
			require.NotEmpty(t, obj["retryableErrors"])

			codeSet := make(map[int]bool, len(codes))
			for _, c := range codes {
				codeSet[int(c.(float64))] = true
			}
			for _, expected := range []int{429, 500, 502, 503, 504} {
				require.True(t, codeSet[expected], "retryConfig missing status code %d", expected)
			}
		}
	}

	require.True(t, foundLemlistTestConfig, "Lemlist testConfig JSONB literal not found")
	require.True(t, foundHeyReachTestConfig, "HeyReach testConfig JSONB literal not found")
	require.True(t, foundRetryConfig, "canonical retryConfig JSONB literal not found")
}

func TestMigration0018_RetryConfigNonDestructiveAndNullSafe(t *testing.T) {
	raw := loadMigration0018(t)
	body := stripSQLComments(raw)

	var retryStmt string
	for _, part := range strings.Split(body, ";") {
		stmt := strings.TrimSpace(part)
		if strings.Contains(stmt, "'{retryConfig}'") {
			retryStmt = stmt
			break
		}
	}
	require.NotEmpty(t, retryStmt, "Statement 6 retryConfig UPDATE not found")
	require.Contains(t, retryStmt, `|| COALESCE(ar."actionConfig"->'retryConfig', '{}'::jsonb)`,
		"Statement 6 must merge existing retryConfig keys non-destructively instead of clobbering")
	require.Contains(t, retryStmt, `ar."actionConfig" IS NOT NULL`,
		"Statement 6 must guard against NULL actionConfig to prevent updatedAt churn")
}
