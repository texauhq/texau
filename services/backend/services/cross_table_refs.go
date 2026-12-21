package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	pkgformula "github.com/texauhq/texau-v3-workflows/pkg/formula"
	"github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"
	"github.com/texauhq/texau-v3-workflows/pkg/formula/parser"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"gorm.io/gorm"
)

// MaxCrossTableHopDepth caps cross-table Write-to-Table chains and cycles.
const MaxCrossTableHopDepth = 5

var (
	foldInputMapping  = columncfg.Fold("input_mapping")
	foldOutputMapping = columncfg.Fold("output_mapping")
	foldWriteToTable  = columncfg.Fold("write_to_table")
	foldFormula       = columncfg.Fold("formula")
	foldCfgType       = columncfg.Fold("type")
)

type crossTableAccessKey struct {
	tableID string
	minRole models.WorkspaceRole
}

type crossTableAccessCache map[crossTableAccessKey]*models.TableInstance

type crossTableFormulaLookupRef struct {
	fnName  string
	tableID string
	colIDs  []string
}

func validateCrossTableError(prefix string, err error) error {
	if err == nil {
		return nil
	}
	if _, isDomain := backendErrors.IsDomainError(err); isDomain {
		return err
	}
	return backendErrors.NewValidationError(fmt.Sprintf("%s: %v", prefix, err), nil)
}

func requiredRoleForMapping(name string) models.WorkspaceRole {
	if columncfg.Fold(name) == foldOutputMapping {
		return models.WorkspaceRoleEditor
	}
	return models.WorkspaceRoleViewer
}

func toStringInterfaceMap(raw interface{}) (map[string]interface{}, bool) {
	switch m := raw.(type) {
	case map[string]interface{}:
		return m, true
	case models.JSONB:
		return map[string]interface{}(m), true
	case models.Base64JSONB:
		return map[string]interface{}(m), true
	default:
		return nil, false
	}
}

func (s *service) loadCrossTableSource(ctx context.Context, cache **models.TableInstance, tableID string) (*models.TableInstance, error) {
	if *cache != nil {
		return *cache, nil
	}
	srcTable, err := s.repo.GetTableByID(ctx, tableID, "")
	if err != nil || srcTable == nil {
		return nil, fmt.Errorf("source table '%s' not found", tableID)
	}
	*cache = srcTable
	return srcTable, nil
}

// checkCrossTableTargetAccess verifies that refTableID belongs to srcTable's workspace and,
// when refTable belongs to a workbook, enforces minRole via requireWorkbookRoleIfRestricted.
func (s *service) checkCrossTableTargetAccess(
	ctx context.Context,
	srcTable *models.TableInstance,
	refTableID string,
	userID string,
	minRole models.WorkspaceRole,
	cache crossTableAccessCache,
) (*models.TableInstance, error) {
	key := crossTableAccessKey{tableID: refTableID, minRole: minRole}
	if cache != nil {
		if refTable, ok := cache[key]; ok {
			return refTable, nil
		}
	}
	refTable, err := s.crossTableRefTableInWorkspace(ctx, srcTable, refTableID)
	if err != nil {
		return nil, err
	}
	if refTable.WorkbookID != nil && *refTable.WorkbookID != "" {
		if err := s.requireWorkbookRoleIfRestricted(ctx, *refTable.WorkbookID, srcTable.WorkspaceID, userID, minRole); err != nil {
			return nil, err
		}
	}
	if cache != nil {
		cache[key] = refTable
	}
	return refTable, nil
}

// validateCrossTableRefWithRole enforces workspace containment, target workbook RBAC, and column
// membership. Workbook RBAC runs before column checks to prevent restricted column enumeration.
func (s *service) validateCrossTableRefWithRole(
	ctx context.Context,
	srcTable *models.TableInstance,
	refTableID string,
	refColID string,
	userID string,
	minRole models.WorkspaceRole,
	cache crossTableAccessCache,
) error {
	if _, err := s.checkCrossTableTargetAccess(ctx, srcTable, refTableID, userID, minRole, cache); err != nil {
		return err
	}
	return s.crossTableRefColumnInTable(ctx, refTableID, refColID)
}

