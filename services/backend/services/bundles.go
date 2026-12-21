package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
)

var (
	// ErrBundleExportEmptyFilter is returned when no packageKey, actionKey, or waterfallKey is provided.
	ErrBundleExportEmptyFilter = errors.New("at least one of packageKey, actionKey, or waterfallKey is required")
	// ErrBundleExportNotFound is returned when a requested package, action, or waterfall key does not exist.
	ErrBundleExportNotFound = errors.New("requested bundle entity not found")
)

// BundleExportParams specifies which entities to include in a portable bundle export.
type BundleExportParams struct {
	PackageKey   string
	ActionKey    string
	WaterfallKey string
}

// BundleImportOptions configures validation and write behavior for bundle import.
type BundleImportOptions struct {
	DryRun               bool
	Overwrite            bool
	AllowSystemOverwrite bool
	RawSizeBytes         int
	UserID               string
}

// BundleImportAction describes the planned or executed operation for a single bundle item.
type BundleImportAction string

const (
	BundleImportActionCreate  BundleImportAction = "create"
	BundleImportActionUpdate  BundleImportAction = "update"
	BundleImportActionSkip    BundleImportAction = "skip"
	BundleImportActionInvalid BundleImportAction = "invalid"
)

// BundleImportItem reports the validation status and planned/applied action for one entity.
type BundleImportItem struct {
	Kind     string                       `json:"kind"`
	Key      string                       `json:"key"`
	Action   BundleImportAction           `json:"action"`
	ID       string                       `json:"id,omitempty"`
	Errors   []bundlevalidator.Diagnostic `json:"errors,omitempty"`
	Warnings []bundlevalidator.Diagnostic `json:"warnings,omitempty"`
}

// BundleImportResult is the structured response for dry-run and real bundle imports.
type BundleImportResult struct {
	Valid         bool                         `json:"valid"`
	DryRun        bool                         `json:"dryRun"`
	OutboundHosts []string                     `json:"outboundHosts,omitempty"`
	Errors        []bundlevalidator.Diagnostic `json:"errors,omitempty"`
	Warnings      []bundlevalidator.Diagnostic `json:"warnings,omitempty"`
	Items         []BundleImportItem           `json:"items"`
}

var (
	secretFieldKeySet = map[string]bool{
		"apikey":         true,
		"api_key":        true,
		"secret":         true,
		"secretkey":      true,
		"secret_key":     true,
		"clientsecret":   true,
		"client_secret":  true,
		"password":       true,
		"passwd":         true,
		"token":          true,
		"accesstoken":    true,
		"access_token":   true,
		"refreshtoken":   true,
		"refresh_token":  true,
		"privatekey":     true,
		"private_key":    true,
		"webhooksecret":  true,
		"webhook_secret": true,
		"bearertoken":    true,
		"bearer_token":   true,
	}

	credentialHeaderSet = map[string]bool{
		"authorization":  true,
		"x-api-key":      true,
		"api-key":        true,
		"x-auth-token":   true,
		"x-access-token": true,
		"x-secret-key":   true,
	}

	secretValuePrefixes = []string{
		"sk-",
		"sk_live_",
		"sk_test_",
		"rk_live_",
		"rk_test_",
		"ghp_",
		"gho_",
		"ghu_",
		"ghs_",
		"ghr_",
		"xoxb-",
		"xoxp-",
		"xoxa-",
		"aiza",
		"akia",
		"-----begin ",
		"eyj",
	}

	itemPathPattern = regexp.MustCompile(`^(packages|actions|waterfalls)\[(\d+)\](?:\.(.*))?$`)
)

// ExportBundle exports the requested packages, actions, and waterfall templates as a
// portable IntegrationBundle with all database UUIDs rewritten to keys and all
// instance-local fields and secrets stripped.
func (s *service) ExportBundle(ctx context.Context, params BundleExportParams) (*bundlevalidator.IntegrationBundle, error) {
	pkgKeys := splitCSVKeys(params.PackageKey)
	actionKeys := splitCSVKeys(params.ActionKey)
	waterfallKeys := splitCSVKeys(params.WaterfallKey)

	if len(pkgKeys) == 0 && len(actionKeys) == 0 && len(waterfallKeys) == 0 {
		return nil, ErrBundleExportEmptyFilter
	}

	pkgsByID := make(map[string]*models.ActionPackage)
	pkgsByKey := make(map[string]*models.ActionPackage)
	actionsByID := make(map[string]*models.ActionRegistry)
	actionsByKey := make(map[string]*models.ActionRegistry)
	waterfallsByKey := make(map[string]*models.WaterfallTemplate)

	addPackage := func(p *models.ActionPackage) {
		if p == nil {
			return
		}
		pkgsByID[p.ID] = p
		pkgsByKey[p.PackageKey] = p
	}
	addAction := func(a *models.ActionRegistry) {
		if a == nil {
			return
		}
		actionsByID[a.ID] = a
		actionsByKey[a.ActionKey] = a
		if a.Package != nil {
			addPackage(a.Package)
		}
	}

	// 1. Load explicitly requested packages and all their actions.
	for _, pk := range pkgKeys {
		pkg, err := s.repo.GetActionPackageByKey(ctx, pk)
		if err != nil {
			if isBundleNotFoundErr(err) {
				return nil, fmt.Errorf("%w: package %q", ErrBundleExportNotFound, pk)
			}
			return nil, fmt.Errorf("failed to load package %q: %w", pk, err)
		}
		if pkg == nil {
			return nil, fmt.Errorf("%w: package %q", ErrBundleExportNotFound, pk)
		}
		addPackage(pkg)

		acts, err := s.repo.GetActionsByPackageID(ctx, pkg.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to load actions for package %q: %w", pk, err)
		}
		for i := range acts {
			a := acts[i]
			addAction(&a)
		}
	}

	// 2. Load explicitly requested actions.
	if len(actionKeys) > 0 {
		acts, err := s.repo.GetActionsByKeys(ctx, actionKeys)
		if err != nil {
			return nil, fmt.Errorf("failed to load actions: %w", err)
		}
		found := make(map[string]bool, len(acts))
		for i := range acts {
			a := acts[i]
			found[a.ActionKey] = true
			addAction(&a)
		}
		for _, ak := range actionKeys {
			if !found[ak] {
				return nil, fmt.Errorf("%w: action %q", ErrBundleExportNotFound, ak)
			}
		}
	}

	// 3. Load explicitly requested waterfalls and resolve their referenced actions.
	wfActionIDs := make(map[string]bool)
	wfActionKeys := make(map[string]bool)
	for _, wk := range waterfallKeys {
		wf, err := s.repo.GetWaterfallTemplateByKey(ctx, wk)
		if err != nil {
			return nil, fmt.Errorf("failed to load waterfall %q: %w", wk, err)
		}
		if wf == nil {
			return nil, fmt.Errorf("%w: waterfall %q", ErrBundleExportNotFound, wk)
		}
		waterfallsByKey[wf.TemplateKey] = wf

		for _, ref := range wf.ActionSequence {
			ref = strings.TrimSpace(ref)
			if ref == "" {
				continue
			}
			if _, err := uuid.Parse(ref); err == nil {
				wfActionIDs[ref] = true
			} else {
				wfActionKeys[ref] = true
			}
		}
		for _, ref := range extractWaterfallValidationActionRefs(wf.ValidationConfig) {
			if _, err := uuid.Parse(ref); err == nil {
				wfActionIDs[ref] = true
			} else {
				wfActionKeys[ref] = true
			}
		}
	}

	if len(wfActionIDs) > 0 {
		ids := mapKeys(wfActionIDs)
		acts, err := s.repo.GetActionsByIDs(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve waterfall actions by ID: %w", err)
		}
		for i := range acts {
			a := acts[i]
			addAction(&a)
		}
	}
	if len(wfActionKeys) > 0 {
		keys := mapKeys(wfActionKeys)
		acts, err := s.repo.GetActionsByKeys(ctx, keys)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve waterfall actions by key: %w", err)
		}
		for i := range acts {
			a := acts[i]
			addAction(&a)
		}
	}

	// 4. Resolve dynamic_select target actions referenced by any collected action.
	selectTargetIDs := make(map[string]bool)
	for _, act := range actionsByID {
		for _, id := range extractDynamicSelectActionIDs(act.InputParameterSchema) {
			if _, ok := actionsByID[id]; !ok {
				selectTargetIDs[id] = true
			}
		}
	}
	if len(selectTargetIDs) > 0 {
		acts, err := s.repo.GetActionsByIDs(ctx, mapKeys(selectTargetIDs))
		if err != nil {
			return nil, fmt.Errorf("failed to resolve dynamic_select target actions: %w", err)
		}
		for i := range acts {
			a := acts[i]
			addAction(&a)
		}
	}

	// 5. Ensure every action's parent package is loaded so packageId -> packageKey resolves.
	for _, act := range actionsByID {
		if act.PackageID == nil || *act.PackageID == "" {
			continue
		}
		if _, ok := pkgsByID[*act.PackageID]; ok {
			continue
		}
		pkg, err := s.repo.GetPackageByID(ctx, *act.PackageID)
		if err != nil {
			return nil, fmt.Errorf("failed to load parent package %q: %w", *act.PackageID, err)
		}
		if pkg != nil {
			addPackage(pkg)
		}
	}

	// Build deterministic sorted output slices.
	sortedPkgKeys := make([]string, 0, len(pkgsByKey))
	for k := range pkgsByKey {
		sortedPkgKeys = append(sortedPkgKeys, k)
	}
	slices.Sort(sortedPkgKeys)

	pkgSpecs := make([]bundlevalidator.PackageSpec, 0, len(sortedPkgKeys))
	for _, k := range sortedPkgKeys {
		spec := modelToPackageSpec(pkgsByKey[k])
		spec.AuthConfig = sanitizeConfigMap(spec.AuthConfig)
		spec.TestConfig = sanitizeConfigMap(spec.TestConfig)
		delete(spec.TestConfig, "allowedHosts")
		if len(spec.TestConfig) == 0 {
			spec.TestConfig = nil
		}
		pkgSpecs = append(pkgSpecs, spec)
	}

	sortedActionKeys := make([]string, 0, len(actionsByKey))
	for k := range actionsByKey {
		sortedActionKeys = append(sortedActionKeys, k)
	}
	slices.Sort(sortedActionKeys)

	actionSpecs := make([]bundlevalidator.ActionSpec, 0, len(sortedActionKeys))
	for _, k := range sortedActionKeys {
		actionSpecs = append(actionSpecs, modelToActionSpec(actionsByKey[k], pkgsByID, actionsByID))
	}

	sortedWfKeys := make([]string, 0, len(waterfallsByKey))
	for k := range waterfallsByKey {
		sortedWfKeys = append(sortedWfKeys, k)
	}
	slices.Sort(sortedWfKeys)

	wfSpecs := make([]bundlevalidator.WaterfallSpec, 0, len(sortedWfKeys))
	for _, k := range sortedWfKeys {
		wfSpecs = append(wfSpecs, modelToWaterfallSpec(waterfallsByKey[k], actionsByID))
	}

	return &bundlevalidator.IntegrationBundle{
		Format:     bundlevalidator.BundleFormat,
		Version:    bundlevalidator.BundleVersion,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Packages:   pkgSpecs,
		Actions:    actionSpecs,
		Waterfalls: wfSpecs,
	}, nil
}

