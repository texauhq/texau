package bundlevalidator

import (
	"fmt"
	"slices"
	"strings"
)

const (
	// MaxBundleSizeBytes is the maximum allowed raw JSON payload size (5 MB).
	MaxBundleSizeBytes = 5 * 1024 * 1024
	// MaxBundlePackages is the maximum number of packages allowed in a single bundle.
	MaxBundlePackages = 50
	// MaxBundleActions is the maximum number of actions allowed in a single bundle.
	MaxBundleActions = 200
	// MaxBundleWaterfalls is the maximum number of waterfalls allowed in a single bundle.
	MaxBundleWaterfalls = 50
)

// ValidateBundle validates an IntegrationBundle including size/count caps,
// envelope format/version, duplicate keys, per-entity validation, cross-entity
// references (packages, actions, dynamic_select, waterfalls), and extracts
// deduplicated OutboundHosts.
func ValidateBundle(bundle *IntegrationBundle, rawSizeBytes int, opts Options) Result {
	res := NewResult()
	if bundle == nil {
		res.AddError("", "bundle_nil", "bundle must not be nil")
		return res
	}

	if rawSizeBytes > MaxBundleSizeBytes {
		res.AddError("", "bundle_too_large", fmt.Sprintf("bundle size %d bytes exceeds maximum of %d bytes (5 MB)", rawSizeBytes, MaxBundleSizeBytes))
	}

	if bundle.Format != BundleFormat {
		res.AddError("format", "invalid_bundle_format", fmt.Sprintf("format must be %q (got %q)", BundleFormat, bundle.Format))
	}
	if bundle.Version != BundleVersion {
		res.AddError("version", "invalid_bundle_version", fmt.Sprintf("version must be %d (got %d)", BundleVersion, bundle.Version))
	}

	validateBundleMetadata(&res, bundle.Metadata)

	if len(bundle.Packages) > MaxBundlePackages {
		res.AddError("packages", "too_many_packages", fmt.Sprintf("bundle contains %d packages, exceeding maximum of %d", len(bundle.Packages), MaxBundlePackages))
	}
	if len(bundle.Actions) > MaxBundleActions {
		res.AddError("actions", "too_many_actions", fmt.Sprintf("bundle contains %d actions, exceeding maximum of %d", len(bundle.Actions), MaxBundleActions))
	}
	if len(bundle.Waterfalls) > MaxBundleWaterfalls {
		res.AddError("waterfalls", "too_many_waterfalls", fmt.Sprintf("bundle contains %d waterfalls, exceeding maximum of %d", len(bundle.Waterfalls), MaxBundleWaterfalls))
	}

	// Build key indexes and detect duplicates within the bundle.
	pkgByKey := make(map[string]*PackageSpec, len(bundle.Packages))
	for i := range bundle.Packages {
		key := strings.TrimSpace(bundle.Packages[i].PackageKey)
		if key == "" {
			continue
		}
		if _, exists := pkgByKey[key]; exists {
			res.AddError(fmt.Sprintf("packages[%d].packageKey", i), "duplicate_package_key", fmt.Sprintf("duplicate packageKey %q in bundle", key))
			continue
		}
		pkgByKey[key] = &bundle.Packages[i]
	}

	actionByKey := make(map[string]*ActionSpec, len(bundle.Actions))
	for i := range bundle.Actions {
		key := strings.TrimSpace(bundle.Actions[i].ActionKey)
		if key == "" {
			continue
		}
		if _, exists := actionByKey[key]; exists {
			res.AddError(fmt.Sprintf("actions[%d].actionKey", i), "duplicate_action_key", fmt.Sprintf("duplicate actionKey %q in bundle", key))
			continue
		}
		actionByKey[key] = &bundle.Actions[i]
	}

	wfSeen := make(map[string]bool, len(bundle.Waterfalls))
	for i := range bundle.Waterfalls {
		key := strings.TrimSpace(bundle.Waterfalls[i].TemplateKey)
		if key == "" {
			continue
		}
		if wfSeen[key] {
			res.AddError(fmt.Sprintf("waterfalls[%d].templateKey", i), "duplicate_template_key", fmt.Sprintf("duplicate templateKey %q in bundle", key))
			continue
		}
		wfSeen[key] = true
	}

	// Validate packages.
	for i := range bundle.Packages {
		pkg := &bundle.Packages[i]
		pkgRes := ValidatePackage(pkg, opts)
		if opts.Lookup != nil && !opts.PreferLookupPackages {
			if existing, ok := opts.Lookup.PackageByKey(strings.TrimSpace(pkg.PackageKey)); ok && existing != nil {
				pkgRes.Add(ValidatePackageCredentialDestinations(existing, pkg)...)
			}
		}
		mergePrefixed(&res, fmt.Sprintf("packages[%d]", i), pkgRes)
	}

	// Validate actions and cross-entity references.
	for i := range bundle.Actions {
		act := &bundle.Actions[i]
		prefix := fmt.Sprintf("actions[%d]", i)

		var resolvedPkg *PackageSpec
		if pkgKey := strings.TrimSpace(act.PackageKey); pkgKey != "" {
			resolvedPkg = resolvePackageSpec(pkgKey, pkgByKey, opts.Lookup, opts.PreferLookupPackages)
			if resolvedPkg == nil {
				res.AddError(prefix+".packageKey", "unknown_package_key", fmt.Sprintf("packageKey %q is not defined in this bundle or lookup", pkgKey))
			}
		}

		pkgAllowedHosts := EffectivePackageAllowedHosts(resolvedPkg)
		actionOpts := opts
		if resolvedPkg != nil && actionOpts.PackageAuthConfig == nil {
			actionOpts.PackageAuthConfig = resolvedPkg.AuthConfig
		}

		actRes := ValidateAction(act, pkgAllowedHosts, actionOpts)
		mergePrefixed(&res, prefix, actRes)

		validateDynamicSelectReferences(&res, prefix, act, actionByKey, opts.Lookup)
	}

	// Validate waterfalls.
	for i := range bundle.Waterfalls {
		wfRes := ValidateWaterfall(&bundle.Waterfalls[i], actionByKey, opts)
		mergePrefixed(&res, fmt.Sprintf("waterfalls[%d]", i), wfRes)
	}

	res.OutboundHosts = CollectOutboundHosts(bundle)
	return res
}

