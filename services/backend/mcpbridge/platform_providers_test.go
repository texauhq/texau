package mcpbridge

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

var ownKeyText = regexp.MustCompile(`(?i)your own ([a-z]+ )?keys?\b|workspace's RichAPI key`)

// On TexAu Cloud AI, RichAPI and Lead Search run on TexAu credits, so no text may send the agent
// after a key of the user. A self-hosted server keeps its texts.
func TestToolTexts_PlatformProvidersDoNotMentionOwnKeys(t *testing.T) {
	for _, platform := range []bool{false, true} {
		// The bridge learns it from the server's public config.
		h, _ := tokenHarness(t, fakeapi.Options{PlatformProviders: platform}, allScopes, true, "")
		for name, selfHosted := range map[string]bool{"list_actions": true, "run_table": true, "add_column": true, "list_templates": false} {
			tool, ok := h.tools[name]
			require.True(t, ok, name)
			schema, err := json.Marshal(tool.InputSchema)
			require.NoError(t, err)
			text := tool.Description + string(schema)
			assert.Equal(t, selfHosted && !platform, ownKeyText.MatchString(text), "%s, platform %t: %s", name, platform, text)
		}

		cfg := Config{PlatformProviders: platform}
		assert.Equal(t, !platform, ownKeyText.MatchString(gateSchedule(cfg, scheduleOn, "t1", false, "add a paid column").Error()))
		assert.Equal(t, !platform, ownKeyText.MatchString(autoRunSpendText(cfg, []responses.ColumnResponse{{ID: "c1"}})))
		assert.Equal(t, !platform, ownKeyText.MatchString(richAPIIntegrationHint(cfg, "i1")))
	}
}

// The skills are the same files for both editions. On TexAu Cloud each one that speaks of the
// user's own keys starts with what that means there.
func TestHostedPrompts_PlatformProvidersNote(t *testing.T) {
	plain, err := builtinPrompts()
	require.NoError(t, err)
	for _, platform := range []bool{false, true} {
		srv := NewHostedServerForToken(Config{PlatformProviders: platform}, "txp_x", APITokenInfo{}, nil)
		require.Len(t, srv.prompts, len(plain))
		noted := 0
		for i, p := range srv.prompts {
			if p.Text != plain[i].Text {
				noted++
				assert.Equal(t, platformProvidersNote+"\n\n"+plain[i].Text, p.Text)
			}
			if platform && regexp.MustCompile(`BYOK|own (external )?API key`).MatchString(plain[i].Text) {
				assert.Contains(t, p.Text, platformProvidersNote, p.Name)
			}
		}
		assert.Equal(t, platform, noted > 0)
	}
}
