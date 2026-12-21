package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type tableDataServiceMock struct {
	services.Service
	err error
}

func (m *tableDataServiceMock) GetTableData(context.Context, string, string, int, int, map[string]interface{}, string, string, string) (map[string]interface{}, error) {
	return nil, m.err
}

func (m *tableDataServiceMock) GetTableDataKeyset(context.Context, string, string, *time.Time, string, int) (map[string]interface{}, error) {
	return nil, m.err
}

func TestGetTableData_ForeignTableIsNotFound(t *testing.T) {
	mock := &tableDataServiceMock{err: backendErrors.NewNotFoundError("table not found")}
	path := "/api/v1/tables/" + runTestTableID + "/data?page=1&limit=10"
	c, rec := newTemplateTenancyContext(t, http.MethodGet, path, nil)
	c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}}

	newTemplateTenancyHandler(mock).GetTableData(c)

	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "table not found")
}
