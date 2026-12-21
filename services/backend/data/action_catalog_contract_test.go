package data

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ohler55/ojg/jp"
	"github.com/stretchr/testify/require"
)

var (
	catalogValidAuthTypes = map[string]bool{
		"api_key":      true,
		"bearer_token": true,
		"basic":        true,
		"oauth2":       true,
		"none":         true,
		"composio":     true,
	}
	catalogValidHTTPMethods = map[string]bool{
		"GET":     true,
		"POST":    true,
		"PUT":     true,
		"PATCH":   true,
		"DELETE":  true,
		"HEAD":    true,
		"OPTIONS": true,
	}
	catalogValidActionTypes = map[string]bool{
		"api":             true,
		"custom_function": true,
		"webhook":         true,
	}
	catalogValidAIProviders = map[string]bool{
		"openai":     true,
		"anthropic":  true,
		"gemini":     true,
		"perplexity": true,
		"openrouter": true,
	}
	catalogPaginationVars = map[string]bool{
		"cursor": true,
		"after":  true,
		"page":   true,
		"offset": true,
		"limit":  true,
	}
	catalogCredentialVars = map[string]bool{
		"api_key":       true,
		"access_token":  true,
		"token":         true,
		"client_id":     true,
		"client_secret": true,
		"base_url":      true,
		// Zoho data-center API host, injected from the connection (migration 0064).
		"zoho_api_domain": true,
	}
)

type parsedPackageMeta struct {
	authType   string
	authFields map[string]bool
}

type catalogPollingConfig struct {
	Enabled            bool   `json:"enabled"`
	IdPath             string `json:"idPath"`
	PollingUrl         string `json:"pollingUrl"`
	PollingMethod      string `json:"pollingMethod"`
	PollingQueryParam  string `json:"pollingQueryParam"`
	PollingInterval    int    `json:"pollingInterval"`
	MaxPollingAttempts int    `json:"maxPollingAttempts"`
	DataPath           string `json:"dataPath"`
	TimeoutMs          int    `json:"timeoutMs"`
	SuccessCondition   *struct {
		StatusPath   string `json:"statusPath"`
		SuccessValue string `json:"successValue"`
	} `json:"successCondition"`
	FailureCondition *struct {
		StatusPath    string   `json:"statusPath"`
		FailureValues []string `json:"failureValues"`
	} `json:"failureCondition"`
}

// validateEffectiveActionCatalog validates all active ActionPackages, ActionRegistry entries,
// and AIModels in the effective catalog state.
func validateEffectiveActionCatalog(state *catalogState) []string {
	var errs []string
	pkgMetaByID := make(map[string]parsedPackageMeta, len(state.Packages))
	activePackageByKey := make(map[string]*catalogPackage, len(state.Packages))

	pkgIDs := make([]string, 0, len(state.Packages))
	for id := range state.Packages {
		pkgIDs = append(pkgIDs, id)
	}
	sort.Strings(pkgIDs)

	for _, id := range pkgIDs {
		pkg := state.Packages[id]
		if !pkg.IsActive {
			continue
		}
		activePackageByKey[pkg.PackageKey] = pkg
		meta, pkgErrs := validateCatalogPackage(pkg)
		pkgMetaByID[pkg.ID] = meta
		errs = append(errs, pkgErrs...)
	}

	actIDs := make([]string, 0, len(state.Actions))
	for id := range state.Actions {
		actIDs = append(actIDs, id)
	}
	sort.Strings(actIDs)

	for _, id := range actIDs {
		act := state.Actions[id]
		if !act.IsActive {
			continue
		}
		errs = append(errs, validateCatalogAction(state, pkgMetaByID, act)...)
	}

	modelIDs := make([]string, 0, len(state.AIModels))
	for id := range state.AIModels {
		modelIDs = append(modelIDs, id)
	}
	sort.Strings(modelIDs)

	seenModelKeys := make(map[string]string)
	for _, id := range modelIDs {
		model := state.AIModels[id]
		if !model.IsActive {
			continue
		}
		errs = append(errs, validateCatalogAIModel(model, activePackageByKey, seenModelKeys)...)
	}

	return errs
}

func validateCatalogPackage(pkg *catalogPackage) (parsedPackageMeta, []string) {
	var errs []string
	meta := parsedPackageMeta{authFields: make(map[string]bool)}
	prefix := fmt.Sprintf("package %s (%s)", pkg.ID, pkg.PackageKey)

	if strings.TrimSpace(pkg.PackageKey) == "" {
		errs = append(errs, fmt.Sprintf("%s: packageKey is empty", prefix))
	}

	authRaw := unwrapDoubleEncodedJSON(pkg.AuthConfigRaw)
	if authRaw == "" {
		errs = append(errs, fmt.Sprintf("%s: authConfig is empty", prefix))
		return meta, errs
	}
	var authCfg map[string]any
	if err := json.Unmarshal([]byte(authRaw), &authCfg); err != nil || authCfg == nil {
		errs = append(errs, fmt.Sprintf("%s: authConfig is not a valid JSON object: %v", prefix, err))
		return meta, errs
	}

	authType := strings.TrimSpace(catalogStringField(authCfg, "type"))
	meta.authType = authType
	if authType == "" {
		errs = append(errs, fmt.Sprintf("%s: authConfig.type is required", prefix))
	} else if !catalogValidAuthTypes[authType] {
		errs = append(errs, fmt.Sprintf("%s: authConfig.type %q is invalid", prefix, authType))
	}

	if rawFields, exists := authCfg["fields"]; exists && rawFields != nil {
		fields, ok := rawFields.([]any)
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: authConfig.fields must be an array", prefix))
		} else {
			for i, item := range fields {
				fMap, ok := item.(map[string]any)
				if !ok {
					errs = append(errs, fmt.Sprintf("%s: authConfig.fields[%d] must be an object", prefix, i))
					continue
				}
				fName := strings.TrimSpace(catalogStringField(fMap, "name"))
				if fName == "" {
					errs = append(errs, fmt.Sprintf("%s: authConfig.fields[%d].name is empty", prefix, i))
					continue
				}
				meta.authFields[fName] = true
			}
		}
	}

	switch authType {
	case "oauth2":
		endpoints, _ := authCfg["endpoints"].(map[string]any)
		if endpoints == nil {
			errs = append(errs, fmt.Sprintf("%s: oauth2 authConfig missing endpoints", prefix))
		} else {
			for _, epKey := range []string{"auth", "token"} {
				ep := strings.TrimSpace(catalogStringField(endpoints, epKey))
				if ep == "" || !isValidCatalogHTTPURL(ep) {
					errs = append(errs, fmt.Sprintf("%s: oauth2 authConfig.endpoints.%s %q is missing or invalid", prefix, epKey, ep))
				}
			}
		}
	case "composio":
		if strings.TrimSpace(catalogStringField(authCfg, "toolkit")) == "" {
			errs = append(errs, fmt.Sprintf("%s: composio authConfig missing toolkit", prefix))
		}
	}

	var testCfg map[string]any
	testRaw := unwrapDoubleEncodedJSON(pkg.TestConfigRaw)
	if testRaw != "" {
		if err := json.Unmarshal([]byte(testRaw), &testCfg); err != nil || testCfg == nil {
			errs = append(errs, fmt.Sprintf("%s: testConfig is not a valid JSON object: %v", prefix, err))
			return meta, errs
		}
	}

	requiresTestConfig := authType == "api_key" || authType == "bearer_token" || authType == "basic"
	endpoint := strings.TrimSpace(catalogStringField(testCfg, "endpoint"))
	method := strings.ToUpper(strings.TrimSpace(catalogStringField(testCfg, "method")))

	if requiresTestConfig {
		if endpoint == "" {
			errs = append(errs, fmt.Sprintf("%s: authConfig.type %q requires testConfig.endpoint", prefix, authType))
		} else if !isValidCatalogHTTPURL(endpoint) {
			errs = append(errs, fmt.Sprintf("%s: testConfig.endpoint %q is not a valid HTTP(S) URL", prefix, endpoint))
		}
		if method == "" {
			errs = append(errs, fmt.Sprintf("%s: authConfig.type %q requires testConfig.method", prefix, authType))
		} else if !catalogValidHTTPMethods[method] {
			errs = append(errs, fmt.Sprintf("%s: testConfig.method %q is not a valid HTTP method", prefix, method))
		}
	} else {
		if endpoint != "" && !isValidCatalogHTTPURL(endpoint) {
			errs = append(errs, fmt.Sprintf("%s: testConfig.endpoint %q is not a valid HTTP(S) URL", prefix, endpoint))
		}
		if method != "" && !catalogValidHTTPMethods[method] {
			errs = append(errs, fmt.Sprintf("%s: testConfig.method %q is not a valid HTTP method", prefix, method))
		}
	}

	return meta, errs
}

