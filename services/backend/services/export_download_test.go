package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type exportRepo struct {
	*nopRepo
	job            *models.ExportCSVJob
	tableErr       error
	member         *models.WorkspaceMember
	workbookMember *models.WorkbookMember
	workbookErr    error
}

func (r *exportRepo) GetExportCSVJobByID(_ context.Context, _, _ string) (*models.ExportCSVJob, error) {
	cp := *r.job
	return &cp, nil
}

func (r *exportRepo) GetTableByID(_ context.Context, _, _ string) (*models.TableInstance, error) {
	if r.tableErr != nil {
		return nil, r.tableErr
	}
	wb := "book"
	return &models.TableInstance{ID: "table", WorkspaceID: "ws", WorkbookID: &wb}, nil
}

func (r *exportRepo) GetWorkspaceMember(context.Context, string, string) (*models.WorkspaceMember, error) {
	return r.member, nil
}

func (r *exportRepo) GetWorkbookByID(context.Context, string, string) (*models.Workbook, error) {
	return &models.Workbook{ID: "book"}, r.workbookErr
}

func (r *exportRepo) GetWorkbookMember(context.Context, string, string) (*models.WorkbookMember, error) {
	return r.workbookMember, nil
}

func (r *exportRepo) CountWorkbookMembers(context.Context, string) (int64, error) {
	return 1, nil
}

func exportSvc(job *models.ExportCSVJob, tableErr error) (*service, *memS3Client) {
	s3 := newMemS3Client()
	_ = s3.Upload(context.Background(), *job.UploadedFilePath, []byte("a,b"), "text/csv")
	return &service{
		config:   &entities.Config{},
		logger:   clients.NewLogger(&entities.Config{LogLevel: "error"}),
		repo:     &exportRepo{nopRepo: &nopRepo{}, job: job, tableErr: tableErr, member: &models.WorkspaceMember{Role: models.WorkspaceRoleViewer}, workbookMember: &models.WorkbookMember{Role: models.WorkspaceRoleViewer}},
		s3Client: s3,
	}, s3
}

func completedExport(expires time.Time) *models.ExportCSVJob {
	path := "ws/exports/e/contacts.csv"
	return &models.ExportCSVJob{ID: "e", FileName: "contacts", WorkspaceID: "ws", TableInstanceID: "table", UserID: "owner", Status: models.ExportStatusCompleted, UploadedFilePath: &path, ExpiresAt: &expires}
}

func TestGetExportCSVJob_Live(t *testing.T) {
	s, _ := exportSvc(completedExport(time.Now().Add(time.Hour)), nil)
	job, err := s.GetExportCSVJob(context.Background(), "e", "ws", "owner")
	require.NoError(t, err)
	assert.Equal(t, models.ExportStatusCompleted, job.Status)
	require.NotNil(t, job.DownloadURL)
	require.Contains(t, *job.DownloadURL, job.ObjectKey())
}

func TestGetExportCSVJob_ExpiredIssuesNoURLAndDeletesFile(t *testing.T) {
	s, s3 := exportSvc(completedExport(time.Now().Add(-time.Minute)), nil)
	job, err := s.GetExportCSVJob(context.Background(), "e", "ws", "owner")
	require.NoError(t, err)
	assert.Equal(t, models.ExportStatusExpired, job.Status)
	assert.Nil(t, job.DownloadURL)
	ok, _ := s3.Exists(context.Background(), "ws/exports/e/contacts.csv")
	assert.False(t, ok, "expired file should be deleted")
}

func TestGetExportCSVJob_DeletedSourceTableIssuesNoURL(t *testing.T) {
	s, s3 := exportSvc(completedExport(time.Now().Add(time.Hour)), data.ErrTableNotFound)
	job, err := s.GetExportCSVJob(context.Background(), "e", "ws", "owner")
	require.NoError(t, err)
	assert.Equal(t, models.ExportStatusExpired, job.Status)
	assert.Nil(t, job.DownloadURL)
	ok, _ := s3.Exists(context.Background(), "ws/exports/e/contacts.csv")
	assert.False(t, ok, "export of a deleted table should be deleted")
}

func TestGetExportCSVJob_RechecksAccessBeforeSigning(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func(*exportRepo)
		transient bool // a lookup failure the client should retry, not a 404
	}{
		{"different owner", func(r *exportRepo) { r.job.UserID = "other" }, false},
		{"lost workspace access", func(r *exportRepo) { r.member = nil }, false},
		{"lost workbook access", func(r *exportRepo) { r.workbookMember = nil }, false},
		{"table lookup failure", func(r *exportRepo) { r.tableErr = context.DeadlineExceeded }, true},
		// GetEffectiveWorkbookRole reports any workbook lookup failure as not found.
		{"workbook lookup failure", func(r *exportRepo) { r.workbookErr = context.DeadlineExceeded }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, s3 := exportSvc(completedExport(time.Now().Add(time.Hour)), nil)
			tc.change(s.repo.(*exportRepo))
			s.s3Client = nil // Any attempt to sign or delete the file must fail this test.
			job, err := s.GetExportCSVJob(context.Background(), "e", "ws", "owner")
			require.Error(t, err)
			require.Nil(t, job)
			_, notFound := backendErrors.IsDomainError(err)
			require.Equal(t, !tc.transient, notFound)
			exists, _ := s3.Exists(context.Background(), "ws/exports/e/contacts.csv")
			require.True(t, exists)
		})
	}
}

func TestExportRejectsLegacyAndOtherJobKeys(t *testing.T) {
	for _, path := range []string{"ws/exports/contacts-1772030319.csv", "ws/exports/other/contacts.csv"} {
		for _, age := range []time.Duration{time.Hour, -time.Hour} {
			job := completedExport(time.Now().Add(age))
			job.UploadedFilePath = &path
			s, s3 := exportSvc(job, nil)
			got, err := s.GetExportCSVJob(context.Background(), "e", "ws", "owner")
			require.NoError(t, err)
			assert.Equal(t, models.ExportStatusExpired, got.Status)
			assert.Nil(t, got.DownloadURL)
			exists, err := s3.Exists(context.Background(), path)
			require.NoError(t, err)
			assert.True(t, exists)
		}
	}
}

func TestSameNameExportsIsolateCleanup(t *testing.T) {
	expired := completedExport(time.Now().Add(-time.Hour))
	live := completedExport(time.Now().Add(time.Hour))
	live.ID = "another-job"
	live.TableInstanceID = "another-table"
	key := live.ObjectKey()
	require.NotEqual(t, expired.ObjectKey(), key)
	s, s3 := exportSvc(expired, nil)
	ctx := context.Background()
	require.NoError(t, s3.Upload(ctx, key, []byte("private"), "text/csv"))
	job, err := s.GetExportCSVJob(ctx, expired.ID, "ws", "owner")
	require.NoError(t, err)
	require.Equal(t, models.ExportStatusExpired, job.Status)
	exists, err := s3.Exists(ctx, key)
	require.NoError(t, err)
	require.True(t, exists)
}
