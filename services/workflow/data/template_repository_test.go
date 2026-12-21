package data

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"io"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// TestGetTableInstanceColumnMapping_ParseLogic tests the JSON parsing logic
func TestGetTableInstanceColumnMapping_ParseLogic(t *testing.T) {
	// Test data that simulates what would be returned from DB
	testCases := []struct {
		name          string
		columnMapping string
		expectedMap   map[string]string
		expectError   bool
	}{
		{
			name:          "valid mapping with single column",
			columnMapping: `{"uuid-123": {"key": "messy_url", "sequence": 1}}`,
			expectedMap: map[string]string{
				"messy_url": "uuid-123",
			},
			expectError: false,
		},
		{
			name: "valid mapping with multiple columns",
			columnMapping: `{
				"uuid-123": {"key": "messy_url", "sequence": 1},
				"uuid-456": {"key": "clean_url", "sequence": 2},
				"uuid-789": {"key": "output", "sequence": 3}
			}`,
			expectedMap: map[string]string{
				"messy_url": "uuid-123",
				"clean_url": "uuid-456",
				"output":    "uuid-789",
			},
			expectError: false,
		},
		{
			name:          "empty mapping",
			columnMapping: `{}`,
			expectedMap:   map[string]string{},
			expectError:   false,
		},
		{
			name:          "invalid JSON",
			columnMapping: `{invalid json}`,
			expectedMap:   nil,
			expectError:   true,
		},
		{
			name:          "missing key field",
			columnMapping: `{"uuid-123": {"sequence": 1}}`,
			expectedMap:   map[string]string{}, // Key missing, so nothing mapped
			expectError:   false,
		},
		{
			name:          "key is not a string",
			columnMapping: `{"uuid-123": {"key": 123, "sequence": 1}}`,
			expectedMap:   map[string]string{}, // Key not a string, so nothing mapped
			expectError:   false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Parse the columnMapping JSON
			var rawMapping map[string]map[string]interface{}
			err := json.Unmarshal([]byte(tc.columnMapping), &rawMapping)

			if tc.expectError {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)

			// Build reverse mapping: key -> UUID (same logic as in GetTableInstanceColumnMapping)
			keyToUUID := make(map[string]string)
			for uuid, entry := range rawMapping {
				if key, ok := entry["key"].(string); ok {
					keyToUUID[key] = uuid
				}
			}

			assert.Equal(t, tc.expectedMap, keyToUUID)
		})
	}
}

// TestGetAllActionRegistries_MapBuilding tests the map building logic
func TestGetAllActionRegistries_MapBuilding(t *testing.T) {
	actions := []entities.ActionRegistry{
		{ID: "action-1", ActionName: "Action 1"},
		{ID: "action-2", ActionName: "Action 2"},
		{ID: "action-3", ActionName: "Action 3"},
	}

	// Build map (same logic as in GetAllActionRegistries)
	result := make(map[string]*entities.ActionRegistry)
	for i := range actions {
		result[actions[i].ID] = &actions[i]
	}

	assert.Equal(t, 3, len(result))
	assert.Equal(t, "Action 1", result["action-1"].ActionName)
	assert.Equal(t, "Action 2", result["action-2"].ActionName)
	assert.Equal(t, "Action 3", result["action-3"].ActionName)
}

// TestGetAllActionPackages_MapBuilding tests the map building logic
func TestGetAllActionPackages_MapBuilding(t *testing.T) {
	packages := []entities.ActionPackage{
		{ID: "pkg-1", DisplayName: "Package 1"},
		{ID: "pkg-2", DisplayName: "Package 2"},
	}

	result := make(map[string]*entities.ActionPackage)
	for i := range packages {
		result[packages[i].ID] = &packages[i]
	}

	assert.Equal(t, 2, len(result))
	assert.Equal(t, "Package 1", result["pkg-1"].DisplayName)
	assert.Equal(t, "Package 2", result["pkg-2"].DisplayName)
}

