package entities

import (
	"errors"
	"time"

	"github.com/lib/pq"
)

// Database table names
const (
	TableWorkflows             = "public.\"Workflow\""
	TableWorkflowRuns          = "public.\"WorkflowRun\""
	TableWorkflowSteps         = "public.\"WorkflowStep\""
	TableWorkflowStepRuns      = "public.\"WorkflowStepRun\""
	TableStepExecutionLogs     = "public.step_execution_logs"
	TableWorkflowExecutionLogs = "public.workflow_execution_logs"
	TableProviderExecutionLogs = "public.provider_execution_logs"
	TableWorkflowResults       = "public.workflow_results"
	TableCellData              = "public.\"CellData\""
	TableWorkflowTemplate      = "public.\"WorkflowTemplate\""
	TableTableTemplate         = "public.\"TableTemplate\""
	TableAIModel               = "public.\"AIModel\""
	TableTableRow              = "public.\"TableRow\""

	// Enrichment cache tables
	TablePerson          = "public.\"Person\""
	TableCompany         = "public.\"Company\""
	TableEnrichmentCache = "public.\"EnrichmentCache\""
)

// Cell processing status constants
const (
	CellStatusIdle             = "idle"
	CellStatusProcessing       = "processing"
	CellStatusCompleted        = "completed"
	CellStatusFailed           = "failed"
	CellStatusConditionNotMet  = "condition_not_met"
	CellStatusSkipped          = "skipped"
	CellStatusNotFound         = "not_found"
	CellStatusValidationFailed = "validation_failed"
	CellStatusScheduledRetry   = "scheduled_retry"
)

// Job queue status constants
const (
	JobStatusQueued    = "queued"
	JobStatusRunning   = "running"
	JobStatusCompleted = "completed"
	JobStatusFailed    = "failed"
	JobStatusCancelled = "cancelled"
)

// ErrJobStatusChanged is returned by a job status write that found the job no longer running:
// another path (a cancel, the lost-job sweep) already ended it, and its status is kept.
var ErrJobStatusChanged = errors.New("job status was changed by another writer")

// ErrJobNotStarted means the job could not be moved from queued to running (a DB error), so it
// did not run; the consumer retries it.
var ErrJobNotStarted = errors.New("job could not be started")

// ErrJobAlreadyClaimed means StartJob found the job is currently running (claimed by another
// delivery or pod). A duplicate delivery must be Acked without releasing the active owner's
// Redis ZSET limiter slot (and only clears local held state if this pod is not running it).
var ErrJobAlreadyClaimed = errors.New("job already claimed and running")

// ErrJobAlreadyEnded means StartJob found the job already reached a terminal status
// (completed, failed, or cancelled). A late delivery must be Acked and perform full local
// and Redis ZSET cleanup.
var ErrJobAlreadyEnded = errors.New("job already ended")

// StaleJobCutoff selects the queued or running jobs no pod holds any more: a heartbeat older
// than HeartbeatBefore, or no heartbeat at all (never picked up by a pod) and created before
// CreatedBefore.
type StaleJobCutoff struct {
	HeartbeatBefore time.Time
	CreatedBefore   time.Time
}

// LostJob is a job the lost-job sweep failed. Its workspace concurrency slot, if it held one,
// is given back.
type LostJob struct {
	ID          string
	WorkspaceID string
}

// TableInstance status constants
const (
	TableInstanceStatusDraft     = "draft"
	TableInstanceStatusRunning   = "running"
	TableInstanceStatusCompleted = "completed"
	TableInstanceStatusError     = "error"
)

// TableInstanceData holds the raw DB fields fetched from the TableInstance table.
// Only fields explicitly requested in the query will be non-empty.
type TableInstanceData struct {
	ColumnMappingJSON string // raw JSON of the columnMapping column; empty if not selected
	WorkspaceID       string // workspace UUID; empty if not selected
	Name              string // human-readable table name; empty if not selected
}

// Database models

// WorkflowConfig represents the parsed workflow configuration from the Config JSON field
type WorkflowConfig struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Steps       []Step `json:"steps"`
}

// Step represents a single step in a workflow
type Step struct {
	StepID    string         `json:"step_id"`
	StepName  string         `json:"step_name"`
	Providers []DataProvider `json:"providers"`
	Order     int            `json:"order"` // Execution order
}

