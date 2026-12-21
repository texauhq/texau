package services

import (
	"context"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func strp(s string) *string { return &s }

func TestEvaluateConditionEmptiness(t *testing.T) {
	s := &service{}
	cases := []struct {
		name      string
		cell      *models.CellData
		wantEmpty bool
	}{
		{"no cell", nil, true},
		{"nil value not_found", &models.CellData{ProcessingStatus: "not_found"}, true},
		{"empty text", &models.CellData{ValueText: strp("")}, true},
		{"blank text", &models.CellData{ValueText: strp("   ")}, true},
		{"json null", &models.CellData{ValueJson: []byte("null")}, true},
		{"json empty array", &models.CellData{ValueJson: []byte("[]")}, true},
		{"json empty object", &models.CellData{ValueJson: []byte("{}")}, true},
		{"text value", &models.CellData{ValueText: strp("a@b.co")}, false},
	}
	for _, c := range cases {
		cm := map[string]*models.CellData{}
		if c.cell != nil {
			cm["col"] = c.cell
		}
		isEmpty := s.evaluateCondition(context.Background(), filterCondition{ColumnID: "col", Operator: conditionOpIsEmpty}, cm, nil)
		notEmpty := s.evaluateCondition(context.Background(), filterCondition{ColumnID: "col", Operator: conditionOpIsNotEmpty}, cm, nil)
		if isEmpty != c.wantEmpty || notEmpty == c.wantEmpty {
			t.Errorf("%s: is_empty=%v is_not_empty=%v want empty=%v", c.name, isEmpty, notEmpty, c.wantEmpty)
		}
	}
}
