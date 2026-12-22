package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitMultiValueInput(t *testing.T) {
	assert.Equal(t,
		[]interface{}{"glass, ceramics and concrete manufacturing", "software development"},
		SplitMultiValueInput(`["glass, ceramics and concrete manufacturing","software development"]`),
	)
	assert.Equal(t,
		[]interface{}{"founder", "vp"},
		SplitMultiValueInput("founder, vp"),
	)
	assert.Empty(t, SplitMultiValueInput(""))
}
