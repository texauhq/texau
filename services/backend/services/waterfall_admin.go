package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
)

type waterfallActionLookup struct {
	byRef map[string]*bundlevalidator.ActionSpec
	byID  map[string]models.ActionRegistry
	byKey map[string]models.ActionRegistry
}

func (l *waterfallActionLookup) PackageByKey(string) (*bundlevalidator.PackageSpec, bool) {
	return nil, false
}

func (l *waterfallActionLookup) ActionByKey(key string) (*bundlevalidator.ActionSpec, bool) {
	if l == nil {
		return nil, false
	}
	spec, ok := l.byRef[key]
	return spec, ok
}

func (l *waterfallActionLookup) canonicalActionID(ref string) string {
	if act, ok := l.byID[ref]; ok && act.ID != "" {
		return act.ID
	}
	if act, ok := l.byKey[ref]; ok && act.ID != "" {
		return act.ID
	}
	return ref
}

func (l *waterfallActionLookup) actionsForSequence(seq []string) []models.ActionRegistry {
	out := make([]models.ActionRegistry, 0, len(seq))
	seen := make(map[string]bool, len(seq))
	for _, id := range seq {
		if seen[id] {
			continue
		}
		if act, ok := l.byID[id]; ok {
			seen[id] = true
			out = append(out, act)
		} else if act, ok := l.byKey[id]; ok {
			seen[id] = true
			out = append(out, act)
		}
	}
	return out
}

func actionRegistryToSpec(act *models.ActionRegistry) *bundlevalidator.ActionSpec {
	spec := &bundlevalidator.ActionSpec{
		ActionKey:   act.ActionKey,
		ActionName:  act.ActionName,
		DisplayName: act.DisplayName,
		Version:     act.Version,
	}
	if len(act.OutputParameterSchema) > 0 {
		var outputs []map[string]any
		if err := json.Unmarshal(act.OutputParameterSchema, &outputs); err == nil {
			spec.OutputParameterSchema = outputs
		}
	}
	if len(act.InputParameterSchema) > 0 {
		var inputs []map[string]any
		if err := json.Unmarshal(act.InputParameterSchema, &inputs); err == nil {
			spec.InputParameterSchema = inputs
		}
	}
	return spec
}

func (s *service) buildWaterfallActionLookup(ctx context.Context, refs []string) (*waterfallActionLookup, error) {
	lookup := &waterfallActionLookup{
		byRef: make(map[string]*bundlevalidator.ActionSpec),
		byID:  make(map[string]models.ActionRegistry),
		byKey: make(map[string]models.ActionRegistry),
	}
	if len(refs) == 0 {
		return lookup, nil
	}

	var ids, keys []string
	seenID := make(map[string]bool)
	seenKey := make(map[string]bool)
	for _, raw := range refs {
		ref := strings.TrimSpace(raw)
		if ref == "" {
			continue
		}
		if _, err := uuid.Parse(ref); err == nil {
			if !seenID[ref] {
				seenID[ref] = true
				ids = append(ids, ref)
			}
		} else if !seenKey[ref] {
			seenKey[ref] = true
			keys = append(keys, ref)
		}
	}

	addActions := func(actions []models.ActionRegistry) {
		for i := range actions {
			act := actions[i]
			spec := actionRegistryToSpec(&act)
			if act.ID != "" {
				lookup.byID[act.ID] = act
				lookup.byRef[act.ID] = spec
			}
			if act.ActionKey != "" {
				lookup.byKey[act.ActionKey] = act
				lookup.byRef[act.ActionKey] = spec
			}
		}
	}

	if len(ids) > 0 {
		actions, err := s.repo.GetActionsByIDs(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve actions by ID: %w", err)
		}
		addActions(actions)
	}
	if len(keys) > 0 {
		actions, err := s.repo.GetActionsByKeys(ctx, keys)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve actions by key: %w", err)
		}
		addActions(actions)
	}

	return lookup, nil
}

