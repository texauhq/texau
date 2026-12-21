package services

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const (
	maxClayMappingColumns = 200
	maxClayImportColumns  = 500
	maxParityCSVBytes     = 10 * 1024 * 1024 // 10 MiB cap per CSV
	maxParityCSVRows      = 50000
	maxParitySampleDiffs  = 25
)

var (
	reClayVarRef   = regexp.MustCompile(`\{\{([^{}]+)\}\}`)
	reNonIdentChar = regexp.MustCompile(`[^a-z0-9_]+`)
)

// ClayColumnSpec describes a column exported from a Clay table configuration.
type ClayColumnSpec struct {
	Name       string         `json:"name"`
	Type       string         `json:"type"`
	ActionName string         `json:"actionName,omitempty"`
	Prompt     string         `json:"prompt,omitempty"`
	Formula    string         `json:"formula,omitempty"`
	URL        string         `json:"url,omitempty"`
	Method     string         `json:"method,omitempty"`
	Config     map[string]any `json:"config,omitempty"`
}

// ClayTableImportRequest is the payload for Clay-to-TexAu table configuration mapping.
type ClayTableImportRequest struct {
	TableName string           `json:"tableName"`
	Columns   []ClayColumnSpec `json:"columns"`
}

// TexAuMappedColumn represents a translated TexAu CreateColumnRequest-compatible column definition.
type TexAuMappedColumn struct {
	ColumnName        string         `json:"columnName"`
	DisplayName       string         `json:"displayName"`
	ColumnType        string         `json:"columnType"`
	DataType          string         `json:"dataType"`
	DataSemanticType  string         `json:"dataSemanticType"`
	ActionKey         string         `json:"actionKey,omitempty"`
	ProcessorConfig   map[string]any `json:"processorConfig,omitempty"`
	DerivedConfig     map[string]any `json:"derivedConfig,omitempty"`
	DatasourceConfig  map[string]any `json:"datasourceConfig,omitempty"`
	OutConfig         map[string]any `json:"outConfig,omitempty"`
	MappedFromClay    string         `json:"mappedFromClay"`
	RequiresManualFix bool           `json:"requiresManualFix,omitempty"`
}

// ClayImportMappingResult summarizes the Clay-to-TexAu translation.
type ClayImportMappingResult struct {
	TableName       string              `json:"tableName"`
	Columns         []TexAuMappedColumn `json:"columns"`
	MappedCount     int                 `json:"mappedCount"`
	UnmappedCount   int                 `json:"unmappedCount"`
	CoveragePercent float64             `json:"coveragePercent"`
	Warnings        []string            `json:"warnings,omitempty"`
}

// CSVParityOptions configures CSV parity comparison between a Clay export and a TexAu export.
type CSVParityOptions struct {
	KeyColumn       string `json:"keyColumn"`
	CaseInsensitive bool   `json:"caseInsensitive"`
	TrimWhitespace  bool   `json:"trimWhitespace"`
}

// ColumnParityDetail reports per-column match statistics.
type ColumnParityDetail struct {
	ColumnName    string  `json:"columnName"`
	MatchedCells  int     `json:"matchedCells"`
	MismatchCells int     `json:"mismatchCells"`
	ParityPercent float64 `json:"parityPercent"`
}

// CSVRowDiff captures a single row/column discrepancy (bounded by maxParitySampleDiffs).
type CSVRowDiff struct {
	RowKey      string `json:"rowKey"`
	ColumnName  string `json:"columnName"`
	SourceValue string `json:"sourceValue"`
	TargetValue string `json:"targetValue"`
}

// CSVParityReport summarizes structural and cell-level parity between two CSV files.
type CSVParityReport struct {
	SourceRowCount       int                  `json:"sourceRowCount"`
	TargetRowCount       int                  `json:"targetRowCount"`
	SourceColumns        []string             `json:"sourceColumns"`
	TargetColumns        []string             `json:"targetColumns"`
	MatchedColumns       []string             `json:"matchedColumns"`
	MissingInTarget      []string             `json:"missingInTarget"`
	ExtraInTarget        []string             `json:"extraInTarget"`
	MatchedRows          int                  `json:"matchedRows"`
	MismatchedRows       int                  `json:"mismatchedRows"`
	MissingRowsInTarget  int                  `json:"missingRowsInTarget"`
	ExtraRowsInTarget    int                  `json:"extraRowsInTarget"`
	OverallParityPercent float64              `json:"overallParityPercent"`
	ColumnParity         []ColumnParityDetail `json:"columnParity"`
	SampleDiffs          []CSVRowDiff         `json:"sampleDiffs,omitempty"`
}