// ImportBundle validates a portable IntegrationBundle, computes a per-item diff, and
// (when opts.DryRun is false and all items are valid) applies all changes inside a single
// all-or-nothing database transaction followed by post-commit cache invalidation and search reindexing.
func (s *service) ImportBundle(ctx context.Context, bundle *bundlevalidator.IntegrationBundle, opts BundleImportOptions) (*BundleImportResult, error) {
	result := &BundleImportResult{
		Valid:  true,
		DryRun: opts.DryRun,
		Items:  make([]BundleImportItem, 0),
	}

	if bundle == nil {
		result.Valid = false
		result.Errors = append(result.Errors, bundlevalidator.Diagnostic{
			Path:     "",
			Code:     "bundle_nil",
			Message:  "bundle must not be nil",
			Severity: bundlevalidator.SeverityError,
		})
		return result, nil
	}

	// 1. Pre-load existing DB records for all bundle items and external references.
	existingPkgs := make(map[string]*models.ActionPackage)
	existingActions := make(map[string]*models.ActionRegistry)
	existingWaterfalls := make(map[string]*models.WaterfallTemplate)

	pkgKeysToFetch := make(map[string]bool)
	for i := range bundle.Packages {
		if k := strings.TrimSpace(bundle.Packages[i].PackageKey); k != "" {
			pkgKeysToFetch[k] = true
		}
	}
	for i := range bundle.Actions {
		if pk := strings.TrimSpace(bundle.Actions[i].PackageKey); pk != "" {
			pkgKeysToFetch[pk] = true
		}
	}
	for pk := range pkgKeysToFetch {
		pkg, err := s.repo.GetActionPackageByKey(ctx, pk)
		if err != nil {
			if isBundleNotFoundErr(err) {
				continue
			}
			return nil, fmt.Errorf("failed to look up package %q: %w", pk, err)
		}
		if pkg != nil {
			existingPkgs[pkg.PackageKey] = pkg
		}
	}

	actionKeysToFetch := make(map[string]bool)
	for i := range bundle.Actions {
		act := &bundle.Actions[i]
		if k := strings.TrimSpace(act.ActionKey); k != "" {
			actionKeysToFetch[k] = true
		}
		for _, param := range act.InputParameterSchema {
			if t, _ := param["type"].(string); t != "dynamic_select" {
				continue
			}
			if cfg, ok := param["selectConfig"].(map[string]any); ok {
				if refKey, _ := cfg["actionKey"].(string); strings.TrimSpace(refKey) != "" {
					actionKeysToFetch[strings.TrimSpace(refKey)] = true
				}
			}
		}
	}
	for i := range bundle.Waterfalls {
		wf := &bundle.Waterfalls[i]
		for _, ref := range wf.ActionSequence {
			if trimmed := strings.TrimSpace(ref); trimmed != "" {
				actionKeysToFetch[trimmed] = true
			}
		}
		for _, ref := range extractWaterfallValidationActionRefs(wf.ValidationConfig) {
			actionKeysToFetch[ref] = true
		}
	}
	if len(actionKeysToFetch) > 0 {
		acts, err := s.repo.GetActionsByKeys(ctx, mapKeys(actionKeysToFetch))
		if err != nil {
			return nil, fmt.Errorf("failed to look up actions: %w", err)
		}
		for i := range acts {
			a := acts[i]
			existingActions[a.ActionKey] = &a
		}
	}

	for i := range bundle.Waterfalls {
		if wk := strings.TrimSpace(bundle.Waterfalls[i].TemplateKey); wk != "" {
			wf, err := s.repo.GetWaterfallTemplateByKey(ctx, wk)
			if err != nil {
				return nil, fmt.Errorf("failed to look up waterfall %q: %w", wk, err)
			}
			if wf != nil {
				existingWaterfalls[wf.TemplateKey] = wf
			}
		}
	}

	// 2. Build DB lookup for bundlevalidator and run validation.
	lookup := &bundleDBLookup{
		packages: existingPkgs,
		actions:  existingActions,
	}

	valRes := bundlevalidator.ValidateBundle(bundle, opts.RawSizeBytes, bundlevalidator.Options{
		AllowLegacyKeys:              true,
		AllowMissingLegacyTestConfig: true,
		PreferLookupPackages:         !opts.Overwrite,
		Lookup:                       lookup,
	})
	result.OutboundHosts = valRes.OutboundHosts

	// 3. Initialize item slices in bundle order: packages, actions, waterfalls.
	pkgItems := make([]BundleImportItem, len(bundle.Packages))
	for i, p := range bundle.Packages {
		pkgItems[i] = BundleImportItem{
			Kind: "package",
			Key:  strings.TrimSpace(p.PackageKey),
		}
	}
	actionItems := make([]BundleImportItem, len(bundle.Actions))
	for i, a := range bundle.Actions {
		actionItems[i] = BundleImportItem{
			Kind: "action",
			Key:  strings.TrimSpace(a.ActionKey),
		}
	}
	wfItems := make([]BundleImportItem, len(bundle.Waterfalls))
	for i, w := range bundle.Waterfalls {
		wfItems[i] = BundleImportItem{
			Kind: "waterfall",
			Key:  strings.TrimSpace(w.TemplateKey),
		}
	}

	// Route diagnostics from ValidateBundle to their owning items (or top-level).
	routeDiagnostic := func(d bundlevalidator.Diagnostic, isErr bool) {
		m := itemPathPattern.FindStringSubmatch(d.Path)
		if m == nil {
			if isErr {
				result.Errors = append(result.Errors, d)
			} else {
				result.Warnings = append(result.Warnings, d)
			}
			return
		}
		kind := m[1]
		idx, err := strconv.Atoi(m[2])
		if err != nil {
			if isErr {
				result.Errors = append(result.Errors, d)
			} else {
				result.Warnings = append(result.Warnings, d)
			}
			return
		}
		field := m[3]

		// Promote legacy_key_format / missing_test_config warnings to errors for brand-new (non-DB-matched) items.
		if !isErr {
			switch kind {
			case "packages":
				if idx >= 0 && idx < len(pkgItems) {
					_, existsInDB := existingPkgs[pkgItems[idx].Key]
					if !existsInDB && d.Code == "legacy_key_format" && field == "packageKey" {
						d.Code = "invalid_package_key"
						d.Severity = bundlevalidator.SeverityError
						pkgItems[idx].Errors = append(pkgItems[idx].Errors, d)
						return
					}
					if !existsInDB && (d.Code == "missing_test_config" || d.Code == "missing_allowed_hosts") {
						d.Severity = bundlevalidator.SeverityError
						pkgItems[idx].Errors = append(pkgItems[idx].Errors, d)
						return
					}
					pkgItems[idx].Warnings = append(pkgItems[idx].Warnings, d)
					return
				}
			case "actions":
				if idx >= 0 && idx < len(actionItems) {
					_, existsInDB := existingActions[actionItems[idx].Key]
					if !existsInDB && d.Code == "legacy_key_format" && field == "actionKey" {
						d.Code = "invalid_action_key"
						d.Severity = bundlevalidator.SeverityError
						actionItems[idx].Errors = append(actionItems[idx].Errors, d)
						return
					}
					actionItems[idx].Warnings = append(actionItems[idx].Warnings, d)
					return
				}
			case "waterfalls":
				if idx >= 0 && idx < len(wfItems) {
					_, existsInDB := existingWaterfalls[wfItems[idx].Key]
					if !existsInDB && d.Code == "legacy_key_format" && field == "templateKey" {
						d.Code = "invalid_template_key"
						d.Severity = bundlevalidator.SeverityError
						wfItems[idx].Errors = append(wfItems[idx].Errors, d)
						return
					}
					wfItems[idx].Warnings = append(wfItems[idx].Warnings, d)
					return
				}
			}
		}

		switch kind {
		case "packages":
			if idx >= 0 && idx < len(pkgItems) {
				pkgItems[idx].Errors = append(pkgItems[idx].Errors, d)
				return
			}
		case "actions":
			if idx >= 0 && idx < len(actionItems) {
				actionItems[idx].Errors = append(actionItems[idx].Errors, d)
				return
			}
		case "waterfalls":
			if idx >= 0 && idx < len(wfItems) {
				wfItems[idx].Errors = append(wfItems[idx].Errors, d)
				return
			}
		}
		if isErr {
			result.Errors = append(result.Errors, d)
		} else {
			result.Warnings = append(result.Warnings, d)
		}
	}

	for _, d := range valRes.Errors {
		routeDiagnostic(d, true)
	}
	for _, d := range valRes.Warnings {
		routeDiagnostic(d, false)
	}

	// 4. Determine planned action (create / update / skip / invalid) and enforce system protection.
	for i := range pkgItems {
		existing, exists := existingPkgs[pkgItems[i].Key]
		if exists {
			pkgItems[i].ID = existing.ID
			if !opts.Overwrite {
				if len(pkgItems[i].Errors) > 0 {
					pkgItems[i].Action = BundleImportActionInvalid
				} else {
					pkgItems[i].Action = BundleImportActionSkip
				}
				continue
			}
			if (existing.IsSystemPackage || existing.IsTexauProvided) && !opts.AllowSystemOverwrite {
				pkgItems[i].Errors = append(pkgItems[i].Errors, bundlevalidator.Diagnostic{
					Path:     fmt.Sprintf("packages[%d]", i),
					Code:     "system_package_overwrite_forbidden",
					Message:  fmt.Sprintf("cannot overwrite system or TexAu-provided package %q without allowSystemOverwrite=true", pkgItems[i].Key),
					Severity: bundlevalidator.SeverityError,
				})
				pkgItems[i].Action = BundleImportActionInvalid
				continue
			}
			if len(pkgItems[i].Errors) > 0 {
				pkgItems[i].Action = BundleImportActionInvalid
			} else {
				pkgItems[i].Action = BundleImportActionUpdate
			}
		} else {
			if len(pkgItems[i].Errors) > 0 {
				pkgItems[i].Action = BundleImportActionInvalid
			} else {
				pkgItems[i].Action = BundleImportActionCreate
			}
		}
	}

	existingPkgsByID := make(map[string]*models.ActionPackage, len(existingPkgs))
	for _, p := range existingPkgs {
		if p != nil && p.ID != "" {
			existingPkgsByID[p.ID] = p
		}
	}

	isProtectedPackage := func(p *models.ActionPackage) bool {
		return p != nil && (p.IsSystemPackage || p.IsTexauProvided)
	}

	for i := range actionItems {
		existing, exists := existingActions[actionItems[i].Key]
		if exists {
			actionItems[i].ID = existing.ID
			if !opts.Overwrite {
				if len(actionItems[i].Errors) > 0 {
					actionItems[i].Action = BundleImportActionInvalid
				} else {
					actionItems[i].Action = BundleImportActionSkip
				}
				continue
			}
			if !opts.AllowSystemOverwrite {
				parentProtected := isProtectedPackage(existing.Package)
				if !parentProtected && existing.PackageID != nil && *existing.PackageID != "" {
					if p, ok := existingPkgsByID[*existing.PackageID]; ok {
						parentProtected = isProtectedPackage(p)
					} else {
						p, err := s.repo.GetPackageByID(ctx, *existing.PackageID)
						if err != nil && !isBundleNotFoundErr(err) {
							return nil, fmt.Errorf("failed to look up parent package %q for action %q: %w", *existing.PackageID, actionItems[i].Key, err)
						}
						if p != nil {
							existingPkgsByID[p.ID] = p
							parentProtected = isProtectedPackage(p)
						}
					}
				}
				if !parentProtected {
					if targetPkg, ok := existingPkgs[strings.TrimSpace(bundle.Actions[i].PackageKey)]; ok {
						parentProtected = isProtectedPackage(targetPkg)
					}
				}
				if parentProtected {
					actionItems[i].Errors = append(actionItems[i].Errors, bundlevalidator.Diagnostic{
						Path:     fmt.Sprintf("actions[%d]", i),
						Code:     "system_package_overwrite_forbidden",
						Message:  fmt.Sprintf("cannot overwrite action %q belonging to system or TexAu-provided package without allowSystemOverwrite=true", actionItems[i].Key),
						Severity: bundlevalidator.SeverityError,
					})
					actionItems[i].Action = BundleImportActionInvalid
					continue
				}
			}
			if len(actionItems[i].Errors) > 0 {
				actionItems[i].Action = BundleImportActionInvalid
			} else {
				actionItems[i].Action = BundleImportActionUpdate
			}
		} else {
			if !opts.AllowSystemOverwrite {
				if targetPkg, ok := existingPkgs[strings.TrimSpace(bundle.Actions[i].PackageKey)]; ok && isProtectedPackage(targetPkg) {
					actionItems[i].Errors = append(actionItems[i].Errors, bundlevalidator.Diagnostic{
						Path:     fmt.Sprintf("actions[%d]", i),
						Code:     "system_package_overwrite_forbidden",
						Message:  fmt.Sprintf("cannot create action %q under system or TexAu-provided package %q without allowSystemOverwrite=true", actionItems[i].Key, targetPkg.PackageKey),
						Severity: bundlevalidator.SeverityError,
					})
					actionItems[i].Action = BundleImportActionInvalid
					continue
				}
			}
			if len(actionItems[i].Errors) > 0 {
				actionItems[i].Action = BundleImportActionInvalid
			} else {
				actionItems[i].Action = BundleImportActionCreate
			}
		}
	}

	for i := range wfItems {
		existing, exists := existingWaterfalls[wfItems[i].Key]
		if exists {
			wfItems[i].ID = existing.ID
			if !opts.Overwrite {
				if len(wfItems[i].Errors) > 0 {
					wfItems[i].Action = BundleImportActionInvalid
				} else {
					wfItems[i].Action = BundleImportActionSkip
				}
				continue
			}
			if existing.IsSystemTemplate && !opts.AllowSystemOverwrite {
				wfItems[i].Errors = append(wfItems[i].Errors, bundlevalidator.Diagnostic{
					Path:     fmt.Sprintf("waterfalls[%d]", i),
					Code:     "system_package_overwrite_forbidden",
					Message:  fmt.Sprintf("cannot overwrite system waterfall template %q without allowSystemOverwrite=true", wfItems[i].Key),
					Severity: bundlevalidator.SeverityError,
				})
				wfItems[i].Action = BundleImportActionInvalid
				continue
			}
			if len(wfItems[i].Errors) > 0 {
				wfItems[i].Action = BundleImportActionInvalid
			} else {
				wfItems[i].Action = BundleImportActionUpdate
			}
		} else {
			if len(wfItems[i].Errors) > 0 {
				wfItems[i].Action = BundleImportActionInvalid
			} else {
				wfItems[i].Action = BundleImportActionCreate
			}
		}
	}

	assembleItems := func() {
		result.Items = make([]BundleImportItem, 0, len(pkgItems)+len(actionItems)+len(wfItems))
		result.Items = append(result.Items, pkgItems...)
		result.Items = append(result.Items, actionItems...)
		result.Items = append(result.Items, wfItems...)
	}
	assembleItems()

	result.Valid = len(result.Errors) == 0
	for _, it := range result.Items {
		if it.Action == BundleImportActionInvalid {
			result.Valid = false
			break
		}
	}

	// Stop here for dry-run or invalid bundle (all-or-nothing: commit 0 rows).
	if opts.DryRun || !result.Valid {
		return result, nil
	}

	// 5. Commit all creates/updates inside a single database transaction.
	var affectedPackageIDs []string
	var affectedActionIDs []string
	var affectedWaterfallIDs []string

	err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		pkgIDByKey := make(map[string]string, len(existingPkgs)+len(bundle.Packages))
		for k, p := range existingPkgs {
			pkgIDByKey[k] = p.ID
		}
		actionIDByKey := make(map[string]string, len(existingActions)+len(bundle.Actions))
		for k, a := range existingActions {
			actionIDByKey[k] = a.ID
		}

		// Pass 1: Packages
		for i := range bundle.Packages {
			spec := &bundle.Packages[i]
			switch pkgItems[i].Action {
			case BundleImportActionSkip:
				continue
			case BundleImportActionCreate:
				model, err := packageSpecToNewModel(spec)
				if err != nil {
					return fmt.Errorf("package %q: %w", spec.PackageKey, err)
				}
				if err := s.repo.CreatePackage(txCtx, model); err != nil {
					return fmt.Errorf("failed to create package %q: %w", spec.PackageKey, err)
				}
				pkgIDByKey[spec.PackageKey] = model.ID
				pkgItems[i].ID = model.ID
				affectedPackageIDs = append(affectedPackageIDs, model.ID)
			case BundleImportActionUpdate:
				existing := existingPkgs[pkgItems[i].Key]
				updates, err := packageSpecToUpdateMap(spec, existing)
				if err != nil {
					return fmt.Errorf("package %q: %w", spec.PackageKey, err)
				}
				if err := s.repo.UpdatePackage(txCtx, existing.ID, updates); err != nil {
					return fmt.Errorf("failed to update package %q: %w", spec.PackageKey, err)
				}
				pkgIDByKey[spec.PackageKey] = existing.ID
				pkgItems[i].ID = existing.ID
				affectedPackageIDs = append(affectedPackageIDs, existing.ID)
			}
		}

		// Pre-assign UUIDv7 IDs for newly created actions so forward dynamic_select references resolve.
		for i := range bundle.Actions {
			if actionItems[i].Action == BundleImportActionCreate {
				u, err := uuid.NewV7()
				if err != nil {
					return fmt.Errorf("failed to generate action id: %w", err)
				}
				newID := u.String()
				actionIDByKey[strings.TrimSpace(bundle.Actions[i].ActionKey)] = newID
				actionItems[i].ID = newID
			}
		}

		// Pass 2: Actions
		for i := range bundle.Actions {
			spec := &bundle.Actions[i]
			switch actionItems[i].Action {
			case BundleImportActionSkip:
				continue
			case BundleImportActionCreate:
				pkgID := pkgIDByKey[strings.TrimSpace(spec.PackageKey)]
				if pkgID == "" {
					return fmt.Errorf("action %q: unresolved packageKey %q", spec.ActionKey, spec.PackageKey)
				}
				model, err := actionSpecToModel(spec, pkgID, actionIDByKey, nil)
				if err != nil {
					return fmt.Errorf("action %q: %w", spec.ActionKey, err)
				}
				model.ID = actionItems[i].ID
				if err := s.repo.CreateAction(txCtx, model); err != nil {
					return fmt.Errorf("failed to create action %q: %w", spec.ActionKey, err)
				}
				actionIDByKey[spec.ActionKey] = model.ID
				actionItems[i].ID = model.ID
				affectedActionIDs = append(affectedActionIDs, model.ID)
			case BundleImportActionUpdate:
				existing := existingActions[actionItems[i].Key]
				pkgID := pkgIDByKey[strings.TrimSpace(spec.PackageKey)]
				if pkgID == "" && existing.PackageID != nil {
					pkgID = *existing.PackageID
				}
				if pkgID == "" {
					return fmt.Errorf("action %q: unresolved packageKey %q", spec.ActionKey, spec.PackageKey)
				}
				model, err := actionSpecToModel(spec, pkgID, actionIDByKey, existing)
				if err != nil {
					return fmt.Errorf("action %q: %w", spec.ActionKey, err)
				}
				model.ID = existing.ID
				if err := s.repo.UpdateAction(txCtx, existing.ID, model); err != nil {
					return fmt.Errorf("failed to update action %q: %w", spec.ActionKey, err)
				}
				actionIDByKey[spec.ActionKey] = existing.ID
				actionItems[i].ID = existing.ID
				affectedActionIDs = append(affectedActionIDs, existing.ID)
			}
		}

		// Pass 3: Waterfalls
		for i := range bundle.Waterfalls {
			spec := &bundle.Waterfalls[i]
			switch wfItems[i].Action {
			case BundleImportActionSkip:
				continue
			case BundleImportActionCreate:
				model, err := waterfallSpecToModel(spec, actionIDByKey, nil, opts.UserID)
				if err != nil {
					return fmt.Errorf("waterfall %q: %w", spec.TemplateKey, err)
				}
				if err := s.repo.CreateWaterfallTemplate(txCtx, model); err != nil {
					return fmt.Errorf("failed to create waterfall %q: %w", spec.TemplateKey, err)
				}
				wfItems[i].ID = model.ID
				affectedWaterfallIDs = append(affectedWaterfallIDs, model.ID)
			case BundleImportActionUpdate:
				existing := existingWaterfalls[wfItems[i].Key]
				model, err := waterfallSpecToModel(spec, actionIDByKey, existing, opts.UserID)
				if err != nil {
					return fmt.Errorf("waterfall %q: %w", spec.TemplateKey, err)
				}
				if err := s.repo.UpdateWaterfallTemplate(txCtx, model); err != nil {
					return fmt.Errorf("failed to update waterfall %q: %w", spec.TemplateKey, err)
				}
				wfItems[i].ID = existing.ID
				affectedWaterfallIDs = append(affectedWaterfallIDs, existing.ID)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	assembleItems()

	// 6. Post-commit side effects: invalidate workflow Redis caches and reindex action search.
	s.invalidateBundleCaches(ctx, affectedPackageIDs, affectedActionIDs, affectedWaterfallIDs)
	s.reindexImportedActions(ctx, affectedActionIDs)

	return result, nil
}

func (s *service) invalidateBundleCaches(ctx context.Context, pkgIDs, actionIDs, waterfallIDs []string) {
	if s.redisClient == nil {
		return
	}
	keys := make([]string, 0, len(pkgIDs)+len(actionIDs)*2+len(waterfallIDs))
	for _, id := range pkgIDs {
		keys = append(keys, fmt.Sprintf("packageid:%s", id))
	}
	for _, id := range actionIDs {
		keys = append(keys, fmt.Sprintf("actionid:%s", id), fmt.Sprintf("action:%s:credits", id))
	}
	for _, id := range waterfallIDs {
		keys = append(keys, fmt.Sprintf("waterfalltemplateid:%s", id))
	}
	if len(keys) == 0 {
		return
	}
	if err := s.redisClient.Del(ctx, keys...); err != nil && s.logger != nil {
		s.logger.WithError(ctx, err).Warn("Failed to invalidate workflow Redis cache after bundle import")
	}
}

func (s *service) reindexImportedActions(ctx context.Context, actionIDs []string) {
	if s.qdrantClient == nil || s.pkgOpenAIClient == nil {
		return
	}
	for _, id := range actionIDs {
		s.refreshActionSearchIndex(ctx, id, false)
	}
}

// ==================== LOOKUP ADAPTER ====================

type bundleDBLookup struct {
	packages map[string]*models.ActionPackage
	actions  map[string]*models.ActionRegistry
}

func (l *bundleDBLookup) PackageByKey(key string) (*bundlevalidator.PackageSpec, bool) {
	if l == nil {
		return nil, false
	}
	pkg, ok := l.packages[key]
	if !ok || pkg == nil {
		return nil, false
	}
	// Compare credential destinations against the stored config, including endpoints.token.
	spec := modelToPackageSpec(pkg)
	return &spec, true
}

func (l *bundleDBLookup) ActionByKey(key string) (*bundlevalidator.ActionSpec, bool) {
	if l == nil {
		return nil, false
	}
	act, ok := l.actions[key]
	if !ok || act == nil {
		return nil, false
	}
	spec := modelToActionSpec(act, nil, nil)
	return &spec, true
}

// ==================== MODEL <-> SPEC CONVERSION ====================

func modelToPackageSpec(p *models.ActionPackage) bundlevalidator.PackageSpec {
	spec := bundlevalidator.PackageSpec{
		PackageKey:      p.PackageKey,
		DisplayName:     p.DisplayName,
		IsTexauProvided: p.IsTexauProvided,
		Categories:      append([]string(nil), p.Categories...),
		IsActive:        boolPtrVal(p.IsActive),
		IsSystemPackage: boolPtrVal(p.IsSystemPackage),
	}
	if p.Description != nil {
		spec.Description = *p.Description
	}
	if p.IconURL != nil {
		spec.IconURL = *p.IconURL
	}
	if len(p.AuthConfig) > 0 {
		var authCfg map[string]any
		if err := json.Unmarshal(p.AuthConfig, &authCfg); err == nil {
			spec.AuthConfig = authCfg
		}
	}
	if len(p.TestConfig) > 0 {
		var testCfg map[string]any
		if err := json.Unmarshal(p.TestConfig, &testCfg); err == nil {
			spec.TestConfig = testCfg
		}
	}
	spec.AllowedHosts = bundlevalidator.EffectivePackageAllowedHosts(&spec)
	return spec
}

func modelToActionSpec(
	a *models.ActionRegistry,
	pkgsByID map[string]*models.ActionPackage,
	actionsByID map[string]*models.ActionRegistry,
) bundlevalidator.ActionSpec {
	spec := bundlevalidator.ActionSpec{
		ActionKey:              a.ActionKey,
		ActionName:             a.ActionName,
		DisplayName:            a.DisplayName,
		Version:                a.Version,
		Categories:             append([]string(nil), a.Categories...),
		DataSemanticType:       append([]string(nil), a.DataSemanticType...),
		OutputsMultipleResults: a.OutputsMultipleResults,
		IsAsync:                a.IsAsync,
		IsPublic:               boolPtrVal(a.IsPublic),
		IsActive:               boolPtrVal(a.IsActive),
		MaxLatencyMs:           a.MaxLatencyMs,
	}
	if a.Description != nil {
		spec.Description = *a.Description
	}
	if a.RagDescription != nil {
		spec.RagDescription = *a.RagDescription
	}
	if a.Type != nil {
		spec.Type = *a.Type
	}
	if a.IconURL != nil {
		spec.IconURL = *a.IconURL
	}
	if a.DocumentationURL != nil {
		spec.DocumentationURL = *a.DocumentationURL
	}
	if a.Package != nil && a.Package.PackageKey != "" {
		spec.PackageKey = a.Package.PackageKey
	} else if a.PackageID != nil && pkgsByID != nil {
		if pkg, ok := pkgsByID[*a.PackageID]; ok && pkg != nil {
			spec.PackageKey = pkg.PackageKey
		}
	}

	if len(a.InputParameterSchema) > 0 {
		var inputs []map[string]any
		if err := json.Unmarshal(a.InputParameterSchema, &inputs); err == nil {
			spec.InputParameterSchema = rewriteDynamicSelectIDsToKeys(inputs, actionsByID)
		}
	}
	if len(a.OutputParameterSchema) > 0 {
		var outputs []map[string]any
		if err := json.Unmarshal(a.OutputParameterSchema, &outputs); err == nil {
			spec.OutputParameterSchema = outputs
		}
	}
	if len(a.PricingConfig) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(a.PricingConfig, &cfg); err == nil {
			spec.PricingConfig = cfg
		}
	}
	if len(a.ActionLabels) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(a.ActionLabels, &cfg); err == nil {
			spec.ActionLabels = cfg
		}
	}
	if len(a.ActionConfig) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(a.ActionConfig, &cfg); err == nil {
			spec.ActionConfig = sanitizeConfigMap(cfg)
		}
	}
	if len(a.PollingConfig) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(a.PollingConfig, &cfg); err == nil {
			spec.PollingConfig = sanitizeConfigMap(cfg)
		}
	}
	return spec
}

