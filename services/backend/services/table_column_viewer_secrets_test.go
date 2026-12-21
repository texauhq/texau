package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

type viewerColConfigRepo struct {
	nopRepo
	table *models.TableInstance
	col   *models.TableColumn
}

func (r *viewerColConfigRepo) GetTableByID(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	return r.table, nil
}

func (r *viewerColConfigRepo) GetColumnByTableIDAndColumnID(_ context.Context, _, _ string) (*models.TableColumn, error) {
	raw, _ := json.Marshal(r.col.ProcessorConfig)
	var cfgMap map[string]interface{}
	_ = json.Unmarshal(raw, &cfgMap)
	cloned := *r.col
	cloned.ProcessorConfig = cfgMap
	return &cloned, nil
}

func TestServiceGetTableColumnConfig_OnlyDecryptsForEditorOrAbove(t *testing.T) {
	const encKey = "0123456789abcdef0123456789abcdef"
	ciphertext, err := utils.Encrypt("Bearer test-hdr", encKey)
	require.NoError(t, err)

	repo := &viewerColConfigRepo{
		table: &models.TableInstance{ID: "tbl-1", WorkspaceID: "ws-1"},
		col: &models.TableColumn{
			ID:         "col-1",
			ColumnType: "processor",
			ProcessorConfig: map[string]interface{}{
				"http_endpoint": map[string]interface{}{
					"headers": map[string]interface{}{
						"Authorization": ciphertext,
					},
				},
			},
		},
	}
	cfg := &entities.Config{LogLevel: "error", EncryptionKey: encKey}
	svc := &service{config: cfg, repo: repo, logger: clients.NewLogger(cfg)}

	// Viewer context must NOT decrypt.
	viewerCtx := context.WithValue(context.Background(), contextkeys.WorkspaceRole, string(models.WorkspaceRoleViewer))
	viewerCol, err := svc.GetTableColumnConfig(viewerCtx, "tbl-1", "ws-1", "col-1")
	require.NoError(t, err)
	viewerHeaders := viewerCol.ProcessorConfig.(map[string]interface{})["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", viewerHeaders["Authorization"])

	// Missing role in context fails closed (masked).
	noRoleCol, err := svc.GetTableColumnConfig(context.Background(), "tbl-1", "ws-1", "col-1")
	require.NoError(t, err)
	noRoleHeaders := noRoleCol.ProcessorConfig.(map[string]interface{})["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.Equal(t, "__ENCRYPTED__", noRoleHeaders["Authorization"])

	// Editor context decrypts.
	editorCtx := context.WithValue(context.Background(), contextkeys.WorkspaceRole, string(models.WorkspaceRoleEditor))
	editorCol, err := svc.GetTableColumnConfig(editorCtx, "tbl-1", "ws-1", "col-1")
	require.NoError(t, err)
	editorHeaders := editorCol.ProcessorConfig.(map[string]interface{})["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.Equal(t, "Bearer test-hdr", editorHeaders["Authorization"])
}
