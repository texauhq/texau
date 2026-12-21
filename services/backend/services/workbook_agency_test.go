package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

func newWorkbookAgencyTestService(repo *workbookMockRepo) *service {
	return &service{
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
}

func TestWorkbookMemberRBAC_EffectiveRole(t *testing.T) {
	ctx := context.Background()

	t.Run("workspace owner/admin always retains workspace role", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return nil, nil
			},
			countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
				return 2, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		role, err := svc.GetEffectiveWorkbookRole(ctx, "wb-1", "ws-1", "user-admin", models.WorkspaceRoleAdmin)
		require.NoError(t, err)
		assert.Equal(t, models.WorkspaceRoleAdmin, role)
	})

	t.Run("unrestricted workbook falls back to workspace role", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return nil, nil
			},
			countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
				return 0, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		role, err := svc.GetEffectiveWorkbookRole(ctx, "wb-1", "ws-1", "user-editor", models.WorkspaceRoleEditor)
		require.NoError(t, err)
		assert.Equal(t, models.WorkspaceRoleEditor, role)
	})

	t.Run("restricted workbook denies non-member", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return nil, nil
			},
			countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
				return 1, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		role, err := svc.GetEffectiveWorkbookRole(ctx, "wb-1", "ws-1", "user-other", models.WorkspaceRoleEditor)
		require.Error(t, err)
		assert.Empty(t, role)
		domErr, ok := err.(*backenderrors.DomainError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, domErr.StatusCode)
	})

	t.Run("explicit workbook member overrides workspace role", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return &models.WorkbookMember{
					WorkbookID:  wbID,
					WorkspaceID: "ws-1",
					UserID:      userID,
					Role:        models.WorkspaceRoleEditor,
				}, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		role, err := svc.GetEffectiveWorkbookRole(ctx, "wb-1", "ws-1", "user-client", models.WorkspaceRoleViewer)
		require.NoError(t, err)
		assert.Equal(t, models.WorkspaceRoleEditor, role)
	})
}

func TestWorkbookMemberCRUD_RequiresWorkspaceMembership(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects adding user who is not a workspace member", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "Client WB"}, nil
			},
			getWorkspaceMemberFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
				return nil, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		_, err := svc.UpsertWorkbookMember(ctx, "wb-1", "ws-1", "actor-1", models.WorkspaceRoleAdmin, &requests.UpsertWorkbookMemberRequest{
			UserID: "outsider-1",
			Role:   models.WorkspaceRoleEditor,
		})
		require.Error(t, err)
		domErr, ok := err.(*backenderrors.DomainError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, domErr.StatusCode)
	})
}

