package services

import (
	"sort"
	"strings"
	"unicode"
)

var tokenCanonicalMap = map[string]string{
	"e":            "email",
	"mail":         "email",
	"emailaddress": "email",
	"fname":        "firstname",
	"givenname":    "firstname",
	"lname":        "lastname",
	"surname":      "lastname",
	"familyname":   "lastname",
	"fullname":     "name",
	"organisation": "company",
	"organization": "company",
	"org":          "company",
	"business":     "company",
	"website":      "url",
	"web":          "url",
	"link":         "url",
	"linkedin":     "linkedin",
	"li":           "linkedin",
	"twitter":      "twitter",
	"x":            "twitter",
	"tel":          "phone",
	"telephone":    "phone",
	"mobile":       "phone",
	"cell":         "phone",
	"phonenumber":  "phone",
	"zipcode":      "postal",
	"postcode":     "postal",
	"postalcode":   "postal",
	"province":     "state",
	"countrycode":  "country",
	"userid":       "user",
	"companyname":  "company",
	"companyurl":   "url",
}

var tokenStopWords = map[string]struct{}{
	"work":      {},
	"personal":  {},
	"primary":   {},
	"secondary": {},
	"profile":   {},
	"address":   {},
	"field":     {},
	"value":     {},
	"data":      {},
	"info":      {},
	"detail":    {},
	"details":   {},
	"column":    {},
}

// calculateColumnNameScore returns a lexical similarity score in [0,1] using:
// - normalization/tokenization across snake_case/camelCase/space-separated names
// - canonical token mapping (e.g. mail->email, organisation->company)
// - token overlap, n-gram similarity, containment, and acronym checks
func calculateColumnNameScore(paramDisplayName, columnDisplayName string) float64 {
	return clamp01(calculateLexicalSimilarity(paramDisplayName, columnDisplayName))
}

func calculateLexicalSimilarity(left, right string) float64 {
	nl := normalizeIdentifier(left)
	nr := normalizeIdentifier(right)

	if nl == "" || nr == "" {
		return 0.0
	}
	if nl == nr {
		return 1.0
	}

	tokensL := canonicalTokens(nl)
	tokensR := canonicalTokens(nr)

	tokenScore := tokenJaccard(tokensL, tokensR)
	coverageScore := tokenCoverage(tokensL, tokensR)
	gramScore := diceCoefficient(charNGrams(compact(nl), 2), charNGrams(compact(nr), 2))
	containScore := containmentScore(nl, nr)
	acronymScore := acronymMatchScore(tokensL, tokensR)

	// Weighted lexical score.
	return clamp01(0.45*tokenScore + 0.2*coverageScore + 0.2*gramScore + 0.1*containScore + 0.05*acronymScore)
}

func normalizeIdentifier(input string) string {
	if input == "" {
		return ""
	}

	// Split camelCase / PascalCase boundaries first.
	runes := []rune(strings.TrimSpace(input))
	var b strings.Builder
	for i, r := range runes {
		if i > 0 {
			prev := runes[i-1]
			if unicode.IsUpper(r) && (unicode.IsLower(prev) || unicode.IsDigit(prev)) {
				b.WriteRune(' ')
			}
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(' ')
		}
	}

	return strings.Join(strings.Fields(b.String()), " ")
}

func canonicalTokens(normalized string) []string {
	fields := strings.Fields(normalized)
	if len(fields) == 0 {
		return nil
	}

	out := make([]string, 0, len(fields))
	for _, token := range fields {
		if canonical, ok := tokenCanonicalMap[token]; ok {
			if _, stop := tokenStopWords[canonical]; !stop {
				out = append(out, canonical)
			}
			continue
		}
		if _, stop := tokenStopWords[token]; stop {
			continue
		}
		out = append(out, token)
	}
	return uniqueStrings(out)
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v == "" {
			continue
		}
		if _, exists := seen[v]; exists {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func tokenJaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0.0
	}

	matchScore := fuzzyTokenMatchScore(a, b)
	union := float64(len(a)+len(b)) - matchScore

	if union <= 0 {
		return 0.0
	}
	return clamp01(matchScore / union)
}

func tokenCoverage(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0.0
	}

	shared := fuzzyTokenMatchScore(a, b)

	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	if minLen == 0 {
		return 0.0
	}
	return clamp01(shared / float64(minLen))
}

const fuzzyTokenThreshold = 0.74

type tokenPair struct {
	i     int
	j     int
	score float64
}