// DataProvider represents a data provider configuration for a step
type DataProvider struct {
	ProviderID   string `json:"provider_id"`   // e.g., "provider_a", "linkedin", "provider_b"
	ProviderName string `json:"provider_name"` // Human readable name
	Priority     int    `json:"priority"`      // Priority in waterfall (lower = higher priority)
	IsConfigured bool   `json:"is_configured"` // Reference to credentials in secret manager
}

// CellData represents cell-level data storage for workflow execution
// Each cell corresponds to a single (row_id, column_id) combination
type CellData struct {
	ID                            string     `json:"id" gorm:"primaryKey;type:uuid;default:uuid_generate_v7()"`
	RowID                         string     `json:"rowId" gorm:"column:rowId;type:uuid;not null;index:idx_cell_row_col,priority:1"`
	ColumnID                      string     `json:"columnId" gorm:"column:columnId;type:uuid;not null;index:idx_cell_row_col,priority:2"`
	Value                         any        `json:"value,omitempty" gorm:"-"` // In-memory field, not stored in DB
	ValueText                     *string    `json:"valueText,omitempty" gorm:"column:valueText;type:text"`
	ValueNumber                   *float64   `json:"valueNumber,omitempty" gorm:"column:valueNumber;type:decimal"`
	ValueBoolean                  *bool      `json:"valueBoolean,omitempty" gorm:"column:valueBoolean"`
	ValueDate                     *time.Time `json:"valueDate,omitempty" gorm:"column:valueDate;type:timestamptz"`
	ValueJson                     *string    `json:"valueJson,omitempty" gorm:"column:valueJson;type:jsonb"`
	RowResponse                   *string    `json:"rowResponse,omitempty" gorm:"column:rowResponse;type:jsonb"`
	ProcessingStatus              string     `json:"processingStatus" gorm:"column:processingStatus;type:varchar(50);not null;default:'idle';index"`
	JobID                         string     `json:"jobId,omitempty" gorm:"column:jobId;type:uuid;default:null"`                 // empty string → SQL NULL (no DB default; matches single-cell NULLIF). Not a schema change.
	QueuedFromStatus              *string    `json:"queuedFromStatus,omitempty" gorm:"column:queuedFromStatus;type:varchar(50)"` // status the backend saved when it queued the cell for a run; read-only here: the backend owns writes (DB column is the CellDataStatus enum)
	ErrorMessage                  *string    `json:"errorMessage,omitempty" gorm:"column:errorMessage;type:text"`
	UserErrorMessage              *string    `json:"userErrorMessage,omitempty" gorm:"column:userErrorMessage;type:text"`
	ValidationError               *string    `json:"validationError,omitempty" gorm:"column:validationError;type:text"`
	WaterfallAttempts             int        `json:"waterfallAttempts" gorm:"column:waterfallAttempts;default:0"`
	WaterfallSuccessfulProviderID *string    `json:"waterfallSuccessfulProviderId,omitempty" gorm:"column:waterfallSuccessfulProviderId;type:uuid"`
	WaterfallExecutionLog         string     `json:"waterfallExecutionLog" gorm:"column:waterfallExecutionLog;type:jsonb;default:'[]'"`
	CreatedAt                     time.Time  `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt                     time.Time  `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
	// RowVersion is the "TableRow"."version" produced by the write that last changed this cell.
	// Set by the versioned upsert statements in data/cell_data_repository.go, which take it from
	// "TableRow"."version" in the same statement; a value set elsewhere is not meaningful.
	RowVersion       int     `json:"rowVersion" gorm:"column:rowVersion;default:0"`
	InputHash        *string `json:"inputHash,omitempty" gorm:"column:inputHash;type:text"`
	IsManualOverride bool    `json:"isManualOverride" gorm:"column:isManualOverride;not null;default:false"`
	IsStale          bool    `json:"isStale" gorm:"column:isStale;not null;default:false"`
}

// TableName overrides the default table name
func (CellData) TableName() string {
	return "public.\"CellData\""
}