func slugifyColumnName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = reNonIdentChar.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	if s == "" {
		return "column"
	}
	return s
}

func translateClayTemplateVars(expr string, nameToSlug map[string]string) string {
	if expr == "" {
		return ""
	}
	return reClayVarRef.ReplaceAllStringFunc(expr, func(match string) string {
		inner := strings.TrimSpace(match[2 : len(match)-2])
		if slug, ok := nameToSlug[strings.ToLower(inner)]; ok {
			return "{{" + slug + "}}"
		}
		return "{{" + slugifyColumnName(inner) + "}}"
	})
}

// clayActionKeyMap maps Clay action names/types strictly to real active ActionRegistry actionKeys.
var clayActionKeyMap = map[string]string{
	"hubspot_upsert":        "hubspot-create-contact",
	"hubspot_create":        "hubspot-create-contact",
	"attio_assert_record":   "attio-assert-record",
	"pipedrive_create_deal": "pipedrive-create-deal",
	"sheets_append":         "google-sheets-append-rows",
}

// MapClayTableToTexAu translates a Clay table configuration into CreateColumnRequest-compatible TexAu columns.
func MapClayTableToTexAu(req ClayTableImportRequest) (*ClayImportMappingResult, error) {
	if len(req.Columns) == 0 {
		return nil, errors.New("at least one column is required")
	}
	if len(req.Columns) > maxClayMappingColumns {
		return nil, fmt.Errorf("too many columns (%d > %d)", len(req.Columns), maxClayMappingColumns)
	}

	tableName := strings.TrimSpace(req.TableName)
	if tableName == "" {
		tableName = "Imported Clay Table"
	}

	// Build name -> unique slug map first so formulas/prompts resolve cleanly without collisions.
	usedSlugs := make(map[string]bool, len(req.Columns))
	nameToSlug := make(map[string]string, len(req.Columns))
	slugs := make([]string, len(req.Columns))
	for i, col := range req.Columns {
		base := slugifyColumnName(col.Name)
		candidate := base
		counter := 1
		for usedSlugs[candidate] {
			counter++
			candidate = fmt.Sprintf("%s_%d", base, counter)
		}
		usedSlugs[candidate] = true
		slugs[i] = candidate
		if key := strings.ToLower(strings.TrimSpace(col.Name)); key != "" {
			if _, exists := nameToSlug[key]; !exists {
				nameToSlug[key] = candidate
			}
		}
	}

	res := &ClayImportMappingResult{
		TableName: tableName,
		Columns:   make([]TexAuMappedColumn, 0, len(req.Columns)),
	}

	for i, col := range req.Columns {
		clayType := strings.ToLower(strings.TrimSpace(col.Type))
		displayName := strings.TrimSpace(col.Name)
		if displayName == "" {
			displayName = slugs[i]
		}
		mapped := TexAuMappedColumn{
			ColumnName:     slugs[i],
			DisplayName:    displayName,
			MappedFromClay: clayType,
		}

		switch clayType {
		case "text", "string", "select":
			mapped.ColumnType = "static"
			mapped.DataType = "text"
			mapped.DataSemanticType = "text"
		case "checkbox":
			mapped.ColumnType = "static"
			mapped.DataType = "boolean"
			mapped.DataSemanticType = "boolean"
		case "date":
			mapped.ColumnType = "static"
			mapped.DataType = "date"
			mapped.DataSemanticType = "date"
		case "number", "currency":
			mapped.ColumnType = "static"
			mapped.DataType = "number"
			mapped.DataSemanticType = "number"
		case "email":
			mapped.ColumnType = "static"
			mapped.DataType = "text"
			mapped.DataSemanticType = "email"
		case "url", "linkedin_url":
			mapped.ColumnType = "static"
			mapped.DataType = "text"
			mapped.DataSemanticType = "url"
		case "domain":
			mapped.ColumnType = "static"
			mapped.DataType = "text"
			mapped.DataSemanticType = "domain"
		case "formula":
			mapped.ColumnType = "derived"
			mapped.DataType = "text"
			mapped.DataSemanticType = "text"
			mapped.DerivedConfig = map[string]any{
				"formula": translateClayTemplateVars(col.Formula, nameToSlug),
			}
		case "ai", "claygent", "use_ai":
			mapped.ColumnType = "processor"
			mapped.DataType = "text"
			mapped.DataSemanticType = "text"
			mapped.ProcessorConfig = map[string]any{
				"type": "ai",
				"prompt_config": map[string]any{
					"user_prompt": translateClayTemplateVars(col.Prompt, nameToSlug),
					"output_type": "text",
				},
			}
		case "http", "http_api", "webhook":
			method := "GET"
			if strings.TrimSpace(col.Method) != "" {
				method = strings.ToUpper(strings.TrimSpace(col.Method))
			}
			mapped.ColumnType = "processor"
			mapped.DataType = "json"
			mapped.DataSemanticType = "json"
			mapped.ProcessorConfig = map[string]any{
				"type": "http_endpoint",
				"http_endpoint": map[string]any{
					"url":    translateClayTemplateVars(col.URL, nameToSlug),
					"method": method,
				},
			}
		case "waterfall", "waterfall_email", "find_work_email":
			mapped.ColumnType = "processor"
			mapped.DataType = "text"
			mapped.DataSemanticType = "email"
			mapped.ProcessorConfig = map[string]any{
				"type": "waterfall",
				"waterfall": map[string]any{
					"targetType": "work_email",
				},
			}
		case "sheets_append", "hubspot_upsert", "attio_assert_record", "pipedrive_create_deal":
			mapped.ColumnType = "out"
			mapped.DataType = "json"
			mapped.DataSemanticType = "json"
			mapped.ActionKey = clayActionKeyMap[clayType]
			mapped.OutConfig = map[string]any{
				"actionKey": mapped.ActionKey,
			}
		case "datasource", "source":
			mapped.ColumnType = "datasource"
			mapped.DataType = "json"
			mapped.DataSemanticType = "json"
			mapped.DatasourceConfig = map[string]any{
				"source": col.ActionName,
			}
		case "enrich_person", "enrich_company", "enrichment", "lookup", "action":
			mapped.ColumnType = "processor"
			mapped.DataType = "json"
			mapped.DataSemanticType = "json"
			actionSlug := slugifyColumnName(col.ActionName)
			if key, ok := clayActionKeyMap[actionSlug]; ok {
				mapped.ActionKey = key
				mapped.ProcessorConfig = map[string]any{
					"type":      "action",
					"actionKey": key,
				}
			} else {
				mapped.RequiresManualFix = true
				mapped.ProcessorConfig = map[string]any{
					"type":               "action",
					"unmappedClayAction": col.ActionName,
				}
				res.UnmappedCount++
				res.Warnings = append(res.Warnings, fmt.Sprintf("column %q enrichment action %q requires manual ActionRegistry selection", mapped.DisplayName, col.ActionName))
				res.Columns = append(res.Columns, mapped)
				continue
			}
		default:
			mapped.ColumnType = "static"
			mapped.DataType = "text"
			mapped.DataSemanticType = "text"
			mapped.RequiresManualFix = true
			res.UnmappedCount++
			res.Warnings = append(res.Warnings, fmt.Sprintf("column %q has unsupported Clay type %q; defaulted to static text", mapped.DisplayName, col.Type))
			res.Columns = append(res.Columns, mapped)
			continue
		}

		res.MappedCount++
		if len(col.Config) > 0 {
			mergeColConfig(&mapped, col.Config)
		}
		res.Columns = append(res.Columns, mapped)
	}

	if total := len(res.Columns); total > 0 {
		res.CoveragePercent = float64(res.MappedCount) * 100.0 / float64(total)
	}
	return res, nil
}