// fuzzyTokenMatchScore computes a soft one-to-one token alignment score.
// The returned value is capped to [0, min(len(a),len(b))] so downstream
// normalization (coverage/jaccard) remains bounded and stable.
// It supports both exact token matches and near matches (e.g. "linked" + "in" vs "linkedin")
// through dynamic token variants and subword similarity.
func fuzzyTokenMatchScore(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	aCandidates := tokenCandidates(a)
	bCandidates := tokenCandidates(b)

	pairs := make([]tokenPair, 0, len(aCandidates)*len(bCandidates))
	for i, left := range aCandidates {
		for j, right := range bCandidates {
			score := tokenSimilarity(left, right)
			if score >= fuzzyTokenThreshold {
				pairs = append(pairs, tokenPair{i: i, j: j, score: score})
			}
		}
	}

	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].score != pairs[j].score {
			return pairs[i].score > pairs[j].score
		}
		if pairs[i].i != pairs[j].i {
			return pairs[i].i < pairs[j].i
		}
		return pairs[i].j < pairs[j].j
	})

	usedA := make(map[int]struct{}, len(aCandidates))
	usedB := make(map[int]struct{}, len(bCandidates))
	total := 0.0
	for _, pair := range pairs {
		if _, exists := usedA[pair.i]; exists {
			continue
		}
		if _, exists := usedB[pair.j]; exists {
			continue
		}
		usedA[pair.i] = struct{}{}
		usedB[pair.j] = struct{}{}
		total += pair.score
	}

	maxAllowed := len(a)
	if len(b) < maxAllowed {
		maxAllowed = len(b)
	}
	if maxAllowed <= 0 {
		return 0
	}
	if total > float64(maxAllowed) {
		return float64(maxAllowed)
	}
	return total
}

func tokenCandidates(tokens []string) []string {
	if len(tokens) == 0 {
		return nil
	}

	base := uniqueStrings(tokens)
	expanded := make([]string, 0, len(base)*2)
	expanded = append(expanded, base...)

	// Dynamically add adjacent compound tokens to handle split/unsplit terms
	// such as "linked in" <-> "linkedin" without static edge-case rules.
	for i := 0; i < len(tokens)-1; i++ {
		left, right := tokens[i], tokens[i+1]
		if left == "" || right == "" {
			continue
		}
		compound := left + right
		if _, stop := tokenStopWords[compound]; stop {
			continue
		}
		if canonical, ok := tokenCanonicalMap[compound]; ok {
			expanded = append(expanded, canonical)
		} else {
			expanded = append(expanded, compound)
		}
	}

	return uniqueStrings(expanded)
}

func tokenSimilarity(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}

	levScore := normalizedLevenshtein(a, b)
	gramScore := diceCoefficient(charNGrams(a, 2), charNGrams(b, 2))
	containScore := containmentScore(a, b)

	return clamp01(0.5*levScore + 0.35*gramScore + 0.15*containScore)
}

func normalizedLevenshtein(a, b string) float64 {
	ra := []rune(a)
	rb := []rune(b)
	maxLen := len(ra)
	if len(rb) > maxLen {
		maxLen = len(rb)
	}
	if maxLen == 0 {
		return 1
	}

	dist := levenshteinDistance(ra, rb)
	return clamp01(1.0 - float64(dist)/float64(maxLen))
}

func levenshteinDistance(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}

	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}

			deletion := prev[j] + 1
			insertion := curr[j-1] + 1
			substitution := prev[j-1] + cost

			curr[j] = deletion
			if insertion < curr[j] {
				curr[j] = insertion
			}
			if substitution < curr[j] {
				curr[j] = substitution
			}
		}
		prev, curr = curr, prev
	}

	return prev[len(b)]
}

func compact(s string) string {
	return strings.ReplaceAll(s, " ", "")
}

func charNGrams(s string, n int) []string {
	if s == "" || n <= 0 {
		return nil
	}
	r := []rune(s)
	if len(r) < n {
		return []string{s}
	}
	grams := make([]string, 0, len(r)-n+1)
	for i := 0; i <= len(r)-n; i++ {
		grams = append(grams, string(r[i:i+n]))
	}
	return grams
}

func diceCoefficient(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0.0
	}

	counts := make(map[string]int, len(a))
	for _, gram := range a {
		counts[gram]++
	}

	matches := 0
	for _, gram := range b {
		if counts[gram] > 0 {
			matches++
			counts[gram]--
		}
	}

	return (2.0 * float64(matches)) / float64(len(a)+len(b))
}

func containmentScore(a, b string) float64 {
	if a == "" || b == "" {
		return 0.0
	}
	shorter, longer := a, b
	if len(a) > len(b) {
		shorter, longer = b, a
	}
	if len(shorter) < 3 {
		return 0.0
	}
	if strings.Contains(longer, shorter) {
		return float64(len(shorter)) / float64(len(longer))
	}
	return 0.0
}

func acronymMatchScore(tokensA, tokensB []string) float64 {
	if len(tokensA) < 2 || len(tokensB) < 2 {
		return 0.0
	}
	acronymA := acronym(tokensA)
	acronymB := acronym(tokensB)
	if acronymA != "" && acronymA == acronymB {
		return 1.0
	}
	return 0.0
}

func acronym(tokens []string) string {
	var b strings.Builder
	for _, token := range tokens {
		if token == "" {
			continue
		}
		r := []rune(token)
		if len(r) > 0 {
			b.WriteRune(r[0])
		}
	}
	return b.String()
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
