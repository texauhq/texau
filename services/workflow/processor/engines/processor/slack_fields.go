package processor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	slackPostMessageURL = "https://slack.com/api/chat.postMessage"
	slackMaxFieldsPer   = 10   // Slack: at most 10 fields per section
	slackMaxFieldText   = 2000 // Slack: at most 2000 characters per field text
	slackMaxTitleText   = 3000 // Slack: section text is at most 3000 characters
	slackMaxBlocks      = 50   // Slack: at most 50 blocks per message
	slackMaxJSONValue   = 300  // objects and nested arrays are cut to this many characters
)

// slackField is one label and value pair shown under the message title.
type slackField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

func mrkdwn(text string) map[string]any {
	return map[string]any{"type": "mrkdwn", "text": text}
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// buildSlackBlocks lays out a title section, field sections of up to 10 fields each, and an
// optional "Open in TexAu" context line. Labels are escaped here; values must arrive escaped.
// Fields with an empty value are left out; it returns nil when none remain.
func buildSlackBlocks(title string, fields []slackField, link string) []map[string]any {
	var items []map[string]any
	for _, f := range fields {
		if f.Value == "" {
			continue
		}
		items = append(items, mrkdwn(truncateRunes("*"+slackEscaper.Replace(f.Label)+"*\n"+f.Value, slackMaxFieldText)))
	}
	if len(items) == 0 {
		return nil
	}
	var blocks []map[string]any
	if strings.TrimSpace(title) != "" {
		blocks = append(blocks, map[string]any{"type": "section", "text": mrkdwn(truncateRunes(title, slackMaxTitleText))})
	}
	// Keep room for the title block and the link block so the total never passes 50.
	maxSections := slackMaxBlocks - 1
	for i := 0; i < len(items) && len(blocks) < maxSections; i += slackMaxFieldsPer {
		end := min(i+slackMaxFieldsPer, len(items))
		blocks = append(blocks, map[string]any{"type": "section", "fields": items[i:end]})
	}
	if link != "" {
		blocks = append(blocks, map[string]any{
			"type":     "context",
			"elements": []map[string]any{mrkdwn("<" + link + "|Open in TexAu>")},
		})
	}
	return blocks
}

var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// formatSlackValue renders an expanded cell value: arrays of plain values join with ", ",
// objects and nested arrays become compact JSON cut to 300 characters; the rest is as is.
func formatSlackValue(v string) string {
	t := strings.TrimSpace(v)
	switch {
	case strings.HasPrefix(t, "["):
		// UseNumber keeps integers as written (1234567890, not 1.23456789e+09).
		dec := json.NewDecoder(strings.NewReader(t))
		dec.UseNumber()
		var arr []any
		if dec.Decode(&arr) != nil || dec.More() {
			return v
		}
		parts := make([]string, 0, len(arr))
		for _, el := range arr {
			switch x := el.(type) {
			case map[string]any, []any:
				return compactJSON(t)
			case nil:
			case string:
				parts = append(parts, x)
			default:
				parts = append(parts, fmt.Sprint(x))
			}
		}
		return strings.Join(parts, ", ")
	case strings.HasPrefix(t, "{"):
		var obj map[string]any
		if json.Unmarshal([]byte(t), &obj) != nil {
			return v
		}
		return compactJSON(t)
	}
	return v
}

func compactJSON(s string) string {
	var buf bytes.Buffer
	if json.Compact(&buf, []byte(s)) != nil {
		return truncateRunes(s, slackMaxJSONValue)
	}
	return truncateRunes(buf.String(), slackMaxJSONValue)
}

// applySlackFields turns the saved Slack "fields" input into Block Kit blocks for
// chat.postMessage. It reads the raw saved value (the generic substitution pass inserts values
// without JSON escaping). Any other URL or body shape passes through unchanged.
func applySlackFields(rawURL string, body interface{}, req *utils.ExecutionRequest, frontendURL string) interface{} {
	if !strings.HasPrefix(rawURL, slackPostMessageURL) {
		return body
	}
	m, ok := body.(map[string]interface{})
	if !ok {
		return body
	}
	delete(m, "fields")
	if hasUserBlocks(m["blocks"]) {
		return m
	}
	if req == nil || req.Node == nil || req.Node.ColumnConfig == nil {
		return m
	}
	raw := strings.TrimSpace(req.Node.ColumnConfig.InputMapping["fields"])
	if raw == "" {
		return m
	}
	var fields []slackField
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		logrus.WithFields(logrus.Fields{"table_id": req.TableID, "error": err.Error()}).
			Warn("slack fields input is not valid JSON, sending plain text message")
		return m
	}
	for i := range fields {
		expanded, _, _ := utils.ExpandDirectTemplate(fields[i].Value, req)
		fields[i].Value = slackEscaper.Replace(formatSlackValue(expanded))
	}
	link := ""
	if frontendURL != "" {
		link = strings.TrimRight(frontendURL, "/") + "/workbooks/open/" + req.TableID
	}
	title, _ := m["text"].(string)
	if blocks := buildSlackBlocks(title, fields, link); blocks != nil {
		m["blocks"] = blocks
		if link == "" {
			logrus.WithFields(logrus.Fields{"table_id": req.TableID}).
				Warn("FRONTEND_URL is not set, Slack alert sent without the Open in TexAu link")
		}
	}
	return m
}

func hasUserBlocks(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case []interface{}:
		return len(x) > 0
	case string:
		return strings.TrimSpace(x) != "" && strings.TrimSpace(x) != "[]"
	}
	return true
}