func mergeColConfig(mapped *TexAuMappedColumn, extra map[string]any) {
	if mapped == nil || len(extra) == 0 {
		return
	}
	var target map[string]any
	switch mapped.ColumnType {
	case "derived":
		if mapped.DerivedConfig == nil {
			mapped.DerivedConfig = make(map[string]any)
		}
		target = mapped.DerivedConfig
	case "out":
		if mapped.OutConfig == nil {
			mapped.OutConfig = make(map[string]any)
		}
		target = mapped.OutConfig
	case "datasource":
		if mapped.DatasourceConfig == nil {
			mapped.DatasourceConfig = make(map[string]any)
		}
		target = mapped.DatasourceConfig
	default:
		if mapped.ProcessorConfig == nil {
			mapped.ProcessorConfig = make(map[string]any)
		}
		target = mapped.ProcessorConfig
	}
	for k, v := range extra {
		if _, exists := target[k]; !exists {
			target[k] = v
		}
	}
}

// checkCSVRecordWidths counts separators outside quoted fields before csv.Reader
// allocates a field index and a string slot for every column in a record.
func checkCSVRecordWidths(ctx context.Context, data []byte) error {
	fields := 1
	fieldStart := true
	quoted := false
	for i := 0; i < len(data); i++ {
		b := data[i]
		if quoted {
			if b == '"' {
				if i+1 < len(data) && data[i+1] == '"' {
					i++
				} else {
					quoted = false
				}
			}
			continue
		}
		switch b {
		case ',':
			fields++
			if fields > maxClayImportColumns {
				return fmt.Errorf("csv column count exceeds %d limit", maxClayImportColumns)
			}
			fieldStart = true
		case '\n':
			if err := ctx.Err(); err != nil {
				return err
			}
			fields = 1
			fieldStart = true
		default:
			quoted = b == '"' && fieldStart
			fieldStart = false
		}
	}
	return nil
}

