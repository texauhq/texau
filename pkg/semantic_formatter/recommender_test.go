package semantic_formatter

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCohereHTTPClient_Has5SecondTimeout(t *testing.T) {
	if cohereHTTPClient == nil {
		t.Fatal("cohereHTTPClient must not be nil")
	}
	if cohereHTTPClient.Timeout != 5*time.Second {
		t.Fatalf("cohereHTTPClient.Timeout = %v, want 5s", cohereHTTPClient.Timeout)
	}
}

func TestRecommendSemanticType_RespectsContextTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	origURL := cohereEmbedURL
	cohereEmbedURL = srv.URL
	defer func() { cohereEmbedURL = origURL }()

	embeddings := []EmbeddingData{
		{Name: "email", Embedding: []float64{1, 0, 0}},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := RecommendSemanticType(ctx, "test-key", embeddings, "Email", []string{"a@b.com"}, 3, false)
	if err == nil {
		t.Fatal("expected context deadline error, got nil")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded in error chain, got %v", err)
	}
}

func TestBatchRecommendSemanticType_RespectsContextTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	origURL := cohereEmbedURL
	cohereEmbedURL = srv.URL
	defer func() { cohereEmbedURL = origURL }()

	embeddings := []EmbeddingData{
		{Name: "email", Embedding: []float64{1, 0, 0}},
	}
	queries := []ColumnQuery{
		{ColumnName: "Email", SampleData: []string{"a@b.com"}},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := BatchRecommendSemanticType(ctx, "test-key", embeddings, queries, 3, false)
	if err == nil {
		t.Fatal("expected context deadline error, got nil")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded in error chain, got %v", err)
	}
}

func TestLongestCommonSubsequence_Correctness(t *testing.T) {
	cases := []struct {
		s1, s2 string
		want   int
	}{
		{"", "", 0},
		{"abc", "", 0},
		{"", "abc", 0},
		{"abc", "abc", 3},
		{"abcde", "ace", 3},
		{"ace", "abcde", 3},
		{"email_address", "email", 5},
		{"first_name", "last_name", 7},
		{"abcdef", "fbdam", 2},
		{"AGGTAB", "GXTXAYB", 4},
		{strings.Repeat("a", 512), strings.Repeat("a", 512), 512},
	}

	for _, tc := range cases {
		if got := longestCommonSubsequence(tc.s1, tc.s2); got != tc.want {
			t.Errorf("longestCommonSubsequence(%q, %q) = %d, want %d", tc.s1, tc.s2, got, tc.want)
		}
	}
}

func TestLongestCommonSubsequence_OversizedInputs(t *testing.T) {
	big := strings.Repeat("a", 4*1024*1024)
	overLimit := strings.Repeat("a", 513)

	start := time.Now()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	if got := longestCommonSubsequence(big, "email"); got != 0 {
		t.Fatalf("longestCommonSubsequence(4MiB, email) = %d, want 0", got)
	}
	if got := longestCommonSubsequence("email", big); got != 0 {
		t.Fatalf("longestCommonSubsequence(email, 4MiB) = %d, want 0", got)
	}
	if got := longestCommonSubsequence(overLimit, overLimit); got != 0 {
		t.Fatalf("longestCommonSubsequence(513, 513) = %d, want 0", got)
	}

	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)

	if elapsed > 10*time.Millisecond {
		t.Fatalf("longestCommonSubsequence on oversized input took %v, want < 10ms", elapsed)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64*1024 {
		t.Fatalf("longestCommonSubsequence allocated %d bytes on oversized input, want <= 64 KiB", allocated)
	}
}

func TestComputeNameScore_MultiMegabyteHeader(t *testing.T) {
	bigHeader := strings.Repeat("x", 4*1024*1024)
	st := &SemanticType{
		Key:         "email_address",
		DisplayName: "Email Address",
		Aliases:     []string{"email", "e-mail"},
	}

	start := time.Now()
	score := computeNameScore(bigHeader, st)
	elapsed := time.Since(start)

	if score != 0.0 {
		t.Fatalf("computeNameScore(4MiB) = %v, want 0.0", score)
	}
	if elapsed > 10*time.Millisecond {
		t.Fatalf("computeNameScore(4MiB) took %v, want < 10ms", elapsed)
	}

	// Column > 64 bytes that does not contain key/alias should return 0.0 without LCS
	longHeader := strings.Repeat("z", 65)
	if got := computeNameScore(longHeader, st); got != 0.0 {
		t.Fatalf("computeNameScore(65B non-match) = %v, want 0.0", got)
	}

	// Normal fuzzy match <= 64 bytes still uses stringSimilarity
	if got := computeNameScore("email_addres", st); got <= 0.0 {
		t.Fatalf("computeNameScore(fuzzy match) = %v, want > 0.0", got)
	}
}
