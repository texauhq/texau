package data

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

// Manager defines the interface for data operations
type Manager interface {
	// CellData operations for DAG-based execution
	SaveCellResult(ctx context.Context, cell entities.CellData) error
	// SaveCellResultVersioned is SaveCellResult that also returns the row version the write produced.
	SaveCellResultVersioned(ctx context.Context, cell entities.CellData) (int, error)
	BulkUpsertCells(ctx context.Context, cells []entities.CellData) error
	// SkipQueuedCells marks jobID's still-queued, empty cells in rowIDs as skipped with message.
	SkipQueuedCells(ctx context.Context, jobID string, rowIDs []string, message string) error
	GetCell(ctx context.Context, rowID string, columnID string) (*entities.CellData, error)
	// GetCellByTableAndColumn reads a cell of a cross-table reference. sourceTableID is the table
	// being run; tables outside its workspace return ErrCrossTableRefOutOfScope.
	GetCellByTableAndColumn(ctx context.Context, sourceTableID, tableInstanceID, columnID string, rowIndex int) (*entities.CellData, error)
	// LookupCellByKey finds the earliest (createdAt ASC) non-deleted row in targetTableID whose
	// matchColumnID matches searchValue (case-insensitive) and returns its returnColumnID cell
	// (or just RowID when returnColumnID is empty). Returns nil, nil when no row matches.
	LookupCellByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue, returnColumnID string) (*entities.CellData, error)
	// LookupCountByKey counts non-deleted rows in targetTableID whose matchColumnID matches searchValue.
	LookupCountByKey(ctx context.Context, sourceTableID, targetTableID, matchColumnID, searchValue string) (int, error)
	// UpsertRowByKey upserts a row in targetTableID matched by dedupKeyColumnID=dedupKeyValue (or inserts
	// a new row when dedupKeyColumnID/dedupKeyValue is empty or no match exists) and writes cellValues.
	UpsertRowByKey(ctx context.Context, sourceTableID, targetTableID, dedupKeyColumnID, dedupKeyValue, createdByUserID string, cellValues map[string]any) (rowID string, created bool, err error)
	// CheckCrossTableTarget returns ErrCrossTableRefOutOfScope unless columnID belongs to
	// targetTableID and targetTableID is in the workspace of sourceTableID (the table being run).
	CheckCrossTableTarget(ctx context.Context, sourceTableID, targetTableID, columnID string) error
	GetRowIDByIndex(ctx context.Context, tableInstanceID string, rowIndex int) (string, error)
	GetRowIndexByID(ctx context.Context, tableInstanceID string, rowID string) (int, error)
	GetOrCreateRowIDByIndex(ctx context.Context, tableInstanceID string, rowIndex int, createdByUserID string) (string, error)
	GetCellsByRow(ctx context.Context, rowID string, fields []string) (map[string]*entities.CellData, error)
	GetLastNCellsByColumn(ctx context.Context, columnID string, n int, fields []string) ([]*entities.CellData, error)
	GetCellsByRowsAndColumns(ctx context.Context, rowIDs []string, columnIDs []string, fields []string) ([]*entities.CellData, error)

	// TableColumn operations
	GetTableColumns(ctx context.Context, tableInstanceID string) ([]*entities.TableColumn, error)
	GetTableInstance(ctx context.Context, tableInstanceID string, fields []string) (*entities.TableInstanceData, error)
	UpdateDatasourceOffset(ctx context.Context, columnID, expected, next string) (bool, error)
	MarkColumnActionUsageIncremented(ctx context.Context, columnID string, actionID string) error

	// TableRow operations
	BulkCreateTableRows(ctx context.Context, rows []entities.TableRow) error
	BulkCreateTableRowsWithCells(ctx context.Context, rows []entities.TableRow, cells []entities.CellData) error
	GetTableRowCount(ctx context.Context, tableInstanceID string) (int, error)
	GetTableRowIDs(ctx context.Context, tableInstanceID string, limit int) ([]string, error)
	ReserveExpansionRowsWithCells(ctx context.Context, tableInstanceID string, rowCells []entities.ExpansionRow, createdByUserID string) ([]string, int, error)
	GetRowExpansionKeys(ctx context.Context, rowIDs []string) (map[string]string, error)
	MatchExpansionKeys(ctx context.Context, tableInstanceID string, keys []string) (map[string]string, error)
	SetRowExpansionKey(ctx context.Context, rowID, key string) error
	GetExpansionChildRowIDs(ctx context.Context, tableInstanceID, sourceRowID, columnID, jobID string) ([]string, error)

	// JobQueue operations
	CreateJobQueue(ctx context.Context, job *entities.JobQueue) error
	UpdateJobQueue(ctx context.Context, job entities.JobQueue) error
	GetJobQueueStatus(ctx context.Context, jobID string) (string, error)
	GetTotalCreditsUsedByJobID(ctx context.Context, jobID string) (int, error)
	StartJob(ctx context.Context, jobID string, startedAt time.Time) (bool, error)
	TouchJobs(ctx context.Context, jobIDs []string) error
	ListStaleJobs(ctx context.Context, cutoff entities.StaleJobCutoff, afterID string, limit int) ([]entities.JobQueue, error)
	FailLostJob(ctx context.Context, jobID, tableInstanceID, errMsg string, cutoff entities.StaleJobCutoff) (bool, error)
	RedriveLostJob(ctx context.Context, jobID, tableInstanceID string, cutoff entities.StaleJobCutoff, maxAttempts int) (bool, error)

	// TableInstance operations
	UpdateTableInstanceStatus(ctx context.Context, tableInstanceID string, status string) error

	// Cache operations
	GetActionRegistryFromDB(ctx context.Context, actionID string) (*entities.ActionRegistry, error)
	GetActionPackageFromDB(ctx context.Context, packageID string) (*entities.ActionPackage, error)
	GetWaterfallTemplateFromDB(ctx context.Context, waterfallID string) (*entities.WaterfallTemplate, error)
	GetOrganizationApiKeyFromDB(ctx context.Context, organizationID, workspaceID, packageID string) (*entities.OrganizationApiKey, error)
	GetOrganizationApiKeyByID(ctx context.Context, id string) (*entities.OrganizationApiKey, error)
	GetAllActionRegistries(ctx context.Context) (map[string]*entities.ActionRegistry, error)
	GetAllActionPackages(ctx context.Context) (map[string]*entities.ActionPackage, error)
	GetAllWaterfallTemplates(ctx context.Context) (map[string]*entities.WaterfallTemplate, error)
	GetAllOrganizationApiKeys(ctx context.Context) (map[string]*entities.OrganizationApiKey, error)
	GetActiveRichAPIWorkspaceKey(ctx context.Context, workspaceID string) (*entities.OrganizationApiKey, error)
	GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error)
	GetVerifiedWorkspaceAPIKeyByPackageKey(ctx context.Context, workspaceID, packageKey string) (*entities.OrganizationApiKey, error)

	// AI operations
	GetAIModelFromDB(ctx context.Context, modelID string) (*entities.AIModel, error)
	GetAllAIModels(ctx context.Context) (map[string]*entities.AIModel, error)
	GetPrompt(ctx context.Context, promptID string) (*entities.Prompt, error)

	// Enrichment cache operations (optional - can be no-op if not enabled)
	GetEnrichmentCache(ctx context.Context, provider, actionType, inputHash string) (*entities.EnrichmentCache, error)
	SetEnrichmentCache(ctx context.Context, entry *entities.EnrichmentCache) error
}

// PostgresManager manages all database operations
type PostgresManager struct {
	DB            *gorm.DB
	Logger        *clients.Logger
	Config        *entities.Config
	TracingClient tracing.Client
}

// NewPostgresManager creates a new postgres manager
func NewPostgresManager(db *gorm.DB, logger *clients.Logger, cfg *entities.Config, tracingClient tracing.Client) Manager {
	return &PostgresManager{
		DB:            db,
		Logger:        logger,
		Config:        cfg,
		TracingClient: tracingClient,
	}
}
