package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// prepareListPage keeps row identity and the provider's page length independent of
// which output fields the user mapped. The synthetic extraction is used only as a filter.
// keptIDs are the ids of the records kept, in order.
func prepareListPage(response any, extractions []childColumnExtraction, count int, cfg *entities.PaginationConfig, seen map[string]bool) (_ []childColumnExtraction, fetched, kept int, keptIDs []any, _ error) {
	if cfg == nil || cfg.IdentityPath == "" {
		return extractions, count, count, nil, nil
	}
	ids, err := utils.ExtractWithPositionPreservation(response, cfg.IdentityPath)
	if err != nil {
		return nil, 0, 0, nil, fmt.Errorf("extract list IDs: %w", err)
	}
	if len(ids) == 0 {
		return nil, 0, 0, nil, nil
	}
	for i, ext := range extractions {
		path := utils.GetString(ext.paramSchema, "outputPath")
		if !utils.IsPositionPreservationNeeded(path) && !ext.isWholeList() && len(ext.values) == 1 {
			extractions[i].values = make([]any, len(ids))
			for j := range extractions[i].values {
				extractions[i].values[j] = ext.values[0]
			}
		}
		// Legacy HeyReach list outputs carry type=array for a field that is scalar per item.
		if ext.isWholeList() && len(ext.values) == len(ids) {
			prefix, _, _ := strings.Cut(cfg.IdentityPath, "[*]")
			if strings.HasPrefix(path, prefix+"[*]") {
				extractions[i].perRecord = true
			}
		}
	}
	extractions = append(extractions, childColumnExtraction{childColID: "list-id", values: ids})
	filtered, count := filterExtractionsForDedup(extractions, "list-id", seen)
	return filtered[:len(filtered)-1], len(ids), count, filtered[len(filtered)-1].values, nil
}

func isLastOffsetPage(response any, cfg *entities.PaginationConfig, offset, rawCount, pageSize int) bool {
	if cfg != nil && cfg.TotalCountPath != "" {
		if total, ok := utils.ExtractValueWithJSONPath(response, cfg.TotalCountPath).(float64); ok {
			return offset >= int(total)
		}
	}
	return rawCount < pageSize
}

var (
	errRepeatedListCursor  = errors.New("provider repeated its pagination cursor")
	errListWithoutProgress = errors.New("provider returned no new records on five pages")
	errListPageLimit       = errors.New("pagination reached its safety page limit")
)

func partialListError(saved int, cause error) error {
	reason := "A later page could not be loaded."
	switch {
	case errors.Is(cause, errRepeatedListCursor):
		reason = "The provider repeated its pagination cursor."
	case errors.Is(cause, errListWithoutProgress):
		reason = "The provider returned no new records on five pages."
	case errors.Is(cause, errListPageLimit):
		reason = "The import reached its safety page limit."
	case errors.Is(cause, context.DeadlineExceeded):
		reason = "A later page took too long to load."
	}
	if saved == 1 {
		return fmt.Errorf("Partial import saved 1 row. %s", reason) //nolint:staticcheck // user-facing message
	}
	return fmt.Errorf("Partial import saved %d rows. %s", saved, reason) //nolint:staticcheck // user-facing message
}

// Settle the amount reserved for a failed or empty run, or charge the committed platform rows.
func listCreditSettlement(pricing engines.PricingCredits, reservedMax, platformRows int, completed bool) (string, int) {
	if completed && (platformRows > 0 || (!pricing.SuccessOnly && pricing.PerRecord == 0)) {
		return "success", engines.CalculateTotalCredits(pricing, platformRows)
	}
	return "fail", engines.CalculateTotalCredits(pricing, reservedMax)
}
