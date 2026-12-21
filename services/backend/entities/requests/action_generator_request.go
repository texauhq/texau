package requests

import (
	"encoding/json"
)

// GenerateActionRequest represents the request to generate an ActionRegistry
type GenerateActionRequest struct {
	CurlCommand string                    `json:"curlCommand" binding:"required"`
	ApiResponse string                    `json:"apiResponse" binding:"required"`
	PackageID   string                    `json:"packageId" binding:"required,uuid"`
	Overrides   *ActionGeneratorOverrides `json:"overrides,omitempty"`
}

// ActionGeneratorOverrides allows manual overrides for generated action data
type ActionGeneratorOverrides struct {
	ActionKey   string   `json:"actionKey,omitempty"`
	DisplayName string   `json:"displayName,omitempty"`
	Description string   `json:"description,omitempty"`
	Categories  []string `json:"categories,omitempty"`
}

// EditActionJsonRequest represents the request to edit an ActionRegistry JSON
type EditActionJsonRequest struct {
	CurrentJson json.RawMessage `json:"currentJson" binding:"required"`
	Instruction string          `json:"instruction" binding:"required"`
}

// SaveActionRequest represents the request to save an ActionRegistry to the database
type SaveActionRequest struct {
	ActionData json.RawMessage `json:"actionData" binding:"required"`
}

// UpdateActionRequest represents the request to update an existing ActionRegistry
type UpdateActionRequest struct {
	ActionData json.RawMessage `json:"actionData" binding:"required"`
}

// ValidateActionRequest represents the request to validate an ActionRegistry without saving
type ValidateActionRequest struct {
	ActionData json.RawMessage `json:"actionData" binding:"required"`
}

// BatchGenerateActionsRequest represents the request to batch generate multiple actions
type BatchGenerateActionsRequest struct {
	Actions []GenerateActionRequest `json:"actions" binding:"required,min=1,max=20"`
}

// ExecuteCurlRequest represents the request to execute a cURL command
type ExecuteCurlRequest struct {
	CurlCommand string `json:"curlCommand" binding:"required"`
	PackageID   string `json:"packageId" binding:"required,uuid"`
	AdminUserID string `json:"-"` // Set by handler from auth context, not from JSON
}

// TestActionRequest represents the request to test an action
type TestActionRequest struct {
	ActionData  json.RawMessage   `json:"actionData" binding:"required"`
	TestInputs  map[string]string `json:"testInputs" binding:"required"`
	PackageID   string            `json:"packageId" binding:"required,uuid"`
	AdminUserID string            `json:"-"` // Set by handler from auth context, not from JSON
}
