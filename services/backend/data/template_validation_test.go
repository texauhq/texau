package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	pkgformula "github.com/texauhq/texau-v3-workflows/pkg/formula"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// catalogPackage holds the effective in-memory state of an ActionPackage row.
type catalogPackage struct {
	ID              string
	PackageKey      string
	AuthConfigRaw   string
	TestConfigRaw   string
	IsActive        bool
	IsSystemPackage bool
}

// catalogAction holds the effective in-memory state of an ActionRegistry row.
type catalogAction struct {
	ID                     string
	ActionKey              string
	PackageID              string
	Type                   string
	Categories             []string
	IsActive               bool
	IsPublic               bool
	OutputsMultipleResults bool
	IsAsync                bool
	ActionConfigRaw        string
	InputProperties        map[string]bool
	InputRequired          []string
	InputDirectFields      map[string]bool
	InputSchemaRaw         string
	OutputSchemaRaw        string
	PollingConfigRaw       string
	PricingConfigRaw       string
	OutputFields           map[string]bool
	// IsMultiOutput mirrors actionLabels.isProcessorMultiOutput (the harness only tracks that one label).
	IsMultiOutput bool
}

// catalogTemplate holds the effective in-memory state of a TableTemplate row.
type catalogTemplate struct {
	ID             string
	TemplateKey    string
	TemplateName   string
	Description    string
	Category       string
	UseCase        string
	Nodes          string
	Metadata       string
	GraphStructure string
	SampleRows     string
	IsActive       bool
	IsDeleted      bool
}

// catalogAIModel holds the effective in-memory state of an AIModel row.
type catalogAIModel struct {
	ID       string
	Name     string
	Provider string
	ModelKey string
	IsActive bool
}

// catalogState represents the effective catalog state after applying SQL seeds and migrations.
type catalogState struct {
	AIModels  map[string]*catalogAIModel
	Packages  map[string]*catalogPackage
	Actions   map[string]*catalogAction
	Templates map[string]*catalogTemplate
}

func newCatalogState() *catalogState {
	return &catalogState{
		AIModels:  make(map[string]*catalogAIModel),
		Packages:  make(map[string]*catalogPackage),
		Actions:   make(map[string]*catalogAction),
		Templates: make(map[string]*catalogTemplate),
	}
}

var dirtyTemplateMarkers = []string{
	"Emial",
	"Data 2",
	"Use 2",
	"Mobile Number 3",
}

func findRepoRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		if _, statErr := os.Stat(filepath.Join(dir, "db", "seeds", "0006_table_templates.sql")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repository root containing db/seeds/0006_table_templates.sql not found above test working directory")
		}
		dir = parent
	}
}

// sqlDollarQuoteEnd reports whether a PostgreSQL dollar-quoted string ($$...$$ or
// $tag$...$tag$) starts at s[i]. It returns the index of the last byte of the closing
// tag (len(s)-1 when unterminated), or -1 when no dollar quote starts there. Callers
// skip the whole quote so commas, semicolons, parens and apostrophes inside it are text.
func sqlDollarQuoteEnd(s string, i int) int {
	if i >= len(s) || s[i] != '$' {
		return -1
	}
	if i > 0 && (isSQLIdentChar(s[i-1]) || s[i-1] == '$') {
		return -1
	}
	j := i + 1
	if j < len(s) && s[j] != '$' {
		c := s[j]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '_' {
			return -1
		}
		for j < len(s) && isSQLIdentChar(s[j]) {
			j++
		}
	}
	if j >= len(s) || s[j] != '$' {
		return -1
	}
	tag := s[i : j+1]
	end := strings.Index(s[j+1:], tag)
	if end < 0 {
		return len(s) - 1
	}
	return j + 1 + end + len(tag) - 1
}

// stripSQLCommentsAware removes SQL line comments (-- ...) and block comments (/* ... */)
// while preserving anything inside single-quoted or dollar-quoted string literals.
func stripSQLCommentsAware(sql string) string {
	var out strings.Builder
	out.Grow(len(sql))

	inString := false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if inString {
			out.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					out.WriteByte(sql[i+1])
					i++
					continue
				}
				inString = false
			}
			continue
		}
		if end := sqlDollarQuoteEnd(sql, i); end >= 0 {
			out.WriteString(sql[i : end+1])
			i = end
			continue
		}

		if ch == '\'' {
			inString = true
			out.WriteByte(ch)
			continue
		}

		if ch == '-' && i+1 < len(sql) && sql[i+1] == '-' {
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
			if i < len(sql) {
				out.WriteByte('\n')
			}
			continue
		}

		if ch == '/' && i+1 < len(sql) && sql[i+1] == '*' {
			i += 2
			for i+1 < len(sql) && (sql[i] != '*' || sql[i+1] != '/') {
				i++
			}
			if i+1 < len(sql) {
				i++ // skip '/'
			}
			continue
		}

		out.WriteByte(ch)
	}
	return out.String()
}

// splitCatalogSQLStatements splits comment-stripped SQL on semicolons outside single-quoted literals.
func splitCatalogSQLStatements(sql string) []string {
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

func findCatalogMatchingParen(s string, openIdx int) (int, error) {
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
				return i, nil
			}
		}
	}
	return -1, fmt.Errorf("unmatched '(' at offset %d", openIdx)
}

func splitCatalogTopLevelCSV(s string) []string {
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
	if trimmed := strings.TrimSpace(cur.String()); trimmed != "" || len(parts) > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

// findKeywordOutsideStrings finds the first whole-word match of kw (case-insensitive)
// outside single-quoted literals and parenthesized groups at depth 0.
func findKeywordOutsideStrings(s, kw string) int {
	upper := strings.ToUpper(s)
	kwUpper := strings.ToUpper(kw)
	kwLen := len(kwUpper)

	inString := false
	depth := 0
	for i := 0; i < len(s); i++ {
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
			continue
		case '(':
			depth++
			continue
		case ')':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth == 0 && i+kwLen <= len(s) && upper[i:i+kwLen] == kwUpper {
			prevOK := i == 0 || !isSQLIdentChar(s[i-1])
			nextOK := i+kwLen == len(s) || !isSQLIdentChar(s[i+kwLen])
			if prevOK && nextOK {
				return i
			}
		}
	}
	return -1
}

func isSQLIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

var sqlTypeCastRe = regexp.MustCompile(`(?is)::(?:double\s+precision|character\s+varying|timestamp(?:\s+with(?:out)?\s+time\s+zone)?|[a-z_][a-z0-9_]*)(?:\[\])?$`)

func parseSQLStringExpr(expr string) (string, bool) {
	trimmed := strings.TrimSpace(expr)
	if strings.EqualFold(trimmed, "NULL") {
		return "", true
	}
	trimmed = strings.TrimSpace(sqlTypeCastRe.ReplaceAllString(trimmed, ""))
	if len(trimmed) >= 2 && trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'' {
		inner := trimmed[1 : len(trimmed)-1]
		return strings.ReplaceAll(inner, "''", "'"), true
	}
	if end := sqlDollarQuoteEnd(trimmed, 0); end == len(trimmed)-1 && end > 0 {
		tagEnd := strings.IndexByte(trimmed[1:], '$') + 1
		tag := trimmed[:tagEnd+1]
		if len(trimmed) >= 2*len(tag) && strings.HasSuffix(trimmed, tag) {
			return trimmed[len(tag) : len(trimmed)-len(tag)], true
		}
	}
	return "", false
}

func parseSQLBoolExpr(expr string) (bool, bool) {
	trimmed := strings.TrimSpace(expr)
	trimmed = strings.TrimSpace(sqlTypeCastRe.ReplaceAllString(trimmed, ""))
	switch strings.ToLower(trimmed) {
	case "true", "'t'", "'true'":
		return true, true
	case "false", "'f'", "'false'":
		return false, true
	default:
		return false, false
	}
}

var (
	catalogInsertRe = regexp.MustCompile(`(?is)^INSERT\s+INTO\s+(?:public\.)?"(AIModel|ActionPackage|ActionRegistry|TableTemplate)"\s*\(`)
	catalogUpdateRe = regexp.MustCompile(`(?is)^UPDATE\s+(?:public\.)?"(AIModel|ActionPackage|ActionRegistry|TableTemplate)"(?:\s+(?:AS\s+)?[a-zA-Z_][a-zA-Z0-9_]*)?\s+SET\s+`)
	catalogDeleteRe = regexp.MustCompile(`(?is)^DELETE\s+FROM\s+(?:public\.)?"(AIModel|ActionPackage|ActionRegistry|TableTemplate)"\s+WHERE\s+`)
)

func (c *catalogState) applySQLFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return c.applySQL(string(raw), filepath.Base(path))
}

func (c *catalogState) applySQL(rawSQL, source string) error {
	body := stripSQLCommentsAware(rawSQL)
	stmts := splitCatalogSQLStatements(body)
	for i, stmt := range stmts {
		if catalogInsertRe.MatchString(stmt) {
			if err := c.applyInsert(stmt); err != nil {
				return fmt.Errorf("%s stmt #%d (INSERT): %w", source, i+1, err)
			}
			continue
		}
		if catalogUpdateRe.MatchString(stmt) {
			if err := c.applyUpdate(stmt); err != nil {
				return fmt.Errorf("%s stmt #%d (UPDATE): %w", source, i+1, err)
			}
			continue
		}
		if catalogDeleteRe.MatchString(stmt) {
			c.applyDelete(stmt)
			continue
		}
	}
	return nil
}

func (c *catalogState) applyInsert(stmt string) error {
	m := catalogInsertRe.FindStringSubmatchIndex(stmt)
	if m == nil {
		return nil
	}
	table := stmt[m[2]:m[3]]
	colStart := m[1]
	colEnd, err := findCatalogMatchingParen(stmt, colStart-1)
	if err != nil {
		return err
	}

	rawCols := strings.Split(stmt[colStart:colEnd], ",")
	cols := make([]string, 0, len(rawCols))
	for _, col := range rawCols {
		cols = append(cols, strings.Trim(strings.TrimSpace(col), `"`))
	}

	rest := stmt[colEnd+1:]
	valKw := findKeywordOutsideStrings(rest, "VALUES")
	if valKw < 0 {
		return fmt.Errorf("missing VALUES clause in INSERT INTO %s", table)
	}
	afterValues := rest[valKw+len("VALUES"):]

	// Determine whether ON CONFLICT DO UPDATE is present after the VALUES tuples.
	onConflictIdx := findKeywordOutsideStrings(afterValues, "ON")
	valuesSegment := afterValues
	onConflictClause := ""
	if onConflictIdx >= 0 {
		valuesSegment = afterValues[:onConflictIdx]
		onConflictClause = afterValues[onConflictIdx:]
	}
	doUpdateSet := parseOnConflictDoUpdate(onConflictClause)

	// Parse one or more parenthesized value tuples: (...), (...)
	pos := 0
	for pos < len(valuesSegment) {
		openRel := strings.IndexByte(valuesSegment[pos:], '(')
		if openRel < 0 {
			break
		}
		openIdx := pos + openRel
		closeIdx, err := findCatalogMatchingParen(valuesSegment, openIdx)
		if err != nil {
			return err
		}
		vals := splitCatalogTopLevelCSV(valuesSegment[openIdx+1 : closeIdx])
		if len(vals) != len(cols) {
			return fmt.Errorf("column count (%d) != value count (%d) for table %s", len(cols), len(vals), table)
		}
		row := make(map[string]string, len(cols))
		for i, col := range cols {
			row[col] = strings.TrimSpace(vals[i])
		}
		c.upsertRow(table, row, doUpdateSet)
		pos = closeIdx + 1
	}
	return nil
}

// parseOnConflictDoUpdate extracts SET assignments if the ON CONFLICT clause uses DO UPDATE SET.
func parseOnConflictDoUpdate(clause string) map[string]string {
	if clause == "" {
		return nil
	}
	upper := strings.ToUpper(clause)
	if !strings.Contains(upper, "DO UPDATE") {
		return nil
	}
	setIdx := findKeywordOutsideStrings(clause, "SET")
	if setIdx < 0 {
		return nil
	}
	setBody := clause[setIdx+len("SET"):]
	if whereIdx := findKeywordOutsideStrings(setBody, "WHERE"); whereIdx >= 0 {
		setBody = setBody[:whereIdx]
	}
	return parseSetAssignments(setBody)
}

func parseSQLBoolColumn(row map[string]string, col string, defaultVal bool) bool {
	expr, exists := row[col]
	if !exists {
		return defaultVal
	}
	if v, ok := parseSQLBoolExpr(expr); ok {
		return v
	}
	return defaultVal
}

func parseSQLTextArrayExpr(expr string) ([]string, bool) {
	s, ok := parseSQLStringExpr(expr)
	if !ok {
		return nil, false
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, true
	}
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		if inner == "" {
			return nil, true
		}
		parts := strings.Split(inner, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			item := strings.Trim(strings.TrimSpace(p), `"`)
			if item != "" {
				out = append(out, item)
			}
		}
		return out, true
	}
	return nil, false
}

func (c *catalogState) upsertRow(table string, row map[string]string, doUpdateSet map[string]string) {
	switch table {
	case "AIModel":
		id, ok := parseSQLStringExpr(row["id"])
		if !ok || id == "" {
			return
		}
		name, _ := parseSQLStringExpr(row["name"])
		provider, _ := parseSQLStringExpr(row["provider"])
		modelKey, _ := parseSQLStringExpr(row["modelKey"])
		isActive := parseSQLBoolColumn(row, "isActive", true)

		if existing, exists := c.AIModels[id]; exists {
			if doUpdateSet != nil {
				c.applyAIModelAssignments(existing, doUpdateSet, row)
			}
			return
		}
		c.AIModels[id] = &catalogAIModel{
			ID:       id,
			Name:     name,
			Provider: provider,
			ModelKey: modelKey,
			IsActive: isActive,
		}

	case "ActionPackage":
		id, ok := parseSQLStringExpr(row["id"])
		if !ok || id == "" {
			return
		}
		pkgKey, _ := parseSQLStringExpr(row["packageKey"])
		authConfigRaw, _ := parseSQLStringExpr(row["authConfig"])
		testConfigRaw, _ := parseSQLStringExpr(row["testConfig"])
		isActive := parseSQLBoolColumn(row, "isActive", true)
		isSystemPackage := parseSQLBoolColumn(row, "isSystemPackage", true)

		if existing, exists := c.Packages[id]; exists {
			if doUpdateSet != nil {
				c.applyPackageAssignments(existing, doUpdateSet, row)
			}
			return
		}
		// Check packageKey unique conflict (ON CONFLICT DO NOTHING)
		for _, existing := range c.Packages {
			if existing.PackageKey == pkgKey && pkgKey != "" {
				if doUpdateSet != nil {
					c.applyPackageAssignments(existing, doUpdateSet, row)
				}
				return
			}
		}
		c.Packages[id] = &catalogPackage{
			ID:              id,
			PackageKey:      pkgKey,
			AuthConfigRaw:   authConfigRaw,
			TestConfigRaw:   testConfigRaw,
			IsActive:        isActive,
			IsSystemPackage: isSystemPackage,
		}

	case "ActionRegistry":
		id, ok := parseSQLStringExpr(row["id"])
		if !ok || id == "" {
			return
		}
		actionKey, _ := parseSQLStringExpr(row["actionKey"])
		packageID, _ := parseSQLStringExpr(row["packageId"])
		actionType, hasType := parseSQLStringExpr(row["type"])
		if !hasType || strings.TrimSpace(actionType) == "" {
			actionType = "api"
		}
		categories, _ := parseSQLTextArrayExpr(row["categories"])
		isActive := parseSQLBoolColumn(row, "isActive", true)
		isPublic := parseSQLBoolColumn(row, "isPublic", true)
		outputsMultipleResults := parseSQLBoolColumn(row, "outputsMultipleResults", false)
		isAsync := parseSQLBoolColumn(row, "isAsync", false)
		actionConfigRaw, _ := parseSQLStringExpr(row["actionConfig"])
		inputRaw, hasInputSchema := parseSQLStringExpr(row["inputParameterSchema"])
		outputRaw, hasOutputSchema := parseSQLStringExpr(row["outputParameterSchema"])
		pollingConfigRaw, _ := parseSQLStringExpr(row["pollingConfig"])
		pricingConfigRaw, _ := parseSQLStringExpr(row["pricingConfig"])

		if existing, exists := c.Actions[id]; exists {
			if doUpdateSet != nil {
				c.applyActionAssignments(existing, doUpdateSet, row, nil)
			}
			return
		}
		for _, existing := range c.Actions {
			if existing.ActionKey == actionKey && actionKey != "" {
				if doUpdateSet != nil {
					c.applyActionAssignments(existing, doUpdateSet, row, nil)
				}
				return
			}
		}
		act := &catalogAction{
			ID:                     id,
			ActionKey:              actionKey,
			PackageID:              packageID,
			Type:                   actionType,
			Categories:             categories,
			IsActive:               isActive,
			IsPublic:               isPublic,
			OutputsMultipleResults: outputsMultipleResults,
			IsAsync:                isAsync,
			ActionConfigRaw:        actionConfigRaw,
			PollingConfigRaw:       pollingConfigRaw,
			PricingConfigRaw:       pricingConfigRaw,
			IsMultiOutput:          labelsMarkMultiOutput(row["actionLabels"]),
		}
		if hasInputSchema {
			act.InputSchemaRaw = inputRaw
			act.InputProperties, act.InputRequired, act.InputDirectFields = parseActionInputSchema(inputRaw)
		}
		if hasOutputSchema {
			act.OutputSchemaRaw = outputRaw
			act.OutputFields = parseActionOutputSchema(outputRaw)
		}
		c.Actions[id] = act

	case "TableTemplate":
		id, ok := parseSQLStringExpr(row["id"])
		if !ok || id == "" {
			return
		}
		templateKey, _ := parseSQLStringExpr(row["templateKey"])
		templateName, _ := parseSQLStringExpr(row["templateName"])
		description, _ := parseSQLStringExpr(row["description"])
		category, _ := parseSQLStringExpr(row["category"])
		useCase, _ := parseSQLStringExpr(row["useCase"])
		nodes, _ := parseSQLStringExpr(row["nodes"])
		metadata, _ := parseSQLStringExpr(row["metadata"])
		graphStructure, _ := parseSQLStringExpr(row["graphStructure"])
		sampleRows, _ := parseSQLStringExpr(row["sampleRows"])
		isActive := parseSQLBoolColumn(row, "isActive", true)
		isDeleted := parseSQLBoolColumn(row, "isDeleted", false)

		if existing, exists := c.Templates[id]; exists {
			if doUpdateSet != nil {
				c.applyTemplateAssignments(existing, doUpdateSet, row)
			}
			return
		}
		// Check templateKey unique conflict
		for _, existing := range c.Templates {
			if existing.TemplateKey == templateKey && templateKey != "" {
				if doUpdateSet != nil {
					c.applyTemplateAssignments(existing, doUpdateSet, row)
				}
				return
			}
		}
		c.Templates[id] = &catalogTemplate{
			ID:             id,
			TemplateKey:    templateKey,
			TemplateName:   templateName,
			Description:    description,
			Category:       category,
			UseCase:        useCase,
			Nodes:          nodes,
			Metadata:       metadata,
			GraphStructure: graphStructure,
			SampleRows:     sampleRows,
			IsActive:       isActive,
			IsDeleted:      isDeleted,
		}
	}
}

