package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TestPromptOutputColumnFormatRoundTrip proves the jsonb column accepts {}
// and rejects a NULL insert. The service must not send NULL on create.
func TestPromptOutputColumnFormatRoundTrip(t *testing.T) {
	db := openTestDB(t)
	repo := newTestRepo(db)
	ctx := context.Background()

	orgID, wsID, modelID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		require.NoError(t, db.Exec(query, args...).Error, query)
	}
	exec(`INSERT INTO "Organization" (id, name, slug, "updatedAt") VALUES (?, 'test', ?, now())`, orgID, "t-"+orgID)
	exec(`INSERT INTO "Workspace" (id, name, "orgId", "updatedAt") VALUES (?, 'test', ?, now())`, wsID, orgID)
	exec(`INSERT INTO "AIModel" (id, name, provider, "modelKey", "creditCostEstimate", "maxInputCharacter", "maxOutputTokens", "updatedAt")
		VALUES (?, 'm', 'p', ?, 1, 1000, 1000, now())`, modelID, "k-"+modelID)

	prompt := &models.Prompt{
		Name:               "format",
		Description:        "d",
		ModelID:            modelID,
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 1,
		UserPrompt:         "u",
		SystemPrompt:       "s",
		OutputType:         "text",
		Temperature:        "0.2",
		MaxInputCharacter:  10,
		MaxOutputTokens:    10,
		OutputColumnFormat: json.RawMessage(`{}`),
		WorkspaceID:        &wsID,
		CreatedByUserID:    uuid.NewString(),
	}
	require.NoError(t, repo.CreatePrompt(ctx, prompt))

	var stored string
	require.NoError(t, db.Raw(`SELECT "outPutColumnFormat"::text FROM "Prompt" WHERE id = ?`, prompt.ID).Scan(&stored).Error)
	assert.Equal(t, `{}`, stored)

	updated, err := repo.UpdatePrompt(ctx, prompt.ID, wsID, map[string]interface{}{
		"description": "changed",
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(updated.OutputColumnFormat))

	// A failed statement aborts this transaction, so the NULL insert stays last.
	missing := *prompt
	missing.ID = ""
	missing.Name = "missing-format"
	missing.OutputColumnFormat = nil
	err = repo.CreatePrompt(ctx, &missing)
	require.Error(t, err)
	msg := strings.ToLower(err.Error())
	assert.Contains(t, msg, "null")
	assert.Contains(t, msg, "outputcolumnformat")
}