func validateCatalogAction(state *catalogState, pkgMetaByID map[string]parsedPackageMeta, act *catalogAction) []string {
	var errs []string
	prefix := fmt.Sprintf("action %s (%s)", act.ID, act.ActionKey)

	if strings.TrimSpace(act.ActionKey) == "" {
		errs = append(errs, fmt.Sprintf("%s: actionKey is empty", prefix))
	}
	if !catalogValidActionTypes[strings.TrimSpace(act.Type)] {
		errs = append(errs, fmt.Sprintf("%s: invalid action type %q", prefix, act.Type))
	}

	pkg, pkgOK := state.Packages[act.PackageID]
	if !pkgOK {
		errs = append(errs, fmt.Sprintf("%s: references unknown packageId %q", prefix, act.PackageID))
	} else if !pkg.IsActive {
		errs = append(errs, fmt.Sprintf("%s: belongs to inactive package %q (%s)", prefix, pkg.ID, pkg.PackageKey))
	}

	pkgMeta := pkgMetaByID[act.PackageID]

	// Validate inputParameterSchema parses cleanly if present.
	if trimmedInput := unwrapDoubleEncodedJSON(act.InputSchemaRaw); trimmedInput != "" {
		if strings.HasPrefix(trimmedInput, "[") {
			var inputs []map[string]any
			if err := json.Unmarshal([]byte(trimmedInput), &inputs); err != nil {
				errs = append(errs, fmt.Sprintf("%s: inputParameterSchema is invalid JSON array: %v", prefix, err))
			} else {
				for i, p := range inputs {
					if strings.TrimSpace(catalogStringField(p, "name")) == "" {
						errs = append(errs, fmt.Sprintf("%s: inputParameterSchema[%d] missing name", prefix, i))
					}
				}
			}
		} else if strings.HasPrefix(trimmedInput, "{") {
			var obj map[string]any
			if err := json.Unmarshal([]byte(trimmedInput), &obj); err != nil {
				errs = append(errs, fmt.Sprintf("%s: inputParameterSchema is invalid JSON object: %v", prefix, err))
			}
		} else {
			errs = append(errs, fmt.Sprintf("%s: inputParameterSchema must be a JSON array or object", prefix))
		}
	}

	// Parse and validate actionConfig.
	actionCfgRaw := unwrapDoubleEncodedJSON(act.ActionConfigRaw)
	if actionCfgRaw == "" {
		errs = append(errs, fmt.Sprintf("%s: actionConfig is empty", prefix))
	} else {
		var actionCfg map[string]any
		if err := json.Unmarshal([]byte(actionCfgRaw), &actionCfg); err != nil || actionCfg == nil {
			errs = append(errs, fmt.Sprintf("%s: actionConfig is not a valid JSON object: %v", prefix, err))
		} else {
			isComposio := strings.EqualFold(strings.TrimSpace(catalogStringField(actionCfg, "provider")), "composio") ||
				pkgMeta.authType == "composio"
			isCustomFn := (pkg != nil && pkg.PackageKey == "CustomFunctionsPackage") ||
				strings.EqualFold(strings.TrimSpace(act.Type), "custom_function")

			if isComposio {
				if !strings.EqualFold(strings.TrimSpace(catalogStringField(actionCfg, "provider")), "composio") {
					errs = append(errs, fmt.Sprintf("%s: composio actionConfig missing provider=\"composio\"", prefix))
				}
				if strings.TrimSpace(catalogStringField(actionCfg, "toolkit")) == "" {
					errs = append(errs, fmt.Sprintf("%s: composio actionConfig missing toolkit", prefix))
				}
				mode := strings.ToLower(strings.TrimSpace(catalogStringField(actionCfg, "mode")))
				execMode := strings.ToLower(strings.TrimSpace(catalogStringField(actionCfg, "executionMode")))
				if mode == "proxy" || execMode == "composio_proxy" {
					ep := firstNonEmpty(catalogStringField(actionCfg, "endpoint"), catalogStringField(actionCfg, "url"))
					if ep == "" {
						errs = append(errs, fmt.Sprintf("%s: composio proxy actionConfig missing endpoint/url", prefix))
					}
					method := strings.ToUpper(strings.TrimSpace(catalogStringField(actionCfg, "method")))
					if method == "" {
						errs = append(errs, fmt.Sprintf("%s: composio proxy actionConfig missing method", prefix))
					} else if !catalogValidHTTPMethods[method] {
						errs = append(errs, fmt.Sprintf("%s: composio proxy actionConfig invalid method %q", prefix, method))
					}
				} else {
					slug := firstNonEmpty(catalogStringField(actionCfg, "toolSlug"), catalogStringField(actionCfg, "tool_slug"))
					if slug == "" {
						errs = append(errs, fmt.Sprintf("%s: composio tool actionConfig missing toolSlug", prefix))
					}
				}
			} else if isCustomFn {
				ep := firstNonEmpty(catalogStringField(actionCfg, "endpoint"), catalogStringField(actionCfg, "url"))
				if ep == "" {
					errs = append(errs, fmt.Sprintf("%s: custom_function actionConfig missing endpoint/url", prefix))
				} else if !strings.HasPrefix(ep, "/") && !isValidCatalogHTTPURL(ep) {
					errs = append(errs, fmt.Sprintf("%s: custom_function actionConfig endpoint/url %q must be an internal path or HTTP URL", prefix, ep))
				}
				method := strings.ToUpper(strings.TrimSpace(catalogStringField(actionCfg, "method")))
				if method == "" {
					errs = append(errs, fmt.Sprintf("%s: custom_function actionConfig missing method", prefix))
				} else if !catalogValidHTTPMethods[method] {
					errs = append(errs, fmt.Sprintf("%s: custom_function actionConfig invalid method %q", prefix, method))
				}
			} else {
				ep := firstNonEmpty(catalogStringField(actionCfg, "endpoint"), catalogStringField(actionCfg, "url"))
				if ep == "" {
					errs = append(errs, fmt.Sprintf("%s: actionConfig missing endpoint/url", prefix))
				} else if !isValidCatalogHTTPURL(strings.Replace(ep, "{{zoho_api_domain}}", "https://www.zohoapis.in", 1)) {
					errs = append(errs, fmt.Sprintf("%s: actionConfig endpoint/url %q is not a valid HTTP(S) URL", prefix, ep))
				}
				method := strings.ToUpper(strings.TrimSpace(catalogStringField(actionCfg, "method")))
				if method == "" {
					errs = append(errs, fmt.Sprintf("%s: actionConfig missing method", prefix))
				} else if !catalogValidHTTPMethods[method] {
					errs = append(errs, fmt.Sprintf("%s: actionConfig invalid method %q", prefix, method))
				}
			}

			// Validate pagination.next_value_path JSONPath if configured.
			if pag, ok := actionCfg["pagination"].(map[string]any); ok {
				if nextPath := strings.TrimSpace(catalogStringField(pag, "next_value_path")); nextPath != "" {
					if _, err := jp.ParseString(nextPath); err != nil {
						errs = append(errs, fmt.Sprintf("%s: actionConfig.pagination.next_value_path invalid JSONPath %q: %v", prefix, nextPath, err))
					}
				}
			}

			// Validate placeholders across endpoint/url, headers, query/queryParams, pathParams, body, arguments.
			errs = append(errs, validateActionPlaceholders(prefix, actionCfg, act, pkg, pkgMeta)...)
		}
	}

	// Validate outputParameterSchema.
	errs = append(errs, validateCatalogActionOutputSchema(prefix, act)...)

	// Validate pollingConfig when isAsync is true.
	if act.IsAsync {
		errs = append(errs, validateCatalogActionPolling(prefix, act.PollingConfigRaw)...)
	}

	// Validate pricingConfig JSON if non-empty.
	if pricingRaw := unwrapDoubleEncodedJSON(act.PricingConfigRaw); pricingRaw != "" {
		var pricingCfg map[string]any
		if err := json.Unmarshal([]byte(pricingRaw), &pricingCfg); err != nil || pricingCfg == nil {
			errs = append(errs, fmt.Sprintf("%s: pricingConfig is not a valid JSON object: %v", prefix, err))
		}
	}

	return errs
}

func validateActionPlaceholders(
	prefix string,
	actionCfg map[string]any,
	act *catalogAction,
	pkg *catalogPackage,
	pkgMeta parsedPackageMeta,
) []string {
	var errs []string

	isAllowedVar := func(root string) bool {
		if act.InputProperties[root] {
			return true
		}
		if pkgMeta.authFields[root] {
			return true
		}
		if catalogCredentialVars[root] || catalogPaginationVars[root] {
			return true
		}
		if pkg != nil && pkg.PackageKey == "GoHighLeve1Package" && root == "locationId" {
			return true
		}
		return false
	}

	sections := []string{"endpoint", "url", "headers", "query", "queryParams", "pathParams", "body", "arguments"}
	for _, sec := range sections {
		val, exists := actionCfg[sec]
		if !exists || val == nil {
			continue
		}
		collectPlaceholdersInJSON(val, "actionConfig."+sec, func(path, rawRef string) {
			root := rawRef
			if idx := strings.IndexAny(root, ".["); idx > 0 {
				root = strings.TrimSpace(root[:idx])
			}
			if root == "" {
				return
			}
			if !isAllowedVar(root) {
				errs = append(errs, fmt.Sprintf("%s: %s references undeclared placeholder {{%s}}", prefix, path, rawRef))
			}
		})
	}
	return errs
}

