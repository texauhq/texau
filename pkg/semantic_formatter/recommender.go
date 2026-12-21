package semantic_formatter

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	cohereHTTPClient = &http.Client{Timeout: 5 * time.Second}
	cohereEmbedURL   = "https://api.cohere.com/v2/embed"
	cohereRerankURL  = "https://api.cohere.com/v1/rerank"
)

// EmbeddingData represents semantic type embedding data
type EmbeddingData struct {
	Name      string    `json:"name"`
	Embedding []float64 `json:"embedding"`
	Examples  []string  `json:"examples,omitempty"`
}

//go:embed cohere_embeddings.json
var embeddedEmbeddingsData []byte

// LoadEmbeddings loads embeddings from the embedded cohere_embeddings.json file
// This is the preferred method as it doesn't require external file access
func LoadEmbeddings() ([]EmbeddingData, error) {
	var embeddings []EmbeddingData
	if err := json.Unmarshal(embeddedEmbeddingsData, &embeddings); err != nil {
		return nil, fmt.Errorf("failed to unmarshal embedded embeddings: %w", err)
	}
	return embeddings, nil
}

// LoadEmbeddingsFromFile loads embeddings from a JSON file
// This function is kept for backward compatibility but LoadEmbeddings() is preferred
func LoadEmbeddingsFromFile(filePath string) ([]EmbeddingData, error) {
	data, err := readFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read embeddings file: %w", err)
	}

	var embeddings []EmbeddingData
	if err := json.Unmarshal(data, &embeddings); err != nil {
		return nil, fmt.Errorf("failed to unmarshal embeddings: %w", err)
	}

	return embeddings, nil
}

// readFile reads a file using os.ReadFile
func readFile(filePath string) ([]byte, error) {
	return os.ReadFile(filePath)
}

// Recommendation represents a semantic type recommendation with scores
type Recommendation struct {
	SemanticType string  `json:"semanticType"`
	Confidence   float64 `json:"confidence"`
	NameScore    float64 `json:"nameScore"`
	DataScore    float64 `json:"dataScore"`
}

// RecommendSemanticType recommends semantic types based on column name and sample data
func RecommendSemanticType(
	ctx context.Context,
	apiKey string,
	embeddings []EmbeddingData,
	columnName string,
	sampleData []string,
	topK int,
	useRerank bool,
) ([]Recommendation, error) {
	if len(embeddings) == 0 {
		return nil, fmt.Errorf("no embeddings available")
	}

	// Compute name scores for all semantic types
	nameScores := make(map[string]float64)
	allTypes, err := GetAllSemanticTypes()
	if err != nil {
		return nil, fmt.Errorf("failed to get semantic types: %w", err)
	}

	for _, st := range allTypes {
		nameScores[st.Key] = computeNameScore(columnName, st)
	}

	// Compute data scores using embeddings
	dataScores, err := computeDataScore(ctx, apiKey, embeddings, columnName, sampleData)
	if err != nil {
		return nil, fmt.Errorf("failed to compute data scores: %w", err)
	}

	// Combine scores and create recommendations
	recommendations := make([]Recommendation, 0, len(embeddings))
	for _, emb := range embeddings {
		nameScore := nameScores[emb.Name]
		dataScore := dataScores[emb.Name]

		// Combined confidence score (weighted average: 40% name, 60% data)
		confidence := 0.4*nameScore + 0.6*dataScore

		recommendations = append(recommendations, Recommendation{
			SemanticType: emb.Name,
			Confidence:   confidence,
			NameScore:    nameScore,
			DataScore:    dataScore,
		})
	}

	// Sort by confidence (descending)
	sort.Slice(recommendations, func(i, j int) bool {
		return recommendations[i].Confidence > recommendations[j].Confidence
	})

	// Apply reranking if requested
	if useRerank && len(recommendations) > 0 {
		reranked, err := rerankTypes(ctx, apiKey, columnName, sampleData, embeddings, recommendations[:min(topK*2, len(recommendations))])
		if err != nil {
			// If reranking fails, continue with original recommendations
			// Log error but don't fail the entire operation
		} else {
			recommendations = reranked
		}
	}

	// Return top K
	if topK > len(recommendations) {
		topK = len(recommendations)
	}
	result := recommendations[:topK]

	// If the top recommendation has confidence < 0.5, recommend default semantic type based on data type
	if len(result) > 0 && result[0].Confidence < 0.5 {
		// Detect default semantic type based on sample data
		defaultType := detectDefaultSemanticType(sampleData)

		// Check if the default type is already in recommendations
		defaultIndex := -1
		for i, rec := range result {
			if rec.SemanticType == defaultType {
				defaultIndex = i
				break
			}
		}

		// Create default recommendation
		defaultRecommendation := Recommendation{
			SemanticType: defaultType,
			Confidence:   0.5, // Set to 0.5 as it's the fallback threshold
			NameScore:    0.0,
			DataScore:    0.0,
		}

		if defaultIndex >= 0 {
			// Remove existing default recommendation and add it first
			result = append(result[:defaultIndex], result[defaultIndex+1:]...)
		}
		// Prepend default type as first recommendation
		result = append([]Recommendation{defaultRecommendation}, result...)

		// Ensure we don't exceed topK
		if len(result) > topK {
			result = result[:topK]
		}
	}

	return result, nil
}