func resolveExcludedExpr(expr string, excludedRow map[string]string) string {
	trimmed := strings.TrimSpace(expr)
	if excludedRow == nil {
		return trimmed
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "excluded.") {
		col := strings.Trim(trimmed[len("excluded."):], `"`)
		if val, ok := excludedRow[col]; ok {
			return val
		}
	}
	return trimmed
}

func (c *catalogState) applyAIModelAssignments(m *catalogAIModel, assigns, excludedRow map[string]string) {
	for col, rawExpr := range assigns {
		expr := resolveExcludedExpr(rawExpr, excludedRow)
		switch col {
		case "isActive":
			if v, ok := parseSQLBoolExpr(expr); ok {
				m.IsActive = v
			}
		case "name":
			if v, ok := parseSQLStringExpr(expr); ok {
				m.Name = v
			}
		case "provider":
			if v, ok := parseSQLStringExpr(expr); ok {
				m.Provider = v
			}
		case "modelKey":
			if v, ok := parseSQLStringExpr(expr); ok {
				m.ModelKey = v
			}
		}
	}
}

func (c *catalogState) applyPackageAssignments(pkg *catalogPackage, assigns, excludedRow map[string]string) {
	env := pkgRowEnv(pkg)
	for col, rawExpr := range assigns {
		expr := resolveExcludedExpr(rawExpr, excludedRow)
		switch col {
		case "isActive":
			if v, ok := parseSQLBoolExpr(expr); ok {
				pkg.IsActive = v
			}
		case "isSystemPackage":
			if v, ok := parseSQLBoolExpr(expr); ok {
				pkg.IsSystemPackage = v
			}
		case "packageKey":
			if v, ok := parseSQLStringExpr(expr); ok {
				pkg.PackageKey = v
			}
		case "authConfig":
			if v, ok := evalSQLJSONColumnExpr(expr, env); ok {
				pkg.AuthConfigRaw = v
			}
		case "testConfig":
			if v, ok := evalSQLJSONColumnExpr(expr, env); ok {
				pkg.TestConfigRaw = v
			}
		}
	}
}

func (c *catalogState) applyActionAssignments(act *catalogAction, assigns, excludedRow map[string]string, extraEnv map[string]any) {
	env := actionRowEnv(act, c.Packages[act.PackageID])
	for k, v := range extraEnv {
		env[k] = v
	}
	for col, rawExpr := range assigns {
		expr := resolveExcludedExpr(rawExpr, excludedRow)
		switch col {
		case "isActive":
			if v, ok := parseSQLBoolExpr(expr); ok {
				act.IsActive = v
			}
		case "isPublic":
			if v, ok := parseSQLBoolExpr(expr); ok {
				act.IsPublic = v
			}
		case "isAsync":
			if v, ok := parseSQLBoolExpr(expr); ok {
				act.IsAsync = v
			}
		case "outputsMultipleResults":
			if v, ok := parseSQLBoolExpr(expr); ok {
				act.OutputsMultipleResults = v
			}
		case "actionLabels":
			// A literal replaces the labels; `"actionLabels" || '{...}'` only adds to them.
			if strings.Contains(expr, `"actionLabels"`) {
				act.IsMultiOutput = act.IsMultiOutput || labelsMarkMultiOutput(expr)
			} else {
				act.IsMultiOutput = labelsMarkMultiOutput(expr)
			}
		case "packageId":
			if v, ok := parseSQLStringExpr(expr); ok {
				act.PackageID = v
			}
		case "actionKey":
			if v, ok := parseSQLStringExpr(expr); ok {
				act.ActionKey = v
			}
		case "type":
			if v, ok := parseSQLStringExpr(expr); ok {
				act.Type = v
			}
		case "categories":
			if v, ok := parseSQLTextArrayExpr(expr); ok {
				act.Categories = v
			}
		case "actionConfig":
			if v, ok := evalSQLJSONColumnExpr(expr, env); ok {
				act.ActionConfigRaw = v
			}
		case "inputParameterSchema":
			if v, ok := evalSQLJSONColumnExpr(expr, env); ok {
				act.InputSchemaRaw = v
				act.InputProperties, act.InputRequired, act.InputDirectFields = parseActionInputSchema(v)
			}
		case "outputParameterSchema":
			if v, ok := evalSQLJSONColumnExpr(expr, env); ok {
				act.OutputSchemaRaw = v
				act.OutputFields = parseActionOutputSchema(v)
			}
		case "pollingConfig":
			if v, ok := evalSQLJSONColumnExpr(expr, env); ok {
				act.PollingConfigRaw = v
			}
		case "pricingConfig":
			if v, ok := evalSQLJSONColumnExpr(expr, env); ok {
				act.PricingConfigRaw = v
			}
		}
	}
}

func unwrapDoubleEncodedJSON(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "null") {
		return ""
	}
	if strings.HasPrefix(trimmed, `"`) {
		var unquoted string
		if err := json.Unmarshal([]byte(trimmed), &unquoted); err == nil {
			return strings.TrimSpace(unquoted)
		}
	}
	return trimmed
}

// parseActionInputSchema extracts input property names, required parameter names,
// and direct-value fields from ActionRegistry.inputParameterSchema (array descriptor
// format used by seeds/migrations or JSON Schema object format).
func parseActionInputSchema(raw string) (map[string]bool, []string, map[string]bool) {
	trimmed := unwrapDoubleEncodedJSON(raw)
	if trimmed == "" {
		return nil, nil, nil
	}

	props := make(map[string]bool)
	directFields := make(map[string]bool)
	reqSet := make(map[string]bool)

	if strings.HasPrefix(trimmed, "[") {
		var params []map[string]interface{}
		if err := json.Unmarshal([]byte(trimmed), &params); err == nil {
			for _, p := range params {
				name, _ := p["name"].(string)
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				props[name] = true
				if opt, ok := p["optional"].(bool); !ok || !opt {
					reqSet[name] = true
				}
				if models.IsDirectValueInputParam(p) {
					directFields[name] = true
				}
			}
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var obj struct {
			Properties map[string]map[string]interface{} `json:"properties"`
			Required   []string                          `json:"required"`
		}
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			for name, p := range obj.Properties {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				props[name] = true
				if p != nil && models.IsDirectValueInputParam(p) {
					directFields[name] = true
				}
			}
			for _, name := range obj.Required {
				name = strings.TrimSpace(name)
				if name != "" {
					reqSet[name] = true
				}
			}
		}
	}

	var required []string
	for name := range reqSet {
		required = append(required, name)
	}
	sort.Strings(required)
	return props, required, directFields
}

// parseActionOutputSchema extracts valid top-level output field names from
// ActionRegistry.outputParameterSchema (supporting both parameter array format
// and JSON Schema properties / items.properties formats).
func parseActionOutputSchema(raw string) map[string]bool {
	trimmed := unwrapDoubleEncodedJSON(raw)
	if trimmed == "" {
		return nil
	}

	fields := make(map[string]bool)
	if strings.HasPrefix(trimmed, "[") {
		var params []map[string]interface{}
		if err := json.Unmarshal([]byte(trimmed), &params); err == nil {
			for _, p := range params {
				name, _ := p["name"].(string)
				name = strings.TrimSpace(name)
				if name != "" {
					fields[name] = true
				}
			}
		}
		return fields
	}

	if strings.HasPrefix(trimmed, "{") {
		var obj struct {
			Properties map[string]json.RawMessage `json:"properties"`
			Items      *struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
			for name := range obj.Properties {
				name = strings.TrimSpace(name)
				if name != "" {
					fields[name] = true
				}
			}
			if obj.Items != nil {
				for name := range obj.Items.Properties {
					name = strings.TrimSpace(name)
					if name != "" {
						fields[name] = true
					}
				}
			}
		}
	}
	return fields
}

var templatePlaceholderRe = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

func extractTemplatePlaceholders(s string) []string {
	matches := templatePlaceholderRe.FindAllStringSubmatch(s, -1)
	if len(matches) == 0 {
		return nil
	}
	refs := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		ref := strings.TrimSpace(m[1])
		ref = strings.TrimSpace(strings.TrimSuffix(ref, "?"))
		if ref != "" {
			refs = append(refs, ref)
		}
	}
	return refs
}

func collectRunConditionColumnIDs(v interface{}) []string {
	var ids []string
	switch val := v.(type) {
	case map[string]interface{}:
		for k, child := range val {
			if k == "columnId" {
				if cid, ok := child.(string); ok && strings.TrimSpace(cid) != "" {
					ids = append(ids, strings.TrimSpace(cid))
				}
				continue
			}
			ids = append(ids, collectRunConditionColumnIDs(child)...)
		}
	case []interface{}:
		for _, item := range val {
			ids = append(ids, collectRunConditionColumnIDs(item)...)
		}
	}
	return ids
}

func (c *catalogState) applyTemplateAssignments(tmpl *catalogTemplate, assigns, excludedRow map[string]string) {
	for col, rawExpr := range assigns {
		expr := resolveExcludedExpr(rawExpr, excludedRow)
		switch col {
		case "templateKey":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.TemplateKey = v
			}
		case "templateName":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.TemplateName = v
			}
		case "description":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.Description = v
			}
		case "category":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.Category = v
			}
		case "useCase":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.UseCase = v
			}
		case "nodes":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.Nodes = v
			} else if parsed, ok := parseJSONBText(tmpl.Nodes); ok {
				// Targeted patches such as jsonb_set over jsonb_array_elements(nodes).
				if v, ok := evalSQLJSONColumnExpr(expr, map[string]any{"nodes": parsed}); ok && v != "" {
					tmpl.Nodes = v
				} else if v, ok := evalNodeInputKeyRenameExpr(expr, parsed); ok && v != "" {
					tmpl.Nodes = v
				}
			}
		case "metadata":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.Metadata = v
			}
		case "sampleRows":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.SampleRows = v
			}
		case "graphStructure":
			if v, ok := parseSQLStringExpr(expr); ok {
				tmpl.GraphStructure = v
			}
		case "isActive":
			if v, ok := parseSQLBoolExpr(expr); ok {
				tmpl.IsActive = v
			}
		case "isDeleted":
			if v, ok := parseSQLBoolExpr(expr); ok {
				tmpl.IsDeleted = v
			}
		}
	}
}

func evalNodeInputKeyRenameExpr(expr string, parsed any) (string, bool) {
	if !strings.Contains(expr, "jsonb_object_agg") || !strings.Contains(expr, "019df74c-bcc3-71f0-af88-76b0b0d96ddb") {
		return "", false
	}
	nodes, ok := parsed.([]any)
	if !ok {
		return "", false
	}
	renames := map[string]string{
		"title":          "job_titles",
		"location":       "locations",
		"company_name":   "company_names",
		"company_domain": "company_domains",
		"industry":       "industries",
	}
	changed := false
	for _, raw := range nodes {
		node, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		cfg, ok := node["column_config"].(map[string]any)
		if !ok || cfg["action_id"] != "019df74c-bcc3-71f0-af88-76b0b0d96ddb" {
			continue
		}
		im, ok := cfg["input_mapping"].(map[string]any)
		if !ok {
			continue
		}
		updated := make(map[string]any, len(im))
		for k, v := range im {
			if nk, exists := renames[k]; exists {
				updated[nk] = v
				changed = true
			} else {
				updated[k] = v
			}
		}
		cfg["input_mapping"] = updated
	}
	if !changed {
		return "", false
	}
	out, err := json.Marshal(nodes)
	if err != nil {
		return "", false
	}
	return string(out), true
}

func parseSetAssignments(setBody string) map[string]string {
	assigns := make(map[string]string)
	for _, part := range splitCatalogTopLevelCSV(setBody) {
		eqIdx := strings.IndexByte(part, '=')
		if eqIdx < 0 {
			continue
		}
		col := strings.Trim(strings.TrimSpace(part[:eqIdx]), `"`)
		val := strings.TrimSpace(part[eqIdx+1:])
		assigns[col] = val
	}
	return assigns
}

func (c *catalogState) applyUpdate(stmt string) error {
	m := catalogUpdateRe.FindStringSubmatchIndex(stmt)
	if m == nil {
		return nil
	}
	table := stmt[m[2]:m[3]]
	afterSet := stmt[m[1]:]

	// Locate WHERE (or FROM ... WHERE) outside strings/parens.
	fromIdx := findKeywordOutsideStrings(afterSet, "FROM")
	whereIdx := findKeywordOutsideStrings(afterSet, "WHERE")

	setEnd := len(afterSet)
	if fromIdx >= 0 && (whereIdx < 0 || fromIdx < whereIdx) {
		setEnd = fromIdx
	} else if whereIdx >= 0 {
		setEnd = whereIdx
	}
	assigns := parseSetAssignments(afterSet[:setEnd])

	whereClause := ""
	if whereIdx >= 0 {
		whereClause = afterSet[whereIdx+len("WHERE"):]
	}

	switch table {
	case "AIModel":
		ids := extractWhereValues(whereClause, "id")
		keys := extractWhereValues(whereClause, "modelKey")
		for _, m := range c.AIModels {
			if matchesAny(m.ID, ids) || matchesAny(m.ModelKey, keys) {
				c.applyAIModelAssignments(m, assigns, nil)
			}
		}
	case "ActionPackage":
		for _, pkg := range c.Packages {
			env := pkgRowEnv(pkg)
			if evalCatalogWhere(whereClause, env) {
				c.applyPackageAssignments(pkg, assigns, nil)
			}
		}
	case "ActionRegistry":
		fromClause := ""
		if fromIdx >= 0 {
			fromEnd := len(afterSet)
			if whereIdx > fromIdx {
				fromEnd = whereIdx
			}
			fromClause = strings.TrimSpace(afterSet[fromIdx+len("FROM") : fromEnd])
		}
		actIDs := make([]string, 0, len(c.Actions))
		for id := range c.Actions {
			actIDs = append(actIDs, id)
		}
		sort.Strings(actIDs)
		for _, id := range actIDs {
			act := c.Actions[id]
			pkg := c.Packages[act.PackageID]
			fromEnvs, ok := evalUpdateFromClause(fromClause, act, pkg)
			if !ok {
				continue
			}
			for _, extraEnv := range fromEnvs {
				env := actionRowEnv(act, pkg)
				for k, v := range extraEnv {
					env[k] = v
				}
				if evalCatalogWhere(whereClause, env) {
					c.applyActionAssignments(act, assigns, nil, extraEnv)
				}
			}
		}
	case "TableTemplate":
		ids := extractWhereValues(whereClause, "id")
		keys := extractWhereValues(whereClause, "templateKey")
		allByAction := len(ids) == 0 && len(keys) == 0 && strings.Contains(assigns["nodes"], "jsonb_object_agg")
		for _, tmpl := range c.Templates {
			if allByAction || matchesAny(tmpl.ID, ids) || matchesAny(tmpl.TemplateKey, keys) {
				c.applyTemplateAssignments(tmpl, assigns, nil)
			}
		}
	}
	return nil
}

func (c *catalogState) applyDelete(stmt string) {
	m := catalogDeleteRe.FindStringSubmatchIndex(stmt)
	if m == nil {
		return
	}
	table := stmt[m[2]:m[3]]
	whereClause := stmt[m[1]:]

	switch table {
	case "AIModel":
		ids := extractWhereValues(whereClause, "id")
		keys := extractWhereValues(whereClause, "modelKey")
		for id, m := range c.AIModels {
			if matchesAny(m.ID, ids) || matchesAny(m.ModelKey, keys) {
				delete(c.AIModels, id)
			}
		}
	case "TableTemplate":
		ids := extractWhereValues(whereClause, "id")
		keys := extractWhereValues(whereClause, "templateKey")
		for id, tmpl := range c.Templates {
			if matchesAny(tmpl.ID, ids) || matchesAny(tmpl.TemplateKey, keys) {
				delete(c.Templates, id)
			}
		}
	case "ActionRegistry":
		ids := extractWhereValues(whereClause, "id")
		keys := extractWhereValues(whereClause, "actionKey")
		for id, act := range c.Actions {
			if matchesAny(act.ID, ids) || matchesAny(act.ActionKey, keys) {
				delete(c.Actions, id)
			}
		}
	case "ActionPackage":
		ids := extractWhereValues(whereClause, "id")
		keys := extractWhereValues(whereClause, "packageKey")
		for id, pkg := range c.Packages {
			if matchesAny(pkg.ID, ids) || matchesAny(pkg.PackageKey, keys) {
				delete(c.Packages, id)
			}
		}
	}
}

