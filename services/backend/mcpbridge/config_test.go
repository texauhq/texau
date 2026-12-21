package mcpbridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := LoadConfig(func(string) string { return "" })
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:8080/api/v1", cfg.APIURL)
	assert.False(t, cfg.EnableWrites)
	assert.Equal(t, 50.0, cfg.MaxCreditsPerRun)
	assert.Equal(t, 100, cfg.MaxRowsPerRun)
	assert.Empty(t, cfg.WorkspaceID)
	assert.True(t, strings.HasSuffix(cfg.TokenFile, filepath.Join("texau", "token")), cfg.TokenFile)
}

func TestLoadConfigTrimsTrailingSlash(t *testing.T) {
	cfg, err := LoadConfig(func(key string) string {
		if key == "TEXAU_API_URL" {
			return "http://localhost:8080/api/v1/"
		}
		return ""
	})
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:8080/api/v1", cfg.APIURL)
}

func TestLoadConfigRejectsURLWithoutAPIV1(t *testing.T) {
	_, err := LoadConfig(func(key string) string {
		if key == "TEXAU_API_URL" {
			return "http://x/api"
		}
		return ""
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "/api/v1")
}

func TestLoadConfigRejectsBadCreditCap(t *testing.T) {
	for _, raw := range []string{"0", "-1", "abc"} {
		t.Run(raw, func(t *testing.T) {
			_, err := LoadConfig(func(key string) string {
				if key == "TEXAU_MCP_MAX_CREDITS_PER_RUN" {
					return raw
				}
				return ""
			})
			require.Error(t, err)
		})
	}
}

func TestLoadConfigWritesFlag(t *testing.T) {
	for _, raw := range []string{"true"} {
		t.Run("on_"+raw, func(t *testing.T) {
			cfg, err := LoadConfig(func(key string) string {
				if key == "TEXAU_MCP_ENABLE_WRITES" {
					return raw
				}
				return ""
			})
			require.NoError(t, err)
			assert.True(t, cfg.EnableWrites)
		})
	}
	// N5: only the exact string true turns an opt-in on.
	for _, raw := range []string{"false", "0", "1", "yes", "TRUE", "True", " true", "true ", ""} {
		t.Run("off_"+raw, func(t *testing.T) {
			cfg, err := LoadConfig(func(key string) string {
				if key == "TEXAU_MCP_ENABLE_WRITES" {
					return raw
				}
				return ""
			})
			require.NoError(t, err)
			assert.False(t, cfg.EnableWrites, raw)
		})
	}
}

func TestInsecureRemote(t *testing.T) {
	cases := []struct {
		raw      string
		host     string
		insecure bool
	}{
		{raw: "http://localhost:8080/api/v1", host: "localhost", insecure: false},
		{raw: "http://127.0.0.1:8080/api/v1", host: "127.0.0.1", insecure: false},
		{raw: "http://[::1]:8080/api/v1", host: "::1", insecure: false},
		{raw: "https://texau.example.com/api/v1", host: "texau.example.com", insecure: false},
		{raw: "http://192.168.1.20:8080/api/v1", host: "192.168.1.20", insecure: true},
		{raw: "http://texau.internal/api/v1", host: "texau.internal", insecure: true},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			host, insecure := (Config{APIURL: tc.raw}).InsecureRemote()
			assert.Equal(t, tc.host, host)
			assert.Equal(t, tc.insecure, insecure)
		})
	}
}

func TestLoadConfigWorkspaceAndTokenFile(t *testing.T) {
	cfg, err := LoadConfig(func(key string) string {
		switch key {
		case "TEXAU_WORKSPACE_ID":
			return "ws-42"
		case "TEXAU_MCP_TOKEN_FILE":
			return "/tmp/custom-token"
		default:
			return ""
		}
	})
	require.NoError(t, err)
	assert.Equal(t, "ws-42", cfg.WorkspaceID)
	assert.Equal(t, "/tmp/custom-token", cfg.TokenFile)
}

