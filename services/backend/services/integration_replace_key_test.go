package services

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestStoredAPIKey(t *testing.T) {
	plain := &models.ActionPackage{ID: "pkg-1"}
	got, err := storedAPIKey(plain, map[string]string{"api_key": "k1"})
	require.NoError(t, err)
	require.Equal(t, "k1", got)

	got, err = storedAPIKey(plain, map[string]string{"api_token": "t1"})
	require.NoError(t, err)
	require.Equal(t, "t1", got)

	_, err = storedAPIKey(plain, map[string]string{})
	require.EqualError(t, err, "API key is required")

	lemlist := &models.ActionPackage{ID: "019d9ad4-3eb0-78eb-9081-afa792bea305"}
	got, err = storedAPIKey(lemlist, map[string]string{"api_key": "k1"})
	require.NoError(t, err)
	require.Equal(t, "Basic Omsx", got) // base64(":k1")
}