func validateBundleMetadata(res *Result, meta *BundleMetadata) {
	if meta == nil {
		return
	}
	if meta.Name != "" {
		res.Add(ValidateMetadataText("metadata.name", meta.Name)...)
		validateNoPromptInjection(res, "metadata.name", meta.Name)
	}
	if meta.Description != "" {
		res.Add(ValidateMetadataText("metadata.description", meta.Description)...)
		validateNoPromptInjection(res, "metadata.description", meta.Description)
	}
	if meta.Author != "" {
		res.Add(ValidateMetadataText("metadata.author", meta.Author)...)
	}
	if meta.Source != "" {
		res.Add(ValidateMetadataText("metadata.source", meta.Source)...)
	}
	for i, tag := range meta.Tags {
		path := fmt.Sprintf("metadata.tags[%d]", i)
		res.Add(ValidateMetadataText(path, tag)...)
	}
}

func resolvePackageSpec(key string, bundlePackages map[string]*PackageSpec, lookup Lookup, preferLookup bool) *PackageSpec {
	if preferLookup && lookup != nil {
		if pkg, ok := lookup.PackageByKey(key); ok && pkg != nil {
			return pkg
		}
	}
	if bundlePackages != nil {
		if pkg, ok := bundlePackages[key]; ok && pkg != nil {
			return pkg
		}
	}
	if !preferLookup && lookup != nil {
		if pkg, ok := lookup.PackageByKey(key); ok && pkg != nil {
			return pkg
		}
	}
	return nil
}

func explicitPackageAllowedHosts(pkg *PackageSpec) []string {
	if len(pkg.AllowedHosts) > 0 {
		return pkg.AllowedHosts
	}
	if hosts, _ := stringHostList(pkg.TestConfig["allowedHosts"]); len(hosts) > 0 {
		return hosts
	}
	hosts, _ := stringHostList(pkg.AuthConfig["allowedHosts"])
	return hosts
}

// EffectivePackageAllowedHosts resolves the configured allowlist or derives it from provider endpoints.
func EffectivePackageAllowedHosts(pkg *PackageSpec) []string {
	if pkg == nil {
		return nil
	}
	if hosts := explicitPackageAllowedHosts(pkg); len(hosts) > 0 {
		return hosts
	}
	if endpoint, ok := pkg.TestConfig["endpoint"].(string); ok && strings.TrimSpace(endpoint) != "" {
		if host, err := parseHTTPSHost(endpoint); err == nil && host != "" {
			return []string{host}
		}
	}
	if hosts := extractAuthEndpointHosts(pkg.AuthConfig); len(hosts) > 0 {
		return hosts
	}
	return nil
}

func extractAuthEndpointHosts(authConfig map[string]any) []string {
	if len(authConfig) == 0 {
		return nil
	}
	endpoints, ok := authConfig["endpoints"].(map[string]any)
	if !ok || len(endpoints) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	addURL := func(raw string) {
		if strings.TrimSpace(raw) == "" {
			return
		}
		if host, err := parseHTTPSHost(raw); err == nil && host != "" {
			seen[host] = struct{}{}
		}
	}
	if tokenURL, ok := endpoints["token"].(string); ok {
		addURL(tokenURL)
	}
	for k, v := range endpoints {
		if k == "token" {
			continue
		}
		if s, ok := v.(string); ok {
			addURL(s)
		}
	}
	if len(seen) == 0 {
		return nil
	}
	hosts := make([]string, 0, len(seen))
	for h := range seen {
		hosts = append(hosts, h)
	}
	slices.Sort(hosts)
	return hosts
}