func collectWaterfallActionRefs(spec *bundlevalidator.WaterfallSpec) []string {
	refs := make([]string, 0, len(spec.ActionSequence)+1)
	refs = append(refs, spec.ActionSequence...)
	if len(spec.ValidationConfig) > 0 {
		for _, k := range []string{"verifier_action_key", "verifierActionKey", "action_key", "actionKey"} {
			if v, ok := spec.ValidationConfig[k].(string); ok && strings.TrimSpace(v) != "" {
				refs = append(refs, strings.TrimSpace(v))
			}
		}
	}
	return refs
}

func marshalJSONOrDefault(v any, fallback string) (json.RawMessage, error) {
	if v == nil {
		return json.RawMessage(fallback), nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

func unmarshalJSONToMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func anyToMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

func normalizeActionRefs(seq []string, outputFields map[string]any, lookup *waterfallActionLookup) (models.StringArray, map[string]any) {
	canonicalSeq := make(models.StringArray, len(seq))
	for i, raw := range seq {
		canonicalSeq[i] = lookup.canonicalActionID(strings.TrimSpace(raw))
	}
	if len(outputFields) == 0 {
		return canonicalSeq, nil
	}
	canonicalFields := make(map[string]any, len(outputFields))
	for k, v := range outputFields {
		canonicalFields[lookup.canonicalActionID(strings.TrimSpace(k))] = v
	}
	return canonicalSeq, canonicalFields
}

// CreateWaterfallTemplateAdmin validates and creates a platform-admin waterfall template.
func (s *service) CreateWaterfallTemplateAdmin(ctx context.Context, userID string, req *requests.CreateWaterfallTemplateAdminRequest) (*responses.WaterfallTemplateAdminResponse, error) {
	spec := &bundlevalidator.WaterfallSpec{
		TemplateKey:             req.TemplateKey,
		TemplateName:            req.TemplateName,
		Tags:                    req.Tags,
		Version:                 req.Version,
		StopOnFirstSuccess:      req.StopOnFirstSuccess,
		MaxProvidersToTry:       req.MaxProvidersToTry,
		AggregatedInputMapping:  req.AggregatedInputMapping,
		AggregatedOutputMapping: req.AggregatedOutputMapping,
		ActionOutputFields:      req.ActionOutputFields,
		ValidationConfig:        req.ValidationConfig,
		ActionSequence:          req.ActionSequence,
		AdditionalSettings:      req.AdditionalSettings,
		RunSettings:             req.RunSettings,
		ConditionConfig:         req.ConditionConfig,
		IsPremium:               req.IsPremium,
		CreditCostEstimate:      req.CreditCostEstimate,
		IsPublic:                req.IsPublic,
		IsActive:                req.IsActive,
		IsFeatured:              req.IsFeatured,
	}
	if req.Description != nil {
		spec.Description = *req.Description
	}
	if req.Category != nil {
		spec.Category = *req.Category
	}
	if req.UseCase != nil {
		spec.UseCase = *req.UseCase
	}
	if req.IsSystemTemplate != nil {
		spec.IsSystemTemplate = *req.IsSystemTemplate
	}

	lookup, err := s.buildWaterfallActionLookup(ctx, collectWaterfallActionRefs(spec))
	if err != nil {
		return nil, err
	}

	valRes := bundlevalidator.ValidateWaterfall(spec, nil, bundlevalidator.Options{
		Lookup: lookup,
	})
	if !valRes.Valid {
		return &responses.WaterfallTemplateAdminResponse{
			Success:  false,
			Errors:   formatBundleDiagnostics(valRes.Errors),
			Warnings: formatBundleDiagnostics(valRes.Warnings),
		}, nil
	}

	existing, err := s.repo.GetWaterfallTemplateByKey(ctx, req.TemplateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing waterfall template: %w", err)
	}
	if existing != nil {
		return &responses.WaterfallTemplateAdminResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Waterfall template with templateKey '%s' already exists", req.TemplateKey)},
		}, nil
	}

	canonicalSeq, canonicalOutputs := normalizeActionRefs(req.ActionSequence, req.ActionOutputFields, lookup)

	aggInputJSON, err := marshalJSONOrDefault(req.AggregatedInputMapping, "{}")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal aggregatedInputMapping: %w", err)
	}
	aggOutputJSON, err := marshalJSONOrDefault(req.AggregatedOutputMapping, "{}")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal aggregatedOutputMapping: %w", err)
	}
	actionOutputsJSON, err := marshalJSONOrDefault(canonicalOutputs, "{}")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal actionOutputFields: %w", err)
	}
	additionalSettingsJSON, err := marshalJSONOrDefault(req.AdditionalSettings, "{}")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal additionalSettings: %w", err)
	}
	runSettingsJSON, err := marshalJSONOrDefault(req.RunSettings, "{}")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal runSettings: %w", err)
	}

	version := req.Version
	if version <= 0 {
		version = 1
	}
	stopOnFirstSuccess := true
	if req.StopOnFirstSuccess != nil {
		stopOnFirstSuccess = *req.StopOnFirstSuccess
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	isPublic := true
	if req.IsPublic != nil {
		isPublic = *req.IsPublic
	}
	isSystem := true
	if req.IsSystemTemplate != nil {
		isSystem = *req.IsSystemTemplate
	}

	now := time.Now().UTC()
	var createdBy *string
	if strings.TrimSpace(userID) != "" {
		uid := strings.TrimSpace(userID)
		createdBy = &uid
	}

	tpl := &models.WaterfallTemplate{
		TemplateKey:             req.TemplateKey,
		TemplateName:            req.TemplateName,
		Description:             req.Description,
		IsSystemTemplate:        isSystem,
		IsPublic:                isPublic,
		Category:                req.Category,
		Tags:                    models.StringArray(req.Tags),
		UseCase:                 req.UseCase,
		Version:                 version,
		StopOnFirstSuccess:      stopOnFirstSuccess,
		MaxProvidersToTry:       req.MaxProvidersToTry,
		AggregatedInputMapping:  aggInputJSON,
		AggregatedOutputMapping: aggOutputJSON,
		ActionOutputFields:      actionOutputsJSON,
		ValidationConfig:        req.ValidationConfig,
		ActionSequence:          canonicalSeq,
		AdditionalSettings:      additionalSettingsJSON,
		RunSettings:             runSettingsJSON,
		ConditionConfig:         req.ConditionConfig,
		IsPremium:               req.IsPremium,
		CreditCostEstimate:      req.CreditCostEstimate,
		IsActive:                isActive,
		IsFeatured:              req.IsFeatured,
		CreatedAt:               now,
		UpdatedAt:               now,
		CreatedByUserID:         createdBy,
	}

	if err := s.repo.CreateWaterfallTemplate(ctx, tpl); err != nil {
		return nil, fmt.Errorf("failed to create waterfall template: %w", err)
	}

	return &responses.WaterfallTemplateAdminResponse{
		Success:  true,
		Data:     responses.ToWaterfallTemplateResponseWithActions(tpl, lookup.actionsForSequence(tpl.ActionSequence)),
		Warnings: formatBundleDiagnostics(valRes.Warnings),
	}, nil
}

