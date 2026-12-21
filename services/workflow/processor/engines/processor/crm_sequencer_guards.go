package processor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
)

const sfQuotaBreakerCooldown = 15 * time.Minute

var sfQuotaBreakerMem sync.Map // map[string]time.Time (workspaceID -> expiresAt)

// ErrSalesforceQuotaBreaker is returned when Salesforce daily API usage reaches >=90% of org limit.
var ErrSalesforceQuotaBreaker = errors.New("salesforce API quota breaker tripped (>=90% daily limit)")

var reUnresolvedTemplateVar = regexp.MustCompile(`\{\{[^{}]+\}\}`)

var sequencerProviders = map[string]bool{
	"instantly":       true,
	"smartlead":       true,
	"lemlist":         true,
	"replyio":         true,
	"outreach":        true,
	"salesloft":       true,
	"apollo_sequence": true,
}

var crmProviders = map[string]bool{
	"hubspot":    true,
	"salesforce": true,
	"pipedrive":  true,
	"attio":      true,
	"zoho":       true,
}

var canonicalPackageKeys = map[string]string{
	"smartleadpackage":   "smartlead",
	"instantlypackage":   "instantly",
	"lemlist-package":    "lemlist",
	"reply-io-package":   "replyio",
	"replyio-package":    "replyio",
	"hubspotpackage":     "hubspot",
	"pipedrivepackage":   "pipedrive",
	"attio-package":      "attio",
	"zoho-crm-package":   "zoho",
	"salesforce-package": "salesforce",
}

func canonicalProviderKey(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if mapped, ok := canonicalPackageKeys[p]; ok {
		return mapped
	}
	return p
}

// GuardSequencerPayload rejects unresolved {{var}} placeholders and converts plain-text newlines
// to <br> in HTML email body fields for sequencer integrations.
func GuardSequencerPayload(provider string, body map[string]interface{}) error {
	if len(body) == 0 || !sequencerProviders[canonicalProviderKey(provider)] {
		return nil
	}
	return guardSequencerMap(body)
}

func guardSequencerMap(m map[string]interface{}) error {
	for k, v := range m {
		switch val := v.(type) {
		case string:
			if match := reUnresolvedTemplateVar.FindString(val); match != "" {
				return fmt.Errorf("unresolved template variable %s in sequencer field %q", match, k)
			}
			if isSequencerHTMLField(k) && strings.Contains(val, "\n") && !containsHTMLBlockTag(val) {
				normalized := strings.ReplaceAll(val, "\r\n", "\n")
				m[k] = strings.ReplaceAll(normalized, "\n", "<br>")
			}
		case map[string]interface{}:
			if err := guardSequencerMap(val); err != nil {
				return err
			}
		case []interface{}:
			for _, elem := range val {
				if sub, ok := elem.(map[string]interface{}); ok {
					if err := guardSequencerMap(sub); err != nil {
						return err
					}
				} else if s, ok := elem.(string); ok {
					if match := reUnresolvedTemplateVar.FindString(s); match != "" {
						return fmt.Errorf("unresolved template variable %s in sequencer field %q", match, k)
					}
				}
			}
		}
	}
	return nil
}

func isSequencerHTMLField(field string) bool {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "body", "html", "email_body", "message_html", "body_html":
		return true
	default:
		return false
	}
}

func containsHTMLBlockTag(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "<br") || strings.Contains(lower, "<p>") || strings.Contains(lower, "<p ") || strings.Contains(lower, "<div")
}

func isCRMLookupAction(actionID string) bool {
	return engines.IsCRMLookupAction(actionID)
}

// NormalizeCRMZeroMatchEnvelope ensures CRM search/lookup responses never return raw nil or null arrays.
func NormalizeCRMZeroMatchEnvelope(provider, actionID string, respData any) any {
	return engines.NormalizeCRMZeroMatchEnvelope(provider, actionID, respData)
}

var reSforceLimitInfo = regexp.MustCompile(`api-usage=(\d+)/(\d+)`)

