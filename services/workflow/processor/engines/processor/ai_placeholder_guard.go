package processor

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines/processor/ai"
)

// aiPlaceholderRE mirrors PLACEHOLDER_RE in scripts/qa/lib/content-checks.mjs. RE2 has no lookahead,
// so the "(?!\()" part (markdown links) is applied in findAIPlaceholder. "{{" merge tags are valid output.
var aiPlaceholderRE = regexp.MustCompile(
	`(?i)\[(?:your|my|recipient|prospect|sender|first|last|full|company|contact)?(?:'s)?[ _-]?(?:name|title|company|role|position)[^\]]*\]|\[insert`)

const (
	aiPlaceholderRetryNote = "Do not use placeholders or square brackets. Leave out any detail you do not have."
	aiPlaceholderFailMsg   = "AI output contains placeholders such as [Your Name]. Add the missing data to the row or edit the prompt."
)

// findAIPlaceholder returns the first placeholder in text, or "". A match that is a markdown link,
// or that the column's own prompts contain, is not a placeholder.
func findAIPlaceholder(text string, ownPrompts ...string) string {
	for _, loc := range aiPlaceholderRE.FindAllStringIndex(text, -1) {
		if strings.HasPrefix(text[loc[1]:], "(") {
			continue
		}
		m := text[loc[0]:loc[1]]
		allowed := false
		for _, p := range ownPrompts {
			if strings.Contains(p, m) {
				allowed = true
				break
			}
		}
		if !allowed {
			return m
		}
	}
	return ""
}

// retryOnAIPlaceholder calls the provider once more when resp has a placeholder. It returns the
// response to use (tokens of both calls summed) and whether a placeholder is still present.
// Credits are flat per cell (reserved once), so the retry needs no extra reservation.
func (e *Engine) retryOnAIPlaceholder(ctx context.Context, provider ai.Provider, providerReq *ai.ProviderRequest, resp *ai.ProviderResponse, ownPrompts ...string) (*ai.ProviderResponse, bool, error) {
	found := findAIPlaceholder(resp.Content, ownPrompts...)
	if found == "" {
		return resp, false, nil
	}
	e.logger.WithFields(ctx, map[string]any{"placeholder": found}).Warn("AI output has a placeholder, retrying once")

	retryReq := *providerReq
	retryReq.UserPrompt += "\n\n" + aiPlaceholderRetryNote
	retry, err := provider.Call(ctx, &retryReq)
	if err != nil {
		return nil, false, err
	}
	if retry == nil {
		return nil, false, errors.New("AI provider returned no response on retry")
	}
	retry.TokensUsed += resp.TokensUsed
	retry.InputTokens += resp.InputTokens
	retry.OutputTokens += resp.OutputTokens
	return retry, findAIPlaceholder(retry.Content, ownPrompts...) != "", nil
}