// extractWhereValues extracts literal string values matched by `<col> = '...'` or `<col> IN ('...', ...)`
// in a WHERE clause (supporting optional table alias prefix and double-quoted identifiers).
func extractWhereValues(whereClause, colName string) map[string]bool {
	if whereClause == "" {
		return nil
	}
	matched := make(map[string]bool)

	colPat := fmt.Sprintf(`(?i)(?:^|[\s(])(?:[a-zA-Z_][a-zA-Z0-9_]*\.)?"?%s"?`, regexp.QuoteMeta(colName))
	eqRe := regexp.MustCompile(colPat + `\s*=\s*'((?:[^']|'')*)'`)
	for _, m := range eqRe.FindAllStringSubmatch(whereClause, -1) {
		matched[strings.ReplaceAll(m[1], "''", "'")] = true
	}

	inRe := regexp.MustCompile(colPat + `\s+IN\s*\(([^)]*)\)`)
	litRe := regexp.MustCompile(`'((?:[^']|'')*)'`)
	for _, m := range inRe.FindAllStringSubmatch(whereClause, -1) {
		for _, lit := range litRe.FindAllStringSubmatch(m[1], -1) {
			matched[strings.ReplaceAll(lit[1], "''", "'")] = true
		}
	}
	return matched
}

func matchesAny(val string, set map[string]bool) bool {
	return len(set) > 0 && set[val]
}

func pkgRowEnv(pkg *catalogPackage) map[string]any {
	env := map[string]any{
		"id":               pkg.ID,
		"packageKey":       pkg.PackageKey,
		"isActive":         pkg.IsActive,
		"isSystemPackage":  pkg.IsSystemPackage,
		"__raw:authConfig": pkg.AuthConfigRaw,
		"__raw:testConfig": pkg.TestConfigRaw,
	}
	if v, ok := parseJSONBText(pkg.AuthConfigRaw); ok {
		env["authConfig"] = v
	}
	if v, ok := parseJSONBText(pkg.TestConfigRaw); ok {
		env["testConfig"] = v
	}
	return env
}

var multiOutputLabelRe = regexp.MustCompile(`"isProcessorMultiOutput"\s*:\s*true`)

// labelsMarkMultiOutput reports whether an actionLabels literal or expression sets isProcessorMultiOutput true.
func labelsMarkMultiOutput(expr string) bool {
	return multiOutputLabelRe.MatchString(expr)
}

func actionRowEnv(act *catalogAction, pkg *catalogPackage) map[string]any {
	env := map[string]any{
		"id":                          act.ID,
		"actionKey":                   act.ActionKey,
		"packageId":                   act.PackageID,
		"type":                        act.Type,
		"categories":                  act.Categories,
		"isActive":                    act.IsActive,
		"isPublic":                    act.IsPublic,
		"isAsync":                     act.IsAsync,
		"outputsMultipleResults":      act.OutputsMultipleResults,
		"__raw:actionConfig":          act.ActionConfigRaw,
		"__raw:inputParameterSchema":  act.InputSchemaRaw,
		"__raw:outputParameterSchema": act.OutputSchemaRaw,
		"__raw:pollingConfig":         act.PollingConfigRaw,
		"__raw:pricingConfig":         act.PricingConfigRaw,
	}
	for col, raw := range map[string]string{
		"actionConfig":          act.ActionConfigRaw,
		"inputParameterSchema":  act.InputSchemaRaw,
		"outputParameterSchema": act.OutputSchemaRaw,
		"pollingConfig":         act.PollingConfigRaw,
		"pricingConfig":         act.PricingConfigRaw,
	} {
		if v, ok := parseJSONBText(raw); ok {
			env[col] = v
		}
	}
	if pkg != nil {
		env["__alias:ap"] = true
		env["ap.id"] = pkg.ID
		env["ap.packageKey"] = pkg.PackageKey
		env["ap.isActive"] = pkg.IsActive
	}
	return env
}

func parseJSONBText(raw string) (any, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "null") {
		return nil, false
	}
	var out any
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, false
	}
	return out, true
}

var (
	fromActionPackageRe = regexp.MustCompile(`(?is)^(?:public\.)?"?ActionPackage"?(?:\s+(?:AS\s+)?([a-zA-Z_][a-zA-Z0-9_]*))?$`)
	fromValuesAliasRe   = regexp.MustCompile(`(?is)^(?:AS\s+)?([a-zA-Z_][a-zA-Z0-9_]*)\s*\(([^)]+)\)$`)
)

// evalUpdateFromClause resolves FROM bindings in UPDATE statements (such as ActionPackage joins
// and FROM (VALUES ...) AS v(col1, col2, ...) row-sets), returning one extra env map per bound row.
func evalUpdateFromClause(fromClause string, act *catalogAction, pkg *catalogPackage) ([]map[string]any, bool) {
	trimmed := strings.TrimSpace(fromClause)
	if trimmed == "" {
		return []map[string]any{nil}, true
	}

	if strings.HasPrefix(trimmed, "(") {
		closeIdx, err := findCatalogMatchingParen(trimmed, 0)
		if err != nil {
			return nil, false
		}
		inner := strings.TrimSpace(trimmed[1:closeIdx])
		upperInner := strings.ToUpper(inner)
		if len(inner) > len("VALUES") && upperInner[:len("VALUES")] == "VALUES" && !isSQLIdentChar(upperInner[len("VALUES")]) {
			aliasMatch := fromValuesAliasRe.FindStringSubmatch(strings.TrimSpace(trimmed[closeIdx+1:]))
			if aliasMatch == nil {
				return nil, false
			}
			alias := strings.ToLower(aliasMatch[1])
			rawCols := strings.Split(aliasMatch[2], ",")
			cols := make([]string, 0, len(rawCols))
			for _, c := range rawCols {
				cols = append(cols, strings.Trim(strings.TrimSpace(c), `"`))
			}

			rowsPart := strings.TrimSpace(inner[len("VALUES"):])
			var rowEnvs []map[string]any
			pos := 0
			for pos < len(rowsPart) {
				openRel := strings.IndexByte(rowsPart[pos:], '(')
				if openRel < 0 {
					break
				}
				openIdx := pos + openRel
				tupleClose, tupleErr := findCatalogMatchingParen(rowsPart, openIdx)
				if tupleErr != nil {
					return nil, false
				}
				vals := splitCatalogTopLevelCSV(rowsPart[openIdx+1 : tupleClose])
				if len(vals) != len(cols) {
					return nil, false
				}
				rowEnv := map[string]any{"__alias:" + alias: true}
				for i, col := range cols {
					val, ok := evalSQLExpr(vals[i], nil, false)
					if !ok {
						return nil, false
					}
					rowEnv[alias+"."+col] = val
				}
				rowEnvs = append(rowEnvs, rowEnv)
				pos = tupleClose + 1
			}
			return rowEnvs, len(rowEnvs) > 0
		}
	}

	if m := fromActionPackageRe.FindStringSubmatch(trimmed); m != nil || strings.Contains(trimmed, "ActionPackage") {
		if pkg == nil {
			return nil, false
		}
		alias := "ap"
		if m != nil && strings.TrimSpace(m[1]) != "" {
			alias = strings.ToLower(strings.TrimSpace(m[1]))
		}
		return []map[string]any{{
			"__alias:" + alias:    true,
			alias + ".id":         pkg.ID,
			alias + ".packageKey": pkg.PackageKey,
			alias + ".isActive":   pkg.IsActive,
		}}, true
	}

	return []map[string]any{nil}, true
}

func stripOuterMatchingParens(s string) string {
	for {
		trimmed := strings.TrimSpace(s)
		if len(trimmed) < 2 || trimmed[0] != '(' {
			return trimmed
		}
		closeIdx, err := findCatalogMatchingParen(trimmed, 0)
		if err != nil || closeIdx != len(trimmed)-1 {
			return trimmed
		}
		s = trimmed[1 : len(trimmed)-1]
	}
}

func stripTrailingSQLCast(s string) (expr string, cast string) {
	trimmed := strings.TrimSpace(s)
	// Walk backwards over ::type only if not followed by closing paren or operator.
	loc := sqlTypeCastRe.FindStringIndex(trimmed)
	if loc == nil {
		return trimmed, ""
	}
	before := strings.TrimSpace(trimmed[:loc[0]])
	// Make sure before has balanced parens/quotes (so we don't strip a cast inside a compound expression).
	if hasBalancedDelims(before) {
		return before, strings.ToLower(strings.TrimSpace(strings.TrimPrefix(trimmed[loc[0]:], "::")))
	}
	return trimmed, ""
}

func hasBalancedDelims(s string) bool {
	upper := strings.ToUpper(s)
	depth := 0
	caseDepth := 0
	inString := false
	for i := 0; i < len(s); i++ {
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
			if depth < 0 {
				return false
			}
		default:
			if depth == 0 {
				prevOK := i == 0 || !isSQLIdentChar(s[i-1])
				if prevOK && i+4 <= len(s) && upper[i:i+4] == "CASE" && (i+4 == len(s) || !isSQLIdentChar(s[i+4])) {
					caseDepth++
				} else if prevOK && i+3 <= len(s) && upper[i:i+3] == "END" && (i+3 == len(s) || !isSQLIdentChar(s[i+3])) {
					if caseDepth > 0 {
						caseDepth--
					}
				}
			}
		}
	}
	return !inString && depth == 0 && caseDepth == 0
}

// splitAtLastTopLevelOp finds the rightmost occurrence of any op in ops at paren/CASE depth 0 outside strings.
func splitAtLastTopLevelOp(s string, ops []string) (lhs, op, rhs string, found bool) {
	upper := strings.ToUpper(s)
	inString := false
	depth := 0
	caseDepth := 0
	bestIdx := -1
	bestOp := ""
	for i := 0; i < len(s); i++ {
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
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				prevOK := i == 0 || !isSQLIdentChar(s[i-1])
				if prevOK && i+4 <= len(s) && upper[i:i+4] == "CASE" && (i+4 == len(s) || !isSQLIdentChar(s[i+4])) {
					caseDepth++
					continue
				}
				if prevOK && i+3 <= len(s) && upper[i:i+3] == "END" && (i+3 == len(s) || !isSQLIdentChar(s[i+3])) {
					if caseDepth > 0 {
						caseDepth--
					}
					continue
				}
			}
			if depth != 0 || caseDepth != 0 {
				continue
			}
			for _, candidate := range ops {
				if !strings.HasPrefix(s[i:], candidate) {
					continue
				}
				// Guard '-' so we don't split inside '->>' or '->' or negative numbers or identifiers.
				if candidate == "-" {
					if i == 0 || strings.HasPrefix(s[i:], "->") || (i > 0 && s[i-1] == '>') {
						continue
					}
					prevSpace := s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == '\n' || s[i-1] == ')'
					nextOK := i+1 < len(s) && (s[i+1] == ' ' || s[i+1] == '\t' || s[i+1] == '\n' || s[i+1] == '\'')
					if !prevSpace || !nextOK {
						continue
					}
				}
				// Guard '->' so it doesn't match '->>'.
				if candidate == "->" && strings.HasPrefix(s[i:], "->>") {
					continue
				}
				// Guard '#>' so it doesn't match '#>>'.
				if candidate == "#>" && strings.HasPrefix(s[i:], "#>>") {
					continue
				}
				if i >= bestIdx {
					bestIdx = i
					bestOp = candidate
				}
				break
			}
		}
	}
	if bestIdx < 0 {
		return "", "", "", false
	}
	return strings.TrimSpace(s[:bestIdx]), bestOp, strings.TrimSpace(s[bestIdx+len(bestOp):]), true
}

// splitOnTopLevelKeyword splits s on whole-word SQL keyword kw at depth 0 outside single-quoted strings.
func splitOnTopLevelKeyword(s, kw string) []string {
	upper := strings.ToUpper(s)
	kwUpper := strings.ToUpper(kw)
	kwLen := len(kwUpper)

	var parts []string
	last := 0
	inString := false
	depth := 0
	for i := 0; i < len(s); i++ {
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
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && i+kwLen <= len(s) && upper[i:i+kwLen] == kwUpper {
				prevOK := i == 0 || !isSQLIdentChar(s[i-1])
				nextOK := i+kwLen == len(s) || !isSQLIdentChar(s[i+kwLen])
				if prevOK && nextOK {
					parts = append(parts, strings.TrimSpace(s[last:i]))
					last = i + kwLen
					i += kwLen - 1
				}
			}
		}
	}
	parts = append(parts, strings.TrimSpace(s[last:]))
	return parts
}

func cloneJSONVal(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return v
	}
	return out
}

func formatJSONLikePGText(v any) string {
	switch val := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteString(", ")
			}
			kb, _ := json.Marshal(k)
			b.Write(kb)
			b.WriteString(": ")
			b.WriteString(formatJSONLikePGText(val[k]))
		}
		b.WriteByte('}')
		return b.String()
	case []any:
		var b strings.Builder
		b.WriteByte('[')
		for i, item := range val {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(formatJSONLikePGText(item))
		}
		b.WriteByte(']')
		return b.String()
	default:
		b, _ := json.Marshal(val)
		return string(b)
	}
}

func parsePGPathLiteral(pathStr string) []string {
	trimmed := strings.TrimSpace(pathStr)
	trimmed = strings.TrimPrefix(trimmed, "{")
	trimmed = strings.TrimSuffix(trimmed, "}")
	if strings.TrimSpace(trimmed) == "" {
		return nil
	}
	parts := strings.Split(trimmed, ",")
	for i := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(parts[i]), `"`)
	}
	return parts
}

