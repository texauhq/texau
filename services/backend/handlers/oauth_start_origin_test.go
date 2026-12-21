package handlers

import "testing"

func TestOAuthStartOriginAllowed(t *testing.T) {
	front := "https://app.example.com"
	cases := []struct {
		origin string
		cors   []string
		want   bool
	}{
		{"https://app.example.com", []string{"*"}, true},
		{"https://app.example.com/", nil, true},
		{"https://preview.example.com", []string{"https://preview.example.com"}, true},
		{"https://evil.example", []string{"*"}, false},
		{"", nil, false},
		{"null", []string{"*"}, false},
	}
	for _, c := range cases {
		if got := oauthStartOriginAllowed(c.origin, front, c.cors); got != c.want {
			t.Errorf("origin %q cors %v: got %v, want %v", c.origin, c.cors, got, c.want)
		}
	}
}
