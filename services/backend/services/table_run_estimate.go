package services

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

var estimateTemplateRefRe = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// EstimateRun reports what a run with this body would do, without side effects.
// It uses the same row selection, batch enrichment cache-hit lookup, and credit math as RunTable.
func (s *service) EstimateRun(ctx context.Context, tableID string, workspaceID string, estimateReq *requests.RunEstimateRequest) (*responses.RunEstimateResponse, error) {
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, backenderr.NewNotFoundError("Table not found")
	}
	req := estimateReq.RunRequest()
	if req.RunDownstream && req.TargetType != requests.JobTargetTypeColumn {
		return nil, backenderr.NewValidationError("runDownstream is only supported for column-level execution", nil)
	}

	sel, err := s.selectRunRows(ctx, tableID, workspaceID, req, table)
	if err != nil {
		return nil, err
	}
	resp := &responses.RunEstimateResponse{
		WillRun: len(sel.rows),
		Skipped: sel.candidates - len(sel.rows),
		Lookups: []responses.RunEstimateLookup{},
	}
	if sel.emptyErr != nil {
		resp.WillRun = 0
		return resp, nil
	}
	if err := s.agentGuardRun(ctx, table, req, sel.columns); err != nil {
		return nil, err
	}

	// RunTable leaves the same columns out, or refuses the run and says why.
	rest, _, _, err := s.leaveOutPerRecordWaterfalls(ctx, req, table, s.planRun(req, table, sel.columns), sel.columns)
	if err == nil {
		table = rest
	} else if _, refused := backenderr.IsDomainError(err); !refused {
		return nil, fmt.Errorf("failed to estimate run credits: %w", err)
	}

	cacheHits, perColHits := s.estimateCacheHitsForRun(ctx, table, tableID, workspaceID, req, sel)
	resp.CacheHits = cacheHits

	credits, err := s.estimateCreditsWithCacheHits(ctx, table, workspaceID, req, sel.columns, len(sel.rows), sel.datasourceRun, perColHits)
	if err != nil {
		return nil, fmt.Errorf("failed to estimate run credits: %w", err)
	}
	resp.Credits = float64(credits) / milicreditsPerCredit
	return resp, nil
}

func (s *service) estimateCreditsWithCacheHits(
	ctx context.Context,
	table *models.TableInstance,
	workspaceID string,
	req *requests.RunTableRequest,
	targetColumns []string,
	rowCount int,
	isDatasourceColumnRun bool,
	perColHits map[string]int,
) (int, error) {
	halfCreditDiscount := func(colID string, hits int, dsRun bool) (int, error) {
		if hits <= 0 || rowCount <= 0 {
			return 0, nil
		}
		if hits > rowCount {
			hits = rowCount
		}
		perRow, err := s.singleColumnCredits(ctx, table, workspaceID, colID, 1, dsRun)
		if err != nil {
			return 0, err
		}
		return hits * (perRow / 2), nil
	}

	if isMultiColumnRun(req) {
		total := 0
		for _, id := range multiColumnPriced(table, targetColumns) {
			credits, err := s.singleColumnCredits(ctx, table, workspaceID, id, rowCount, false)
			if err != nil {
				return 0, err
			}
			discount, err := halfCreditDiscount(id, perColHits[id], false)
			if err != nil {
				return 0, err
			}
			credits -= discount
			if credits < 0 {
				credits = 0
			}
			total += credits
		}
		return total, nil
	}

	total, err := s.runCredits(ctx, table, workspaceID, req, targetColumns, rowCount, isDatasourceColumnRun)
	if err != nil {
		return 0, err
	}
	if len(perColHits) == 0 || rowCount <= 0 {
		return total, nil
	}

	if len(targetColumns) == 1 && req.RunDownstream {
		if plan := s.planRun(req, table, targetColumns); plan.pricesDownstream(req, targetColumns, isDatasourceColumnRun) {
			// Only discount the upstream column itself if it is in the priced set;
			// cached upstream rows still complete and trigger downstream columns at full price.
			for _, pricedID := range plan.pricedColumns() {
				if pricedID == targetColumns[0] {
					discount, err := halfCreditDiscount(pricedID, perColHits[pricedID], false)
					if err != nil {
						return 0, err
					}
					total -= discount
					break
				}
			}
			if total < 0 {
				total = 0
			}
			return total, nil
		}
	}

	if isColumnOrCellTarget(req) && len(targetColumns) > 0 {
		discount, err := halfCreditDiscount(targetColumns[0], perColHits[targetColumns[0]], isDatasourceColumnRun)
		if err != nil {
			return 0, err
		}
		total -= discount
		if total < 0 {
			total = 0
		}
		return total, nil
	}

	// Row/table run: apply half-credit discount for each column that had cache hits.
	for colID, hits := range perColHits {
		discount, err := halfCreditDiscount(colID, hits, false)
		if err != nil {
			return 0, err
		}
		total -= discount
	}
	if total < 0 {
		total = 0
	}
	return total, nil
}