func navigateJSONPath(root any, path []string) (any, bool) {
	cur := root
	for _, seg := range path {
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

func setJSONPath(root any, path []string, newVal any, createMissing bool) (any, bool) {
	if len(path) == 0 {
		return newVal, true
	}
	cloned := cloneJSONVal(root)
	if cloned == nil {
		if !createMissing {
			return root, false
		}
		cloned = map[string]any{}
	}
	return setJSONPathInPlace(cloned, path, newVal, createMissing)
}

func setJSONPathInPlace(cur any, path []string, newVal any, createMissing bool) (any, bool) {
	seg := path[0]
	if len(path) == 1 {
		switch node := cur.(type) {
		case map[string]any:
			if _, exists := node[seg]; !exists && !createMissing {
				return cur, false
			}
			node[seg] = newVal
			return node, true
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return cur, false
			}
			node[idx] = newVal
			return node, true
		default:
			return cur, false
		}
	}
	switch node := cur.(type) {
	case map[string]any:
		child, exists := node[seg]
		if !exists {
			if !createMissing {
				return cur, false
			}
			child = map[string]any{}
		}
		updated, ok := setJSONPathInPlace(child, path[1:], newVal, createMissing)
		if !ok {
			return cur, false
		}
		node[seg] = updated
		return node, true
	case []any:
		idx, err := strconv.Atoi(seg)
		if err != nil || idx < 0 || idx >= len(node) {
			return cur, false
		}
		updated, ok := setJSONPathInPlace(node[idx], path[1:], newVal, createMissing)
		if !ok {
			return cur, false
		}
		node[idx] = updated
		return node, true
	default:
		return cur, false
	}
}

func concatJSONB(left, right any) any {
	if left == nil {
		return cloneJSONVal(right)
	}
	if right == nil {
		return cloneJSONVal(left)
	}
	if lm, ok := left.(map[string]any); ok {
		if rm, ok2 := right.(map[string]any); ok2 {
			out := make(map[string]any, len(lm)+len(rm))
			for k, v := range lm {
				out[k] = cloneJSONVal(v)
			}
			for k, v := range rm {
				out[k] = cloneJSONVal(v)
			}
			return out
		}
	}
	// text || text (the targeted prompt patches append a sentence this way)
	if ls, ok := left.(string); ok {
		if rs, ok2 := right.(string); ok2 {
			return ls + rs
		}
	}
	if la, ok := left.([]any); ok {
		if ra, ok2 := right.([]any); ok2 {
			out := make([]any, 0, len(la)+len(ra))
			for _, v := range la {
				out = append(out, cloneJSONVal(v))
			}
			for _, v := range ra {
				out = append(out, cloneJSONVal(v))
			}
			return out
		}
	}
	return cloneJSONVal(right)
}

func jsonbContains(container, target any) bool {
	switch tv := target.(type) {
	case map[string]any:
		cm, ok := container.(map[string]any)
		if !ok {
			return false
		}
		for k, sub := range tv {
			csub, exists := cm[k]
			if !exists || !jsonbContains(csub, sub) {
				return false
			}
		}
		return true
	case []any:
		ca, ok := container.([]any)
		if !ok {
			return false
		}
		for _, tElem := range tv {
			matched := false
			for _, cElem := range ca {
				if jsonbContains(cElem, tElem) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(container, target)
	}
}

func evalSQLJSONColumnExpr(expr string, env map[string]any) (string, bool) {
	trimmed := strings.TrimSpace(expr)
	if strings.EqualFold(trimmed, "NULL") {
		return "", true
	}
	// If it is a plain string literal (with optional ::jsonb / ::text), keep verbatim string.
	if s, ok := parseSQLStringExpr(trimmed); ok {
		return s, true
	}
	val, ok := evalSQLExpr(trimmed, env, true)
	if !ok {
		return "", false
	}
	if val == nil {
		return "", true
	}
	if s, isStr := val.(string); isStr {
		// Unwrapped string from #>> or ->>; if column is JSONB, marshal as JSON.
		b, err := json.Marshal(s)
		if err != nil {
			return "", false
		}
		return string(b), true
	}
	b, err := json.Marshal(val)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func evalSQLExpr(expr string, env map[string]any, parseStringsAsJSON bool) (any, bool) {
	trimmed := stripOuterMatchingParens(strings.TrimSpace(expr))
	if trimmed == "" {
		return nil, false
	}
	if strings.EqualFold(trimmed, "NULL") {
		return nil, true
	}

	// Subquery handling: e.g., (SELECT ...)
	upper := strings.ToUpper(trimmed)
	if len(upper) > 6 && upper[:6] == "SELECT" && !isSQLIdentChar(upper[6]) {
		return evalSQLSubquery(trimmed, env)
	}

	// 1. Lowest precedence: JSONB concatenation `||`.
	if lhs, _, rhs, ok := splitAtLastTopLevelOp(trimmed, []string{"||"}); ok {
		lv, lok := evalSQLExpr(lhs, env, true)
		rv, rok := evalSQLExpr(rhs, env, true)
		if !lok || !rok {
			return nil, false
		}
		return concatJSONB(lv, rv), true
	}

	// 2. Key deletion ` - `.
	if lhs, _, rhs, ok := splitAtLastTopLevelOp(trimmed, []string{"-"}); ok {
		lv, lok := evalSQLExpr(lhs, env, true)
		rv, rok := evalSQLExpr(rhs, env, false)
		if !lok || !rok {
			return nil, false
		}
		key, isStr := rv.(string)
		if !isStr {
			return nil, false
		}
		if lm, isMap := lv.(map[string]any); isMap {
			out := make(map[string]any, len(lm))
			for k, v := range lm {
				if k != key {
					out[k] = cloneJSONVal(v)
				}
			}
			return out, true
		}
		return lv, true
	}

	// 3. JSON navigation operators: ->, ->>, #>, #>>
	if lhs, op, rhs, ok := splitAtLastTopLevelOp(trimmed, []string{"->>", "->", "#>>", "#>"}); ok {
		lv, lok := evalSQLExpr(lhs, env, true)
		rv, rok := evalSQLExpr(rhs, env, false)
		if !lok || !rok {
			return nil, false
		}
		pathStr, _ := rv.(string)
		var path []string
		if op == "->" || op == "->>" {
			// SQL numeric literals evaluate to float64. PostgreSQL counts negative indexes from the end.
			if index, numeric := rv.(float64); numeric {
				items, array := lv.([]any)
				if !array || index != float64(int(index)) {
					return nil, true
				}
				i := int(index)
				if i < 0 {
					i += len(items)
				}
				pathStr = strconv.Itoa(i)
			}
			path = []string{pathStr}
		} else {
			path = parsePGPathLiteral(pathStr)
		}
		target, found := navigateJSONPath(lv, path)
		if !found {
			return nil, true
		}
		if op == "->>" || op == "#>>" {
			if target == nil {
				return nil, true
			}
			if s, isStr := target.(string); isStr {
				return s, true
			}
			b, err := json.Marshal(target)
			if err != nil {
				return nil, false
			}
			return string(b), true
		}
		return target, true
	}

	// Strip trailing ::type cast on atomic expressions.
	base, cast := stripTrailingSQLCast(trimmed)
	if cast != "" {
		if s, ok := parseSQLStringExpr(trimmed); ok {
			if cast == "jsonb" || cast == "json" || parseStringsAsJSON {
				var parsed any
				if err := json.Unmarshal([]byte(s), &parsed); err == nil {
					return parsed, true
				}
			}
			return s, true
		}
		val, ok := evalSQLExpr(base, env, cast == "jsonb" || cast == "json" || parseStringsAsJSON)
		if !ok {
			return nil, false
		}
		if cast == "text" {
			if val == nil {
				return nil, true
			}
			if s, isStr := val.(string); isStr {
				return s, true
			}
			return formatJSONLikePGText(val), true
		}
		if cast == "jsonb" || cast == "json" {
			if s, isStr := val.(string); isStr {
				var parsed any
				if err := json.Unmarshal([]byte(s), &parsed); err == nil {
					return parsed, true
				}
			}
		}
		return val, true
	}

	// Plain string literal
	if s, ok := parseSQLStringExpr(trimmed); ok {
		if parseStringsAsJSON {
			var parsed any
			if err := json.Unmarshal([]byte(s), &parsed); err == nil {
				return parsed, true
			}
		}
		return s, true
	}

	// Boolean / numeric literals
	if b, ok := parseSQLBoolExpr(trimmed); ok {
		return b, true
	}
	if num, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return num, true
	}

	// CASE ... END (with any surrounding whitespace before/after keywords)
	if len(upper) > 7 && upper[:4] == "CASE" && !isSQLIdentChar(upper[4]) &&
		upper[len(upper)-3:] == "END" && !isSQLIdentChar(upper[len(upper)-4]) {
		return evalSQLCase(trimmed, env, parseStringsAsJSON)
	}

	// Function calls: name(args...)
	if parenIdx := strings.IndexByte(trimmed, '('); parenIdx > 0 && strings.HasSuffix(trimmed, ")") {
		closeIdx, err := findCatalogMatchingParen(trimmed, parenIdx)
		if err == nil && closeIdx == len(trimmed)-1 {
			fnName := strings.ToLower(strings.TrimSpace(trimmed[:parenIdx]))
			argsRaw := splitCatalogTopLevelCSV(trimmed[parenIdx+1 : closeIdx])
			return evalSQLFunction(fnName, argsRaw, env, parseStringsAsJSON)
		}
	}

	// Column reference: optional alias + optional quotes
	colName := resolveEnvColKey(trimmed, env)
	if val, exists := env[colName]; exists {
		return val, true
	}
	return nil, false
}

func resolveEnvColKey(ident string, env map[string]any) string {
	trimmed := strings.TrimSpace(ident)
	if dotIdx := strings.IndexByte(trimmed, '.'); dotIdx > 0 {
		alias := strings.ToLower(strings.Trim(strings.TrimSpace(trimmed[:dotIdx]), `"`))
		col := strings.Trim(strings.TrimSpace(trimmed[dotIdx+1:]), `"`)
		if _, isBoundAlias := env["__alias:"+alias]; isBoundAlias {
			return alias + "." + col
		}
		if _, ok := env[alias+"."+col]; ok {
			return alias + "." + col
		}
		return col
	}
	return strings.Trim(trimmed, `"`)
}

func evalSQLFunction(fnName string, args []string, env map[string]any, parseStringsAsJSON bool) (any, bool) {
	switch fnName {
	case "coalesce":
		for _, a := range args {
			val, ok := evalSQLExpr(a, env, parseStringsAsJSON)
			if ok && val != nil {
				return val, true
			}
		}
		return nil, true
	case "to_jsonb":
		if len(args) != 1 {
			return nil, false
		}
		return evalSQLExpr(args[0], env, false)
	case "jsonb_typeof":
		if len(args) != 1 {
			return nil, false
		}
		val, ok := evalSQLExpr(args[0], env, true)
		if !ok || val == nil {
			return nil, true
		}
		switch val.(type) {
		case map[string]any:
			return "object", true
		case []any:
			return "array", true
		case string:
			return "string", true
		case float64, int:
			return "number", true
		case bool:
			return "boolean", true
		default:
			return "null", true
		}
	case "jsonb_build_object":
		if len(args)%2 != 0 {
			return nil, false
		}
		out := make(map[string]any, len(args)/2)
		for i := 0; i < len(args); i += 2 {
			kv, ok1 := evalSQLExpr(args[i], env, false)
			vv, ok2 := evalSQLExpr(args[i+1], env, false)
			if !ok1 || !ok2 {
				return nil, false
			}
			ks, isStr := kv.(string)
			if !isStr {
				return nil, false
			}
			out[ks] = vv
		}
		return out, true
	case "jsonb_build_array":
		out := make([]any, 0, len(args))
		for _, a := range args {
			vv, ok := evalSQLExpr(a, env, false)
			if !ok {
				return nil, false
			}
			out = append(out, vv)
		}
		return out, true
	case "jsonb_set":
		if len(args) < 3 || len(args) > 4 {
			return nil, false
		}
		target, ok1 := evalSQLExpr(args[0], env, true)
		pathVal, ok2 := evalSQLExpr(args[1], env, false)
		newVal, ok3 := evalSQLExpr(args[2], env, true)
		if !ok1 || !ok2 || !ok3 {
			return nil, false
		}
		createMissing := true
		if len(args) == 4 {
			if cm, ok4 := evalSQLExpr(args[3], env, false); ok4 {
				if b, isBool := cm.(bool); isBool {
					createMissing = b
				}
			}
		}
		pathStr, _ := pathVal.(string)
		updated, _ := setJSONPath(target, parsePGPathLiteral(pathStr), newVal, createMissing)
		return updated, true
	case "replace":
		if len(args) != 3 {
			return nil, false
		}
		src, ok1 := evalSQLExpr(args[0], env, false)
		oldV, ok2 := evalSQLExpr(args[1], env, false)
		newV, ok3 := evalSQLExpr(args[2], env, false)
		if !ok1 || !ok2 || !ok3 {
			return nil, false
		}
		srcStr, okS := src.(string)
		oldStr, okO := oldV.(string)
		newStr, okN := newV.(string)
		if !okS || !okO || !okN {
			return nil, false
		}
		return strings.ReplaceAll(srcStr, oldStr, newStr), true
	default:
		return nil, false
	}
}

func evalSQLCase(expr string, env map[string]any, parseStringsAsJSON bool) (any, bool) {
	inner := strings.TrimSpace(expr[len("CASE"):])
	if len(inner) < len("END") {
		return nil, false
	}
	inner = strings.TrimSpace(inner[:len(inner)-len("END")])

	whenPositions := findCaseTopLevelKeywords(inner, "WHEN")
	if len(whenPositions) == 0 {
		return nil, false
	}

	switchPrefix := strings.TrimSpace(inner[:whenPositions[0]])
	hasSwitch := switchPrefix != ""
	var switchVal any
	if hasSwitch {
		var ok bool
		switchVal, ok = evalSQLExpr(switchPrefix, env, false)
		if !ok {
			return nil, false
		}
	}

	// Find optional top-level ELSE after the last WHEN.
	elsePositions := findCaseTopLevelKeywords(inner, "ELSE")
	elseIdx := -1
	if len(elsePositions) > 0 && elsePositions[len(elsePositions)-1] > whenPositions[len(whenPositions)-1] {
		elseIdx = elsePositions[len(elsePositions)-1]
	}

	for i, wPos := range whenPositions {
		branchEnd := len(inner)
		if i+1 < len(whenPositions) {
			branchEnd = whenPositions[i+1]
		} else if elseIdx >= 0 {
			branchEnd = elseIdx
		}
		branch := inner[wPos+len("WHEN") : branchEnd]
		thenPositions := findCaseTopLevelKeywords(branch, "THEN")
		if len(thenPositions) == 0 {
			return nil, false
		}
		condOrVal := strings.TrimSpace(branch[:thenPositions[0]])
		thenExpr := strings.TrimSpace(branch[thenPositions[0]+len("THEN"):])

		matched := false
		if hasSwitch {
			v, ok := evalSQLExpr(condOrVal, env, false)
			matched = ok && sqlValuesEqual(switchVal, v)
		} else {
			matched = evalCatalogWhere(condOrVal, env)
		}
		if matched {
			return evalSQLExpr(thenExpr, env, parseStringsAsJSON)
		}
	}

	if elseIdx >= 0 {
		elseExpr := strings.TrimSpace(inner[elseIdx+len("ELSE"):])
		return evalSQLExpr(elseExpr, env, parseStringsAsJSON)
	}
	return nil, true
}

// findCaseTopLevelKeywords finds positions of whole-word kw in s at paren depth 0 and CASE/END depth 0.
func findCaseTopLevelKeywords(s, kw string) []int {
	upper := strings.ToUpper(s)
	kwUpper := strings.ToUpper(kw)
	kwLen := len(kwUpper)

	var positions []int
	inString := false
	parenDepth := 0
	caseDepth := 0
	for i := 0; i < len(s); i++ {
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
			parenDepth++
		case ')':
			if parenDepth > 0 {
				parenDepth--
			}
		default:
			if parenDepth != 0 {
				continue
			}
			prevOK := i == 0 || !isSQLIdentChar(s[i-1])
			if !prevOK {
				continue
			}
			if caseDepth == 0 && i+kwLen <= len(s) && upper[i:i+kwLen] == kwUpper &&
				(i+kwLen == len(s) || !isSQLIdentChar(s[i+kwLen])) {
				positions = append(positions, i)
			}
			if i+4 <= len(s) && upper[i:i+4] == "CASE" && (i+4 == len(s) || !isSQLIdentChar(s[i+4])) {
				caseDepth++
			} else if i+3 <= len(s) && upper[i:i+3] == "END" && (i+3 == len(s) || !isSQLIdentChar(s[i+3])) {
				if caseDepth > 0 {
					caseDepth--
				}
			}
		}
	}
	return positions
}

func evalSQLSubquery(expr string, env map[string]any) (any, bool) {
	trimmed := strings.TrimSpace(expr)

	// 1. Delete-by-name subquery:
	// SELECT coalesce(jsonb_agg(p), '[]'::jsonb) FROM jsonb_array_elements("col") p WHERE p->>'name' <> 'val'
	delRe := regexp.MustCompile(`(?is)^SELECT\s+coalesce\s*\(\s*jsonb_agg\s*\(\s*([a-z_][a-z0-9_]*)\s*\)\s*,\s*'\[\]'::jsonb\s*\)\s+FROM\s+jsonb_array_elements\s*\(\s*"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s*\)\s+(?:AS\s+)?([a-z_][a-z0-9_]*)\s+WHERE\s+([a-z_][a-z0-9_]*)->>'([^']+)'\s*<>\s*'([^']+)'$`)
	if m := delRe.FindStringSubmatch(trimmed); m != nil && m[1] == m[3] && m[3] == m[4] {
		rawArr, ok := env[m[2]].([]any)
		if !ok {
			return nil, false
		}
		field := m[5]
		excluded := m[6]
		out := make([]any, 0, len(rawArr))
		for _, item := range rawArr {
			if obj, isObj := item.(map[string]any); isObj {
				if val, _ := obj[field].(string); val == excluded {
					continue
				}
			}
			out = append(out, cloneJSONVal(item))
		}
		return out, true
	}

	// 2. Transform-elements subquery:
	// SELECT jsonb_agg(<aggExpr> ORDER BY ord) FROM jsonb_array_elements("<col>") WITH ORDINALITY AS t(<alias>, ord)
	aggRe := regexp.MustCompile(`(?is)^SELECT\s+jsonb_agg\s*\((.+)\s+ORDER\s+BY\s+ord\s*\)\s+FROM\s+jsonb_array_elements\s*\(\s*(?:[a-z_][a-z0-9_]*\.)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?\s*\)\s+WITH\s+ORDINALITY\s+AS\s+[a-z_][a-z0-9_]*\s*\(\s*([a-z_][a-z0-9_]*)\s*,\s*ord\s*\)$`)
	if m := aggRe.FindStringSubmatch(trimmed); m != nil {
		aggExpr := strings.TrimSpace(m[1])
		colName := m[2]
		alias := m[3]
		rawArr, ok := env[colName].([]any)
		if !ok {
			return nil, false
		}
		out := make([]any, 0, len(rawArr))
		for _, item := range rawArr {
			childEnv := make(map[string]any, len(env)+1)
			for k, v := range env {
				childEnv[k] = v
			}
			childEnv[alias] = cloneJSONVal(item)
			updated, ok := evalSQLExpr(aggExpr, childEnv, true)
			if !ok {
				return nil, false
			}
			out = append(out, updated)
		}
		return out, true
	}

	return nil, false
}

func sqlValuesEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if as, ok := a.(string); ok {
		if bs, ok2 := b.(string); ok2 {
			return as == bs
		}
	}
	if ab, ok := a.(bool); ok {
		if bb, ok2 := b.(bool); ok2 {
			return ab == bb
		}
	}
	return reflect.DeepEqual(a, b)
}

func evalCatalogWhere(whereClause string, env map[string]any) bool {
	trimmed := stripOuterMatchingParens(strings.TrimSpace(whereClause))
	if trimmed == "" {
		return true
	}

	if orParts := splitOnTopLevelKeyword(trimmed, "OR"); len(orParts) > 1 {
		for _, part := range orParts {
			if evalCatalogWhere(part, env) {
				return true
			}
		}
		return false
	}

	if andParts := splitOnTopLevelKeyword(trimmed, "AND"); len(andParts) > 1 {
		for _, part := range andParts {
			if !evalCatalogWhere(part, env) {
				return false
			}
		}
		return true
	}

	upper := strings.ToUpper(trimmed)
	if strings.HasPrefix(upper, "NOT") && (len(trimmed) == 3 || !isSQLIdentChar(trimmed[3])) {
		return !evalCatalogWhere(strings.TrimSpace(trimmed[3:]), env)
	}

	if strings.HasPrefix(upper, "EXISTS") && (len(trimmed) == len("EXISTS") || !isSQLIdentChar(trimmed[len("EXISTS")])) {
		matched, _ := evalSQLExists(trimmed, env)
		return matched
	}

	// IS NOT DISTINCT FROM / IS DISTINCT FROM
	if idx := findKeywordOutsideStrings(trimmed, "IS"); idx > 0 {
		lhsStr := strings.TrimSpace(trimmed[:idx])
		rhsRest := strings.TrimSpace(trimmed[idx+2:])
		rhsUpper := strings.ToUpper(rhsRest)
		switch {
		case strings.HasPrefix(rhsUpper, "NOT DISTINCT FROM"):
			rhsStr := strings.TrimSpace(rhsRest[len("NOT DISTINCT FROM"):])
			lv, lok := evalSQLExpr(lhsStr, env, false)
			rv, rok := evalSQLExpr(rhsStr, env, false)
			if !lok || !rok {
				return false
			}
			return sqlValuesEqual(lv, rv)
		case strings.HasPrefix(rhsUpper, "DISTINCT FROM"):
			rhsStr := strings.TrimSpace(rhsRest[len("DISTINCT FROM"):])
			lv, lok := evalSQLExpr(lhsStr, env, false)
			rv, rok := evalSQLExpr(rhsStr, env, false)
			if !lok || !rok {
				return false
			}
			return !sqlValuesEqual(lv, rv)
		case strings.EqualFold(rhsRest, "NULL"):
			lv, lok := evalSQLExpr(lhsStr, env, false)
			return !lok || lv == nil
		case strings.EqualFold(rhsRest, "NOT NULL"):
			lv, lok := evalSQLExpr(lhsStr, env, false)
			return lok && lv != nil
		}
	}

	// IN (...)
	if inIdx := findKeywordOutsideStrings(trimmed, "IN"); inIdx > 0 {
		lhsStr := strings.TrimSpace(trimmed[:inIdx])
		listStr := strings.TrimSpace(trimmed[inIdx+2:])
		if strings.HasPrefix(listStr, "(") && strings.HasSuffix(listStr, ")") {
			lv, lok := evalSQLExpr(lhsStr, env, false)
			if !lok {
				return false
			}
			for _, item := range splitCatalogTopLevelCSV(listStr[1 : len(listStr)-1]) {
				rv, rok := evalSQLExpr(item, env, false)
				if rok && sqlValuesEqual(lv, rv) {
					return true
				}
			}
			return false
		}
	}

	// LIKE pattern
	if likeIdx := findKeywordOutsideStrings(trimmed, "LIKE"); likeIdx > 0 {
		lhsStr := strings.TrimSpace(trimmed[:likeIdx])
		rhsStr := strings.TrimSpace(trimmed[likeIdx+4:])
		lv, lok := evalSQLExpr(lhsStr, env, false)
		rv, rok := evalSQLExpr(rhsStr, env, false)
		if !lok || !rok {
			return false
		}
		ls, okL := lv.(string)
		pat, okR := rv.(string)
		if !okL || !okR {
			return false
		}
		rePat := "^" + strings.ReplaceAll(strings.ReplaceAll(regexp.QuoteMeta(pat), "%", ".*"), "_", ".") + "$"
		matched, _ := regexp.MatchString("(?s)"+rePat, ls)
		return matched
	}

	// JSONB operators: @>, ?|, ?
	if lhs, op, rhs, ok := splitAtLastTopLevelOp(trimmed, []string{"@>", "?|", "?"}); ok {
		switch op {
		case "@>":
			lv, lok := evalSQLExpr(lhs, env, true)
			rv, rok := evalSQLExpr(rhs, env, true)
			return lok && rok && jsonbContains(lv, rv)
		case "?":
			lv, lok := evalSQLExpr(lhs, env, true)
			rv, rok := evalSQLExpr(rhs, env, false)
			if !lok || !rok {
				return false
			}
			ks, isStr := rv.(string)
			if !isStr {
				return false
			}
			if m, isMap := lv.(map[string]any); isMap {
				_, exists := m[ks]
				return exists
			}
			return false
		case "?|":
			lv, lok := evalSQLExpr(lhs, env, true)
			if !lok {
				return false
			}
			m, isMap := lv.(map[string]any)
			if !isMap {
				return false
			}
			// rhs like ARRAY['size', 'useCache']
			arrRe := regexp.MustCompile(`'((?:[^']|'')*)'`)
			for _, match := range arrRe.FindAllStringSubmatch(rhs, -1) {
				k := strings.ReplaceAll(match[1], "''", "'")
				if _, exists := m[k]; exists {
					return true
				}
			}
			return false
		}
	}

	// Comparison: =, <>, !=
	if lhs, op, rhs, ok := splitAtLastTopLevelOp(trimmed, []string{"<>", "!=", "="}); ok {
		lv, lok := evalSQLExpr(lhs, env, false)
		rv, rok := evalSQLExpr(rhs, env, false)
		if !lok || !rok {
			return false
		}
		eq := sqlValuesEqual(lv, rv)
		if op == "=" {
			return eq
		}
		return !eq
	}

	// Bare boolean column reference (e.g. "isActive")
	if v, ok := evalSQLExpr(trimmed, env, false); ok {
		if b, isBool := v.(bool); isBool {
			return b
		}
	}
	return false
}

var (
	existsArrayFnRe      = regexp.MustCompile(`(?is)^(jsonb_array_elements(?:_text)?)\s*\(`)
	existsWithOrdAliasRe = regexp.MustCompile(`(?is)^[a-z_][a-z0-9_]*\s*\(\s*([a-z_][a-z0-9_]*)\s*,\s*([a-z_][a-z0-9_]*)\s*\)$`)
	existsSimpleAliasRe  = regexp.MustCompile(`(?is)^([a-z_][a-z0-9_]*)$`)
)

// evalSQLExists evaluates EXISTS (SELECT ... FROM jsonb_array_elements[_text](expr) [AS] alias [WHERE cond]).
func evalSQLExists(expr string, env map[string]any) (bool, bool) {
	rest := strings.TrimSpace(expr[len("EXISTS"):])
	if !strings.HasPrefix(rest, "(") {
		return false, false
	}
	closeIdx, err := findCatalogMatchingParen(rest, 0)
	if err != nil || closeIdx != len(rest)-1 {
		return false, false
	}
	subq := strings.TrimSpace(rest[1 : len(rest)-1])
	upperSubq := strings.ToUpper(subq)
	if len(subq) <= len("SELECT") || upperSubq[:len("SELECT")] != "SELECT" || isSQLIdentChar(upperSubq[len("SELECT")]) {
		return false, false
	}

	fromIdx := findKeywordOutsideStrings(subq, "FROM")
	if fromIdx < 0 {
		return false, false
	}
	afterFrom := strings.TrimSpace(subq[fromIdx+len("FROM"):])
	fromExpr := afterFrom
	subWhere := ""
	if whereIdx := findKeywordOutsideStrings(afterFrom, "WHERE"); whereIdx >= 0 {
		fromExpr = strings.TrimSpace(afterFrom[:whereIdx])
		subWhere = strings.TrimSpace(afterFrom[whereIdx+len("WHERE"):])
	}

	fnMatch := existsArrayFnRe.FindStringSubmatchIndex(fromExpr)
	if fnMatch == nil {
		return false, false
	}
	fnName := strings.ToLower(fromExpr[fnMatch[2]:fnMatch[3]])
	openParenIdx := fnMatch[1] - 1
	closeParenIdx, err := findCatalogMatchingParen(fromExpr, openParenIdx)
	if err != nil {
		return false, false
	}
	arrExpr := strings.TrimSpace(fromExpr[openParenIdx+1 : closeParenIdx])
	tail := strings.TrimSpace(fromExpr[closeParenIdx+1:])

	elemAlias := "value"
	ordAlias := ""
	if tail != "" {
		// Strip optional WITH ORDINALITY and AS keywords.
		if upperTail := strings.ToUpper(tail); strings.HasPrefix(upperTail, "WITH") && (len(tail) == 4 || !isSQLIdentChar(tail[4])) {
			afterWith := strings.TrimSpace(tail[4:])
			if upperAfterWith := strings.ToUpper(afterWith); strings.HasPrefix(upperAfterWith, "ORDINALITY") && (len(afterWith) == 10 || !isSQLIdentChar(afterWith[10])) {
				tail = strings.TrimSpace(afterWith[10:])
			}
		}
		if upperTail := strings.ToUpper(tail); strings.HasPrefix(upperTail, "AS") && (len(tail) == 2 || !isSQLIdentChar(tail[2])) {
			tail = strings.TrimSpace(tail[2:])
		}
		if m := existsWithOrdAliasRe.FindStringSubmatch(tail); m != nil {
			elemAlias = m[1]
			ordAlias = m[2]
		} else if m := existsSimpleAliasRe.FindStringSubmatch(tail); m != nil {
			elemAlias = m[1]
		}
	}

	arrVal, ok := evalSQLExpr(arrExpr, env, true)
	if !ok {
		return false, false
	}
	rawArr, ok := arrVal.([]any)
	if !ok {
		return false, true
	}
	if subWhere == "" {
		return len(rawArr) > 0, true
	}

	for idx, item := range rawArr {
		childEnv := make(map[string]any, len(env)+2)
		for k, v := range env {
			childEnv[k] = v
		}
		if fnName == "jsonb_array_elements_text" {
			switch tv := item.(type) {
			case string:
				childEnv[elemAlias] = tv
			case nil:
				childEnv[elemAlias] = nil
			default:
				if b, err := json.Marshal(tv); err == nil {
					childEnv[elemAlias] = string(b)
				}
			}
		} else {
			childEnv[elemAlias] = item
		}
		if ordAlias != "" {
			childEnv[ordAlias] = float64(idx + 1)
		}
		if evalCatalogWhere(subWhere, childEnv) {
			return true, true
		}
	}
	return false, true
}

// validateCatalogTemplate validates a single active TableTemplate against the effective catalog.
func validateCatalogTemplate(state *catalogState, tmpl *catalogTemplate) []string {
	if !tmpl.IsActive || tmpl.IsDeleted {
		return nil
	}

	var errs []string
	prefix := fmt.Sprintf("template %s (%s)", tmpl.ID, tmpl.TemplateKey)

	// 1. Required metadata fields must be non-empty.
	requiredFields := map[string]string{
		"templateKey":  tmpl.TemplateKey,
		"templateName": tmpl.TemplateName,
		"description":  tmpl.Description,
		"category":     tmpl.Category,
		"useCase":      tmpl.UseCase,
	}
	for field, val := range requiredFields {
		if strings.TrimSpace(val) == "" {
			errs = append(errs, fmt.Sprintf("%s: required field %q is empty", prefix, field))
		}
	}

	// 2. Dirty test markers must not appear in template fields or JSON payloads.
	checkedCopy := map[string]string{
		"templateKey":    tmpl.TemplateKey,
		"templateName":   tmpl.TemplateName,
		"description":    tmpl.Description,
		"category":       tmpl.Category,
		"useCase":        tmpl.UseCase,
		"metadata":       tmpl.Metadata,
		"nodes":          tmpl.Nodes,
		"graphStructure": tmpl.GraphStructure,
	}
	for _, marker := range dirtyTemplateMarkers {
		for field, val := range checkedCopy {
			if strings.Contains(val, marker) {
				errs = append(errs, fmt.Sprintf("%s: field %q contains dirty test marker %q", prefix, field, marker))
			}
		}
	}

	// 3. metadata must be a non-empty valid JSON object.
	var metaObj map[string]any
	if strings.TrimSpace(tmpl.Metadata) == "" {
		errs = append(errs, fmt.Sprintf("%s: metadata is empty", prefix))
	} else if err := json.Unmarshal([]byte(tmpl.Metadata), &metaObj); err != nil || metaObj == nil {
		errs = append(errs, fmt.Sprintf("%s: metadata is not a valid JSON object: %v", prefix, err))
	}

	// 4. graphStructure must be a valid JSON object.
	type graphStructureDoc struct {
		Nodes []struct {
			ID string `json:"id"`
		} `json:"nodes"`
		Edges []struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"edges"`
	}
	var graphObj map[string]any
	var graphDoc graphStructureDoc
	graphValid := false
	if err := json.Unmarshal([]byte(tmpl.GraphStructure), &graphObj); err != nil || graphObj == nil {
		errs = append(errs, fmt.Sprintf("%s: graphStructure is not a valid JSON object: %v", prefix, err))
	} else if err := json.Unmarshal([]byte(tmpl.GraphStructure), &graphDoc); err != nil {
		errs = append(errs, fmt.Sprintf("%s: graphStructure has invalid nodes/edges structure: %v", prefix, err))
	} else {
		graphValid = true
	}

	// 5. nodes must be a valid non-empty JSON array of Node structs.
	type catalogNode struct {
		Node
		ProcessorType string `json:"processor_type,omitempty"`
	}
	var nodes []catalogNode
	if err := json.Unmarshal([]byte(tmpl.Nodes), &nodes); err != nil {
		errs = append(errs, fmt.Sprintf("%s: nodes is not a valid JSON array: %v", prefix, err))
		return errs
	}
	if len(nodes) == 0 {
		errs = append(errs, fmt.Sprintf("%s: nodes array is empty", prefix))
		return errs
	}

	// Collect node IDs and check uniqueness.
	nodeSet := make(map[string]bool, len(nodes))
	for i, n := range nodes {
		if strings.TrimSpace(n.ID) == "" {
			errs = append(errs, fmt.Sprintf("%s: nodes[%d] has empty id", prefix, i))
			continue
		}
		if nodeSet[n.ID] {
			errs = append(errs, fmt.Sprintf("%s: duplicate node id %q", prefix, n.ID))
			continue
		}
		nodeSet[n.ID] = true
	}

	// 6. Validate depends_on references and build adjacency list for Kahn's topological sort.
	inDegree := make(map[string]int, len(nodeSet))
	adj := make(map[string][]string, len(nodeSet))
	for id := range nodeSet {
		inDegree[id] = 0
	}
	for _, n := range nodes {
		if n.RunSettings == nil {
			continue
		}
		for _, dep := range n.RunSettings.DependsOn {
			if !nodeSet[dep] {
				errs = append(errs, fmt.Sprintf("%s: node %q depends_on non-existent node %q", prefix, n.ID, dep))
				continue
			}
			if dep == n.ID {
				errs = append(errs, fmt.Sprintf("%s: node %q has self-cycle in depends_on", prefix, n.ID))
			}
			adj[dep] = append(adj[dep], n.ID)
			inDegree[n.ID]++
		}
	}

	// Kahn's topological sort to verify the DAG is strictly acyclic.
	queue := make([]string, 0, len(nodeSet))
	for id, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)
	visited := 0
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		visited++
		for _, next := range adj[curr] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if visited != len(nodeSet) {
		var cyclic []string
		for id, deg := range inDegree {
			if deg > 0 {
				cyclic = append(cyclic, id)
			}
		}
		sort.Strings(cyclic)
		errs = append(errs, fmt.Sprintf("%s: DAG contains a cycle involving nodes %v", prefix, cyclic))
	}

	// 7. Cross-check graphStructure.nodes and graphStructure.edges against nodes and depends_on.
	if graphValid {
		type edgeKey struct {
			from string
			to   string
		}
		gsNodeSet := make(map[string]bool, len(graphDoc.Nodes))
		for i, gn := range graphDoc.Nodes {
			if strings.TrimSpace(gn.ID) == "" {
				errs = append(errs, fmt.Sprintf("%s: graphStructure.nodes[%d] has empty id", prefix, i))
				continue
			}
			if gsNodeSet[gn.ID] {
				errs = append(errs, fmt.Sprintf("%s: duplicate graphStructure.nodes id %q", prefix, gn.ID))
				continue
			}
			gsNodeSet[gn.ID] = true
			if !nodeSet[gn.ID] {
				errs = append(errs, fmt.Sprintf("%s: graphStructure.nodes contains unknown node %q", prefix, gn.ID))
			}
		}
		for _, n := range nodes {
			if strings.TrimSpace(n.ID) != "" && !gsNodeSet[n.ID] {
				errs = append(errs, fmt.Sprintf("%s: node %q missing from graphStructure.nodes", prefix, n.ID))
			}
		}

		gsEdges := make(map[edgeKey]bool, len(graphDoc.Edges))
		for _, e := range graphDoc.Edges {
			gsEdges[edgeKey{from: e.From, to: e.To}] = true
			if !nodeSet[e.From] || !nodeSet[e.To] {
				errs = append(errs, fmt.Sprintf("%s: graphStructure.edges references unknown node (%q -> %q)", prefix, e.From, e.To))
			}
		}
		for _, n := range nodes {
			if n.RunSettings == nil {
				continue
			}
			for _, dep := range n.RunSettings.DependsOn {
				if nodeSet[dep] && !gsEdges[edgeKey{from: dep, to: n.ID}] {
					errs = append(errs, fmt.Sprintf("%s: depends_on edge (%q -> %q) missing from graphStructure.edges", prefix, dep, n.ID))
				}
			}
		}
	}

	// 8. Validate every non-null column_config.action_id exists, is active & public,
	//    its parent ActionPackage exists and is active, and input_mapping / output_mapping
	//    conform to the action's inputParameterSchema and outputParameterSchema.
	for _, n := range nodes {
		if n.ColumnConfig == nil || n.ColumnConfig.ActionID == nil || strings.TrimSpace(*n.ColumnConfig.ActionID) == "" {
			continue
		}
		actionID := strings.TrimSpace(*n.ColumnConfig.ActionID)
		act, ok := state.Actions[actionID]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: node %q references unknown action_id %q", prefix, n.ID, actionID))
			continue
		}
		if !act.IsActive {
			errs = append(errs, fmt.Sprintf("%s: node %q references inactive action %q (%s)", prefix, n.ID, actionID, act.ActionKey))
		}
		if !act.IsPublic {
			errs = append(errs, fmt.Sprintf("%s: node %q references non-public action %q (%s)", prefix, n.ID, actionID, act.ActionKey))
		}
		pkg, pkgOK := state.Packages[act.PackageID]
		if !pkgOK {
			errs = append(errs, fmt.Sprintf("%s: node %q action %q references unknown packageId %q", prefix, n.ID, actionID, act.PackageID))
			continue
		}
		if !pkg.IsActive {
			errs = append(errs, fmt.Sprintf("%s: node %q action %q (%s) belongs to inactive package %q (%s)", prefix, n.ID, actionID, act.ActionKey, pkg.ID, pkg.PackageKey))
		}

		// InputParameterSchema check: keys must exist in schema properties, required params
		// must be mapped to non-empty values, and non-direct node references must exist.
		if len(act.InputProperties) > 0 {
			for paramName, mappedVal := range n.ColumnConfig.InputMapping {
				if !act.InputProperties[paramName] {
					errs = append(errs, fmt.Sprintf("%s: node %q action %q (%s) input_mapping key %q not in inputParameterSchema", prefix, n.ID, actionID, act.ActionKey, paramName))
					continue
				}
				if n.Type != "datasource" && !act.InputDirectFields[paramName] && !strings.Contains(mappedVal, "{{") && strings.TrimSpace(mappedVal) != "" && !nodeSet[mappedVal] {
					errs = append(errs, fmt.Sprintf("%s: node %q action %q (%s) input_mapping[%q] references unknown node %q", prefix, n.ID, actionID, act.ActionKey, paramName, mappedVal))
				}
			}
		}
		for _, reqParam := range act.InputRequired {
			val, exists := n.ColumnConfig.InputMapping[reqParam]
			if !exists || strings.TrimSpace(val) == "" {
				errs = append(errs, fmt.Sprintf("%s: node %q action %q (%s) missing required input_mapping parameter %q", prefix, n.ID, actionID, act.ActionKey, reqParam))
			}
		}

		// OutputParameterSchema check: every output_mapping key must exist in outputParameterSchema,
		// and its target node ID must exist in the template.
		if len(n.ColumnConfig.OutputMapping) > 0 {
			if len(act.OutputFields) > 0 {
				for outKey := range n.ColumnConfig.OutputMapping {
					if !act.OutputFields[outKey] {
						errs = append(errs, fmt.Sprintf("%s: node %q action %q (%s) output_mapping key %q not in outputParameterSchema", prefix, n.ID, actionID, act.ActionKey, outKey))
					}
				}
			}
			for outKey, targetNodeID := range n.ColumnConfig.OutputMapping {
				if strings.TrimSpace(targetNodeID) == "" || !nodeSet[targetNodeID] {
					errs = append(errs, fmt.Sprintf("%s: node %q output_mapping[%q] targets unknown node %q", prefix, n.ID, outKey, targetNodeID))
				}
			}
		}
	}

	// 9. Validate every AI processor column's prompt_config.model_id exists and is active in AIModel.
	for _, n := range nodes {
		isAI := n.ProcessorType == "ai" || (n.ColumnConfig != nil && n.ColumnConfig.PromptConfig != nil)
		if !isAI {
			continue
		}
		if n.ColumnConfig == nil || n.ColumnConfig.PromptConfig == nil || strings.TrimSpace(n.ColumnConfig.PromptConfig.ModelID) == "" {
			errs = append(errs, fmt.Sprintf("%s: AI processor node %q is missing prompt_config.model_id", prefix, n.ID))
			continue
		}
		modelID := strings.TrimSpace(n.ColumnConfig.PromptConfig.ModelID)
		model, ok := state.AIModels[modelID]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: AI processor node %q references unknown AIModel model_id %q", prefix, n.ID, modelID))
			continue
		}
		if !model.IsActive {
			errs = append(errs, fmt.Sprintf("%s: AI processor node %q references inactive AIModel %q (%s/%s)", prefix, n.ID, modelID, model.Provider, model.ModelKey))
		}
		if strings.EqualFold(strings.TrimSpace(n.DataType), "json") &&
			!strings.EqualFold(strings.TrimSpace(n.ColumnConfig.PromptConfig.OutputType), "json") {
			errs = append(errs, fmt.Sprintf("%s: AI processor node %q has data_type=json but prompt_config.output_type=%q (expected \"json\")", prefix, n.ID, n.ColumnConfig.PromptConfig.OutputType))
		}
	}

	// 10. Validate all {{node_id}} placeholder references in prompts, formulas, input_mapping,
	//     and http_endpoint (url, body, headers, query_params, path_params), plus run_conditions.
	for _, n := range nodes {
		if n.ColumnConfig != nil {
			if n.ColumnConfig.PromptConfig != nil {
				for _, ref := range extractTemplatePlaceholders(n.ColumnConfig.PromptConfig.UserPrompt) {
					if !nodeSet[ref] {
						errs = append(errs, fmt.Sprintf("%s: node %q prompt_config.user_prompt references unknown node {{%s}}", prefix, n.ID, ref))
					}
				}
				for _, ref := range extractTemplatePlaceholders(n.ColumnConfig.PromptConfig.SystemPrompt) {
					if !nodeSet[ref] {
						errs = append(errs, fmt.Sprintf("%s: node %q prompt_config.system_prompt references unknown node {{%s}}", prefix, n.ID, ref))
					}
				}
			}
			if n.ColumnConfig.Formula != "" {
				for _, ref := range extractTemplatePlaceholders(n.ColumnConfig.Formula) {
					if !nodeSet[ref] {
						errs = append(errs, fmt.Sprintf("%s: node %q formula references unknown node {{%s}}", prefix, n.ID, ref))
					}
				}
			}
			for paramName, val := range n.ColumnConfig.InputMapping {
				for _, ref := range extractTemplatePlaceholders(val) {
					if !nodeSet[ref] {
						errs = append(errs, fmt.Sprintf("%s: node %q input_mapping[%q] references unknown node {{%s}}", prefix, n.ID, paramName, ref))
					}
				}
			}
			if ep := n.ColumnConfig.HTTPEndpoint; ep != nil {
				for _, ref := range extractTemplatePlaceholders(ep.URL) {
					if !nodeSet[ref] {
						errs = append(errs, fmt.Sprintf("%s: node %q http_endpoint.url references unknown node {{%s}}", prefix, n.ID, ref))
					}
				}
				if len(ep.Body) > 0 {
					for _, ref := range extractTemplatePlaceholders(string(ep.Body)) {
						if !nodeSet[ref] {
							errs = append(errs, fmt.Sprintf("%s: node %q http_endpoint.body references unknown node {{%s}}", prefix, n.ID, ref))
						}
					}
				}
				for hKey, hVal := range ep.Headers {
					for _, ref := range extractTemplatePlaceholders(hVal) {
						if !nodeSet[ref] {
							errs = append(errs, fmt.Sprintf("%s: node %q http_endpoint.headers[%q] references unknown node {{%s}}", prefix, n.ID, hKey, ref))
						}
					}
				}
				for qKey, qVal := range ep.QueryParams {
					for _, ref := range extractTemplatePlaceholders(qVal) {
						if !nodeSet[ref] {
							errs = append(errs, fmt.Sprintf("%s: node %q http_endpoint.query_params[%q] references unknown node {{%s}}", prefix, n.ID, qKey, ref))
						}
					}
				}
				for pKey, pVal := range ep.PathParams {
					for _, ref := range extractTemplatePlaceholders(pVal) {
						if !nodeSet[ref] {
							errs = append(errs, fmt.Sprintf("%s: node %q http_endpoint.path_params[%q] references unknown node {{%s}}", prefix, n.ID, pKey, ref))
						}
					}
				}
			}
		}
		if n.RunSettings != nil && n.RunSettings.RunConditions != nil {
			for _, cid := range collectRunConditionColumnIDs(n.RunSettings.RunConditions) {
				if !nodeSet[cid] {
					errs = append(errs, fmt.Sprintf("%s: node %q run_conditions references unknown node %q", prefix, n.ID, cid))
				}
			}
		}
	}

	return errs
}

func validateCatalog(state *catalogState) []string {
	ids := make([]string, 0, len(state.Templates))
	for id := range state.Templates {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var allErrs []string
	for _, id := range ids {
		allErrs = append(allErrs, validateCatalogTemplate(state, state.Templates[id])...)
	}
	return allErrs
}

func loadSeedCatalog(t *testing.T, repoRoot string) *catalogState {
	t.Helper()
	state := newCatalogState()
	seedFiles := []string{
		filepath.Join(repoRoot, "db", "seeds", "0003_ai_models.sql"),
		filepath.Join(repoRoot, "db", "seeds", "0004_action_packages.sql"),
		filepath.Join(repoRoot, "db", "seeds", "0005_action_registry.sql"),
		filepath.Join(repoRoot, "db", "seeds", "0006_table_templates.sql"),
	}
	for _, f := range seedFiles {
		require.NoError(t, state.applySQLFile(f))
	}
	return state
}

func loadEffectiveCatalog(t *testing.T, repoRoot string) *catalogState {
	t.Helper()
	state := newCatalogState()
	for _, dir := range []string{"migrations", "seeds"} {
		files, err := filepath.Glob(filepath.Join(repoRoot, "db", dir, "00*.sql"))
		require.NoError(t, err)
		sort.Strings(files)
		require.NotEmpty(t, files, "expected db/%s/00*.sql files", dir)
		for _, file := range files {
			require.NoError(t, state.applySQLFile(file))
		}
	}
	return state
}

func TestTemplateCatalogValidator_CatchesDirtySeed(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadSeedCatalog(t, repoRoot)

	require.NotEmpty(t, state.Packages, "expected seeded ActionPackage rows")
	require.NotEmpty(t, state.Actions, "expected seeded ActionRegistry rows")
	require.NotEmpty(t, state.Templates, "expected seeded TableTemplate rows")

	const dirtySeedID = "019adea5-f652-7a4d-b7f7-1d1641fd0d9c"
	dirtyTmpl, ok := state.Templates[dirtySeedID]
	require.True(t, ok, "expected dirty seed template %s in 0006_table_templates.sql", dirtySeedID)
	// The seed ships this template inactive and deleted (see 0021); force it live so the
	// validator still proves it catches the dirty copy.
	require.False(t, dirtyTmpl.IsActive && !dirtyTmpl.IsDeleted, "dirty seed template %s must not ship active", dirtySeedID)
	forced := *dirtyTmpl
	forced.IsActive, forced.IsDeleted = true, false

	errs := validateCatalogTemplate(state, &forced)
	require.NotEmpty(t, errs, "validator must catch dirty copy in seed template %s", dirtySeedID)
	joined := strings.Join(errs, "\n")
	for _, marker := range dirtyTemplateMarkers {
		require.Contains(t, joined, marker, "validator must report dirty marker %q on %s", marker, dirtySeedID)
	}

	// Verify the second seed template referencing an inactive action + inactive package is also caught.
	const championSeedID = "019adec9-4904-75ca-8736-3f6cf564b933"
	champTmpl, ok := state.Templates[championSeedID]
	require.True(t, ok, "expected seed template %s in 0006_table_templates.sql", championSeedID)
	champErrs := validateCatalogTemplate(state, champTmpl)
	require.NotEmpty(t, champErrs, "validator must catch inactive action/package in seed template %s", championSeedID)
	champJoined := strings.Join(champErrs, "\n")
	require.Contains(t, champJoined, "inactive action")
	require.Contains(t, champJoined, "non-public action")
	require.Contains(t, champJoined, "inactive package")
}

func TestTemplateCatalogValidator_DetectsCyclesAndInactiveActions(t *testing.T) {
	baseState := func() *catalogState {
		s := newCatalogState()
		s.AIModels["model-good"] = &catalogAIModel{ID: "model-good", Provider: "openrouter", ModelKey: "openai/gpt-4o-mini", IsActive: true}
		s.Packages["pkg-active"] = &catalogPackage{ID: "pkg-active", PackageKey: "active-pkg", IsActive: true}
		s.Packages["pkg-inactive"] = &catalogPackage{ID: "pkg-inactive", PackageKey: "inactive-pkg", IsActive: false}
		s.Actions["act-good"] = &catalogAction{ID: "act-good", ActionKey: "good-action", PackageID: "pkg-active", IsActive: true, IsPublic: true}
		s.Actions["act-inactive"] = &catalogAction{ID: "act-inactive", ActionKey: "inactive-action", PackageID: "pkg-active", IsActive: false, IsPublic: true}
		s.Actions["act-private"] = &catalogAction{ID: "act-private", ActionKey: "private-action", PackageID: "pkg-active", IsActive: true, IsPublic: false}
		s.Actions["act-dead-pkg"] = &catalogAction{ID: "act-dead-pkg", ActionKey: "dead-pkg-action", PackageID: "pkg-inactive", IsActive: true, IsPublic: true}
		return s
	}

	validTemplate := func() *catalogTemplate {
		return &catalogTemplate{
			ID:             "tmpl-valid",
			TemplateKey:    "clean-enrichment-pipeline",
			TemplateName:   "Clean Enrichment Pipeline",
			Description:    "Enriches accounts from a domain column.",
			Category:       "Enrichment",
			UseCase:        "Enrich B2B accounts from company domains.",
			Nodes:          `[{"id":"domain","name":"Domain","type":"static","is_input":true,"data_type":"text","run_settings":{"depends_on":[]}},{"id":"enriched","name":"Enriched","type":"processor","is_input":false,"data_type":"text","run_settings":{"depends_on":["domain"]},"column_config":{"action_id":"act-good"}}]`,
			Metadata:       `{"name":"Clean Enrichment Pipeline","version":1}`,
			GraphStructure: `{"type":"graph","nodes":[{"id":"domain"},{"id":"enriched"}],"edges":[{"from":"domain","to":"enriched"}]}`,
			IsActive:       true,
			IsDeleted:      false,
		}
	}

	t.Run("valid template passes", func(t *testing.T) {
		errs := validateCatalogTemplate(baseState(), validTemplate())
		require.Empty(t, errs)
	})

	t.Run("inactive or deleted template is skipped", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.IsActive = false
		tmpl.TemplateName = "Mobile Number 3"
		require.Empty(t, validateCatalogTemplate(baseState(), tmpl))

		tmpl2 := validTemplate()
		tmpl2.IsDeleted = true
		tmpl2.Nodes = "not-json"
		require.Empty(t, validateCatalogTemplate(baseState(), tmpl2))
	})

	t.Run("detects 2-node DAG cycle", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"a","type":"processor","run_settings":{"depends_on":["b"]}},{"id":"b","type":"processor","run_settings":{"depends_on":["a"]}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), "DAG contains a cycle")
	})

	t.Run("detects self-cycle", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"a","type":"processor","run_settings":{"depends_on":["a"]}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		joined := strings.Join(errs, "\n")
		require.Contains(t, joined, "self-cycle")
		require.Contains(t, joined, "DAG contains a cycle")
	})

	t.Run("detects missing depends_on node", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"a","type":"processor","run_settings":{"depends_on":["ghost_node"]}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), `depends_on non-existent node "ghost_node"`)
	})

	t.Run("detects unknown action_id", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"a","type":"processor","column_config":{"action_id":"missing-action"}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), `unknown action_id "missing-action"`)
	})

	t.Run("detects inactive action_id", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"a","type":"processor","column_config":{"action_id":"act-inactive"}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), "inactive action")
	})

	t.Run("detects non-public action_id (isPublic=false)", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"a","type":"processor","column_config":{"action_id":"act-private"}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), "non-public action")
	})

	t.Run("detects inactive parent ActionPackage", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"a","type":"processor","column_config":{"action_id":"act-dead-pkg"}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), "inactive package")
	})

	t.Run("detects invalid nodes and graphStructure JSON", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `{not valid array`
		tmpl.GraphStructure = `[1,2,3]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		joined := strings.Join(errs, "\n")
		require.Contains(t, joined, "graphStructure is not a valid JSON object")
		require.Contains(t, joined, "nodes is not a valid JSON array")
	})

	t.Run("detects graphStructure node and edge mismatch", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.GraphStructure = `{"type":"graph","nodes":[{"id":"domain"},{"id":"ghost"}],"edges":[]}`
		errs := validateCatalogTemplate(baseState(), tmpl)
		joined := strings.Join(errs, "\n")
		require.Contains(t, joined, `graphStructure.nodes contains unknown node "ghost"`)
		require.Contains(t, joined, `node "enriched" missing from graphStructure.nodes`)
		require.Contains(t, joined, `depends_on edge ("domain" -> "enriched") missing from graphStructure.edges`)
	})

	t.Run("detects unknown AIModel model_id on AI processor node", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"enriched","type":"processor","processor_type":"ai","run_settings":{"depends_on":["domain"]},"column_config":{"prompt_config":{"model_id":"missing-model"}}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), `unknown AIModel model_id "missing-model"`)
	})

	t.Run("detects inactive AIModel model_id on AI processor node", func(t *testing.T) {
		s := baseState()
		s.AIModels["model-dead"] = &catalogAIModel{ID: "model-dead", Provider: "openai", ModelKey: "gpt-4o", IsActive: false}
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"enriched","type":"processor","processor_type":"ai","run_settings":{"depends_on":["domain"]},"column_config":{"prompt_config":{"model_id":"model-dead","user_prompt":"Summarize {{domain}}"}}}]`
		errs := validateCatalogTemplate(s, tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), `inactive AIModel "model-dead"`)
	})

	t.Run("detects json AI processor node with non-json output_type", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"enriched","type":"processor","processor_type":"ai","data_type":"json","run_settings":{"depends_on":["domain"]},"column_config":{"prompt_config":{"model_id":"model-good","user_prompt":"Return JSON for {{domain}}","output_type":"text"}}}]`
		errs := validateCatalogTemplate(baseState(), tmpl)
		require.NotEmpty(t, errs)
		require.Contains(t, strings.Join(errs, "\n"), `has data_type=json but prompt_config.output_type="text"`)
	})

	t.Run("detects input_mapping schema mismatches and missing required inputs", func(t *testing.T) {
		s := baseState()
		s.Actions["act-schema"] = &catalogAction{
			ID:                "act-schema",
			ActionKey:         "schema-action",
			PackageID:         "pkg-active",
			IsActive:          true,
			IsPublic:          true,
			InputProperties:   map[string]bool{"email": true, "mode": true, "optional_note": true},
			InputRequired:     []string{"email", "mode"},
			InputDirectFields: map[string]bool{"mode": true},
			OutputFields:      map[string]bool{"status": true, "profile_url": true},
		}
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"enriched","type":"processor","run_settings":{"depends_on":["domain"]},"column_config":{"action_id":"act-schema","input_mapping":{"bad_key":"domain","email":"   "},"output_mapping":{"status":"enriched"}}}]`
		errs := validateCatalogTemplate(s, tmpl)
		joined := strings.Join(errs, "\n")
		require.Contains(t, joined, `input_mapping key "bad_key" not in inputParameterSchema`)
		require.Contains(t, joined, `missing required input_mapping parameter "email"`)
		require.Contains(t, joined, `missing required input_mapping parameter "mode"`)
	})

	t.Run("detects invalid bare input_mapping node reference for non-direct fields", func(t *testing.T) {
		s := baseState()
		s.Actions["act-schema"] = &catalogAction{
			ID:                "act-schema",
			ActionKey:         "schema-action",
			PackageID:         "pkg-active",
			IsActive:          true,
			IsPublic:          true,
			InputProperties:   map[string]bool{"email": true, "mode": true},
			InputRequired:     []string{"email", "mode"},
			InputDirectFields: map[string]bool{"mode": true},
		}
		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"enriched","type":"processor","run_settings":{"depends_on":["domain"]},"column_config":{"action_id":"act-schema","input_mapping":{"email":"ghost_col","mode":"literal_mode"}}}]`
		errs := validateCatalogTemplate(s, tmpl)
		joined := strings.Join(errs, "\n")
		require.Contains(t, joined, `input_mapping["email"] references unknown node "ghost_col"`)
		require.NotContains(t, joined, `literal_mode`)
	})

	t.Run("detects output_mapping key not in outputParameterSchema (array and JSON Schema)", func(t *testing.T) {
		s := baseState()
		s.Actions["act-arr"] = &catalogAction{
			ID:           "act-arr",
			ActionKey:    "arr-action",
			PackageID:    "pkg-active",
			IsActive:     true,
			IsPublic:     true,
			OutputFields: parseActionOutputSchema(`[{"name":"linkedin_profile_url","type":"string"}]`),
		}
		s.Actions["act-jsonschema"] = &catalogAction{
			ID:           "act-jsonschema",
			ActionKey:    "jsonschema-action",
			PackageID:    "pkg-active",
			IsActive:     true,
			IsPublic:     true,
			OutputFields: parseActionOutputSchema(`{"type":"array","items":{"type":"object","properties":{"company_name":{"type":"string"}}}}`),
		}

		tmpl := validTemplate()
		tmpl.Nodes = `[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"enriched","type":"processor","run_settings":{"depends_on":["domain"]},"column_config":{"action_id":"act-arr","output_mapping":{"linkedin_url":"enriched"}}}]`
		errs := validateCatalogTemplate(s, tmpl)
		require.Contains(t, strings.Join(errs, "\n"), `output_mapping key "linkedin_url" not in outputParameterSchema`)

		tmpl2 := validTemplate()
		tmpl2.Nodes = `[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"enriched","type":"processor","run_settings":{"depends_on":["domain"]},"column_config":{"action_id":"act-jsonschema","output_mapping":{"company_name":"enriched"}}}]`
		require.Empty(t, validateCatalogTemplate(s, tmpl2))
	})

	t.Run("detects unresolved {{node_id}} placeholders in prompts, formula, input_mapping, and http_endpoint", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Nodes = `[
			{"id":"domain","type":"static","run_settings":{"depends_on":[]}},
			{"id":"ai_col","type":"processor","processor_type":"ai","run_settings":{"depends_on":["domain"]},"column_config":{"prompt_config":{"model_id":"model-good","system_prompt":"Use {{ghost_sys}}","user_prompt":"Analyze {{ghost_user}}"}}},
			{"id":"formula_col","type":"derived","run_settings":{"depends_on":["domain"]},"column_config":{"formula":"LOWER({{ghost_formula}})"}},
			{"id":"act_col","type":"processor","run_settings":{"depends_on":["domain"]},"column_config":{"action_id":"act-good","input_mapping":{"q":"{{ghost_input}}"}}},
			{"id":"http_col","type":"processor","processor_type":"http_endpoint","run_settings":{"depends_on":["domain"]},"column_config":{"http_endpoint":{"url":"https://api.example.com/{{ghost_url}}","method":"POST","body":{"k":"{{ghost_body}}"},"headers":{"X-Id":"{{ghost_hdr}}"},"query_params":{"q":"{{ghost_qp}}"},"path_params":{"id":"{{ghost_pp}}"}}}}
		]`
		tmpl.GraphStructure = `{"type":"graph","nodes":[{"id":"domain"},{"id":"ai_col"},{"id":"formula_col"},{"id":"act_col"},{"id":"http_col"}],"edges":[{"from":"domain","to":"ai_col"},{"from":"domain","to":"formula_col"},{"from":"domain","to":"act_col"},{"from":"domain","to":"http_col"}]}`
		errs := validateCatalogTemplate(baseState(), tmpl)
		joined := strings.Join(errs, "\n")
		require.Contains(t, joined, `prompt_config.system_prompt references unknown node {{ghost_sys}}`)
		require.Contains(t, joined, `prompt_config.user_prompt references unknown node {{ghost_user}}`)
		require.Contains(t, joined, `formula references unknown node {{ghost_formula}}`)
		require.Contains(t, joined, `input_mapping["q"] references unknown node {{ghost_input}}`)
		require.Contains(t, joined, `http_endpoint.url references unknown node {{ghost_url}}`)
		require.Contains(t, joined, `http_endpoint.body references unknown node {{ghost_body}}`)
		require.Contains(t, joined, `http_endpoint.headers["X-Id"] references unknown node {{ghost_hdr}}`)
		require.Contains(t, joined, `http_endpoint.query_params["q"] references unknown node {{ghost_qp}}`)
		require.Contains(t, joined, `http_endpoint.path_params["id"] references unknown node {{ghost_pp}}`)
	})

	t.Run("detects empty required fields and dirty markers", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Description = "   "
		tmpl.UseCase = "Use 2 this template"
		errs := validateCatalogTemplate(baseState(), tmpl)
		joined := strings.Join(errs, "\n")
		require.Contains(t, joined, `required field "description" is empty`)
		require.Contains(t, joined, `dirty test marker "Use 2"`)
	})

	t.Run("detects empty and null metadata", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			meta    string
			wantErr string
		}{
			{name: "empty string", meta: "   ", wantErr: "metadata is empty"},
			{name: "json null", meta: "null", wantErr: "metadata is not a valid JSON object"},
			{name: "json array", meta: "[]", wantErr: "metadata is not a valid JSON object"},
		} {
			tmpl := validTemplate()
			tmpl.Metadata = tc.meta
			errs := validateCatalogTemplate(baseState(), tmpl)
			require.NotEmpty(t, errs, "expected error for metadata case %s", tc.name)
			require.Contains(t, strings.Join(errs, "\n"), tc.wantErr)
		}
	})

	t.Run("INSERT defaults omitted isActive/isPublic to true and isDeleted to false", func(t *testing.T) {
		s := newCatalogState()
		sql := `
INSERT INTO public."ActionPackage" (id, "packageKey")
VALUES ('pkg-default', 'default-pkg') ON CONFLICT DO NOTHING;

INSERT INTO public."ActionRegistry" (id, "actionKey", "packageId")
VALUES ('act-default', 'default-action', 'pkg-default') ON CONFLICT DO NOTHING;

INSERT INTO public."TableTemplate" (id, "templateKey", "templateName", description, category, "useCase", nodes, metadata, "graphStructure")
VALUES (
  'tmpl-default',
  'default-template',
  'Default Template',
  'Uses PostgreSQL column defaults for isActive and isDeleted.',
  'Enrichment',
  'Enrich leads with default flags.',
  '[{"id":"domain","type":"static","run_settings":{"depends_on":[]}},{"id":"out","type":"processor","run_settings":{"depends_on":["domain"]},"column_config":{"action_id":"act-default"}}]'::jsonb,
  '{"name":"Default Template","version":1}'::jsonb,
  '{"type":"graph","nodes":[{"id":"domain"},{"id":"out"}],"edges":[{"from":"domain","to":"out"}]}'::jsonb
) ON CONFLICT DO NOTHING;
`
		require.NoError(t, s.applySQL(sql, "defaults-fixture.sql"))

		pkg := s.Packages["pkg-default"]
		require.NotNil(t, pkg)
		require.True(t, pkg.IsActive, "omitted ActionPackage.isActive must default to true")

		act := s.Actions["act-default"]
		require.NotNil(t, act)
		require.True(t, act.IsActive, "omitted ActionRegistry.isActive must default to true")
		require.True(t, act.IsPublic, "omitted ActionRegistry.isPublic must default to true")

		tmpl := s.Templates["tmpl-default"]
		require.NotNil(t, tmpl)
		require.True(t, tmpl.IsActive, "omitted TableTemplate.isActive must default to true")
		require.False(t, tmpl.IsDeleted, "omitted TableTemplate.isDeleted must default to false")

		require.Empty(t, validateCatalog(s))
	})
}

