package bundlevalidator

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type stubLookup struct {
	packages map[string]*PackageSpec
	actions  map[string]*ActionSpec
}

func (s *stubLookup) PackageByKey(key string) (*PackageSpec, bool) {
	if s == nil {
		return nil, false
	}
	p, ok := s.packages[key]
	return p, ok
}

func (s *stubLookup) ActionByKey(key string) (*ActionSpec, bool) {
	if s == nil {
		return nil, false
	}
	a, ok := s.actions[key]
	return a, ok
}

func boolPtr(b bool) *bool { return &b }

func makeTestPackage(key, host string) PackageSpec {
	return PackageSpec{
		PackageKey:   key,
		DisplayName:  "Provider " + key,
		Description:  "Enrichment provider " + key,
		AllowedHosts: []string{host},
		AuthConfig: map[string]any{
			"type": "api_key",
			"fields": []any{
				map[string]any{"name": "X-API-Key", "placement": "header"},
			},
		},
		TestConfig: map[string]any{
			"endpoint": "https://" + host + "/v1/ping",
			"method":   "GET",
			"headers": map[string]any{
				"X-API-Key": "{{api_key}}",
			},
		},
	}
}

func makeTestAction(actionKey, pkgKey, host, outputField string) ActionSpec {
	return ActionSpec{
		ActionKey:   actionKey,
		DisplayName: "Action " + actionKey,
		Description: "Finds data using " + actionKey,
		PackageKey:  pkgKey,
		Type:        "api",
		Version:     1,
		Categories:  []string{"enrichment"},
		DataSemanticType: []string{
			"email",
		},
		InputParameterSchema: []map[string]any{
			{
				"name":             "domain",
				"displayName":      "Company Domain",
				"type":             "string",
				"required":         true,
				"dataSemanticType": "companyDomain",
			},
		},
		OutputParameterSchema: []map[string]any{
			{
				"name":             outputField,
				"displayName":      "Work Email",
				"type":             "string",
				"outputPath":       "$.data." + outputField,
				"dataSemanticType": "email",
				"valueMustExist":   true,
			},
		},
		ActionConfig: map[string]any{
			"url":    "https://" + host + "/v1/enrich",
			"method": "POST",
			"headers": map[string]any{
				"X-API-Key": "{{api_key}}",
			},
			"body": map[string]any{
				"domain": "{{domain}}",
			},
		},
	}
}

func makeValidWaterfall() *WaterfallSpec {
	return &WaterfallSpec{
		TemplateKey:        "work-email-waterfall",
		TemplateName:       "Work Email Waterfall",
		Description:        "Finds verified work emails across multiple enrichment providers.",
		Category:           "enrichment",
		Version:            1,
		StopOnFirstSuccess: boolPtr(true),
		ActionSequence:     []string{"acme-find-email", "beta-find-email"},
		ActionOutputFields: map[string]any{
			"acme-find-email": "email",
			"beta-find-email": "work_email",
		},
		RunSettings: map[string]any{
			"auto_update":   false,
			"run_condition": "{{work_email}} IS NOT NULL AND {{score}} >= 80",
		},
		ValidationConfig: map[string]any{
			"enabled":      true,
			"provider_key": "zerobounce",
		},
	}
}