// crossTableRefFromValue reports whether an input_mapping or output_mapping value is a
// cross-table reference, using the rule the workflow service applies when it runs the column
// (utils.ParseCrossTableRef after entities.FlexibleStringMap): the value, as JSON text, starts
// with "{" and decodes to an object whose "tableInstanceId" is a non-empty string. Objects are
// stored as JSON and read back as strings, and encoding/json matches keys case-insensitively,
// so objects and strings are both checked by decoding that text.
//
// Any other value is not a reference and stays a literal, including strings that start with
// "{" but are not JSON, have no tableInstanceId, or are {{column}} templates.
func crossTableRefFromValue(value interface{}) (tableID, columnID string, ok bool) {
	var raw string
	switch v := value.(type) {
	case string:
		raw = v
	case map[string]interface{}:
		b, err := json.Marshal(v)
		if err != nil {
			return "", "", false
		}
		raw = string(b)
	default:
		return "", "", false
	}
	if raw == "" || raw[0] != '{' {
		return "", "", false
	}
	var ref struct {
		TableInstanceID *string `json:"tableInstanceId"`
		ColumnID        *string `json:"columnId"`
	}
	if err := json.Unmarshal([]byte(raw), &ref); err != nil || ref.TableInstanceID == nil || *ref.TableInstanceID == "" {
		return "", "", false
	}
	if ref.ColumnID != nil {
		columnID = *ref.ColumnID
	}
	return *ref.TableInstanceID, columnID, true
}

// extractFormulaLookupRefs parses formula and returns every LOOKUP, LOOKUP_COUNT, and
// LOOKUP_ROW_ID target reference. Literal string templates (pkg/formula.IsStringTemplate)
// interpolate text without evaluating expressions, so they produce no lookup refs. Non-literal
// targetTableId expressions and unparseable LOOKUP formulas are rejected so workbook permissions
// cannot be bypassed dynamically.
func extractFormulaLookupRefs(formula string) ([]crossTableFormulaLookupRef, error) {
	if !strings.Contains(strings.ToUpper(formula), "LOOKUP") || pkgformula.IsStringTemplate(formula) {
		return nil, nil
	}
	l := lexer.New(formula)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 || prog == nil {
		return nil, backendErrors.NewValidationError("invalid LOOKUP formula syntax", nil)
	}

	var refs []crossTableFormulaLookupRef
	var walk func(expr parser.Expression) error
	walk = func(expr parser.Expression) error {
		if expr == nil {
			return nil
		}
		switch e := expr.(type) {
		case *parser.CallExpression:
			if ident, ok := e.Function.(*parser.Identifier); ok {
				fnName := strings.ToUpper(ident.Value)
				if fnName == "LOOKUP" || fnName == "LOOKUP_COUNT" || fnName == "LOOKUP_ROW_ID" {
					if len(e.Arguments) < 2 {
						return backendErrors.NewValidationError(fmt.Sprintf("%s requires targetTableId and matchColumnId", fnName), nil)
					}
					tblLit, ok := e.Arguments[0].(*parser.StringLiteral)
					if !ok || strings.TrimSpace(tblLit.Value) == "" {
						return backendErrors.NewValidationError(fmt.Sprintf("%s targetTableId must be a non-empty string literal", fnName), nil)
					}
					var colIDs []string
					if matchLit, ok := e.Arguments[1].(*parser.StringLiteral); ok && strings.TrimSpace(matchLit.Value) != "" {
						colIDs = append(colIDs, strings.TrimSpace(matchLit.Value))
					}
					if fnName == "LOOKUP" {
						if len(e.Arguments) < 4 {
							return backendErrors.NewValidationError("LOOKUP requires 4 arguments", nil)
						}
						if retLit, ok := e.Arguments[3].(*parser.StringLiteral); ok && strings.TrimSpace(retLit.Value) != "" {
							colIDs = append(colIDs, strings.TrimSpace(retLit.Value))
						}
					}
					refs = append(refs, crossTableFormulaLookupRef{
						fnName:  fnName,
						tableID: strings.TrimSpace(tblLit.Value),
						colIDs:  colIDs,
					})
				}
			}
			for _, arg := range e.Arguments {
				if err := walk(arg); err != nil {
					return err
				}
			}
		case *parser.IfExpression:
			for _, sub := range []parser.Expression{e.Condition, e.Consequence, e.Alternative} {
				if err := walk(sub); err != nil {
					return err
				}
			}
		case *parser.InfixExpression:
			if err := walk(e.Left); err != nil {
				return err
			}
			return walk(e.Right)
		case *parser.PrefixExpression:
			return walk(e.Right)
		case *parser.DotExpression:
			if err := walk(e.Left); err != nil {
				return err
			}
			return walk(e.Property)
		}
		return nil
	}

	for _, expr := range prog.Expressions {
		if err := walk(expr); err != nil {
			return nil, err
		}
	}
	return refs, nil
}

