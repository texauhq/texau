package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type clayImporterStubService struct {
	services.Service
}

func (s *clayImporterStubService) PreviewClayImport(_ context.Context, req services.ClayTableImportRequest) (*services.ClayImportMappingResult, error) {
	return services.MapClayTableToTexAu(req)
}

func (s *clayImporterStubService) CompareCSVParity(ctx context.Context, sourceCSV, targetCSV []byte, opts services.CSVParityOptions) (*services.CSVParityReport, error) {
	if len(sourceCSV) == 0 || len(targetCSV) == 0 {
		return nil, errors.New("empty csv")
	}
	return services.CheckCSVParity(ctx, sourceCSV, targetCSV, opts)
}

func TestPreviewClayImport_Handler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &handler{
		service: &clayImporterStubService{},
		logger:  clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	// Valid request -> 200 OK
	body := `{"tableName":"Leads","columns":[{"name":"Email","type":"email"}]}`
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-1/imports/clay/preview", bytes.NewBufferString(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	h.PreviewClayImport(ctx)
	require.Equal(t, http.StatusOK, w.Code)

	var res services.ClayImportMappingResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.Equal(t, "Leads", res.TableName)
	require.Len(t, res.Columns, 1)
	assert.Equal(t, "static", res.Columns[0].ColumnType)

	// Empty columns -> 400 Bad Request with sanitized message
	w2 := httptest.NewRecorder()
	ctx2, _ := gin.CreateTestContext(w2)
	ctx2.Request = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-1/imports/clay/preview", bytes.NewBufferString(`{"tableName":"Empty","columns":[]}`))
	ctx2.Request.Header.Set("Content-Type", "application/json")
	h.PreviewClayImport(ctx2)
	assert.Equal(t, http.StatusBadRequest, w2.Code)
}

func TestCheckCSVParity_Handler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &handler{
		service: &clayImporterStubService{},
		logger:  clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	payload := `{"sourceCsv":"email,name\na@b.com,Alice","targetCsv":"email,name\na@b.com,Alice","keyColumn":"email","caseInsensitive":true}`
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-1/imports/csv-parity", bytes.NewBufferString(payload))
	ctx.Request.Header.Set("Content-Type", "application/json")
	h.CheckCSVParity(ctx)
	require.Equal(t, http.StatusOK, w.Code)

	var report services.CSVParityReport
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &report))
	assert.Equal(t, 1, report.MatchedRows)
	assert.Equal(t, 100.0, report.OverallParityPercent)
}
