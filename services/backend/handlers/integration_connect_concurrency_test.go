package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type concurrentConnectRepo struct {
	data.RepositoryManager
	pkg     *models.ActionPackage
	created atomic.Pointer[models.WorkspaceApiKey]
	creates atomic.Int32
}

func (r *concurrentConnectRepo) GetPackageByID(context.Context, string) (*models.ActionPackage, error) {
	return r.pkg, nil
}
func (r *concurrentConnectRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	return nil, nil
}
func (r *concurrentConnectRepo) CreateAuditLog(context.Context, models.AuditLog) error { return nil }
func (r *concurrentConnectRepo) GetWorkspaceIntegrationConnection(context.Context, string, string) (*models.WorkspaceApiKey, error) {
	return r.created.Load(), nil
}
func (r *concurrentConnectRepo) CreateWorkspaceApiKey(_ context.Context, key *models.WorkspaceApiKey) error {
	r.creates.Add(1)
	r.created.Store(key)
	return nil
}

type connectSecrets struct {
	secretsmanager.Client
	writes atomic.Int32
}

func (s *connectSecrets) Update(context.Context, string, string, interface{}) error {
	s.writes.Add(1)
	return nil
}

func TestConnectWithAPIKeyConcurrent(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := gorm.Open(postgres.Open(dsn))
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	defer func() { _ = pool.Close() }()

	// Hold all probes until five requests have passed the initial connection check.
	var probes atomic.Int32
	ready := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if probes.Add(1) == 5 {
			close(ready)
		}
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			t.Error("expected five concurrent probes")
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	cfg := &entities.Config{LogLevel: "error", AppEnv: "development", QAMockProviderURL: srv.URL}
	logger := clients.NewLogger(cfg)
	pkg := &models.ActionPackage{ID: "019d9ad4-3eb0-78eb-9081-afa792bea305", PackageKey: "lemlist", TestConfig: []byte(`{"endpoint":"https://api.lemlist.com/api/team","headers":{"Authorization":"{api_key}"}}`)}
	repo := &concurrentConnectRepo{RepositoryManager: data.NewPostgresRepositoryManager(db, logger, nil, nil), pkg: pkg}
	secrets := &connectSecrets{}
	svc := services.NewService(cfg, repo, logger, nil,
		nil, nil, nil, nil, secrets, nil, nil, nil, nil)
	h := &handler{logger: logger, service: svc}
	router := gin.New()
	router.POST("/:workspaceId", h.ConnectIntegrationWithAPIKey)
	ws := uuid.NewString()
	results := make(chan int, 5)
	for range 5 {
		go func() {
			req := httptest.NewRequest(http.MethodPost, "/"+ws, strings.NewReader(`{"packageId":"`+pkg.ID+`","credentials":{"api_key":"mock"}}`))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			results <- rec.Code
		}()
	}
	counts := map[int]int{}
	for range 5 {
		counts[<-results]++
	}
	require.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 4}, counts)
	require.EqualValues(t, 1, repo.creates.Load())
	require.EqualValues(t, 1, secrets.writes.Load())
}