// validateCrossTableRefsInMapping checks every cross-table reference in one mapping for workspace
// containment, target workbook RBAC (Viewer for input/waterfall, Editor for output), and column
// membership. name labels the mapping in validation errors.
func (s *service) validateCrossTableRefsInMapping(ctx context.Context, tableID, name string, mapping map[string]interface{}) error {
	var srcTable *models.TableInstance
	return s.validateCrossTableRefsInMappingWithSource(
		ctx,
		&srcTable,
		tableID,
		name,
		mapping,
		requiredRoleForMapping(name),
		callerUserIDFromContext(ctx),
		make(crossTableAccessCache),
	)
}

func (s *service) validateCrossTableRefsInMappingWithSource(
	ctx context.Context,
	srcTable **models.TableInstance,
	tableID string,
	name string,
	mapping map[string]interface{},
	minRole models.WorkspaceRole,
	userID string,
	cache crossTableAccessCache,
) error {
	for _, field := range sortedMapKeys(mapping) {
		refTableID, refColumnID, ok := crossTableRefFromValue(mapping[field])
		if !ok {
			continue
		}
		src, err := s.loadCrossTableSource(ctx, srcTable, tableID)
		if err != nil {
			return validateCrossTableError(fmt.Sprintf("%s field '%s'", name, field), err)
		}
		if err := s.validateCrossTableRefWithRole(ctx, src, refTableID, refColumnID, userID, minRole, cache); err != nil {
			return validateCrossTableError(fmt.Sprintf("%s field '%s'", name, field), err)
		}
	}
	return nil
}

// validateCrossTableRefsInConfigs checks cross-table references in input_mapping,
// output_mapping, write_to_table, and LOOKUP* formulas of each column config. Nil configs are skipped.
func (s *service) validateCrossTableRefsInConfigs(ctx context.Context, tableID string, configs ...map[string]interface{}) error {
	var srcTable *models.TableInstance
	userID := callerUserIDFromContext(ctx)
	cache := make(crossTableAccessCache)

	for _, cfg := range configs {
		if cfg == nil {
			continue
		}
		keys := sortedMapKeys(cfg)

		hasWTT := false
		for _, k := range keys {
			v := cfg[k]
			foldK := columncfg.Fold(k)
			switch foldK {
			case foldInputMapping, foldOutputMapping:
				mapping, ok := toStringInterfaceMap(v)
				if !ok {
					continue
				}
				if err := s.validateCrossTableRefsInMappingWithSource(ctx, &srcTable, tableID, k, mapping, requiredRoleForMapping(k), userID, cache); err != nil {
					return err
				}
			case foldFormula:
				formula, ok := v.(string)
				if !ok || formula == "" {
					continue
				}
				refs, err := extractFormulaLookupRefs(formula)
				if err != nil {
					return err
				}
				for _, ref := range refs {
					src, srcErr := s.loadCrossTableSource(ctx, &srcTable, tableID)
					if srcErr != nil {
						return validateCrossTableError(fmt.Sprintf("%s formula", ref.fnName), srcErr)
					}
					if _, accErr := s.checkCrossTableTargetAccess(ctx, src, ref.tableID, userID, models.WorkspaceRoleViewer, cache); accErr != nil {
						return validateCrossTableError(fmt.Sprintf("%s formula", ref.fnName), accErr)
					}
					for _, colID := range ref.colIDs {
						if colErr := s.crossTableRefColumnInTable(ctx, ref.tableID, colID); colErr != nil {
							return validateCrossTableError(fmt.Sprintf("%s formula", ref.fnName), colErr)
						}
					}
				}
			case foldWriteToTable:
				if v == nil {
					continue
				}
				hasWTT = true
				wtt, err := parseWriteToTableValue(v)
				if err != nil {
					return err
				}
				if err := s.validateWriteToTableConfigWithSource(ctx, &srcTable, tableID, wtt, userID, cache); err != nil {
					return err
				}
			}
		}

		if !hasWTT {
			for _, k := range keys {
				if columncfg.Fold(k) == foldCfgType {
					if t, _ := cfg[k].(string); strings.EqualFold(strings.TrimSpace(t), "write_to_table") {
						return backendErrors.NewValidationError("write_to_table configuration must be nested under 'write_to_table'", nil)
					}
				}
			}
		}
	}
	return nil
}