func TestTemplateCatalogLoader_AppliesMigrations(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	pkgByKey := make(map[string]*catalogPackage, len(state.Packages))
	for _, p := range state.Packages {
		pkgByKey[p.PackageKey] = p
	}
	actByKey := make(map[string]*catalogAction, len(state.Actions))
	for _, a := range state.Actions {
		actByKey[a.ActionKey] = a
	}

	// Verify 0018_ws3_lemlist_and_seed_hygiene.sql updates are applied.
	require.NotNil(t, pkgByKey["lemlist-package"])
	require.True(t, pkgByKey["lemlist-package"].IsActive, "0018 must activate lemlist-package")
	require.NotNil(t, pkgByKey["ApifyPackage"])
	require.False(t, pkgByKey["ApifyPackage"].IsActive, "0018 must deactivate ApifyPackage")
	require.NotNil(t, pkgByKey["CustomFunctionsPackage"])
	require.True(t, pkgByKey["CustomFunctionsPackage"].IsActive, "0018 must activate CustomFunctionsPackage")
	require.NotNil(t, actByKey["lemlist-create-lead-in-campaign"])
	require.True(t, actByKey["lemlist-create-lead-in-campaign"].IsActive)
	require.True(t, actByKey["lemlist-create-lead-in-campaign"].IsPublic)

	// Verify 0019_ws2_native_attio_gong_slack.sql inserts are applied.
	for _, key := range []string{"attio-package", "gong-package", "slack-package"} {
		require.NotNil(t, pkgByKey[key], "0019 must insert %s", key)
		require.True(t, pkgByKey[key].IsActive, "0019 package %s must be active", key)
	}
	require.NotNil(t, actByKey["attio-assert-record"])
	require.True(t, actByKey["attio-assert-record"].IsActive)
	require.True(t, actByKey["attio-assert-record"].IsPublic)

	// Verify 0020_ws2_native_intercom_and_sheets.sql updates/inserts are applied.
	for _, key := range []string{"IntercomPackage", "google-sheets-package"} {
		require.NotNil(t, pkgByKey[key], "0020 must ensure %s is present", key)
		require.True(t, pkgByKey[key].IsActive, "0020 package %s must be active", key)
	}
}