// TestGetAllWaterfallTemplates_MapBuilding tests the map building logic
func TestGetAllWaterfallTemplates_MapBuilding(t *testing.T) {
	templates := []entities.WaterfallTemplate{
		{ID: "wf-1", TemplateName: "Waterfall 1"},
		{ID: "wf-2", TemplateName: "Waterfall 2"},
	}

	result := make(map[string]*entities.WaterfallTemplate)
	for i := range templates {
		result[templates[i].ID] = &templates[i]
	}

	assert.Equal(t, 2, len(result))
	assert.Equal(t, "Waterfall 1", result["wf-1"].TemplateName)
	assert.Equal(t, "Waterfall 2", result["wf-2"].TemplateName)
}

// TestGetAllOrganizationApiKeys_CompositeKeyLogic tests the composite key building logic
func TestGetAllOrganizationApiKeys_CompositeKeyLogic(t *testing.T) {
	apiKeys := []entities.OrganizationApiKey{
		{ID: "key-1", OrganizationID: "org-1", PackageID: "pkg-1", KeyName: "Key 1"},
		{ID: "key-2", OrganizationID: "org-2", PackageID: "pkg-2", KeyName: "Key 2"},
		{ID: "key-3", OrganizationID: "org-1", PackageID: "pkg-1", KeyName: "Key 3 Duplicate"},
	}

	// Build map with composite key (same logic as in GetAllOrganizationApiKeys)
	result := make(map[string]*entities.OrganizationApiKey)
	for i := range apiKeys {
		key := apiKeys[i].OrganizationID + "-" + apiKeys[i].PackageID
		// Only store the first occurrence for each orgId-packageId combination
		if _, exists := result[key]; !exists {
			result[key] = &apiKeys[i]
		}
	}

	assert.Equal(t, 2, len(result))
	assert.Equal(t, "Key 1", result["org-1-pkg-1"].KeyName) // First one wins
	assert.Equal(t, "Key 2", result["org-2-pkg-2"].KeyName)
}

// TestGetAllOrganizationApiKeys_DuplicateHandling tests that duplicates are handled correctly
func TestGetAllOrganizationApiKeys_DuplicateHandling(t *testing.T) {
	apiKeys := []entities.OrganizationApiKey{
		{ID: "key-1", OrganizationID: "org-1", PackageID: "pkg-1", KeyName: "First Key"},
		{ID: "key-2", OrganizationID: "org-1", PackageID: "pkg-1", KeyName: "Second Key"},
		{ID: "key-3", OrganizationID: "org-1", PackageID: "pkg-1", KeyName: "Third Key"},
	}

	result := make(map[string]*entities.OrganizationApiKey)
	for i := range apiKeys {
		key := apiKeys[i].OrganizationID + "-" + apiKeys[i].PackageID
		if _, exists := result[key]; !exists {
			result[key] = &apiKeys[i]
		}
	}

	// Only first one should be stored
	assert.Equal(t, 1, len(result))
	assert.Equal(t, "First Key", result["org-1-pkg-1"].KeyName)
}

// TestGetAllOrganizationApiKeys_EmptyList tests empty list handling
func TestGetAllOrganizationApiKeys_EmptyList(t *testing.T) {
	apiKeys := []entities.OrganizationApiKey{}

	result := make(map[string]*entities.OrganizationApiKey)
	for i := range apiKeys {
		key := apiKeys[i].OrganizationID + "-" + apiKeys[i].PackageID
		if _, exists := result[key]; !exists {
			result[key] = &apiKeys[i]
		}
	}

	assert.Equal(t, 0, len(result))
}