// UpdateWaterfallTemplateAdmin validates the merged state and updates an existing waterfall template.
func (s *service) UpdateWaterfallTemplateAdmin(ctx context.Context, templateID string, req *requests.UpdateWaterfallTemplateAdminRequest) (*responses.WaterfallTemplateAdminResponse, error) {
	existing, err := s.repo.GetWaterfallTemplateByID(ctx, templateID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			return &responses.WaterfallTemplateAdminResponse{
				Success: false,
				Errors:  []string{"Waterfall template not found"},
			}, nil
		}
		return nil, fmt.Errorf("failed to get waterfall template: %w", err)
	}
	if existing == nil {
		return &responses.WaterfallTemplateAdminResponse{
			Success: false,
			Errors:  []string{"Waterfall template not found"},
		}, nil
	}

	// Build merged WaterfallSpec from existing template + incoming patch.
	stopOnFirst := existing.StopOnFirstSuccess
	isPublic := existing.IsPublic
	isActive := existing.IsActive
	merged := &bundlevalidator.WaterfallSpec{
		TemplateKey:             existing.TemplateKey,
		TemplateName:            existing.TemplateName,
		Tags:                    []string(existing.Tags),
		Version:                 existing.Version,
		StopOnFirstSuccess:      &stopOnFirst,
		MaxProvidersToTry:       existing.MaxProvidersToTry,
		AggregatedInputMapping:  unmarshalJSONToMap(existing.AggregatedInputMapping),
		AggregatedOutputMapping: unmarshalJSONToMap(existing.AggregatedOutputMapping),
		ActionOutputFields:      unmarshalJSONToMap(existing.ActionOutputFields),
		ValidationConfig:        anyToMap(existing.ValidationConfig),
		ActionSequence:          []string(existing.ActionSequence),
		AdditionalSettings:      unmarshalJSONToMap(existing.AdditionalSettings),
		RunSettings:             unmarshalJSONToMap(existing.RunSettings),
		ConditionConfig:         anyToMap(existing.ConditionConfig),
		IsPremium:               existing.IsPremium,
		CreditCostEstimate:      existing.CreditCostEstimate,
		IsPublic:                &isPublic,
		IsActive:                &isActive,
		IsFeatured:              existing.IsFeatured,
		IsSystemTemplate:        existing.IsSystemTemplate,
	}
	if existing.Description != nil {
		merged.Description = *existing.Description
	}
	if existing.Category != nil {
		merged.Category = *existing.Category
	}
	if existing.UseCase != nil {
		merged.UseCase = *existing.UseCase
	}

	if req.TemplateName != nil {
		merged.TemplateName = *req.TemplateName
	}
	if req.Description != nil {
		merged.Description = *req.Description
	}
	if req.Category != nil {
		merged.Category = *req.Category
	}
	if req.Tags != nil {
		merged.Tags = req.Tags
	}
	if req.UseCase != nil {
		merged.UseCase = *req.UseCase
	}
	if req.Version != nil {
		merged.Version = *req.Version
	}
	if req.StopOnFirstSuccess != nil {
		merged.StopOnFirstSuccess = req.StopOnFirstSuccess
	}
	if req.MaxProvidersToTry != nil {
		merged.MaxProvidersToTry = req.MaxProvidersToTry
	}
	if req.AggregatedInputMapping != nil {
		merged.AggregatedInputMapping = req.AggregatedInputMapping
	}
	if req.AggregatedOutputMapping != nil {
		merged.AggregatedOutputMapping = req.AggregatedOutputMapping
	}
	if req.ActionOutputFields != nil {
		merged.ActionOutputFields = req.ActionOutputFields
	}
	if req.ValidationConfig != nil {
		merged.ValidationConfig = req.ValidationConfig
	}
	if req.ActionSequence != nil {
		merged.ActionSequence = req.ActionSequence
	}
	if req.AdditionalSettings != nil {
		merged.AdditionalSettings = req.AdditionalSettings
	}
	if req.RunSettings != nil {
		merged.RunSettings = req.RunSettings
	}
	if req.ConditionConfig != nil {
		merged.ConditionConfig = req.ConditionConfig
	}
	if req.IsPremium != nil {
		merged.IsPremium = *req.IsPremium
	}
	if req.CreditCostEstimate != nil {
		merged.CreditCostEstimate = req.CreditCostEstimate
	}
	if req.IsPublic != nil {
		merged.IsPublic = req.IsPublic
	}
	if req.IsActive != nil {
		merged.IsActive = req.IsActive
	}
	if req.IsFeatured != nil {
		merged.IsFeatured = *req.IsFeatured
	}
	if req.IsSystemTemplate != nil {
		merged.IsSystemTemplate = *req.IsSystemTemplate
	}

	lookup, err := s.buildWaterfallActionLookup(ctx, collectWaterfallActionRefs(merged))
	if err != nil {
		return nil, err
	}

	valRes := bundlevalidator.ValidateWaterfall(merged, nil, bundlevalidator.Options{
		AllowLegacyKeys: true,
		Lookup:          lookup,
	})
	if !valRes.Valid {
		return &responses.WaterfallTemplateAdminResponse{
			Success:  false,
			Errors:   formatBundleDiagnostics(valRes.Errors),
			Warnings: formatBundleDiagnostics(valRes.Warnings),
		}, nil
	}

	// Copy existing to avoid mutating caller-shared pointer before persistence succeeds.
	updated := *existing
	updated.TemplateName = merged.TemplateName
	if req.Description != nil {
		updated.Description = req.Description
	}
	if req.Category != nil {
		updated.Category = req.Category
	}
	if req.Tags != nil {
		updated.Tags = models.StringArray(req.Tags)
	}
	if req.UseCase != nil {
		updated.UseCase = req.UseCase
	}
	if req.Version != nil {
		updated.Version = *req.Version
	}
	if merged.StopOnFirstSuccess != nil {
		updated.StopOnFirstSuccess = *merged.StopOnFirstSuccess
	}
	updated.MaxProvidersToTry = merged.MaxProvidersToTry

	canonicalSeq, canonicalOutputs := normalizeActionRefs(merged.ActionSequence, merged.ActionOutputFields, lookup)
	updated.ActionSequence = canonicalSeq

	if req.AggregatedInputMapping != nil {
		raw, merr := marshalJSONOrDefault(req.AggregatedInputMapping, "{}")
		if merr != nil {
			return nil, fmt.Errorf("failed to marshal aggregatedInputMapping: %w", merr)
		}
		updated.AggregatedInputMapping = raw
	}
	if req.AggregatedOutputMapping != nil {
		raw, merr := marshalJSONOrDefault(req.AggregatedOutputMapping, "{}")
		if merr != nil {
			return nil, fmt.Errorf("failed to marshal aggregatedOutputMapping: %w", merr)
		}
		updated.AggregatedOutputMapping = raw
	}
	if req.ActionOutputFields != nil || req.ActionSequence != nil {
		raw, merr := marshalJSONOrDefault(canonicalOutputs, "{}")
		if merr != nil {
			return nil, fmt.Errorf("failed to marshal actionOutputFields: %w", merr)
		}
		updated.ActionOutputFields = raw
	}
	if req.ValidationConfig != nil {
		updated.ValidationConfig = req.ValidationConfig
	}
	if req.AdditionalSettings != nil {
		raw, merr := marshalJSONOrDefault(req.AdditionalSettings, "{}")
		if merr != nil {
			return nil, fmt.Errorf("failed to marshal additionalSettings: %w", merr)
		}
		updated.AdditionalSettings = raw
	}
	if req.RunSettings != nil {
		raw, merr := marshalJSONOrDefault(req.RunSettings, "{}")
		if merr != nil {
			return nil, fmt.Errorf("failed to marshal runSettings: %w", merr)
		}
		updated.RunSettings = raw
	}
	if req.ConditionConfig != nil {
		updated.ConditionConfig = req.ConditionConfig
	}
	updated.IsPremium = merged.IsPremium
	updated.CreditCostEstimate = merged.CreditCostEstimate
	if merged.IsPublic != nil {
		updated.IsPublic = *merged.IsPublic
	}
	if merged.IsActive != nil {
		updated.IsActive = *merged.IsActive
	}
	updated.IsFeatured = merged.IsFeatured
	updated.IsSystemTemplate = merged.IsSystemTemplate
	updated.UpdatedAt = time.Now().UTC()

	if err := s.repo.UpdateWaterfallTemplate(ctx, &updated); err != nil {
		return nil, fmt.Errorf("failed to update waterfall template: %w", err)
	}

	return &responses.WaterfallTemplateAdminResponse{
		Success:  true,
		Data:     responses.ToWaterfallTemplateResponseWithActions(&updated, lookup.actionsForSequence(updated.ActionSequence)),
		Warnings: formatBundleDiagnostics(valRes.Warnings),
	}, nil
}
