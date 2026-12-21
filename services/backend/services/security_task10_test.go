package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"gorm.io/gorm"
)

type task10ImportRepo struct{ csvImportRepoFake }

func (*task10ImportRepo) GetWorkspaceMember(context.Context, string, string) (*models.WorkspaceMember, error) {
	return &models.WorkspaceMember{Role: models.WorkspaceRoleEditor}, nil
}
func (*task10ImportRepo) GetWorkbookByID(context.Context, string, string) (*models.Workbook, error) {
	return &models.Workbook{ID: "workbook"}, nil
}
func (*task10ImportRepo) GetWorkbookMember(context.Context, string, string) (*models.WorkbookMember, error) {
	return &models.WorkbookMember{Role: models.WorkspaceRoleViewer}, nil
}

func TestTask10CSVImportDeniesWorkbookViewer(t *testing.T) {
	ctx := context.Background()
	const ws = "11111111-1111-4111-8111-111111111111"
	workbook, table := "workbook", "table"
	repo := &task10ImportRepo{csvImportRepoFake: csvImportRepoFake{table: &models.TableInstance{ID: table, WorkspaceID: ws, WorkbookID: &workbook}, entitlement: &models.WorkspaceEntitlement{RowsPerTable: 100}}}
	producer := &csvImportProducerFake{}
	svc := newCSVImportTestService(&repo.csvImportRepoFake, newMemS3Client(), producer)
	svc.repo = repo
	file := ws + "/26/12/08/abcd_input.csv"
	t.Run("enqueue existing table", func(t *testing.T) {
		_, err := svc.EnqueueImportJob(ctx, &requests.CreateImportRequest{WorkspaceID: ws, FileID: file, TargetTableID: &table}, "user")
		var domain *backenderr.DomainError
		require.ErrorAs(t, err, &domain)
		require.Equal(t, http.StatusForbidden, domain.StatusCode)
		require.Empty(t, producer.csvImports)
	})
	t.Run("enqueue new table in workbook", func(t *testing.T) {
		name := "CSV import"
		_, err := svc.EnqueueImportJob(ctx, &requests.CreateImportRequest{WorkspaceID: ws, FileID: file, WorkbookID: &workbook, TableName: &name}, "user")
		var domain *backenderr.DomainError
		require.ErrorAs(t, err, &domain)
		require.Equal(t, http.StatusForbidden, domain.StatusCode)
		require.Empty(t, producer.csvImports)
	})
	t.Run("worker recheck", func(t *testing.T) {
		err := svc.HandleImportMessage(ctx, &events.CSVImportPayload{WorkspaceID: ws, FileID: file, TargetTableID: &table, UserID: "user"})
		var domain *backenderr.DomainError
		require.ErrorAs(t, err, &domain)
		require.Equal(t, http.StatusForbidden, domain.StatusCode)
	})
}

func (*task10ImportRepo) GetWorkspaceByID(context.Context, string) (*models.Workspace, error) {
	return &models.Workspace{ID: "workspace"}, nil
}

func TestTask10ScheduleCreationDeniesWorkbookViewer(t *testing.T) {
	workbook := "workbook"
	repo := &task10ImportRepo{csvImportRepoFake: csvImportRepoFake{table: &models.TableInstance{ID: "table", WorkspaceID: "workspace", WorkbookID: &workbook}}}
	svc := newCSVImportTestService(&repo.csvImportRepoFake, newMemS3Client(), &csvImportProducerFake{})
	svc.repo = repo
	_, err := svc.CreateScheduledJob(context.Background(), "workspace", "user", &requests.CreateScheduledJobRequest{TableInstanceID: "table"})
	var domain *backenderr.DomainError
	require.ErrorAs(t, err, &domain)
	require.Equal(t, http.StatusForbidden, domain.StatusCode)
}

func TestWorkspaceFunctionViewerHeaderRedaction(t *testing.T) {
	raw := []byte(`[{"config":{"headers":{"Authorization":"Bearer fixture-secret {{var}}","X-Dynamic":"{{var}}"}}}]`)
	sanitized := string(redactWorkspaceFunctionSteps(raw, true))
	require.NotContains(t, sanitized, "fixture-secret")
	require.Contains(t, sanitized, "***REDACTED***")
	require.Contains(t, sanitized, `"{{var}}"`)
}

