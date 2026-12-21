package wsslug

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Workspace slugs name a workspace in app.texau.com/<slug>. They are unique across all workspaces.
const (
	Min = 3
	Max = 40

	Invalid  = "invalid"
	Reserved = "reserved"
	Taken    = "taken"
)

var (
	workspaceSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	nonSlugChars         = regexp.MustCompile(`[^a-z0-9]+`)
)

// reservedWorkspaceSlugs are top-level paths of the app (apps/app/app in texau-v3-fe) and of the
// web stack. A workspace URL sits at the root path, so a slug must never shadow one of them.
// The backfill migration db/migrations/0003_workspace_slug.sql carries the same list.
var reservedWorkspaceSlugs = map[string]bool{
	"about-you": true, "actions": true, "admin": true, "api": true, "app": true,
	"authenticateuser": true, "billing": true, "config": true, "create-workspace": true,
	"dashboard": true, "docs": true, "find-leads": true, "globaltemplates": true, "help": true,
	"invite": true, "landing": true, "login": true, "logout": true, "notifications": true,
	"oauth-status": true, "onboarding": true, "providers": true, "schedulers": true,
	"search": true, "select-workspace": true, "settings": true, "sign-in": true,
	"sign-up": true, "static": true, "status": true, "support": true, "template": true,
	"templates": true, "texau": true, "webhooks": true, "workbooks": true, "workspaces": true,
	"www": true, "next": true,
}

// From turns a workspace name into a slug: accents dropped, lowercase, runs of other
// characters become one hyphen, at most 40 characters. A result under 3 characters gets
// "-workspace" appended, so an empty name gives "workspace".
func From(name string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(name)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	s := trimSlug(strings.Trim(nonSlugChars.ReplaceAllString(b.String(), "-"), "-"), Max)
	if len(s) < Min {
		s = strings.Trim(s+"-workspace", "-")
	}
	return s
}

// WithSuffix returns base for n <= 1, else base shortened to fit and "-n" appended.
func WithSuffix(base string, n int) string {
	if n <= 1 {
		return base
	}
	suffix := "-" + strconv.Itoa(n)
	return trimSlug(base, Max-len(suffix)) + suffix
}

// Problem returns "" for a usable slug, else Invalid or Reserved.
// It does not look at the database, so it never returns Taken.
func Problem(slug string) string {
	if len(slug) < Min || len(slug) > Max || !workspaceSlugPattern.MatchString(slug) {
		return Invalid
	}
	if reservedWorkspaceSlugs[slug] {
		return Reserved
	}
	return ""
}

func trimSlug(s string, max int) string {
	if len(s) > max {
		s = s[:max]
	}
	return strings.TrimRight(s, "-")
}