func modelToWaterfallSpec(w *models.WaterfallTemplate, actionsByID map[string]*models.ActionRegistry) bundlevalidator.WaterfallSpec {
	spec := bundlevalidator.WaterfallSpec{
		TemplateKey:        w.TemplateKey,
		TemplateName:       w.TemplateName,
		Tags:               append([]string(nil), w.Tags...),
		Version:            w.Version,
		StopOnFirstSuccess: boolPtrVal(w.StopOnFirstSuccess),
		MaxProvidersToTry:  w.MaxProvidersToTry,
		IsPremium:          w.IsPremium,
		CreditCostEstimate: w.CreditCostEstimate,
		IsPublic:           boolPtrVal(w.IsPublic),
		IsActive:           boolPtrVal(w.IsActive),
		IsFeatured:         w.IsFeatured,
		IsSystemTemplate:   w.IsSystemTemplate,
	}
	if w.Description != nil {
		spec.Description = *w.Description
	}
	if w.Category != nil {
		spec.Category = *w.Category
	}
	if w.UseCase != nil {
		spec.UseCase = *w.UseCase
	}

	// Rewrite actionSequence UUIDs -> actionKeys.
	if len(w.ActionSequence) > 0 {
		seq := make([]string, 0, len(w.ActionSequence))
		for _, ref := range w.ActionSequence {
			if act, ok := actionsByID[ref]; ok && act != nil {
				seq = append(seq, act.ActionKey)
			} else {
				seq = append(seq, ref)
			}
		}
		spec.ActionSequence = seq
	}

	// Rewrite actionOutputFields UUID keys -> actionKeys.
	if len(w.ActionOutputFields) > 0 {
		var rawFields map[string]any
		if err := json.Unmarshal(w.ActionOutputFields, &rawFields); err == nil {
			rewritten := make(map[string]any, len(rawFields))
			for k, v := range rawFields {
				if act, ok := actionsByID[k]; ok && act != nil {
					rewritten[act.ActionKey] = v
				} else {
					rewritten[k] = v
				}
			}
			spec.ActionOutputFields = rewritten
		}
	}

	if len(w.AggregatedInputMapping) > 0 {
		var m map[string]any
		if err := json.Unmarshal(w.AggregatedInputMapping, &m); err == nil {
			spec.AggregatedInputMapping = m
		}
	}
	if len(w.AggregatedOutputMapping) > 0 {
		var m map[string]any
		if err := json.Unmarshal(w.AggregatedOutputMapping, &m); err == nil {
			spec.AggregatedOutputMapping = m
		}
	}
	if len(w.AdditionalSettings) > 0 {
		var m map[string]any
		if err := json.Unmarshal(w.AdditionalSettings, &m); err == nil {
			spec.AdditionalSettings = m
		}
	}
	if len(w.RunSettings) > 0 {
		var m map[string]any
		if err := json.Unmarshal(w.RunSettings, &m); err == nil {
			spec.RunSettings = m
		}
	}
	if valCfg := coerceToMap(w.ValidationConfig); len(valCfg) > 0 {
		spec.ValidationConfig = sanitizeWaterfallValidationConfigForExport(valCfg, actionsByID)
	}
	if condCfg := coerceToMap(w.ConditionConfig); len(condCfg) > 0 {
		spec.ConditionConfig = condCfg
	}
	return spec
}