func TestCrossWorkspaceClone_AuthzAndSecretStripping(t *testing.T) {
	ctx := context.Background()

	t.Run("denies clone if caller lacks editor role in target workspace", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "Agency WB"}, nil
			},
			getWorkspaceMemberWithWorkspaceFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error) {
				if wsID == "ws-target" {
					return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleViewer}, "org-target", nil
				}
				return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleAdmin}, "org-src", nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		_, err := svc.CloneWorkbook(ctx, "wb-1", "ws-src", "user-1", models.WorkspaceRoleAdmin, &requests.CloneWorkbookRequest{
			TargetWorkspaceID: "ws-target",
		})
		require.Error(t, err)
		domErr, ok := err.(*backenderrors.DomainError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, domErr.StatusCode)
	})

	t.Run("strips secrets and remaps column IDs on cross-workspace clone", func(t *testing.T) {
		var createdWB *models.Workbook
		var createdTables []*models.TableInstance
		var createdCols []*models.TableColumn

		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "Agency Lead Gen"}, nil
			},
			getWorkbookWithTables: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{
					ID:          id,
					WorkspaceID: wsID,
					Name:        "Agency Lead Gen",
					Settings: models.JSONB{
						"theme":       "dark",
						"api_key":     "sk-secret-123",
						"credentials": map[string]interface{}{"token": "tok-xyz"},
					},
					Tables: []models.TableInstance{
						{
							ID:          "tbl-src-1",
							WorkspaceID: wsID,
							WorkbookID:  &id,
							Name:        "Leads",
							Settings: models.JSONB{
								"secret": "tbl-secret",
								"view":   "grid",
							},
						},
					},
				}, nil
			},
			getWorkspaceMemberWithWorkspaceFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error) {
				return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleAdmin}, "org-target", nil
			},
			getWorkspaceByIDFn: func(ctx context.Context, wsID string) (*models.Workspace, error) {
				return &models.Workspace{ID: wsID, IsActive: true, IsReadOnly: false}, nil
			},
			getWorkspaceEntitlementFn: func(ctx context.Context, wsID string) (*models.WorkspaceEntitlement, error) {
				return &models.WorkspaceEntitlement{PlanKey: "enterprise_plan"}, nil
			},
			getAllTableColumnsFn: func(ctx context.Context, tableID, wsID string) ([]models.TableColumn, error) {
				acctID := "acc-top-secret"
				return []models.TableColumn{
					{
						ID:              "11111111-1111-4111-8111-111111111111",
						TableInstanceID: tableID,
						ColumnName:      "domain",
						DisplayName:     "Domain",
						ColumnType:      "static",
						DataType:        "text",
						ColumnOrder:     1,
					},
					{
						ID:              "22222222-2222-4222-8222-222222222222",
						TableInstanceID: tableID,
						ColumnName:      "enrich_http",
						DisplayName:     "Enrich HTTP",
						ColumnType:      "processor",
						DataType:        "json",
						ColumnOrder:     2,
						AccountID:       &acctID,
						ValidationRules: models.JSONB{"Client-Secret": "sensitive", "label": "enc:legacy", "required": true},
						OutConfig: models.JSONB{
							"type": "OUTGOING", "url": "https://hooks.example.com", "Example-Payload": "private", "webhookId": "source-hook", "isActive": true,
							"webhook": map[string]any{"url": "https://hooks.example.com", "isActive": true},
						},
						ProcessorConfig: models.JSONB{
							"function_id":    "source-function",
							"input_mapping":  map[string]any{"entry": map[string]any{"tableInstanceId": "external-table"}},
							"output_mapping": map[string]any{"entry": map[string]any{"tableInstanceId": "tbl-src-1"}},
							"account_id":     "acc-agency-secret",
							"type":           "http_endpoint",
							"depends_on":     []interface{}{"11111111-1111-4111-8111-111111111111"},
							"http_endpoint": map[string]interface{}{
								"url":          "https://api.example.com/enrich?d={{11111111-1111-4111-8111-111111111111}}",
								"method":       "POST",
								"curl_command": "curl -H 'Authorization: Bearer secret-tok' https://api.example.com",
								"query_params": map[string]any{"static": "private", "numeric": 42, "dynamic": "{{11111111-1111-4111-8111-111111111111}}"},
								"headers": map[string]interface{}{
									"Authorization": "Bearer secret-tok",
									"X-Api-Key":     "key-123",
									"Content-Type":  "application/json",
								},
							},
						},
					},
				}, nil
			},
			createWorkbookFn: func(ctx context.Context, wb *models.Workbook) error {
				createdWB = wb
				return nil
			},
			getWorkbooksByIDsFn: func(ctx context.Context, ids []string, wsID string) ([]models.Workbook, error) {
				out := make([]models.Workbook, 0, len(ids))
				for _, id := range ids {
					out = append(out, models.Workbook{ID: id, WorkspaceID: wsID})
				}
				return out, nil
			},
			createTableFn: func(ctx context.Context, tbl *models.TableInstance) error {
				createdTables = append(createdTables, tbl)
				return nil
			},
			createTableColumnFn: func(ctx context.Context, col *models.TableColumn) error {
				createdCols = append(createdCols, col)
				return nil
			},
		}

		svc := newWorkbookAgencyTestService(repo)
		resp, err := svc.CloneWorkbook(ctx, "wb-src", "ws-src", "user-1", models.WorkspaceRoleAdmin, &requests.CloneWorkbookRequest{
			TargetWorkspaceID: "ws-target",
			Name:              "Client Lead Gen",
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
		require.NotNil(t, createdWB)
		assert.Equal(t, "ws-target", createdWB.WorkspaceID)
		assert.Equal(t, "dark", createdWB.Settings["theme"])
		assert.NotContains(t, createdWB.Settings, "api_key")
		assert.NotContains(t, createdWB.Settings, "credentials")

		require.Len(t, createdTables, 1)
		assert.Equal(t, "ws-target", createdTables[0].WorkspaceID)
		assert.Equal(t, "grid", createdTables[0].Settings["view"])
		assert.NotContains(t, createdTables[0].Settings, "secret")

		require.Len(t, createdCols, 2)
		enrichCol := createdCols[1]
		procCfg, ok := enrichCol.ProcessorConfig.(models.JSONB)
		if !ok {
			procCfg = models.JSONB(enrichCol.ProcessorConfig.(map[string]interface{}))
		}
		assert.Equal(t, models.JSONB{"required": true}, enrichCol.ValidationRules)
		assert.Equal(t, models.JSONB{"type": "OUTGOING", "isActive": false, "webhook": map[string]any{"isActive": false}}, enrichCol.OutConfig)
		assert.NotContains(t, procCfg, "function_id")
		assert.NotContains(t, procCfg["input_mapping"].(map[string]any)["entry"], "tableInstanceId")
		assert.Equal(t, createdTables[0].ID, procCfg["output_mapping"].(map[string]any)["entry"].(map[string]any)["tableInstanceId"])
		assert.Nil(t, enrichCol.AccountID)
		assert.NotContains(t, procCfg, "account_id")
		httpCfg := procCfg["http_endpoint"].(map[string]interface{})
		assert.Equal(t, map[string]any{"dynamic": "{{" + createdCols[0].ID + "}}"}, httpCfg["query_params"])
		assert.NotContains(t, httpCfg, "curl_command")
		headers := httpCfg["headers"].(map[string]interface{})
		assert.NotContains(t, headers, "Authorization")
		assert.NotContains(t, headers, "X-Api-Key")
		assert.NotContains(t, headers, "Content-Type")
		// Column ID remapped in depends_on and URL
		assert.Equal(t, []interface{}{createdCols[0].ID}, procCfg["depends_on"])
		assert.Contains(t, httpCfg["url"], createdCols[0].ID)
		assert.NotContains(t, httpCfg["url"], "11111111-1111-4111-8111-111111111111")
	})
}

