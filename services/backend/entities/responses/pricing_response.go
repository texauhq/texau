package responses

// PricingLimits holds plan limits. A nil value means no limit or unknown.
type PricingLimits struct {
	Workbooks       *int `json:"workbooks"`
	RowsPerWorkbook *int `json:"rowsPerWorkbook"`
	ActionsPerMonth *int `json:"actionsPerMonth"`
	Columns         *int `json:"columns"`
}

// WorkspacePricing is the pricing model a workspace is on.
// Model is "legacy" or "v3"; Plan is "free", "pro" or "unknown".
type WorkspacePricing struct {
	Model         string        `json:"model"`
	Plan          string        `json:"plan"`
	Limits        PricingLimits `json:"limits"`
	CarryOverDays int           `json:"carryOverDays"`
}

func intPtr(v int) *int { return &v }

// LegacyPricing is returned for every workspace until v3 pricing goes live.
func LegacyPricing() WorkspacePricing {
	return WorkspacePricing{Model: "legacy", Plan: "unknown"}
}

// V3FreePricing and V3ProPricing are the v3 plan numbers (docs/contracts/money.md in texau-v3-fe).
// Not served yet; GET /workspaces/:id/pricing returns LegacyPricing until enabled.
func V3FreePricing() WorkspacePricing {
	return WorkspacePricing{
		Model: "v3",
		Plan:  "free",
		Limits: PricingLimits{
			Workbooks:       intPtr(3),
			RowsPerWorkbook: intPtr(1000),
			ActionsPerMonth: intPtr(1000),
			Columns:         intPtr(100),
		},
		CarryOverDays: 30,
	}
}

func V3ProPricing() WorkspacePricing {
	return WorkspacePricing{
		Model: "v3",
		Plan:  "pro",
		Limits: PricingLimits{
			RowsPerWorkbook: intPtr(100000),
			ActionsPerMonth: intPtr(100000),
			Columns:         intPtr(100),
		},
		CarryOverDays: 30,
	}
}