func packageSpecToNewModel(spec *bundlevalidator.PackageSpec) (*models.ActionPackage, error) {
	authBytes, err := marshalMapOrEmptyObject(spec.AuthConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal authConfig: %w", err)
	}
	testCfg := cloneMap(spec.TestConfig)
	if len(spec.AllowedHosts) > 0 {
		if testCfg == nil {
			testCfg = make(map[string]any)
		}
		testCfg["allowedHosts"] = append([]string(nil), spec.AllowedHosts...)
	}
	testBytes, err := marshalMapOrEmptyObject(testCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal testConfig: %w", err)
	}

	isActive := true
	if spec.IsActive != nil {
		isActive = *spec.IsActive
	}

	// Never trust isTexauProvided or isSystemPackage flags from imported bundle JSON on create.
	pkgUUID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("failed to generate package id: %w", err)
	}
	pkg := &models.ActionPackage{
		ID:              pkgUUID.String(),
		PackageKey:      strings.TrimSpace(spec.PackageKey),
		DisplayName:     strings.TrimSpace(spec.DisplayName),
		IsTexauProvided: false,
		Categories:      models.StringArray(append([]string(nil), spec.Categories...)),
		AuthConfig:      authBytes,
		TestConfig:      testBytes,
		IsActive:        isActive,
		IsSystemPackage: false,
	}
	if spec.Description != "" {
		d := spec.Description
		pkg.Description = &d
	}
	if spec.IconURL != "" {
		u := spec.IconURL
		pkg.IconURL = &u
	}
	return pkg, nil
}