func TestLoadConfigMaxRowsPerRun(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"1", 1},
		{"25", 25},
		{"100", 100},
		{"1000", 1000},
	} {
		t.Run("valid_"+tc.raw, func(t *testing.T) {
			cfg, err := LoadConfig(func(key string) string {
				if key == "TEXAU_MCP_MAX_ROWS_PER_RUN" {
					return tc.raw
				}
				return ""
			})
			require.NoError(t, err)
			assert.Equal(t, tc.want, cfg.MaxRowsPerRun)
		})
	}

	for _, raw := range []string{"0", "-1", "1001", "1.5", "abc"} {
		t.Run("invalid_"+raw, func(t *testing.T) {
			_, err := LoadConfig(func(key string) string {
				if key == "TEXAU_MCP_MAX_ROWS_PER_RUN" {
					return raw
				}
				return ""
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "TEXAU_MCP_MAX_ROWS_PER_RUN")
		})
	}
}

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadConfigSafetySettingsDefaultOff(t *testing.T) {
	cfg, err := LoadConfig(envOf(nil))
	require.NoError(t, err)
	assert.False(t, cfg.AllowSideEffectActions)
	assert.False(t, cfg.AllowAutoRun)
	assert.Empty(t, cfg.ImportDir)

	cfg, err = LoadConfig(envOf(map[string]string{
		"TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS": "true",
		"TEXAU_MCP_ALLOW_AUTO_RUN":            "true",
	}))
	require.NoError(t, err)
	assert.True(t, cfg.AllowSideEffectActions)
	assert.True(t, cfg.AllowAutoRun)

	for _, raw := range []string{"yes", "1", "TRUE", " true"} {
		cfg, err = LoadConfig(envOf(map[string]string{"TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS": raw, "TEXAU_MCP_ALLOW_AUTO_RUN": raw}))
		require.NoError(t, err)
		assert.False(t, cfg.AllowSideEffectActions, "only the exact string true turns it on: %q", raw)
		assert.False(t, cfg.AllowAutoRun, raw)
	}
}

func TestLoadConfigImportDir(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadConfig(envOf(map[string]string{"TEXAU_MCP_IMPORT_DIR": dir}))
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(dir), cfg.ImportDir)

	for _, bad := range []string{"relative/dir", filepath.Join(dir, "missing"), `\\host\share\imports`, "//host/share"} {
		_, err := LoadConfig(envOf(map[string]string{"TEXAU_MCP_IMPORT_DIR": bad}))
		assert.Error(t, err, bad)
	}

	// C2: a file system root or the home folder itself is too broad to be the import folder.
	root := string(filepath.Separator)
	if v := filepath.VolumeName(dir); v != "" {
		root = v + string(filepath.Separator)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	link := filepath.Join(t.TempDir(), "home-link")
	require.NoError(t, os.Symlink(home, link))
	// m10: a folder holding the home folder, and the home folder's Downloads, Desktop and
	// Documents, are too broad as well.
	var wellKnown []string
	for _, name := range []string{"Downloads", "Desktop", "Documents"} {
		d := filepath.Join(home, name)
		require.NoError(t, os.Mkdir(d, 0o700))
		wellKnown = append(wellKnown, d)
	}
	for _, bad := range append([]string{root, home, home + string(filepath.Separator), link, filepath.Dir(home)}, wellKnown...) {
		_, err := LoadConfig(envOf(map[string]string{"TEXAU_MCP_IMPORT_DIR": bad}))
		assert.Error(t, err, bad)
	}
	sub := filepath.Join(home, "imports")
	require.NoError(t, os.Mkdir(sub, 0o700))
	_, err = LoadConfig(envOf(map[string]string{"TEXAU_MCP_IMPORT_DIR": sub}))
	assert.NoError(t, err, "a folder inside the home folder is fine")
}

// I3-2: the session budget settings. 0 credits is allowed and means no paid runs.
func TestLoadConfigSessionBudget(t *testing.T) {
	cfg, err := LoadConfig(envOf(nil))
	require.NoError(t, err)
	require.NotNil(t, cfg.MaxCreditsPerSession)
	assert.Equal(t, 500.0, *cfg.MaxCreditsPerSession)
	assert.Equal(t, 50, cfg.MaxRunsPerSession)

	cfg, err = LoadConfig(envOf(map[string]string{"TEXAU_MCP_MAX_CREDITS_PER_SESSION": "0", "TEXAU_MCP_MAX_RUNS_PER_SESSION": "3"}))
	require.NoError(t, err)
	assert.Equal(t, 0.0, *cfg.MaxCreditsPerSession)
	assert.Equal(t, 3, cfg.MaxRunsPerSession)

	for _, bad := range []map[string]string{
		{"TEXAU_MCP_MAX_CREDITS_PER_SESSION": "-1"},
		{"TEXAU_MCP_MAX_CREDITS_PER_SESSION": "lots"},
		{"TEXAU_MCP_MAX_CREDITS_PER_SESSION": "NaN"},
		{"TEXAU_MCP_MAX_RUNS_PER_SESSION": "0"},
		{"TEXAU_MCP_MAX_RUNS_PER_SESSION": "1.5"},
	} {
		_, err := LoadConfig(envOf(bad))
		assert.Error(t, err, bad)
	}
}