func parseWriteToTableValue(raw interface{}) (*models.WriteToTableConfig, error) {
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, backendErrors.NewValidationError("invalid write_to_table config", nil)
	}
	var out models.WriteToTableConfig
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, backendErrors.NewValidationError("invalid write_to_table config", nil)
	}
	return &out, nil
}

func (s *service) validateWriteToTableConfigWithSource(
	ctx context.Context,
	srcTable **models.TableInstance,
	tableID string,
	wtt *models.WriteToTableConfig,
	userID string,
	cache crossTableAccessCache,
) error {
	if wtt == nil {
		return backendErrors.NewValidationError("write_to_table config is required", nil)
	}
	if strings.TrimSpace(wtt.TargetTableID) == "" {
		return backendErrors.NewValidationError("write_to_table requires targetTableId", nil)
	}
	if len(wtt.ColumnMappings) == 0 {
		return backendErrors.NewValidationError("write_to_table requires at least one column mapping", nil)
	}
	if wtt.HopDepth < 0 || wtt.HopDepth >= MaxCrossTableHopDepth {
		return backendErrors.NewValidationError(
			fmt.Sprintf("write_to_table hopDepth %d must be between 0 and %d (max cross-table depth %d)", wtt.HopDepth, MaxCrossTableHopDepth-1, MaxCrossTableHopDepth),
			nil,
		)
	}
	if wtt.DedupKeyColumnID != "" {
		if _, ok := wtt.ColumnMappings[wtt.DedupKeyColumnID]; !ok {
			return backendErrors.NewValidationError(
				fmt.Sprintf("write_to_table dedupKeyColumnId '%s' must be mapped in columnMappings", wtt.DedupKeyColumnID),
				nil,
			)
		}
	}

	src, err := s.loadCrossTableSource(ctx, srcTable, tableID)
	if err != nil {
		return validateCrossTableError("write_to_table targetTableId", err)
	}
	if _, err := s.checkCrossTableTargetAccess(ctx, src, wtt.TargetTableID, userID, models.WorkspaceRoleEditor, cache); err != nil {
		return validateCrossTableError("write_to_table targetTableId", err)
	}

	if wtt.DedupKeyColumnID != "" {
		if err := s.crossTableRefColumnInTable(ctx, wtt.TargetTableID, wtt.DedupKeyColumnID); err != nil {
			return validateCrossTableError("write_to_table dedupKeyColumnId", err)
		}
	}
	targetCols := make([]string, 0, len(wtt.ColumnMappings))
	for targetColID := range wtt.ColumnMappings {
		targetCols = append(targetCols, targetColID)
	}
	sort.Strings(targetCols)
	for _, targetColID := range targetCols {
		if err := s.crossTableRefColumnInTable(ctx, wtt.TargetTableID, targetColID); err != nil {
			return validateCrossTableError(fmt.Sprintf("write_to_table columnMappings['%s']", targetColID), err)
		}
	}
	return nil
}

func isCrossTableNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, data.ErrTableNotFound) ||
		errors.Is(err, gorm.ErrRecordNotFound) ||
		err.Error() == "table not found"
}