func TestTemplateCatalog_EffectiveStateClean(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	require.NotEmpty(t, state.AIModels, "effective catalog must contain AIModel rows")
	require.NotEmpty(t, state.Packages, "effective catalog must contain ActionPackage rows")
	require.NotEmpty(t, state.Actions, "effective catalog must contain ActionRegistry rows")

	const dirtySeedID = "019adea5-f652-7a4d-b7f7-1d1641fd0d9c"
	dirtyTmpl, ok := state.Templates[dirtySeedID]
	require.True(t, ok, "expected corrupted seed template %s in catalog state", dirtySeedID)
	require.True(t, !dirtyTmpl.IsActive || dirtyTmpl.IsDeleted,
		"corrupted seed template %s must be inactive or deleted in effective catalog", dirtySeedID)

	activeCount := 0
	activeByKey := make(map[string]*catalogTemplate, len(state.Templates))
	for _, tmpl := range state.Templates {
		if tmpl.IsActive && !tmpl.IsDeleted {
			activeCount++
			activeByKey[tmpl.TemplateKey] = tmpl
		}
	}
	require.GreaterOrEqual(t, activeCount, 53, "effective catalog must contain at least 53 active TableTemplates (22 Wave 1 + 11 Wave 2 + 20 Wave 3; PageSpeed, Maps pitches and YouTube insights are off)")
	for _, key := range []string{
		"ecom-seo-ads-prospecting-pagespeed-http",
		"google-maps-local-businesses-sales-pitches",
		"youtube-video-transcripts-ai-insights",
	} {
		_, active := activeByKey[key]
		require.False(t, active, "template %q cannot produce output on RichAPI and must be inactive", key)
	}

	wave2Keys := []string{
		"salesforce-crm-reengagement-table",
		"salesforce-generate-leads-from-closed-deals",
		"sync-hubspot-to-salesforce",
		"gong-transcripts-salesforce-update",
		"automate-account-research-google-docs-slack",
		"enrich-new-intercom-support-tickets",
		"automate-qa-intercom-support-tickets",
		"automate-intercom-help-article-drafts",
		"enrich-classify-route-typeform-leads",
		"score-typeform-submissions-personalized-followup",
		"recruit-github-contributors-rest-http",
	}
	for _, key := range wave2Keys {
		tmpl, ok := activeByKey[key]
		require.True(t, ok, "Wave 2 template key %q must exist and be active in the effective catalog", key)
		require.NotNil(t, tmpl)
	}

	wave3Keys := []string{
		"convert-personal-emails-to-work-emails",
		"find-key-decision-makers-from-website",
		"find-champions-at-target-accounts",
		"find-smb-contacts-and-write-compliment",
		"company-names-to-clean-domains",
		"contact-companies-of-former-employees",
		"personalize-outbound-to-former-bosses",
		"find-recently-hired-decision-makers",
		"warm-intros-through-close-contacts",
		"open-roles-and-headcount-from-company-url",
		"personalize-emails-by-target-personas",
		"personalize-emails-by-company-icp",
		"personalize-outbound-by-prospect-challenges",
		"personalize-b2b-outreach-by-tech-stack-sentiment",
		"write-permissionless-value-messages-b2b-saas",
		"extract-competitor-top-customers-from-url",
		"find-company-lookalikes-from-hubspot",
		"find-company-funding-stage-and-investors",
		"find-retail-companies-active-promotions",
		"ecommerce-product-pricing-icp-qualifier",
	}
	for _, key := range wave3Keys {
		tmpl, ok := activeByKey[key]
		require.True(t, ok, "Wave 3 template key %q must exist and be active in the effective catalog", key)
		require.NotNil(t, tmpl)
	}

	// Every active template must pass the enum check clone runs, or "Use template" fails.
	for key, tmpl := range activeByKey {
		var parsedNodes []Node
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &parsedNodes), "template %q nodes must unmarshal into []Node", key)
		enumRes := &ValidationResult{}
		validateNodeEnumValuesForClone(parsedNodes, enumRes)
		require.False(t, enumRes.HasErrors(), "template %q failed clone enum validation: %s", key, enumRes.Error())
	}

	errs := validateCatalog(state)
	require.Empty(t, errs, "effective active TableTemplate catalog has integrity errors:\n%s", strings.Join(errs, "\n"))
}