func TestHandoverWorkbook_ArchiveSourceDeletesTableWebhooks(t *testing.T) {
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
			return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
		},
		getWorkbookWithTables: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
			return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB", Tables: []models.TableInstance{{ID: "tbl-src-1", WorkspaceID: wsID, WorkbookID: &id, Name: "Leads"}}}, nil
		},
		getWorkspaceMemberWithWorkspaceFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error) {
			return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleAdmin}, "org", nil
		},
		getWorkspaceByIDFn: func(ctx context.Context, wsID string) (*models.Workspace, error) {
			return &models.Workspace{ID: wsID, IsActive: true}, nil
		},
		getWorkspaceEntitlementFn: func(ctx context.Context, wsID string) (*models.WorkspaceEntitlement, error) {
			return &models.WorkspaceEntitlement{PlanKey: "enterprise_plan"}, nil
		},
		createTableFn: func(ctx context.Context, tbl *models.TableInstance) error { return nil },
		getWorkbooksByIDsFn: func(ctx context.Context, ids []string, wsID string) ([]models.Workbook, error) {
			return []models.Workbook{{ID: ids[0], WorkspaceID: wsID}}, nil
		},
		getTablesInWorkbook: func(ctx context.Context, id string) ([]models.TableInstance, error) {
			return []models.TableInstance{{ID: "tbl-src-1"}}, nil
		},
		webhooksByTable: map[string][]models.WebhookConfig{
			"tbl-src-1": {{ID: "wh-1", WorkspaceID: "ws-src", TableInstanceID: "tbl-src-1"}},
		},
	}
	svc := newWorkbookAgencyTestService(repo)
	_, err := svc.HandoverWorkbook(context.Background(), "wb-src", "ws-src", "user-1", models.WorkspaceRoleAdmin, &requests.HandoverWorkbookRequest{
		TargetWorkspaceID: "ws-target",
		ArchiveSource:     true,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"deleteWorkbook", "webhook:wh-1"}, repo.calls)
}

