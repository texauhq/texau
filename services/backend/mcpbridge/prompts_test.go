package mcpbridge

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// docsSkillsDir is the canonical copy of the skills; mcpbridge/skills is generated from it.
var docsSkillsDir = filepath.Join("..", "..", "..", "docs", "public", "mcp-skills")

// The embedded copy under mcpbridge/skills must be byte-for-byte the docs copy, with the same
// set of skills: run `go generate ./mcpbridge` after changing a skill.
func TestEmbeddedSkillsMatchTheDocs(t *testing.T) {
	if _, err := os.Stat(docsSkillsDir); err != nil {
		t.Skip("docs/public/mcp-skills not present (exported tree without docs)")
	}
	docs, err := filepath.Glob(filepath.Join(docsSkillsDir, "*", "SKILL.md"))
	require.NoError(t, err)
	require.NotEmpty(t, docs)
	var docNames []string
	for _, p := range docs {
		name := filepath.Base(filepath.Dir(p))
		docNames = append(docNames, name)
		want, err := os.ReadFile(p)
		require.NoError(t, err)
		got, err := fs.ReadFile(skillFiles, "skills/"+name+"/SKILL.md")
		require.NoError(t, err, "skill %s is missing from mcpbridge/skills: run go generate ./mcpbridge", name)
		assert.Equal(t, string(want), string(got), "mcpbridge/skills/%s/SKILL.md differs from the docs: run go generate ./mcpbridge", name)
	}
	embedded, err := fs.Glob(skillFiles, "skills/*/SKILL.md")
	require.NoError(t, err)
	var embNames []string
	for _, p := range embedded {
		embNames = append(embNames, filepath.Base(filepath.Dir(p)))
	}
	sort.Strings(docNames)
	sort.Strings(embNames)
	assert.Equal(t, docNames, embNames, "mcpbridge/skills has skills the docs do not: run go generate ./mcpbridge")
}

func TestBuiltinPromptsParse(t *testing.T) {
	prompts, err := builtinPrompts()
	require.NoError(t, err)
	require.Len(t, prompts, 7)
	for _, p := range prompts {
		assert.NotEmpty(t, p.Description, p.Name)
		assert.NotEqual(t, '-', rune(p.Text[0]), "%s: frontmatter left in the body", p.Name)
		assert.Contains(t, p.Text, "Tools used:", p.Name)
	}
}

func TestParseSkillRejectsBadFrontmatter(t *testing.T) {
	for name, src := range map[string]string{
		"no frontmatter":   "# Title\n",
		"unclosed":         "---\nname: x\ndescription: d\n",
		"no description":   "---\nname: x\n---\nbody\n",
		"name mismatch":    "---\nname: y\ndescription: d\n---\nbody\n",
		"empty body":       "---\nname: x\ndescription: d\n---\n\n",
		"multi-line field": "---\nname: x\ndescription: >\n  folded\n---\nbody\n",
	} {
		_, err := parseSkill("x", []byte(src))
		assert.Error(t, err, name)
	}
	p, err := parseSkill("x", []byte("---\nname: x\ndescription: \"Does a thing.\"\n---\n\n# Body\n"))
	require.NoError(t, err)
	assert.Equal(t, Prompt{Name: "x", Description: "Does a thing.", Text: "# Body"}, p)
}

func TestPromptsListAndGet(t *testing.T) {
	sess := startTestServer(t, nil)
	sess.sendLine(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	var initResp struct {
		Result struct {
			Capabilities map[string]any `json:"capabilities"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(sess.readLine(t)), &initResp))
	assert.Contains(t, initResp.Result.Capabilities, "prompts")

	sess.sendLine(t, `{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`)
	var list struct {
		Result struct {
			Prompts []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Arguments   []any  `json:"arguments"`
			} `json:"prompts"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(sess.readLine(t)), &list))
	want, err := builtinPrompts()
	require.NoError(t, err)
	require.Len(t, list.Result.Prompts, len(want))
	for i, p := range list.Result.Prompts {
		assert.Equal(t, want[i].Name, p.Name)
		assert.Equal(t, want[i].Description, p.Description)
		assert.Empty(t, p.Arguments)

		sess.sendLine(t, `{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"`+p.Name+`"}}`)
		var got struct {
			Result struct {
				Description string `json:"description"`
				Messages    []struct {
					Role    string `json:"role"`
					Content struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"messages"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal([]byte(sess.readLine(t)), &got))
		require.Len(t, got.Result.Messages, 1, p.Name)
		assert.Equal(t, "user", got.Result.Messages[0].Role)
		assert.Equal(t, "text", got.Result.Messages[0].Content.Type)
		assert.Equal(t, want[i].Text, got.Result.Messages[0].Content.Text)
		assert.Equal(t, want[i].Description, got.Result.Description)
	}

	for _, params := range []string{`{"name":"no-such-skill"}`, `{}`, `{"name":""}`, `[]`} {
		sess.sendLine(t, `{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":`+params+`}`)
		var resp struct {
			Error *rpcError `json:"error"`
		}
		require.NoError(t, json.Unmarshal([]byte(sess.readLine(t)), &resp))
		require.NotNil(t, resp.Error, params)
		assert.Equal(t, rpcCodeInvalidParams, resp.Error.Code, params)
	}
	sess.sendLine(t, `{"jsonrpc":"2.0","id":5,"method":"prompts/get"}`)
	assert.Contains(t, sess.readLine(t), `"code":-32602`)
	require.NoError(t, sess.closeAndWait(t))
}
