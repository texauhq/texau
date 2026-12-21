package wsslug

import "testing"

func TestFrom(t *testing.T) {
	for in, want := range map[string]string{
		"Crème Brûlée Co.": "creme-brulee-co",
		"  Acme  Inc ":     "acme-inc",
		"!!!":              "workspace",
		"AB":               "ab-workspace",
		"Settings":         "settings", // reserved; the caller adds a suffix
		"A very long workspace name that goes on and on": "a-very-long-workspace-name-that-goes-on",
	} {
		if got := From(in); got != want {
			t.Fatalf("From(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWithSuffix(t *testing.T) {
	long := "a-very-long-workspace-name-that-goes-on"
	for _, tc := range []struct {
		base string
		n    int
		want string
	}{
		{"acme", 1, "acme"},
		{"acme", 2, "acme-2"},
		{long, 12, "a-very-long-workspace-name-that-goes-12"},
	} {
		if got := WithSuffix(tc.base, tc.n); got != tc.want || len(got) > Max {
			t.Fatalf("WithSuffix(%q, %d) = %q, want %q", tc.base, tc.n, got, tc.want)
		}
	}
}

func TestProblem(t *testing.T) {
	for slug, want := range map[string]string{
		"acme":     "",
		"acme-2":   "",
		"ab":       Invalid,
		"Acme":     Invalid,
		"-acme":    Invalid,
		"acme--co": Invalid,
		"settings": Reserved,
		"sign-in":  Reserved,
		"a-very-long-slug-that-is-more-than-forty-chars": Invalid,
	} {
		if got := Problem(slug); got != want {
			t.Fatalf("Problem(%q) = %q, want %q", slug, got, want)
		}
	}
}