func TestClientHandover_AuthzAndOwnership(t *testing.T) {
	ctx := context.Background()

	t.Run("denies handover if caller is only editor on source workbook", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return &models.WorkbookMember{WorkbookID: wbID, UserID: userID, Role: models.WorkspaceRoleEditor}, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		_, err := svc.HandoverWorkbook(ctx, "wb-1", "ws-src", "user-editor", models.WorkspaceRoleEditor, &requests.HandoverWorkbookRequest{
			TargetWorkspaceID: "ws-client",
		})
		require.Error(t, err)
		domErr, ok := err.(*backenderrors.DomainError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, domErr.StatusCode)
	})

	t.Run("denies handover if newOwnerUserId is not a member of target workspace", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkspaceMemberWithWorkspaceFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error) {
				if userID == "outsider-client" {
					return nil, "", nil
				}
				return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleAdmin}, "org-client", nil
			},
			getWorkspaceByIDFn: func(ctx context.Context, wsID string) (*models.Workspace, error) {
				return &models.Workspace{ID: wsID, IsActive: true, IsReadOnly: false}, nil
			},
			getWorkspaceEntitlementFn: func(ctx context.Context, wsID string) (*models.WorkspaceEntitlement, error) {
				return &models.WorkspaceEntitlement{PlanKey: "enterprise_plan"}, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		_, err := svc.HandoverWorkbook(ctx, "wb-1", "ws-src", "user-admin", models.WorkspaceRoleAdmin, &requests.HandoverWorkbookRequest{
			TargetWorkspaceID: "ws-client",
			NewOwnerUserID:    "outsider-client",
		})
		require.Error(t, err)
		domErr, ok := err.(*backenderrors.DomainError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, domErr.StatusCode)
	})
}

func TestWorkbookMemberRBAC_PrivilegeEscalationAndLastMember(t *testing.T) {
	ctx := context.Background()

	t.Run("non-owner workbook admin cannot assign OWNER role", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return &models.WorkbookMember{WorkbookID: wbID, WorkspaceID: "ws-1", UserID: userID, Role: models.WorkspaceRoleAdmin}, nil
			},
			getWorkspaceMemberFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
				return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleEditor}, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		_, err := svc.UpsertWorkbookMember(ctx, "wb-1", "ws-1", "wb-admin", models.WorkspaceRoleViewer, &requests.UpsertWorkbookMemberRequest{
			UserID: "target-user",
			Role:   models.WorkspaceRoleOwner,
		})
		require.Error(t, err)
		domErr, ok := err.(*backenderrors.DomainError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, domErr.StatusCode)
	})

	t.Run("cannot delete last active workbook member", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return &models.WorkbookMember{WorkbookID: wbID, WorkspaceID: "ws-1", UserID: userID, Role: models.WorkspaceRoleEditor}, nil
			},
			countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
				return 1, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		err := svc.DeleteWorkbookMember(ctx, "wb-1", "ws-1", "ws-admin", models.WorkspaceRoleAdmin, "last-member")
		require.Error(t, err)
	})

	t.Run("update role returns 404 when member does not exist", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "WB"}, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return nil, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		_, err := svc.UpdateWorkbookMemberRole(ctx, "wb-1", "ws-1", "ws-admin", models.WorkspaceRoleAdmin, "missing-user", &requests.UpdateWorkbookMemberRoleRequest{
			Role: models.WorkspaceRoleEditor,
		})
		require.Error(t, err)
		domErr, ok := err.(*backenderrors.DomainError)
		require.True(t, ok)
		assert.Equal(t, http.StatusNotFound, domErr.StatusCode)
	})
}