func packageSpecToUpdateMap(spec *bundlevalidator.PackageSpec, existing *models.ActionPackage) (map[string]interface{}, error) {
	authBytes, err := marshalMapOrEmptyObject(spec.AuthConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal authConfig: %w", err)
	}
	testCfg := cloneMap(spec.TestConfig)
	if len(spec.AllowedHosts) > 0 {
		if testCfg == nil {
			testCfg = make(map[string]any)
		}
		testCfg["allowedHosts"] = append([]string(nil), spec.AllowedHosts...)
	}
	testBytes, err := marshalMapOrEmptyObject(testCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal testConfig: %w", err)
	}

	// Preserve instance-local operational fields: isActive, isTexauProvided, isSystemPackage.
	updates := map[string]interface{}{
		"displayName":     strings.TrimSpace(spec.DisplayName),
		"categories":      models.StringArray(append([]string(nil), spec.Categories...)),
		"authConfig":      authBytes,
		"testConfig":      testBytes,
		"isActive":        existing.IsActive,
		"isTexauProvided": existing.IsTexauProvided,
		"isSystemPackage": existing.IsSystemPackage,
		"updatedAt":       time.Now().UTC(),
	}
	if spec.Description != "" {
		updates["description"] = spec.Description
	}
	if spec.IconURL != "" {
		updates["iconUrl"] = spec.IconURL
	}
	return updates, nil
}