// TableRow represents a row in a table instance
type TableRow struct {
	ID              string     `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	TableInstanceID string     `json:"tableInstanceId" gorm:"column:tableInstanceId;type:uuid;not null;index"`
	Version         int        `json:"version" gorm:"column:version;default:1"`
	ExecutionCount  int        `json:"executionCount" gorm:"column:executionCount;default:0"`
	LastExecutionAt *time.Time `json:"lastExecutionAt,omitempty" gorm:"column:lastExecutionAt;type:timestamptz"`
	CreatedAt       time.Time  `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt       time.Time  `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
	CreatedByUserID *string    `json:"createdByUserId,omitempty" gorm:"column:createdByUserId;type:uuid"`
	UpdatedByUserID *string    `json:"updatedByUserId,omitempty" gorm:"column:updatedByUserId;type:uuid"`
	DeletedAt       *time.Time `json:"deletedAt,omitempty" gorm:"column:deletedAt;type:timestamptz"`
	// ExpansionKey marks a row a list column created: <sourceRowID>:<columnID>:<provider id>,
	// or <sourceRowID>:<columnID>:new:<rowID> when the result has no provider id. A source row
	// stores the provider id of the result it kept under its own ID. Cross-table rows use the
	// bare provider key.
	ExpansionKey *string `json:"expansionKey,omitempty" gorm:"column:expansionKey;type:text"`
}

// ExpansionRow groups the output cells for one provider record. A nonempty
// key identifies the same record on subsequent runs into this table.
type ExpansionRow struct {
	Key   string
	Cells []CellData
}

func (TableRow) TableName() string {
	return "public.\"TableRow\""
}

// TableTemplate represents a table template in the database
type TableTemplate struct {
	ID                 string         `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	TemplateKey        string         `json:"templateKey" gorm:"column:templateKey;type:varchar(100);uniqueIndex;not null"`
	TemplateName       string         `json:"templateName" gorm:"column:templateName;type:varchar(255);not null"`
	Description        *string        `json:"description,omitempty" gorm:"column:description;type:text"`
	TargetPersona      string         `json:"targetPersona" gorm:"column:targetPersona;type:jsonb"`
	IsSystemTemplate   bool           `json:"isSystemTemplate" gorm:"column:isSystemTemplate;default:false"`
	IsPublic           bool           `json:"isPublic" gorm:"column:isPublic;default:false"`
	OrganizationID     *string        `json:"organizationId,omitempty" gorm:"column:organizationId;type:uuid"`
	Category           *string        `json:"category,omitempty" gorm:"column:category;type:varchar(100)"`
	Tags               pq.StringArray `json:"tags" gorm:"column:tags;type:text[]"`
	UseCase            *string        `json:"useCase,omitempty" gorm:"column:useCase;type:text"`
	Nodes              string         `json:"nodes" gorm:"column:nodes;type:jsonb;not null"`
	Metadata           string         `json:"metadata" gorm:"column:metadata;type:jsonb;not null"`
	GraphStructure     string         `json:"graphStructure" gorm:"column:graphStructure;type:jsonb;default:'{}'"`
	Version            int            `json:"version" gorm:"column:version;default:1"`
	UsageCount         int            `json:"usageCount" gorm:"column:usageCount;default:0"`
	LastUsedAt         *time.Time     `json:"lastUsedAt,omitempty" gorm:"column:lastUsedAt;type:timestamptz"`
	PreviewImageURL    *string        `json:"previewImageUrl,omitempty" gorm:"column:previewImageUrl;type:varchar(500)"`
	VideoDemoURL       *string        `json:"videoDemoUrl,omitempty" gorm:"column:videoDemoUrl;type:varchar(500)"`
	IsPremium          bool           `json:"isPremium" gorm:"column:isPremium;default:false"`
	CreditCostEstimate *int           `json:"creditCostEstimate,omitempty" gorm:"column:creditCostEstimate"`
	IsActive           bool           `json:"isActive" gorm:"column:isActive;default:true"`
	IsFeatured         bool           `json:"isFeatured" gorm:"column:isFeatured;default:false"`
	CreatedAt          time.Time      `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt          time.Time      `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
	CreatedByUserID    *string        `json:"createdByUserId,omitempty" gorm:"column:createdByUserId;type:uuid"`
}

// TableName overrides the default table name
func (TableTemplate) TableName() string {
	return "public.\"TableTemplate\""
}

