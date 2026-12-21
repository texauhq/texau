package engines

import "strings"

var crmProviderKeys = map[string]bool{
	"hubspot":    true,
	"salesforce": true,
	"pipedrive":  true,
	"attio":      true,
	"zoho":       true,
}

var canonicalCRMPackageKeys = map[string]string{
	"hubspotpackage":     "hubspot",
	"pipedrivepackage":   "pipedrive",
	"attio-package":      "attio",
	"zoho-crm-package":   "zoho",
	"salesforce-package": "salesforce",
}

// CanonicalCRMProviderKey normalizes a provider or ActionPackage key to its canonical CRM name.
func CanonicalCRMProviderKey(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if mapped, ok := canonicalCRMPackageKeys[p]; ok {
		return mapped
	}
	return p
}

// IsCRMLookupAction returns true when actionID represents a read/search/lookup operation.
func IsCRMLookupAction(actionID string) bool {
	lower := strings.ToLower(strings.TrimSpace(actionID))
	if lower == "" {
		return false
	}
	for _, writeVerb := range []string{"create", "update", "delete", "upsert", "send", "add", "remove", "patch", "post"} {
		if strings.Contains(lower, writeVerb) {
			return false
		}
	}
	for _, readVerb := range []string{"search", "lookup", "find", "get", "list", "query", "fetch"} {
		if strings.Contains(lower, readVerb) {
			return true
		}
	}
	return false
}

// NormalizeCRMZeroMatchEnvelope ensures CRM search/lookup responses never return raw nil or null arrays.
func NormalizeCRMZeroMatchEnvelope(provider, actionID string, respData any) any {
	p := CanonicalCRMProviderKey(provider)
	lowerAction := strings.ToLower(actionID)
	if !crmProviderKeys[p] &&
		!strings.Contains(lowerAction, "hubspot") &&
		!strings.Contains(lowerAction, "salesforce") &&
		!strings.Contains(lowerAction, "attio") &&
		!strings.Contains(lowerAction, "pipedrive") &&
		!strings.Contains(lowerAction, "zoho") {
		return respData
	}
	if !IsCRMLookupAction(actionID) {
		return respData
	}
	if respData == nil {
		return map[string]interface{}{
			"results":         []interface{}{},
			"records":         []interface{}{},
			"total":           0,
			"foundAtLeastOne": false,
			"matched":         false,
		}
	}
	m, ok := respData.(map[string]interface{})
	if !ok {
		return respData
	}
	allEmpty := true
	hasList := false
	for _, key := range []string{"results", "records", "items", "data"} {
		if v, exists := m[key]; exists {
			hasList = true
			if v == nil {
				m[key] = []interface{}{}
			} else if arr, isArr := v.([]interface{}); isArr && len(arr) > 0 {
				allEmpty = false
			} else if subMap, isSubMap := v.(map[string]interface{}); isSubMap && key == "data" {
				if subItems, hasSubItems := subMap["items"]; hasSubItems {
					if subItems == nil {
						subMap["items"] = []interface{}{}
					} else if subArr, isSubArr := subItems.([]interface{}); isSubArr && len(subArr) > 0 {
						allEmpty = false
					} else if _, isSubArr := subItems.([]interface{}); !isSubArr {
						allEmpty = false
					}
				} else {
					allEmpty = false
				}
			} else if _, isArr := v.([]interface{}); !isArr {
				allEmpty = false
			}
		}
	}
	if hasList && allEmpty {
		if _, exists := m["foundAtLeastOne"]; !exists {
			m["foundAtLeastOne"] = false
		}
		if _, exists := m["matched"]; !exists {
			m["matched"] = false
		}
	}
	return m
}