func actionSpecToModel(
	spec *bundlevalidator.ActionSpec,
	packageID string,
	actionIDByKey map[string]string,
	existing *models.ActionRegistry,
) (*models.ActionRegistry, error) {
	resolvedInputs := rewriteDynamicSelectKeysToIDs(spec.InputParameterSchema, actionIDByKey)
	inputBytes, err := marshalOptionalJSON(resolvedInputs)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal inputParameterSchema: %w", err)
	}
	outputBytes, err := marshalOptionalJSON(spec.OutputParameterSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal outputParameterSchema: %w", err)
	}
	pricingBytes, err := marshalOptionalJSON(spec.PricingConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pricingConfig: %w", err)
	}
	labelsBytes, err := marshalOptionalJSON(spec.ActionLabels)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal actionLabels: %w", err)
	}
	actionCfgBytes, err := marshalOptionalJSON(spec.ActionConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal actionConfig: %w", err)
	}
	pollingBytes, err := marshalOptionalJSON(spec.PollingConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pollingConfig: %w", err)
	}

	actionName := strings.TrimSpace(spec.ActionName)
	if actionName == "" {
		actionName = strings.TrimSpace(spec.ActionKey)
	}
	actionType := strings.TrimSpace(spec.Type)
	if actionType == "" {
		actionType = "api"
	}

	version := spec.Version
	if version <= 0 {
		version = 1
	}
	isPublic := true
	if spec.IsPublic != nil {
		isPublic = *spec.IsPublic
	}
	isActive := true
	if spec.IsActive != nil {
		isActive = *spec.IsActive
	}
	usageCount := 0
	var orgID *string

	// On overwrite, preserve instance-local operational fields and increment version.
	if existing != nil {
		isActive = existing.IsActive
		isPublic = existing.IsPublic
		usageCount = existing.UsageCount
		orgID = existing.OrganizationID
		version = existing.Version + 1
	}

	maxLatency := spec.MaxLatencyMs
	if maxLatency <= 0 {
		maxLatency = 2000
	}

	pkgIDCopy := packageID
	model := &models.ActionRegistry{
		ActionKey:              strings.TrimSpace(spec.ActionKey),
		ActionName:             actionName,
		DisplayName:            strings.TrimSpace(spec.DisplayName),
		PackageID:              &pkgIDCopy,
		Type:                   &actionType,
		OrganizationID:         orgID,
		Version:                version,
		Categories:             models.StringArray(append([]string(nil), spec.Categories...)),
		DataSemanticType:       models.StringArray(append([]string(nil), spec.DataSemanticType...)),
		InputParameterSchema:   models.JSONBRaw(inputBytes),
		OutputParameterSchema:  models.JSONBRaw(outputBytes),
		PricingConfig:          models.JSONBRaw(pricingBytes),
		ActionLabels:           models.JSONBRaw(labelsBytes),
		ActionConfig:           models.JSONBRaw(actionCfgBytes),
		OutputsMultipleResults: spec.OutputsMultipleResults,
		IsAsync:                spec.IsAsync,
		PollingConfig:          models.JSONBRaw(pollingBytes),
		IsPublic:               isPublic,
		IsActive:               isActive,
		MaxLatencyMs:           maxLatency,
		UsageCount:             usageCount,
	}
	if spec.Description != "" {
		d := spec.Description
		model.Description = &d
	}
	if spec.RagDescription != "" {
		r := spec.RagDescription
		model.RagDescription = &r
	}
	if spec.IconURL != "" {
		u := spec.IconURL
		model.IconURL = &u
	}
	if spec.DocumentationURL != "" {
		u := spec.DocumentationURL
		model.DocumentationURL = &u
	}
	return model, nil
}

