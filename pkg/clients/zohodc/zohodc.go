// Package zohodc resolves Zoho data-center hosts. Zoho keeps each account in one
// data center and tokens/API calls only work on that DC's hosts. Hosts that come from
// a callback query param or a token reply are only used when they are in this list.
package zohodc

import (
	"net/url"
	"strings"
)

// Defaults apply to connections made before the data center was stored (India only).
const (
	DefaultAccountsServer = "https://accounts.zoho.in"
	DefaultAPIDomain      = "https://www.zohoapis.in"
)

// accountsToAPI maps each accounts server host to its CRM API domain host.
// Accounts hosts follow https://accounts.zoho.com/oauth/serverinfo, plus China.
var accountsToAPI = map[string]string{
	"accounts.zoho.com":     "www.zohoapis.com",
	"accounts.zoho.eu":      "www.zohoapis.eu",
	"accounts.zoho.in":      "www.zohoapis.in",
	"accounts.zoho.com.au":  "www.zohoapis.com.au",
	"accounts.zoho.jp":      "www.zohoapis.jp",
	"accounts.zohocloud.ca": "www.zohoapis.ca",
	"accounts.zoho.sa":      "www.zohoapis.sa",
	"accounts.zoho.com.cn":  "www.zohoapis.com.cn",
	"accounts.zoho.uk":      "www.zohoapis.uk",
	"accounts.zoho.ae":      "www.zohoapis.ae",
	"accounts.zoho.sg":      "www.zohoapis.sg",
}

func normalize(raw string, allowed func(host string) bool) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return "", false
	}
	if p := strings.Trim(u.Path, "/"); p != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if !allowed(host) {
		return "", false
	}
	return "https://" + host, true
}

// AccountsServer returns the normalized accounts server URL, or false if raw is not a real Zoho host.
func AccountsServer(raw string) (string, bool) {
	return normalize(raw, func(h string) bool { _, ok := accountsToAPI[h]; return ok })
}

// APIDomain returns the normalized CRM API domain URL, or false if raw is not a real Zoho host.
func APIDomain(raw string) (string, bool) {
	return normalize(raw, func(h string) bool {
		for _, api := range accountsToAPI {
			if api == h {
				return true
			}
		}
		return false
	})
}

// APIDomainFor returns the API domain that belongs to a valid accounts server.
func APIDomainFor(accountsServer string) (string, bool) {
	as, ok := AccountsServer(accountsServer)
	if !ok {
		return "", false
	}
	u, _ := url.Parse(as)
	return "https://" + accountsToAPI[u.Hostname()], true
}

// Rebase swaps the scheme and host of endpoint for the accounts server, keeping path and query.
// It returns false when the accounts server is not an allowlisted Zoho host.
func Rebase(endpoint, accountsServer string) (string, bool) {
	as, ok := AccountsServer(accountsServer)
	if !ok {
		return "", false
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", false
	}
	b, _ := url.Parse(as)
	u.Scheme, u.Host = b.Scheme, b.Host
	return u.String(), true
}
