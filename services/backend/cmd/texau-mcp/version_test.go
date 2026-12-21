package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge"
)

func TestVersionLineReflectsServerVersion(t *testing.T) {
	assert.Equal(t, "texau-mcp 0.1.0-preview\n", versionLine())

	orig := mcpbridge.ServerVersion
	mcpbridge.ServerVersion = "1.2.3"
	t.Cleanup(func() { mcpbridge.ServerVersion = orig })

	assert.Equal(t, "texau-mcp 1.2.3\n", versionLine())
}