func TestValidateWaterfall_ValidAndErrors(t *testing.T) {
	act1 := makeTestAction("acme-find-email", "acme", "api.acme.example.com", "email")
	act2 := makeTestAction("beta-find-email", "beta", "api.beta.example.com", "work_email")
	bundleActions := map[string]*ActionSpec{
		act1.ActionKey: &act1,
		act2.ActionKey: &act2,
	}

	t.Run("valid_two_provider_waterfall_passes", func(t *testing.T) {
		wf := makeValidWaterfall()
		res := ValidateWaterfall(wf, bundleActions, Options{})
		if !res.Valid {
			t.Fatalf("expected Valid == true, got errors: %+v", res.Errors)
		}
		if len(res.Warnings) != 0 {
			t.Fatalf("expected 0 warnings, got: %+v", res.Warnings)
		}
	})

	t.Run("single_action_waterfall_emits_warning", func(t *testing.T) {
		wf := makeValidWaterfall()
		wf.ActionSequence = []string{"acme-find-email"}
		wf.ActionOutputFields = map[string]any{"acme-find-email": "email"}
		res := ValidateWaterfall(wf, bundleActions, Options{})
		if !res.Valid {
			t.Fatalf("expected Valid == true for 1-action waterfall, got errors: %+v", res.Errors)
		}
		if !hasCode(res.Warnings, "single_action_waterfall") {
			t.Fatalf("expected warning single_action_waterfall, got: %+v", res.Warnings)
		}
	})

	t.Run("duplicate_action_in_sequence_fails", func(t *testing.T) {
		wf := makeValidWaterfall()
		wf.ActionSequence = []string{"acme-find-email", "acme-find-email"}
		res := ValidateWaterfall(wf, bundleActions, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false for duplicate actionKey in actionSequence")
		}
		if !hasCode(res.Errors, "duplicate_action_in_sequence") {
			t.Fatalf("expected error duplicate_action_in_sequence, got: %+v", res.Errors)
		}
	})

	t.Run("more_than_15_actions_fails", func(t *testing.T) {
		wf := makeValidWaterfall()
		actions := make(map[string]*ActionSpec, 16)
		seq := make([]string, 0, 16)
		outFields := make(map[string]any, 16)
		for i := 0; i < 16; i++ {
			k := fmt.Sprintf("provider-action-%d", i)
			a := makeTestAction(k, "acme", "api.acme.example.com", "email")
			actions[k] = &a
			seq = append(seq, k)
			outFields[k] = "email"
		}
		wf.ActionSequence = seq
		wf.ActionOutputFields = outFields

		res := ValidateWaterfall(wf, actions, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false for >15 actions in actionSequence")
		}
		if !hasCode(res.Errors, "action_sequence_too_long") {
			t.Fatalf("expected error action_sequence_too_long, got: %+v", res.Errors)
		}
	})

	t.Run("actionOutputFields_non_existent_output_field_fails", func(t *testing.T) {
		wf := makeValidWaterfall()
		wf.ActionOutputFields["acme-find-email"] = "non_existent_field"
		res := ValidateWaterfall(wf, bundleActions, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false for non-existent output field")
		}
		if !hasCode(res.Errors, "unknown_action_output_field") {
			t.Fatalf("expected error unknown_action_output_field, got: %+v", res.Errors)
		}
	})

	t.Run("missing_actionOutputFields_entry_fails", func(t *testing.T) {
		wf := makeValidWaterfall()
		delete(wf.ActionOutputFields, "beta-find-email")
		res := ValidateWaterfall(wf, bundleActions, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false when actionOutputFields misses an actionSequence entry")
		}
		if !hasCode(res.Errors, "missing_action_output_field") {
			t.Fatalf("expected error missing_action_output_field, got: %+v", res.Errors)
		}
	})

	t.Run("unsafe_run_condition_fails", func(t *testing.T) {
		unsafeConditions := []string{
			"{{email}} IS NOT NULL; DROP TABLE users;--",
			"SELECT * FROM users WHERE 1=1",
			`eval("process.exit(1)")`,
			"{{email}} == 'a' UNION SELECT password FROM secrets",
			"pg_sleep(10)",
		}
		for _, cond := range unsafeConditions {
			wf := makeValidWaterfall()
			wf.RunSettings = map[string]any{"run_condition": cond}
			res := ValidateWaterfall(wf, bundleActions, Options{})
			if res.Valid {
				t.Fatalf("expected Valid == false for unsafe run_condition %q", cond)
			}
			if !hasCode(res.Errors, "unsafe_run_condition") {
				t.Fatalf("expected error unsafe_run_condition for %q, got: %+v", cond, res.Errors)
			}
		}
	})

	t.Run("unsafe_condition_config_fails", func(t *testing.T) {
		wf := makeValidWaterfall()
		wf.ConditionConfig = map[string]any{
			"field":    "email",
			"operator": "EVAL_JS",
			"value":    "1+1",
		}
		res := ValidateWaterfall(wf, bundleActions, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false for unsafe conditionConfig operator")
		}
		if !hasCode(res.Errors, "unsafe_condition_config") {
			t.Fatalf("expected error unsafe_condition_config, got: %+v", res.Errors)
		}
	})

	t.Run("stopOnFirstSuccess_false_with_4_actions_emits_warning", func(t *testing.T) {
		actions := make(map[string]*ActionSpec, 4)
		seq := make([]string, 0, 4)
		outFields := make(map[string]any, 4)
		for i := 0; i < 4; i++ {
			k := fmt.Sprintf("provider-action-%d", i)
			a := makeTestAction(k, "acme", "api.acme.example.com", "email")
			actions[k] = &a
			seq = append(seq, k)
			outFields[k] = "email"
		}
		wf := makeValidWaterfall()
		wf.StopOnFirstSuccess = boolPtr(false)
		wf.ActionSequence = seq
		wf.ActionOutputFields = outFields

		res := ValidateWaterfall(wf, actions, Options{})
		if !res.Valid {
			t.Fatalf("expected Valid == true with warning only, got errors: %+v", res.Errors)
		}
		if !hasCode(res.Warnings, "stop_on_first_success_false_many_actions") {
			t.Fatalf("expected warning stop_on_first_success_false_many_actions, got: %+v", res.Warnings)
		}
	})

	t.Run("validationConfig_enabled_requires_provider_or_verifier", func(t *testing.T) {
		wf := makeValidWaterfall()
		wf.ValidationConfig = map[string]any{
			"enabled": true,
		}
		res := ValidateWaterfall(wf, bundleActions, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false when validationConfig.enabled is true without provider_key or verifier action")
		}
		if !hasCode(res.Errors, "missing_validation_provider") {
			t.Fatalf("expected error missing_validation_provider, got: %+v", res.Errors)
		}
	})

	t.Run("resolves_action_via_lookup", func(t *testing.T) {
		wf := makeValidWaterfall()
		lookup := &stubLookup{
			actions: map[string]*ActionSpec{
				act2.ActionKey: &act2,
			},
		}
		onlyAct1 := map[string]*ActionSpec{
			act1.ActionKey: &act1,
		}
		res := ValidateWaterfall(wf, onlyAct1, Options{Lookup: lookup})
		if !res.Valid {
			t.Fatalf("expected Valid == true when second action resolves via Lookup, got errors: %+v", res.Errors)
		}
	})
}

