package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type keysetHandlerMock struct {
	services.Service
	called          bool
	cursorCreatedAt *time.Time
	cursorID        string
	limit           int
	resp            map[string]interface{}
}

func (m *keysetHandlerMock) GetTableDataKeyset(_ context.Context, _ string, _ string, cursorCreatedAt *time.Time, cursorID string, limit int) (map[string]interface{}, error) {
	m.called = true
	m.cursorCreatedAt = cursorCreatedAt
	m.cursorID = cursorID
	m.limit = limit
	return m.resp, nil
}

func TestGetTableData_KeysetCursorValidationAndDispatch(t *testing.T) {
	validID := "11111111-1111-1111-1111-111111111111"
	validTS := "2026-12-14T10:00:00Z"

	t.Run("rejects cursorCreatedAt without cursorId", func(t *testing.T) {
		mock := &keysetHandlerMock{}
		path := "/api/v1/tables/" + runTestTableID + "/data?cursorCreatedAt=" + validTS
		c, rec := newTemplateTenancyContext(t, http.MethodGet, path, nil)
		c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}}

		newTemplateTenancyHandler(mock).GetTableData(c)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.False(t, mock.called)
	})

	t.Run("rejects invalid cursorId UUID", func(t *testing.T) {
		mock := &keysetHandlerMock{}
		path := "/api/v1/tables/" + runTestTableID + "/data?cursorCreatedAt=" + validTS + "&cursorId=not-a-uuid"
		c, rec := newTemplateTenancyContext(t, http.MethodGet, path, nil)
		c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}}

		newTemplateTenancyHandler(mock).GetTableData(c)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.False(t, mock.called)
	})

	t.Run("rejects invalid cursorCreatedAt timestamp", func(t *testing.T) {
		mock := &keysetHandlerMock{}
		path := "/api/v1/tables/" + runTestTableID + "/data?cursorCreatedAt=bad-ts&cursorId=" + validID
		c, rec := newTemplateTenancyContext(t, http.MethodGet, path, nil)
		c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}}

		newTemplateTenancyHandler(mock).GetTableData(c)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.False(t, mock.called)
	})

	t.Run("dispatches valid keyset cursor to GetTableDataKeyset", func(t *testing.T) {
		mock := &keysetHandlerMock{
			resp: map[string]interface{}{
				"data": []map[string]interface{}{},
				"pagination": map[string]interface{}{
					"limit":               25,
					"hasMore":             true,
					"nextCursorCreatedAt": validTS,
					"nextCursorId":        validID,
				},
			},
		}
		path := "/api/v1/tables/" + runTestTableID + "/data?cursorCreatedAt=" + validTS + "&cursorId=" + validID + "&limit=25"
		c, rec := newTemplateTenancyContext(t, http.MethodGet, path, nil)
		c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}}

		newTemplateTenancyHandler(mock).GetTableData(c)
		require.Equal(t, http.StatusOK, rec.Code)
		require.True(t, mock.called)
		require.NotNil(t, mock.cursorCreatedAt)
		assert.Equal(t, validID, mock.cursorID)
		assert.Equal(t, 25, mock.limit)

		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		pag := body["pagination"].(map[string]interface{})
		assert.Equal(t, true, pag["hasMore"])
		assert.Equal(t, validID, pag["nextCursorId"])
	})
}