func collectPlaceholdersInJSON(val any, path string, visit func(path, ref string)) {
	switch v := val.(type) {
	case string:
		for _, ref := range extractTemplatePlaceholders(v) {
			visit(path, ref)
		}
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			collectPlaceholdersInJSON(v[k], path+"."+k, visit)
		}
	case []any:
		for i, item := range v {
			collectPlaceholdersInJSON(item, fmt.Sprintf("%s[%d]", path, i), visit)
		}
	}
}

func validateCatalogActionOutputSchema(prefix string, act *catalogAction) []string {
	var errs []string
	trimmed := unwrapDoubleEncodedJSON(act.OutputSchemaRaw)
	isEnrichmentOrCRM := hasActionCategory(act.Categories, "enrichment") || hasActionCategory(act.Categories, "crm")

	if trimmed == "" {
		if isEnrichmentOrCRM {
			errs = append(errs, fmt.Sprintf("%s: outputParameterSchema is empty for enrichment/CRM action", prefix))
		}
		return errs
	}

	var outputs []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &outputs); err != nil {
		errs = append(errs, fmt.Sprintf("%s: outputParameterSchema is not a valid JSON array: %v", prefix, err))
		return errs
	}

	if isEnrichmentOrCRM && len(outputs) == 0 {
		errs = append(errs, fmt.Sprintf("%s: outputParameterSchema must declare at least 1 output field", prefix))
		return errs
	}

	seenNames := make(map[string]bool, len(outputs))
	for i, param := range outputs {
		name := strings.TrimSpace(catalogStringField(param, "name"))
		if name == "" {
			errs = append(errs, fmt.Sprintf("%s: outputParameterSchema[%d] missing name", prefix, i))
		} else {
			if seenNames[name] {
				errs = append(errs, fmt.Sprintf("%s: duplicate output parameter name %q", prefix, name))
			}
			seenNames[name] = true
		}

		outputPath := strings.TrimSpace(catalogStringField(param, "outputPath"))
		if outputPath == "" {
			errs = append(errs, fmt.Sprintf("%s: outputParameterSchema[%d] (%s) has empty outputPath", prefix, i, name))
		} else if _, err := jp.ParseString(outputPath); err != nil {
			errs = append(errs, fmt.Sprintf("%s: outputParameterSchema[%d] (%s) has invalid outputPath JSONPath %q: %v", prefix, i, name, outputPath, err))
		}
	}
	return errs
}

func validateCatalogActionPolling(prefix, raw string) []string {
	var errs []string
	trimmed := unwrapDoubleEncodedJSON(raw)
	if trimmed == "" {
		return append(errs, fmt.Sprintf("%s: isAsync is true but pollingConfig is empty", prefix))
	}

	var pc catalogPollingConfig
	if err := json.Unmarshal([]byte(trimmed), &pc); err != nil {
		return append(errs, fmt.Sprintf("%s: pollingConfig is invalid JSON: %v", prefix, err))
	}
	if !pc.Enabled {
		errs = append(errs, fmt.Sprintf("%s: pollingConfig.enabled must be true", prefix))
	}
	if strings.TrimSpace(pc.IdPath) == "" {
		errs = append(errs, fmt.Sprintf("%s: pollingConfig.idPath is required", prefix))
	} else if _, err := jp.ParseString(pc.IdPath); err != nil {
		errs = append(errs, fmt.Sprintf("%s: pollingConfig.idPath invalid JSONPath %q: %v", prefix, pc.IdPath, err))
	}
	if strings.TrimSpace(pc.PollingUrl) == "" {
		errs = append(errs, fmt.Sprintf("%s: pollingConfig.pollingUrl is required", prefix))
	}
	if m := strings.ToUpper(strings.TrimSpace(pc.PollingMethod)); m != "" && !catalogValidHTTPMethods[m] {
		errs = append(errs, fmt.Sprintf("%s: pollingConfig.pollingMethod %q is invalid", prefix, pc.PollingMethod))
	}
	if pc.SuccessCondition == nil {
		errs = append(errs, fmt.Sprintf("%s: pollingConfig.successCondition is required", prefix))
	} else {
		if strings.TrimSpace(pc.SuccessCondition.StatusPath) == "" {
			errs = append(errs, fmt.Sprintf("%s: pollingConfig.successCondition.statusPath is required", prefix))
		} else if _, err := jp.ParseString(pc.SuccessCondition.StatusPath); err != nil {
			errs = append(errs, fmt.Sprintf("%s: pollingConfig.successCondition.statusPath invalid JSONPath %q: %v", prefix, pc.SuccessCondition.StatusPath, err))
		}
		if strings.TrimSpace(pc.SuccessCondition.SuccessValue) == "" {
			errs = append(errs, fmt.Sprintf("%s: pollingConfig.successCondition.successValue is required", prefix))
		}
	}
	if pc.FailureCondition != nil {
		if strings.TrimSpace(pc.FailureCondition.StatusPath) == "" {
			errs = append(errs, fmt.Sprintf("%s: pollingConfig.failureCondition.statusPath is required", prefix))
		} else if _, err := jp.ParseString(pc.FailureCondition.StatusPath); err != nil {
			errs = append(errs, fmt.Sprintf("%s: pollingConfig.failureCondition.statusPath invalid JSONPath %q: %v", prefix, pc.FailureCondition.StatusPath, err))
		}
		if len(pc.FailureCondition.FailureValues) == 0 {
			errs = append(errs, fmt.Sprintf("%s: pollingConfig.failureCondition.failureValues must not be empty", prefix))
		}
	}
	if strings.TrimSpace(pc.DataPath) != "" {
		if _, err := jp.ParseString(pc.DataPath); err != nil {
			errs = append(errs, fmt.Sprintf("%s: pollingConfig.dataPath invalid JSONPath %q: %v", prefix, pc.DataPath, err))
		}
	}
	return errs
}

func validateCatalogAIModel(model *catalogAIModel, activePackageByKey map[string]*catalogPackage, seenModelKeys map[string]string) []string {
	var errs []string
	prefix := fmt.Sprintf("aiModel %s (%s)", model.ID, model.ModelKey)

	provider := strings.ToLower(strings.TrimSpace(model.Provider))
	modelKey := strings.TrimSpace(model.ModelKey)

	if strings.TrimSpace(model.Name) == "" {
		errs = append(errs, fmt.Sprintf("%s: name is empty", prefix))
	}
	if provider == "" {
		errs = append(errs, fmt.Sprintf("%s: provider is empty", prefix))
	} else if !catalogValidAIProviders[provider] {
		errs = append(errs, fmt.Sprintf("%s: unsupported provider %q", prefix, model.Provider))
	}
	if modelKey == "" {
		errs = append(errs, fmt.Sprintf("%s: modelKey is empty", prefix))
	} else {
		if prevID, exists := seenModelKeys[modelKey]; exists {
			errs = append(errs, fmt.Sprintf("%s: duplicate active modelKey %q (already used by %s)", prefix, modelKey, prevID))
		}
		seenModelKeys[modelKey] = model.ID
	}
	if provider == "openrouter" {
		pkg, ok := activePackageByKey["openrouter"]
		if !ok || !pkg.IsActive {
			errs = append(errs, fmt.Sprintf("%s: provider openrouter requires active openrouter ActionPackage", prefix))
		}
	}
	return errs
}

func catalogStringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isValidCatalogHTTPURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	// Replace {{var}} and {var} placeholders before url.Parse so whitespace or braces inside path/query/subdomain don't fail parsing.
	sanitized := templatePlaceholderRe.ReplaceAllString(trimmed, "var")
	sanitized = singleBracePlaceholderRe.ReplaceAllString(sanitized, "var")
	u, err := url.Parse(sanitized)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "https" || scheme == "http") && strings.TrimSpace(u.Host) != ""
}

var singleBracePlaceholderRe = regexp.MustCompile(`\{[^{}]+\}`)

func hasActionCategory(cats []string, target string) bool {
	for _, c := range cats {
		if strings.EqualFold(strings.TrimSpace(c), target) {
			return true
		}
	}
	return false
}