func TestTemplateCatalog_ActionAndTemplateQARegressions(t *testing.T) {
	repoRoot := findRepoRoot(t)
	seedState := loadSeedCatalog(t, repoRoot)
	effectiveState := loadEffectiveCatalog(t, repoRoot)

	allowedOpenRouterModels := map[string]bool{
		"b1a2c3d4-e5f6-7890-abcd-600000000001": true,
		"b1a2c3d4-e5f6-7890-abcd-600000000002": true,
	}

	// 1. Every active template AI node must use an OpenRouter model ID, and every JSON AI node
	//    must specify prompt_config.output_type = "json".
	aiNodeCount := 0
	jsonAINodeCount := 0
	var foundBreakEvenFormula string
	for _, tmpl := range effectiveState.Templates {
		if !tmpl.IsActive || tmpl.IsDeleted {
			continue
		}
		var nodes []struct {
			Node
			ProcessorType string `json:"processor_type,omitempty"`
		}
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &nodes), "template %s nodes JSON", tmpl.TemplateKey)
		for _, n := range nodes {
			if tmpl.TemplateKey == "ecommerce-product-pricing-icp-qualifier" && n.ID == "units_needed_to_break_even" && n.ColumnConfig != nil {
				foundBreakEvenFormula = n.ColumnConfig.Formula
			}
			isAI := n.ProcessorType == "ai" || (n.ColumnConfig != nil && n.ColumnConfig.PromptConfig != nil)
			if !isAI {
				continue
			}
			aiNodeCount++
			require.NotNil(t, n.ColumnConfig, "template %s node %s missing column_config", tmpl.TemplateKey, n.ID)
			require.NotNil(t, n.ColumnConfig.PromptConfig, "template %s node %s missing prompt_config", tmpl.TemplateKey, n.ID)
			modelID := strings.TrimSpace(n.ColumnConfig.PromptConfig.ModelID)
			require.True(t, allowedOpenRouterModels[modelID],
				"template %s node %s must use an OpenRouter model_id (got %q)", tmpl.TemplateKey, n.ID, modelID)

			if strings.EqualFold(strings.TrimSpace(n.DataType), "json") {
				jsonAINodeCount++
				require.Equal(t, "json", strings.TrimSpace(n.ColumnConfig.PromptConfig.OutputType),
					"template %s node %s has data_type=json and must set prompt_config.output_type=\"json\"", tmpl.TemplateKey, n.ID)
			}
		}
	}
	require.Greater(t, aiNodeCount, 0, "expected at least one AI node across active templates")
	require.Greater(t, jsonAINodeCount, 0, "expected at least one JSON AI node across active templates")
	require.Equal(t, `IF(COALESCE({{unit_price_usd}}, 0) > 0, CEIL(COALESCE({{service_price_usd}}, 0) / {{unit_price_usd}}), "")`, foundBreakEvenFormula)

	// 2. No active action in 0005_action_registry.sql may have modulo-50 or modulo-25 limit regexes.
	moduloLimitPatterns := []string{"00|50", "25|50|75"}
	var checkedActions int
	for _, act := range seedState.Actions {
		if !act.IsActive {
			continue
		}
		checkedActions++
		trimmed := unwrapDoubleEncodedJSON(act.InputSchemaRaw)
		if trimmed == "" || !strings.HasPrefix(trimmed, "[") {
			continue
		}
		var params []map[string]any
		require.NoError(t, json.Unmarshal([]byte(trimmed), &params), "action %s (%s) inputParameterSchema must be valid JSON", act.ActionKey, act.ID)
		for _, p := range params {
			name, _ := p["name"].(string)
			pattern, _ := p["pattern"].(string)
			if name == "limit" && pattern != "" {
				for _, bad := range moduloLimitPatterns {
					require.NotContains(t, pattern, bad,
						"active action %s (%s) limit param must not enforce modulo pattern %q", act.ActionKey, act.ID, pattern)
				}
			}
			if act.ActionKey == "texau-profile-posts" && name == "limit" {
				require.Equal(t, `^[1-9]\d*$`, pattern)
				require.Equal(t, float64(50), p["defaultValue"])
			}
			if (act.ActionKey == "texau-web-pixels" || act.ActionKey == "texau-get-web-meta-tags") && name == "url" {
				re, err := regexp.Compile(pattern)
				require.NoError(t, err, "action %s url pattern must compile", act.ActionKey)
				require.True(t, re.MatchString("https://stripe.com/pricing"), "action %s url pattern must accept path URLs", act.ActionKey)
				require.True(t, re.MatchString("https://stripe.com/"), "action %s url pattern must accept trailing slash URLs", act.ActionKey)
			}
		}
	}
	require.Greater(t, checkedActions, 0, "expected active actions in 0005_action_registry.sql")
}