// ColumnQuery represents a column to be processed for semantic type recommendation
type ColumnQuery struct {
	ColumnName string
	SampleData []string
}

// BatchRecommendSemanticType recommends semantic types for multiple columns in batch
// Returns a map from column name to top K recommendations
func BatchRecommendSemanticType(
	ctx context.Context,
	apiKey string,
	embeddings []EmbeddingData,
	columnQueries []ColumnQuery,
	topK int,
	useRerank bool,
) (map[string][]Recommendation, error) {
	if len(embeddings) == 0 {
		return nil, fmt.Errorf("no embeddings available")
	}
	if len(columnQueries) == 0 {
		return nil, fmt.Errorf("no column queries provided")
	}

	batchResults := make(map[string][]Recommendation)

	// Get all semantic types for name scoring
	allTypes, err := GetAllSemanticTypes()
	if err != nil {
		return nil, fmt.Errorf("failed to get semantic types: %w", err)
	}

	// Prepare query texts for batch embedding
	queryTexts := make([]string, 0, len(columnQueries))
	validQueries := make([]ColumnQuery, 0, len(columnQueries))

	for _, cq := range columnQueries {
		if len(cq.SampleData) == 0 {
			continue
		}

		// Create query text from sample data (column name removed for better embedding)
		maxSamples := 5
		samples := selectSmartSamples(cq.SampleData, maxSamples)
		queryText := strings.Join(samples, " ")

		queryTexts = append(queryTexts, queryText)
		validQueries = append(validQueries, ColumnQuery{
			ColumnName: cq.ColumnName,
			SampleData: samples,
		})
	}

	if len(queryTexts) == 0 {
		return nil, fmt.Errorf("no valid column queries with sample data")
	}

	// Batch embed all queries at once
	queryEmbeddings, err := embedQueriesBatch(ctx, apiKey, queryTexts)
	if err != nil {
		return nil, fmt.Errorf("failed to batch embed queries: %w", err)
	}

	// Process each column
	for i, queryEmbedding := range queryEmbeddings {
		cq := validQueries[i]

		// Compute name scores for this column
		nameScores := make(map[string]float64)
		for _, st := range allTypes {
			nameScores[st.Key] = computeNameScore(cq.ColumnName, st)
		}

		// Compute data scores using the batch-embedded query
		dataScores := make(map[string]float64)
		for _, emb := range embeddings {
			if len(emb.Embedding) == 0 {
				dataScores[emb.Name] = 0.0
				continue
			}
			similarity := cosineSimilarity(queryEmbedding, emb.Embedding)
			dataScores[emb.Name] = math.Max(0, similarity)
		}

		// Combine scores and create recommendations
		recommendations := make([]Recommendation, 0, len(embeddings))
		for _, emb := range embeddings {
			nameScore := nameScores[emb.Name]
			dataScore := dataScores[emb.Name]

			// Combined confidence score (weighted average: 40% name, 60% data)
			confidence := 0.4*nameScore + 0.6*dataScore

			recommendations = append(recommendations, Recommendation{
				SemanticType: emb.Name,
				Confidence:   confidence,
				NameScore:    nameScore,
				DataScore:    dataScore,
			})
		}

		// Sort by confidence (descending)
		sort.Slice(recommendations, func(i, j int) bool {
			return recommendations[i].Confidence > recommendations[j].Confidence
		})

		// Apply reranking if requested
		if useRerank && len(recommendations) > 0 {
			reranked, err := rerankTypes(ctx, apiKey, cq.ColumnName, cq.SampleData, embeddings, recommendations[:min(topK*2, len(recommendations))])
			if err != nil {
				// If reranking fails, continue with original recommendations
			} else {
				recommendations = reranked
			}
		}

		// Return top K
		resultCount := topK
		if resultCount > len(recommendations) {
			resultCount = len(recommendations)
		}
		result := recommendations[:resultCount]

		// If the top recommendation has confidence < 0.5, recommend default semantic type based on data type
		if len(result) > 0 && result[0].Confidence < 0.5 {
			// Detect default semantic type based on sample data
			defaultType := detectDefaultSemanticType(cq.SampleData)

			// Check if the default type is already in recommendations
			defaultIndex := -1
			for i, rec := range result {
				if rec.SemanticType == defaultType {
					defaultIndex = i
					break
				}
			}

			// Create default recommendation
			defaultRecommendation := Recommendation{
				SemanticType: defaultType,
				Confidence:   0.5,
				NameScore:    0.0,
				DataScore:    0.0,
			}

			if defaultIndex >= 0 {
				result = append(result[:defaultIndex], result[defaultIndex+1:]...)
			}
			result = append([]Recommendation{defaultRecommendation}, result...)

			if len(result) > topK {
				result = result[:topK]
			}
		}

		// Store the top K recommendations for this column
		if len(result) > 0 {
			batchResults[cq.ColumnName] = result
		}
	}

	return batchResults, nil
}

