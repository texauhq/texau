package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type dataHygieneServiceFake struct {
	services.Service
	lastUserID string
	entries    []services.SuppressionEntryInput
	dedupeReq  services.DedupeTableRequest
	restored   string
	removedID  string
}

func (f *dataHygieneServiceFake) ListDeletedTableColumns(_ context.Context, _, _ string) ([]models.TableColumn, error) {
	return []models.TableColumn{{ID: "019aa605-0000-7000-8000-000000000011", DisplayName: "Email"}}, nil
}

func (f *dataHygieneServiceFake) RestoreTableColumn(_ context.Context, _, _, colID string) (*models.TableColumn, error) {
	f.restored = colID
	return &models.TableColumn{ID: colID, DisplayName: "Email"}, nil
}

func (f *dataHygieneServiceFake) DedupeTable(_ context.Context, req services.DedupeTableRequest) (*services.DedupeTableResult, error) {
	f.dedupeReq = req
	return &services.DedupeTableResult{TotalRows: 3, DuplicateGroups: 1}, nil
}

func (f *dataHygieneServiceFake) ListSuppressionEntries(_ context.Context, _, _ string) ([]models.SuppressionList, error) {
	return []models.SuppressionList{{ID: "e1", Kind: "email", Value: "a@example.com"}}, nil
}

func (f *dataHygieneServiceFake) AddSuppressionEntries(_ context.Context, _, userID string, entries []services.SuppressionEntryInput) error {
	f.lastUserID = userID
	f.entries = entries
	return nil
}

func (f *dataHygieneServiceFake) RemoveSuppressionEntry(_ context.Context, _, entryID string) error {
	f.removedID = entryID
	return nil
}

func TestDataHygieneHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	wsID := "019aa605-0000-7000-8000-000000000001"
	tblID := "019aa605-0000-7000-8000-000000000002"
	colID := "019aa605-0000-7000-8000-000000000003"
	entryID := "019aa605-0000-7000-8000-000000000004"

	svc := &dataHygieneServiceFake{}
	h := &handler{service: svc}

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", "user-from-ctx")
		c.Next()
	})
	r.GET("/workspaces/:workspaceId/tables/:tableId/columns/deleted", h.ListDeletedTableColumns)
	r.POST("/workspaces/:workspaceId/tables/:tableId/column/:columnId/restore", h.RestoreTableColumn)
	r.POST("/workspaces/:workspaceId/tables/:tableId/dedupe", h.DedupeTable)
	r.GET("/workspaces/:workspaceId/suppression-list", h.ListSuppressionEntries)
	r.POST("/workspaces/:workspaceId/suppression-list", h.AddSuppressionEntries)
	r.DELETE("/workspaces/:workspaceId/suppression-list/:entryId", h.RemoveSuppressionEntry)

	// 1. AddSuppressionEntries reads user_id from Gin context
	body, _ := json.Marshal(map[string]interface{}{
		"entries": []map[string]string{{"kind": "email", "value": "x@example.com"}},
	})
	req := httptest.NewRequest(http.MethodPost, "/workspaces/"+wsID+"/suppression-list", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "user-from-ctx", svc.lastUserID)
	require.Len(t, svc.entries, 1)

	// 2. ListDeletedTableColumns
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/workspaces/"+wsID+"/tables/"+tblID+"/columns/deleted", nil))
	require.Equal(t, http.StatusOK, w.Code)

	// 3. RestoreTableColumn
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/workspaces/"+wsID+"/tables/"+tblID+"/column/"+colID+"/restore", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, colID, svc.restored)

	// 4. DedupeTable
	dedupeBody, _ := json.Marshal(map[string]string{"keyColumnId": colID, "strategy": "merge_non_empty"})
	req = httptest.NewRequest(http.MethodPost, "/workspaces/"+wsID+"/tables/"+tblID+"/dedupe", bytes.NewReader(dedupeBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, services.DedupeMergeNonEmpty, svc.dedupeReq.Strategy)

	// 5. RemoveSuppressionEntry
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/workspaces/"+wsID+"/suppression-list/"+entryID, nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, entryID, svc.removedID)
}