// CheckSalesforceQuotaBreaker inspects Salesforce Sforce-Limit-Info headers and trips at >=90% usage.
func CheckSalesforceQuotaBreaker(headers http.Header, _ map[string]interface{}) error {
	if headers == nil {
		return nil
	}
	limitInfo := headers.Get("Sforce-Limit-Info")
	if limitInfo == "" {
		return nil
	}
	matches := reSforceLimitInfo.FindStringSubmatch(limitInfo)
	if len(matches) != 3 {
		return nil
	}
	used, err1 := strconv.ParseFloat(matches[1], 64)
	limit, err2 := strconv.ParseFloat(matches[2], 64)
	if err1 != nil || err2 != nil || limit <= 0 {
		return nil
	}
	if used/limit >= 0.90 {
		return fmt.Errorf("%w (used %.0f / %.0f)", ErrSalesforceQuotaBreaker, used, limit)
	}
	return nil
}

// TripSalesforceQuotaBreaker records a shared quota breaker trip for workspaceID.
func TripSalesforceQuotaBreaker(ctx context.Context, redisClient clients.RedisClient, workspaceID string, cooldown time.Duration) {
	if workspaceID == "" {
		return
	}
	if cooldown <= 0 {
		cooldown = sfQuotaBreakerCooldown
	}
	sfQuotaBreakerMem.Store(workspaceID, time.Now().Add(cooldown))
	if redisClient != nil {
		_ = redisClient.Set(ctx, "sf:quota_breaker:"+workspaceID, "1", cooldown)
	}
}

// CheckComposioSalesforceQuotaError checks whether a Composio Salesforce error or response
// indicates >=90% daily quota usage or REQUEST_LIMIT_EXCEEDED and trips the shared breaker.
func CheckComposioSalesforceQuotaError(ctx context.Context, redisClient clients.RedisClient, workspaceID string, err error, respData any) {
	if workspaceID == "" {
		return
	}
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "REQUEST_LIMIT_EXCEEDED") || strings.Contains(msg, "TotalRequests Limit exceeded") {
			TripSalesforceQuotaBreaker(ctx, redisClient, workspaceID, sfQuotaBreakerCooldown)
			return
		}
		if matches := reSforceLimitInfo.FindStringSubmatch(msg); len(matches) == 3 {
			used, e1 := strconv.ParseFloat(matches[1], 64)
			limit, e2 := strconv.ParseFloat(matches[2], 64)
			if e1 == nil && e2 == nil && limit > 0 && used/limit >= 0.90 {
				TripSalesforceQuotaBreaker(ctx, redisClient, workspaceID, sfQuotaBreakerCooldown)
				return
			}
		}
	}
	if m, ok := respData.(map[string]interface{}); ok {
		if h, ok := m["headers"].(map[string]interface{}); ok {
			if raw, ok := h["Sforce-Limit-Info"].(string); ok {
				hdr := http.Header{"Sforce-Limit-Info": []string{raw}}
				if CheckSalesforceQuotaBreaker(hdr, nil) != nil {
					TripSalesforceQuotaBreaker(ctx, redisClient, workspaceID, sfQuotaBreakerCooldown)
				}
			}
		}
	}
}

// IsSalesforceQuotaBreakerTripped checks whether the shared Salesforce quota breaker is active.
func IsSalesforceQuotaBreakerTripped(ctx context.Context, redisClient clients.RedisClient, workspaceID string) bool {
	if workspaceID == "" {
		return false
	}
	if exp, ok := sfQuotaBreakerMem.Load(workspaceID); ok {
		if t, isTime := exp.(time.Time); isTime && time.Now().Before(t) {
			return true
		}
		sfQuotaBreakerMem.Delete(workspaceID)
	}
	if redisClient != nil {
		var val string
		if err := redisClient.Get(ctx, "sf:quota_breaker:"+workspaceID, &val); err == nil && val != "" {
			return true
		}
	}
	return false
}