// checkCrossTableExecutionTargetAccess enforces target workbook RBAC (403 Forbidden) and
// propagates unexpected DB errors during run-time precheck, while allowing a stale/missing
// target table so unrelated columns still execute and the stale column fails locally at runtime.
func (s *service) checkCrossTableExecutionTargetAccess(
	ctx context.Context,
	srcTable *models.TableInstance,
	targetTableID string,
	userID string,
	minRole models.WorkspaceRole,
	checked map[crossTableAccessKey]struct{},
) error {
	key := crossTableAccessKey{tableID: targetTableID, minRole: minRole}
	if _, ok := checked[key]; ok {
		return nil
	}
	refTable, err := s.repo.GetTableByID(ctx, targetTableID, srcTable.WorkspaceID)
	if err != nil {
		if isCrossTableNotFoundErr(err) {
			checked[key] = struct{}{}
			return nil
		}
		return fmt.Errorf("failed to verify cross-table target '%s': %w", targetTableID, err)
	}
	if refTable == nil || refTable.WorkspaceID != srcTable.WorkspaceID {
		checked[key] = struct{}{}
		return nil
	}
	if refTable.WorkbookID != nil && *refTable.WorkbookID != "" {
		if err := s.requireWorkbookRoleIfRestricted(ctx, *refTable.WorkbookID, srcTable.WorkspaceID, userID, minRole); err != nil {
			return err
		}
	}
	checked[key] = struct{}{}
	return nil
}

// validateCrossTableExecutionPermissions checks every cross-table target referenced by any
// column in the execution plan before jobs are created or published.
func (s *service) validateCrossTableExecutionPermissions(
	ctx context.Context,
	srcTable *models.TableInstance,
	plan runPlan,
	userID string,
) error {
	if srcTable == nil {
		return nil
	}
	checkedCols := plan.checkedColumns()
	var pick map[string]bool
	if checkedCols != nil {
		if len(checkedCols) == 0 {
			return nil
		}
		pick = make(map[string]bool, len(checkedCols))
		for _, id := range checkedCols {
			pick[id] = true
		}
	}

	effectiveUserID := callerUserIDFromContext(ctx)
	if effectiveUserID == "" {
		effectiveUserID = userID
	}
	checked := make(map[crossTableAccessKey]struct{})
	requireTarget := func(targetTableID string, minRole models.WorkspaceRole) error {
		return s.checkCrossTableExecutionTargetAccess(ctx, srcTable, targetTableID, effectiveUserID, minRole, checked)
	}

	for i := range srcTable.Columns {
		col := &srcTable.Columns[i]
		if pick != nil && !pick[col.ID] {
			continue
		}
		for _, raw := range []interface{}{col.ProcessorConfig, col.DerivedConfig, col.DatasourceConfig, col.OutConfig} {
			cfgMap := normalizeConfigMap(raw)
			if cfgMap == nil {
				continue
			}
			for _, reading := range columncfg.StoredReadings(cfgMap) {
				for _, k := range sortedMapKeys(reading) {
					v := reading[k]
					switch columncfg.Fold(k) {
					case foldInputMapping, foldOutputMapping:
						mapping, ok := toStringInterfaceMap(v)
						if !ok {
							continue
						}
						minRole := requiredRoleForMapping(k)
						for _, field := range sortedMapKeys(mapping) {
							if refTableID, _, ok := crossTableRefFromValue(mapping[field]); ok {
								if err := requireTarget(refTableID, minRole); err != nil {
									return err
								}
							}
						}
					case foldWriteToTable:
						if v == nil {
							continue
						}
						wtt, err := parseWriteToTableValue(v)
						if err != nil {
							return err
						}
						targetID := strings.TrimSpace(wtt.TargetTableID)
						if targetID == "" {
							return backendErrors.NewValidationError("write_to_table requires targetTableId", nil)
						}
						if err := requireTarget(targetID, models.WorkspaceRoleEditor); err != nil {
							return err
						}
					case foldFormula:
						formula, ok := v.(string)
						if !ok || formula == "" {
							continue
						}
						refs, err := extractFormulaLookupRefs(formula)
						if err != nil {
							return err
						}
						for _, ref := range refs {
							if err := requireTarget(ref.tableID, models.WorkspaceRoleViewer); err != nil {
								return err
							}
						}
					}
				}
			}
		}
	}
	return nil
}
