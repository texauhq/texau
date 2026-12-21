package mcpbridge

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrNoToken is returned when the token file is missing or empty.
var ErrNoToken = errors.New("no token")

// ErrInsecureTokenFile is returned when the token file mode has any group or other bit set.
var ErrInsecureTokenFile = errors.New("insecure token file")

// ErrDamagedTokenFile is returned when the token file names a kind it does not hold.
var ErrDamagedTokenFile = errors.New("damaged token file")

// AuthKind says what the saved token is.
type AuthKind string

const (
	// AuthSession is a session token from texau-mcp login (email and password).
	AuthSession AuthKind = "session"
	// AuthAPIToken is a personal access token (txp_...) from texau-mcp login --token.
	AuthAPIToken AuthKind = "api_token"
)

// apiTokenKindLine starts a token file that holds a personal access token.
const apiTokenKindLine = "kind=api_token"

var apiTokenPattern = regexp.MustCompile(`^txp_[A-Za-z0-9_-]{43}$`)

// IsAPIToken reports whether s has the shape of a personal access token: txp_ and 43
// base64url characters.
func IsAPIToken(s string) bool {
	return apiTokenPattern.MatchString(s)
}

// Credential is the saved token, its kind, and the API URL it was checked against ("" in a
// file written before texau-mcp recorded it).
type Credential struct {
	Token  string
	Kind   AuthKind
	APIURL string
}

// ErrTokenOtherServer is returned when the saved token was checked against another API URL.
var ErrTokenOtherServer = errors.New("token for another server")

// ErrTokenNoServer is returned when the token file does not record its API URL.
var ErrTokenNoServer = errors.New("token file without a server")

// sameAPIURL reports whether two API URLs name the same server and path.
func sameAPIURL(a, b string) bool {
	norm := func(s string) string { return strings.ToLower(strings.TrimRight(strings.TrimSpace(s), "/")) }
	return a != "" && norm(a) == norm(b)
}

// TokenStore reads and writes the local session token or personal access token.
type TokenStore struct {
	Path string
}

// Save writes a session token to Path, after a line that records the API URL it came from.
func (t TokenStore) Save(token, apiURL string) error {
	return t.save("", token, apiURL)
}

// SaveAPIToken writes a personal access token to Path, after lines that record its kind and
// the API URL it was checked against. It refuses anything that is not shaped like one.
func (t TokenStore) SaveAPIToken(token, apiURL string) error {
	if !IsAPIToken(token) {
		return errors.New("not a personal access token")
	}
	return t.save(apiTokenKindLine+"\n", token, apiURL)
}

func (t TokenStore) save(kindLine, token, apiURL string) error {
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return errors.New("the token is empty or has a line break")
	}
	if apiURL == "" || strings.ContainsAny(apiURL, " \t\r\n") {
		return errors.New("the API URL is empty or has white space")
	}
	return t.write(kindLine + "url=" + apiURL + "\n" + token + "\n")
}

// write writes content to Path with mode 0600, creating the parent directory at 0700.
// The write is an atomic rename within that directory.
func (t TokenStore) write(content string) error {
	dir := filepath.Dir(t.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".token-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, t.Path); err != nil {
		return err
	}
	cleanup = false
	return os.Chmod(t.Path, 0o600)
}

// Load returns the saved token, of either kind.
func (t TokenStore) Load() (string, error) {
	cred, err := t.LoadCredential()
	return cred.Token, err
}

// LoadCredential returns the token, its kind and its API URL. It returns ErrNoToken when the
// file is missing or empty, ErrInsecureTokenFile when mode&0077 != 0, and ErrDamagedTokenFile
// when the file is not: optional "kind=api_token" and "url=..." lines, then one token line.
// A token shaped like a personal access token is one, whatever the file says.
func (t TokenStore) LoadCredential() (Credential, error) {
	raw, err := t.read()
	if err != nil {
		return Credential{}, err
	}
	var cred Credential
	seen := map[string]bool{}
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		key, value, isHeader := strings.Cut(line, "=")
		if i == len(lines)-1 {
			if isHeader && (key == "kind" || key == "url") || line == "" {
				return Credential{}, ErrDamagedTokenFile
			}
			cred.Token = line
			break
		}
		if !isHeader || seen[key] {
			return Credential{}, ErrDamagedTokenFile
		}
		seen[key] = true
		switch {
		case key == "kind" && line == apiTokenKindLine:
			cred.Kind = AuthAPIToken
		case key == "url" && value != "":
			cred.APIURL = value
		default:
			return Credential{}, ErrDamagedTokenFile
		}
	}
	switch {
	case cred.Kind == AuthAPIToken && !IsAPIToken(cred.Token):
		return Credential{}, ErrDamagedTokenFile
	case IsAPIToken(cred.Token):
		cred.Kind = AuthAPIToken
	default:
		cred.Kind = AuthSession
	}
	return cred, nil
}

// read returns the trimmed file content.
func (t TokenStore) read() (string, error) {
	info, err := os.Lstat(t.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", ErrNoToken
		}
		return "", err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", ErrInsecureTokenFile
	}

	raw, err := os.ReadFile(t.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", ErrNoToken
		}
		return "", err
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", ErrNoToken
	}
	return token, nil
}

// Delete removes the token file. It returns nil when the file is already missing.
func (t TokenStore) Delete() error {
	err := os.Remove(t.Path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
