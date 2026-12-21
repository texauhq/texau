package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// BuildTools returns the tools to serve: the read tools always, and the write tools only when
// cfg.EnableWrites is true.
func BuildTools(cfg Config, c *Client) []Tool {
	tools := readTools(cfg, c)
	tools = append(tools, accountTools(cfg, c)...)
	tools = append(tools, catalogTools(cfg, c)...)
	tools = append(tools, bundleReadTools(cfg, c)...)
	if cfg.EnableWrites {
		orgs := newOrgCache()
		tools = append(tools, writeTools(cfg, c, orgs)...)
		tools = append(tools, buildTools(cfg, c)...)
		// import_rows reads files from this computer: only from the folder the person chose.
		if cfg.ImportDir != "" {
			tools = append(tools, importTool(cfg, c))
		}
		tools = append(tools, testColumnTool(cfg, c, orgs))
		tools = append(tools, bundleWriteTools(cfg, c)...)
	}
	return tools
}

// objectSchema builds a closed JSON Schema object with the given properties and required names.
func objectSchema(properties map[string]any, required ...string) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	if required == nil {
		required = []string{}
	}
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             required,
		"additionalProperties": false,
	}
}

func uuidProperty(description string) map[string]any {
	return map[string]any{
		"type":        "string",
		"format":      "uuid",
		"description": description,
	}
}

const workspaceIDDescription = "Workspace ID from list_workspaces. Optional when TEXAU_WORKSPACE_ID is set."

func invalidArgs(message string) *ToolError {
	return &ToolError{Code: "invalid_arguments", Message: message}
}

// decodeArgs decodes a JSON object into dst, rejecting unknown fields, non-objects and trailing data.
func decodeArgs(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		trimmed = []byte("{}")
	}
	if trimmed[0] != '{' {
		return invalidArgs("arguments must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalidArgs("invalid arguments: " + err.Error())
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalidArgs("invalid arguments: unexpected data after the arguments object")
	}
	return nil
}

// parseUUID accepts only the canonical 36-character form and returns it in lower case.
func parseUUID(name, value string) (string, error) {
	if value == "" {
		return "", invalidArgs(name + " is required")
	}
	if len(value) != 36 {
		return "", invalidArgs(name + " must be a UUID")
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		return "", invalidArgs(name + " must be a UUID")
	}
	return parsed.String(), nil
}

// workspaceFor resolves the workspace (argument, then TEXAU_WORKSPACE_ID) and checks it is a UUID.
func workspaceFor(ctx context.Context, c *Client, arg string) (string, error) {
	ws, err := c.ResolveWorkspace(ctx, strings.TrimSpace(arg))
	if err != nil {
		return "", err
	}
	if _, perr := parseUUID("workspace_id", ws); perr != nil {
		return "", invalidArgs("workspace_id must be a UUID; call list_workspaces to find one")
	}
	return strings.ToLower(ws), nil
}

// positiveInt validates an optional whole-number argument of at least 1, returning def when absent.
func positiveInt(name string, v *float64, def int) (int, error) {
	return wholeNumber(name, v, def, 1)
}

// nonNegativeInt validates an optional whole-number argument of at least 0, returning def when absent.
func nonNegativeInt(name string, v *float64, def int) (int, error) {
	return wholeNumber(name, v, def, 0)
}

func wholeNumber(name string, v *float64, def, minimum int) (int, error) {
	if v == nil {
		return def, nil
	}
	f := *v
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < float64(minimum) || f > math.MaxInt32 {
		return 0, invalidArgs(name + " must be a whole number of at least " + strconv.Itoa(minimum))
	}
	return int(f), nil
}