func TestValidateBundle_CrossRefsAndCaps(t *testing.T) {
	makeValidBundle := func() *IntegrationBundle {
		pkg1 := makeTestPackage("acme", "api.acme.example.com")
		pkg2 := makeTestPackage("beta", "api.beta.example.com")
		act1 := makeTestAction("acme-find-email", "acme", "api.acme.example.com", "email")
		act2 := makeTestAction("beta-find-email", "beta", "api.beta.example.com", "work_email")
		wf := *makeValidWaterfall()
		return &IntegrationBundle{
			Format:     BundleFormat,
			Version:    BundleVersion,
			Packages:   []PackageSpec{pkg1, pkg2},
			Actions:    []ActionSpec{act1, act2},
			Waterfalls: []WaterfallSpec{wf},
		}
	}

	t.Run("valid_bundle_passes_and_collects_deduplicated_outbound_hosts", func(t *testing.T) {
		b := makeValidBundle()
		res := ValidateBundle(b, 4096, Options{})
		if !res.Valid {
			t.Fatalf("expected Valid == true, got errors: %+v", res.Errors)
		}
		wantHosts := []string{"api.acme.example.com", "api.beta.example.com"}
		if !slices.Equal(res.OutboundHosts, wantHosts) {
			t.Fatalf("expected OutboundHosts %v, got %v", wantHosts, res.OutboundHosts)
		}
	})

	t.Run("action_referencing_package_via_lookup_passes", func(t *testing.T) {
		pkg := makeTestPackage("acme", "api.acme.example.com")
		act := makeTestAction("acme-find-email", "acme", "api.acme.example.com", "email")
		b := &IntegrationBundle{
			Format:  BundleFormat,
			Version: BundleVersion,
			Actions: []ActionSpec{act},
		}
		res := ValidateBundle(b, 1024, Options{
			Lookup: &stubLookup{
				packages: map[string]*PackageSpec{"acme": &pkg},
			},
		})
		if !res.Valid {
			t.Fatalf("expected Valid == true when packageKey resolves via Lookup, got errors: %+v", res.Errors)
		}
	})

	t.Run("unknown_package_key_fails", func(t *testing.T) {
		b := makeValidBundle()
		b.Actions[0].PackageKey = "nonexistent-pkg"
		res := ValidateBundle(b, 1024, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false for unknown packageKey")
		}
		if !hasCode(res.Errors, "unknown_package_key") {
			t.Fatalf("expected error unknown_package_key, got: %+v", res.Errors)
		}
	})

	t.Run("dynamic_select_resolution_checks", func(t *testing.T) {
		baseBundle := func(target ActionSpec) *IntegrationBundle {
			pkg := makeTestPackage("acme", "api.acme.example.com")
			consumer := makeTestAction("acme-create-lead", "acme", "api.acme.example.com", "email")
			consumer.InputParameterSchema = append(consumer.InputParameterSchema, map[string]any{
				"name":        "list_id",
				"displayName": "List",
				"type":        "dynamic_select",
				"selectConfig": map[string]any{
					"actionKey": target.ActionKey,
					"labelPath": "$.name",
					"valuePath": "$.id",
				},
			})
			return &IntegrationBundle{
				Format:   BundleFormat,
				Version:  BundleVersion,
				Packages: []PackageSpec{pkg},
				Actions:  []ActionSpec{target, consumer},
			}
		}

		// Valid public active API action passes
		validTarget := makeTestAction("acme-list-lists", "acme", "api.acme.example.com", "lists")
		validTarget.IsPublic = boolPtr(true)
		validTarget.IsActive = boolPtr(true)
		if res := ValidateBundle(baseBundle(validTarget), 1024, Options{}); !res.Valid {
			t.Fatalf("expected Valid == true for valid dynamic_select target, got errors: %+v", res.Errors)
		}

		// Non-API action fails
		nonAPITarget := makeTestAction("acme-list-lists", "acme", "api.acme.example.com", "lists")
		nonAPITarget.Type = "custom_function"
		resNonAPI := ValidateBundle(baseBundle(nonAPITarget), 1024, Options{AllowNonAPIActionTypes: true})
		if resNonAPI.Valid || !hasCode(resNonAPI.Errors, "invalid_select_action_type") {
			t.Fatalf("expected invalid_select_action_type for non-api dynamic_select target, got: %+v", resNonAPI.Errors)
		}

		// Inactive action fails
		inactiveTarget := makeTestAction("acme-list-lists", "acme", "api.acme.example.com", "lists")
		inactiveTarget.IsActive = boolPtr(false)
		resInactive := ValidateBundle(baseBundle(inactiveTarget), 1024, Options{})
		if resInactive.Valid || !hasCode(resInactive.Errors, "inactive_select_action") {
			t.Fatalf("expected inactive_select_action for inactive dynamic_select target, got: %+v", resInactive.Errors)
		}

		// Non-public action fails
		privateTarget := makeTestAction("acme-list-lists", "acme", "api.acme.example.com", "lists")
		privateTarget.IsPublic = boolPtr(false)
		resPrivate := ValidateBundle(baseBundle(privateTarget), 1024, Options{})
		if resPrivate.Valid || !hasCode(resPrivate.Errors, "non_public_select_action") {
			t.Fatalf("expected non_public_select_action for non-public dynamic_select target, got: %+v", resPrivate.Errors)
		}
	})

	t.Run("size_and_count_caps", func(t *testing.T) {
		b := makeValidBundle()
		resSize := ValidateBundle(b, 5*1024*1024+1, Options{})
		if resSize.Valid || !hasCode(resSize.Errors, "bundle_too_large") {
			t.Fatalf("expected bundle_too_large for >5MB bundle, got: %+v", resSize.Errors)
		}

		tooManyActions := &IntegrationBundle{
			Format:   BundleFormat,
			Version:  BundleVersion,
			Packages: []PackageSpec{makeTestPackage("acme", "api.acme.example.com")},
			Actions:  make([]ActionSpec, 201),
		}
		for i := range tooManyActions.Actions {
			tooManyActions.Actions[i] = makeTestAction(fmt.Sprintf("acme-act-%d", i), "acme", "api.acme.example.com", "email")
		}
		resActions := ValidateBundle(tooManyActions, 1024, Options{})
		if resActions.Valid || !hasCode(resActions.Errors, "too_many_actions") {
			t.Fatalf("expected too_many_actions for >200 actions, got: %+v", resActions.Errors)
		}
	})

	t.Run("duplicate_keys_fail", func(t *testing.T) {
		b := makeValidBundle()
		b.Packages = append(b.Packages, makeTestPackage("acme", "api.acme.example.com"))
		b.Actions = append(b.Actions, makeTestAction("acme-find-email", "acme", "api.acme.example.com", "email"))
		b.Waterfalls = append(b.Waterfalls, *makeValidWaterfall())

		res := ValidateBundle(b, 1024, Options{})
		if res.Valid {
			t.Fatalf("expected Valid == false for duplicate keys")
		}
		for _, code := range []string{"duplicate_package_key", "duplicate_action_key", "duplicate_template_key"} {
			if !hasCode(res.Errors, code) {
				t.Fatalf("expected error code %q, got: %+v", code, res.Errors)
			}
		}
	})
}

