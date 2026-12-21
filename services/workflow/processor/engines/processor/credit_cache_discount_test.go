package processor

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestExtractCreditsFromPricing_CacheHitAppliesHalfDiscount(t *testing.T) {
	engine := &Engine{}

	tests := []struct {
		name            string
		pricingJSON     string
		fromCache       bool
		expectedCredits int
	}{
		{
			name:            "full charge when not from cache",
			pricingJSON:     `{"credits":{"basic":1}}`,
			fromCache:       false,
			expectedCredits: 1000,
		},
		{
			name:            "half charge on cache hit for 1 credit action",
			pricingJSON:     `{"credits":{"basic":1}}`,
			fromCache:       true,
			expectedCredits: 500,
		},
		{
			name:            "half charge on cache hit for 10 credit action",
			pricingJSON:     `{"credits":{"basic":10}}`,
			fromCache:       true,
			expectedCredits: 5000,
		},
		{
			name:            "half charge on cache hit for fractional credit action",
			pricingJSON:     `{"credits":{"basic":0.5}}`,
			fromCache:       true,
			expectedCredits: 250,
		},
		{
			name:            "zero pricing remains zero on cache hit",
			pricingJSON:     `{"credits":{"basic":0}}`,
			fromCache:       true,
			expectedCredits: 0,
		},
		{
			name:            "empty pricing config on cache hit stays zero",
			pricingJSON:     "",
			fromCache:       true,
			expectedCredits: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := engine.extractCreditsFromPricing(tt.pricingJSON, tt.fromCache, false)
			require.Equal(t, tt.expectedCredits, got)
		})
	}
}

func TestGetCreditsToCharge_RegularProcessorCacheDiscount(t *testing.T) {
	engine := &Engine{}
	actionRegistry := &entities.ActionRegistry{
		PricingConfig: `{"credits":{"basic":2}}`,
	}

	fullCharge := engine.getCreditsToCharge(false, false, false, nil, actionRegistry)
	require.Equal(t, 2000, fullCharge, "non-cache hit should charge full 2 credits (2000 milicredits)")

	cacheCharge := engine.getCreditsToCharge(false, true, false, nil, actionRegistry)
	require.Equal(t, 1000, cacheCharge, "cache hit should charge half (1000 milicredits)")
	require.Equal(t, fullCharge/2, cacheCharge, "cache charge must be exactly half of full charge")
}

func TestGetCreditsToCharge_MultiOutputPerRecordSkipsBasicCharge(t *testing.T) {
	engine := &Engine{}
	actionRegistry := &entities.ActionRegistry{
		PricingConfig: `{"credits":{"basic":2,"per_record":1}}`,
		ActionLabels:  `{"isProcessorMultiOutput":true}`,
	}

	require.Equal(t, 0, engine.getCreditsToCharge(false, false, false, nil, actionRegistry))
	require.Equal(t, 0, engine.getCreditsToCharge(false, true, false, nil, actionRegistry))
}

func TestGetSuccessCredits_HostedWorkEmailWaterfallCacheDiscount(t *testing.T) {
	engine := &Engine{config: &entities.Config{Features: edition.Features{PlatformProvidersEnabled: true}}}
	waterfallCredits := 4000
	waterfallTemplate := &entities.WaterfallTemplate{
		TemplateKey:        "work-email-finder",
		CreditCostEstimate: &waterfallCredits,
	}
	actionRegistry := &entities.ActionRegistry{
		PricingConfig: `{"credits":{"basic":0.77}}`,
	}

	fullCharge := engine.getSuccessCredits(true, false, false, waterfallTemplate, actionRegistry)
	require.Equal(t, 770, fullCharge)

	cacheCharge := engine.getSuccessCredits(true, true, false, waterfallTemplate, actionRegistry)
	require.Equal(t, 385, cacheCharge)
	require.Equal(t, fullCharge/2, cacheCharge)
}

