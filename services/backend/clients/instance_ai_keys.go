package clients

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
)

// SyncInstanceAIKeys writes instance AI keys into the credential store and
// removes a key this sync owns when its env value is now empty.
// Key name is workspaceID + "/" + provider. Provider names are the AIModel.provider
// values the caller passes (openai, anthropic, gemini, perplexity). Only those
// keys are written or deleted — never another workspace's keys.
// Returns the number of keys written. An empty orgID or workspaceID is an error
// only when at least one key is set.
func SyncInstanceAIKeys(ctx context.Context, store secretsmanager.Client, orgID, workspaceID string, keys map[string]string) (int, error) {
	pending := make(map[string]string)
	var clear []string
	for provider, key := range keys {
		if key == "" {
			clear = append(clear, provider)
			continue
		}
		pending[provider] = key
	}
	if len(pending) == 0 && (orgID == "" || workspaceID == "") {
		return 0, nil
	}
	if orgID == "" || workspaceID == "" {
		return 0, fmt.Errorf("SYSTEM_ORGANIZATION_ID and SYSTEM_WORKSPACE_ID are required to sync instance AI keys")
	}

	for _, provider := range clear {
		if err := store.DeleteKey(ctx, orgID, workspaceID+"/"+provider); err != nil {
			return 0, fmt.Errorf("remove instance AI key %s: %w", provider, err)
		}
	}

	written := 0
	for provider, key := range pending {
		if err := store.Update(ctx, orgID, workspaceID+"/"+provider, key); err != nil {
			return written, fmt.Errorf("sync instance AI key %s: %w", provider, err)
		}
		written++
	}
	return written, nil
}