func TestCrossWorkspaceClone_EncValuesPromptIDAndTopologicalSort(t *testing.T) {
	ctx := context.Background()
	var createdCols []*models.TableColumn

	childID := "22222222-2222-4222-8222-222222222222"
	parentID := "11111111-1111-4111-8111-111111111111"

	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
			return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "Agency WB"}, nil
		},
		getWorkbookWithTables: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
			return &models.Workbook{
				ID:          id,
				WorkspaceID: wsID,
				Name:        "Agency WB",
				Tables: []models.TableInstance{
					{ID: "tbl-1", WorkspaceID: wsID, WorkbookID: &id, Name: "Leads"},
				},
			}, nil
		},
		getWorkspaceMemberWithWorkspaceFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error) {
			return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleAdmin}, "org-target", nil
		},
		getWorkspaceByIDFn: func(ctx context.Context, wsID string) (*models.Workspace, error) {
			return &models.Workspace{ID: wsID, IsActive: true, IsReadOnly: false}, nil
		},
		getWorkspaceEntitlementFn: func(ctx context.Context, wsID string) (*models.WorkspaceEntitlement, error) {
			return &models.WorkspaceEntitlement{PlanKey: "enterprise_plan"}, nil
		},
		getWorkbooksByIDsFn: func(ctx context.Context, ids []string, wsID string) ([]models.Workbook, error) {
			return []models.Workbook{{ID: ids[0], WorkspaceID: wsID}}, nil
		},
		createTableFn: func(ctx context.Context, tbl *models.TableInstance) error {
			return nil
		},
		getAllTableColumnsFn: func(ctx context.Context, tableID, wsID string) ([]models.TableColumn, error) {
			// Child listed BEFORE parent to verify topological sort!
			return []models.TableColumn{
				{
					ID:              childID,
					TableInstanceID: tableID,
					ColumnName:      "child_col",
					DisplayName:     "Child",
					ColumnType:      "processor",
					DataType:        "text",
					ParentColumnID:  &parentID,
					IsVisible:       false,
					ProcessorConfig: models.JSONB{
						"prompt_id":     "prompt-from-src-ws",
						"client_secret": "cs-123",
						"custom_enc":    "enc:v1:deadbeef",
						"write_to_table": map[string]interface{}{
							"targetTableId": "external-tbl-999",
						},
						"http_endpoint": map[string]interface{}{
							"url": "https://api.example.com",
							"headers": map[string]interface{}{
								"X-Custom-Static": "secret-static-value",
								"X-Dynamic":       "{{" + parentID + "}}",
							},
						},
					},
				},
				{
					ID:              parentID,
					TableInstanceID: tableID,
					ColumnName:      "parent_col",
					DisplayName:     "Parent",
					ColumnType:      "static",
					DataType:        "text",
					IsVisible:       true,
				},
			}, nil
		},
		createTableColumnFn: func(ctx context.Context, col *models.TableColumn) error {
			createdCols = append(createdCols, col)
			return nil
		},
	}

	svc := newWorkbookAgencyTestService(repo)
	_, err := svc.CloneWorkbook(ctx, "wb-src", "ws-src", "user-1", models.WorkspaceRoleAdmin, &requests.CloneWorkbookRequest{
		TargetWorkspaceID: "ws-target",
	})
	require.NoError(t, err)
	require.Len(t, createdCols, 2)

	// Parent must be inserted first!
	assert.Equal(t, "parent_col", createdCols[0].ColumnName)
	assert.Equal(t, "child_col", createdCols[1].ColumnName)
	require.NotNil(t, createdCols[1].ParentColumnID)
	assert.Equal(t, createdCols[0].ID, *createdCols[1].ParentColumnID)

	procCfg := createdCols[1].ProcessorConfig.(models.JSONB)
	assert.NotContains(t, procCfg, "prompt_id")
	assert.NotContains(t, procCfg, "client_secret")
	assert.NotContains(t, procCfg, "custom_enc")
	wtt := procCfg["write_to_table"].(map[string]interface{})
	assert.NotContains(t, wtt, "targetTableId")
	hdrs := procCfg["http_endpoint"].(map[string]interface{})["headers"].(map[string]interface{})
	assert.NotEqual(t, "secret-static-value", hdrs["X-Custom-Static"])
	assert.Contains(t, hdrs["X-Dynamic"], createdCols[0].ID)
}