func validateDynamicSelectReferences(
	res *Result,
	actionPrefix string,
	act *ActionSpec,
	bundleActions map[string]*ActionSpec,
	lookup Lookup,
) {
	for j, param := range act.InputParameterSchema {
		paramType, _ := param["type"].(string)
		if paramType != "dynamic_select" {
			continue
		}
		cfg, ok := param["selectConfig"].(map[string]any)
		if !ok || len(cfg) == 0 {
			continue
		}
		refKey, _ := cfg["actionKey"].(string)
		refKey = strings.TrimSpace(refKey)
		if refKey == "" {
			continue
		}

		refPath := fmt.Sprintf("%s.inputParameterSchema[%d].selectConfig.actionKey", actionPrefix, j)
		target := resolveActionSpec(refKey, bundleActions, lookup)
		if target == nil {
			res.AddError(refPath, "unknown_select_action_key", fmt.Sprintf("dynamic_select actionKey %q is not defined in this bundle or lookup", refKey))
			continue
		}
		if target.Type != "api" {
			res.AddError(refPath, "invalid_select_action_type", fmt.Sprintf("dynamic_select actionKey %q must reference an 'api' action (got %q)", refKey, target.Type))
		}
		if target.IsActive != nil && !*target.IsActive {
			res.AddError(refPath, "inactive_select_action", fmt.Sprintf("dynamic_select actionKey %q references an inactive action", refKey))
		}
		if target.IsPublic != nil && !*target.IsPublic {
			res.AddError(refPath, "non_public_select_action", fmt.Sprintf("dynamic_select actionKey %q references a non-public action", refKey))
		}
	}
}

// CollectOutboundHosts extracts a deduplicated, sorted list of all outbound
// hostnames declared across package allowlists, provider endpoints, action URLs
// and polling URLs in the bundle.
func CollectOutboundHosts(bundle *IntegrationBundle) []string {
	if bundle == nil {
		return nil
	}
	seen := make(map[string]struct{})
	addHost := func(h string) {
		if h != "" {
			seen[h] = struct{}{}
		}
	}

	for i := range bundle.Packages {
		pkg := &bundle.Packages[i]
		for _, raw := range EffectivePackageAllowedHosts(pkg) {
			if norm := normalizeAllowedHostEntry(raw); norm != "" {
				addHost(norm)
			}
		}
		for _, endpoint := range packageCredentialEndpoints(pkg) {
			if host, err := parseHTTPSHost(endpoint); err == nil {
				addHost(host)
			}
		}
	}

	for i := range bundle.Actions {
		act := &bundle.Actions[i]
		if rawURL, ok := act.ActionConfig["url"].(string); ok && strings.TrimSpace(rawURL) != "" {
			if host := extractSafeActionURLHost(rawURL); host != "" {
				addHost(host)
			}
		}
		nestedPolling, _ := act.ActionConfig["pollingConfig"].(map[string]any)
		for _, cfg := range []map[string]any{act.PollingConfig, nestedPolling} {
			if endpoint, ok := cfg["pollingUrl"].(string); ok {
				if host, err := parseHTTPSHost(endpoint); err == nil {
					addHost(host)
				}
			}
		}
	}

	if len(seen) == 0 {
		return nil
	}
	hosts := make([]string, 0, len(seen))
	for h := range seen {
		hosts = append(hosts, h)
	}
	slices.Sort(hosts)
	return hosts
}

func normalizeAllowedHostEntry(raw string) string {
	entry := strings.TrimSpace(raw)
	if entry == "" || entry == "*" || strings.ContainsAny(entry, "/:?#@ \t\r\n") {
		return ""
	}
	if strings.HasPrefix(entry, "*.") {
		normBase, err := normalizeDomain(entry[2:])
		if err != nil || normBase == "" {
			return ""
		}
		return "*." + normBase
	}
	norm, err := normalizeDomain(entry)
	if err != nil {
		return ""
	}
	return norm
}

func extractSafeActionURLHost(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(strings.ToLower(trimmed), "https://") {
		return ""
	}
	rest := trimmed[len("https://"):]
	authority := rest
	if idx := strings.IndexAny(rest, "/?#"); idx >= 0 {
		authority = rest[:idx]
	}
	if strings.Contains(authority, "@") || strings.Contains(authority, "{{") || strings.Contains(authority, "${") {
		return ""
	}
	host, err := parseHTTPSHost("https://" + authority)
	if err != nil {
		return ""
	}
	return host
}

func mergePrefixed(dst *Result, prefix string, src Result) {
	for _, d := range src.Errors {
		d.Path = joinPath(prefix, d.Path)
		dst.Add(d)
	}
	for _, d := range src.Warnings {
		d.Path = joinPath(prefix, d.Path)
		dst.Add(d)
	}
}

func joinPath(prefix, path string) string {
	if prefix == "" {
		return path
	}
	if path == "" {
		return prefix
	}
	if strings.HasPrefix(path, "[") {
		return prefix + path
	}
	return prefix + "." + path
}