type parsedProcCacheConfig struct {
	InputMapping     map[string]string `json:"input_mapping"`
	AccountID        string            `json:"accountId"`
	AccountIDSnake   string            `json:"account_id"`
	PaginationConfig interface{}       `json:"paginationConfig"`
	PaginationSnake  interface{}       `json:"pagination_config"`
}

func parseProcCacheConfig(rawCfg interface{}) parsedProcCacheConfig {
	var cfg parsedProcCacheConfig
	switch raw := rawCfg.(type) {
	case string:
		_ = json.Unmarshal([]byte(raw), &cfg)
	case *string:
		if raw != nil {
			_ = json.Unmarshal([]byte(*raw), &cfg)
		}
	case []byte:
		_ = json.Unmarshal(raw, &cfg)
	default:
		if b, err := json.Marshal(raw); err == nil {
			_ = json.Unmarshal(b, &cfg)
		}
	}
	return cfg
}

func isComposioEstimateRegistry(reg *models.ActionRegistry) bool {
	if reg == nil {
		return false
	}
	if reg.Package != nil && len(reg.Package.AuthConfig) > 0 {
		var authCfg map[string]interface{}
		if json.Unmarshal(reg.Package.AuthConfig, &authCfg) == nil {
			if strings.EqualFold(fmt.Sprint(authCfg["type"]), "composio") {
				return true
			}
		}
	}
	if len(reg.ActionConfig) > 0 {
		var actCfg map[string]interface{}
		if json.Unmarshal(reg.ActionConfig, &actCfg) == nil {
			if strings.EqualFold(fmt.Sprint(actCfg["type"]), "composio") || strings.EqualFold(fmt.Sprint(actCfg["provider"]), "composio") {
				return true
			}
		}
	}
	return false
}

