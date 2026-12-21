package engines

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestNewCatalogHTTPClient_PreservesZeroTimeout(t *testing.T) {
	directClient := NewCatalogHTTPClient(0, nil)
	require.NotNil(t, directClient)
	assert.Equal(t, time.Duration(0), directClient.Timeout)

	mockCfg := &entities.Config{
		AppEnv:            "development",
		QAMockProviderURL: "http://127.0.0.1:9900",
	}
	mockClient := NewCatalogHTTPClient(0, mockCfg)
	require.NotNil(t, mockClient)
	assert.Equal(t, time.Duration(0), mockClient.Timeout)

	nonzeroClient := NewCatalogHTTPClient(60*time.Second, mockCfg)
	require.NotNil(t, nonzeroClient)
	assert.Equal(t, 60*time.Second, nonzeroClient.Timeout)
}
