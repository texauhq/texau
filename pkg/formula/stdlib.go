package formula

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var (
	extractEmailRe = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	validEmailRe   = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	nonSlugRe      = regexp.MustCompile(`[^a-z0-9]+`)
)

func evalGTMStdlib(name string, args []any) (any, bool, error) {
	switch name {
	case "DOMAIN", "EXTRACT_DOMAIN":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("%s requires 1 argument", name)
		}
		return gtmDomain(ToString(args[0])), true, nil
	case "CLEAN_URL":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("CLEAN_URL requires 1 argument")
		}
		return gtmCleanURL(ToString(args[0])), true, nil
	case "EXTRACT_EMAIL":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("EXTRACT_EMAIL requires 1 argument")
		}
		return extractEmailRe.FindString(ToString(args[0])), true, nil
	case "SLUGIFY":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("SLUGIFY requires 1 argument")
		}
		return gtmSlugify(ToString(args[0])), true, nil
	case "TITLE_CASE":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("TITLE_CASE requires 1 argument")
		}
		return gtmTitleCase(ToString(args[0])), true, nil
	case "FIRST_NAME":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("FIRST_NAME requires 1 argument")
		}
		parts := strings.Fields(strings.TrimSpace(ToString(args[0])))
		if len(parts) == 0 {
			return "", true, nil
		}
		return parts[0], true, nil
	case "LAST_NAME":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("LAST_NAME requires 1 argument")
		}
		parts := strings.Fields(strings.TrimSpace(ToString(args[0])))
		if len(parts) <= 1 {
			return "", true, nil
		}
		return parts[len(parts)-1], true, nil
	case "IS_VALID_EMAIL":
		if len(args) != 1 {
			return nil, true, fmt.Errorf("IS_VALID_EMAIL requires 1 argument")
		}
		return validEmailRe.MatchString(strings.TrimSpace(ToString(args[0]))), true, nil
	case "REGEX_EXTRACT":
		if len(args) != 2 {
			return nil, true, fmt.Errorf("REGEX_EXTRACT requires 2 arguments")
		}
		text := ToString(args[0])
		pattern := ToString(args[1])
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, true, fmt.Errorf("REGEX_EXTRACT invalid pattern: %w", err)
		}
		m := re.FindStringSubmatch(text)
		if len(m) == 0 {
			return "", true, nil
		}
		if len(m) > 1 {
			return m[1], true, nil
		}
		return m[0], true, nil
	case "JSON_GET":
		if len(args) != 2 {
			return nil, true, fmt.Errorf("JSON_GET requires 2 arguments")
		}
		return gtmJSONGet(args[0], ToString(args[1])), true, nil
	default:
		return nil, false, nil
	}
}

func gtmDomain(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.LastIndex(s, "@"); idx >= 0 && !strings.Contains(s, "://") {
		host := strings.ToLower(strings.TrimSpace(s[idx+1:]))
		return strings.TrimPrefix(host, "www.")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func gtmCleanURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	q := u.Query()
	for key := range q {
		lk := strings.ToLower(key)
		if strings.HasPrefix(lk, "utm_") || lk == "fbclid" || lk == "gclid" || lk == "mc_cid" || lk == "mc_eid" {
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode()
	u.Fragment = ""
	if u.Path != "/" {
		u.Path = strings.TrimRight(u.Path, "/")
	}
	return u.String()
}

func gtmSlugify(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = nonSlugRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func gtmTitleCase(raw string) string {
	words := strings.Fields(raw)
	for i, w := range words {
		runes := []rune(strings.ToLower(w))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

func gtmJSONGet(val any, path string) any {
	if val == nil || path == "" {
		return nil
	}
	cur := val
	if s, ok := cur.(string); ok {
		var parsed any
		if err := json.Unmarshal([]byte(s), &parsed); err != nil {
			return nil
		}
		cur = parsed
	}
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur, ok = m[seg]
		if !ok {
			return nil
		}
	}
	return cur
}
