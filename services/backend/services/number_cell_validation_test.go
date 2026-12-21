package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestNumberCellError(t *testing.T) {
	numCol := &models.TableColumn{DisplayName: "Price", DataType: "number"}
	for _, ok := range []interface{}{"150", "-3", "3.14", " 42 ", "-0.5", "", nil, 7.5, 3, float64(-1), "1e3", "5.", ".5", "+5", "1.5E+10"} {
		assert.Empty(t, numberCellError(numCol, ok), "%#v should be accepted", ok)
	}
	for _, bad := range []interface{}{"abc", "$5", "1,234", "--3", ".", "e3", "1e", "0x10", "NaN", "Inf", "1 2", true, map[string]interface{}{"a": 1}} {
		assert.Equal(t, "Price expects a number", numberCellError(numCol, bad), "%#v should be refused", bad)
	}
	assert.Empty(t, numberCellError(&models.TableColumn{DisplayName: "Name", DataType: "text"}, "abc"))
	num := "number"
	semNum := &models.TableColumn{DisplayName: "Qty", DataType: "number", DataSemanticType: &num}
	assert.Empty(t, numberCellError(semNum, "1,234"), "the number formatter strips the comma")
	assert.Equal(t, "Qty expects a number", numberCellError(semNum, "abc"))
	assert.Equal(t, "Qty expects a number", numberCellError(semNum, ","))
	semNum.SkipFormatting = true
	assert.Equal(t, "Qty expects a number", numberCellError(semNum, "1,234"), "stored as typed when formatting is off")
	cur := "currency"
	assert.Empty(t, numberCellError(&models.TableColumn{DisplayName: "Amt", DataType: "number", DataSemanticType: &cur}, "$5"))
}
