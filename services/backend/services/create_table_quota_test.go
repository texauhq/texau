package services

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

type createTableQuotaRepo struct {
	nopRepo

	entitlement *models.WorkspaceEntitlement
	tableCount  int64

	withTransactionCalled         bool
	getWorkspaceEntitlementCalled int
	getWorkspaceTableCountCalled  int
	generateNameCalled            bool
	createTableCalled             bool
	createWorkbookCalled          bool
}

func (r *createTableQuotaRepo) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	r.withTransactionCalled = true
	return fn(ctx)
}

func (r *createTableQuotaRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	r.getWorkspaceEntitlementCalled++
	return r.entitlement, nil
}

func (r *createTableQuotaRepo) GetWorkspaceTableCount(ctx context.Context, workspaceID string) (int64, error) {
	r.getWorkspaceTableCountCalled++
	return r.tableCount, nil
}

func (r *createTableQuotaRepo) GenerateUniqueTableName(ctx context.Context, workspaceID string, workbookID *string, tableName string) string {
	r.generateNameCalled = true
	return tableName + " 1"
}

func (r *createTableQuotaRepo) CreateTable(ctx context.Context, table *models.TableInstance) error {
	r.createTableCalled = true
	table.ID = "table-1"
	return nil
}

func (r *createTableQuotaRepo) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, Name: "Workspace"}, nil
}

func (r *createTableQuotaRepo) CreateWorkbook(ctx context.Context, workbook *models.Workbook) error {
	r.createWorkbookCalled = true
	workbook.ID = "workbook-1"
	return nil
}

type stubRedisClient struct{}

func (c *stubRedisClient) Get(ctx context.Context, key string) (string, error) {
	return "", nil
}

func (c *stubRedisClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	return nil
}

func (c *stubRedisClient) SetNX(ctx context.Context, key string, value string, expiration time.Duration) (bool, error) {
	return true, nil
}

func (c *stubRedisClient) Del(ctx context.Context, keys ...string) error {
	return nil
}

func (c *stubRedisClient) GetDel(ctx context.Context, key string) (string, error) {
	return "", nil
}

func (c *stubRedisClient) Exists(ctx context.Context, keys ...string) (int64, error) {
	// Return non-zero to skip sending table limit emails in quota-exceeded tests.
	return 1, nil
}

func (c *stubRedisClient) Publish(ctx context.Context, channel string, message string) error {
	return nil
}

func (c *stubRedisClient) Close() error {
	return nil
}

func (c *stubRedisClient) GetRawClient() *redis.Client {
	return nil
}

func (c *stubRedisClient) DeleteByPattern(ctx context.Context, pattern string) error {
	return nil
}

func (c *stubRedisClient) IncrExpire(ctx context.Context, key string, expiration time.Duration) (int64, error) {
	return 0, nil
}

func TestCreateTable_QuotaExceededWithStaleContext_ReturnsQuotaError(t *testing.T) {
	repo := &createTableQuotaRepo{
		entitlement: &models.WorkspaceEntitlement{
			WorkspaceID:     "ws-1",
			TotalLiveTables: 1,
		},
		tableCount: 3, // maxTotalTables = 3 * 1 => at limit
	}

	// Simulate stale entitlement preloaded by middleware in request context.
	staleEntitlement := &models.WorkspaceEntitlement{
		WorkspaceID:     "ws-1",
		TotalLiveTables: 100,
	}
	ctx := context.WithValue(context.Background(), contextkeys.WorkspaceEntitlement, staleEntitlement)

	svc := &service{
		repo:        repo,
		redisClient: &stubRedisClient{},
	}

	err := svc.CreateTable(ctx, &models.TableInstance{
		WorkspaceID: "ws-1",
		Name:        "Leads",
	})
	if err == nil {
		t.Fatal("expected quota error, got nil")
	}

	var domainErr *backendErrors.DomainError
	if !stderrors.As(err, &domainErr) {
		t.Fatalf("expected DomainError, got: %v", err)
	}
	if domainErr.Code != backendErrors.CodeQuotaExceeded {
		t.Fatalf("expected code %s, got %s", backendErrors.CodeQuotaExceeded, domainErr.Code)
	}

	if !repo.withTransactionCalled {
		t.Fatal("expected CreateTable to use transaction")
	}
	if repo.getWorkspaceEntitlementCalled == 0 {
		t.Fatal("expected transactional entitlement fetch to be called")
	}
	if repo.createTableCalled {
		t.Fatal("table should not be created when quota is exceeded")
	}
}