func parseBoundedCSV(ctx context.Context, data []byte) ([]string, [][]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if len(data) == 0 {
		return nil, nil, errors.New("csv payload is empty")
	}
	if len(data) > maxParityCSVBytes {
		return nil, nil, fmt.Errorf("csv payload exceeds %d bytes limit", maxParityCSVBytes)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if err := checkCSVRecordWidths(ctx, data); err != nil {
		return nil, nil, err
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1

	headers, err := r.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read csv header: %w", err)
	}
	for i := range headers {
		headers[i] = strings.TrimSpace(headers[i])
	}

	var rows [][]string
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("failed to read csv row %d: %w", len(rows)+1, err)
		}
		if len(rows) >= maxParityCSVRows {
			return nil, nil, fmt.Errorf("csv row count exceeds %d limit", maxParityCSVRows)
		}
		rows = append(rows, rec)
	}
	return headers, rows, nil
}

func normalizeCell(val string, opts CSVParityOptions) string {
	if opts.TrimWhitespace {
		val = strings.TrimSpace(val)
	}
	if opts.CaseInsensitive {
		val = strings.ToLower(val)
	}
	return val
}

// CheckCSVParity compares a source CSV (e.g. Clay export) against a target CSV (e.g. TexAu export).
func CheckCSVParity(ctx context.Context, sourceCSV, targetCSV []byte, opts CSVParityOptions) (*CSVParityReport, error) {
	srcHeaders, srcRows, err := parseBoundedCSV(ctx, sourceCSV)
	if err != nil {
		return nil, fmt.Errorf("source csv: %w", err)
	}
	tgtHeaders, tgtRows, err := parseBoundedCSV(ctx, targetCSV)
	if err != nil {
		return nil, fmt.Errorf("target csv: %w", err)
	}

	report := &CSVParityReport{
		SourceRowCount: len(srcRows),
		TargetRowCount: len(tgtRows),
		SourceColumns:  srcHeaders,
		TargetColumns:  tgtHeaders,
	}

	tgtColIndex := make(map[string]int, len(tgtHeaders))
	for i, h := range tgtHeaders {
		key := h
		if opts.CaseInsensitive {
			key = strings.ToLower(h)
		}
		if _, exists := tgtColIndex[key]; !exists {
			tgtColIndex[key] = i
		}
	}

	srcColMap := make(map[string]int, len(srcHeaders))
	matchedSet := make(map[string]bool, len(srcHeaders))
	for i, h := range srcHeaders {
		key := h
		if opts.CaseInsensitive {
			key = strings.ToLower(h)
		}
		srcColMap[key] = i
		if _, ok := tgtColIndex[key]; ok {
			if !matchedSet[key] {
				report.MatchedColumns = append(report.MatchedColumns, h)
				matchedSet[key] = true
			}
		} else {
			report.MissingInTarget = append(report.MissingInTarget, h)
		}
	}
	for _, h := range tgtHeaders {
		key := h
		if opts.CaseInsensitive {
			key = strings.ToLower(h)
		}
		if !matchedSet[key] {
			report.ExtraInTarget = append(report.ExtraInTarget, h)
		}
	}

	type columnPair struct{ source, target int }
	matchedIndexes := make([]columnPair, 0, len(report.MatchedColumns))
	for _, name := range report.MatchedColumns {
		key := name
		if opts.CaseInsensitive {
			key = strings.ToLower(key)
		}
		matchedIndexes = append(matchedIndexes, columnPair{srcColMap[key], tgtColIndex[key]})
	}

	type rowPair struct {
		rowKey string
		src    []string
		tgt    []string
	}
	var pairs []rowPair

	keyLookup := strings.TrimSpace(opts.KeyColumn)
	if opts.CaseInsensitive {
		keyLookup = strings.ToLower(keyLookup)
	}

	if keyLookup != "" {
		srcKeyIdx, hasSrcKey := srcColMap[keyLookup]
		tgtKeyIdx, hasTgtKey := tgtColIndex[keyLookup]
		if !hasSrcKey || !hasTgtKey {
			return nil, fmt.Errorf("key column %q not found in both source and target CSVs", opts.KeyColumn)
		}

		// Queue target rows by key so duplicate keys are matched 1-to-1 and leftovers count as ExtraRowsInTarget.
		tgtByKey := make(map[string][][]string, len(tgtRows))
		for _, r := range tgtRows {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			var k string
			if tgtKeyIdx < len(r) {
				k = normalizeCell(r[tgtKeyIdx], opts)
			}
			tgtByKey[k] = append(tgtByKey[k], r)
		}

		for idx, r := range srcRows {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			var k string
			if srcKeyIdx < len(r) {
				k = normalizeCell(r[srcKeyIdx], opts)
			}
			displayKey := k
			if displayKey == "" {
				displayKey = fmt.Sprintf("row_%d", idx+1)
			}
			queue := tgtByKey[k]
			if k == "" || len(queue) == 0 {
				report.MissingRowsInTarget++
				continue
			}
			tgtRow := queue[0]
			if len(queue) == 1 {
				delete(tgtByKey, k)
			} else {
				tgtByKey[k] = queue[1:]
			}
			pairs = append(pairs, rowPair{rowKey: displayKey, src: r, tgt: tgtRow})
		}

		report.ExtraRowsInTarget = len(tgtRows) - len(pairs)
	} else {
		minLen := len(srcRows)
		if len(tgtRows) < minLen {
			minLen = len(tgtRows)
			report.MissingRowsInTarget = len(srcRows) - len(tgtRows)
		} else if len(tgtRows) > len(srcRows) {
			report.ExtraRowsInTarget = len(tgtRows) - len(srcRows)
		}
		for i := 0; i < minLen; i++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			pairs = append(pairs, rowPair{
				rowKey: fmt.Sprintf("row_%d", i+1),
				src:    srcRows[i],
				tgt:    tgtRows[i],
			})
		}
	}

	colMatched := make([]int, len(report.MatchedColumns))
	colMismatched := make([]int, len(report.MatchedColumns))
	totalCells := 0
	matchedCells := 0

	for _, pair := range pairs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rowOK := true
		for cIdx, indexes := range matchedIndexes {
			var sVal, tVal string
			if indexes.source < len(pair.src) {
				sVal = pair.src[indexes.source]
			}
			if indexes.target < len(pair.tgt) {
				tVal = pair.tgt[indexes.target]
			}
			totalCells++
			if normalizeCell(sVal, opts) == normalizeCell(tVal, opts) {
				matchedCells++
				colMatched[cIdx]++
			} else {
				rowOK = false
				colMismatched[cIdx]++
				if len(report.SampleDiffs) < maxParitySampleDiffs {
					report.SampleDiffs = append(report.SampleDiffs, CSVRowDiff{
						RowKey:      pair.rowKey,
						ColumnName:  report.MatchedColumns[cIdx],
						SourceValue: sVal,
						TargetValue: tVal,
					})
				}
			}
		}
		if rowOK {
			report.MatchedRows++
		} else {
			report.MismatchedRows++
		}
	}

	for cIdx, colName := range report.MatchedColumns {
		tot := colMatched[cIdx] + colMismatched[cIdx]
		pct := 0.0
		if tot > 0 {
			pct = float64(colMatched[cIdx]) * 100.0 / float64(tot)
		}
		report.ColumnParity = append(report.ColumnParity, ColumnParityDetail{
			ColumnName:    colName,
			MatchedCells:  colMatched[cIdx],
			MismatchCells: colMismatched[cIdx],
			ParityPercent: pct,
		})
	}

	if totalCells > 0 {
		report.OverallParityPercent = float64(matchedCells) * 100.0 / float64(totalCells)
	}
	return report, nil
}

// PreviewClayImport validates and translates a Clay table configuration within a workspace context.
func (s *service) PreviewClayImport(_ context.Context, req ClayTableImportRequest) (*ClayImportMappingResult, error) {
	return MapClayTableToTexAu(req)
}

// CompareCSVParity compares two CSV payloads within a workspace context.
func (s *service) CompareCSVParity(ctx context.Context, sourceCSV, targetCSV []byte, opts CSVParityOptions) (*CSVParityReport, error) {
	return CheckCSVParity(ctx, sourceCSV, targetCSV, opts)
}
