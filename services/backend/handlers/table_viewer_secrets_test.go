package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

type tableViewerSecretMockService struct {
	services.Service
	encKey string
	table  *models.TableInstance
	col    *models.TableColumn
}

func (m *tableViewerSecretMockService) GetTableByIDWithFlags(_ context.Context, _, _ string) (*models.TableInstance, error) {
	return m.table, nil
}

func (m *tableViewerSecretMockService) GetTableColumnConfig(ctx context.Context, _, _, _ string) (*models.TableColumn, error) {
	// Clone column processor config like DB load so handler role propagation is exercised.
	raw, _ := json.Marshal(m.col.ProcessorConfig)
	var cfgMap map[string]interface{}
	_ = json.Unmarshal(raw, &cfgMap)
	cloned := *m.col
	cloned.ProcessorConfig = cfgMap

	role, _ := ctx.Value(contextkeys.WorkspaceRole).(string)
	if role == string(models.WorkspaceRoleEditor) || role == string(models.WorkspaceRoleAdmin) || role == string(models.WorkspaceRoleOwner) {
		httpEp := cfgMap["http_endpoint"].(map[string]interface{})
		headers := httpEp["headers"].(map[string]interface{})
		for k, v := range headers {
			if s, ok := v.(string); ok {
				if dec, err := utils.Decrypt(s, m.encKey); err == nil {
					headers[k] = dec
				}
			}
		}
	}
	return &cloned, nil
}

func TestGetTable_MasksHTTPHeadersAndOutConfigSecretsForViewer_AllowsEditor(t *testing.T) {
	const (
		encKey  = "0123456789abcdef0123456789abcdef"
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)
	ciphertext, err := utils.Encrypt("Bearer top-secret-api-key", encKey)
	require.NoError(t, err)

	colHTTP := models.TableColumn{
		ID:         "33333333-3333-4333-8333-333333333333",
		ColumnName: "http_col",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":    "https://api.example.com/enrich",
				"method": "POST",
				"headers": map[string]interface{}{
					"Authorization": ciphertext,
				},
			},
		},
	}
	colOut := models.TableColumn{
		ID:         "44444444-4444-4444-8444-444444444444",
		ColumnName: "out_col",
		ColumnType: "out",
		OutConfig: map[string]interface{}{
			"webhookId": "wh-1",
			"type":      "OUTGOING",
			"auth": map[string]interface{}{
				"type":   "HMAC",
				"secret": "whsec_hmac_secret_value",
			},
		},
	}

	svc := &tableViewerSecretMockService{
		encKey: encKey,
		table:  &models.TableInstance{ID: tableID, WorkspaceID: wsID, Columns: []models.TableColumn{colHTTP, colOut}},
		col:    &colHTTP,
	}
	h := newSecretTestHandler(&entities.Config{EncryptionKey: encKey}, svc, nil)

	callGetTable := func(role models.WorkspaceRole) map[string]interface{} {
		r := gin.New()
		r.GET("/api/v1/tables/:tableId", func(c *gin.Context) {
			c.Set("workspace_id", wsID)
			c.Set("membership_role", string(role))
			c.Next()
		}, h.GetTable)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/tables/"+tableID, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body["data"].(map[string]interface{})
	}

	viewerData := callGetTable(models.WorkspaceRoleViewer)
	viewerCols := viewerData["columns"].([]interface{})
	viewerHTTPHeaders := viewerCols[0].(map[string]interface{})["processorConfig"].(map[string]interface{})["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", viewerHTTPHeaders["Authorization"], "VIEWER must not receive decrypted HTTP headers")

	viewerOutAuth := viewerCols[1].(map[string]interface{})["outConfig"].(map[string]interface{})["auth"].(map[string]interface{})
	assert.NotContains(t, viewerOutAuth, "secret", "VIEWER must not receive outgoing webhook HMAC secret")
	assert.Equal(t, true, viewerOutAuth["secretSet"])

	editorData := callGetTable(models.WorkspaceRoleEditor)
	editorCols := editorData["columns"].([]interface{})
	editorHTTPHeaders := editorCols[0].(map[string]interface{})["processorConfig"].(map[string]interface{})["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.Equal(t, "Bearer top-secret-api-key", editorHTTPHeaders["Authorization"], "EDITOR continues to see headers for editing")

	editorOutAuth := editorCols[1].(map[string]interface{})["outConfig"].(map[string]interface{})["auth"].(map[string]interface{})
	assert.NotContains(t, editorOutAuth, "secret", "OutConfig.auth.secret must never be returned in column responses")
}

