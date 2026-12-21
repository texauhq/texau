package ssrf

import (
	"net"
	"net/http"
	"testing"
)

func TestIsIPAllowedBlocksTranslationPrefixes(t *testing.T) {
	for _, s := range []string{"64:ff9b::a9fe:a9fe", "64:ff9b:1::a00:1", "::127.0.0.1", "fec0::1", "100::1", "198.18.0.1"} {
		if IsIPAllowed(net.ParseIP(s)) {
			t.Errorf("%s must be blocked", s)
		}
	}
	if !IsIPAllowed(net.ParseIP("8.8.8.8")) {
		t.Error("8.8.8.8 must be allowed")
	}
}

func TestCheckRedirectPolicy(t *testing.T) {
	orig, _ := http.NewRequest("POST", "https://a.example/x", nil)
	mk := func(method, url string) *http.Request {
		r, _ := http.NewRequest(method, url, nil)
		r.Header.Set("X-Api-Key", "secret")
		r.Header.Set("Accept", "application/json")
		return r
	}
	via := []*http.Request{orig}
	r := mk("GET", "https://b.example/y")
	if err := CheckRedirectPolicy(r, via); err != nil {
		t.Fatal(err)
	}
	if r.Header.Get("X-Api-Key") != "" || r.Header.Get("Accept") == "" {
		t.Errorf("cross-host redirect must drop custom headers only: %v", r.Header)
	}
	if CheckRedirectPolicy(mk("POST", "https://b.example/y"), via) == nil {
		t.Error("cross-host POST redirect must be blocked")
	}
	if CheckRedirectPolicy(mk("GET", "http://a.example/y"), via) == nil {
		t.Error("https to http must be blocked")
	}
	same := mk("GET", "https://a.example/z")
	if CheckRedirectPolicy(same, via) != nil || same.Header.Get("X-Api-Key") == "" {
		t.Error("same-host redirect must keep headers")
	}
}