func TestGenerateJSONSchema_AllKinds(t *testing.T) {
	kinds := []string{"bundle", "package", "action", "waterfall"}
	for _, kind := range kinds {
		t.Run("kind_"+kind, func(t *testing.T) {
			raw, err := GenerateJSONSchema(kind)
			if err != nil {
				t.Fatalf("GenerateJSONSchema(%q) returned unexpected error: %v", kind, err)
			}
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("GenerateJSONSchema(%q) returned invalid JSON: %v", kind, err)
			}
			if schemaURI, _ := doc["$schema"].(string); schemaURI == "" {
				t.Fatalf("expected $schema URI in %q schema", kind)
			}
			if typ, _ := doc["type"].(string); typ != "object" {
				t.Fatalf("expected top-level type 'object' in %q schema, got %q", kind, typ)
			}
			if _, ok := doc["properties"].(map[string]any); !ok {
				t.Fatalf("expected properties object in %q schema", kind)
			}

			rawStr := string(raw)
			switch kind {
			case "package":
				for _, auth := range ValidAuthTypes {
					if !strings.Contains(rawStr, `"`+auth+`"`) {
						t.Fatalf("expected package schema to include auth type %q", auth)
					}
				}
				for _, m := range ValidHTTPMethods {
					if !strings.Contains(rawStr, `"`+m+`"`) {
						t.Fatalf("expected package schema to include HTTP method %q", m)
					}
				}
			case "action", "bundle":
				for _, cat := range ValidActionCategories {
					if !strings.Contains(rawStr, `"`+cat+`"`) {
						t.Fatalf("expected %s schema to include category %q", kind, cat)
					}
				}
				for _, sem := range ValidDataSemanticTypes {
					if !strings.Contains(rawStr, `"`+sem+`"`) {
						t.Fatalf("expected %s schema to include semantic type %q", kind, sem)
					}
				}
				for _, m := range ValidHTTPMethods {
					if !strings.Contains(rawStr, `"`+m+`"`) {
						t.Fatalf("expected %s schema to include HTTP method %q", kind, m)
					}
				}
			}
		})
	}

	t.Run("rejects_unknown_kind", func(t *testing.T) {
		for _, bad := range []string{"", "unknown", "integration"} {
			if _, err := GenerateJSONSchema(bad); err == nil {
				t.Fatalf("expected error for unknown schema kind %q", bad)
			}
		}
	})
}