func TestActionCatalogValidator_CatchesBrokenActionContracts(t *testing.T) {
	baseState := func() *catalogState {
		s := newCatalogState()
		s.AIModels["model-openrouter-1"] = &catalogAIModel{
			ID:       "model-openrouter-1",
			Name:     "GPT-4o Mini (via OpenRouter)",
			Provider: "openrouter",
			ModelKey: "openai/gpt-4o-mini",
			IsActive: true,
		}
		s.Packages["pkg-openrouter"] = &catalogPackage{
			ID:              "pkg-openrouter",
			PackageKey:      "openrouter",
			AuthConfigRaw:   `{"type":"api_key","fields":[{"name":"api_key","placement":"header"}]}`,
			TestConfigRaw:   `{"method":"GET","endpoint":"https://openrouter.ai/api/v1/auth/key","headers":{"Authorization":"Bearer {api_key}"}}`,
			IsActive:        true,
			IsSystemPackage: true,
		}
		s.Packages["pkg-api"] = &catalogPackage{
			ID:              "pkg-api",
			PackageKey:      "example-api-package",
			AuthConfigRaw:   `{"type":"api_key","fields":[{"name":"X-API-KEY","placement":"header"}]}`,
			TestConfigRaw:   `{"method":"GET","endpoint":"https://api.example.com/v1/me","headers":{"X-API-KEY":"{api_key}"}}`,
			IsActive:        true,
			IsSystemPackage: true,
		}
		s.Packages["pkg-inactive"] = &catalogPackage{
			ID:              "pkg-inactive",
			PackageKey:      "inactive-pkg",
			AuthConfigRaw:   `{"type":"api_key","fields":[{"name":"api_key","placement":"header"}]}`,
			TestConfigRaw:   `{"method":"GET","endpoint":"https://api.example.com/v1/me"}`,
			IsActive:        false,
			IsSystemPackage: true,
		}
		s.Packages["pkg-composio"] = &catalogPackage{
			ID:              "pkg-composio",
			PackageKey:      "salesforce-package",
			AuthConfigRaw:   `{"type":"composio","toolkit":"salesforce","authConfigIdEnv":"COMPOSIO_SALESFORCE_AUTH_CONFIG_ID"}`,
			TestConfigRaw:   `{"type":"composio","toolkit":"salesforce"}`,
			IsActive:        true,
			IsSystemPackage: true,
		}
		s.Packages["pkg-custom"] = &catalogPackage{
			ID:              "pkg-custom",
			PackageKey:      "CustomFunctionsPackage",
			AuthConfigRaw:   `{"type":"none"}`,
			TestConfigRaw:   `{}`,
			IsActive:        true,
			IsSystemPackage: false,
		}
		s.Packages["pkg-ghl"] = &catalogPackage{
			ID:              "pkg-ghl",
			PackageKey:      "GoHighLeve1Package",
			AuthConfigRaw:   `{"type":"oauth2","endpoints":{"auth":"https://marketplace.gohighlevel.com/oauth/chooselocation","token":"https://services.leadconnectorhq.com/oauth/token"}}`,
			TestConfigRaw:   `{}`,
			IsActive:        true,
			IsSystemPackage: true,
		}
		s.Actions["act-good"] = &catalogAction{
			ID:               "act-good",
			ActionKey:        "example-enrich",
			PackageID:        "pkg-api",
			Type:             "api",
			Categories:       []string{"enrichment"},
			IsActive:         true,
			IsPublic:         true,
			ActionConfigRaw:  `{"url":"https://api.example.com/v1/enrich/{{domain}}?cursor={{cursor}}&page={{page}}&offset={{offset}}","method":"POST","headers":{"X-API-KEY":"{{api_key}}","X-Field":"{{X-API-KEY}}","Authorization":"Bearer {{access_token}}"},"queryParams":{"mode":"{{mode}}"},"pathParams":{"domain":"{{domain}}"},"body":{"email":"{{email}}"}}`,
			InputSchemaRaw:   `[{"name":"domain","type":"string","optional":false},{"name":"mode","type":"string","optional":true},{"name":"email","type":"string","optional":true}]`,
			InputProperties:  map[string]bool{"domain": true, "mode": true, "email": true},
			OutputSchemaRaw:  `[{"name":"full_name","type":"string","outputPath":"$.data.full_name"}]`,
			PricingConfigRaw: `{"credits":{"basic":1}}`,
		}
		return s
	}

	t.Run("valid catalog with api, composio, and custom_function actions passes", func(t *testing.T) {
		s := baseState()
		s.Actions["act-composio"] = &catalogAction{
			ID:              "act-composio",
			ActionKey:       "salesforce-soql-query",
			PackageID:       "pkg-composio",
			Type:            "api",
			Categories:      []string{"crm", "integration"},
			IsActive:        true,
			IsPublic:        true,
			ActionConfigRaw: `{"provider":"composio","executionMode":"composio_tool","toolkit":"salesforce","toolSlug":"SALESFORCE_RUN_SOQL_QUERY","arguments":{"query":"{{query}}"}}`,
			InputSchemaRaw:  `[{"name":"query","type":"string","optional":false}]`,
			InputProperties: map[string]bool{"query": true},
			OutputSchemaRaw: `[{"name":"records","type":"array","outputPath":"$.records"}]`,
		}
		s.Actions["act-custom"] = &catalogAction{
			ID:              "act-custom",
			ActionKey:       "custom-clean-domain",
			PackageID:       "pkg-custom",
			Type:            "custom_function",
			Categories:      []string{"tools"},
			IsActive:        true,
			IsPublic:        true,
			ActionConfigRaw: `{"url":"/api/v1/custom-functions/clean-domain","method":"POST","body":{"messy_url":"{{messy_url}}"}}`,
			InputSchemaRaw:  `[{"name":"messy_url","type":"text","optional":false}]`,
			InputProperties: map[string]bool{"messy_url": true},
			OutputSchemaRaw: `[{"name":"clean_domain","type":"text","outputPath":"$.clean_domain"}]`,
		}
		s.Actions["act-ghl"] = &catalogAction{
			ID:              "act-ghl",
			ActionKey:       "ghl-get-contacts",
			PackageID:       "pkg-ghl",
			Type:            "api",
			Categories:      []string{"crm"},
			IsActive:        true,
			IsPublic:        true,
			ActionConfigRaw: `{"url":"https://services.leadconnectorhq.com/contacts/?locationId={{locationId}}","method":"GET","headers":{"Authorization":"Bearer {{access_token}}"}}`,
			InputSchemaRaw:  `[]`,
			InputProperties: map[string]bool{},
			OutputSchemaRaw: `[{"name":"contacts","type":"array","outputPath":"$.contacts"}]`,
		}

		errs := validateEffectiveActionCatalog(s)
		require.Empty(t, errs)
	})

	t.Run("inactive actions and packages are skipped", func(t *testing.T) {
		s := baseState()
		s.Actions["act-inactive"] = &catalogAction{
			ID:              "act-inactive",
			ActionKey:       "broken-inactive-action",
			PackageID:       "missing-pkg",
			Type:            "api",
			IsActive:        false,
			ActionConfigRaw: `{}`,
			OutputSchemaRaw: `[]`,
		}
		s.Packages["pkg-bad-inactive"] = &catalogPackage{
			ID:            "pkg-bad-inactive",
			PackageKey:    "bad-inactive-pkg",
			AuthConfigRaw: `{"type":"api_key"}`,
			TestConfigRaw: `{}`,
			IsActive:      false,
		}
		errs := validateEffectiveActionCatalog(s)
		require.Empty(t, errs)
	})

	cases := []struct {
		name    string
		mutate  func(s *catalogState)
		wantErr string
	}{
		{
			name: "active action pointing to missing ActionPackage",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].PackageID = "pkg-does-not-exist"
			},
			wantErr: "unknown packageId",
		},
		{
			name: "active action pointing to inactive ActionPackage",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].PackageID = "pkg-inactive"
			},
			wantErr: "inactive package",
		},
		{
			name: "actionConfig missing endpoint and url",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"method":"POST","body":{"domain":"{{domain}}"}}`
			},
			wantErr: "missing endpoint/url",
		},
		{
			name: "actionConfig missing method",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/enrich","body":{"domain":"{{domain}}"}}`
			},
			wantErr: "missing method",
		},
		{
			name: "composio tool action missing toolSlug",
			mutate: func(s *catalogState) {
				s.Actions["act-comp-bad"] = &catalogAction{
					ID:              "act-comp-bad",
					ActionKey:       "salesforce-bad-tool",
					PackageID:       "pkg-composio",
					Type:            "api",
					Categories:      []string{"crm"},
					IsActive:        true,
					IsPublic:        true,
					ActionConfigRaw: `{"provider":"composio","executionMode":"composio_tool","toolkit":"salesforce"}`,
					OutputSchemaRaw: `[{"name":"id","type":"string","outputPath":"$.id"}]`,
				}
			},
			wantErr: "toolSlug",
		},
		{
			name: "composio proxy action missing endpoint or method",
			mutate: func(s *catalogState) {
				s.Actions["act-comp-proxy-bad"] = &catalogAction{
					ID:              "act-comp-proxy-bad",
					ActionKey:       "salesforce-bad-proxy",
					PackageID:       "pkg-composio",
					Type:            "api",
					Categories:      []string{"crm"},
					IsActive:        true,
					IsPublic:        true,
					ActionConfigRaw: `{"provider":"composio","mode":"proxy","toolkit":"salesforce"}`,
					OutputSchemaRaw: `[{"name":"id","type":"string","outputPath":"$.id"}]`,
				}
			},
			wantErr: "missing endpoint/url",
		},
		{
			name: "CustomFunctionsPackage internal route with invalid actionConfig structure",
			mutate: func(s *catalogState) {
				s.Actions["act-custom-bad"] = &catalogAction{
					ID:              "act-custom-bad",
					ActionKey:       "custom-bad-route",
					PackageID:       "pkg-custom",
					Type:            "custom_function",
					Categories:      []string{"tools"},
					IsActive:        true,
					IsPublic:        true,
					ActionConfigRaw: `{"method":"POST"}`,
					OutputSchemaRaw: `[{"name":"out","type":"string","outputPath":"$.out"}]`,
				}
			},
			wantErr: "missing endpoint/url",
		},
		{
			name: "undeclared placeholder in actionConfig endpoint",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"endpoint":"https://api.example.com/v1/enrich/{{ghost_endpoint}}","method":"GET"}`
			},
			wantErr: "{{ghost_endpoint}}",
		},
		{
			name: "undeclared placeholder in actionConfig headers",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/enrich","method":"GET","headers":{"X-Custom":"{{ghost_header}}"}}`
			},
			wantErr: "{{ghost_header}}",
		},
		{
			name: "undeclared placeholder in actionConfig queryParams",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/enrich","method":"GET","queryParams":{"q":"{{ghost_query}}"}}`
			},
			wantErr: "{{ghost_query}}",
		},
		{
			name: "undeclared placeholder in actionConfig pathParams",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/enrich/{id}","method":"GET","pathParams":{"id":"{{ghost_path}}"}}`
			},
			wantErr: "{{ghost_path}}",
		},
		{
			name: "undeclared placeholder in actionConfig body",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/enrich","method":"POST","body":{"nested":{"value":"{{ghost_body}}"}}}`
			},
			wantErr: "{{ghost_body}}",
		},
		{
			name: "outputParameterSchema entry with empty outputPath",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].OutputSchemaRaw = `[{"name":"full_name","type":"string","outputPath":"   "}]`
			},
			wantErr: "empty outputPath",
		},
		{
			name: "outputParameterSchema entry with unparseable JSONPath",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].OutputSchemaRaw = `[{"name":"full_name","type":"string","outputPath":"$.items[unclosed"}]`
			},
			wantErr: "invalid outputPath JSONPath",
		},
		{
			name: "outputParameterSchema entry with duplicate output name",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].OutputSchemaRaw = `[{"name":"full_name","type":"string","outputPath":"$.a"},{"name":"full_name","type":"string","outputPath":"$.b"}]`
			},
			wantErr: `duplicate output parameter name "full_name"`,
		},
		{
			name: "actionConfig pagination.next_value_path with unparseable JSONPath",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/enrich","method":"GET","pagination":{"type":"cursor","next_value_path":"$.next[unclosed"}}`
			},
			wantErr: "next_value_path invalid JSONPath",
		},
		{
			name: "isAsync true with empty pollingConfig",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].IsAsync = true
				s.Actions["act-good"].PollingConfigRaw = ""
			},
			wantErr: "pollingConfig is empty",
		},
		{
			name: "isAsync true with invalid pollingConfig",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].IsAsync = true
				s.Actions["act-good"].PollingConfigRaw = `{"enabled":true,"idPath":"$.id"}`
			},
			wantErr: "pollingConfig",
		},
		{
			name: "active api_key ActionPackage missing testConfig.endpoint",
			mutate: func(s *catalogState) {
				s.Packages["pkg-api"].TestConfigRaw = `{"method":"GET"}`
			},
			wantErr: "testConfig.endpoint",
		},
		{
			name: "active bearer_token ActionPackage missing testConfig.method",
			mutate: func(s *catalogState) {
				s.Packages["pkg-api"].AuthConfigRaw = `{"type":"bearer_token","fields":[{"name":"Authorization","placement":"header"}]}`
				s.Packages["pkg-api"].TestConfigRaw = `{"endpoint":"https://api.example.com/v1/me"}`
			},
			wantErr: "testConfig.method",
		},
		{
			name: "active AIModel missing modelKey or unsupported provider",
			mutate: func(s *catalogState) {
				s.AIModels["model-bad"] = &catalogAIModel{
					ID:       "model-bad",
					Name:     "Bad Model",
					Provider: "unknown-provider",
					ModelKey: "",
					IsActive: true,
				}
			},
			wantErr: "modelKey",
		},
		{
			name: "active AIModel with empty name",
			mutate: func(s *catalogState) {
				s.AIModels["model-noname"] = &catalogAIModel{
					ID:       "model-noname",
					Name:     "   ",
					Provider: "openai",
					ModelKey: "gpt-4o",
					IsActive: true,
				}
			},
			wantErr: "name is empty",
		},
		{
			name: "duplicate active AIModel modelKey",
			mutate: func(s *catalogState) {
				s.AIModels["model-dup"] = &catalogAIModel{
					ID:       "model-dup",
					Name:     "Duplicate Model",
					Provider: "openrouter",
					ModelKey: "openai/gpt-4o-mini",
					IsActive: true,
				}
			},
			wantErr: "duplicate active modelKey",
		},
		{
			name: "openrouter AIModel without active openrouter package",
			mutate: func(s *catalogState) {
				s.Packages["pkg-openrouter"].IsActive = false
			},
			wantErr: "requires active openrouter ActionPackage",
		},
		{
			name: "locationId placeholder rejected on non-GoHighLevel package",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/contacts?locationId={{locationId}}","method":"GET"}`
			},
			wantErr: "{{locationId}}",
		},
		{
			name: "oauth2 ActionPackage missing endpoints",
			mutate: func(s *catalogState) {
				s.Packages["pkg-ghl"].AuthConfigRaw = `{"type":"oauth2","endpoints":{"auth":"https://auth.example.com"}}`
			},
			wantErr: "oauth2 authConfig.endpoints.token",
		},
		{
			name: "invalid HTTP method in actionConfig",
			mutate: func(s *catalogState) {
				s.Actions["act-good"].ActionConfigRaw = `{"url":"https://api.example.com/v1/enrich","method":"FETCH"}`
			},
			wantErr: "invalid method",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := baseState()
			tc.mutate(s)
			errs := validateEffectiveActionCatalog(s)
			require.NotEmpty(t, errs, "expected validation error containing %q", tc.wantErr)
			require.Contains(t, strings.Join(errs, "\n"), tc.wantErr)
		})
	}
}

