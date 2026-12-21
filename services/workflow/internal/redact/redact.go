// Package redact sanitizes upstream diagnostics before they are displayed or logged.
package redact

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

const replacement = "[REDACTED]"

var (
	authorization = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/-]+=*`)
	providerToken = regexp.MustCompile(`(?i)\b(?:sk-|xox[baprs]-)[A-Za-z0-9_-]+`)
	urlUserinfo   = regexp.MustCompile(`://[^:/@\s"'<>?#]+:[^/@\s"'<>?#]*@`)
	parameter     = regexp.MustCompile(`(?i)\b(?:api_key|apikey|access_token|refresh_token|client_secret|secret|password|token|key)\b["']?\s*[:=]\s*`)
	quotedValue   = regexp.MustCompile(`^'(?:\\.|[^'\\])*'`)
	// authStatus is how this service's errors name a 401 or 403 reply: "API returned status 401:",
	// "chunk 2 returned HTTP 403:", "HTTP 401:", "API returned 403:".
	authStatus = regexp.MustCompile(`\b(?:status|HTTP|returned) 40[13]\b`)
)

// replyOmitted stands in for a 401 or 403 reply. Such a reply can quote the key that was
// sent, and no pattern knows a bare key, so the reply is left out whole.
const replyOmitted = "[reply omitted]"

// Reply is Message for a provider's HTTP reply body.
func Reply(status int, body []byte, maxRunes int) string {
	if status == 401 || status == 403 {
		return replyOmitted
	}
	return Message(string(body), maxRunes)
}

// Error is Message for an error text that can end in a provider's reply.
func Error(msg string, maxRunes int) string {
	if at := authStatus.FindStringIndex(msg); at != nil {
		msg = msg[:at[1]] + ": " + replyOmitted
	}
	return Message(msg, maxRunes)
}

// Message removes known credential patterns and control characters, then limits the
// result by Unicode code points. Only call it for diagnostic text intended for display.
func Message(s string, maxRunes int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	s = authorization.ReplaceAllString(s, replacement)
	s = scrubParameters(s)
	s = providerToken.ReplaceAllString(s, replacement)
	s = urlUserinfo.ReplaceAllString(s, "://"+replacement+"@")
	s = strings.Join(strings.Fields(s), " ")
	if runes := []rune(s); len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…"
	}
	return s
}

func scrubParameters(s string) string {
	var result strings.Builder
	for {
		match := parameter.FindStringIndex(s)
		if match == nil {
			result.WriteString(s)
			return result.String()
		}
		result.WriteString(s[:match[1]])
		result.WriteString(replacement)
		s = s[match[1]:]
		s = s[parameterValueEnd(s):]
	}
}

func parameterValueEnd(s string) int {
	if s == "" {
		return 0
	}
	if strings.HasPrefix(s, replacement) {
		return len(replacement)
	}
	switch s[0] {
	case '"', '{', '[':
		decoder := json.NewDecoder(strings.NewReader(s))
		var value json.RawMessage
		if err := decoder.Decode(&value); err == nil {
			return int(decoder.InputOffset())
		}
		return len(s)
	case '\'':
		if match := quotedValue.FindStringIndex(s); match != nil {
			return match[1]
		}
		return len(s)
	default:
		if end := strings.IndexFunc(s, func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune("&;#,\"'<>}]", r)
		}); end >= 0 {
			return end
		}
		return len(s)
	}
}