func TestHandoverWorkbook_RejectsSameWorkspace(t *testing.T) {
	ctx := context.Background()
	svc := newWorkbookAgencyTestService(&workbookMockRepo{})
	_, err := svc.HandoverWorkbook(ctx, "wb-1", "ws-1", "user-1", models.WorkspaceRoleAdmin, &requests.HandoverWorkbookRequest{
		TargetWorkspaceID: "ws-1",
	})
	require.Error(t, err)
}

func TestListWorkbooks_FiltersRestrictedWorkbooksAndCrossTableColRemap(t *testing.T) {
	ctx := context.Background()

	t.Run("GetWorkspaceWorkbooks filters out restricted workbooks for non-members", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkspaceWorkbooks: func(ctx context.Context, wsID string, page, limit int, search, sortBy, sortOrder string, favoriteIDs []string) ([]models.Workbook, int64, error) {
				return []models.Workbook{
					{ID: "wb-open", WorkspaceID: wsID, Name: "Open WB"},
					{ID: "wb-restricted", WorkspaceID: wsID, Name: "Restricted WB"},
				}, 2, nil
			},
			getWorkspaceMemberFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
				return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleEditor}, nil
			},
			countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
				if wbID == "wb-restricted" {
					return 1, nil
				}
				return 0, nil
			},
			getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
				return nil, nil
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		resp, err := svc.GetWorkspaceWorkbooks(ctx, "ws-1", "user-editor", 1, 20, "", "createdAt", "desc", nil)
		require.NoError(t, err)
		require.Len(t, resp.Workbooks, 1)
		assert.Equal(t, "wb-open", resp.Workbooks[0].ID)
		assert.Equal(t, 1, resp.Total)
	})

	t.Run("CloneWorkbook remaps cross-table column IDs via workbook-wide allColIDMap", func(t *testing.T) {
		var createdCols []*models.TableColumn
		colA := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		colB := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

		repo := &workbookMockRepo{
			getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "Multi-Table WB"}, nil
			},
			getWorkbookWithTables: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
				return &models.Workbook{
					ID:          id,
					WorkspaceID: wsID,
					Name:        "Multi-Table WB",
					Tables: []models.TableInstance{
						{ID: "tbl-A", WorkspaceID: wsID, WorkbookID: &id, Name: "Table A"},
						{ID: "tbl-B", WorkspaceID: wsID, WorkbookID: &id, Name: "Table B"},
					},
				}, nil
			},
			getWorkspaceMemberWithWorkspaceFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, string, error) {
				return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleAdmin}, "org-1", nil
			},
			getWorkspaceByIDFn: func(ctx context.Context, wsID string) (*models.Workspace, error) {
				return &models.Workspace{ID: wsID, IsActive: true, IsReadOnly: false}, nil
			},
			getWorkspaceEntitlementFn: func(ctx context.Context, wsID string) (*models.WorkspaceEntitlement, error) {
				return &models.WorkspaceEntitlement{PlanKey: "enterprise_plan"}, nil
			},
			getWorkbooksByIDsFn: func(ctx context.Context, ids []string, wsID string) ([]models.Workbook, error) {
				return []models.Workbook{{ID: ids[0], WorkspaceID: wsID}}, nil
			},
			createTableFn: func(ctx context.Context, tbl *models.TableInstance) error {
				return nil
			},
			getAllTableColumnsFn: func(ctx context.Context, tableID, wsID string) ([]models.TableColumn, error) {
				if tableID == "tbl-A" {
					return []models.TableColumn{{ID: colA, TableInstanceID: "tbl-A", ColumnName: "a", DisplayName: "A", ColumnType: "static", DataType: "text", IsVisible: true}}, nil
				}
				return []models.TableColumn{{
					ID:              colB,
					TableInstanceID: "tbl-B",
					ColumnName:      "b",
					DisplayName:     "B",
					ColumnType:      "processor",
					DataType:        "text",
					IsVisible:       true,
					OutConfig: models.JSONB{
						"write_to_table": map[string]interface{}{
							"targetTableId":    "tbl-A",
							"dedupKeyColumnId": colA,
						},
					},
				}}, nil
			},
			createTableColumnFn: func(ctx context.Context, col *models.TableColumn) error {
				createdCols = append(createdCols, col)
				return nil
			},
		}

		svc := newWorkbookAgencyTestService(repo)
		_, err := svc.CloneWorkbook(ctx, "wb-src", "ws-src", "user-1", models.WorkspaceRoleAdmin, &requests.CloneWorkbookRequest{
			TargetWorkspaceID: "ws-target",
		})
		require.NoError(t, err)
		require.Len(t, createdCols, 2)

		newColAID := createdCols[0].ID
		outCfg := createdCols[1].OutConfig.(models.JSONB)
		wtt := outCfg["write_to_table"].(map[string]interface{})
		assert.Equal(t, newColAID, wtt["dedupKeyColumnId"])
		assert.NotEqual(t, colA, wtt["dedupKeyColumnId"])
	})
}