func TestGetCreditsToCharge_WaterfallFallbackToPricingWhenEstimateMissing(t *testing.T) {
	engine := &Engine{}
	// Waterfall template present but CreditCostEstimate is nil — should fall back to action pricing.
	waterfallTemplate := &entities.WaterfallTemplate{CreditCostEstimate: nil}
	actionRegistry := &entities.ActionRegistry{
		PricingConfig: `{"credits":{"basic":3}}`,
	}

	fullCharge := engine.getCreditsToCharge(true, false, false, waterfallTemplate, actionRegistry)
	require.Equal(t, 3000, fullCharge)

	cacheCharge := engine.getCreditsToCharge(true, true, false, waterfallTemplate, actionRegistry)
	require.Equal(t, 1500, cacheCharge, "cache hit with fallback pricing should still apply 50% discount")
}

func TestGetCreditsToCharge_CacheDiscountPreservesMilicreditPrecision(t *testing.T) {
	engine := &Engine{}

	// 1 credit = 1000 milicredits → half = 500 milicredits (exact).
	// 0.5 credit = 500 milicredits → half = 250 milicredits (exact).
	// 0.1 credit = 100 milicredits → half = 50 milicredits (exact).
	tests := []struct {
		name             string
		pricingJSON      string
		expectedFull     int
		expectedCacheHit int
	}{
		{"1 credit -> 500 milicredits on cache", `{"credits":{"basic":1}}`, 1000, 500},
		{"0.5 credit -> 250 milicredits on cache", `{"credits":{"basic":0.5}}`, 500, 250},
		{"0.1 credit -> 50 milicredits on cache", `{"credits":{"basic":0.1}}`, 100, 50},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actionRegistry := &entities.ActionRegistry{PricingConfig: tt.pricingJSON}

			require.Equal(t, tt.expectedFull, engine.getCreditsToCharge(false, false, false, nil, actionRegistry))
			require.Equal(t, tt.expectedCacheHit, engine.getCreditsToCharge(false, true, false, nil, actionRegistry))
		})
	}
}

func TestGetCreditsToCharge_RichAPIDiscount(t *testing.T) {
	engine := &Engine{}

	tests := []struct {
		name            string
		richAPIVerified bool
		basicCredits    int
		expected        int
	}{
		{"verified charges nothing", true, 1, 0},
		{"not verified charges full", false, 1, 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := &entities.ActionRegistry{PricingConfig: fmt.Sprintf(`{"credits":{"basic":%d}}`, tt.basicCredits)}
			got := engine.getCreditsToCharge(false, false, tt.richAPIVerified, nil, registry)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestGetCreditsToCharge_RichAPIDiscountStacksWithCacheDiscount(t *testing.T) {
	engine := &Engine{}
	actionRegistry := &entities.ActionRegistry{PricingConfig: `{"credits":{"basic":10}}`}

	// A verified RichAPI connection always charges zero, regardless of cache state.
	got := engine.getCreditsToCharge(false, true, true, nil, actionRegistry)
	assert.Equal(t, 0, got)
}

func TestExtractCreditsFromPricing_RichAPIDiscount(t *testing.T) {
	engine := &Engine{}

	assert.Equal(t, 0, engine.extractCreditsFromPricing(`{"credits":{"basic":1}}`, false, true))
	assert.Equal(t, 1000, engine.extractCreditsFromPricing(`{"credits":{"basic":1}}`, false, false))
}

// The backend refuses per-record actions as waterfall providers because a custom waterfall
// charges nothing for them. If this starts to fail, that rule (waterfall_pricing.go) can go.
func TestGetSuccessCredits_PerRecordProviderInCustomWaterfallIsFree(t *testing.T) {
	engine := &Engine{config: &entities.Config{Features: edition.Features{PlatformProvidersEnabled: true}}}
	leadSearch := &entities.ActionRegistry{ActionKey: "texau-lead-search", PricingConfig: `{"credits":{"basic":0,"per_record":1}}`}
	assert.Zero(t, engine.getSuccessCredits(true, false, false, nil, leadSearch))
}
