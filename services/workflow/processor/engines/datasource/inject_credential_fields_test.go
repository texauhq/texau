package datasource

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// makeReqWithMapping builds a minimal ExecutionRequest with the given InputMapping entries.
func makeReqWithMapping(entries map[string]string) *utils.ExecutionRequest {
	im := make(entities.FlexibleStringMap, len(entries))
	for k, v := range entries {
		im[k] = v
	}
	return &utils.ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: im,
			},
		},
	}
}

func TestInjectCredentialFields_InjectsLocationId(t *testing.T) {
	req := makeReqWithMapping(nil)
	authCreds := map[string]interface{}{"location_id": "loc_abc123"}

	injectCredentialFields(req, authCreds)

	require.NotNil(t, req.Node.ColumnConfig.InputMapping)
	assert.Equal(t, "loc_abc123", req.Node.ColumnConfig.InputMapping["locationId"])
}

func TestInjectCredentialFields_PreservesExistingEntries(t *testing.T) {
	req := makeReqWithMapping(map[string]string{
		"email": "user@example.com",
		"name":  "Alice",
	})
	authCreds := map[string]interface{}{"location_id": "loc_xyz"}

	injectCredentialFields(req, authCreds)

	assert.Equal(t, "loc_xyz", req.Node.ColumnConfig.InputMapping["locationId"])
	assert.Equal(t, "user@example.com", req.Node.ColumnConfig.InputMapping["email"])
	assert.Equal(t, "Alice", req.Node.ColumnConfig.InputMapping["name"])
}

func TestInjectCredentialFields_DoesNotMutateOriginalNode(t *testing.T) {
	// The original Node pointer must remain untouched so concurrent goroutines
	// sharing the same Node are not affected.
	originalNode := &entities.Node{
		ColumnConfig: &entities.ColumnConfig{
			InputMapping: entities.FlexibleStringMap{"email": "user@example.com"},
		},
	}
	originalColumnConfig := originalNode.ColumnConfig
	originalMapping := originalNode.ColumnConfig.InputMapping

	req := &utils.ExecutionRequest{Node: originalNode}
	authCreds := map[string]interface{}{"location_id": "loc_abc"}

	injectCredentialFields(req, authCreds)

	// req.Node must be a new pointer (cloned)
	assert.NotSame(t, originalNode, req.Node, "req.Node should be a clone, not the original pointer")
	assert.NotSame(t, originalColumnConfig, req.Node.ColumnConfig, "ColumnConfig should be cloned")

	// Original node must be untouched
	assert.NotContains(t, originalMapping, "locationId",
		"original InputMapping must not be modified (race condition guard)")
	assert.Equal(t, "user@example.com", originalMapping["email"])

	// Cloned node must have the injected value
	assert.Equal(t, "loc_abc", req.Node.ColumnConfig.InputMapping["locationId"])
}

func TestInjectCredentialFields_NilAuthCredentials(t *testing.T) {
	req := makeReqWithMapping(nil)
	originalNode := req.Node

	injectCredentialFields(req, nil)

	// Nothing should change
	assert.Same(t, originalNode, req.Node, "Node should not be replaced when authCredentials is nil")
}

func TestInjectCredentialFields_EmptyLocationId(t *testing.T) {
	req := makeReqWithMapping(nil)
	originalNode := req.Node
	authCreds := map[string]interface{}{"location_id": ""}

	injectCredentialFields(req, authCreds)

	// Empty string should not inject
	assert.Same(t, originalNode, req.Node, "Node should not be replaced when location_id is empty")
	assert.Empty(t, req.Node.ColumnConfig.InputMapping)
}

func TestInjectCredentialFields_MissingLocationIdKey(t *testing.T) {
	req := makeReqWithMapping(nil)
	originalNode := req.Node
	authCreds := map[string]interface{}{"access_token": "tok_123"} // no location_id

	injectCredentialFields(req, authCreds)

	assert.Same(t, originalNode, req.Node)
	assert.Empty(t, req.Node.ColumnConfig.InputMapping)
}

func TestInjectCredentialFields_NilNode(t *testing.T) {
	req := &utils.ExecutionRequest{Node: nil}
	authCreds := map[string]interface{}{"location_id": "loc_abc"}

	// Must not panic
	assert.NotPanics(t, func() {
		injectCredentialFields(req, authCreds)
	})
	assert.Nil(t, req.Node)
}

func TestInjectCredentialFields_NilColumnConfig(t *testing.T) {
	req := &utils.ExecutionRequest{
		Node: &entities.Node{ColumnConfig: nil},
	}
	authCreds := map[string]interface{}{"location_id": "loc_abc"}

	assert.NotPanics(t, func() {
		injectCredentialFields(req, authCreds)
	})
	assert.Nil(t, req.Node.ColumnConfig)
}

func TestInjectCredentialFields_NilInputMapping_IsInitialised(t *testing.T) {
	// ColumnConfig exists but InputMapping is nil — the helper must initialise it.
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{InputMapping: nil},
		},
	}
	authCreds := map[string]interface{}{"location_id": "loc_new"}

	injectCredentialFields(req, authCreds)

	require.NotNil(t, req.Node.ColumnConfig.InputMapping)
	assert.Equal(t, "loc_new", req.Node.ColumnConfig.InputMapping["locationId"])
}

func TestInjectCredentialFields_NonStringLocationId(t *testing.T) {
	// Non-string type assertion should be silently ignored.
	req := makeReqWithMapping(nil)
	originalNode := req.Node
	authCreds := map[string]interface{}{"location_id": 12345} // int, not string

	assert.NotPanics(t, func() {
		injectCredentialFields(req, authCreds)
	})
	assert.Same(t, originalNode, req.Node)
	assert.Empty(t, req.Node.ColumnConfig.InputMapping)
}