func TestCreateTable_WithinQuota_CreatesTable(t *testing.T) {
	repo := &createTableQuotaRepo{
		entitlement: &models.WorkspaceEntitlement{
			WorkspaceID:     "ws-1",
			TotalLiveTables: 5,
		},
		tableCount: 2, // maxTotalTables = 3 * 5 => 15
	}

	svc := &service{
		repo:        repo,
		redisClient: &stubRedisClient{},
	}

	table := &models.TableInstance{
		WorkspaceID: "ws-1",
		Name:        "Contacts",
	}

	if err := svc.CreateTable(context.Background(), table); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !repo.withTransactionCalled {
		t.Fatal("expected CreateTable to use transaction")
	}
	if !repo.generateNameCalled {
		t.Fatal("expected CreateTable to generate a unique table name")
	}
	if !repo.createTableCalled {
		t.Fatal("expected table to be created")
	}
	if table.ID == "" {
		t.Fatal("expected created table ID to be populated")
	}
}

func TestCreateWorkbook_QuotaExceeded_FailsAndDoesNotCreateWorkbook(t *testing.T) {
	repo := &createTableQuotaRepo{
		entitlement: &models.WorkspaceEntitlement{
			WorkspaceID:     "ws-1",
			TotalLiveTables: 1,
		},
		tableCount: 3, // maxTotalTables = 3 * 1 => at limit
	}

	svc := &service{
		repo:        repo,
		redisClient: &stubRedisClient{},
	}

	_, err := svc.CreateWorkbook(context.Background(), &requests.CreateWorkbookRequest{
		WorkspaceID: "ws-1",
		Name:        "My Workbook",
	}, "user-1")
	if err == nil {
		t.Fatal("expected quota error, got nil")
	}

	var domainErr *backendErrors.DomainError
	if !stderrors.As(err, &domainErr) {
		t.Fatalf("expected DomainError, got: %v", err)
	}
	if domainErr.Code != backendErrors.CodeQuotaExceeded {
		t.Fatalf("expected code %s, got %s", backendErrors.CodeQuotaExceeded, domainErr.Code)
	}

	if repo.createWorkbookCalled {
		t.Fatal("workbook should not be created when quota is exceeded")
	}
	if repo.createTableCalled {
		t.Fatal("default table should not be created when quota is exceeded")
	}
}

// The web app opens the new table from response.tables[0].id. Without it, the
// "Import a CSV" and "Lead Search" start cards landed on an empty workbook.
func TestCreateWorkbook_ReturnsDefaultTableWithRequestedName(t *testing.T) {
	repo := &workbookWithTableRepo{createTableQuotaRepo: &createTableQuotaRepo{entitlement: &models.WorkspaceEntitlement{TotalLiveTables: 100}}}
	svc := &service{repo: repo, redisClient: &stubRedisClient{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	resp, err := svc.CreateWorkbook(context.Background(), &requests.CreateWorkbookRequest{
		WorkspaceID:        "ws-1",
		Name:               "Untitled workbook",
		TableName:          "Leads",
		CreateDefaultTable: true,
	}, "user-1")

	require.NoError(t, err)
	require.Len(t, resp.Tables, 1)
	require.Equal(t, "table-1", resp.Tables[0].ID)
	require.Equal(t, *resp.TableID, resp.Tables[0].ID)
	require.Contains(t, resp.Tables[0].Name, "Leads")
}

// workbookWithTableRepo also finds the workbook created in the same transaction.
type workbookWithTableRepo struct{ *createTableQuotaRepo }

func (r *workbookWithTableRepo) GetWorkbooksByIDs(ctx context.Context, ids []string, workspaceID string) ([]models.Workbook, error) {
	return []models.Workbook{{ID: ids[0], WorkspaceID: workspaceID}}, nil
}
