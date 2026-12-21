package services

import (
	"net"
	"net/http"
	"testing"
)

func TestIsPrivateIPBlocksTranslationPrefixes(t *testing.T) {
	for _, s := range []string{"64:ff9b::a9fe:a9fe", "64:ff9b::7f00:1", "64:ff9b:1::a00:1", "::127.0.0.1", "198.18.0.1"} {
		if !isPrivateIP(net.ParseIP(s)) {
			t.Errorf("%s must be blocked", s)
		}
	}
	if isPrivateIP(net.ParseIP("8.8.8.8")) {
		t.Error("8.8.8.8 must be allowed")
	}
}

func TestStripCredentialsOnCrossHostRedirect(t *testing.T) {
	orig, _ := http.NewRequest("GET", "https://a.example/x", nil)
	r, _ := http.NewRequest("GET", "https://b.example/y", nil)
	r.Header.Set("X-Api-Key", "secret")
	if err := stripCredentialsOnCrossHostRedirect(r, []*http.Request{orig}); err != nil {
		t.Fatal(err)
	}
	if r.Header.Get("X-Api-Key") != "" {
		t.Error("custom header must be stripped on cross-host redirect")
	}
	d, _ := http.NewRequest("GET", "http://a.example/y", nil)
	if stripCredentialsOnCrossHostRedirect(d, []*http.Request{orig}) == nil {
		t.Error("https to http must be blocked")
	}
}
