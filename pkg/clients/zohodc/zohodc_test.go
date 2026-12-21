package zohodc

import "testing"

func TestAccountsServerAllowlist(t *testing.T) {
	for _, ok := range []string{"https://accounts.zoho.com", "https://accounts.zoho.eu/", "HTTPS://accounts.zoho.in", "https://accounts.zoho.com.au", "https://accounts.zohocloud.ca", "https://accounts.zoho.uk", "https://accounts.zoho.ae", "https://accounts.zoho.sg"} {
		if _, got := AccountsServer(ok); !got {
			t.Errorf("%q should be allowed", ok)
		}
	}
	for _, bad := range []string{"", "http://accounts.zoho.com", "https://evil.com", "https://accounts.zoho.com.evil.com", "https://accounts.zoho.com@evil.com", "https://evil.com/accounts.zoho.com", "https://accounts.zoho.com:8443", "https://accounts.zoho.com/oauth", "https://www.zohoapis.com"} {
		if v, got := AccountsServer(bad); got {
			t.Errorf("%q should be rejected, got %q", bad, v)
		}
	}
}

func TestAPIDomainAndRebase(t *testing.T) {
	if v, ok := APIDomain("https://www.zohoapis.eu"); !ok || v != "https://www.zohoapis.eu" {
		t.Fatalf("eu api domain: %q %v", v, ok)
	}
	if _, ok := APIDomain("https://www.zohoapis.eu.evil.com"); ok {
		t.Fatal("lookalike api domain accepted")
	}
	if v, _ := APIDomainFor("https://accounts.zoho.com.au"); v != "https://www.zohoapis.com.au" {
		t.Fatalf("got %q", v)
	}
	got, ok := Rebase("https://accounts.zoho.com/oauth/v2/token", "https://accounts.zoho.eu")
	if !ok || got != "https://accounts.zoho.eu/oauth/v2/token" {
		t.Fatalf("rebase: %q %v", got, ok)
	}
	if _, ok := Rebase("https://accounts.zoho.com/oauth/v2/token", "https://evil.com"); ok {
		t.Fatal("rebase onto non-zoho host accepted")
	}
}
