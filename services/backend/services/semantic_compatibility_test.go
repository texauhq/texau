package services

import "testing"

func TestCalculateColumnNameScore(t *testing.T) {
	tests := []struct {
		name       string
		paramLabel string
		colLabel   string
		min        float64
		max        float64
	}{
		{
			name:       "exact match via label",
			paramLabel: "First Name",
			colLabel:   "First Name",
			min:        0.99,
			max:        1.0,
		},
		{
			name:       "case and punctuation normalization",
			paramLabel: "FIRST-NAME!!",
			colLabel:   "first name",
			min:        0.90,
			max:        1.0,
		},
		{
			name:       "camel case normalization",
			paramLabel: "CompanyLinkedinUrl",
			colLabel:   "company linkedin url",
			min:        0.80,
			max:        1.0,
		},
		{
			name:       "synonym and delimiter normalization",
			paramLabel: "Work Email",
			colLabel:   "Email Address",
			min:        0.40,
			max:        1.0,
		},
		{
			name:       "organization synonym normalization",
			paramLabel: "Organisation Website",
			colLabel:   "Company URL",
			min:        0.45,
			max:        1.0,
		},
		{
			name:       "camel and token overlap",
			paramLabel: "Company LinkedIn URL",
			colLabel:   "LinkedIn Profile",
			min:        0.45,
			max:        1.0,
		},
		{
			name:       "split versus unsplit token should still match",
			paramLabel: "Linked In Profile URL",
			colLabel:   "Linkedin",
			min:        0.45,
			max:        1.0,
		},
		{
			name:       "containment style match",
			paramLabel: "Linkedin",
			colLabel:   "Linkedin Profile URL",
			min:        0.45,
			max:        1.0,
		},
		{
			name:       "acronym alignment",
			paramLabel: "Chief Executive Officer",
			colLabel:   "C E O",
			min:        0.05,
			max:        1.0,
		},
		{
			name:       "empty left label",
			paramLabel: "",
			colLabel:   "Email",
			min:        0.0,
			max:        0.0,
		},
		{
			name:       "empty right label",
			paramLabel: "Email",
			colLabel:   "",
			min:        0.0,
			max:        0.0,
		},
		{
			name:       "unrelated fields remain low",
			paramLabel: "Twitter Handle",
			colLabel:   "Annual Revenue",
			min:        0.0,
			max:        0.30,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score := calculateColumnNameScore(tt.paramLabel, tt.colLabel)
			if score < tt.min || score > tt.max {
				t.Fatalf("score=%f not in range [%f, %f]", score, tt.min, tt.max)
			}
		})
	}
}

func TestFuzzyTokenMatchScore(t *testing.T) {
	tests := []struct {
		name string
		a    []string
		b    []string
		min  float64
		max  float64
	}{
		{
			name: "exact token overlap",
			a:    []string{"email"},
			b:    []string{"email"},
			min:  0.99,
			max:  1.0,
		},
		{
			name: "split and unsplit token overlap",
			a:    []string{"linked", "in", "url"},
			b:    []string{"linkedin"},
			min:  0.70,
			max:  1.0,
		},
		{
			name: "no meaningful overlap",
			a:    []string{"twitter", "handle"},
			b:    []string{"annual", "revenue"},
			min:  0.0,
			max:  0.30,
		},
		{
			name: "empty left token list",
			a:    []string{},
			b:    []string{"linkedin"},
			min:  0.0,
			max:  0.0,
		},
		{
			name: "empty right token list",
			a:    []string{"linkedin"},
			b:    []string{},
			min:  0.0,
			max:  0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score := fuzzyTokenMatchScore(tt.a, tt.b)
			if score < tt.min || score > tt.max {
				t.Fatalf("fuzzyTokenMatchScore=%f not in range [%f, %f]", score, tt.min, tt.max)
			}
		})
	}
}

func TestTokenCandidates_AddsAdjacentCompound(t *testing.T) {
	candidates := tokenCandidates([]string{"linked", "in", "url"})
	found := false
	for _, c := range candidates {
		if c == "linkedin" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected tokenCandidates to include adjacent compound token 'linkedin', got %+v", candidates)
	}
}

func TestTokenScoresAreBounded(t *testing.T) {
	a := []string{"linked", "in", "url"}
	b := []string{"linkedin", "url"}

	jaccard := tokenJaccard(a, b)
	coverage := tokenCoverage(a, b)

	if jaccard < 0 || jaccard > 1 {
		t.Fatalf("expected tokenJaccard in [0,1], got %f", jaccard)
	}
	if coverage < 0 || coverage > 1 {
		t.Fatalf("expected tokenCoverage in [0,1], got %f", coverage)
	}
}