func (s *service) estimateCacheHitsForRun(
	ctx context.Context,
	table *models.TableInstance,
	tableID string,
	workspaceID string,
	req *requests.RunTableRequest,
	sel *runSelection,
) (int, map[string]int) {
	perColHits := make(map[string]int)
	if table == nil || sel == nil || len(sel.rows) == 0 || sel.datasourceRun {
		return 0, perColHits
	}

	colByID := make(map[string]*models.TableColumn, len(table.Columns))
	for i := range table.Columns {
		colByID[table.Columns[i].ID] = &table.Columns[i]
	}

	targetCols := sel.columns
	if len(targetCols) == 0 {
		// Whole-table or row run without explicit columnIds: inspect all runnable non-provider columns.
		for i := range table.Columns {
			c := &table.Columns[i]
			if isWaterfallProviderColumn(c) {
				continue
			}
			if c.ColumnType == "processor" || isWaterfallParentColumn(c) {
				targetCols = append(targetCols, c.ID)
			}
		}
	}

	type colMapping struct {
		priceColID string
		provider   string
		actionType string
		inputMap   map[string]string
	}

	var candidates []colMapping
	allRefCols := make(map[string]struct{})

	for _, colID := range targetCols {
		col := colByID[colID]
		if col == nil {
			continue
		}
		actionCol := col
		if isWaterfallParentColumn(col) {
			actionCol = nil
			for i := range table.Columns {
				child := &table.Columns[i]
				if isWaterfallProviderColumn(child) && child.ParentColumnID != nil && *child.ParentColumnID == col.ID && child.ActionID != nil && *child.ActionID != "" {
					actionCol = child
					break
				}
			}
		}
		if actionCol == nil || actionCol.ColumnType != "processor" || actionCol.ActionID == nil || *actionCol.ActionID == "" || actionCol.ProcessorConfig == nil {
			continue
		}

		cfg := parseProcCacheConfig(actionCol.ProcessorConfig)
		if len(cfg.InputMapping) == 0 {
			continue
		}
		if cfg.AccountID != "" || cfg.AccountIDSnake != "" || cfg.PaginationConfig != nil || cfg.PaginationSnake != nil {
			continue
		}

		reg, err := s.repo.GetActionByID(ctx, *actionCol.ActionID)
		if err != nil || reg == nil || reg.Package == nil || !isEnrichmentCategory(reg.Categories) {
			continue
		}
		if strings.EqualFold(reg.ActionKey, "texau-slack-channel-members") || strings.EqualFold(reg.ID, "texau-slack-channel-members") {
			continue
		}
		if isComposioEstimateRegistry(reg) {
			continue
		}

		for _, v := range cfg.InputMapping {
			for _, m := range estimateTemplateRefRe.FindAllStringSubmatch(v, -1) {
				if len(m) > 1 {
					if ref := strings.TrimSpace(m[1]); ref != "" {
						allRefCols[ref] = struct{}{}
					}
				}
			}
		}

		candidates = append(candidates, colMapping{
			priceColID: col.ID,
			provider:   reg.Package.PackageKey,
			actionType: reg.ActionKey,
			inputMap:   cfg.InputMapping,
		})
	}

	if len(candidates) == 0 {
		return 0, perColHits
	}

	cellValByRowCol := make(map[string]map[string]interface{}, len(sel.rows))
	if len(allRefCols) > 0 {
		refColsSlice := make([]string, 0, len(allRefCols))
		for id := range allRefCols {
			refColsSlice = append(refColsSlice, id)
		}
		cells, err := s.repo.GetCellsByColumnIDsAndRowIDs(ctx, tableID, workspaceID, refColsSlice, sel.rows)
		if err != nil {
			return 0, perColHits
		}
		for i := range cells {
			c := &cells[i]
			if cellValByRowCol[c.RowID] == nil {
				cellValByRowCol[c.RowID] = make(map[string]interface{})
			}
			cellValByRowCol[c.RowID][c.ColumnID] = extractCellValue(c)
		}
	}

	keyGen := estimateCacheKeyGenerator{}
	totalHits := 0
	for _, cand := range candidates {
		hashes := make([]string, 0, len(sel.rows))
		for _, rowID := range sel.rows {
			rowVals := cellValByRowCol[rowID]
			params := make(map[string]interface{}, len(cand.inputMap))
			for paramKey, tmpl := range cand.inputMap {
				refs := estimateTemplateRefRe.FindAllStringSubmatch(tmpl, -1)
				if len(refs) == 0 {
					// Literal/direct field without {{...}} template refs.
					if trimmed := strings.TrimSpace(tmpl); trimmed != "" {
						params[paramKey] = trimmed
					}
					continue
				}
				missingRef := false
				resolved := estimateTemplateRefRe.ReplaceAllStringFunc(tmpl, func(match string) string {
					m := estimateTemplateRefRe.FindStringSubmatch(match)
					if len(m) <= 1 || rowVals == nil {
						missingRef = true
						return ""
					}
					v, ok := rowVals[strings.TrimSpace(m[1])]
					if !ok || v == nil {
						missingRef = true
						return ""
					}
					return fmt.Sprint(v)
				})
				if !missingRef {
					params[paramKey] = resolved
				}
			}
			if len(params) == 0 || containsSensitiveEstimateCacheKeys(params) {
				continue
			}
			hashes = append(hashes, keyGen.GenerateInputHash(params))
		}
		if len(hashes) == 0 {
			continue
		}
		hits, countErr := s.repo.CountEnrichmentCacheHits(ctx, cand.provider, cand.actionType, hashes)
		if countErr != nil || hits <= 0 {
			continue
		}
		if hits > len(sel.rows) {
			hits = len(sel.rows)
		}
		perColHits[cand.priceColID] = hits
		totalHits += hits
	}

	return totalHits, perColHits
}

func isEnrichmentCategory(categories []string) bool {
	for _, c := range categories {
		if strings.Contains(strings.ToLower(c), "enrichment") {
			return true
		}
	}
	return false
}
