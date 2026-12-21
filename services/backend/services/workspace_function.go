package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
	"gorm.io/gorm"
)

var workspaceFunctionSlugRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,126}[a-z0-9]$`)
var workspaceFunctionTemplateVariable = regexp.MustCompile(`\{\{[a-zA-Z0-9_.-]+\}\}`)
var workspaceFunctionHostParamRegex = regexp.MustCompile(`:[a-zA-Z_][a-zA-Z0-9_]*`)

const workspaceFunctionEncryptedHeader = "__ENCRYPTED__"

type workspaceFunctionReaderRoleKey struct{}

// WithWorkspaceFunctionReaderRole carries the authorized workspace role for function reads.
func WithWorkspaceFunctionReaderRole(ctx context.Context, role models.WorkspaceRole) context.Context {
	return context.WithValue(ctx, workspaceFunctionReaderRoleKey{}, role)
}

func workspaceFunctionReadOnly(ctx context.Context) bool {
	role, _ := ctx.Value(workspaceFunctionReaderRoleKey{}).(models.WorkspaceRole)
	return !models.HasWorkspaceRoleOrAbove(role, models.WorkspaceRoleEditor)
}

func isWorkspaceFunctionHeaderMarker(value interface{}) bool {
	text, ok := value.(string)
	return ok && (text == responses.StoredConfigRedaction || text == workspaceFunctionEncryptedHeader)
}

// CreateWorkspaceFunctionRequest defines input for creating a reusable WorkspaceFunction.
type CreateWorkspaceFunctionRequest struct {
	Name          string          `json:"name" binding:"required"`
	Slug          string          `json:"slug" binding:"required"`
	Description   *string         `json:"description"`
	InputSchema   json.RawMessage `json:"inputSchema"`
	Steps         json.RawMessage `json:"steps" binding:"required"`
	OutputMapping models.JSONB    `json:"outputMapping"`
	IsActive      *bool           `json:"isActive"`
}

// UpdateWorkspaceFunctionRequest defines mutable fields on a WorkspaceFunction.
type UpdateWorkspaceFunctionRequest struct {
	Name          *string         `json:"name"`
	Description   *string         `json:"description"`
	InputSchema   json.RawMessage `json:"inputSchema"`
	Steps         json.RawMessage `json:"steps"`
	OutputMapping models.JSONB    `json:"outputMapping"`
	IsActive      *bool           `json:"isActive"`
}

func validateWorkspaceFunctionInputSchema(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	var schema []interface{}
	if err := json.Unmarshal(raw, &schema); err != nil || schema == nil {
		return backenderr.NewValidationError("inputSchema must be a valid JSON array", nil)
	}
	return nil
}

func validateWorkspaceFunctionOutputMapping(outMap models.JSONB) error {
	for k, v := range outMap {
		if strings.TrimSpace(k) == "" {
			return backenderr.NewValidationError("outputMapping keys cannot be empty", nil)
		}
		if _, ok := v.(string); !ok {
			return backenderr.NewValidationError(fmt.Sprintf("outputMapping[%q] must be a string expression", k), nil)
		}
	}
	return nil
}

func validateWorkspaceFunctionJSONTokens(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return backenderr.NewValidationError("steps must be valid JSON", nil)
	}
	switch v := tok.(type) {
	case json.Delim:
		switch v {
		case '{':
			seenFold := make(map[string]struct{})
			seenDest := make(map[string]struct{})
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return backenderr.NewValidationError("steps must be valid JSON", nil)
				}
				key, ok := keyTok.(string)
				if !ok {
					return backenderr.NewValidationError("steps object key must be a string", nil)
				}
				folded := columncfg.Fold(key)
				if _, dup := seenFold[folded]; dup {
					return backenderr.NewValidationError(fmt.Sprintf("duplicate or case-ambiguous field %q in steps", key), nil)
				}
				seenFold[folded] = struct{}{}

				destFold := foldWorkspaceFunctionFieldKey(key)
				if isWorkspaceFunctionDestinationKey(destFold) || destFold == "headers" {
					if _, dup := seenDest[destFold]; dup {
						return backenderr.NewValidationError(fmt.Sprintf("duplicate or ambiguous destination/header field %q in steps", key), nil)
					}
					seenDest[destFold] = struct{}{}
				}
				if err := validateWorkspaceFunctionJSONTokens(dec); err != nil {
					return err
				}
			}
			if _, err := dec.Token(); err != nil {
				return backenderr.NewValidationError("steps must be valid JSON", nil)
			}
		case '[':
			for dec.More() {
				if err := validateWorkspaceFunctionJSONTokens(dec); err != nil {
					return err
				}
			}
			if _, err := dec.Token(); err != nil {
				return backenderr.NewValidationError("steps must be valid JSON", nil)
			}
		}
	case string:
		if strings.HasPrefix(strings.TrimSpace(v), "enc:") {
			return backenderr.NewValidationError("steps cannot submit raw encrypted ciphertext", nil)
		}
	}
	return nil
}

func validateWorkspaceFunctionSteps(raw json.RawMessage) error {
	if len(raw) == 0 {
		return backenderr.NewValidationError("steps must be a non-empty JSON array", nil)
	}
	tokenDec := json.NewDecoder(bytes.NewReader(raw))
	tokenDec.UseNumber()
	if err := validateWorkspaceFunctionJSONTokens(tokenDec); err != nil {
		return err
	}
	if _, err := tokenDec.Token(); !errors.Is(err, io.EOF) {
		return backenderr.NewValidationError("steps must be a single valid JSON array", nil)
	}
	var steps []map[string]interface{}
	if err := json.Unmarshal(raw, &steps); err != nil {
		return backenderr.NewValidationError("steps must be a valid JSON array", nil)
	}
	if len(steps) == 0 {
		return backenderr.NewValidationError("steps must contain at least one step", nil)
	}
	if len(steps) > 25 {
		return backenderr.NewValidationError("steps cannot exceed 25 steps", nil)
	}
	for i, step := range steps {
		var stepType string
		for k, val := range step {
			if columncfg.Fold(k) == "TYPE" {
				stepType, _ = val.(string)
				break
			}
		}
		switch strings.TrimSpace(stepType) {
		case "transform", "formula", "action", "http_endpoint":
		default:
			return backenderr.NewValidationError(fmt.Sprintf("step %d has unsupported type %q", i, stepType), nil)
		}
	}
	return nil
}

func (s *service) encryptWorkspaceFunctionHeadersMap(headers map[string]interface{}, encKey string, keepEncrypted bool) error {
	for k, v := range headers {
		vStr, ok := v.(string)
		if !ok || vStr == "" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(vStr), "enc:") {
			return backenderr.NewValidationError(fmt.Sprintf("header %q cannot submit raw encrypted ciphertext", k), nil)
		}
		if responses.IsPureHeaderPlaceholder(vStr) || workspaceFunctionTemplateVariable.MatchString(vStr) {
			continue
		}
		if keepEncrypted && isWorkspaceFunctionHeaderMarker(vStr) {
			continue
		}
		encrypted, err := utils.Encrypt(vStr, encKey)
		if err != nil {
			return fmt.Errorf("failed to encrypt header %q: %w", k, err)
		}
		headers[k] = encrypted
	}
	return nil
}

func (s *service) encryptWorkspaceFunctionNodeHeaders(value interface{}, encKey string, keepEncrypted bool) (bool, error) {
	changed := false
	switch node := value.(type) {
	case map[string]interface{}:
		for key, entry := range node {
			if columncfg.Fold(key) == "HEADERS" {
				if headers, ok := entry.(map[string]interface{}); ok && headers != nil {
					if err := s.encryptWorkspaceFunctionHeadersMap(headers, encKey, keepEncrypted); err != nil {
						return false, err
					}
					changed = true
				}
				continue
			}
			subChanged, err := s.encryptWorkspaceFunctionNodeHeaders(entry, encKey, keepEncrypted)
			if err != nil {
				return false, err
			}
			if subChanged {
				changed = true
			}
		}
	case []interface{}:
		for _, entry := range node {
			subChanged, err := s.encryptWorkspaceFunctionNodeHeaders(entry, encKey, keepEncrypted)
			if err != nil {
				return false, err
			}
			if subChanged {
				changed = true
			}
		}
	}
	return changed, nil
}

func (s *service) encryptWorkspaceFunctionSteps(raw json.RawMessage, keepEncrypted bool) (json.RawMessage, error) {
	if len(raw) == 0 || s.config == nil || s.config.EncryptionKey == "" {
		return raw, nil
	}
	var steps []map[string]interface{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&steps); err != nil {
		return nil, backenderr.NewValidationError("steps must be a valid JSON array", nil)
	}
	encKey := s.config.EncryptionKey
	changed := false
	for _, step := range steps {
		var stepType string
		for k, val := range step {
			if columncfg.Fold(k) == "TYPE" {
				stepType, _ = val.(string)
				break
			}
		}
		if strings.TrimSpace(stepType) != "http_endpoint" {
			continue
		}
		stepChanged, err := s.encryptWorkspaceFunctionNodeHeaders(step, encKey, keepEncrypted)
		if err != nil {
			return nil, err
		}
		if stepChanged {
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	encoded, err := json.Marshal(steps)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal encrypted steps: %w", err)
	}
	return encoded, nil
}

func redactWorkspaceFunctionHeaders(value interface{}, readOnly bool) {
	switch node := value.(type) {
	case map[string]interface{}:
		for key, entry := range node {
			if columncfg.Fold(key) != "HEADERS" {
				redactWorkspaceFunctionHeaders(entry, readOnly)
				continue
			}
			headers, ok := entry.(map[string]interface{})
			if !ok {
				node[key] = responses.StoredConfigRedaction
				continue
			}
			for name, value := range headers {
				text, ok := value.(string)
				switch {
				case !ok:
					headers[name] = responses.StoredConfigRedaction
				case strings.HasPrefix(strings.TrimSpace(text), "enc:"):
					headers[name] = workspaceFunctionEncryptedHeader
				case responses.IsPureHeaderPlaceholder(text), text == "":
				case workspaceFunctionTemplateVariable.MatchString(text):
					if readOnly {
						headers[name] = responses.StoredConfigRedaction
					}
				default:
					headers[name] = workspaceFunctionEncryptedHeader
				}
			}
		}
	case []interface{}:
		for _, entry := range node {
			redactWorkspaceFunctionHeaders(entry, readOnly)
		}
	}
}

func redactWorkspaceFunctionSteps(raw json.RawMessage, readOnly bool) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var steps []interface{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if !json.Valid(raw) || decoder.Decode(&steps) != nil {
		return nil
	}
	redactWorkspaceFunctionHeaders(steps, readOnly)
	encoded, err := json.Marshal(steps)
	if err != nil {
		return nil
	}
	return encoded
}

func redactWorkspaceFunction(fn *models.WorkspaceFunction, readOnly bool) *models.WorkspaceFunction {
	if fn == nil {
		return nil
	}
	cp := *fn
	cp.Steps = redactWorkspaceFunctionSteps(fn.Steps, readOnly)
	return &cp
}

var workspaceFunctionKeySeparators = strings.NewReplacer("_", "", "-", "")

func foldWorkspaceFunctionFieldKey(key string) string {
	return strings.ToLower(workspaceFunctionKeySeparators.Replace(columncfg.Fold(key)))
}

func isWorkspaceFunctionDestinationKey(folded string) bool {
	switch folded {
	case "url", "endpoint", "uri", "host", "hostname", "baseurl", "origin", "method", "pathparams":
		return true
	default:
		return false
	}
}

func collectWorkspaceFunctionDestinations(value interface{}, prefix string, out map[string]interface{}) {
	m, ok := value.(map[string]interface{})
	if !ok || m == nil {
		return
	}
	for key, entry := range m {
		folded := foldWorkspaceFunctionFieldKey(key)
		if columncfg.Fold(key) == "HEADERS" {
			continue
		}
		path := folded
		if prefix != "" {
			path = prefix + "." + folded
		}
		if isWorkspaceFunctionDestinationKey(folded) {
			out[path] = entry
			continue
		}
		collectWorkspaceFunctionDestinations(entry, path, out)
	}
}

func stripIPv6Brackets(authority string) string {
	start := strings.IndexByte(authority, '[')
	end := strings.IndexByte(authority, ']')
	if start >= 0 && end > start {
		return authority[:start] + authority[end+1:]
	}
	return authority
}

func workspaceFunctionURLHasDynamicHost(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	authority := trimmed
	if schemeIdx := strings.Index(trimmed, "://"); schemeIdx >= 0 {
		if strings.Contains(trimmed[:schemeIdx], "{{") || workspaceFunctionHostParamRegex.MatchString(trimmed[:schemeIdx]) {
			return true
		}
		authority = trimmed[schemeIdx+3:]
	} else if strings.HasPrefix(trimmed, "//") {
		authority = trimmed[2:]
	} else if strings.HasPrefix(trimmed, "{{") || strings.HasPrefix(trimmed, ":") {
		return true
	}
	if cut := strings.IndexAny(authority, "/?#"); cut >= 0 {
		authority = authority[:cut]
	}
	if strings.Contains(authority, "{{") {
		return true
	}
	return workspaceFunctionHostParamRegex.MatchString(stripIPv6Brackets(authority))
}

func validateWorkspaceFunctionDestinationReuse(submitted, stored map[string]interface{}) error {
	if stored == nil {
		return backenderr.NewValidationError("cannot reuse stored secret headers without a matching step", nil)
	}
	subDest := make(map[string]interface{})
	oldDest := make(map[string]interface{})
	collectWorkspaceFunctionDestinations(submitted, "", subDest)
	collectWorkspaceFunctionDestinations(stored, "", oldDest)
	if !reflect.DeepEqual(subDest, oldDest) {
		return backenderr.NewValidationError("cannot reuse stored secret headers when step destination changes; re-enter header values", nil)
	}
	for k, v := range subDest {
		if strings.HasSuffix(k, "url") || strings.HasSuffix(k, "endpoint") || strings.HasSuffix(k, "uri") ||
			strings.HasSuffix(k, "host") || strings.HasSuffix(k, "hostname") || strings.HasSuffix(k, "baseurl") || strings.HasSuffix(k, "origin") {
			if s, ok := v.(string); ok && workspaceFunctionURLHasDynamicHost(s) {
				return backenderr.NewValidationError("cannot reuse stored secret headers when step destination host is dynamic; re-enter header values", nil)
			}
		}
	}
	return nil
}

func lookupFoldedMapEntry(m map[string]interface{}, targetKey string) (interface{}, bool) {
	if m == nil {
		return nil, false
	}
	if val, ok := m[targetKey]; ok {
		return val, true
	}
	targetFold := columncfg.Fold(targetKey)
	for k, val := range m {
		if columncfg.Fold(k) == targetFold {
			return val, true
		}
	}
	return nil, false
}

// restoreWorkspaceFunctionHeaders replaces response markers using the same
// step, config path, unchanged destination, and header key in the stored function.
func restoreWorkspaceFunctionHeaders(submitted, stored interface{}, stepSubmitted, stepStored map[string]interface{}) error {
	switch node := submitted.(type) {
	case map[string]interface{}:
		previous, _ := stored.(map[string]interface{})
		for key, entry := range node {
			headers, ok := entry.(map[string]interface{})
			if columncfg.Fold(key) == "HEADERS" && ok {
				rawOldHeaders, _ := lookupFoldedMapEntry(previous, key)
				oldHeaders, _ := rawOldHeaders.(map[string]interface{})
				checkedDest := false
				for name, value := range headers {
					if !isWorkspaceFunctionHeaderMarker(value) {
						continue
					}
					oldValue, exists := oldHeaders[name]
					if !exists {
						return backenderr.NewValidationError(fmt.Sprintf("no stored value for header %q", name), nil)
					}
					if !checkedDest {
						if err := validateWorkspaceFunctionDestinationReuse(stepSubmitted, stepStored); err != nil {
							return err
						}
						if err := validateWorkspaceFunctionDestinationReuse(node, previous); err != nil {
							return err
						}
						checkedDest = true
					}
					headers[name] = oldValue
				}
			} else {
				prevChild, _ := lookupFoldedMapEntry(previous, key)
				if err := restoreWorkspaceFunctionHeaders(entry, prevChild, stepSubmitted, stepStored); err != nil {
					return err
				}
			}
		}
	case []interface{}:
		previous, _ := stored.([]interface{})
		for i, entry := range node {
			var oldEntry interface{}
			if i < len(previous) {
				oldEntry = previous[i]
			}
			if err := restoreWorkspaceFunctionHeaders(entry, oldEntry, stepSubmitted, stepStored); err != nil {
				return err
			}
		}
	}
	return nil
}

func restoreWorkspaceFunctionStepHeaders(submitted, stored json.RawMessage) (json.RawMessage, error) {
	var steps, oldSteps []map[string]interface{}
	decoder := json.NewDecoder(bytes.NewReader(submitted))
	decoder.UseNumber()
	if err := decoder.Decode(&steps); err != nil {
		return nil, err
	}
	decoder = json.NewDecoder(bytes.NewReader(stored))
	decoder.UseNumber()
	if err := decoder.Decode(&oldSteps); err != nil {
		return nil, fmt.Errorf("failed to read stored function steps: %w", err)
	}

	type stepKey struct{ field, value string }
	getStepKey := func(step map[string]interface{}) stepKey {
		if id, _ := step["id"].(string); id != "" {
			return stepKey{"id", id}
		}
		if output, _ := step["outputKey"].(string); output != "" {
			return stepKey{"outputKey", output}
		}
		stepType, _ := step["type"].(string)
		return stepKey{"type", stepType}
	}
	oldByKey := make(map[stepKey]map[string]interface{}, len(oldSteps))
	for _, step := range oldSteps {
		key := getStepKey(step)
		if _, duplicate := oldByKey[key]; duplicate {
			oldByKey[key] = nil
		} else {
			oldByKey[key] = step
		}
	}
	submittedKeyCounts := make(map[stepKey]int, len(steps))
	for _, step := range steps {
		submittedKeyCounts[getStepKey(step)]++
	}
	for _, step := range steps {
		key := getStepKey(step)
		previous := oldByKey[key]
		stepType, _ := step["type"].(string)
		previousType, _ := previous["type"].(string)
		if submittedKeyCounts[key] != 1 || stepType != previousType {
			previous = nil
		}
		if err := restoreWorkspaceFunctionHeaders(step, previous, step, previous); err != nil {
			return nil, err
		}
	}
	return json.Marshal(steps)
}

// CreateWorkspaceFunction creates a reusable subworkflow scoped to workspaceID.
func (s *service) CreateWorkspaceFunction(ctx context.Context, workspaceID, userID string, req *CreateWorkspaceFunctionRequest) (*models.WorkspaceFunction, error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, backenderr.NewValidationError("function name is required", nil)
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !workspaceFunctionSlugRegex.MatchString(slug) {
		return nil, backenderr.NewValidationError("slug must be lowercase alphanumeric with hyphens or underscores (3-128 chars)", nil)
	}
	if err := validateWorkspaceFunctionInputSchema(req.InputSchema); err != nil {
		return nil, err
	}
	if err := validateWorkspaceFunctionSteps(req.Steps); err != nil {
		return nil, err
	}
	if err := validateWorkspaceFunctionOutputMapping(req.OutputMapping); err != nil {
		return nil, err
	}

	if existing, err := s.repo.GetWorkspaceFunctionBySlug(ctx, workspaceID, slug); err == nil && existing != nil {
		return nil, backenderr.NewDomainError("CONFLICT", fmt.Sprintf("workspace function with slug %q already exists", slug), http.StatusConflict, nil)
	}

	inputSchema := req.InputSchema
	if len(inputSchema) == 0 {
		inputSchema = json.RawMessage("[]")
	}
	outMap := req.OutputMapping
	if outMap == nil {
		outMap = models.JSONB{}
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var createdBy *string
	if strings.TrimSpace(userID) != "" {
		u := strings.TrimSpace(userID)
		createdBy = &u
	}

	steps, err := s.encryptWorkspaceFunctionSteps(req.Steps, false)
	if err != nil {
		return nil, err
	}

	fn := &models.WorkspaceFunction{
		WorkspaceID:     workspaceID,
		Name:            strings.TrimSpace(req.Name),
		Slug:            slug,
		Description:     req.Description,
		InputSchema:     inputSchema,
		Steps:           steps,
		OutputMapping:   outMap,
		IsActive:        isActive,
		CreatedByUserID: createdBy,
	}
	if err := s.repo.CreateWorkspaceFunction(ctx, fn); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(err.Error(), "23505") {
			return nil, backenderr.NewDomainError("CONFLICT", fmt.Sprintf("workspace function with slug %q already exists", slug), http.StatusConflict, nil)
		}
		return nil, fmt.Errorf("failed to create workspace function: %w", err)
	}
	return redactWorkspaceFunction(fn, false), nil
}

// GetWorkspaceFunction returns a workspace function scoped to workspaceID.
func (s *service) GetWorkspaceFunction(ctx context.Context, workspaceID, fnID string) (*models.WorkspaceFunction, error) {
	fn, err := s.repo.GetWorkspaceFunction(ctx, workspaceID, fnID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return nil, backenderr.NewNotFoundError("Workspace function not found")
		}
		return nil, fmt.Errorf("failed to load workspace function: %w", err)
	}
	if fn == nil {
		return nil, backenderr.NewNotFoundError("Workspace function not found")
	}
	return redactWorkspaceFunction(fn, workspaceFunctionReadOnly(ctx)), nil
}

// ListWorkspaceFunctions lists all workspace functions for workspaceID.
func (s *service) ListWorkspaceFunctions(ctx context.Context, workspaceID string) ([]models.WorkspaceFunction, error) {
	fns, err := s.repo.ListWorkspaceFunctions(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]models.WorkspaceFunction, len(fns))
	readOnly := workspaceFunctionReadOnly(ctx)
	for i := range fns {
		out[i] = *redactWorkspaceFunction(&fns[i], readOnly)
	}
	return out, nil
}

// UpdateWorkspaceFunction updates a workspace function scoped to workspaceID.
func (s *service) UpdateWorkspaceFunction(ctx context.Context, workspaceID, fnID string, req *UpdateWorkspaceFunctionRequest) (*models.WorkspaceFunction, error) {
	if req == nil {
		return nil, backenderr.NewValidationError("update payload is required", nil)
	}
	updates := map[string]interface{}{}
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" {
			return nil, backenderr.NewValidationError("function name cannot be empty", nil)
		}
		updates["name"] = trimmed
	}
	if req.Description != nil {
		updates["description"] = req.Description
	}
	if len(req.InputSchema) > 0 {
		if err := validateWorkspaceFunctionInputSchema(req.InputSchema); err != nil {
			return nil, err
		}
		updates["inputSchema"] = req.InputSchema
	}
	var encryptedSteps json.RawMessage
	if len(req.Steps) > 0 {
		if err := validateWorkspaceFunctionSteps(req.Steps); err != nil {
			return nil, err
		}
		var err error
		encryptedSteps, err = s.encryptWorkspaceFunctionSteps(req.Steps, true)
		if err != nil {
			return nil, err
		}
	}
	if req.OutputMapping != nil {
		if err := validateWorkspaceFunctionOutputMapping(req.OutputMapping); err != nil {
			return nil, err
		}
		updates["outputMapping"] = req.OutputMapping
	}
	if req.IsActive != nil {
		updates["isActive"] = *req.IsActive
	}
	var fn *models.WorkspaceFunction
	var err error
	if len(encryptedSteps) == 0 {
		fn, err = s.repo.UpdateWorkspaceFunction(ctx, workspaceID, fnID, updates)
	} else {
		err = s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
			existing, err := s.repo.GetWorkspaceFunction(txCtx, workspaceID, fnID)
			if err != nil {
				return err
			}
			if existing == nil {
				return gorm.ErrRecordNotFound
			}
			steps, err := restoreWorkspaceFunctionStepHeaders(encryptedSteps, existing.Steps)
			if err != nil {
				return err
			}
			updates["steps"] = steps
			fn, err = s.repo.UpdateWorkspaceFunction(txCtx, workspaceID, fnID, updates)
			return err
		})
	}
	if err != nil {
		if _, ok := backenderr.IsDomainError(err); ok {
			return nil, err
		}
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return nil, backenderr.NewNotFoundError("Workspace function not found")
		}
		return nil, fmt.Errorf("failed to update workspace function: %w", err)
	}
	return redactWorkspaceFunction(fn, false), nil
}

// DeleteWorkspaceFunction deletes a workspace function scoped to workspaceID.
func (s *service) DeleteWorkspaceFunction(ctx context.Context, workspaceID, fnID string) error {
	if err := s.repo.DeleteWorkspaceFunction(ctx, workspaceID, fnID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return backenderr.NewNotFoundError("Workspace function not found")
		}
		return fmt.Errorf("failed to delete workspace function: %w", err)
	}
	return nil
}

// validateProcessorFunctionOwnership ensures any function_id in processorConfig belongs to workspaceID.
func (s *service) validateProcessorFunctionOwnership(ctx context.Context, workspaceID string, processorConfig interface{}) error {
	cfgMap, ok := processorConfig.(map[string]interface{})
	if !ok || cfgMap == nil {
		return nil
	}
	rawID, _ := cfgMap["function_id"].(string)
	fnID := strings.TrimSpace(rawID)
	if fnID == "" {
		return nil
	}
	fn, err := s.repo.GetWorkspaceFunction(ctx, workspaceID, fnID)
	if err != nil || fn == nil {
		return backenderr.NewValidationError(fmt.Sprintf("function_id %q does not belong to workspace", fnID), nil)
	}
	return nil
}
