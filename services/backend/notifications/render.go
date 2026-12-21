package notifications

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"text/template"
	"unicode"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Rendered is the result of applying a Descriptor to an AuditLog row.
type Rendered struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Category string `json:"category"`
}

// Render applies the descriptor's templates to the audit log, using Details as the
// template data context. A failure to render title/body does not abort — we fall
// back to the raw template string so a malformed payload still produces something
// visible in the UI.
func (d Descriptor) Render(log *models.AuditLog) Rendered {
	data := detailsToMap(log.Details)
	return Rendered{
		Title:    execute(d.title, data, d.TitleTpl),
		Body:     execute(d.body, data, d.BodyTpl),
		Category: d.Category,
	}
}

// NormalizeDetailsJSON turns whatever GORM hands us for a jsonb column (string,
// []byte, sql.RawBytes, *map, etc.) into a canonical []byte representing the
// underlying JSON value. If the driver returned the jsonb wrapped as a JSON
// string (leading '"' and escaped content), the wrapper is stripped so we are
// left with the real object bytes. Returns nil when there is nothing usable.
func NormalizeDetailsJSON(details interface{}) []byte {
	if details == nil {
		return nil
	}

	// Dispatch path: live map (or pointer to one) passed in before insert.
	if m, ok := details.(map[string]interface{}); ok {
		b, _ := json.Marshal(m)
		return b
	}
	if mp, ok := details.(*map[string]interface{}); ok && mp != nil {
		b, _ := json.Marshal(*mp)
		return b
	}

	var raw []byte
	switch v := details.(type) {
	case string:
		raw = []byte(v)
	case []byte:
		raw = append([]byte{}, v...)
	default:
		if rv := reflect.ValueOf(details); rv.IsValid() &&
			rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
			raw = append([]byte{}, rv.Bytes()...)
		} else if b, err := json.Marshal(details); err == nil {
			raw = b
		}
	}
	if len(raw) == 0 {
		return nil
	}

	// If the driver handed us a JSON-string wrapping the real payload, unwrap.
	i := 0
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t' ||
		raw[i] == '\n' || raw[i] == '\r') {
		i++
	}
	if i < len(raw) && raw[i] == '"' {
		var inner string
		if err := json.Unmarshal(raw, &inner); err == nil {
			return []byte(inner)
		}
	}
	return raw
}

func detailsToMap(details interface{}) map[string]interface{} {
	raw := NormalizeDetailsJSON(details)
	if len(raw) == 0 {
		return map[string]interface{}{}
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]interface{}{}
	}
	return withTemplateKeyAliases(out)
}

func execute(tpl *template.Template, data map[string]interface{}, fallback string) string {
	if tpl == nil {
		return fallback
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return fallback
	}
	return buf.String()
}

// withTemplateKeyAliases adds predictable casing aliases for JSON keys so Go
// templates can keep using exported-style identifiers such as .TableName even if
// the stored payload used lower-camel keys like tableName.
func withTemplateKeyAliases(in map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(in)*2)
	for key, value := range in {
		out[key] = value

		trimmed := strings.TrimSpace(key)
		if trimmed == "" {
			continue
		}

		exported := upperFirst(trimmed)
		if _, exists := out[exported]; !exists {
			out[exported] = value
		}

		lowerCamel := lowerFirst(trimmed)
		if _, exists := out[lowerCamel]; !exists {
			out[lowerCamel] = value
		}
	}
	return out
}

func upperFirst(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func lowerFirst(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}
