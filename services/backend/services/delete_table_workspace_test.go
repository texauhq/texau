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
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type deleteTableRepo struct {
	workbookMockRepo
	table         *models.TableInstance
	tableErr      error
	workspace     *models.Workspace
	user          *models.User
	deleteCalls   int
	cancelledJobs []string
	scheduledCall int
	auditLogs     []models.AuditLog
}

func (r *deleteTableRepo) GetTableByID(_ context.Context, _, _ string) (*models.TableInstance, error) {
	return r.table, r.tableErr
}
func (r *deleteTableRepo) GetScheduledJobsByTableID(_ context.Context, _ string) ([]models.ScheduledJob, error) {
	r.scheduledCall++
	return nil, nil
}
func (r *deleteTableRepo) DeleteTable(_ context.Context, _, _ string, _ bool) ([]string, error) {
	r.deleteCalls++
	return r.cancelledJobs, nil
}
func (r *deleteTableRepo) GetWorkspaceByID(_ context.Context, _ string) (*models.Workspace, error) {
	return r.workspace, nil
}
func (r *deleteTableRepo) GetUserByID(_ context.Context, _ string) (*models.User, error) {
	return r.user, nil
}
func (r *deleteTableRepo) CreateAuditLog(_ context.Context, l models.AuditLog) error {
	r.auditLogs = append(r.auditLogs, l)
	return nil
}

func newDeleteTableService(repo *deleteTableRepo) *service {
	return &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
}

// QA-002: a table that is missing, or belongs to another workspace, must give a clean 404
// before anything is deleted, not a nil dereference.
func TestDeleteTableFromWorkspace_MissingOrForeignTableIsNotFound(t *testing.T) {
	repo := &deleteTableRepo{tableErr: errors.New("table not found")}
	svc := newDeleteTableService(repo)

	var result map[string]interface{}
	var err error
	require.NotPanics(t, func() {
		result, err = svc.DeleteTableFromWorkspace(context.Background(), "ws-1", "table-1", "user-1", false)
	})

	require.Error(t, err)
	assert.Nil(t, result)
	var domainErr *backendErrors.DomainError
	require.True(t, errors.As(err, &domainErr), "want a DomainError, got %T", err)
	assert.Equal(t, http.StatusNotFound, domainErr.StatusCode)
	assert.Zero(t, repo.deleteCalls, "nothing may be deleted")
	assert.Zero(t, repo.scheduledCall, "the lookup must come before touching jobs")
}

func TestDeleteTableFromWorkspace_LookupFailureOtherThanNotFoundIsReturned(t *testing.T) {
	repo := &deleteTableRepo{tableErr: errors.New("failed to get table by ID: connection refused")}
	_, err := newDeleteTableService(repo).DeleteTableFromWorkspace(context.Background(), "ws-1", "table-1", "user-1", false)
	require.Error(t, err)
	assert.Zero(t, repo.deleteCalls)
}

// The audit log lookups must not crash the delete, which has already happened by then.
func TestDeleteTableFromWorkspace_MissingWorkspaceOrUserRecordStillSucceeds(t *testing.T) {
	repo := &deleteTableRepo{table: &models.TableInstance{ID: "table-1", Name: "Leads"}}
	var err error
	require.NotPanics(t, func() {
		_, err = newDeleteTableService(repo).DeleteTableFromWorkspace(context.Background(), "ws-1", "table-1", "user-1", true)
	})
	require.NoError(t, err)
	assert.Equal(t, 1, repo.deleteCalls)
	require.Len(t, repo.auditLogs, 1)
	assert.Contains(t, *repo.auditLogs[0].Message, "Leads")
}

func TestDeleteTableFromWorkspace_AuditLogNamesTableWorkspaceAndUser(t *testing.T) {
	repo := &deleteTableRepo{
		table:     &models.TableInstance{ID: "table-1", Name: "Leads"},
		workspace: &models.Workspace{Name: "Acme"},
		user:      &models.User{Email: "a@example.com", FirstName: "Ada", LastName: "Lovelace"},
	}
	_, err := newDeleteTableService(repo).DeleteTableFromWorkspace(context.Background(), "ws-1", "table-1", "user-1", false)
	require.NoError(t, err)
	require.Len(t, repo.auditLogs, 1)
	assert.Equal(t, "Table Leads deleted from Workspace Acme by user Ada Lovelace", *repo.auditLogs[0].Message)
}

func TestDeleteTableFromWorkspace_RemovesAttachedWebhooks(t *testing.T) {
	repo := &deleteTableRepo{table: &models.TableInstance{ID: "table-1", Name: "Leads"}}
	repo.webhooksByTable = map[string][]models.WebhookConfig{
		"table-1": {{ID: "wh-1", WorkspaceID: "ws-1", TableInstanceID: "table-1"}},
		"table-2": {{ID: "wh-2", WorkspaceID: "ws-1", TableInstanceID: "table-2"}},
	}
	_, err := newDeleteTableService(repo).DeleteTableFromWorkspace(context.Background(), "ws-1", "table-1", "user-1", false)
	require.NoError(t, err)
	require.Equal(t, []string{"webhook:wh-1"}, repo.calls)
}

type failingJobCancellationRedis struct {
	*memRedisClient
	cancelledJobs []string
}

func (r *failingJobCancellationRedis) Publish(_ context.Context, channel, message string) error {
	if channel == redisChannelJobCancel {
		r.cancelledJobs = append(r.cancelledJobs, message)
	}
	return errors.New("Redis unavailable")
}

func TestQA14DeleteTablePublishesCancellationAfterDelete(t *testing.T) {
	repo := &deleteTableRepo{
		table:         &models.TableInstance{ID: "table-1", Name: "Leads"},
		cancelledJobs: []string{"running-job", "queued-job"},
	}
	redis := &failingJobCancellationRedis{memRedisClient: &memRedisClient{}}
	svc := newDeleteTableService(repo)
	svc.redisClient = redis

	_, err := svc.DeleteTableFromWorkspace(context.Background(), "ws-1", "table-1", "user-1", false)

	require.NoError(t, err)
	require.Equal(t, []string{"running-job", "queued-job"}, redis.cancelledJobs)
}