// computeNameScore computes a score based on column name matching
func computeNameScore(columnName string, semanticType *SemanticType) float64 {
	normalizedColumn := normalizeText(columnName)
	if normalizedColumn == "" {
		return 0.0
	}

	// Exact match on key
	if strings.ToLower(semanticType.Key) == normalizedColumn {
		return 1.0
	}

	// Exact match on display name
	if strings.ToLower(semanticType.DisplayName) == normalizedColumn {
		return 0.95
	}

	// Check aliases
	for _, alias := range semanticType.Aliases {
		if strings.ToLower(alias) == normalizedColumn {
			return 0.9
		}
	}

	// Check if column name contains semantic type key
	if strings.Contains(normalizedColumn, strings.ToLower(semanticType.Key)) {
		return 0.75
	}

	// Check if semantic type key contains column name (for partial matches)
	if strings.Contains(strings.ToLower(semanticType.Key), normalizedColumn) {
		return 0.65
	}

	// Check aliases for substring matches
	for _, alias := range semanticType.Aliases {
		normalizedAlias := strings.ToLower(alias)
		if strings.Contains(normalizedColumn, normalizedAlias) || strings.Contains(normalizedAlias, normalizedColumn) {
			return 0.55
		}
	}

	// All semantic keys are <= 18 bytes, so similarity past 64 bytes cannot exceed 0.6.
	if len(normalizedColumn) > 64 {
		return 0.0
	}

	// Compute simple string similarity (Levenshtein-like)
	similarity := stringSimilarity(normalizedColumn, strings.ToLower(semanticType.Key))
	if similarity > 0.6 {
		return similarity * 0.4
	}

	return 0.0
}

