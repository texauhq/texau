package engines

import (
	"encoding/json"
	"fmt"
	"math"
)

const MilicreditsPerCredit = 1000

// PricingCredits holds the parsed credit values from a PricingConfig JSON.
type PricingCredits struct {
	SuccessOnly bool // Flat-price executions require delivered records when true.
	Basic       int  // Flat credits charged once per execution (credits.basic), in milicredits.
	PerRecord   int  // Credits charged per result row (credits.per_record), in milicredits.
}

// ParsePricingCredits extracts credit values from ActionRegistry.PricingConfig JSON.
// Returns zero values if the fields are absent. All returned values are milicredits.
func ParsePricingCredits(pricingConfigJSON string) PricingCredits {
	if pricingConfigJSON == "" {
		return PricingCredits{}
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(pricingConfigJSON), &parsed); err != nil {
		return PricingCredits{}
	}

	var result PricingCredits
	if credits, ok := parsed["credits"].(map[string]interface{}); ok {
		result.SuccessOnly, _ = credits["success_only"].(bool)
		if v, ok := credits["basic"].(float64); ok {
			result.Basic = int(math.Round(v * MilicreditsPerCredit))
		}
		if v, ok := credits["per_record"].(float64); ok {
			result.PerRecord = int(math.Round(v * MilicreditsPerCredit))
		}
	}

	return result
}

// HasPerRecordPrice reports whether an action is priced per record, read as the backend does when
// it leaves such a provider out of a waterfall: also from a config that is encoded twice and from
// an amount written as text. A config that cannot be read has no such price.
func HasPerRecordPrice(pricingConfigJSON string) bool {
	var encoded string
	if json.Unmarshal([]byte(pricingConfigJSON), &encoded) == nil {
		pricingConfigJSON = encoded
	}
	var parsed struct {
		Credits map[string]interface{} `json:"credits"`
	}
	if json.Unmarshal([]byte(pricingConfigJSON), &parsed) != nil {
		return false
	}
	var amount float64
	switch v := parsed.Credits["per_record"].(type) {
	case float64:
		amount = v
	case string:
		if _, err := fmt.Sscanf(v, "%f", &amount); err != nil {
			return false
		}
	}
	return math.Round(amount*MilicreditsPerCredit) > 0
}

// CalculateTotalCredits returns the total milicredits to charge for an execution.
func CalculateTotalCredits(pricing PricingCredits, rowsAffected int) int {
	if pricing.PerRecord > 0 {
		return pricing.PerRecord * rowsAffected
	}

	return pricing.Basic
}