func TestDeleteWorkbookMember_LocksParentWorkbookBeforeCountAndDelete(t *testing.T) {
	ctx := context.Background()
	var callOrder []string
	repo := &workbookMockRepo{
		getWorkbookByIDFn: func(ctx context.Context, id, wsID string) (*models.Workbook, error) {
			return &models.Workbook{ID: id, WorkspaceID: wsID, Name: "Client WB"}, nil
		},
		getWorkbookMemberFn: func(ctx context.Context, wbID, userID string) (*models.WorkbookMember, error) {
			return &models.WorkbookMember{
				WorkbookID:  wbID,
				WorkspaceID: "ws-1",
				UserID:      userID,
				Role:        models.WorkspaceRoleEditor,
			}, nil
		},
		lockWorkbookForUpdateFn: func(ctx context.Context, wbID, wsID string) (*models.Workbook, error) {
			callOrder = append(callOrder, "lock")
			return &models.Workbook{ID: wbID, WorkspaceID: wsID}, nil
		},
		countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
			callOrder = append(callOrder, "count")
			return 2, nil
		},
		deleteWorkbookMemberFn: func(ctx context.Context, wbID, wsID, userID string) error {
			callOrder = append(callOrder, "delete")
			return nil
		},
	}

	svc := newWorkbookAgencyTestService(repo)
	err := svc.DeleteWorkbookMember(ctx, "wb-1", "ws-1", "actor-1", models.WorkspaceRoleAdmin, "target-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"lock", "count", "delete"}, callOrder)
}

func TestWorkbookAgency_FailClosedOnDBErrors(t *testing.T) {
	ctx := context.Background()
	dbErr := errors.New("connection refused")

	t.Run("requireWorkbookRoleIfRestricted fails closed on CountWorkbookMembers error", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkspaceMemberFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
				return nil, nil
			},
			countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
				return 0, dbErr
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		err := svc.requireWorkbookRoleIfRestricted(ctx, "wb-1", "ws-1", "user-1", models.WorkspaceRoleViewer)
		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
	})

	t.Run("canAccessWorkbookInList fails closed on CountWorkbookMembers error", func(t *testing.T) {
		repo := &workbookMockRepo{
			getWorkspaceMemberFn: func(ctx context.Context, wsID, userID string) (*models.WorkspaceMember, error) {
				return &models.WorkspaceMember{WorkspaceID: wsID, UserID: userID, Role: models.WorkspaceRoleEditor}, nil
			},
			countWorkbookMembersFn: func(ctx context.Context, wbID string) (int64, error) {
				return 0, dbErr
			},
		}
		svc := newWorkbookAgencyTestService(repo)
		cache := make(map[string]bool)
		allowed := svc.canAccessWorkbookInList(ctx, "wb-1", "ws-1", "user-1", cache)
		assert.False(t, allowed, "must fail closed when CountWorkbookMembers returns DB error")
		assert.Empty(t, cache, "must not cache transient DB error")
	})
}
