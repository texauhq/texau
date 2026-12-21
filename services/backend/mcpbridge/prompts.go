package mcpbridge

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:generate go run gen_skills.go

// skillFiles is the generated copy of docs/public/mcp-skills/*/SKILL.md, the canonical skills.
// TestEmbeddedSkillsMatchTheDocs fails when the copy differs; `go generate ./mcpbridge`
// refreshes it.
//
//go:embed skills/*/SKILL.md
var skillFiles embed.FS

// Prompt is one MCP prompt: a skill, served by prompts/get as a single user message.
type Prompt struct {
	Name        string
	Description string
	Text        string
}

// platformProvidersNote starts, on TexAu Cloud, each skill that speaks of the user's own keys.
const platformProvidersNote = "On this server (TexAu Cloud) AI models, RichAPI and Lead Search always run on TexAu " +
	"credits. Never ask the user for a key for them. Where this skill says BYOK or the user's own API keys, it means only " +
	"an account the user connected for another tool, such as a CRM."

// builtinPrompts parses the embedded skills, sorted by name.
func builtinPrompts() ([]Prompt, error) {
	paths, err := fs.Glob(skillFiles, "skills/*/SKILL.md")
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	sort.Strings(paths)
	prompts := make([]Prompt, 0, len(paths))
	for _, p := range paths {
		raw, err := fs.ReadFile(skillFiles, p)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		prompt, err := parseSkill(path.Base(path.Dir(p)), raw)
		if err != nil {
			return nil, err
		}
		prompts = append(prompts, prompt)
	}
	return prompts, nil
}

// parseSkill reads a SKILL.md: YAML frontmatter between "---" lines holding a one-line name
// (equal to the folder) and a one-line description, then the body.
func parseSkill(folder string, raw []byte) (Prompt, error) {
	text := strings.ReplaceAll(string(bytes.TrimPrefix(raw, []byte("\ufeff"))), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return Prompt{}, fmt.Errorf("skill %s: no frontmatter", folder)
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return Prompt{}, fmt.Errorf("skill %s: frontmatter is not closed", folder)
	}
	fields := map[string]string{}
	for _, line := range strings.Split(front, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") {
			return Prompt{}, fmt.Errorf("skill %s: frontmatter line %q is not a one-line key: value", folder, line)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		if value == "" || value == ">" || value == "|" {
			return Prompt{}, fmt.Errorf("skill %s: frontmatter %s must be a one-line value", folder, key)
		}
		fields[strings.TrimSpace(key)] = value
	}
	if fields["name"] != folder {
		return Prompt{}, fmt.Errorf("skill %s: frontmatter name %q does not match the folder", folder, fields["name"])
	}
	if fields["description"] == "" {
		return Prompt{}, fmt.Errorf("skill %s: no description", folder)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return Prompt{}, fmt.Errorf("skill %s: empty body", folder)
	}
	return Prompt{Name: folder, Description: fields["description"], Text: body}, nil
}