// WaterfallTemplate represents a waterfall template
type WaterfallTemplate struct {
	ID                      string         `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	TemplateKey             string         `json:"templateKey" gorm:"column:templateKey;type:varchar(100);uniqueIndex"`
	TemplateName            string         `json:"templateName" gorm:"column:templateName;type:varchar(255)"`
	Description             *string        `json:"description,omitempty" gorm:"column:description"`
	IsSystemTemplate        bool           `json:"isSystemTemplate" gorm:"column:isSystemTemplate;default:false"`
	IsPublic                bool           `json:"isPublic" gorm:"column:isPublic;default:false"`
	OrganizationID          *string        `json:"organizationId,omitempty" gorm:"column:organizationId;type:uuid"`
	Category                *string        `json:"category,omitempty" gorm:"column:category;type:varchar(100)"`
	Tags                    pq.StringArray `json:"tags" gorm:"column:tags;type:text[]"`
	UseCase                 *string        `json:"useCase,omitempty" gorm:"column:useCase;type:text"`
	Version                 int            `json:"version" gorm:"column:version;default:1"`
	StopOnFirstSuccess      bool           `json:"stopOnFirstSuccess" gorm:"column:stopOnFirstSuccess;default:true"`
	MaxProvidersToTry       *int           `json:"maxProvidersToTry,omitempty" gorm:"column:maxProvidersToTry"`
	AggregatedInputMapping  string         `json:"aggregatedInputMapping" gorm:"column:aggregatedInputMapping;type:jsonb;default:'{}'"`
	ActionOutputFields      string         `json:"actionOutputFields" gorm:"column:actionOutputFields;type:jsonb;default:'{}'"`
	AggregatedOutputMapping string         `json:"aggregatedOutputMapping" gorm:"column:aggregatedOutputMapping;type:jsonb;default:'{}'"`
	CompletionThreshold     *int           `json:"completionThreshold,omitempty" gorm:"column:completionThreshold;default:0"`
	ValidationConfig        *string        `json:"validationConfig,omitempty" gorm:"column:validationConfig;type:jsonb"`
	ActionSequence          pq.StringArray `json:"actionSequence" gorm:"column:actionSequence;type:text[]"`
	AdditionalSettings      string         `json:"additionalSettings" gorm:"column:additionalSettings;type:jsonb;default:'{}'"`
	RunSettings             string         `json:"runSettings" gorm:"column:runSettings;type:jsonb;default:'{}'"`
	ConditionConfig         *string        `json:"conditionConfig,omitempty" gorm:"column:conditionConfig;type:jsonb"`
	UsageCount              int            `json:"usageCount" gorm:"column:usageCount;default:0"`
	LastUsedAt              *time.Time     `json:"lastUsedAt,omitempty" gorm:"column:lastUsedAt;type:timestamptz"`
	IsPremium               bool           `json:"isPremium" gorm:"column:isPremium;default:false"`
	CreditCostEstimate      *int           `json:"creditCostEstimate,omitempty" gorm:"column:creditCostEstimate"`
	IsActive                bool           `json:"isActive" gorm:"column:isActive;default:true"`
	IsFeatured              bool           `json:"isFeatured" gorm:"column:isFeatured;default:false"`
	CreatedAt               time.Time      `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt               time.Time      `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
	CreatedByUserID         *string        `json:"createdByUserId,omitempty" gorm:"column:createdByUserId;type:uuid"`
}

func (WaterfallTemplate) TableName() string {
	return "public.\"WaterfallTemplate\""
}

// ActionPackage represents an action package
type ActionPackage struct {
	ID              string         `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	PackageKey      string         `json:"packageKey" gorm:"column:packageKey;type:varchar(100);uniqueIndex"`
	DisplayName     string         `json:"displayName" gorm:"column:displayName;type:varchar(255)"`
	Description     *string        `json:"description,omitempty" gorm:"column:description"`
	IsTexauProvided bool           `json:"isTexauProvided" gorm:"column:isTexauProvided;default:false"`
	IconUrl         *string        `json:"iconUrl,omitempty" gorm:"column:iconUrl;type:varchar(500)"`
	Categories      pq.StringArray `json:"categories" gorm:"column:categories;type:text[]"`
	TestConfig      string         `json:"testConfig" gorm:"column:testConfig;type:jsonb"`
	AuthConfig      string         `json:"authConfig" gorm:"column:authConfig;type:jsonb"`
	IsActive        bool           `json:"isActive" gorm:"column:isActive;default:true"`
	IsSystemPackage bool           `json:"isSystemPackage" gorm:"column:isSystemPackage;default:true"`
	CreatedAt       time.Time      `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt       time.Time      `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
}

func (ActionPackage) TableName() string {
	return "public.\"ActionPackage\""
}

