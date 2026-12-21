package data

import (
	"encoding/json"
	"strings"
)

// ProviderFailurePrefix marks a failure message the engine wrote for the user from a
// 2xx provider reply ("Slack error: channel_not_found"). ConvertErrorToUserFriendly
// returns the text after it unchanged. The engine never puts a raw provider body behind it.
const ProviderFailurePrefix = "provider_failure: "

const providerFailureMaxLen = 300

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// ProviderFailureMessage builds the cell error for a 2xx body that says it failed
// ({"ok":false,...}). The user text comes from "error", then "message", then
// "response_metadata.messages". With none of them it is generic and detail holds the
// raw body (truncated) for the log only.
func ProviderFailureMessage(label string, body map[string]any) (msg, detail string, failed bool) {
	if ok, has := body["ok"].(bool); !has || ok {
		return "", "", false
	}
	text := ""
	if s, isStr := body["error"].(string); isStr {
		text = strings.TrimSpace(s)
	}
	if text == "" {
		if s, isStr := body["message"].(string); isStr {
			text = strings.TrimSpace(s)
		}
	}
	if text == "" {
		if rm, isMap := body["response_metadata"].(map[string]any); isMap {
			if msgs, isList := rm["messages"].([]any); isList {
				parts := make([]string, 0, len(msgs))
				for _, m := range msgs {
					if s, isStr := m.(string); isStr && strings.TrimSpace(s) != "" {
						parts = append(parts, strings.TrimSpace(s))
					}
				}
				text = strings.Join(parts, "; ")
			}
		}
	}
	if text != "" {
		return ProviderFailurePrefix + label + " error: " + truncateRunes(text, providerFailureMaxLen), "", true
	}
	raw, _ := json.Marshal(body)
	return ProviderFailurePrefix + label + " reported a failure without saying why", truncateRunes(string(raw), providerFailureMaxLen), true
}
