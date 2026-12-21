package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// runRichAPIService returns a fixed RunTable error. Other methods panic.
type runRichAPIService struct {
	services.Service
	err error
}

func (m *runRichAPIService) RunTable(ctx context.Context, tableID, userID, workspaceID string, req *requests.RunTableRequest) ([]map[string]interface{}, error) {
	return nil, m.err
}

func TestRunTable_RichAPINotConnected_Body(t *testing.T) {
	msg := "Connect your RichAPI key in Integrations to run enrichments."
	h := newTemplateTenancyHandler(&runRichAPIService{
		err: backenderr.NewRichAPINotConnectedError(),
	})
	c, rec := newRunTestContext(t, http.MethodPost, "/api/v1/tables/"+runTestTableID+"/run", map[string]interface{}{
		"organizationId": "11111111-1111-4111-8111-111111111111",
		"targetType":     "table",
		"jobType":        "manual",
	})

	h.RunTable(c)

	assert.Equal(t, http.StatusConflict, rec.Code)
	var got map[string]interface{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Equal(t, false, got["success"])
	assert.Equal(t, msg, got["error"])
	assert.Equal(t, msg, got["message"])
	assert.Equal(t, "RICHAPI_NOT_CONNECTED", got["code"])
}
