package formula

import "testing"

// The E-Commerce "units to cover the service price" formula must return an empty value, not an
// error, when the unit price is empty, missing, zero or not a number. IF is lazy, so the division
// in the untaken branch never runs.
func TestEvaluate_EcommerceBreakEvenWithEmptyUnitPrice(t *testing.T) {
	const f = `IF(COALESCE({{unit_price_usd}}, 0) > 0, CEIL(COALESCE({{service_price_usd}}, 0) / {{unit_price_usd}}), "")`

	cases := []struct {
		name   string
		values map[string]any
		want   any
	}{
		{"empty string price", map[string]any{"unit_price_usd": "", "service_price_usd": 500.0}, ""},
		{"missing price", map[string]any{"service_price_usd": 500.0}, ""},
		{"nil price", map[string]any{"unit_price_usd": nil, "service_price_usd": 500.0}, ""},
		{"null string price", map[string]any{"unit_price_usd": "null", "service_price_usd": 500.0}, ""},
		{"zero price", map[string]any{"unit_price_usd": 0.0, "service_price_usd": 500.0}, ""},
		{"text price", map[string]any{"unit_price_usd": "n/a", "service_price_usd": 500.0}, ""},
		{"price 80", map[string]any{"unit_price_usd": 80.0, "service_price_usd": 500.0}, 7.0},
		{"price as string", map[string]any{"unit_price_usd": "79.99", "service_price_usd": 500.0}, 7.0},
		{"missing service price", map[string]any{"unit_price_usd": 80.0}, 0.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Evaluate(f, &EvalContext{Values: tc.values})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}
