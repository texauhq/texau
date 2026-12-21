package services

import (
	"fmt"
	"math"
)

const milicreditsPerCredit = 1000

func pricingCreditsToMilicredits(value float64) int {
	return int(math.Round(value * milicreditsPerCredit))
}

func parsePricingCreditsValue(value interface{}) (int, bool) {
	switch v := value.(type) {
	case float64:
		return pricingCreditsToMilicredits(v), true
	case int:
		return v * milicreditsPerCredit, true
	case int64:
		return int(v) * milicreditsPerCredit, true
	case string:
		var parsed float64
		if _, err := fmt.Sscanf(v, "%f", &parsed); err == nil {
			return pricingCreditsToMilicredits(parsed), true
		}
	}

	return 0, false
}
