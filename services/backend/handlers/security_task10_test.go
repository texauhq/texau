package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

func TestTask10AuditLogsRequiresAuthorizedWorkspace(t *testing.T) {
	for _, tc := range []struct{ pathWorkspace, authorized string }{
		{"", "workspace-a"}, {"workspace-a", ""}, {"workspace-b", "workspace-a"},
	} {
		svc := &auditLogHandlerService{}
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/workspace-a/audit-logs", nil)
		ctx.Params = gin.Params{{Key: "workspaceId", Value: tc.pathWorkspace}}
		ctx.Set("workspace_id", tc.authorized)
		newLocalAuthHandler(svc).GetAuditLogs(ctx)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Nil(t, svc.filters)
	}
}

type task10ViewerService struct{ services.Service }

func (task10ViewerService) ListDeletedTableColumns(context.Context, string, string) ([]models.TableColumn, error) {
	return []models.TableColumn{{ID: "deleted-column", ProcessorConfig: map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"headers":      map[string]interface{}{"Authorization": "Bearer fixture-header {{column}}"},
			"curl_command": "fixture-curl",
		},
	}, OutConfig: map[string]interface{}{"webhook": map[string]interface{}{"secret": "fixture-webhook"}}, DerivedConfig: map[string]interface{}{"value": "enc:fixture-encrypted"}}}, nil
}
func (task10ViewerService) ListTableAlertRules(context.Context, string, string) ([]models.TableAlertRule, error) {
	return []models.TableAlertRule{{ID: "rule-id", Channel: "webhook", Destination: models.JSONB{"webhookUrl": "https://example.invalid/fixture-destination", "token": "fixture-token"}}}, nil
}
func (task10ViewerService) ListTableConfigVersions(context.Context, string, string, int) ([]models.TableConfigVersion, error) {
	return []models.TableConfigVersion{{
		ID:            "ver-1",
		VersionNumber: 1,
		Snapshot: models.JSONB{
			"columns": []interface{}{
				map[string]interface{}{
					"processorConfig": map[string]interface{}{
						"http_endpoint": map[string]interface{}{
							"headers":      map[string]interface{}{"Authorization": "Bearer fixture-ver-header {{col}}", "X-Enc": "enc:v1:fixture-ver-cipher"},
							"curl_command": "curl -H 'Authorization: Bearer fixture-ver-curl' https://example.invalid",
						},
					},
					"outConfig": map[string]interface{}{
						"type": "OUTGOING",
						"url":  "https://example.invalid/fixture-ver-webhook",
						"auth": map[string]interface{}{"type": "bearer", "secret": "enc:v1:fixture-ver-outsecret"},
					},
				},
			},
		},
	}}, nil
}

func TestTask10WorkbookViewerRedaction(t *testing.T) {
	h := newLocalAuthHandler(task10ViewerService{})
	for _, tc := range []struct {
		name    string
		handler gin.HandlerFunc
		secrets []string
	}{
		{"trash", h.ListDeletedTableColumns, []string{"fixture-header", "fixture-curl", "fixture-webhook", "fixture-encrypted"}},
		{"alert", h.ListTableAlertRules, []string{"fixture-destination", "fixture-token"}},
		{"versions", h.ListTableConfigVersions, []string{"fixture-ver-header", "fixture-ver-cipher", "fixture-ver-curl", "fixture-ver-webhook", "fixture-ver-outsecret", "curl_command", "enc:v1:"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(rec)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			ctx.Params = gin.Params{
				{Key: "workspaceId", Value: "11111111-1111-4111-8111-111111111111"},
				{Key: "tableId", Value: "22222222-2222-4222-8222-222222222222"},
			}
			ctx.Set("membership_role", "EDITOR")
			ctx.Set("workbook_role", "VIEWER")
			tc.handler(ctx)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			for _, secret := range tc.secrets {
				if strings.Contains(rec.Body.String(), secret) {
					t.Errorf("response includes fixture %s", secret)
				}
			}
		})
	}
}

func TestTask10CopilotUsesSameDependenciesForValidationAndPersistence(t *testing.T) {
	input := []*agentpb.NodeStructure{{
		Id: "node", Dependencies: []string{"legacy-edge"},
		RunSettings:  &agentpb.RunSettings{DependsOn: []string{"top-edge"}, TriggerColumns: []string{"trigger-edge"}},
		ColumnConfig: &agentpb.ColumnConfig{RunSettings: &agentpb.RunSettings{DependsOn: []string{"nested-edge"}}},
	}}
	validation := pbNodesToDataNodes(input)
	raw, err := nodesToYAML(input, nil)
	require.NoError(t, err)
	var persisted struct{ Nodes []data.Node }
	require.NoError(t, json.Unmarshal([]byte(raw), &persisted))
	want := []string{"top-edge", "nested-edge", "legacy-edge", "trigger-edge"}
	require.ElementsMatch(t, want, validation[0].RunSettings.DependsOn)
	require.Equal(t, validation[0].RunSettings, persisted.Nodes[0].RunSettings)
}

type copilotCreateTemplateService struct {
	services.Service
	nodes []data.Node
}

func (s *copilotCreateTemplateService) CreateTemplateWithPreview(_ context.Context, _, _ string, req *requests.CreateTemplateRequest) (*responses.CreateTemplateResponse, error) {
	var content struct{ Nodes []data.Node }
	if err := json.Unmarshal([]byte(req.YAMLContent), &content); err != nil {
		return nil, err
	}
	s.nodes = content.Nodes
	return &responses.CreateTemplateResponse{TemplateID: "template"}, nil
}

func TestCopilotCreateTemplateWithWebhookSource(t *testing.T) {
	svc := &copilotCreateTemplateService{}
	h := newHandlerWithQuota(nil)
	h.service = svc
	h.repo = &fakeCopilotRepo{
		RepositoryManager: data.NewPostgresRepositoryManager(nil, h.logger, nil, nil),
		ws:                &models.Workspace{ID: "ws-1", OrgID: "org-1", IsActive: true},
		members:           map[string]models.WorkspaceRole{"editor": models.WorkspaceRoleEditor},
	}
	result, err := h.CreateTemplate(context.Background(), &agentpb.CreateTemplateRequest{
		WorkspaceId: "ws-1", OrganizationId: "org-1", UserId: "editor",
		Metadata: &agentpb.TemplateMetadata{Name: "Webhook template"},
		Nodes: []*agentpb.NodeStructure{
			{
				Id: "incoming", Type: "datasource",
				ColumnConfig: &agentpb.ColumnConfig{Webhook: &agentpb.WebhookConfig{
					Auth:        &agentpb.WebhookAuth{Type: "none"},
					Event:       &agentpb.WebhookEvent{EventType: "insert_row"},
					BodyMapping: map[string]string{"email": "$.email"},
				}},
			},
			{
				Id: "normalized", Type: "derived",
				ColumnConfig: &agentpb.ColumnConfig{Formula: "{{email}}"},
				Dependencies: []string{"email"},
			},
		},
	})
	require.NoError(t, err)
	require.True(t, result.Success, result.Error)
	require.Len(t, svc.nodes, 2)
	require.Equal(t, "webhook", svc.nodes[0].ColumnConfig.Type)
	require.Equal(t, "$.email", svc.nodes[0].ColumnConfig.Webhook.BodyMapping["email"])
	require.Equal(t, []string{"email"}, svc.nodes[1].RunSettings.DependsOn)
}
