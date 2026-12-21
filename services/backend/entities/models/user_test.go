package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Members, invites and workbooks embed the user in API responses.
func TestUser_SettingsAreNotSerialized(t *testing.T) {
	u := &User{ID: "u1"}
	u.SetEmailFree(true)
	body, err := json.Marshal(WorkspaceMember{User: u})
	require.NoError(t, err)
	assert.NotContains(t, string(body), "settings")
	assert.NotContains(t, string(body), UserSettingEmailFree)

	require.NoError(t, json.Unmarshal([]byte(`{"settings":{"`+UserSettingEmailFree+`":false}}`), u))
	free, known := u.EmailFree()
	assert.True(t, free && known, "JSON cannot change it")
}

func TestUser_EmailFree(t *testing.T) {
	for name, settings := range map[string]UserSettings{"none": nil, "other keys": {"a": true}, "not a flag": {UserSettingEmailFree: "yes"}} {
		free, known := (&User{Settings: settings}).EmailFree()
		assert.False(t, free || known, name)
	}
	u := &User{Settings: UserSettings{"theme": "dark"}}
	u.SetEmailFree(false)
	free, known := u.EmailFree()
	assert.False(t, free)
	assert.True(t, known)
	assert.Equal(t, "dark", u.Settings["theme"])
}

func TestUserSettings_Scan(t *testing.T) {
	for _, stored := range []string{`["a"]`, `"dark"`, `7`, `true`, `null`} {
		s := UserSettings{"old": true}
		require.NoError(t, s.Scan([]byte(stored)), stored)
		assert.Equal(t, UserSettings{}, s, stored)
	}
	var s UserSettings
	require.NoError(t, s.Scan(nil))
	assert.Equal(t, UserSettings{}, s)
	require.NoError(t, s.Scan([]byte(`{"theme":"dark"}`)))
	assert.Equal(t, UserSettings{"theme": "dark"}, s)
	assert.Error(t, s.Scan([]byte(`{"theme"`)), "broken JSON is still an error")
}