// ActionRegistry represents an action
type ActionRegistry struct {
	ID                    string         `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	ActionKey             string         `json:"actionKey" gorm:"column:actionKey;type:varchar(100);not null"`
	ActionName            string         `json:"actionName" gorm:"column:actionName;type:varchar(255);not null"`
	DisplayName           string         `json:"displayName" gorm:"column:displayName;type:varchar(255);not null"`
	Description           *string        `json:"description,omitempty" gorm:"column:description;type:text"`
	Type                  string         `json:"type" gorm:"column:type;type:varchar(50);default:'api';not null"` // api, custom_function
	DataSemanticType      pq.StringArray `json:"dataSemanticType" gorm:"column:dataSemanticType;type:text[];default:'{}'"`
	PackageID             string         `json:"packageId" gorm:"column:packageId;type:uuid;not null;index:idx_actions_package"`
	OrganizationID        *string        `json:"organizationId,omitempty" gorm:"column:organizationId;type:uuid"`
	ActionConfig          *string        `json:"actionConfig,omitempty" gorm:"column:actionConfig;type:jsonb;default:'{}'"`
	IsAsync               bool           `json:"isAsync" gorm:"column:isAsync;default:false"`
	PollingConfig         *string        `json:"pollingConfig,omitempty" gorm:"column:pollingConfig;type:jsonb"`
	Version               int            `json:"version" gorm:"column:version;default:1;not null"`
	IconUrl               *string        `json:"iconUrl,omitempty" gorm:"column:iconUrl;type:varchar(500)"`
	DocumentationUrl      *string        `json:"documentationUrl,omitempty" gorm:"column:documentationUrl;type:varchar(500)"`
	Categories            pq.StringArray `json:"categories" gorm:"column:categories;type:varchar(100)[]"`
	InputParameterSchema  string         `json:"inputParameterSchema" gorm:"column:inputParameterSchema;type:jsonb;not null"`
	OutputParameterSchema string         `json:"outputParameterSchema" gorm:"column:outputParameterSchema;type:jsonb;not null"`
	PricingConfig         string         `json:"pricingConfig" gorm:"column:pricingConfig;type:jsonb;default:'{}'"`
	ActionLabels          string         `json:"actionLabels" gorm:"column:actionLabels;type:jsonb;default:'{}'"`
	IsPublic              bool           `json:"isPublic" gorm:"column:isPublic;default:true;not null"`
	IsActive              bool           `json:"isActive" gorm:"column:isActive;default:true;not null;index:idx_actions_active"`
	CreatedAt             time.Time      `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt             time.Time      `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
}

func (ActionRegistry) TableName() string {
	return "public.\"ActionRegistry\""
}

// OrganizationApiKey represents an API key
type OrganizationApiKey struct {
	ID                      string     `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	OrganizationID          string     `json:"organizationId" gorm:"column:organizationId;type:uuid"`
	PackageID               string     `json:"packageId" gorm:"column:packageId;type:uuid"`
	KeyName                 string     `json:"keyName" gorm:"column:keyName"`
	Description             *string    `json:"description,omitempty" gorm:"column:description"`
	ExternalSecretReference *string    `json:"externalSecretReference,omitempty" gorm:"column:externalSecretReference"`
	AccountType             string     `json:"accountType" gorm:"column:accountType;default:'custom'"`
	AuthConfig              *string    `json:"authConfig,omitempty" gorm:"column:authConfig;type:jsonb"`
	WorkspaceID             *string    `json:"workspaceId,omitempty" gorm:"column:workspaceId;type:uuid"`
	IsTexauProvider         bool       `json:"isTexauProvider" gorm:"column:isTexauProvider;default:false"`
	IsActive                bool       `json:"isActive" gorm:"column:isActive;default:true"`
	LastVerifiedAt          *time.Time `json:"lastVerifiedAt,omitempty" gorm:"column:lastVerifiedAt"`
	VerificationStatus      *string    `json:"verificationStatus,omitempty" gorm:"column:verificationStatus"`
	LastUsedAt              *time.Time `json:"lastUsedAt,omitempty" gorm:"column:lastUsedAt"`
	UsageCount              int        `json:"usageCount" gorm:"column:usageCount;default:0"`
	RateLimitPerDay         *int       `json:"rateLimitPerDay,omitempty" gorm:"column:rateLimitPerDay"`
	RateLimitPerMinute      *int       `json:"rateLimitPerMinute,omitempty" gorm:"column:rateLimitPerMinute"`
	CurrentUsageToday       *int       `json:"currentUsageToday,omitempty" gorm:"column:currentUsageToday;default:0"`
	UsageResetAt            *time.Time `json:"usageResetAt,omitempty" gorm:"column:usageResetAt"`
	CreatedAt               time.Time  `json:"createdAt" gorm:"column:createdAt;autoCreateTime"`
	UpdatedAt               time.Time  `json:"updatedAt" gorm:"column:updatedAt;autoUpdateTime"`
	CreatedByUserID         *string    `json:"createdByUserId,omitempty" gorm:"column:createdByUserId;type:uuid"`
}

