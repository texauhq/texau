package services

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTableCreditTotals(t *testing.T) {
	totals := tableCreditTotals{"a": 7300, "b": 0}
	require.Equal(t, 7.3, *totals.credits("a"))
	require.Zero(t, *totals.credits("b"))
	require.Nil(t, totals.credits("missing"))
}