func TestActionCatalog_EffectiveCatalogClean(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	activePackages := 0
	for _, pkg := range state.Packages {
		if pkg.IsActive {
			activePackages++
		}
	}
	activeActions := 0
	for _, act := range state.Actions {
		if act.IsActive {
			activeActions++
		}
	}
	activeModels := 0
	for _, m := range state.AIModels {
		if m.IsActive {
			activeModels++
		}
	}

	t.Logf("effective catalog counts: activePackages=%d activeActions=%d activeAIModels=%d", activePackages, activeActions, activeModels)
	require.GreaterOrEqual(t, activePackages, 20, "effective catalog must contain at least 20 active ActionPackages")
	require.GreaterOrEqual(t, activeActions, 150, "effective catalog must contain at least 150 active ActionRegistry entries")
	require.Greater(t, activeModels, 0, "effective catalog must contain active AIModel entries")

	errs := validateEffectiveActionCatalog(state)
	require.Empty(t, errs, "effective action/package/model catalog has contract errors:\n%s", strings.Join(errs, "\n"))
}

func TestActionCatalog_OutputPathsParseAndNonEmpty(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	ids := make([]string, 0, len(state.Actions))
	for id := range state.Actions {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	checked := 0
	checkedOutputs := 0
	for _, id := range ids {
		act := state.Actions[id]
		if !act.IsActive {
			continue
		}
		isEnrichmentOrCRM := false
		for _, cat := range act.Categories {
			c := strings.ToLower(strings.TrimSpace(cat))
			if c == "enrichment" || c == "crm" {
				isEnrichmentOrCRM = true
				break
			}
		}
		if !isEnrichmentOrCRM {
			continue
		}
		checked++

		trimmed := unwrapDoubleEncodedJSON(act.OutputSchemaRaw)
		require.NotEmpty(t, trimmed, "active enrichment/CRM action %s (%s) must declare non-empty outputParameterSchema", act.ActionKey, act.ID)

		var outputs []map[string]any
		require.NoError(t, json.Unmarshal([]byte(trimmed), &outputs), "action %s (%s) outputParameterSchema must be a JSON array", act.ActionKey, act.ID)
		require.NotEmpty(t, outputs, "active enrichment/CRM action %s (%s) must declare at least 1 outputParameterSchema field", act.ActionKey, act.ID)

		for i, param := range outputs {
			name, _ := param["name"].(string)
			require.NotEmpty(t, strings.TrimSpace(name), "action %s (%s) outputParameterSchema[%d] missing name", act.ActionKey, act.ID, i)

			outputPath, _ := param["outputPath"].(string)
			outputPath = strings.TrimSpace(outputPath)
			require.NotEmpty(t, outputPath, "action %s (%s) outputParameterSchema[%d] (%s) missing outputPath", act.ActionKey, act.ID, i, name)

			_, parseErr := jp.ParseString(outputPath)
			require.NoError(t, parseErr, "action %s (%s) outputParameterSchema[%d] (%s) invalid outputPath %q", act.ActionKey, act.ID, i, name, outputPath)
			checkedOutputs++
		}
	}

	t.Logf("verified enrichment/CRM actions=%d outputPaths=%d", checked, checkedOutputs)
	require.Greater(t, checked, 0, "expected active enrichment or CRM actions in effective catalog")
}

func TestActionCatalog_MigrationsAppliedAndIdempotent(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	pkgByKey := make(map[string]*catalogPackage, len(state.Packages))
	for _, pkg := range state.Packages {
		pkgByKey[pkg.PackageKey] = pkg
	}
	actByKey := make(map[string]*catalogAction, len(state.Actions))
	for _, act := range state.Actions {
		actByKey[act.ActionKey] = act
	}

	// Verify 0020 IntercomPackage normalization.
	intercom := pkgByKey["IntercomPackage"]
	require.NotNil(t, intercom)
	require.True(t, intercom.IsActive)
	var intercomAuth, intercomTest map[string]any
	require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(intercom.AuthConfigRaw)), &intercomAuth))
	require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(intercom.TestConfigRaw)), &intercomTest))
	require.Equal(t, "bearer_token", intercomAuth["type"])
	require.Equal(t, "https://api.intercom.io/me", intercomTest["endpoint"])
	require.Equal(t, "GET", intercomTest["method"])

	// Verify 0025 flattened salesforce-batch-upsert proxy actionConfig.
	sfUpsert := actByKey["salesforce-batch-upsert"]
	require.NotNil(t, sfUpsert)
	var sfCfg map[string]any
	require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(sfUpsert.ActionConfigRaw)), &sfCfg))
	require.Equal(t, "proxy", sfCfg["mode"])
	require.NotEmpty(t, sfCfg["endpoint"])
	require.NotEmpty(t, sfCfg["method"])
	_, hasNestedProxy := sfCfg["proxy"]
	require.False(t, hasNestedProxy, "0025 must lift nested proxy object to top-level keys")

	// Verify 0044 fixed all 8 JSONPath outputPath expressions across the 5 affected actions
	// and that each fixed path extracts values with github.com/ohler55/ojg/jp.
	expectedOutputs := map[string]map[string]struct {
		path    string
		payload any
		want    any
	}{
		"heyreach-add-leads-to-campaign": {
			"raw_response": {
				path:    "$",
				payload: map[string]any{"addedLeadsCount": float64(1)},
				want:    map[string]any{"addedLeadsCount": float64(1)},
			},
		},
		"zoho-create-account": {
			"approval_state": {
				path: "$..data[0].details['$approval_state']",
				payload: map[string]any{
					"data": []any{map[string]any{"details": map[string]any{"$approval_state": "approved"}}},
				},
				want: "approved",
			},
		},
		"zoho-search-contacts": {
			"is_duplicate_flag": {
				path: "$.data[*]['$is_duplicate']",
				payload: map[string]any{
					"data": []any{map[string]any{"$is_duplicate": false}},
				},
				want: false,
			},
		},
		"texau-get-web-meta-tags": {
			"other_msapplication_config": {
				path:    "$.data.other['msapplication-config']",
				payload: map[string]any{"data": map[string]any{"other": map[string]any{"msapplication-config": "/browserconfig.xml"}}},
				want:    "/browserconfig.xml",
			},
			"other_msapplication_tilecolor": {
				path:    "$.data.other['msapplication-tilecolor']",
				payload: map[string]any{"data": map[string]any{"other": map[string]any{"msapplication-tilecolor": "#ffffff"}}},
				want:    "#ffffff",
			},
			"other_theme_color": {
				path:    "$.data.other['theme-color']",
				payload: map[string]any{"data": map[string]any{"other": map[string]any{"theme-color": "#0a0a0a"}}},
				want:    "#0a0a0a",
			},
		},
		"texau-get-web-json-ld": {
			"item_context": {
				path:    "$.data.items[*]['@context']",
				payload: map[string]any{"data": map[string]any{"items": []any{map[string]any{"@context": "https://schema.org"}}}},
				want:    "https://schema.org",
			},
			"item_type": {
				path:    "$.data.items[*]['@type']",
				payload: map[string]any{"data": map[string]any{"items": []any{map[string]any{"@type": "Organization"}}}},
				want:    "Organization",
			},
		},
	}

	actionByKey := func(s *catalogState, key string) *catalogAction {
		for _, a := range s.Actions {
			if a.ActionKey == key {
				return a
			}
		}
		return nil
	}

	assertFixedPaths := func(s *catalogState) {
		for actionKey, checks := range expectedOutputs {
			act := actionByKey(s, actionKey)
			require.NotNil(t, act, "expected action %s in effective catalog", actionKey)
			var outputs []map[string]any
			require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(act.OutputSchemaRaw)), &outputs))
			byName := make(map[string]string, len(outputs))
			for _, out := range outputs {
				n, _ := out["name"].(string)
				p, _ := out["outputPath"].(string)
				byName[n] = p
			}
			for fieldName, tc := range checks {
				require.Equal(t, tc.path, byName[fieldName], "action %s output %s path mismatch", actionKey, fieldName)
				parsed, err := jp.ParseString(tc.path)
				require.NoError(t, err)
				got := parsed.Get(tc.payload)
				require.Len(t, got, 1, "action %s output %s path %q must match sample payload", actionKey, fieldName, tc.path)
				require.Equal(t, tc.want, got[0])
			}
		}

		// Verify pipedrive-create-deal and pipedrive-update-deal do not retain
		// an unresolved Authorization Bearer header (Pipedrive uses x-api-token)
		// and declare label_id as number so body.label_ids serializes integers.
		for _, actionKey := range []string{"pipedrive-create-deal", "pipedrive-update-deal"} {
			act := actionByKey(s, actionKey)
			require.NotNil(t, act, "expected action %s in effective catalog", actionKey)
			var cfg map[string]any
			require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(act.ActionConfigRaw)), &cfg))
			hdrs, _ := cfg["headers"].(map[string]any)
			_, hasAuth := hdrs["Authorization"]
			require.False(t, hasAuth, "action %s must not carry Authorization header", actionKey)
			require.Equal(t, "application/json", hdrs["Content-Type"])

			var params []map[string]any
			require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(act.InputSchemaRaw)), &params))
			var labelType any
			for _, p := range params {
				if p["name"] == "label_id" {
					labelType = p["type"]
					break
				}
			}
			require.Equal(t, "number", labelType, "action %s label_id must have type number", actionKey)
		}

		// Verify gohighlevel-search-contacts and gohighlevel-search-opportunities
		// do not send unresolved searchAfter: ["{{after}}"] in actionConfig.body.
		for _, actionKey := range []string{"gohighlevel-search-contacts", "gohighlevel-search-opportunities"} {
			act := actionByKey(s, actionKey)
			require.NotNil(t, act, "expected action %s in effective catalog", actionKey)
			var cfg map[string]any
			require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(act.ActionConfigRaw)), &cfg))
			body, _ := cfg["body"].(map[string]any)
			_, hasSearchAfter := body["searchAfter"]
			require.False(t, hasSearchAfter, "action %s body must not carry unresolved searchAfter placeholder", actionKey)
		}
	}

	assertFixedPaths(state)

	// Verify 0031's EXISTS update added "array_depth": 2 on google-sheets-append-rows and
	// google-sheets-update-range (which originate from 0020 without array_depth).
	assertInputParamField := func(s *catalogState, actionKey, paramName, field string, want any) {
		act := actionByKey(s, actionKey)
		require.NotNil(t, act, "expected action %s", actionKey)
		var params []map[string]any
		require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(act.InputSchemaRaw)), &params))
		var matched map[string]any
		for _, p := range params {
			if p["name"] == paramName {
				matched = p
				break
			}
		}
		require.NotNil(t, matched, "action %s missing input parameter %s", actionKey, paramName)
		if want == nil {
			_, exists := matched[field]
			require.False(t, exists, "action %s param %s should not have field %s", actionKey, paramName, field)
			return
		}
		require.Equal(t, want, matched[field], "action %s param %s.%s mismatch", actionKey, paramName, field)
	}

	assertInputParamField(state, "google-sheets-append-rows", "values", "array_depth", float64(2))
	assertInputParamField(state, "google-sheets-update-range", "values", "array_depth", float64(2))
	assertInputParamField(state, "lemlist-delete-or-unsubscribe-lead", "lead_id", "displayName", "Lead email (ID for Remove)")

	// Exercise 0031's FROM (VALUES ...) + EXISTS and standalone EXISTS updates from pre-0031
	// shapes (where transform / array_depth have not been applied yet) and verify idempotency.
	mutateInputParam := func(s *catalogState, actionKey, paramName string, fn func(p map[string]any)) {
		act := actionByKey(s, actionKey)
		require.NotNil(t, act, "expected action %s", actionKey)
		var params []map[string]any
		require.NoError(t, json.Unmarshal([]byte(unwrapDoubleEncodedJSON(act.InputSchemaRaw)), &params))
		for _, p := range params {
			if p["name"] == paramName {
				fn(p)
			}
		}
		b, err := json.Marshal(params)
		require.NoError(t, err)
		act.InputSchemaRaw = string(b)
		act.InputProperties, act.InputRequired, act.InputDirectFields = parseActionInputSchema(act.InputSchemaRaw)
	}

	pre0031 := loadEffectiveCatalog(t, repoRoot)
	mutateInputParam(pre0031, "texau-post-comments", "urn", func(p map[string]any) { delete(p, "transform") })
	mutateInputParam(pre0031, "texau-linkedin-company-employees-search", "company_linkedin_url", func(p map[string]any) { delete(p, "transform") })
	mutateInputParam(pre0031, "texau-web-tech-stack", "url", func(p map[string]any) { delete(p, "transform") })
	mutateInputParam(pre0031, "google-sheets-append-rows", "values", func(p map[string]any) { delete(p, "array_depth") })

	// Also reset one action from 0015 and two from 0030 so their EXISTS migrations run against pre-fix state.
	mutateInputParam(pre0031, "heyreach-add-leads-to-campaign", "campaign_id", func(p map[string]any) {
		if sc, ok := p["selectConfig"].(map[string]any); ok {
			sc["labelPath"] = "campaign_names"
			sc["valuePath"] = "campaign_ids"
		}
	})
	mutateInputParam(pre0031, "texau-profile-posts", "limit", func(p map[string]any) {
		p["pattern"] = "^(50|100|150)$"
		delete(p, "defaultValue")
	})
	mutateInputParam(pre0031, "custom-clean-domain", "messy_url", func(p map[string]any) {
		p["pattern"] = "^invalid-stale$"
	})

	m0015Path := filepath.Join(repoRoot, "db", "migrations", "0015_heyreach_choices_fix.sql")
	m0030Path := filepath.Join(repoRoot, "db", "migrations", "0030_template_qa_action_and_template_fixes.sql")
	m0031Path := filepath.Join(repoRoot, "db", "migrations", "0031_template_live_run_fixes.sql")
	require.NoError(t, pre0031.applySQLFile(m0015Path))
	require.NoError(t, pre0031.applySQLFile(m0030Path))
	require.NoError(t, pre0031.applySQLFile(m0031Path))

	postCommentsAct := actionByKey(pre0031, "texau-post-comments")
	liEmployeesAct := actionByKey(pre0031, "texau-linkedin-company-employees-search")
	webTechAct := actionByKey(pre0031, "texau-web-tech-stack")
	sheetsAppendAct := actionByKey(pre0031, "google-sheets-append-rows")
	require.NotNil(t, postCommentsAct)
	require.NotNil(t, liEmployeesAct)
	require.NotNil(t, webTechAct)
	require.NotNil(t, sheetsAppendAct)

	assertInputParamField(pre0031, "heyreach-add-leads-to-campaign", "campaign_id", "selectConfig", map[string]any{
		"actionId":  "019c1e19-32b0-7dc9-949a-95ee7807c1de",
		"labelPath": "campaign_name",
		"valuePath": "campaign_id",
	})
	assertInputParamField(pre0031, "texau-profile-posts", "limit", "pattern", `^[1-9]\d*$`)
	assertInputParamField(pre0031, "texau-profile-posts", "limit", "defaultValue", float64(50))
	assertInputParamField(pre0031, "custom-clean-domain", "messy_url", "pattern", nil)

	assertInputParamField(pre0031, "texau-post-comments", "urn", "transform", []any{
		map[string]any{"function": "REMOVEAFTER('?')"},
		map[string]any{"function": "REMOVEBEFORE('activity-')"},
		map[string]any{"function": "REPLACE_ALL('activity-','urn:li:activity:')"},
		map[string]any{"function": "REMOVEBEFORE('urn:li:')"},
		map[string]any{"function": "REMOVEAFTER('-')"},
		map[string]any{"function": "REMOVEAFTER('/')"},
	})
	assertInputParamField(pre0031, "texau-linkedin-company-employees-search", "company_linkedin_url", "transform", []any{
		map[string]any{"function": "CONCATRIGHT('|')"},
		map[string]any{"function": "REPLACE_ALL('/life|','')"},
		map[string]any{"function": "REPLACE_ALL('/|','')"},
		map[string]any{"function": "REPLACE_ALL('|','')"},
	})
	assertInputParamField(pre0031, "texau-web-tech-stack", "url", "transform", []any{
		map[string]any{"function": "REPLACE_ALL('https://','')"},
		map[string]any{"function": "REPLACE_ALL('http://','')"},
		map[string]any{"function": "CONCATLEFT('https://')"},
	})
	assertInputParamField(pre0031, "google-sheets-append-rows", "values", "array_depth", float64(2))
	require.Empty(t, validateEffectiveActionCatalog(pre0031))

	// Re-applying 0031 must be a complete no-op on both effective state and migrated rows.
	savedPostCommentsSchema := postCommentsAct.InputSchemaRaw
	savedLiEmployeesSchema := liEmployeesAct.InputSchemaRaw
	savedWebTechSchema := webTechAct.InputSchemaRaw
	savedSheetsSchema := sheetsAppendAct.InputSchemaRaw

	require.NoError(t, pre0031.applySQLFile(m0031Path))
	require.Equal(t, savedPostCommentsSchema, postCommentsAct.InputSchemaRaw)
	require.Equal(t, savedLiEmployeesSchema, liEmployeesAct.InputSchemaRaw)
	require.Equal(t, savedWebTechSchema, webTechAct.InputSchemaRaw)
	require.Equal(t, savedSheetsSchema, sheetsAppendAct.InputSchemaRaw)

	// Re-applying 0031 and 0047 on the full effective catalog must remain clean and idempotent.
	require.NoError(t, state.applySQLFile(m0031Path))
	assertInputParamField(state, "google-sheets-append-rows", "values", "array_depth", float64(2))
	assertInputParamField(state, "google-sheets-update-range", "values", "array_depth", float64(2))

	// Re-applying 0047_catalog_qa_fixes.sql must be completely idempotent.
	require.NoError(t, state.applySQLFile(filepath.Join(repoRoot, "db", "migrations", "0047_catalog_qa_fixes.sql")))
	assertFixedPaths(state)
	require.Empty(t, validateEffectiveActionCatalog(state))

	// Also verify EXISTS / NOT EXISTS semantics directly on array elements.
	whereEnv := map[string]any{
		"inputParameterSchema": []any{
			map[string]any{"name": "values", "type": "string"},
		},
	}
	require.True(t, evalCatalogWhere(`EXISTS (SELECT 1 FROM jsonb_array_elements("inputParameterSchema") e WHERE e->>'name' = 'values' AND NOT (e ? 'array_depth'))`, whereEnv))
	require.False(t, evalCatalogWhere(`NOT EXISTS (SELECT 1 FROM jsonb_array_elements("inputParameterSchema") e WHERE e->>'name' = 'values')`, whereEnv))
}

