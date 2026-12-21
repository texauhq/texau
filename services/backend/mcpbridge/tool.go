package mcpbridge

import (
	"context"
	"encoding/json"
)

const ServerName = "texau-mcp"

// ServerVersion is reported by `texau-mcp version` and MCP initialize serverInfo.version.
// Release builds override it via -ldflags "-X github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge.ServerVersion=<version>".
var ServerVersion = "0.1.0-preview"

// Tool is one MCP tool. InputSchema is a JSON Schema object.
type Tool struct {
	Name        string
	Description string
	InputSchema map[string]any
	ReadOnly    bool // sets annotations.readOnlyHint
	Handler     func(ctx context.Context, args json.RawMessage) (*ToolResult, error)
}

// ToolResult is a tool's outcome. Structured is marshalled to structuredContent and mirrored as text.
type ToolResult struct {
	Structured map[string]any
	IsError    bool
}

// ErrorResult builds an isError result with the stable code and message.
func ErrorResult(code, message string) *ToolResult {
	return &ToolResult{
		Structured: map[string]any{
			"code":    code,
			"message": message,
		},
		IsError: true,
	}
}
