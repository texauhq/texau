package data

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQualifyCellDataFields_PreventsAmbiguousJoinColumns(t *testing.T) {
	got := qualifyCellDataFields([]string{
		"id",
		"rowId",
		"columnId",
		"valueText",
		`cd."id"`,
		"cd.*",
	})
	assert.Equal(t, []string{
		`cd."id"`,
		`cd."rowId"`,
		`cd."columnId"`,
		`cd."valueText"`,
		`cd."id"`,
		"cd.*",
	}, got)
}