type effectiveSnapshotPackage struct {
	ID              string `json:"id"`
	PackageKey      string `json:"packageKey"`
	AuthConfig      any    `json:"authConfig"`
	TestConfig      any    `json:"testConfig"`
	IsActive        bool   `json:"isActive"`
	IsSystemPackage bool   `json:"isSystemPackage"`
}

type effectiveSnapshotAction struct {
	ID                     string   `json:"id"`
	ActionKey              string   `json:"actionKey"`
	PackageID              string   `json:"packageId"`
	PackageKey             string   `json:"packageKey"`
	Type                   string   `json:"type"`
	Categories             []string `json:"categories"`
	IsActive               bool     `json:"isActive"`
	IsPublic               bool     `json:"isPublic"`
	IsAsync                bool     `json:"isAsync"`
	OutputsMultipleResults bool     `json:"outputsMultipleResults"`
	ActionConfig           any      `json:"actionConfig"`
	InputParameterSchema   any      `json:"inputParameterSchema"`
	OutputParameterSchema  any      `json:"outputParameterSchema"`
	PollingConfig          any      `json:"pollingConfig"`
	PricingConfig          any      `json:"pricingConfig"`
}

type effectiveSnapshotAIModel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	ModelKey string `json:"modelKey"`
	IsActive bool   `json:"isActive"`
}