// computeDataScore computes similarity scores using embeddings
func computeDataScore(
	ctx context.Context,
	apiKey string,
	embeddings []EmbeddingData,
	columnName string,
	sampleData []string,
) (map[string]float64, error) {
	if len(sampleData) == 0 {
		// If no sample data, return zero scores
		scores := make(map[string]float64)
		for _, emb := range embeddings {
			scores[emb.Name] = 0.0
		}
		return scores, nil
	}

	// Create query text from sample data (column name removed for better embedding)
	// Limit sample data to avoid very long queries, using smart selection for diversity
	maxSamples := 5
	sampleData = selectSmartSamples(sampleData, maxSamples)
	queryText := strings.Join(sampleData, " ")

	// Embed the query (already normalized by embedQuery)
	queryEmbedding, err := embedQuery(ctx, apiKey, queryText)
	if err != nil {
		return nil, fmt.Errorf("failed to embed query: %w", err)
	}

	// Compute cosine similarity with each semantic type embedding
	scores := make(map[string]float64)
	for _, emb := range embeddings {
		if len(emb.Embedding) == 0 {
			scores[emb.Name] = 0.0
			continue
		}
		similarity := cosineSimilarity(queryEmbedding, emb.Embedding)
		scores[emb.Name] = math.Max(0, similarity) // Ensure non-negative
	}

	return scores, nil
}