func (OrganizationApiKey) TableName() string {
	return "public.\"OrganizationApiKey\""
}

// WaterfallGroup represents a waterfall group
type WaterfallGroup struct {
	ID                                 string         `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	TableInstanceID                    *string        `json:"tableInstanceId,omitempty" gorm:"column:tableInstanceId;type:uuid"`
	Name                               string         `json:"name" gorm:"column:name;type:varchar(255)"`
	Description                        *string        `json:"description,omitempty" gorm:"column:description"`
	StopOnFirstSuccess                 bool           `json:"stopOnFirstSuccess" gorm:"column:stopOnFirstSuccess;default:true"`
	MaxProvidersToTry                  *int           `json:"maxProvidersToTry,omitempty" gorm:"column:maxProvidersToTry"`
	AggregatedRequiredInputColumnIds   pq.StringArray `json:"aggregatedRequiredInputColumnIds" gorm:"column:aggregatedRequiredInputColumnIds;type:uuid[]"`
	AggregatedRequiredInputColumnNames pq.StringArray `json:"aggregatedRequiredInputColumnNames" gorm:"column:aggregatedRequiredInputColumnNames;type:text[]"`
	AggregatedInputMapping             string         `json:"aggregatedInputMapping" gorm:"column:aggregatedInputMapping;type:jsonb;default:'{}'"`
	ValidationConfig                   *string        `json:"validationConfig,omitempty" gorm:"column:validationConfig;type:jsonb"`
	AdditionalSettings                 string         `json:"additionalSettings" gorm:"column:additionalSettings;type:jsonb;default:'{}'"`
	RunSettings                        string         `json:"runSettings" gorm:"column:runSettings;type:jsonb;default:'{}'"`
	ConditionConfig                    *string        `json:"conditionConfig,omitempty" gorm:"column:conditionConfig;type:jsonb"`
	CreatedAt                          time.Time      `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt                          time.Time      `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
}

func (WaterfallGroup) TableName() string {
	return "public.\"WaterfallGroup\""
}

// TableColumn represents a column in a table instance
// Created during template cloning - stores column configuration and execution settings
type TableColumn struct {
	ID                     string  `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	TableInstanceID        string  `json:"tableInstanceId" gorm:"column:tableInstanceId;type:uuid;not null;index"`
	ColumnName             string  `json:"columnName" gorm:"column:columnName;type:varchar(255);not null"`
	DisplayName            string  `json:"displayName" gorm:"column:displayName;type:varchar(255)"`
	ColumnType             string  `json:"columnType" gorm:"column:columnType;type:varchar(50);not null"` // static, processor, derived, datasource, out
	DataType               string  `json:"dataType" gorm:"column:dataType;type:varchar(50)"`              // text, number, boolean, date, json
	DataSemanticType       *string `json:"dataSemanticType,omitempty" gorm:"column:dataSemanticType;type:varchar(100)"`
	SkipFormatting         bool    `json:"skipFormatting" gorm:"column:skipFormatting;default:false"`
	ColumnOrder            int     `json:"columnOrder" gorm:"column:columnOrder;not null"`
	IsVisible              bool    `json:"isVisible" gorm:"column:isVisible;default:true"`
	IsRequired             bool    `json:"isRequired" gorm:"column:isRequired;default:false"`
	WaterfallGroupID       *string `json:"waterfallGroupId,omitempty" gorm:"column:waterfallGroupId;type:uuid"`
	ParentColumnID         *string `json:"parentColumnId,omitempty" gorm:"column:parentColumnId;type:uuid"`
	ActionID               *string `json:"actionId,omitempty" gorm:"column:actionId;type:uuid"`
	ActionUsageIncremented bool    `json:"actionUsageIncremented" gorm:"column:actionUsageIncremented;default:false"`
	ProcessorConfig        *string `json:"processorConfig,omitempty" gorm:"column:processorConfig;type:jsonb"`
	DerivedConfig          *string `json:"derivedConfig,omitempty" gorm:"column:derivedConfig;type:jsonb"`
	DatasourceConfig       *string `json:"datasourceConfig,omitempty" gorm:"column:datasourceConfig;type:jsonb"`
	OutConfig              *string `json:"outConfig,omitempty" gorm:"column:outConfig;type:jsonb"`
	WebhookConfigId        *string `json:"webhookConfigId,omitempty" gorm:"column:webhookConfigId;type:uuid"`
	AccountID              *string `json:"accountId,omitempty" gorm:"column:accountId;type:uuid"`
	ColumnConfig           *string `json:"columnConfig,omitempty" gorm:"column:columnConfig;type:jsonb"` // Unified column configuration
	RunSettings            *string `json:"runSettings,omitempty" gorm:"column:runSettings;type:jsonb"`   // depends_on, run_conditions, trigger_columns
	// ConfigKeysChecked and ConfigKeysErr cache CheckColumnConfigKeys over the four configs,
	// computed once per column when a job's column cache is built. Not stored.
	ConfigKeysChecked bool       `json:"-" gorm:"-"`
	ConfigKeysErr     error      `json:"-" gorm:"-"`
	CreatedAt         time.Time  `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt         time.Time  `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
	DeletedAt         *time.Time `gorm:"column:deletedAt" json:"deletedAt,omitempty"`
}