type effectiveSnapshotTemplate struct {
	ID           string `json:"id"`
	TemplateKey  string `json:"templateKey"`
	TemplateName string `json:"templateName"`
	Category     string `json:"category"`
	Nodes        any    `json:"nodes"`
	IsActive     bool   `json:"isActive"`
}

type effectiveCatalogSnapshot struct {
	Packages  []effectiveSnapshotPackage  `json:"packages"`
	Actions   []effectiveSnapshotAction   `json:"actions"`
	AIModels  []effectiveSnapshotAIModel  `json:"aiModels"`
	Templates []effectiveSnapshotTemplate `json:"templates"`
}

func parseSnapshotJSONField(t *testing.T, contextLabel, raw string) any {
	t.Helper()
	trimmed := unwrapDoubleEncodedJSON(raw)
	if trimmed == "" {
		return nil
	}
	var parsed any
	require.NoError(t, json.Unmarshal([]byte(trimmed), &parsed), "%s invalid JSON", contextLabel)
	return parsed
}

func buildEffectiveCatalogSnapshot(t *testing.T, state *catalogState) effectiveCatalogSnapshot {
	t.Helper()

	pkgIDs := make([]string, 0, len(state.Packages))
	for id, pkg := range state.Packages {
		if pkg.IsActive {
			pkgIDs = append(pkgIDs, id)
		}
	}
	sort.Slice(pkgIDs, func(i, j int) bool {
		a, b := state.Packages[pkgIDs[i]], state.Packages[pkgIDs[j]]
		if a.PackageKey != b.PackageKey {
			return a.PackageKey < b.PackageKey
		}
		return a.ID < b.ID
	})

	packages := make([]effectiveSnapshotPackage, 0, len(pkgIDs))
	for _, id := range pkgIDs {
		pkg := state.Packages[id]
		packages = append(packages, effectiveSnapshotPackage{
			ID:              pkg.ID,
			PackageKey:      pkg.PackageKey,
			AuthConfig:      parseSnapshotJSONField(t, fmt.Sprintf("package %s authConfig", pkg.PackageKey), pkg.AuthConfigRaw),
			TestConfig:      parseSnapshotJSONField(t, fmt.Sprintf("package %s testConfig", pkg.PackageKey), pkg.TestConfigRaw),
			IsActive:        pkg.IsActive,
			IsSystemPackage: pkg.IsSystemPackage,
		})
	}

	actIDs := make([]string, 0, len(state.Actions))
	for id, act := range state.Actions {
		if act.IsActive {
			actIDs = append(actIDs, id)
		}
	}
	sort.Slice(actIDs, func(i, j int) bool {
		a, b := state.Actions[actIDs[i]], state.Actions[actIDs[j]]
		if a.ActionKey != b.ActionKey {
			return a.ActionKey < b.ActionKey
		}
		return a.ID < b.ID
	})

	actions := make([]effectiveSnapshotAction, 0, len(actIDs))
	for _, id := range actIDs {
		act := state.Actions[id]
		pkgKey := ""
		if pkg := state.Packages[act.PackageID]; pkg != nil {
			pkgKey = pkg.PackageKey
		}
		cats := act.Categories
		if cats == nil {
			cats = []string{}
		}
		actions = append(actions, effectiveSnapshotAction{
			ID:                     act.ID,
			ActionKey:              act.ActionKey,
			PackageID:              act.PackageID,
			PackageKey:             pkgKey,
			Type:                   act.Type,
			Categories:             cats,
			IsActive:               act.IsActive,
			IsPublic:               act.IsPublic,
			IsAsync:                act.IsAsync,
			OutputsMultipleResults: act.OutputsMultipleResults,
			ActionConfig:           parseSnapshotJSONField(t, fmt.Sprintf("action %s actionConfig", act.ActionKey), act.ActionConfigRaw),
			InputParameterSchema:   parseSnapshotJSONField(t, fmt.Sprintf("action %s inputParameterSchema", act.ActionKey), act.InputSchemaRaw),
			OutputParameterSchema:  parseSnapshotJSONField(t, fmt.Sprintf("action %s outputParameterSchema", act.ActionKey), act.OutputSchemaRaw),
			PollingConfig:          parseSnapshotJSONField(t, fmt.Sprintf("action %s pollingConfig", act.ActionKey), act.PollingConfigRaw),
			PricingConfig:          parseSnapshotJSONField(t, fmt.Sprintf("action %s pricingConfig", act.ActionKey), act.PricingConfigRaw),
		})
	}

	modelIDs := make([]string, 0, len(state.AIModels))
	for id, m := range state.AIModels {
		if m.IsActive {
			modelIDs = append(modelIDs, id)
		}
	}
	sort.Slice(modelIDs, func(i, j int) bool {
		a, b := state.AIModels[modelIDs[i]], state.AIModels[modelIDs[j]]
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		if a.ModelKey != b.ModelKey {
			return a.ModelKey < b.ModelKey
		}
		return a.ID < b.ID
	})

	aiModels := make([]effectiveSnapshotAIModel, 0, len(modelIDs))
	for _, id := range modelIDs {
		m := state.AIModels[id]
		aiModels = append(aiModels, effectiveSnapshotAIModel{
			ID:       m.ID,
			Name:     m.Name,
			Provider: m.Provider,
			ModelKey: m.ModelKey,
			IsActive: m.IsActive,
		})
	}

	tmplIDs := make([]string, 0, len(state.Templates))
	for id, tmpl := range state.Templates {
		if tmpl.IsActive && !tmpl.IsDeleted {
			tmplIDs = append(tmplIDs, id)
		}
	}
	sort.Slice(tmplIDs, func(i, j int) bool {
		a, b := state.Templates[tmplIDs[i]], state.Templates[tmplIDs[j]]
		if a.TemplateKey != b.TemplateKey {
			return a.TemplateKey < b.TemplateKey
		}
		return a.ID < b.ID
	})

	templates := make([]effectiveSnapshotTemplate, 0, len(tmplIDs))
	for _, id := range tmplIDs {
		tmpl := state.Templates[id]
		templates = append(templates, effectiveSnapshotTemplate{
			ID:           tmpl.ID,
			TemplateKey:  tmpl.TemplateKey,
			TemplateName: tmpl.TemplateName,
			Category:     tmpl.Category,
			Nodes:        parseSnapshotJSONField(t, fmt.Sprintf("template %s nodes", tmpl.TemplateKey), tmpl.Nodes),
			IsActive:     tmpl.IsActive,
		})
	}

	return effectiveCatalogSnapshot{
		Packages:  packages,
		Actions:   actions,
		AIModels:  aiModels,
		Templates: templates,
	}
}