func TestGetTableColumnConfig_PropagatesCallerRoleToMaskViewerHeaders(t *testing.T) {
	const (
		encKey  = "0123456789abcdef0123456789abcdef"
		tableID = "11111111-1111-4111-8111-111111111111"
		colID   = "33333333-3333-4333-8333-333333333333"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)
	ciphertext, err := utils.Encrypt("Bearer col-config-secret", encKey)
	require.NoError(t, err)

	colHTTP := models.TableColumn{
		ID:         colID,
		ColumnName: "http_col",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":    "https://api.example.com/enrich",
				"method": "POST",
				"headers": map[string]interface{}{
					"Authorization": ciphertext,
				},
			},
		},
	}
	svc := &tableViewerSecretMockService{encKey: encKey, col: &colHTTP}
	h := newSecretTestHandler(&entities.Config{EncryptionKey: encKey}, svc, nil)

	callColConfig := func(role models.WorkspaceRole) string {
		r := gin.New()
		r.GET("/api/v1/tables/:tableId/columns/:columnId/config", func(c *gin.Context) {
			c.Set("workspace_id", wsID)
			c.Set("membership_role", string(role))
			c.Next()
		}, h.GetTableColumnConfig)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/tables/"+tableID+"/columns/"+colID+"/config", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		data := body["data"].(map[string]interface{})
		headers := data["processorConfig"].(map[string]interface{})["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
		return headers["Authorization"].(string)
	}

	assert.Equal(t, "__ENCRYPTED__", callColConfig(models.WorkspaceRoleViewer))
	assert.Equal(t, "Bearer col-config-secret", callColConfig(models.WorkspaceRoleEditor))
}

func TestGetTable_WorkbookViewerOverridesWorkspaceEditor(t *testing.T) {
	const (
		encKey  = "0123456789abcdef0123456789abcdef"
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)
	ciphertext, err := utils.Encrypt("Bearer workbook-secret-key", encKey)
	require.NoError(t, err)

	colHTTP := models.TableColumn{
		ID:         "33333333-3333-4333-8333-333333333333",
		ColumnName: "http_col",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":          "https://api.example.com/enrich",
				"method":       "POST",
				"curl_command": "curl -H 'Authorization: Bearer workbook-secret-key' https://api.example.com/enrich",
				"headers": map[string]interface{}{
					"Authorization": ciphertext,
				},
			},
		},
	}

	svc := &tableViewerSecretMockService{
		encKey: encKey,
		table:  &models.TableInstance{ID: tableID, WorkspaceID: wsID, Columns: []models.TableColumn{colHTTP}},
		col:    &colHTTP,
	}
	h := newSecretTestHandler(&entities.Config{EncryptionKey: encKey}, svc, nil)

	callGetTable := func(membershipRole, workbookRole string) map[string]interface{} {
		r := gin.New()
		r.GET("/api/v1/tables/:tableId", func(c *gin.Context) {
			c.Set("workspace_id", wsID)
			c.Set("membership_role", membershipRole)
			if workbookRole != "" {
				c.Set("workbook_role", workbookRole)
			}
			c.Next()
		}, h.GetTable)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/tables/"+tableID, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body["data"].(map[string]interface{})
	}

	// Workspace EDITOR with workbook VIEWER must receive redacted headers and no raw curl_command.
	wbViewerData := callGetTable(string(models.WorkspaceRoleEditor), string(models.WorkspaceRoleViewer))
	wbViewerCols := wbViewerData["columns"].([]interface{})
	wbViewerEp := wbViewerCols[0].(map[string]interface{})["processorConfig"].(map[string]interface{})["http_endpoint"].(map[string]interface{})
	wbViewerHeaders := wbViewerEp["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", wbViewerHeaders["Authorization"], "workbook VIEWER must not receive decrypted HTTP headers even if workspace EDITOR")
	curlVal, _ := wbViewerEp["curl_command"].(string)
	assert.NotContains(t, curlVal, "workbook-secret-key", "workbook VIEWER must not receive raw curl_command")

	// Standalone table (empty workbook_role) falls back to membership_role=EDITOR and decrypts.
	standaloneData := callGetTable(string(models.WorkspaceRoleEditor), "")
	standaloneCols := standaloneData["columns"].([]interface{})
	standaloneEp := standaloneCols[0].(map[string]interface{})["processorConfig"].(map[string]interface{})["http_endpoint"].(map[string]interface{})
	standaloneHeaders := standaloneEp["headers"].(map[string]interface{})
	assert.Equal(t, "Bearer workbook-secret-key", standaloneHeaders["Authorization"], "standalone table must fall back to workspace EDITOR role")
}