func waterfallSpecToModel(
	spec *bundlevalidator.WaterfallSpec,
	actionIDByKey map[string]string,
	existing *models.WaterfallTemplate,
	userID string,
) (*models.WaterfallTemplate, error) {
	resolvedSeq := make(models.StringArray, 0, len(spec.ActionSequence))
	for _, key := range spec.ActionSequence {
		trimmed := strings.TrimSpace(key)
		if id, ok := actionIDByKey[trimmed]; ok && id != "" {
			resolvedSeq = append(resolvedSeq, id)
		} else {
			resolvedSeq = append(resolvedSeq, trimmed)
		}
	}

	var resolvedOutputFields map[string]any
	if len(spec.ActionOutputFields) > 0 {
		resolvedOutputFields = make(map[string]any, len(spec.ActionOutputFields))
		for k, v := range spec.ActionOutputFields {
			trimmed := strings.TrimSpace(k)
			if id, ok := actionIDByKey[trimmed]; ok && id != "" {
				resolvedOutputFields[id] = v
			} else {
				resolvedOutputFields[trimmed] = v
			}
		}
	}

	inputMappingBytes, err := marshalOptionalJSON(spec.AggregatedInputMapping)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal aggregatedInputMapping: %w", err)
	}
	outputMappingBytes, err := marshalOptionalJSON(spec.AggregatedOutputMapping)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal aggregatedOutputMapping: %w", err)
	}
	actionOutputBytes, err := marshalOptionalJSON(resolvedOutputFields)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal actionOutputFields: %w", err)
	}
	addSettingsBytes, err := marshalOptionalJSON(spec.AdditionalSettings)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal additionalSettings: %w", err)
	}
	runSettingsBytes, err := marshalOptionalJSON(spec.RunSettings)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal runSettings: %w", err)
	}

	stopOnFirst := true
	if spec.StopOnFirstSuccess != nil {
		stopOnFirst = *spec.StopOnFirstSuccess
	}
	isPublic := true
	if spec.IsPublic != nil {
		isPublic = *spec.IsPublic
	}
	isActive := true
	if spec.IsActive != nil {
		isActive = *spec.IsActive
	}
	// Never trust isSystemTemplate from imported bundle JSON on create.
	version := spec.Version
	if version <= 0 {
		version = 1
	}

	wfUUID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("failed to generate waterfall template id: %w", err)
	}

	model := &models.WaterfallTemplate{
		ID:                      wfUUID.String(),
		TemplateKey:             strings.TrimSpace(spec.TemplateKey),
		TemplateName:            strings.TrimSpace(spec.TemplateName),
		IsSystemTemplate:        false,
		IsPublic:                isPublic,
		Tags:                    models.StringArray(append([]string(nil), spec.Tags...)),
		Version:                 version,
		StopOnFirstSuccess:      stopOnFirst,
		MaxProvidersToTry:       spec.MaxProvidersToTry,
		AggregatedInputMapping:  inputMappingBytes,
		AggregatedOutputMapping: outputMappingBytes,
		ActionOutputFields:      actionOutputBytes,
		ValidationConfig:        resolveWaterfallValidationConfigForImport(spec.ValidationConfig, actionIDByKey),
		ActionSequence:          resolvedSeq,
		AdditionalSettings:      addSettingsBytes,
		RunSettings:             runSettingsBytes,
		ConditionConfig:         cloneMap(spec.ConditionConfig),
		IsPremium:               spec.IsPremium,
		CreditCostEstimate:      spec.CreditCostEstimate,
		IsActive:                isActive,
		IsFeatured:              spec.IsFeatured,
	}
	if spec.Description != "" {
		d := spec.Description
		model.Description = &d
	}
	if spec.Category != "" {
		c := spec.Category
		model.Category = &c
	}
	if spec.UseCase != "" {
		u := spec.UseCase
		model.UseCase = &u
	}
	if userID != "" {
		if _, err := uuid.Parse(userID); err == nil {
			u := userID
			model.CreatedByUserID = &u
		}
	}

	// Preserve instance-local fields and increment version on overwrite.
	if existing != nil {
		model.ID = existing.ID
		model.IsActive = existing.IsActive
		model.IsPublic = existing.IsPublic
		model.IsSystemTemplate = existing.IsSystemTemplate
		model.UsageCount = existing.UsageCount
		model.LastUsedAt = existing.LastUsedAt
		model.OrganizationID = existing.OrganizationID
		model.WorkspaceID = existing.WorkspaceID
		model.ParentID = existing.ParentID
		model.CreatedAt = existing.CreatedAt
		model.CreatedByUserID = existing.CreatedByUserID
		model.Version = existing.Version + 1
	}

	return model, nil
}

// ==================== REWRITE & SANITIZATION HELPERS ====================

func rewriteDynamicSelectIDsToKeys(inputs []map[string]any, actionsByID map[string]*models.ActionRegistry) []map[string]any {
	if len(inputs) == 0 {
		return nil
	}
	out := make([]map[string]any, len(inputs))
	for i, param := range inputs {
		cp := cloneMap(param)
		if t, _ := cp["type"].(string); t == "dynamic_select" {
			if cfg, ok := cp["selectConfig"].(map[string]any); ok {
				cfgCopy := cloneMap(cfg)
				var rawRef string
				for _, k := range []string{"actionId", "action_id", "actionKey"} {
					if v, ok := cfgCopy[k].(string); ok && strings.TrimSpace(v) != "" {
						rawRef = strings.TrimSpace(v)
						break
					}
				}
				delete(cfgCopy, "actionId")
				delete(cfgCopy, "action_id")
				if rawRef != "" {
					if actionsByID != nil {
						if target, ok := actionsByID[rawRef]; ok && target != nil {
							cfgCopy["actionKey"] = target.ActionKey
						} else {
							cfgCopy["actionKey"] = rawRef
						}
					} else {
						cfgCopy["actionKey"] = rawRef
					}
				}
				cp["selectConfig"] = cfgCopy
			}
		}
		out[i] = cp
	}
	return out
}