// TestActionCatalog_FreshInstallOrderMatchesUpgradeOrder mirrors scripts/db/migrate.sh
// on a blank DB (all db/migrations/*.sql first, then all db/seeds/*.sql including 0010)
// and proves active Packages, Actions, and AIModels converge identically to upgrade order.
func TestActionCatalog_FreshInstallOrderMatchesUpgradeOrder(t *testing.T) {
	repoRoot := findRepoRoot(t)

	migrations, err := filepath.Glob(filepath.Join(repoRoot, "db", "migrations", "00*.sql"))
	require.NoError(t, err)
	sort.Strings(migrations)
	require.NotEmpty(t, migrations)

	seeds, err := filepath.Glob(filepath.Join(repoRoot, "db", "seeds", "00*.sql"))
	require.NoError(t, err)
	sort.Strings(seeds)
	require.NotEmpty(t, seeds)

	postSeedFixes := filepath.Join(repoRoot, "db", "seeds", "0010_catalog_post_seed_fixes.sql")
	require.FileExists(t, postSeedFixes, "expected 0010_catalog_post_seed_fixes.sql to converge fresh installs")

	// Upgrade order: baseline seeds 0001..0009 -> all migrations -> post-seed convergence 0010.
	upgradeState := newCatalogState()
	for _, sf := range seeds {
		if filepath.Base(sf) >= "0010_" {
			continue
		}
		require.NoError(t, upgradeState.applySQLFile(sf))
	}
	for _, mf := range migrations {
		require.NoError(t, upgradeState.applySQLFile(mf))
	}
	for _, sf := range seeds {
		if filepath.Base(sf) >= "0010_" {
			require.NoError(t, upgradeState.applySQLFile(sf))
		}
	}

	// Fresh-install order (exact scripts/db/migrate.sh order): all migrations first, then all seeds.
	freshState := newCatalogState()
	for _, mf := range migrations {
		require.NoError(t, freshState.applySQLFile(mf))
	}
	for _, sf := range seeds {
		require.NoError(t, freshState.applySQLFile(sf))
	}

	require.Empty(t, validateEffectiveActionCatalog(freshState))

	upgradeSnap := buildEffectiveCatalogSnapshot(t, upgradeState)
	freshSnap := buildEffectiveCatalogSnapshot(t, freshState)

	require.Equal(t, upgradeSnap.Packages, freshSnap.Packages, "fresh-install packages diverged from upgrade catalog")
	require.Equal(t, upgradeSnap.AIModels, freshSnap.AIModels, "fresh-install AI models diverged from upgrade catalog")
	require.Equal(t, len(upgradeSnap.Actions), len(freshSnap.Actions), "fresh-install active action count diverged")

	freshActionsByKey := make(map[string]effectiveSnapshotAction, len(freshSnap.Actions))
	for _, act := range freshSnap.Actions {
		freshActionsByKey[act.ActionKey] = act
	}
	for _, want := range upgradeSnap.Actions {
		got, ok := freshActionsByKey[want.ActionKey]
		require.True(t, ok, "fresh-install catalog missing active action %s", want.ActionKey)
		require.Equal(t, want, got, "fresh-install action %s diverged from upgrade catalog", want.ActionKey)
	}

	// Re-applying 0010_catalog_post_seed_fixes.sql must remain completely idempotent.
	require.NoError(t, freshState.applySQLFile(postSeedFixes))
	require.Equal(t, freshSnap, buildEffectiveCatalogSnapshot(t, freshState))
}

// TestActionCatalog_ExportEffectiveSnapshot writes a clean JSON snapshot of all
// active packages, actions, and AI models when EXPORT_EFFECTIVE_CATALOG_JSON is set.
func TestActionCatalog_ExportEffectiveSnapshot(t *testing.T) {
	outPath := strings.TrimSpace(os.Getenv("EXPORT_EFFECTIVE_CATALOG_JSON"))
	if outPath == "" {
		return
	}

	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)
	snapshot := buildEffectiveCatalogSnapshot(t, state)

	payload, err := json.MarshalIndent(snapshot, "", "  ")
	require.NoError(t, err)
	payload = append(payload, '\n')

	require.NoError(t, os.MkdirAll(filepath.Dir(outPath), 0o755))
	require.NoError(t, os.WriteFile(outPath, payload, 0o644))
	t.Logf("exported effective catalog snapshot to %s (packages=%d actions=%d aiModels=%d)", outPath, len(snapshot.Packages), len(snapshot.Actions), len(snapshot.AIModels))
}