func TestGetTableColumnConfig_WorkbookViewerOverridesWorkspaceEditor(t *testing.T) {
	const (
		encKey  = "0123456789abcdef0123456789abcdef"
		tableID = "11111111-1111-4111-8111-111111111111"
		colID   = "33333333-3333-4333-8333-333333333333"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)
	ciphertext, err := utils.Encrypt("Bearer col-wb-secret", encKey)
	require.NoError(t, err)

	colHTTP := models.TableColumn{
		ID:         colID,
		ColumnName: "http_col",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"http_endpoint": map[string]interface{}{
				"url":          "https://api.example.com/enrich",
				"method":       "POST",
				"curl_command": "curl -H 'Authorization: Bearer col-wb-secret' https://api.example.com/enrich",
				"headers": map[string]interface{}{
					"Authorization": ciphertext,
				},
			},
		},
	}
	svc := &tableViewerSecretMockService{encKey: encKey, col: &colHTTP}
	h := newSecretTestHandler(&entities.Config{EncryptionKey: encKey}, svc, nil)

	callColConfig := func(membershipRole, workbookRole string) map[string]interface{} {
		r := gin.New()
		r.GET("/api/v1/tables/:tableId/columns/:columnId/config", func(c *gin.Context) {
			c.Set("workspace_id", wsID)
			c.Set("membership_role", membershipRole)
			if workbookRole != "" {
				c.Set("workbook_role", workbookRole)
			}
			c.Next()
		}, h.GetTableColumnConfig)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/tables/"+tableID+"/columns/"+colID+"/config", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		data := body["data"].(map[string]interface{})
		return data["processorConfig"].(map[string]interface{})["http_endpoint"].(map[string]interface{})
	}

	// Workspace EDITOR with workbook VIEWER must receive masked headers and no raw curl_command.
	wbViewerEp := callColConfig(string(models.WorkspaceRoleEditor), string(models.WorkspaceRoleViewer))
	wbViewerHeaders := wbViewerEp["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", wbViewerHeaders["Authorization"])
	curlVal, _ := wbViewerEp["curl_command"].(string)
	assert.NotContains(t, curlVal, "col-wb-secret")

	// Standalone table (empty workbook_role) falls back to membership_role=EDITOR and decrypts, preserving curl_command.
	standaloneEp := callColConfig(string(models.WorkspaceRoleEditor), "")
	standaloneHeaders := standaloneEp["headers"].(map[string]interface{})
	assert.Equal(t, "Bearer col-wb-secret", standaloneHeaders["Authorization"])
	assert.Equal(t, "curl -H 'Authorization: Bearer col-wb-secret' https://api.example.com/enrich", standaloneEp["curl_command"])
}