// IsWaterfallParent returns true if this column is a waterfall parent —
// i.e. it belongs to a waterfall group but is not itself a provider (no ParentColumnID).
// Centralised here so that the definition of "waterfall parent" lives in one place.
func (tc *TableColumn) IsWaterfallParent() bool {
	return tc.WaterfallGroupID != nil && *tc.WaterfallGroupID != "" &&
		(tc.ParentColumnID == nil || *tc.ParentColumnID == "")
}

// IsWaterfallProvider returns true if this column is a waterfall provider —
// i.e. it belongs to a waterfall group and has a ParentColumnID linking it to the parent.
func (tc *TableColumn) IsWaterfallProvider() bool {
	return tc.WaterfallGroupID != nil && *tc.WaterfallGroupID != "" &&
		tc.ParentColumnID != nil
}

func (TableColumn) TableName() string {
	return "public.\"TableColumn\""
}

// JobQueue represents a job in the queue
type JobQueue struct {
	ID                  string         `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	OrganizationID      string         `json:"organizationId" gorm:"column:organizationId;type:uuid;not null;index"`
	TableInstanceID     string         `json:"tableInstanceId" gorm:"column:tableInstanceId;type:uuid;not null;index"`
	JobType             string         `json:"jobType" gorm:"column:jobType;type:varchar(100);not null"`
	TargetType          string         `json:"targetType" gorm:"column:targetType;type:varchar(50);not null"`
	TargetRows          pq.StringArray `json:"targetRows" gorm:"column:targetRows;type:text[];index"`
	TargetColumns       pq.StringArray `json:"targetColumns" gorm:"column:targetColumns;type:text[]"`
	TargetCellID        *string        `json:"targetCellId,omitempty" gorm:"column:targetCellId;type:uuid"`
	WaterfallGroupID    *string        `json:"waterfallGroupId,omitempty" gorm:"column:waterfallGroupId;type:uuid;index"`
	RowLimit            *int           `json:"rowLimit,omitempty" gorm:"column:rowLimit;type:int"`
	StartingRow         int            `json:"startingRow" gorm:"column:startingRow;type:int;not null;default:1"`
	ActualRowsProcessed int            `json:"actualRowsProcessed" gorm:"column:actualRowsProcessed;type:int;not null;default:0"`
	ExternalJobID       *string        `json:"externalJobId,omitempty" gorm:"column:externalJobId;type:varchar(255)"`
	EstimatedCredits    *int           `json:"estimatedCredits,omitempty" gorm:"column:estimatedCredits;type:int"`
	ActualCreditsUsed   int            `json:"actualCreditsUsed" gorm:"column:actualCreditsUsed;type:int;not null;default:0"`
	CreditCheckPassed   bool           `json:"creditCheckPassed" gorm:"column:creditCheckPassed;default:false"`
	Status              string         `json:"status" gorm:"column:status;type:varchar(50);not null;default:'queued';index"`
	Priority            int            `json:"priority" gorm:"column:priority;type:int;not null;default:5"`
	Attempts            int            `json:"attempts" gorm:"column:attempts;type:int;not null;default:0"`
	MaxAttempts         int            `json:"maxAttempts" gorm:"column:maxAttempts;type:int;not null;default:3"`
	QueuedAt            time.Time      `json:"queuedAt" gorm:"column:queuedAt;type:timestamptz;autoCreateTime"`
	StartedAt           *time.Time     `json:"startedAt,omitempty" gorm:"column:startedAt;type:timestamptz"`
	CompletedAt         *time.Time     `json:"completedAt,omitempty" gorm:"column:completedAt;type:timestamptz"`
	ResultSummary       *string        `json:"resultSummary,omitempty" gorm:"column:resultSummary;type:jsonb"`
	ErrorMessage        *string        `json:"errorMessage,omitempty" gorm:"column:errorMessage;type:text"`
	CreatedByUserID     *string        `json:"createdByUserId,omitempty" gorm:"column:createdByUserId;type:uuid"`
	CreatedAt           time.Time      `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	LastProcessedRowID  *string        `json:"lastProcessedRowId,omitempty" gorm:"column:lastProcessedRowId;type:uuid"`
	ScheduledJobID      *string        `json:"scheduledJobId,omitempty" gorm:"column:scheduledJobId;type:uuid"`
	HeartbeatAt         *time.Time     `json:"heartbeatAt,omitempty" gorm:"column:heartbeatAt;type:timestamptz"`
}

