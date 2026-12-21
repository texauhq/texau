package mcpbridge

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is the bridge's environment. APIURL has no trailing slash and ends in /api/v1.
type Config struct {
	APIURL           string
	WorkspaceID      string
	EnableWrites     bool
	MaxCreditsPerRun float64
	MaxRowsPerRun    int
	TokenFile        string
	// AllowSideEffectActions permits columns that act in another service or fetch addresses
	// from the row (TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS). http_endpoint and webhook columns stay refused.
	AllowSideEffectActions bool
	// AllowAutoRun permits writes that make the server auto-run paid columns, and auto_run: true
	// on add_column and update_column (TEXAU_MCP_ALLOW_AUTO_RUN).
	AllowAutoRun bool
	// ImportDir is the folder import_rows reads from (TEXAU_MCP_IMPORT_DIR, absolute, existing).
	// Empty turns import_rows off.
	ImportDir string
	// MaxCreditsPerSession is the most credits the paid runs this process starts may be
	// estimated at in total (TEXAU_MCP_MAX_CREDITS_PER_SESSION). nil means the default, 500;
	// 0 means no paid runs at all.
	MaxCreditsPerSession *float64
	// MaxRunsPerSession is the most paid runs this process may start
	// (TEXAU_MCP_MAX_RUNS_PER_SESSION). 0 means the default, 50.
	MaxRunsPerSession int
	// AllowInsecureHTTP lets texau-mcp send a password or token over plain HTTP to a host that
	// is not this machine (TEXAU_MCP_ALLOW_INSECURE_HTTP). Off, it refuses before sending.
	AllowInsecureHTTP bool
	// PlatformProviders: the server runs AI, RichAPI and Lead Search on TexAu's keys (TexAu
	// Cloud), so no text may ask for a key of the user. It is not an environment setting: the
	// hosted endpoint sets it, and ToolsForSession reads it from GET /config.
	PlatformProviders bool
}

const (
	defaultMaxCreditsPerSession = 500.0
	defaultMaxRunsPerSession    = 50
	maxMaxRunsPerSession        = 10000
	defaultMaxRowsPerRun        = 100
	minMaxRowsPerRun            = 1
	maxMaxRowsPerRun            = 1000
)

// LoadConfig reads the environment through getenv. It errors when TEXAU_API_URL does not
// end in /api/v1, TEXAU_MCP_MAX_CREDITS_PER_RUN is not a positive number, or
// TEXAU_MCP_MAX_ROWS_PER_RUN is not an integer between 1 and 1000.
func LoadConfig(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}

	apiURL := strings.TrimSpace(getenv("TEXAU_API_URL"))
	if apiURL == "" {
		apiURL = "http://localhost:8080/api/v1"
	}
	apiURL = strings.TrimRight(apiURL, "/")
	if !strings.HasSuffix(apiURL, "/api/v1") {
		return Config{}, fmt.Errorf("TEXAU_API_URL must end in /api/v1")
	}

	writesRaw := getenv("TEXAU_MCP_ENABLE_WRITES")
	capRaw := strings.TrimSpace(getenv("TEXAU_MCP_MAX_CREDITS_PER_RUN"))
	maxCredits := 50.0
	if capRaw != "" {
		parsed, err := strconv.ParseFloat(capRaw, 64)
		if err != nil || parsed <= 0 || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return Config{}, fmt.Errorf("TEXAU_MCP_MAX_CREDITS_PER_RUN must be a positive number")
		}
		maxCredits = parsed
	}

	maxRows := defaultMaxRowsPerRun
	rowsRaw := strings.TrimSpace(getenv("TEXAU_MCP_MAX_ROWS_PER_RUN"))
	if rowsRaw != "" {
		parsed, err := strconv.Atoi(rowsRaw)
		if err != nil || parsed < minMaxRowsPerRun || parsed > maxMaxRowsPerRun {
			return Config{}, fmt.Errorf("TEXAU_MCP_MAX_ROWS_PER_RUN must be an integer between %d and %d", minMaxRowsPerRun, maxMaxRowsPerRun)
		}
		maxRows = parsed
	}

	sessionCredits := defaultMaxCreditsPerSession
	if raw := strings.TrimSpace(getenv("TEXAU_MCP_MAX_CREDITS_PER_SESSION")); raw != "" {
		parsed, err := strconv.ParseFloat(raw, 64)
		if err != nil || parsed < 0 || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return Config{}, fmt.Errorf("TEXAU_MCP_MAX_CREDITS_PER_SESSION must be a number, 0 or more (0 allows no paid runs)")
		}
		sessionCredits = parsed
	}
	sessionRuns := defaultMaxRunsPerSession
	if raw := strings.TrimSpace(getenv("TEXAU_MCP_MAX_RUNS_PER_SESSION")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxMaxRunsPerSession {
			return Config{}, fmt.Errorf("TEXAU_MCP_MAX_RUNS_PER_SESSION must be an integer between 1 and %d", maxMaxRunsPerSession)
		}
		sessionRuns = parsed
	}

	importDir := strings.TrimSpace(getenv("TEXAU_MCP_IMPORT_DIR"))
	if importDir != "" {
		if !filepath.IsAbs(importDir) || isWindowsSpecialPath(importDir) {
			return Config{}, fmt.Errorf("TEXAU_MCP_IMPORT_DIR must be an absolute local folder path")
		}
		info, err := os.Stat(importDir)
		if err != nil || !info.IsDir() {
			return Config{}, fmt.Errorf("TEXAU_MCP_IMPORT_DIR must be an existing folder")
		}
		importDir = filepath.Clean(importDir)
		if tooBroadImportDir(importDir) {
			return Config{}, fmt.Errorf("TEXAU_MCP_IMPORT_DIR must be a folder for imports, not a file system root or your home folder")
		}
	}

	tokenFile := strings.TrimSpace(getenv("TEXAU_MCP_TOKEN_FILE"))
	if tokenFile == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return Config{}, fmt.Errorf("default token file: %w", err)
		}
		tokenFile = filepath.Join(dir, "texau", "token")
	}

	return Config{
		APIURL:            apiURL,
		WorkspaceID:       strings.TrimSpace(getenv("TEXAU_WORKSPACE_ID")),
		EnableWrites:      envTrue(writesRaw),
		AllowInsecureHTTP: envTrue(getenv("TEXAU_MCP_ALLOW_INSECURE_HTTP")),
		MaxCreditsPerRun:  maxCredits,
		MaxRowsPerRun:     maxRows,
		TokenFile:         tokenFile,

		AllowSideEffectActions: envTrue(getenv("TEXAU_MCP_ALLOW_SIDE_EFFECT_ACTIONS")),
		AllowAutoRun:           envTrue(getenv("TEXAU_MCP_ALLOW_AUTO_RUN")),
		ImportDir:              importDir,
		MaxCreditsPerSession:   &sessionCredits,
		MaxRunsPerSession:      sessionRuns,
	}, nil
}

