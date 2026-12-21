package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

func TestResolveAIProviderAPIKey_MissingKeyIsClientError(t *testing.T) {
	s := &service{}
	_, err := s.resolveAIProviderAPIKey(context.Background(), "ws", "openrouter")
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, backenderr.CodeAIKeyNotConnected, domainErr.Code)
	assert.Equal(t, http.StatusConflict, domainErr.StatusCode)
	assert.Contains(t, domainErr.Message, "OpenRouter")
}
