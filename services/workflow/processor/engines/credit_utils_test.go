package engines

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParsePricingCredits(t *testing.T) {
	tests := []struct {
		name           string
		pricingJSON    string
		expectedBasic  int
		expectedPerRec int
	}{
		{
			name:           "empty string",
			pricingJSON:    "",
			expectedBasic:  0,
			expectedPerRec: 0,
		},
		{
			name:           "invalid JSON",
			pricingJSON:    `{invalid}`,
			expectedBasic:  0,
			expectedPerRec: 0,
		},
		{
			name:           "missing credits key",
			pricingJSON:    `{"other":"field"}`,
			expectedBasic:  0,
			expectedPerRec: 0,
		},
		{
			name:           "basic only",
			pricingJSON:    `{"credits":{"basic":5}}`,
			expectedBasic:  5000,
			expectedPerRec: 0,
		},
		{
			name:           "per_record only",
			pricingJSON:    `{"credits":{"per_record":0.5}}`,
			expectedBasic:  0,
			expectedPerRec: 500,
		},
		{
			name:           "both basic and per_record",
			pricingJSON:    `{"credits":{"basic":2,"per_record":1.5}}`,
			expectedBasic:  2000,
			expectedPerRec: 1500,
		},
		{
			name:           "basic as string is ignored",
			pricingJSON:    `{"credits":{"basic":"ten"}}`,
			expectedBasic:  0,
			expectedPerRec: 0,
		},
		{
			name:           "per_record as integer",
			pricingJSON:    `{"credits":{"per_record":2}}`,
			expectedBasic:  0,
			expectedPerRec: 2000,
		},
		{
			name:           "zero values",
			pricingJSON:    `{"credits":{"basic":0,"per_record":0}}`,
			expectedBasic:  0,
			expectedPerRec: 0,
		},
		{
			name:           "extra fields ignored",
			pricingJSON:    `{"credits":{"basic":3,"per_record":0.25},"rate_limit_per_minute":60}`,
			expectedBasic:  3000,
			expectedPerRec: 250,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParsePricingCredits(tt.pricingJSON)
			assert.Equal(t, tt.expectedBasic, result.Basic, "Basic credits mismatch")
			assert.Equal(t, tt.expectedPerRec, result.PerRecord, "PerRecord credits mismatch")
		})
	}
}

func TestCalculateTotalCredits(t *testing.T) {
	tests := []struct {
		name            string
		perRecord       int
		basic           int
		rowsAffected    int
		expectedCredits int
	}{
		{
			name:            "whole number per_record, exact result",
			perRecord:       1000,
			rowsAffected:    10,
			expectedCredits: 10000,
		},
		{
			name:            "fractional per_record is exact",
			perRecord:       500,
			rowsAffected:    3,
			expectedCredits: 1500,
		},
		{
			name:            "small per_record, many rows",
			perRecord:       100,
			rowsAffected:    5,
			expectedCredits: 500,
		},
		{
			name:            "per_record, zero rows affected",
			perRecord:       1500,
			rowsAffected:    0,
			expectedCredits: 0,
		},
		{
			name:            "per_record exactly integer result",
			perRecord:       250,
			rowsAffected:    4,
			expectedCredits: 1000,
		},
		{
			name:            "basic credits, per_record absent",
			perRecord:       0,
			basic:           5000,
			rowsAffected:    100,
			expectedCredits: 5000,
		},
		{
			name:            "basic zero, per_record zero",
			perRecord:       0,
			basic:           0,
			rowsAffected:    50,
			expectedCredits: 0,
		},
		{
			name:            "basic credits, zero rows",
			perRecord:       0,
			basic:           3000,
			rowsAffected:    0,
			expectedCredits: 3000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pricing := PricingCredits{Basic: tt.basic, PerRecord: tt.perRecord}
			assert.Equal(t, tt.expectedCredits, CalculateTotalCredits(pricing, tt.rowsAffected))
		})
	}
}