// embedQuery calls Cohere API to embed a query text
func embedQuery(ctx context.Context, apiKey, text string) ([]float64, error) {
	reqBody := map[string]interface{}{
		"model":      "embed-english-v3.0",
		"input_type": "search_query",
		"texts":      []string{text},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", cohereEmbedURL, bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := cohereHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("embed API error (status %d): %s", resp.StatusCode, string(body))
	}

	var embedResp struct {
		Embeddings struct {
			Float [][]float64 `json:"float"`
		} `json:"embeddings"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&embedResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(embedResp.Embeddings.Float) == 0 {
		return nil, fmt.Errorf("no embedding returned")
	}

	return l2Normalize(embedResp.Embeddings.Float[0]), nil
}

// embedQueriesBatch calls Cohere API to embed multiple query texts at once
func embedQueriesBatch(ctx context.Context, apiKey string, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, fmt.Errorf("no texts provided")
	}

	reqBody := map[string]interface{}{
		"model":      "embed-english-v3.0",
		"input_type": "search_query",
		"texts":      texts,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", cohereEmbedURL, bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := cohereHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("embed API error (status %d): %s", resp.StatusCode, string(body))
	}

	var embedResp struct {
		Embeddings struct {
			Float [][]float64 `json:"float"`
		} `json:"embeddings"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&embedResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(embedResp.Embeddings.Float) != len(texts) {
		return nil, fmt.Errorf("expected %d embeddings, got %d", len(texts), len(embedResp.Embeddings.Float))
	}

	// Normalize all embeddings
	normalized := make([][]float64, len(embedResp.Embeddings.Float))
	for i, emb := range embedResp.Embeddings.Float {
		normalized[i] = l2Normalize(emb)
	}

	return normalized, nil
}

// rerankTypes uses Cohere Rerank API to improve recommendation order
func rerankTypes(
	ctx context.Context,
	apiKey string,
	columnName string,
	sampleData []string,
	embeddings []EmbeddingData,
	candidates []Recommendation,
) ([]Recommendation, error) {
	if len(candidates) == 0 {
		return candidates, nil
	}

	// Create query from sample data (column name removed for better embedding)
	maxSamples := 3
	sampleData = selectSmartSamples(sampleData, maxSamples)
	query := strings.Join(sampleData, " ")

	// Create documents from candidates
	documents := make([]string, len(candidates))
	for i, cand := range candidates {
		// Find embedding for this semantic type to get examples
		var examples []string
		for _, emb := range embeddings {
			if emb.Name == cand.SemanticType {
				examples = emb.Examples
				break
			}
		}
		docText := fmt.Sprintf("type: %s", cand.SemanticType)
		if len(examples) > 0 {
			maxExamples := 3
			if len(examples) > maxExamples {
				examples = examples[:maxExamples]
			}
			docText += " | examples: " + strings.Join(examples, "; ")
		}
		documents[i] = docText
	}

	reqBody := map[string]interface{}{
		"model":     "rerank-v4.0-fast",
		"query":     query,
		"documents": documents,
		"top_n":     len(documents),
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal rerank request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", cohereRerankURL, bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create rerank request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := cohereHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute rerank request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("rerank API error (status %d): %s", resp.StatusCode, string(body))
	}

	var rerankResp struct {
		Results []struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
		} `json:"results"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&rerankResp); err != nil {
		return nil, fmt.Errorf("failed to decode rerank response: %w", err)
	}

	// Reorder candidates by rerank scores
	reranked := make([]Recommendation, 0, len(rerankResp.Results))
	for _, result := range rerankResp.Results {
		if result.Index >= 0 && result.Index < len(candidates) {
			cand := candidates[result.Index]
			cand.Confidence = result.RelevanceScore // Update confidence with rerank score
			reranked = append(reranked, cand)
		}
	}

	// Sort by rerank score (descending)
	sort.Slice(reranked, func(i, j int) bool {
		return reranked[i].Confidence > reranked[j].Confidence
	})

	return reranked, nil
}

// Helper functions

// l2Normalize normalizes a vector using L2 norm
func l2Normalize(v []float64) []float64 {
	var sum float64
	for _, x := range v {
		sum += x * x
	}
	norm := math.Sqrt(sum)
	if norm == 0 {
		return v
	}
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = x / norm
	}
	return out
}

// cosineSimilarity computes cosine similarity between two vectors.
// Optimized for pre-normalized vectors: stored embeddings are normalized during ingestion,
// and query embeddings are normalized before calling this function.
// For normalized vectors, cosine similarity = dot product (since ||a|| = ||b|| = 1.0).
// This function still works with non-normalized vectors but is optimized for the normalized case.
func cosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) {
		return 0.0
	}

	// Compute dot product
	var dot float64
	for i := range a {
		dot += a[i] * b[i]
	}

	// For pre-normalized vectors, dot product IS the cosine similarity
	// However, we still compute norms to handle edge cases and ensure correctness
	// if somehow non-normalized vectors are passed (backward compatibility)
	var na, nb float64
	for i := range a {
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}

	if na == 0 || nb == 0 {
		return 0.0
	}

	// For normalized vectors, this will be: dot / (1.0 * 1.0) = dot
	// But we compute it anyway for safety and backward compatibility
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// normalizeText normalizes text for comparison
func normalizeText(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

// stringSimilarity computes a simple similarity score between two strings
func stringSimilarity(s1, s2 string) float64 {
	if s1 == s2 {
		return 1.0
	}
	if len(s1) == 0 || len(s2) == 0 {
		return 0.0
	}

	// Simple longest common subsequence ratio
	lcs := longestCommonSubsequence(s1, s2)
	maxLen := float64(max(len(s1), len(s2)))
	return float64(lcs) / maxLen
}

const maxLCSInputBytes = 512

// longestCommonSubsequence computes LCS length using O(min(m, n)) space.
func longestCommonSubsequence(s1, s2 string) int {
	if len(s1) == 0 || len(s2) == 0 {
		return 0
	}
	if len(s1) > maxLCSInputBytes || len(s2) > maxLCSInputBytes {
		return 0
	}
	if len(s1) < len(s2) {
		s1, s2 = s2, s1
	}

	n := len(s2)
	prev := make([]int, n+1)
	curr := make([]int, n+1)

	for i := 1; i <= len(s1); i++ {
		for j := 1; j <= n; j++ {
			if s1[i-1] == s2[j-1] {
				curr[j] = prev[j-1] + 1
			} else {
				curr[j] = max(prev[j], curr[j-1])
			}
		}
		prev, curr = curr, prev
	}
	return prev[n]
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// max returns the maximum of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// selectSmartSamples intelligently selects diverse, representative samples from the input
// Optimized for typical use case: 10 samples -> 3-5 selected
// It filters out empty/invalid values, deduplicates, and selects samples that maximize diversity
func selectSmartSamples(samples []string, maxCount int) []string {
	if len(samples) == 0 || maxCount <= 0 {
		return []string{}
	}

	// Step 1: Filter and deduplicate in one pass (optimization: combine steps)
	seen := make(map[string]bool, len(samples))
	unique := make([]string, 0, len(samples))

	for _, s := range samples {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}

		lower := strings.ToLower(trimmed)
		if !seen[lower] {
			seen[lower] = true
			unique = append(unique, trimmed)
		}
	}

	if len(unique) <= maxCount {
		return unique
	}

	// Step 2: For small maxCount, use simpler diversity strategy
	// Pre-compute lengths and lowercase versions to avoid repeated calculations
	type sampleInfo struct {
		value  string
		lower  string
		length int
	}

	infos := make([]sampleInfo, len(unique))
	for i, s := range unique {
		infos[i] = sampleInfo{
			value:  s,
			lower:  strings.ToLower(s),
			length: len(s),
		}
	}

	// Sort by length for easier diversity selection
	sort.Slice(infos, func(i, j int) bool {
		return infos[i].length < infos[j].length
	})

	selected := make([]string, 0, maxCount)
	selectedSet := make(map[string]bool, maxCount)

	// Always include first sample
	selected = append(selected, infos[0].value)
	selectedSet[infos[0].lower] = true

	// For remaining selections, use length-based diversity (much faster than similarity)
	// Strategy: Pick samples from different length quartiles
	if len(infos) > 1 && len(selected) < maxCount {
		// Divide remaining samples into length-based groups
		remaining := infos[1:]
		groups := make([][]sampleInfo, 3) // Short, medium, long

		if len(remaining) > 0 {
			// Simple length-based grouping
			minLen := remaining[0].length
			maxLen := remaining[len(remaining)-1].length
			rangeLen := maxLen - minLen

			for _, info := range remaining {
				if selectedSet[info.lower] {
					continue
				}

				// Group by length percentile
				if rangeLen == 0 {
					groups[1] = append(groups[1], info) // All same length
				} else {
					percentile := float64(info.length-minLen) / float64(rangeLen)
					if percentile < 0.33 {
						groups[0] = append(groups[0], info) // Short
					} else if percentile < 0.67 {
						groups[1] = append(groups[1], info) // Medium
					} else {
						groups[2] = append(groups[2], info) // Long
					}
				}
			}

			// Select one from each group, round-robin style
			groupIdx := 0
			for len(selected) < maxCount {
				added := false
				for attempt := 0; attempt < len(groups); attempt++ {
					group := groups[groupIdx]
					if len(group) > 0 {
						// Take first from this group
						info := group[0]
						if !selectedSet[info.lower] {
							selected = append(selected, info.value)
							selectedSet[info.lower] = true
							// Remove from group
							groups[groupIdx] = group[1:]
							added = true
							break
						} else {
							// Remove already selected
							groups[groupIdx] = group[1:]
						}
					}
					groupIdx = (groupIdx + 1) % len(groups)
				}
				if !added {
					break // No more candidates
				}
			}
		}
	}

	// If still need more, just take remaining unique ones
	if len(selected) < maxCount {
		for _, info := range infos {
			if len(selected) >= maxCount {
				break
			}
			if !selectedSet[info.lower] {
				selected = append(selected, info.value)
				selectedSet[info.lower] = true
			}
		}
	}

	return selected
}

// detectDefaultSemanticType analyzes sample data to determine the default semantic type
// Returns "number" if the data is mostly numeric, "text" otherwise
func detectDefaultSemanticType(sampleData []string) string {
	if len(sampleData) == 0 {
		return "text" // Default to text if no data
	}

	// Count numeric vs non-numeric values
	numericCount := 0
	nonEmptyCount := 0

	for _, value := range sampleData {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue // Skip empty values
		}
		nonEmptyCount++

		// Try to parse as float64 (covers both integers and decimals)
		if _, err := strconv.ParseFloat(trimmed, 64); err == nil {
			numericCount++
		}
	}

	// If no non-empty values, default to text
	if nonEmptyCount == 0 {
		return "text"
	}

	// If more than 50% of non-empty values are numeric, recommend "number"
	// Otherwise, recommend "text"
	numericRatio := float64(numericCount) / float64(nonEmptyCount)
	if numericRatio > 0.5 {
		return "number"
	}

	return "text"
}