// envTrue reports whether an opt-in is on: only the exact string "true" turns one on.
func envTrue(v string) bool {
	return v == "true"
}

// InsecureRemote reports whether APIURL is an unencrypted connection to a host
// that is not this machine. host is the URL hostname without a port.
// Loopback is localhost, 127.0.0.0/8, and ::1.
func (c Config) InsecureRemote() (host string, insecure bool) {
	u, err := url.Parse(c.APIURL)
	if err != nil {
		return "", false
	}
	host = u.Hostname()
	if !strings.EqualFold(u.Scheme, "http") {
		return host, false
	}
	if strings.EqualFold(host, "localhost") || isLoopbackHost(host) {
		return host, false
	}
	return host, true
}

// insecureTransportMessage explains why a password or token is not sent to host.
func insecureTransportMessage(host string) string {
	return "texau-mcp does not send your password or token over plain HTTP to another machine (" + host + "): " +
		"anyone on the network could copy it. Nothing was sent. Point TEXAU_API_URL at the server's https:// address. " +
		"Only on a network you trust, set TEXAU_MCP_ALLOW_INSECURE_HTTP=true to allow it"
}

// TransportError is the insecure_transport error when APIURL is plain HTTP to another machine
// and AllowInsecureHTTP is off, else nil.
func (c Config) TransportError() error {
	host, insecure := c.InsecureRemote()
	if !insecure || c.AllowInsecureHTTP {
		return nil
	}
	return &ToolError{Code: "insecure_transport", NotStarted: true, Message: insecureTransportMessage(host)}
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// tooBroadImportDir reports whether dir, after resolving links, is too broad to be the import
// folder: a file system root, the user's home folder or any folder that holds it (/home,
// /Users), or the home folder's own Downloads, Desktop or Documents folder, where browser and
// password-manager exports land. Only these exact names are checked: a renamed or translated
// Downloads folder is not recognized (documented).
func tooBroadImportDir(dir string) bool {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return true
	}
	real = filepath.Clean(real)
	if filepath.Dir(real) == real {
		return true
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	if h, err := filepath.EvalSymlinks(home); err == nil {
		home = h
	}
	home = filepath.Clean(home)
	if strings.EqualFold(home, real) || within(real, home) {
		return true
	}
	for _, name := range []string{"Downloads", "Desktop", "Documents"} {
		if strings.EqualFold(filepath.Join(home, name), real) {
			return true
		}
	}
	return false
}
