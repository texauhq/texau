package data

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// settings can hold any JSON in old rows. Reading the user and both writes to the column must work.
func TestUserSettings_AnyStoredJSON(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ stored, afterEmail, afterFlag string }{
		{`["_emailFree", 1]`, `["_emailFree", 1]`, `{"_emailFree": true}`},
		{`"dark"`, `"dark"`, `{"_emailFree": true}`},
		{`7`, `7`, `{"_emailFree": true}`},
		{`null`, `null`, `{"_emailFree": true}`},
		{``, ``, `{"_emailFree": true}`}, // SQL NULL
		{`{"theme": "dark", "_emailFree": false}`, `{"theme": "dark"}`, `{"theme": "dark", "_emailFree": true}`},
	} {
		t.Run(tc.stored, func(t *testing.T) {
			db := openTestDB(t)
			repo := newTestRepo(db)
			clerkID := "ck_" + uuid.NewString()
			user := &models.User{Email: clerkID + "@example.com", ClerkUserID: clerkID, FirstName: "A", LastName: "B", Status: "ACTIVE"}
			require.NoError(t, repo.CreateUser(ctx, user))
			set := func() {
				require.NoError(t, db.Exec(`UPDATE "User" SET settings = NULLIF(?, '')::jsonb WHERE id = ?`, tc.stored, user.ID).Error)
			}
			stored := func() (text string) {
				require.NoError(t, db.Raw(`SELECT COALESCE(settings::text, '') FROM "User" WHERE id = ?`, user.ID).Scan(&text).Error)
				return text
			}

			set()
			loaded, err := repo.GetUserByClerkID(ctx, clerkID)
			require.NoError(t, err)
			require.NotNil(t, loaded)

			require.NoError(t, repo.UpdateUserEmail(ctx, user.ID, "new-"+user.Email, nil))
			assert.Equal(t, tc.afterEmail, stored())

			set()
			require.NoError(t, repo.SetUserEmailFree(ctx, user.ID, "old address", true))
			assert.NotEqual(t, tc.afterFlag, stored(), "the answer was about another address")
			require.NoError(t, repo.SetUserEmailFree(ctx, user.ID, "new-"+user.Email, true))
			assert.JSONEq(t, tc.afterFlag, stored())
		})
	}
}