func (JobQueue) TableName() string {
	return "public.\"JobQueue\""
}

// AIModel represents an AI model configuration
type AIModel struct {
	ID                 string    `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	Name               string    `json:"name" gorm:"column:name;type:varchar(255);not null"`
	Provider           string    `json:"provider" gorm:"column:provider;type:varchar(100);not null"`
	ModelKey           string    `json:"modelKey" gorm:"column:modelKey;type:varchar(255);not null;uniqueIndex"`
	Description        *string   `json:"description,omitempty" gorm:"column:description;type:text"`
	CreditCostEstimate int       `json:"creditCostEstimate" gorm:"column:creditCostEstimate;default:0"`
	MaxTokens          *int      `json:"maxTokens,omitempty" gorm:"column:maxTokens"`
	MaxInputCharacter  int       `json:"maxInputCharacter" gorm:"column:maxInputCharacter;not null"`
	MaxOutputTokens    int       `json:"maxOutputTokens" gorm:"column:maxOutputTokens;not null"`
	IsActive           bool      `json:"isActive" gorm:"column:isActive;default:true"`
	CreatedAt          time.Time `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt          time.Time `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
}

func (AIModel) TableName() string {
	return "public.\"AIModel\""
}

// Prompt represents an AI prompt configuration
type Prompt struct {
	ID                 string         `json:"id" gorm:"primaryKey;column:id;type:uuid"`
	Name               string         `json:"name" gorm:"column:name;type:varchar(255);not null"`
	Description        *string        `json:"description,omitempty" gorm:"column:description;type:text"`
	Tags               pq.StringArray `json:"tags,omitempty" gorm:"column:tags;type:text[]"`
	ModelID            string         `json:"modelId" gorm:"column:modelId;type:uuid;not null"`
	UserPrompt         string         `json:"userPrompt" gorm:"column:userPrompt;type:text;not null"`
	SystemPrompt       *string        `json:"systemPrompt,omitempty" gorm:"column:systemPrompt;type:text"`
	OutputType         string         `json:"outputType" gorm:"column:outputType;type:varchar(50);not null"`
	Temperature        float64        `json:"temperature" gorm:"column:temperature;type:decimal(3,2);not null"`
	MaxTokens          *int           `json:"maxTokens,omitempty" gorm:"column:maxTokens"`
	MaxInputCharacter  int            `json:"maxInputCharacter" gorm:"column:maxInputCharacter;not null"`
	MaxOutputTokens    int            `json:"maxOutputTokens" gorm:"column:maxOutputTokens;not null"`
	OutputColumnFormat *string        `json:"outputColumnFormat,omitempty" gorm:"column:outputColumnFormat;type:jsonb"`
	UsageCount         int            `json:"usageCount" gorm:"column:usageCount;default:0"`
	IsPublic           bool           `json:"isPublic" gorm:"column:isPublic;default:false"`
	Source             *string        `json:"source,omitempty" gorm:"column:source;type:varchar(100)"`
	WorkspaceID        string         `json:"workspaceId" gorm:"column:workspaceId;type:uuid;not null"`
	CreatedByUserID    string         `json:"createdByUserId" gorm:"column:createdByUserId;type:uuid;not null"`
	UpdatedByUserID    *string        `json:"updatedByUserId,omitempty" gorm:"column:updatedByUserId;type:uuid"`
	CreatedAt          time.Time      `json:"createdAt" gorm:"column:createdAt;type:timestamptz;autoCreateTime"`
	UpdatedAt          time.Time      `json:"updatedAt" gorm:"column:updatedAt;type:timestamptz;autoUpdateTime"`
}

func (Prompt) TableName() string {
	return "public.\"Prompt\""
}