func TestTask10ClerkSessionClaims(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var hits int64
	jwks := newJWKSServer(t, "test-key", &key.PublicKey, &hits)
	svc := newClerkTestService(jwks.URL)
	t.Setenv("CLERK_AUDIENCE", "texau")
	t.Setenv("CLERK_AUTHORIZED_PARTIES", "https://app.example.invalid, https://admin.example.invalid")
	for _, tc := range []struct {
		name, sub, typ, azp string
		aud                 any
		accepted            bool
	}{
		{"array audience", "user_test", "JWT", "https://app.example.invalid", []string{"other", "texau"}, true},
		{"string audience", "user_test", "JWT", "https://admin.example.invalid", "texau", true},
		{"wrong audience", "user_test", "JWT", "https://app.example.invalid", "other", false},
		{"wrong party", "user_test", "JWT", "https://other.example.invalid", "texau", false},
		{"no subject", "", "JWT", "https://app.example.invalid", "texau", false},
		{"access token", "user_test", "at+jwt", "https://app.example.invalid", "texau", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
				"iss": jwks.URL, "sub": tc.sub, "azp": tc.azp, "aud": tc.aud, "exp": time.Now().Add(time.Hour).Unix(),
			})
			token.Header["typ"], token.Header["kid"] = tc.typ, "test-key"
			signed, err := token.SignedString(key)
			require.NoError(t, err)
			sub, err := svc.VerifyClerkToken(context.Background(), signed)
			if tc.accepted {
				require.NoError(t, err)
				require.Equal(t, tc.sub, sub)
			} else {
				require.Error(t, err)
				require.Empty(t, sub)
			}
		})
	}
}

func TestTask10TemplateExportScrubsHTTPConfig(t *testing.T) {
	cfg, _, err := extractProcessorConfig(context.Background(), nil, map[string]interface{}{
		"http_endpoint": map[string]interface{}{
			"url":          "https://example.invalid",
			"headers":      map[string]interface{}{"Authorization": "Bearer fixture-literal {{var}}", "X-Dynamic": "{{var}}"},
			"curl_command": "fixture-curl",
			"body":         map[string]interface{}{"stored": "enc:fixture-body"},
			"query_params": map[string]interface{}{"token": "fixture-query-secret", "search": "{{var}}"},
		},
	}, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, cfg.HTTPEndpoint)
	require.Empty(t, cfg.HTTPEndpoint.CurlCommand)
	require.NotContains(t, cfg.HTTPEndpoint.Headers["Authorization"], "fixture-literal")
	require.Equal(t, "{{var}}", cfg.HTTPEndpoint.Headers["X-Dynamic"])
	require.NotContains(t, string(cfg.HTTPEndpoint.Body), "fixture-body")
	require.Equal(t, "https://example.invalid", cfg.HTTPEndpoint.URL)
	require.Equal(t, map[string]string{"search": "{{var}}"}, cfg.HTTPEndpoint.QueryParams)
}

func TestTemplateExportPreservesMappingsAndScrubsOutgoingWebhook(t *testing.T) {
	processor, _, err := extractProcessorConfig(context.Background(), nil, map[string]interface{}{
		"input_mapping":  map[string]interface{}{"apiKey": "column-id-1", "token": "column-id-2"},
		"output_mapping": map[string]interface{}{"webhookUrl": "column-id-2"},
		"http_endpoint":  map[string]interface{}{"url": "https://example.invalid"},
	}, map[string]string{"column-id-1": "node_1", "column-id-2": "node_2"}, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"apiKey": "node_1", "token": "node_2"}, processor.InputMapping)
	require.Equal(t, map[string]string{"webhookUrl": "node_2"}, processor.OutputMapping)

	out, _, err := extractOutConfig(map[string]interface{}{
		"type": "OUTGOING",
		"url":  "https://example.invalid/fixture-secret",
		"auth": map[string]interface{}{"type": "hmac", "hmac_key_name": "key-ref", "secret": "fixture-key"},
	}, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, out.OutConfigWebhook)
	require.Empty(t, out.OutConfigWebhook.URL)
	require.Equal(t, "key-ref", out.OutConfigWebhook.Auth.HmacKeyName)
}

type task10ScheduleListRepo struct {
	task10ImportRepo
	jobs    []models.ScheduledJob
	deleted []string
}

func (r *task10ScheduleListRepo) GetScheduledJobsByWorkspace(context.Context, string, int, int, string, models.ScheduledJobStatus, models.ScheduledJobMode) ([]models.ScheduledJob, int, error) {
	return r.jobs, len(r.jobs), nil
}

func (r *task10ScheduleListRepo) GetScheduledJobByIDAndWorkspace(context.Context, string, string) (*models.ScheduledJob, error) {
	return &r.jobs[0], nil
}

func (r *task10ScheduleListRepo) DeleteScheduledJob(_ context.Context, id string) error {
	r.deleted = append(r.deleted, id)
	return nil
}

func (*task10ScheduleListRepo) GetWorkbookMember(_ context.Context, workbookID, _ string) (*models.WorkbookMember, error) {
	if workbookID == "hidden" {
		return nil, nil
	}
	return &models.WorkbookMember{Role: models.WorkspaceRoleViewer}, nil
}

func (*task10ScheduleListRepo) CountWorkbookMembers(context.Context, string) (int64, error) {
	return 1, nil
}