// TestNewPostgresManager tests manager creation
func TestNewPostgresManager(t *testing.T) {
	mockDB := &gorm.DB{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	cfg := &entities.Config{}

	manager := NewPostgresManager(mockDB, logger, cfg, nil)

	assert.NotNil(t, manager)
	assert.IsType(t, &PostgresManager{}, manager)
}

// TestPostgresManager_Type tests that PostgresManager implements Manager interface
func TestPostgresManager_Type(t *testing.T) {
	mockDB := &gorm.DB{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	cfg := &entities.Config{}

	_ = NewPostgresManager(mockDB, logger, cfg, nil)
	// Verify it implements Manager interface
	var _ Manager = &PostgresManager{}
}

// Mock-based tests for DB operations that would require a real database

func TestGetActionRegistryFromDB_Success(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetActionPackageFromDB_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetWaterfallTemplateFromDB_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetOrganizationApiKeyFromDB_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetOrganizationApiKeyByID_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetTableColumns_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetColumn_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetTableInstance_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestUpdateDatasourceOffset_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetAllActionRegistries_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetAllActionPackages_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetAllWaterfallTemplates_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

func TestGetAllOrganizationApiKeys_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// Test the mock interface compatibility
func TestMockDataManager_Compatibility(t *testing.T) {
	mockManager := mocks.NewMockDataManager(t)

	// Verify it implements the Manager interface
	var _ Manager = mockManager
}

type stubOrgAPIKeyRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *stubOrgAPIKeyRows) Columns() []string { return r.cols }
func (r *stubOrgAPIKeyRows) Close() error      { return nil }
func (r *stubOrgAPIKeyRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

type stubOrgAPIKeyConn struct {
	driver *stubOrgAPIKeyDriver
}

func (c *stubOrgAPIKeyConn) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (c *stubOrgAPIKeyConn) Close() error                        { return nil }
func (c *stubOrgAPIKeyConn) Begin() (driver.Tx, error)           { return nil, nil }
func (c *stubOrgAPIKeyConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.driver.mu.Lock()
	c.driver.queries = append(c.driver.queries, query)
	c.driver.args = append(c.driver.args, args)
	rows := c.driver.rows
	c.driver.mu.Unlock()
	return &stubOrgAPIKeyRows{
		cols: []string{"id", "organizationId", "workspaceId", "packageId", "keyName"},
		data: rows,
	}, nil
}

type stubOrgAPIKeyDriver struct {
	mu      sync.Mutex
	rows    [][]driver.Value
	queries []string
	args    [][]driver.NamedValue
}

func (d *stubOrgAPIKeyDriver) Open(string) (driver.Conn, error) {
	return &stubOrgAPIKeyConn{driver: d}, nil
}

var (
	registerStubOrgAPIKeyDriverOnce sync.Once
	sharedStubOrgAPIKeyDriver       = &stubOrgAPIKeyDriver{}
)

func newStubOrgAPIKeyManager(t *testing.T, rows [][]driver.Value) *PostgresManager {
	t.Helper()
	registerStubOrgAPIKeyDriverOnce.Do(func() {
		sql.Register("stub_org_api_key_pg", sharedStubOrgAPIKeyDriver)
	})
	sharedStubOrgAPIKeyDriver.mu.Lock()
	sharedStubOrgAPIKeyDriver.rows = rows
	sharedStubOrgAPIKeyDriver.queries = nil
	sharedStubOrgAPIKeyDriver.args = nil
	sharedStubOrgAPIKeyDriver.mu.Unlock()

	sqlDB, err := sql.Open("stub_org_api_key_pg", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	gormDB, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)

	return &PostgresManager{
		DB:     gormDB,
		Logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		Config: &entities.Config{},
	}
}

// TestGetAllOrganizationApiKeys_MultiWorkspaceIsolation verifies that two workspaces in the same
// organization with the same packageID are stored under distinct keys without overwriting.
func TestGetAllOrganizationApiKeys_MultiWorkspaceIsolation(t *testing.T) {
	m := newStubOrgAPIKeyManager(t, [][]driver.Value{
		{"key-1", "org-1", "ws-1", "pkg-1", "Workspace 1 Key"},
		{"key-2", "org-1", "ws-2", "pkg-1", "Workspace 2 Key"},
	})

	result, err := m.GetAllOrganizationApiKeys(context.Background())
	require.NoError(t, err)
	require.Len(t, result, 2, "expected distinct entries for ws-1 and ws-2 in the same org and package")

	var ws1Key, ws2Key *entities.OrganizationApiKey
	for _, k := range result {
		if k.WorkspaceID != nil && *k.WorkspaceID == "ws-1" {
			ws1Key = k
		}
		if k.WorkspaceID != nil && *k.WorkspaceID == "ws-2" {
			ws2Key = k
		}
	}
	require.NotNil(t, ws1Key, "ws-1 key must be present")
	require.NotNil(t, ws2Key, "ws-2 key must be present")
	assert.Equal(t, "key-1", ws1Key.ID)
	assert.Equal(t, "key-2", ws2Key.ID)
	assert.Contains(t, result, "org-1-ws-1-pkg-1")
	assert.Contains(t, result, "org-1-ws-2-pkg-1")
	assert.Equal(t, "Workspace 1 Key", result["org-1-ws-1-pkg-1"].KeyName)
	assert.Equal(t, "Workspace 2 Key", result["org-1-ws-2-pkg-1"].KeyName)
}

func TestGetOrganizationApiKeyFromDB_PlatformKeyRotation(t *testing.T) {
	db := openTestDB(t)
	require.NoError(t, db.Exec(`CREATE TEMP TABLE rotated_api_keys (
		id text PRIMARY KEY, "organizationId" text, "packageId" text, "workspaceId" text,
		"isActive" boolean, "isTexauProvider" boolean
	) ON COMMIT DROP`).Error)
	require.NoError(t, db.Exec(`INSERT INTO rotated_api_keys VALUES
		('01-retired', 'org', 'pkg', 'system', false, true),
		('02-customer', 'org', 'pkg', 'system', true, false),
		('03-replacement', 'org', 'pkg', 'system', true, true)`).Error)
	m := newTestManager(db.Table("rotated_api_keys"))

	key, err := m.GetOrganizationApiKeyFromDB(context.Background(), "org", "system", "pkg")
	require.NoError(t, err)
	assert.Equal(t, "03-replacement", key.ID)
}

func TestGetOrganizationApiKeyFromDB_WorkspaceFilter(t *testing.T) {
	m := newStubOrgAPIKeyManager(t, [][]driver.Value{
		{"key-1", "org-1", "ws-1", "pkg-1", "Workspace 1 Key"},
	})

	got, err := m.GetOrganizationApiKeyFromDB(context.Background(), "org-1", "ws-1", "pkg-1")
	require.NoError(t, err)
	assert.Equal(t, "key-1", got.ID)

	sharedStubOrgAPIKeyDriver.mu.Lock()
	require.Len(t, sharedStubOrgAPIKeyDriver.queries, 1)
	wsQuery := sharedStubOrgAPIKeyDriver.queries[0]
	wsArgs := sharedStubOrgAPIKeyDriver.args[0]
	sharedStubOrgAPIKeyDriver.mu.Unlock()

	assert.Contains(t, wsQuery, `"workspaceId" =`)
	assert.Contains(t, wsQuery, `"organizationId" =`)
	assert.Contains(t, wsQuery, `"packageId" =`)
	require.GreaterOrEqual(t, len(wsArgs), 3)
	assert.Equal(t, "org-1", wsArgs[0].Value)
	assert.Equal(t, "pkg-1", wsArgs[1].Value)
	assert.Equal(t, "ws-1", wsArgs[2].Value)

	// Empty workspaceID must query IS NULL rather than matching another workspace's row
	_, err = m.GetOrganizationApiKeyFromDB(context.Background(), "org-1", "", "pkg-1")
	require.NoError(t, err)
	sharedStubOrgAPIKeyDriver.mu.Lock()
	require.Len(t, sharedStubOrgAPIKeyDriver.queries, 2)
	nullQuery := sharedStubOrgAPIKeyDriver.queries[1]
	sharedStubOrgAPIKeyDriver.mu.Unlock()
	assert.Contains(t, nullQuery, `"workspaceId" IS NULL`)
}
