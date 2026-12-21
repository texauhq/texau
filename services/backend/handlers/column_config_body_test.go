package handlers

import (
	"database/sql/driver"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/testutil/fakepg"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

func bindColumnBody(t *testing.T, body string) (*requests.UpdateColumnRequest, error) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	var req requests.UpdateColumnRequest
	err := bindJSONRejectingDuplicateKeys(c, &req)
	return &req, err
}

func TestBindJSONRejectingDuplicateKeys_DuplicateConfigKeyRejected(t *testing.T) {
	_, err := bindColumnBody(t, `{"processorConfig":{"http_endpoint":{"url":"https://a.example"},"http_endpoint":{"url":"https://b.example"}}}`)
	require.Error(t, err)
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
	assert.Contains(t, err.Error(), "http_endpoint")
}

func TestBindJSONRejectingDuplicateKeys_ValidBodyBinds(t *testing.T) {
	req, err := bindColumnBody(t, `{"processorConfig":{"http_endpoint":{"url":"https://a.example"}}}`)
	require.NoError(t, err)
	assert.NotNil(t, req.ProcessorConfig["http_endpoint"])
}

// A viewer gets no static header value, also not one stored in clear under a variant key.
func TestToTableResponseForCaller_ViewerGetsNoPlaintextHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Loaded the way GetTableByIDWithColumns loads it: GORM postgres dialector, Preload.
	stored := []byte(`{"Http_Endpoint":{"url":"https://a.example","headers":{"Authorization":"secret-value"}}}`)
	db := fakepg.Open(t, func(q string) fakepg.Rows {
		if strings.Contains(q, `"TableColumn"`) {
			return fakepg.Rows{
				Columns: []string{"id", "tableInstanceId", "columnType", "processorConfig"},
				Data:    [][]driver.Value{{"col-1", "t-1", "processor", stored}},
			}
		}
		return fakepg.Rows{Columns: []string{"id"}, Data: [][]driver.Value{{"t-1"}}}
	})
	table := &models.TableInstance{}
	require.NoError(t, db.Preload("Columns").First(table).Error)
	h := &handler{config: &entities.Config{EncryptionKey: "0123456789abcdef0123456789abcdef"}}

	for _, role := range []string{"VIEWER", "EDITOR"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("membership_role", role)
		resp, ok := h.toTableResponseForCaller(c, table).(*responses.TableResponse)
		require.True(t, ok, role)
		require.Len(t, resp.Columns, 1)
		ep, ok2 := resp.Columns[0].ProcessorConfig["http_endpoint"].(map[string]interface{})
		require.True(t, ok2, role)
		headers := ep["headers"].(map[string]interface{})
		if role == "VIEWER" {
			assert.Equal(t, "__ENCRYPTED__", headers["Authorization"])
		} else {
			assert.Equal(t, "secret-value", headers["Authorization"], "editors see the stored value")
		}
	}
}

func TestBindJSONRejectingDuplicateKeys_CapsBodyAndValidates(t *testing.T) {
	big := `{"processorConfig":{"note":"` + strings.Repeat("x", int(columnConfigMaxBodyBytes)) + `"}}`
	_, err := bindColumnBody(t, big)
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)

	// struct validation still runs (actionId must be a uuid)
	_, err = bindColumnBody(t, `{"actionId":"not-a-uuid"}`)
	require.Error(t, err)

	// numbers out of float64 range do not hide a duplicate key
	_, err = bindColumnBody(t, `{"zzz":1e400,"processorConfig":{"url":"a","url":"b"}}`)
	require.ErrorAs(t, err, &domainErr)
}

// A token request's body was already read and checked for repeated keys by the auth
// middleware (middleware.CheckedJSONBody): the handler binds those bytes and does not read or
// scan the body again. The 4 MiB cap still applies.
func TestBindJSONRejectingDuplicateKeys_UsesBodyCheckedByMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader("this body was already consumed"))
	c.Set(middleware.CtxCheckedJSONBody, []byte(`{"displayName":"checked once"}`))
	var req requests.UpdateColumnRequest
	require.NoError(t, bindJSONRejectingDuplicateKeys(c, &req))
	require.NotNil(t, req.DisplayName)
	assert.Equal(t, "checked once", *req.DisplayName)

	c, _ = gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(""))
	c.Set(middleware.CtxCheckedJSONBody, []byte(`{"displayName":"`+strings.Repeat("a", int(columnConfigMaxBodyBytes))+`"}`))
	var big requests.UpdateColumnRequest
	var domainErr *backenderr.DomainError
	require.ErrorAs(t, bindJSONRejectingDuplicateKeys(c, &big), &domainErr, "the column route cap still applies to a token body")
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
}
