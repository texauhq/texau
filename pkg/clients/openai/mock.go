package openai

import "context"

// MockClient is a mock OpenAI client for testing
type MockClient struct {
	ChatCompletionFunc func(ctx context.Context, req ChatCompletionRequest) (*ChatCompletionResponse, error)
	EmbeddingFunc      func(ctx context.Context, texts []string) ([][]float32, error)
}

// CreateChatCompletion mocks chat completion
func (m *MockClient) CreateChatCompletion(ctx context.Context, req ChatCompletionRequest) (*ChatCompletionResponse, error) {
	if m.ChatCompletionFunc != nil {
		return m.ChatCompletionFunc(ctx, req)
	}
	return &ChatCompletionResponse{
		Choices: []struct {
			Index        int         `json:"index"`
			Message      ChatMessage `json:"message"`
			FinishReason string      `json:"finish_reason"`
		}{
			{
				Message: ChatMessage{
					Role:    "assistant",
					Content: `IF({{test}} == "true", "yes", "no")`,
				},
			},
		},
	}, nil
}

// CreateEmbedding mocks embedding generation
func (m *MockClient) CreateEmbedding(ctx context.Context, texts []string) ([][]float32, error) {
	if m.EmbeddingFunc != nil {
		return m.EmbeddingFunc(ctx, texts)
	}
	// Return dummy embeddings
	embeddings := make([][]float32, len(texts))
	for i := range texts {
		embeddings[i] = make([]float32, 1536)
		for j := range embeddings[i] {
			embeddings[i][j] = 0.1
		}
	}
	return embeddings, nil
}