func rewriteDynamicSelectKeysToIDs(inputs []map[string]any, actionIDByKey map[string]string) []map[string]any {
	if len(inputs) == 0 {
		return nil
	}
	out := make([]map[string]any, len(inputs))
	for i, param := range inputs {
		cp := cloneMap(param)
		if t, _ := cp["type"].(string); t == "dynamic_select" {
			if cfg, ok := cp["selectConfig"].(map[string]any); ok {
				cfgCopy := cloneMap(cfg)
				if refKey, ok := cfgCopy["actionKey"].(string); ok && strings.TrimSpace(refKey) != "" {
					trimmed := strings.TrimSpace(refKey)
					if id, exists := actionIDByKey[trimmed]; exists && id != "" {
						cfgCopy["actionId"] = id
					} else {
						cfgCopy["actionId"] = trimmed
					}
					delete(cfgCopy, "actionKey")
				}
				cp["selectConfig"] = cfgCopy
			}
		}
		out[i] = cp
	}
	return out
}

func extractDynamicSelectActionIDs(raw models.JSONBRaw) []string {
	if len(raw) == 0 {
		return nil
	}
	var inputs []map[string]any
	if err := json.Unmarshal(raw, &inputs); err != nil {
		return nil
	}
	var ids []string
	for _, param := range inputs {
		if t, _ := param["type"].(string); t != "dynamic_select" {
			continue
		}
		cfg, ok := param["selectConfig"].(map[string]any)
		if !ok {
			continue
		}
		for _, k := range []string{"actionId", "action_id", "actionKey"} {
			if v, ok := cfg[k].(string); ok {
				trimmed := strings.TrimSpace(v)
				if _, err := uuid.Parse(trimmed); err == nil {
					ids = append(ids, trimmed)
				}
			}
		}
	}
	return ids
}

func extractWaterfallValidationActionRefs(raw interface{}) []string {
	cfg := coerceToMap(raw)
	if len(cfg) == 0 {
		return nil
	}
	var refs []string
	for _, k := range []string{"verifier_action_id", "verifierActionId", "action_id", "actionId", "verifier_action_key", "verifierActionKey", "action_key", "actionKey"} {
		if v, ok := cfg[k].(string); ok && strings.TrimSpace(v) != "" {
			refs = append(refs, strings.TrimSpace(v))
		}
	}
	return refs
}

func sanitizeWaterfallValidationConfigForExport(cfg map[string]any, actionsByID map[string]*models.ActionRegistry) map[string]any {
	cleaned := sanitizeConfigMap(cfg)
	for _, idKey := range []string{"verifier_action_id", "verifierActionId", "action_id", "actionId"} {
		if v, ok := cleaned[idKey].(string); ok && strings.TrimSpace(v) != "" {
			trimmed := strings.TrimSpace(v)
			if act, exists := actionsByID[trimmed]; exists && act != nil {
				cleaned["verifier_action_key"] = act.ActionKey
			}
			delete(cleaned, idKey)
		}
	}
	for _, keyName := range []string{"verifier_action_key", "verifierActionKey", "action_key", "actionKey"} {
		if v, ok := cleaned[keyName].(string); ok && strings.TrimSpace(v) != "" {
			if act, exists := actionsByID[strings.TrimSpace(v)]; exists && act != nil {
				cleaned[keyName] = act.ActionKey
			}
		}
	}
	if acctSel, ok := cleaned["account_selection"].(map[string]any); ok {
		delete(acctSel, "custom_api_key_id")
		delete(acctSel, "customApiKeyId")
	}
	return cleaned
}

func resolveWaterfallValidationConfigForImport(cfg map[string]any, actionIDByKey map[string]string) map[string]any {
	if len(cfg) == 0 {
		return nil
	}
	out := cloneMap(cfg)
	for _, keyName := range []string{"verifier_action_key", "verifierActionKey"} {
		if v, ok := out[keyName].(string); ok && strings.TrimSpace(v) != "" {
			if id, exists := actionIDByKey[strings.TrimSpace(v)]; exists && id != "" {
				out["verifier_action_id"] = id
			}
		}
	}
	return out
}

func sanitizeConfigMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		lower := strings.ToLower(strings.TrimSpace(k))
		if lower == "custom_api_key_id" || lower == "customapikeyid" {
			continue
		}
		if lower == "headers" {
			if hm, ok := v.(map[string]any); ok {
				cleanedHeaders := sanitizeHeadersMap(hm)
				if len(cleanedHeaders) > 0 {
					out[k] = cleanedHeaders
				}
				continue
			}
		}
		if secretFieldKeySet[lower] {
			if sv, ok := v.(string); ok && !isTemplatePlaceholder(sv) {
				continue
			}
		}
		switch tv := v.(type) {
		case map[string]any:
			out[k] = sanitizeConfigMap(tv)
		case []any:
			out[k] = sanitizeSlice(tv)
		case string:
			if looksLikeLiteralSecret(tv) {
				continue
			}
			out[k] = tv
		default:
			out[k] = v
		}
	}
	return out
}

func sanitizeHeadersMap(headers map[string]any) map[string]any {
	out := make(map[string]any, len(headers))
	for k, v := range headers {
		lower := strings.ToLower(strings.TrimSpace(k))
		if sv, ok := v.(string); ok {
			if credentialHeaderSet[lower] && !isTemplatePlaceholder(sv) {
				continue
			}
			if looksLikeLiteralSecret(sv) {
				continue
			}
		}
		out[k] = v
	}
	return out
}

func sanitizeSlice(items []any) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		switch tv := item.(type) {
		case map[string]any:
			out = append(out, sanitizeConfigMap(tv))
		case []any:
			out = append(out, sanitizeSlice(tv))
		case string:
			if looksLikeLiteralSecret(tv) {
				continue
			}
			out = append(out, tv)
		default:
			out = append(out, item)
		}
	}
	return out
}

var legacySingleBracePlaceholderPattern = regexp.MustCompile(`\{[a-zA-Z_][a-zA-Z0-9_]*\}`)

func isTemplatePlaceholder(s string) bool {
	return strings.Contains(s, "{{") || strings.Contains(s, "${") || legacySingleBracePlaceholderPattern.MatchString(s)
}

func looksLikeLiteralSecret(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || isTemplatePlaceholder(trimmed) {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, p := range secretValuePrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

// ==================== SMALL UTILITIES ====================

func splitCSVKeys(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	return out
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func boolPtrVal(b bool) *bool {
	return &b
}

func isBundleNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "record not found")
}

func coerceToMap(v interface{}) map[string]any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return cloneMap(m)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func cloneMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	raw, err := json.Marshal(src)
	if err != nil {
		cp := make(map[string]any, len(src))
		for k, v := range src {
			cp[k] = v
		}
		return cp
	}
	var dst map[string]any
	if err := json.Unmarshal(raw, &dst); err != nil {
		return nil
	}
	return dst
}

func marshalMapOrEmptyObject(m map[string]any) (json.RawMessage, error) {
	if len(m) == 0 {
		return json.RawMessage(`{}`), nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

func marshalOptionalJSON(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	switch tv := v.(type) {
	case map[string]any:
		if len(tv) == 0 {
			return nil, nil
		}
	case []map[string]any:
		if len(tv) == 0 {
			return nil, nil
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}
