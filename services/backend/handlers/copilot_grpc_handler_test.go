package handlers

import (
	"fmt"
	"testing"

	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

func TestCreditsPtrToInt32(t *testing.T) {
	t.Run("nil pointer returns zero", func(t *testing.T) {
		if got := creditsPtrToInt32(nil); got != 0 {
			t.Fatalf("expected 0, got %d", got)
		}
	})

	t.Run("fractional value converts to milicredits", func(t *testing.T) {
		value := 1.9
		if got := creditsPtrToInt32(&value); got != 1900 {
			t.Fatalf("expected 1900, got %d", got)
		}
	})
}

func TestCreditsToInt32(t *testing.T) {
	tests := []struct {
		name  string
		input float64
		want  int32
	}{
		{name: "zero", input: 0, want: 0},
		{name: "whole", input: 2, want: 2000},
		{name: "fractional", input: 2.75, want: 2750},
		{name: "rounding down", input: 0.0004, want: 0},
		{name: "rounding up", input: 0.0005, want: 1},
		{name: "small fractional", input: 0.015, want: 15},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := creditsToInt32(tt.input); got != tt.want {
				t.Fatalf("input %f: expected %d, got %d", tt.input, tt.want, got)
			}
		})
	}
}

func TestIsFormulaValidationError(t *testing.T) {
	t.Run("domain validation error returns true", func(t *testing.T) {
		if !isFormulaValidationError(backendErrors.NewValidationError("bad formula", nil)) {
			t.Fatal("expected validation error to be detected")
		}
	})

	t.Run("plain internal error returns false", func(t *testing.T) {
		if isFormulaValidationError(fmt.Errorf("invalid api key")) {
			t.Fatal("expected plain internal error to be ignored")
		}
	})
}