func TestScheduledJobOrphanCleanupAndInspection(t *testing.T) {
	const workspaceID, jobID = "workspace", "schedule"
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		table *models.TableInstance
	}{
		{name: "missing table"},
		{name: "soft-deleted table", table: &models.TableInstance{
			ID:          "table",
			WorkspaceID: workspaceID,
			DeletedAt:   gorm.DeletedAt{Time: time.Now(), Valid: true},
			Status:      models.TableInstanceStatusDraft,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &task10ScheduleListRepo{jobs: []models.ScheduledJob{{ID: jobID, TableInstance: tc.table}}}
			repo.table = tc.table
			scheduler := &fakeSchedulerClient{}
			svc := &service{repo: repo, schedulerClient: scheduler}

			for _, role := range []models.WorkspaceRole{models.WorkspaceRoleViewer, models.WorkspaceRoleEditor} {
				caller := WithScheduledJobCaller(ctx, workspaceID, "user", role)
				_, err := svc.GetScheduledJobByID(caller, workspaceID, jobID)
				require.Error(t, err)
				require.Error(t, svc.DeleteScheduledJob(caller, workspaceID, jobID))
			}
			foreignAdmin := WithScheduledJobCaller(ctx, "another-workspace", "user", models.WorkspaceRoleAdmin)
			require.Error(t, svc.DeleteScheduledJob(foreignAdmin, workspaceID, jobID))
			require.Empty(t, repo.deleted)

			for _, role := range []models.WorkspaceRole{models.WorkspaceRoleAdmin, models.WorkspaceRoleOwner} {
				caller := WithScheduledJobCaller(ctx, workspaceID, "user", role)
				job, err := svc.GetScheduledJobByID(caller, workspaceID, jobID)
				require.NoError(t, err)
				require.Equal(t, jobID, job.ID)
				require.Error(t, CheckScheduledTableRunAccess(caller, repo, workspaceID, "table", "user", role))
				require.NoError(t, svc.DeleteScheduledJob(caller, workspaceID, jobID))
			}
			require.NoError(t, svc.DeleteScheduledJob(context.Background(), workspaceID, jobID))
			require.Equal(t, []string{jobID, jobID, jobID}, repo.deleted)
			require.Equal(t, 3, scheduler.cancelled)
		})
	}
}

func TestTask10ScheduleReadsRespectWorkbookMembership(t *testing.T) {
	hidden, visible := "hidden", "visible"
	repo := &task10ScheduleListRepo{jobs: []models.ScheduledJob{
		{ID: "hidden-schedule", TableInstance: &models.TableInstance{WorkspaceID: "workspace", WorkbookID: &hidden}},
		{ID: "visible-schedule", TableInstance: &models.TableInstance{WorkspaceID: "workspace", WorkbookID: &visible}},
	}}
	svc := &service{repo: repo}
	ctx := WithScheduledJobCaller(context.Background(), "workspace", "user", models.WorkspaceRoleEditor)
	jobs, err := svc.GetScheduledJobsByWorkspace(ctx, "workspace", &requests.ListScheduledJobsQuery{Limit: 1})
	require.NoError(t, err)
	require.Len(t, jobs.Data, 1)
	require.Equal(t, "visible-schedule", jobs.Data[0].ID)
	require.Equal(t, 1, jobs.Pagination.Total)
	_, err = svc.GetScheduledJobByID(ctx, "workspace", "hidden-schedule")
	var domain *backenderr.DomainError
	require.ErrorAs(t, err, &domain)
	require.Equal(t, http.StatusForbidden, domain.StatusCode)
}

func TestTask10ScheduleRunRechecksWorkbookEditor(t *testing.T) {
	workbook := "workbook"
	repo := &task10ImportRepo{csvImportRepoFake: csvImportRepoFake{
		table: &models.TableInstance{ID: "table", WorkspaceID: "workspace", WorkbookID: &workbook},
	}}
	err := CheckScheduledTableRunAccess(context.Background(), repo, "workspace", "table", "user", models.WorkspaceRoleEditor)
	var domain *backenderr.DomainError
	require.ErrorAs(t, err, &domain)
	require.Equal(t, http.StatusForbidden, domain.StatusCode)
}

func TestTask10CSVImportAcceptsColumnCapForExistingTable(t *testing.T) {
	const ws = "11111111-1111-4111-8111-111111111111"
	target := "33333333-3333-4333-8333-333333333333"
	repo := &csvImportRepoFake{table: &models.TableInstance{ID: target, WorkspaceID: ws}}
	producer := &csvImportProducerFake{}
	svc := newCSVImportTestService(repo, newMemS3Client(), producer)
	mappings := make([]requests.ColumnMapping, MaxCSVCols)
	for i := range mappings {
		mappings[i].CSVColumn = fmt.Sprintf("column_%d", i)
	}
	_, err := svc.EnqueueImportJob(context.Background(), &requests.CreateImportRequest{
		WorkspaceID: ws, FileID: ws + "/26/12/08/abcd_wide.csv", TargetTableID: &target, ColumnMappings: mappings,
	}, "user")
	require.NoError(t, err)
	require.Len(t, producer.csvImports, 1)
	require.Len(t, producer.csvImports[0].ColumnMappings, MaxCSVCols)
}