func TestActionCatalog_JSONArrayIndex(t *testing.T) {
	env := map[string]any{"params": []any{"campaign_id", "lead_id"}}
	for _, tc := range []struct {
		expr string
		want any
	}{
		{`"params"->0`, "campaign_id"},
		{`"params"->>1`, "lead_id"},
		{`"params"->-1`, "lead_id"},
		{`"params"->2`, nil},
	} {
		got, ok := evalSQLExpr(tc.expr, env, true)
		require.True(t, ok, tc.expr)
		require.Equal(t, tc.want, got, tc.expr)
	}
}

// Every template node whose action lists results (isProcessorMultiOutput) must say whether the
// results become new rows or stay in one cell, so a new list action cannot silently default.
func TestTemplateCatalog_MultiOutputNodesSetExpandResults(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	// Enrichments keep one cell; people, place, comment and call lists keep creating rows.
	// Job search depends on the template: false with a company input, true without one.
	wantByAction := map[string]bool{
		"texau-search-bing":                       false,
		"texau-web-tech-stack":                    false,
		"texau-web-emails":                        false,
		"texau-get-web-json-ld":                   false,
		"gong-get-call-transcript":                false,
		"texau-profile-posts":                     false,
		"texau-lead-search":                       true,
		"texau-google-maps-places-scraper-sync":   true,
		"texau-post-comments":                     true,
		"texau-linkedin-company-employees-search": true,
		"gong-get-calls-extensive":                true,
	}

	checked := 0
	for _, tmpl := range state.Templates {
		if !tmpl.IsActive || tmpl.IsDeleted {
			continue
		}
		var nodes []Node
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &nodes), "template %s nodes JSON", tmpl.TemplateKey)
		for _, n := range nodes {
			if n.ColumnConfig == nil || n.ColumnConfig.ActionID == nil {
				continue
			}
			act := state.Actions[*n.ColumnConfig.ActionID]
			if act == nil || !act.IsMultiOutput {
				continue
			}
			checked++
			where := fmt.Sprintf("template %s node %s (%s)", tmpl.TemplateKey, n.ID, act.ActionKey)
			if n.ColumnConfig.ExpandResults == nil {
				t.Errorf("%s: list action must set column_config.expand_results", where)
				continue
			}
			want, known := wantByAction[act.ActionKey]
			if act.ActionKey == "texau-linkedin-job-search" {
				_, hasCompany := n.ColumnConfig.InputMapping["company"]
				want, known = !hasCompany, true
			}
			if known && *n.ColumnConfig.ExpandResults != want {
				t.Errorf("%s: expand_results = %v, want %v", where, *n.ColumnConfig.ExpandResults, want)
			}
		}
	}
	require.GreaterOrEqual(t, checked, 51, "expected the catalog's list-action template nodes to be found")
}

// An optional enrichment (search, tech stack, JSON-LD, meta tags, sitemap, job search, email checks,
// rare company fields) must not block the AI step that reads it: the prompt reads it as {{col?}},
// the system prompt says to skip an empty section, and the plain placeholder stays for required
// inputs. depends_on is left alone because it only orders runs; the optional marker lets an empty
// or failed dependency through.
func TestTemplateCatalog_OptionalEnrichmentsDoNotBlockAIStep(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	type want struct {
		template, node string
		optional       []string
		required       []string
	}
	wants := []want{
		{"automate-account-research-google-docs-slack", "account_brief", []string{"recent_news"}, []string{"company_name", "company_data", "website_copy"}},
		{"automated-pre-call-research-for-aes", "pre_call_brief", []string{"recent_news"}, []string{"profile_data", "company_data"}},
		{"company-names-to-clean-domains", "verified_domain", []string{"verification_search"}, []string{"company_name", "normalized_name", "clean_domain", "resolved_url"}},
		{"draft-outbound-email-5-unique-personas", "persona_emails", []string{"website_intel"}, []string{"company_name", "product_pitch", "company_data"}},
		{"ecommerce-product-pricing-icp-qualifier", "unit_price_usd", []string{"json_ld_data"}, []string{"storefront_copy"}},
		{"ecommerce-product-pricing-icp-qualifier", "store_icp_profile", []string{"json_ld_data"}, []string{"clean_domain", "storefront_copy"}},
		{"enrich-account-list-fundraising-investors", "fundraising_summary", []string{"funding_results"}, []string{"company_name", "company_data"}},
		{"enrich-classify-route-typeform-leads", "lead_tier", []string{"email_status"}, []string{"full_name", "respondent_email", "profile_data", "company_data", "use_case_answer"}},
		{"enterprise-rfp-account-dossier", "exec_brief", []string{"news_search"}, []string{"company_name", "site_copy"}},
		{"extract-competitor-top-customers-from-url", "extracted_customers", []string{"customer_sitemap_urls", "customer_web_search"}, []string{"clean_domain", "homepage_copy"}},
		{"find-champions-at-target-accounts", "account_insights", []string{"revenue_and_customers_search"}, []string{"clean_domain", "company_data", "website_copy"}},
		{"find-company-funding-stage-and-investors", "funding_intelligence_brief", []string{"last_funding_type", "crunchbase_url", "funding_news"}, []string{"company_name", "clean_domain"}},
		{"find-company-lookalikes-from-hubspot", "lookalike_companies", []string{"lookalike_search"}, []string{"seed_company_name", "seed_company_industry", "company_enrichment"}},
		{"find-recently-hired-decision-makers", "new_hire_outreach", []string{"job_start_date", "email_status"}, []string{"target_title", "company_domain", "candidate_profile"}},
		{"find-retail-companies-active-promotions", "active_promotions_summary", []string{"tech_stack", "peer_retailers"}, []string{"company_name", "clean_domain", "storefront_copy", "target_competitor_tech", "uses_target_tech"}},
		{"find-smb-contacts-and-write-compliment", "smb_compliment", []string{"meta_tags"}, []string{"company_name", "website_copy"}},
		{"icp-competitive-intelligence-briefs", "ci_brief", []string{"website_intel", "recent_news"}, []string{"company_name", "company_data"}},
		{"identify-website-visitors-rb2b-warm-outbound", "warm_outreach_email", []string{"captured_url", "profile_data", "company_data"}, []string{"first_name"}},
		{"local-agency-audit-and-pitch", "audit_pitch", []string{"meta_description"}, []string{"business_name", "website_url"}},
		{"open-roles-and-headcount-from-company-url", "hiring_velocity_brief", []string{"staff_total", "open_roles"}, []string{"company_name", "clean_domain", "department_keyword"}},
		{"personalize-b2b-outreach-by-tech-stack-sentiment", "tech_sentiment", []string{"recent_posts"}, []string{"prospect_summary", "uses_target_tech", "tech_stack"}},
		{"personalize-b2b-outreach-by-tech-stack-sentiment", "tailored_outreach", []string{"tech_stack"}, []string{"tech_sentiment", "prospect_summary"}},
		{"personalize-emails-by-company-icp", "icp_and_proof_points", []string{"meta_tags"}, []string{"company_name", "website_copy"}},
		{"personalize-emails-press-customers-jobs", "signal_email", []string{"press_clips", "open_jobs"}, []string{"first_name", "company_name", "website_copy"}},
		{"personalize-outbound-by-prospect-challenges", "prospect_challenges", []string{"industry_search"}, []string{"prospect_profile", "clean_domain", "website_copy", "your_solution_focus"}},
		{"salesforce-crm-reengagement-table", "reengagement_fit", []string{"recent_news"}, []string{"sf_record", "last_activity_date", "profile_data", "company_data"}},
		{"salesforce-crm-reengagement-table", "reengagement_payload", []string{"recent_news"}, []string{"contact_email", "profile_data", "company_data", "reengagement_fit"}},
		{"score-typeform-submissions-personalized-followup", "intent_tier", []string{"email_status"}, []string{"first_name", "last_name", "respondent_email", "company_data", "form_responses"}},
		{"warm-intros-through-close-contacts", "icp_fit_verdict", []string{"account_research"}, []string{"previous_company_name", "icp_criteria"}},
		{"web-traffic-seo-intelligence-enrichment", "seo_scorecard", []string{"meta_tags", "website_intel"}, []string{"clean_domain", "sitemap_urls"}},
		{"webhook-inbound-lead-scoring-router", "icp_score", []string{"is_personal", "email_status"}, []string{"signup_email", "company_name"}},
		{"write-permissionless-value-messages-b2b-saas", "company_type", []string{"website_intel"}, []string{"clean_domain", "website_copy"}},
		{"write-permissionless-value-messages-b2b-saas", "icp_value_audit", []string{"website_intel"}, []string{"clean_domain", "website_copy", "your_offer"}},
	}
	nodesOf := func(key string) map[string]Node {
		for _, tmpl := range state.Templates {
			if tmpl.TemplateKey != key || !tmpl.IsActive || tmpl.IsDeleted {
				continue
			}
			var nodes []Node
			require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &nodes), "template %s nodes JSON", key)
			out := map[string]Node{}
			for _, n := range nodes {
				out[n.ID] = n
			}
			return out
		}
		t.Fatalf("template %s not found", key)
		return nil
	}
	const skipSentence = "If a section's data is empty, skip that section."
	for _, w := range wants {
		n, ok := nodesOf(w.template)[w.node]
		if !ok || n.ColumnConfig == nil || n.ColumnConfig.PromptConfig == nil {
			t.Errorf("template %s node %s: AI node not found", w.template, w.node)
			continue
		}
		pc := n.ColumnConfig.PromptConfig
		prompt := pc.UserPrompt + " " + pc.SystemPrompt
		where := fmt.Sprintf("template %s node %s", w.template, w.node)
		for _, c := range w.optional {
			if !strings.Contains(prompt, "{{"+c+"?}}") || strings.Contains(prompt, "{{"+c+"}}") {
				t.Errorf("%s: enrichment %s must be read as {{%s?}} only", where, c, c)
			}
			if n.RunSettings == nil || !containsString(n.RunSettings.DependsOn, c) {
				t.Errorf("%s: depends_on must keep %s so it still runs first", where, c)
			}
		}
		for _, c := range w.required {
			if strings.Contains(prompt, "{{"+c+"?}}") {
				t.Errorf("%s: required input %s must stay {{%s}}", where, c, c)
			}
		}
		if !strings.Contains(pc.SystemPrompt, skipSentence) {
			t.Errorf("%s: system prompt must say %q", where, skipSentence)
		}
	}
	require.GreaterOrEqual(t, len(wants), 30)
}

// Jam 9b90a0a4: the RB2B warm email must read the visited page, and a missing profile, company or
// page must not stop it (first_name is the only required input).
func TestTemplateCatalog_RB2BEmailReadsVisitedPage(t *testing.T) {
	state := loadEffectiveCatalog(t, findRepoRoot(t))
	for _, tmpl := range state.Templates {
		if tmpl.TemplateKey != "identify-website-visitors-rb2b-warm-outbound" {
			continue
		}
		var nodes []Node
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &nodes))
		for _, n := range nodes {
			if n.ID == "captured_url" {
				require.Equal(t, "Visited Page URL", n.Name, "captured_url is the visited-page input")
			}
			if n.ID != "warm_outreach_email" {
				continue
			}
			p := n.ColumnConfig.PromptConfig.UserPrompt
			for _, c := range []string{"captured_url", "profile_data", "company_data"} {
				require.Contains(t, p, "{{"+c+"?}}")
			}
			require.Contains(t, p, "{{first_name}}")
			return
		}
	}
	t.Fatal("RB2B warm_outreach_email node not found")
}

// Outbound copy must never carry placeholders or a made-up sign-off. Every AI node whose name or
// prompt mentions email, message, note, pitch or intro gets the sentence in its system prompt, and
// opens without a name unless its prompt already reads a person's name column. Nodes below are
// matched by the word search but are not outbound copy (classifiers, internal notes, rubrics).
func TestTemplateCatalog_EmailPromptsForbidPlaceholders(t *testing.T) {
	const sentence = "Never use placeholders or square brackets. Do not add a sign-off name."
	const noName = "Open without a name."
	notOutboundCopy := map[string]string{
		"automate-qa-intercom-support-tickets/qa_rubric_review":        "support QA grading, 'Coaching Notes' is a score field",
		"enrich-classify-route-typeform-leads/lead_tier":               "tier classifier, mentions the lead's email address",
		"enrich-new-intercom-support-tickets/enrichment_ready":         "READY/SKIP check of an internal note",
		"enrich-new-intercom-support-tickets/ticket_context_note":      "internal Intercom note for support staff, not sent to a prospect",
		"score-typeform-submissions-personalized-followup/intent_tier": "intent classifier, mentions the lead's email address",
	}
	wordRe := regexp.MustCompile(`(?i)\b(emails?|messages?|notes?|pitch|intro)\b`)
	nameColRe := regexp.MustCompile(`\{\{[a-z_]*(first_name|full_name|contact_name)\??\}\}`)

	state := loadEffectiveCatalog(t, findRepoRoot(t))
	checked := 0
	seenExcluded := map[string]bool{}
	for _, tmpl := range state.Templates {
		if !tmpl.IsActive || tmpl.IsDeleted {
			continue
		}
		var nodes []Node
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &nodes), "template %s nodes JSON", tmpl.TemplateKey)
		for _, n := range nodes {
			if n.ColumnConfig == nil || n.ColumnConfig.ActionID != nil || n.ColumnConfig.PromptConfig == nil {
				continue
			}
			pc := n.ColumnConfig.PromptConfig
			if !wordRe.MatchString(n.Name) && !wordRe.MatchString(pc.UserPrompt) && !wordRe.MatchString(pc.SystemPrompt) {
				continue
			}
			key := tmpl.TemplateKey + "/" + n.ID
			if _, skip := notOutboundCopy[key]; skip {
				seenExcluded[key] = true
				continue
			}
			checked++
			if !strings.Contains(pc.SystemPrompt, sentence) {
				t.Errorf("%s: system prompt must contain %q, got %q", key, sentence, pc.SystemPrompt)
			}
			if !nameColRe.MatchString(pc.UserPrompt) && !strings.Contains(pc.SystemPrompt, noName) {
				t.Errorf("%s: no name column in the prompt, so the system prompt must say %q", key, noName)
			}
			if strings.Contains(pc.SystemPrompt+pc.UserPrompt, "[") {
				t.Errorf("%s: prompt must not quote example placeholders", key)
			}
		}
	}
	require.Equal(t, len(notOutboundCopy), len(seenExcluded), "every excluded node must still exist")
	require.GreaterOrEqual(t, checked, 30, "expected the catalog's email and message nodes to be found")
}

// The E-Commerce template must not invent a price of 50 and must leave the break-even count empty
// when there is no unit price; the ROI email leaves out the ROI sentence in that case.
func TestTemplateCatalog_EcommercePriceHasNoFallback(t *testing.T) {
	state := loadEffectiveCatalog(t, findRepoRoot(t))
	fallbackRe := regexp.MustCompile(`(?i)if unavailable, return\s+\$?\d`)
	const wantFormula = `IF(COALESCE({{unit_price_usd}}, 0) > 0, CEIL(COALESCE({{service_price_usd}}, 0) / {{unit_price_usd}}), "")`

	foundEcommerce := false
	for _, tmpl := range state.Templates {
		if !tmpl.IsActive || tmpl.IsDeleted {
			continue
		}
		var nodes []Node
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &nodes))
		for _, n := range nodes {
			if n.ColumnConfig != nil && n.ColumnConfig.PromptConfig != nil {
				pc := n.ColumnConfig.PromptConfig
				if fallbackRe.MatchString(pc.SystemPrompt) || fallbackRe.MatchString(pc.UserPrompt) {
					t.Errorf("%s/%s: prompt returns a made-up number when data is missing", tmpl.TemplateKey, n.ID)
				}
			}
			if tmpl.TemplateKey != "ecommerce-product-pricing-icp-qualifier" {
				continue
			}
			foundEcommerce = true
			switch n.ID {
			case "units_needed_to_break_even":
				require.Equal(t, wantFormula, n.ColumnConfig.Formula)
				for _, price := range []any{"", nil, 0.0} {
					got, err := pkgformula.Evaluate(n.ColumnConfig.Formula, &pkgformula.EvalContext{Values: map[string]any{"unit_price_usd": price, "service_price_usd": 500.0}})
					require.NoError(t, err, "unit price %#v", price)
					require.Equal(t, "", got, "unit price %#v", price)
				}
			case "roi_pitch_email":
				p := n.ColumnConfig.PromptConfig.UserPrompt
				require.Contains(t, p, "{{unit_price_usd?}}")
				require.Contains(t, p, "{{units_needed_to_break_even?}}")
				require.Contains(t, n.ColumnConfig.PromptConfig.SystemPrompt, "leave out the ROI sentence")
			}
		}
	}
	require.True(t, foundEcommerce, "E-Commerce template not found")
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
